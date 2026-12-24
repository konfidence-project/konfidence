package cmd_test

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 authenticator apps compute their codes with HMAC-SHA-1.
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/descope/virtualwebauthn"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"golang.org/x/crypto/ssh"
	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	"konfidence.cloud/api/konfidence/application/v1alpha1/applicationv1alpha1connect"
	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	"konfidence.cloud/api/konfidence/jobs/v1alpha1/jobsv1alpha1connect"
	landscapev1alpha1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	"konfidence.cloud/api/konfidence/landscape/v1alpha1/landscapev1alpha1connect"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/api/konfidence/member/v1alpha1/memberv1alpha1connect"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	"konfidence.cloud/api/konfidence/organisation/v1alpha1/organisationv1alpha1connect"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/api/konfidence/project/v1alpha1/projectv1alpha1connect"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/api/konfidence/repository/v1alpha1/repositoryv1alpha1connect"
	setupv1alpha1 "konfidence.cloud/api/konfidence/setup/v1alpha1"
	"konfidence.cloud/api/konfidence/setup/v1alpha1/setupv1alpha1connect"
	"konfidence.cloud/cmd/konfidence/cmd"
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/controlplane/issuer"
	"konfidence.cloud/controlplane/keyring"
	"konfidence.cloud/controlplane/scanner"
	"konfidence.cloud/internal/gittest"
	"konfidence.cloud/internal/runtime"
)

// The organisation, the people, and the files of the scan tests.
const (
	scanOrgSlug      = "northwind-logistics"
	scanAdmin        = "priya.raman@northwind.example"
	scanDeveloper    = "jonas.weber@northwind.example"
	scanPassword     = "a quiet harbour under winter stars"
	scanValuesPath   = "deploy/values.yaml"
	buildReleaseKind = "konfidence.jobs.v1alpha1.BuildRelease"
)

const (
	scanned   = repositoryv1alpha1.ScanStatus_SCAN_STATUS_SCANNED
	failing   = repositoryv1alpha1.ScanStatus_SCAN_STATUS_FAILING
	slowed    = repositoryv1alpha1.ScanStatus_SCAN_STATUS_SLOWED
	refused   = repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED
	jobWaits  = jobsv1alpha1.JobState_JOB_STATE_AVAILABLE
	firstScan = 90 * time.Second // the first sweep runs within a minute of the start
	oneScan   = 30 * time.Second // a scan that a person starts runs at once
)

