package core_test

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// The people of the binding tests.
const (
	bindingAdminEmail     = "lin.chen@acme.example"
	bindingSecondAdmin    = "omar.haddad@acme.example"
	bindingMemberEmail    = "jonas.berg@acme.example"
	bindingColleagueEmail = "mara.okafor@acme.example"
	bindingOwnerEmail     = "priya.nair@acme.example"
	bindingOutsiderEmail  = "kofi.mensah@umbra.example"
)

// The outcomes of a binding call that a client tells apart (binding spec §6.1).
const (
	bindingNotAMember             = "failed_precondition NOT_A_MEMBER"
	bindingExists                 = "already_exists BINDING_EXISTS"
	bindingAdministratorOnProject = "invalid_argument ADMINISTRATOR_ON_PROJECT"
	bindingStaleEtag              = "aborted STALE_ETAG"
	bindingLastAdministrator      = "failed_precondition LAST_ADMINISTRATOR"
)

var _ = Describe("the roles of the people of an organisation", func() {
	var (
		p          *process
		superadmin *browser
		admin      *member
		payments   *projectv1alpha1.Project
		billing    *projectv1alpha1.Project
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, "acme-robotics", bindingAdminEmail)
		payments = admin.b.createProject(admin.organisationID, "Payments")
		billing = admin.b.createProject(admin.organisationID, "Billing")
	})

	It("lets an Administrator make a member a Developer on a project, so the member reads the project and People lists them", func() {
		jonas := p.memberWith(admin, bindingMemberEmail, accessv1alpha1.Role_ROLE_VIEWER, billing.GetId())

		_, err := bindingCreate(admin, payments.GetId(), jonas.accountID, accessv1alpha1.Role_ROLE_DEVELOPER, uuid.NewString())

		Expect(err).NotTo(HaveOccurred())
		read, err := jonas.b.projects().GetProject(context.Background(), &projectv1alpha1.GetProjectRequest{
			OrganisationId: jonas.organisationID, ProjectId: payments.GetId(),
		})
		Expect(err).NotTo(HaveOccurred(), "the new Developer reads the project")
		Expect(read.GetProject().GetName()).To(Equal("Payments"))
		listed := bindingOf(bindingPeople(admin, payments.GetId(), "", false), jonas.accountID)
		Expect(listed).NotTo(BeNil(), "People of the project lists the member")
		Expect(listed.GetRole()).To(Equal(accessv1alpha1.Role_ROLE_DEVELOPER))
		Expect(listed.GetProjectId()).To(Equal(payments.GetId()))
	})

	It("refuses a role for a person who is no member of the organisation, and binds nobody", func() {
		outsider := p.organisationWithAdministrator(superadmin, "umbra-foods", bindingOutsiderEmail)

		_, err := bindingCreate(admin, payments.GetId(), outsider.accountID, accessv1alpha1.Role_ROLE_DEVELOPER, uuid.NewString())

		Expect(outcome(err)).To(Equal(bindingNotAMember))
		Expect(bindingOf(bindingPeople(admin, payments.GetId(), "", true), outsider.accountID)).To(BeNil(),
			"People of the project does not list the person")
	})

	It("refuses a second role for a member on the same project, and keeps the first", func() {
		jonas := p.memberWith(admin, bindingMemberEmail, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())

		_, err := bindingCreate(admin, payments.GetId(), jonas.accountID, accessv1alpha1.Role_ROLE_VIEWER, uuid.NewString())

		Expect(outcome(err)).To(Equal(bindingExists))
		listed := bindingPeople(admin, payments.GetId(), "", false)
		Expect(bindingAll(listed, jonas.accountID)).To(HaveLen(1), "the member holds one role on the project")
		Expect(bindingOf(listed, jonas.accountID).GetRole()).To(Equal(accessv1alpha1.Role_ROLE_DEVELOPER))
	})

	It("refuses the Administrator role on a project, and binds nobody", func() {
		jonas := p.memberWith(admin, bindingMemberEmail, accessv1alpha1.Role_ROLE_VIEWER, billing.GetId())

		_, err := bindingCreate(admin, payments.GetId(), jonas.accountID, accessv1alpha1.Role_ROLE_ADMINISTRATOR, uuid.NewString())

		Expect(outcome(err)).To(Equal(bindingAdministratorOnProject))
		Expect(bindingOf(bindingPeople(admin, payments.GetId(), "", true), jonas.accountID)).To(BeNil(),
			"People of the project does not list the member")
	})

	It("answers a retried grant with the same binding, and grants the role once", func() {
		jonas := p.memberWith(admin, bindingMemberEmail, accessv1alpha1.Role_ROLE_VIEWER, billing.GetId())
		requestID := uuid.NewString()

		first, err := bindingCreate(admin, payments.GetId(), jonas.accountID, accessv1alpha1.Role_ROLE_DEVELOPER, requestID)
		Expect(err).NotTo(HaveOccurred())
		retried, err := bindingCreate(admin, payments.GetId(), jonas.accountID, accessv1alpha1.Role_ROLE_DEVELOPER, requestID)

		Expect(err).NotTo(HaveOccurred())
		Expect(proto.Equal(first, retried)).To(BeTrue(), "first %v, retried %v", first, retried)
		Expect(bindingAll(bindingPeople(admin, payments.GetId(), "", false), jonas.accountID)).To(HaveLen(1))
	})

	It("refuses a role change from an outdated read, and keeps the role of the change before", func() {
		jonas := p.memberWith(admin, bindingMemberEmail, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		read := bindingOf(bindingPeople(admin, payments.GetId(), "", false), jonas.accountID)
		Expect(bindingUpdateRole(admin, payments.GetId(), read, accessv1alpha1.Role_ROLE_VIEWER)).To(Succeed())

		err := bindingUpdateRole(admin, payments.GetId(), read, accessv1alpha1.Role_ROLE_PRODUCT_MANAGER)

		Expect(outcome(err)).To(Equal(bindingStaleEtag))
		Expect(bindingOf(bindingPeople(admin, payments.GetId(), "", false), jonas.accountID).GetRole()).To(
			Equal(accessv1alpha1.Role_ROLE_VIEWER))
	})

	It("keeps the last Administrator of an organisation when they make themselves a Developer", func() {
		Expect(admin.b.confirmWithCode(admin)).To(Succeed())
		own := bindingOf(bindingPeople(admin, payments.GetId(), "", true), admin.accountID)
		Expect(own).NotTo(BeNil())

		err := bindingUpdateRole(admin, "", own, accessv1alpha1.Role_ROLE_DEVELOPER)

		Expect(outcome(err)).To(Equal(bindingLastAdministrator))
		Expect(bindingOf(bindingPeople(admin, payments.GetId(), "", true), admin.accountID).GetRole()).To(
			Equal(accessv1alpha1.Role_ROLE_ADMINISTRATOR))
	})

	It("keeps one Administrator when two Administrators remove each other at the same time", func() {
		omar := p.memberWith(admin, bindingSecondAdmin, accessv1alpha1.Role_ROLE_ADMINISTRATOR, "")
		Expect(admin.b.confirmWithCode(admin)).To(Succeed())
		Expect(omar.b.confirmWithCode(omar)).To(Succeed())
		people := bindingPeople(admin, payments.GetId(), "", true)
		linsRole := bindingOf(people, admin.accountID)
		omarsRole := bindingOf(people, omar.accountID)
		Expect(linsRole.GetRole()).To(Equal(accessv1alpha1.Role_ROLE_ADMINISTRATOR))
		Expect(omarsRole.GetRole()).To(Equal(accessv1alpha1.Role_ROLE_ADMINISTRATOR))

		// Both removals pass their access check before either writes, as two
		// clicks within the same moment do.
		release := p.bindingHoldOrganisation(admin.organisationID)
		removals := make(chan removal, 2)
		go func() {
			defer GinkgoRecover()
			removals <- removal{by: admin, err: bindingDelete(admin, linsRole.GetOrganisationId(), omarsRole)}
		}()
		go func() {
			defer GinkgoRecover()
			removals <- removal{by: omar, err: bindingDelete(omar, omarsRole.GetOrganisationId(), linsRole)}
		}()
		Eventually(p.waitingOnLocks, 5*time.Second, 20*time.Millisecond).Should(Equal(2), "both removals wait for the organisation")
		release()

		var outcomes []string
		var survivor *member
		for range 2 {
			var r removal
			Eventually(removals, 5*time.Second).Should(Receive(&r))
			outcomes = append(outcomes, outcome(r.err))
			if r.err == nil {
				survivor = r.by
			}
		}
		Expect(outcomes).To(ConsistOf(setupSucceeded, bindingLastAdministrator))
		var administrators []string
		for _, b := range bindingPeople(survivor, payments.GetId(), `role = "administrator"`, true) {
			administrators = append(administrators, b.GetAccountId())
		}
		Expect(administrators).To(Equal([]string{survivor.accountID}), "the one who removed the other stays Administrator")
	})

	It("shows a Developer of the organisation in People of a project without a project of their own", func() {
		mara := p.memberWith(admin, bindingColleagueEmail, accessv1alpha1.Role_ROLE_DEVELOPER, "")

		listed := bindingOf(bindingPeople(mara, payments.GetId(), "", true), mara.accountID)

		Expect(listed).NotTo(BeNil(), "People of the project lists the Developer of the organisation")
		Expect(listed.GetRole()).To(Equal(accessv1alpha1.Role_ROLE_DEVELOPER))
		Expect(listed.GetProjectId()).To(BeEmpty())
		Expect(listed.GetInherited()).To(BeTrue())
	})

	It("lets a Project owner narrow People of their project to its Viewers", func() {
		owner := p.memberWith(admin, bindingOwnerEmail, accessv1alpha1.Role_ROLE_PROJECT_OWNER, payments.GetId())
		jonas := p.memberWith(admin, bindingMemberEmail, accessv1alpha1.Role_ROLE_VIEWER, payments.GetId())
		mara := p.memberWith(admin, bindingColleagueEmail, accessv1alpha1.Role_ROLE_VIEWER, payments.GetId())
		p.memberWith(admin, "ines.duarte@acme.example", accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		p.memberWith(admin, "tomas.reyes@acme.example", accessv1alpha1.Role_ROLE_VIEWER, billing.GetId())

		viewers := bindingPeople(owner, payments.GetId(), `role = "viewer"`, false)

		var accounts []string
		for _, b := range viewers {
			Expect(b.GetRole()).To(Equal(accessv1alpha1.Role_ROLE_VIEWER))
			Expect(b.GetProjectId()).To(Equal(payments.GetId()))
			accounts = append(accounts, b.GetAccountId())
		}
		Expect(accounts).To(ConsistOf(jonas.accountID, mara.accountID))
	})
})

