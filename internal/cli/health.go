package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"craftops/internal/domain"
	"craftops/internal/ui"
)

func (c *cli) healthCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "health",
		Short: "Run system health checks",
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := c.getApp()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			a.terminal.Banner("System Health Check")

			var checks []domain.HealthCheck
			checks = append(checks, a.server.HealthCheck(ctx)...)
			checks = append(checks, a.mods.HealthCheck(ctx)...)
			checks = append(checks, a.backup.HealthCheck(ctx)...)
			checks = append(checks, a.notification.HealthCheck(ctx)...)
			checks = append(checks, ui.CheckPath("Logs directory", a.cfg.Paths.Logs))

			a.terminal.Section("Results")
			a.terminal.HealthCheckTable(checks)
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
	a.terminal.Section("Summary")
	if failed > 0 {
		a.terminal.Errorf("%d failed, %d warnings, %d passed", failed, warned, passed)
		return fmt.Errorf("%d health checks failed", failed)
	}
	if warned > 0 {
		a.terminal.Warningf("%d warnings, %d passed", warned, passed)
	} else {
		a.terminal.Successf("All %d checks passed", passed)
	}
	return nil
}
