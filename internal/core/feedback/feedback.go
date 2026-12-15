package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/moinulmoin/cutclip/internal/core/logging"
	"github.com/moinulmoin/cutclip/internal/core/machine"
)

const DefaultEndpoint = "https://cutclip.moinulmoin.com/api/feedback"

type Request struct {
	Message     string `json:"message"`
	Email       string `json:"email,omitempty"`
	Category    string `json:"category"`
	Context     string `json:"context"`
	IncludeLogs bool   `json:"includeLogs"`
}

type apiPayload struct {
	Message    string `json:"message"`
	Email      string `json:"email,omitempty"`
	Category   string `json:"category"`
	Context    string `json:"context"`
	AppVersion string `json:"appVersion"`
	OSVersion  string `json:"osVersion"`
	Arch       string `json:"arch"`
	DeviceID   string `json:"deviceId"`
	Logs       string `json:"logs,omitempty"`
}

type apiResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

type Client struct {
	endpoint   string
	appVersion string
	logger     *logging.Logger
	httpClient *http.Client
}

func NewClient(endpoint, appVersion string, logger *logging.Logger) *Client {
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	return &Client{
		endpoint:   endpoint,
		appVersion: appVersion,
		logger:     logger,
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) PreviewLogs() string {
	if c.logger == nil {
		return ""
	}
	return c.logger.ReadSanitizedTail(400, 75_000)
}

func (c *Client) Submit(ctx context.Context, req Request) error {
	msg := strings.TrimSpace(req.Message)
	if len(msg) < 3 {
		return fmt.Errorf("please enter at least 3 characters")
	}
	cat := req.Category
	switch cat {
	case "setup", "bug", "feature", "other":
	default:
		cat = "bug"
	}

	payload := apiPayload{
		Message:    msg,
		Email:      strings.TrimSpace(req.Email),
		Category:   cat,
		Context:    req.Context,
		AppVersion: c.appVersion,
		OSVersion:  runtime.GOOS + "/" + runtime.GOARCH,
		Arch:       runtime.GOARCH,
		DeviceID:   machine.ID(),
	}
	if req.IncludeLogs {
		payload.Logs = c.PreviewLogs()
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("could not reach feedback server: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	var parsed apiResponse
	_ = json.Unmarshal(respBody, &parsed)

	if resp.StatusCode >= 200 && resp.StatusCode < 300 && (parsed.Success || len(respBody) == 0) {
		if c.logger != nil {
			c.logger.Info("feedback", "submitted feedback category=%s includeLogs=%v", cat, req.IncludeLogs)
		}
		return nil
	}

	if parsed.Message != "" {
		return fmt.Errorf("%s", parsed.Message)
	}
	return fmt.Errorf("feedback server returned HTTP %d", resp.StatusCode)
}
