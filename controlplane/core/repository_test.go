package core_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/api/konfidence/repository/v1alpha1/repositoryv1alpha1connect"
	"konfidence.cloud/controlplane/core"
)

// The organisation of these tests, the people in it, and what they create.
const (
	repositoryOrgSlug        = "northwind-logistics"
	repositoryAdmin          = "priya.raman@northwind.example"
	repositoryDeveloper      = "jonas.weber@northwind.example"
	repositoryViewer         = "mara.lindqvist@northwind.example"
	repositoryCredentialName = "checkout-charts-reader"
	repositoryCanonicalURL   = "github.com/northwind/checkout-charts"
)

// The outcomes of a call that a client tells apart (repository spec §7).
const (
	repositoryInvalidRequest   = "invalid_argument INVALID_REQUEST"
	repositoryPermissionDenied = "permission_denied PERMISSION_DENIED"
)

var _ = Describe("the Git repositories of a project and the credentials that read them", func() {
	var (
		p                *process
		admin, developer *member
		projectID        string
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, repositoryOrgSlug, repositoryAdmin)
		projectID = admin.b.createProject(admin.organisationID, "Checkout").GetId()
		developer = p.memberWith(admin, repositoryDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, projectID)
	})

	It("gives two applications one shared repository, whether a Developer enters its HTTPS or its SSH address", func() {
		overHTTPS := repositoryAdd(developer, projectID, "https://github.com/northwind/checkout-charts")
		overSSH := repositoryAdd(developer, projectID, "git@github.com:northwind/checkout-charts.git")

		Expect(overSSH).To(Equal(overHTTPS), "the second create answers with the first repository")
		Expect(overHTTPS.URL).To(Equal(repositoryCanonicalURL))
		Expect(repositoryList(developer, projectID)).To(Equal([]repositoryAnswer{overHTTPS}))
	})

	It("refuses a repository on another host than GitHub, and adds none", func() {
		for _, address := range []string{"https://gitlab.com/a/b", "git@gitlab.com:a/b.git"} {
			res := repositoryCreate(developer, projectID, address)

			Expect(repositoryOutcome(res)).To(Equal(repositoryInvalidRequest), address)
		}
		Expect(repositoryList(developer, projectID)).To(BeEmpty())
	})

	It("never shows the secret of a credential again, neither readable nor encrypted", func() {
		token := repositoryToken()
		created := credentialCreate(developer, projectID, credentialWithToken(token), uuid.NewString())
		Expect(created.status).To(Equal(http.StatusOK), created.body)

		listed := repositoryCall(developer, http.MethodGet, projectID, "credentials", nil)

		Expect(listed.status).To(Equal(http.StatusOK), listed.body)
		Expect(listed.body).To(ContainSubstring(repositoryCredentialName), "the list holds the credential")
		hidden := append(repositorySpellings([]byte(token)), repositorySpellings(p.credentialCiphertext())...)
		for _, answer := range []string{created.body, listed.body} {
			for _, spelling := range hidden {
				Expect(answer).NotTo(ContainSubstring(spelling))
			}
		}
	})

	It("keeps no readable access token in the database", func() {
		token := repositoryToken()
		created := credentialCreate(developer, projectID, credentialWithToken(token), uuid.NewString())
		Expect(created.status).To(Equal(http.StatusOK), created.body)

		stored := p.inviteDatabaseText() // in lowercase

		Expect(stored).To(ContainSubstring(repositoryCredentialName), "the database holds the credential")
		for _, spelling := range repositorySpellings([]byte(token)) {
			Expect(stored).NotTo(ContainSubstring(strings.ToLower(spelling)))
		}
	})

	It("stores a secret that the keyring opens for its credential", func() {
		token := repositoryToken()
		created := credentialCreate(developer, projectID, credentialWithToken(token), uuid.NewString())
		Expect(created.status).To(Equal(http.StatusOK), created.body)

		opened, err := p.keyring.openGitSecret(restCreatedID(created.body, "credential"), p.credentialCiphertext())

		Expect(err).NotTo(HaveOccurred())
		Expect(string(opened)).To(Equal(token))
	})

	It("keeps the credential of a repository", func() {
		created := credentialCreate(developer, projectID, credentialWithToken(repositoryToken()), uuid.NewString())
		Expect(created.status).To(Equal(http.StatusOK), created.body)
		credentialID := restCreatedID(created.body, "credential")

		added := repositoryCall(developer, http.MethodPost, projectID, "repositories", map[string]any{
			"repository": map[string]any{"url": "https://github.com/northwind/checkout-charts", "credentialId": credentialID},
		})
		Expect(added.status).To(Equal(http.StatusOK), added.body)

		listed := repositoryList(developer, projectID)
		Expect(listed).To(HaveLen(1))
		Expect(listed[0].CredentialID).To(Equal(credentialID))
	})

	It("keeps the App ID and the installation ID of a GitHub App credential", func() {
		created := credentialCreate(developer, projectID, newCredential{secret: repositoryGitHubAppKey(), metadata: map[string]any{
			"name": "storefront-github-app", "kind": "CREDENTIAL_KIND_GITHUB_APP",
			"githubAppId": "482913", "githubInstallationId": "57120386",
		}}, uuid.NewString())
		Expect(created.status).To(Equal(http.StatusOK), created.body)

		res := repositoryCall(developer, http.MethodGet, projectID, "credentials", nil)
		Expect(res.status).To(Equal(http.StatusOK), res.body)
		var listed struct {
			Credentials []struct {
				AppID          string `json:"githubAppId"`
				InstallationID string `json:"githubInstallationId"`
			} `json:"credentials"`
		}
		Expect(json.Unmarshal([]byte(res.body), &listed)).To(Succeed(), res.body)
		Expect(listed.Credentials).To(HaveLen(1))
		Expect(listed.Credentials[0].AppID).To(Equal("482913"))
		Expect(listed.Credentials[0].InstallationID).To(Equal("57120386"))
	})

	It("hides a credential of another project from a Developer who adds or changes a repository with it", func() {
		billing := admin.b.createProject(admin.organisationID, "Billing").GetId()
		created := credentialCreate(admin, billing, credentialWithToken(repositoryToken()), uuid.NewString())
		Expect(created.status).To(Equal(http.StatusOK), created.body)
		foreign := restCreatedID(created.body, "credential")
		existing := repositoryAdd(developer, projectID, "https://github.com/northwind/checkout-charts")

		added := repositoryCall(developer, http.MethodPost, projectID, "repositories", map[string]any{
			"repository": map[string]any{"url": "https://github.com/northwind/invoices", "credentialId": foreign},
		})
		Expect(repositoryOutcome(added)).To(Equal(applicationNotFound), "a new repository")
		_, err := repositoryv1alpha1connect.NewRepositoryServiceClient(developer.b.client).UpdateRepository(context.Background(),
			&repositoryv1alpha1.UpdateRepositoryRequest{
				OrganisationId: developer.organisationID,
				ProjectId:      projectID,
				Repository:     &repositoryv1alpha1.Repository{Id: existing.ID, CredentialId: foreign, Etag: existing.ETag},
				UpdateMask:     &fieldmaskpb.FieldMask{Paths: []string{"credential_id"}},
			})
		Expect(outcome(err)).To(Equal(applicationNotFound), "an existing repository")

		Expect(repositoryList(developer, projectID)).To(Equal([]repositoryAnswer{existing}))
	})

	It("makes one credential of a retried create, and sends its secret to the keyring only once", func() {
		token, requestID := repositoryToken(), uuid.NewString()

		first := credentialCreate(developer, projectID, credentialWithToken(token), requestID)
		Expect(first.status).To(Equal(http.StatusOK), first.body)
		retried := credentialCreate(developer, projectID, credentialWithToken(token), requestID)
		Expect(retried.status).To(Equal(http.StatusOK), retried.body)

		Expect(retried.body).To(MatchJSON(first.body), "the retry answers with the first credential")
		Expect(credentialNames(developer, projectID)).To(Equal([]string{repositoryCredentialName}))
		Expect(p.keyring.sentGitSecrets()).To(Equal([]string{token}))
	})

	It("refuses a Viewer a new credential, and keeps nothing of it", func() {
		viewer := p.memberWith(admin, repositoryViewer, accessv1alpha1.Role_ROLE_VIEWER, projectID)

		res := credentialCreate(viewer, projectID, credentialWithToken(repositoryToken()), uuid.NewString())

		Expect(repositoryOutcome(res)).To(Equal(repositoryPermissionDenied))
		Expect(credentialNames(viewer, projectID)).To(BeEmpty())
		Expect(p.keyring.sentGitSecrets()).To(BeEmpty(), "the secret never reaches the keyring")
	})

	It("names no secret, no credential, and no repository in the log", func() {
		token, appKey, sshKey := repositoryToken(), repositoryGitHubAppKey(), repositorySSHKey()
		credentials := []newCredential{
			credentialWithToken(token),
			{secret: appKey, metadata: map[string]any{
				"name": "storefront-github-app", "kind": "CREDENTIAL_KIND_GITHUB_APP",
				"githubAppId": "482913", "githubInstallationId": "57120386",
			}},
			{secret: sshKey, metadata: map[string]any{
				"name": "warehouse-deploy-key", "kind": "CREDENTIAL_KIND_SSH_KEY",
			}},
		}
		for _, credential := range credentials {
			res := credentialCreate(developer, projectID, credential, uuid.NewString())
			Expect(res.status).To(Equal(http.StatusOK), "%s: %s", credential.metadata["name"], res.body)
		}
		repositoryAdd(developer, projectID, "https://github.com/northwind/checkout-charts")

		logs := strings.ToLower(p.logs.String())
		Expect(logs).To(ContainSubstring("project created"), "the test reads the log of the core")
		unwanted := []string{
			token, repositoryCredentialName, "storefront-github-app", "warehouse-deploy-key",
			"northwind/checkout-charts",
		}
		// A log line escapes the line breaks of a key, so each line counts alone.
		unwanted = append(unwanted, repositoryKeyLines(appKey)...)
		unwanted = append(unwanted, repositoryKeyLines(sshKey)...)
		for _, text := range unwanted {
			Expect(logs).NotTo(ContainSubstring(strings.ToLower(text)))
		}
	})
})

