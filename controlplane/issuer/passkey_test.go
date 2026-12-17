package issuer_test

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/descope/virtualwebauthn"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/controlplane/issuer"
	"konfidence.cloud/internal/runtime/runtimetest"
)

const publicURL = "https://konfidence.example.com"

var _ = Describe("Registering the passkey of a superadmin", func() {
	var (
		clock    *testClock
		passkeys issuerv1connect.PasskeyServiceClient
	)

	BeforeEach(func(ctx SpecContext) {
		clock = &testClock{now: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
		passkeys = startIssuer(ctx, clock.Now)
	})

	It("refuses a passkey created on another origin than the public URL, so no passkey exists", func(ctx SpecContext) {
		reg := beginRegistration(ctx, passkeys)
		response := createPasskey(reg, "https://konfidence-login.example.net", virtualwebauthn.AuthenticatorOptions{})

		res, err := finishRegistration(ctx, passkeys, reg, response)

		expectRefused(err)
		Expect(res.GetCredentialId()).To(BeEmpty())
	})

	It("refuses a passkey created without user verification, so no passkey exists", func(ctx SpecContext) {
		reg := beginRegistration(ctx, passkeys)
		response := createPasskey(reg, publicURL, virtualwebauthn.AuthenticatorOptions{UserNotVerified: true})

		res, err := finishRegistration(ctx, passkeys, reg, response)

		expectRefused(err)
		Expect(res.GetCredentialId()).To(BeEmpty())
	})

	It("refuses a registration finished after 5 minutes, and the person registers after starting again", func(ctx SpecContext) {
		expired := beginRegistration(ctx, passkeys)
		clock.Advance(5*time.Minute + time.Second)

		res, err := finishRegistration(ctx, passkeys, expired, createPasskey(expired, publicURL, virtualwebauthn.AuthenticatorOptions{}))

		expectRefused(err)
		Expect(res.GetCredentialId()).To(BeEmpty())

		again := beginRegistration(ctx, passkeys)
		credential := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
		response := virtualwebauthn.CreateAttestationResponse(relyingParty(again, publicURL), virtualwebauthn.NewAuthenticator(), credential, *again.options)

		res, err = finishRegistration(ctx, passkeys, again, response)

		Expect(err).NotTo(HaveOccurred())
		Expect(res.GetCredentialId()).To(Equal(credential.ID))
	})
})

// testClock lets a test move the time of the issuer forward. The issuer may
// read it from its handler goroutines, hence the mutex.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// startIssuer runs the issuer beside a fake core and returns the client the
// core would use for it.
func startIssuer(ctx context.Context, now func() time.Time) issuerv1connect.PasskeyServiceClient {
	u, err := url.Parse(publicURL)
	Expect(err).NotTo(HaveOccurred())
	core := runtimetest.NewCore(GinkgoTB(), runtimetest.WithPublicURL(u))

	svc, err := issuer.NewWithClock(ctx, core.RequestPathEnv("issuer"), now)
	Expect(err).NotTo(HaveOccurred())
	core.Start(svc)

	return issuerv1connect.NewPasskeyServiceClient(core.Dial("issuer"))
}

// registration is what the core holds between both calls: the user handle it
// chose, the ceremony it stores, and the options it hands to the browser.
type registration struct {
	userHandle []byte
	ceremony   []byte
	options    *virtualwebauthn.AttestationOptions
}

func beginRegistration(ctx context.Context, passkeys issuerv1connect.PasskeyServiceClient) registration {
	userHandle := make([]byte, 32)
	_, err := rand.Read(userHandle)
	Expect(err).NotTo(HaveOccurred())

	res, err := passkeys.BeginRegistration(ctx, &issuerv1.BeginRegistrationRequest{
		UserHandle:      userHandle,
		UserName:        "ada.lovelace@example.com (superadmin)",
		UserDisplayName: "Ada Lovelace (superadmin)",
	})
	Expect(err).NotTo(HaveOccurred())

	options, err := virtualwebauthn.ParseAttestationOptions(res.GetCreationOptionsJson())
	Expect(err).NotTo(HaveOccurred())

	return registration{userHandle: userHandle, ceremony: res.GetCeremony(), options: options}
}

// relyingParty is what a browser on origin sees: the relying party ID of the
// options and the origin it runs on.
func relyingParty(reg registration, origin string) virtualwebauthn.RelyingParty {
	return virtualwebauthn.RelyingParty{ID: reg.options.RelyingPartyID, Name: reg.options.RelyingPartyName, Origin: origin}
}

// createPasskey answers the options as a browser on origin would, with an
// authenticator of the given behaviour.
func createPasskey(reg registration, origin string, authenticator virtualwebauthn.AuthenticatorOptions) string {
	return virtualwebauthn.CreateAttestationResponse(
		relyingParty(reg, origin),
		virtualwebauthn.NewAuthenticatorWithOptions(authenticator),
		virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
		*reg.options,
	)
}

func finishRegistration(ctx context.Context, passkeys issuerv1connect.PasskeyServiceClient, reg registration, responseJSON string) (*issuerv1.FinishRegistrationResponse, error) {
	return passkeys.FinishRegistration(ctx, &issuerv1.FinishRegistrationRequest{
		Ceremony:     reg.ceremony,
		UserHandle:   reg.userHandle,
		ResponseJson: responseJSON,
	})
}

// expectRefused checks the refusal the core maps to SETUP_PASSKEY_INVALID.
func expectRefused(err error) {
	var connectErr *connect.Error
	Expect(errors.As(err, &connectErr)).To(BeTrue(), "not a Connect error: %v", err)
	Expect(connectErr.Code()).To(Equal(connect.CodeInvalidArgument))

	var reasons []string
	for _, d := range connectErr.Details() {
		msg, err := connectproto.UnmarshalErrorDetail(d)
		Expect(err).NotTo(HaveOccurred())
		if info, ok := msg.(*errdetails.ErrorInfo); ok {
			reasons = append(reasons, info.GetReason())
		}
	}
	Expect(reasons).To(ConsistOf("INVALID_REQUEST"))
}
