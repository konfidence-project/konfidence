package suite

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/internal/conformance/setup"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/ginkgo/v2/types"
	"github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

var artifactKeywords = []string{
	"0035", "0037", "0043", "0044", "0045", "0053", "0054", "0055", "0057", "0058", "0059", "0062", "0066", "0068", "0070", "0071",
}

func artifactFixtureClient(
	g gomega.Gomega, fixture string, inputs *setup.Inputs, cancel context.CancelFunc, state *fixtureState,
) client.Client {
	base := registryFixtureClient(g, fixture, inputs, cancel, state)
	reads := map[client.ObjectKey]int{}
	return interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			artifact, isArtifact := obj.(*konfidence.ArtifactDeployment)
			if isArtifact && fixture == "artifact-create-error" {
				return errors.New("sensitive-artifact-response")
			}
			if err := c.Create(ctx, obj, opts...); err != nil {
				return err
			}
			if target, ok := obj.(*konfidence.DeploymentTarget); ok {
				if err := reconcileTargetFixture(ctx, c, target.DeepCopy(), inputs, fixture); err != nil {
					return err
				}
				return reconcileArtifactsAfterTargetFixture(ctx, c, target, inputs, fixture)
			}
			if !isArtifact {
				return nil
			}
			artifact = artifact.DeepCopy()
			g.Expect(artifact.Spec.TaskManifests).To(gomega.BeEmpty())
			if artifact.Spec.ArtifactType != inputs.DeploymentTarget.Spec.ArtifactType {
				_, domain, _ := strings.Cut(string(artifact.Spec.ArtifactType), ".")
				_, supportedDomain, _ := strings.Cut(string(inputs.DeploymentTarget.Spec.ArtifactType), ".")
				if fixture == "foreign-status" || (fixture == "same-provider" && domain == supportedDomain) ||
					(fixture == "other-provider" && domain != supportedDomain) {
					artifact.Status.ObservedGeneration = 1
					return c.Status().Update(ctx, artifact)
				}
				return nil
			}
			return reconcileArtifactScenarioFixture(ctx, c, artifact, fixture, g)
		},
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if err := c.Get(ctx, key, obj, opts...); err != nil {
				return err
			}
			artifact, ok := obj.(*konfidence.ArtifactDeployment)
			if !ok {
				return nil
			}
			if fixture == "artifact-read-error" {
				return errors.New("sensitive-artifact-response")
			}
			reads[key]++
			if artifact.Spec.ArtifactType != inputs.DeploymentTarget.Spec.ArtifactType {
				if fixture == "foreign-finalizer" {
					artifact.Finalizers = []string{"example.com/unexpected"}
				}
				if fixture == "delayed-foreign-status" && reads[key] > 1 {
					artifact.Status.ObservedGeneration = 1
				}
			} else if fixture == "delayed-ready" && reads[key] > 2 {
				artifact.Status.Conditions[0].Status = metav1.ConditionTrue
			}
			return nil
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if _, ok := obj.(*konfidence.DeploymentTarget); ok && fixture == "target-delete-error" {
				return errors.New("sensitive-target-response")
			}
			return c.Delete(ctx, obj, opts...)
		},
	})
}

func reconcileArtifactScenarioFixture(
	ctx context.Context, c client.Client, artifact *konfidence.ArtifactDeployment, fixture string, g gomega.Gomega,
) error {
	targets := &konfidence.DeploymentTargetList{}
	if err := c.List(ctx, targets, client.InNamespace(artifact.Namespace)); err != nil {
		return err
	}
	for _, target := range targets.Items {
		if target.Spec.ArtifactType == artifact.Spec.ArtifactType &&
			meta.IsStatusConditionTrue(target.Status.Conditions, konfidence.DeploymentTargetReadyCondition) {
			setReadyArtifactFixture(artifact, fixture)
			return c.Status().Update(ctx, artifact)
		}
	}
	if slices.Contains(ginkgo.CurrentSpecReport().LeafNodeLabels, "0044") {
		g.Expect(targets.Items).To(gomega.HaveLen(2))
		for _, target := range targets.Items {
			g.Expect(meta.IsStatusConditionTrue(target.Status.Conditions, konfidence.DeploymentTargetReadyCondition)).
				To(gomega.BeTrue(), "wrong-type targets must be ready to isolate exact-type matching")
		}
	}
	if fixture == "artifact-ignored" {
		return nil
	}
	setArtifactFixtureConditions(artifact, fixture)
	return c.Status().Update(ctx, artifact)
}

