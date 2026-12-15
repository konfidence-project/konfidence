package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/bridge"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/controlplane"
)

const (
	chartFile  = testdata + "/grafana-15.0.0.tgz"
	valuesFile = testdata + "/values.yaml"
)

// lockedImage is one image tag with the digest it had at the registry.
type lockedImage struct {
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Digest     string `json:"digest"`
	Size       uint64 `json:"size"`
	MediaType  string `json:"mediaType"`
}

// build plays the build worker: it reads the chart, the values, and the
// pinned images, and lets the control plane sign the release.
func build(ctx context.Context, cp *controlplane.ControlPlane) (*deployv1.Envelope, error) {
	chart, err := os.ReadFile(chartFile)
	if err != nil {
		return nil, fmt.Errorf("read chart: %w", err)
	}
	values, err := os.ReadFile(valuesFile)
	if err != nil {
		return nil, fmt.Errorf("read values: %w", err)
	}
	locked, err := lockedImages(ctx)
	if err != nil {
		return nil, err
	}
	return cp.Build(controlplane.BuildInput{
		OrganisationID: "org_7f3a", ProjectID: "prj_5b08", ApplicationID: "app_3e91",
		ReleaseNumber: 7, Commit: "a41f9c2",
		ChartName: "grafana", ChartVersion: "15.0.0",
		Chart: chart, Values: values, Images: locked,
	})
}

// lockedImages renders the chart to learn which images it needs (Q-207) and
// pins each one to the digest in images.json.
func lockedImages(ctx context.Context) ([]*deployv1.Image, error) {
	raw, err := os.ReadFile(testdata + "/images.json")
	if err != nil {
		return nil, fmt.Errorf("read image lock: %w", err)
	}
	var lock []lockedImage
	if err = json.Unmarshal(raw, &lock); err != nil {
		return nil, fmt.Errorf("parse image lock: %w", err)
	}
	pinned := map[string]*deployv1.Image{}
	for _, l := range lock {
		pinned[l.Repository+":"+l.Tag] = &deployv1.Image{
			Repository: l.Repository,
			Manifest: &deployv1.FileRef{
				Digest: l.Digest, Size: l.Size, MediaType: l.MediaType,
				Source: deployv1.FileSource_FILE_SOURCE_SOURCE_REGISTRY,
			},
		}
	}
	rendered, err := helmTemplate(ctx, bridge.Release{Name: "grafana", Namespace: "monitoring", ChartPath: chartFile, ValuesPath: valuesFile})
	if err != nil {
		return nil, err
	}
	return pinRendered(rendered, pinned)
}

func pinRendered(rendered []byte, pinned map[string]*deployv1.Image) ([]*deployv1.Image, error) {
	var images []*deployv1.Image
	seen := map[string]bool{}
	for _, match := range regexp.MustCompile(`(?m)^\s*image:\s*"?([^"\s]+)"?\s*$`).FindAllSubmatch(rendered, -1) {
		ref := string(match[1])
		if seen[ref] {
			continue
		}
		seen[ref] = true
		image, known := pinned[ref]
		if !known {
			return nil, fmt.Errorf("chart renders image %s, which images.json does not pin", ref)
		}
		images = append(images, image)
	}
	return images, nil
}

// helmTemplate is the engine of the sample: it renders and applies nothing.
func helmTemplate(ctx context.Context, r bridge.Release) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "helm", "template", r.Name, r.ChartPath, "--namespace", r.Namespace, "--values", r.ValuesPath)
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil, fmt.Errorf("helm template: %w: %s", err, exit.Stderr)
	}
	if err != nil {
		return nil, fmt.Errorf("helm template: %w", err)
	}
	return out, nil
}
