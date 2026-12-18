package core_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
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
//
// A non-nil now is the clock of the login attempts; nil keeps the database clock.
func loginMemberWithPassword(now func() time.Time) (*process, *savedPassword) {
	p := startReady(core.NewTestComponentWithClock(nil, nil, now), settings{})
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
// code, and returns the password login and the authenticator that it read.
func (b *browser) loginStartCode(s *savedPassword) (string, *issuerv1.Version) {
	challengeID, _, err := b.loginAcceptPassword(s)
	Expect(err).NotTo(HaveOccurred())
	started, err := b.p.loginIssuerCalls().StartCodeLogin(context.Background(), &issuerv1.StartCodeLoginRequest{ChallengeId: challengeID})
	Expect(err).NotTo(HaveOccurred())
	return challengeID, started.GetAuthenticator()
}

// loginRowVersion returns the ID and version column of the only row of a
// table, as the issuer must hand them back.
func (p *process) loginRowVersion(table string) (id string, version int64) {
	ctx := context.Background()
	Expect(p.dbConn(ctx).QueryRow(ctx, `SELECT id::text, version FROM `+table).Scan(&id, &version)).To(Succeed())
	return id, version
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
		// The clock stands still, so the wait of the 5th attempt cannot run
		// out between two calls of a test, however slow the machine is.
		frozen := time.Now()
		p, saved = loginMemberWithPassword(func() time.Time { return frozen })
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
		first, firstRow := p.newBrowser().loginStartCode(saved)
		second, secondRow := p.newBrowser().loginStartCode(saved)
		step := saved.lastStep + 1

		var wg sync.WaitGroup
		answers := make([]string, 2)
		for i, challengeID := range []string{first, second} {
			row := []*issuerv1.Version{firstRow, secondRow}[i]
			wg.Go(func() {
				defer GinkgoRecover()
				_, err := p.loginIssuerCalls().FinishCodeLogin(ctx, &issuerv1.FinishCodeLoginRequest{
					ChallengeId: challengeID, Step: step, Authenticator: row,
				})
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

	It("stores the address of a failed login only as the keyed hash of the keyring, never as a plain hash", func() {
		_, err := p.loginStart("Charles.Babbage@Example.com")
		Expect(err).NotTo(HaveOccurred())

		var stored []byte
		Expect(p.dbConn(ctx).QueryRow(ctx, `SELECT address_hash FROM account.login_attempt`).Scan(&stored)).To(Succeed())
		keyed := hmac.New(sha256.New, testLoginAddressKey())
		keyed.Write([]byte(loginUnknownEmail))
		Expect(stored).To(Equal(keyed.Sum(nil)), "the hash is the keyed MAC of the lowercase address")
		for _, plain := range []string{loginUnknownEmail, "Charles.Babbage@Example.com"} {
			sum := sha256.Sum256([]byte(plain))
			Expect(stored).NotTo(Equal(sum[:]), "a plain SHA-256 of %q lets a database copy confirm a guess", plain)
		}
	})

	It("tells the issuer which password row the hash came from, and gives an unknown address an empty answer of the same shape", func() {
		id, version := p.loginRowVersion("account.password")

		known, err := p.loginStart(loginMemberEmail)
		Expect(err).NotTo(HaveOccurred())
		unknown, err := p.loginStart(loginUnknownEmail)
		Expect(err).NotTo(HaveOccurred())

		Expect(known.GetPassword().GetId()).To(Equal(id))
		Expect(known.GetPassword().GetVersion()).To(Equal(version))
		Expect(unknown.GetPassword()).NotTo(BeNil(), "the answer has the same fields as for a member")
		Expect(unknown.GetPassword().GetId()).To(BeEmpty())
		Expect(unknown.GetPassword().GetVersion()).To(BeZero())
	})

	Describe("a login that read the password before it changed", func() {
		accept := func(started *issuerv1.StartPasswordLoginResponse, password *issuerv1.Version) error {
			_, err := p.loginIssuerCalls().AcceptPassword(ctx, &issuerv1.AcceptPasswordRequest{
				Email: loginMemberEmail, AccountId: started.GetAccountId(), AttemptId: started.GetAttemptId(), Password: password,
			})
			return err
		}

		It("opens no login for a password that a reset replaced meanwhile", func() {
			started, err := p.loginStart(loginMemberEmail)
			Expect(err).NotTo(HaveOccurred())
			p.sql(`UPDATE account.password SET password_hash = 'replaced', updated_at = now(), version = version + 1`)

			err = accept(started, started.GetPassword())

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
			Expect(p.count(`SELECT count(*) FROM account.password_login`)).To(BeZero())
		})

		It("opens no login for a password that is gone", func() {
			started, err := p.loginStart(loginMemberEmail)
			Expect(err).NotTo(HaveOccurred())
			p.sql(`DELETE FROM account.password`)

			err = accept(started, started.GetPassword())

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
			Expect(p.count(`SELECT count(*) FROM account.password_login`)).To(BeZero())
		})

		It("opens no login when the issuer names no password row", func() {
			started, err := p.loginStart(loginMemberEmail)
			Expect(err).NotTo(HaveOccurred())

			err = accept(started, nil)

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
			Expect(p.count(`SELECT count(*) FROM account.password_login`)).To(BeZero())
		})

		It("opens a login for the password row that the issuer read", func() {
			started, err := p.loginStart(loginMemberEmail)
			Expect(err).NotTo(HaveOccurred())

			Expect(accept(started, started.GetPassword())).To(Succeed())
			Expect(p.count(`SELECT count(*) FROM account.password_login`)).To(Equal(1))
		})
	})

	Describe("a login that read the authenticator before it changed", func() {
		It("opens no session for a code of an authenticator that a recovery replaced meanwhile", func() {
			stale := p.newBrowser()
			challengeID, row := stale.loginStartCode(saved)
			other := p.newBrowser()
			recovery, err := other.loginRecover(saved, saved.recoveryCodes[0])
			Expect(err).NotTo(HaveOccurred())
			renewed, err := other.loginFinishNewAuthenticator(saved, recovery)
			Expect(err).NotTo(HaveOccurred())
			sessions := p.loginSessions()

			_, err = p.loginIssuerCalls().FinishCodeLogin(ctx, &issuerv1.FinishCodeLoginRequest{
				ChallengeId: challengeID, Step: renewed.lastStep + 1, Authenticator: row,
			})

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
			Expect(p.loginSessions()).To(Equal(sessions))
			Expect(stale.cookie()).To(BeNil())
		})

		It("opens no session when the issuer names no authenticator row", func() {
			challengeID, _ := p.newBrowser().loginStartCode(saved)
			sessions := p.loginSessions()

			_, err := p.loginIssuerCalls().FinishCodeLogin(ctx, &issuerv1.FinishCodeLoginRequest{
				ChallengeId: challengeID, Step: saved.lastStep + 1,
			})

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
			Expect(p.loginSessions()).To(Equal(sessions))
		})

		It("tells the issuer which authenticator row the secret came from", func() {
			id, version := p.loginRowVersion("account.authenticator")

			_, row := p.newBrowser().loginStartCode(saved)

			Expect(row.GetId()).To(Equal(id))
			Expect(row.GetVersion()).To(Equal(version))
		})
	})

	It("opens no session for a new authenticator whose first code repeats a time step that the account already used", func() {
		b := p.newBrowser()
		recovery, err := b.loginRecover(saved, saved.recoveryCodes[0])
		Expect(err).NotTo(HaveOccurred())
		_, hashes, err := newRecoveryCodes(ctx, p.loginKeyring(), recovery.accountID)
		Expect(err).NotTo(HaveOccurred())
		sessions := p.loginSessions()

		_, err = p.loginIssuerCalls().FinishNewAuthenticator(ctx, &issuerv1.FinishNewAuthenticatorRequest{
			ChallengeId: recovery.challengeID, Step: saved.lastStep, RecoveryCodeHashes: hashes,
		})

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(p.loginSessions()).To(Equal(sessions))
		Expect(p.count(`SELECT count(*) FROM account.authenticator WHERE last_step = $1`, saved.lastStep)).To(Equal(1),
			"the old authenticator stays")
		Expect(p.newBrowser().passwordLogin(saved)).To(Succeed(), "the old authenticator app still logs in")
	})
})

var _ = Describe("a member who joins an organisation they already belong to", func() {
	It("keeps the membership row as it was, and still joins", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		_, token := p.inviteTo(superadmin, loginOrganisationName, loginOrganisationSlug, loginMemberEmail)
		saved := p.newBrowser().joinWithPassword(token, loginMemberName, loginMemberPassword)
		// The invite opens again, as it does for a join that an earlier call of the same invite half did.
		p.sql(`UPDATE account.link SET used_at = NULL, ended_at = NULL`)
		b := p.newBrowser()
		Expect(b.passwordLogin(saved)).To(Succeed())

		// xmin changes with every new row version, even one that writes the same values.
		rowBefore := p.membershipRow()
		_, err := b.inviteJoin(token)

		Expect(err).NotTo(HaveOccurred())
		Expect(p.membershipRow()).To(Equal(rowBefore), "an update that changes nothing writes no new row version")
		Expect(p.count(`SELECT count(*) FROM account.membership`)).To(Equal(1))
	})
})

// membershipRow is the only membership row with the transaction that wrote it.
func (p *process) membershipRow() string {
	ctx := context.Background()
	var row string
	Expect(p.dbConn(ctx).QueryRow(ctx, `SELECT xmin::text || ' ' || updated_at::text FROM account.membership`).Scan(&row)).To(Succeed())
	return row
}
