package suite

import (
	"context"
	"encoding/json"
	"encoding/xml"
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
	"github.com/onsi/ginkgo/v2/reporters"
	"github.com/onsi/ginkgo/v2/types"
	"github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const targetWithoutReference = "no-reference"

type targetFixtureState struct {
	lifecycle         fixtureState
	created           []*konfidence.DeploymentTarget
	reads             map[client.ObjectKey]int
	deletedParameters map[client.ObjectKey]bool
}

func targetFixtureInputs(fixture string) *setup.Inputs {
	inputs := registryFixtureInputs(anonymousCases)
	switch fixture {
	case targetWithoutReference:
		inputs.DeploymentTarget.Spec.Parameters = nil
	case "configmap":
		inputs.DeploymentTarget.Spec.Parameters = &konfidence.Parameters{Kind: "ConfigMap", Name: "settings"}
	case "registry":
		inputs = registryFixtureInputs(isolatedCases)
	}
	// A ready preset must not count as evidence that its per-case copy is ready.
	inputs.DeploymentTarget.Status.Conditions = []metav1.Condition{{
		Type: konfidence.DeploymentTargetReadyCondition, Status: metav1.ConditionTrue,
		Reason: "PresetAlreadyReady", LastTransitionTime: metav1.Now(),
	}}
	return inputs
}

func targetFixtureClient(
	g gomega.Gomega, fixture string, inputs *setup.Inputs, cancel context.CancelFunc, state *targetFixtureState,
) client.Client {
	base := registryFixtureClient(g, fixture, inputs, cancel, &state.lifecycle)
	return interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if fixture == "dependency-create-error" && state.deletedParameters[client.ObjectKeyFromObject(obj)] {
				return errors.New("sensitive-dependency-response")
			}
			if _, ok := obj.(*konfidence.ArtifactDeployment); ok && fixture == "artifact-create-failure" {
				return errors.New("sensitive-artifact-response")
			}
			if err := c.Create(ctx, obj, opts...); err != nil {
				return err
			}
			if target, ok := obj.(*konfidence.DeploymentTarget); ok {
				state.created = append(state.created, target.DeepCopy())
				// Controller writes must not mutate the suite's Create response.
				return reconcileTargetFixture(ctx, c, target.DeepCopy(), inputs, fixture)
			}
			if artifact, ok := obj.(*konfidence.ArtifactDeployment); ok {
				return reconcileBlockedArtifactFixture(ctx, c, artifact.DeepCopy(), fixture)
			}
			return reconcileDependencyFixture(ctx, c, obj, inputs, fixture, false)
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if _, namespace := obj.(*corev1.Namespace); namespace {
				return c.Delete(ctx, obj, opts...)
			}
			if fixture == "dependency-delete-error" {
				return errors.New("sensitive-dependency-response")
			}
			if err := c.Delete(ctx, obj, opts...); err != nil {
				return err
			}
			state.deletedParameters[client.ObjectKeyFromObject(obj)] = true
			return reconcileDependencyFixture(ctx, c, obj, inputs, fixture, true)
		},
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if err := c.Get(ctx, key, obj, opts...); err != nil {
				return err
			}
			if artifact, ok := obj.(*konfidence.ArtifactDeployment); ok {
				state.reads[key]++
				if fixture == "artifact-resumes" && state.reads[key] > 2 {
					artifact.Status.Conditions[0].Status = metav1.ConditionTrue
				}
				if fixture == "artifact-read-error" {
					return errors.New("sensitive-artifact-response")
				}
				return nil
			}
			target, ok := obj.(*konfidence.DeploymentTarget)
			if !ok || key.Namespace == inputs.PresetNamespace || target.Spec.ArtifactType == inputs.DeploymentTarget.Spec.ArtifactType {
				return nil
			}
			state.reads[key]++
			switch fixture {
			case "foreign-metadata":
				target.Finalizers = []string{"example.com/unexpected"}
			case "delayed-foreign-status":
				if state.reads[key] > 1 {
					target.Status.Controller = "sensitive-target-value"
				}
			case "foreign-read-error":
				return errors.New("sensitive-target-value")
			}
			return nil
		},
	})
}

