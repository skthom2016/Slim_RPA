package portal

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"tracto/billing-portal/internal/data"
)

const testUser, testPass = "robot", "S3cret-Pass!"

// The seed is built for 30 November 2026, so the invoices are dated October 2026.
var seedTime = time.Date(2026, 11, 30, 10, 0, 0, 0, time.Local)

func newTest() *Server {
	return New(Config{Username: testUser, Password: testPass}, data.Seed(seedTime))
}

func do(s http.Handler, method, path string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// signIn signs in and returns the session cookie.
func signIn(t *testing.T, s http.Handler) *http.Cookie {
	t.Helper()
	rec := do(s, http.MethodPost, "/login", url.Values{"username": {testUser}, "password": {testPass}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/report" {
		t.Fatalf("sign-in: %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return c
		}
	}
	t.Fatal("no session cookie after sign-in")
	return nil
}

func TestLoginPageHasLabelledFields(t *testing.T) {
	rec := do(newTest(), http.MethodGet, "/login", nil)
	body := rec.Body.String()
	for _, want := range []string{`<label for="username">User name</label>`, `<label for="password">Password</label>`, `>Sign in</button>`} {
		if !strings.Contains(body, want) {
			t.Errorf("login page lacks %s", want)
		}
	}
}

func TestWrongPasswordShowsMessageAndNoCookie(t *testing.T) {
	rec := do(newTest(), http.MethodPost, "/login", url.Values{"username": {testUser}, "password": {"wrong"}})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "User name or password is wrong") {
		t.Error("message missing")
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Error("a cookie was set")
	}
}

func TestRightPasswordRedirectsToReport(t *testing.T) {
	s := newTest()
	c := signIn(t, s)
	if !c.HttpOnly {
		t.Error("session cookie is not HttpOnly")
	}
	if rec := do(s, http.MethodGet, "/report", nil, c); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<h1>Invoice report</h1>") {
		t.Fatalf("report with session: %d", rec.Code)
	}
}

func TestPagesWithoutSessionRedirectToLogin(t *testing.T) {
	s := newTest()
	for _, p := range []string{"/report", "/documents", "/documents?invoice=INV10001"} {
		rec := do(s, http.MethodGet, p, nil)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
			t.Errorf("%s: %d to %q", p, rec.Code, rec.Header().Get("Location"))
		}
	}
	bogus := &http.Cookie{Name: sessionCookie, Value: "not-a-session"}
	if rec := do(s, http.MethodGet, "/report", nil, bogus); rec.Code != http.StatusSeeOther {
		t.Errorf("bogus session: %d", rec.Code)
	}
}

func TestLogoutEndsSession(t *testing.T) {
	s := newTest()
	c := signIn(t, s)
	do(s, http.MethodPost, "/logout", nil, c)
	if rec := do(s, http.MethodGet, "/report", nil, c); rec.Code != http.StatusSeeOther {
		t.Fatalf("after sign-out: %d", rec.Code)
	}
}

func TestPasswordIsNotLogged(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	s := newTest()
	do(s, http.MethodPost, "/login", url.Values{"username": {testUser}, "password": {"wrong-" + testPass}})
	signIn(t, s)
	if strings.Contains(buf.String(), testPass) {
		t.Fatalf("log holds the password: %s", buf.String())
	}
}
