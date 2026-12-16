package license

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPolarActivateAndValidateIncrementZero(t *testing.T) {
	var sawIncrementZero bool
	var validateStatus = http.StatusOK

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)

		switch r.URL.Path {
		case "/activate":
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "act_123",
				"license_key": map[string]any{
					"status":     "granted",
					"benefit_id": "ben_v2_pro",
				},
			})
		case "/validate":
			if v, ok := body["increment_usage"].(float64); ok && v == 0 {
				sawIncrementZero = true
			}
			w.WriteHeader(validateStatus)
			if validateStatus == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":     "granted",
					"benefit_id": "ben_v2_pro",
				})
			}
		case "/deactivate":
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), "org_test", srv.URL, nil)
	mgr.SetAllowedV2Benefits("ben_v2_pro", "ben_v2_team")
	st, err := mgr.Activate(context.Background(), "CCV2P-TEST-KEY-1234")
	if err != nil || !st.IsPro || st.Plan != PlanPro || st.ActivationID != "act_123" {
		t.Fatalf("activate failed: st=%+v err=%v", st, err)
	}

	// Force revalidation past 24h interval with transient 503 -> must preserve Pro grace!
	mgr.mu.Lock()
	mgr.saved.LastValidatedAt = time.Now().Add(-48 * time.Hour)
	mgr.mu.Unlock()
	validateStatus = http.StatusServiceUnavailable

	st = mgr.RevalidateIfNeeded(context.Background())
	if !sawIncrementZero {
		t.Fatalf("expected increment_usage: 0 on /validate heartbeat")
	}
	if !st.IsPro || !st.OfflineGrace {
		t.Fatalf("transient 503 must preserve offline grace, got %+v", st)
	}

	// Definitive 404 (revoked) -> must clear entitlement
	validateStatus = http.StatusNotFound
	st = mgr.RevalidateIfNeeded(context.Background())
	if st.IsPro || st.Plan != PlanFree {
		t.Fatalf("definitive 404 must clear entitlement, got %+v", st)
	}

	// Deactivate failure (503) must preserve local license so activation slot is never leaked
	mgr2 := NewManager(t.TempDir(), "org_test", srv.URL, nil)
	if _, err := mgr2.Activate(context.Background(), "CCV2P-TEST-KEY-5678"); err != nil {
		t.Fatalf("activate failed: %v", err)
	}
	srvFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srvFail.Close()
	mgr2.baseURL = srvFail.URL

	if stFail, err := mgr2.Deactivate(context.Background()); err == nil || !stFail.IsPro {
		t.Fatalf("expected deactivate 503 to return error and preserve local Pro state, got st=%+v err=%v", stFail, err)
	}
}

func TestPolarV2BenefitEnforcementAndV1UpgradePrompt(t *testing.T) {
	var deactivatedID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/activate":
			key, _ := body["key"].(string)
			benID := "ben_v1_legacy"
			if strings.HasPrefix(key, "CCV2T-") {
				benID = "ben_v2_team"
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "act_999",
				"license_key": map[string]any{
					"status":     "granted",
					"benefit_id": benID,
				},
			})
		case "/deactivate":
			deactivatedID, _ = body["activation_id"].(string)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), "org_test", srv.URL, nil)
	mgr.SetAllowedV2Benefits("ben_v2_pro", "ben_v2_team")

	// 1. Legacy CC- key rejected immediately before hitting Polar
	if st, err := mgr.Activate(context.Background(), "CC-OLDV1-KEY-1111"); err == nil || !strings.Contains(err.Error(), "V1_UPGRADE_REQUIRED") || st.IsPro {
		t.Fatalf("expected V1_UPGRADE_REQUIRED for CC- key, got st=%+v err=%v", st, err)
	}

	// 2. Unknown prefix returning non-v2 benefit_id is rejected AND rolls back its Polar activation slot
	if st, err := mgr.Activate(context.Background(), "OTHER-KEY-2222"); err == nil || !strings.Contains(err.Error(), "V1_UPGRADE_REQUIRED") || st.IsPro {
		t.Fatalf("expected V1_UPGRADE_REQUIRED for non-v2 benefit_id, got st=%+v err=%v", st, err)
	}
	if deactivatedID != "act_999" {
		t.Fatalf("expected rejected activation slot act_999 to be deactivated, got %q", deactivatedID)
	}

	// 3. Valid CCV2T- Team key activates cleanly with PlanTeam
	st, err := mgr.Activate(context.Background(), "CCV2T-TEAM-KEY-3333")
	if err != nil || !st.IsPro || st.Plan != PlanTeam || st.BenefitID != "ben_v2_team" {
		t.Fatalf("expected CCV2T- Team activation, got st=%+v err=%v", st, err)
	}
}

func TestPolarLegacyV1FallbackWhenV2BenefitsUnset(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/activate":
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{"detail": "License key does not require activation."})
		case "/validate":
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "granted", "benefit_id": "ben_v1"})
		}
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), "org_test", srv.URL, nil)
	st, err := mgr.Activate(context.Background(), "LEGACY-V1-KEY-9999")
	if err != nil || !st.IsPro || !st.LegacyV1Key {
		t.Fatalf("expected fallback when v2 benefits unset, got st=%+v err=%v", st, err)
	}
}
