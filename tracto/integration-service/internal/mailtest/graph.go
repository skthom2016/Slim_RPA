package mailtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// FakeGraph is an httptest double of the Microsoft login and Graph endpoints.
type FakeGraph struct {
	*httptest.Server
	mu         sync.Mutex
	Secret     string // the client secret the token endpoint accepts
	ExpiresIn  int
	TokenCalls int
	Tokens     []string
	Sent       []map[string]any
	SentPath   []string
	SendStatus int
	Requests   []string // "METHOD path?query"
	Prefer     []string
}

const (
	Tenant  = "tenant-1"
	Client  = "client-1"
	Mailbox = "mailbox@contoso.example"
)

func NewFakeGraph(t *testing.T, secret string) *FakeGraph {
	t.Helper()
	f := &FakeGraph{Secret: secret, ExpiresIn: 3600, SendStatus: 202}
	mux := http.NewServeMux()
	mux.HandleFunc("/"+Tenant+"/oauth2/v2.0/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.TokenCalls++
		n := f.TokenCalls
		f.mu.Unlock()
		if r.Form.Get("grant_type") != "client_credentials" || r.Form.Get("scope") != "https://graph.microsoft.com/.default" || r.Form.Get("client_id") != "client-1" {
			http.Error(w, `{"error":"invalid_request"}`, 400)
			return
		}
		if r.Form.Get("client_secret") != f.Secret {
			// a real login service may echo details; the client must not pass them on
			http.Error(w, `{"error":"invalid_client","error_description":"bad secret `+r.Form.Get("client_secret")+`"}`, 401)
			return
		}
		tok := "tok-" + string(rune('0'+n))
		f.mu.Lock()
		f.Tokens = append(f.Tokens, tok)
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": tok, "expires_in": f.ExpiresIn, "token_type": "Bearer"})
	})
	mux.HandleFunc("/v1.0/users/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.Requests = append(f.Requests, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		f.Prefer = append(f.Prefer, r.Header.Values("Prefer")...)
		issued := append([]string{}, f.Tokens...)
		f.mu.Unlock()
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer tok-") || len(issued) == 0 {
			http.Error(w, `{"error":{"code":"InvalidAuthenticationToken"}}`, 401)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/v1.0/users/mailbox@contoso.example/")
		switch {
		case path == "mailFolders/inbox":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "inbox"})
		case path == "mailFolders/inbox/messages":
			f.messages(w, r)
		case path == "sendMail" || strings.HasSuffix(path, "/reply"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			f.Sent = append(f.Sent, body)
			f.SentPath = append(f.SentPath, path)
			f.mu.Unlock()
			w.WriteHeader(f.SendStatus)
		case path == "messages/m1/attachments":
			_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{
				{"@odata.type": "#microsoft.graph.fileAttachment", "id": "a1", "name": "alpha_1.pdf", "size": len(PDFBytes), "contentType": "application/pdf"},
				{"@odata.type": "#microsoft.graph.itemAttachment", "id": "a2", "name": "forwarded item"},
			}})
		case path == "messages/m1/attachments/a1/$value":
			w.Write(PDFBytes)
		case path == "messages/m1/$value":
			w.Write(MsgPDF())
		default:
			http.Error(w, `{"error":{"code":"ErrorItemNotFound"}}`, 404)
		}
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func (f *FakeGraph) messages(w http.ResponseWriter, r *http.Request) {
	all := []map[string]any{
		{"id": "m1", "internetMessageId": "<pdf-1@example.test>", "subject": "Payment advice ALPHA", "receivedDateTime": "2026-11-30T04:30:00Z",
			"from": map[string]any{"emailAddress": map[string]string{"address": "ap@alpha.example"}}, "hasAttachments": true,
			"body": map[string]string{"contentType": "text", "content": "Please find the advice."},
			"attachments": []map[string]any{
				{"@odata.type": "#microsoft.graph.fileAttachment", "id": "a1", "name": "alpha_1.pdf", "size": len(PDFBytes), "contentType": "application/pdf"}}},
		{"id": "m2", "internetMessageId": "<plain-2@example.test>", "subject": "Payment advice BETA", "receivedDateTime": "2026-11-30T05:30:00Z",
			"from": map[string]any{"emailAddress": map[string]string{"address": "ap@beta.example"}}, "hasAttachments": false,
			"body": map[string]string{"contentType": "html", "content": "<p>Paid 100</p>"}, "attachments": []any{}},
		{"id": "m3", "internetMessageId": "<other-3@example.test>", "subject": "Lunch on Friday", "receivedDateTime": "2026-11-30T06:30:00Z",
			"from": map[string]any{"emailAddress": map[string]string{"address": "friend@example.test"}}, "hasAttachments": false,
			"body": map[string]string{"contentType": "text", "content": "pizza?"}, "attachments": []any{}},
	}
	// two pages: the first holds m1 and m2, the next link leads to m3
	if r.URL.Query().Get("page") == "2" {
		_ = json.NewEncoder(w).Encode(map[string]any{"value": all[2:]})
		return
	}
	next := "http://" + r.Host + r.URL.Path + "?page=2"
	_ = json.NewEncoder(w).Encode(map[string]any{"value": all[:2], "@odata.nextLink": next})
}
