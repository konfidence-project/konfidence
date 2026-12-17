package cmd

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"konfidence.cloud/cmd/konfidence/cmd/deps"
	"konfidence.cloud/internal/runtime"
)

func newRunCommand(d deps.Deps) *cobra.Command {
	var configPath string
	c := &cobra.Command{
		Use:   "run <component>...",
		Short: "Start the named components, or every component with all",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			return runtime.Run(ctx, configPath, args, d.Registry)
		},
	}
	c.Flags().StringVar(&configPath, "config", "/etc/konfidence/config.yaml", "path of the configuration file")
	return c
}