// repositoryAnswer is a repository as a REST client reads it.
type repositoryAnswer struct {
	ID           string `json:"id"`
	ProjectID    string `json:"projectId"`
	URL          string `json:"url"`
	CredentialID string `json:"credentialId"`
	ETag         string `json:"etag"`
}

// newCredential is what a person enters for a credential: its metadata, and
// the secret that only the keyring reads.
type newCredential struct {
	metadata map[string]any
	secret   string
}

func credentialWithToken(token string) newCredential {
	return newCredential{secret: token, metadata: map[string]any{
		"name": repositoryCredentialName, "kind": "CREDENTIAL_KIND_PERSONAL_ACCESS_TOKEN",
	}}
}

// repositoryCall calls the REST path of the repositories or the credentials of
// a project with the session of m.
func repositoryCall(m *member, method, projectID, collection string, body map[string]any) response {
	GinkgoHelper()
	header := http.Header{"Cookie": {m.b.cookie().String()}}
	payload := ""
	if body != nil {
		encoded, err := json.Marshal(body)
		Expect(err).NotTo(HaveOccurred())
		payload = string(encoded)
		header.Set("Content-Type", "application/json")
	}
	path := "/api/v1alpha1/organisations/" + m.organisationID + "/projects/" + projectID + "/" + collection
	return m.b.p.do(method, path, strings.NewReader(payload), header)
}

