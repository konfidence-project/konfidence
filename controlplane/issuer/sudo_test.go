package issuer_test

import (
	"context"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/descope/virtualwebauthn"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
)

var _ = Describe("Entering sudo mode in the dialog \"Confirm it's you\"", func() {
	var (
		clock *testClock
		core  *loginCore
	)

	BeforeEach(func(ctx SpecContext) {
		clock = &testClock{now: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
		core = startLoginCore(ctx, clock.Now)
	})

	Context("as a superadmin with a passkey", func() {
		var (
			ada     loginPasskey
			browser *loginBrowser
		)

		BeforeEach(func(ctx SpecContext) {
			ada = core.setUpSuperadmin(ctx)
			browser = core.newBrowser()
			Expect(browser.login(ctx, ada)).To(Succeed())
			// The sudo mode of the login runs out.
			clock.Advance(loginSudoLength + time.Minute)
			Expect(core.sudoMode(browser.cookie)).To(BeFalse())
		})

		It("gives the browser a new session cookie and the end time of sudo mode for a passkey of the account", func(ctx SpecContext) {
			before := browser.cookie

			session, err := browser.confirmWithPasskey(ctx, ada)

			Expect(err).NotTo(HaveOccurred())
			Expect(browser.cookie).NotTo(BeEmpty())
			Expect(browser.cookie).NotTo(Equal(before))
			Expect(session.GetSudoExpireTime().AsTime()).To(Equal(clock.Now().Add(loginSudoLength)))
			Expect(core.sudoMode(browser.cookie)).To(BeTrue())

			current, err := browser.session(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(current.GetSudoExpireTime().AsTime()).To(Equal(clock.Now().Add(loginSudoLength)))
		})

		It("refuses a passkey of another account with SUDO_FAILED, and sudo mode does not start", func(ctx SpecContext) {
			grace := core.joinWithPassword(ctx, graceAccountID, graceName, graceEmail, gracePassword)
			gracesPasskey := core.addPasskey(ctx, grace.accountID)
			before := browser.cookie

			_, err := browser.confirmWithPasskey(ctx, gracesPasskey)

			sudoRefusal(err)
			Expect(browser.cookie).To(Equal(before), "the browser keeps its session")
			Expect(core.opens(before)).To(BeTrue())
			Expect(core.sudoMode(before)).To(BeFalse())
		})
	})

	Context("as a member with an authenticator app", func() {
		var (
			grace   loginMember
			browser *loginBrowser
		)

		BeforeEach(func(ctx SpecContext) {
			grace = core.joinWithPassword(ctx, graceAccountID, graceName, graceEmail, gracePassword)
			// The code of the invite lies well before every code of these logins.
			clock.Advance(10 * time.Minute)
			browser = core.newBrowser()
			Expect(browser.passwordAndCode(ctx, grace, clock.Now())).To(Succeed())
		})

		It("gives the browser a new session cookie and the end time of sudo mode for a code of the authenticator", func(ctx SpecContext) {
			clock.Advance(loginSudoLength + time.Minute)
			Expect(core.sudoMode(browser.cookie)).To(BeFalse())
			before := browser.cookie

			session, err := browser.confirmWithCode(ctx, loginCode(grace.key, clock.Now()))

			Expect(err).NotTo(HaveOccurred())
			Expect(browser.cookie).NotTo(BeEmpty())
			Expect(browser.cookie).NotTo(Equal(before))
			Expect(session.GetSudoExpireTime().AsTime()).To(Equal(clock.Now().Add(loginSudoLength)))
			Expect(core.sudoMode(browser.cookie)).To(BeTrue())

			current, err := browser.session(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(current.GetSudoExpireTime().AsTime()).To(Equal(clock.Now().Add(loginSudoLength)))
		})

		It("refuses a recovery code typed into the dialog, and sudo mode does not start", func(ctx SpecContext) {
			clock.Advance(loginSudoLength + time.Minute)
			before := browser.cookie
			unused := core.unusedRecoveryCodes(grace.email)

			_, err := browser.confirmWithCode(ctx, grace.recoveryCodes[0])

			Expect(err).To(HaveOccurred())
			Expect(connect.CodeOf(err)).To(Equal(connect.CodeInvalidArgument))
			Expect(browser.cookie).To(Equal(before))
			Expect(core.sudoMode(before)).To(BeFalse())
			Expect(core.unusedRecoveryCodes(grace.email)).To(Equal(unused), "the recovery code still works for a login")
		})

		It("refuses the code that logged the person in with SUDO_FAILED, and the session stays without sudo mode", func(ctx SpecContext) {
			usedCode := loginCode(grace.key, clock.Now())
			Expect(browser.endSudo(ctx)).To(Succeed())
			before := browser.cookie

			_, err := browser.confirmWithCode(ctx, usedCode)

			sudoRefusal(err)
			Expect(browser.cookie).To(Equal(before))
			Expect(core.opens(before)).To(BeTrue(), "the person stays logged in")
			session, err := browser.session(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(session.GetSudoExpireTime()).To(BeNil())
		})

		It("answers the entry into sudo mode with a cookie of another value than the one of the request, and the old value opens nothing", func(ctx SpecContext) {
			clock.Advance(time.Minute)
			sent := browser.cookie

			_, err := browser.confirmWithCode(ctx, loginCode(grace.key, clock.Now()))

			Expect(err).NotTo(HaveOccurred())
			Expect(browser.cookie).NotTo(BeEmpty())
			Expect(browser.cookie).NotTo(Equal(sent))
			Expect(core.opens(sent)).To(BeFalse())
			Expect(core.opens(browser.cookie)).To(BeTrue())
		})
	})
})

// confirmWithPasskey answers "Confirm it's you" with the passkey k on the
// page of the public URL.
func (b *loginBrowser) confirmWithPasskey(ctx context.Context, k loginPasskey) (*authv1alpha1.Session, error) {
	GinkgoHelper()
	beginCtx, _ := b.forward(ctx)
	begun, err := b.auth.BeginSudo(beginCtx, &authv1alpha1.BeginSudoRequest{})
	Expect(err).NotTo(HaveOccurred())
	options, err := virtualwebauthn.ParseAssertionOptions(begun.GetRequestOptionsJson())
	Expect(err).NotTo(HaveOccurred())

	rp := virtualwebauthn.RelyingParty{ID: options.RelyingPartyID, Origin: publicURL}
	return b.finishSudo(ctx, &authv1alpha1.FinishSudoRequest{
		ChallengeId: begun.GetChallengeId(),
		Proof: &authv1alpha1.FinishSudoRequest_ResponseJson{
			ResponseJson: virtualwebauthn.CreateAssertionResponse(rp, k.authenticator, k.credential, *options),
		},
	})
}

// confirmWithCode answers "Confirm it's you" with what the person typed into
// the code field.
func (b *loginBrowser) confirmWithCode(ctx context.Context, typed string) (*authv1alpha1.Session, error) {
	return b.finishSudo(ctx, &authv1alpha1.FinishSudoRequest{
		Proof: &authv1alpha1.FinishSudoRequest_Code{Code: typed},
	})
}

func (b *loginBrowser) finishSudo(ctx context.Context, req *authv1alpha1.FinishSudoRequest) (*authv1alpha1.Session, error) {
	ctx, call := b.forward(ctx)
	res, err := b.auth.FinishSudo(ctx, req)
	b.keepCookie(call)
	return res.GetSession(), err
}

// endSudo is "End now" in the top bar.
func (b *loginBrowser) endSudo(ctx context.Context) error {
	ctx, call := b.forward(ctx)
	_, err := b.auth.EndSudo(ctx, &authv1alpha1.EndSudoRequest{})
	b.keepCookie(call)
	return err
}

// sudoRefusal checks that err is the one refusal of a wrong sudo proof.
func sudoRefusal(err error) {
	GinkgoHelper()
	answer := loginAnswerOf(err)
	Expect(answer.code).To(Equal(connect.CodeInvalidArgument))
	Expect(answer.reason).To(Equal("SUDO_FAILED"))
}
