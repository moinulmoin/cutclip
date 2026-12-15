package proxycfg

import (
	"strings"
	"testing"
)

func TestProxyConfigValidationPersistenceAndRedaction(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)

	if mgr.ActiveURL() != "" {
		t.Fatalf("expected direct mode by default, got %q", mgr.ActiveURL())
	}
	if _, err := mgr.Save(Config{Enabled: true, ProxyURL: "ftp://bad.example:21"}); err == nil {
		t.Fatal("expected unsupported ftp proxy scheme to fail")
	}
	if _, err := mgr.Save(Config{Enabled: true, ProxyURL: ""}); err == nil {
		t.Fatal("expected empty URL with Enabled=true to fail")
	}

	saved, err := mgr.Save(Config{Enabled: true, ProxyURL: "socks5h://user:supersecret@127.0.0.1:1080"})
	if err != nil {
		t.Fatalf("Save socks5h failed: %v", err)
	}
	if !saved.Enabled || strings.Contains(saved.DisplayURL, "supersecret") {
		t.Fatalf("expected redacted DisplayURL, got %+v", saved)
	}

	// Reload from disk in a fresh Manager instance
	reloaded := NewManager(dir)
	if reloaded.ActiveURL() != "socks5h://user:supersecret@127.0.0.1:1080" {
		t.Fatalf("expected persisted proxy URL, got %q", reloaded.ActiveURL())
	}
}
