package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"craftops/internal/buildinfo"
	"craftops/internal/domain"
)

const (
	apiBase       = "https://api.modrinth.com/v2"
	apiHealthName = "Modrinth API"
)

// requestCtx bounds a metadata/health API call by cfg.Mods.Timeout.
func (m *Mods) requestCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, time.Duration(m.cfg.Mods.Timeout)*time.Second)
}

func (m *Mods) withRetry(ctx context.Context, op func() error) error {
	maxRetries := m.cfg.Mods.MaxRetries
	delay := time.Duration(m.cfg.Mods.RetryDelay * float64(time.Second))
	var apiErr *domain.APIError
	var err error
	for attempt := range maxRetries + 1 {
		if err = op(); err == nil {
			return nil
		}
		if errors.As(err, &apiErr) && !apiErr.IsRetryable() {
			return err
		}
		if attempt < maxRetries {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
	}
	return err
}

// drainBody discards a bounded amount of an error response body so the
// underlying connection can be reused by the next retry instead of
// paying for a fresh TCP/TLS handshake.
func drainBody(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 1<<20))
}

// get performs a GET request with the Modrinth user agent.
func (m *Mods) get(ctx context.Context, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "craftops/"+buildinfo.Version)
	return m.client.Do(req)
}

// parseProjectID extracts the Modrinth slug from a full URL or bare slug.
func parseProjectID(raw string) (string, error) {
	if raw == "" {
		return "", errors.New("empty mod source")
	}
	if !strings.Contains(raw, "/") {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid Modrinth URL %q: %w", raw, err)
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, segment := range segments {
		if segment == "mod" && i+1 < len(segments) && segments[i+1] != "" {
			return segments[i+1], nil
		}
	}
	return "", fmt.Errorf("invalid Modrinth URL: %s", raw)
}

type modrinthFile struct {
	URL      string `json:"url"`
	Filename string `json:"filename"`
}

type modrinthVersion struct {
	Files []modrinthFile `json:"files"`
}

func (m *Mods) fetchLatestVersion(ctx context.Context, projectID string) (modrinthFile, error) {
	ctx, cancel := m.requestCtx(ctx)
	defer cancel()

	q := url.Values{}
	q.Set("game_versions", "[\""+m.cfg.Minecraft.Version+"\"]")
	q.Set("loaders", "[\""+m.cfg.Minecraft.Modloader+"\"]")
	apiURL := fmt.Sprintf("%s/project/%s/version?%s", m.baseURL, projectID, q.Encode())

	var versions []modrinthVersion
	if err := m.withRetry(ctx, func() error {
		resp, err := m.get(ctx, apiURL)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			drainBody(resp.Body)
			return &domain.APIError{URL: apiURL, StatusCode: resp.StatusCode, Message: "request failed"}
		}
		return json.NewDecoder(resp.Body).Decode(&versions)
	}); err != nil {
		return modrinthFile{}, err
	}
	if len(versions) == 0 {
		return modrinthFile{}, errors.New("no compatible versions found")
	}

	if len(versions[0].Files) == 0 {
		return modrinthFile{}, errors.New("no files in version")
	}

	file := versions[0].Files[0]
	if err := validateRemoteFile(file); err != nil {
		return modrinthFile{}, err
	}

	return file, nil
}

// validateRemoteFile rejects Modrinth-supplied filenames and download URLs.
// Both values are remote-controlled (any project author can publish them),
// so they must never be trusted: the filename is joined under the mods
// directory and the fetched URL's bytes land in the JVM's load path.
func validateRemoteFile(file modrinthFile) error {
	filename := file.Filename
	if filename == "" ||
		filename != filepath.Base(filename) ||
		strings.ContainsAny(filename, `\/`) ||
		strings.HasPrefix(filename, ".") {
		return fmt.Errorf("modrinth returned unsafe filename %q", filename)
	}

	downloadURL, err := url.Parse(file.URL)
	if err != nil || downloadURL.Scheme != "https" || downloadURL.Host == "" {
		return fmt.Errorf("modrinth returned unsafe download URL %q", file.URL)
	}
	return nil
}

func (m *Mods) checkAPI(ctx context.Context) domain.HealthCheck {
	ctx, cancel := m.requestCtx(ctx)
	defer cancel()

	resp, err := m.get(ctx, m.baseURL)
	if err != nil {
		return domain.HealthCheck{Name: apiHealthName, Status: domain.StatusError, Message: "Connection failed"}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return domain.HealthCheck{Name: apiHealthName, Status: domain.StatusWarn, Message: fmt.Sprintf("Status %d", resp.StatusCode)}
	}
	return domain.HealthCheck{Name: apiHealthName, Status: domain.StatusOK, Message: "Connected"}
}
