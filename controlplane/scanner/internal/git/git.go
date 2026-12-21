// Package git runs the git binary for one scan, as scanner spec §6 states.
// It lists refs, fetches tips by commit ID without file contents, and reads the
// object IDs of the configured paths. It never checks out files.
package git

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
)

const (
	codeNoMatchingRef   = repositoryv1alpha1.ScanError_SCAN_ERROR_NO_MATCHING_REF
	codeLimitExceeded   = repositoryv1alpha1.ScanError_SCAN_ERROR_LIMIT_EXCEEDED
	codeUnsupportedPath = repositoryv1alpha1.ScanError_SCAN_ERROR_UNSUPPORTED_PATH
	codeCredential      = repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED
	codeNotFound        = repositoryv1alpha1.ScanError_SCAN_ERROR_REPOSITORY_NOT_FOUND
	codeInternal        = repositoryv1alpha1.ScanError_SCAN_ERROR_INTERNAL

	scanDirPrefix = "scan-"
	submoduleMode = "160000"
	maxStderr     = 16 << 10
)

// Error is a failed scan with the code and the parameter of RecordScan.
type Error struct {
	Code  repositoryv1alpha1.ScanError
	Param string // the ref, the setting of a limit, or the path
	Err   error
}

func (e *Error) Error() string {
	msg := e.Code.String()
	if e.Param != "" {
		msg += " (" + e.Param + ")"
	}
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// Remote is the repository of one scan and how to reach it.
type Remote struct {
	// URL is the canonical URL without credentials: https://, or ssh://.
	URL string
	// Credentialed tells that a credential is in place. Without one, a refusal
	// reads as a repository that does not exist or that the caller cannot see.
	Credentialed bool
	// CA verifies the server certificate of an https URL. Nil means the system roots.
	CA *x509.CertPool
	// Config and Env come from credential.Session and hold no secret.
	Config []string
	Env    []string
}

// Client creates scans below one work directory.
type Client struct {
	set Settings
}

// New prepares the work directory and deletes the leftovers of an earlier
// process (scanner spec §6). Call it once per process, before the first scan.
func New(set Settings) (*Client, error) {
	if set.WorkDir == "" {
		return nil, errors.New("the work directory is empty")
	}
	if err := os.MkdirAll(set.WorkDir, 0o700); err != nil {
		return nil, fmt.Errorf("create the work directory: %w", err)
	}
	entries, err := os.ReadDir(set.WorkDir)
	if err != nil {
		return nil, fmt.Errorf("read the work directory: %w", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), scanDirPrefix) {
			if err := os.RemoveAll(filepath.Join(set.WorkDir, e.Name())); err != nil {
				return nil, fmt.Errorf("delete a leftover scan directory: %w", err)
			}
		}
	}
	return &Client{set: set}, nil
}

// Scan is one scan directory. Close deletes it, also after a failure.
type Scan struct {
	c   *Client
	dir string

	mu    sync.Mutex
	proxy *proxy
}

// NewScan creates a new directory for one scan.
func (c *Client) NewScan() (*Scan, error) {
	dir, err := os.MkdirTemp(c.set.WorkDir, scanDirPrefix)
	if err != nil {
		return nil, fmt.Errorf("create the scan directory: %w", err)
	}
	return &Scan{c: c, dir: dir}, nil
}

// Dir is the scan directory. The credential session puts its pipe or socket here.
func (s *Scan) Dir() string { return s.dir }

func (s *Scan) repoDir() string { return filepath.Join(s.dir, "repo") }

// Close stops the proxy and deletes the scan directory.
func (s *Scan) Close() error {
	s.mu.Lock()
	p := s.proxy
	s.proxy = nil
	s.mu.Unlock()
	if p != nil {
		p.close()
	}
	return os.RemoveAll(s.dir)
}

// Fetch brings the trees of commits with depth 1 and without blobs. It never
// falls back to a deeper or a full fetch.
func (s *Scan) Fetch(ctx context.Context, remote Remote, commits []string) error {
	for _, c := range commits {
		if !isCommitID(c) {
			return &Error{Code: codeInternal, Err: errors.New("not a commit ID")}
		}
	}
	if _, err := s.run(ctx, remote, cmd{
		pre: []string{"init", "--quiet", s.repoDir()}, dir: s.dir, timeout: s.c.set.FetchTimeout, limit: LimitFetchTimeout,
		noURL: true,
	}); err != nil {
		return err
	}
	_, err := s.run(ctx, remote, cmd{
		pre:       []string{"fetch", "--quiet", "--depth", "1", "--filter=blob:none", "--no-recurse-submodules", "--no-tags", "--"},
		post:      commits,
		dir:       s.repoDir(),
		timeout:   s.c.set.FetchTimeout,
		limit:     LimitFetchTimeout,
		sizeDir:   s.repoDir(),
		sizeLimit: s.c.set.RepositorySize,
	})
	return err
}

