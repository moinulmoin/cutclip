package license

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakePolar is a minimal Polar customer-portal license API stub.
type fakePolar struct {
	activateBody, validateBody              string
	activateStatus                          int // HTTP status for /activate
	validateStatus                          int
	benefitID                               string
	activations, validations, deactivations atomic.Int32
	onDeactivate                            func(key, id string)
	deactivateStatus                        int
}

func (f *fakePolar) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/activate":
			f.activations.Add(1)
			w.WriteHeader(f.activateStatus)
			if f.activateBody != "" {
				_, _ = w.Write([]byte(f.activateBody))
			} else if f.activateStatus == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"id":          "act_new",
					"license_key": map[string]any{"status": "granted", "benefit_id": f.benefitID},
				})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"detail": "License key activation limit reached"})
			}
		case "/validate":
			f.validations.Add(1)
			w.WriteHeader(f.validateStatus)
			if f.validateBody != "" {
				_, _ = w.Write([]byte(f.validateBody))
			} else if f.validateStatus == http.StatusOK {
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "granted", "benefit_id": f.benefitID})
			}
		case "/deactivate":
			f.deactivations.Add(1)
			if f.onDeactivate != nil {
				var payload map[string]string
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
				}
				f.onDeactivate(payload["key"], payload["activation_id"])
			}
			if f.deactivateStatus != 0 {
				w.WriteHeader(f.deactivateStatus)
				return
			}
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

