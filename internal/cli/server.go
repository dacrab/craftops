package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"craftops/internal/ui"
)

func (c *cli) serverCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "server", Short: "Minecraft server management"}
	cmd.AddCommand(c.serverStartCmd(), c.serverStopCmd(), c.serverRestartCmd(), c.serverStatusCmd())
	return cmd
}

func (c *cli) serverStartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Start the Minecraft server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := c.getApp()
			if err != nil {
				return err
			}
			a.terminal.Info("Starting server...")
			if err := a.server.Start(cmd.Context()); err != nil {
				a.terminal.Errorf("Failed to start server: %v", err)
				return err
			}
			a.terminal.Success("Server is now running")
			return nil
		},
	}
}

func (c *cli) serverStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the Minecraft server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := c.getApp()
			if err != nil {
				return err
			}
			a.terminal.Info("Stopping server...")
			if err := a.server.Stop(cmd.Context()); err != nil {
				a.terminal.Errorf("Failed to stop server: %v", err)
				return err
			}
			a.terminal.Success("Server stopped")
			return nil
		},
	}
}

func (c *cli) serverRestartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restart",
		Short: "Restart the Minecraft server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := c.getApp()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if len(a.cfg.Notifications.WarningIntervals) > 0 {
				a.terminal.Info("Sending restart warnings...")
				if err := a.notification.SendRestartWarnings(ctx); err != nil {
					a.terminal.Warningf("Warning notifications failed: %v", err)
				}
			}
			a.terminal.Info("Restarting server...")
			if err := a.server.Restart(ctx); err != nil {
				a.terminal.Errorf("Failed to restart: %v", err)
				_ = a.notification.SendError(ctx, fmt.Sprintf("Server restart failed: %v", err))
				return err
			}
			a.terminal.Success("Server restarted")
			_ = a.notification.SendSuccess(ctx, "Server restarted successfully")
			return nil
		},
	}
}

func (c *cli) serverStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show server status",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := c.getApp()
			if err != nil {
				return err
			}
			status, err := a.server.Status(cmd.Context())
			if err != nil {
				a.terminal.Errorf("Failed to get status: %v", err)
				return err
			}
			if status.IsRunning {
				a.terminal.Success("Server is running")
			} else {
				a.terminal.Warning("Server is not running")
			}
			a.terminal.Printf("  Session : %s\n", status.SessionName)
			a.terminal.Printf("  Checked : %s\n", status.CheckedAt.Format(ui.TimeFormat))
			return nil
		},
	}
}
