package proxycfg

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const DefaultBatchDelaySec = 2

var (
	allowedBrowsers = map[string]bool{
		"":         true,
		"chrome":   true,
		"safari":   true,
		"firefox":  true,
		"brave":    true,
		"edge":     true,
		"arc":      true,
		"chromium": true,
	}
	safeProfileRegex = regexp.MustCompile(`^[a-zA-Z0-9 ._()-]{0,64}$`)
)

type Config struct {
	Enabled        bool   `json:"enabled"`
	ProxyURL       string `json:"proxyUrl"`
	DisplayURL     string `json:"displayUrl,omitempty"` // Redacted URL safe for UI/logs
	CookiesBrowser string `json:"cookiesBrowser"`       // "", "chrome", "safari", "firefox", "brave", "edge", "arc"
	CookiesProfile string `json:"cookiesProfile"`       // Optional browser profile name (e.g. "Profile 1")
	BatchDelaySec  int    `json:"batchDelaySec"`        // Polite delay (0..30s) between remote batch downloads
}

type TestResult struct {
	OK        bool   `json:"ok"`
	ExitIP    string `json:"exitIp,omitempty"`
	LatencyMs int64  `json:"latencyMs"`
	Message   string `json:"message"`
}

// Manager persists and validates CutClip's app-scoped Network Shield settings:
// proxy routing (HTTP/HTTPS/SOCKS5), optional local browser cookies (--cookies-from-browser),
// and polite batch download pacing. System network settings are never modified.
type Manager struct {
	mu        sync.RWMutex
	storePath string
	cfg       Config
}

func NewManager(dataDir string) *Manager {
	m := &Manager{
		storePath: filepath.Join(dataDir, "network.json"),
		cfg: Config{
			BatchDelaySec: DefaultBatchDelaySec,
		},
	}
	m.load()
	return m
}

func (m *Manager) Get() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := m.cfg
	out.DisplayURL = RedactURL(out.ProxyURL)
	return out
}

// ActiveURL returns the validated proxy URL when enabled, or "" when direct connection is active.
func (m *Manager) ActiveURL() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.cfg.Enabled {
		return ""
	}
	return m.cfg.ProxyURL
}

// ActiveCookiesSpec returns the yt-dlp --cookies-from-browser argument (e.g. "chrome" or "chrome:Profile 1"),
// or "" when browser cookies are disabled.
func (m *Manager) ActiveCookiesSpec() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return FormatCookiesSpec(m.cfg.CookiesBrowser, m.cfg.CookiesProfile)
}

// BatchDelay returns the polite delay between consecutive remote downloads in a batch.
func (m *Manager) BatchDelay() time.Duration {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.cfg.BatchDelaySec <= 0 {
		return 0
	}
	return time.Duration(m.cfg.BatchDelaySec) * time.Second
}

func (m *Manager) Save(next Config) (Config, error) {
	cleaned := strings.TrimSpace(next.ProxyURL)
	if cleaned != "" {
		if err := ValidateProxyURL(cleaned); err != nil {
			return m.Get(), err
		}
	}
	if next.Enabled && cleaned == "" {
		return m.Get(), fmt.Errorf("enter an http(s):// or socks5:// proxy URL before enabling")
	}

	browser := strings.ToLower(strings.TrimSpace(next.CookiesBrowser))
	if !allowedBrowsers[browser] {
		return m.Get(), fmt.Errorf("unsupported browser %q for cookies", next.CookiesBrowser)
	}
	profile := strings.TrimSpace(next.CookiesProfile)
	if browser == "" {
		profile = ""
	} else if !safeProfileRegex.MatchString(profile) {
		return m.Get(), fmt.Errorf("browser profile name contains unsupported characters")
	}

	delay := next.BatchDelaySec
	if delay < 0 {
		delay = 0
	}
	if delay > 30 {
		delay = 30
	}

	m.mu.Lock()
	m.cfg = Config{
		Enabled:        next.Enabled,
		ProxyURL:       cleaned,
		CookiesBrowser: browser,
		CookiesProfile: profile,
		BatchDelaySec:  delay,
	}
	raw, err := json.MarshalIndent(m.cfg, "", "  ")
	if err == nil {
		tmp := m.storePath + ".tmp"
		if wErr := os.WriteFile(tmp, raw, 0o600); wErr == nil {
			_ = os.Rename(tmp, m.storePath)
		}
	}
	out := m.cfg
	out.DisplayURL = RedactURL(out.ProxyURL)
	m.mu.Unlock()
	return out, nil
}

