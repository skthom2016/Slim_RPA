package mail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const secret = "s3cr3t-Value~xyz"

var creds = Creds{TenantID: "tenant-1", ClientID: "client-1", ClientSecret: secret, From: "sender@contoso.test"}

// fakeGraph is a sign-in service and Graph in one. sendStatus decides the send replies in turn.
type fakeGraph struct {
	tokens, sends atomic.Int32
	sendStatus    []int
	tokenStatus   int
	lastSend      map[string]any
}

func (f *fakeGraph) server(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/oauth2/v2.0/token"):
			f.tokens.Add(1)
			_ = r.ParseForm()
			if r.URL.Path != "/tenant-1/oauth2/v2.0/token" || r.PostForm.Get("client_secret") != secret || r.PostForm.Get("grant_type") != "client_credentials" {
				t.Errorf("token request %s %v", r.URL.Path, r.PostForm.Get("grant_type"))
			}
			if f.tokenStatus != 0 {
				w.WriteHeader(f.tokenStatus)
				_, _ = w.Write([]byte(`{"error":"invalid_client","error_codes":[7000215]}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
		case r.URL.Path == "/v1.0/users/sender@contoso.test/sendMail":
			n := f.sends.Add(1)
			if r.Header.Get("Authorization") != "Bearer tok" {
				t.Errorf("auth header %q", r.Header.Get("Authorization"))
			}
			_ = json.NewDecoder(r.Body).Decode(&f.lastSend)
			st := http.StatusAccepted
			if int(n) <= len(f.sendStatus) {
				st = f.sendStatus[n-1]
			}
			w.WriteHeader(st)
			if st == http.StatusForbidden {
				_, _ = w.Write([]byte(`{"error":{"code":"ErrorAccessDenied","message":"Access is denied."}}`))
			}
		default:
			http.NotFound(w, r)
		}
	}))
}

func client(srv *httptest.Server) *Graph {
	g := NewGraph()
	g.LoginURL, g.GraphURL = srv.URL, srv.URL+"/v1.0"
	return g
}

func TestSendWithAttachmentAndTokenCache(t *testing.T) {
	f := &fakeGraph{}
	srv := f.server(t)
	defer srv.Close()
	dir := t.TempDir()
	pdf := filepath.Join(dir, "INV10001.pdf")
	_ = os.WriteFile(pdf, []byte("%PDF-1.4 test"), 0o644)
	g := client(srv)
	m := Message{To: []string{"client@example.com"}, Subject: "Invoice INV10001", HTMLBody: "<p>Hello</p>",
		Attachments: []Attachment{{Path: pdf}}}
	for range 2 {
		if err := g.Send(context.Background(), creds, m); err != nil {
			t.Fatal(err)
		}
	}
	if f.tokens.Load() != 1 || f.sends.Load() != 2 {
		t.Errorf("tokens %d sends %d (the token should be cached)", f.tokens.Load(), f.sends.Load())
	}
	msg := f.lastSend["message"].(map[string]any)
	att := msg["attachments"].([]any)[0].(map[string]any)
	data, _ := base64.StdEncoding.DecodeString(att["contentBytes"].(string))
	if att["name"] != "INV10001.pdf" || att["contentType"] != "application/pdf" || string(data) != "%PDF-1.4 test" ||
		att["@odata.type"] != "#microsoft.graph.fileAttachment" || f.lastSend["saveToSentItems"] != true {
		t.Errorf("attachment %v", att)
	}
	if msg["body"].(map[string]any)["contentType"] != "HTML" {
		t.Error("body is not HTML")
	}
}

func TestUnauthorizedRetriesWithNewToken(t *testing.T) {
	f := &fakeGraph{sendStatus: []int{http.StatusUnauthorized}}
	srv := f.server(t)
	defer srv.Close()
	if err := client(srv).Send(context.Background(), creds, Message{To: []string{"a@b.c"}}); err != nil {
		t.Fatal(err)
	}
	if f.tokens.Load() != 2 || f.sends.Load() != 2 {
		t.Errorf("tokens %d sends %d", f.tokens.Load(), f.sends.Load())
	}
}

func TestErrorsNameTheCauseNeverTheSecret(t *testing.T) {
	f := &fakeGraph{sendStatus: []int{http.StatusForbidden}}
	srv := f.server(t)
	defer srv.Close()
	err := client(srv).Send(context.Background(), creds, Message{To: []string{"a@b.c"}})
	if Code(err) != CodeAuthFailed || !strings.Contains(err.Error(), "Mail.Send") || !strings.Contains(err.Error(), "ErrorAccessDenied") {
		t.Errorf("403: %v", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Error("error holds the secret")
	}

	bad := &fakeGraph{tokenStatus: http.StatusUnauthorized}
	srv2 := bad.server(t)
	defer srv2.Close()
	err = client(srv2).Send(context.Background(), creds, Message{To: []string{"a@b.c"}})
	if Code(err) != CodeAuthFailed || !strings.Contains(err.Error(), "AADSTS7000215") || strings.Contains(err.Error(), secret) {
		t.Errorf("bad secret: %v", err)
	}
}

func TestValidation(t *testing.T) {
	g := NewGraph()
	if err := g.Send(context.Background(), Creds{}, Message{To: []string{"a@b.c"}}); Code(err) != CodeInvalid || !strings.Contains(err.Error(), "mail.tenantId") {
		t.Errorf("empty creds: %v", err)
	}
	if err := g.Send(context.Background(), creds, Message{}); Code(err) != CodeInvalid {
		t.Errorf("no recipient: %v", err)
	}
	big := filepath.Join(t.TempDir(), "big.pdf")
	_ = os.WriteFile(big, make([]byte, MaxMessageBytes+1), 0o644)
	if err := g.Send(context.Background(), creds, Message{To: []string{"a@b.c"}, Attachments: []Attachment{{Path: big}}}); Code(err) != CodeTooLarge {
		t.Errorf("too large: %v", err)
	}
	if err := g.Send(context.Background(), creds, Message{To: []string{"a@b.c"}, Attachments: []Attachment{{Path: "nope.pdf"}}}); Code(err) != CodeInvalid {
		t.Errorf("missing attachment: %v", err)
	}
}
