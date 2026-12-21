package scanner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	_ "google.golang.org/genproto/googleapis/rpc/errdetails" // registers ErrorInfo for the decoder
	"google.golang.org/protobuf/types/known/timestamppb"

	scannerv1 "konfidence.cloud/api/konfidence/internalapi/scanner/v1"
	"konfidence.cloud/api/konfidence/internalapi/scanner/v1/scannerv1connect"
	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/controlplane/scanner/internal/credential"
	"konfidence.cloud/controlplane/scanner/internal/git"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/runtime"
)

const (
	githubHost         = "github.com"
	reasonGitHubRefuse = "GITHUB_REFUSED"
)

type handlers struct {
	core scannerv1connect.ScannerServiceClient
	git  *git.Client
	opts options
	log  *slog.Logger
}

func newHandlers(env runtime.Env, client *git.Client, o options) *handlers {
	return &handlers{
		core: scannerv1connect.NewScannerServiceClient(env.Core),
		git:  client,
		opts: o,
		log:  env.Logger,
	}
}

// scan reads one repository and reports the result. A failed scan goes into
// RecordScan and the handler returns nil, so the core slows the repository
// down and the jobs library does not retry (scanner spec §10). A lost lease
// cancels ctx, which kills git and its children (scanner spec §11).
func (h *handlers) scan(ctx context.Context, job jobs.Job[*jobsv1alpha1.ScanRepository]) error {
	repoID := job.Args.GetRepositoryId()
	log := h.log.With("job", job.ID, "repository", repoID)

	key, err := credential.NewJobKey()
	if err != nil {
		return fmt.Errorf("create the job key: %w", err)
	}
	res, err := h.core.GetScan(ctx, &scannerv1.GetScanRequest{RepositoryId: repoID, JobPublicKey: key.PublicKey()})
	if err != nil {
		if reasonOf(err) == reasonGitHubRefuse {
			// GetScan answered no scan_started_at, so the clock of this process stands in.
			return h.record(ctx, repoID, timestamppb.Now(), nil, &git.Error{Code: repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED}, log)
		}
		return fmt.Errorf("get the scan: %w", err)
	}

	refs, err := h.read(ctx, job.ID, key, res, log)
	if ctx.Err() != nil {
		// The job lost its lease or the process drains. This is no verdict on the repository.
		return context.Cause(ctx)
	}
	return h.record(ctx, repoID, res.GetScanStartedAt(), refs, err, log)
}

// record reports a success, or a failure with its code, and returns nil for a failure.
func (h *handlers) record(ctx context.Context, repoID string, started *timestamppb.Timestamp, refs []*scannerv1.RefResult, scanErr error, log *slog.Logger) error {
	req := &scannerv1.RecordScanRequest{RepositoryId: repoID, ScanStartedAt: started}
	if scanErr == nil {
		req.Result = &scannerv1.RecordScanRequest_Success{Success: &scannerv1.ScanSuccess{Refs: refs}}
	} else {
		var ge *git.Error
		if !errors.As(scanErr, &ge) {
			ge = &git.Error{Code: repositoryv1alpha1.ScanError_SCAN_ERROR_INTERNAL, Err: scanErr}
		}
		// The cause stays in the log; the UI gets the code (D-1037).
		log.Warn("the scan failed", "error_code", ge.Code.String(), "param", ge.Param, "error", scanErr)
		req.Result = &scannerv1.RecordScanRequest_Failure{Failure: &scannerv1.ScanFailure{Error: ge.Code, Param: ge.Param}}
	}
	if _, err := h.core.RecordScan(ctx, req); err != nil {
		return fmt.Errorf("record the scan: %w", err)
	}
	return nil
}

