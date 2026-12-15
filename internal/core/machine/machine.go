package machine

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"runtime"
	"strings"
)

// ID returns a stable, privacy-preserving SHA-256 device identifier for this machine.
func ID() string {
	raw := strings.TrimSpace(platformMachineID())
	if raw == "" {
		host, _ := os.Hostname()
		raw = runtime.GOOS + "-" + runtime.GOARCH + "-" + host
	}
	sum := sha256.Sum256([]byte("cutclip-v2:" + raw))
	return hex.EncodeToString(sum[:16]) // 32 hex chars, compatible with Polar conditions
}