// T-11 and T-12 run in the process of T-E, on repositories of their own (plan 12).
var _ = Describe("Scans of the Git repositories of an application", Ordered, func() {
	var (
		inst     *scanInstallation
		git      *gittest.Server
		dev      *scanMember
		readerID string // the credential whose token the Git server accepts
	)

	BeforeAll(func() {
		git = gittest.New(GinkgoTB())
		token := scanToken()
		git.RequireToken(token)
		inst = startScanInstallation(git)
		dev = inst.developer()
		readerID = dev.createCredential("checkout-reader", token)
	})

	It("starts the next release build for a commit to the chart path, none for another file, and names a refused credential until a working one scans again", func() {
		chartRepo := git.Repo("northwind", "checkout-chart")
		valuesRepo := git.Repo("northwind", "checkout-values")
		chartFiles := map[string]string{
			"charts/checkout-api/Chart.yaml": "name: checkout-api\nversion: 1.0.0\n",
			"README.md":                      "Checkout\n",
		}
		chartV1 := chartRepo.Commit(chartFiles, "add the chart")
		valuesV1 := valuesRepo.Commit(map[string]string{scanValuesPath: "replicas: 2\n"}, "add the values")
		chartRepoID := dev.createRepository("https://github.com/northwind/checkout-chart", readerID)
		valuesRepoID := dev.createRepository("https://github.com/northwind/checkout-values", readerID)
		app := dev.createApplication("checkout-api",
			gitSource(applicationv1alpha1.SourceRole_SOURCE_ROLE_CHART, chartRepoID, "charts/checkout-api"),
			gitSource(applicationv1alpha1.SourceRole_SOURCE_ROLE_VALUES, valuesRepoID, scanValuesPath),
		)

		By("the first sweep scans both repositories and starts release 1")
		Eventually(dev.sourceSummaries, firstScan, time.Second).WithArguments(app).
			Should(HaveExactElements(scanSummary{status: scanned}, scanSummary{status: scanned}))
		Eventually(inst.releaseStates, oneScan, time.Second).WithArguments("checkout-api").
			Should(Equal([]string{"1 building"}))
		Expect(inst.releaseCommits("checkout-api", 1)).To(ConsistOf(
			"github.com/northwind/checkout-chart main "+chartV1,
			"github.com/northwind/checkout-values main "+valuesV1,
		))
		Expect(dev.buildJobStates(app)).To(HaveExactElements(jobWaits), "BuildRelease waits for a builder")

		By("a commit to the chart path starts release 2 with that commit")
		chartFiles["charts/checkout-api/Chart.yaml"] = "name: checkout-api\nversion: 1.1.0\n"
		chartV2 := chartRepo.Commit(chartFiles, "raise the chart version")
		dev.scanNow(chartRepoID)
		Eventually(inst.releaseNumbers, oneScan, time.Second).WithArguments("checkout-api").Should(Equal([]int64{1, 2}))
		Expect(inst.releaseCommits("checkout-api", 2)).To(ConsistOf(
			"github.com/northwind/checkout-chart main "+chartV2,
			"github.com/northwind/checkout-values main "+valuesV1,
		))

		By("a commit outside the configured paths starts no build")
		chartFiles["README.md"] = "Checkout of the web shop\n"
		chartRepo.Commit(chartFiles, "explain the chart")
		pressed := time.Now()
		dev.scanNow(chartRepoID)
		Eventually(dev.chartState, oneScan, time.Second).WithArguments(app).Should(scannedAfter(pressed))
		Expect(inst.releaseNumbers("checkout-api")).To(Equal([]int64{1, 2}))

		By("a token that GitHub refuses fails the scan and names the credential as the cause")
		refusedID := dev.createCredential("checkout-reader-expired", scanToken())
		dev.moveRepository(chartRepoID, refusedID)
		Eventually(dev.chartSummary, oneScan, time.Second).WithArguments(app).
			Should(Equal(scanSummary{status: failing, cause: refused, failures: 1}))

		By("the third failure in a row slows the scans down to one after 6 min")
		dev.scanNow(chartRepoID)
		Eventually(dev.chartSummary, oneScan, time.Second).WithArguments(app).
			Should(Equal(scanSummary{status: failing, cause: refused, failures: 2}))
		pressed = time.Now()
		dev.scanNow(chartRepoID)
		Eventually(dev.chartSummary, oneScan, time.Second).WithArguments(app).
			Should(Equal(scanSummary{status: slowed, cause: refused, failures: 3}))
		seen := time.Now()
		nextScan := dev.chartState(app).GetNextScanAt().AsTime()
		Expect(nextScan).To(BeTemporally(">=", pressed.Add(6*time.Minute-time.Second)))
		Expect(nextScan).To(BeTemporally("<=", seen.Add(6*time.Minute+time.Second)))

		By("a working credential scans at once, whatever the slowed interval says")
		dev.moveRepository(chartRepoID, readerID)
		Eventually(dev.chartSummary, oneScan, time.Second).WithArguments(app).
			Should(Equal(scanSummary{status: scanned}))
		Expect(inst.releaseNumbers("checkout-api")).To(Equal([]int64{1, 2}), "a scan of the unchanged tip starts no build")
	})

	It("starts one build, for the newest commit, when three commits arrive between two scans", func() {
		repo := git.Repo("northwind", "pricing")
		files := map[string]string{"charts/pricing/Chart.yaml": "name: pricing\nversion: 1.0.0\n", scanValuesPath: "replicas: 1\n"}
		repo.Commit(files, "add the chart")
		repoID := dev.createRepository("https://github.com/northwind/pricing", readerID)
		app := dev.createApplication("pricing",
			gitSource(applicationv1alpha1.SourceRole_SOURCE_ROLE_CHART, repoID, "charts/pricing"),
			gitSource(applicationv1alpha1.SourceRole_SOURCE_ROLE_VALUES, repoID, scanValuesPath),
		)
		dev.scanNow(repoID)
		Eventually(inst.releaseNumbers, oneScan, time.Second).WithArguments("pricing").Should(Equal([]int64{1}))
		// No scan may wait or run while the commits arrive, or it would see only some of them.
		Eventually(dev.sourceSummaries, oneScan, time.Second).WithArguments(app).
			Should(HaveExactElements(scanSummary{status: scanned}, scanSummary{status: scanned}))

		var newest string
		for _, version := range []string{"1.1.0", "1.2.0", "1.3.0"} {
			files["charts/pricing/Chart.yaml"] = "name: pricing\nversion: " + version + "\n"
			newest = repo.Commit(files, "release "+version)
		}
		pressed := time.Now()
		dev.scanNow(repoID)

		Eventually(dev.chartState, oneScan, time.Second).WithArguments(app).Should(scannedAfter(pressed))
		Expect(inst.releaseNumbers("pricing")).To(Equal([]int64{1, 2}))
		Expect(inst.releaseCommits("pricing", 2)).To(ConsistOf("github.com/northwind/pricing main " + newest))
	})

	It("builds from the tag v1.10.0 once it exists next to v1.9.0", func() {
		repo := git.Repo("northwind", "catalog")
		files := map[string]string{"charts/catalog/Chart.yaml": "name: catalog\nversion: 1.9.0\n", scanValuesPath: "replicas: 3\n"}
		first := repo.Commit(files, "chart 1.9.0")
		repo.Tag("v1.9.0", first)
		repoID := dev.createRepository("https://github.com/northwind/catalog", readerID)
		chart := gitSource(applicationv1alpha1.SourceRole_SOURCE_ROLE_CHART, repoID, "charts/catalog")
		chart.Ref = &applicationv1alpha1.Source_TagPattern{TagPattern: "v1.*"}
		app := dev.createApplication("catalog", chart,
			gitSource(applicationv1alpha1.SourceRole_SOURCE_ROLE_VALUES, repoID, scanValuesPath))
		dev.scanNow(repoID)
		Eventually(inst.releaseNumbers, oneScan, time.Second).WithArguments("catalog").Should(Equal([]int64{1}))
		Expect(inst.releaseCommits("catalog", 1)).To(ConsistOf(
			"github.com/northwind/catalog v1.9.0 "+first,
			"github.com/northwind/catalog main "+first,
		))
		Eventually(dev.sourceSummaries, oneScan, time.Second).WithArguments(app).
			Should(HaveExactElements(scanSummary{status: scanned}, scanSummary{status: scanned}))

		files["charts/catalog/Chart.yaml"] = "name: catalog\nversion: 1.10.0\n"
		second := repo.Commit(files, "chart 1.10.0")
		repo.Tag("v1.10.0", second)
		dev.scanNow(repoID)

		Eventually(inst.releaseNumbers, oneScan, time.Second).WithArguments("catalog").Should(Equal([]int64{1, 2}))
		Expect(inst.releaseCommits("catalog", 2)).To(ConsistOf(
			"github.com/northwind/catalog v1.10.0 "+second,
			"github.com/northwind/catalog main "+second,
		))
	})
})

