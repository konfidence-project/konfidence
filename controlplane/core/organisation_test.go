package core_test

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	superadminv1alpha1 "konfidence.cloud/api/konfidence/superadmin/v1alpha1"
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// The organisation of most of these tests.
const (
	orgName       = "Acme Robotics"
	orgSlug       = "acme-robotics"
	orgAdminEmail = "lin.chen@acme.example"
	orgAdminName  = "Lin Chen"
	// orgAdminPassword is the password the first administrator chooses.
	orgAdminPassword = "correct horse battery staple"
)

// The outcomes of an organisation call that a client tells apart (organisation spec §6).
const (
	orgSlugUnavailable     = "already_exists SLUG_UNAVAILABLE"
	orgInvalidRequest      = "invalid_argument INVALID_REQUEST"
	orgUnauthenticated     = "unauthenticated UNAUTHENTICATED"
	orgPermissionDenied    = "permission_denied PERMISSION_DENIED"
	orgAdministratorActive = "failed_precondition ADMINISTRATOR_ACTIVE"
	orgNotFound            = "not_found NOT_FOUND"
	orgStaleEtag           = "aborted STALE_ETAG"
)

const orgInviteLifetime = 7 * 24 * time.Hour

var _ = Describe("the organisations of an installation", func() {
	var (
		p          *process
		superadmin *browser
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
	})

	It("lets a superadmin create an organisation, and gives out the invite link for its first administrator", func() {
		created, err := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)

		Expect(err).NotTo(HaveOccurred())
		p.orgInviteToken(created.GetInviteLink())
		Expect(created.GetInviteLink().GetEmail()).To(Equal(orgAdminEmail))

		list := superadmin.orgList(0, "")
		Expect(list.GetOrganisations()).To(HaveLen(1))
		listed := list.GetOrganisations()[0]
		Expect(listed.GetId()).To(Equal(created.GetOrganisation().GetId()))
		Expect(listed.GetId()).To(HavePrefix("org_"))
		Expect(listed.GetName()).To(Equal(orgName))
		Expect(listed.GetSlug()).To(Equal(orgSlug))
		administrator := orgOnlyAdministrator(listed)
		Expect(administrator.GetEmail()).To(Equal(orgAdminEmail))
		Expect(administrator.GetState()).To(Equal(organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_INVITED))
	})

	It("refuses an address that another organisation holds, and keeps only the first organisation", func() {
		_, err := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)
		Expect(err).NotTo(HaveOccurred())

		_, err = superadmin.orgCreate("Acme Robotics Europe", orgSlug, "omar.haddad@acme.example")

		Expect(outcome(err)).To(Equal(orgSlugUnavailable))
		list := superadmin.orgList(0, "")
		Expect(list.GetOrganisations()).To(HaveLen(1))
		Expect(list.GetOrganisations()[0].GetName()).To(Equal(orgName))
	})

	It("refuses an address that the UI needs exactly as it refuses a taken one", func() {
		_, err := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)
		Expect(err).NotTo(HaveOccurred())
		_, taken := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)

		_, reserved := superadmin.orgCreate("Login Systems", "login", orgAdminEmail)

		Expect(outcome(reserved)).To(Equal(orgSlugUnavailable))
		Expect(reserved).To(MatchError(taken.Error()))
		Expect(superadmin.orgList(0, "").GetTotalSize()).To(BeEquivalentTo(1))
	})

	It("refuses an unusable address, and names the field to correct", func() {
		_, err := superadmin.orgCreate(orgName, "-acme", orgAdminEmail)

		Expect(outcome(err)).To(Equal(orgInvalidRequest))
		_, bad := errorDetails(err)
		Expect(violatedFields(bad)).To(ConsistOf("slug"))
		Expect(superadmin.orgList(0, "").GetOrganisations()).To(BeEmpty())
	})

	It("ends the earlier invite link with a new one, which works for 7 days", func() {
		created, err := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)
		Expect(err).NotTo(HaveOccurred())
		earlier := p.orgInviteToken(created.GetInviteLink())

		renewed := superadmin.orgNewInviteLink(created.GetOrganisation())

		token := p.orgInviteToken(renewed)
		Expect(token).NotTo(Equal(earlier))
		Expect(renewed.GetEmail()).To(Equal(orgAdminEmail))
		Expect(renewed.GetExpireTime().AsTime()).To(BeTemporally("~", time.Now().Add(orgInviteLifetime), time.Minute))
		live, expiresAt := p.orgLiveInvites()
		Expect(live).To(Equal([][]byte{tokenHash(token)}), "only the new link is live")
		Expect(expiresAt).To(HaveLen(1))
		Expect(expiresAt[0]).To(BeTemporally("~", time.Now().Add(orgInviteLifetime), time.Minute))
	})

	It("shows an invite that ran out as expired, until a superadmin creates a new link", func() {
		created, err := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)
		Expect(err).NotTo(HaveOccurred())

		p.sql(`UPDATE account.link SET expires_at = now() - interval '1 second' WHERE kind = 'invite'`)

		Expect(orgOnlyAdministrator(superadmin.orgBySlug(orgSlug)).GetState()).To(
			Equal(organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_INVITE_EXPIRED))

		superadmin.orgNewInviteLink(created.GetOrganisation())

		administrator := orgOnlyAdministrator(superadmin.orgBySlug(orgSlug))
		Expect(administrator.GetState()).To(Equal(organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_INVITED))
		Expect(administrator.GetEmail()).To(Equal(orgAdminEmail))
	})

	DescribeTable("opens nothing to a person without a session",
		func(ctx SpecContext, call func(ctx context.Context, stranger *browser, o *organisationv1alpha1.Organisation) error) {
			created, err := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)
			Expect(err).NotTo(HaveOccurred())

			Expect(outcome(call(ctx, p.newBrowser(), created.GetOrganisation()))).To(Equal(orgUnauthenticated))

			Expect(superadmin.orgList(0, "").GetTotalSize()).To(BeEquivalentTo(1))
			live, _ := p.orgLiveInvites()
			Expect(live).To(Equal([][]byte{tokenHash(p.orgInviteToken(created.GetInviteLink()))}), "the first invite still works")
		},
		Entry("not the list of organisations", func(ctx context.Context, b *browser, _ *organisationv1alpha1.Organisation) error {
			_, err := b.organisations().ListOrganisations(ctx, &organisationv1alpha1.ListOrganisationsRequest{})
			return err
		}),
		Entry("not one organisation and its administrator", func(ctx context.Context, b *browser, o *organisationv1alpha1.Organisation) error {
			_, err := b.organisations().GetOrganisationBySlug(ctx, &organisationv1alpha1.GetOrganisationBySlugRequest{Slug: o.GetSlug()})
			return err
		}),
		Entry("not a new organisation", func(_ context.Context, b *browser, _ *organisationv1alpha1.Organisation) error {
			_, err := b.orgCreate("Umbra Foods", "umbra-foods", orgAdminEmail)
			return err
		}),
		Entry("not a new invite link", func(ctx context.Context, b *browser, o *organisationv1alpha1.Organisation) error {
			_, err := b.organisations().CreateInviteLink(ctx, &organisationv1alpha1.CreateInviteLinkRequest{OrganisationId: o.GetId()})
			return err
		}),
		Entry("not the list of superadmins", func(ctx context.Context, b *browser, _ *organisationv1alpha1.Organisation) error {
			_, err := b.superadmins().ListSuperadmins(ctx, &superadminv1alpha1.ListSuperadminsRequest{})
			return err
		}),
	)

	It("shows an administrator who accepted the invite as active, and gives out no further invite link", func() {
		created, err := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)
		Expect(err).NotTo(HaveOccurred())

		p.newBrowser().joinWithPassword(p.orgInviteToken(created.GetInviteLink()), orgAdminName, orgAdminPassword)

		administrator := orgOnlyAdministrator(superadmin.orgBySlug(orgSlug))
		Expect(administrator.GetState()).To(Equal(organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_ACTIVE))
		Expect(administrator.GetEmail()).To(Equal(orgAdminEmail))
		Expect(administrator.GetAccountId()).To(Equal(p.orgMemberID(orgAdminEmail)))
		Expect(administrator.GetInviteExpireTime()).To(BeNil(), "an active administrator has no invite that runs out")

		_, err = superadmin.organisations().CreateInviteLink(context.Background(),
			&organisationv1alpha1.CreateInviteLinkRequest{OrganisationId: created.GetOrganisation().GetId()})

		Expect(outcome(err)).To(Equal(orgAdministratorActive))
		live, _ := p.orgLiveInvites()
		Expect(live).To(BeEmpty(), "no invite link works for the organisation")
		Expect(orgOnlyAdministrator(superadmin.orgBySlug(orgSlug)).GetState()).To(
			Equal(organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_ACTIVE))
	})

	Context("when a member of one organisation calls", func() {
		var (
			member *browser
			other  *organisationv1alpha1.CreateOrganisationResponse
		)

		BeforeEach(func() {
			created, err := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)
			Expect(err).NotTo(HaveOccurred())
			member = p.newBrowser()
			member.joinWithPassword(p.orgInviteToken(created.GetInviteLink()), orgAdminName, orgAdminPassword)

			other, err = superadmin.orgCreate("Umbra Foods", "umbra-foods", "omar.haddad@umbra.example")
			Expect(err).NotTo(HaveOccurred())
		})

		DescribeTable("refuses the organisations of the installation to a member, and changes nothing",
			func(ctx SpecContext, call func(ctx context.Context, member *browser, o *organisationv1alpha1.Organisation) error) {
				Expect(outcome(call(ctx, member, other.GetOrganisation()))).To(Equal(orgPermissionDenied))

				Expect(superadmin.orgList(0, "").GetTotalSize()).To(BeEquivalentTo(2))
				live, _ := p.orgLiveInvites()
				Expect(live).To(Equal([][]byte{tokenHash(p.orgInviteToken(other.GetInviteLink()))}),
					"the invite of the other organisation still works")
			},
			Entry("not the list of organisations", func(ctx context.Context, b *browser, _ *organisationv1alpha1.Organisation) error {
				_, err := b.organisations().ListOrganisations(ctx, &organisationv1alpha1.ListOrganisationsRequest{})
				return err
			}),
			Entry("not another organisation and its administrator", func(ctx context.Context, b *browser, o *organisationv1alpha1.Organisation) error {
				_, err := b.organisations().GetOrganisationBySlug(ctx, &organisationv1alpha1.GetOrganisationBySlugRequest{Slug: o.GetSlug()})
				return err
			}),
			Entry("not their own organisation and its administrator", func(ctx context.Context, b *browser, _ *organisationv1alpha1.Organisation) error {
				_, err := b.organisations().GetOrganisationBySlug(ctx, &organisationv1alpha1.GetOrganisationBySlugRequest{Slug: orgSlug})
				return err
			}),
			Entry("not a new organisation", func(_ context.Context, b *browser, _ *organisationv1alpha1.Organisation) error {
				_, err := b.orgCreate("Nordwind Energy", "nordwind-energy", "lin.chen@acme.example")
				return err
			}),
			Entry("not a new invite link", func(ctx context.Context, b *browser, o *organisationv1alpha1.Organisation) error {
				_, err := b.organisations().CreateInviteLink(ctx, &organisationv1alpha1.CreateInviteLinkRequest{OrganisationId: o.GetId()})
				return err
			}),
		)
	})

	It("lets a superadmin page through many organisations, the oldest first and none twice", func() {
		for _, slug := range []string{"umbra-foods", "acme-robotics", "nordwind-energy"} {
			_, err := superadmin.orgCreate(orgName, slug, orgAdminEmail)
			Expect(err).NotTo(HaveOccurred())
		}

		first := superadmin.orgList(2, "")
		Expect(first.GetNextPageToken()).NotTo(BeEmpty())
		second := superadmin.orgList(2, first.GetNextPageToken())

		Expect(orgSlugs(first)).To(Equal([]string{"umbra-foods", "acme-robotics"}))
		Expect(orgSlugs(second)).To(Equal([]string{"nordwind-energy"}))
		Expect(second.GetNextPageToken()).To(BeEmpty(), "the second page is the last one")
		Expect(first.GetTotalSize()).To(BeEquivalentTo(3))
		Expect(second.GetTotalSize()).To(BeEquivalentTo(3))
	})

	It("logs a new organisation without its name, its address, its administrator, or the invite link", func() {
		created, err := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)
		Expect(err).NotTo(HaveOccurred())
		token := p.orgInviteToken(created.GetInviteLink())

		Eventually(func() []string { return linesWith(p.logs.String(), "organisation created") },
			5*time.Second, 20*time.Millisecond).Should(HaveLen(1))

		logs := p.logs.String()
		for _, secret := range []string{orgName, orgSlug, orgAdminEmail, token} {
			Expect(logs).NotTo(ContainSubstring(secret))
		}
	})
})

