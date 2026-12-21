package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/timestamppb"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	scannerv1 "konfidence.cloud/api/konfidence/internalapi/scanner/v1"
	"konfidence.cloud/api/konfidence/internalapi/scanner/v1/scannerv1connect"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/broker"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/project"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/runtime"
)

var _ scannerv1connect.ScannerServiceHandler = (*Service)(nil)

const (
	// scanInterval is the wait after a success, and the defer of a started sweep scan (D-018).
	scanInterval = 3 * time.Minute

	// maxDueScans bounds one sweep. The next sweep takes the rest.
	maxDueScans = 1000

	// sealInfoPrefix binds a seal to its job (scanner spec §9, D-1033).
	sealInfoPrefix = "konfidence.scan.v1:"
)

// StartDueScans enqueues one scan for each due repository that a source names,
// and moves next_scan_at forward in the same transaction (scanner spec §4).
func (s *Service) StartDueScans(ctx context.Context, _ *scannerv1.StartDueScansRequest) (*scannerv1.StartDueScansResponse, error) {
	var started int32
	err := s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		started = 0
		q := New(tx)
		due, err := q.ListDueRepositories(ctx, maxDueScans)
		if err != nil {
			return fmt.Errorf("repository: list due: %w", err)
		}
		for _, r := range due {
			t := scanTarget(r)
			if err := startScan(ctx, tx, s.broker, t, jobs.PriorityNormal); err != nil {
				return err
			}
			// startScan stored the job it used. Read it back to move next_scan_at with it.
			rows, err := q.ListScanStates(ctx, []uuid.UUID{r.ID})
			if err != nil || len(rows) == 0 {
				return fmt.Errorf("repository: read scan job: %w", errors.Join(err, ErrNotFound))
			}
			if err := q.SetScanJobAndDefer(ctx, SetScanJobAndDeferParams{
				ScanJobID:    rows[0].ScanJobID,
				DeferSeconds: scanInterval.Seconds(),
				ID:           r.ID,
			}); err != nil {
				return fmt.Errorf("repository: defer scan: %w", err)
			}
			started++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &scannerv1.StartDueScansResponse{Started: started}, nil
}

// scanRead is what GetScan reads in one transaction, before it calls the keyring.
type scanRead struct {
	repo   GetScanRepositoryRow
	org    uuid.UUID
	cred   GetScanCredentialRow
	hasCrd bool
	refs   []*scannerv1.WatchedRef
}

// checkScanLease refuses every lease but the one of the job that scans this repository (D-1259).
func checkScanLease(ctx context.Context, id uuid.UUID) error {
	if leased, ok := broker.ScanRepositoryFromContext(ctx); !ok || leased != id {
		return errPermissionDenied()
	}
	return nil
}

// GetScan names the refs of a repository to watch and seals its credential for the job (scanner spec §7, §9).
func (s *Service) GetScan(ctx context.Context, req *scannerv1.GetScanRequest) (*scannerv1.GetScanResponse, error) {
	id, err := uuid.Parse(req.GetRepositoryId())
	if err != nil {
		return nil, errInvalid("repository_id", "repository_id is invalid")
	}
	if err := checkScanLease(ctx, id); err != nil {
		return nil, err
	}
	jobID, _, ok := runtime.Lease(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the call carries no job lease")
	}

	var read scanRead
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		q := New(r)
		repo, err := q.GetScanRepository(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound()
		}
		if err != nil {
			return fmt.Errorf("repository: read scan repository: %w", err)
		}
		if !inScope(ctx, repo.ProjectID) {
			return errNotFound()
		}
		read.repo = repo
		if read.org, err = project.OrganisationOf(ctx, r, repo.ProjectID); err != nil {
			return fmt.Errorf("repository: organisation of project: %w", err)
		}
		if repo.CredentialID.Valid {
			if read.cred, err = q.GetScanCredential(ctx, repo.CredentialID.UUID); err != nil {
				return fmt.Errorf("repository: read scan credential: %w", err)
			}
			read.hasCrd = true
		}
		read.refs, err = watchedRefs(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, err
	}

	out := &scannerv1.GetScanResponse{
		Url:           read.repo.Url,
		Refs:          read.refs,
		ScanStartedAt: timestamppb.New(time.Now().UTC().Truncate(time.Microsecond)),
	}
	if !read.hasCrd {
		return out, nil
	}
	if len(req.GetJobPublicKey()) == 0 {
		return nil, errInvalid("job_public_key", "job_public_key is required for a repository with a credential")
	}
	out.CredentialKind = kindToProto(read.cred.Kind)
	out.SealedCredential, err = s.seal(ctx, read, req.GetJobPublicKey(), []byte(sealInfoPrefix+jobID))
	if err != nil {
		return nil, s.failHandOver(ctx, id, out.GetScanStartedAt(), err)
	}
	return out, nil
}

// failHandOver records a credential that the keyring could not seal as a failed scan with the
// time of the core, and finishes the job (D-1260). It runs after the keyring call, outside its
// transaction. A cancelled call or a lost lease records nothing.
func (s *Service) failHandOver(ctx context.Context, id uuid.UUID, startedAt *timestamppb.Timestamp, cause error) error {
	if ctx.Err() != nil {
		return cause
	}
	code := repositoryv1alpha1.ScanError_SCAN_ERROR_INTERNAL
	if reasonOf(cause) == reasonGitHubRefused {
		code = repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED
	}
	started := pgtype.Timestamptz{Time: startedAt.AsTime(), Valid: true}
	failure := &scannerv1.ScanFailure{Error: code}
	err := s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		return s.recordFailure(ctx, tx, id, started, failure)
	})
	if err != nil {
		return err
	}
	return errScanFailed()
}

