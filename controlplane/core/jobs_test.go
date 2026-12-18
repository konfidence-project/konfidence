package core_test

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/wrapperspb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/api/konfidence/internalapi/jobs/v1/jobsv1connect"
	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	"konfidence.cloud/api/konfidence/jobs/v1alpha1/jobsv1alpha1connect"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/internal/jobs"
)

// The people of the job tests.
const (
	jobsAdminEmail     = "lin.chen@acme.example"
	jobsDeveloperEmail = "jonas.berg@acme.example"
	jobsOutsiderEmail  = "mara.okafor@acme.example"
	jobsViewerEmail    = "priya.nair@acme.example"
)

// jobsBuilds is the queue of the builder in these tests. The catalog holds no
// queue yet (D-830).
var jobsBuilds = jobs.Queue{Name: "builds", Owner: "builder"}

// jobsPublicID is the prefix of the public ID of a job (jobs spec §12,
// D-854).
const jobsPublicID publicid.Kind = "job"

// jobsBuildRelease is a build of a release, which needs `release.create` on
// its project, as the build of the catalog example does (jobs spec §5).
var jobsBuildRelease = jobs.NewKind[*wrapperspb.StringValue](jobsBuilds).
	Timeout(15 * time.Minute).
	Attempts(10).
	Priority(jobs.PriorityNormal).
	Right("release.create")

var _ = Describe("the background jobs that a person sees", func() {
	var (
		p        *process
		stored   *core.TestJobs
		admin    *member
		payments *projectv1alpha1.Project
		billing  *projectv1alpha1.Project
	)

	BeforeEach(func() {
		component, s := core.NewTestComponentWithJobs(jobsBuilds)
		stored = s
		p = startReady(component, settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, "acme-robotics", jobsAdminEmail)
		payments = admin.b.createProject(admin.organisationID, "Payments")
		billing = admin.b.createProject(admin.organisationID, "Billing")
	})

	It("shows a Developer of another project none of the builds of a project, neither listed nor read", func() {
		jobsEnqueueBuild(stored, admin, payments)
		developer := p.memberWith(admin, jobsDeveloperEmail, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		seen := jobsListed(developer)
		Expect(seen).To(HaveLen(1), "a Developer of Payments sees its build")
		_, err := publicid.Parse(jobsPublicID, seen[0].GetId())
		Expect(err).NotTo(HaveOccurred(), "the build carries a public job ID")
		outsider := p.memberWith(admin, jobsOutsiderEmail, accessv1alpha1.Role_ROLE_DEVELOPER, billing.GetId())

		listed := jobsListed(outsider)
		_, err = jobsOf(outsider).GetJob(context.Background(), &jobsv1alpha1.GetJobRequest{JobId: seen[0].GetId()})

		Expect(listed).To(BeEmpty())
		Expect(outcome(err)).To(HavePrefix("not_found"))
	})

	It("does not let a Viewer of the project retry a dead build, and the build stays dead", func() {
		jobsEnqueueBuild(stored, admin, payments)
		jobsGiveUpBuild(p)
		viewer := p.memberWith(admin, jobsViewerEmail, accessv1alpha1.Role_ROLE_VIEWER, payments.GetId())
		dead := jobsListed(admin)
		Expect(dead).To(HaveLen(1), "the Administrator sees the dead build")

		_, err := jobsOf(viewer).RetryJob(context.Background(), &jobsv1alpha1.RetryJobRequest{JobId: dead[0].GetId()})

		Expect(outcome(err)).To(HavePrefix("not_found"))
		_, err = jobsOf(admin).RetryJob(context.Background(), &jobsv1alpha1.RetryJobRequest{JobId: dead[0].GetId()})
		Expect(err).NotTo(HaveOccurred(), "the build is still dead, so the Administrator retries it")
	})
})

// jobsOf is BackgroundJobService on the public port, in the browser of m.
func jobsOf(m *member) jobsv1alpha1connect.BackgroundJobServiceClient {
	return jobsv1alpha1connect.NewBackgroundJobServiceClient(m.b.client)
}

// jobsListed lists every job that m may see.
func jobsListed(m *member) []*jobsv1alpha1.Job {
	res, err := jobsOf(m).ListJobs(context.Background(), &jobsv1alpha1.ListJobsRequest{})
	Expect(err).NotTo(HaveOccurred())
	return res.GetJobs()
}

// jobsEnqueueBuild stores one build of a release of the project, as the
// creation of a release does.
func jobsEnqueueBuild(stored *core.TestJobs, admin *member, project *projectv1alpha1.Project) {
	organisationID, err := publicid.Parse(publicid.Organisation, admin.organisationID)
	Expect(err).NotTo(HaveOccurred())
	projectID, err := publicid.Parse(publicid.Project, project.GetId())
	Expect(err).NotTo(HaveOccurred())
	draft := jobsBuildRelease.Job(wrapperspb.String("release of " + project.GetName())).
		Scope(jobs.Scope{Organisation: organisationID.String(), Project: projectID.String()})
	Expect(stored.Enqueue(context.Background(), draft)).To(Succeed())
}

// jobsGiveUpBuild lets the builder take the waiting build and give it up, so
// the build is dead (jobs spec §10).
func jobsGiveUpBuild(p *process) {
	builder := jobsv1connect.NewJobServiceClient(p.internalClient("builder"))
	ctx := context.Background()
	claimed, err := builder.Claim(ctx, &jobsv1.ClaimRequest{
		Queue: jobsBuilds.Name, Kinds: []string{jobsBuildRelease.Name()}, Capacity: 1,
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(claimed.GetLeases()).To(HaveLen(1), "the builder takes the build")
	_, err = builder.Complete(ctx, &jobsv1.CompleteRequest{
		Lease:   claimed.GetLeases()[0].GetRef(),
		Outcome: &jobsv1.CompleteRequest_GiveUp{GiveUp: &jobsv1.GiveUp{Message: "the sources are gone"}},
	})
	Expect(err).NotTo(HaveOccurred())
}