// Simulate dependency-triggered reconciles on writes, not on target reads:
// stale-status fixtures must fail even though the suite keeps polling.
func reconcileDependencyFixture(
	ctx context.Context, c client.Client, resource client.Object, inputs *setup.Inputs, fixture string, deleted bool,
) error {
	kind := ""
	switch resource.(type) {
	case *corev1.Secret:
		kind = "Secret"
	case *corev1.ConfigMap:
		kind = "ConfigMap"
	default:
		return nil
	}
	targets := &konfidence.DeploymentTargetList{}
	if err := c.List(ctx, targets, client.InNamespace(resource.GetNamespace())); err != nil {
		return err
	}
	for i := range targets.Items {
		target := &targets.Items[i]
		p := target.Spec.Parameters
		if p == nil || p.APIGroup != "" || p.Kind != kind || p.Name != resource.GetName() {
			continue
		}
		if (fixture == "ignore-dependency-delete" && deleted) || (fixture == "ignore-dependency-create" && !deleted) {
			continue
		}
		if fixture == "dependency-changes-target-spec" {
			target.Spec.Parameters.APIGroup = "unexpected.example.com"
			if err := c.Update(ctx, target); err != nil {
				return err
			}
		}
		if err := reconcileTargetFixture(ctx, c, target, inputs, fixture); err != nil {
			return err
		}
	}
	return nil
}

func reconcileBlockedArtifactFixture(ctx context.Context, c client.Client, artifact *konfidence.ArtifactDeployment, fixture string) error {
	if fixture == "artifact-ignored" {
		return nil
	}
	artifact.Status.Conditions = []metav1.Condition{
		{Type: konfidence.ArtifactDeploymentReadyCondition, Status: metav1.ConditionFalse, Reason: "Blocked", LastTransitionTime: metav1.Now()},
		{Type: konfidence.StalledCondition, Status: metav1.ConditionTrue,
			Reason: konfidence.ArtifactDeploymentStalledReasonNoReadyDeploymentTarget, LastTransitionTime: metav1.Now()},
	}
	switch fixture {
	case "artifact-wrong-reason":
		artifact.Status.Conditions[1].Reason = "InvalidArtifact"
	case "artifact-ready":
		artifact.Status.Conditions[0].Status = metav1.ConditionTrue
	case "artifact-progress":
		artifact.Status.Conditions = append(artifact.Status.Conditions, metav1.Condition{
			Type: konfidence.ArtifactDeploymentReconcilingCondition, Status: metav1.ConditionTrue,
			Reason: "Applying", LastTransitionTime: metav1.Now(),
		})
	}
	// Verify scenario ordering: artifact creation must follow an explicit target rejection.
	targets := &konfidence.DeploymentTargetList{}
	if err := c.List(ctx, targets, client.InNamespace(artifact.Namespace)); err != nil {
		return err
	}
	if len(targets.Items) != 1 || !meta.IsStatusConditionFalse(targets.Items[0].Status.Conditions, konfidence.DeploymentTargetReadyCondition) {
		return errors.New("artifact was submitted before the target was rejected")
	}
	return c.Status().Update(ctx, artifact)
}

