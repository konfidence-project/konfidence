package core_test

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"fmt"
	"net"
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
		// The table cannot hold a key of an organisation that does not exist, so
		// only the count of every stored key shows one that the core created.
		storedBefore := p.count(`SELECT count(*) FROM keyring.key`)

		signed, err := p.loginKeyring().Sign(ctx, keyringTokenRequest(publicid.Format(publicid.Organisation, unknown)))

		Expect(outcome(err)).To(Equal("not_found NOT_FOUND"))
		Expect(signed.GetSignature()).To(BeEmpty())
		Expect(p.count(`SELECT count(*) FROM keyring.key`)).To(Equal(storedBefore))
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

	It("refuses the issuer the check of a webhook signature", func(ctx SpecContext) {
		organisationID := p.newOrganisation(ctx, "Tailspin Toys", "tailspin-toys")

		checked, err := p.loginKeyring().VerifyWithSecret(ctx, &keyringv1.VerifyWithSecretRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET,
			OrganisationId: organisationID,
			Context:        "whe_checkout-api-deploys",
			Ciphertext:     bytes.Repeat([]byte{42}, minCiphertext+16),
			Data:           []byte(`{"event":"promotion.approved","release":"checkout-api 1.4.2"}`),
			ExpectedMac:    bytes.Repeat([]byte{7}, webhookMACBytes),
		})

		Expect(outcome(err)).To(Equal("permission_denied PERMISSION_DENIED"))
		Expect(checked.GetMatches()).To(BeFalse())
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

var _ = Describe("Restarting an installation with many organisations", func() {
	It("turns ready again after 40 organisations got their token and statement keys", func(ctx SpecContext) {
		p, stop := startStoppable(core.NewTestComponent(nil, nil), settings{databaseURL: migratedDatabase()})
		organisationIDs := p.insertOrganisations(ctx, 40)
		for _, organisationID := range organisationIDs {
			for _, request := range []*keyringv1.SignRequest{keyringTokenRequest(organisationID), keyringStatementRequest(organisationID)} {
				_, err := p.loginKeyring().Sign(ctx, request)
				Expect(err).NotTo(HaveOccurred())
			}
		}
		Expect(p.count(`SELECT count(*) FROM keyring.key WHERE organisation_id IS NOT NULL`)).To(Equal(80))
		stop()

		restarted, _ := startStoppable(core.NewTestComponent(nil, nil), settings{databaseURL: p.databaseURL})

		Expect(restarted.readyz()).To(Equal(http.StatusOK))
	})
})

var _ = Describe("Calling the core before it unlocked the keyring", func() {
	It("refuses the issuer a signature as unavailable, and stores no key", func(ctx SpecContext) {
		p, release := startWithHeldUnlock()

		ctxAsIssuer, keyring := p.issuerOnInternalPort(ctx)

		signed, err := keyring.Sign(ctxAsIssuer, keyringTokenRequest(""))

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeUnavailable), "the answer was %v", err)
		Expect(signed.GetSignature()).To(BeEmpty())
		Expect(p.count(`SELECT count(*) FROM keyring.key`)).To(BeZero())
		release()
		Eventually(p.readyz, 15*time.Second, 100*time.Millisecond).Should(Equal(http.StatusOK), "the core turns ready once the keyring unlocks:\n%s", p.logs)
	})
})

