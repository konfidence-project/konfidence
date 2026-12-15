package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newVersionCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version of konfidence-adapter-argocd",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), deps.Version)
			return err
		},
	}
}
