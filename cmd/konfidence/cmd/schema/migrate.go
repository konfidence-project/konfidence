package schema

import (
	"github.com/spf13/cobra"

	"konfidence.cloud/cmd/konfidence/cmd/deps"
	"konfidence.cloud/controlplane/core"
)

func newMigrateCommand(_ deps.Deps) *cobra.Command {
	var configPath string
	c := &cobra.Command{
		Use:   "migrate",
		Short: "Change the database schema",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return core.MigrateSchema(cmd.Context(), configPath)
		},
	}
	c.Flags().StringVar(&configPath, "config", "/etc/konfidence/config.yaml", "path of the configuration file")
	return c
}
