package core_test

import (
	"context"
	"crypto/hpke"
	"crypto/rand"
	"encoding/hex"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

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
	"konfidence.cloud/api/konfidence/repository/v1alpha1/repositoryv1alpha1connect"
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/internal/jobs"
)

// The organisation and the people of the scan state tests.
const (
	scanStateOrgSlug   = "fabrikam-shipping"
	scanStateAdmin     = "amara.osei@fabrikam.example"
	scanStateDeveloper = "tomas.lindgren@fabrikam.example"
	scanStateViewer    = "yuki.tanaka@fabrikam.example"
	scanStateURL       = "https://github.com/fabrikam/parcel-tracker"
)

// The queues and kinds of the scanner (scanner spec §4).
const (
	scanStateSweepQueue = "scan-sweeps"
	scanStateSweepKind  = "konfidence.jobs.v1alpha1.SweepRepositories"
	scanStateScanQueue  = "scans"
	scanStateScanKind   = "konfidence.jobs.v1alpha1.ScanRepository"
)

// scanStateSweep is the period of SweepRepositories in these tests. The test
// plays the scanner, so a sweep runs only when a test runs one.
const scanStateSweep = time.Second

// The intervals of repository spec §6a: 3 min after a success, 6 min after
// the third failure in a row.
const (
	scanStateInterval      = 3 * time.Minute
	scanStateSlowedAtThird = 6 * time.Minute
	// scanStateSlack covers the clock of the core against the clock of the test.
	scanStateSlack = 2 * time.Second
)