func reconcileTargetFixture(
	ctx context.Context, c client.Client, target *konfidence.DeploymentTarget, inputs *setup.Inputs, fixture string,
) error {
	supported := inputs.DeploymentTarget.Spec.ArtifactType
	if target.Spec.ArtifactType != supported {
		_, domain, _ := strings.Cut(string(supported), ".")
		_, foreignDomain, _ := strings.Cut(string(target.Spec.ArtifactType), ".")
		if (fixture == "foreign-type-status" && foreignDomain == domain) ||
			(fixture == "foreign-provider-status" && foreignDomain != domain) {
			target.Status.Controller = "sensitive-target-value"
			return c.Status().Update(ctx, target)
		}
		return nil
	}
	missing := false
	if p := target.Spec.Parameters; p != nil {
		var resource client.Object = &corev1.Secret{}
		if p.Kind == "ConfigMap" {
			resource = &corev1.ConfigMap{}
		}
		missing = c.Get(ctx, client.ObjectKey{Name: p.Name, Namespace: target.Namespace}, resource) != nil
	}
	condition := metav1.Condition{
		Type: konfidence.DeploymentTargetReadyCondition, Status: metav1.ConditionTrue,
		Reason: "Accepted", LastTransitionTime: metav1.Now(),
	}
	if missing {
		condition.Status, condition.Reason, condition.Message = metav1.ConditionFalse, "InvalidParameters", "Referenced resource not found"
		switch fixture {
		case "invalid-accepted":
			condition.Status = metav1.ConditionTrue
		case "missing-reason":
			condition.Reason = ""
		case "missing-message":
			condition.Message = " "
		}
	}
	target.Status.Conditions = []metav1.Condition{condition}
	target.Status.Controller = "example.com/deployer:v1.2.3"
	switch fixture {
	case "controller-missing":
		target.Status.Controller = ""
	case "controller-whitespace":
		target.Status.Controller = " \t\n"
	case "controller-free-format":
		target.Status.Controller = "Example deployer release 2026.12"
	}
	if fixture == "never-ready" && !missing {
		target.Status.Conditions = nil
	}
	return c.Status().Update(ctx, target)
}

// Runner fixtures execute the actual scenarios in a fresh Ginkgo tree, using the
// current preset-copy lifecycle rather than duplicating that setup in the tests.
func runDeploymentTargetFixture(t *testing.T) {
	g := gomega.NewWithT(t)
	fixture := os.Getenv("KDEN_CONFORMANCE_TARGET_FIXTURE")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	inputs := targetFixtureInputs(fixture)
	sourceTarget := inputs.DeploymentTarget.DeepCopy()
	state := &targetFixtureState{reads: map[client.ObjectKey]int{}, deletedParameters: map[client.ObjectKey]bool{}}
	c := targetFixtureClient(g, fixture, inputs, cancel, state)
	// Read persisted source metadata before execution for the read-only check.
	baseline := targetFixtureInputs(fixture)
	g.Expect(c.Get(ctx, client.ObjectKeyFromObject(sourceTarget), baseline.DeploymentTarget)).To(gomega.Succeed())
	for i := range baseline.Secrets {
		g.Expect(c.Get(ctx, client.ObjectKeyFromObject(&inputs.Secrets[i]), &baseline.Secrets[i])).To(gomega.Succeed())
	}
	for i := range baseline.ConfigMaps {
		g.Expect(c.Get(ctx, client.ObjectKeyFromObject(&inputs.ConfigMaps[i]), &baseline.ConfigMaps[i])).To(gomega.Succeed())
	}
	environment := &Environment{Context: ctx, Inputs: inputs, Client: c}
	environment.artifactSpecLoader = func(context.Context, *Environment) (konfidence.ArtifactDeploymentSpec, error) {
		return fixtureArtifactSpec(inputs.DeploymentTarget.Spec.ArtifactType)
	}
	options := DefaultOptions()
	options.ReportDir = os.Getenv("KDEN_CONFORMANCE_FIXTURE_REPORT_DIR")
	options.Timeout = time.Second
	result, runErr := runFramework(environment, options,
		func(env *Environment) {
			registerLifecycle(env)
			// Speed up the implementation fixtures without adding another runner
			// option. Real conformance runs keep the fixed observation window.
			ginkgo.BeforeEach(func() {
				gomega.SetDefaultConsistentlyDuration(300 * time.Millisecond)
			})
			registerScenarios(env)
		})
	g.Expect(inputs.DeploymentTarget).To(gomega.Equal(sourceTarget), "the preset snapshot must remain unchanged")
	verifySourceFixtures(g, c, baseline)
	g.Expect(state.lifecycle.deleted).To(gomega.Equal(state.lifecycle.created))
	g.Expect(state.lifecycle.created).NotTo(gomega.ContainElement(inputs.PresetNamespace))
	g.Expect(environment.Namespace).To(gomega.BeNil())
	g.Expect(environment.DeploymentTarget).To(gomega.BeNil())
	g.Expect(environment.RegistryCredentials).To(gomega.BeNil())
	verifyTargetFixtureCreation(g, inputs, state)
	data, err := json.Marshal(result)
	g.Expect(err).NotTo(gomega.HaveOccurred())
	g.Expect(os.WriteFile(filepath.Join(result.ReportDir, "result.json"), data, 0600)).To(gomega.Succeed())
	g.Expect(runErr).NotTo(gomega.HaveOccurred())
}

