// Package cmd wires the command tree of konfidence-bridge.
package cmd

import "github.com/spf13/cobra"

// Deps carries what the commands of konfidence-bridge need from the outside.
type Deps struct {
	// Version is the version the binary was built with.
	Version string
}

// NewCommand builds the root command of konfidence-bridge.
func NewCommand(deps Deps) *cobra.Command {
	root := &cobra.Command{
		Use:   "konfidence-bridge",
		Short: "Run the Konfidence bridge on a landscape",
		// A failed command should show its error, not bury it under the usage.
		SilenceUsage: true,
		// The commands spec gives this binary no completion command.
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.AddCommand(newVersionCommand(deps))
	return root
}
