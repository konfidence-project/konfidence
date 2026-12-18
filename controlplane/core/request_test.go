package core_test

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The organisation and the Administrators whose creates these tests retry.
const (
	requestOrgSlug     = "fabrikam-retail"
	requestAdmin       = "lena.horvath@fabrikam.example"
	requestSecondAdmin = "tomas.lindqvist@fabrikam.example"
)

// The outcomes of a call that a client tells apart (request spec §5, project spec §9).
const (
	requestIDReused       = "failed_precondition REQUEST_ID_REUSED"
	requestInvalidRequest = "invalid_argument INVALID_REQUEST"
)

var _ = Describe("a create that a client retries with its request ID", func() {
	var (
		p          *process
		superadmin *browser
		admin      *member
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, requestOrgSlug, requestAdmin)
	})

	It("makes one project of a Terraform retry, and answers both calls the same", func() {
		requestID := uuid.NewString()
		first, err := projectCreate(admin, "checkout-api", "Checkout of the web shop", requestID)
		Expect(err).NotTo(HaveOccurred())
		second, err := projectCreate(admin, "checkout-api", "Checkout of the web shop", requestID)
		Expect(err).NotTo(HaveOccurred())

		Expect(proto.Equal(first, second)).To(BeTrue(), "first: %v\nsecond: %v", first, second)
		Expect(p.count(`SELECT count(*) FROM project.project`)).To(Equal(1))
	})

	It("refuses another project under a request ID that created one, and keeps one project", func() {
		requestID := uuid.NewString()
		_, err := projectCreate(admin, "checkout-api", "", requestID)
		Expect(err).NotTo(HaveOccurred())

		_, err = projectCreate(admin, "payments-api", "", requestID)
		Expect(outcome(err)).To(Equal(requestIDReused))
		Expect(p.count(`SELECT count(*) FROM project.project`)).To(Equal(1))
	})

	It("makes one project of two retries that arrive at the same time, and answers both the same", func() {
		requestID := uuid.NewString()
		release := p.requestHoldProjects()

		answers := make(chan *projectv1alpha1.CreateProjectResponse, 2)
		var wg sync.WaitGroup
		for range 2 {
			wg.Add(1)
			go func() {
				defer GinkgoRecover()
				defer wg.Done()
				created, err := projectCreate(admin, "checkout-api", "", requestID)
				Expect(err).NotTo(HaveOccurred())
				answers <- created
			}()
		}
		Eventually(p.waitingOnLocks, 10*time.Second, 20*time.Millisecond).Should(Equal(2),
			"both creates wait at the same time")
		release()
		wg.Wait()
		close(answers)

		var got []*projectv1alpha1.CreateProjectResponse
		for a := range answers {
			got = append(got, a)
		}
		Expect(got).To(HaveLen(2))
		Expect(proto.Equal(got[0], got[1])).To(BeTrue(), "first: %v\nsecond: %v", got[0], got[1])
		Expect(p.count(`SELECT count(*) FROM project.project`)).To(Equal(1))
	})

	It("creates the project when a client retries a refused create with a valid project", func() {
		requestID := uuid.NewString()
		_, err := projectCreate(admin, "   ", "", requestID)
		Expect(outcome(err)).To(Equal(requestInvalidRequest))

		created, err := projectCreate(admin, "checkout-api", "", requestID)
		Expect(err).NotTo(HaveOccurred())
		Expect(created.GetProject().GetName()).To(Equal("checkout-api"))
		Expect(p.count(`SELECT count(*) FROM project.project`)).To(Equal(1))
	})

	It("makes a project for each of two Administrators who send the same request ID", func() {
		second := p.memberWith(admin, requestSecondAdmin, accessv1alpha1.Role_ROLE_ADMINISTRATOR, "")
		requestID := uuid.NewString()

		first, err := projectCreate(admin, "checkout-api", "", requestID)
		Expect(err).NotTo(HaveOccurred())
		other, err := projectCreate(second, "checkout-api", "", requestID)
		Expect(err).NotTo(HaveOccurred())

		Expect(other.GetProject().GetId()).NotTo(Equal(first.GetProject().GetId()))
		Expect(p.count(`SELECT count(*) FROM project.project`)).To(Equal(2))
	})

	It("makes a second project when a client sends a request ID again after a day", func() {
		requestID := uuid.NewString()
		first, err := projectCreate(admin, "checkout-api", "", requestID)
		Expect(err).NotTo(HaveOccurred())
		p.sql(`UPDATE request.request SET expires_at = now() - interval '1 second'`)

		again, err := projectCreate(admin, "checkout-api", "", requestID)
		Expect(err).NotTo(HaveOccurred())
		Expect(again.GetProject().GetId()).NotTo(Equal(first.GetProject().GetId()))
		Expect(p.count(`SELECT count(*) FROM project.project`)).To(Equal(2))
	})

	It("removes old request IDs while clients create", func() {
		p.sql(`INSERT INTO request.request (caller_id, method, request_id, request_hash, response, expires_at)
			SELECT gen_random_uuid(), '/konfidence.project.v1alpha1.ProjectService/CreateProject',
			       gen_random_uuid(), sha256(n::text::bytea), ''::bytea, now() - interval '2 days'
			FROM generate_series(1, 150) AS n`)

		_, err := projectCreate(admin, "checkout-api", "", uuid.NewString())
		Expect(err).NotTo(HaveOccurred())

		Expect(p.count(`SELECT count(*) FROM request.request WHERE expires_at <= now()`)).To(BeNumerically("<=", 50))
	})
})

// requestHoldProjects keeps every new project waiting, as a slow database does,
// until the returned release runs. Creates that wait then go on at the same time.
func (p *process) requestHoldProjects() (release func()) {
	ctx := context.Background()
	tx, err := p.dbConn(ctx).Begin(ctx)
	Expect(err).NotTo(HaveOccurred())
	_, err = tx.Exec(ctx, `LOCK TABLE project.project IN EXCLUSIVE MODE`)
	Expect(err).NotTo(HaveOccurred())
	var once sync.Once
	release = func() { once.Do(func() { Expect(tx.Commit(ctx)).To(Succeed()) }) }
	DeferCleanup(release)
	return release
}