func verifyTargetFixtureCreation(g gomega.Gomega, inputs *setup.Inputs, state *targetFixtureState) {
	primary := map[string]int{}
	for _, target := range state.created {
		g.Expect(target.Namespace).NotTo(gomega.Equal(inputs.PresetNamespace))
		if target.Spec.ArtifactType == inputs.DeploymentTarget.Spec.ArtifactType {
			primary[target.Namespace]++
			g.Expect(primary[target.Namespace]).To(gomega.Equal(1), "only one target per supported type in each case")
		} else {
			g.Expect(target.Spec.ArtifactType.Valid()).To(gomega.BeTrue())
		}
	}
	// These are the specs whose reference is deliberately invalid on creation,
	// not a post-creation mutation of an already ready baseline.
	missing := 0
	for _, target := range state.created {
		if target.Spec.Parameters != nil && strings.HasPrefix(target.Spec.Parameters.Name, "missing-") {
			missing++
		}
	}
	if len(primary) == 9 && inputs.DeploymentTarget.Spec.Parameters != nil {
		g.Expect(missing).To(gomega.Equal(4))
	}
}

func registerDeploymentTargetImplementationSpecs() {
	ginkgo.DescribeTable("DeploymentTarget keyword reports",
		func(fixture string, failedKeywords []string) {
			directory := ginkgo.GinkgoT().TempDir()
			command := fixtureCommand("KDEN_CONFORMANCE_TARGET_FIXTURE", fixture, directory)
			output, err := command.CombinedOutput()
			shouldFail := len(failedKeywords) > 0
			if shouldFail {
				gomega.Expect(err).To(gomega.HaveOccurred(), string(output))
			} else {
				gomega.Expect(err).NotTo(gomega.HaveOccurred(), string(output))
			}
			var reports []Report
			readJSON(filepath.Join(directory, "report.json"), &reports)
			gomega.Expect(reports).To(gomega.HaveLen(1))
			gomega.Expect(reports[0].SuiteSucceeded).To(gomega.Equal(!shouldFail))
			verifyTargetKeywordResults(reports[0], fixture, failedKeywords)
			verifyControllerAdvisory(reports[0], fixture, directory, string(output))
			var result Result
			readJSON(filepath.Join(directory, "result.json"), &result)
			specs := reports[0].SpecReports.WithLeafNodeType(types.NodeTypeIt)
			gomega.Expect(result.Passed).To(gomega.Equal(specs.CountWithState(types.SpecStatePassed)))
			gomega.Expect(result.Failed).To(gomega.Equal(specs.CountWithState(types.SpecStateFailureStates)))
			gomega.Expect(result.Skipped).To(gomega.Equal(specs.CountWithState(types.SpecStateSkipped)))
			gomega.Expect(result.Executed).To(gomega.Equal(result.Passed + result.Failed))
			verifyTargetReportArtifacts(directory, shouldFail)
			gomega.Expect(string(output)).NotTo(gomega.ContainSubstring("sensitive-"))
		},
		ginkgo.Entry("valid Secret parameters", "secret", []string{}),
		ginkgo.Entry("valid ConfigMap parameters", "configmap", []string{}),
		ginkgo.Entry("copied registry credentials", "registry", []string{}),
		ginkgo.Entry("installation defaults without a reference", targetWithoutReference, []string{}),
		ginkgo.Entry("missing controller identity is advisory", "controller-missing", []string{}),
		ginkgo.Entry("blank controller identity is advisory", "controller-whitespace", []string{}),
		ginkgo.Entry("controller identity has no required format", "controller-free-format", []string{}),
		ginkgo.Entry("unsupported type", "foreign-type-status", []string{"0018", "0019"}),
		ginkgo.Entry("another provider", "foreign-provider-status", []string{"0018", "0019"}),
		ginkgo.Entry("metadata changes only", "foreign-metadata", []string{"0018"}),
		ginkgo.Entry("changes after the first observation", "delayed-foreign-status", []string{"0018", "0019"}),
		ginkgo.Entry("foreign target API errors", "foreign-read-error", []string{"0018", "0019"}),
		ginkgo.Entry("invalid parameters accepted", "invalid-accepted", []string{"0022", "0023", "0026", "0029", "0045"}),
		ginkgo.Entry("missing invalid-parameter reason", "missing-reason", []string{"0029"}),
		ginkgo.Entry("missing invalid-parameter message", "missing-message", []string{"0029"}),
		ginkgo.Entry("deployer not accepting valid targets", "never-ready", []string{"0018", "0019", "0026", "0027", "0031"}),
		ginkgo.Entry("Secret copy failure", "create-secret", []string{"0018", "0019", "0022", "0023", "0026", "0027", "0029", "0031", "0045"}),
		ginkgo.Entry("target creation failure", "create-target", []string{"0018", "0019", "0022", "0023", "0026", "0027", "0029", "0031", "0045"}),
		ginkgo.Entry("cleanup failure", registryCleanupFailure, []string{"0018", "0019", "0022", "0023", "0026", "0027", "0029", "0031", "0045"}),
		ginkgo.Entry("cancellation", "cancellation", []string{"0018", "0019", "0022", "0023", "0026", "0027", "0029", "0031", "0045"}),
		ginkgo.Entry("deletion does not trigger reconciliation", "ignore-dependency-delete", []string{"0026"}),
		ginkgo.Entry("restoration does not trigger reconciliation", "ignore-dependency-create", []string{"0026"}),
		ginkgo.Entry("dependency changes mutate target spec", "dependency-changes-target-spec", []string{"0026"}),
		ginkgo.Entry("dependency deletion fails", "dependency-delete-error", []string{"0026"}),
		ginkgo.Entry("dependency restoration fails", "dependency-create-error", []string{"0026"}),
		ginkgo.Entry("an idle artifact controller cannot pass", "artifact-ignored", []string{"0023", "0045"}),
		ginkgo.Entry("wrong blocked reason", "artifact-wrong-reason", []string{"0023", "0045"}),
		ginkgo.Entry("invalid target reported ready", "artifact-ready", []string{"0023", "0045"}),
		ginkgo.Entry("invalid target reported deploying", "artifact-progress", []string{"0023", "0045"}),
		ginkgo.Entry("deployment resumes after initially stalling", "artifact-resumes", []string{"0023"}),
		ginkgo.Entry("artifact status read errors", "artifact-read-error", []string{"0023", "0045"}),
		ginkgo.Entry("artifact creation errors", "artifact-create-failure", []string{"0023", "0045"}),
	)
}

