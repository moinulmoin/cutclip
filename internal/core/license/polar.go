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

	PlanFree = "free"
	PlanPro  = "pro"
	PlanTeam = "team"

	PrefixV2Pro  = "CCV2P-"
	PrefixV2Team = "CCV2T-"
	PrefixV1     = "CC-"
)

type Status struct {
	IsPro           bool      `json:"isPro"`
	Plan            string    `json:"plan"` // "free", "pro", or "team"
	LicenseKeyHint  string    `json:"licenseKeyHint,omitempty"`
	ActivationID    string    `json:"activationId,omitempty"`
	BenefitID       string    `json:"benefitId,omitempty"`
	LastValidatedAt time.Time `json:"lastValidatedAt,omitempty"`
	OfflineGrace    bool      `json:"offlineGrace"`
	LegacyV1Key     bool      `json:"legacyV1Key"`
	Message         string    `json:"message,omitempty"`
}

type persistedLicense struct {
	LicenseKey      string    `json:"licenseKey"`
	ActivationID    string    `json:"activationId,omitempty"`
	BenefitID       string    `json:"benefitId,omitempty"`
	Plan            string    `json:"plan,omitempty"`
	LegacyV1Key     bool      `json:"legacyV1Key,omitempty"`
	LastValidatedAt time.Time `json:"lastValidatedAt"`
}

// Manager talks directly to Polar's public Customer Portal License Keys API
// (zero backend DB required), with 30-day offline grace and version-wise v2 benefit enforcement.
type Manager struct {
	opMu              sync.Mutex // Serialize online operations. Always acquire before mu.
	mu                sync.Mutex
	orgID             string
	baseURL           string
	storePath         string
	logger            *logging.Logger
	httpClient        *http.Client
	allowedV2Benefits map[string]string // benefit_id -> PlanPro | PlanTeam
	saved             *persistedLicense
	revalidatedOnce   bool // forces one online check per process start, so edited license files can't coast
}

func NewManager(dataDir, orgID, baseURL string, logger *logging.Logger) *Manager {
	if baseURL == "" {
		baseURL = DefaultPolarBaseURL
	}
	m := &Manager{
		orgID:             strings.TrimSpace(orgID),
		baseURL:           strings.TrimRight(baseURL, "/"),
		storePath:         filepath.Join(dataDir, "license.json"),
		logger:            logger,
		httpClient:        &http.Client{Timeout: 15 * time.Second},
		allowedV2Benefits: make(map[string]string),
	}
	m.load()
	return m
}

// SetAllowedV2Benefits enables strict CutClip v2 benefit enforcement so only v2 Pro / Team
// Polar benefits (e.g. CCV2P- and CCV2T-) unlock CutClip v2, while v1 CC- keys receive a
// friendly 50% upgrade prompt instead of a generic invalid key error.
func (m *Manager) SetAllowedV2Benefits(proBenefitID, teamBenefitID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.allowedV2Benefits = make(map[string]string)
	if id := strings.TrimSpace(proBenefitID); id != "" {
		m.allowedV2Benefits[id] = PlanPro
	}
	if id := strings.TrimSpace(teamBenefitID); id != "" {
		m.allowedV2Benefits[id] = PlanTeam
	}
}

