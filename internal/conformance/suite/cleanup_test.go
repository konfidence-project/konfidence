package suite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/ginkgo/v2/types"
	"github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const cleanupRestoreError = "restore-error"

func runCleanupFixture(t *testing.T) {
	g := gomega.NewWithT(t)
	fixture := os.Getenv("KDEN_CONFORMANCE_CLEANUP_FIXTURE")
	inputs := targetFixtureInputs("secret")
	state := &fixtureState{}
	base := registryFixtureClient(g, "", inputs, func() {}, state)
	environment := &Environment{Context: context.Background(), Inputs: inputs}
	environment.artifactSpecLoader = func(context.Context, *Environment) (konfidence.ArtifactDeploymentSpec, error) {
		return fixtureArtifactSpec(inputs.DeploymentTarget.Spec.ArtifactType)
	}
	targetCreates, cleanupPolls := 0, 0
	artifactDeleted := false
	environment.Client = interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if _, ok := obj.(*konfidence.DeploymentTarget); ok {
				targetCreates++
				if fixture == cleanupRestoreError && targetCreates > 1 {
					return errors.New("sensitive-restore-response")
				}
			}
			if err := c.Create(ctx, obj, opts...); err != nil {
				return err
			}
			if target, ok := obj.(*konfidence.DeploymentTarget); ok {
				return reconcileTargetFixture(ctx, c, target.DeepCopy(), inputs, "")
			}
			if artifact, ok := obj.(*konfidence.ArtifactDeployment); ok {
				copy := artifact.DeepCopy()
				copy.Finalizers = []string{"example.com/runtime-cleanup"}
				if err := c.Update(ctx, copy); err != nil {
					return err
				}
				if fixture == "partial-create-error" {
					return errors.New("sensitive-create-response")
				}
			}
			return nil
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			g.Expect(ctx.Err()).NotTo(gomega.HaveOccurred(), "cleanup must have an independent, live context")
			switch obj.(type) {
			case *konfidence.ArtifactDeployment:
				g.Expect(c.Get(ctx, client.ObjectKey{Name: "target-credentials", Namespace: obj.GetNamespace()}, &corev1.Secret{})).
					To(gomega.Succeed(), "credentials must remain available during artifact cleanup")
				artifactDeleted = true
				if fixture == "delete-error" {
					return errors.New("sensitive-delete-response")
				}
			case *corev1.Namespace:
				pending := &konfidence.ArtifactDeploymentList{}
				g.Expect(c.List(ctx, pending, client.InNamespace(obj.GetName()))).To(gomega.Succeed())
				g.Expect(pending.Items).To(gomega.BeEmpty(), "namespace deletion must wait for artifact finalization")
				g.Expect(artifactDeleted).To(gomega.BeTrue())
			}
			return c.Delete(ctx, obj, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if err := c.List(ctx, list, opts...); err != nil {
				return err
			}
			artifacts, ok := list.(*konfidence.ArtifactDeploymentList)
			if !ok || !artifactDeleted || len(artifacts.Items) == 0 || fixture == "cleanup-blocked" {
				return nil
			}
			cleanupPolls++
			// Simulate cleanup completing only after multiple polls, and only
			// once the original target configuration is available again.
			target := &konfidence.DeploymentTarget{}
			key := client.ObjectKey{Name: inputs.DeploymentTarget.Name, Namespace: artifacts.Items[0].Namespace}
			if cleanupPolls < 3 || c.Get(ctx, key, target) != nil ||
				target.Spec.Parameters.Name != inputs.DeploymentTarget.Spec.Parameters.Name {
				return nil
			}
			for i := range artifacts.Items {
				artifact := &artifacts.Items[i]
				artifact.Finalizers = nil
				if err := c.Update(ctx, artifact); err != nil {
					return err
				}
			}
			return c.List(ctx, list, opts...)
		},
	})
	options := DefaultOptions()
	options.ReportDir = os.Getenv("KDEN_CONFORMANCE_FIXTURE_REPORT_DIR")
	options.Timeout = time.Second
	options.CleanupTimeout = 800 * time.Millisecond
	if fixture == fixtureTimeout {
		options.Timeout = 100 * time.Millisecond
	}
	_, runErr := runFramework(environment, options, func(env *Environment) {
		registerLifecycle(env)
		ginkgo.It("finalizes artifacts before removing access configuration", func(ctx ginkgo.SpecContext) {
			artifact := createPresetArtifactDeployment(ctx, env)
			switch fixture {
			case "missing-target", cleanupRestoreError:
				removeDefaultTarget(ctx, env)
			case "invalid-target":
				target := readDeploymentTarget(ctx, gomega.Default, env.Client, env.DeploymentTarget)
				target.Spec.Parameters.Name = "missing-credentials"
				gomega.Expect(env.Client.Update(ctx, target)).To(gomega.Succeed())
			case "case-failure":
				ginkgo.Fail("fixture assertion failed")
			case fixtureTimeout:
				<-ctx.Done()
			}
			gomega.Expect(artifact).NotTo(gomega.BeNil())
		}, ginkgo.SpecTimeout(options.Timeout))
	})
	retained := slices.Contains([]string{"cleanup-blocked", "delete-error", cleanupRestoreError}, fixture)
	g.Expect(state.created).To(gomega.HaveLen(1))
	namespace := state.created[0]
	if retained {
		g.Expect(state.deleted).To(gomega.BeEmpty())
		g.Expect(base.Get(context.Background(), client.ObjectKey{Name: namespace}, &corev1.Namespace{})).To(gomega.Succeed())
		g.Expect(base.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: "target-credentials"}, &corev1.Secret{})).
			To(gomega.Succeed())
		if fixture != cleanupRestoreError {
			g.Expect(base.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: inputs.DeploymentTarget.Name},
				&konfidence.DeploymentTarget{})).To(gomega.Succeed())
		}
	} else {
		g.Expect(state.deleted).To(gomega.Equal(state.created))
		err := base.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: "preset-artifact"}, &konfidence.ArtifactDeployment{})
		g.Expect(apierrors.IsNotFound(err)).To(gomega.BeTrue(), "artifacts must finish deletion before namespace cleanup")
	}
	g.Expect(environment.Namespace).To(gomega.BeNil())
	g.Expect(environment.RegistryCredentials).To(gomega.BeNil())
	g.Expect(runErr).NotTo(gomega.HaveOccurred())
}

