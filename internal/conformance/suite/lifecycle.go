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

// registerLifecycle gives each spec independent copies of the preset resources.
// The preset namespace is read-only and never used for scenario execution.
func registerLifecycle(environment *Environment) {
	ginkgo.BeforeSuite(func() {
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
			if err := environment.Client.Delete(cleanupCtx, namespace); err != nil && !apierrors.IsNotFound(err) {
				ginkgo.Fail(fmt.Sprintf("cannot delete test-case namespace %q", namespace.Name))
			}
		}, ginkgo.NodeTimeout(30*time.Second))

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
		if err := environment.Client.Create(ctx, target); err != nil {
			ginkgo.Fail(fmt.Sprintf("cannot copy preset DeploymentTarget %q", target.Name))
		}
		environment.DeploymentTarget = target
	}, ginkgo.NodeTimeout(time.Minute))
}
