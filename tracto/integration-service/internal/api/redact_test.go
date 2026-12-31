package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"tracto/integration-service/internal/apperr"
	"tracto/integration-service/internal/mailtest"
)

func nil2() context.Context { return context.Background() }

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestApperrRedact(t *testing.T) {
	got := apperr.Redact("pw=abc123 and abc123456 and ab", []string{"abc123", "abc123456", "ab", ""})
	if strings.Contains(got, "abc123") {
		t.Fatalf("not redacted: %s", got)
	}
}

// Known secrets are fed through every error path; none may appear in a reply or in the log.
func TestNoSecretInAnyErrorReplyOrLog(t *testing.T) {
	r := newRig(t)
	const (
		imapPW  = "imap-PW-0xDEADBEEF"
		wrongCS = "client-secret-0xBADC0DE"
		pathSec = "pathsecret0xFEED"
	)
	gmail := func(extra map[string]any) map[string]any {
		im := map[string]any{"host": "127.0.0.1", "port": freePort(t), "smtpHost": "127.0.0.1", "smtpPort": freePort(t), "user": "u@example.test", "password": imapPW}
		for k, v := range extra {
			im[k] = v
		}
		return map[string]any{"name": "gmail", "kind": "imap", "imap": im}
	}
	badGraph := func(secret string) map[string]any {
		return map[string]any{"name": "outlook", "kind": "graph-app", "graph": map[string]any{
			"tenantId": mailtest.Tenant, "clientId": mailtest.Client, "clientSecret": secret, "mailbox": mailtest.Mailbox}}
	}
	downFake := mailtest.NewFakeGraph(t, wrongCS) // closed below
	downFake.Close()
	_ = downFake

	type tc struct {
		name, path string
		body       any
		code       string
	}
	cases := []tc{
		{"graph wrong secret (login echoes it)", "/mail/test", map[string]any{"account": badGraph(wrongCS)}, "AUTH_FAILED"},
		{"imap unreachable", "/mail/test", map[string]any{"account": gmail(nil)}, "MAIL_UNREACHABLE"},
		{"imap fetch unreachable", "/mail/fetch", map[string]any{"account": gmail(nil)}, "MAIL_UNREACHABLE"},
		{"imap save unreachable", "/mail/save", map[string]any{"account": gmail(nil), "id": "<a>", "what": "eml", "folder": r.p("x")}, "MAIL_UNREACHABLE"},
		{"smtp unreachable", "/mail/send", map[string]any{"account": gmail(nil), "to": []string{"a@x.example"}, "subject": "s"}, "MAIL_SEND_FAILED"},
		{"unknown kind with password", "/mail/test", map[string]any{"account": map[string]any{"name": "x", "kind": imapPW, "imap": map[string]any{"password": imapPW}}}, "INVALID_REQUEST"},
		{"missing graph field", "/mail/test", map[string]any{"account": map[string]any{"name": "x", "kind": "graph-app", "graph": map[string]any{"clientSecret": wrongCS}}}, "INVALID_REQUEST"},
		{"missing imap host", "/mail/test", map[string]any{"account": map[string]any{"name": "x", "kind": "imap", "imap": map[string]any{"password": imapPW}}}, "INVALID_REQUEST"},
		{"plain mode to a real host", "/mail/test", map[string]any{"account": gmail(map[string]any{"host": "imap.gmail.com", "tls": "none"})}, "INVALID_REQUEST"},
		{"insecure smtp to a real host", "/mail/send", map[string]any{"account": gmail(map[string]any{"smtpHost": "smtp.gmail.com", "smtpTls": "insecure"}), "to": []string{"a@x.example"}}, "INVALID_REQUEST"},
		{"folder outside the root holds the secret", "/mail/save", map[string]any{"account": badGraph(wrongCS), "id": "m1", "what": "eml", "folder": filepath.Join(t.TempDir(), pathSec+imapPW)}, "PATH_NOT_ALLOWED"},
		{"attachment path outside the root", "/mail/send", map[string]any{"account": gmail(nil), "to": []string{"a@x.example"}, "attachments": []string{filepath.Join(t.TempDir(), wrongCS)}}, "PATH_NOT_ALLOWED"},
		{"attachment missing, name holds the secret", "/mail/send", map[string]any{"account": gmail(nil), "to": []string{"a@x.example"}, "attachments": []string{r.p(imapPW + ".pdf")}}, "NOT_FOUND"},
		{"no recipient", "/mail/send", map[string]any{"account": gmail(nil), "to": []string{}, "subject": imapPW}, "INVALID_REQUEST"},
		{"processed without id (account object)", "/mail/processed", map[string]any{"account": badGraph(wrongCS)}, "INVALID_REQUEST"},
		{"bad what", "/mail/save", map[string]any{"account": gmail(nil), "id": "x", "what": imapPW, "folder": r.p("x")}, "INVALID_REQUEST"},
		{"malformed JSON holding a secret", "/mail/test", `{"account":{"imap":{"password":"` + imapPW + `"`, "INVALID_REQUEST"},
		{"wrong JSON type holding a secret", "/mail/fetch", `{"account":"` + imapPW + `"}`, "INVALID_REQUEST"},
		{"negative max", "/mail/fetch", map[string]any{"account": badGraph(wrongCS), "max": -1}, "INVALID_REQUEST"},
	}
	for _, c := range cases {
		st, raw, out := r.call(c.path, c.body)
		e, _ := out["error"].(map[string]any)
		if e == nil || e["code"] != c.code {
			t.Errorf("%s: want %s, got %d %s", c.name, c.code, st, raw)
		}
		for _, sec := range []string{imapPW, wrongCS, pathSec, graphSecret} {
			if strings.Contains(raw, sec) {
				t.Errorf("%s: secret %q in the reply: %s", c.name, sec, raw)
			}
		}
	}

	// a send failure at the Graph end, a good token but a rejected send
	r.fake.SendStatus = http.StatusBadRequest
	st, raw, _ := r.call("/mail/send", map[string]any{"account": r.graph, "to": []string{"a@x.example"}, "subject": "s"})
	if st != 502 || strings.Contains(raw, graphSecret) {
		t.Errorf("graph send failure: %d %s", st, raw)
	}

	// a Graph that is down
	down := httptest.NewServer(http.NotFoundHandler())
	url := down.URL
	down.Close()
	r.srv.Mail.GraphLogin, r.srv.Mail.GraphBaseURL = url, url+"/v1.0"
	st, raw, _ = r.call("/mail/test", map[string]any{"account": badGraph(wrongCS)})
	if st != 502 || strings.Contains(raw, wrongCS) {
		t.Errorf("graph down: %d %s", st, raw)
	}

	// an error that is not an apperr.Error never shows its text
	rec := httptest.NewRecorder()
	r.srv.fail(rec, httptest.NewRequest(http.MethodPost, "/x", nil), errors.New("driver said password="+imapPW), imapPW)
	if strings.Contains(rec.Body.String(), imapPW) || !strings.Contains(rec.Body.String(), "INTERNAL") {
		t.Errorf("internal error: %s", rec.Body)
	}
	// a message that does hold a secret is cleaned
	rec = httptest.NewRecorder()
	r.srv.fail(rec, httptest.NewRequest(http.MethodPost, "/x", nil), apperr.New(apperr.NotFound, "file "+imapPW+" missing"), imapPW)
	if strings.Contains(rec.Body.String(), imapPW) || !strings.Contains(rec.Body.String(), "****") {
		t.Errorf("redaction: %s", rec.Body)
	}

	// the log never holds a secret either
	for _, sec := range []string{imapPW, wrongCS, pathSec, graphSecret} {
		if strings.Contains(r.logs.String(), sec) {
			t.Errorf("secret %q in the log:\n%s", sec, r.logs.String())
		}
	}
	if r.logs.Len() == 0 {
		t.Error("expected log lines for the failures")
	}
}

// Successful replies never carry a credential either.
func TestNoSecretInSuccessReplies(t *testing.T) {
	r := newRig(t)
	for _, c := range []struct {
		path string
		body any
	}{
		{"/mail/test", map[string]any{"account": r.graph}},
		{"/mail/fetch", map[string]any{"account": r.graph}},
		{"/mail/save", map[string]any{"account": r.graph, "id": "m1", "what": "attachments", "folder": r.p("o")}},
	} {
		_, raw, _ := r.call(c.path, c.body)
		if strings.Contains(raw, graphSecret) || strings.Contains(raw, "tok-") {
			t.Errorf("%s: credential in reply: %s", c.path, raw)
		}
	}
	if strings.Contains(r.logs.String(), graphSecret) || strings.Contains(r.logs.String(), "tok-") {
		t.Error("credential in the log")
	}
}