// scanInstallation is one `konfidence run all` with the core, the issuer, the
// keyring, and the scanner in this process, on a database of its own.
type scanInstallation struct {
	ports      ports
	configPath string
	origin     string // the public URL, where a browser opens the UI
	db         *pgx.Conn
}

// startScanInstallation migrates a new database, runs the process until the
// tests end, and returns once it reports ready. The keyring and the scanner
// reach GitHub at the Git server of the test (D-1022).
func startScanInstallation(git *gittest.Server) *scanInstallation {
	GinkgoHelper()
	inst := &scanInstallation{ports: freePorts()}
	inst.origin = fmt.Sprintf("http://localhost:%d", inst.ports.public)
	databaseURL := newDatabase()
	inst.configPath = writeScanConfig(inst.ports, databaseURL)
	_, err := execute(cmd.Deps{Version: "test"}, "schema", "migrate", "--config", inst.configPath)
	Expect(err).NotTo(HaveOccurred())

	registry := []runtime.Component{
		core.Component(),
		issuer.Component(),
		keyring.Component(),
		scanner.ComponentWith(scanner.WithGitHub(git.HTTPSAddr(), git.SSHAddr(), git.CA(), []ssh.PublicKey{git.HostKey()})),
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		defer GinkgoRecover()
		done <- runtime.Run(ctx, inst.configPath, []string{"all"}, registry)
	}()
	DeferCleanup(func() {
		cancel()
		Eventually(done, 35*time.Second).Should(Receive(BeNil()), "the process exits with 0 after a signal")
	})
	Eventually(func() error {
		select {
		case err := <-done:
			return StopTrying(fmt.Sprintf("the process exited before it turned ready: %v", err))
		default:
		}
		return inst.ready()
	}, 90*time.Second, 100*time.Millisecond).Should(Succeed())

	inst.db, err = pgx.Connect(context.Background(), databaseURL)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(func() { _ = inst.db.Close(context.Background()) })
	return inst
}