func registerCleanupImplementationSpecs() {
	ginkgo.DescribeTable("Ordered artifact cleanup",
		func(fixture string, failed, retained bool) {
			directory := ginkgo.GinkgoT().TempDir()
			output, err := fixtureCommand("KDEN_CONFORMANCE_CLEANUP_FIXTURE", fixture, directory).CombinedOutput()
			if failed {
				gomega.Expect(err).To(gomega.HaveOccurred(), string(output))
			} else {
				gomega.Expect(err).NotTo(gomega.HaveOccurred(), string(output))
			}
			var reports []Report
			readJSON(filepath.Join(directory, "report.json"), &reports)
			gomega.Expect(reports).To(gomega.HaveLen(1))
			specs := reports[0].SpecReports.WithLeafNodeType(types.NodeTypeIt)
			gomega.Expect(specs).To(gomega.HaveLen(1))
			gomega.Expect(specs[0].State.Is(types.SpecStateFailureStates)).To(gomega.Equal(failed))
			names := make([]string, 0, len(specs[0].ReportEntries))
			for _, entry := range specs[0].ReportEntries {
				names = append(names, entry.Name)
			}
			if retained {
				gomega.Expect(names).To(gomega.ContainElement("retained namespace"))
			} else {
				gomega.Expect(names).NotTo(gomega.ContainElement("retained namespace"))
			}
			gomega.Expect(string(output)).NotTo(gomega.ContainSubstring("sensitive-"))
			verifyTargetReportArtifacts(directory, failed)
		},
		ginkgo.Entry("waits for delayed finalization", "success", false, false),
		ginkgo.Entry("cleans up after an assertion failure", "case-failure", true, false),
		ginkgo.Entry("uses a fresh context after a timeout", fixtureTimeout, true, false),
		ginkgo.Entry("cleans up a partially successful create", "partial-create-error", true, false),
		ginkgo.Entry("restores a missing target only after requesting artifact deletion", "missing-target", false, false),
		ginkgo.Entry("restores deliberately invalidated parameters for cleanup", "invalid-target", false, false),
		ginkgo.Entry("retains configuration when finalization is blocked", "cleanup-blocked", true, true),
		ginkgo.Entry("retains configuration when deletion fails", "delete-error", true, true),
		ginkgo.Entry("retains the namespace when target restoration fails", cleanupRestoreError, true, true),
	)
}
