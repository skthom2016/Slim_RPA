package mail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strings"
	"sync"
	"time"

	"tracto/integration-service/internal/apperr"
)

// HTTPDoer is the part of http.Client the Graph client uses.
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

func defaultHTTP() HTTPDoer { return &http.Client{Timeout: 60 * time.Second} }

// TokenCache keeps application tokens per tenant and client until two minutes before they expire.
type TokenCache struct {
	mu sync.Mutex
	m  map[string]cachedToken
}

type cachedToken struct {
	token   string
	expires time.Time
}

// NewTokenCache returns an empty cache.
func NewTokenCache() *TokenCache { return &TokenCache{m: map[string]cachedToken{}} }

// tokenSkew is how long before expiry a cached token is no longer used.
const tokenSkew = 2 * time.Minute

type graphClient struct {
	cfg    GraphConfig
	base   string
	login  string
	tokens *TokenCache
	http   HTTPDoer
}

func (g *graphClient) cacheKey() string {
	h := sha256.Sum256([]byte(g.cfg.ClientSecret))
	return g.cfg.TenantID + "|" + g.cfg.ClientID + "|" + hex.EncodeToString(h[:6])
}

func (g *graphClient) token(ctx context.Context) (string, error) {
	g.tokens.mu.Lock()
	defer g.tokens.mu.Unlock()
	key := g.cacheKey()
	if t, ok := g.tokens.m[key]; ok && time.Now().Before(t.expires.Add(-tokenSkew)) {
		return t.token, nil
	}
	form := neturl.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {g.cfg.ClientID},
		"client_secret": {g.cfg.ClientSecret},
		"scope":         {"https://graph.microsoft.com/.default"},
	}
	u := strings.TrimRight(g.login, "/") + "/" + neturl.PathEscape(g.cfg.TenantID) + "/oauth2/v2.0/token"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return "", apperr.New(apperr.InvalidRequest, "bad Graph login address")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.http.Do(req)
	if err != nil {
		return "", apperr.New(apperr.MailUnreachable, "cannot reach the Microsoft sign-in service")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", apperr.New(apperr.AuthFailed, fmt.Sprintf("Microsoft refused the application sign-in (%d)", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		return "", apperr.New(apperr.MailUnreachable, fmt.Sprintf("the Microsoft sign-in service answered %d", resp.StatusCode))
	}
	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tr); err != nil || tr.AccessToken == "" {
		return "", apperr.New(apperr.AuthFailed, "Microsoft sign-in gave no token")
	}
	if tr.ExpiresIn <= 0 {
		tr.ExpiresIn = 3600
	}
	g.tokens.m[key] = cachedToken{token: tr.AccessToken, expires: time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)}
	return tr.AccessToken, nil
}

func (g *graphClient) secrets() []string { return []string{g.cfg.ClientSecret} }

// do sends a request with the application token and returns the status and body. A 401 clears the
// cached token and retries once.
func (g *graphClient) do(ctx context.Context, method, url string, body any, prefer bool) (int, []byte, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return 0, nil, apperr.New(apperr.InvalidRequest, "bad request body")
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := g.token(ctx)
		if err != nil {
			return 0, nil, err
		}
		var rd io.Reader
		if payload != nil {
			rd = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, url, rd)
		if err != nil {
			return 0, nil, apperr.New(apperr.InvalidRequest, "bad Graph address")
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Accept", "application/json")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if prefer {
			req.Header.Add("Prefer", `IdType="ImmutableId"`)
			req.Header.Add("Prefer", `outlook.body-content-type="text"`)
		}
		resp, err := g.http.Do(req)
		if err != nil {
			return 0, nil, apperr.New(apperr.MailUnreachable, "cannot reach Microsoft Graph")
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			g.tokens.mu.Lock()
			delete(g.tokens.m, g.cacheKey())
			g.tokens.mu.Unlock()
			continue
		}
		return resp.StatusCode, b, nil
	}
	return 0, nil, apperr.New(apperr.AuthFailed, "Microsoft Graph refused the token")
}