// read lists the refs and fetches only the tips that changed or have no recorded path states.
func (h *handlers) read(ctx context.Context, jobID string, key *credential.JobKey, res *scannerv1.GetScanResponse, log *slog.Logger) ([]*scannerv1.RefResult, error) {
	repoPath, ok := strings.CutPrefix(res.GetUrl(), githubHost+"/")
	if !ok || repoPath == "" {
		return nil, &git.Error{Code: repositoryv1alpha1.ScanError_SCAN_ERROR_INTERNAL, Err: errors.New("the repository is not on github.com")}
	}

	scan, err := h.git.NewScan()
	if err != nil {
		return nil, &git.Error{Code: repositoryv1alpha1.ScanError_SCAN_ERROR_INTERNAL, Err: err}
	}
	defer func() {
		if err := scan.Close(); err != nil {
			log.Warn("delete the scan directory", "error", err)
		}
	}()

	remote, closeRemote, err := h.remote(jobID, key, res, repoPath, scan.Dir())
	if err != nil {
		return nil, err
	}
	defer closeRemote()

	watched := res.GetRefs()
	refs := make([]git.Ref, len(watched))
	for i, w := range watched {
		refs[i] = git.Ref{Branch: w.GetBranch(), TagPattern: w.GetTagPattern()}
	}
	var tips []git.Tip
	if len(refs) > 0 {
		if tips, err = scan.List(ctx, remote, refs); err != nil {
			return nil, err
		}
	}

	// A ref without a recorded commit has a path without a state, so it needs the fetch.
	var fetch []string
	for i, tip := range tips {
		if watched[i].GetRecordedCommit() != tip.Commit && !slices.Contains(fetch, tip.Commit) {
			fetch = append(fetch, tip.Commit)
		}
	}
	if len(fetch) > 0 {
		if err := scan.Fetch(ctx, remote, fetch); err != nil {
			return nil, err
		}
	}

	results := make([]*scannerv1.RefResult, len(tips))
	for i, tip := range tips {
		r := &scannerv1.RefResult{MatchedRef: tip.MatchedRef, CommitSha: tip.Commit}
		if tip.Ref.Branch != "" {
			r.Ref = &scannerv1.RefResult_Branch{Branch: tip.Ref.Branch}
		} else {
			r.Ref = &scannerv1.RefResult_TagPattern{TagPattern: tip.Ref.TagPattern}
		}
		if watched[i].GetRecordedCommit() != tip.Commit {
			paths := watched[i].GetPaths()
			states, err := scan.PathStates(ctx, tip.Commit, paths)
			if err != nil {
				return nil, err
			}
			for _, p := range paths {
				r.Paths = append(r.Paths, &scannerv1.PathState{Path: p, ObjectId: states[p]})
			}
		}
		results[i] = r
	}
	return results, nil
}

// remote opens the sealed credential and sets up how git presents it. The
// secret stays in memory and never reaches an argument, a URL, or a log.
func (h *handlers) remote(jobID string, key *credential.JobKey, res *scannerv1.GetScanResponse, repoPath, dir string) (git.Remote, func(), error) {
	internal := func(err error) (git.Remote, func(), error) {
		return git.Remote{}, nil, &git.Error{Code: repositoryv1alpha1.ScanError_SCAN_ERROR_INTERNAL, Err: err}
	}
	kind := res.GetCredentialKind()
	remote := git.Remote{
		URL: "https://" + h.opts.httpsAddr + "/" + repoPath,
		CA:  h.opts.ca,
	}
	if kind == repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_UNSPECIFIED {
		return remote, func() {}, nil
	}

	secret, err := key.Open(jobID, res.GetSealedCredential())
	if err != nil {
		return internal(err)
	}
	defer clear(secret)

	var sess *credential.Session
	switch kind {
	case repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_SSH_KEY:
		host, port, err := net.SplitHostPort(h.opts.sshAddr)
		if err != nil {
			host, port = h.opts.sshAddr, ""
		}
		remote.URL = "ssh://" + h.opts.sshAddr + "/" + repoPath
		remote.CA = nil
		sess, err = credential.NewSSHKey(dir, secret, credential.SSHTarget{Host: host, Port: port, HostKeys: h.opts.hostKeys})
		if err != nil {
			return internal(err)
		}
	case repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_PERSONAL_ACCESS_TOKEN, repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_GITHUB_APP:
		sess, err = credential.NewToken(dir, secret)
		if err != nil {
			return internal(err)
		}
	default:
		return internal(fmt.Errorf("unknown credential kind %d", kind))
	}
	remote.Credentialed = true
	remote.Config, remote.Env = sess.GitConfig(), sess.Env()
	if kind == repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_SSH_KEY {
		// git.Client refuses a user in the URL, so the user of GitHub's SSH goes in through ssh.
		for i, e := range remote.Env {
			if strings.HasPrefix(e, "GIT_SSH_COMMAND=") {
				remote.Env[i] = e + " -o User=git"
			}
		}
	}
	return remote, sess.Close, nil
}

// reasonOf returns the reason of the ErrorInfo detail of a Connect error.
func reasonOf(err error) string {
	var cerr *connect.Error
	if !errors.As(err, &cerr) {
		return ""
	}
	for _, d := range cerr.Details() {
		v, derr := connectproto.UnmarshalErrorDetail(d)
		if derr != nil {
			continue
		}
		if info, ok := v.(interface{ GetReason() string }); ok {
			return info.GetReason()
		}
	}
	return ""
}
