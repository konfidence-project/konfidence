package core_test

import (
	"context"
	"errors"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/jackc/pgx/v5"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/controlplane/core"
)

// The administrator of every password login in these tests, and an address
// that belongs to nobody.
const (
	loginOrganisationName = "Analytical Engines"
	loginOrganisationSlug = "analytical-engines"
	loginMemberName       = "Grace Hopper"
	loginMemberEmail      = "grace.hopper@example.com"
	loginMemberPassword   = "a long walk along the Thames at dawn"
	loginUnknownEmail     = "charles.babbage@example.com"
)

// loginDelayed is what the issuer hears while an address waits.
const loginDelayed = "resource_exhausted LOGIN_DELAYED"

// loginMemberWithPassword starts an installation in which the invited first
// administrator of an organisation joined with a password.
func loginMemberWithPassword() (*process, *savedPassword) {
	p := startReady(core.NewTestComponent(nil, nil), settings{})
	superadmin := p.newBrowser()
	superadmin.setUp()
	_, token := p.inviteTo(superadmin, loginOrganisationName, loginOrganisationSlug, loginMemberEmail)
	return p, p.newBrowser().joinWithPassword(token, loginMemberName, loginMemberPassword)
}

// loginStart starts a password login for an address, as the issuer does
// before it checks the password.
func (p *process) loginStart(email string) (*issuerv1.StartPasswordLoginResponse, error) {
	return p.loginIssuerCalls().StartPasswordLogin(context.Background(), &issuerv1.StartPasswordLoginRequest{Email: email})
}

// loginWrongPasswords starts n password logins for an address whose password
// the issuer then finds wrong, and expects the core to count each of them.
func (p *process) loginWrongPasswords(email string, n int) {
	for i := range n {
		_, err := p.loginStart(email)
		Expect(err).NotTo(HaveOccurred(), "attempt %d waits", i+1)
	}
}

// loginStartCode checks the password and starts the check of the one-time
// code, and returns the password login.
func (b *browser) loginStartCode(s *savedPassword) string {
	challengeID, _, err := b.loginAcceptPassword(s)
	Expect(err).NotTo(HaveOccurred())
	_, err = b.p.loginIssuerCalls().StartCodeLogin(context.Background(), &issuerv1.StartCodeLoginRequest{ChallengeId: challengeID})
	Expect(err).NotTo(HaveOccurred())
	return challengeID
}

func (p *process) loginSessions() int {
	return p.count(`SELECT count(*) FROM account.session`)
}

// loginRetryDelay is the time that an answer tells the issuer to wait.
func loginRetryDelay(err error) time.Duration {
	var connectErr *connect.Error
	Expect(errors.As(err, &connectErr)).To(BeTrue(), "not a Connect error: %v", err)
	for _, d := range connectErr.Details() {
		msg, err := connectproto.UnmarshalErrorDetail(d)
		Expect(err).NotTo(HaveOccurred())
		if retry, ok := msg.(*errdetails.RetryInfo); ok {
			return retry.GetRetryDelay().AsDuration()
		}
	}
	Fail("the answer names no time to wait")
	return 0
}

