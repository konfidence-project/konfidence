package config

import (
	"github.com/spf13/cobra"

	"konfidence.cloud/cmd/konfidence/cmd/deps"
	"konfidence.cloud/internal/runtime"
)

func newValidateCommand(d deps.Deps) *cobra.Command {
	var configPath string
	c := &cobra.Command{
		Use:   "validate",
		Short: "Check the configuration file",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runtime.ValidateConfig(configPath, d.Registry)
		},
	}
	c.Flags().StringVar(&configPath, "config", "/etc/konfidence/config.yaml", "path of the configuration file")
	return c
}
