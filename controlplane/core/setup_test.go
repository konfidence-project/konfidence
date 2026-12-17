package core_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	"connectrpc.com/connect/v2"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	setupv1alpha1 "konfidence.cloud/api/konfidence/setup/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

var _ = Describe("the setup of an installation", func() {
	var p *process

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
	})

	It("lets the first superadmin finish the setup with a passkey, and then reports it set up", func() {
		token := p.invite()

		Expect(p.finishSetup(token, p.createPasskey(token))).To(Succeed())

		_, err := p.setupClient().GetSetupState(context.Background(), &setupv1alpha1.GetSetupStateRequest{})
		Expect(outcome(err)).To(Equal(setupClosed))
		Expect(p.superadmins()).To(Equal(1))
	})

	It("logs the first superadmin in, so the browser needs no second passkey dialog", func() {
		b := p.newBrowser()

		b.setUp()

		res, err := b.auth().GetSession(context.Background(), &authv1alpha1.GetSessionRequest{})
		Expect(err).NotTo(HaveOccurred())
		Expect(res.GetSession().GetName()).To(Equal(setupName))
		Expect(res.GetSession().GetEmail()).To(Equal(setupEmail))
	})

	It("logs the new superadmin by ID, without their name or e-mail address", func() {
		b := p.newBrowser()
		b.setUp()
		res, err := b.auth().GetSession(context.Background(), &authv1alpha1.GetSessionRequest{})
		Expect(err).NotTo(HaveOccurred())

		Eventually(func() []string { return linesWith(p.logs.String(), `msg="superadmin created"`) }, 5*time.Second, 20*time.Millisecond).
			Should(ConsistOf(ContainSubstring("account_id=" + res.GetSession().GetAccountId())))
		for _, secret := range []string{setupName, setupEmail} {
			Expect(p.logs.String()).NotTo(ContainSubstring(secret))
		}
	})

	Context("after the first superadmin finished the setup", func() {
		var usedToken, usedResponse string

		BeforeEach(func() {
			usedToken, usedResponse = p.setUp()
		})

		DescribeTable("closes every method of the setup to a call with valid fields",
			func(call func() error) {
				Expect(outcome(call())).To(Equal(setupClosed))
			},
			Entry("GetSetupState", func() error {
				_, err := p.setupClient().GetSetupState(context.Background(), &setupv1alpha1.GetSetupStateRequest{})
				return err
			}),
			Entry("BeginSetup", func() error {
				_, err := p.beginSetup(randomToken())
				return err
			}),
			Entry("FinishSetup", func() error {
				return p.finishSetup(randomToken(), `{"id":"credential","type":"public-key"}`)
			}),
		)

		It("refuses the used link a second time", func() {
			_, err := p.beginSetup(usedToken)

			Expect(outcome(err)).To(Equal(setupClosed))
		})

		It("refuses a retried finish of the browser and keeps one superadmin", func() {
			err := p.finishSetup(usedToken, usedResponse)

			Expect(outcome(err)).To(Equal(setupClosed))
			Expect(p.superadmins()).To(Equal(1))
		})

		It("refuses an invite with the cause that a superadmin exists, and creates no link", func() {
			links := p.count(`SELECT count(*) FROM account.link`)

			link, _, err := core.InviteSuperadminTraced(context.Background(), p.configPath)

			Expect(err).To(MatchError(core.ErrSetupClosed))
			Expect(err.Error()).To(ContainSubstring("a superadmin exists"))
			Expect(link).To(BeEmpty())
			Expect(p.count(`SELECT count(*) FROM account.link`)).To(Equal(links))
		})
	})

	It("refuses an expired link", func() {
		token := p.invite()
		p.sql(`UPDATE account.link SET expires_at = now() - interval '1 second' WHERE token_hash = $1`, tokenHash(token))

		_, err := p.beginSetup(token)

		Expect(outcome(err)).To(Equal(setupLinkInvalid))
	})

	It("refuses a link that the installation never created", func() {
		p.invite()

		_, err := p.beginSetup(randomToken())

		Expect(outcome(err)).To(Equal(setupLinkInvalid))
	})

	It("refuses a malformed token as an invalid request", func() {
		_, err := p.beginSetup("abcdefghij")

		Expect(outcome(err)).To(Equal(setupInvalidRequest))
	})

	It("refuses a passkey that a browser created for another origin, and creates no superadmin", func() {
		token := p.invite()
		res, err := p.beginSetup(token)
		Expect(err).NotTo(HaveOccurred())

		err = p.finishSetup(token, browserCreatesPasskey(res.GetCreationOptionsJson(), "https://konfidence-login.example.net"))

		Expect(outcome(err)).To(Equal(setupPasskeyInvalid))
		Expect(p.superadmins()).To(BeZero())
		state, err := p.setupClient().GetSetupState(context.Background(), &setupv1alpha1.GetSetupStateRequest{})
		Expect(err).NotTo(HaveOccurred())
		Expect(state.GetSetupState().GetPhase()).To(Equal(setupv1alpha1.SetupPhase_SETUP_PHASE_REQUIRED))
	})

	It("refuses a finish after the passkey challenge expired, and lets the person begin again with the same link", func() {
		token := p.invite()
		response := p.createPasskey(token)
		p.sql(`UPDATE account.passkey_challenge SET expires_at = now() - interval '1 second'
			WHERE link_id = (SELECT id FROM account.link WHERE token_hash = $1)`, tokenHash(token))

		err := p.finishSetup(token, response)

		Expect(outcome(err)).To(Equal(setupPasskeyInvalid))
		Expect(p.finishSetup(token, p.createPasskey(token))).To(Succeed())
	})

	It("lets exactly one of two browsers that finish at the same time create the superadmin", func() {
		tokens := []string{p.invite(), p.invite()}
		// Two addresses, so only the rule of the first finished setup can refuse the second.
		responses := []string{
			p.createPasskeyAs(tokens[0], setupName, setupEmail),
			p.createPasskeyAs(tokens[1], "Grace Hopper", "grace.hopper@example.com"),
		}

		release := make(chan struct{})
		outcomes := make(chan string, len(tokens))
		for i := range tokens {
			go func() {
				defer GinkgoRecover()
				<-release
				outcomes <- outcome(p.finishSetup(tokens[i], responses[i]))
			}()
		}
		close(release)

		Expect([]string{<-outcomes, <-outcomes}).To(ConsistOf(setupSucceeded, setupClosed))
		Expect(p.superadmins()).To(Equal(1))
	})

	It("logs in only the person whose setup wins when two finish at the same time", func() {
		type attempt struct {
			browser         *browser
			token, response string
			outcome         string
		}
		attempts := []*attempt{{browser: p.newBrowser(), token: p.invite()}, {browser: p.newBrowser(), token: p.invite()}}
		attempts[0].response = p.createPasskeyAs(attempts[0].token, setupName, setupEmail)
		attempts[1].response = p.createPasskeyAs(attempts[1].token, "Grace Hopper", "grace.hopper@example.com")

		release := make(chan struct{})
		finished := make(chan *attempt, len(attempts))
		for _, a := range attempts {
			go func() {
				defer GinkgoRecover()
				<-release
				a.outcome = outcome(a.browser.finishSetup(a.token, a.response))
				finished <- a
			}()
		}
		close(release)

		winner, loser := <-finished, <-finished
		if winner.outcome != setupSucceeded {
			winner, loser = loser, winner
		}
		Expect([]string{winner.outcome, loser.outcome}).To(Equal([]string{setupSucceeded, setupClosed}))
		Expect(winner.browser.cookie()).NotTo(BeNil(), "the winner gets a session cookie")
		Expect(loser.browser.cookie()).To(BeNil(), "the loser gets no session cookie")
		_, err := loser.browser.auth().GetSession(context.Background(), &authv1alpha1.GetSessionRequest{})
		Expect(outcome(err)).To(Equal("unauthenticated UNAUTHENTICATED"))
	})

	It("lets a person who creates the passkey twice at once with one link finish the setup", func() {
		// The race needs both calls to write at the same moment. A held lock
		// lines them up, and three links give it three chances.
		var token string
		var answers []*setupv1alpha1.BeginSetupResponse
		for range 3 {
			token = p.invite()
			release := p.holdChallenges()
			type begun struct {
				res *setupv1alpha1.BeginSetupResponse
				err error
			}
			results := make(chan begun, 2)
			for range 2 {
				go func() {
					defer GinkgoRecover()
					res, err := p.beginSetup(token)
					results <- begun{res, err}
				}()
			}
			Eventually(p.waitingOnLocks, 3*time.Second, 20*time.Millisecond).Should(Equal(2),
				"both calls wait to store their challenge")
			release()

			answers = nil
			for range 2 {
				r := <-results
				Expect(r.err).NotTo(HaveOccurred(), "each click gets the options for the passkey dialog")
				answers = append(answers, r.res)
			}
			Expect(p.challengesOf(token)).To(Equal(1), "the link holds one passkey challenge")
		}

		var outcomes []string
		for _, answer := range answers {
			outcomes = append(outcomes, outcome(p.finishSetup(token, browserCreatesPasskey(answer.GetCreationOptionsJson(), p.origin))))
		}
		Expect(outcomes).To(ContainElement(setupSucceeded))
		Expect(p.superadmins()).To(Equal(1))
	})

	It("keeps no name or e-mail address of another person's unfinished setup once the setup is finished", func() {
		other := p.invite()
		_, err := p.beginSetupAs(other, "Grace Hopper", "grace.hopper@example.com")
		Expect(err).NotTo(HaveOccurred())

		p.setUp()

		Expect(p.count(`SELECT count(*) FROM account.passkey_challenge WHERE name = $1 OR email = $2`,
			"Grace Hopper", "grace.hopper@example.com")).To(BeZero())
		Expect(p.count(`SELECT count(*) FROM account.account WHERE name = $1 OR email = $2`,
			"Grace Hopper", "grace.hopper@example.com")).To(BeZero())
	})

	It("answers a failing issuer with an internal error that hides the cause, and logs the cause with the call", func() {
		token := p.invite()
		p.issuer.fail()

		_, err := p.beginSetup(token)

		Expect(outcome(err)).To(Equal("internal INTERNAL"))
		Expect(err.Error()).NotTo(ContainSubstring(issuerOutage))
		lines := linesWith(p.logs.String(), issuerOutage)
		Expect(lines).NotTo(BeEmpty(), "the log names the cause")
		Expect(lines[0]).To(ContainSubstring("/konfidence.setup.v1alpha1.SetupService/BeginSetup"),
			"the log names the call that failed")
	})

	It("refuses a setup link copied from the database, because it holds only the hash", func() {
		p.invite()
		var hash []byte
		ctx := context.Background()
		Expect(p.dbConn(ctx).QueryRow(ctx, `SELECT token_hash FROM account.link WHERE kind = 'setup'`).Scan(&hash)).To(Succeed())

		_, err := p.beginSetup(base64.RawURLEncoding.EncodeToString(hash))

		Expect(outcome(err)).To(Equal(setupLinkInvalid))
	})

	It("answers a setup call over REST with the same code and reason as over Connect", func() {
		body := fmt.Sprintf(`{"token":%q,"name":%q,"email":%q}`, randomToken(), setupName, setupEmail)

		res := p.do(http.MethodPost, "/api/v1alpha1/setup:begin", strings.NewReader(body),
			http.Header{"Content-Type": {"application/json"}})

		Expect(res.status).To(Equal(http.StatusBadRequest))
		code, reason := restError(res)
		Expect(code).To(Equal(connect.CodeFailedPrecondition))
		Expect(reason).To(Equal("SETUP_LINK_INVALID"))
	})
})