var _ = Describe("the settings of an organisation", func() {
	var (
		p          *process
		superadmin *browser
		admin      *member
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, orgSlug, orgAdminEmail)
	})

	It("keeps project owners of a new organisation from inviting", func() {
		Expect(orgSettings(admin).GetProjectOwnersInvite()).To(BeFalse())
	})

	It("lets an Administrator allow project owners to invite", func() {
		_, err := orgUpdateSettings(admin.b, admin.organisationID, orgSettings(admin).GetEtag(), true)

		Expect(err).NotTo(HaveOccurred())
		Expect(orgSettings(admin).GetProjectOwnersInvite()).To(BeTrue())
	})

	It("refuses a Project owner who changes the switch, and keeps it off", func() {
		project := admin.b.createProject(admin.organisationID, "Payments")
		owner := p.memberWith(admin, "priya.nair@acme.example", accessv1alpha1.Role_ROLE_PROJECT_OWNER, project.GetId())

		_, err := orgUpdateSettings(owner.b, admin.organisationID, orgSettings(admin).GetEtag(), true)

		Expect(outcome(err)).To(Equal(orgPermissionDenied))
		Expect(orgSettings(admin).GetProjectOwnersInvite()).To(BeFalse())
	})

	It("refuses the second of two Administrators who change the switch from the same read", func() {
		omar := p.memberWith(admin, "omar.haddad@acme.example", accessv1alpha1.Role_ROLE_ADMINISTRATOR, "")
		etag := orgSettings(admin).GetEtag()
		Expect(orgSettings(omar).GetEtag()).To(Equal(etag), "both read the same version")

		_, first := orgUpdateSettings(admin.b, admin.organisationID, etag, true)
		_, second := orgUpdateSettings(omar.b, omar.organisationID, etag, false)

		Expect(first).NotTo(HaveOccurred())
		Expect(outcome(second)).To(Equal(orgStaleEtag))
		Expect(orgSettings(admin).GetProjectOwnersInvite()).To(BeTrue(), "the first change stays")
	})

	It("hides the switch from a superadmin, and keeps it off", func() {
		_, err := orgUpdateSettings(superadmin, admin.organisationID, orgSettings(admin).GetEtag(), true)

		Expect(outcome(err)).To(Equal(orgNotFound))
		Expect(orgSettings(admin).GetProjectOwnersInvite()).To(BeFalse())
	})
})

