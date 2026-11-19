package suite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	pkgocm "github.com/konfidence-project/konfidence/pkg/ocm/repository"
	"github.com/konfidence-project/konfidence/pkg/ocm/util"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"ocm.software/open-component-model/bindings/go/credentials"
	descruntime "ocm.software/open-component-model/bindings/go/descriptor/runtime"
	httpconfig "ocm.software/open-component-model/bindings/go/http/spec/config/v1alpha1"
	"ocm.software/open-component-model/bindings/go/oci/compref"
	"ocm.software/open-component-model/bindings/go/oci/repository/provider"
	"ocm.software/open-component-model/bindings/go/repository"
	ocmruntime "ocm.software/open-component-model/bindings/go/runtime"
)

const (
	artifactManifestType = "cloud.konfidence.artifact.manifest"
	taskManifestType     = "cloud.konfidence.artifact.task.manifest"
)

func createPresetArtifactDeployment(ctx context.Context, environment *Environment) *konfidence.ArtifactDeployment {
	ginkgo.GinkgoHelper()
	load := environment.artifactSpecLoader
	if load == nil {
		load = resolvePresetArtifact
	}
	spec, err := load(ctx, environment)
	gomega.Expect(err).To(gomega.Succeed())
	artifact := &konfidence.ArtifactDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "blocked-artifact", Namespace: environment.Namespace.Name},
		Spec:       spec,
	}
	if err := environment.Client.Create(ctx, artifact); err != nil {
		ginkgo.Fail("cannot create preset ArtifactDeployment")
	}
	return artifact
}

func resolvePresetArtifact(ctx context.Context, environment *Environment) (konfidence.ArtifactDeploymentSpec, error) {
	ref, err := compref.Parse(environment.Inputs.ArtifactReference.String(), compref.IgnoreSemverCompatibility())
	if err != nil {
		return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("cannot parse the preset artifact's OCM reference")
	}
	// Honor the same explicit local-registry HTTP opt-in as the shared OCM client.
	hosts := map[string]*httpconfig.HostConfig{}
	for host := range strings.SplitSeq(os.Getenv(pkgocm.PlainHTTPHostsEnv), ",") {
		if host = strings.TrimSpace(host); host != "" {
			hosts[host] = &httpconfig.HostConfig{PlainHTTP: new(true)}
		}
	}
	p := provider.NewComponentVersionRepositoryProvider(provider.WithHTTPConfig(&httpconfig.Config{Hosts: hosts}))
	identity, err := p.GetComponentVersionRepositoryCredentialConsumerIdentity(ctx, ref.Repository)
	if err != nil {
		return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("cannot identify preset artifact registry credentials")
	}
	var credential ocmruntime.Typed
	if environment.RegistryCredentials != nil {
		credential, err = environment.RegistryCredentials.Resolve(ctx, identity)
		if err != nil && !errors.Is(err, credentials.ErrNotFound) {
			return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("cannot resolve preset artifact registry credentials")
		}
	}
	repo, err := p.GetComponentVersionRepository(ctx, ref.Repository, credential)
	if err != nil {
		return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("cannot open the preset artifact repository")
	}
	var pin *descruntime.Digest
	if ref.Digest != "" {
		pin, err = repository.ParseDigestPin(ref.Digest)
		if err != nil {
			return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("cannot parse the preset artifact digest")
		}
	}
	repo, descriptor, err := repository.GetPinnedComponentVersion(ctx, repo, ref.Component, ref.Version, pin)
	if err != nil {
		return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("cannot fetch the preset artifact descriptor")
	}
	repositoryJSON, err := json.Marshal(ref.Repository)
	if err != nil {
		return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("cannot encode the preset artifact repository")
	}
	return buildArtifactDeploymentSpec(descriptor, repositoryJSON, environment.DeploymentTarget.Spec.ArtifactType,
		func(resource *descruntime.Resource) ([]byte, error) {
			b, err := repository.GetLocalResource(ctx, repo, ref.Component, ref.Version, resource)
			if err != nil {
				return nil, fmt.Errorf("cannot fetch a preset artifact manifest")
			}
			reader, err := b.ReadCloser()
			if err != nil {
				return nil, fmt.Errorf("cannot open a preset artifact manifest")
			}
			defer func() { _ = reader.Close() }()
			data, err := io.ReadAll(reader)
			if err != nil {
				return nil, fmt.Errorf("cannot read a preset artifact manifest")
			}
			return data, nil
		})
}

func buildArtifactDeploymentSpec(
	descriptor *descruntime.Descriptor, repositoryJSON []byte, expectedType konfidence.ArtifactType,
	readManifest func(*descruntime.Resource) ([]byte, error),
) (konfidence.ArtifactDeploymentSpec, error) {
	spec := konfidence.ArtifactDeploymentSpec{
		ArtifactType: expectedType, TaskManifests: []konfidence.TaskManifest{},
		Component: konfidence.OCMComponent{
			Name: descriptor.Component.Name, Version: descriptor.Component.Version,
			Repository: runtime.RawExtension{Raw: repositoryJSON},
		},
	}
	manifests := 0
	for i := range descriptor.Component.Resources {
		resource := &descriptor.Component.Resources[i]
		switch resource.Type {
		case taskManifestType:
			// Conformance samples must work without tasks.
			continue
		case artifactManifestType:
			data, err := readManifest(resource)
			if err != nil {
				return konfidence.ArtifactDeploymentSpec{}, err
			}
			manifests++
			var manifest struct {
				Type konfidence.ArtifactType `json:"type"`
			}
			if resource.Name != "konfidence-manifest" || util.UnmarshalManifest(data, &manifest) != nil || manifest.Type != expectedType {
				return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("preset artifact manifest must match the target's artifact type")
			}
		default:
			if resource.Access == nil {
				return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("preset artifact resource is missing an access specification")
			}
			content, err := json.Marshal(resource.Access)
			if err != nil {
				return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("cannot encode a preset artifact resource")
			}
			mapped := konfidence.OCMResource{Name: resource.Name, Type: resource.Type, Content: runtime.RawExtension{Raw: content}}
			for _, label := range resource.Labels {
				mapped.Labels = append(mapped.Labels, konfidence.OCMResourceLabel{
					Name: label.Name, Value: runtime.RawExtension{Raw: append([]byte(nil), label.Value...)},
					Signing: label.Signing, Version: label.Version,
				})
			}
			if resource.Digest != nil {
				mapped.Digest = &konfidence.OCMResourceDigest{
					HashAlgorithm: resource.Digest.HashAlgorithm, NormalisationAlgorithm: resource.Digest.NormalisationAlgorithm,
					Value: resource.Digest.Value,
				}
			}
			spec.Component.Resources = append(spec.Component.Resources, mapped)
		}
	}
	if manifests != 1 || spec.Component.Name == "" || spec.Component.Version == "" {
		return konfidence.ArtifactDeploymentSpec{}, fmt.Errorf("preset artifact must contain one konfidence-manifest and a component identity")
	}
	return spec, nil
}