func repositoryCreate(m *member, projectID, address string) response {
	GinkgoHelper()
	return repositoryCall(m, http.MethodPost, projectID, "repositories", map[string]any{
		"repository": map[string]any{"url": address},
	})
}

// repositoryAdd creates a repository that the core has to accept.
func repositoryAdd(m *member, projectID, address string) repositoryAnswer {
	GinkgoHelper()
	res := repositoryCreate(m, projectID, address)
	Expect(res.status).To(Equal(http.StatusOK), "%s: %s", address, res.body)
	var created struct {
		Repository repositoryAnswer `json:"repository"`
	}
	Expect(json.Unmarshal([]byte(res.body), &created)).To(Succeed(), res.body)
	Expect(created.Repository.ID).To(HavePrefix("rep_"))
	return created.Repository
}

func repositoryList(m *member, projectID string) []repositoryAnswer {
	GinkgoHelper()
	res := repositoryCall(m, http.MethodGet, projectID, "repositories", nil)
	Expect(res.status).To(Equal(http.StatusOK), res.body)
	var listed struct {
		Repositories []repositoryAnswer `json:"repositories"`
	}
	Expect(json.Unmarshal([]byte(res.body), &listed)).To(Succeed(), res.body)
	return listed.Repositories
}

func credentialCreate(m *member, projectID string, credential newCredential, requestID string) response {
	GinkgoHelper()
	return repositoryCall(m, http.MethodPost, projectID, "credentials", map[string]any{
		"credential": credential.metadata, "secret": credential.secret, "requestId": requestID,
	})
}