// removal is the answer to one removal of a binding, and who asked for it.
type removal struct {
	by  *member
	err error
}

// bindingCreate grants a role to an account. An empty projectID grants it on
// the organisation of by.
func bindingCreate(by *member, projectID, accountID string, role accessv1alpha1.Role, requestID string) (*accessv1alpha1.Binding, error) {
	res, err := by.b.bindings().CreateBinding(context.Background(), &accessv1alpha1.CreateBindingRequest{
		OrganisationId: by.organisationID,
		ProjectId:      projectID,
		Binding:        &accessv1alpha1.Binding{AccountId: accountID, Role: role},
		RequestId:      requestID,
	})
	if err != nil {
		return nil, err
	}
	return res.GetBinding(), nil
}

// bindingPeople is People of a project as by sees it, in one page.
func bindingPeople(by *member, projectID, filter string, inherited bool) []*accessv1alpha1.Binding {
	res, err := by.b.bindings().ListBindings(context.Background(), &accessv1alpha1.ListBindingsRequest{
		OrganisationId: by.organisationID, ProjectId: projectID, Filter: filter, PageSize: 100, IncludeInherited: inherited,
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(res.GetNextPageToken()).To(BeEmpty(), "People fits one page")
	return res.GetBindings()
}

// bindingUpdateRole changes the role of a binding as by read it. An empty
// projectID changes a binding on the organisation.
func bindingUpdateRole(by *member, projectID string, read *accessv1alpha1.Binding, role accessv1alpha1.Role) error {
	_, err := by.b.bindings().UpdateBinding(context.Background(), &accessv1alpha1.UpdateBindingRequest{
		OrganisationId: by.organisationID,
		ProjectId:      projectID,
		Binding:        &accessv1alpha1.Binding{Id: read.GetId(), Role: role, Etag: read.GetEtag()},
		UpdateMask:     &fieldmaskpb.FieldMask{Paths: []string{"role"}},
	})
	return err
}

// bindingDelete removes a binding on the organisation as by read it.
func bindingDelete(by *member, organisationID string, read *accessv1alpha1.Binding) error {
	_, err := by.b.bindings().DeleteBinding(context.Background(), &accessv1alpha1.DeleteBindingRequest{
		OrganisationId: organisationID, Id: read.GetId(), Etag: read.GetEtag(),
	})
	return err
}

// bindingOf returns the one binding of the account in the list, or nil.
func bindingOf(list []*accessv1alpha1.Binding, accountID string) *accessv1alpha1.Binding {
	found := bindingAll(list, accountID)
	Expect(len(found)).To(BeNumerically("<=", 1), "the account holds one binding in the list")
	if len(found) == 0 {
		return nil
	}
	return found[0]
}

func bindingAll(list []*accessv1alpha1.Binding, accountID string) []*accessv1alpha1.Binding {
	var found []*accessv1alpha1.Binding
	for _, b := range list {
		if b.GetAccountId() == accountID {
			found = append(found, b)
		}
	}
	return found
}

// bindingHoldOrganisation keeps every change of the roles of the organisation
// waiting, as a busy database does, until the returned release runs.
func (p *process) bindingHoldOrganisation(organisationID string) (release func()) {
	id, err := publicid.Parse(publicid.Organisation, organisationID)
	Expect(err).NotTo(HaveOccurred())
	ctx := context.Background()
	tx, err := p.dbConn(ctx).Begin(ctx)
	Expect(err).NotTo(HaveOccurred())
	_, err = tx.Exec(ctx, `SELECT 1 FROM organisation.organisation WHERE id = $1 FOR UPDATE`, id)
	Expect(err).NotTo(HaveOccurred())
	var once sync.Once
	release = func() { once.Do(func() { Expect(tx.Commit(ctx)).To(Succeed()) }) }
	DeferCleanup(release)
	return release
}
