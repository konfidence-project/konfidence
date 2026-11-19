package suite

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/internal/conformance/setup"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/ginkgo/v2/types"
	"github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const (
	registryCleanupFailure = "cleanup"
	registryEmptySuite     = "empty"
	isolatedCases          = "isolated-cases"
	anonymousCases         = "anonymous-cases"
	caseFailure            = "case-failure"
	customizedTargetCases  = "customized-target"
	presetNamespace        = "preset"
)

func sourceMetadata(name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{
		Name: name, Namespace: presetNamespace, UID: k8stypes.UID("source-" + name), ResourceVersion: "42", Generation: 9,
		CreationTimestamp: metav1.Now(), Labels: map[string]string{"fixture": name}, Annotations: map[string]string{"user": "retained"},
		Finalizers:      []string{"example.com/protect"},
		OwnerReferences: []metav1.OwnerReference{{APIVersion: "v1", Kind: "Namespace", Name: presetNamespace, UID: "source-owner"}},
		ManagedFields: []metav1.ManagedFieldsEntry{{
			Manager: "source-controller", Operation: metav1.ManagedFieldsOperationUpdate,
			APIVersion: "v1", FieldsType: "FieldsV1", FieldsV1: metav1.NewFieldsV1("{}"),
		}},
	}
}

func registryFixtureInputs(fixture string) *setup.Inputs {
	const dockerConfig = `{"auths":{"registry.example.com":{"auth":"dXNlcjpwYXNz"}}}`
	key, data := ".dockerconfigjson", dockerConfig
	if fixture == "ocmconfig" {
		key = ".ocmconfig"
		data = fmt.Sprintf(`{
			"type":"generic.config.ocm.software/v1",
			"configurations":[{"type":"credentials.config.ocm.software/v1",
				"repositories":[{"repository":{"type":"DockerConfig/v1","dockerConfig":%q}}]}]
		}`, dockerConfig)
	}
	if fixture == "decode-credentials" {
		data = "sensitive-password"
	}
	target := &konfidence.DeploymentTarget{
		ObjectMeta: sourceMetadata("target"),
		Spec: konfidence.DeploymentTargetSpec{ArtifactType: "app.example.com",
			Parameters: &konfidence.Parameters{Kind: "Secret", Name: "target-credentials"}},
		Status: konfidence.DeploymentTargetStatus{Controller: "source-controller"},
	}
	target.Annotations[setup.ConformanceAnnotation] = "deployment-target"
	inputs := &setup.Inputs{
		PresetNamespace: presetNamespace, DeploymentTarget: target,
		Secrets: []corev1.Secret{
			{ObjectMeta: sourceMetadata("target-credentials"), Data: map[string][]byte{"token": []byte("fixture-token")}},
		},
		ConfigMaps: []corev1.ConfigMap{
			{ObjectMeta: sourceMetadata("settings"), Data: map[string]string{"setting": "baseline"}},
			{ObjectMeta: metav1.ObjectMeta{Name: "kube-root-ca.crt", Namespace: presetNamespace}, Data: map[string]string{"ca.crt": "fixture-ca"}},
		},
	}
	artifact := corev1.ConfigMap{
		ObjectMeta: sourceMetadata("artifact"), Data: map[string]string{"artifactReference": "registry.example.com/app:1.0.0"},
	}
	artifact.Annotations[setup.ConformanceAnnotation] = "artifact"
	inputs.ConfigMaps = append(inputs.ConfigMaps, artifact)
	if fixture != anonymousCases {
		inputs.Secrets = append(inputs.Secrets, corev1.Secret{ObjectMeta: sourceMetadata("registry"), Data: map[string][]byte{key: []byte(data)}})
	}
	return inputs
}

type fixtureState struct {
	created []string
	deleted []string
	fetched []string
	cases   []string
}

