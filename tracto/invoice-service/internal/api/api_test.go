package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"tracto/invoice-service/internal/mail"
)

type fakeSender struct {
	got  mail.Message
	err  error
	read []byte
}

func (f *fakeSender) Send(_ context.Context, _ mail.Creds, m mail.Message) error {
	f.got = m
	if len(m.Attachments) > 0 {
		f.read, _ = os.ReadFile(m.Attachments[0].Path)
	}
	return f.err
}

func post(h http.Handler, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return rec
}

const creds = `"mail":{"tenantId":"t","clientId":"c","clientSecret":"S3CRET","from":"sender@contoso.test"}`

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	New(&Server{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestMailTestSendsAPDFToTheSender(t *testing.T) {
	f := &fakeSender{}
	rec := post(New(&Server{Mail: f}), "/mail/test", `{`+creds+`}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if f.got.To[0] != "sender@contoso.test" || !strings.HasPrefix(string(f.read), "%PDF-") {
		t.Errorf("sent %+v, attachment %q", f.got, string(f.read[:min(8, len(f.read))]))
	}
	if strings.Contains(rec.Body.String(), "S3CRET") {
		t.Error("reply holds the secret")
	}
}

func TestMailTestErrors(t *testing.T) {
	rec := post(New(&Server{Mail: &fakeSender{}}), "/mail/test", `{"mail":{"tenantId":"t"}}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "MAIL_SETTINGS_MISSING") {
		t.Errorf("missing creds: %d %s", rec.Code, rec.Body)
	}
	f := &fakeSender{err: &mail.Error{Code: mail.CodeAuthFailed, Message: "Microsoft refused the application sign-in (401)"}}
	rec = post(New(&Server{Mail: f}), "/mail/test", `{`+creds+`,"to":"someone@example.com"}`)
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "MAIL_AUTH_FAILED") || f.got.To[0] != "someone@example.com" {
		t.Errorf("auth failure: %d %s", rec.Code, rec.Body)
	}
	if rec := post(New(&Server{}), "/mail/test", `not json`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad json: %d", rec.Code)
	}
}