func reconcileArtifactsAfterTargetFixture(
	ctx context.Context, c client.Client, target *konfidence.DeploymentTarget, inputs *setup.Inputs, fixture string,
) error {
	if target.Spec.ArtifactType != inputs.DeploymentTarget.Spec.ArtifactType {
		return nil
	}
	current := &konfidence.DeploymentTarget{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(target), current); err != nil {
		return err
	}
	if !meta.IsStatusConditionTrue(current.Status.Conditions, konfidence.DeploymentTargetReadyCondition) {
		return nil
	}
	artifacts := &konfidence.ArtifactDeploymentList{}
	if err := c.List(ctx, artifacts, client.InNamespace(target.Namespace)); err != nil {
		return err
	}
	for i := range artifacts.Items {
		artifact := &artifacts.Items[i]
		if artifact.Spec.ArtifactType != target.Spec.ArtifactType || artifact.DeletionTimestamp != nil {
			continue
		}
		setReadyArtifactFixture(artifact, fixture)
		if err := c.Status().Update(ctx, artifact); err != nil {
			return err
		}
	}
	return nil
}

func setReadyArtifactFixture(artifact *konfidence.ArtifactDeployment, fixture string) {
	if fixture == "never-deploy" {
		artifact.Status.Conditions = []metav1.Condition{
			{Type: konfidence.ArtifactDeploymentReadyCondition, Status: metav1.ConditionFalse,
				Reason: "Waiting", LastTransitionTime: metav1.Now()},
		}
		return
	}
	artifact.Status.Conditions = []metav1.Condition{
		{Type: konfidence.ArtifactDeploymentReadyCondition, Status: metav1.ConditionTrue,
			Reason: "Deployed", LastTransitionTime: metav1.Now()},
	}
	switch fixture {
	case "stalled-after-recovery", "false-stalled-after-recovery":
		status := metav1.ConditionTrue
		if fixture == "false-stalled-after-recovery" {
			status = metav1.ConditionFalse
		}
		artifact.Status.Conditions = append(artifact.Status.Conditions, metav1.Condition{
			Type: konfidence.StalledCondition, Status: status,
			Reason: "OldFailure", LastTransitionTime: metav1.Now(),
		})
	case "reconciling-after-ready":
		artifact.Status.Conditions = append(artifact.Status.Conditions, metav1.Condition{
			Type: konfidence.ArtifactDeploymentReconcilingCondition, Status: metav1.ConditionFalse,
			Reason: "Finished", LastTransitionTime: metav1.Now(),
		})
	}
}

func setArtifactFixtureConditions(artifact *konfidence.ArtifactDeployment, fixture string) {
	artifact.Status.Conditions = []metav1.Condition{
		{Type: konfidence.ArtifactDeploymentReadyCondition, Status: metav1.ConditionFalse,
			Reason: "Blocked", LastTransitionTime: metav1.Now()},
		{Type: konfidence.StalledCondition, Status: metav1.ConditionTrue,
			Reason:  konfidence.ArtifactDeploymentStalledReasonNoReadyDeploymentTarget,
			Message: "Create a ready target for this artifact type.", LastTransitionTime: metav1.Now()},
	}
	switch fixture {
	case "ready-missing":
		artifact.Status.Conditions = artifact.Status.Conditions[1:]
	case "ready-unknown":
		artifact.Status.Conditions[0].Status = metav1.ConditionUnknown
	case "artifact-ready":
		artifact.Status.Conditions[0].Status = metav1.ConditionTrue
	case "no-stalled":
		artifact.Status.Conditions = artifact.Status.Conditions[:1]
	case "wrong-reason":
		artifact.Status.Conditions[1].Reason = "Unexpected"
	case "no-message":
		artifact.Status.Conditions[1].Message = " \t"
	case "no-reason":
		artifact.Status.Conditions[1].Reason = ""
	case "progress":
		artifact.Status.Conditions = append(artifact.Status.Conditions, metav1.Condition{
			Type: konfidence.ArtifactDeploymentReconcilingCondition, Status: metav1.ConditionTrue,
			Reason: "Applying", LastTransitionTime: metav1.Now(),
		})
	case "false-reconciling":
		artifact.Status.Conditions = append(artifact.Status.Conditions, metav1.Condition{
			Type: konfidence.ArtifactDeploymentReconcilingCondition, Status: metav1.ConditionFalse,
			Reason: "Inactive", LastTransitionTime: metav1.Now(),
		})
	case "false-stalled":
		artifact.Status.Conditions[1].Status = metav1.ConditionFalse
	}
}

