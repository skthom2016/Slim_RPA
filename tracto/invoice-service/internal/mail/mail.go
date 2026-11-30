// Package mail sends mail through Microsoft Graph with an application sign-in (client
// credentials, application permission Mail.Send), from one mailbox. Ported from the SIS
// integration service's Graph client. The client secret and the token never appear in an error.
package mail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Error codes.
const (
	CodeAuthFailed = "MAIL_AUTH_FAILED"
	CodeSendFailed = "MAIL_SEND_FAILED"
	CodeTooLarge   = "MAIL_TOO_LARGE"
	CodeInvalid    = "MAIL_INVALID"
)

// MaxMessageBytes is Graph's limit for a sendMail request with inline attachments (3 MB of
// attachments, counted before base64).
const MaxMessageBytes = 3 << 20

// Error is a mail failure with a code.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func fail(code, format string, a ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, a...)}
}

// Creds are the app registration and the sending mailbox. They come with each request from the
// main jobs and are kept in memory only.
type Creds struct {
	TenantID     string `json:"tenantId"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	From         string `json:"from"`
}

// Missing names the first empty field, or "".
func (c Creds) Missing() string {
	switch {
	case strings.TrimSpace(c.TenantID) == "":
		return "mail.tenantId"
	case strings.TrimSpace(c.ClientID) == "":
		return "mail.clientId"
	case c.ClientSecret == "":
		return "mail.clientSecret"
	case strings.TrimSpace(c.From) == "":
		return "mail.from"
	}
	return ""
}

// Attachment is a file on disk sent with the message.
type Attachment struct {
	Name string // shown name; defaults to the file name
	Path string
}

type Message struct {
	To          []string
	Subject     string
	HTMLBody    string
	Attachments []Attachment
}

// Sender sends a message. The engine depends on this, so tests can replace it.
type Sender interface {
	Send(ctx context.Context, creds Creds, m Message) error
}

// Graph sends through Microsoft Graph.
type Graph struct {
	LoginURL string // default https://login.microsoftonline.com
	GraphURL string // default https://graph.microsoft.com/v1.0
	HTTP     *http.Client

	mu     sync.Mutex
	tokens map[string]cachedToken
}

type cachedToken struct {
	token   string
	expires time.Time
}

const tokenSkew = 2 * time.Minute

func NewGraph() *Graph {
	return &Graph{
		LoginURL: "https://login.microsoftonline.com",
		GraphURL: "https://graph.microsoft.com/v1.0",
		HTTP:     &http.Client{Timeout: 60 * time.Second},
		tokens:   map[string]cachedToken{},
	}
}

func cacheKey(c Creds) string {
	h := sha256.Sum256([]byte(c.ClientSecret))
	return c.TenantID + "|" + c.ClientID + "|" + hex.EncodeToString(h[:6])
}

func (g *Graph) token(ctx context.Context, c Creds) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := cacheKey(c)
	if t, ok := g.tokens[key]; ok && time.Now().Before(t.expires.Add(-tokenSkew)) {
		return t.token, nil
	}
	form := neturl.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {c.ClientID},
		"client_secret": {c.ClientSecret},
		"scope":         {"https://graph.microsoft.com/.default"},
	}
	u := strings.TrimRight(g.LoginURL, "/") + "/" + neturl.PathEscape(c.TenantID) + "/oauth2/v2.0/token"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fail(CodeInvalid, "bad sign-in address")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.HTTP.Do(req)
	if err != nil {
		return "", fail(CodeSendFailed, "cannot reach the Microsoft sign-in service")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", fail(CodeAuthFailed, "Microsoft refused the application sign-in (%d%s); check the tenant ID, client ID and client secret",
			resp.StatusCode, aadCode(body))
	}
	if resp.StatusCode != http.StatusOK {
		return "", fail(CodeSendFailed, "the Microsoft sign-in service answered %d", resp.StatusCode)
	}
	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tr); err != nil || tr.AccessToken == "" {
		return "", fail(CodeAuthFailed, "Microsoft sign-in gave no token")
	}
	if tr.ExpiresIn <= 0 {
		tr.ExpiresIn = 3600
	}
	g.tokens[key] = cachedToken{token: tr.AccessToken, expires: time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)}
	return tr.AccessToken, nil
}

// aadCode picks the AADSTS code out of a sign-in error, which names the cause without any secret.
func aadCode(body []byte) string {
	var e struct {
		Codes []int `json:"error_codes"`
	}
	if json.Unmarshal(body, &e) == nil && len(e.Codes) > 0 {
		return fmt.Sprintf(", AADSTS%d", e.Codes[0])
	}
	return ""
}

// Send posts the message to /users/{from}/sendMail. Graph answers 202 when it accepts it.
func (g *Graph) Send(ctx context.Context, c Creds, m Message) error {
	if f := c.Missing(); f != "" {
		return fail(CodeInvalid, "%s is empty", f)
	}
	if len(m.To) == 0 {
		return fail(CodeInvalid, "no recipient")
	}
	atts := []map[string]any{}
	var total int
	for _, a := range m.Attachments {
		data, err := os.ReadFile(a.Path)
		if err != nil {
			return fail(CodeInvalid, "attachment %s cannot be read: %v", filepath.Base(a.Path), err)
		}
		total += len(data)
		name := a.Name
		if name == "" {
			name = filepath.Base(a.Path)
		}
		ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
		if ct == "" {
			ct = "application/octet-stream"
		}
		atts = append(atts, map[string]any{
			"@odata.type": "#microsoft.graph.fileAttachment",
			"name":        name, "contentType": ct,
			"contentBytes": base64.StdEncoding.EncodeToString(data),
		})
	}
	if total > MaxMessageBytes {
		return fail(CodeTooLarge, "attachments are %d bytes; Graph accepts up to %d in one message", total, MaxMessageBytes)
	}
	to := []map[string]any{}
	for _, a := range m.To {
		to = append(to, map[string]any{"emailAddress": map[string]string{"address": strings.TrimSpace(a)}})
	}
	payload, _ := json.Marshal(map[string]any{
		"message": map[string]any{
			"subject":      m.Subject,
			"body":         map[string]string{"contentType": "HTML", "content": m.HTMLBody},
			"toRecipients": to,
			"attachments":  atts,
		},
		"saveToSentItems": true,
	})
	u := strings.TrimRight(g.GraphURL, "/") + "/users/" + neturl.PathEscape(c.From) + "/sendMail"

	for attempt := range 2 {
		tok, err := g.token(ctx, c)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
		if err != nil {
			return fail(CodeInvalid, "bad Graph address")
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := g.HTTP.Do(req)
		if err != nil {
			return fail(CodeSendFailed, "cannot reach Microsoft Graph")
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusUnauthorized && attempt == 0:
			g.mu.Lock()
			delete(g.tokens, cacheKey(c))
			g.mu.Unlock()
			continue
		case resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent:
			return nil
		case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized:
			return fail(CodeAuthFailed, "Microsoft Graph refused to send from %s (%d%s); check that the app has the Mail.Send application permission with admin consent",
				c.From, resp.StatusCode, graphCode(body))
		default:
			return fail(CodeSendFailed, "Microsoft Graph answered %d to the send%s", resp.StatusCode, graphCode(body))
		}
	}
	return fail(CodeAuthFailed, "Microsoft Graph refused the token")
}

func graphCode(body []byte) string {
	var e struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error.Code != "" {
		msg := e.Error.Message
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return ", " + e.Error.Code + ": " + msg
	}
	return ""
}

// Code returns the code of a mail error, or "".
func Code(err error) string {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code
	}
	return ""
}
