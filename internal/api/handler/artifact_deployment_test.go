package handler

import (
	"context"
	"errors"
	"net/http"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/internal/api/apierror"
	"github.com/konfidence-project/konfidence/internal/api/openapi"
	"github.com/konfidence-project/konfidence/internal/api/session"
	"github.com/konfidence-project/konfidence/internal/artifactdeployment"
	"github.com/konfidence-project/konfidence/internal/auth"
	landscapedomain "github.com/konfidence-project/konfidence/internal/landscape"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type adRepository struct {
	items []artifactdeployment.ResolvedArtifactDeployment
	err   error
	scope []landscapedomain.ScopedLandscape
}

type adLandscapeRepository struct {
	landscapes []konfidence.Landscape
	landscape  *konfidence.Landscape
	err        error
	scope      []landscapedomain.ScopedLandscape
}

type adProjectRepository struct {
	project *konfidence.Project
	err     error
}

func (r *adProjectRepository) Get(_ context.Context, _ string) (
	*konfidence.Project, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.project, nil
}

func (r *adProjectRepository) List(_ context.Context,
	_ auth.ProjectRoles) ([]konfidence.Project, error) {
	return nil, nil
}

func (r *adRepository) ListForScope(
	_ context.Context,
	scope []landscapedomain.ScopedLandscape,
	_ ...artifactdeployment.ListOption,
) ([]artifactdeployment.ResolvedArtifactDeployment, error) {
	r.scope = scope
	return r.items, r.err
}

func (r *adLandscapeRepository) Get(_ context.Context, _, _ string) (
	*konfidence.Landscape, error) {
	return r.landscape, r.err
}

func (r *adRepository) GetForScope(_ context.Context, _ landscapedomain.ScopedLandscape, _ string) (*artifactdeployment.ResolvedArtifactDeployment, error) {
	if r.err != nil {
		return nil, r.err
	}
	if len(r.items) == 0 {
		return nil, artifactdeployment.ErrArtifactDeploymentNotFound
	}
	return &r.items[0], nil
}

func (r *adLandscapeRepository) ListForProject(_ context.Context, _ string) ([]konfidence.Landscape, error) {
	return r.landscapes, r.err
}

func (r *adLandscapeRepository) ResolveScope(_ context.Context, _ string,
	_ ...landscapedomain.ScopeOption) ([]landscapedomain.ScopedLandscape, error) {
	return r.scope, r.err
}

func adContext(projectID string) context.Context {
	return session.NewContext(context.Background(), &session.Session{
		Context: session.Context{
			ProjectRoles: auth.ProjectRoles{projectID: {"viewer"}},
		}})
}

func assertADAPIError(response any, err error, status int) {
	GinkgoHelper()
	Expect(response).To(BeNil())
	apiErr := apierror.As(err)
	Expect(apiErr).To(HaveOccurred())
	Expect(apiErr.Status).To(Equal(status))
}

var _ = Describe("ArtifactDeployment lifecycle status", func() {
	ready := metav1.Condition{Type: konfidence.ArtifactDeploymentReadyCondition, Status: metav1.ConditionTrue}
	notReady := metav1.Condition{Type: konfidence.ArtifactDeploymentReadyCondition, Status: metav1.ConditionFalse}
	readyUnknown := metav1.Condition{Type: konfidence.ArtifactDeploymentReadyCondition, Status: metav1.ConditionUnknown}
	reconciling := metav1.Condition{Type: konfidence.ArtifactDeploymentReconcilingCondition, Status: metav1.ConditionTrue}
	notReconciling := metav1.Condition{Type: konfidence.ArtifactDeploymentReconcilingCondition, Status: metav1.ConditionFalse}
	stalled := metav1.Condition{Type: konfidence.StalledCondition, Status: metav1.ConditionTrue}
	extra := metav1.Condition{Type: "AppHealthy", Status: metav1.ConditionTrue}

	DescribeTable("derives status from lifecycle conditions",
		func(want openapi.ArtifactDeploymentStatus, conditions ...metav1.Condition) {
			Expect(calculateArtifactDeploymentStatus(conditions)).To(Equal(want))
		},
		Entry("before the first update", openapi.ArtifactDeploymentStatusPending),
		Entry("without an active condition", openapi.ArtifactDeploymentStatusPending, notReady),
		Entry("when Ready is unknown", openapi.ArtifactDeploymentStatusPending, readyUnknown),
		Entry("when Reconciling is explicitly false", openapi.ArtifactDeploymentStatusPending, notReconciling),
		Entry("with only a deployer-specific condition", openapi.ArtifactDeploymentStatusPending, extra),
		Entry("while reconciling", openapi.ArtifactDeploymentStatusReconciling, notReady, reconciling),
		Entry("when stalled despite a healthy app", openapi.ArtifactDeploymentStatusStalled, extra, notReady, stalled),
		Entry("when ready", openapi.ArtifactDeploymentStatusReady, ready),
		Entry("prefers stalled over ready", openapi.ArtifactDeploymentStatusStalled, ready, stalled),
		Entry("prefers stalled over reconciling", openapi.ArtifactDeploymentStatusStalled, reconciling, stalled),
		Entry("prefers reconciling over ready", openapi.ArtifactDeploymentStatusReconciling, ready, reconciling),
	)
})

var _ = Describe("ListArtifactDeploymentsV1", func() {
	It("returns deployments for a filtered landscape", func() {
		const landscapeName = "dev"
		landscapeID := landscapeName
		selectedLandscape := &konfidence.Landscape{
			ObjectMeta: metav1.ObjectMeta{Name: landscapeName},
			Status:     konfidence.LandscapeStatus{Namespace: "landscape-dev"},
		}
		repository := &adRepository{items: []artifactdeployment.
			ResolvedArtifactDeployment{{
			ArtifactDeployment: konfidence.ArtifactDeployment{
				ObjectMeta: metav1.ObjectMeta{Name: "myapp-artifact"},
				Spec: konfidence.ArtifactDeploymentSpec{
					Component: konfidence.OCMComponent{
						Name:    "acme.example/myapp",
						Version: "1.0.0",
					},
				},
			},
			LandscapeId:         landscapeName,
			StageIds:            []string{"prod"},
			VectorDeploymentIds: []string{"vd-a"},
		}}}
		landscapeRepository := &adLandscapeRepository{scope: []landscapedomain.ScopedLandscape{{
			Landscape: *selectedLandscape,
			Namespace: selectedLandscape.Status.Namespace,
		}}}
		h := &projectHandler{
			projectRepo: &adProjectRepository{project: &konfidence.Project{
				ObjectMeta: metav1.ObjectMeta{Name: "project-a"},
				Status:     konfidence.ProjectStatus{Namespace: "kden-p-project-a"},
			}},
			landscapeRepo:          landscapeRepository,
			artifactDeploymentRepo: repository,
		}

		response, err := h.ListArtifactDeploymentsV1(adContext("project-a"),
			openapi.ListArtifactDeploymentsV1RequestObject{
				ProjectId: "project-a",
				Params: openapi.ListArtifactDeploymentsV1Params{
					LandscapeId: &landscapeID,
				},
			})
		Expect(err).NotTo(HaveOccurred())
		data := response.(openapi.ListArtifactDeploymentsV1200JSONResponse).Data
		Expect(data).To(HaveLen(1))
		got := data[0]
		Expect(got.Id).To(Equal("myapp-artifact"))
		Expect(got.Status).To(Equal(openapi.ArtifactDeploymentStatusPending))
		Expect(got.LandscapeId).To(Equal(landscapeName))
		Expect(got.StageIds).To(Equal([]string{"prod"}))
		Expect(got.VectorDeploymentIds).To(Equal([]string{"vd-a"}))
		Expect(got.Artifact.ComponentName).To(Equal("acme.example/myapp"))
		Expect(got.Artifact.ComponentVersion).To(Equal("1.0.0"))
		Expect(repository.scope).To(Equal(landscapeRepository.scope))
	})

	It("returns deployments without a landscape filter", func() {
		landscapes := []konfidence.Landscape{
			{
				ObjectMeta: metav1.ObjectMeta{Name: "dev"},
				Status:     konfidence.LandscapeStatus{Namespace: "landscape-dev"},
			},
			{
				ObjectMeta: metav1.ObjectMeta{Name: "prod"},
				Status:     konfidence.LandscapeStatus{Namespace: "landscape-prod"},
			},
		}
		landscapeRepository := &adLandscapeRepository{scope: []landscapedomain.ScopedLandscape{
			{Landscape: landscapes[0], Namespace: landscapes[0].Status.Namespace},
			{Landscape: landscapes[1], Namespace: landscapes[1].Status.Namespace},
		}}
		repository := &adRepository{}
		h := &projectHandler{
			projectRepo: &adProjectRepository{project: &konfidence.Project{
				ObjectMeta: metav1.ObjectMeta{Name: "project-a"},
				Status:     konfidence.ProjectStatus{Namespace: "kden-p-project-a"},
			}},
			landscapeRepo:          landscapeRepository,
			artifactDeploymentRepo: repository,
		}

		response, err := h.ListArtifactDeploymentsV1(adContext("project-a"),
			openapi.ListArtifactDeploymentsV1RequestObject{ProjectId: "project-a"})

		Expect(err).NotTo(HaveOccurred())
		_, ok := response.(openapi.ListArtifactDeploymentsV1200JSONResponse)
		Expect(ok).To(BeTrue())
	})

	Context("when an error occurs", func() {
		It("returns unauthorized without an identity", func() {
			h := &projectHandler{}
			response, err := h.ListArtifactDeploymentsV1(context.Background(),
				openapi.ListArtifactDeploymentsV1RequestObject{})
			assertADAPIError(response, err, http.StatusUnauthorized)
		})

		It("returns forbidden without access to the project", func() {
			h := &projectHandler{}
			response, err := h.ListArtifactDeploymentsV1(adContext("other-project"),
				openapi.ListArtifactDeploymentsV1RequestObject{
					ProjectId: "project-a",
				})
			assertADAPIError(response, err, http.StatusForbidden)
		})

		It("returns an internal server error on repository failure", func() {
			h := &projectHandler{
				projectRepo: &adProjectRepository{project: &konfidence.Project{
					ObjectMeta: metav1.ObjectMeta{Name: "project-a"},
					Status:     konfidence.ProjectStatus{Namespace: "kden-p-project-a"},
				}},
				landscapeRepo: &adLandscapeRepository{},
				artifactDeploymentRepo: &adRepository{
					err: errors.New("cache failure"),
				},
			}
			response, err := h.ListArtifactDeploymentsV1(adContext("project-a"),
				openapi.ListArtifactDeploymentsV1RequestObject{
					ProjectId: "project-a",
				})
			assertADAPIError(response, err, http.StatusInternalServerError)
		})
	})
})

var _ = Describe("GetArtifactDeploymentV1", func() {
	It("returns the deployment by landscape and ID", func() {
		project := landscapeProjectFixture("my-project", "kden-p-my-project")
		dev := scopedLandscapeFixture("dev", "kden-p-my-project", "kden-l-dev")
		ad := &konfidence.ArtifactDeployment{
			ObjectMeta: metav1.ObjectMeta{Name: "my-app", Namespace: "kden-l-dev"},
			Status: konfidence.ArtifactDeploymentStatus{Conditions: []metav1.Condition{
				{Type: konfidence.StalledCondition, Status: metav1.ConditionTrue},
			}},
			Spec: konfidence.ArtifactDeploymentSpec{
				Component: konfidence.OCMComponent{Name: "acme/myapp", Version: "2.0.0"},
			},
		}
		h := newProjectHandlerForTest(project, dev, ad)

		ctx := ctxWithProjectRoles(auth.ProjectRoles{"my-project": {"viewer"}})
		resp, err := h.GetArtifactDeploymentV1(ctx, openapi.GetArtifactDeploymentV1RequestObject{
			ProjectId:            "my-project",
			LandscapeId:          "dev",
			ArtifactDeploymentId: "my-app",
		})
		Expect(err).NotTo(HaveOccurred())

		item := resp.(openapi.GetArtifactDeploymentV1200JSONResponse)
		Expect(item.Id).To(Equal("my-app"))
		Expect(item.Status).To(Equal(openapi.ArtifactDeploymentStatusStalled))
		Expect(item.Artifact.ComponentName).To(Equal("acme/myapp"))
		Expect(item.Artifact.ComponentVersion).To(Equal("2.0.0"))
	})

	It("returns 404 when the deployment does not exist", func() {
		project := landscapeProjectFixture("my-project", "kden-p-my-project")
		dev := scopedLandscapeFixture("dev", "kden-p-my-project", "kden-l-dev")
		h := newProjectHandlerForTest(project, dev)

		ctx := ctxWithProjectRoles(auth.ProjectRoles{"my-project": {"viewer"}})
		resp, err := h.GetArtifactDeploymentV1(ctx, openapi.GetArtifactDeploymentV1RequestObject{
			ProjectId: "my-project", LandscapeId: "dev", ArtifactDeploymentId: "missing",
		})
		expectAPIError(resp, err, http.StatusNotFound)
	})

	It("returns 404 when the landscape does not exist", func() {
		project := landscapeProjectFixture("my-project", "kden-p-my-project")
		h := newProjectHandlerForTest(project)

		ctx := ctxWithProjectRoles(auth.ProjectRoles{"my-project": {"viewer"}})
		resp, err := h.GetArtifactDeploymentV1(ctx, openapi.GetArtifactDeploymentV1RequestObject{
			ProjectId: "my-project", LandscapeId: "nonexistent", ArtifactDeploymentId: "my-app",
		})
		expectAPIError(resp, err, http.StatusNotFound)
	})

	It("returns 401 when no session is present", func() {
		project := landscapeProjectFixture("my-project", "kden-p-my-project")
		h := newProjectHandlerForTest(project)

		resp, err := h.GetArtifactDeploymentV1(context.Background(),
			openapi.GetArtifactDeploymentV1RequestObject{})
		expectAPIError(resp, err, http.StatusUnauthorized)
	})

	It("returns 403 when caller has no role for the project", func() {
		project := landscapeProjectFixture("my-project", "kden-p-my-project")
		h := newProjectHandlerForTest(project)

		ctx := ctxWithProjectRoles(auth.ProjectRoles{"other-project": {"viewer"}})
		resp, err := h.GetArtifactDeploymentV1(ctx, openapi.GetArtifactDeploymentV1RequestObject{
			ProjectId: "my-project", LandscapeId: "dev", ArtifactDeploymentId: "x",
		})
		expectAPIError(resp, err, http.StatusForbidden)
	})
})