var _ = Describe("an installation with two replicas of the core", func() {
	It("finishes a setup on one replica that the browser began on the other", func() {
		shared := settings{databaseURL: migratedDatabase(), publicURL: fmt.Sprintf("http://localhost:%d", freePort())}
		first := startReady(core.NewTestComponent(nil, nil), shared)
		second := startReady(core.NewTestComponent(nil, nil), shared)
		token := first.invite()

		err := second.finishSetup(token, first.createPasskey(token))

		Expect(err).NotTo(HaveOccurred())
		Expect(second.superadmins()).To(Equal(1))
	})
})

// restError decodes the google.rpc.Status that a REST client gets.
func restError(res response) (connect.Code, string) {
	stat := &status.Status{}
	Expect(protojson.Unmarshal([]byte(res.body), stat)).To(Succeed(), res.body)
	for _, d := range stat.GetDetails() {
		info := &errdetails.ErrorInfo{}
		if d.MessageIs(info) {
			Expect(d.UnmarshalTo(info)).To(Succeed())
			return connect.Code(stat.GetCode()), info.GetReason()
		}
	}
	return connect.Code(stat.GetCode()), ""
}

var _ = Describe("the setup on a database that commits slowly", func() {
	It("tells the second browser and the operator that the setup is closed while the first setup still commits", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{databaseURL: slowCommitDatabase()})
		first, second := p.invite(), p.invite()
		firstResponse := p.createPasskeyAs(first, setupName, setupEmail)
		secondResponse := p.createPasskeyAs(second, "Grace Hopper", "grace.hopper@example.com")

		release := p.holdCommits()
		winner := make(chan string, 1)
		go func() {
			defer GinkgoRecover()
			winner <- outcome(p.finishSetup(first, firstResponse))
		}()
		Eventually(p.heldCommits, 5*time.Second, 20*time.Millisecond).Should(Equal(1), "the first setup commits")

		loser := make(chan string, 1)
		go func() {
			defer GinkgoRecover()
			loser <- outcome(p.finishSetup(second, secondResponse))
		}()
		invited := make(chan error, 1)
		go func() {
			defer GinkgoRecover()
			_, _, err := core.InviteSuperadminTraced(context.Background(), p.configPath)
			invited <- err
		}()
		// Both either wait for the first setup or have given up by now.
		Eventually(func() int { return p.waitingOnLocks() + len(loser) + len(invited) },
			5*time.Second, 20*time.Millisecond).Should(Equal(2))
		release()

		Eventually(winner, 5*time.Second).Should(Receive(Equal(setupSucceeded)))
		Eventually(loser, 5*time.Second).Should(Receive(Equal(setupClosed)))
		Eventually(invited, 5*time.Second).Should(Receive(MatchError(core.ErrSetupClosed)))
		Expect(p.superadmins()).To(Equal(1))
	})
})
