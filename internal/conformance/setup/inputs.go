// Package setup discovers and validates read-only fixtures in a preset namespace.
package setup

import (
	"context"
	"fmt"
	"strings"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"oras.land/oras-go/v2/registry"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ConformanceAnnotation identifies the two baseline resources in a preset.
const ConformanceAnnotation = "konfidence.cloud/conformance"

// Options selects the cluster and the namespace containing the source fixtures.
type Options struct {
	Kubeconfig      string
	PresetNamespace string
}

// Inputs holds a snapshot of the preset. It contains secrets and must not be logged.
// Callers must copy these source objects before modifying or creating resources.
type Inputs struct {
	Cluster           *rest.Config
	PresetNamespace   string
	ArtifactReference registry.Reference
	DeploymentTarget  *konfidence.DeploymentTarget
	Secrets           []corev1.Secret
	ConfigMaps        []corev1.ConfigMap
}

// Load validates CLI inputs, loads the kubeconfig, and reads the preset without
// creating or modifying any cluster resources.
func Load(ctx context.Context, options Options) (*Inputs, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(validation.IsDNS1123Label(options.PresetNamespace)) != 0 {
		return nil, fmt.Errorf("preset-namespace must be a valid Kubernetes namespace name")
	}
	config, err := loadKubeconfig(options.Kubeconfig)
	if err != nil {
		return nil, err
	}
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		return nil, err
	}
	if err := konfidence.AddToScheme(scheme); err != nil {
		return nil, err
	}
	k8sClient, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("cannot initialize Kubernetes client for preset discovery")
	}
	inputs, err := loadPreset(ctx, k8sClient, options.PresetNamespace)
	if err != nil {
		return nil, err
	}
	inputs.Cluster = config
	return inputs, nil
}

func loadKubeconfig(path string) (*rest.Config, error) {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	rules.ExplicitPath = path
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, &clientcmd.ConfigOverrides{}).ClientConfig()
	if err != nil {
		// Parser errors can include credentials from the kubeconfig.
		return nil, fmt.Errorf("cannot load Kubernetes client configuration; check kubeconfig and its current-context")
	}
	return config, nil
}

func loadPreset(ctx context.Context, reader client.Reader, namespace string) (*Inputs, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := reader.Get(ctx, client.ObjectKey{Name: namespace}, &corev1.Namespace{}); err != nil {
		return nil, presetReadError(ctx, "cannot read preset namespace; check its name and Kubernetes permissions")
	}
	configMaps := &corev1.ConfigMapList{}
	if err := reader.List(ctx, configMaps, client.InNamespace(namespace)); err != nil {
		return nil, presetReadError(ctx, "cannot read ConfigMaps in preset namespace")
	}
	var artifact *corev1.ConfigMap
	count := 0
	for i := range configMaps.Items {
		if configMaps.Items[i].Annotations[ConformanceAnnotation] == "artifact" {
			artifact = &configMaps.Items[i]
			count++
		}
	}
	if count != 1 {
		return nil, fmt.Errorf("preset namespace must contain exactly one ConfigMap annotated %s: artifact; found %d",
			ConformanceAnnotation, count)
	}
	ref, err := registry.ParseReference(strings.TrimSpace(artifact.Data["artifactReference"]))
	if err != nil || ref.Reference == "" {
		return nil, fmt.Errorf("artifact ConfigMap data.artifactReference must be an OCI image reference with a tag or digest")
	}
	targets := &konfidence.DeploymentTargetList{}
	if err := reader.List(ctx, targets, client.InNamespace(namespace)); err != nil {
		return nil, presetReadError(ctx, "cannot read DeploymentTargets; check matching Konfidence CRDs and Kubernetes permissions")
	}
	var target *konfidence.DeploymentTarget
	count = 0
	for i := range targets.Items {
		if targets.Items[i].Annotations[ConformanceAnnotation] == "deployment-target" {
			target = targets.Items[i].DeepCopy()
			count++
		}
	}
	if count != 1 {
		return nil, fmt.Errorf("preset namespace must contain exactly one DeploymentTarget annotated %s: deployment-target; found %d",
			ConformanceAnnotation, count)
	}
	if err := validateTarget(target.Spec); err != nil {
		return nil, err
	}
	secrets := &corev1.SecretList{}
	if err := reader.List(ctx, secrets, client.InNamespace(namespace)); err != nil {
		return nil, presetReadError(ctx, "cannot read Secrets in preset namespace")
	}
	if err := validateTargetReference(target.Spec.Parameters, secrets.Items, configMaps.Items); err != nil {
		return nil, err
	}
	return &Inputs{
		PresetNamespace: namespace, ArtifactReference: ref, DeploymentTarget: target,
		Secrets: secrets.Items, ConfigMaps: configMaps.Items,
	}, nil
}

func validateTarget(spec konfidence.DeploymentTargetSpec) error {
	if !spec.ArtifactType.Valid() {
		return fmt.Errorf("preset DeploymentTarget has an invalid artifactType")
	}
	if p := spec.Parameters; p != nil {
		if p.Kind == "" || len(p.Kind) > 63 || len(validation.IsDNS1123Subdomain(p.Name)) != 0 {
			return fmt.Errorf("preset DeploymentTarget parameters require a valid kind and name")
		}
		if p.APIGroup != "" && len(validation.IsDNS1123Subdomain(p.APIGroup)) != 0 {
			return fmt.Errorf("preset DeploymentTarget parameters have an invalid apiGroup")
		}
	}
	return nil
}

func validateTargetReference(p *konfidence.Parameters, secrets []corev1.Secret, configMaps []corev1.ConfigMap) error {
	if p == nil {
		return nil
	}
	if p.APIGroup == "" && p.Kind == "Secret" {
		for _, secret := range secrets {
			if secret.Name == p.Name {
				return nil
			}
		}
	} else if p.APIGroup == "" && p.Kind == "ConfigMap" {
		for _, configMap := range configMaps {
			if configMap.Name == p.Name {
				return nil
			}
		}
	} else {
		return fmt.Errorf("preset DeploymentTarget parameters must reference a core Secret or ConfigMap copied by the suite")
	}
	return fmt.Errorf("preset DeploymentTarget parameters reference missing %s %q", p.Kind, p.Name)
}

func presetReadError(ctx context.Context, message string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%s: %w", message, err)
	}
	// API response bodies can contain Secret contents.
	return fmt.Errorf("%s", message)
}
