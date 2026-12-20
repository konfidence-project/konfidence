package core_test

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The organisation and the people of this test.
const (
	restOrgSlug   = "northwind-logistics"
	restAdmin     = "priya.raman@northwind.example"
	restDeveloper = "jonas.weber@northwind.example"
)

var _ = Describe("the applications of a project over REST", func() {
	var (
		p                         *process
		admin, developer          *member
		organisation, projectPath string
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, restOrgSlug, restAdmin)
		project := admin.b.createProject(admin.organisationID, "Checkout")
		developer = p.memberWith(admin, restDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, project.GetId())
		organisation = "/api/v1alpha1/organisations/" + admin.organisationID
		projectPath = organisation + "/projects/" + project.GetId()
	})

	It("lets a Developer set up one application that rolls out to two landscape groups, also when they retry, and removes their draft", func() {
		staging := restLandscapeGroup(admin, organisation, "staging")
		production := restLandscapeGroup(admin, organisation, "production")

		By("saving a draft, a credential, and a repository as the Developer")
		restCall(developer, http.MethodPut, projectPath+"/applicationDraft", restBody{
			"draft": restBody{"step": 5, "body": restBody{"name": "checkout-api"}},
		})
		Expect(restApplications(developer, projectPath).Draft).NotTo(BeNil(), "the project shows the draft before the create")
		credentialID := restCreatedID(restCall(developer, http.MethodPost, projectPath+"/credentials", restBody{
			"credential": restBody{"name": "checkout-reader", "kind": "CREDENTIAL_KIND_PERSONAL_ACCESS_TOKEN"},
			"secret":     "token-of-the-checkout-reader",
			"requestId":  uuid.NewString(),
		}), "credential")
		repositoryID := restCreatedID(restCall(developer, http.MethodPost, projectPath+"/repositories", restBody{
			"repository": restBody{"url": "https://github.com/northwind/checkout-api", "credentialId": credentialID},
		}), "repository")

		By("creating the application and retrying with the same request ID")
		create := restBody{
			"application": restBody{
				"name":        "checkout-api",
				"description": "Checkout of the web shop",
				"sources": []restBody{{
					"role": "SOURCE_ROLE_CHART", "kind": "SOURCE_KIND_GIT", "repositoryId": repositoryID,
					"branch": "main", "paths": []string{"deploy/chart"},
				}, {
					"role": "SOURCE_ROLE_VALUES", "kind": "SOURCE_KIND_GIT", "repositoryId": repositoryID,
					"branch": "main", "paths": []string{"deploy/values.yaml"},
				}},
				"graph": restBody{
					"rings": []restBody{
						{"name": "staging", "landscapeGroupIds": []string{staging}},
						{"name": "production", "landscapeGroupIds": []string{production}},
					},
					"edges": []restBody{{"fromRing": "staging", "toRing": "production"}},
				},
			},
			"requestId": uuid.NewString(),
		}
		first := restCall(developer, http.MethodPost, projectPath+"/applications", create)
		retried := restCall(developer, http.MethodPost, projectPath+"/applications", create)
		Expect(retried).To(MatchJSON(first), "the retry answers with the first application")

		By("reading the project and the application")
		applicationID := restCreatedID(first, "application")
		listed := restApplications(developer, projectPath)
		Expect(listed.Applications).To(HaveLen(1))
		Expect(listed.Applications[0].ID).To(Equal(applicationID))
		Expect(listed.TotalSize).To(Equal(1))
		Expect(listed.Draft).To(BeNil(), "the create removes the draft")

		stored := restApplicationOf(developer, projectPath, applicationID)
		Expect(stored.Name).To(Equal("checkout-api"))
		Expect(stored.Sources).To(Equal([]restSource{
			{Role: "SOURCE_ROLE_CHART", RepositoryID: repositoryID, Branch: "main", Paths: []string{"deploy/chart"}},
			{Role: "SOURCE_ROLE_VALUES", RepositoryID: repositoryID, Branch: "main", Paths: []string{"deploy/values.yaml"}},
		}))
		Expect(stored.Graph.Rings).To(ConsistOf(
			restRing{Name: "staging", LandscapeGroupIDs: []string{staging}},
			restRing{Name: "production", LandscapeGroupIDs: []string{production}},
		))
		Expect(stored.Graph.Edges).To(Equal([]restEdge{{FromRing: "staging", ToRing: "production"}}))
	})
})