func registryFixtureClient(g gomega.Gomega, fixture string, inputs *setup.Inputs, cancel context.CancelFunc, state *fixtureState) client.Client {
	scheme := runtime.NewScheme()
	g.Expect(corev1.AddToScheme(scheme)).To(gomega.Succeed())
	g.Expect(konfidence.AddToScheme(scheme)).To(gomega.Succeed())
	objects := make([]client.Object, 0, 2+len(inputs.Secrets)+len(inputs.ConfigMaps))
	objects = append(objects,
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: presetNamespace}}, inputs.DeploymentTarget.DeepCopy(),
	)
	for i := range inputs.Secrets {
		objects = append(objects, inputs.Secrets[i].DeepCopy())
	}
	for i := range inputs.ConfigMaps {
		objects = append(objects, inputs.ConfigMaps[i].DeepCopy())
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).
		WithStatusSubresource(&konfidence.DeploymentTarget{}, &konfidence.ArtifactDeployment{}).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if namespace, ok := obj.(*corev1.Namespace); ok {
					if fixture == "create-namespace" {
						return errors.New("sensitive-api-response")
					}
					if err := c.Create(ctx, obj, opts...); err != nil {
						return err
					}
					state.created = append(state.created, namespace.Name)
					// Simulate the namespace controller racing the copy of kube-root-ca.crt.
					data := "fixture-ca"
					if fixture == "configmap-collision" {
						data = "different-ca"
					}
					return c.Create(ctx, &corev1.ConfigMap{
						ObjectMeta: metav1.ObjectMeta{Name: "kube-root-ca.crt", Namespace: namespace.Name},
						Data:       map[string]string{"ca.crt": data},
					})
				}
				expectCleanCopy(obj)
				if shouldRejectCopy(fixture, obj) {
					return errors.New("sensitive-api-response")
				}
				if fixture == "cancellation" {
					cancel()
					return context.Canceled
				}
				return c.Create(ctx, obj, opts...)
			},
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, ok := obj.(*corev1.Secret); ok && key.Name == "registry" {
					state.fetched = append(state.fetched, key.Namespace)
				}
				return c.Get(ctx, key, obj, opts...)
			},
			Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if _, isNamespace := obj.(*corev1.Namespace); isNamespace {
					state.deleted = append(state.deleted, obj.GetName())
					if fixture == registryCleanupFailure {
						return errors.New("sensitive-cleanup-response")
					}
				}
				return c.Delete(ctx, obj, opts...)
			},
		}).Build()
}

func shouldRejectCopy(fixture string, obj client.Object) bool {
	switch obj.(type) {
	case *corev1.Secret:
		return fixture == "create-secret"
	case *corev1.ConfigMap:
		return fixture == "create-configmap"
	case *konfidence.DeploymentTarget:
		return fixture == "create-target"
	}
	return false
}

func expectCleanCopy(obj client.Object) {
	gomega.Expect(obj.GetNamespace()).NotTo(gomega.Equal(presetNamespace))
	gomega.Expect(obj.GetUID()).To(gomega.BeEmpty())
	gomega.Expect(obj.GetResourceVersion()).To(gomega.BeEmpty())
	gomega.Expect(obj.GetGeneration()).To(gomega.BeZero())
	gomega.Expect(obj.GetOwnerReferences()).To(gomega.BeEmpty())
	gomega.Expect(obj.GetFinalizers()).To(gomega.BeEmpty())
	gomega.Expect(obj.GetManagedFields()).To(gomega.BeEmpty())
	created := obj.GetCreationTimestamp()
	gomega.Expect(created.IsZero()).To(gomega.BeTrue())
	if target, ok := obj.(*konfidence.DeploymentTarget); ok {
		gomega.Expect(target.Status).To(gomega.Equal(konfidence.DeploymentTargetStatus{}))
	}
}

