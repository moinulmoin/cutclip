package ytdlp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type CooldownState struct {
	Active           bool      `json:"active"`
	Until            time.Time `json:"until"`
	RemainingSeconds int       `json:"remainingSeconds"`
	Reason           string    `json:"reason"`
	Kind             ErrorKind `json:"kind"`
	StrikeCount      int       `json:"strikeCount"`
}

// CooldownTracker persists remote download cooldown state across app restarts.
type CooldownTracker struct {
	mu       sync.Mutex
	filePath string
	state    CooldownState
	onChange func(CooldownState)
}

func NewCooldownTracker(dataDir string, onChange func(CooldownState)) *CooldownTracker {
	ct := &CooldownTracker{
		filePath: filepath.Join(dataDir, "cooldown.json"),
		onChange: onChange,
	}
	ct.load()
	return ct
}

func (c *CooldownTracker) Status() CooldownState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.computeLocked(time.Now())
}

// Trip engages or extends cooldown using exponential backoff (min retryAfter, capped at 30m).
func (c *CooldownTracker) Trip(kind ErrorKind, reason string, suggested time.Duration) CooldownState {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	c.state.StrikeCount++
	backoff := suggested
	if backoff <= 0 {
		backoff = 2 * time.Minute
	}
	// Exponential multiplier per strike (1x, 2x, 4x, capped at 30m)
	mult := 1 << min(c.state.StrikeCount-1, 3)
	dur := backoff * time.Duration(mult)
	if dur > 30*time.Minute {
		dur = 30 * time.Minute
	}

	c.state.Active = true
	c.state.Until = now.Add(dur)
	c.state.Reason = reason
	c.state.Kind = kind
	c.saveLocked()

	snap := c.computeLocked(now)
	if c.onChange != nil {
		go c.onChange(snap)
	}
	return snap
}

// RecordSuccess resets strike counts and clears any expired cooldown.
func (c *CooldownTracker) RecordSuccess() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state.StrikeCount == 0 && !c.state.Active {
		return
	}
	c.state = CooldownState{}
	c.saveLocked()
	if c.onChange != nil {
		go c.onChange(CooldownState{})
	}
}

// Reset manually clears an active cooldown (e.g. after user updates cookies or switches network).
func (c *CooldownTracker) Reset() CooldownState {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state = CooldownState{}
	c.saveLocked()
	if c.onChange != nil {
		go c.onChange(CooldownState{})
	}
	return CooldownState{}
}

func (c *CooldownTracker) computeLocked(now time.Time) CooldownState {
	if !c.state.Active || now.After(c.state.Until) {
		if c.state.Active {
			c.state.Active = false
			c.state.RemainingSeconds = 0
			c.saveLocked()
		}
		return CooldownState{
			Active:      false,
			StrikeCount: c.state.StrikeCount,
		}
	}
	rem := int(time.Until(c.state.Until).Seconds())
	if rem < 0 {
		rem = 0
	}
	out := c.state
	out.RemainingSeconds = rem
	return out
}

func (c *CooldownTracker) load() {
	raw, err := os.ReadFile(c.filePath)
	if err != nil {
		return
	}
	var st CooldownState
	if err := json.Unmarshal(raw, &st); err == nil {
		c.state = st
	}
}

func (c *CooldownTracker) saveLocked() {
	raw, err := json.MarshalIndent(c.state, "", "  ")
	if err != nil {
		return
	}
	tmp := c.filePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err == nil {
		_ = os.Rename(tmp, c.filePath)
	}
}