// loginTablesWith names every table of the database whose rows hold the text,
// in any letter case, as an operator who reads a copy of the database finds it.
func (p *process) loginTablesWith(text string) []string {
	ctx := context.Background()
	conn := p.dbConn(ctx)
	rows, err := conn.Query(ctx, `SELECT table_schema, table_name FROM information_schema.tables
		WHERE table_type = 'BASE TABLE' AND table_schema NOT IN ('pg_catalog', 'information_schema')`)
	Expect(err).NotTo(HaveOccurred())
	tables, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (pgx.Identifier, error) {
		var schema, table string
		err := row.Scan(&schema, &table)
		return pgx.Identifier{schema, table}, err
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(tables).NotTo(BeEmpty())

	var found []string
	for _, table := range tables {
		var n int
		Expect(conn.QueryRow(ctx, `SELECT count(*) FROM `+table.Sanitize()+` t
			WHERE position(lower($1) IN lower(t::text)) > 0`, text).Scan(&n)).To(Succeed())
		if n > 0 {
			found = append(found, table.Sanitize())
		}
	}
	return found
}

var _ = Describe("the password login of a member", func() {
	var (
		p     *process
		saved *savedPassword
		ctx   context.Context
	)

	BeforeEach(func() {
		ctx = context.Background()
		p, saved = loginMemberWithPassword()
	})

	It("opens no session for a correct password without the second factor", func() {
		sessions := p.loginSessions()
		b := p.newBrowser()

		challengeID, accountID, err := b.loginAcceptPassword(saved)

		Expect(err).NotTo(HaveOccurred())
		Expect(p.loginSessions()).To(Equal(sessions))
		Expect(b.cookie()).To(BeNil())
		_, hashes, err := newRecoveryCodes(ctx, p.loginKeyring(), accountID)
		Expect(err).NotTo(HaveOccurred())
		_, err = p.loginIssuerCalls().FinishNewAuthenticator(ctx, &issuerv1.FinishNewAuthenticatorRequest{
			ChallengeId: challengeID, Step: saved.lastStep + 1, RecoveryCodeHashes: hashes,
		})
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeNotFound), "a new authenticator app needs a recovery code first")
		Expect(p.loginSessions()).To(Equal(sessions))
	})

	It("lets a one-time code log in only once, even in two logins at the same moment", func() {
		sessions := p.loginSessions()
		first, second := p.newBrowser().loginStartCode(saved), p.newBrowser().loginStartCode(saved)
		step := saved.lastStep + 1

		var wg sync.WaitGroup
		answers := make([]string, 2)
		for i, challengeID := range []string{first, second} {
			wg.Go(func() {
				defer GinkgoRecover()
				_, err := p.loginIssuerCalls().FinishCodeLogin(ctx, &issuerv1.FinishCodeLoginRequest{ChallengeId: challengeID, Step: step})
				answers[i] = "success"
				if err != nil {
					answers[i] = connect.CodeOf(err).String()
				}
			})
		}
		wg.Wait()

		Expect(answers).To(ConsistOf("success", connect.CodeFailedPrecondition.String()),
			"one login succeeds, and the other one finds the code used")
		Expect(p.loginSessions()).To(Equal(sessions + 1))
	})

	It("lets a recovery code log in only once", func() {
		code := saved.recoveryCodes[0]
		Expect(p.newBrowser().useRecoveryCode(saved, code)).To(Succeed())

		err := p.newBrowser().useRecoveryCode(saved, code)

		Expect(outcome(err)).To(Equal(loginFailed))
	})

	It("opens no session for a recovery code without the new authenticator app", func() {
		sessions := p.loginSessions()
		b := p.newBrowser()

		recovery, err := b.loginRecover(saved, saved.recoveryCodes[0])

		Expect(err).NotTo(HaveOccurred())
		Expect(p.loginSessions()).To(Equal(sessions))
		Expect(b.cookie()).To(BeNil())
		_, err = p.loginIssuerCalls().FinishCodeLogin(ctx, &issuerv1.FinishCodeLoginRequest{
			ChallengeId: recovery.challengeID, Step: saved.lastStep + 1,
		})
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeNotFound), "the old one-time code no longer finishes this login")
		Expect(p.loginSessions()).To(Equal(sessions))
	})

	It("gives a member who adds a new authenticator app 10 new recovery codes, and ends the old ones", func() {
		b := p.newBrowser()
		recovery, err := b.loginRecover(saved, saved.recoveryCodes[0])
		Expect(err).NotTo(HaveOccurred())

		renewed, err := b.loginFinishNewAuthenticator(saved, recovery)

		Expect(err).NotTo(HaveOccurred())
		Expect(renewed.recoveryCodes).To(HaveLen(10))
		session, err := loginSession(b)
		Expect(err).NotTo(HaveOccurred(), "the member is logged in")
		Expect(session.GetEmail()).To(Equal(loginMemberEmail))
		Expect(outcome(p.newBrowser().useRecoveryCode(renewed, saved.recoveryCodes[1]))).To(Equal(loginFailed),
			"an old recovery code no longer works")
		Expect(p.newBrowser().useRecoveryCode(renewed, renewed.recoveryCodes[0])).To(Succeed(), "a new recovery code works")
	})

	It("keeps the old authenticator app when the member never confirms the new one", func() {
		Expect(p.newBrowser().useRecoveryCode(saved, saved.recoveryCodes[0])).To(Succeed())
		b := p.newBrowser()

		Expect(b.passwordLogin(saved)).To(Succeed())

		session, err := loginSession(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetAccountKind()).To(Equal(authv1alpha1.AccountKind_ACCOUNT_KIND_MEMBER))
	})

	It("makes an unknown e-mail address wait after failed logins exactly like the address of a member", func() {
		for _, email := range []string{loginMemberEmail, loginUnknownEmail} {
			for i := range 5 {
				started, err := p.loginStart(email)
				Expect(err).NotTo(HaveOccurred(), "attempt %d for %s", i+1, email)
				Expect(started.GetAttemptId()).NotTo(BeEmpty())
			}
		}
		_, known := p.loginStart(loginMemberEmail)
		_, unknown := p.loginStart(loginUnknownEmail)

		Expect(outcome(known)).To(Equal(loginDelayed))
		Expect(outcome(unknown)).To(Equal(loginDelayed))
		Expect(loginRetryDelay(known)).To(Equal(time.Second))
		Expect(loginRetryDelay(unknown)).To(Equal(time.Second))
	})

	It("gives no further attempts to the same e-mail address in another letter case", func() {
		for _, email := range []string{
			"grace.hopper@example.com", "Grace.Hopper@example.com", "GRACE.HOPPER@EXAMPLE.COM",
			"grace.HOPPER@example.com", "Grace.Hopper@Example.com",
		} {
			_, err := p.loginStart(email)
			Expect(err).NotTo(HaveOccurred(), email)
		}

		_, err := p.loginStart("gRACE.hOPPER@eXAMPLE.cOM")

		Expect(outcome(err)).To(Equal(loginDelayed))
	})

	It("counts guesses at the same moment one by one, so only 5 of 20 get through", func() {
		const guesses = 20
		outcomes := make([]string, guesses)
		begin := make(chan struct{})
		var wg sync.WaitGroup
		for i := range guesses {
			wg.Go(func() {
				defer GinkgoRecover()
				<-begin
				_, err := p.loginStart(loginMemberEmail)
				outcomes[i] = outcome(err)
			})
		}
		close(begin)
		wg.Wait()

		passed := 0
		for _, o := range outcomes {
			if o == "success" {
				passed++
			} else {
				Expect(o).To(Equal(loginDelayed))
			}
		}
		Expect(passed).To(Equal(5))
	})

	It("keeps counting the failed logins of others after a correct password", func() {
		p.loginWrongPasswords(loginMemberEmail, 4)
		_, _, err := p.newBrowser().loginAcceptPassword(saved)
		Expect(err).NotTo(HaveOccurred())
		p.loginWrongPasswords(loginMemberEmail, 1)

		_, err = p.loginStart(loginMemberEmail)

		Expect(outcome(err)).To(Equal(loginDelayed))
	})

	It("clears the count of failed logins after a complete login", func() {
		p.loginWrongPasswords(loginMemberEmail, 4)
		Expect(p.newBrowser().passwordLogin(saved)).To(Succeed())

		for i := range 4 {
			_, err := p.loginStart(loginMemberEmail)
			Expect(err).NotTo(HaveOccurred(), "attempt %d after the login waits", i+1)
		}
	})

	It("gives a superadmin no password login, and answers for their address as for an unknown one", func() {
		unknown, err := p.loginStart(loginUnknownEmail)
		Expect(err).NotTo(HaveOccurred())

		superadmin, err := p.loginStart(setupEmail)

		Expect(err).NotTo(HaveOccurred())
		Expect(superadmin.GetAccountId()).To(Equal(unknown.GetAccountId()))
		Expect(superadmin.GetAccountId()).To(BeEmpty())
		Expect(superadmin.GetPasswordHash()).To(BeEmpty())
		Expect(superadmin.GetAttemptId()).NotTo(BeEmpty(), "the attempt counts as for any address")
	})

	It("keeps no e-mail address of a failed login in the database", func() {
		_, err := p.loginStart(loginUnknownEmail)
		Expect(err).NotTo(HaveOccurred())

		Expect(p.count(`SELECT count(*) FROM account.login_attempt`)).To(Equal(1), "the installation counts the attempt")
		Expect(p.loginTablesWith(loginUnknownEmail)).To(BeEmpty())
		Expect(p.loginTablesWith("charles.babbage")).To(BeEmpty())
	})
})