var _ = Describe("the scan state of a repository that a Developer and the scanner see", func() {
	var (
		p          *process
		admin      *member
		developer  *member
		project    *projectv1alpha1.Project
		repository *repositoryv1alpha1.Repository
		app        *applicationv1alpha1.Application
	)

	BeforeEach(func() {
		component, _ := core.NewTestComponentWithScans(scanStateSweep)
		p = startReady(component, settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, scanStateOrgSlug, scanStateAdmin)
		project = admin.b.createProject(admin.organisationID, "Parcels")
		developer = p.memberWith(admin, scanStateDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, project.GetId())

		token := scanStateCredential(developer, project, "parcel-tracker-token", credentialWithToken(repositoryToken()))
		repository = scanStateRepositoryWith(developer, project, token)
		created, err := applicationCreate(developer, project, applicationCheckout(
			repository.GetId(),
			applicationLandscape(admin, "oslo-canary", "canary"),
			applicationLandscapeGroup(admin, "production", "production"),
		), uuid.NewString())
		Expect(err).NotTo(HaveOccurred())
		app = created
	})

	It("names a refused credential as the cause, on the repository and on each source of the application", func() {
		scanStatePressScanNow(developer, project, repository)

		scanStateFailScan(p, repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED, "")

		state := scanStateOf(developer, project, repository)
		Expect(state.GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_FAILING))
		Expect(state.GetError()).To(Equal(repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED))
		Expect(state.GetFailures()).To(Equal(int32(1)))
		sources := applicationGet(developer, project, app.GetId()).GetSources()
		Expect(sources).To(HaveLen(2))
		for _, source := range sources {
			Expect(source.GetScanState().GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_FAILING), source.GetPaths())
			Expect(source.GetScanState().GetError()).To(Equal(repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED), source.GetPaths())
		}
	})

	It("slows the scans of a repository down after three failures in a row, to 6 min after the third", func() {
		var thirdStarted, thirdEnded time.Time
		for i := range 3 {
			scanStatePressScanNow(developer, project, repository)
			thirdStarted = time.Now()
			scanStateFailScan(p, repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED, "")
			thirdEnded = time.Now()
			if i < 2 {
				Expect(scanStateOf(developer, project, repository).GetStatus()).
					To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_FAILING), "after failure %d", i+1)
			}
		}

		state := scanStateOf(developer, project, repository)
		Expect(state.GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_SLOWED))
		Expect(state.GetFailures()).To(Equal(int32(3)))
		Expect(state.GetError()).To(Equal(repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED))
		Expect(state.GetNextScanAt().AsTime()).To(BeTemporally(">=", thirdStarted.Add(scanStateSlowedAtThird-scanStateSlack)))
		Expect(state.GetNextScanAt().AsTime()).To(BeTemporally("<=", thirdEnded.Add(scanStateSlowedAtThird+scanStateSlack)))
	})

	It("scans a slowed repository at once when a Developer presses \"Scan now\", and brings the interval back to 3 min", func() {
		for range 3 {
			scanStatePressScanNow(developer, project, repository)
			scanStateFailScan(p, repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED, "")
		}
		Expect(scanStateOf(developer, project, repository).GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_SLOWED))

		pressed := scanStatePressScanNow(developer, project, repository)

		Expect(pressed.GetScanState().GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_SCANNING))
		waiting := scanStateWaitingScans(developer)
		Expect(waiting).To(HaveLen(1), "the press starts a scan although the next sweep scan lies 6 min ahead")
		Expect(waiting[0].GetPriority()).To(Equal(int32(jobs.PriorityInteractive)))
		started := time.Now()
		scanStateSucceedScan(p)
		ended := time.Now()

		state := scanStateOf(developer, project, repository)
		Expect(state.GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_SCANNED))
		Expect(state.GetFailures()).To(BeZero())
		Expect(state.GetError()).To(Equal(repositoryv1alpha1.ScanError_SCAN_ERROR_UNSPECIFIED))
		Expect(state.GetNextScanAt().AsTime()).To(BeTemporally(">=", started.Add(scanStateInterval-scanStateSlack)))
		Expect(state.GetNextScanAt().AsTime()).To(BeTemporally("<=", ended.Add(scanStateInterval+scanStateSlack)))
	})

	It("starts no second scan when a Developer presses \"Scan now\" twice while a scan waits, and lets the waiting scan run first", func() {
		scanStateRunSweep(p)
		Expect(scanStateWaitingScans(developer)).To(HaveLen(1), "the sweep starts a scan of the new repository")

		scanStatePressScanNow(developer, project, repository)
		scanStatePressScanNow(developer, project, repository)

		waiting := scanStateWaitingScans(developer)
		Expect(waiting).To(HaveLen(1))
		Expect(waiting[0].GetPriority()).To(Equal(int32(jobs.PriorityInteractive)))
		Expect(scanStateOf(developer, project, repository).GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_SCANNING))
	})

	It("does not let a Viewer start a scan, and no scan starts", func() {
		viewer := p.memberWith(admin, scanStateViewer, accessv1alpha1.Role_ROLE_VIEWER, project.GetId())

		_, err := scanStateRepositories(viewer).ScanRepository(context.Background(), &repositoryv1alpha1.ScanRepositoryRequest{
			OrganisationId: viewer.organisationID, ProjectId: project.GetId(), RepositoryId: repository.GetId(),
		})

		Expect(outcome(err)).To(Equal(repositoryPermissionDenied))
		Expect(scanStateWaitingScans(developer)).To(BeEmpty())
		Expect(scanStateOf(viewer, project, repository).GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_NEVER_SCANNED))
	})

	It("scans a failing repository at once with the new credential that a Developer points it at", func() {
		scanStatePressScanNow(developer, project, repository)
		scanStateFailScan(p, repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED, "")
		failing := scanStateOf(developer, project, repository)
		Expect(failing.GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_FAILING))
		Expect(failing.GetNextScanAt().AsTime()).To(BeTemporally(">", time.Now().Add(time.Minute)), "no sweep scans it soon")
		deployKey := scanStateCredential(developer, project, "parcel-tracker-deploy-key", newCredential{
			secret: repositorySSHKey(), metadata: map[string]any{"name": "parcel-tracker-deploy-key", "kind": "CREDENTIAL_KIND_SSH_KEY"},
		})

		updated := scanStateChangeCredential(developer, project, repository.GetId(), deployKey)

		Expect(updated.GetScanState().GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_SCANNING))
		waiting := scanStateWaitingScans(developer)
		Expect(waiting).To(HaveLen(1), "the new credential starts a scan without waiting for a sweep")
		Expect(waiting[0].GetPriority()).To(Equal(int32(jobs.PriorityInteractive)))
		taken := scanStateTakeScan(p)
		Expect(taken.scan.GetCredentialKind()).To(Equal(repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_SSH_KEY), "the scan reads with the new credential")
		scanStateRecord(p, taken, scanStateSuccess(taken.scan))
		Expect(scanStateOf(developer, project, repository).GetStatus()).To(Equal(repositoryv1alpha1.ScanStatus_SCAN_STATUS_SCANNED))
	})
})

func scanStateRepositories(m *member) repositoryv1alpha1connect.RepositoryServiceClient {
	return repositoryv1alpha1connect.NewRepositoryServiceClient(m.b.client)
}

