package license

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakePolar is a minimal Polar customer-portal license API stub.
type fakePolar struct {
	activateStatus int // HTTP status for /activate
	validateStatus int
	benefitID      string
	deactivations  atomic.Int32
}

func (f *fakePolar) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/activate":
			w.WriteHeader(f.activateStatus)
			if f.activateStatus == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"id":          "act_new",
					"license_key": map[string]any{"status": "granted", "benefit_id": f.benefitID},
				})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"detail": "License key activation limit reached"})
			}
		case "/validate":
			w.WriteHeader(f.validateStatus)
			if f.validateStatus == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "granted", "benefit_id": f.benefitID})
			}
		case "/deactivate":
			f.deactivations.Add(1)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newEnforcingManager(t *testing.T, baseURL string) *Manager {
	t.Helper()
	m := NewManager(t.TempDir(), "org_test", baseURL, nil)
	m.SetAllowedV2Benefits("ben_v2_pro", "ben_v2_team")
	return m
}

// Finding #1: a valid v2 key at its activation limit must not unlock Pro via the validate fallback.
func TestActivationLimitReachedDoesNotUnlock(t *testing.T) {
	for _, code := range []int{http.StatusForbidden, http.StatusUnprocessableEntity} {
		f := &fakePolar{activateStatus: code, validateStatus: http.StatusOK, benefitID: "ben_v2_pro"}
		m := newEnforcingManager(t, f.server(t).URL)
		st, err := m.Activate(context.Background(), "CCV2P-SHARED-KEY-0001")
		if err == nil || st.IsPro {
			t.Fatalf("HTTP %d: expected activation-limit error and no Pro, got st=%+v err=%v", code, st, err)
		}
		if !strings.HasPrefix(err.Error(), "ACTIVATION_LIMIT:") {
			t.Fatalf("HTTP %d: expected ACTIVATION_LIMIT error, got %v", code, err)
		}
	}
}

// Finding #2: edited license files (future timestamp, forged plan, no activation, wrong benefit) never grant Pro/Team.
func TestTamperedLicenseFileIsNotTrusted(t *testing.T) {
	cases := map[string]persistedLicense{
		"future timestamp": {LicenseKey: "CCV2P-X-1234567890", ActivationID: "act_1", BenefitID: "ben_v2_pro", Plan: PlanPro, LastValidatedAt: time.Now().Add(365 * 24 * time.Hour)},
		"no activation id": {LicenseKey: "CCV2P-X-1234567890", BenefitID: "ben_v2_pro", Plan: PlanPro, LastValidatedAt: time.Now()},
		"unknown benefit":  {LicenseKey: "CCV2P-X-1234567890", ActivationID: "act_1", BenefitID: "ben_v1", Plan: PlanPro, LastValidatedAt: time.Now()},
		"missing benefit":  {LicenseKey: "CCV2P-X-1234567890", ActivationID: "act_1", Plan: PlanTeam, LastValidatedAt: time.Now()},
	}
	for name, rec := range cases {
		dir := t.TempDir()
		raw, _ := json.Marshal(rec)
		if err := os.WriteFile(dir+"/license.json", raw, 0o600); err != nil {
			t.Fatal(err)
		}
		m := NewManager(dir, "org_test", "http://127.0.0.1:1", nil)
		m.SetAllowedV2Benefits("ben_v2_pro", "ben_v2_team")
		if st := m.Status(); st.IsPro {
			t.Errorf("%s: tampered license must not be Pro, got %+v", name, st)
		}
	}

	// Forged plan "team" on a Pro benefit reports Pro, not Team.
	dir := t.TempDir()
	raw, _ := json.Marshal(persistedLicense{LicenseKey: "CCV2P-X-1234567890", ActivationID: "act_1", BenefitID: "ben_v2_pro", Plan: PlanTeam, LastValidatedAt: time.Now()})
	_ = os.WriteFile(dir+"/license.json", raw, 0o600)
	m := NewManager(dir, "org_test", "http://127.0.0.1:1", nil)
	m.SetAllowedV2Benefits("ben_v2_pro", "ben_v2_team")
	if st := m.Status(); st.Plan != PlanPro {
		t.Errorf("forged team plan: want plan %q, got %+v", PlanPro, st)
	}
}

// Finding #2: the first revalidation after start always goes online, so a forged recent record is wiped.
func TestStartupRevalidationWipesRejectedKey(t *testing.T) {
	f := &fakePolar{validateStatus: http.StatusNotFound}
	srv := f.server(t)
	dir := t.TempDir()
	raw, _ := json.Marshal(persistedLicense{LicenseKey: "CCV2P-FAKE-123456", ActivationID: "act_1", BenefitID: "ben_v2_pro", Plan: PlanPro, LastValidatedAt: time.Now().Add(-time.Minute)})
	_ = os.WriteFile(dir+"/license.json", raw, 0o600)
	m := NewManager(dir, "org_test", srv.URL, nil)
	m.SetAllowedV2Benefits("ben_v2_pro", "ben_v2_team")
	if st := m.RevalidateIfNeeded(context.Background()); st.IsPro {
		t.Fatalf("forged key must be cleared on startup revalidation, got %+v", st)
	}
	if _, err := os.Stat(dir + "/license.json"); !os.IsNotExist(err) {
		t.Fatalf("license.json should be removed, stat err=%v", err)
	}
}

// Finding #4: activating while a license is saved releases the old activation first.
func TestReactivationReleasesPreviousSeat(t *testing.T) {
	f := &fakePolar{activateStatus: http.StatusOK, validateStatus: http.StatusOK, benefitID: "ben_v2_pro"}
	m := newEnforcingManager(t, f.server(t).URL)
	if _, err := m.Activate(context.Background(), "CCV2P-FIRST-KEY-0001"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Activate(context.Background(), "CCV2P-SECOND-KEY-002"); err != nil {
		t.Fatal(err)
	}
	if got := f.deactivations.Load(); got != 1 {
		t.Fatalf("expected the first activation to be released once, got %d deactivations", got)
	}
}