func (m *Manager) enforceV2Locked() bool {
	return len(m.allowedV2Benefits) > 0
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

// IsLegacyV1Prefix detects legacy CutClip v1 keys (CC-...) while excluding v2 keys (CCV2P-, CCV2T-).
func IsLegacyV1Prefix(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	return strings.HasPrefix(upper, PrefixV1)
}

// InferPlanFromKey returns PlanTeam for CCV2T- keys and PlanPro otherwise.
func InferPlanFromKey(key string) string {
	upper := strings.ToUpper(strings.TrimSpace(key))
	if strings.HasPrefix(upper, PrefixV2Team) {
		return PlanTeam
	}
	return PlanPro
}

func activationLimitMessage(body []byte, code int) string {
	msg := "This license is already active on its maximum number of devices (2 for Pro, 5 for Team)."
	if detail := extractPolarError(body, code); detail != "" && !strings.HasPrefix(detail, "License verification failed") && !strings.HasPrefix(detail, "Invalid license key") {
		msg = detail + "."
	}
	return msg + " Deactivate CutClip on another device, then try again."
}

func v1UpgradeError() error {
	return fmt.Errorf("V1_UPGRADE_REQUIRED: That is a CutClip v1 license key. CutClip v1 stays yours forever — claim your 50%% off upgrade to CutClip v2 Pro ($14.50).")
}

// Activate registers a Polar license key on this machine.
// When v2 benefit IDs are configured, rejects non-v2 benefits (rolling back any activation slot)
// and surfaces a friendly v1 upgrade prompt for legacy CC- keys.
func (m *Manager) Activate(ctx context.Context, rawKey string) (Status, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	key := strings.TrimSpace(rawKey)
	if key == "" {
		return m.Status(), fmt.Errorf("please enter a license key")
	}
	if m.orgID == "" {
		return m.Status(), fmt.Errorf("Polar organization ID is not configured")
	}

	m.mu.Lock()
	var existingID string
	if m.saved != nil && m.saved.LicenseKey == key {
		existingID = m.saved.ActivationID
	}
	enforceV2 := m.enforceV2Locked()
	allowed := make(map[string]string, len(m.allowedV2Benefits))
	for k, v := range m.allowedV2Benefits {
		allowed[k] = v
	}
	m.mu.Unlock()

	if enforceV2 && IsLegacyV1Prefix(key) {
		return m.Status(), v1UpgradeError()
	}

	if existingID != "" {
		valid, benefit, err := m.validateKeyDirect(ctx, key, existingID)
		if err != nil {
			return m.Status(), fmt.Errorf("could not reach Polar: %w", err)
		}
		plan, ok := allowed[benefit]
		if valid && (!enforceV2 || ok) {
			if !enforceV2 {
				plan = InferPlanFromKey(key)
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.saved == nil || m.saved.LicenseKey != key || m.saved.ActivationID != existingID {
				return m.computeStatusLocked(), nil
			}
			refreshed := *m.saved
			refreshed.LastValidatedAt = time.Now()
			refreshed.BenefitID = benefit
			refreshed.Plan = plan
			if err := m.saveLocked(&refreshed); err != nil {
				return m.computeStatusLocked(), fmt.Errorf("could not save license: %w", err)
			}
			m.saved = &refreshed
			return m.computeStatusLocked(), nil
		}
		// Polar rejected the saved activation. Try registering the device again.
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
				Status    string `json:"status"`
				BenefitID string `json:"benefit_id"`
			} `json:"license_key"`
		}
		if err := json.Unmarshal(body, &resp); err != nil || resp.ID == "" || strings.TrimSpace(resp.LicenseKey.Status) == "" || strings.TrimSpace(resp.LicenseKey.BenefitID) == "" {
			if resp.ID != "" {
				m.releaseBestEffort(ctx, key, resp.ID)
			}
			return m.Status(), fmt.Errorf("Polar returned an incomplete response. Please try again.")
		}
		if resp.LicenseKey.Status != "granted" {
			return m.Status(), fmt.Errorf("license key is %s", resp.LicenseKey.Status)
		}

		plan := InferPlanFromKey(key)
		if enforceV2 {
			mappedPlan, ok := allowed[resp.LicenseKey.BenefitID]
			if !ok {
				// Release the activation slot we just opened so we never burn a v1/other product seat
				rbCode, _, rbErr := m.postJSON(ctx, "/deactivate", map[string]any{
					"key":             key,
					"organization_id": m.orgID,
					"activation_id":   resp.ID,
				})
				if (rbErr != nil || rbCode < 200 || rbCode >= 300) && m.logger != nil {
					m.logger.Warn("license", "could not roll back non-v2 activation %s (HTTP %d, err %v)", resp.ID, rbCode, rbErr)
				}
				return m.Status(), v1UpgradeError()
			}
			plan = mappedPlan
		}

		return m.installLicense(ctx, &persistedLicense{
			LicenseKey:      key,
			ActivationID:    resp.ID,
			BenefitID:       resp.LicenseKey.BenefitID,
			Plan:            plan,
			LastValidatedAt: time.Now(),
		})
	}

	if m.logger != nil {
		m.logger.Warn("license", "polar /activate returned HTTP %d: %s", code, extractPolarError(body, code))
	}

	// Historical v1 Polar benefits without limit_activations return HTTP 403 or 422 on /activate.
	// When v2 benefits are enforced, show the 50% upgrade prompt; otherwise allow dev/legacy fallback.
	if code == http.StatusForbidden || code == http.StatusUnprocessableEntity {
		ok, benefitID, vErr := m.validateKeyDirect(ctx, key, "")
		if ok && vErr == nil {
			if enforceV2 {
				if _, allowedOK := allowed[benefitID]; allowedOK {
					// A valid v2 key that Polar refused to activate (e.g. activation limit reached).
					// Never unlock without a device-bound activation, or one key could unlock unlimited machines.
					return m.Status(), fmt.Errorf("ACTIVATION_LIMIT: %s", activationLimitMessage(body, code))
				}
				return m.Status(), v1UpgradeError()
			}
			return m.installLicense(ctx, &persistedLicense{
				LicenseKey:      key,
				BenefitID:       benefitID,
				Plan:            InferPlanFromKey(key),
				LegacyV1Key:     true,
				LastValidatedAt: time.Now(),
			})
		}
	}

	return m.Status(), fmt.Errorf("%s", extractPolarError(body, code))
}