// runRegistryFixture exercises copying and cleanup through real Ginkgo hooks.
func runRegistryFixture(t *testing.T) {
	g := gomega.NewWithT(t)
	fixture := os.Getenv("KDEN_CONFORMANCE_REGISTRY_FIXTURE")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	inputs := registryFixtureInputs(fixture)
	state := &fixtureState{}
	k8sClient := registryFixtureClient(g, fixture, inputs, cancel, state)
	baseline := registryFixtureInputs(fixture)
	g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(inputs.DeploymentTarget), baseline.DeploymentTarget)).To(gomega.Succeed())
	for i := range baseline.Secrets {
		g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&inputs.Secrets[i]), &baseline.Secrets[i])).To(gomega.Succeed())
	}
	for i := range baseline.ConfigMaps {
		g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&inputs.ConfigMaps[i]), &baseline.ConfigMaps[i])).To(gomega.Succeed())
	}
	environment := &Environment{Context: ctx, Client: k8sClient, Inputs: inputs}
	options := DefaultOptions()
	options.ReportDir = os.Getenv("KDEN_CONFORMANCE_FIXTURE_REPORT_DIR")
	_, runErr := runFramework(environment, options, func(env *Environment) {
		registerLifecycle(env)
		if fixture == registryEmptySuite {
			return
		}
		if fixture == customizedTargetCases {
			registerTargetCustomizationFixture(env, state)
			return
		}
		count := 1
		if fixture == isolatedCases || fixture == anonymousCases {
			count = 2
		}
		for i := 0; i < count; i++ {
			ginkgo.It(fmt.Sprintf("isolates case %d", i+1), func(specCtx ginkgo.SpecContext) {
				verifyCaseCopies(specCtx, env, state, fixture)
				if fixture == caseFailure {
					ginkgo.Fail("fixture test-case failure")
				}
			})
		}
	})
	g.Expect(state.deleted).To(gomega.Equal(state.created), "every created namespace must get a cleanup request")
	g.Expect(state.created).NotTo(gomega.ContainElement(presetNamespace))
	g.Expect(environment.Namespace).To(gomega.BeNil())
	g.Expect(environment.DeploymentTarget).To(gomega.BeNil())
	g.Expect(environment.RegistryCredentials).To(gomega.BeNil())
	verifySourceFixtures(g, k8sClient, baseline)
	if fixture == registryEmptySuite {
		g.Expect(state.created).To(gomega.BeEmpty())
	}
	if fixture == isolatedCases || fixture == anonymousCases || fixture == customizedTargetCases {
		g.Expect(state.cases).To(gomega.HaveLen(2))
	}
	g.Expect(runErr).NotTo(gomega.HaveOccurred())
}

func registerTargetCustomizationFixture(environment *Environment, state *fixtureState) {
	// Ordered makes the default case explicitly verify isolation AFTER a case
	// that overrode its fixture, independent of the suite's random seed.
	ginkgo.Describe("Customizable framework target", ginkgo.Ordered, func() {
		ginkgo.BeforeEach(func(ctx ginkgo.SpecContext) {
			// The framework prepared the target and dependencies, but has not
			// submitted the target before scenario customizations can run.
			actual := &konfidence.DeploymentTarget{}
			err := environment.Client.Get(ctx, client.ObjectKeyFromObject(environment.DeploymentTarget), actual)
			gomega.Expect(apierrors.IsNotFound(err)).To(gomega.BeTrue())
			gomega.Expect(environment.DeploymentTarget.Spec).To(gomega.Equal(environment.Inputs.DeploymentTarget.Spec))
			gomega.Expect(environment.Namespace.Name).NotTo(gomega.BeElementOf(state.cases))
			state.cases = append(state.cases, environment.Namespace.Name)
		})
		ginkgo.Context("with a scenario-specific override", func() {
			ginkgo.BeforeEach(func() {
				environment.DeploymentTarget.Spec.Parameters.Name = "overridden-reference"
			})
			ginkgo.It("creates the customized target through the framework", func(ctx ginkgo.SpecContext) {
				actual := &konfidence.DeploymentTarget{}
				gomega.Expect(environment.Client.Get(ctx, client.ObjectKeyFromObject(environment.DeploymentTarget), actual)).To(gomega.Succeed())
				gomega.Expect(actual.Spec.Parameters.Name).To(gomega.Equal("overridden-reference"))
				gomega.Expect(environment.Inputs.DeploymentTarget.Spec.Parameters.Name).To(gomega.Equal("target-credentials"))
			}, ginkgo.SpecTimeout(environment.options.Timeout))
		})
		ginkgo.It("provides an unmodified default target to the next scenario", func(ctx ginkgo.SpecContext) {
			actual := &konfidence.DeploymentTarget{}
			gomega.Expect(environment.Client.Get(ctx, client.ObjectKeyFromObject(environment.DeploymentTarget), actual)).To(gomega.Succeed())
			gomega.Expect(actual.Spec).To(gomega.Equal(environment.Inputs.DeploymentTarget.Spec))
		}, ginkgo.SpecTimeout(environment.options.Timeout))
	})
}

