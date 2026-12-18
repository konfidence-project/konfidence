package core_test

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"fmt"
	"net/http"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/internal/runtime"
)

var _ = Describe("Getting a signature from the keyring", func() {
	var p *process

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
	})

	It("gives the issuer a signature for an organisation that the stored public key verifies", func(ctx SpecContext) {
		organisationID := p.newOrganisation(ctx, "Northwind Telecom", "northwind-telecom")
		request := keyringTokenRequest(organisationID)

		signed, err := p.loginKeyring().Sign(ctx, request)

		Expect(err).NotTo(HaveOccurred())
		Expect(p.verifiesWithStoredKey(signed, request)).To(Succeed())
	})

	It("refuses the issuer a signature for an unknown organisation, and stores no key of it", func(ctx SpecContext) {
		unknown := uuid.Must(uuid.NewV7())

		signed, err := p.loginKeyring().Sign(ctx, keyringTokenRequest(publicid.Format(publicid.Organisation, unknown)))

		Expect(outcome(err)).To(Equal("not_found NOT_FOUND"))
		Expect(signed.GetSignature()).To(BeEmpty())
		Expect(p.count(`SELECT count(*) FROM keyring.key WHERE organisation_id = $1`, unknown)).To(BeZero())
	})

	It("signs the first tokens of a new organisation with one key, even when they arrive at once", func(ctx SpecContext) {
		organisationID := p.newOrganisation(ctx, "Contoso Logistics", "contoso-logistics")
		request := keyringTokenRequest(organisationID)

		const callers = 8
		answers := make([]*keyringv1.SignResponse, callers)
		errs := make([]error, callers)
		var wg sync.WaitGroup
		for i := range callers {
			wg.Go(func() { answers[i], errs[i] = p.loginKeyring().Sign(ctx, request) })
		}
		wg.Wait()

		keyIDs := map[string]bool{}
		for i := range callers {
			Expect(errs[i]).NotTo(HaveOccurred())
			Expect(p.verifiesWithStoredKey(answers[i], request)).To(Succeed())
			keyIDs[answers[i].GetKeyId()] = true
		}
		Expect(keyIDs).To(HaveLen(1))
		Expect(p.count(`SELECT count(*) FROM keyring.key WHERE organisation_id = $1`, organisationUUID(organisationID))).To(Equal(1))
	})

	It("refuses the issuer a signature with a key that the issuer brings", func(ctx SpecContext) {
		request := keyringTokenRequest("")
		request.Key = &keyringv1.WrappedKey{
			KeyId:   publicid.Format(publicid.Kind("key"), uuid.Must(uuid.NewV7())),
			KekId:   testKEKID(),
			Wrapped: bytes.Repeat([]byte{42}, wrappedKeyBytes),
		}

		signed, err := p.loginKeyring().Sign(ctx, request)

		Expect(outcome(err)).To(Equal("invalid_argument INVALID_REQUEST"))
		Expect(signed.GetSignature()).To(BeEmpty())
	})

	It("refuses the issuer to unlock the keyring", func(ctx SpecContext) {
		_, err := p.loginKeyring().Unlock(ctx, &keyringv1.UnlockRequest{})

		Expect(outcome(err)).To(Equal("permission_denied PERMISSION_DENIED"))
	})

	It("refuses the issuer to create a key, and stores none", func(ctx SpecContext) {
		organisationID := p.newOrganisation(ctx, "Fabrikam Payments", "fabrikam-payments")

		created, err := p.loginKeyring().CreateKey(ctx, &keyringv1.CreateKeyRequest{
			Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, OrganisationId: organisationID,
		})

		Expect(outcome(err)).To(Equal("permission_denied PERMISSION_DENIED"))
		Expect(created.GetKey()).To(BeNil())
		Expect(p.count(`SELECT count(*) FROM keyring.key WHERE organisation_id = $1`, organisationUUID(organisationID))).To(BeZero())
	})

	It("refuses the issuer the signature of a webhook", func(ctx SpecContext) {
		organisationID := p.newOrganisation(ctx, "Tailspin Toys", "tailspin-toys")

		signed, err := p.loginKeyring().HmacWithSecret(ctx, &keyringv1.HmacWithSecretRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET,
			OrganisationId: organisationID,
			Context:        "whe_checkout-api-deploys",
			Ciphertext:     bytes.Repeat([]byte{42}, minCiphertext+16),
			Data:           []byte(`{"event":"promotion.approved","release":"checkout-api 1.4.2"}`),
		})

		Expect(outcome(err)).To(Equal("permission_denied PERMISSION_DENIED"))
		Expect(signed.GetMac()).To(BeEmpty())
	})

	It("refuses a builder a signature, and stores no key", func(ctx SpecContext) {
		internalPort := fmt.Sprintf("http://127.0.0.1:%d", p.ports.internal)
		client := connect.NewClient(connecthttp.NewTransport(httpClient(), internalPort))
		ctxAsBuilder, call := connect.NewClientContext(ctx)
		call.RequestHeader().Set("Konfidence-Component", "builder")

		// The installation always exists, so only the caller is wrong.
		signed, err := keyringv1connect.NewKeyringServiceClient(client).Sign(ctxAsBuilder, keyringTokenRequest(""))

		Expect(outcome(err)).To(Equal("permission_denied PERMISSION_DENIED"))
		Expect(signed.GetSignature()).To(BeEmpty())
		Expect(p.count(`SELECT count(*) FROM keyring.key WHERE purpose = 'token'`)).To(BeZero())
	})
})

