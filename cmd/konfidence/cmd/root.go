// Package cmd wires the command tree of konfidence.
package cmd

import "github.com/spf13/cobra"

// Deps carries what the commands of konfidence need from the outside.
type Deps struct {
	// Version is the version the binary was built with.
	Version string
}

// NewCommand builds the root command of konfidence.
func NewCommand(deps Deps) *cobra.Command {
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
	root.AddCommand(newVersionCommand(deps), newCompletionCommand())
	return root
}
