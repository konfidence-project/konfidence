package bridge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"google.golang.org/protobuf/proto"
	"gopkg.in/yaml.v3"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

// verifyRelease checks the release manifest and the chart signature (D-110).
// The sample handles a release with one chart.
func (b *Bridge) verifyRelease(slot *deployv1.SlotIntent, paths map[string]string) (*deployv1.ReleaseManifest, error) {
	env, err := readEnvelope(slot.GetFiles(), paths, seal.MediaManifest)
	if err != nil {
		return nil, err
	}
	manifest := &deployv1.ReleaseManifest{}
	if _, err := seal.Open(env, b.cfg.Bundle, seal.TypeReleaseManifest, manifest); err != nil {
		return nil, fmt.Errorf("release manifest: %w", err)
	}
	if seal.Digest(env.GetPayload()) != slot.GetReleaseManifestDigest() {
		return nil, errors.New("release manifest is not the one the intent names")
	}
	if len(manifest.GetCharts()) != 1 {
		return nil, fmt.Errorf("release has %d charts, the sample handles one", len(manifest.GetCharts()))
	}
	if err := checkListed(slot, manifest); err != nil {
		return nil, err
	}
	return manifest, b.checkChartSignature(slot, paths, manifest.GetCharts()[0])
}

// checkListed makes sure the intent names every file of the manifest.
func checkListed(slot *deployv1.SlotIntent, manifest *deployv1.ReleaseManifest) error {
	listed := map[string]bool{}
	for _, ref := range slot.GetFiles() {
		listed[ref.GetDigest()] = true
	}
	chart := manifest.GetCharts()[0]
	wanted := []string{chart.GetFile().GetDigest(), chart.GetSignature().GetDigest(), manifest.GetValuesDigest()}
	for _, image := range manifest.GetImages() {
		wanted = append(wanted, image.GetManifest().GetDigest())
	}
	for _, digest := range wanted {
		if !listed[digest] {
			return fmt.Errorf("intent does not name %s of the release manifest", digest)
		}
	}
	if manifest.GetValuesDigest() != slot.GetValuesDigest() {
		return errors.New("intent names other values than the release manifest")
	}
	return nil
}

// checkChartSignature stands in for the check of the engine. The format of
// the real chart signature is open (Q-204).
func (b *Bridge) checkChartSignature(slot *deployv1.SlotIntent, paths map[string]string, chart *deployv1.Chart) error {
	env, err := readEnvelope(slot.GetFiles(), paths, seal.MediaChartSignature)
	if err != nil {
		return err
	}
	if _, err := seal.Verify(env, b.cfg.Bundle, seal.TypeChartSignature); err != nil {
		return fmt.Errorf("chart signature: %w", err)
	}
	if string(env.GetPayload()) != chart.GetFile().GetDigest() {
		return errors.New("chart signature covers another chart")
	}
	return nil
}

func readEnvelope(files []*deployv1.FileRef, paths map[string]string, mediaType string) (*deployv1.Envelope, error) {
	for _, ref := range files {
		if ref.GetMediaType() != mediaType {
			continue
		}
		data, err := os.ReadFile(paths[ref.GetDigest()])
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", mediaType, err)
		}
		env := &deployv1.Envelope{}
		if err := proto.Unmarshal(data, env); err != nil {
			return nil, fmt.Errorf("decode %s: %w", mediaType, err)
		}
		return env, nil
	}
	return nil, fmt.Errorf("intent names no file of type %s", mediaType)
}

// effectiveValues lays the landscape policy over the delivered values
// (D-077) and returns the digest and the path of the result.
func (b *Bridge) effectiveValues(slot *deployv1.SlotIntent, paths map[string]string) (digest, path string, err error) {
	delivered, err := os.ReadFile(paths[slot.GetValuesDigest()])
	if err != nil {
		return "", "", fmt.Errorf("read delivered values: %w", err)
	}
	merged, err := mergeValues(delivered, b.cfg.Policy)
	if err != nil {
		return "", "", err
	}
	path = filepath.Join(b.cfg.Dir, "values-"+slot.GetSlotId()+".yaml")
	if err := os.WriteFile(path, merged, 0o600); err != nil {
		return "", "", fmt.Errorf("keep effective values: %w", err)
	}
	return seal.Digest(merged), path, nil
}

func mergeValues(base, over []byte) ([]byte, error) {
	merged, top := map[string]any{}, map[string]any{}
	if err := yaml.Unmarshal(base, &merged); err != nil {
		return nil, fmt.Errorf("parse delivered values: %w", err)
	}
	if err := yaml.Unmarshal(over, &top); err != nil {
		return nil, fmt.Errorf("parse policy values: %w", err)
	}
	out, err := yaml.Marshal(overlay(merged, top))
	if err != nil {
		return nil, fmt.Errorf("encode effective values: %w", err)
	}
	return out, nil
}

// overlay merges maps key by key. Any other value of over replaces base.
func overlay(base, over map[string]any) map[string]any {
	for key, value := range over {
		baseMap, baseIsMap := base[key].(map[string]any)
		overMap, overIsMap := value.(map[string]any)
		if baseIsMap && overIsMap {
			base[key] = overlay(baseMap, overMap)
			continue
		}
		base[key] = value
	}
	return base
}