func runArtifactDeploymentFixture(t *testing.T) {
	g := gomega.NewWithT(t)
	fixture := os.Getenv("KDEN_CONFORMANCE_ARTIFACT_FIXTURE")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	inputs := targetFixtureInputs(fixture)
	original := inputs.DeploymentTarget.DeepCopy()
	state := &fixtureState{}
	c := artifactFixtureClient(g, fixture, inputs, cancel, state)
	baseline := targetFixtureInputs(fixture)
	g.Expect(c.Get(ctx, client.ObjectKeyFromObject(inputs.DeploymentTarget), baseline.DeploymentTarget)).To(gomega.Succeed())
	for i := range inputs.Secrets {
		g.Expect(c.Get(ctx, client.ObjectKeyFromObject(&inputs.Secrets[i]), &baseline.Secrets[i])).To(gomega.Succeed())
	}
	for i := range inputs.ConfigMaps {
		g.Expect(c.Get(ctx, client.ObjectKeyFromObject(&inputs.ConfigMaps[i]), &baseline.ConfigMaps[i])).To(gomega.Succeed())
	}
	environment := &Environment{Context: ctx, Inputs: inputs, Client: c}
	environment.artifactSpecLoader = func(context.Context, *Environment) (konfidence.ArtifactDeploymentSpec, error) {
		return fixtureArtifactSpec(inputs.DeploymentTarget.Spec.ArtifactType)
	}
	options := DefaultOptions()
	options.ReportDir = os.Getenv("KDEN_CONFORMANCE_FIXTURE_REPORT_DIR")
	options.LabelFilter = os.Getenv("KDEN_CONFORMANCE_ARTIFACT_FILTER")
	options.Timeout = time.Second
	result, runErr := runFramework(environment, options, func(env *Environment) {
		registerLifecycle(env)
		ginkgo.BeforeEach(func() {
			gomega.SetDefaultConsistentlyDuration(300 * time.Millisecond)
			gomega.SetDefaultEventuallyPollingInterval(25 * time.Millisecond)
			gomega.SetDefaultConsistentlyPollingInterval(25 * time.Millisecond)
		})
		registerScenarios(env)
	})
	g.Expect(inputs.DeploymentTarget).To(gomega.Equal(original))
	verifySourceFixtures(g, c, baseline)
	g.Expect(state.deleted).To(gomega.Equal(state.created))
	g.Expect(state.created).NotTo(gomega.ContainElement(inputs.PresetNamespace))
	g.Expect(environment.Namespace).To(gomega.BeNil())
	g.Expect(environment.DeploymentTarget).To(gomega.BeNil())
	g.Expect(environment.RegistryCredentials).To(gomega.BeNil())
	data, err := json.Marshal(result)
	g.Expect(err).NotTo(gomega.HaveOccurred())
	g.Expect(os.WriteFile(filepath.Join(result.ReportDir, "result.json"), data, 0600)).To(gomega.Succeed())
	g.Expect(runErr).NotTo(gomega.HaveOccurred())
}

