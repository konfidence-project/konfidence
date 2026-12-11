package cmd

import (
	"os"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestConformanceCommands(t *testing.T) {
	if os.Getenv("KDEN_CONFORMANCE_COMMAND_FIXTURE") != "" {
		runEmptySuiteFixture(t)
		return
	}
	RegisterFailHandler(Fail)
	registerCommandImplementationSpecs()
	RunSpecs(t, "Conformance command implementation")
}