func verifyTargetKeywordResults(report Report, fixture string, failedKeywords []string) {
	ginkgo.GinkgoHelper()
	states := map[string]types.SpecState{}
	for _, spec := range report.SpecReports.WithLeafNodeType(types.NodeTypeIt) {
		gomega.Expect(spec.LeafNodeLabels).To(gomega.HaveLen(1))
		keyword := spec.LeafNodeLabels[0]
		gomega.Expect(states).NotTo(gomega.HaveKey(keyword), "one spec per keyword")
		gomega.Expect(spec.FullText()).To(gomega.ContainSubstring("[" + keyword + "]"))
		states[keyword] = spec.State
	}
	gomega.Expect(states).To(gomega.HaveLen(9))
	for _, keyword := range []string{"0018", "0019", "0022", "0023", "0026", "0027", "0029", "0031", "0045"} {
		gomega.Expect(states).To(gomega.HaveKey(keyword))
		expected := types.SpecStatePassed
		if fixture == targetWithoutReference &&
			(keyword == "0022" || keyword == "0023" || keyword == "0026" || keyword == "0029" || keyword == "0045") {
			expected = types.SpecStateSkipped
		}
		if slices.Contains(failedKeywords, keyword) {
			gomega.Expect(states[keyword].Is(types.SpecStateFailureStates)).To(gomega.BeTrue(), "[%s] violation must fail", keyword)
		} else {
			gomega.Expect(states[keyword]).To(gomega.Equal(expected), "[%s] unaffected check must pass or skip", keyword)
		}
	}
	if fixture == "never-ready" {
		gomega.Expect(states["0027"]).To(gomega.Equal(types.SpecStateTimedout), "the overall test timeout must bound status waits")
	}
}

