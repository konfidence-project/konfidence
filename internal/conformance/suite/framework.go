package suite

import (
	"context"
	"errors"
	"path/filepath"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/internal/conformance/setup"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/ginkgo/v2/types"
	"github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"ocm.software/open-component-model/bindings/go/credentials"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Report is the framework's complete record of a suite invocation.
type Report = types.Report

var errConformanceFailed = errors.New("conformance suite failed")

// Environment provides baseline inputs and isolated per-case resources to scenarios.
// It contains secrets and must not be serialized into test reports.
type Environment struct {
	Context context.Context
	Inputs  *setup.Inputs
	Client  client.Client
	// Namespace is assigned before each spec and cleared by its cleanup hook.
	Namespace *corev1.Namespace
	// DeploymentTarget is a fresh, uncreated preset copy after the framework's
	// BeforeEach. Scenarios may customize it in their own BeforeEach hooks.
	// The framework creates the resulting target in JustBeforeEach and clears
	// this field during cleanup. Never customize Inputs.DeploymentTarget instead.
	DeploymentTarget    *konfidence.DeploymentTarget
	RegistryCredentials credentials.Resolver
	options             Options
	artifactSpecLoader  func(context.Context, *Environment) (konfidence.ArtifactDeploymentSpec, error)
}

// frameworkTestingT adapts Ginkgo's failure notification to the CLI error path.
// Ginkgo handles assertion failures and panics inside specs.
type frameworkTestingT struct{}

func (frameworkTestingT) Fail() {}

func runFramework(environment *Environment, options Options, register func(*Environment)) (Result, error) {
	if err := environment.Context.Err(); err != nil {
		return Result{}, err
	}
	if err := options.validateFrameworkOptions(); err != nil {
		return Result{}, err
	}
	environment.options = options
	directory, err := filepath.Abs(options.ReportDir)
	if err != nil {
		return Result{}, err
	}
	gomega.RegisterFailHandler(ginkgo.Fail)
	ginkgo.BeforeEach(func() {
		gomega.Expect(environment.Context.Err()).To(gomega.Succeed(), "suite execution was canceled")
	})
	register(environment)
	var report Report
	ginkgo.ReportAfterSuite("Capture conformance results", func(completed ginkgo.Report) {
		report = completed
	})
	suiteConfig, reporterConfig := ginkgo.GinkgoConfiguration()
	suiteConfig.LabelFilter = options.LabelFilter
	reporterConfig.Verbose = true
	reporterConfig.JUnitReport = filepath.Join(directory, "junit.xml")
	reporterConfig.JSONReport = filepath.Join(directory, "report.json")
	passed := ginkgo.RunSpecs(frameworkTestingT{}, "Deployer conformance", suiteConfig, reporterConfig)
	specs := report.SpecReports.WithLeafNodeType(types.NodeTypeIt)
	result := Result{
		Passed:    specs.CountWithState(types.SpecStatePassed),
		Failed:    specs.CountWithState(types.SpecStateFailureStates),
		Skipped:   specs.CountWithState(types.SpecStateSkipped | types.SpecStatePending),
		ReportDir: directory,
	}
	result.Executed = result.Passed + result.Failed
	if !passed {
		return result, errConformanceFailed
	}
	return result, environment.Context.Err()
}
