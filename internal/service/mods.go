package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go.uber.org/zap"

	"craftops/internal/config"
	"craftops/internal/domain"
	"craftops/internal/ui"
)

// Mods handles automated mod updates from Modrinth.
type Mods struct {
	cfg     *config.Config
	logger  *zap.Logger
	client  *http.Client
	baseURL string
}

// NewMods creates a mod manager. The HTTP client has no global timeout;
// API calls get a per-request deadline from cfg.Mods.Timeout while mod
// downloads are bounded only by the parent context (large jars on slow
// links must not be killed mid-transfer).
func NewMods(cfg *config.Config, logger *zap.Logger) *Mods {
	return &Mods{
		cfg:     cfg,
		logger:  logger,
		client:  &http.Client{},
		baseURL: apiBase,
	}
}

// UpdateAll downloads the latest versions of all configured mods concurrently.
func (m *Mods) UpdateAll(ctx context.Context, force bool) *domain.ModUpdateResult {
	m.logger.Info("Starting mod update", zap.Bool("force", force))
	res := &domain.ModUpdateResult{
		UpdatedMods: []string{},
		FailedMods:  make(map[string]string),
		SkippedMods: []string{},
	}

	sources := m.cfg.Mods.ModrinthSources
	if len(sources) == 0 {
		return res
	}

	workers := min(m.cfg.Mods.ConcurrentDownloads, len(sources))

	var mu sync.Mutex
	var wg sync.WaitGroup
	jobs := make(chan string)

	for range workers {
		wg.Go(func() {
			for src := range jobs {
				updated, name, err := m.updateMod(ctx, src, force)
				mu.Lock()
				switch {
				case err != nil:
					res.FailedMods[name] = err.Error()
				case updated:
					res.UpdatedMods = append(res.UpdatedMods, name)
				default:
					res.SkippedMods = append(res.SkippedMods, name)
				}
				mu.Unlock()
			}
		})
	}

	for _, src := range sources {
		jobs <- src
	}
	close(jobs)
	wg.Wait()

	return res
}

// ListInstalled returns all .jar files in the mods directory.
func (m *Mods) ListInstalled() ([]domain.InstalledMod, error) {
	files, err := filepath.Glob(filepath.Join(m.cfg.Paths.Mods, "*.jar"))
	if err != nil {
		return nil, fmt.Errorf("failed to list mod files: %w", err)
	}

	mods := make([]domain.InstalledMod, 0, len(files))
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			return nil, fmt.Errorf("failed to stat mod %s: %w", file, err)
		}
		filename := filepath.Base(file)
		mods = append(mods, domain.InstalledMod{
			Name:     strings.TrimSuffix(filename, filepath.Ext(filename)),
			Size:     info.Size(),
			Modified: info.ModTime(),
		})
	}
	return mods, nil
}

// HealthCheck verifies mods directory and API connectivity. The API
// check is skipped when no sources are configured.
func (m *Mods) HealthCheck(ctx context.Context) []domain.HealthCheck {
	total := len(m.cfg.Mods.ModrinthSources)
	sourcesCheck := domain.HealthCheck{Name: "Mod sources", Status: domain.StatusOK, Message: fmt.Sprintf("%d sources", total)}
	if total == 0 {
		sourcesCheck.Status, sourcesCheck.Message = domain.StatusWarn, "None configured"
	}
	checks := []domain.HealthCheck{
		ui.CheckPath("Mods directory", m.cfg.Paths.Mods),
		sourcesCheck,
	}
	if total > 0 {
		checks = append(checks, m.checkAPI(ctx))
	}
	return checks
}

func (m *Mods) downloadMod(ctx context.Context, file modrinthFile, force bool) (bool, error) {
	if m.cfg.DryRun {
		m.logger.Info("Dry run: Would download mod", zap.String("filename", file.Filename))
		return true, nil
	}
	if err := os.MkdirAll(m.cfg.Paths.Mods, domain.DirPerm); err != nil {
		return false, err
	}

	finalPath := filepath.Join(m.cfg.Paths.Mods, file.Filename)
	if !force {
		if _, err := os.Stat(finalPath); err == nil {
			m.logger.Info("Mod up-to-date, skipping", zap.String("filename", file.Filename))
			return false, nil
		}
	}

	tmpFile, err := os.CreateTemp(m.cfg.Paths.Mods, ".tmp-*")
	if err != nil {
		return false, err
	}
	tmpPath := tmpFile.Name()

	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()

	err = m.withRetry(ctx, func() error {
		if _, err := tmpFile.Seek(0, 0); err != nil {
			return err
		}
		if err := tmpFile.Truncate(0); err != nil {
			return err
		}

		resp, err := m.get(ctx, file.URL)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			drainBody(resp.Body)
			return &domain.APIError{URL: file.URL, StatusCode: resp.StatusCode, Message: "download failed"}
		}

		_, err = io.Copy(tmpFile, resp.Body)
		return err
	})

	if closeErr := tmpFile.Close(); closeErr != nil {
		return false, fmt.Errorf("closing temporary file: %w", closeErr)
	}
	if err != nil {
		return false, err
	}

	if err := os.Rename(tmpPath, finalPath); err != nil {
		return false, err
	}

	success = true
	m.logger.Info("Downloaded mod", zap.String("filename", file.Filename))
	return true, nil
}

func (m *Mods) updateMod(ctx context.Context, modURL string, force bool) (updated bool, name string, err error) {
	var projectID string
	projectID, err = parseProjectID(modURL)
	if err != nil {
		return false, modURL, err
	}

	var file modrinthFile
	file, err = m.fetchLatestVersion(ctx, projectID)
	if err != nil {
		return false, projectID, err
	}

	updated, err = m.downloadMod(ctx, file, force)
	return updated, projectID, err
}
