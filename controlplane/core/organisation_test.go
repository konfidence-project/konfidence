package core_test

import (
	"context"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The organisation of most of these tests.
const (
	orgName       = "Acme Robotics"
	orgSlug       = "acme-robotics"
	orgAdminEmail = "lin.chen@acme.example"
)

// The outcomes of an organisation call that a client tells apart (organisation spec §6).
const (
	orgSlugUnavailable = "already_exists SLUG_UNAVAILABLE"
	orgInvalidRequest  = "invalid_argument INVALID_REQUEST"
	orgUnauthenticated = "unauthenticated UNAUTHENTICATED"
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

	It("shows the organisations to nobody without a session", func() {
		_, err := superadmin.orgCreate(orgName, orgSlug, orgAdminEmail)
		Expect(err).NotTo(HaveOccurred())

		_, err = p.newBrowser().organisations().ListOrganisations(context.Background(),
			&organisationv1alpha1.ListOrganisationsRequest{})

		Expect(outcome(err)).To(Equal(orgUnauthenticated))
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
