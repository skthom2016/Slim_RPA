// Package sheets is the invoice service's client for the sheet service: reading rows, writing
// cells, and starting and following a batch that runs a child job per row (/process).
package sheets

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Batch states reported by GET /process/{batchId}.
const (
	BatchRunning             = "Running"
	BatchCompleted           = "Completed"
	BatchCompletedWithErrors = "CompletedWithErrors"
	BatchCancelled           = "Cancelled"
	BatchStopped             = "Stopped"
	BatchInterrupted         = "Interrupted"

	ItemDone   = "Done"
	ItemFailed = "Failed"
)

type Source struct {
	Path  string `json:"path"`
	Sheet string `json:"sheet"`
}

type Row struct {
	Number int               `json:"row"`
	Values map[string]string `json:"values"`
}

type RowUpdate struct {
	Row    int               `json:"row"`
	Values map[string]string `json:"values"`
}

// ProcessRequest is the body of POST /process/start.
type ProcessRequest struct {
	Source         Source            `json:"source"`
	Child          Child             `json:"child"`
	Params         map[string]string `json:"params"`
	Outputs        map[string]string `json:"outputs,omitempty"`
	StatusColumn   string            `json:"statusColumn"`
	DoneValues     []string          `json:"doneValues,omitempty"`
	MessageColumn  string            `json:"messageColumn,omitempty"`
	SuccessMessage string            `json:"successMessage,omitempty"`
	TimeoutSeconds int               `json:"timeoutSeconds,omitempty"`
}

type Child struct {
	ArtifactID string `json:"artifactId"`
	Version    string `json:"version"`
}

type Item struct {
	Row     int    `json:"row"`
	Label   string `json:"label"`
	RunID   string `json:"runId"`
	State   string `json:"state"`
	Message string `json:"message"`
}

type BatchStatus struct {
	BatchID string `json:"batchId"`
	State   string `json:"state"`
	Message string `json:"message"`
	Total   int    `json:"total"`
	Items   []Item `json:"items"`
}

// Finished reports whether the batch will not change any more.
func (b BatchStatus) Finished() bool { return b.State != BatchRunning && b.State != "" }

// Error is a reply from the sheet service that is not a success.
type Error struct {
	Status int
	Body   string
}

func (e *Error) Error() string {
	return fmt.Sprintf("sheet service: %d %s", e.Status, strings.TrimSpace(e.Body))
}

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New(baseURL string) *Client {
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), HTTP: &http.Client{Timeout: 60 * time.Second}}
}

// Rows reads every row of a sheet (in pages of up to 1000).
func (c *Client) Rows(ctx context.Context, src Source) ([]Row, error) {
	var all []Row
	start := 0
	for {
		body := map[string]any{"source": src}
		if start > 0 {
			body["startRow"] = start
		}
		var out struct {
			Rows         []Row `json:"rows"`
			EndOfData    bool  `json:"endOfData"`
			NextStartRow int   `json:"nextStartRow"`
		}
		if err := c.post(ctx, "/batch", body, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Rows...)
		if out.EndOfData || out.NextStartRow <= start {
			return all, nil
		}
		start = out.NextStartRow
	}
}

// Update writes cells by row number and header name.
func (c *Client) Update(ctx context.Context, src Source, rows []RowUpdate) error {
	if len(rows) == 0 {
		return nil
	}
	return c.post(ctx, "/update", map[string]any{"source": src, "rows": rows}, nil)
}

// StartProcess starts a batch and returns its id.
func (c *Client) StartProcess(ctx context.Context, req ProcessRequest) (string, error) {
	var out struct {
		BatchID string `json:"batchId"`
	}
	if err := c.post(ctx, "/process/start", req, &out); err != nil {
		return "", err
	}
	if out.BatchID == "" {
		return "", fmt.Errorf("sheet service started no batch")
	}
	return out.BatchID, nil
}

func (c *Client) Process(ctx context.Context, batchID string) (BatchStatus, error) {
	var out BatchStatus
	err := c.do(ctx, http.MethodGet, "/process/"+batchID, nil, &out)
	return out, err
}

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, http.MethodPost, path, body, out)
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
		return fmt.Errorf("sheet service unreachable: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 300 {
		return &Error{Status: resp.StatusCode, Body: string(raw)}
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("sheet service reply: %w", err)
		}
	}
	return nil
}