func credentialNames(m *member, projectID string) []string {
	GinkgoHelper()
	res := repositoryCall(m, http.MethodGet, projectID, "credentials", nil)
	Expect(res.status).To(Equal(http.StatusOK), res.body)
	var listed struct {
		Credentials []struct {
			Name string `json:"name"`
		} `json:"credentials"`
	}
	Expect(json.Unmarshal([]byte(res.body), &listed)).To(Succeed(), res.body)
	var names []string
	for _, credential := range listed.Credentials {
		names = append(names, credential.Name)
	}
	return names
}

// repositoryOutcome names what a REST client sees of an answer: "success", or
// the code and the reason.
func repositoryOutcome(res response) string {
	GinkgoHelper()
	if res.status == http.StatusOK {
		return "success"
	}
	code, reason := restError(res)
	return code.String() + " " + reason
}

// credentialCiphertext returns the encrypted secret of the only credential.
func (p *process) credentialCiphertext() []byte {
	GinkgoHelper()
	ctx := context.Background()
	var ciphertext []byte
	Expect(p.dbConn(ctx).QueryRow(ctx, `SELECT ciphertext FROM repository.credential`).Scan(&ciphertext)).To(Succeed())
	Expect(ciphertext).NotTo(BeEmpty())
	return ciphertext
}

// repositorySpellings names the forms in which an answer or a column could show
// the bytes: as they are, in hex, and in base64.
func repositorySpellings(secret []byte) []string {
	return []string{
		string(secret),
		hex.EncodeToString(secret),
		base64.RawStdEncoding.EncodeToString(secret),
		base64.RawURLEncoding.EncodeToString(secret),
	}
}

// repositoryToken is a new secret in the form of a Personal Access Token.
func repositoryToken() string {
	raw := make([]byte, 18)
	_, err := rand.Read(raw)
	Expect(err).NotTo(HaveOccurred())
	return "ghp_" + hex.EncodeToString(raw)
}

// repositoryGitHubAppKey is a new private key as GitHub hands it out for an App.
func repositoryGitHubAppKey() string {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	Expect(err).NotTo(HaveOccurred())
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
}

// repositorySSHKey is a new OpenSSH private key without a passphrase.
func repositorySSHKey() string {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	block, err := ssh.MarshalPrivateKey(key, "")
	Expect(err).NotTo(HaveOccurred())
	return string(pem.EncodeToMemory(block))
}

// repositoryKeyLines returns the lines of a PEM key between its header and its
// footer.
func repositoryKeyLines(key string) []string {
	lines := strings.Split(strings.TrimSpace(key), "\n")
	return lines[1 : len(lines)-1]
}