func (inst *scanInstallation) ready() error {
	resp, err := httpClient().Get(fmt.Sprintf("http://127.0.0.1:%d/readyz", inst.ports.operations))
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("readyz answers %d", resp.StatusCode)
	}
	return nil
}

// writeScanConfig writes the configuration of the process, with one identity
// certificate that names every component of it.
func writeScanConfig(p ports, databaseURL string) string {
	GinkgoHelper()
	dir := GinkgoT().TempDir()
	ca := newTestCA()
	certPEM, keyPEM := ca.issue("core", "issuer", "keyring", "scanner")
	certFile, keyFile, caFile := filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"), filepath.Join(dir, "ca.crt")
	Expect(os.WriteFile(certFile, certPEM, 0o600)).To(Succeed())
	Expect(os.WriteFile(keyFile, keyPEM, 0o600)).To(Succeed())
	Expect(os.WriteFile(caFile, ca.pem, 0o600)).To(Succeed())
	content := fmt.Sprintf(`publicURL: "http://localhost:%d"
identity: { cert: %q, key: %q, ca: %q }
operations: { address: "127.0.0.1:%d" }

core:
  listen:
    public:   { address: "127.0.0.1:%d", tls: disabled }
    bridge:   { address: "127.0.0.1:%d", tls: disabled }
    internal: { address: "127.0.0.1:%d" }
  bridge:
    publicAddress: "127.0.0.1:%d"
  database:
    url: %q

keyring:
  kek:
    file: %q
`, p.public, certFile, keyFile, caFile, p.operations, p.public, p.bridge, p.internal, p.bridge, databaseURL, filepath.Join(dir, "keyring.kek"))
	path := filepath.Join(dir, "konfidence.yaml")
	Expect(os.WriteFile(path, []byte(content), 0o600)).To(Succeed())
	return path
}

// releaseNumbers reads the release numbers of the application with SQL, as
// D-1029 allows until GetRelease exists.
func (inst *scanInstallation) releaseNumbers(application string) []int64 {
	GinkgoHelper()
	return scanQuery[int64](inst, `SELECT r.number FROM release.release r
		JOIN application.application a ON a.id = r.application_id
		WHERE a.name = $1 ORDER BY r.number`, application)
}

// releaseStates names each release of the application as "<number> <state>".
func (inst *scanInstallation) releaseStates(application string) []string {
	GinkgoHelper()
	return scanQuery[string](inst, `SELECT r.number || ' ' || r.state FROM release.release r
		JOIN application.application a ON a.id = r.application_id
		WHERE a.name = $1 ORDER BY r.number`, application)
}

// releaseCommits names each commit of one release as "<repository> <ref> <commit>".
func (inst *scanInstallation) releaseCommits(application string, number int64) []string {
	GinkgoHelper()
	return scanQuery[string](inst, `SELECT concat_ws(' ', rp.url, c.ref, c.commit_sha) FROM release.commit c
		JOIN release.release r ON r.id = c.release_id
		JOIN application.application a ON a.id = r.application_id
		JOIN repository.repository rp ON rp.id = c.repository_id
		WHERE a.name = $1 AND r.number = $2`, application, number)
}

func scanQuery[T any](inst *scanInstallation, query string, args ...any) []T {
	GinkgoHelper()
	ctx := context.Background()
	rows, err := inst.db.Query(ctx, query, args...)
	Expect(err).NotTo(HaveOccurred())
	values, err := pgx.CollectRows(rows, pgx.RowTo[T])
	Expect(err).NotTo(HaveOccurred())
	return values
}

// newBrowser is one browser profile on the public port, with a cookie jar.
func (inst *scanInstallation) newBrowser() *connect.Client {
	GinkgoHelper()
	jar, err := cookiejar.New(nil)
	Expect(err).NotTo(HaveOccurred())
	client := &http.Client{Timeout: 30 * time.Second, Jar: jar}
	return connect.NewClient(connecthttp.NewTransport(client, fmt.Sprintf("http://127.0.0.1:%d", inst.ports.public)))
}

