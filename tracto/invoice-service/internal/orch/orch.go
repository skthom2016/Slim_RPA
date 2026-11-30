// Package orch is the invoice service's client for the Orchestrator: queueing a job, and finding
// the step at which a child run failed.
package orch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New(baseURL string) *Client {
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// QueueJob queues a published script (version "latest" is allowed) and returns the run id.
func (c *Client) QueueJob(ctx context.Context, artifactID, version string, params map[string]string, businessJobID string) (string, error) {
	body := map[string]any{
		"schemaVersion":    "1",
		"scriptArtifactId": artifactID,
		"scriptVersion":    version,
		"triggerType":      "Manual",
		"params":           params,
	}
	if businessJobID != "" {
		body["businessJobId"] = businessJobID
	}
	var out struct {
		RunID string `json:"runId"`
	}
	if err := c.do(ctx, http.MethodPost, "/jobs", body, &out); err != nil {
		return "", err
	}
	if out.RunID == "" {
		return "", fmt.Errorf("orchestrator queued no run for %s", artifactID)
	}
	return out.RunID, nil
}

// Failure is where a run failed: the step number (0 when no step is named) and the error text.
type Failure struct {
	Step    int
	Message string
}

var stepRE = regexp.MustCompile(`^step\.(\d+)$`)

// FailedStep reads the run's logs (a segmented run's logs include its segments) and returns the
// first error that names a step. A run with no such error gives Failure{} and no error.
func (c *Client) FailedStep(ctx context.Context, runID string) (Failure, error) {
	var out struct {
		Logs []struct {
			Level   string  `json:"level"`
			StepID  *string `json:"stepId"`
			Message string  `json:"message"`
		} `json:"logs"`
	}
	if err := c.do(ctx, http.MethodGet, "/admin/logs/"+runID, nil, &out); err != nil {
		return Failure{}, err
	}
	for _, l := range out.Logs {
		if !strings.EqualFold(l.Level, "Error") || l.StepID == nil {
			continue
		}
		m := stepRE.FindStringSubmatch(*l.StepID)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		return Failure{Step: n, Message: cleanMessage(l.Message)}, nil
	}
	return Failure{}, nil
}

// cleanMessage drops the "[step.N] FAILED CODE (detail):" prefix the runtime writes.
func cleanMessage(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "): "); i >= 0 && strings.HasPrefix(s, "[step.") {
		s = s[i+3:]
	}
	if len(s) > 300 {
		s = s[:297] + "..."
	}
	return s
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("orchestrator unreachable: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("orchestrator %s %s: %d %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("orchestrator reply: %w", err)
		}
	}
	return nil
}
