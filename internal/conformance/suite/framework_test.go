package suite

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/konfidence-project/konfidence/internal/conformance/setup"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/ginkgo/v2/reporters"
	"github.com/onsi/ginkgo/v2/types"
	"github.com/onsi/gomega"
)

const (
	fixtureFailure        = "failure"
	fixturePanic          = "panic"
	fixtureSetupFailure   = "setup-failure"
	fixtureCleanupFailure = "cleanup-failure"
	fixtureTimeout        = "timeout"
)

// runFrameworkFixture exercises the real runner in an isolated process.
func runFrameworkFixture(t *testing.T) {
	g := gomega.NewWithT(t)
	fixture := os.Getenv("KDEN_CONFORMANCE_FRAMEWORK_FIXTURE")
	options := DefaultOptions()
	options.ReportDir = os.Getenv("KDEN_CONFORMANCE_FIXTURE_REPORT_DIR")
	var result Result
	var runErr error
	if strings.HasPrefix(fixture, "filter:") {
		options.LabelFilter = strings.TrimPrefix(fixture, "filter:")
		result, runErr = runFramework(&Environment{Context: context.Background()}, options, func(*Environment) {
			ginkgo.Describe("Target checks", ginkgo.Label("DeploymentTarget"), func() {
				ginkgo.It("first target check", ginkgo.Label("0026"), func() {})
				ginkgo.It("second target check", ginkgo.Label("0027"), func() {})
			})
			ginkgo.It("another resource check", ginkgo.Label("OtherResource"), func() {})
		})
	} else if fixture == registryEmptySuite {
		// An empty framework tree is independent of the real scenario registry,
		// which now contains DeploymentTarget checks.
		result, runErr = runFramework(&Environment{Context: context.Background(), Inputs: &setup.Inputs{}}, options,
			func(environment *Environment) { registerLifecycle(environment) })
	} else {
		result, runErr = runFramework(&Environment{Context: context.Background()}, options, func(*Environment) {
			if fixture == fixtureSetupFailure {
				ginkgo.BeforeSuite(func() {
					gomega.Expect(false).To(gomega.BeTrue(), "fixture setup failed")
				})
			}
			if fixture == fixtureCleanupFailure {
				ginkgo.AfterSuite(func() {
					gomega.Expect(false).To(gomega.BeTrue(), "fixture cleanup failed")
				})
			}
			specTimeout := 5 * time.Second
			if fixture == fixtureTimeout {
				specTimeout = 50 * time.Millisecond
			}
			ginkgo.Describe("Fixture deployer", func() {
				ginkgo.It("checks the contract", func(ctx ginkgo.SpecContext) {
					switch fixture {
					case fixtureFailure:
						gomega.Expect("actual").To(gomega.Equal("expected"))
					case fixturePanic:
						panic("fixture panic")
					case "skipped":
						ginkgo.Skip("fixture is not applicable")
					case fixtureTimeout:
						<-ctx.Done()
					default:
						gomega.Expect(1 + 1).To(gomega.Equal(2))
					}
				}, ginkgo.SpecTimeout(specTimeout))
			})
		})
	}
	data, err := json.Marshal(result)
	g.Expect(err).NotTo(gomega.HaveOccurred())
	g.Expect(os.WriteFile(filepath.Join(result.ReportDir, "result.json"), data, 0600)).To(gomega.Succeed())
	g.Expect(runErr).NotTo(gomega.HaveOccurred())
}

func fixtureCommand(variable, fixture, directory string) *exec.Cmd {
	ginkgo.GinkgoHelper()
	executable, err := os.Executable()
	gomega.Expect(err).NotTo(gomega.HaveOccurred())
	command := exec.Command(executable, "-test.run=^TestConformanceSuite$")
	command.Env = append(os.Environ(), variable+"="+fixture, "KDEN_CONFORMANCE_FIXTURE_REPORT_DIR="+directory)
	return command
}

