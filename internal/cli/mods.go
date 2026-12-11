package cli

import (
	"fmt"
	"maps"
	"slices"

	"github.com/spf13/cobra"

	"craftops/internal/domain"
	"craftops/internal/ui"
)

func (c *cli) modsCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "mods", Short: "Mod management"}
	cmd.AddCommand(c.modsUpdateCmd(), c.modsListCmd())
	return cmd
}

func (c *cli) modsUpdateCmd() *cobra.Command {
	var force, noBackup bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update all configured mods",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := c.getApp()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			a.terminal.Banner("Mod Update Manager")
			if !noBackup && a.cfg.Backup.Enabled {
				a.terminal.Info("Creating pre-update backup...")
				if path, err := a.backup.Create(ctx); err != nil {
					return err
				} else if path != "" {
					a.terminal.Successf("Backup created: %s", path)
				}
			}
			a.terminal.Info("Updating mods...")
			displayModResults(a, a.mods.UpdateAll(ctx, force))
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "force update even if mod is current")
	cmd.Flags().BoolVar(&noBackup, "no-backup", false, "skip pre-update backup")
	return cmd
}

func (c *cli) modsListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List installed mods",
		RunE: func(_ *cobra.Command, _ []string) error {
			a, err := c.getApp()
			if err != nil {
				return err
			}
			mods, err := a.mods.ListInstalled()
			if err != nil {
				a.terminal.Errorf("Failed to list mods: %v", err)
				return err
			}
			rows := make([][]string, len(mods))
			for i, m := range mods {
				rows[i] = []string{m.Name, ui.FormatSize(m.Size), m.Modified.Format(ui.TimeFormat)}
			}
			renderList(a, "No mods installed in "+a.cfg.Paths.Mods, "Installed Mods", []string{"Name", "Size", "Modified"}, rows)
			return nil
		},
	}
}

func displayModResults(a *app, result *domain.ModUpdateResult) {
	a.terminal.Section("Update Results")
	if len(result.UpdatedMods) == 0 && len(result.FailedMods) == 0 && len(result.SkippedMods) == 0 {
		a.terminal.Info("No mods configured for updates")
		return
	}

	printItems := func(items []string, sprint func(string) string) {
		for _, item := range items {
			a.terminal.Printf("   %s\n", sprint(item))
		}
		a.terminal.Println()
	}

	if len(result.UpdatedMods) > 0 {
		a.terminal.Printf("Updated (%d):\n", len(result.UpdatedMods))
		printItems(result.UpdatedMods, a.terminal.SuccessSprint)
	}
	if len(result.FailedMods) > 0 {
		a.terminal.Errorf("Failed (%d):", len(result.FailedMods))
		failed := make([]string, 0, len(result.FailedMods))
		for _, name := range slices.Sorted(maps.Keys(result.FailedMods)) {
			failed = append(failed, fmt.Sprintf("%s: %s",
				a.terminal.ErrorSprint(name), a.terminal.DimSprint(result.FailedMods[name])))
		}
		printItems(failed, func(s string) string { return s })
	}
	if len(result.SkippedMods) > 0 {
		a.terminal.Printf("Skipped (%d):\n", len(result.SkippedMods))
		printItems(result.SkippedMods, a.terminal.WarningSprint)
	}
}