// scanStateCredential creates a credential of the project and returns its ID.
func scanStateCredential(m *member, project *projectv1alpha1.Project, name string, credential newCredential) string {
	GinkgoHelper()
	kind := repositoryv1alpha1.CredentialKind(repositoryv1alpha1.CredentialKind_value[credential.metadata["kind"].(string)])
	res, err := scanStateRepositories(m).CreateCredential(context.Background(), &repositoryv1alpha1.CreateCredentialRequest{
		OrganisationId: m.organisationID,
		ProjectId:      project.GetId(),
		Credential:     &repositoryv1alpha1.Credential{Name: name, Kind: kind},
		Secret:         credential.secret,
		RequestId:      uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetCredential().GetId()
}

// scanStateRepositoryWith adds the repository of these tests, read with the
// credential.
func scanStateRepositoryWith(m *member, project *projectv1alpha1.Project, credentialID string) *repositoryv1alpha1.Repository {
	GinkgoHelper()
	res, err := scanStateRepositories(m).CreateRepository(context.Background(), &repositoryv1alpha1.CreateRepositoryRequest{
		OrganisationId: m.organisationID,
		ProjectId:      project.GetId(),
		Repository:     &repositoryv1alpha1.Repository{Url: scanStateURL, CredentialId: credentialID},
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetRepository()
}

// scanStateChangeCredential points the repository at another credential, from
// the state a Developer just read.
func scanStateChangeCredential(m *member, project *projectv1alpha1.Project, repositoryID, credentialID string) *repositoryv1alpha1.Repository {
	GinkgoHelper()
	var read *repositoryv1alpha1.Repository
	for _, r := range scanStateList(m, project) {
		if r.GetId() == repositoryID {
			read = r
		}
	}
	Expect(read).NotTo(BeNil())
	res, err := scanStateRepositories(m).UpdateRepository(context.Background(), &repositoryv1alpha1.UpdateRepositoryRequest{
		OrganisationId: m.organisationID,
		ProjectId:      project.GetId(),
		Repository:     &repositoryv1alpha1.Repository{Id: repositoryID, CredentialId: credentialID, Etag: read.GetEtag()},
		UpdateMask:     &fieldmaskpb.FieldMask{Paths: []string{"credential_id"}},
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetRepository()
}

func scanStateList(m *member, project *projectv1alpha1.Project) []*repositoryv1alpha1.Repository {
	GinkgoHelper()
	res, err := scanStateRepositories(m).ListRepositories(context.Background(), &repositoryv1alpha1.ListRepositoriesRequest{
		OrganisationId: m.organisationID, ProjectId: project.GetId(),
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetRepositories()
}

// scanStateOf is the scan state of the repository as m lists it.
func scanStateOf(m *member, project *projectv1alpha1.Project, repository *repositoryv1alpha1.Repository) *repositoryv1alpha1.ScanState {
	GinkgoHelper()
	for _, r := range scanStateList(m, project) {
		if r.GetId() == repository.GetId() {
			return r.GetScanState()
		}
	}
	Fail("the project lists no repository " + repository.GetId())
	return nil
}

// scanStatePressScanNow is the button "Scan now" of the Sources card.
func scanStatePressScanNow(m *member, project *projectv1alpha1.Project, repository *repositoryv1alpha1.Repository) *repositoryv1alpha1.Repository {
	GinkgoHelper()
	res, err := scanStateRepositories(m).ScanRepository(context.Background(), &repositoryv1alpha1.ScanRepositoryRequest{
		OrganisationId: m.organisationID, ProjectId: project.GetId(), RepositoryId: repository.GetId(),
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetRepository()
}

// scanStateWaitingScans lists the scans that wait for the scanner, as m sees
// them among the background jobs.
func scanStateWaitingScans(m *member) []*jobsv1alpha1.Job {
	GinkgoHelper()
	var waiting []*jobsv1alpha1.Job
	for _, job := range jobsListed(m) {
		if job.GetKind() == scanStateScanKind && job.GetState() == jobsv1alpha1.JobState_JOB_STATE_AVAILABLE {
			waiting = append(waiting, job)
		}
	}
	return waiting
}

// scanStateLeased is a call context that carries the lease of a job, as the
// jobs library of the scanner sends it (jobs spec §12, D-861).
func scanStateLeased(lease *jobsv1.LeaseRef) context.Context {
	ctx, call := connect.NewClientContext(context.Background())
	call.RequestHeader().Set("Konfidence-Lease", lease.GetJobId()+":"+lease.GetToken())
	return ctx
}

func scanStateJobsOfScanner(p *process) jobsv1connect.JobServiceClient {
	return jobsv1connect.NewJobServiceClient(p.internalClient("scanner"))
}

func scanStateScanner(p *process) scannerv1connect.ScannerServiceClient {
	return scannerv1connect.NewScannerServiceClient(p.internalClient("scanner"))
}

// scanStateClaim takes one waiting job of the kind from the queue, as the
// scanner does.
func scanStateClaim(p *process, queue, kind string) *jobsv1.Lease {
	GinkgoHelper()
	var lease *jobsv1.Lease
	Eventually(func() int {
		claimed, err := scanStateJobsOfScanner(p).Claim(context.Background(), &jobsv1.ClaimRequest{
			Queue: queue, Kinds: []string{kind}, Capacity: 1,
		})
		Expect(err).NotTo(HaveOccurred())
		if len(claimed.GetLeases()) == 1 {
			lease = claimed.GetLeases()[0]
		}
		return len(claimed.GetLeases())
	}, 15*time.Second, 100*time.Millisecond).Should(Equal(1), "the scanner takes a %s", kind)
	return lease
}

// scanStateRunSweep runs one sweep as the scanner does: it takes the sweep
// and asks the core to start the due scans.
func scanStateRunSweep(p *process) {
	GinkgoHelper()
	lease := scanStateClaim(p, scanStateSweepQueue, scanStateSweepKind)
	_, err := scanStateScanner(p).StartDueScans(scanStateLeased(lease.GetRef()), &scannerv1.StartDueScansRequest{})
	Expect(err).NotTo(HaveOccurred())
	_, err = scanStateJobsOfScanner(p).Complete(context.Background(), &jobsv1.CompleteRequest{
		Lease: lease.GetRef(), Outcome: &jobsv1.CompleteRequest_Ack{Ack: &jobsv1.Ack{}},
	})
	Expect(err).NotTo(HaveOccurred())
}

// scanStateTaken is a scan that the scanner took: its lease, its repository,
// and what the core asks it to scan.
type scanStateTaken struct {
	lease        *jobsv1.LeaseRef
	repositoryID string
	scan         *scannerv1.GetScanResponse
}

// scanStateTakeScan takes the waiting scan and asks the core what to scan,
// with a new job key as the scanner creates one per job (scanner spec §9).
func scanStateTakeScan(p *process) scanStateTaken {
	GinkgoHelper()
	lease := scanStateClaim(p, scanStateScanQueue, scanStateScanKind)
	var args jobsv1alpha1.ScanRepository
	Expect(lease.GetArgs().UnmarshalTo(&args)).To(Succeed())
	jobKey, err := hpke.MLKEM768X25519().GenerateKey()
	Expect(err).NotTo(HaveOccurred())
	scan, err := scanStateScanner(p).GetScan(scanStateLeased(lease.GetRef()), &scannerv1.GetScanRequest{
		RepositoryId: args.GetRepositoryId(), JobPublicKey: jobKey.PublicKey().Bytes(),
	})
	Expect(err).NotTo(HaveOccurred())
	return scanStateTaken{lease: lease.GetRef(), repositoryID: args.GetRepositoryId(), scan: scan}
}

// scanStateRecord reports the result of the taken scan, which finishes it.
func scanStateRecord(p *process, taken scanStateTaken, req *scannerv1.RecordScanRequest) {
	GinkgoHelper()
	req.RepositoryId = taken.repositoryID
	req.ScanStartedAt = taken.scan.GetScanStartedAt()
	_, err := scanStateScanner(p).RecordScan(scanStateLeased(taken.lease), req)
	Expect(err).NotTo(HaveOccurred())
}

// scanStateFailScan takes the waiting scan and reports the failure, as the
// scanner does when Git refuses it (scanner spec §10).
func scanStateFailScan(p *process, code repositoryv1alpha1.ScanError, param string) {
	GinkgoHelper()
	scanStateRecord(p, scanStateTakeScan(p), &scannerv1.RecordScanRequest{
		Result: &scannerv1.RecordScanRequest_Failure{Failure: &scannerv1.ScanFailure{
			Error: code, Param: param,
		}},
	})
}

// scanStateSucceedScan takes the waiting scan and reports a tip and a state
// for each path that the core named.
func scanStateSucceedScan(p *process) {
	GinkgoHelper()
	taken := scanStateTakeScan(p)
	scanStateRecord(p, taken, scanStateSuccess(taken.scan))
}

// scanStateSuccess is a successful result for every ref of the scan.
func scanStateSuccess(scan *scannerv1.GetScanResponse) *scannerv1.RecordScanRequest {
	success := &scannerv1.ScanSuccess{}
	for _, watched := range scan.GetRefs() {
		result := &scannerv1.RefResult{CommitSha: scanStateObjectID()}
		if branch := watched.GetBranch(); branch != "" {
			result.Ref = &scannerv1.RefResult_Branch{Branch: branch}
			result.MatchedRef = branch
		} else {
			result.Ref = &scannerv1.RefResult_TagPattern{TagPattern: watched.GetTagPattern()}
			result.MatchedRef = "v1.4.0"
		}
		for _, path := range watched.GetPaths() {
			result.Paths = append(result.Paths, &scannerv1.PathState{Path: path, ObjectId: scanStateObjectID()})
		}
		success.Refs = append(success.Refs, result)
	}
	return &scannerv1.RecordScanRequest{Result: &scannerv1.RecordScanRequest_Success{Success: success}}
}

// scanStateObjectID is a new Git object ID of SHA-1, 40 lowercase hex digits.
func scanStateObjectID() string {
	raw := make([]byte, 20)
	_, err := rand.Read(raw)
	Expect(err).NotTo(HaveOccurred())
	return hex.EncodeToString(raw)
}