func registerArtifactDeploymentImplementationSpecs() {
	ginkgo.DescribeTable("ArtifactDeployment keyword reports",
		func(fixture, filter string, failed bool, warning string) {
			directory := ginkgo.GinkgoT().TempDir()
			command := fixtureCommand("KDEN_CONFORMANCE_ARTIFACT_FIXTURE", fixture, directory)
			command.Env = append(command.Env, "KDEN_CONFORMANCE_ARTIFACT_FILTER="+filter)
			output, err := command.CombinedOutput()
			if failed {
				gomega.Expect(err).To(gomega.HaveOccurred(), string(output))
			} else {
				gomega.Expect(err).NotTo(gomega.HaveOccurred(), string(output))
			}
			var reports []Report
			readJSON(filepath.Join(directory, "report.json"), &reports)
			gomega.Expect(reports).To(gomega.HaveLen(1))
			gomega.Expect(reports[0].SuiteSucceeded).To(gomega.Equal(!failed))
			keywords := map[string]bool{}
			executed := 0
			for _, spec := range reports[0].SpecReports.WithLeafNodeType(types.NodeTypeIt) {
				gomega.Expect(spec.LeafNodeLabels).To(gomega.HaveLen(1))
				keyword := spec.LeafNodeLabels[0]
				gomega.Expect(keywords).NotTo(gomega.HaveKey(keyword), "one spec per keyword across the whole suite")
				keywords[keyword] = true
				if !spec.State.Is(types.SpecStateSkipped) {
					executed++
					gomega.Expect(spec.Labels()).To(gomega.ContainElement("ArtifactDeployment"))
				}
				if warning != "" && keyword == warning {
					gomega.Expect(spec.State).To(gomega.Equal(types.SpecStatePassed))
					names := []string{}
					for _, entry := range spec.ReportEntries {
						names = append(names, entry.Name)
					}
					gomega.Expect(names).To(gomega.ContainElement("WARNING [" + warning + "]"))
				}
			}
			for _, keyword := range artifactKeywords {
				gomega.Expect(keywords).To(gomega.HaveKey(keyword))
			}
			if filter == "ArtifactDeployment" {
				expected := len(artifactKeywords)
				if fixture == targetWithoutReference {
					expected--
				}
				gomega.Expect(executed).To(gomega.Equal(expected))
			} else {
				gomega.Expect(executed).To(gomega.Equal(1))
			}
			var result Result
			readJSON(filepath.Join(directory, "result.json"), &result)
			gomega.Expect(result.Executed).To(gomega.Equal(executed))
			if failed {
				gomega.Expect(result.Failed).To(gomega.BeNumerically(">", 0))
			} else {
				gomega.Expect(result.Failed).To(gomega.BeZero())
			}
			verifyTargetReportArtifacts(directory, failed)
			gomega.Expect(string(output)).NotTo(gomega.ContainSubstring("sensitive-"))
			if warning != "" {
				gomega.Expect(string(output)).To(gomega.ContainSubstring("WARNING [" + warning + "]"))
			}
			// Mandatory condition violations must not be reduced to advisory entries.
			if failed && slices.Contains(artifactKeywords, filter) {
				for _, spec := range reports[0].SpecReports.WithLeafNodeType(types.NodeTypeIt) {
					if slices.Contains(spec.LeafNodeLabels, filter) {
						gomega.Expect(spec.State.Is(types.SpecStateFailureStates)).To(gomega.BeTrue())
					}
				}
			}
		},
		ginkgo.Entry("all artifact scenarios", "secret", "ArtifactDeployment", false, ""),
		ginkgo.Entry("ConfigMap parameters", "configmap", "ArtifactDeployment", false, ""),
		ginkgo.Entry("installation defaults skip only reference-dependent checks", targetWithoutReference, "ArtifactDeployment", false, ""),
		ginkgo.Entry("same-provider unknown type", "same-provider", "0035", true, ""),
		ginkgo.Entry("another provider", "other-provider", "0037", true, ""),
		ginkgo.Entry("foreign finalizers", "foreign-finalizer", "0035", true, ""),
		ginkgo.Entry("delayed foreign writes", "delayed-foreign-status", "0037", true, ""),
		ginkgo.Entry("ownership requires an active artifact reconciler", "artifact-ignored", "0035", true, ""),
		ginkgo.Entry("unready target cannot deploy", "artifact-ready", "0043", true, ""),
		ginkgo.Entry("wrong-type target cannot deploy", "artifact-ready", "0044", true, ""),
		ginkgo.Entry("missing-target reason", "wrong-reason", "0045", true, ""),
		ginkgo.Entry("missing-target controller cannot be idle", "artifact-ignored", "0045", true, ""),
		ginkgo.Entry("mutually exclusive conditions", "progress", "0053", true, ""),
		ginkgo.Entry("delayed contradictory conditions", "delayed-ready", "0053", true, ""),
		ginkgo.Entry("Ready is required", "ready-missing", "0054", true, ""),
		ginkgo.Entry("Ready cannot be Unknown", "ready-unknown", "0055", true, ""),
		ginkgo.Entry("stalled status is required", "no-stalled", "0058", true, ""),
		ginkgo.Entry("false Reconciling is advisory", "false-reconciling", "0062", false, "0062"),
		ginkgo.Entry("false Stalled is advisory", "false-stalled", "0062", false, "0062"),
		ginkgo.Entry("progress cannot be claimed while blocked", "progress", "0066", true, ""),
		ginkgo.Entry("external intervention requires stalled status", "no-stalled", "0068", true, ""),
		ginkgo.Entry("missing stalled explanation is advisory", "no-message", "0070", false, "0070"),
		ginkgo.Entry("missing stalled reason is advisory", "no-reason", "0070", false, "0070"),
		ginkgo.Entry("target deletion errors", "target-delete-error", "0045", true, ""),
		ginkgo.Entry("artifact creation errors", "artifact-create-error", "0045", true, ""),
		ginkgo.Entry("artifact read errors", "artifact-read-error", "0054", true, ""),
		ginkgo.Entry("working destination reaches readiness", "secret", "0071", false, ""),
		ginkgo.Entry("unreachable destination is a failure, not a skip", "never-deploy", "0071", true, ""),
		ginkgo.Entry("recovery requires actual readiness", "never-deploy", "0059", true, ""),
		ginkgo.Entry("Reconciling removal is advisory", "reconciling-after-ready", "0057", false, "0057"),
		ginkgo.Entry("Stalled removal is advisory", "stalled-after-recovery", "0059", false, "0059"),
		ginkgo.Entry("Stalled=False must also be removed", "false-stalled-after-recovery", "0059", false, "0059"),
		ginkgo.Entry("invariants also apply after recovery", "stalled-after-recovery", "0053", true, ""),
	)
}
