package logging

import (
	"strings"
	"testing"
)

func TestSanitizeRedactsURLCredentialsAndPaths(t *testing.T) {
	raw := "Download failed for https://alice:supersecret@private.example.com:8443/watch?v=123&token=xyz in /Users/alice/Movies"
	got := Sanitize(raw, "/Users/alice")

	if strings.Contains(got, "alice") || strings.Contains(got, "supersecret") || strings.Contains(got, "token=xyz") {
		t.Fatalf("sensitive info leaked in sanitized log: %q", got)
	}
	if !strings.Contains(got, "https://private.example.com/[REDACTED]") {
		t.Fatalf("expected hostname-only redacted URL, got: %q", got)
	}
	if !strings.Contains(got, "[HOME]/Movies") {
		t.Fatalf("expected redacted home dir, got: %q", got)
	}
}
