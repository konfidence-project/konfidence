package scanner_test

import (
	"context"
	"crypto/ed25519"
	"crypto/hpke"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gbytes"
	"golang.org/x/crypto/ssh"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	scannerv1 "konfidence.cloud/api/konfidence/internalapi/scanner/v1"
	"konfidence.cloud/api/konfidence/internalapi/scanner/v1/scannerv1connect"
	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/controlplane/scanner"
	"konfidence.cloud/internal/gittest"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/jobs/catalog"
	"konfidence.cloud/internal/runtime/runtimetest"
)

const (
	northwind         = "org_01ma1njnr0fb7vv94ka4ch20g4"
	northwindShop     = "prj_01ma1q2w30fb7vv94ka4ch20g4"
	checkoutAPIRepo   = "rep_01ma1s4k70fb7vv94ka4ch20g4"
	monorepoRepo      = "rep_01ma1s6m20fb7vv94ka4ch20g4"
	checkoutAPIChart  = "charts/checkout-api"
	monorepoChart     = "charts/platform"
	scanResultTimeout = time.Minute

	// sizeLimit is far above a repository with one chart, and far below the
	// folders of a monorepo with thousands of files, even without file contents.
	sizeLimit = 64 * 1024
)

var (
	// personalAccessToken is the token that northwind stores for checkout-api.
	personalAccessToken = []byte("github_pat_11NORTHWIND0checkoutapi0scan0read2026")
	// installationToken is what GitHub issues for the App of northwind, for one job.
	installationToken = []byte("ghs_northwindInstallation0checkoutapi0contents2026")
)