var _ = Describe("Starting a replica whose pepper is missing", func() {
	It("stops while accounts exist, and creates no new pepper", func() {
		p, stop := startStoppable(core.NewTestComponent(nil, nil), settings{databaseURL: migratedDatabase()})
		p.setUp()
		stop()
		// A new pepper would end every stored password.
		p.sql(`DELETE FROM keyring.key WHERE purpose = 'pepper'`)

		_, err := runUntilExit(core.NewTestComponent(nil, nil), p.configPath)

		Expect(err).To(HaveOccurred())
		Expect(p.count(`SELECT count(*) FROM keyring.key WHERE purpose = 'pepper'`)).To(BeZero())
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

// keyringStatementRequest asks for the signature of a statement.
func keyringStatementRequest(organisationID string) *keyringv1.SignRequest {
	return &keyringv1.SignRequest{
		Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT,
		OrganisationId: organisationID,
		PayloadType:    "application/vnd.konfidence.statement.v1+protobuf",
		Payload:        []byte("checkout-api 1.4.2 passed its checks"),
	}
}

// insertOrganisations stores n organisations straight in the database, as a
// long-running installation holds them, and returns their IDs.
func (p *process) insertOrganisations(ctx context.Context, n int) []string {
	conn := p.dbConn(ctx)
	ids := make([]string, 0, n)
	for i := range n {
		id := uuid.Must(uuid.NewV7())
		_, err := conn.Exec(ctx, `INSERT INTO organisation.organisation (id, name, slug) VALUES ($1, $2, $3)`,
			id, fmt.Sprintf("Retail Team %02d", i+1), fmt.Sprintf("retail-team-%02d", i+1))
		Expect(err).NotTo(HaveOccurred())
		ids = append(ids, publicid.Format(publicid.Organisation, id))
	}
	return ids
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
	var storedOrganisation string
	err := p.dbConn(ctx).QueryRow(ctx,
		`SELECT public_key, coalesce(organisation_id::text, '') FROM keyring.key WHERE key_id = $1`,
		signed.GetKeyId()).Scan(&encoded, &storedOrganisation)
	if err != nil {
		return fmt.Errorf("read the public key of %q: %w", signed.GetKeyId(), err)
	}
	requested := ""
	if request.GetOrganisationId() != "" {
		requested = organisationUUID(request.GetOrganisationId()).String()
	}
	if storedOrganisation != requested {
		return fmt.Errorf("key %q belongs to organisation %q, and the request named %q",
			signed.GetKeyId(), storedOrganisation, requested)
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

// startWithHeldUnlock starts the core on a migrated database while the test
// keyring holds Unlock, and returns once the core waits for it and its
// internal port accepts calls. release lets Unlock answer.
func startWithHeldUnlock() (p *process, release func()) {
	s := settings{databaseURL: migratedDatabase()}
	p = &process{
		ports: freePorts(), logs: captureLogs(), scheme: "http", databaseURL: s.databaseURL,
		issuer: &issuerSwitch{}, keyring: &keyringRecord{},
	}
	p.origin = publicURLOf(p.ports, s)
	p.configPath = writeConfig(configFile(p.ports, s))
	waiting, release := p.keyring.holdUnlock()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		defer GinkgoRecover()
		done <- runtime.Run(ctx, p.configPath, []string{"all"}, registry(core.NewTestComponent(nil, nil), p.issuer, p.keyring))
	}()
	DeferCleanup(func() {
		cancel()
		Eventually(done, 35*time.Second).Should(Receive(BeNil()), "a process exits with 0 after a signal")
	})
	// Registered after the stop, so it runs first.
	DeferCleanup(release)

	// The core gives up on Unlock after 5 s, so the test has to call it before.
	Eventually(waiting, 4*time.Second).Should(BeClosed(), "the core calls Unlock:\n%s", p.logs)
	Eventually(func() error {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p.ports.internal), 100*time.Millisecond)
		if err != nil {
			return err
		}
		return conn.Close()
	}, time.Second, 20*time.Millisecond).Should(Succeed(), "the internal port accepts calls while the core starts")
	return p, release
}

// issuerOnInternalPort is KeyringService of the core over the internal port,
// with a context that names the issuer as the caller.
func (p *process) issuerOnInternalPort(ctx context.Context) (context.Context, keyringv1connect.KeyringServiceClient) {
	internalPort := fmt.Sprintf("http://127.0.0.1:%d", p.ports.internal)
	client := connect.NewClient(connecthttp.NewTransport(httpClient(), internalPort))
	ctxAsIssuer, call := connect.NewClientContext(ctx)
	call.RequestHeader().Set("Konfidence-Component", "issuer")
	return ctxAsIssuer, keyringv1connect.NewKeyringServiceClient(client)
}
