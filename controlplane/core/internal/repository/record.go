package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	scannerv1 "konfidence.cloud/api/konfidence/internalapi/scanner/v1"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/project"
	"konfidence.cloud/controlplane/core/internal/release"
)

// maxErrorParam is the limit of last_error_param (repository spec §4).
const maxErrorParam = 1024

// RecordScan stores the result of a scan, starts a build for each changed application,
// and completes the job in the same transaction (scanner spec §7, D-555).
func (s *Service) RecordScan(ctx context.Context, req *scannerv1.RecordScanRequest) (*scannerv1.RecordScanResponse, error) {
	id, err := uuid.Parse(req.GetRepositoryId())
	if err != nil {
		return nil, errInvalid("repository_id", "repository_id is invalid")
	}
	if !req.GetScanStartedAt().IsValid() {
		return nil, errInvalid("scan_started_at", "scan_started_at is required")
	}
	if err := checkScanLease(ctx, id); err != nil {
		return nil, err
	}
	started := pgtype.Timestamptz{Time: req.GetScanStartedAt().AsTime(), Valid: true}
	var failure *scannerv1.ScanFailure
	var success *scannerv1.ScanSuccess
	switch r := req.GetResult().(type) {
	case *scannerv1.RecordScanRequest_Success:
		success = r.Success
	case *scannerv1.RecordScanRequest_Failure:
		failure = r.Failure
		if _, ok := scanErrorOfProto(failure.GetError()); !ok {
			return nil, errInvalid("failure.error", "error is required")
		}
	default:
		return nil, errInvalid("result", "result is required")
	}

	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		q := New(tx)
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
		// An older or repeated result changes nothing and still finishes the job (D-1036).
		if repo.ScanStartedAt.Valid && !repo.ScanStartedAt.Time.Before(started.Time) {
			return s.broker.Finish(ctx, tx)
		}
		if failure != nil {
			return s.recordFailure(ctx, tx, id, started, failure)
		}
		return s.recordSuccess(ctx, tx, repo, started, success)
	})
	if err != nil {
		return nil, err
	}
	return &scannerv1.RecordScanResponse{}, nil
}

