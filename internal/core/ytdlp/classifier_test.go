package ytdlp

import (
	"testing"
	"time"
)

func TestClassifyStderr(t *testing.T) {
	cases := []struct {
		name         string
		stderr       string
		wantKind     ErrorKind
		wantCooldown bool
		wantRetrySec int
	}{
		{
			name:         "http 429 with retry-after",
			stderr:       "ERROR: unable to download video data: HTTP Error 429: Too Many Requests (Retry-After: 90)",
			wantKind:     ErrorRateLimited429,
			wantCooldown: true,
			wantRetrySec: 90,
		},
		{
			name:         "bot verification challenge",
			stderr:       "ERROR: [youtube] abc123: Sign in to confirm you're not a bot. This helps protect our community.",
			wantKind:     ErrorBotChallenge,
			wantCooldown: true,
		},
		{
			name:         "http 403 forbidden",
			stderr:       "ERROR: unable to download video data: HTTP Error 403: Forbidden",
			wantKind:     ErrorAccessDenied403,
			wantCooldown: false,
		},
		{
			name:         "age restricted",
			stderr:       "ERROR: [youtube] xyz: Sign in to confirm your age",
			wantKind:     ErrorAuthRequired,
			wantCooldown: false,
		},
		{
			name:         "private video",
			stderr:       "ERROR: [youtube] p123: Private video. Sign in if you've been granted access",
			wantKind:     ErrorUnavailable,
			wantCooldown: false,
		},
		{
			name:         "network timeout",
			stderr:       "ERROR: Unable to download webpage: The read operation timed out",
			wantKind:     ErrorNetworkTransient,
			wantCooldown: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyStderr(tc.stderr)
			if got.Kind != tc.wantKind {
				t.Fatalf("got kind %q, want %q", got.Kind, tc.wantKind)
			}
			if got.TriggersCooldown != tc.wantCooldown {
				t.Fatalf("got cooldown %v, want %v", got.TriggersCooldown, tc.wantCooldown)
			}
			if tc.wantRetrySec > 0 && got.RetryAfter != time.Duration(tc.wantRetrySec)*time.Second {
				t.Fatalf("got retryAfter %v, want %ds", got.RetryAfter, tc.wantRetrySec)
			}
		})
	}
}

func TestCooldownPersistenceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	c1 := NewCooldownTracker(dir, nil)
	st := c1.Trip(ErrorRateLimited429, "rate limited", 30*time.Second)
	if !st.Active || st.RemainingSeconds <= 0 {
		t.Fatalf("expected active cooldown, got %+v", st)
	}

	// Simulate app restart by loading a fresh CooldownTracker from the same dir
	c2 := NewCooldownTracker(dir, nil)
	st2 := c2.Status()
	if !st2.Active || st2.Kind != ErrorRateLimited429 || st2.StrikeCount != 1 {
		t.Fatalf("cooldown did not persist across restart: %+v", st2)
	}

	c2.Reset()
	if c2.Status().Active {
		t.Fatalf("expected cooldown cleared after Reset")
	}
}
