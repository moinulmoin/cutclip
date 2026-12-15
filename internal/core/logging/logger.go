package logging

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const maxLogFileSize = 5 * 1024 * 1024 // 5 MB rotation threshold

var (
	urlRegex    = regexp.MustCompile(`(?i)https?://[^\s"'<>)]+`)
	secretRegex = regexp.MustCompile(`(?i)(Bearer\s+|license[_\s-]*key["':=\s]+|api[_\s-]*key["':=\s]+|token["':=\s]+|secret["':=\s]+)([A-Za-z0-9._-]{6,})`)
)

// Logger writes structured timestamped logs to a rotating file on disk.
type Logger struct {
	mu      sync.Mutex
	logPath string
	homeDir string
	file    *os.File
}

// New opens (or creates) cutclip.log in logsDir.
func New(logsDir string) (*Logger, error) {
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	logPath := filepath.Join(logsDir, "cutclip.log")
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return &Logger{
		logPath: logPath,
		homeDir: home,
		file:    f,
	}, nil
}

func (l *Logger) LogPath() string {
	return l.logPath
}

func (l *Logger) Info(category, format string, args ...any) {
	l.write("INFO", category, fmt.Sprintf(format, args...))
}

func (l *Logger) Warn(category, format string, args ...any) {
	l.write("WARN", category, fmt.Sprintf(format, args...))
}

func (l *Logger) Error(category, format string, args ...any) {
	l.write("ERROR", category, fmt.Sprintf(format, args...))
}

func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		return err
	}
	return nil
}

func (l *Logger) write(level, category, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return
	}
	if info, err := l.file.Stat(); err == nil && info.Size() > maxLogFileSize {
		_ = l.file.Close()
		_ = os.Rename(l.logPath, l.logPath+".1")
		if f, err := os.OpenFile(l.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
			l.file = f
		} else {
			l.file = nil
			return
		}
	}
	ts := time.Now().Format("2006-01-02 15:04:05.000")
	line := fmt.Sprintf("[%s] [%s] [%s] %s\n", ts, level, category, strings.TrimSpace(msg))
	_, _ = l.file.WriteString(line)
}

// ReadSanitizedTail returns the redacted tail of cutclip.log bounded strictly by UTF-8 bytes and line count.
func (l *Logger) ReadSanitizedTail(maxLines, maxUTF8Bytes int) string {
	l.mu.Lock()
	if l.file != nil {
		_ = l.file.Sync()
	}
	l.mu.Unlock()

	raw, err := os.ReadFile(l.logPath)
	if err != nil || len(raw) == 0 {
		return ""
	}

	lines := strings.Split(string(raw), "\n")
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	text := Sanitize(strings.Join(lines, "\n"), l.homeDir)
	return TruncateTailUTF8(text, maxUTF8Bytes)
}

// Sanitize strips user home paths, URL credentials/paths/query tokens, and secret/key values.
func Sanitize(input, homeDir string) string {
	out := input
	if homeDir != "" {
		out = strings.ReplaceAll(out, homeDir, "[HOME]")
	}
	out = urlRegex.ReplaceAllStringFunc(out, func(match string) string {
		u, err := url.Parse(match)
		if err != nil || u.Hostname() == "" {
			return "[REDACTED_URL]"
		}
		return "https://" + u.Hostname() + "/[REDACTED]"
	})
	out = secretRegex.ReplaceAllString(out, "${1}[REDACTED]")
	return out
}

// TruncateTailUTF8 returns the tail of s with <= maxBytes UTF-8 bytes on a valid rune boundary.
func TruncateTailUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	start := len(s) - maxBytes
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	return s[start:]
}
