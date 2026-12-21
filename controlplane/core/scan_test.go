package core_test

import (
	"context"
	"crypto/hpke"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/api/konfidence/internalapi/jobs/v1/jobsv1connect"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	scannerv1 "konfidence.cloud/api/konfidence/internalapi/scanner/v1"
	"konfidence.cloud/api/konfidence/internalapi/scanner/v1/scannerv1connect"
	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/api/konfidence/repository/v1alpha1/repositoryv1alpha1connect"
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/internal/jobs/catalog"
	"konfidence.cloud/internal/runtime"
)

// The organisation and the people of the scan tests.
const (
	scanOrgSlug   = "fourth-coffee"
	scanAdmin     = "amara.osei@fourthcoffee.example"
	scanDeveloper = "lukas.brandt@fourthcoffee.example"
	scanBranch    = "main"
)

// scanSweep is the period of the sweep in these tests. The catalog sweeps
// every minute, which no test waits for (plan 12, question 3).
const scanSweep = time.Second

// The test plays the scanner on the internal port: it claims the sweep and
// the scans, and reports what a local Git server would show. It needs no Git
// server, because the core sees only what the scanner reports.
var _ = Describe("a commit in Git that starts a release build", func() {
	var (
		p          *process
		developer  *member
		storefront *projectv1alpha1.Project
		landscape  string
		scanner    *scanWorker
	)

	BeforeEach(func() {
		component, _ := core.NewTestComponentWithScans(scanSweep)
		p = startReady(component, settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin := p.organisationWithAdministrator(superadmin, scanOrgSlug, scanAdmin)
		storefront = admin.b.createProject(admin.organisationID, "Storefront")
		developer = p.memberWith(admin, scanDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, storefront.GetId())
		landscape = applicationLandscape(admin, "berlin-production", "production")
		scanner = p.scanWorker("scanner")
	})

	// newApplication creates an application with the sources, which go to
	// one production landscape.
	newApplication := func(name string, sources ...*applicationv1alpha1.Source) string {
		GinkgoHelper()
		created, err := applicationCreate(developer, storefront, &applicationv1alpha1.Application{
			Name:    name,
			Sources: sources,
			Graph: &applicationv1alpha1.Graph{Rings: []*applicationv1alpha1.Ring{
				{Name: "production", LandscapeIds: []string{landscape}},
			}},
		}, uuid.NewString())
		Expect(err).NotTo(HaveOccurred())
		return created.GetId()
	}

	// newRepository adds a public repository to the project, with the files
	// of its first commit.
	newRepository := func(url string, objects map[string]string) *scanRepo {
		GinkgoHelper()
		return newScanRepo(applicationRepository(developer, storefront, url), objects)
	}

	// scanNow presses "Scan now" on the repository, as the Developer.
	scanNow := func(ctx context.Context, r *scanRepo) {
		GinkgoHelper()
		client := repositoryv1alpha1connect.NewRepositoryServiceClient(developer.b.client)
		_, err := client.ScanRepository(ctx, &repositoryv1alpha1.ScanRepositoryRequest{
			OrganisationId: developer.organisationID, ProjectId: storefront.GetId(), RepositoryId: r.id,
		})
		Expect(err).NotTo(HaveOccurred())
	}

	It("starts one build with the new commit and the next release number when a commit changes the chart", func(ctx SpecContext) {
		charts := newRepository("https://github.com/fourth-coffee/storefront-deploy", map[string]string{
			"charts/checkout-api": scanObjectID(), "deploy/values.yaml": scanObjectID(),
		})
		checkout := newApplication("checkout-api",
			scanChart(charts.id, "charts/checkout-api"), scanValues(charts.id, "deploy/values.yaml"))
		Expect(scanner.sweep(ctx)).To(Equal(int32(1)), "the sweep starts the first scan")
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)
		Expect(p.scanBuilds(checkout)).To(HaveLen(1), "the first scan starts release 1")

		commit := charts.push(map[string]string{"charts/checkout-api": scanObjectID()})
		scanNow(ctx, charts)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)

		builds := p.scanBuilds(checkout)
		Expect(scanNumbers(builds)).To(Equal([]int64{1, 2}))
		Expect(builds[1].State).To(Equal("building"))
		Expect(builds[1].Trigger).To(Equal("scan"))
		Expect(builds[1].Commits).To(ConsistOf(scanCommit(charts, commit)))
		Expect(builds[1].JobWaits).To(BeTrue(), "the build of release 2 waits for a builder")
	})

	It("starts no build when a commit changes only a file outside the configured paths", func(ctx SpecContext) {
		charts := newRepository("https://github.com/fourth-coffee/storefront-deploy", map[string]string{
			"charts/checkout-api": scanObjectID(), "deploy/values.yaml": scanObjectID(), "README.md": scanObjectID(),
		})
		checkout := newApplication("checkout-api",
			scanChart(charts.id, "charts/checkout-api"), scanValues(charts.id, "deploy/values.yaml"))
		scanner.sweep(ctx)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)

		charts.push(map[string]string{"README.md": scanObjectID()})
		scanNow(ctx, charts)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)

		Expect(scanNumbers(p.scanBuilds(checkout))).To(Equal([]int64{1}))
	})

	It("starts a build only for the one of five applications whose chart a commit changes", func(ctx SpecContext) {
		names := []string{"checkout-api", "cart-api", "search-api", "payments-api", "catalog-api"}
		objects := map[string]string{}
		for _, name := range names {
			objects["charts/"+name] = scanObjectID()
		}
		charts := newRepository("https://github.com/fourth-coffee/storefront-deploy", objects)
		applications := map[string]string{}
		for _, name := range names {
			applications[name] = newApplication(name, scanChart(charts.id, "charts/"+name))
		}
		scanner.sweep(ctx)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)

		charts.push(map[string]string{"charts/search-api": scanObjectID()})
		scanNow(ctx, charts)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)

		for _, name := range names {
			want := []int64{1}
			if name == "search-api" {
				want = []int64{1, 2}
			}
			Expect(scanNumbers(p.scanBuilds(applications[name]))).To(Equal(want), name)
		}
	})

	It("starts no build when a force push replaces the branch with the same content", func(ctx SpecContext) {
		charts := newRepository("https://github.com/fourth-coffee/storefront-deploy", map[string]string{
			"charts/checkout-api": scanObjectID(), "deploy/values.yaml": scanObjectID(),
		})
		checkout := newApplication("checkout-api",
			scanChart(charts.id, "charts/checkout-api"), scanValues(charts.id, "deploy/values.yaml"))
		scanner.sweep(ctx)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)

		// A force push gives the branch a new commit with the same files.
		charts.push(nil)
		scanNow(ctx, charts)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)

		Expect(scanNumbers(p.scanBuilds(checkout))).To(Equal([]int64{1}))
	})

	It("starts one build with the newest commit of both repositories when a commit changes only the values repository", func(ctx SpecContext) {
		charts := newRepository("https://github.com/fourth-coffee/checkout-chart", map[string]string{
			"charts/checkout-api": scanObjectID(),
		})
		values := newRepository("https://github.com/fourth-coffee/checkout-values", map[string]string{
			"production/values.yaml": scanObjectID(),
		})
		checkout := newApplication("checkout-api",
			scanChart(charts.id, "charts/checkout-api"), scanValues(values.id, "production/values.yaml"))
		Expect(scanner.sweep(ctx)).To(Equal(int32(2)), "the sweep starts one scan per repository")
		scanner.scanAll(ctx, scanner.claimScans(ctx, 2), charts, values)
		Expect(p.scanBuilds(checkout)).To(HaveLen(1), "both first scans start release 1")

		commit := values.push(map[string]string{"production/values.yaml": scanObjectID()})
		scanNow(ctx, values)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), values)

		builds := p.scanBuilds(checkout)
		Expect(scanNumbers(builds)).To(Equal([]int64{1, 2}))
		Expect(builds[1].Commits).To(ConsistOf(scanCommit(charts, charts.commit), scanCommit(values, commit)))
	})

	It("starts no build of the older commit when an older scan reports after a newer one", func(ctx SpecContext) {
		charts := newRepository("https://github.com/fourth-coffee/storefront-deploy", map[string]string{
			"charts/checkout-api": scanObjectID(),
		})
		checkout := newApplication("checkout-api", scanChart(charts.id, "charts/checkout-api"))
		scanner.sweep(ctx)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)

		older := charts.push(map[string]string{"charts/checkout-api": scanObjectID()})
		scanNow(ctx, charts)
		slow := scanner.claimScans(ctx, 1)[0]
		slowSaw := scanner.get(ctx, slow)
		slowResult := scanResult(slowSaw, charts)
		newer := charts.push(map[string]string{"charts/checkout-api": scanObjectID()})
		scanNow(ctx, charts)
		fast := scanner.claimScans(ctx, 1)[0]
		Expect(scanner.record(ctx, fast, scanner.get(ctx, fast), charts)).To(Succeed())

		// The core answers OK to the stale result, and changes nothing
		// (scanner spec §7, D-1036).
		Expect(scanner.recordResult(ctx, slow, slowSaw, slowResult)).To(Succeed(), "the core answers OK to the older scan")
		// The next scan finds the newer tip unchanged, so the stale result
		// must have left the recorded state at the newer commit.
		scanNow(ctx, charts)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)

		builds := p.scanBuilds(checkout)
		Expect(scanNumbers(builds)).To(Equal([]int64{1, 2}), "a scan of the unchanged newer tip starts no build")
		Expect(builds[1].Commits).To(ConsistOf(scanCommit(charts, newer)))
		for _, build := range builds {
			Expect(build.Commits).NotTo(ContainElement(scanCommit(charts, older)), "release %d", build.Number)
		}
	})

	// The repository waits 3 min after a scan, so the test presses "Scan now"
	// for the next scan, as the test of plan 12 does instead of later sweeps.
	It("starts the first build of a new application on a repository that another application already scans, within one sweep", func(ctx SpecContext) {
		charts := newRepository("https://github.com/fourth-coffee/storefront-deploy", map[string]string{
			"charts/checkout-api": scanObjectID(), "charts/cart-api": scanObjectID(),
		})
		checkout := newApplication("checkout-api", scanChart(charts.id, "charts/checkout-api"))
		scanner.sweep(ctx)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)
		cart := newApplication("cart-api", scanChart(charts.id, "charts/cart-api"))

		scanner.sweep(ctx)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 1), charts)

		builds := p.scanBuilds(cart)
		Expect(scanNumbers(builds)).To(Equal([]int64{1}))
		Expect(builds[0].Commits).To(ConsistOf(scanCommit(charts, charts.commit)))
		Expect(scanNumbers(p.scanBuilds(checkout))).To(Equal([]int64{1}), "the unchanged application gets no build")
	})

	It("gives two builds that two scans start at once for one application release numbers that differ and follow each other", func(ctx SpecContext) {
		charts := newRepository("https://github.com/fourth-coffee/checkout-chart", map[string]string{
			"charts/checkout-api": scanObjectID(),
		})
		values := newRepository("https://github.com/fourth-coffee/checkout-values", map[string]string{
			"production/values.yaml": scanObjectID(),
		})
		checkout := newApplication("checkout-api",
			scanChart(charts.id, "charts/checkout-api"), scanValues(values.id, "production/values.yaml"))
		scanner.sweep(ctx)
		scanner.scanAll(ctx, scanner.claimScans(ctx, 2), charts, values)
		charts.push(map[string]string{"charts/checkout-api": scanObjectID()})
		values.push(map[string]string{"production/values.yaml": scanObjectID()})
		scanNow(ctx, charts)
		scanNow(ctx, values)
		leases := scanner.claimScans(ctx, 2)
		seen := make([]*scannerv1.GetScanResponse, len(leases))
		for i, lease := range leases {
			seen[i] = scanner.get(ctx, lease)
		}

		repos := make([]*scanRepo, len(leases))
		for i, lease := range leases {
			repos[i] = scanRepoOf(lease, charts, values)
		}

		errs := make([]error, len(leases))
		var wg sync.WaitGroup
		for i, lease := range leases {
			wg.Go(func() { errs[i] = scanner.record(ctx, lease, seen[i], repos[i]) })
		}
		wg.Wait()

		Expect(errs).To(HaveEach(Succeed()))
		Expect(scanNumbers(p.scanBuilds(checkout))).To(Equal([]int64{1, 2, 3}))
	})

	It("keeps the slowed interval of a failing repository when a new application names a path of it that no scan recorded", func(ctx SpecContext) {
		charts := newRepository("https://github.com/fourth-coffee/storefront-deploy", map[string]string{
			"charts/checkout-api": scanObjectID(), "charts/cart-api": scanObjectID(),
		})
		newApplication("checkout-api", scanChart(charts.id, "charts/checkout-api"))
		Expect(scanner.sweep(ctx)).To(Equal(int32(1)), "the sweep starts the first scan")
		failed := scanner.claimScans(ctx, 1)[0]
		Expect(scanner.fail(ctx, failed, scanner.get(ctx, failed), repositoryv1alpha1.ScanError_SCAN_ERROR_REPOSITORY_NOT_FOUND)).To(Succeed())
		cart := newApplication("cart-api", scanChart(charts.id, "charts/cart-api"))

		Expect(scanner.sweep(ctx)).To(BeZero(), "the failing repository waits for its next scan")
		Expect(p.count(`SELECT count(*) FROM broker.job WHERE kind = $1 AND state IN ('available', 'leased')`,
			catalog.ScanRepository.Name())).To(BeZero(), "no scan of the failing repository waits")
		Expect(p.scanBuilds(cart)).To(BeEmpty())
	})

	It("gives the scan of one repository neither the credential of another repository of the project nor a record of it", func(ctx SpecContext) {
		charts := newRepository("https://github.com/fourth-coffee/storefront-deploy", map[string]string{
			"charts/checkout-api": scanObjectID(),
		})
		newApplication("checkout-api", scanChart(charts.id, "charts/checkout-api"))
		Expect(scanner.sweep(ctx)).To(Equal(int32(1)), "the sweep starts the scan of the charts repository")
		lease := scanner.claimScans(ctx, 1)[0]
		seen := scanner.get(ctx, lease)
		token := scanStateCredential(developer, storefront, "payments-deploy-token", credentialWithToken(repositoryToken()))
		payments := newScanRepo(scanRepositoryWith(developer, storefront, "https://github.com/fourth-coffee/payments-deploy", token),
			map[string]string{"charts/payments-api": scanObjectID()})
		paymentsApp := newApplication("payments-api", scanChart(payments.id, "charts/payments-api"))
		paymentsUUID := scanUUID(publicid.Repository, payments.id)

		other := lease
		other.repositoryID = paymentsUUID
		got, getErr := scanner.getWith(ctx, other, scanJobKey())
		_, recordErr := scanner.scans.RecordScan(lease.in(ctx), &scannerv1.RecordScanRequest{
			RepositoryId:  paymentsUUID,
			ScanStartedAt: seen.GetScanStartedAt(),
			Result: &scannerv1.RecordScanRequest_Success{Success: &scannerv1.ScanSuccess{Refs: []*scannerv1.RefResult{{
				Ref:        &scannerv1.RefResult_Branch{Branch: scanBranch},
				MatchedRef: scanBranch,
				CommitSha:  payments.commit,
				Paths:      []*scannerv1.PathState{{Path: "charts/payments-api", ObjectId: payments.objects["charts/payments-api"]}},
			}}}},
		})

		Expect(outcome(getErr)).To(HavePrefix("permission_denied"))
		Expect(got.GetSealedCredential()).To(BeEmpty(), "the scan gets no credential of the payments repository")
		Expect(outcome(recordErr)).To(HavePrefix("permission_denied"))
		Expect(p.scanBuilds(paymentsApp)).To(BeEmpty())
		Expect(scanStateOf(developer, storefront, &repositoryv1alpha1.Repository{Id: payments.id}).GetStatus()).
			To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_NEVER_SCANNED), "nothing is recorded for the payments repository")
	})

	// handOverFails lets the keyring fail every seal of the credential, starts
	// the scan of a repository that reads with it, and returns the answer of
	// GetScan and the scan state afterwards, with the time around GetScan.
	handOverFails := func(ctx context.Context, credentialID string, cause error) (*repositoryv1alpha1.ScanState, time.Time, time.Time, error) {
		GinkgoHelper()
		p.keyring.failSeals(credentialID, cause)
		payments := scanRepositoryWith(developer, storefront, "https://github.com/fourth-coffee/payments-deploy", credentialID)
		newApplication("payments-api", scanChart(payments, "charts/payments-api"))
		Expect(scanner.sweep(ctx)).To(Equal(int32(1)), "the sweep starts the scan")
		lease := scanner.claimScans(ctx, 1)[0]
		before := time.Now()
		_, err := scanner.getWith(ctx, lease, scanJobKey())
		after := time.Now()
		return scanStateOf(developer, storefront, &repositoryv1alpha1.Repository{Id: payments}), before, after, err
	}

	It("records a credential that the keyring cannot seal as a failed scan at the time of the core, and slows the scans", func(ctx SpecContext) {
		token := scanStateCredential(developer, storefront, "payments-deploy-token", credentialWithToken(repositoryToken()))

		state, before, after, err := handOverFails(ctx, token, keyringUnavailable())

		Expect(outcome(err)).To(Equal("failed_precondition SCAN_FAILED"))
		Expect(p.count(`SELECT count(*) FROM broker.job WHERE kind = $1 AND state IN ('available', 'leased')`,
			catalog.ScanRepository.Name())).To(BeZero(), "the core finished the scan")
		Expect(state.GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_FAILING))
		Expect(state.GetError()).To(Equal(repositoryv1alpha1.ScanError_SCAN_ERROR_INTERNAL))
		Expect(state.GetFailures()).To(Equal(int32(1)))
		Expect(state.GetNextScanAt().AsTime()).To(BeTemporally(">=", before.Add(scanStateInterval-scanStateSlack)))
		Expect(state.GetNextScanAt().AsTime()).To(BeTemporally("<=", after.Add(scanStateInterval+scanStateSlack)))
	})

	It("records a GitHub App that GitHub refuses as a refused credential, and finishes the scan", func(ctx SpecContext) {
		app := scanAppCredential(developer, storefront, 482913, 57120386)
		p.keyring.installApp(app, testGitHubApp{appID: 482913, installationID: 57120386, repository: "payments-deploy"})

		state, _, _, err := handOverFails(ctx, app, gitHubRefused())

		Expect(outcome(err)).To(Equal("failed_precondition SCAN_FAILED"))
		Expect(p.count(`SELECT count(*) FROM broker.job WHERE kind = $1 AND state IN ('available', 'leased')`,
			catalog.ScanRepository.Name())).To(BeZero(), "the core finished the scan")
		Expect(state.GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_FAILING))
		Expect(state.GetError()).To(Equal(repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED))
	})

	It("hands the scan of a repository with a GitHub App credential an installation token that only its job key opens", func(ctx SpecContext) {
		app := scanAppCredential(developer, storefront, 482913, 57120386)
		p.keyring.installApp(app, testGitHubApp{appID: 482913, installationID: 57120386, repository: "storefront-deploy"})
		charts := scanRepositoryWith(developer, storefront, "https://github.com/fourth-coffee/storefront-deploy", app)
		newApplication("checkout-api", scanChart(charts, "charts/checkout-api"))
		Expect(scanner.sweep(ctx)).To(Equal(int32(1)), "the sweep starts the scan")
		lease := scanner.claimScans(ctx, 1)[0]
		key := scanJobKey()

		seen, err := scanner.getWith(ctx, lease, key)

		Expect(err).NotTo(HaveOccurred())
		Expect(seen.GetCredentialKind()).To(Equal(repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_GITHUB_APP))
		token, err := hpke.Open(key, hpke.HKDFSHA256(), hpke.AES256GCM(),
			[]byte("konfidence.scan.v1:"+lease.ref.GetJobId()), seen.GetSealedCredential())
		Expect(err).NotTo(HaveOccurred(), "the job key opens the seal")
		Expect(string(token)).To(Equal(testInstallationToken(482913, 57120386)))
	})

	It("refuses the builder every call of the scanner, and starts neither a scan nor a build", func(ctx SpecContext) {
		charts := newRepository("https://github.com/fourth-coffee/storefront-deploy", map[string]string{
			"charts/checkout-api": scanObjectID(),
		})
		checkout := newApplication("checkout-api", scanChart(charts.id, "charts/checkout-api"))
		builder := p.scanWorker("builder")
		key, err := hpke.MLKEM768X25519().GenerateKey()
		Expect(err).NotTo(HaveOccurred())

		_, sweepErr := builder.scans.StartDueScans(ctx, &scannerv1.StartDueScansRequest{})
		_, getErr := builder.scans.GetScan(ctx, &scannerv1.GetScanRequest{
			RepositoryId: charts.id, JobPublicKey: key.PublicKey().Bytes(),
		})
		_, recordErr := builder.scans.RecordScan(ctx, &scannerv1.RecordScanRequest{
			RepositoryId: charts.id,
			Result: &scannerv1.RecordScanRequest_Success{Success: &scannerv1.ScanSuccess{Refs: []*scannerv1.RefResult{{
				Ref:        &scannerv1.RefResult_Branch{Branch: scanBranch},
				MatchedRef: scanBranch,
				CommitSha:  charts.commit,
				Paths:      []*scannerv1.PathState{{Path: "charts/checkout-api", ObjectId: charts.objects["charts/checkout-api"]}},
			}}}},
		})

		for _, err := range []error{sweepErr, getErr, recordErr} {
			Expect(outcome(err)).To(HavePrefix("permission_denied"))
		}
		Expect(p.count(`SELECT count(*) FROM broker.job WHERE kind = $1`, catalog.ScanRepository.Name())).To(BeZero())
		Expect(p.scanBuilds(checkout)).To(BeEmpty())
	})
})

