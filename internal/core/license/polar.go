package license

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/machine"
)

const (
	DefaultPolarBaseURL = "https://api.polar.sh/v1/customer-portal/license-keys"
	OfflineGracePeriod  = 30 * 24 * time.Hour
	RevalidateInterval  = 24 * time.Hour
)

type Status struct {
	IsPro           bool      `json:"isPro"`
	LicenseKeyHint  string    `json:"licenseKeyHint,omitempty"`
	ActivationID    string    `json:"activationId,omitempty"`
	LastValidatedAt time.Time `json:"lastValidatedAt,omitempty"`
	OfflineGrace    bool      `json:"offlineGrace"`
	LegacyV1Key     bool      `json:"legacyV1Key"`
	Message         string    `json:"message,omitempty"`
}

type persistedLicense struct {
	LicenseKey      string    `json:"licenseKey"`
	ActivationID    string    `json:"activationId,omitempty"`
	LegacyV1Key     bool      `json:"legacyV1Key,omitempty"`
	LastValidatedAt time.Time `json:"lastValidatedAt"`
}

// Manager talks directly to Polar's public Customer Portal License Keys API
// (zero backend DB required), with 30-day offline grace and v1 lifetime grandfathering.
type Manager struct {
	mu             sync.Mutex
	orgID          string
	baseURL        string
	storePath      string
	logger         *logging.Logger
	httpClient     *http.Client
	saved          *persistedLicense
}

func NewManager(dataDir, orgID, baseURL string, logger *logging.Logger) *Manager {
	if baseURL == "" {
		baseURL = DefaultPolarBaseURL
	}
	m := &Manager{
		orgID:      strings.TrimSpace(orgID),
		baseURL:    strings.TrimRight(baseURL, "/"),
		storePath:  filepath.Join(dataDir, "license.json"),
		logger:     logger,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
	m.load()
	return m
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.computeStatusLocked()
}

func (m *Manager) IsPro() bool {
	return m.Status().IsPro
}

// Reload re-reads persisted license state from disk so long-lived sibling processes
// (such as `cutclip --mcp`) immediately observe GUI activations or revocations.
func (m *Manager) Reload() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saved = nil
	m.load()
	return m.computeStatusLocked()
}

// Activate registers a Polar license key on this machine.
// If the Polar benefit has no activation limit configured (403 on /activate — e.g. historical v1 lifetime keys),
// falls back cleanly to /validate so existing paying customers are grandfathered seamlessly.
func (m *Manager) Activate(ctx context.Context, rawKey string) (Status, error) {
	key := strings.TrimSpace(rawKey)
	if key == "" {
		return m.Status(), fmt.Errorf("please enter a license key")
	}
	if m.orgID == "" {
		return m.Status(), fmt.Errorf("Polar organization ID is not configured")
	}

	deviceID := machine.ID()
	payload := map[string]any{
		"key":             key,
		"organization_id": m.orgID,
		"label":           "CutClip-" + deviceID[:8],
		"conditions": map[string]any{
			"device_id": deviceID,
		},
	}

	code, body, err := m.postJSON(ctx, "/activate", payload)
	if err != nil {
		return m.Status(), fmt.Errorf("could not reach Polar: %w", err)
	}

	if code >= 200 && code < 300 {
		var resp struct {
			ID         string `json:"id"`
			LicenseKey struct {
				Status string `json:"status"`
			} `json:"license_key"`
		}
		if err := json.Unmarshal(body, &resp); err == nil && resp.ID != "" {
			if resp.LicenseKey.Status != "" && resp.LicenseKey.Status != "granted" {
				return m.Status(), fmt.Errorf("license key is %s", resp.LicenseKey.Status)
			}
			m.mu.Lock()
			m.saved = &persistedLicense{
				LicenseKey:      key,
				ActivationID:    resp.ID,
				LastValidatedAt: time.Now(),
			}
			m.saveLocked()
			st := m.computeStatusLocked()
			m.mu.Unlock()
			return st, nil
		}
	}

	if m.logger != nil {
		m.logger.Warn("license", "polar /activate returned HTTP %d: %s", code, extractPolarError(body, code))
	}

	// Historical v1 Polar benefits without limit_activations return HTTP 403 or 422 on /activate.
	// Fall back cleanly to /validate with increment_usage: 0 so existing lifetime buyers are grandfathered.
	if code == http.StatusForbidden || code == http.StatusUnprocessableEntity {
		if ok, vErr := m.validateKeyDirect(ctx, key, ""); ok && vErr == nil {
			m.mu.Lock()
			m.saved = &persistedLicense{
				LicenseKey:      key,
				LegacyV1Key:     true,
				LastValidatedAt: time.Now(),
			}
			m.saveLocked()
			st := m.computeStatusLocked()
			m.mu.Unlock()
			return st, nil
		}
	}

	return m.Status(), fmt.Errorf("%s", extractPolarError(body, code))
}