// orgSettings reads the settings of the organisation of m.
func orgSettings(m *member) *organisationv1alpha1.OrganisationSettings {
	res, err := m.b.organisationSettings().GetOrganisationSettings(context.Background(),
		&organisationv1alpha1.GetOrganisationSettingsRequest{OrganisationId: m.organisationID})
	Expect(err).NotTo(HaveOccurred())
	return res.GetSettings()
}

// orgUpdateSettings sets the switch of D-784 as b, from the read of etag.
func orgUpdateSettings(b *browser, organisationID, etag string, projectOwnersInvite bool) (*organisationv1alpha1.OrganisationSettings, error) {
	res, err := b.organisationSettings().UpdateOrganisationSettings(context.Background(),
		&organisationv1alpha1.UpdateOrganisationSettingsRequest{
			Settings: &organisationv1alpha1.OrganisationSettings{
				OrganisationId: organisationID, ProjectOwnersInvite: projectOwnersInvite, Etag: etag,
			},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"project_owners_invite"}},
		})
	return res.GetSettings(), err
}

func (b *browser) orgCreate(name, slug, administratorEmail string) (*organisationv1alpha1.CreateOrganisationResponse, error) {
	return b.organisations().CreateOrganisation(context.Background(), &organisationv1alpha1.CreateOrganisationRequest{
		Name: name, Slug: slug, AdministratorEmail: administratorEmail,
	})
}