// PathStates returns the Git object ID of each path at commit, or "" for a
// missing path. A path on or inside a submodule fails with UNSUPPORTED_PATH.
// Call it after Fetch. It fetches nothing.
func (s *Scan) PathStates(ctx context.Context, commit string, paths []string) (map[string]string, error) {
	if !isCommitID(commit) {
		return nil, &Error{Code: codeInternal, Err: errors.New("not a commit ID")}
	}
	type entry struct {
		mode, typ, oid string
		found          bool
	}
	cache := map[string]entry{}
	lookup := func(prefix string) (entry, error) {
		if e, ok := cache[prefix]; ok {
			return e, nil
		}
		out, err := s.run(ctx, Remote{}, cmd{
			pre: []string{"ls-tree", "-z", commit, "--", prefix}, dir: s.repoDir(), timeout: s.c.set.FetchTimeout, limit: LimitFetchTimeout,
			noURL: true, noLazyFetch: true, pathParam: prefix,
		})
		if err != nil {
			return entry{}, err
		}
		var e entry
		for rec := range strings.SplitSeq(string(out), "\x00") {
			meta, name, ok := strings.Cut(rec, "\t")
			f := strings.Fields(meta)
			if ok && len(f) == 3 && name == prefix {
				e = entry{mode: f[0], typ: f[1], oid: f[2], found: true}
			}
		}
		cache[prefix] = e
		return e, nil
	}

	states := make(map[string]string, len(paths))
	for _, p := range paths {
		clean := path.Clean(strings.TrimPrefix(p, "./"))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			return nil, &Error{Code: codeInternal, Param: p, Err: errors.New("the path leaves the repository")}
		}
		parts := strings.Split(clean, "/")
		states[p] = ""
		for i := range parts {
			e, err := lookup(strings.Join(parts[:i+1], "/"))
			if err != nil {
				return nil, err
			}
			if !e.found {
				break
			}
			if e.mode == submoduleMode {
				return nil, &Error{Code: codeUnsupportedPath, Param: p}
			}
			if i == len(parts)-1 {
				states[p] = e.oid
			} else if e.typ != "tree" {
				break
			}
		}
	}
	return states, nil
}

// cmd is one git invocation. The URL of the remote goes between pre and post.
type cmd struct {
	pre, post []string
	noURL     bool
	dir       string
	timeout   time.Duration
	limit     string // setting that a timeout names

	sizeDir     string
	sizeLimit   int64
	listMax     int64 // caps stdout when above zero
	noLazyFetch bool
	pathParam   string // path that a failure of the command names
}

func (s *Scan) env(remote Remote, c cmd) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + s.dir,
		"XDG_CONFIG_HOME=" + filepath.Join(s.dir, "xdg"),
		"LC_ALL=C",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_LITERAL_PATHSPECS=1",
		"GIT_ALLOW_PROTOCOL=https:ssh:http",
	}
	if c.noLazyFetch {
		env = append(env, "GIT_NO_LAZY_FETCH=1")
	}
	return append(env, remote.Env...)
}

func (s *Scan) run(ctx context.Context, remote Remote, c cmd) ([]byte, error) {
	args := []string{
		"-c", "core.hooksPath=/dev/null",
		"-c", "protocol.version=2",
		// "false" refuses every redirect, so none leads to another host.
		"-c", "http.followRedirects=false",
		"-c", "fetch.recurseSubmodules=false",
		"-c", "submodule.recurse=false",
		"-c", "core.fsmonitor=false",
		"-c", "gc.auto=0",
	}
	args = append(args, remote.Config...)
	args = append(args, c.pre...)
	if !c.noURL {
		u, err := s.endpoint(remote)
		if err != nil {
			return nil, err
		}
		args = append(args, u)
	}
	args = append(args, c.post...)

	cctx, cancelTimeout := context.WithTimeout(ctx, c.timeout)
	defer cancelTimeout()
	cctx, cancelSize := context.WithCancel(cctx)
	defer cancelSize()

	cm := exec.CommandContext(cctx, "git", args...)
	cm.Dir = c.dir
	cm.Env = s.env(remote, c)
	// A process group lets the kill reach the helper, ssh, and every other child.
	cm.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cm.Cancel = func() error {
		return syscall.Kill(-cm.Process.Pid, syscall.SIGKILL)
	}
	cm.WaitDelay = 2 * time.Second
	var stdout bytes.Buffer
	var capped *cappedWriter
	stderr := &cappedBuffer{limit: maxStderr}
	cm.Stdout, cm.Stderr = &stdout, stderr
	if c.listMax > 0 {
		capped = &cappedWriter{limit: c.listMax, cancel: cancelSize}
		cm.Stdout = capped
	}

	var w *sizeWatch
	if c.sizeDir != "" {
		w = watchSize(cctx, c.sizeDir, c.sizeLimit, cancelSize)
	}
	err := cm.Run()
	if w != nil {
		w.stop()
	}
	// A fetch that ends between two polls still counts against the limit.
	if err == nil && c.sizeDir != "" && c.sizeLimit > 0 && dirSize(c.sizeDir) > c.sizeLimit {
		return nil, &Error{Code: codeLimitExceeded, Param: LimitRepositorySize}
	}
	if capped != nil && capped.exceeded.Load() {
		return nil, &Error{Code: codeLimitExceeded, Param: LimitListSize}
	}
	if err == nil {
		if capped != nil {
			return capped.buf.Bytes(), nil
		}
		return stdout.Bytes(), nil
	}
	switch {
	case w != nil && w.exceeded.Load():
		return nil, &Error{Code: codeLimitExceeded, Param: LimitRepositorySize}
	case ctx.Err() != nil:
		// The job lost its lease or the process stops. This is no verdict on the repository.
		return nil, ctx.Err()
	case errors.Is(cctx.Err(), context.DeadlineExceeded):
		return nil, &Error{Code: codeLimitExceeded, Param: c.limit}
	}
	return nil, classify(stderr.String(), remote, c, err)
}

