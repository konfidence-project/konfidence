// Package schema holds the schema commands of konfidence.
package schema

import (
	"github.com/spf13/cobra"

	"konfidence.cloud/cmd/konfidence/cmd/deps"
)

// NewCommand builds the schema noun.
func NewCommand(d deps.Deps) *cobra.Command {
	c := &cobra.Command{
		Use:   "schema",
		Short: "Manage the database schema",
	}
	c.AddCommand(newMigrateCommand(d))
	return c
}