var _ = Describe("Starting a replica without the keys of an installation", func() {
	It("stops while accounts exist, names the reason of the keyring, and stores no key", func() {
		p, stop := startStoppable(core.NewTestComponent(nil, nil), settings{databaseURL: migratedDatabase()})
		p.setUp()
		stop()
		// A database of version 0.2.0 holds accounts and no keys, and this
		// replica finds no key file.
		p.sql(`DELETE FROM keyring.key`)

		_, err := runUntilExit(core.NewTestComponent(nil, nil), p.configPath)

		Expect(err).To(MatchError(ContainSubstring(noKeyFileReason)))
		Expect(p.count(`SELECT count(*) FROM keyring.key`)).To(BeZero())
	})
})

// keyringTokenRequest asks for the signature of an access token. An empty
// organisation means the installation.
func keyringTokenRequest(organisationID string) *keyringv1.SignRequest {
	return &keyringv1.SignRequest{
		Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN,
		OrganisationId: organisationID,
		PayloadType:    "application/vnd.konfidence.access-token.v1+protobuf",
		Payload:        []byte("access token of ada.lovelace@example.com"),
	}
}

// newOrganisation sets the installation up, lets the superadmin create an
// organisation, and returns its ID.
func (p *process) newOrganisation(ctx context.Context, name, slug string) string {
	superadmin := p.newBrowser()
	superadmin.setUp()
	created, err := superadmin.organisations().CreateOrganisation(ctx, &organisationv1alpha1.CreateOrganisationRequest{
		Name:               name,
		Slug:               slug,
		AdministratorEmail: "grace.hopper@example.com",
	})
	Expect(err).NotTo(HaveOccurred())
	return created.GetOrganisation().GetId()
}

func organisationUUID(organisationID string) uuid.UUID {
	id, err := publicid.Parse(publicid.Organisation, organisationID)
	Expect(err).NotTo(HaveOccurred())
	return id
}

// verifiesWithStoredKey checks a signature with the public key that the
// database holds for the key ID of the answer, as a verifier does.
func (p *process) verifiesWithStoredKey(signed *keyringv1.SignResponse, request *keyringv1.SignRequest) error {
	ctx := context.Background()
	var encoded []byte
	err := p.dbConn(ctx).QueryRow(ctx, `SELECT public_key FROM keyring.key WHERE key_id = $1`, signed.GetKeyId()).Scan(&encoded)
	if err != nil {
		return fmt.Errorf("read the public key of %q: %w", signed.GetKeyId(), err)
	}
	publicKey, err := mldsa.NewPublicKey(mldsa.MLDSA65(), encoded)
	if err != nil {
		return err
	}
	return mldsa.Verify(publicKey, dssePAE(request.GetPayloadType(), request.GetPayload()), signed.GetSignature(), &mldsa.Options{})
}

// startStoppable starts the core on s like startReady, and returns a stop that
// ends the process as a signal does, so a test can start it again.
func startStoppable(component runtime.Component, s settings) (p *process, stop func()) {
	p = &process{
		ports: freePorts(), logs: captureLogs(), scheme: "http", databaseURL: s.databaseURL,
		issuer: &issuerSwitch{}, keyring: &keyringRecord{},
	}
	p.origin = publicURLOf(p.ports, s)
	p.configPath = writeConfig(configFile(p.ports, s))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		defer GinkgoRecover()
		done <- runtime.Run(ctx, p.configPath, []string{"all"}, registry(component, p.issuer, p.keyring))
	}()
	var once sync.Once
	stop = func() {
		once.Do(func() {
			cancel()
			Eventually(done, 35*time.Second).Should(Receive(BeNil()), "a process exits with 0 after a signal")
		})
	}
	DeferCleanup(stop)
	Eventually(p.readyz, 15*time.Second, 100*time.Millisecond).Should(Equal(http.StatusOK), "the core turns ready:\n%s", p.logs)
	return p, stop
}
