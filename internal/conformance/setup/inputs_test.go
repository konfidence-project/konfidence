package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func testScheme() *runtime.Scheme {
	GinkgoHelper()
	scheme := runtime.NewScheme()
	Expect(corev1.AddToScheme(scheme)).To(Succeed())
	Expect(konfidence.AddToScheme(scheme)).To(Succeed())
	return scheme
}

var _ = Describe("Preset discovery", func() {
	var (
		k8sClient client.Client
		artifact  *corev1.ConfigMap
		target    *konfidence.DeploymentTarget
	)
	const namespace = "preset"

	BeforeEach(func() {
		artifact = &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: "arbitrary-artifact-name", Namespace: namespace,
				Annotations: map[string]string{ConformanceAnnotation: "artifact"}},
			Data: map[string]string{"artifactReference": "registry.example.com/app:1.0.0"},
		}
		target = &konfidence.DeploymentTarget{
			ObjectMeta: metav1.ObjectMeta{Name: "arbitrary-target-name", Namespace: namespace,
				Annotations: map[string]string{ConformanceAnnotation: "deployment-target"}},
			Spec: konfidence.DeploymentTargetSpec{ArtifactType: "app.example.com"},
		}
		k8sClient = fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}, artifact, target,
			&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "credentials", Namespace: namespace},
				Data: map[string][]byte{"token": []byte("sensitive-password")}},
			&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "settings", Namespace: namespace},
				Data: map[string]string{"setting": "value"}},
		).Build()
	})

	It("selects resources by annotation and includes every Secret and ConfigMap", func() {
		inputs, err := loadPreset(context.Background(), k8sClient, namespace)
		Expect(err).NotTo(HaveOccurred())
		Expect(inputs.PresetNamespace).To(Equal(namespace))
		Expect(inputs.ArtifactReference.String()).To(Equal("registry.example.com/app:1.0.0"))
		Expect(inputs.DeploymentTarget.Name).To(Equal(target.Name))
		Expect(inputs.Secrets).To(HaveLen(1))
		Expect(inputs.Secrets[0].Data["token"]).To(Equal([]byte("sensitive-password")))
		Expect(inputs.ConfigMaps).To(HaveLen(2))
	})

	It("does not discover resources outside the selected namespace", func() {
		otherArtifact := artifact.DeepCopy()
		otherArtifact.Namespace = "other"
		otherArtifact.ResourceVersion = ""
		otherTarget := target.DeepCopy()
		otherTarget.Namespace = "other"
		otherTarget.ResourceVersion = ""
		Expect(k8sClient.Create(context.Background(), otherArtifact)).To(Succeed())
		Expect(k8sClient.Create(context.Background(), otherTarget)).To(Succeed())
		Expect(k8sClient.Create(context.Background(), &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "other-secret", Namespace: "other"},
		})).To(Succeed())
		inputs, err := loadPreset(context.Background(), k8sClient, namespace)
		Expect(err).NotTo(HaveOccurred())
		Expect(inputs.ConfigMaps).To(HaveLen(2))
		Expect(inputs.Secrets).To(HaveLen(1))
	})

	It("preserves source resources and returns an independent snapshot", func() {
		target.Finalizers = []string{"example.com/protect"}
		target.Status.Controller = "original-controller"
		Expect(k8sClient.Update(context.Background(), target)).To(Succeed())
		inputs, err := loadPreset(context.Background(), k8sClient, namespace)
		Expect(err).NotTo(HaveOccurred())
		inputs.DeploymentTarget.Spec.ArtifactType = "different.example.com"
		inputs.DeploymentTarget.Annotations["extra"] = "local-change"
		current := &konfidence.DeploymentTarget{}
		Expect(k8sClient.Get(context.Background(), client.ObjectKeyFromObject(target), current)).To(Succeed())
		Expect(current.Spec).To(Equal(target.Spec))
		Expect(current.Annotations).To(Equal(target.Annotations))
		Expect(current.Finalizers).To(Equal(target.Finalizers))
	})

	DescribeTable("rejects missing or invalid baselines",
		func(change func(), message string) {
			change()
			_, err := loadPreset(context.Background(), k8sClient, namespace)
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
		Entry("missing artifact", func() { Expect(k8sClient.Delete(context.Background(), artifact)).To(Succeed()) }, "exactly one ConfigMap"),
		Entry("label instead of annotation", func() {
			artifact.Labels = artifact.Annotations
			artifact.Annotations = nil
			Expect(k8sClient.Update(context.Background(), artifact)).To(Succeed())
		}, "exactly one ConfigMap"),
		Entry("ambiguous artifacts", func() {
			duplicate := artifact.DeepCopy()
			duplicate.Name = "duplicate"
			duplicate.ResourceVersion = ""
			Expect(k8sClient.Create(context.Background(), duplicate)).To(Succeed())
		}, "found 2"),
		Entry("missing target", func() { Expect(k8sClient.Delete(context.Background(), target)).To(Succeed()) }, "exactly one DeploymentTarget"),
		Entry("ambiguous targets", func() {
			duplicate := target.DeepCopy()
			duplicate.Name = "duplicate"
			duplicate.ResourceVersion = ""
			Expect(k8sClient.Create(context.Background(), duplicate)).To(Succeed())
		}, "found 2"),
		Entry("missing artifact reference", func() {
			artifact.Data = nil
			Expect(k8sClient.Update(context.Background(), artifact)).To(Succeed())
		}, "data.artifactReference"),
		Entry("invalid artifact reference", func() {
			artifact.Data["artifactReference"] = "not a valid reference"
			Expect(k8sClient.Update(context.Background(), artifact)).To(Succeed())
		}, "data.artifactReference"),
		Entry("untagged artifact", func() {
			artifact.Data["artifactReference"] = "registry.example.com/app"
			Expect(k8sClient.Update(context.Background(), artifact)).To(Succeed())
		}, "tag or digest"),
		Entry("invalid artifact type", func() {
			target.Spec.ArtifactType = "invalid"
			Expect(k8sClient.Update(context.Background(), target)).To(Succeed())
		}, "artifactType"),
		Entry("invalid parameters", func() {
			target.Spec.Parameters = &konfidence.Parameters{}
			Expect(k8sClient.Update(context.Background(), target)).To(Succeed())
		}, "parameters"),
		Entry("missing referenced Secret", func() {
			target.Spec.Parameters = &konfidence.Parameters{Kind: "Secret", Name: "missing"}
			Expect(k8sClient.Update(context.Background(), target)).To(Succeed())
		}, "missing Secret"),
		Entry("missing referenced ConfigMap", func() {
			target.Spec.Parameters = &konfidence.Parameters{Kind: "ConfigMap", Name: "missing"}
			Expect(k8sClient.Update(context.Background(), target)).To(Succeed())
		}, "missing ConfigMap"),
	)

	DescribeTable("accepts existing target references", func(kind, name string) {
		target.Spec.Parameters = &konfidence.Parameters{Kind: kind, Name: name}
		Expect(k8sClient.Update(context.Background(), target)).To(Succeed())
		_, err := loadPreset(context.Background(), k8sClient, namespace)
		Expect(err).NotTo(HaveOccurred())
	}, Entry("Secret", "Secret", "credentials"), Entry("ConfigMap", "ConfigMap", "settings"))

	It("accepts digest references", func() {
		artifact.Data["artifactReference"] = "registry.example.com/app@sha256:" + strings.Repeat("a", 64)
		Expect(k8sClient.Update(context.Background(), artifact)).To(Succeed())
		_, err := loadPreset(context.Background(), k8sClient, namespace)
		Expect(err).NotTo(HaveOccurred())
	})

	It("reports a missing preset namespace", func() {
		_, err := loadPreset(context.Background(), k8sClient, "missing")
		Expect(err).To(MatchError(ContainSubstring("preset namespace")))
	})

	It("honors cancellation", func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := loadPreset(ctx, k8sClient, namespace)
		Expect(err).To(MatchError(context.Canceled))
	})

	DescribeTable("sanitizes Kubernetes read errors", func(kind string) {
		failing := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}, artifact, target,
		).WithInterceptorFuncs(interceptor.Funcs{
			List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				matches := false
				switch list.(type) {
				case *corev1.ConfigMapList:
					matches = kind == "ConfigMap"
				case *konfidence.DeploymentTargetList:
					matches = kind == "DeploymentTarget"
				case *corev1.SecretList:
					matches = kind == "Secret"
				}
				if matches {
					return errors.New("sensitive-api-response")
				}
				return c.List(ctx, list, opts...)
			},
		}).Build()
		_, err := loadPreset(context.Background(), failing, namespace)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).NotTo(ContainSubstring("sensitive"))
	}, Entry("ConfigMaps", "ConfigMap"), Entry("DeploymentTargets", "DeploymentTarget"), Entry("Secrets", "Secret"))
})

