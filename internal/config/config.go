// Package config handles TOML configuration loading, defaults, and validation.
package config

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"craftops/internal/domain"
)

// Config is the top-level application configuration.
type Config struct {
	Paths         PathsConfig        `toml:"paths"`
	Minecraft     MinecraftConfig    `toml:"minecraft"`
	Logging       LoggingConfig      `toml:"logging"`
	Server        ServerConfig       `toml:"server"`
	Notifications NotificationConfig `toml:"notifications"`
	Backup        BackupConfig       `toml:"backup"`
	Mods          ModsConfig         `toml:"mods"`
	DryRun        bool               `toml:"dry_run"`
}

// MinecraftConfig specifies game version and mod loader.
type MinecraftConfig struct {
	Version   string `toml:"version"`
	Modloader string `toml:"modloader"`
}

// PathsConfig defines filesystem locations.
type PathsConfig struct {
	Server  string `toml:"server"`
	Mods    string `toml:"mods"`
	Backups string `toml:"backups"`
	Logs    string `toml:"logs"`
}

// ServerConfig holds the server JAR, screen session, and lifecycle timing.
type ServerConfig struct {
	JarName        string   `toml:"jar_name"`
	StopCommand    string   `toml:"stop_command"`
	SessionName    string   `toml:"session_name"`
	JavaFlags      []string `toml:"java_flags"`
	MaxStopWait    int      `toml:"max_stop_wait"`
	StartupTimeout int      `toml:"startup_timeout"`
}

// ModsConfig controls mod update behavior.
type ModsConfig struct {
	ModrinthSources     []string `toml:"modrinth_sources"`
	ConcurrentDownloads int      `toml:"concurrent_downloads"`
	MaxRetries          int      `toml:"max_retries"`
	RetryDelay          float64  `toml:"retry_delay"`
	Timeout             int      `toml:"timeout"`
}

// BackupConfig controls backup creation and retention.
type BackupConfig struct {
	ExcludePatterns  []string `toml:"exclude_patterns"`
	MaxBackups       int      `toml:"max_backups"`
	CompressionLevel int      `toml:"compression_level"`
	Enabled          bool     `toml:"enabled"`
	IncludeLogs      bool     `toml:"include_logs"`
}

// NotificationConfig controls Discord webhook alerts.
type NotificationConfig struct {
	DiscordWebhook       string `toml:"discord_webhook"`
	WarningMessage       string `toml:"warning_message"`
	WarningIntervals     []int  `toml:"warning_intervals"`
	Timeout              int    `toml:"timeout"`
	SuccessNotifications bool   `toml:"success_notifications"`
	ErrorNotifications   bool   `toml:"error_notifications"`
}

// LoggingConfig controls log output.
type LoggingConfig struct {
	Level          string `toml:"level"`
	Format         string `toml:"format"`
	FileEnabled    bool   `toml:"file_enabled"`
	ConsoleEnabled bool   `toml:"console_enabled"`
}

// DefaultConfig returns production-ready defaults. Inside a container
// (detected via /.dockerenv) paths target the image layout under /minecraft.
func DefaultConfig() *Config {
	serverPath := filepath.Join(homeDir(), "minecraft", "server")
	if containerServerDir := containerServerDir(); containerServerDir != "" {
		serverPath = containerServerDir
	}

	return &Config{
		Minecraft: MinecraftConfig{
			Version:   "1.20.1",
			Modloader: "fabric",
		},
		Paths: PathsConfig{
			Server:  serverPath,
			Mods:    filepath.Join(serverPath, "mods"),
			Backups: filepath.Join(filepath.Dir(serverPath), "backups"),
			Logs:    filepath.Join(homeDir(), ".local", "share", "craftops", "logs"),
		},
		Server: ServerConfig{
			JarName: "server.jar",
			JavaFlags: []string{
				"-Xms4G", "-Xmx4G", "-XX:+UseG1GC",
				"-XX:+ParallelRefProcEnabled", "-XX:+UnlockExperimentalVMOptions",
				"-XX:+DisableExplicitGC", "-XX:+AlwaysPreTouch",
			},
			StopCommand:    "stop",
			MaxStopWait:    300,
			StartupTimeout: 120,
			SessionName:    domain.DefaultSessionName,
		},
		Mods: ModsConfig{
			ConcurrentDownloads: 5,
			MaxRetries:          3,
			RetryDelay:          2.0,
			Timeout:             30,
			ModrinthSources:     []string{},
		},
		Backup: BackupConfig{
			Enabled:          true,
			MaxBackups:       5,
			CompressionLevel: 6,
			ExcludePatterns: []string{
				"*.log", "*.log.*", "cache/", "temp/",
				".DS_Store", "Thumbs.db",
			},
		},
		Notifications: NotificationConfig{
			Timeout:              30,
			WarningIntervals:     []int{15, 10, 5, 1},
			WarningMessage:       "Server will restart in {minutes} minute(s) for mod updates",
			SuccessNotifications: true,
			ErrorNotifications:   true,
		},
		Logging: LoggingConfig{
			Level:          "INFO",
			Format:         "json",
			FileEnabled:    true,
			ConsoleEnabled: true,
		},
	}
}

