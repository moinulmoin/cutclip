package proxycfg

import (
	"strings"
	"testing"
	"time"
)

func TestProxyConfigValidationPersistenceAndRedaction(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)

	if mgr.ActiveURL() != "" {
		t.Fatalf("expected direct mode by default, got %q", mgr.ActiveURL())
	}
	if mgr.BatchDelay() != DefaultBatchDelaySec*time.Second {
		t.Fatalf("expected default batch delay %ds, got %v", DefaultBatchDelaySec, mgr.BatchDelay())
	}
	if _, err := mgr.Save(Config{Enabled: true, ProxyURL: "ftp://bad.example:21"}); err == nil {
		t.Fatal("expected unsupported ftp proxy scheme to fail")
	}
	if _, err := mgr.Save(Config{Enabled: true, ProxyURL: ""}); err == nil {
		t.Fatal("expected empty URL with Enabled=true to fail")
	}
	if _, err := mgr.Save(Config{CookiesBrowser: "opera_bad"}); err == nil {
		t.Fatal("expected unsupported browser to fail")
	}
	if _, err := mgr.Save(Config{CookiesBrowser: "chrome", CookiesProfile: "Default;rm -rf /"}); err == nil {
		t.Fatal("expected unsafe profile characters to fail")
	}

	saved, err := mgr.Save(Config{
		Enabled:        true,
		ProxyURL:       "socks5h://user:supersecret@127.0.0.1:1080",
		CookiesBrowser: "Chrome",
		CookiesProfile: "Profile 2",
		BatchDelaySec:  5,
	})
	if err != nil {
		t.Fatalf("Save socks5h + cookies failed: %v", err)
	}
	if !saved.Enabled || strings.Contains(saved.DisplayURL, "supersecret") {
		t.Fatalf("expected redacted DisplayURL, got %+v", saved)
	}
	if mgr.ActiveCookiesSpec() != "chrome:Profile 2" {
		t.Fatalf("expected chrome:Profile 2 cookies spec, got %q", mgr.ActiveCookiesSpec())
	}
	if mgr.BatchDelay() != 5*time.Second {
		t.Fatalf("expected 5s batch delay, got %v", mgr.BatchDelay())
	}

	// Reload from disk in a fresh Manager instance
	reloaded := NewManager(dir)
	if reloaded.ActiveURL() != "socks5h://user:supersecret@127.0.0.1:1080" {
		t.Fatalf("expected persisted proxy URL, got %q", reloaded.ActiveURL())
	}
	if reloaded.ActiveCookiesSpec() != "chrome:Profile 2" {
		t.Fatalf("expected persisted cookies spec, got %q", reloaded.ActiveCookiesSpec())
	}
	if reloaded.BatchDelay() != 5*time.Second {
		t.Fatalf("expected persisted batch delay 5s, got %v", reloaded.BatchDelay())
	}
}