func registerFrameworkImplementationSpecs() {
	ginkgo.Describe("Framework reports", func() {
		ginkgo.DescribeTable("selects specs using native label expressions", func(filter string, expected int) {
			directory := ginkgo.GinkgoT().TempDir()
			output, err := fixtureCommand("KDEN_CONFORMANCE_FRAMEWORK_FIXTURE", "filter:"+filter, directory).CombinedOutput()
			gomega.Expect(err).NotTo(gomega.HaveOccurred(), string(output))
			var result Result
			readJSON(filepath.Join(directory, "result.json"), &result)
			gomega.Expect(result.Executed).To(gomega.Equal(expected))
			gomega.Expect(result.Passed).To(gomega.Equal(expected))
			gomega.Expect(result.Failed).To(gomega.BeZero())
		},
			ginkgo.Entry("all specs by default", "", 3),
			ginkgo.Entry("one keyword", "0026", 1),
			ginkgo.Entry("a set of keywords", "0026 || 0027", 2),
			ginkgo.Entry("an inherited resource label", "DeploymentTarget", 2),
			ginkgo.Entry("group with an exclusion", "DeploymentTarget && !0026", 1),
			ginkgo.Entry("no matching labels", "unknown", 0),
		)

		ginkgo.It("reports native JUnit write failures", func() {
			directory := ginkgo.GinkgoT().TempDir()
			gomega.Expect(os.Mkdir(filepath.Join(directory, "junit.xml"), 0700)).To(gomega.Succeed())
			output, err := fixtureCommand("KDEN_CONFORMANCE_FRAMEWORK_FIXTURE", "success", directory).CombinedOutput()
			gomega.Expect(err).To(gomega.HaveOccurred(), string(output))
			gomega.Expect(string(output)).To(gomega.ContainSubstring("Failed to generate JUnit report"))
		})

		ginkgo.DescribeTable("records framework outcomes",
			func(fixture string, shouldFail bool) {
				directory := ginkgo.GinkgoT().TempDir()
				output, err := fixtureCommand("KDEN_CONFORMANCE_FRAMEWORK_FIXTURE", fixture, directory).CombinedOutput()
				if shouldFail {
					gomega.Expect(err).To(gomega.HaveOccurred(), string(output))
				} else {
					gomega.Expect(err).NotTo(gomega.HaveOccurred(), string(output))
				}
				var reports []Report
				readJSON(filepath.Join(directory, "report.json"), &reports)
				gomega.Expect(reports).To(gomega.HaveLen(1))
				gomega.Expect(reports[0].SuiteSucceeded).To(gomega.Equal(!shouldFail))
				var result Result
				readJSON(filepath.Join(directory, "result.json"), &result)
				switch fixture {
				case "success":
					gomega.Expect(string(output)).To(gomega.ContainSubstring("checks the contract"))
					gomega.Expect(result.Executed).To(gomega.Equal(1))
					gomega.Expect(result.Passed).To(gomega.Equal(1))
					gomega.Expect(result.Failed).To(gomega.BeZero())
				case fixtureFailure, fixturePanic, fixtureTimeout:
					gomega.Expect(result.Executed).To(gomega.Equal(1))
					gomega.Expect(result.Failed).To(gomega.Equal(1))
				case "skipped":
					gomega.Expect(result.Executed).To(gomega.BeZero())
					gomega.Expect(result.Skipped).To(gomega.Equal(1))
				case registryEmptySuite:
					gomega.Expect(result.Executed).To(gomega.BeZero())
					gomega.Expect(reports[0].PreRunStats.TotalSpecs).To(gomega.BeZero())
				case fixtureSetupFailure:
					gomega.Expect(reports[0].SpecReports.WithLeafNodeType(types.NodeTypeBeforeSuite).
						CountWithState(types.SpecStateFailed)).To(gomega.Equal(1))
				case fixtureCleanupFailure:
					gomega.Expect(reports[0].SpecReports.WithLeafNodeType(types.NodeTypeAfterSuite).
						CountWithState(types.SpecStateFailed)).To(gomega.Equal(1))
				}
				data, err := os.ReadFile(filepath.Join(directory, "junit.xml"))
				gomega.Expect(err).NotTo(gomega.HaveOccurred())
				var junit reporters.JUnitTestSuites
				gomega.Expect(xml.Unmarshal(data, &junit)).To(gomega.Succeed())
				gomega.Expect(junit.TestSuites).To(gomega.HaveLen(1))
				if shouldFail {
					gomega.Expect(junit.Failures + junit.Errors).To(gomega.BeNumerically(">", 0))
				} else {
					gomega.Expect(junit.Failures + junit.Errors).To(gomega.BeZero())
				}
			},
			ginkgo.Entry("passing checks", "success", false),
			ginkgo.Entry("assertion failures", fixtureFailure, true),
			ginkgo.Entry("panics", fixturePanic, true),
			ginkgo.Entry("skipped checks", "skipped", false),
			ginkgo.Entry("setup failures", fixtureSetupFailure, true),
			ginkgo.Entry("cleanup failures", fixtureCleanupFailure, true),
			ginkgo.Entry("timeouts", fixtureTimeout, true),
			ginkgo.Entry("empty suites", registryEmptySuite, false),
		)
	})
}

func readJSON(path string, value any) {
	ginkgo.GinkgoHelper()
	data, err := os.ReadFile(path)
	gomega.Expect(err).NotTo(gomega.HaveOccurred())
	gomega.Expect(json.Unmarshal(data, value)).To(gomega.Succeed())
}
