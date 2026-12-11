package config

import (
	"compress/gzip"
	"fmt"
	"slices"
	"strings"
)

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
