package ytdlp

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

type ErrorKind string

const (
	ErrorNone             ErrorKind = ""
	ErrorRateLimited429   ErrorKind = "rate_limited_429"
	ErrorAccessDenied403  ErrorKind = "access_denied_403"
	ErrorBotChallenge     ErrorKind = "bot_challenge"
	ErrorAuthRequired     ErrorKind = "auth_required"
	ErrorUnavailable      ErrorKind = "unavailable"
	ErrorNetworkTransient ErrorKind = "network_transient"
	ErrorUnknown          ErrorKind = "unknown"
)

type ClassifiedError struct {
	Kind       ErrorKind     `json:"kind"`
	RetryAfter time.Duration `json:"retryAfter"`
	Summary    string        `json:"summary"`
	Retryable  bool          `json:"retryable"`
	TriggersCooldown bool    `json:"triggersCooldown"`
}

var retryAfterRegex = regexp.MustCompile(`(?i)retry-after[:=\s]+(\d+)`)

// ClassifyStderr inspects yt-dlp stderr and returns a typed recovery decision.
// Local file exports are never affected by remote cooldown decisions.
func ClassifyStderr(stderr string) ClassifiedError {
	lower := strings.ToLower(stderr)

	// 1. Explicit HTTP 429 or guest-session rate limit
	if strings.Contains(lower, "http error 429") ||
		strings.Contains(lower, "too many requests") ||
		strings.Contains(lower, "this content isn't available, try again later") {
		retry := 2 * time.Minute
		if m := retryAfterRegex.FindStringSubmatch(stderr); len(m) == 2 {
			if secs, err := strconv.Atoi(m[1]); err == nil && secs > 0 {
				retry = time.Duration(secs) * time.Second
			}
		}
		return ClassifiedError{
			Kind:             ErrorRateLimited429,
			RetryAfter:       retry,
			Summary:          "YouTube rate-limited your IP (HTTP 429). Wait briefly or open Network Shield to enable Proxy Shield / Browser Cookies. Local files still work.",
			Retryable:        true,
			TriggersCooldown: true,
		}
	}

	// 2. Bot check / CAPTCHA / PO Token challenge (do NOT blindly hammer retries)
	if strings.Contains(lower, "sign in to confirm you're not a bot") ||
		strings.Contains(lower, "sign in to confirm you’re not a bot") ||
		strings.Contains(lower, "confirm you are not a bot") ||
		strings.Contains(lower, "po token") {
		return ClassifiedError{
			Kind:             ErrorBotChallenge,
			RetryAfter:       5 * time.Minute,
			Summary:          "YouTube requested bot verification. Open Network Shield to enable Browser Cookies or an App-Scoped Proxy.",
			Retryable:        false,
			TriggersCooldown: true,
		}
	}

	// 3. HTTP 403 Forbidden (often expired URL or missing PO token, NOT generic rate limit)
	if strings.Contains(lower, "http error 403") || strings.Contains(lower, "403: forbidden") {
		return ClassifiedError{
			Kind:             ErrorAccessDenied403,
			RetryAfter:       30 * time.Second,
			Summary:          "Access denied (HTTP 403) on remote media stream. Stream token may have expired or requires updated yt-dlp.",
			Retryable:        true,
			TriggersCooldown: false,
		}
	}

	// 4. Authentication / Age-restricted / Members-only
	if strings.Contains(lower, "sign in to confirm your age") ||
		strings.Contains(lower, "members-only") ||
		strings.Contains(lower, "join this channel to get access") ||
		strings.Contains(lower, "login required") {
		return ClassifiedError{
			Kind:             ErrorAuthRequired,
			Summary:          "This video requires sign-in (age-restricted or members-only). Enable Browser Cookies in Network Shield.",
			Retryable:        false,
			TriggersCooldown: false,
		}
	}

	// 5. Terminal unavailable / private / geo-blocked
	if strings.Contains(lower, "video unavailable") ||
		strings.Contains(lower, "private video") ||
		strings.Contains(lower, "this video has been removed") ||
		strings.Contains(lower, "not available in your country") ||
		strings.Contains(lower, "unsupported url") {
		return ClassifiedError{
			Kind:             ErrorUnavailable,
			Summary:          "This video is unavailable, private, removed, or geo-restricted.",
			Retryable:        false,
			TriggersCooldown: false,
		}
	}

	// 6. Transient network / 5xx
	if strings.Contains(lower, "timed out") ||
		strings.Contains(lower, "connection reset") ||
		strings.Contains(lower, "temporary failure in name resolution") ||
		strings.Contains(lower, "http error 50") ||
		strings.Contains(lower, "unable to download webpage") {
		return ClassifiedError{
			Kind:             ErrorNetworkTransient,
			RetryAfter:       5 * time.Second,
			Summary:          "Temporary network interruption while contacting the remote server.",
			Retryable:        true,
			TriggersCooldown: false,
		}
	}

	return ClassifiedError{
		Kind:             ErrorUnknown,
		Summary:          "Remote extraction failed.",
		Retryable:        false,
		TriggersCooldown: false,
	}
}