// RevalidateIfNeeded performs a heartbeat check at most once per 24h using increment_usage: 0.
// Never wipes a valid license on transient network / 5xx / 429 failures, and guards against
// concurrent Activate/Deactivate changes during the in-flight HTTP call.
func (m *Manager) RevalidateIfNeeded(ctx context.Context) Status {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	if m.saved == nil || m.saved.LicenseKey == "" || (m.enforceV2Locked() && m.saved.ActivationID == "") {
		st := m.computeStatusLocked()
		m.mu.Unlock()
		return st
	}
	if m.revalidatedOnce && !m.saved.LastValidatedAt.After(time.Now()) && time.Since(m.saved.LastValidatedAt) < RevalidateInterval {
		st := m.computeStatusLocked()
		m.mu.Unlock()
		return st
	}
	// Snapshot by value before releasing lock
	snapKey := m.saved.LicenseKey
	snapActivation := m.saved.ActivationID
	enforceV2 := m.enforceV2Locked()
	allowed := make(map[string]string, len(m.allowedV2Benefits))
	for k, v := range m.allowedV2Benefits {
		allowed[k] = v
	}
	m.mu.Unlock()

	valid, benefitID, err := m.validateKeyDirect(ctx, snapKey, snapActivation)
	if err == nil {
		m.mu.Lock()
		m.revalidatedOnce = true
		m.mu.Unlock()
	}
	if err != nil {
		// Inconclusive validation -> keep offline grace intact
		if m.logger != nil {
			m.logger.Warn("license", "revalidation deferred (keeping grace): %v", err)
		}
		return m.Status()
	}

	if valid && enforceV2 {
		if _, ok := allowed[benefitID]; !ok {
			valid = false
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	// Only apply result if the user has not switched or cleared the license while request was in flight
	if m.saved == nil || m.saved.LicenseKey != snapKey || m.saved.ActivationID != snapActivation {
		return m.computeStatusLocked()
	}
	if valid {
		m.saved.LastValidatedAt = time.Now()
		if benefitID != "" {
			m.saved.BenefitID = benefitID
			if mapped, ok := m.allowedV2Benefits[benefitID]; ok {
				m.saved.Plan = mapped
			}
		}
		_ = m.saveLocked(m.saved)
	} else {
		// Definitive 4xx / revoked / wrong-version response -> clear entitlement
		m.saved = nil
		_ = os.Remove(m.storePath)
	}
	return m.computeStatusLocked()
}

// Deactivate releases this machine's Polar activation slot so the user can transfer to a new computer.
// Preserves the local activation record if Polar fails to confirm release (offline/5xx) so slots are never leaked.
func (m *Manager) Deactivate(ctx context.Context) (Status, error) {
	m.opMu.Lock()
	defer m.opMu.Unlock()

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

// Save the replacement before releasing the previous device slot.
func (m *Manager) installLicense(ctx context.Context, next *persistedLicense) (Status, error) {
	m.mu.Lock()
	old := m.saved
	err := m.saveLocked(next)
	if err == nil {
		m.saved = next
	}
	st := m.computeStatusLocked()
	m.mu.Unlock()
	if err != nil {
		// Roll back only the newly opened slot.
		if next.ActivationID != "" && (old == nil || old.ActivationID != next.ActivationID) {
			m.releaseBestEffort(ctx, next.LicenseKey, next.ActivationID)
		}
		return st, fmt.Errorf("could not save license: %w", err)
	}
	if old != nil && old.LicenseKey != next.LicenseKey && old.ActivationID != "" {
		m.releaseBestEffort(ctx, old.LicenseKey, old.ActivationID)
	}
	return st, nil
}

func (m *Manager) releaseBestEffort(ctx context.Context, key, id string) {
	code, _, err := m.postJSON(ctx, "/deactivate", map[string]any{
		"key": key, "organization_id": m.orgID, "activation_id": id,
	})
	if (err != nil || ((code < 200 || code >= 300) && code != http.StatusNotFound)) && m.logger != nil {
		m.logger.Warn("license", "could not release activation %s (HTTP %d, err %v)", id, code, err)
	}
}

// validateKeyDirect returns (true, benefitID, nil) if granted, (false, "", nil) if definitively revoked/invalid,
// or (false, "", err) when the result is inconclusive.
func (m *Manager) validateKeyDirect(ctx context.Context, key, activationID string) (bool, string, error) {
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
		return false, "", err
	}
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone, http.StatusUnprocessableEntity:
		return false, "", nil
	}
	if code < 200 || code >= 300 {
		return false, "", fmt.Errorf("polar temporary error HTTP %d", code)
	}

	var resp struct {
		Status    string `json:"status"`
		BenefitID string `json:"benefit_id"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return false, "", err
	}
	switch resp.Status {
	case "revoked", "disabled":
		return false, "", nil
	case "granted":
		if strings.TrimSpace(resp.BenefitID) != "" {
			return true, resp.BenefitID, nil
		}
	}
	return false, "", fmt.Errorf("unexpected Polar validation response")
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
			Plan:    PlanFree,
			Message: "Free Plan — Unlimited single clips. Upgrade to Pro for batch exports & creator features.",
		}
	}

	now := time.Now()
	withinGrace := now.Sub(m.saved.LastValidatedAt) <= OfflineGracePeriod
	offlineGrace := now.Sub(m.saved.LastValidatedAt) > RevalidateInterval && withinGrace
	hint := maskKey(m.saved.LicenseKey)
	plan := m.saved.Plan
	if plan == "" {
		plan = InferPlanFromKey(m.saved.LicenseKey)
	}
	if m.enforceV2Locked() {
		// Plan comes from the Polar benefit, never from editable local fields.
		mapped, ok := m.allowedV2Benefits[m.saved.BenefitID]
		if !ok || m.saved.ActivationID == "" {
			return Status{
				IsPro:          false,
				Plan:           PlanFree,
				LicenseKeyHint: hint,
				Message:        "License needs to be re-activated. Connect to the internet and activate your CutClip v2 key.",
			}
		}
		plan = mapped
	}

	if !withinGrace {
		return Status{
			IsPro:           false,
			Plan:            PlanFree,
			LicenseKeyHint:  hint,
			LastValidatedAt: m.saved.LastValidatedAt,
			Message:         "Offline license grace expired. Connect to the internet to revalidate.",
		}
	}

	msg := "CutClip v2 Pro Active"
	if plan == PlanTeam {
		msg = "CutClip v2 Team Active"
	}

	return Status{
		IsPro:           true,
		Plan:            plan,
		LicenseKeyHint:  hint,
		ActivationID:    m.saved.ActivationID,
		BenefitID:       m.saved.BenefitID,
		LastValidatedAt: m.saved.LastValidatedAt,
		OfflineGrace:    offlineGrace,
		LegacyV1Key:     m.saved.LegacyV1Key,
		Message:         msg,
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

func (m *Manager) saveLocked(record *persistedLicense) error {
	raw, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.storePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.storePath)
}

func maskKey(key string) string {
	if len(key) <= 10 {
		return "****"
	}
	return key[:6] + "••••" + key[len(key)-4:]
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
