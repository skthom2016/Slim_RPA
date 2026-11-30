// Package integ is the client of the integration service.
package integ

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client calls the integration service.
type Client struct {
	Base string
	HTTP *http.Client
}

// New returns a client for base.
func New(base string) *Client {
	return &Client{Base: base, HTTP: &http.Client{Timeout: 120 * time.Second}}
}

// Error is a failure reply of the service.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

// Call posts body to path and decodes the reply into out (when not nil).
func (c *Client) Call(ctx context.Context, path string, body, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &Error{Code: "INTEGRATION_UNREACHABLE", Message: "integration service not reachable"}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error struct{ Code, Message string } `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Error.Code == "" {
			e.Error.Code = fmt.Sprintf("HTTP_%d", resp.StatusCode)
		}
		return &Error{Status: resp.StatusCode, Code: e.Error.Code, Message: e.Error.Message}
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// Attachment is a mail attachment as listed.
type Attachment struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Type string `json:"type"`
}

// Message is a fetched mail.
type Message struct {
	ID          string       `json:"id"`
	MessageID   string       `json:"messageId"`
	From        string       `json:"from"`
	Subject     string       `json:"subject"`
	Date        string       `json:"date"`
	Body        string       `json:"body"`
	Attachments []Attachment `json:"attachments"`
}

// SavedFile is a file written by mail/save.
type SavedFile struct {
	Name     string `json:"name"`
	Original string `json:"original"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

// WorkItem is a queue entry.
type WorkItem struct {
	ID       string          `json:"id"`
	Queue    string          `json:"queue"`
	Key      string          `json:"key"`
	Status   string          `json:"status"`
	Attempts int             `json:"attempts"`
	Reason   string          `json:"reason"`
	Payload  json.RawMessage `json:"payload"`
}

// Fetch lists new mail.
func (c *Client) Fetch(ctx context.Context, account any, filter string, max int) ([]Message, error) {
	var out struct {
		Messages []Message `json:"messages"`
	}
	err := c.Call(ctx, "/mail/fetch", map[string]any{"account": account, "folder": "Inbox", "max": max, "subjectContains": filter}, &out)
	return out.Messages, err
}

// Save writes the attachments (or the whole message as .eml) of a message into folder.
func (c *Client) Save(ctx context.Context, account any, id, what, folder string) ([]SavedFile, error) {
	var out struct {
		Files []SavedFile `json:"files"`
	}
	err := c.Call(ctx, "/mail/save", map[string]any{"account": account, "id": id, "what": what, "folder": folder}, &out)
	return out.Files, err
}

// Processed records a message as processed.
func (c *Client) Processed(ctx context.Context, accountName, id string) error {
	return c.Call(ctx, "/mail/processed", map[string]any{"account": accountName, "id": id}, nil)
}

// Send sends a mail.
func (c *Client) Send(ctx context.Context, account any, to []string, subject, body string, attachments []string) error {
	return c.Call(ctx, "/mail/send", map[string]any{"account": account, "to": to, "subject": subject, "body": body, "attachments": attachments}, nil)
}

// Mkdirs creates folders.
func (c *Client) Mkdirs(ctx context.Context, paths ...string) error {
	return c.Call(ctx, "/files/mkdirs", map[string]any{"paths": paths}, nil)
}

// Copy copies a file without overwriting; it returns the path used.
func (c *Client) Copy(ctx context.Context, from, to string) (string, error) {
	var out struct {
		To string `json:"to"`
	}
	err := c.Call(ctx, "/files/copy", map[string]any{"from": from, "to": to}, &out)
	return out.To, err
}

// Move moves a file; it returns the path used.
func (c *Client) Move(ctx context.Context, from, to string) (string, error) {
	var out struct {
		To string `json:"to"`
	}
	err := c.Call(ctx, "/files/move", map[string]any{"from": from, "to": to}, &out)
	return out.To, err
}

// Delete removes a file.
func (c *Client) Delete(ctx context.Context, path string) error {
	return c.Call(ctx, "/files/delete", map[string]any{"path": path}, nil)
}

// AddItem adds a work item; created is false when the key already exists.
func (c *Client) AddItem(ctx context.Context, queue, key string, payload any) (id string, created bool, err error) {
	var out struct {
		ID      string `json:"id"`
		Created bool   `json:"created"`
	}
	err = c.Call(ctx, "/workitems/add", map[string]any{"queue": queue, "key": key, "payload": payload}, &out)
	return out.ID, out.Created, err
}

// Claim takes pending items of a queue and marks them running.
func (c *Client) Claim(ctx context.Context, queue string, limit int) ([]WorkItem, error) {
	var out struct {
		Items []WorkItem `json:"items"`
	}
	err := c.Call(ctx, "/workitems/claim", map[string]any{"queue": queue, "status": "Pending", "limit": limit}, &out)
	return out.Items, err
}

// Update sets an item's status and reason.
func (c *Client) Update(ctx context.Context, id, status, reason string, attemptsDelta int) error {
	return c.Call(ctx, "/workitems/update", map[string]any{"id": id, "status": status, "reason": reason, "attemptsDelta": attemptsDelta}, nil)
}

// List lists items of a queue (status empty = all).
func (c *Client) List(ctx context.Context, queue, status string) ([]WorkItem, error) {
	var out struct {
		Items []WorkItem `json:"items"`
	}
	err := c.Call(ctx, "/workitems/list", map[string]any{"queue": queue, "status": status}, &out)
	return out.Items, err
}
