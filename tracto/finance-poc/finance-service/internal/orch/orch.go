// Package orch is the part of the Tracto Orchestrator's HTTP API the finance service uses: it
// finds the main job that called the service and writes lines to that run's log.
package orch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to the Orchestrator at Base, for example http://127.0.0.1:5080.
type Client struct {
	Base string
	HTTP *http.Client
}

// New returns a client for the Orchestrator at base.
func New(base string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), HTTP: &http.Client{Timeout: 10 * time.Second}}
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
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("orchestrator %s %s returned %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// FindRunning returns the id of the newest running run of a script, or "" when there is none.
// A script has no variable that holds its own run id, so the service looks the caller up: the
// main job is the running run of its script while it waits for the service's reply.
func (c *Client) FindRunning(ctx context.Context, artifactID string) (string, error) {
	var resp struct {
		Jobs []struct {
			RunID            string `json:"runId"`
			ScriptArtifactID string `json:"scriptArtifactId"`
		} `json:"jobs"`
	}
	q := url.Values{"state": {"RUNNING"}, "limit": {"200"}, "includeSegments": {"true"}}
	if err := c.do(ctx, http.MethodGet, "/jobs?"+q.Encode(), nil, &resp); err != nil {
		return "", err
	}
	for _, j := range resp.Jobs { // newest first
		if j.ScriptArtifactID == artifactID || strings.HasPrefix(j.ScriptArtifactID, artifactID+".seg") {
			return j.RunID, nil
		}
	}
	return "", nil
}

// Submit queues a run of a published script and returns its run id. EventID makes a repeat of
// the same request return the same run.
func (c *Client) Submit(ctx context.Context, artifactID, version, eventID string, params map[string]string) (string, error) {
	body := map[string]any{
		"schemaVersion": "1", "scriptArtifactId": artifactID, "scriptVersion": version,
		"triggerType": "Event", "params": params,
	}
	if eventID != "" {
		body["eventId"] = eventID
	}
	var resp struct {
		RunID string `json:"runId"`
	}
	if err := c.do(ctx, http.MethodPost, "/jobs", body, &resp); err != nil {
		return "", err
	}
	if resp.RunID == "" {
		return "", fmt.Errorf("the orchestrator accepted %s but returned no run id", artifactID)
	}
	return resp.RunID, nil
}

// Run is what the Orchestrator reports about a run: its state (upper case) and its outputs,
// those of its segments included.
type Run struct {
	State   string
	Outputs map[string]string
}

// Done reports whether the run will not change any more.
func (r Run) Done() bool {
	switch r.State {
	case "SUCCEEDED", "FAILED", "CANCELLED", "TIMEDOUT", "UNKNOWN", "HANDEDOFF":
		return true
	}
	return false
}

// Get reads a run.
func (c *Client) Get(ctx context.Context, runID string) (Run, error) {
	var resp struct {
		State    string            `json:"state"`
		Outputs  map[string]string `json:"outputs"`
		Segments []struct {
			Outputs map[string]string `json:"outputs"`
		} `json:"segments"`
	}
	if err := c.do(ctx, http.MethodGet, "/jobs/"+url.PathEscape(runID), nil, &resp); err != nil {
		return Run{}, err
	}
	out := map[string]string{}
	for _, s := range resp.Segments {
		for k, v := range s.Outputs {
			out[k] = v
		}
	}
	for k, v := range resp.Outputs {
		out[k] = v
	}
	return Run{State: strings.ToUpper(resp.State), Outputs: out}, nil
}

// Wait polls a run until it ends or ctx ends.
func (c *Client) Wait(ctx context.Context, runID string, every time.Duration) (Run, error) {
	for {
		r, err := c.Get(ctx, runID)
		if err == nil && r.Done() {
			return r, nil
		}
		select {
		case <-ctx.Done():
			return r, fmt.Errorf("run %s did not finish in time (last state %s)", runID, r.State)
		case <-time.After(every):
		}
	}
}

// FirstError returns the first error line logged for a run, or "".
func (c *Client) FirstError(ctx context.Context, runID string) string {
	var resp struct {
		Logs []struct {
			Message string `json:"message"`
		} `json:"logs"`
	}
	if err := c.do(ctx, http.MethodGet, "/admin/logs/"+url.PathEscape(runID)+"?level=Error", nil, &resp); err != nil || len(resp.Logs) == 0 {
		return ""
	}
	return strings.TrimSpace(resp.Logs[0].Message)
}

// Log adds one line to a run's log. Level is "Info", "Warning" or "Error". A line that cannot be
// stored is not worth failing a run for, so the error is only printed.
func (c *Client) Log(runID, level, message string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	body := map[string]any{
		"runtime": "finance-service",
		"entries": []map[string]string{{
			"level":      level,
			"message":    message,
			"occurredAt": time.Now().UTC().Format(time.RFC3339Nano),
		}},
	}
	if err := c.do(ctx, http.MethodPost, "/jobs/"+url.PathEscape(runID)+"/logs", body, nil); err != nil {
		log.Printf("could not write to the run log of %s: %v", runID, err)
	}
}

// RunLog writes the lines of one service run to the console and, when RunID is set, to that
// Orchestrator run's log.
type RunLog struct {
	Client *Client
	RunID  string
	Prefix string
}

// Info logs an item that was done.
func (l RunLog) Info(msg string) { l.write("Info", msg) }

// Warn logs an exception.
func (l RunLog) Warn(msg string) { l.write("Warning", msg) }

func (l RunLog) write(level, msg string) {
	log.Printf("%s %-7s %s", l.Prefix, level, msg)
	if l.Client != nil && l.RunID != "" {
		l.Client.Log(l.RunID, level, msg)
	}
}
