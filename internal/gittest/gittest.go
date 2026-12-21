// Package gittest serves Git repositories over HTTPS and SSH inside a test process (D-1022).
package gittest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// Server holds the repositories of one test and serves them over HTTPS and SSH.
type Server struct {
	tb   testing.TB
	root string

	mu      sync.Mutex
	token   string
	sshKeys []ssh.PublicKey

	ca      *x509.CertPool
	httpsLn net.Listener
	sshLn   net.Listener
	hostKey ssh.Signer
}

// Repo is one bare repository of a Server.
type Repo struct {
	s   *Server
	dir string
	mu  sync.Mutex
}

// New starts both listeners on the loopback interface and stops them when the test ends.
func New(tb testing.TB) *Server {
	tb.Helper()
	s := &Server{tb: tb, root: tb.TempDir()}
	s.startHTTPS()
	s.startSSH()
	return s
}

// Repo returns the repository owner/name and creates it empty on first use.
func (s *Server) Repo(owner, name string) *Repo {
	s.tb.Helper()
	dir := filepath.Join(s.root, owner, name+".git")
	if _, err := os.Stat(dir); err == nil {
		return &Repo{s: s, dir: dir}
	}
	r := &Repo{s: s, dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.tb.Fatalf("gittest: %v", err)
	}
	r.git(nil, "init", "--bare", "--initial-branch=main", dir)
	for k, v := range map[string]string{
		"uploadpack.allowFilter":        "true",
		"uploadpack.allowAnySHA1InWant": "true",
		"protocol.version":              "2",
	} {
		r.git(nil, "config", k, v)
	}
	return r
}

// RequireToken makes HTTPS answer 401 unless the Basic password is token.
func (s *Server) RequireToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = token
}

// RequireSSHKey lets SSH accept key. Once any key is required, only required keys pass.
func (s *Server) RequireSSHKey(key ssh.PublicKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sshKeys = append(s.sshKeys, key)
}

// HTTPSAddr is host:port of the HTTPS listener.
func (s *Server) HTTPSAddr() string { return s.httpsLn.Addr().String() }

// SSHAddr is host:port of the SSH listener.
func (s *Server) SSHAddr() string { return s.sshLn.Addr().String() }

// CA is the pool that verifies the HTTPS certificate.
func (s *Server) CA() *x509.CertPool { return s.ca }

// HostKey is the public host key of the SSH listener.
func (s *Server) HostKey() ssh.PublicKey { return s.hostKey.PublicKey() }

// Commit replaces the whole tree with files, commits it to main, and returns the commit ID.
func (r *Repo) Commit(files map[string]string, msg string) string {
	r.s.tb.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()

	tree := r.s.tb.TempDir()
	for name, content := range files {
		p := filepath.Join(tree, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			r.s.tb.Fatalf("gittest: %v", err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			r.s.tb.Fatalf("gittest: %v", err)
		}
	}
	// A private index, so that the new tree owes nothing to the old one.
	env := []string{"GIT_WORK_TREE=" + tree, "GIT_INDEX_FILE=" + filepath.Join(r.s.tb.TempDir(), "index")}
	r.git(env, "add", "-A", "--", ".")
	treeID := strings.TrimSpace(r.git(env, "write-tree"))
	args := []string{"commit-tree", treeID, "-m", msg}
	if parent, err := r.run(nil, "rev-parse", "--verify", "-q", "refs/heads/main"); err == nil {
		args = append(args, "-p", strings.TrimSpace(parent))
	}
	sha := strings.TrimSpace(r.git(nil, args...))
	r.git(nil, "update-ref", "refs/heads/main", sha)
	return sha
}

// Tag points the lightweight tag name at sha.
func (r *Repo) Tag(name, sha string) {
	r.s.tb.Helper()
	r.git(nil, "update-ref", "refs/tags/"+name, sha)
}

// ForcePush moves main to sha, also when that drops commits.
func (r *Repo) ForcePush(sha string) {
	r.s.tb.Helper()
	r.git(nil, "update-ref", "refs/heads/main", sha)
}

func (r *Repo) git(env []string, args ...string) string {
	r.s.tb.Helper()
	out, err := r.run(env, args...)
	if err != nil {
		r.s.tb.Fatalf("gittest: git %s: %v", strings.Join(args, " "), err)
	}
	return out
}

func (r *Repo) run(env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Env = append(gitEnv(), "GIT_DIR="+r.dir)
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", &runError{err: err, stderr: stderr.String()}
	}
	return stdout.String(), nil
}

type runError struct {
	err    error
	stderr string
}

func (e *runError) Error() string { return e.err.Error() + ": " + strings.TrimSpace(e.stderr) }

// gitEnv ignores the configuration of the machine and fixes author and committer.
func gitEnv() []string {
	return append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=gittest", "GIT_AUTHOR_EMAIL=gittest@example.invalid",
		"GIT_COMMITTER_NAME=gittest", "GIT_COMMITTER_EMAIL=gittest@example.invalid",
	)
}

// resolve maps a request path such as /owner/name, /owner/name.git or 'owner/name.git' to a repository directory.
func (s *Server) resolve(p string) (dir, rest string, ok bool) {
	parts := strings.SplitN(strings.Trim(p, "/'"), "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[0] == ".." || parts[1] == "" || parts[1] == ".." {
		return "", "", false
	}
	name := strings.TrimSuffix(strings.TrimSuffix(parts[1], "'"), ".git")
	dir = filepath.Join(s.root, parts[0], name+".git")
	if _, err := os.Stat(dir); err != nil {
		return "", "", false
	}
	if len(parts) == 3 {
		rest = parts[2]
	}
	return dir, rest, true
}

var _ http.Handler = (*httpHandler)(nil)

func newCertificate(tb testing.TB) (*x509.CertPool, tls.Certificate) {
	tb.Helper()
	caPub, caKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		tb.Fatalf("gittest: %v", err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "gittest ca"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, caPub, caKey)
	if err != nil {
		tb.Fatalf("gittest: %v", err)
	}
	caCert, _ := x509.ParseCertificate(caDER)
	pool := x509.NewCertPool()
	pool.AddCert(caCert)

	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		tb.Fatalf("gittest: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "gittest"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames: []string{"localhost", "github.com"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, pub, caKey)
	if err != nil {
		tb.Fatalf("gittest: %v", err)
	}
	return pool, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