func (s *Service) recordFailure(ctx context.Context, tx db.Tx, id uuid.UUID, started pgtype.Timestamptz, f *scannerv1.ScanFailure) error {
	code, _ := scanErrorOfProto(f.GetError())
	param := f.GetParam()
	if len(param) > maxErrorParam {
		param = strings.ToValidUTF8(param[:maxErrorParam], "")
	}
	_, err := New(tx).RecordScanFailure(ctx, RecordScanFailureParams{
		StartedAt:      started,
		LastError:      NullRepositoryScanError{RepositoryScanError: code, Valid: true},
		LastErrorParam: pgtype.Text{String: param, Valid: param != "" && utf8.ValidString(param)},
		ID:             id,
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("repository: record failure: %w", err)
	}
	return s.broker.Finish(ctx, tx)
}

// stateKey names one configured path of one application at one ref.
type stateKey struct {
	app  uuid.UUID
	ref  string
	path string
}

func (s *Service) recordSuccess(ctx context.Context, tx db.Tx, repo GetScanRepositoryRow, started pgtype.Timestamptz, res *scannerv1.ScanSuccess) error {
	q := New(tx)
	sources, err := q.ListScanSources(ctx, uuid.NullUUID{UUID: repo.ID, Valid: true})
	if err != nil {
		return fmt.Errorf("repository: list sources: %w", err)
	}
	results, err := validateResult(sources, res)
	if err != nil {
		return err
	}
	// The update locks the row, so two results of one repository meet in order.
	if _, err := q.RecordScanSuccess(ctx, RecordScanSuccessParams{StartedAt: started, IntervalSeconds: scanInterval.Seconds(), ID: repo.ID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s.broker.Finish(ctx, tx)
		}
		return fmt.Errorf("repository: record success: %w", err)
	}
	if err := q.DeleteStaleRefTips(ctx, repo.ID); err != nil {
		return fmt.Errorf("repository: delete stale tips: %w", err)
	}
	if err := q.DeleteStalePathStates(ctx, repo.ID); err != nil {
		return fmt.Errorf("repository: delete stale path states: %w", err)
	}
	recorded, err := q.ListPathStates(ctx, repo.ID)
	if err != nil {
		return fmt.Errorf("repository: list path states: %w", err)
	}
	old := make(map[stateKey]ListPathStatesRow, len(recorded))
	for _, r := range recorded {
		old[stateKey{r.ApplicationID, r.Ref, r.Path}] = r
	}

	tips := UpsertRefTipsParams{RepositoryID: repo.ID}
	states := UpsertPathStatesParams{RepositoryID: repo.ID}
	seen := map[stateKey]bool{}
	var changed []uuid.UUID
	isChanged := map[uuid.UUID]bool{}
	for _, rr := range results {
		tips.Refs = append(tips.Refs, rr.ref.ref)
		tips.MatchedRefs = append(tips.MatchedRefs, rr.matched)
		tips.CommitShas = append(tips.CommitShas, rr.sha)
		for _, src := range sources {
			if (refKey{src.RefKind, src.Ref}) != rr.ref {
				continue
			}
			for _, p := range src.Paths {
				obj, ok := rr.paths[p]
				k := stateKey{src.ApplicationID, src.Ref, p}
				if !ok || seen[k] {
					continue
				}
				seen[k] = true
				states.ApplicationIds = append(states.ApplicationIds, src.ApplicationID)
				states.Refs = append(states.Refs, src.Ref)
				states.Paths = append(states.Paths, p)
				states.ObjectIds = append(states.ObjectIds, obj)
				states.Missing = append(states.Missing, obj == "")
				states.CommitShas = append(states.CommitShas, rr.sha)
				prev, had := old[k]
				if had && prev.ObjectID.Valid == (obj != "") && prev.ObjectID.String == obj {
					continue
				}
				if !isChanged[src.ApplicationID] {
					isChanged[src.ApplicationID] = true
					changed = append(changed, src.ApplicationID)
				}
			}
		}
	}
	if len(tips.Refs) > 0 {
		if err := q.UpsertRefTips(ctx, tips); err != nil {
			return fmt.Errorf("repository: store tips: %w", err)
		}
	}
	if len(states.Paths) > 0 {
		if err := q.UpsertPathStates(ctx, states); err != nil {
			return fmt.Errorf("repository: store path states: %w", err)
		}
	}
	if len(changed) > 0 {
		if err := s.startBuilds(ctx, tx, repo, changed); err != nil {
			return err
		}
	}
	return s.broker.Finish(ctx, tx)
}

// startBuilds starts one build for each changed application whose every source has a recorded tip.
// An application that waits for another repository gets its build with that repository's first scan.
func (s *Service) startBuilds(ctx context.Context, tx db.Tx, repo GetScanRepositoryRow, apps []uuid.UUID) error {
	org, err := project.OrganisationOf(ctx, tx, repo.ProjectID)
	if err != nil {
		return fmt.Errorf("repository: organisation of project: %w", err)
	}
	q := New(tx)
	sources, err := q.ListApplicationSources(ctx, apps)
	if err != nil {
		return fmt.Errorf("repository: list application sources: %w", err)
	}
	// refOf names one ref of one repository: a source, and the key of its tip.
	type refOf struct {
		repo uuid.UUID
		ref  string
	}
	sourcesOf := map[uuid.UUID][]refOf{}
	var repoIDs []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for _, src := range sources {
		rid := src.RepositoryID.UUID
		sourcesOf[src.ApplicationID] = append(sourcesOf[src.ApplicationID], refOf{rid, src.Ref})
		if !seen[rid] {
			seen[rid] = true
			repoIDs = append(repoIDs, rid)
		}
	}

	type tip struct{ matched, sha string }
	tips, err := q.ListRefTipsOfRepositories(ctx, repoIDs)
	if err != nil {
		return fmt.Errorf("repository: list tips: %w", err)
	}
	tipOf := map[refOf]tip{}
	for _, t := range tips {
		tipOf[refOf{t.RepositoryID, t.Ref}] = tip{t.MatchedRef, t.CommitSha}
	}

	for _, app := range apps {
		var commits []release.Commit
		ready := len(sourcesOf[app]) > 0
		for _, src := range sourcesOf[app] {
			t, ok := tipOf[src]
			if !ok {
				ready = false
				break
			}
			commits = append(commits, release.Commit{Repository: src.repo, Ref: t.matched, SHA: t.sha})
		}
		if !ready {
			continue
		}
		if _, err := release.NewReleases(s.broker).StartBuild(ctx, tx, release.StartBuild{
			Organisation: org,
			Project:      repo.ProjectID,
			Application:  app,
			Commits:      commits,
			Trigger:      release.TriggerScan,
		}); err != nil {
			return fmt.Errorf("repository: start build: %w", err)
		}
	}
	return nil
}

// refResult is a validated RefResult. A path with an empty object ID is missing.
type refResult struct {
	ref     refKey
	matched string
	sha     string
	paths   map[string]string
}

// validateResult refuses a ref or a path that GetScan did not name, and a ref without a commit.
func validateResult(sources []ListScanSourcesRow, res *scannerv1.ScanSuccess) ([]refResult, error) {
	watched := map[refKey]map[string]bool{}
	for _, src := range sources {
		k := refKey{src.RefKind, src.Ref}
		if watched[k] == nil {
			watched[k] = map[string]bool{}
		}
		for _, p := range src.Paths {
			watched[k][p] = true
		}
	}
	seen := map[refKey]bool{}
	out := make([]refResult, 0, len(res.GetRefs()))
	for _, r := range res.GetRefs() {
		var k refKey
		switch ref := r.GetRef().(type) {
		case *scannerv1.RefResult_Branch:
			k = refKey{ApplicationRefKindBRANCH, ref.Branch}
		case *scannerv1.RefResult_TagPattern:
			k = refKey{ApplicationRefKindTAGPATTERN, ref.TagPattern}
		default:
			return nil, errInvalid("success.refs", "a ref is required")
		}
		allowed, ok := watched[k]
		if !ok || seen[k] {
			return nil, errInvalid("success.refs", "the ref is not one that the scan watches, or comes twice")
		}
		seen[k] = true
		if r.GetMatchedRef() == "" || r.GetCommitSha() == "" {
			return nil, errInvalid("success.refs", "matched_ref and commit_sha are required")
		}
		rr := refResult{ref: k, matched: r.GetMatchedRef(), sha: r.GetCommitSha(), paths: map[string]string{}}
		for _, p := range r.GetPaths() {
			if !allowed[p.GetPath()] {
				return nil, errInvalid("success.refs.paths", "the path is not one that the scan watches")
			}
			rr.paths[p.GetPath()] = p.GetObjectId()
		}
		out = append(out, rr)
	}
	return out, nil
}

func scanErrorOfProto(e repositoryv1alpha1.ScanError) (RepositoryScanError, bool) {
	switch e {
	case repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED:
		return RepositoryScanErrorCREDENTIALREFUSED, true
	case repositoryv1alpha1.ScanError_SCAN_ERROR_REPOSITORY_NOT_FOUND:
		return RepositoryScanErrorREPOSITORYNOTFOUND, true
	case repositoryv1alpha1.ScanError_SCAN_ERROR_NO_MATCHING_REF:
		return RepositoryScanErrorNOMATCHINGREF, true
	case repositoryv1alpha1.ScanError_SCAN_ERROR_LIMIT_EXCEEDED:
		return RepositoryScanErrorLIMITEXCEEDED, true
	case repositoryv1alpha1.ScanError_SCAN_ERROR_UNSUPPORTED_PATH:
		return RepositoryScanErrorUNSUPPORTEDPATH, true
	case repositoryv1alpha1.ScanError_SCAN_ERROR_INTERNAL:
		return RepositoryScanErrorINTERNAL, true
	}
	return "", false
}