var _ = Describe("Sealing a secret for the job of a worker", func() {
	It("refuses the issuer to seal a Git secret or a GitHub App token for a job", func(ctx SpecContext) {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		organisationID := p.newOrganisation(ctx, "Fourth Coffee", "fourth-coffee")
		key, err := hpke.MLKEM768X25519().GenerateKey()
		Expect(err).NotTo(HaveOccurred())
		credentialID := publicid.Format(publicid.Credential, uuid.Must(uuid.NewV7()))
		info := []byte("konfidence.scan.v1:" + publicid.Format(publicid.Job, uuid.Must(uuid.NewV7())))
		ciphertext := scanRandomBytes(minCiphertext + 40)

		token, tokenErr := p.loginKeyring().SealForWorker(ctx, &keyringv1.SealForWorkerRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL,
			OrganisationId: organisationID,
			Context:        credentialID,
			Ciphertext:     ciphertext,
			RecipientKey:   key.PublicKey().Bytes(),
			Info:           info,
		})
		app, appErr := p.loginKeyring().SealGitHubAppToken(ctx, &keyringv1.SealGitHubAppTokenRequest{
			OrganisationId: organisationID,
			Context:        credentialID,
			Ciphertext:     ciphertext,
			AppId:          482913,
			InstallationId: 57120386,
			Repositories:   []string{"storefront-deploy"},
			Permission:     keyringv1.GitHubPermission_GIT_HUB_PERMISSION_CONTENTS_READ,
			RecipientKey:   key.PublicKey().Bytes(),
			Info:           info,
		})

		Expect(outcome(tokenErr)).To(Equal("permission_denied PERMISSION_DENIED"))
		Expect(token.GetSealed()).To(BeEmpty())
		Expect(outcome(appErr)).To(Equal("permission_denied PERMISSION_DENIED"))
		Expect(app.GetSealed()).To(BeEmpty())
	})
})

