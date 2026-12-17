package suite

import (
	"os"
	"testing"

	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
)

func TestConformanceSuite(t *testing.T) {
	// Runner fixtures need a fresh Ginkgo tree, without implementation specs.
	if os.Getenv("KDEN_CONFORMANCE_FRAMEWORK_FIXTURE") != "" {
		runFrameworkFixture(t)
		return
	}
	if os.Getenv("KDEN_CONFORMANCE_REGISTRY_FIXTURE") != "" {
		runRegistryFixture(t)
		return
	}
	if os.Getenv("KDEN_CONFORMANCE_TARGET_FIXTURE") != "" {
		runDeploymentTargetFixture(t)
		return
	}
	gomega.RegisterFailHandler(ginkgo.Fail)
	registerFrameworkImplementationSpecs()
	registerRegistryImplementationSpecs()
	registerRunImplementationSpecs()
	registerDeploymentTargetImplementationSpecs()
	registerArtifactSetupImplementationSpecs()
	registerArtifactRegistryImplementationSpecs()
	registerLifecycleTimingImplementationSpecs()
	ginkgo.RunSpecs(t, "Conformance runner implementation")
}