const reasonGitHubRefused = "GITHUB_REFUSED"

// reasonOf returns the reason of the ErrorInfo that err carries.
func reasonOf(err error) string {
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return ""
	}
	for _, d := range ce.Details() {
		msg, uerr := connectproto.UnmarshalErrorDetail(d)
		if uerr != nil {
			continue
		}
		if info, ok := msg.(*errdetails.ErrorInfo); ok {
			return info.GetReason()
		}
	}
	return ""
}

// errScanFailed names a scan that the core recorded as failed. No proto enum holds the reason yet.
func errScanFailed() error {
	err := connect.NewError(connect.CodeFailedPrecondition, "the scan failed and the core recorded it")
	detail, perr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Domain: "konfidence.cloud", Reason: "SCAN_FAILED"})
	if perr != nil {
		return err
	}
	return err.WithDetail(detail)
}

// seal hands the secret to the job key through the keyring. It runs outside any transaction.
func (s *Service) seal(ctx context.Context, read scanRead, recipient, info []byte) ([]byte, error) {
	org := publicid.Format(publicid.Organisation, read.org)
	crd := publicid.Format(publicid.Credential, read.cred.ID)
	if read.cred.Kind != kindGitHubApp {
		res, err := s.keyring.SealForWorker(ctx, &keyringv1.SealForWorkerRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL,
			OrganisationId: org,
			Context:        crd,
			Ciphertext:     read.cred.Ciphertext,
			RecipientKey:   recipient,
			Info:           info,
		})
		if err != nil {
			return nil, err
		}
		return res.GetSealed(), nil
	}
	_, name, ok := strings.Cut(strings.TrimPrefix(read.repo.Url, "github.com/"), "/")
	if !ok {
		return nil, fmt.Errorf("repository: repository %s has a malformed URL", read.repo.ID)
	}
	res, err := s.keyring.SealGitHubAppToken(ctx, &keyringv1.SealGitHubAppTokenRequest{
		OrganisationId: org,
		Context:        crd,
		Ciphertext:     read.cred.Ciphertext,
		AppId:          read.cred.GithubAppID.Int64,
		InstallationId: read.cred.GithubInstallationID.Int64,
		Repositories:   []string{name},
		Permission:     keyringv1.GitHubPermission_GIT_HUB_PERMISSION_CONTENTS_READ,
		RecipientKey:   recipient,
		Info:           info,
	})
	if err != nil {
		return nil, err
	}
	return res.GetSealed(), nil
}

// inScope reports whether the project is the scope of the job of the lease. A call without a scope is not a job.
func inScope(ctx context.Context, projectID uuid.UUID) bool {
	scope, ok := broker.ScopeFromContext(ctx)
	return ok && scope.Project == projectID.String()
}

// refKey identifies a watched ref: a branch and a tag pattern of one text are different refs.
type refKey struct {
	kind ApplicationRefKind
	ref  string
}

// watchedRefs groups the sources of the repository by ref. A ref names its recorded tip only when
// every configured path of every application on it has a recorded state (scanner spec §5, D-1025).
func watchedRefs(ctx context.Context, q *Queries, repositoryID uuid.UUID) ([]*scannerv1.WatchedRef, error) {
	sources, err := q.ListScanSources(ctx, uuid.NullUUID{UUID: repositoryID, Valid: true})
	if err != nil {
		return nil, fmt.Errorf("repository: list sources: %w", err)
	}
	tips, err := q.ListRefTips(ctx, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("repository: list tips: %w", err)
	}
	states, err := q.ListPathStates(ctx, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("repository: list path states: %w", err)
	}
	tipOf := make(map[string]string, len(tips))
	for _, t := range tips {
		tipOf[t.Ref] = t.CommitSha
	}
	type stateKey struct {
		app  uuid.UUID
		ref  string
		path string
	}
	recorded := make(map[stateKey]bool, len(states))
	for _, st := range states {
		recorded[stateKey{st.ApplicationID, st.Ref, st.Path}] = true
	}

	var order []refKey
	paths := map[refKey][]string{}
	complete := map[refKey]bool{}
	for _, src := range sources {
		k := refKey{src.RefKind, src.Ref}
		if _, seen := complete[k]; !seen {
			order = append(order, k)
			complete[k] = true
		}
		for _, p := range src.Paths {
			paths[k] = append(paths[k], p)
			if !recorded[stateKey{src.ApplicationID, src.Ref, p}] {
				complete[k] = false
			}
		}
	}
	out := make([]*scannerv1.WatchedRef, 0, len(order))
	for _, k := range order {
		w := &scannerv1.WatchedRef{Paths: sortedUnique(paths[k])}
		if k.kind == ApplicationRefKindTAGPATTERN {
			w.Ref = &scannerv1.WatchedRef_TagPattern{TagPattern: k.ref}
		} else {
			w.Ref = &scannerv1.WatchedRef_Branch{Branch: k.ref}
		}
		if tip, ok := tipOf[k.ref]; ok && complete[k] {
			w.RecordedCommit = tip
		}
		out = append(out, w)
	}
	return out, nil
}

func sortedUnique(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return slices.Compact(out)
}
