package controller_test

import (
	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	testocm "github.com/konfidence-project/konfidence/pkg/testutil/ocm"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// A deployer may rely on spec.component.descriptor being there: the API server admits no ArtifactDeployment
// without one.
var _ = Describe("ArtifactDeployment component descriptor (API validation)", func() {
	const namespace = "ad-descriptor"

	BeforeEach(func() {
		err := k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}})
		if err != nil && !apierrors.IsAlreadyExists(err) {
			Expect(err).NotTo(HaveOccurred())
		}
	})

	newAD := func(name string, descriptor []byte) *konfidence.ArtifactDeployment {
		return &konfidence.ArtifactDeployment{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec: konfidence.ArtifactDeploymentSpec{
				ArtifactType:  konfidence.MustArtifactType("helm.konfidence.cloud"),
				TaskManifests: []konfidence.TaskManifest{},
				Component: konfidence.OCMComponent{
					Name:       "github.com/acme/svc",
					Version:    "1.0.0",
					Descriptor: runtime.RawExtension{Raw: descriptor},
				},
			},
		}
	}

	It("admits an ArtifactDeployment that carries a descriptor", func() {
		Expect(k8sClient.Create(ctx, newAD("with-descriptor", testocm.EncodedDescriptor("github.com/acme/svc", "1.0.0")))).To(Succeed())
	})

	DescribeTable("rejects an ArtifactDeployment whose descriptor is",
		func(name string, descriptor []byte) {
			err := k8sClient.Create(ctx, newAD(name, descriptor))

			Expect(apierrors.IsInvalid(err)).To(BeTrue(), "expected an Invalid error, got %v", err)
			Expect(err.Error()).To(ContainSubstring("spec.component.descriptor"))
		},
		Entry("null, which is what an unset field marshals to", "null-descriptor", nil),
		Entry("an empty object", "empty-descriptor", []byte(`{}`)),
		Entry("not an object", "scalar-descriptor", []byte(`"descriptor"`)),
	)

	DescribeTable("rejects an ArtifactDeployment that omits",
		func(name string, omit []string, field string) {
			object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(
				newAD(name, testocm.EncodedDescriptor("github.com/acme/svc", "1.0.0")))
			Expect(err).NotTo(HaveOccurred())
			unstructured.RemoveNestedField(object, omit...)
			ad := &unstructured.Unstructured{Object: object}
			ad.SetGroupVersionKind(konfidence.GroupVersion.WithKind(konfidence.ArtifactDeploymentKind))

			err = k8sClient.Create(ctx, ad)

			Expect(apierrors.IsInvalid(err)).To(BeTrue(), "expected an Invalid error, got %v", err)
			Expect(err.Error()).To(ContainSubstring(field))
		},
		Entry("the descriptor", "omitted-descriptor", []string{"spec", "component", "descriptor"}, "spec.component.descriptor"),
		Entry("the component", "omitted-component", []string{"spec", "component"}, "spec.component"),
	)
})
