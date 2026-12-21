package core_test

import (
	"context"
	"crypto/hpke"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/api/konfidence/internalapi/jobs/v1/jobsv1connect"
	scannerv1 "konfidence.cloud/api/konfidence/internalapi/scanner/v1"
	"konfidence.cloud/api/konfidence/internalapi/scanner/v1/scannerv1connect"
	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/internal/jobs/catalog"
)

// The organisation and the people of the scan state tests.
const (
	applicationScanOrgSlug   = "wingtip-toys"
	applicationScanAdmin     = "amara.osei@wingtip.example"
	applicationScanDeveloper = "lukas.brandt@wingtip.example"
)

// applicationScanSweep is the period of the sweep, short so that a test waits
// seconds instead of a minute for the first scan.
const applicationScanSweep = time.Second

// applicationScanWindow is when the scan of one repository ran, as the
// scanner saw it.
type applicationScanWindow struct{ start, end time.Time }

var _ = Describe("the scan state of the sources of an application", func() {
	var (
		p         *process
		developer *member
		payments  *projectv1alpha1.Project
	)

	BeforeEach(func() {
		component, _ := core.NewTestComponentWithScans(applicationScanSweep)
		p = startReady(component, settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin := p.organisationWithAdministrator(superadmin, applicationScanOrgSlug, applicationScanAdmin)
		payments = admin.b.createProject(admin.organisationID, "Payments")
		developer = p.memberWith(admin, applicationScanDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
	})

	It("shows a Developer on each source that its repository was scanned, and when", func() {
		chartRepository := applicationRepository(developer, payments, "https://github.com/wingtip/checkout-chart")
		valuesRepository := applicationRepository(developer, payments, "https://github.com/wingtip/checkout-values")
		canonicalURL := map[string]string{
			chartRepository:  "github.com/wingtip/checkout-chart",
			valuesRepository: "github.com/wingtip/checkout-values",
		}
		checkout := applicationCheckout(chartRepository, applicationLandscape(developer, "frankfurt-canary", "canary"),
			applicationLandscapeGroup(developer, "production", "production"))
		checkout.Sources[1].RepositoryId = valuesRepository
		created, err := applicationCreate(developer, payments, checkout, uuid.NewString())
		Expect(err).NotTo(HaveOccurred())

		scanned := applicationScanEveryRepository(p, 2)

		sources := applicationGet(developer, payments, created.GetId()).GetSources()
		Expect(sources).To(HaveLen(2))
		for _, source := range sources {
			state := source.GetScanState()
			window, ok := scanned[canonicalURL[source.GetRepositoryId()]]
			Expect(ok).To(BeTrue(), "the scanner scanned the repository of the %s source", source.GetRole())
			Expect(state.GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_SCANNED),
				"the %s source", source.GetRole())
			Expect(state.GetScannedAt().AsTime()).To(And(
				BeTemporally(">=", window.start.Add(-time.Millisecond)),
				BeTemporally("<=", window.end.Add(time.Millisecond)),
			), "the %s source shows the scan time of its own repository", source.GetRole())
		}
	})
})

// applicationScanEveryRepository acts as the scanner: it runs sweeps until
// they started n scans, then takes each scan and reports every watched ref
// with a tip and its paths present. It returns when each repository was
// scanned, by the canonical URL that GetScan names.
func applicationScanEveryRepository(p *process, n int) map[string]applicationScanWindow {
	client := p.internalClient("scanner")
	worker := jobsv1connect.NewJobServiceClient(client)
	scanner := scannerv1connect.NewScannerServiceClient(client)

	started := 0
	Eventually(func(g Gomega) int {
		started += applicationScanSweepOnce(g, worker, scanner)
		return started
	}, 30*time.Second, 100*time.Millisecond).Should(BeNumerically(">=", n), "the sweeps start a scan of each repository")

	scanned := make(map[string]applicationScanWindow, n)
	for len(scanned) < n {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		claimed, err := worker.Claim(ctx, &jobsv1.ClaimRequest{
			Queue: catalog.Scans.Name, Kinds: []string{catalog.ScanRepository.Name()}, Capacity: 1,
		})
		cancel()
		Expect(err).NotTo(HaveOccurred())
		Expect(claimed.GetLeases()).To(HaveLen(1), "a started scan waits for the scanner")
		url, window := applicationScanOnce(scanner, claimed.GetLeases()[0])
		scanned[url] = window
	}
	return scanned
}

// applicationScanSweepOnce takes one sweep, asks the core to start the due
// scans, and completes the sweep. It returns how many scans started.
func applicationScanSweepOnce(g Gomega, worker jobsv1connect.JobServiceClient, scanner scannerv1connect.ScannerServiceClient) int {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	claimed, err := worker.Claim(ctx, &jobsv1.ClaimRequest{
		Queue: catalog.ScanSweeps.Name, Kinds: []string{catalog.SweepRepositories.Name()}, Capacity: 1,
	})
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(claimed.GetLeases()).To(HaveLen(1), "a sweep waits for the scanner")
	lease := claimed.GetLeases()[0].GetRef()

	res, err := scanner.StartDueScans(applicationScanLease(ctx, lease), &scannerv1.StartDueScansRequest{})
	g.Expect(err).NotTo(HaveOccurred())
	_, err = worker.Complete(ctx, &jobsv1.CompleteRequest{
		Lease: lease, Outcome: &jobsv1.CompleteRequest_Ack{Ack: &jobsv1.Ack{}},
	})
	g.Expect(err).NotTo(HaveOccurred())
	return int(res.GetStarted())
}

// applicationScanOnce runs the scan of one lease: it gets the scan and reports
// every watched ref with a new tip and each configured path present. It
// returns the canonical URL of the scanned repository.
func applicationScanOnce(scanner scannerv1connect.ScannerServiceClient, lease *jobsv1.Lease) (string, applicationScanWindow) {
	var args jobsv1alpha1.ScanRepository
	Expect(lease.GetArgs().UnmarshalTo(&args)).To(Succeed())
	jobKey, err := hpke.MLKEM768X25519().GenerateKey()
	Expect(err).NotTo(HaveOccurred())
	ctx := applicationScanLease(context.Background(), lease.GetRef())

	window := applicationScanWindow{start: time.Now()}
	scan, err := scanner.GetScan(ctx, &scannerv1.GetScanRequest{
		RepositoryId: args.GetRepositoryId(), JobPublicKey: jobKey.PublicKey().Bytes(),
	})
	Expect(err).NotTo(HaveOccurred())
	_, err = scanner.RecordScan(ctx, &scannerv1.RecordScanRequest{
		RepositoryId:  args.GetRepositoryId(),
		ScanStartedAt: scan.GetScanStartedAt(),
		Result:        &scannerv1.RecordScanRequest_Success{Success: applicationScanSuccess(scan.GetRefs())},
	})
	Expect(err).NotTo(HaveOccurred())
	window.end = time.Now()
	return scan.GetUrl(), window
}

// applicationScanSuccess reports each watched ref at a new commit, with every
// configured path present.
func applicationScanSuccess(refs []*scannerv1.WatchedRef) *scannerv1.ScanSuccess {
	success := &scannerv1.ScanSuccess{}
	for i, ref := range refs {
		result := &scannerv1.RefResult{CommitSha: applicationScanCommit(i)}
		switch r := ref.GetRef().(type) {
		case *scannerv1.WatchedRef_Branch:
			result.Ref = &scannerv1.RefResult_Branch{Branch: r.Branch}
			result.MatchedRef = r.Branch
		case *scannerv1.WatchedRef_TagPattern:
			result.Ref = &scannerv1.RefResult_TagPattern{TagPattern: r.TagPattern}
			result.MatchedRef = "v1.4.2"
		}
		for _, path := range ref.GetPaths() {
			result.Paths = append(result.Paths, &scannerv1.PathState{Path: path, ObjectId: applicationScanCommit(i + 100)})
		}
		success.Refs = append(success.Refs, result)
	}
	return success
}

// applicationScanCommit is a Git object ID that differs for each n.
func applicationScanCommit(n int) string {
	const hex = "0123456789abcdef"
	id := []byte("4b825dc642cb6eb9a060e54bf8d69288fbee4900")
	id[0], id[1] = hex[n/16%16], hex[n%16]
	return string(id)
}

// applicationScanLease sends the lease in Konfidence-Lease, as the jobs
// library of the scanner does (internal runtime spec §9).
func applicationScanLease(ctx context.Context, lease *jobsv1.LeaseRef) context.Context {
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Konfidence-Lease", lease.GetJobId()+":"+lease.GetToken())
	return ctx
}
