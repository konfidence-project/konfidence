package suite

import (
	"fmt"
	"time"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	sharedcredentials "github.com/konfidence-project/konfidence/pkg/ocm/credentials"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ocmv1alpha1 "ocm.software/open-component-model/bindings/go/kubernetes/controller/api/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	scenarioPollInterval     = 250 * time.Millisecond
	foreignTargetObservation = 10 * time.Second
	// Recovery observes both the blocked and recovered state for a full window.
	requiredObservationTime = 2 * foreignTargetObservation
)

// DefaultOptions supplies defaults for both CLI and programmatic callers.
func DefaultOptions() Options {
	return Options{
		ReportDir:      "conformance-results",
		Timeout:        2 * time.Minute,
		CleanupTimeout: time.Minute,
	}
}

// ValidateTimeouts requires positive durations for both CLI and programmatic
// callers, before preset discovery or Ginkgo tree construction.
func (options Options) ValidateTimeouts() error {
	if options.Timeout <= 0 {
		return fmt.Errorf("timeout must be a positive duration")
	}
	if options.CleanupTimeout <= 0 {
		return fmt.Errorf("cleanup-timeout must be a positive duration")
	}
	return nil
}

// registerLifecycle gives each spec independent copies of the preset resources.
// The preset namespace is read-only and never used for scenario execution.
// Scenarios customize Environment.DeploymentTarget in BeforeEach; the framework
// creates that copy in JustBeforeEach after all such customizations have run.
func registerLifecycle(environment *Environment) {
	options := environment.options
	ginkgo.BeforeSuite(func() {
		gomega.SetDefaultEventuallyTimeout(options.Timeout)
		gomega.SetDefaultEventuallyPollingInterval(scenarioPollInterval)
		gomega.SetDefaultConsistentlyDuration(foreignTargetObservation)
		gomega.SetDefaultConsistentlyPollingInterval(scenarioPollInterval)
		// Eventually receives SpecContext, so the overall SpecTimeout bounds
		// status waits rather than starting a separate timeout for each wait.
		if environment.Client == nil {
			scheme := runtime.NewScheme()
			gomega.Expect(corev1.AddToScheme(scheme)).To(gomega.Succeed())
			gomega.Expect(konfidence.AddToScheme(scheme)).To(gomega.Succeed())
			k8sClient, err := client.New(environment.Inputs.Cluster, client.Options{Scheme: scheme})
			if err != nil {
				ginkgo.Fail("cannot initialize Kubernetes client for conformance tests")
			}
			environment.Client = k8sClient
		}
	})

	ginkgo.BeforeEach(func(ctx ginkgo.SpecContext) {
		namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "kden-conformance-case-"}}
		if err := environment.Client.Create(ctx, namespace); err != nil {
			ginkgo.Fail("cannot create test-case namespace")
		}
		environment.Namespace = namespace
		ginkgo.DeferCleanup(func(cleanupCtx ginkgo.SpecContext) {
			defer func() {
				environment.Namespace = nil
				environment.DeploymentTarget = nil
				environment.RegistryCredentials = nil
			}()
			if err := cleanupArtifacts(cleanupCtx, environment); err != nil {
				ginkgo.AddReportEntry("retained namespace", namespace.Name, ginkgo.ReportEntryVisibilityAlways)
				ginkgo.Fail(fmt.Sprintf("artifact cleanup failed in namespace %q; target and credentials retained: %s", namespace.Name, err))
			}
			if err := environment.Client.Delete(cleanupCtx, namespace); err != nil && !apierrors.IsNotFound(err) {
				ginkgo.Fail(fmt.Sprintf("cannot delete test-case namespace %q", namespace.Name))
			}
		}, ginkgo.NodeTimeout(options.CleanupTimeout))
		ginkgo.AddReportEntry("namespace", namespace.Name)

		refs := make([]sharedcredentials.Ref, 0)
		for i := range environment.Inputs.Secrets {
			source := &environment.Inputs.Secrets[i]
			secret := source.DeepCopy()
			secret.ObjectMeta = fixtureMetadata(source.ObjectMeta, namespace.Name)
			if err := environment.Client.Create(ctx, secret); err != nil {
				ginkgo.Fail(fmt.Sprintf("cannot copy preset Secret %q", source.Name))
			}
			if _, found := source.Data[corev1.DockerConfigJsonKey]; found {
				refs = append(refs, sharedcredentials.Ref{Name: source.Name})
			} else if _, found := source.Data[ocmv1alpha1.OCMConfigKey]; found {
				refs = append(refs, sharedcredentials.Ref{Name: source.Name})
			}
		}
		for i := range environment.Inputs.ConfigMaps {
			source := &environment.Inputs.ConfigMaps[i]
			configMap := source.DeepCopy()
			configMap.ObjectMeta = fixtureMetadata(source.ObjectMeta, namespace.Name)
			if err := createConfigMapCopy(ctx, environment.Client, configMap); err != nil {
				ginkgo.Fail(fmt.Sprintf("cannot copy preset ConfigMap %q", source.Name))
			}
		}
		resolver, err := sharedcredentials.ResolverFromRefs(ctx, environment.Client, namespace.Name, refs)
		if err != nil {
			ginkgo.Fail("cannot load OCM registry credentials; check the Secrets' .ocmconfig or .dockerconfigjson data")
		}
		environment.RegistryCredentials = resolver

		target := environment.Inputs.DeploymentTarget.DeepCopy()
		target.ObjectMeta = fixtureMetadata(target.ObjectMeta, namespace.Name)
		target.Status = konfidence.DeploymentTargetStatus{}
		environment.DeploymentTarget = target
	}, ginkgo.NodeTimeout(options.Timeout))

	// Default fixture creation is shared by every scenario group. A scenario's
	// BeforeEach can override the prepared target without creating it itself.
	// Nested JustBeforeEach hooks run afterwards and can use the created target.
	ginkgo.JustBeforeEach(func(ctx ginkgo.SpecContext) {
		target := environment.DeploymentTarget
		if err := environment.Client.Create(ctx, target); err != nil {
			ginkgo.Fail(fmt.Sprintf("cannot copy preset DeploymentTarget %q", target.Name))
		}
	}, ginkgo.NodeTimeout(options.Timeout))
}