func (b *browser) orgList(pageSize int32, pageToken string) *organisationv1alpha1.ListOrganisationsResponse {
	res, err := b.organisations().ListOrganisations(context.Background(), &organisationv1alpha1.ListOrganisationsRequest{
		PageSize: pageSize, PageToken: pageToken,
	})
	Expect(err).NotTo(HaveOccurred())
	return res
}

func (b *browser) orgBySlug(slug string) *organisationv1alpha1.Organisation {
	res, err := b.organisations().GetOrganisationBySlug(context.Background(),
		&organisationv1alpha1.GetOrganisationBySlugRequest{Slug: slug})
	Expect(err).NotTo(HaveOccurred())
	return res.GetOrganisation()
}

func (b *browser) orgNewInviteLink(o *organisationv1alpha1.Organisation) *organisationv1alpha1.InviteLink {
	res, err := b.organisations().CreateInviteLink(context.Background(),
		&organisationv1alpha1.CreateInviteLinkRequest{OrganisationId: o.GetId()})
	Expect(err).NotTo(HaveOccurred())
	return res.GetInviteLink()
}

// orgInviteToken returns the token of an invite link, which must open the
// invite page of the installation.
func (p *process) orgInviteToken(link *organisationv1alpha1.InviteLink) string {
	token, found := strings.CutPrefix(link.GetUrl(), p.origin+"/invite#")
	Expect(found).To(BeTrue(), "the link %q opens no invite page of %s", link.GetUrl(), p.origin)
	Expect(token).NotTo(BeEmpty())
	return token
}