func statusErr(code int, what string) error {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return apperr.New(apperr.AuthFailed, fmt.Sprintf("Microsoft Graph refused access to %s (%d)", what, code))
	case code == http.StatusNotFound:
		return apperr.New(apperr.NotFound, what+" not found")
	}
	return apperr.New(apperr.MailUnreachable, fmt.Sprintf("Microsoft Graph answered %d for %s", code, what))
}

func (g *graphClient) userURL(parts ...string) string {
	return strings.TrimRight(g.base, "/") + "/users/" + neturl.PathEscape(g.cfg.Mailbox) + "/" + strings.Join(parts, "/")
}

func graphFolder(f string) string {
	if f == "" || strings.EqualFold(f, "inbox") {
		return "inbox"
	}
	return neturl.PathEscape(f)
}

func (g *graphClient) Test(ctx context.Context) error {
	code, _, err := g.do(ctx, http.MethodGet, g.userURL("mailFolders", "inbox")+"?$select=id", nil, false)
	if err != nil {
		return err
	}
	if code != http.StatusOK {
		return statusErr(code, "the mailbox")
	}
	return nil
}

type gMessage struct {
	ID                string `json:"id"`
	InternetMessageID string `json:"internetMessageId"`
	Subject           string `json:"subject"`
	ReceivedDateTime  string `json:"receivedDateTime"`
	From              struct {
		EmailAddress struct {
			Address string `json:"address"`
		} `json:"emailAddress"`
	} `json:"from"`
	Body struct {
		Content     string `json:"content"`
		ContentType string `json:"contentType"`
	} `json:"body"`
	HasAttachments bool          `json:"hasAttachments"`
	Attachments    []gAttachment `json:"attachments"`
}

type gAttachment struct {
	ID          string `json:"id"`
	Type        string `json:"@odata.type"`
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Size        int    `json:"size"`
}

func (a gAttachment) isFile() bool {
	return a.Type == "" || strings.EqualFold(a.Type, "#microsoft.graph.fileAttachment")
}

