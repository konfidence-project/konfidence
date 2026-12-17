package superadmin

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"konfidence.cloud/cmd/konfidence/cmd/deps"
	"konfidence.cloud/controlplane/core"
)

func newInviteCommand(_ deps.Deps) *cobra.Command {
	var configPath string
	c := &cobra.Command{
		Use:   "invite",
		Short: "Print a setup link for the first superadmin",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			link, expiresAt, err := core.InviteSuperadmin(cmd.Context(), configPath)
			if errors.Is(err, core.ErrSetupClosed) {
				return errors.New("a superadmin exists")
			}
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), link); err != nil {
				return fmt.Errorf("print setup link: %w", err)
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