// RevalidateIfNeeded performs a heartbeat check at most once per 24h using increment_usage: 0.
// Never wipes a valid license on transient network / 5xx / 429 failures, and guards against
// concurrent Activate/Deactivate changes during the in-flight HTTP call.
func (m *Manager) RevalidateIfNeeded(ctx context.Context) Status {
	m.mu.Lock()
	if m.saved == nil || m.saved.LicenseKey == "" {
		st := m.computeStatusLocked()
		m.mu.Unlock()
		return st
	}
	if time.Since(m.saved.LastValidatedAt) < RevalidateInterval {
		st := m.computeStatusLocked()
		m.mu.Unlock()
		return st
	}
	// Snapshot by value before releasing lock
	snapKey := m.saved.LicenseKey
	snapActivation := m.saved.ActivationID
	m.mu.Unlock()

	valid, err := m.validateKeyDirect(ctx, snapKey, snapActivation)
	if err != nil {
		// Transient network / 5xx / 429 -> keep offline grace intact
		if m.logger != nil {
			m.logger.Warn("license", "revalidation deferred (keeping grace): %v", err)
		}
		return m.Status()
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	// Only apply result if the user has not switched or cleared the license while request was in flight
	if m.saved == nil || m.saved.LicenseKey != snapKey || m.saved.ActivationID != snapActivation {
		return m.computeStatusLocked()
	}
	if valid {
		m.saved.LastValidatedAt = time.Now()
		m.saveLocked()
	} else {
		// Definitive 4xx / revoked response -> clear entitlement
		m.saved = nil
		_ = os.Remove(m.storePath)
	}
	return m.computeStatusLocked()
}

// Deactivate releases this machine's Polar activation slot so the user can transfer to a new computer.
// Preserves the local activation record if Polar fails to confirm release (offline/5xx) so slots are never leaked.
func (m *Manager) Deactivate(ctx context.Context) (Status, error) {
	m.mu.Lock()
	if m.saved == nil {
		st := m.computeStatusLocked()
		m.mu.Unlock()
		return st, nil
	}
	snapKey := m.saved.LicenseKey
	snapActivation := m.saved.ActivationID
	m.mu.Unlock()

	if snapActivation != "" && m.orgID != "" {
		payload := map[string]any{
			"key":             snapKey,
			"organization_id": m.orgID,
			"activation_id":   snapActivation,
		}
		code, body, err := m.postJSON(ctx, "/deactivate", payload)
		if err != nil {
			return m.Status(), fmt.Errorf("could not reach Polar to release device slot: %w", err)
		}
		// 2xx = released; 404 = activation already removed on Polar side
		if (code < 200 || code >= 300) && code != http.StatusNotFound {
			return m.Status(), fmt.Errorf("Polar failed to release activation: %s", extractPolarError(body, code))
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.saved != nil && m.saved.LicenseKey == snapKey && m.saved.ActivationID == snapActivation {
		m.saved = nil
		_ = os.Remove(m.storePath)
	}
	return m.computeStatusLocked(), nil
}

// validateKeyDirect returns (true, nil) if granted, (false, nil) if definitively revoked/invalid,
// or (false, err) on transient network/5xx/429 failure.
func (m *Manager) validateKeyDirect(ctx context.Context, key, activationID string) (bool, error) {
	payload := map[string]any{
		"key":             key,
		"organization_id": m.orgID,
		"increment_usage": 0, // CRITICAL: never increment usage on periodic validation heartbeats
	}
	if activationID != "" {
		payload["activation_id"] = activationID
		payload["conditions"] = map[string]any{
			"device_id": machine.ID(),
		}
	}

	code, body, err := m.postJSON(ctx, "/validate", payload)
	if err != nil {
		return false, err
	}
	if code == http.StatusTooManyRequests || code >= 500 {
		return false, fmt.Errorf("polar temporary error HTTP %d", code)
	}
	if code >= 400 {
		return false, nil
	}

	var resp struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return false, err
	}
	return resp.Status == "granted", nil
}

func (m *Manager) postJSON(ctx context.Context, path string, payload any) (int, []byte, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+path, bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := m.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
	return resp.StatusCode, body, err
}

func (m *Manager) computeStatusLocked() Status {
	if m.saved == nil || m.saved.LicenseKey == "" {
		return Status{
			IsPro:   false,
			Message: "Free Plan — Unlimited single clips. Upgrade to Pro for batch exports & creator features.",
		}
	}

	withinGrace := time.Since(m.saved.LastValidatedAt) <= OfflineGracePeriod
	offlineGrace := time.Since(m.saved.LastValidatedAt) > RevalidateInterval && withinGrace
	hint := maskKey(m.saved.LicenseKey)

	if !withinGrace {
		return Status{
			IsPro:           false,
			LicenseKeyHint:  hint,
			LastValidatedAt: m.saved.LastValidatedAt,
			Message:         "Offline license grace expired. Connect to the internet to revalidate.",
		}
	}

	return Status{
		IsPro:           true,
		LicenseKeyHint:  hint,
		ActivationID:    m.saved.ActivationID,
		LastValidatedAt: m.saved.LastValidatedAt,
		OfflineGrace:    offlineGrace,
		LegacyV1Key:     m.saved.LegacyV1Key,
		Message:         "CutClip Pro Active",
	}
}

func (m *Manager) load() {
	raw, err := os.ReadFile(m.storePath)
	if err != nil {
		return
	}
	var saved persistedLicense
	if err := json.Unmarshal(raw, &saved); err == nil && saved.LicenseKey != "" {
		m.saved = &saved
	}
}

func (m *Manager) saveLocked() {
	if m.saved == nil {
		return
	}
	raw, err := json.MarshalIndent(m.saved, "", "  ")
	if err != nil {
		return
	}
	tmp := m.storePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err == nil {
		_ = os.Rename(tmp, m.storePath)
	}
}

func maskKey(key string) string {
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + "••••" + key[len(key)-4:]
}

func extractPolarError(body []byte, code int) string {
	var parsed struct {
		Detail any `json:"detail"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Detail != nil {
		if s, ok := parsed.Detail.(string); ok && s != "" {
			return s
		}
	}
	if code == http.StatusNotFound || code == http.StatusUnprocessableEntity {
		return "Invalid license key. Please double-check and try again."
	}
	return fmt.Sprintf("License verification failed (HTTP %d)", code)
}
