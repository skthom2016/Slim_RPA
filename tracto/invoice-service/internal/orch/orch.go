// Package orch is the invoice service's client for the Orchestrator: queueing a job, and finding
// the step at which a child run failed.
package orch

import (
	"bytes"
	"context"
	"encoding/base64"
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

// Step is one step of a published script: its number, its action and the element name it acts on
// (the "name" parameter; empty when the step has none).
type Step struct {
	Number int
	Action string
	Name   string
}

// RunSteps returns the steps of the script version a run executed, segment after segment, read from
// the Orchestrator: the run gives the script id and version, the artifact gives the script.
func (c *Client) RunSteps(ctx context.Context, runID string) ([]Step, error) {
	var run struct {
		ArtifactID string `json:"scriptArtifactId"`
		Version    string `json:"scriptVersion"`
	}
	if err := c.do(ctx, http.MethodGet, "/jobs/"+runID, nil, &run); err != nil {
		return nil, err
	}
	if run.ArtifactID == "" || run.Version == "" {
		return nil, fmt.Errorf("run %s names no script version", runID)
	}
	var art struct {
		Payload string `json:"payload"`
	}
	if err := c.do(ctx, http.MethodGet, "/artifacts/"+run.ArtifactID+"/versions/"+run.Version, nil, &art); err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(art.Payload)
	if err != nil {
		return nil, fmt.Errorf("script %s %s: %w", run.ArtifactID, run.Version, err)
	}
	steps, err := ScriptSteps(raw)
	if err != nil {
		return nil, fmt.Errorf("script %s %s: %w", run.ArtifactID, run.Version, err)
	}
	return steps, nil
}

// ScriptSteps reads the steps of a script, segment after segment. It takes the script itself or the
// envelope it is published in ({"schemaVersion":"1","script":{...}}).
func ScriptSteps(raw []byte) ([]Step, error) {
	type step struct {
		StepNumber int               `json:"stepNumber"`
		Action     string            `json:"action"`
		Parameters map[string]string `json:"parameters"`
	}
	type script struct {
		Steps    []step `json:"steps"`
		Segments []struct {
			Steps []step `json:"steps"`
		} `json:"segments"`
	}
	var env struct {
		Script *script `json:"script"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	sc := env.Script
	if sc == nil {
		sc = &script{}
		if err := json.Unmarshal(raw, sc); err != nil {
			return nil, err
		}
	}
	all := sc.Steps
	for _, seg := range sc.Segments {
		all = append(all, seg.Steps...)
	}
	out := make([]Step, 0, len(all))
	for _, s := range all {
		out = append(out, Step{Number: s.StepNumber, Action: s.Action, Name: s.Parameters["name"]})
	}
	return out, nil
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
