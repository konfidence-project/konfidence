// Package run provides the explicit conformance suite execution command.
package run

import (
	"fmt"

	"github.com/konfidence-project/konfidence/internal/conformance/setup"
	"github.com/konfidence-project/konfidence/internal/conformance/suite"
	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/util/runtime"
)

// NewRunCmd constructs the command that loads inputs and executes the suite.
func NewRunCmd() *cobra.Command {
	var options setup.Options
	suiteOptions := suite.DefaultOptions()
	command := &cobra.Command{
		Use:   "run",
		Short: "Execute the deployer conformance suite",
		Long:  "Execute the deployer conformance suite using the annotated resources in a preset namespace.",
		Args:  cobra.NoArgs,
		PreRunE: func(_ *cobra.Command, _ []string) error {
			return suiteOptions.Validate()
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			inputs, err := setup.Load(cmd.Context(), options)
			if err != nil {
				return fmt.Errorf("setup failed: %w", err)
			}
			result, err := suite.Run(cmd.Context(), inputs, suiteOptions)
			if result.ReportDir != "" {
				cmd.Printf("Reports: %s\n", result.ReportDir)
			}
			if err != nil {
				return fmt.Errorf("suite failed: %w", err)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(),
				"Executed %d conformance scenarios: %d passed, %d failed, %d skipped.\n",
				result.Executed, result.Passed, result.Failed, result.Skipped)
			if result.Executed == 0 {
				cmd.Println("No conformance checks were executed.")
			}
			return err
		},
	}
	flags := command.Flags()
	flags.StringVar(&suiteOptions.LabelFilter, "label-filter", "", "Ginkgo label expression selecting tests (e.g. '0026', '0026 || 0027', 'DeploymentTarget')")
	flags.StringVar(&suiteOptions.ReportDir, "report-dir", suiteOptions.ReportDir, "Directory for JUnit XML and Ginkgo JSON results")
	flags.DurationVar(&suiteOptions.Timeout, "timeout", suiteOptions.Timeout, "Overall timeout for each test, including setup (not the whole suite)")
	flags.DurationVar(&suiteOptions.CleanupTimeout, "cleanup-timeout", suiteOptions.CleanupTimeout, "Timeout for per-test artifact and namespace cleanup")
	flags.StringVar(&options.Kubeconfig, "kubeconfig", "", "Kubeconfig file (defaults to KUBECONFIG or ~/.kube/config)")
	flags.StringVar(&options.PresetNamespace, "preset-namespace", "", "Namespace containing the annotated conformance preset resources")
	// The flag is defined immediately above, so marking it required cannot fail.
	runtime.Must(command.MarkFlagRequired("preset-namespace"))
	return command
}
