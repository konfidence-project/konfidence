// Package cmd wires the command tree of konfidence-adapter-argocd.
package cmd

import "github.com/spf13/cobra"

// Deps carries what the commands of konfidence-adapter-argocd need from the outside.
type Deps struct {
	// Version is the version the binary was built with.
	Version string
}

// NewCommand builds the root command of konfidence-adapter-argocd.
func NewCommand(deps Deps) *cobra.Command {
	root := &cobra.Command{
		Use:   "konfidence-adapter-argocd",
		Short: "Serve the Argo CD engine adapter to its bridge",
		// A failed command should show its error, not bury it under the usage.
		SilenceUsage: true,
		// The commands spec gives this binary no completion command.
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.AddCommand(newVersionCommand(deps))
	return root
}