// FormatCookiesSpec formats a validated browser + optional profile into yt-dlp syntax.
func FormatCookiesSpec(browser, profile string) string {
	b := strings.ToLower(strings.TrimSpace(browser))
	if b == "" || !allowedBrowsers[b] {
		return ""
	}
	p := strings.TrimSpace(profile)
	if p == "" || !safeProfileRegex.MatchString(p) {
		return b
	}
	return b + ":" + p
}

// HTTPTransport returns an http.Transport configured to route through the active proxy (or direct if disabled).
func (m *Manager) HTTPTransport() *http.Transport {
	tr := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
	}
	if raw := m.ActiveURL(); raw != "" {
		if u, err := url.Parse(raw); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return tr
}

// Test verifies connectivity through a candidate proxy URL (never persisting it) and returns exit IP & latency.
func Test(ctx context.Context, rawProxyURL, echoEndpoint string) TestResult {
	cleaned := strings.TrimSpace(rawProxyURL)
	if err := ValidateProxyURL(cleaned); err != nil {
		return TestResult{OK: false, Message: err.Error()}
	}
	u, _ := url.Parse(cleaned)
	if echoEndpoint == "" {
		echoEndpoint = "https://api.ipify.org?format=json"
	}

	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyURL(u),
			DialContext: (&net.Dialer{
				Timeout: 8 * time.Second,
			}).DialContext,
		},
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, echoEndpoint, nil)
	if err != nil {
		return TestResult{OK: false, Message: err.Error()}
	}
	resp, err := client.Do(req)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		return TestResult{OK: false, LatencyMs: elapsed, Message: fmt.Sprintf("Proxy connection failed: %v", err)}
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return TestResult{OK: false, LatencyMs: elapsed, Message: fmt.Sprintf("Proxy returned HTTP %d", resp.StatusCode)}
	}
	var parsed struct {
		IP string `json:"ip"`
	}
	_ = json.Unmarshal(body, &parsed)
	msg := fmt.Sprintf("Connected in %dms", elapsed)
	if parsed.IP != "" {
		msg = fmt.Sprintf("Proxy active • Exit IP %s (%dms)", parsed.IP, elapsed)
	}
	return TestResult{
		OK:        true,
		ExitIP:    parsed.IP,
		LatencyMs: elapsed,
		Message:   msg,
	}
}

func ValidateProxyURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return fmt.Errorf("invalid proxy URL (expected http://, https://, or socks5://host:port)")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		return nil
	default:
		return fmt.Errorf("unsupported proxy protocol %q (use http, https, socks5, or socks5h)", u.Scheme)
	}
}

// RedactURL strips credentials from proxy URLs before displaying or logging.
func RedactURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	if u.User != nil {
		u.User = url.UserPassword("•••", "•••")
	}
	return u.String()
}

func (m *Manager) load() {
	raw, err := os.ReadFile(m.storePath)
	if err != nil {
		return
	}
	var saved Config
	if err := json.Unmarshal(raw, &saved); err == nil {
		if saved.ProxyURL != "" && ValidateProxyURL(saved.ProxyURL) != nil {
			saved.Enabled = false
			saved.ProxyURL = ""
		}
		saved.CookiesBrowser = strings.ToLower(strings.TrimSpace(saved.CookiesBrowser))
		if !allowedBrowsers[saved.CookiesBrowser] {
			saved.CookiesBrowser = ""
			saved.CookiesProfile = ""
		}
		if !safeProfileRegex.MatchString(saved.CookiesProfile) {
			saved.CookiesProfile = ""
		}
		if saved.BatchDelaySec < 0 {
			saved.BatchDelaySec = 0
		}
		if saved.BatchDelaySec > 30 {
			saved.BatchDelaySec = 30
		}
		m.cfg = saved
	}
}