// LoadConfig reads config from file (or defaults) and validates it.
func LoadConfig(configPath string) (*Config, error) {
	cfg := DefaultConfig()

	if configPath == "" {
		configPath = findDefaultConfig()
	}
	if configPath != "" {
		md, err := toml.DecodeFile(configPath, cfg)
		if err != nil {
			return nil, fmt.Errorf("failed to load config file %s: %w", configPath, err)
		}
		if undecoded := md.Undecoded(); len(undecoded) > 0 {
			return nil, fmt.Errorf("config file %s contains unknown keys: %v", configPath, undecoded)
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("configuration validation failed: %w", err)
	}

	return cfg, nil
}

// SaveConfig writes the configuration as TOML, replacing the file atomically.
func (c *Config) SaveConfig(configPath string) error {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return fmt.Errorf("failed to encode config: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(configPath), ".craftops-config-*")
	if err != nil {
		return fmt.Errorf("failed to create temporary config file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close config file: %w", err)
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		return fmt.Errorf("failed to replace config file: %w", err)
	}
	return nil
}

// normalizeChoice validates a value against the allowed choices and returns
// its case-normalized form.
func normalizeChoice(name, value string, allowed []string, normalize func(string) string) (string, error) {
	normalized := normalize(value)
	if !slices.Contains(allowed, normalized) {
		return "", fmt.Errorf("invalid %s: %s. Must be one of %v", name, value, allowed)
	}
	return normalized, nil
}

// Validate checks that all settings are within supported bounds and normalizes case.
func (c *Config) Validate() error {
	modloader, err := normalizeChoice("modloader", c.Minecraft.Modloader,
		[]string{"fabric", "forge", "quilt", "neoforge"}, strings.ToLower)
	if err != nil {
		return err
	}
	c.Minecraft.Modloader = modloader

	level, err := normalizeChoice("log level", c.Logging.Level,
		[]string{"DEBUG", "INFO", "WARN", "ERROR"}, strings.ToUpper)
	if err != nil {
		return err
	}
	c.Logging.Level = level

	format, err := normalizeChoice("log format", c.Logging.Format,
		[]string{"json", "text"}, strings.ToLower)
	if err != nil {
		return err
	}
	c.Logging.Format = format

	for _, v := range []struct {
		name  string
		value int
		min   int
	}{
		{"mods.concurrent_downloads", c.Mods.ConcurrentDownloads, 1},
		{"mods.timeout", c.Mods.Timeout, 1},
		{"mods.max_retries", c.Mods.MaxRetries, 0},
		{"server.max_stop_wait", c.Server.MaxStopWait, 0},
		{"server.startup_timeout", c.Server.StartupTimeout, 0},
		{"backup.max_backups", c.Backup.MaxBackups, 0},
		{"notifications.timeout", c.Notifications.Timeout, 1},
	} {
		if v.value < v.min {
			return fmt.Errorf("%s must be at least %d, got %d", v.name, v.min, v.value)
		}
	}

	if c.Mods.RetryDelay < 0 {
		return fmt.Errorf("mods.retry_delay must be at least 0, got %g", c.Mods.RetryDelay)
	}

	for _, interval := range c.Notifications.WarningIntervals {
		if interval < 1 {
			return fmt.Errorf("notifications.warning_intervals must be at least 1, got %d", interval)
		}
	}

	compression := c.Backup.CompressionLevel
	if compression < gzip.NoCompression || compression > gzip.BestCompression {
		return fmt.Errorf("backup.compression_level must be between %d and %d, got %d",
			gzip.NoCompression, gzip.BestCompression, compression)
	}
	return nil
}

func findDefaultConfig() string {
	candidates := []string{"config.toml"}
	if cfgDir, err := os.UserConfigDir(); err == nil {
		candidates = append(candidates, filepath.Join(cfgDir, "craftops", "config.toml"))
	}
	candidates = append(candidates, "/config/config.toml", "/etc/craftops/config.toml")

	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

// containerServerDir returns the container image's server root when running
// inside a container that provides it, or "" on a normal host.
func containerServerDir() string {
	if _, err := os.Stat("/.dockerenv"); err != nil {
		return ""
	}
	const root = "/minecraft/server"
	if _, err := os.Stat(root); err != nil {
		return ""
	}
	return root
}