var _ = Describe("Scanning a repository", func() {
	var (
		git     *gittest.Server
		core    *runtimetest.Core
		scans   *fakeScannerService
		workDir string
	)

	BeforeEach(func() {
		// No scan may read the Git configuration of the person who runs the tests.
		GinkgoT().Setenv("HOME", GinkgoT().TempDir())
		GinkgoT().Setenv("XDG_CONFIG_HOME", GinkgoT().TempDir())
		workDir = GinkgoT().TempDir()
		git = gittest.New(GinkgoTB())
		core = runtimetest.NewCore(GinkgoTB())
		scans = newFakeScannerService()
		scannerv1connect.RegisterScannerServiceHandler(core.Server(), scans)
	})

	It("reports a repository above the size limit as failed with the name of the limit, and goes on to scan the next repository", func(ctx SpecContext) {
		huge := git.Repo("northwind", "platform-monorepo")
		huge.Commit(monorepoFiles(5000), "add the generated manifests of every service")
		small := git.Repo("northwind", "checkout-api")
		tip := small.Commit(map[string]string{checkoutAPIChart + "/Chart.yaml": chartYAML("1.4.2")}, "release checkout-api 1.4.2")
		scans.serve(monorepoRepo, publicRepository("github.com/northwind/platform-monorepo", monorepoChart))
		scans.serve(checkoutAPIRepo, publicRepository("github.com/northwind/checkout-api", checkoutAPIChart))
		cfg := scannerConfig(workDir)
		cfg.Concurrency = 1 // the scan of checkout-api waits for the failed one
		cfg.Limits.RepositorySize = sizeLimit
		startScanner(ctx, core, cfg, git, git.HostKey())

		enqueueScan(core, monorepoRepo)
		enqueueScan(core, checkoutAPIRepo)

		failed := scans.awaitResult(monorepoRepo)
		Expect(failed.GetSuccess()).To(BeNil())
		Expect(failed.GetFailure().GetError()).To(Equal(repositoryv1alpha1.ScanError_SCAN_ERROR_LIMIT_EXCEEDED))
		Expect(failed.GetFailure().GetParam()).To(ContainSubstring("repositorySize"))
		expectRead(scans.awaitResult(checkoutAPIRepo), tip, checkoutAPIChart)
	})

	It("reads a repository with the installation token of a GitHub App", func(ctx SpecContext) {
		git.RequireToken(string(installationToken))
		tip := git.Repo("northwind", "checkout-api").Commit(map[string]string{checkoutAPIChart + "/Chart.yaml": chartYAML("1.4.2")}, "release checkout-api 1.4.2")
		scans.serve(checkoutAPIRepo, privateRepository(repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_GITHUB_APP, installationToken))
		startScanner(ctx, core, scannerConfig(workDir), git, git.HostKey())

		enqueueScan(core, checkoutAPIRepo)

		expectRead(scans.awaitResult(checkoutAPIRepo), tip, checkoutAPIChart)
	})

	Context("with an SSH key credential", func() {
		var deployKey sshKey

		BeforeEach(func() {
			deployKey = newSSHKey()
			git.RequireSSHKey(deployKey.public)
		})

		It("reads the repository over SSH", func(ctx SpecContext) {
			tip := git.Repo("northwind", "checkout-api").Commit(map[string]string{checkoutAPIChart + "/Chart.yaml": chartYAML("1.4.2")}, "release checkout-api 1.4.2")
			scans.serve(checkoutAPIRepo, privateRepository(repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_SSH_KEY, deployKey.private))
			startScanner(ctx, core, scannerConfig(workDir), git, git.HostKey())

			enqueueScan(core, checkoutAPIRepo)

			expectRead(scans.awaitResult(checkoutAPIRepo), tip, checkoutAPIChart)
		})

		It("fails the scan when the server shows a host key that Konfidence does not ship", func(ctx SpecContext) {
			git.Repo("northwind", "checkout-api").Commit(map[string]string{checkoutAPIChart + "/Chart.yaml": chartYAML("1.4.2")}, "release checkout-api 1.4.2")
			scans.serve(checkoutAPIRepo, privateRepository(repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_SSH_KEY, deployKey.private))
			impostor := newSSHKey() // the only host key the scanner accepts; the server shows another
			startScanner(ctx, core, scannerConfig(workDir), git, impostor.public)

			enqueueScan(core, checkoutAPIRepo)

			result := scans.awaitResult(checkoutAPIRepo)
			Expect(result.GetSuccess()).To(BeNil())
			Expect(result.GetFailure()).NotTo(BeNil())
		})
	})

	DescribeTable("keeps the secret of the credential out of the log, the arguments of git, and the scan directory",
		func(ctx SpecContext, kind repositoryv1alpha1.CredentialKind) {
			credential, leak := secretFor(git, kind)
			tip := git.Repo("northwind", "checkout-api").Commit(map[string]string{checkoutAPIChart + "/Chart.yaml": chartYAML("1.4.2")}, "release checkout-api 1.4.2")
			scans.serve(checkoutAPIRepo, privateRepository(kind, credential))
			spy := spyOnGit(workDir)
			log := startScanner(ctx, core, scannerConfig(workDir), git, git.HostKey())

			enqueueScan(core, checkoutAPIRepo)

			expectRead(scans.awaitResult(checkoutAPIRepo), tip, checkoutAPIChart)
			Expect(spy.arguments()).NotTo(BeEmpty(), "the scan ran no git through PATH, so nothing was observed")
			Expect(string(log.Contents())).NotTo(ContainSubstring(leak))
			Expect(spy.arguments()).NotTo(ContainSubstring(leak))
			Expect(spy.files()).NotTo(ContainSubstring(leak))
		},
		Entry("a Personal Access Token", repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_PERSONAL_ACCESS_TOKEN),
		Entry("the installation token of a GitHub App", repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_GITHUB_APP),
		Entry("an SSH key", repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_SSH_KEY),
	)
})

// secretFor makes the Git server accept a credential of the kind. It returns
// the secret that the core seals, and the text whose appearance is a leak.
func secretFor(git *gittest.Server, kind repositoryv1alpha1.CredentialKind) (credential []byte, leak string) {
	GinkgoHelper()
	switch kind {
	case repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_SSH_KEY:
		key := newSSHKey()
		git.RequireSSHKey(key.public)
		return key.private, key.leak()
	case repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_GITHUB_APP:
		git.RequireToken(string(installationToken))
		return installationToken, string(installationToken)
	default:
		git.RequireToken(string(personalAccessToken))
		return personalAccessToken, string(personalAccessToken)
	}
}

