package service

import (
	"context"
	"os/exec"
	"testing"
)

func TestServer_HealthCheck(t *testing.T) {
	cfg, logger, ctx := setup(t)
	svc := NewServer(cfg, logger)

	checks := svc.HealthCheck(ctx)
	if len(checks) < 2 {
		t.Fatalf("expected at least 2 health checks, got %d", len(checks))
	}
	names := make(map[string]bool)
	for _, c := range checks {
		names[c.Name] = true
	}
	if !names["Server directory"] {
		t.Error("expected 'Server directory' check")
	}
	if !names["Server JAR"] {
		t.Error("expected 'Server JAR' check")
	}
}

func TestServer_Status_ReturnsResult(t *testing.T) {
	if _, err := exec.LookPath("screen"); err != nil {
		t.Skip("screen not installed")
	}
	cfg, logger, ctx := setup(t)
	svc := NewServer(cfg, logger)

	status, err := svc.Status(ctx)
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}
	if status == nil {
		t.Fatal("Status() returned nil")
	}
	if status.CheckedAt.IsZero() {
		t.Error("Status.CheckedAt should not be zero")
	}
	if status.SessionName == "" {
		t.Error("Status.SessionName should not be empty")
	}
}

func TestServer_DryRun(t *testing.T) {
	tests := []struct {
		call func(*Server, context.Context) error
		name string
	}{
		{(*Server).Start, "start"},
		{(*Server).Stop, "stop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, logger, ctx := setup(t)
			cfg.DryRun = true
			svc := NewServer(cfg, logger)
			if err := tt.call(svc, ctx); err != nil {
				t.Errorf("%s dry-run error: %v", tt.name, err)
			}
		})
	}
}

func TestSessionRunning(t *testing.T) {
	tests := []struct {
		name    string
		output  string
		session string
		want    bool
	}{
		{"matching session", "There is a screen on:\n\t12345.minecraft\t(Detached)\n1 Socket in /run/screen/S-user.\n", "minecraft", true},
		{"no sessions", "No Sockets found in /run/screen/S-user.\n", "minecraft", false},
		{"sibling prefix", "There is a screen on:\n\t12345.minecraft2\t(Detached)\n1 Socket in /run/screen/S-user.\n", "minecraft", false},
		{"sibling suffix", "There is a screen on:\n\t12345.backup-minecraft\t(Detached)\n1 Socket in /run/screen/S-user.\n", "minecraft", false},
		{"different session", "There is a screen on:\n\t12345.sodium\t(Detached)\n", "minecraft", false},
		{"dotted session", "There is a screen on:\n\t12345.my.minecraft\t(Detached)\n", "my.minecraft", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sessionRunning(tt.output, tt.session); got != tt.want {
				t.Errorf("sessionRunning(%q, %q) = %v, want %v", tt.output, tt.session, got, tt.want)
			}
		})
	}
}
