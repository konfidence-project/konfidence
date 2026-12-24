// Package cmd wires the command tree of konfidence.
package cmd

import (
	"github.com/spf13/cobra"

	"konfidence.cloud/cmd/konfidence/cmd/config"
	"konfidence.cloud/cmd/konfidence/cmd/deps"
	"konfidence.cloud/cmd/konfidence/cmd/schema"
	"konfidence.cloud/cmd/konfidence/cmd/superadmin"
)

// Deps carries what the commands of konfidence need from the outside.
type Deps = deps.Deps

// NewCommand builds the root command of konfidence.
func NewCommand(d Deps) *cobra.Command {
	if d.Registry == nil {
		d.Registry = registry(d.Version)
	}
	root := &cobra.Command{
		Use:   "konfidence",
		Short: "Run the components of the Konfidence control plane",
		// A failed command should show its error, not bury it under the usage.
		SilenceUsage: true,
		// The default completion command is a noun with one verb per shell,
		// which breaks the command grammar; ours takes the shell as an
		// argument.
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.AddCommand(newVersionCommand(d), newCompletionCommand(), newRunCommand(d), schema.NewCommand(d), config.NewCommand(d), superadmin.NewCommand(d))
	return root
}