// Finding #2: edited license files (forged plan, no activation, wrong benefit) never grant Pro/Team.
func TestTamperedLicenseFileIsNotTrusted(t *testing.T) {
	cases := map[string]persistedLicense{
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

const (
	oldKey = "CCV2P-FIRST-KEY-0001"
	newKey = "CCV2P-SECOND-KEY-002"
)

func savedManager(t *testing.T, url, id string, at time.Time) *Manager {
	t.Helper()
	m := newEnforcingManager(t, url)
	raw, err := json.Marshal(persistedLicense{LicenseKey: oldKey, ActivationID: id, BenefitID: "ben_v2_pro", Plan: PlanPro, LastValidatedAt: at})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.storePath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	m.load()
	return m
}

func checkRecord(t *testing.T, path, key, id string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	var rec persistedLicense
	if err != nil || json.Unmarshal(raw, &rec) != nil || rec.LicenseKey != key || rec.ActivationID != id {
		t.Errorf("want saved %s/%s, got %s (read error %v)", key, id, raw, err)
	}
}

func TestSwitchKeySavesBeforeRelease(t *testing.T) {
	for _, code := range []int{204, 404, 500} {
		f := &fakePolar{activateStatus: 200, benefitID: "ben_v2_pro", deactivateStatus: code}
		var path string
		f.onDeactivate = func(key, id string) {
			if key != oldKey || id != "act_old" {
				t.Errorf("released %s/%s", key, id)
			}
			checkRecord(t, path, newKey, "act_new")
		}
		m := savedManager(t, f.server(t).URL, "act_old", time.Now())
		path = m.storePath
		st, err := m.Activate(context.Background(), newKey)
		if err != nil || !st.IsPro || f.deactivations.Load() != 1 {
			t.Errorf("release HTTP %d: status=%+v err=%v releases=%d", code, st, err, f.deactivations.Load())
		}
		checkRecord(t, path, newKey, "act_new")
	}
}

func TestSwitchKeyFailureKeepsSeat(t *testing.T) {
	for _, code := range []int{404, 500, 403, 422} {
		f := &fakePolar{activateStatus: code, validateStatus: 200, benefitID: "ben_v2_pro"}
		m := savedManager(t, f.server(t).URL, "act_old", time.Now())
		st, err := m.Activate(context.Background(), newKey)
		if err == nil || !st.IsPro || !m.Status().IsPro || f.deactivations.Load() != 0 {
			t.Errorf("HTTP %d: status=%+v err=%v releases=%d", code, st, err, f.deactivations.Load())
		}
		checkRecord(t, m.storePath, oldKey, "act_old")
	}
}

func TestSameKeyRevalidation(t *testing.T) {
	for _, code := range []int{200, 404, 408, 429, 500} {
		f := &fakePolar{activateStatus: 200, validateStatus: code, benefitID: "ben_v2_team"}
		m := savedManager(t, f.server(t).URL, "act_old", time.Now().Add(-time.Hour))
		st, err := m.Activate(context.Background(), " "+oldKey+" ")
		id, count := "act_old", int32(0)
		if code == 404 {
			id, count = "act_new", 1
		}
		if code == 408 || code == 429 || code == 500 {
			if err == nil || !strings.Contains(err.Error(), "could not reach Polar") {
				t.Errorf("HTTP %d: err=%v", code, err)
			}
		} else if err != nil || st.Plan != PlanTeam {
			t.Errorf("HTTP %d: status=%+v err=%v", code, st, err)
		}
		if !st.IsPro || f.activations.Load() != count || f.validations.Load() != 1 || f.deactivations.Load() != 0 {
			t.Errorf("HTTP %d: status=%+v activate=%d validate=%d deactivate=%d", code, st, f.activations.Load(), f.validations.Load(), f.deactivations.Load())
		}
		checkRecord(t, m.storePath, oldKey, id)
	}
}

func TestOfflineRevalidationPreservesRecord(t *testing.T) {
	srv := (&fakePolar{}).server(t)
	srv.Close()
	for _, id := range []string{"", "act_old"} {
		m := savedManager(t, srv.URL, id, time.Now().Add(time.Hour))
		st := m.RevalidateIfNeeded(context.Background())
		if st.IsPro != (id != "") || m.revalidatedOnce {
			t.Errorf("activation %q: status=%+v checked=%v", id, st, m.revalidatedOnce)
		}
		checkRecord(t, m.storePath, oldKey, id)
	}
}

func TestSwitchKeySaveFailureRollsBackNewSeat(t *testing.T) {
	f := &fakePolar{activateStatus: 200, benefitID: "ben_v2_pro"}
	f.onDeactivate = func(key, id string) {
		if key != newKey || id != "act_new" {
			t.Errorf("rolled back %s/%s", key, id)
		}
	}
	m := savedManager(t, f.server(t).URL, "act_old", time.Now())
	if err := os.Mkdir(m.storePath+".tmp", 0700); err != nil {
		t.Fatal(err)
	}
	st, err := m.Activate(context.Background(), newKey)
	if err == nil || !st.IsPro || st.ActivationID != "act_old" || f.deactivations.Load() != 1 {
		t.Errorf("status=%+v err=%v releases=%d", st, err, f.deactivations.Load())
	}
	checkRecord(t, m.storePath, oldKey, "act_old")
}

func TestValidateClassification(t *testing.T) {
	for _, tc := range []struct {
		name     string
		code     int
		body     string
		rejected bool
	}{
		{"timeout", 408, "", false}, {"server", 500, "", false}, {"rate limit", 429, "", false},
		{"conflict", 409, "", false}, {"too early", 425, "", false}, {"bad request", 400, "", false},
		{"unknown", 200, `{"status":"pending","benefit_id":"ben_v2_pro"}`, false},
		{"missing status", 200, `{}`, false}, {"malformed", 200, "{", false},
		{"empty benefit", 200, `{"status":"granted","benefit_id":""}`, false},
		{"missing", 404, "", true}, {"unauthorized", 401, "", true}, {"forbidden", 403, "", true},
		{"gone", 410, "", true}, {"unprocessable", 422, "", true},
		{"revoked", 200, `{"status":"revoked"}`, true}, {"disabled", 200, `{"status":"disabled"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakePolar{validateStatus: tc.code, validateBody: tc.body}
			m := savedManager(t, f.server(t).URL, "act_old", time.Now().Add(-2*RevalidateInterval))
			st := m.RevalidateIfNeeded(context.Background())
			if tc.rejected {
				if _, err := os.Stat(m.storePath); st.IsPro || m.saved != nil || !os.IsNotExist(err) {
					t.Fatalf("expected removal, status=%+v stat=%v", st, err)
				}
				return
			}
			if !st.IsPro || !st.OfflineGrace || m.revalidatedOnce {
				t.Errorf("expected unchanged grace, status=%+v checked=%v", st, m.revalidatedOnce)
			}
			checkRecord(t, m.storePath, oldKey, "act_old")
		})
	}
}

func TestIncompleteActivation(t *testing.T) {
	for name, body := range map[string]string{
		"empty status":    `{"id":"act_new","license_key":{"status":"","benefit_id":"ben_v2_pro"}}`,
		"missing benefit": `{"id":"act_new","license_key":{"status":"granted"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakePolar{activateStatus: 200, activateBody: body, onDeactivate: func(key, id string) {
				if key != newKey || id != "act_new" {
					t.Errorf("released %s/%s", key, id)
				}
			}}
			m := newEnforcingManager(t, f.server(t).URL)
			st, err := m.Activate(context.Background(), newKey)
			if err == nil || !strings.Contains(err.Error(), "incomplete response") || st.IsPro || f.deactivations.Load() != 1 {
				t.Errorf("status=%+v err=%v releases=%d", st, err, f.deactivations.Load())
			}
			if _, err := os.Stat(m.storePath); !os.IsNotExist(err) {
				t.Errorf("expected no file, stat=%v", err)
			}
		})
	}
}

func TestConcurrentLicenseOperations(t *testing.T) {
	f := &fakePolar{activateStatus: 200, validateStatus: 200, benefitID: "ben_v2_pro"}
	m := savedManager(t, f.server(t).URL, "act_old", time.Now())
	ctx := context.Background()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := m.Activate(ctx, newKey); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() { m.RevalidateIfNeeded(ctx) })
		wg.Go(func() {
			if _, err := m.Deactivate(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if st := m.Status(); st.IsPro {
		if st.ActivationID == "" {
			t.Fatal("missing activation")
		}
		checkRecord(t, m.storePath, newKey, st.ActivationID)
	} else if _, err := os.Stat(m.storePath); !os.IsNotExist(err) || m.saved != nil {
		t.Fatalf("expected Free with no record, stat=%v", err)
	}
}