// scanChart is a chart source on the branch of the tests.
func scanChart(repositoryID, path string) *applicationv1alpha1.Source {
	return &applicationv1alpha1.Source{
		Role:         applicationv1alpha1.SourceRole_SOURCE_ROLE_CHART,
		Kind:         applicationv1alpha1.SourceKind_SOURCE_KIND_GIT,
		RepositoryId: repositoryID,
		Ref:          &applicationv1alpha1.Source_Branch{Branch: scanBranch},
		Paths:        []string{path},
	}
}

// scanValues is a values source on the branch of the tests.
func scanValues(repositoryID string, paths ...string) *applicationv1alpha1.Source {
	return &applicationv1alpha1.Source{
		Role:         applicationv1alpha1.SourceRole_SOURCE_ROLE_VALUES,
		Kind:         applicationv1alpha1.SourceKind_SOURCE_KIND_GIT,
		RepositoryId: repositoryID,
		Ref:          &applicationv1alpha1.Source_Branch{Branch: scanBranch},
		Paths:        paths,
	}
}

// scanRepo is what Git shows of one repository: the tip of its branch, and
// the object ID of each file or folder at that tip.
type scanRepo struct {
	id      string // rep_…
	commit  string
	objects map[string]string // a path that is absent is missing
}

func newScanRepo(id string, objects map[string]string) *scanRepo {
	return &scanRepo{id: id, commit: scanCommitSHA(), objects: maps.Clone(objects)}
}