// fakeScannerService plays ScannerService of the core for one repository per
// ID. It seals the secret to the job key as the keyring does (keyring spec
// §6.5, D-1033) and keeps every reported result.
type fakeScannerService struct {
	mu      sync.Mutex
	repos   map[string]watchedRepository
	results map[string][]*scannerv1.RecordScanRequest
}

type watchedRepository struct {
	url    string
	paths  []string
	kind   repositoryv1alpha1.CredentialKind
	secret []byte
}

func newFakeScannerService() *fakeScannerService {
	return &fakeScannerService{
		repos:   make(map[string]watchedRepository),
		results: make(map[string][]*scannerv1.RecordScanRequest),
	}
}

func publicRepository(url string, paths ...string) watchedRepository {
	return watchedRepository{url: url, paths: paths, kind: repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_UNSPECIFIED}
}

func privateRepository(kind repositoryv1alpha1.CredentialKind, secret []byte) watchedRepository {
	return watchedRepository{url: "github.com/northwind/checkout-api", paths: []string{checkoutAPIChart}, kind: kind, secret: secret}
}

func (f *fakeScannerService) serve(id string, r watchedRepository) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.repos[id] = r
}

func (f *fakeScannerService) StartDueScans(context.Context, *scannerv1.StartDueScansRequest) (*scannerv1.StartDueScansResponse, error) {
	return &scannerv1.StartDueScansResponse{}, nil
}

func (f *fakeScannerService) GetScan(ctx context.Context, req *scannerv1.GetScanRequest) (*scannerv1.GetScanResponse, error) {
	jobID, ok := leasedJob(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodePermissionDenied, "the call carries no lease")
	}
	f.mu.Lock()
	repo, ok := f.repos[req.GetRepositoryId()]
	f.mu.Unlock()
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, "no such repository")
	}
	res := &scannerv1.GetScanResponse{
		Url:            repo.url,
		Refs:           []*scannerv1.WatchedRef{{Ref: &scannerv1.WatchedRef_Branch{Branch: "main"}, Paths: repo.paths}},
		CredentialKind: repo.kind,
		ScanStartedAt:  timestamppb.Now(),
	}
	if repo.secret == nil {
		return res, nil
	}
	recipient, err := hpke.MLKEM768X25519().NewPublicKey(req.GetJobPublicKey())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "the job key is no public key of the KEM")
	}
	res.SealedCredential, err = hpke.Seal(recipient, hpke.HKDFSHA256(), hpke.AES256GCM(), []byte("konfidence.scan.v1:"+jobID), repo.secret)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "seal the credential")
	}
	return res, nil
}

func (f *fakeScannerService) RecordScan(_ context.Context, req *scannerv1.RecordScanRequest) (*scannerv1.RecordScanResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results[req.GetRepositoryId()] = append(f.results[req.GetRepositoryId()], proto.CloneOf(req))
	return &scannerv1.RecordScanResponse{}, nil
}

// awaitResult waits for the first result that the scanner reports for a repository.
func (f *fakeScannerService) awaitResult(id string) *scannerv1.RecordScanRequest {
	GinkgoHelper()
	var first *scannerv1.RecordScanRequest
	Eventually(func() *scannerv1.RecordScanRequest {
		f.mu.Lock()
		defer f.mu.Unlock()
		if rs := f.results[id]; len(rs) > 0 {
			first = rs[0]
		}
		return first
	}).WithTimeout(scanResultTimeout).ShouldNot(BeNil(), "the scanner reported no result for %s", id)
	return first
}

// leasedJob reads the job ID from the lease that the scanner sends (runtime spec §9).
func leasedJob(ctx context.Context) (string, bool) {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return "", false
	}
	jobID, _, ok := strings.Cut(info.RequestHeader().Get("Konfidence-Lease"), ":")
	return jobID, ok && jobID != ""
}

// expectRead checks that a scan read the tip of main and the state of the chart.
func expectRead(result *scannerv1.RecordScanRequest, tip, chart string) {
	GinkgoHelper()
	Expect(result.GetFailure()).To(BeNil(), "the scan failed: %v", result.GetFailure())
	refs := result.GetSuccess().GetRefs()
	Expect(refs).To(HaveLen(1))
	Expect(refs[0].GetMatchedRef()).To(Equal("main"))
	Expect(refs[0].GetCommitSha()).To(Equal(tip))
	Expect(refs[0].GetPaths()).To(ContainElement(And(
		HaveField("GetPath()", chart),
		HaveField("GetObjectId()", Not(BeEmpty())),
	)))
}

