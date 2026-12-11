// Package cli wires Cobra commands to service layer operations.
package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"craftops/internal/buildinfo"
	"craftops/internal/config"
	"craftops/internal/domain"
	"craftops/internal/service"
	"craftops/internal/ui"
)

// app bundles the services shared by all commands for a single run.
type app struct {
	Config       *config.Config
	Logger       *zap.Logger
	Terminal     *ui.Terminal
	Server       *service.Server
	Mods         *service.Mods
	Backup       *service.Backup
	Notification *service.Notification
}

func newApp(cfg *config.Config) *app {
	logger := newLogger(cfg)
	return &app{
		Config:       cfg,
		Logger:       logger,
		Terminal:     ui.NewTerminal(),
		Server:       service.NewServer(cfg, logger),
		Mods:         service.NewMods(cfg, logger),
		Backup:       service.NewBackup(cfg, logger),
		Notification: service.NewNotification(cfg, logger),
	}
}

func (a *app) Close() {
	if a.Logger != nil {
		_ = a.Logger.Sync()
	}
}

func newLogger(cfg *config.Config) *zap.Logger {
	level, err := zapcore.ParseLevel(cfg.Logging.Level)
	if err != nil {
		level = zapcore.InfoLevel
	}
	atomicLevel := zap.NewAtomicLevelAt(level)

	encoderCfg := zap.NewProductionEncoderConfig()
	if cfg.Logging.Format == "text" {
		encoderCfg.EncodeTime = zapcore.ISO8601TimeEncoder
		encoderCfg.EncodeLevel = zapcore.CapitalColorLevelEncoder
	}

	consoleCore := zapcore.NewCore(
		zapcore.NewConsoleEncoder(encoderCfg),
		zapcore.AddSync(os.Stderr),
		atomicLevel,
	)

	var cores []zapcore.Core
	if cfg.Logging.FileEnabled && cfg.Paths.Logs != "" {
		if err := os.MkdirAll(cfg.Paths.Logs, domain.DirPerm); err != nil {
			loggerWarnf("failed to create log directory %s: %v", cfg.Paths.Logs, err)
		} else {
			logPath := filepath.Join(cfg.Paths.Logs, "craftops.log")
			f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // logPath is built from the user's own config paths, not untrusted input
			if err != nil {
				loggerWarnf("failed to open log file %s: %v", logPath, err)
			} else {
				enc := zapcore.NewJSONEncoder(encoderCfg)
				if cfg.Logging.Format == "text" {
					enc = zapcore.NewConsoleEncoder(encoderCfg)
				}
				cores = append(cores, zapcore.NewCore(enc, zapcore.AddSync(f), atomicLevel))
			}
		}
	}

	// Fall back to the console when nothing else is configured.
	if cfg.Logging.ConsoleEnabled || len(cores) == 0 {
		cores = append(cores, consoleCore)
	}
	return zap.New(zapcore.NewTee(cores...))
}

func loggerWarnf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "craftops: warning: "+format+"\n", args...)
}

type appContextKey struct{}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:               "craftops",
		Short:             "Modern Minecraft server operations and mod management",
		SilenceErrors:     true,
		SilenceUsage:      true,
		PersistentPreRunE: initApp,
		Run:               func(cmd *cobra.Command, _ []string) { _ = cmd.Help() },
	}
	root.PersistentFlags().String("config", "", "config file path")
	root.PersistentFlags().Bool("debug", false, "enable debug mode")
	root.PersistentFlags().Bool("dry-run", false, "show what would be done")
	root.Version = buildinfo.Version
	root.SetVersionTemplate("CraftOps v{{.Version}}\n")

	root.AddCommand(newServerCmd(), newModsCmd(), newBackupCmd(), newHealthCmd(), newInitCmd())
	return root
}

// Execute runs the root command with the given arguments. The app is closed
// after the command completes, including on error paths where cobra skips
// post-run hooks.
func Execute(ctx context.Context, args []string) error {
	root := newRootCmd()
	root.SetArgs(args)
	defer func() {
		if a := appFrom(root); a != nil {
			a.Close()
		}
	}()
	return root.ExecuteContext(ctx)
}

func initApp(cmd *cobra.Command, _ []string) error {
	cfgFile, _ := cmd.Flags().GetString("config")
	cfg, err := config.LoadConfig(cfgFile)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	if debug, _ := cmd.Flags().GetBool("debug"); debug {
		cfg.Logging.Level = "DEBUG"
	}
	if dryRun, _ := cmd.Flags().GetBool("dry-run"); dryRun {
		cfg.DryRun = true
	}

	ctx := context.WithValue(cmd.Root().Context(), appContextKey{}, newApp(cfg))
	cmd.Root().SetContext(ctx)
	return nil
}

// appFrom returns the app attached to the root command, or nil when the
// command skips normal initialization (for example, init).
func appFrom(cmd *cobra.Command) *app {
	ctx := cmd.Root().Context()
	if ctx == nil {
		return nil
	}
	a, _ := ctx.Value(appContextKey{}).(*app)
	return a
}