// push makes a new tip whose content differs from the last one in changes,
// and returns its commit.
func (r *scanRepo) push(changes map[string]string) string {
	r.commit = scanCommitSHA()
	maps.Copy(r.objects, changes)
	return r.commit
}

// scanResult is what the scanner reports for the refs that the core named. A
// ref whose tip equals the recorded one reports no path, as the scanner stops
// without a fetch then (scanner spec §5).
func scanResult(seen *scannerv1.GetScanResponse, r *scanRepo) *scannerv1.ScanSuccess {
	GinkgoHelper()
	success := &scannerv1.ScanSuccess{}
	for _, watched := range seen.GetRefs() {
		Expect(watched.GetBranch()).To(Equal(scanBranch), "the scan follows the branch of the sources")
		result := &scannerv1.RefResult{
			Ref:        &scannerv1.RefResult_Branch{Branch: scanBranch},
			MatchedRef: scanBranch,
			CommitSha:  r.commit,
		}
		if watched.GetRecordedCommit() != r.commit {
			for _, path := range watched.GetPaths() {
				result.Paths = append(result.Paths, &scannerv1.PathState{Path: path, ObjectId: r.objects[path]})
			}
		}
		success.Refs = append(success.Refs, result)
	}
	return success
}

// scanWorker is a component on the internal port of the core that claims the
// jobs of the scanner and calls its service with their lease.
type scanWorker struct {
	jobs  jobsv1connect.JobServiceClient
	scans scannerv1connect.ScannerServiceClient
}

