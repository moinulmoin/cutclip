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
	"strings"
	"sync"
	"time"
)

type Config struct {
	Enabled    bool   `json:"enabled"`
	ProxyURL   string `json:"proxyUrl"`
	DisplayURL string `json:"displayUrl,omitempty"` // Redacted URL safe for UI/logs
}

type TestResult struct {
	OK        bool   `json:"ok"`
	ExitIP    string `json:"exitIp,omitempty"`
	LatencyMs int64  `json:"latencyMs"`
	Message   string `json:"message"`
}

// Manager persists and validates CutClip's app-scoped proxy settings (HTTP/HTTPS/SOCKS5).
// Only CutClip's own yt-dlp and remote preview HTTP requests use this proxy; system traffic is untouched.
type Manager struct {
	mu        sync.RWMutex
	storePath string
	cfg       Config
}

func NewManager(dataDir string) *Manager {
	m := &Manager{
		storePath: filepath.Join(dataDir, "network.json"),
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

	m.mu.Lock()
	m.cfg = Config{
		Enabled:  next.Enabled,
		ProxyURL: cleaned,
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
		m.cfg = saved
	}
}
