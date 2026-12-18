package core_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The browser of the tests of the session data, and addresses of the
// documentation ranges of RFC 5737 that no connection of a test comes from.
const (
	sessionUserAgent     = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"
	sessionConnection    = "127.0.0.1"
	sessionClientAddress = "203.0.113.7"
	sessionForgedAddress = "198.51.100.66"
)

// sessionLoginWithPasskey starts an installation in which the first
// Administrator of an organisation joined with a passkey. A new browser with
// the user agent of these tests then logs in through the issuer, after the
// headers that the browser sends.
func sessionLoginWithPasskey(s settings, header map[string]string) (organisationID, accountID string, b *browser) {
	p := startReady(core.NewTestComponent(nil, nil), s)
	organisationID, passkey := sudoMemberWithPasskey(p)
	b = p.newBrowser()
	b.clientHeader(sessionUserAgent)
	for name, value := range header {
		b.sudoSendHeader(name, value)
	}
	Expect(b.login(passkey)).To(Succeed())
	session, err := loginSession(b)
	Expect(err).NotTo(HaveOccurred())
	return organisationID, session.GetAccountId(), b
}

// sessionOf reads the member page of the account, and returns the session that
// the browser of these tests opened.
func sessionOf(b *browser, organisationID, accountID string) *memberv1alpha1.MemberSession {
	res, err := b.members().GetMember(context.Background(), &memberv1alpha1.GetMemberRequest{
		OrganisationId: organisationID, AccountId: accountID,
	})
	Expect(err).NotTo(HaveOccurred())
	for _, s := range res.GetSessions() {
		if s.GetUserAgent() == sessionUserAgent {
			return s
		}
	}
	Fail("the member page shows no session of the browser")
	return nil
}

var _ = Describe("the sessions of a member", func() {
	It("records the browser and the address of a login, and shows both on the member page", func() {
		organisationID, accountID, b := sessionLoginWithPasskey(settings{}, nil)

		session := sessionOf(b, organisationID, accountID)

		Expect(session.GetUserAgent()).To(Equal(sessionUserAgent))
		Expect(session.GetIpAddress()).To(Equal(sessionConnection))
		Expect(session.GetLoginTime().AsTime()).To(BeTemporally("~", time.Now(), time.Minute))
	})

	It("records the address of the connection when the browser names its own address", func() {
		organisationID, accountID, b := sessionLoginWithPasskey(settings{},
			map[string]string{"Konfidence-Client-Address": sessionForgedAddress})

		Expect(sessionOf(b, organisationID, accountID).GetIpAddress()).To(Equal(sessionConnection))
	})

	It("records the address that a trusted proxy names for the client", func() {
		organisationID, accountID, b := sessionLoginWithPasskey(settings{trustedProxies: []string{"127.0.0.1/32"}},
			map[string]string{"X-Forwarded-For": sessionClientAddress})

		Expect(sessionOf(b, organisationID, accountID).GetIpAddress()).To(Equal(sessionClientAddress))
	})

	It("records the address of the connection when a proxy that nobody trusts names a client", func() {
		organisationID, accountID, b := sessionLoginWithPasskey(settings{},
			map[string]string{"X-Forwarded-For": sessionClientAddress})

		Expect(sessionOf(b, organisationID, accountID).GetIpAddress()).To(Equal(sessionConnection))
	})

	It("moves the last activity when the person uses the session, at most once a minute", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin := p.organisationWithAdministrator(superadmin, "harbour-freight", "noor.haddad@harbour.example")
		p.sql(`UPDATE account.session SET last_active_at = now() - interval '2 minutes'`)
		lastActivity := func() time.Time {
			res, err := admin.b.members().GetMember(context.Background(), &memberv1alpha1.GetMemberRequest{
				OrganisationId: admin.organisationID, AccountId: admin.accountID,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.GetSessions()).To(HaveLen(1), "the Administrator holds the session of the join")
			return res.GetSessions()[0].GetLastActiveTime().AsTime()
		}

		first := lastActivity()
		second := lastActivity()

		Expect(first).To(BeTemporally("~", time.Now(), 30*time.Second), "the first call moves the last activity")
		Expect(second).To(Equal(first), "the second call within the minute keeps it")
	})
})
