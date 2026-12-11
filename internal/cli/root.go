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
	cfg          *config.Config
	logger       *zap.Logger
	terminal     *ui.Terminal
	server       *service.Server
	mods         *service.Mods
	backup       *service.Backup
	notification *service.Notification
}

func newApp(cfg *config.Config) *app {
	logger := newLogger(cfg)
	return &app{
		cfg:          cfg,
		logger:       logger,
		terminal:     ui.NewTerminal(),
		server:       service.NewServer(cfg, logger),
		mods:         service.NewMods(cfg, logger),
		backup:       service.NewBackup(cfg, logger),
		notification: service.NewNotification(cfg, logger),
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

	var cores []zapcore.Core
	if cfg.Logging.FileEnabled && cfg.Paths.Logs != "" {
		if core := logFileCore(cfg, &encoderCfg, atomicLevel); core != nil {
			cores = append(cores, core)
		}
	}

	// Fall back to the console when nothing else is configured.
	if cfg.Logging.ConsoleEnabled || len(cores) == 0 {
		cores = append(cores, zapcore.NewCore(
			zapcore.NewConsoleEncoder(encoderCfg),
			zapcore.AddSync(os.Stderr),
			atomicLevel,
		))
	}
	return zap.New(zapcore.NewTee(cores...))
}

func logFileCore(cfg *config.Config, encoderCfg *zapcore.EncoderConfig, level zapcore.LevelEnabler) zapcore.Core {
	if err := os.MkdirAll(cfg.Paths.Logs, domain.DirPerm); err != nil {
		fmt.Fprintf(os.Stderr, "craftops: warning: failed to create log directory %s: %v\n", cfg.Paths.Logs, err)
		return nil
	}
	logPath := filepath.Join(cfg.Paths.Logs, "craftops.log")
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // logPath is built from the user's own config paths, not untrusted input
	if err != nil {
		fmt.Fprintf(os.Stderr, "craftops: warning: failed to open log file %s: %v\n", logPath, err)
		return nil
	}
	enc := zapcore.NewJSONEncoder(*encoderCfg)
	if cfg.Logging.Format == "text" {
		enc = zapcore.NewConsoleEncoder(*encoderCfg)
	}
	return zapcore.NewCore(enc, zapcore.AddSync(f), level)
}

// cli holds flag values and the lazily created app for a single run.
type cli struct {
	app     *app
	cfgFile string
	debug   bool
	dryRun  bool
}

// getApp loads the config and builds the app on first use, so commands that
// don't need it (help, version, init) never touch the filesystem.
func (c *cli) getApp() (*app, error) {
	if c.app != nil {
		return c.app, nil
	}
	cfg, err := config.LoadConfig(c.cfgFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}
	if c.debug {
		cfg.Logging.Level = "DEBUG"
	}
	if c.dryRun {
		cfg.DryRun = true
	}
	c.app = newApp(cfg)
	return c.app, nil
}

func (c *cli) close() {
	if c.app != nil {
		_ = c.app.logger.Sync()
	}
}

func (c *cli) rootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "craftops",
		Short:         "Modern Minecraft server operations and mod management",
		SilenceErrors: true,
		SilenceUsage:  true,
		Run:           func(cmd *cobra.Command, _ []string) { _ = cmd.Help() },
	}
	flags := root.PersistentFlags()
	flags.StringVar(&c.cfgFile, "config", "", "config file path")
	flags.BoolVar(&c.debug, "debug", false, "enable debug mode")
	flags.BoolVar(&c.dryRun, "dry-run", false, "show what would be done")
	root.Version = buildinfo.Version
	root.SetVersionTemplate("CraftOps v{{.Version}}\n")

	root.AddCommand(c.serverCmd(), c.modsCmd(), c.backupCmd(), c.healthCmd(), c.initCmd())
	return root
}

// Execute runs the root command with the given arguments. The app is closed
// after the command completes, including on error paths.
func Execute(ctx context.Context, args []string) error {
	c := &cli{}
	root := c.rootCmd()
	root.SetArgs(args)
	defer c.close()
	return root.ExecuteContext(ctx)
}