// scanLease is a leased scan of one repository.
type scanLease struct {
	ref          *jobsv1.LeaseRef
	repositoryID string // as the job names it
}

// in returns a context that carries the lease, as the context of a handler does.
func (l scanLease) in(ctx context.Context) context.Context {
	return runtime.WithLease(ctx, l.ref.GetJobId(), l.ref.GetToken())
}

// scanWorker calls the internal port as the component. A claim waits up to
// 20 s for a job, longer than internalClient allows.
func (p *process) scanWorker(component string) *scanWorker {
	ca := testCA()
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	transport := &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs:      roots,
		Certificates: []tls.Certificate{ca.issue(component)},
		MinVersion:   tls.VersionTLS12,
	}}
	client := connect.NewClient(connecthttp.NewTransport(
		&http.Client{Timeout: 30 * time.Second, Transport: transport},
		fmt.Sprintf("https://127.0.0.1:%d", p.ports.internal),
	), runtime.SendLease)
	return &scanWorker{
		jobs:  jobsv1connect.NewJobServiceClient(client),
		scans: scannerv1connect.NewScannerServiceClient(client),
	}
}

// sweep takes the next sweep job, lets the core start the due scans, and
// acknowledges the job. It returns how many scans started.
func (w *scanWorker) sweep(ctx context.Context) int32 {
	GinkgoHelper()
	lease := w.claim(ctx, catalog.ScanSweeps.Name, catalog.SweepRepositories.Name(), 1)[0]
	started, err := w.scans.StartDueScans(
		runtime.WithLease(ctx, lease.GetRef().GetJobId(), lease.GetRef().GetToken()), &scannerv1.StartDueScansRequest{})
	Expect(err).NotTo(HaveOccurred())
	_, err = w.jobs.Complete(ctx, &jobsv1.CompleteRequest{
		Lease: lease.GetRef(), Outcome: &jobsv1.CompleteRequest_Ack{Ack: &jobsv1.Ack{}},
	})
	Expect(err).NotTo(HaveOccurred())
	return started.GetStarted()
}

