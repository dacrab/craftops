package cli

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"craftops/internal/config"
	"craftops/internal/domain"
	"craftops/internal/ui"
)

func newServerCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "server", Short: "Minecraft server management"}
	cmd.AddCommand(newServerStartCmd(), newServerStopCmd(), newServerRestartCmd(), newServerStatusCmd())
	return cmd
}

func newServerStartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Start the Minecraft server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a := appFrom(cmd)
			a.Terminal.Info("Starting server...")
			if err := a.Server.Start(cmd.Context()); err != nil {
				a.Terminal.Errorf("Failed to start server: %v", err)
				return err
			}
			a.Terminal.Success("Server is now running")
			return nil
		},
	}
}

func newServerStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the Minecraft server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a := appFrom(cmd)
			a.Terminal.Info("Stopping server...")
			if err := a.Server.Stop(cmd.Context()); err != nil {
				a.Terminal.Errorf("Failed to stop server: %v", err)
				return err
			}
			a.Terminal.Success("Server stopped")
			return nil
		},
	}
}

func newServerRestartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restart",
		Short: "Restart the Minecraft server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, a := cmd.Context(), appFrom(cmd)
			if len(a.Config.Notifications.WarningIntervals) > 0 {
				a.Terminal.Info("Sending restart warnings...")
				if err := a.Notification.SendRestartWarnings(ctx); err != nil {
					a.Terminal.Warningf("Warning notifications failed: %v", err)
				}
			}
			a.Terminal.Info("Restarting server...")
			if err := a.Server.Restart(ctx); err != nil {
				a.Terminal.Errorf("Failed to restart: %v", err)
				_ = a.Notification.SendError(ctx, fmt.Sprintf("Server restart failed: %v", err))
				return err
			}
			a.Terminal.Success("Server restarted")
			_ = a.Notification.SendSuccess(ctx, "Server restarted successfully")
			return nil
		},
	}
}

func newServerStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show server status",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a := appFrom(cmd)
			status, err := a.Server.Status(cmd.Context())
			if err != nil {
				a.Terminal.Errorf("Failed to get status: %v", err)
				return err
			}
			if status.IsRunning {
				a.Terminal.Success("Server is running")
			} else {
				a.Terminal.Warning("Server is not running")
			}
			a.Terminal.Printf("  Session : %s\n", status.SessionName)
			a.Terminal.Printf("  Checked : %s\n", status.CheckedAt.Format(ui.TimeFormat))
			return nil
		},
	}
}

func newModsCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "mods", Short: "Mod management"}
	cmd.AddCommand(newModsUpdateCmd(), newModsListCmd())
	return cmd
}

func newModsUpdateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update all configured mods",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, a := cmd.Context(), appFrom(cmd)
			noBackup, _ := cmd.Flags().GetBool("no-backup")
			a.Terminal.Banner("Mod Update Manager")
			if !noBackup && a.Config.Backup.Enabled {
				a.Terminal.Info("Creating pre-update backup...")
				if path, err := a.Backup.Create(ctx); err != nil {
					return err
				} else if path != "" {
					a.Terminal.Successf("Backup created: %s", path)
				}
			}
			a.Terminal.Info("Updating mods...")
			forceUpdate, _ := cmd.Flags().GetBool("force")
			displayModResults(a, a.Mods.UpdateAll(ctx, forceUpdate))
			return nil
		},
	}
	cmd.Flags().Bool("force", false, "force update even if mod is current")
	cmd.Flags().Bool("no-backup", false, "skip pre-update backup")
	return cmd
}

func newModsListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List installed mods",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a := appFrom(cmd)
			mods, err := a.Mods.ListInstalled()
			if err != nil {
				a.Terminal.Errorf("Failed to list mods: %v", err)
				return err
			}
			rows := make([][]string, len(mods))
			for i, m := range mods {
				rows[i] = []string{m.Name, ui.FormatSize(m.Size), m.Modified.Format(ui.TimeFormat)}
			}
			renderList(a, "No mods installed in "+a.Config.Paths.Mods, "Installed Mods", []string{"Name", "Size", "Modified"}, rows)
			return nil
		},
	}
}

func displayModResults(a *app, result *domain.ModUpdateResult) {
	a.Terminal.Section("Update Results")
	if len(result.UpdatedMods) == 0 && len(result.FailedMods) == 0 && len(result.SkippedMods) == 0 {
		a.Terminal.Info("No mods configured for updates")
		return
	}

	printItems := func(items []string, sprint func(string) string) {
		for _, item := range items {
			a.Terminal.Printf("   %s\n", sprint(item))
		}
		a.Terminal.Println()
	}

	if len(result.UpdatedMods) > 0 {
		a.Terminal.Printf("Updated (%d):\n", len(result.UpdatedMods))
		printItems(result.UpdatedMods, a.Terminal.SuccessSprint)
	}
	if len(result.FailedMods) > 0 {
		a.Terminal.Errorf("Failed (%d):", len(result.FailedMods))
		failed := make([]string, 0, len(result.FailedMods))
		for _, name := range slices.Sorted(maps.Keys(result.FailedMods)) {
			failed = append(failed, fmt.Sprintf("%s: %s",
				a.Terminal.ErrorSprint(name), a.Terminal.DimSprint(result.FailedMods[name])))
		}
		printItems(failed, func(s string) string { return s })
	}
	if len(result.SkippedMods) > 0 {
		a.Terminal.Printf("Skipped (%d):\n", len(result.SkippedMods))
		printItems(result.SkippedMods, a.Terminal.WarningSprint)
	}
}

func newBackupCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "backup", Short: "Backup management"}
	cmd.AddCommand(newBackupCreateCmd(), newBackupListCmd(), newBackupDeleteCmd())
	return cmd
}

func newBackupCreateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "create",
		Short: "Create a backup",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a := appFrom(cmd)
			a.Terminal.Info("Creating backup...")
			path, err := a.Backup.Create(cmd.Context())
			if err != nil {
				if errors.Is(err, domain.ErrBackupsDisabled) {
					a.Terminal.Warning("Backups are disabled in config")
					return nil
				}
				return err
			}
			if path != "" {
				a.Terminal.Success("Backup created: " + path)
			}
			return nil
		},
	}
}

func newBackupListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List available backups",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a := appFrom(cmd)
			backups, err := a.Backup.List()
			if err != nil {
				a.Terminal.Errorf("Failed to list backups: %v", err)
				return err
			}
			rows := make([][]string, len(backups))
			for i, b := range backups {
				rows[i] = []string{b.Name, b.CreatedAt.Format(ui.TimeFormat), ui.FormatSize(b.Size)}
			}
			renderList(a, "No backups found in "+a.Config.Paths.Backups, "Backups", []string{"Name", "Date", "Size"}, rows)
			return nil
		},
	}
}

func renderList(a *app, emptyMsg, sectionTitle string, headers []string, rows [][]string) {
	if len(rows) == 0 {
		a.Terminal.Warning(emptyMsg)
		return
	}
	a.Terminal.Section(fmt.Sprintf("%s (%d)", sectionTitle, len(rows)))
	a.Terminal.Table(headers, rows)
}

func newBackupDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a backup by name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a := appFrom(cmd)
			if err := a.Backup.Delete(args[0]); err != nil {
				return err
			}
			a.Terminal.Successf("Deleted backup: %s", args[0])
			return nil
		},
	}
}

func newHealthCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "health",
		Short: "Run system health checks",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, a := cmd.Context(), appFrom(cmd)
			a.Terminal.Banner("System Health Check")

			var checks []domain.HealthCheck
			checks = append(checks, a.Server.HealthCheck(ctx)...)
			checks = append(checks, a.Mods.HealthCheck(ctx)...)
			checks = append(checks, a.Backup.HealthCheck(ctx)...)
			checks = append(checks, a.Notification.HealthCheck(ctx)...)
			checks = append(checks, ui.CheckPath("Logs directory", a.Config.Paths.Logs))

			a.Terminal.Section("Results")
			a.Terminal.HealthCheckTable(checks)
			return healthSummary(a, checks)
		},
	}
}

func healthSummary(a *app, checks []domain.HealthCheck) error {
	var passed, warned, failed int
	for _, c := range checks {
		switch c.Status {
		case domain.StatusOK:
			passed++
		case domain.StatusWarn:
			warned++
		case domain.StatusError:
			failed++
		}
	}
	a.Terminal.Section("Summary")
	if failed > 0 {
		a.Terminal.Errorf("%d failed, %d warnings, %d passed", failed, warned, passed)
		return fmt.Errorf("%d health checks failed", failed)
	}
	if warned > 0 {
		a.Terminal.Warningf("%d warnings, %d passed", warned, passed)
	} else {
		a.Terminal.Successf("All %d checks passed", passed)
	}
	return nil
}

func newInitCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize a new configuration file",
		// Skip normal app initialization — config may not exist yet.
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error { return nil },
		RunE: func(cmd *cobra.Command, _ []string) error {
			t := ui.NewTerminal()

			outputPath, _ := cmd.Flags().GetString("output")
			if outputPath == "" {
				outputPath = "config.toml"
			}
			force, _ := cmd.Flags().GetBool("force")

			if info, err := os.Stat(outputPath); err == nil && !force {
				if info.IsDir() {
					return errors.New("output path is a directory")
				}
				t.Warning("Config already exists: " + outputPath)
				t.Info("Use --force to overwrite")
				return nil
			}

			if err := os.MkdirAll(filepath.Dir(outputPath), domain.DirPerm); err != nil {
				return fmt.Errorf("failed to create directory: %w", err)
			}

			if err := config.DefaultConfig().SaveConfig(outputPath); err != nil {
				return fmt.Errorf("failed to save config: %w", err)
			}

			t.Success("Configuration created: " + outputPath)
			t.Println()
			t.Info("Next steps:")
			t.Printf("  1. Edit the config:   %s\n", outputPath)
			t.Println("  2. Add mod sources:   [mods.modrinth_sources] in config")
			t.Println("  3. Check setup:       craftops health")
			t.Println("  4. Update mods:       craftops mods update")
			t.Println("  5. Start server:      craftops server start")
			return nil
		},
	}
	cmd.Flags().StringP("output", "o", "", "config file output path")
	cmd.Flags().Bool("force", false, "overwrite existing config file")
	return cmd
}
