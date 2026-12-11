package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"craftops/internal/domain"
	"craftops/internal/ui"
)

func (c *cli) backupCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "backup", Short: "Backup management"}
	cmd.AddCommand(c.backupCreateCmd(), c.backupListCmd(), c.backupDeleteCmd())
	return cmd
}

func (c *cli) backupCreateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "create",
		Short: "Create a backup",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := c.getApp()
			if err != nil {
				return err
			}
			a.terminal.Info("Creating backup...")
			path, err := a.backup.Create(cmd.Context())
			if err != nil {
				if errors.Is(err, domain.ErrBackupsDisabled) {
					a.terminal.Warning("Backups are disabled in config")
					return nil
				}
				return err
			}
			if path != "" {
				a.terminal.Success("Backup created: " + path)
			}
			return nil
		},
	}
}

func (c *cli) backupListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List available backups",
		RunE: func(_ *cobra.Command, _ []string) error {
			a, err := c.getApp()
			if err != nil {
				return err
			}
			backups, err := a.backup.List()
			if err != nil {
				a.terminal.Errorf("Failed to list backups: %v", err)
				return err
			}
			rows := make([][]string, len(backups))
			for i, b := range backups {
				rows[i] = []string{b.Name, b.CreatedAt.Format(ui.TimeFormat), ui.FormatSize(b.Size)}
			}
			renderList(a, "No backups found in "+a.cfg.Paths.Backups, "Backups", []string{"Name", "Date", "Size"}, rows)
			return nil
		},
	}
}

func renderList(a *app, emptyMsg, sectionTitle string, headers []string, rows [][]string) {
	if len(rows) == 0 {
		a.terminal.Warning(emptyMsg)
		return
	}
	a.terminal.Section(fmt.Sprintf("%s (%d)", sectionTitle, len(rows)))
	a.terminal.Table(headers, rows)
}

func (c *cli) backupDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a backup by name",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			a, err := c.getApp()
			if err != nil {
				return err
			}
			if err := a.backup.Delete(args[0]); err != nil {
				return err
			}
			a.terminal.Successf("Deleted backup: %s", args[0])
			return nil
		},
	}
}