func verifyCaseCopies(ctx context.Context, env *Environment, state *fixtureState, fixture string) {
	current := env.Namespace.Name
	gomega.Expect(current).NotTo(gomega.BeElementOf(state.cases))
	state.cases = append(state.cases, current)
	for _, source := range env.Inputs.Secrets {
		copied := &corev1.Secret{}
		gomega.Expect(env.Client.Get(ctx, client.ObjectKey{Namespace: current, Name: source.Name}, copied)).To(gomega.Succeed())
		gomega.Expect(copied.Data).To(gomega.Equal(source.Data))
	}
	for _, source := range env.Inputs.ConfigMaps {
		copied := &corev1.ConfigMap{}
		gomega.Expect(env.Client.Get(ctx, client.ObjectKey{Namespace: current, Name: source.Name}, copied)).To(gomega.Succeed())
		gomega.Expect(copied.Data).To(gomega.Equal(source.Data))
	}
	gomega.Expect(env.DeploymentTarget.Spec).To(gomega.Equal(env.Inputs.DeploymentTarget.Spec))
	gomega.Expect(env.DeploymentTarget.Namespace).To(gomega.Equal(current))
	gomega.Expect(env.DeploymentTarget.Labels).To(gomega.Equal(env.Inputs.DeploymentTarget.Labels))
	gomega.Expect(env.DeploymentTarget.Status).To(gomega.Equal(konfidence.DeploymentTargetStatus{}))
	if fixture == anonymousCases {
		gomega.Expect(env.RegistryCredentials).To(gomega.BeNil())
	} else {
		gomega.Expect(env.RegistryCredentials).NotTo(gomega.BeNil())
		gomega.Expect(state.fetched).To(gomega.ContainElement(current))
	}
	// Mutating a case must not affect the baseline for the next one.
	env.DeploymentTarget.Spec.Parameters.Name = "negative-test-reference"
	gomega.Expect(env.Client.Update(ctx, env.DeploymentTarget)).To(gomega.Succeed())
	copied := &corev1.ConfigMap{}
	gomega.Expect(env.Client.Get(ctx, client.ObjectKey{Namespace: current, Name: "settings"}, copied)).To(gomega.Succeed())
	copied.Data["setting"] = "case-specific"
	gomega.Expect(env.Client.Update(ctx, copied)).To(gomega.Succeed())
}