// superadmin runs the setup from `konfidence superadmin invite` with a
// passkey. The browser is logged in afterwards.
func (inst *scanInstallation) superadmin() *connect.Client {
	GinkgoHelper()
	ctx := context.Background()
	out, err := execute(cmd.Deps{Version: "test"}, "superadmin", "invite", "--config", inst.configPath)
	Expect(err).NotTo(HaveOccurred())
	token, found := strings.CutPrefix(strings.TrimSpace(out), inst.origin+"/setup#")
	Expect(found).To(BeTrue(), "the link %q opens no setup page of %s", out, inst.origin)

	b := inst.newBrowser()
	setup := setupv1alpha1connect.NewSetupServiceClient(b)
	begun, err := setup.BeginSetup(ctx, &setupv1alpha1.BeginSetupRequest{
		Token: token, Name: "Ada Lovelace", Email: "ada.lovelace@example.com",
	})
	Expect(err).NotTo(HaveOccurred())
	_, err = setup.FinishSetup(ctx, &setupv1alpha1.FinishSetupRequest{
		Token: token, ResponseJson: scanPasskey(begun.GetCreationOptionsJson(), inst.origin),
	})
	Expect(err).NotTo(HaveOccurred())
	return b
}

// join accepts an invite link with a password and an authenticator app in a
// new browser. The browser is logged in afterwards.
func (inst *scanInstallation) join(link, name string) *connect.Client {
	GinkgoHelper()
	ctx := context.Background()
	token, found := strings.CutPrefix(link, inst.origin+"/invite#")
	Expect(found).To(BeTrue(), "the link %q opens no invite page of %s", link, inst.origin)
	b := inst.newBrowser()
	members := memberv1alpha1connect.NewMemberServiceClient(b)
	begun, err := members.BeginPassword(ctx, &memberv1alpha1.BeginPasswordRequest{Token: token, Name: name, Password: scanPassword})
	Expect(err).NotTo(HaveOccurred())
	_, err = members.FinishPassword(ctx, &memberv1alpha1.FinishPasswordRequest{Token: token, Code: scanCode(begun.GetKey(), time.Now())})
	Expect(err).NotTo(HaveOccurred())
	return b
}

