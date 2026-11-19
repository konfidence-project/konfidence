package suite

import (
	"bytes"
	"context"
	"fmt"
	"maps"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// fixtureMetadata keeps fixture identity and user metadata, but never carries
// source ownership, finalizers, status-related metadata or cluster-assigned IDs.
func fixtureMetadata(source metav1.ObjectMeta, namespace string) metav1.ObjectMeta {
	return metav1.ObjectMeta{
		Name: source.Name, Namespace: namespace,
		Labels: maps.Clone(source.Labels), Annotations: maps.Clone(source.Annotations),
	}
}

func createConfigMapCopy(ctx context.Context, k8sClient client.Client, desired *corev1.ConfigMap) error {
	if err := k8sClient.Create(ctx, desired); !apierrors.IsAlreadyExists(err) {
		return err
	}
	// Namespace controllers can create kube-root-ca.crt before the fixture copy.
	// Accept identical contents without overwriting controller-owned metadata.
	existing := &corev1.ConfigMap{}
	if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(desired), existing); err != nil {
		return err
	}
	existingImmutable := existing.Immutable != nil && *existing.Immutable
	desiredImmutable := desired.Immutable != nil && *desired.Immutable
	if maps.Equal(existing.Data, desired.Data) && maps.EqualFunc(existing.BinaryData, desired.BinaryData, bytes.Equal) &&
		existingImmutable == desiredImmutable {
		return nil
	}
	return fmt.Errorf("a ConfigMap with different contents already exists in the test namespace")
}
