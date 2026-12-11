package ui

import (
	"fmt"
	"os"

	"craftops/internal/domain"
)

// TimeFormat is the human-readable timestamp layout used across the CLI.
const TimeFormat = "2006-01-02 15:04:05"

// FormatSize returns a human-readable file size (e.g. "4.2 MB").
func FormatSize(bytes int64) string {
	if bytes <= 0 {
		return "0 B"
	}
	const unit = 1000
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "kMGTPE"[exp])
}

// CheckPath verifies if a path exists and is a directory.
func CheckPath(name, path string) domain.HealthCheck {
	info, err := os.Stat(path)
	if err != nil {
		return domain.HealthCheck{Name: name, Status: domain.StatusWarn, Message: "Does not exist"}
	}
	if !info.IsDir() {
		return domain.HealthCheck{Name: name, Status: domain.StatusError, Message: "Not a directory"}
	}
	return domain.HealthCheck{Name: name, Status: domain.StatusOK, Message: "OK"}
}