func (g *graphClient) Fetch(ctx context.Context, o FetchOptions) ([]Message, error) {
	max := o.Max
	if max <= 0 {
		max = 100
	}
	q := neturl.Values{}
	q.Set("$top", "50")
	q.Set("$orderby", "receivedDateTime asc")
	q.Set("$select", "id,internetMessageId,subject,receivedDateTime,from,body,hasAttachments")
	q.Set("$expand", "attachments($select=id,name,size,contentType)")
	if o.SinceDays > 0 {
		q.Set("$filter", "receivedDateTime ge "+sinceTime(o.SinceDays).UTC().Format("2006-01-02T15:04:05Z"))
	}
	next := g.userURL("mailFolders", graphFolder(o.Folder), "messages") + "?" + q.Encode()
	out := []Message{}
	needle := strings.ToLower(o.SubjectContains)
	for pages := 0; next != "" && len(out) < max && pages < 100; pages++ {
		code, body, err := g.do(ctx, http.MethodGet, next, nil, true)
		if err != nil {
			return nil, err
		}
		if code != http.StatusOK {
			return nil, statusErr(code, "the mail list")
		}
		var page struct {
			Value    []gMessage `json:"value"`
			NextLink string     `json:"@odata.nextLink"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, apperr.New(apperr.MailUnreachable, "Microsoft Graph gave an unreadable list")
		}
		var cand []gMessage
		var ids []string
		for _, m := range page.Value {
			// $filter on the subject is not allowed together with $orderby, so it is applied here.
			if needle != "" && !strings.Contains(strings.ToLower(m.Subject), needle) {
				continue
			}
			cand = append(cand, m)
			ids = append(ids, m.ID)
		}
		skip := map[string]bool{}
		if o.Skip != nil && len(ids) > 0 {
			if skip, err = o.Skip(ids); err != nil {
				return nil, err
			}
		}
		for _, m := range cand {
			if skip[m.ID] || len(out) >= max {
				continue
			}
			msg := Message{ID: m.ID, MessageID: m.InternetMessageID, From: m.From.EmailAddress.Address, Subject: m.Subject,
				Date: m.ReceivedDateTime, Body: m.Body.Content, Attachments: []Attachment{}}
			if strings.EqualFold(m.Body.ContentType, "html") {
				msg.Body = strings.TrimSpace(htmlToText(m.Body.Content))
			}
			for _, a := range m.Attachments {
				if a.isFile() {
					msg.Attachments = append(msg.Attachments, Attachment{Name: a.Name, Size: a.Size, Type: a.ContentType})
				}
			}
			out = append(out, msg)
		}
		next = page.NextLink
	}
	return out, nil
}

func (g *graphClient) Attachments(ctx context.Context, folder, id string) ([]File, error) {
	code, body, err := g.do(ctx, http.MethodGet, g.userURL("messages", neturl.PathEscape(id), "attachments")+"?$select=id,name,size,contentType", nil, false)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, statusErr(code, "the message")
	}
	var list struct {
		Value []gAttachment `json:"value"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, apperr.New(apperr.MailUnreachable, "Microsoft Graph gave an unreadable attachment list")
	}
	files := []File{}
	for _, a := range list.Value {
		if !a.isFile() {
			continue
		}
		code, data, err := g.do(ctx, http.MethodGet, g.userURL("messages", neturl.PathEscape(id), "attachments", neturl.PathEscape(a.ID), "$value"), nil, false)
		if err != nil {
			return nil, err
		}
		if code != http.StatusOK {
			return nil, statusErr(code, "an attachment")
		}
		files = append(files, File{Name: a.Name, Type: a.ContentType, Data: data})
	}
	return files, nil
}

func (g *graphClient) Raw(ctx context.Context, folder, id string) ([]byte, error) {
	code, data, err := g.do(ctx, http.MethodGet, g.userURL("messages", neturl.PathEscape(id), "$value"), nil, false)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, statusErr(code, "the message")
	}
	return data, nil
}

func recipients(list []string) []map[string]any {
	out := []map[string]any{}
	for _, a := range list {
		out = append(out, map[string]any{"emailAddress": map[string]string{"address": strings.TrimSpace(a)}})
	}
	return out
}

func (g *graphClient) Send(ctx context.Context, r SendRequest) error {
	if len(r.To) == 0 {
		return apperr.New(apperr.InvalidRequest, "at least one recipient is required")
	}
	atts := []map[string]any{}
	for _, f := range r.Attachments {
		ct := f.Type
		if ct == "" {
			ct = "application/octet-stream"
		}
		atts = append(atts, map[string]any{
			"@odata.type": "#microsoft.graph.fileAttachment",
			"name":        f.Name, "contentType": ct,
			"contentBytes": base64.StdEncoding.EncodeToString(f.Data),
		})
	}
	msg := map[string]any{
		"subject":      r.Subject,
		"body":         map[string]string{"contentType": "Text", "content": r.Body},
		"toRecipients": recipients(r.To),
		"ccRecipients": recipients(r.Cc),
		"attachments":  atts,
	}
	var url string
	var payload any
	if r.ReplyToID != "" {
		url = g.userURL("messages", neturl.PathEscape(r.ReplyToID), "reply")
		payload = map[string]any{"message": msg, "comment": r.Body}
		delete(msg, "body")
	} else {
		url = g.userURL("sendMail")
		payload = map[string]any{"message": msg, "saveToSentItems": true}
	}
	code, _, err := g.do(ctx, http.MethodPost, url, payload, false)
	if err != nil {
		if ae, ok := err.(*apperr.Error); ok && ae.Code != apperr.InvalidRequest {
			return apperr.New(apperr.MailSendFailed, ae.Message)
		}
		return err
	}
	if code != http.StatusAccepted && code != http.StatusOK && code != http.StatusNoContent {
		return apperr.New(apperr.MailSendFailed, fmt.Sprintf("Microsoft Graph answered %d to the send", code))
	}
	return nil
}