// claimScans takes n waiting scans.
func (w *scanWorker) claimScans(ctx context.Context, n int) []scanLease {
	GinkgoHelper()
	var scans []scanLease
	for _, lease := range w.claim(ctx, catalog.Scans.Name, catalog.ScanRepository.Name(), n) {
		args := &jobsv1alpha1.ScanRepository{}
		Expect(lease.GetArgs().UnmarshalTo(args)).To(Succeed())
		scans = append(scans, scanLease{ref: lease.GetRef(), repositoryID: args.GetRepositoryId()})
	}
	return scans
}

// claim takes n jobs of the kind from the queue. Each claim waits for a job.
func (w *scanWorker) claim(ctx context.Context, queue, kind string, n int) []*jobsv1.Lease {
	GinkgoHelper()
	var leases []*jobsv1.Lease
	for len(leases) < n {
		claimed, err := w.jobs.Claim(ctx, &jobsv1.ClaimRequest{
			Queue: queue, Kinds: []string{kind}, Capacity: uint32(n - len(leases)),
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(claimed.GetLeases()).NotTo(BeEmpty(), "a job of %s waits in %s", kind, queue)
		leases = append(leases, claimed.GetLeases()...)
	}
	return leases
}

// get asks the core what the scan reads, with a new job key.
func (w *scanWorker) get(ctx context.Context, lease scanLease) *scannerv1.GetScanResponse {
	GinkgoHelper()
	seen, err := w.getWith(ctx, lease, scanJobKey())
	Expect(err).NotTo(HaveOccurred())
	return seen
}

// getWith asks the core what the scan of the repository that lease names
// reads, with the job key of the scanner.
func (w *scanWorker) getWith(ctx context.Context, lease scanLease, key hpke.PrivateKey) (*scannerv1.GetScanResponse, error) {
	return w.scans.GetScan(lease.in(ctx), &scannerv1.GetScanRequest{
		RepositoryId: lease.repositoryID, JobPublicKey: key.PublicKey().Bytes(),
	})
}

// fail reports that the scan failed, as the scanner does when Git refuses it.
func (w *scanWorker) fail(ctx context.Context, lease scanLease, seen *scannerv1.GetScanResponse, code repositoryv1alpha1.ScanError) error {
	_, err := w.scans.RecordScan(lease.in(ctx), &scannerv1.RecordScanRequest{
		RepositoryId:  lease.repositoryID,
		ScanStartedAt: seen.GetScanStartedAt(),
		Result:        &scannerv1.RecordScanRequest_Failure{Failure: &scannerv1.ScanFailure{Error: code}},
	})
	return err
}

// scanJobKey is the throwaway key pair that the scanner creates for each job
// (scanner spec §9).
func scanJobKey() hpke.PrivateKey {
	GinkgoHelper()
	key, err := hpke.MLKEM768X25519().GenerateKey()
	Expect(err).NotTo(HaveOccurred())
	return key
}

// record reports what Git shows of the repository now, for the refs that the
// scan read.
func (w *scanWorker) record(ctx context.Context, lease scanLease, seen *scannerv1.GetScanResponse, r *scanRepo) error {
	return w.recordResult(ctx, lease, seen, scanResult(seen, r))
}

func (w *scanWorker) recordResult(ctx context.Context, lease scanLease, seen *scannerv1.GetScanResponse, success *scannerv1.ScanSuccess) error {
	_, err := w.scans.RecordScan(lease.in(ctx), &scannerv1.RecordScanRequest{
		RepositoryId:  lease.repositoryID,
		ScanStartedAt: seen.GetScanStartedAt(),
		Result:        &scannerv1.RecordScanRequest_Success{Success: success},
	})
	return err
}

// scanAll runs each leased scan to its end against the repository it names.
func (w *scanWorker) scanAll(ctx context.Context, leases []scanLease, repos ...*scanRepo) {
	GinkgoHelper()
	for _, lease := range leases {
		Expect(w.record(ctx, lease, w.get(ctx, lease), scanRepoOf(lease, repos...))).To(Succeed())
	}
}

// scanRepoOf returns the repository that the scan reads. The job may name it
// by its public ID or by its UUID.
func scanRepoOf(lease scanLease, repos ...*scanRepo) *scanRepo {
	GinkgoHelper()
	for _, r := range repos {
		if r.id == lease.repositoryID || scanUUID(publicid.Repository, r.id) == lease.repositoryID {
			return r
		}
	}
	Fail("the scan reads a repository of no test: " + lease.repositoryID)
	return nil
}

// scanRepositoryWith adds a repository to the project that the scanner reads
// with the credential, and returns its ID.
func scanRepositoryWith(m *member, project *projectv1alpha1.Project, url, credentialID string) string {
	GinkgoHelper()
	res, err := repositoryv1alpha1connect.NewRepositoryServiceClient(m.b.client).CreateRepository(context.Background(),
		&repositoryv1alpha1.CreateRepositoryRequest{
			OrganisationId: m.organisationID,
			ProjectId:      project.GetId(),
			Repository:     &repositoryv1alpha1.Repository{Url: url, CredentialId: credentialID},
		})
	Expect(err).NotTo(HaveOccurred())
	return res.GetRepository().GetId()
}

// scanAppCredential creates a GitHub App credential of the project for the
// App and its installation, and returns its ID.
func scanAppCredential(m *member, project *projectv1alpha1.Project, appID, installationID int64) string {
	GinkgoHelper()
	res, err := repositoryv1alpha1connect.NewRepositoryServiceClient(m.b.client).CreateCredential(context.Background(),
		&repositoryv1alpha1.CreateCredentialRequest{
			OrganisationId: m.organisationID,
			ProjectId:      project.GetId(),
			Credential: &repositoryv1alpha1.Credential{
				Name:                 "storefront-github-app",
				Kind:                 repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_GITHUB_APP,
				GithubAppId:          appID,
				GithubInstallationId: installationID,
			},
			Secret:    repositoryGitHubAppKey(),
			RequestId: uuid.NewString(),
		})
	Expect(err).NotTo(HaveOccurred())
	return res.GetCredential().GetId()
}

// scanBuild is one release row of an application, read with SQL as plan 12
// allows (D-1029).
type scanBuild struct {
	Number   int64
	State    string
	Trigger  string
	Commits  []string // each as scanCommit writes it
	JobWaits bool     // the build job waits in its queue
}

// scanBuilds returns the release rows of the application, by number.
func (p *process) scanBuilds(applicationID string) []scanBuild {
	GinkgoHelper()
	ctx := context.Background()
	rows, err := p.dbConn(ctx).Query(ctx, `
		SELECT r.number, r.state::text, r.trigger::text,
		       EXISTS (SELECT 1 FROM broker.job j
		               WHERE j.id = r.build_job_id AND j.state = 'available' AND j.kind = $2),
		       coalesce(array_agg(c.repository_id::text || ' ' || c.ref || ' ' || c.commit_sha)
		                FILTER (WHERE c.release_id IS NOT NULL), '{}')
		FROM release.release r LEFT JOIN release.commit c ON c.release_id = r.id
		WHERE r.application_id = $1
		GROUP BY r.id, r.number, r.state, r.trigger, r.build_job_id
		ORDER BY r.number`,
		scanUUID(publicid.Application, applicationID), catalog.BuildRelease.Name())
	Expect(err).NotTo(HaveOccurred())
	defer rows.Close()
	builds := []scanBuild{}
	for rows.Next() {
		var b scanBuild
		Expect(rows.Scan(&b.Number, &b.State, &b.Trigger, &b.JobWaits, &b.Commits)).To(Succeed())
		builds = append(builds, b)
	}
	Expect(rows.Err()).NotTo(HaveOccurred())
	return builds
}

// scanCommit names a commit of a build: the repository, the branch, and the
// commit.
func scanCommit(r *scanRepo, commit string) string {
	return scanUUID(publicid.Repository, r.id) + " " + scanBranch + " " + commit
}

func scanNumbers(builds []scanBuild) []int64 {
	numbers := []int64{}
	for _, b := range builds {
		numbers = append(numbers, b.Number)
	}
	slices.Sort(numbers)
	return numbers
}

func scanUUID(kind publicid.Kind, id string) string {
	GinkgoHelper()
	parsed, err := publicid.Parse(kind, id)
	Expect(err).NotTo(HaveOccurred())
	return parsed.String()
}

// scanCommitSHA is a new commit, in the form of SHA-1.
func scanCommitSHA() string { return hex.EncodeToString(scanRandomBytes(20)) }

// scanObjectID is a new Git object ID of a file or a folder.
func scanObjectID() string { return hex.EncodeToString(scanRandomBytes(20)) }

func scanRandomBytes(n int) []byte {
	GinkgoHelper()
	b := make([]byte, n)
	Expect(rand.Read(b)).To(Equal(n))
	return b
}