func scannerConfig(workDir string) scanner.Config {
	cfg := scanner.Config{Concurrency: 10, WorkDir: workDir}
	cfg.Limits.ListTimeout = 15 * time.Second
	cfg.Limits.FetchTimeout = 60 * time.Second
	cfg.Limits.RepositorySize = 500 * 1000 * 1000
	return cfg
}

// startScanner runs the scanner against the fake core and the local Git
// server, and returns everything the scanner logs.
func startScanner(ctx context.Context, core *runtimetest.Core, cfg scanner.Config, git *gittest.Server, hostKey ssh.PublicKey) *gbytes.Buffer {
	GinkgoHelper()
	log := gbytes.NewBuffer()
	env := core.Env("scanner")
	env.Logger = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	svc, err := scanner.New(ctx, env, cfg, scanner.WithGitHub(git.HTTPSAddr(), git.SSHAddr(), git.CA(), []ssh.PublicKey{hostKey}))
	Expect(err).NotTo(HaveOccurred())
	core.Start(svc)
	return log
}

func enqueueScan(core *runtimetest.Core, repositoryID string) string {
	return core.Jobs().Enqueue(catalog.ScanRepository.
		Job(&jobsv1alpha1.ScanRepository{RepositoryId: repositoryID}).
		Scope(jobs.Scope{Organisation: northwind, Project: northwindShop}))
}

func chartYAML(version string) string {
	return "apiVersion: v2\nname: checkout-api\nversion: " + version + "\n"
}

// monorepoFiles returns n manifests with random names in one folder, so that
// the folders alone exceed sizeLimit.
func monorepoFiles(n int) map[string]string {
	files := map[string]string{monorepoChart + "/Chart.yaml": "apiVersion: v2\nname: platform\nversion: 3.2.0\n"}
	for range n {
		files[monorepoChart+"/templates/"+strings.ToLower(rand.Text()+rand.Text())+".yaml"] = "kind: ConfigMap\n"
	}
	return files
}

type sshKey struct {
	public  ssh.PublicKey
	private []byte // OpenSSH PEM
}

func newSSHKey() sshKey {
	GinkgoHelper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	sshPub, err := ssh.NewPublicKey(pub)
	Expect(err).NotTo(HaveOccurred())
	block, err := ssh.MarshalPrivateKey(priv, "deploy key of checkout-api")
	Expect(err).NotTo(HaveOccurred())
	return sshKey{public: sshPub, private: pem.EncodeToMemory(block)}
}

// leak returns the line of the PEM body that holds the private part of the key.
func (k sshKey) leak() string {
	lines := strings.Split(strings.TrimSpace(string(k.private)), "\n")
	return lines[len(lines)/2]
}

// gitSpy is a git on PATH that records its arguments and the content of every
// regular file in the scan directory before it hands over to the real git.
type gitSpy struct{ argsLog, filesLog string }

func spyOnGit(workDir string) gitSpy {
	GinkgoHelper()
	realGit, err := exec.LookPath("git")
	Expect(err).NotTo(HaveOccurred())
	dir := GinkgoT().TempDir()
	spy := gitSpy{argsLog: filepath.Join(dir, "args.log"), filesLog: filepath.Join(dir, "files.log")}
	bin := filepath.Join(dir, "bin")
	Expect(os.Mkdir(bin, 0o755)).To(Succeed())
	// The paths are baked in, because the scanner may hand git a clean environment.
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\nfind %q -type f -exec cat {} + >> %q 2>/dev/null\nexec %q \"$@\"\n",
		spy.argsLog, workDir, spy.filesLog, realGit)
	Expect(os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755)).To(Succeed())
	GinkgoT().Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return spy
}

func (s gitSpy) arguments() string { return readOrEmpty(s.argsLog) }
func (s gitSpy) files() string     { return readOrEmpty(s.filesLog) }

func readOrEmpty(path string) string {
	GinkgoHelper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ""
	}
	Expect(err).NotTo(HaveOccurred())
	return string(b)
}
