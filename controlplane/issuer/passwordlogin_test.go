package issuer_test

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
)

const wrongPassword = "a guess that is not the password"

var _ = Describe("Logging in as a member with a password and a one-time code", func() {
	var (
		clock   *testClock
		core    *loginCore
		grace   loginMember
		browser *loginBrowser
	)

	BeforeEach(func(ctx SpecContext) {
		clock = &testClock{now: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
		core = startLoginCore(ctx, clock.Now)
		grace = core.joinWithPassword(ctx, graceAccountID, graceName, graceEmail, gracePassword)
		// The code of the invite lies well before every code of these logins.
		clock.Advance(10 * time.Minute)
		browser = core.newBrowser()
	})

	It("opens no session for a correct password without the one-time code", func(ctx SpecContext) {
		challenge, err := browser.loginPassword(ctx, grace.email, grace.password)

		Expect(err).NotTo(HaveOccurred())
		Expect(challenge).NotTo(BeEmpty(), "the person goes on to the one-time code")
		Expect(browser.cookie).To(BeEmpty())
		Expect(core.liveSessions()).To(BeZero())
	})

	It("opens a session for a correct password and code, and the cookie carries no readable data", func(ctx SpecContext) {
		Expect(browser.passwordAndCode(ctx, grace, clock.Now())).To(Succeed())

		session, err := browser.session(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetAccountId()).To(Equal(graceAccountID))
		Expect(session.GetAccountKind()).To(Equal(authv1alpha1.AccountKind_ACCOUNT_KIND_MEMBER))
		Expect(session.GetName()).To(Equal(graceName))
		Expect(session.GetEmail()).To(Equal(graceEmail))

		value, err := base64.RawURLEncoding.DecodeString(browser.cookie)
		Expect(err).NotTo(HaveOccurred())
		Expect(value).To(HaveLen(32), "the cookie is a random value")
		for _, person := range []string{graceAccountID, graceName, graceEmail, "grace"} {
			Expect(string(value)).NotTo(ContainSubstring(person))
			Expect(browser.cookie).NotTo(ContainSubstring(person))
		}
	})

	It("opens no session for a recovery code until the person adds the new authenticator", func(ctx SpecContext) {
		challenge, err := browser.loginPassword(ctx, grace.email, grace.password)
		Expect(err).NotTo(HaveOccurred())

		added, err := browser.useRecoveryCode(ctx, challenge, grace.recoveryCodes[0])

		Expect(err).NotTo(HaveOccurred())
		Expect(added.GetKey()).NotTo(BeEmpty(), "the person gets the key of a new authenticator")
		Expect(browser.cookie).To(BeEmpty())
		Expect(core.liveSessions()).To(BeZero())
	})

	It("refuses a one-time code that already logged somebody in", func(ctx SpecContext) {
		code := loginCode(grace.key, clock.Now())
		first, err := browser.loginPassword(ctx, grace.email, grace.password)
		Expect(err).NotTo(HaveOccurred())
		Expect(browser.verifyCode(ctx, first, code)).To(Succeed())

		thief := core.newBrowser()
		second, err := thief.loginPassword(ctx, grace.email, grace.password)
		Expect(err).NotTo(HaveOccurred())
		err = thief.verifyCode(ctx, second, code)

		answer := loginAnswerOf(err)
		Expect(answer.code).To(Equal(connect.CodeUnauthenticated))
		Expect(answer.reason).To(Equal("LOGIN_FAILED"))
		Expect(thief.cookie).To(BeEmpty())
		Expect(core.liveSessions()).To(Equal(1), "only the first login holds a session")
	})

	It("accepts a one-time code of the step before or after the current one", func(ctx SpecContext) {
		Expect(browser.passwordAndCode(ctx, grace, clock.Now().Add(-30*time.Second))).To(Succeed())

		other := core.newBrowser()
		Expect(other.passwordAndCode(ctx, grace, clock.Now().Add(30*time.Second))).To(Succeed())

		for _, b := range []*loginBrowser{browser, other} {
			session, err := b.session(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(session.GetAccountId()).To(Equal(graceAccountID))
		}
	})

	It("logs a person in whose password arrives in another Unicode form", func(ctx SpecContext) {
		composed := "Cr\u00e8me br\u00fbl\u00e9e f\u00fcr Zo\u00eb"
		decomposed := "Cre\u0300me bru\u0302le\u0301e fu\u0308r Zoe\u0308"
		Expect(decomposed).NotTo(Equal(composed), "the forms differ in their bytes")
		zoe := core.joinWithPassword(ctx, "acc_01jg0c3d5e7f9g1h3j5k7m9n1p", "Zoë Fischer", "zoe.fischer@example.com", composed)
		clock.Advance(time.Minute)

		zoe.password = decomposed
		Expect(browser.passwordAndCode(ctx, zoe, clock.Now())).To(Succeed())

		session, err := browser.session(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetAccountId()).To(Equal(zoe.accountID))
	})

	It("answers LOGIN_BUSY to the login beyond the limit after 2 s, and counts no attempt for it", func(ctx SpecContext) {
		release := core.keyring.holdPepper()
		DeferCleanup(release)
		crowd := []string{
			"alan.turing@example.com",
			"katherine.johnson@example.com",
			"margaret.hamilton@example.com",
			"barbara.liskov@example.com",
		}
		done := make(chan error, len(crowd))
		for _, email := range crowd {
			go func() {
				defer GinkgoRecover()
				_, err := core.newBrowser().loginPassword(ctx, email, wrongPassword)
				done <- err
			}()
		}
		Eventually(core.keyring.waitingHashes).WithTimeout(10*time.Second).Should(Equal(len(crowd)),
			"the limit of 4 logins is in use")

		started := time.Now()
		_, err := browser.loginPassword(ctx, grace.email, grace.password)

		Expect(time.Since(started)).To(BeNumerically(">=", 2*time.Second))
		answer := loginAnswerOf(err)
		Expect(answer.code).To(Equal(connect.CodeUnavailable))
		Expect(answer.reason).To(Equal("LOGIN_BUSY"))
		Expect(core.failedAttempts(grace.email)).To(BeZero())

		release()
		for range crowd {
			var crowdErr error
			Eventually(done).WithTimeout(10 * time.Second).Should(Receive(&crowdErr))
			Expect(loginAnswerOf(crowdErr).reason).To(Equal("LOGIN_FAILED"))
		}
		Expect(browser.passwordAndCode(ctx, grace, clock.Now())).To(Succeed())
	}, SpecTimeout(time.Minute))

	It("gives a known and an unknown address with a wrong password the same answer after the same hashing work", func(ctx SpecContext) {
		before, derived := core.keyring.pepperWork(), core.derivations.Load()
		_, known := browser.loginPassword(ctx, grace.email, wrongPassword)
		knownWork, knownDerived := core.keyring.pepperWork()-before, core.derivations.Load()-derived

		before, derived = core.keyring.pepperWork(), core.derivations.Load()
		_, unknown := browser.loginPassword(ctx, "alan.turing@example.com", wrongPassword)
		unknownWork, unknownDerived := core.keyring.pepperWork()-before, core.derivations.Load()-derived

		answer := loginAnswerOf(known)
		Expect(answer.code).To(Equal(connect.CodeUnauthenticated))
		Expect(answer.reason).To(Equal("LOGIN_FAILED"))
		Expect(loginAnswerOf(unknown)).To(Equal(answer))
		Expect(knownWork).To(BeNumerically(">=", 1), "the password was hashed")
		Expect(unknownWork).To(Equal(knownWork))
		Expect(knownDerived).To(BeEquivalentTo(1), "the password cost one Argon2id derivation")
		Expect(unknownDerived).To(Equal(knownDerived), "an unknown address costs the same Argon2id work")
	})

	It("answers LOGIN_FAILED and opens no login when a reset replaced the password while the issuer hashed", func(ctx SpecContext) {
		release := core.keyring.holdPepper()
		DeferCleanup(release)
		done := make(chan error, 1)
		go func() {
			defer GinkgoRecover()
			_, err := browser.loginPassword(ctx, grace.email, grace.password)
			done <- err
		}()
		Eventually(core.keyring.waitingHashes).WithTimeout(10 * time.Second).Should(Equal(1))

		core.replacePassword(grace.email)
		release()

		var err error
		Eventually(done).WithTimeout(10 * time.Second).Should(Receive(&err))
		answer := loginAnswerOf(err)
		Expect(answer.code).To(Equal(connect.CodeUnauthenticated))
		Expect(answer.reason).To(Equal("LOGIN_FAILED"))
		Expect(core.openLogins()).To(BeZero())
		Expect(core.log.lines()).To(ContainElement(SatisfyAll(
			ContainSubstring(`msg="login failed"`), MatchRegexp(`(^| )cause=password( |$)`))))
	}, SpecTimeout(time.Minute))

	It("answers LOGIN_FAILED when the account vanished while the issuer hashed", func(ctx SpecContext) {
		release := core.keyring.holdPepper()
		DeferCleanup(release)
		done := make(chan error, 1)
		go func() {
			defer GinkgoRecover()
			_, err := browser.loginPassword(ctx, grace.email, grace.password)
			done <- err
		}()
		Eventually(core.keyring.waitingHashes).WithTimeout(10 * time.Second).Should(Equal(1))

		core.removeAccount(grace.email)
		release()

		var err error
		Eventually(done).WithTimeout(10 * time.Second).Should(Receive(&err))
		answer := loginAnswerOf(err)
		Expect(answer.code).To(Equal(connect.CodeUnauthenticated))
		Expect(answer.reason).To(Equal("LOGIN_FAILED"))
		Expect(core.log.lines()).To(ContainElement(SatisfyAll(
			ContainSubstring(`msg="login failed"`), MatchRegexp(`(^| )cause=password( |$)`))))
	}, SpecTimeout(time.Minute))

	It("opens no session for the code of an authenticator that a recovery replaced after the issuer read it", func(ctx SpecContext) {
		challenge, err := browser.loginPassword(ctx, grace.email, grace.password)
		Expect(err).NotTo(HaveOccurred())
		var newKey string
		core.afterCodeStarted(func() { newKey = core.replaceAuthenticator(ctx, grace) })

		err = browser.verifyCode(ctx, challenge, loginCode(grace.key, clock.Now()))

		Expect(newKey).NotTo(BeEmpty(), "the authenticator changed between the two calls")
		answer := loginAnswerOf(err)
		Expect(answer.code).To(Equal(connect.CodeUnauthenticated))
		Expect(answer.reason).To(Equal("LOGIN_FAILED"))
		Expect(browser.cookie).To(BeEmpty())
		Expect(core.liveSessions()).To(BeZero())
		Expect(core.log.lines()).To(ContainElement(SatisfyAll(
			ContainSubstring(`msg="login failed"`), MatchRegexp(`(^| )cause=code( |$)`))))
	})

	It("refuses a wrong code for the new authenticator, sets no cookie, and leaves no session", func(ctx SpecContext) {
		challenge, err := browser.loginPassword(ctx, grace.email, grace.password)
		Expect(err).NotTo(HaveOccurred())
		added, err := browser.useRecoveryCode(ctx, challenge, grace.recoveryCodes[0])
		Expect(err).NotTo(HaveOccurred())

		err = browser.confirmAuthenticator(ctx, challenge, loginWrongCode(added.GetKey(), clock.Now()))

		answer := loginAnswerOf(err)
		Expect(answer.code).To(Equal(connect.CodeFailedPrecondition))
		Expect(answer.reason).To(Equal("NEW_AUTHENTICATOR_CODE_INVALID"))
		Expect(browser.cookie).To(BeEmpty())
		Expect(core.liveSessions()).To(BeZero())
	})

	It("makes the sixth of six wrong passwords wait without hashing, and the account works after the wait", func(ctx SpecContext) {
		for range 5 {
			_, err := browser.loginPassword(ctx, grace.email, wrongPassword)
			Expect(loginAnswerOf(err).reason).To(Equal("LOGIN_FAILED"))
		}

		before := core.keyring.pepperWork()
		_, err := browser.loginPassword(ctx, grace.email, wrongPassword)

		answer := loginAnswerOf(err)
		Expect(answer.code).To(Equal(connect.CodeResourceExhausted))
		Expect(answer.reason).To(Equal("LOGIN_DELAYED"))
		Expect(answer.retryDelay).To(Equal(time.Second), "the person sees the remaining wait")
		Expect(core.keyring.pepperWork()).To(Equal(before), "a waiting address costs no hashing")

		clock.Advance(time.Second)
		Expect(browser.passwordAndCode(ctx, grace, clock.Now())).To(Succeed())
		session, err := browser.session(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetAccountId()).To(Equal(graceAccountID))
	})

	It("logs the cause of every kind of failed login, and no address, password, or code", func(ctx SpecContext) {
		waiting := "katherine.johnson@example.com"
		wrongCode := loginWrongCode(grace.key, clock.Now())
		wrongRecoveryCode := "wxyz-2345"
		Expect(grace.recoveryCodes).NotTo(ContainElement(wrongRecoveryCode))
		typedCode := loginCode(grace.key, clock.Now())

		_, err := browser.loginPassword(ctx, grace.email, wrongPassword)
		Expect(loginAnswerOf(err).reason).To(Equal("LOGIN_FAILED"))

		challenge, err := browser.loginPassword(ctx, grace.email, grace.password)
		Expect(err).NotTo(HaveOccurred())
		Expect(loginAnswerOf(browser.verifyCode(ctx, challenge, wrongCode)).reason).To(Equal("LOGIN_FAILED"))

		challenge, err = browser.loginPassword(ctx, grace.email, grace.password)
		Expect(err).NotTo(HaveOccurred())
		_, err = browser.useRecoveryCode(ctx, challenge, wrongRecoveryCode)
		Expect(loginAnswerOf(err).reason).To(Equal("LOGIN_FAILED"))

		expired := loginAnswerOf(browser.verifyCode(ctx, uuid.New().String(), typedCode))
		Expect(expired.code).To(Equal(connect.CodeFailedPrecondition))
		Expect(expired.reason).To(Equal("LOGIN_EXPIRED"))

		for range 5 {
			_, err = browser.loginPassword(ctx, waiting, wrongPassword)
			Expect(loginAnswerOf(err).reason).To(Equal("LOGIN_FAILED"))
		}
		_, err = browser.loginPassword(ctx, waiting, wrongPassword)
		Expect(loginAnswerOf(err).reason).To(Equal("LOGIN_DELAYED"))

		lines := core.log.lines()
		for _, cause := range []string{"password", "code", "recovery_code", "challenge", "delayed"} {
			Expect(lines).To(ContainElement(SatisfyAll(
				ContainSubstring("level=INFO"),
				ContainSubstring(`msg="login failed"`),
				MatchRegexp(`(^| )cause=`+cause+`( |$)`),
			)), "a line names the cause %s", cause)
		}
		log := strings.Join(lines, "\n")
		secrets := []string{
			grace.email, "grace.hopper", waiting, "katherine.johnson",
			grace.password, wrongPassword,
			wrongCode, typedCode, wrongRecoveryCode, grace.key,
		}
		secrets = append(secrets, grace.recoveryCodes...)
		for _, secret := range secrets {
			Expect(log).NotTo(ContainSubstring(secret))
		}
	})
})

// loginPassword sends the address and the password, and returns the login
// that waits for the second factor.
func (b *loginBrowser) loginPassword(ctx context.Context, email, password string) (string, error) {
	ctx, call := b.forward(ctx)
	res, err := b.auth.LoginPassword(ctx, &authv1alpha1.LoginPasswordRequest{Email: email, Password: password})
	b.keepCookie(call)
	return res.GetChallengeId(), err
}

func (b *loginBrowser) verifyCode(ctx context.Context, challenge, code string) error {
	ctx, call := b.forward(ctx)
	_, err := b.auth.VerifyCode(ctx, &authv1alpha1.VerifyCodeRequest{ChallengeId: challenge, Code: code})
	b.keepCookie(call)
	return err
}

func (b *loginBrowser) useRecoveryCode(ctx context.Context, challenge, code string) (*authv1alpha1.UseRecoveryCodeResponse, error) {
	ctx, call := b.forward(ctx)
	res, err := b.auth.UseRecoveryCode(ctx, &authv1alpha1.UseRecoveryCodeRequest{ChallengeId: challenge, RecoveryCode: code})
	b.keepCookie(call)
	return res, err
}

func (b *loginBrowser) confirmAuthenticator(ctx context.Context, challenge, code string) error {
	ctx, call := b.forward(ctx)
	_, err := b.auth.ConfirmAuthenticator(ctx, &authv1alpha1.ConfirmAuthenticatorRequest{ChallengeId: challenge, Code: code})
	b.keepCookie(call)
	return err
}

// passwordAndCode logs the member in with the password and the code that the
// authenticator app shows at the given time.
func (b *loginBrowser) passwordAndCode(ctx context.Context, m loginMember, at time.Time) error {
	challenge, err := b.loginPassword(ctx, m.email, m.password)
	if err != nil {
		return err
	}
	return b.verifyCode(ctx, challenge, loginCode(m.key, at))
}

// loginAnswer is what a person sees of a failed login.
type loginAnswer struct {
	code       connect.Code
	reason     string
	message    string
	retryDelay time.Duration
}

func loginAnswerOf(err error) loginAnswer {
	GinkgoHelper()
	var connectErr *connect.Error
	Expect(errors.As(err, &connectErr)).To(BeTrue(), "not a Connect error: %v", err)

	answer := loginAnswer{code: connectErr.Code(), message: connectErr.Message()}
	for _, d := range connectErr.Details() {
		msg, err := connectproto.UnmarshalErrorDetail(d)
		Expect(err).NotTo(HaveOccurred())
		switch detail := msg.(type) {
		case *errdetails.ErrorInfo:
			answer.reason = detail.GetReason()
		case *errdetails.RetryInfo:
			answer.retryDelay = detail.GetRetryDelay().AsDuration()
		}
	}
	return answer
}