// classify maps the message of git to a code. It never copies the command line.
func classify(stderr string, remote Remote, c cmd, runErr error) error {
	msg := strings.ToLower(stderr)
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(msg, s) {
				return true
			}
		}
		return false
	}
	first := firstLine(stderr)
	cause := fmt.Errorf("git %s: %s", firstWord(c.pre), first)
	if first == "" {
		cause = fmt.Errorf("git %s: %w", firstWord(c.pre), runErr)
	}
	switch {
	case c.pathParam != "" && has("bad object", "missing", "could not read", "unable to read", "not a valid object", "not a tree"):
		return &Error{Code: codeUnsupportedPath, Param: c.pathParam, Err: cause}
	case has("repository not found", "returned error: 404", "does not appear to be a git repository"):
		return &Error{Code: codeNotFound, Err: cause}
	case has("authentication failed", "returned error: 401", "returned error: 403", "permission denied",
		"could not read username", "could not read password", "terminal prompts disabled", "invalid username or password"):
		if !remote.Credentialed {
			return &Error{Code: codeNotFound, Err: cause}
		}
		return &Error{Code: codeCredential, Err: cause}
	}
	return &Error{Code: codeInternal, Err: cause}
}

func firstLine(s string) string {
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

func firstWord(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

type cappedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (b *cappedBuffer) String() string { return b.buf.String() }

// endpoint returns the URL that git gets. For an https remote with its own CA
// it is a loopback address of a proxy that verifies the server against the CA,
// because git reads a CA from a file and a CertPool cannot be written to one.
func (s *Scan) endpoint(remote Remote) (string, error) {
	u, err := url.Parse(remote.URL)
	if err != nil || u.Host == "" || u.User != nil {
		return "", &Error{Code: codeInternal, Err: errors.New("the repository URL is not valid")}
	}
	switch u.Scheme {
	case "ssh":
		return remote.URL, nil
	case "https":
	default:
		return "", &Error{Code: codeInternal, Err: errors.New("the repository URL has no supported scheme")}
	}
	if remote.CA == nil {
		return remote.URL, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proxy == nil {
		p, err := startProxy(u, remote.CA)
		if err != nil {
			return "", &Error{Code: codeInternal, Err: err}
		}
		s.proxy = p
	} else if s.proxy.target.Host != u.Host {
		return "", &Error{Code: codeInternal, Err: errors.New("one scan reads one host")}
	}
	local := *u
	local.Scheme, local.Host = "http", s.proxy.addr
	return local.String(), nil
}

type proxy struct {
	target *url.URL
	addr   string
	srv    *http.Server
	done   chan struct{}
}

func startProxy(target *url.URL, ca *x509.CertPool) (*proxy, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for the proxy: %w", err)
	}
	base := &url.URL{Scheme: "https", Host: target.Host}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: ca, MinVersion: tls.VersionTLS12}
	rp := &httputil.ReverseProxy{
		Rewrite:   func(r *httputil.ProxyRequest) { r.SetURL(base) },
		Transport: tr,
	}
	p := &proxy{target: target, addr: ln.Addr().String(), srv: &http.Server{Handler: rp}, done: make(chan struct{})}
	go func() {
		defer close(p.done)
		_ = p.srv.Serve(ln)
	}()
	return p, nil
}

func (p *proxy) close() {
	_ = p.srv.Close()
	<-p.done
}