// restBody is a JSON object of a REST request.
type restBody map[string]any

type restApplication struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Sources []restSource `json:"sources"`
	Graph   struct {
		Rings []restRing `json:"rings"`
		Edges []restEdge `json:"edges"`
	} `json:"graph"`
}

type restSource struct {
	Role         string   `json:"role"`
	RepositoryID string   `json:"repositoryId"`
	Branch       string   `json:"branch"`
	Paths        []string `json:"paths"`
}

type restRing struct {
	Name              string   `json:"name"`
	LandscapeGroupIDs []string `json:"landscapeGroupIds"`
}

type restEdge struct {
	FromRing string `json:"fromRing"`
	ToRing   string `json:"toRing"`
}

type restApplicationList struct {
	Applications []restApplication `json:"applications"`
	TotalSize    int               `json:"totalSize"`
	Draft        *struct {
		Step int `json:"step"`
	} `json:"draft"`
}

// restCall sends a JSON request with the session of m, as a script with curl
// does, and returns the body of the successful answer.
func restCall(m *member, method, path string, body restBody) string {
	GinkgoHelper()
	header := http.Header{"Cookie": {m.b.cookie().String()}}
	var payload bytes.Buffer
	if body != nil {
		Expect(json.NewEncoder(&payload).Encode(body)).To(Succeed())
		header.Set("Content-Type", "application/json")
	}
	res := m.b.p.do(method, path, &payload, header)
	Expect(res.status).To(Equal(http.StatusOK), "%s %s: %s", method, path, res.body)
	return res.body
}

// restCreatedID returns the ID of the resource that a create answered with.
func restCreatedID(answer, resource string) string {
	GinkgoHelper()
	var created map[string]struct {
		ID string `json:"id"`
	}
	Expect(json.Unmarshal([]byte(answer), &created)).To(Succeed(), answer)
	Expect(created[resource].ID).NotTo(BeEmpty(), answer)
	return created[resource].ID
}

// restLandscapeGroup creates a landscape of the stage and the group that
// selects it, and returns the ID of the group.
func restLandscapeGroup(admin *member, organisation, stage string) string {
	GinkgoHelper()
	labels := restBody{"stage": stage}
	restCall(admin, http.MethodPost, organisation+"/landscapes", restBody{
		"landscape": restBody{"name": "eu-" + stage, "connectionMode": "CONNECTION_MODE_ONLINE", "labels": labels},
		"requestId": uuid.NewString(),
	})
	return restCreatedID(restCall(admin, http.MethodPost, organisation+"/landscapeGroups", restBody{
		"landscapeGroup": restBody{"name": stage, "selector": labels},
		"requestId":      uuid.NewString(),
	}), "landscapeGroup")
}

func restApplications(m *member, projectPath string) restApplicationList {
	GinkgoHelper()
	var listed restApplicationList
	Expect(json.Unmarshal([]byte(restCall(m, http.MethodGet, projectPath+"/applications", nil)), &listed)).To(Succeed())
	return listed
}

func restApplicationOf(m *member, projectPath, applicationID string) restApplication {
	GinkgoHelper()
	var got struct {
		Application restApplication `json:"application"`
	}
	answer := restCall(m, http.MethodGet, projectPath+"/applications/"+applicationID, nil)
	Expect(json.Unmarshal([]byte(answer), &got)).To(Succeed(), answer)
	return got.Application
}
