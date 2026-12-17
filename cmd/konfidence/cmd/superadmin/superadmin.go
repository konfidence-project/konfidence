// Package superadmin holds the superadmin commands of konfidence.
package superadmin

import (
	"github.com/spf13/cobra"

	"konfidence.cloud/cmd/konfidence/cmd/deps"
)

// NewCommand builds the superadmin noun.
func NewCommand(d deps.Deps) *cobra.Command {
	c := &cobra.Command{
		Use:   "superadmin",
		Short: "Manage the superadmins of the control plane",
	}
	c.AddCommand(newInviteCommand(d), newResetCommand(d))
	return c
}