func verifyControllerAdvisory(report Report, fixture, directory, output string) {
	ginkgo.GinkgoHelper()
	expectWarning := fixture == "controller-missing" || fixture == "controller-whitespace"
	for _, spec := range report.SpecReports.WithLeafNodeType(types.NodeTypeIt) {
		if !slices.Contains(spec.LeafNodeLabels, "0031") {
			continue
		}
		warnings := 0
		for _, entry := range spec.ReportEntries {
			if entry.Name == controllerIdentityWarning {
				warnings++
				gomega.Expect(entry.Visibility).To(gomega.Equal(ginkgo.ReportEntryVisibilityAlways))
			}
		}
		if expectWarning {
			gomega.Expect(spec.State).To(gomega.Equal(types.SpecStatePassed))
			gomega.Expect(warnings).To(gomega.Equal(1))
		} else {
			gomega.Expect(warnings).To(gomega.BeZero())
		}
	}
	if expectWarning {
		gomega.Expect(output).To(gomega.ContainSubstring(controllerIdentityWarning))
		data, err := os.ReadFile(filepath.Join(directory, "junit.xml"))
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		var junit reporters.JUnitTestSuites
		gomega.Expect(xml.Unmarshal(data, &junit)).To(gomega.Succeed())
		for _, suite := range junit.TestSuites {
			for _, test := range suite.TestCases {
				if strings.Contains(test.Name, "[0031]") {
					gomega.Expect(test.Status).To(gomega.Equal("passed"))
					gomega.Expect(test.Failure).To(gomega.BeNil())
					gomega.Expect(test.Properties).NotTo(gomega.BeNil())
					gomega.Expect(test.Properties.WithName(controllerIdentityWarning)).NotTo(gomega.BeEmpty())
				}
			}
		}
	}
}

func verifyTargetReportArtifacts(directory string, shouldFail bool) {
	ginkgo.GinkgoHelper()
	data, err := os.ReadFile(filepath.Join(directory, "junit.xml"))
	gomega.Expect(err).NotTo(gomega.HaveOccurred())
	var junit reporters.JUnitTestSuites
	gomega.Expect(xml.Unmarshal(data, &junit)).To(gomega.Succeed())
	gomega.Expect(junit.TestSuites).To(gomega.HaveLen(1))
	if shouldFail {
		gomega.Expect(junit.Failures + junit.Errors).To(gomega.BeNumerically(">", 0))
	} else {
		gomega.Expect(junit.Failures + junit.Errors).To(gomega.BeZero())
	}
	for _, name := range []string{"junit.xml", "report.json"} {
		data, err := os.ReadFile(filepath.Join(directory, name))
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		gomega.Expect(string(data)).NotTo(gomega.ContainSubstring("sensitive-"))
	}
}