// developer creates the organisation, its project, and one landscape, and
// returns a Developer of the project, logged in.
func (inst *scanInstallation) developer() *scanMember {
	GinkgoHelper()
	ctx := context.Background()
	created, err := organisationv1alpha1connect.NewOrganisationServiceClient(inst.superadmin()).CreateOrganisation(ctx,
		&organisationv1alpha1.CreateOrganisationRequest{Name: "Northwind Logistics", Slug: scanOrgSlug, AdministratorEmail: scanAdmin})
	Expect(err).NotTo(HaveOccurred())
	organisationID := created.GetOrganisation().GetId()
	admin := inst.join(created.GetInviteLink().GetUrl(), "priya.raman")

	project, err := projectv1alpha1connect.NewProjectServiceClient(admin).CreateProject(ctx, &projectv1alpha1.CreateProjectRequest{
		OrganisationId: organisationID, Project: &projectv1alpha1.Project{Name: "Checkout"}, RequestId: uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	landscape, err := landscapev1alpha1connect.NewLandscapeServiceClient(admin).CreateLandscape(ctx, &landscapev1alpha1.CreateLandscapeRequest{
		OrganisationId: organisationID,
		Landscape: &landscapev1alpha1.Landscape{
			Name:           "frankfurt-production",
			ConnectionMode: landscapev1alpha1.ConnectionMode_CONNECTION_MODE_ONLINE,
			Labels:         map[string]string{"stage": "production"},
		},
		RequestId: uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	invite, err := memberv1alpha1connect.NewMemberServiceClient(admin).CreateInvite(ctx, &memberv1alpha1.CreateInviteRequest{
		OrganisationId: organisationID, Email: scanDeveloper, Role: accessv1alpha1.Role_ROLE_DEVELOPER,
		ProjectId: project.GetProject().GetId(),
	})
	Expect(err).NotTo(HaveOccurred())

	return &scanMember{
		b:              inst.join(invite.GetInviteLink().GetUrl(), "jonas.weber"),
		organisationID: organisationID,
		projectID:      project.GetProject().GetId(),
		landscapeID:    landscape.GetLandscape().GetId(),
	}
}

// scanMember is a Developer of one project, logged in in b.
type scanMember struct {
	b                         *connect.Client
	organisationID, projectID string
	landscapeID               string // the one ring of every application deploys here
}

func (m *scanMember) repositories() repositoryv1alpha1connect.RepositoryServiceClient {
	return repositoryv1alpha1connect.NewRepositoryServiceClient(m.b)
}

func (m *scanMember) applications() applicationv1alpha1connect.ApplicationServiceClient {
	return applicationv1alpha1connect.NewApplicationServiceClient(m.b)
}

// createCredential stores a Personal Access Token and returns the ID of the credential.
func (m *scanMember) createCredential(name, token string) string {
	GinkgoHelper()
	res, err := m.repositories().CreateCredential(context.Background(), &repositoryv1alpha1.CreateCredentialRequest{
		OrganisationId: m.organisationID, ProjectId: m.projectID, RequestId: uuid.NewString(), Secret: token,
		Credential: &repositoryv1alpha1.Credential{Name: name, Kind: repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_PERSONAL_ACCESS_TOKEN},
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetCredential().GetId()
}

// createRepository adds a repository that the credential reads, and returns its ID.
func (m *scanMember) createRepository(url, credentialID string) string {
	GinkgoHelper()
	res, err := m.repositories().CreateRepository(context.Background(), &repositoryv1alpha1.CreateRepositoryRequest{
		OrganisationId: m.organisationID, ProjectId: m.projectID,
		Repository: &repositoryv1alpha1.Repository{Url: url, CredentialId: credentialID},
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetRepository().GetId()
}

// moveRepository points the repository at another credential, as the Sources
// card does.
func (m *scanMember) moveRepository(repositoryID, credentialID string) {
	GinkgoHelper()
	ctx := context.Background()
	listed, err := m.repositories().ListRepositories(ctx, &repositoryv1alpha1.ListRepositoriesRequest{
		OrganisationId: m.organisationID, ProjectId: m.projectID,
	})
	Expect(err).NotTo(HaveOccurred())
	var etag string
	for _, r := range listed.GetRepositories() {
		if r.GetId() == repositoryID {
			etag = r.GetEtag()
		}
	}
	Expect(etag).NotTo(BeEmpty(), "the project lists the repository")
	_, err = m.repositories().UpdateRepository(ctx, &repositoryv1alpha1.UpdateRepositoryRequest{
		OrganisationId: m.organisationID, ProjectId: m.projectID,
		Repository: &repositoryv1alpha1.Repository{Id: repositoryID, Etag: etag, CredentialId: credentialID},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"credential_id"}},
	})
	Expect(err).NotTo(HaveOccurred())
}

// scanNow presses "Scan now" for the repository.
func (m *scanMember) scanNow(repositoryID string) {
	GinkgoHelper()
	_, err := m.repositories().ScanRepository(context.Background(), &repositoryv1alpha1.ScanRepositoryRequest{
		OrganisationId: m.organisationID, ProjectId: m.projectID, RepositoryId: repositoryID,
	})
	Expect(err).NotTo(HaveOccurred())
}

// createApplication creates an application with the sources and one ring, and
// returns its ID.
func (m *scanMember) createApplication(name string, sources ...*applicationv1alpha1.Source) string {
	GinkgoHelper()
	res, err := m.applications().CreateApplication(context.Background(), &applicationv1alpha1.CreateApplicationRequest{
		OrganisationId: m.organisationID, ProjectId: m.projectID, RequestId: uuid.NewString(),
		Application: &applicationv1alpha1.Application{
			Name:    name,
			Sources: sources,
			Graph: &applicationv1alpha1.Graph{Rings: []*applicationv1alpha1.Ring{
				{Name: "production", LandscapeIds: []string{m.landscapeID}},
			}},
		},
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetApplication().GetId()
}

// sourceStates is the scan state of each source that GetApplication shows,
// chart source first.
func (m *scanMember) sourceStates(applicationID string) []*repositoryv1alpha1.ScanState {
	GinkgoHelper()
	res, err := m.applications().GetApplication(context.Background(), &applicationv1alpha1.GetApplicationRequest{
		OrganisationId: m.organisationID, ProjectId: m.projectID, ApplicationId: applicationID,
	})
	Expect(err).NotTo(HaveOccurred())
	states := make([]*repositoryv1alpha1.ScanState, 0, len(res.GetApplication().GetSources()))
	for _, s := range res.GetApplication().GetSources() {
		states = append(states, s.GetScanState())
	}
	return states
}

func (m *scanMember) chartState(applicationID string) *repositoryv1alpha1.ScanState {
	GinkgoHelper()
	states := m.sourceStates(applicationID)
	Expect(states).NotTo(BeEmpty(), "the application shows its chart source")
	return states[0]
}

func (m *scanMember) sourceSummaries(applicationID string) []scanSummary {
	GinkgoHelper()
	var out []scanSummary
	for _, s := range m.sourceStates(applicationID) {
		out = append(out, summarize(s))
	}
	return out
}

func (m *scanMember) chartSummary(applicationID string) scanSummary {
	GinkgoHelper()
	return summarize(m.chartState(applicationID))
}

// buildJobStates lists the jobs BuildRelease of the application, as the jobs
// page of the application shows them (D-1029).
func (m *scanMember) buildJobStates(applicationID string) []jobsv1alpha1.JobState {
	GinkgoHelper()
	res, err := jobsv1alpha1connect.NewBackgroundJobServiceClient(m.b).ListJobs(context.Background(), &jobsv1alpha1.ListJobsRequest{
		Filter: fmt.Sprintf("application_id = %q AND kind = %q", applicationID, buildReleaseKind),
	})
	Expect(err).NotTo(HaveOccurred())
	var states []jobsv1alpha1.JobState
	for _, j := range res.GetJobs() {
		states = append(states, j.GetState())
	}
	return states
}

// scanSummary is what a person reads off the pill of a source: the status,
// the cause of the last failure, and the failures in a row.
type scanSummary struct {
	status   repositoryv1alpha1.ScanStatus
	cause    repositoryv1alpha1.ScanError
	failures int32
}

func summarize(s *repositoryv1alpha1.ScanState) scanSummary {
	return scanSummary{status: s.GetStatus(), cause: s.GetError(), failures: s.GetFailures()}
}

// scannedAfter matches a scan state whose last scan succeeded after t.
func scannedAfter(t time.Time) OmegaMatcher {
	return Satisfy(func(s *repositoryv1alpha1.ScanState) bool {
		return s.GetStatus() == scanned && s.GetScannedAt().AsTime().After(t)
	})
}

// gitSource reads the paths of the main branch of the repository.
func gitSource(role applicationv1alpha1.SourceRole, repositoryID string, paths ...string) *applicationv1alpha1.Source {
	return &applicationv1alpha1.Source{
		Role:         role,
		Kind:         applicationv1alpha1.SourceKind_SOURCE_KIND_GIT,
		RepositoryId: repositoryID,
		Ref:          &applicationv1alpha1.Source_Branch{Branch: "main"},
		Paths:        paths,
	}
}

// scanToken is a classic Personal Access Token that no other test uses.
func scanToken() string {
	raw := make([]byte, 18)
	_, err := rand.Read(raw)
	Expect(err).NotTo(HaveOccurred())
	return "ghp_" + hex.EncodeToString(raw)
}

// scanPasskey answers creation options as a browser on origin does with a
// new passkey of a verified user.
func scanPasskey(creationOptionsJSON, origin string) string {
	GinkgoHelper()
	options, err := virtualwebauthn.ParseAttestationOptions(creationOptionsJSON)
	Expect(err).NotTo(HaveOccurred())
	rp := virtualwebauthn.RelyingParty{ID: options.RelyingPartyID, Name: options.RelyingPartyName, Origin: origin}
	authenticator := virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: []byte(options.UserID)})
	return virtualwebauthn.CreateAttestationResponse(rp, authenticator, virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *options)
}

// scanCode is the code that an authenticator app with the base32 key shows at
// the time (RFC 6238, 30 s, 6 digits).
func scanCode(key string, at time.Time) string {
	GinkgoHelper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(key)
	Expect(err).NotTo(HaveOccurred())
	var step [8]byte
	binary.BigEndian.PutUint64(step[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, raw)
	mac.Write(step[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1_000_000)
}
