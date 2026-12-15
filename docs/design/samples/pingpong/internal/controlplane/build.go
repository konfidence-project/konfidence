package controlplane

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

// BuildInput is what a build worker read from Git and from registries.
type BuildInput struct {
	OrganisationID string
	ProjectID      string
	ApplicationID  string
	ReleaseNumber  uint64
	Commit         string
	ChartName      string
	ChartVersion   string
	Chart          []byte
	Values         []byte
	Images         []*deployv1.Image
}

// Build stores the files of a release and signs its manifest (D-109).
// It returns the signed manifest.
func (c *ControlPlane) Build(in BuildInput) (*deployv1.Envelope, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	chart := c.put(in.Chart, seal.MediaChart)
	signature, err := c.putEnvelope(c.cfg.Bundle.SignBytes(seal.TypeChartSignature, []byte(chart.GetDigest())), seal.MediaChartSignature)
	if err != nil {
		return nil, err
	}
	values := c.put(in.Values, seal.MediaValues)
	manifest := newManifest(in, chart, signature, values)
	manifest.BuiltAt = timestamppb.New(c.cfg.Now())
	env, err := c.cfg.Bundle.Sign(seal.TypeReleaseManifest, manifest)
	if err != nil {
		return nil, err
	}
	signed, err := c.putEnvelope(env, seal.MediaManifest)
	if err != nil {
		return nil, err
	}
	files := []*deployv1.FileRef{signed, chart, signature, values}
	for _, image := range in.Images {
		files = append(files, image.GetManifest())
	}
	c.releases[seal.Digest(env.GetPayload())] = release{manifest: manifest, files: files}
	return env, nil
}

func newManifest(in BuildInput, chart, signature, values *deployv1.FileRef) *deployv1.ReleaseManifest {
	inputs := []string{in.Commit, chart.GetDigest(), values.GetDigest()}
	for _, image := range in.Images {
		inputs = append(inputs, image.GetManifest().GetDigest())
	}
	return &deployv1.ReleaseManifest{
		OrganisationId:    in.OrganisationID,
		ProjectId:         in.ProjectID,
		ApplicationId:     in.ApplicationID,
		ReleaseNumber:     in.ReleaseNumber,
		BuildInputsDigest: seal.Digest([]byte(strings.Join(inputs, "\n"))),
		Commit:            in.Commit,
		Charts: []*deployv1.Chart{{
			Name: in.ChartName, Version: in.ChartVersion, File: chart, Signature: signature,
		}},
		Images:       in.Images,
		ValuesDigest: values.GetDigest(),
	}
}

func (c *ControlPlane) put(data []byte, mediaType string) *deployv1.FileRef {
	digest := seal.Digest(data)
	c.files[digest] = data
	return &deployv1.FileRef{
		Digest:    digest,
		Size:      uint64(len(data)),
		MediaType: mediaType,
		Source:    deployv1.FileSource_FILE_SOURCE_BUNDLE_STORE,
	}
}

func (c *ControlPlane) putEnvelope(env *deployv1.Envelope, mediaType string) (*deployv1.FileRef, error) {
	data, err := proto.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", mediaType, err)
	}
	return c.put(data, mediaType), nil
}
