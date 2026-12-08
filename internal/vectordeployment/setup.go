package vectordeployment

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/go-logr/logr"
	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	pkgctrl "github.com/konfidence-project/konfidence/pkg/controller"
	"github.com/konfidence-project/konfidence/pkg/observability"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/konfidence-project/konfidence/internal/vectordeployment/internal/controller"
	"github.com/konfidence-project/konfidence/internal/vectordeployment/internal/ocm"
	pkgcredentials "github.com/konfidence-project/konfidence/pkg/ocm/credentials"
	"github.com/konfidence-project/konfidence/pkg/ocm/crypto"
	"github.com/konfidence-project/konfidence/pkg/operator"
)

const OperatorFlagName = "VectorDeployment"

const (
	MaxArtifactManifestDownloadsPerVectorDeploymentEnv = "KONFIDENCE_MAX_ARTIFACT_MANIFEST_DOWNLOADS_PER_VECTOR_DEPLOYMENT"
	MaxGlobalArtifactManifestDownloadsEnv              = "KONFIDENCE_MAX_GLOBAL_ARTIFACT_MANIFEST_DOWNLOADS"
)

// Domain wires the vector deployment controllers into the operator's --controllers flag.
func Domain() operator.Domain {
	return operator.Domain{
		Name:        OperatorFlagName,
		Controllers: "VectorDeployment",
		Setup: func(ctx context.Context, deps operator.Deps) error {
			return SetupControllers(ctx, deps.Mgr, deps.Logger, Options{
				Verifier: deps.Verifier,
				Metrics:  deps.Metrics,
			}, deps.ExcludedNamespaces)
		},
	}
}

// Options configures the vector deployment controllers.
type Options struct {
	// Verifier is the shared process-wide OCM verifier. Required; usually from operator.Deps.Verifier.
	Verifier crypto.Verifier

	Metrics *observability.Metrics

	// MaxArtifactManifestDownloadsPerVectorDeployment is the maximum number of parallel artifact manifest downloads per vector deployment.
	MaxArtifactManifestDownloadsPerVectorDeployment int

	// MaxGlobalArtifactManifestDownloads is the maximum number of parallel artifact manifest downloads across all vector deployments per controller.
	MaxGlobalArtifactManifestDownloads int
}

// SetupControllers registers all vector deployment controllers with the given manager.
func SetupControllers(ctx context.Context, mgr manager.Manager, logger logr.Logger, opts Options, excludedNamespaces pkgctrl.NamespaceExclusions) error {
	if opts.Verifier == nil {
		return fmt.Errorf("setup: Verifier is required; usually from operator.Deps.Verifier")
	}

	manifestDownloadsPerDeployment, err := parseManifestDownloadLimit(
		opts.MaxArtifactManifestDownloadsPerVectorDeployment,
		MaxArtifactManifestDownloadsPerVectorDeploymentEnv,
		controller.DefaultArtifactManifestDownloadsPerVectorDeployment,
	)
	if err != nil {
		return err
	}

	globalManifestDownloads, err := parseManifestDownloadLimit(
		opts.MaxGlobalArtifactManifestDownloads,
		MaxGlobalArtifactManifestDownloadsEnv,
		controller.DefaultGlobalArtifactManifestDownloads,
	)
	if err != nil {
		return err
	}

	verifier := opts.Verifier
	metrics := opts.Metrics

	if err := (&controller.VectorDeploymentReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Recorder: mgr.GetEventRecorder(controller.VectorDeploymentControllerName),
		Metrics:  metrics,
		PerProjectAdapter: func(ctx context.Context, projectName, projectNamespace string, cfg *konfidence.OCMCryptoConfig) (controller.VectorOcmPort, error) {
			resolver, err := pkgcredentials.ResolverFromOCMCryptoConfig(ctx, mgr.GetClient(), projectNamespace, cfg)
			if err != nil {
				return nil, fmt.Errorf("resolve credentials for project %q: %w", projectName, err)
			}
			verifyVectorSpecs := crypto.SpecsFromSignatures(cfg.VectorVerificationSpecs())
			verifyArtifactSpecs := crypto.SpecsFromSignatures(cfg.ArtifactVerificationSpecs())
			return ocm.NewAdapter(ctx, resolver, verifier, verifyVectorSpecs, verifyArtifactSpecs, metrics)
		},
		MaxArtifactManifestDownloadsPerDeployment: manifestDownloadsPerDeployment,
		MaxGlobalArtifactManifestDownloads:        globalManifestDownloads,
	}).SetupWithManager(mgr, "vectordeployment", excludedNamespaces); err != nil {
		logger.Error(err, "unable to create controller", "controller", "VectorDeployment")
		return err
	}

	logger.Info("configured artifact manifest downloads",
		"manifestDownloadsPerDeployment", manifestDownloadsPerDeployment,
		"globalManifestDownloads", globalManifestDownloads,
	)

	return nil
}

func parseManifestDownloadLimit(option int, envVar string, fallback int) (int, error) {
	value := option
	if value == 0 {
		raw := strings.TrimSpace(os.Getenv(envVar))
		if raw == "" {
			value = fallback
		} else {
			parsed, err := strconv.Atoi(raw)
			if err != nil {
				return 0, fmt.Errorf("%s must be an integer: %w", envVar, err)
			}
			value = parsed
		}
	}

	if value < 1 || value > controller.MaxParallelArtifactManifestDownloads {
		return 0, fmt.Errorf("%s must be between 1 and %d, got %d", envVar, controller.MaxParallelArtifactManifestDownloads, value)
	}

	return value, nil
}
