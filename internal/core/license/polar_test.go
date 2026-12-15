package license

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
					"status": "granted",
				},
			})
		case "/validate":
			if v, ok := body["increment_usage"].(float64); ok && v == 0 {
				sawIncrementZero = true
			}
			w.WriteHeader(validateStatus)
			if validateStatus == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "granted"})
			}
		case "/deactivate":
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), "org_test", srv.URL, nil)
	st, err := mgr.Activate(context.Background(), "CUTCLIP-TEST-KEY-1234")
	if err != nil || !st.IsPro || st.ActivationID != "act_123" {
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
	if st.IsPro {
		t.Fatalf("definitive 404 must clear entitlement, got %+v", st)
	}
	// 3. Deactivate failure (503) must preserve local license so activation slot is never leaked
	mgr2 := NewManager(t.TempDir(), "org_test", srv.URL, nil)
	if _, err := mgr2.Activate(context.Background(), "CUTCLIP-TEST-KEY-5678"); err != nil {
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

func TestPolarLegacyV1GrandfatherFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/activate":
			// Historical v1 Polar benefit without limit_activations returns 403
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{"detail": "License key does not require activation."})
		case "/validate":
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "granted"})
		}
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), "org_test", srv.URL, nil)
	st, err := mgr.Activate(context.Background(), "LEGACY-V1-KEY-9999")
	if err != nil || !st.IsPro || !st.LegacyV1Key {
		t.Fatalf("expected v1 grandfather fallback to succeed, got st=%+v err=%v", st, err)
	}
}