// orgLiveInvites returns the token hash and the expiry of every invite in the
// database that still works.
func (p *process) orgLiveInvites() (hashes [][]byte, expiresAt []time.Time) {
	ctx := context.Background()
	rows, err := p.dbConn(ctx).Query(ctx, `SELECT token_hash, expires_at FROM account.link
		WHERE kind = 'invite' AND ended_at IS NULL AND expires_at > now()`)
	Expect(err).NotTo(HaveOccurred())
	defer rows.Close()
	for rows.Next() {
		var hash []byte
		var expiry time.Time
		Expect(rows.Scan(&hash, &expiry)).To(Succeed())
		hashes = append(hashes, hash)
		expiresAt = append(expiresAt, expiry)
	}
	Expect(rows.Err()).NotTo(HaveOccurred())
	return hashes, expiresAt
}

// orgMemberID returns the public ID of the member account that holds the address.
func (p *process) orgMemberID(email string) string {
	ctx := context.Background()
	var id uuid.UUID
	Expect(p.dbConn(ctx).QueryRow(ctx,
		`SELECT id FROM account.account WHERE kind = 'member' AND lower(email) = lower($1)`, email).Scan(&id)).To(Succeed())
	return publicid.Format(publicid.Account, id)
}

func orgOnlyAdministrator(o *organisationv1alpha1.Organisation) *organisationv1alpha1.Administrator {
	Expect(o.GetAdministrators()).To(HaveLen(1))
	return o.GetAdministrators()[0]
}

func orgSlugs(page *organisationv1alpha1.ListOrganisationsResponse) []string {
	var slugs []string
	for _, o := range page.GetOrganisations() {
		slugs = append(slugs, o.GetSlug())
	}
	return slugs
}
