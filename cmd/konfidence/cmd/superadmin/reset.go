package superadmin

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"konfidence.cloud/cmd/konfidence/cmd/deps"
	"konfidence.cloud/controlplane/core"
)

func newResetCommand(_ deps.Deps) *cobra.Command {
	var configPath string
	c := &cobra.Command{
		Use:   "reset <email>",
		Short: "Print a link that adds a passkey to a superadmin",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			link, expiresAt, err := core.ResetSuperadmin(cmd.Context(), configPath, args[0])
			if errors.Is(err, core.ErrNoSuperadmin) {
				return errors.New("no superadmin has this address")
			}
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), link); err != nil {
				return fmt.Errorf("print reset link: %w", err)
			}
			if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "link expires at %s\n", expiresAt.Format(time.RFC3339)); err != nil {
				return fmt.Errorf("print link expiry: %w", err)
			}
			return nil
		},
	}
	c.Flags().StringVar(&configPath, "config", "/etc/konfidence/config.yaml", "path of the configuration file")
	return c
}