func verifySourceFixtures(g gomega.Gomega, reader client.Reader, inputs *setup.Inputs) {
	sourceTarget := &konfidence.DeploymentTarget{}
	g.Expect(reader.Get(context.Background(), client.ObjectKeyFromObject(inputs.DeploymentTarget), sourceTarget)).To(gomega.Succeed())
	g.Expect(sourceTarget.Spec).To(gomega.Equal(inputs.DeploymentTarget.Spec))
	g.Expect(sourceTarget.Status).To(gomega.Equal(inputs.DeploymentTarget.Status))
	g.Expect(sourceTarget.ObjectMeta).To(gomega.Equal(inputs.DeploymentTarget.ObjectMeta))
	for _, source := range inputs.Secrets {
		actual := &corev1.Secret{}
		g.Expect(reader.Get(context.Background(), client.ObjectKeyFromObject(&source), actual)).To(gomega.Succeed())
		g.Expect(actual.Data).To(gomega.Equal(source.Data))
		g.Expect(actual.ObjectMeta).To(gomega.Equal(source.ObjectMeta))
	}
	for _, source := range inputs.ConfigMaps {
		actual := &corev1.ConfigMap{}
		g.Expect(reader.Get(context.Background(), client.ObjectKeyFromObject(&source), actual)).To(gomega.Succeed())
		g.Expect(actual.Data).To(gomega.Equal(source.Data))
	}
}

func registerRegistryImplementationSpecs() {
	ginkgo.DescribeTable("Per-case preset lifecycle",
		func(fixture string, shouldFail bool) {
			directory := ginkgo.GinkgoT().TempDir()
			output, err := fixtureCommand("KDEN_CONFORMANCE_REGISTRY_FIXTURE", fixture, directory).CombinedOutput()
			if shouldFail {
				gomega.Expect(err).To(gomega.HaveOccurred(), string(output))
			} else {
				gomega.Expect(err).NotTo(gomega.HaveOccurred(), string(output))
			}
			var reports []Report
			readJSON(filepath.Join(directory, "report.json"), &reports)
			gomega.Expect(reports).To(gomega.HaveLen(1))
			gomega.Expect(reports[0].SuiteSucceeded).To(gomega.Equal(!shouldFail))
			if shouldFail {
				node := types.NodeTypeBeforeEach
				switch fixture {
				case "create-target":
					node = types.NodeTypeJustBeforeEach
				case registryCleanupFailure:
					node = types.NodeTypeCleanupAfterEach
				case caseFailure:
					node = types.NodeTypeIt
				}
				failed := reports[0].SpecReports.WithState(types.SpecStateFailureStates)
				gomega.Expect(failed).To(gomega.HaveLen(1))
				gomega.Expect(failed[0].Failure.FailureNodeType).To(gomega.Equal(node))
			}
			for _, name := range []string{"report.json", "junit.xml"} {
				data, err := os.ReadFile(filepath.Join(directory, name))
				gomega.Expect(err).NotTo(gomega.HaveOccurred())
				gomega.Expect(string(data)).NotTo(gomega.ContainSubstring("sensitive-"))
			}
		},
		ginkgo.Entry("Docker config credentials", "dockerconfig", false),
		ginkgo.Entry("OCM config credentials", "ocmconfig", false),
		ginkgo.Entry("namespace creation failure", "create-namespace", true),
		ginkgo.Entry("Secret copy failure", "create-secret", true),
		ginkgo.Entry("ConfigMap copy failure", "create-configmap", true),
		ginkgo.Entry("DeploymentTarget copy failure", "create-target", true),
		ginkgo.Entry("credential decoding failure", "decode-credentials", true),
		ginkgo.Entry("canceled setup", "cancellation", true),
		ginkgo.Entry("cleanup failure", registryCleanupFailure, true),
		ginkgo.Entry("empty suite", registryEmptySuite, false),
		ginkgo.Entry("fresh copies for each case", isolatedCases, false),
		ginkgo.Entry("customizable default target without affecting later cases", customizedTargetCases, false),
		ginkgo.Entry("anonymous registry access", anonymousCases, false),
		ginkgo.Entry("failed case cleanup", caseFailure, true),
		ginkgo.Entry("conflicting namespace-controller ConfigMap", "configmap-collision", true),
	)
}
