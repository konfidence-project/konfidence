package core_test

import (
	"fmt"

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
)

var _ = Describe("Getting a signature from the keyring", func() {
	var p *process

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
	})

	It("gives the issuer a signature for an organisation of the installation", func(ctx SpecContext) {
		superadmin := p.newBrowser()
		superadmin.setUp()
		created, err := superadmin.organisations().CreateOrganisation(ctx, &organisationv1alpha1.CreateOrganisationRequest{
			Name:               "Northwind Telecom",
			Slug:               "northwind-telecom",
			AdministratorEmail: "grace.hopper@example.com",
		})
		Expect(err).NotTo(HaveOccurred())
		organisationID := created.GetOrganisation().GetId()

		signed, err := keyringv1connect.NewKeyringServiceClient(p.asIssuer()).Sign(ctx, keyringTokenRequest(organisationID))

		Expect(err).NotTo(HaveOccurred())
		Expect(signed.GetSignature()).NotTo(BeEmpty())
		Expect(signed.GetKeyId()).NotTo(BeEmpty())
		Expect(p.signedFor()).To(ContainElement(organisationID))
	})

	It("refuses the issuer a signature for an unknown organisation, so no key of it exists", func(ctx SpecContext) {
		unknown := publicid.Format(publicid.Organisation, uuid.Must(uuid.NewV7()))

		signed, err := keyringv1connect.NewKeyringServiceClient(p.asIssuer()).Sign(ctx, keyringTokenRequest(unknown))

		Expect(outcome(err)).To(Equal("not_found NOT_FOUND"))
		Expect(signed.GetSignature()).To(BeEmpty())
		Expect(p.signedFor()).To(BeEmpty())
	})

	It("refuses a builder a signature", func(ctx SpecContext) {
		internalPort := fmt.Sprintf("http://127.0.0.1:%d", p.ports.internal)
		client := connect.NewClient(connecthttp.NewTransport(httpClient(), internalPort))
		ctxAsBuilder, call := connect.NewClientContext(ctx)
		call.RequestHeader().Set("Konfidence-Component", "builder")

		// The installation always exists, so only the caller is wrong.
		signed, err := keyringv1connect.NewKeyringServiceClient(client).Sign(ctxAsBuilder, keyringTokenRequest(""))

		Expect(outcome(err)).To(Equal("permission_denied PERMISSION_DENIED"))
		Expect(signed.GetSignature()).To(BeEmpty())
		Expect(p.signedFor()).To(BeEmpty())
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