var _ = Describe("CLI input and kubeconfig validation", func() {
	It("rejects invalid namespace names before contacting the cluster", func() {
		for _, name := range []string{"", "INVALID", "has spaces", "contains/slash"} {
			_, err := Load(context.Background(), Options{PresetNamespace: name})
			Expect(err).To(MatchError(ContainSubstring("preset-namespace")))
		}
	})

	It("loads the default kubeconfig selection and preserves credentials", func() {
		path := filepath.Join(GinkgoT().TempDir(), "kubeconfig")
		Expect(os.WriteFile(path, []byte(`
apiVersion: v1
kind: Config
clusters:
- name: test
  cluster:
    server: https://127.0.0.1:1
contexts:
- name: test
  context:
    cluster: test
    user: test
current-context: test
users:
- name: test
  user:
    token: sensitive-token
`), 0600)).To(Succeed())
		GinkgoT().Setenv("KUBECONFIG", path)
		config, err := loadKubeconfig("")
		Expect(err).NotTo(HaveOccurred())
		Expect(config.Host).To(Equal("https://127.0.0.1:1"))
		Expect(config.BearerToken).To(Equal("sensitive-token"))
	})

	It("rejects an explicit missing kubeconfig", func() {
		_, err := Load(context.Background(), Options{PresetNamespace: "preset", Kubeconfig: filepath.Join(GinkgoT().TempDir(), "missing")})
		Expect(err).To(MatchError(ContainSubstring("Kubernetes client configuration")))
	})
})
