// Package config holds the configuration commands of konfidence.
package config

import (
	"github.com/spf13/cobra"

	"konfidence.cloud/cmd/konfidence/cmd/deps"
)

// NewCommand builds the config noun.
func NewCommand(d deps.Deps) *cobra.Command {
	c := &cobra.Command{
		Use:   "config",
		Short: "Check and show the configuration file",
	}
	c.AddCommand(newValidateCommand(d), newDefaultsCommand(d))
	return c
}
