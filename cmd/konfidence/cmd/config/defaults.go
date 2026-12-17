package config

import (
	"github.com/spf13/cobra"

	"konfidence.cloud/cmd/konfidence/cmd/deps"
	"konfidence.cloud/internal/runtime"
)

func newDefaultsCommand(d deps.Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "defaults",
		Short: "Print every section of the configuration file with its defaults",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runtime.WriteDefaults(cmd.OutOrStdout(), d.Registry)
		},
	}
}
