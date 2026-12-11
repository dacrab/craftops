package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"craftops/internal/config"
	"craftops/internal/domain"
	"craftops/internal/ui"
)

func (c *cli) initCmd() *cobra.Command {
	var output string
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize a new configuration file",
		RunE: func(_ *cobra.Command, _ []string) error {
			t := ui.NewTerminal()

			if output == "" {
				output = "config.toml"
			}

			if info, err := os.Stat(output); err == nil && !force {
				if info.IsDir() {
					return errors.New("output path is a directory")
				}
				t.Warning("Config already exists: " + output)
				t.Info("Use --force to overwrite")
				return nil
			}

			if err := os.MkdirAll(filepath.Dir(output), domain.DirPerm); err != nil {
				return fmt.Errorf("failed to create directory: %w", err)
			}

			if err := config.DefaultConfig().SaveConfig(output); err != nil {
				return fmt.Errorf("failed to save config: %w", err)
			}

			t.Success("Configuration created: " + output)
			t.Println()
			t.Info("Next steps:")
			t.Printf("  1. Edit the config:   %s\n", output)
			t.Println("  2. Add mod sources:   [mods.modrinth_sources] in config")
			t.Println("  3. Check setup:       craftops health")
			t.Println("  4. Update mods:       craftops mods update")
			t.Println("  5. Start server:      craftops server start")
			return nil
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "config file output path")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite existing config file")
	return cmd
}
