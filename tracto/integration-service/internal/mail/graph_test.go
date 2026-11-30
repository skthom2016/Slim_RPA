package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"tracto/integration-service/internal/apperr"
	"tracto/integration-service/internal/mailtest"
)

const graphSecret = "graph-client-secret-ZZ9"

func graphClientFor(f *mailtest.FakeGraph, secret string, cache *TokenCache) *graphClient {
	return &graphClient{
		cfg:  GraphConfig{TenantID: mailtest.Tenant, ClientID: mailtest.Client, ClientSecret: secret, Mailbox: mailtest.Mailbox},
		base: f.URL + "/v1.0", login: f.URL, tokens: cache, http: defaultHTTP(),
	}
}

func TestGraph_FetchOldestFirstPagingFiltersAndProcessed(t *testing.T) {
	f := mailtest.NewFakeGraph(t, graphSecret)
	c := graphClientFor(f, graphSecret, NewTokenCache())
	ctx := context.Background()

	msgs, err := c.Fetch(ctx, FetchOptions{Max: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 3 || msgs[0].ID != "m1" || msgs[2].ID != "m3" {
		t.Fatalf("paging/order: %+v", msgs)
	}
	m := msgs[0]
	if m.MessageID != "<pdf-1@example.test>" || m.From != "ap@alpha.example" || m.Subject != "Payment advice ALPHA" ||
		m.Date != "2026-11-30T04:30:00Z" || m.Body != "Please find the advice." ||
		len(m.Attachments) != 1 || m.Attachments[0].Name != "alpha_1.pdf" || m.Attachments[0].Type != "application/pdf" {
		t.Fatalf("record: %+v", m)
	}
	if msgs[1].Body != "Paid 100" || len(msgs[1].Attachments) != 0 {
		t.Fatalf("html body / attachments: %+v", msgs[1])
	}

	msgs, _ = c.Fetch(ctx, FetchOptions{SubjectContains: "PAYMENT ADVICE"})
	if len(msgs) != 2 {
		t.Fatalf("subject filter: %d", len(msgs))
	}
	skip := func(ids []string) (map[string]bool, error) { return map[string]bool{"m1": true}, nil }
	msgs, _ = c.Fetch(ctx, FetchOptions{Skip: skip})
	if len(msgs) != 2 || msgs[0].ID != "m2" {
		t.Fatalf("skip: %+v", msgs)
	}
	msgs, _ = c.Fetch(ctx, FetchOptions{Max: 1, Skip: skip})
	if len(msgs) != 1 || msgs[0].ID != "m2" {
		t.Fatalf("max: %+v", msgs)
	}

	// sinceDays narrows on the server through $filter, oldest first through $orderby
	_, _ = c.Fetch(ctx, FetchOptions{SinceDays: 3})
	var saw bool
	for _, r := range f.Requests {
		if strings.Contains(r, "orderby=receivedDateTime+asc") && strings.Contains(r, "%24filter=receivedDateTime+ge+") || strings.Contains(r, "$filter=receivedDateTime+ge+") {
			saw = true
		}
	}
	if !saw {
		t.Fatalf("no server side filter in %v", f.Requests)
	}
	if !strings.Contains(strings.Join(f.Prefer, ","), `outlook.body-content-type="text"`) {
		t.Fatalf("Prefer headers: %v", f.Prefer)
	}
	for _, r := range f.Requests {
		if strings.HasPrefix(r, "PATCH") || strings.HasPrefix(r, "DELETE") {
			t.Fatalf("a mailbox was modified: %s", r)
		}
	}
}

func TestGraph_AttachmentsAndRaw(t *testing.T) {
	f := mailtest.NewFakeGraph(t, graphSecret)
	c := graphClientFor(f, graphSecret, NewTokenCache())
	files, err := c.Attachments(context.Background(), "", "m1")
	if err != nil || len(files) != 1 || files[0].Name != "alpha_1.pdf" || !bytes.Equal(files[0].Data, pdfBytes) {
		t.Fatalf("attachments: %v %+v", err, files)
	}
	raw, err := c.Raw(context.Background(), "", "m1")
	if err != nil || !bytes.Equal(raw, msgPDF()) {
		t.Fatalf("raw: %v", err)
	}
	_, err = c.Raw(context.Background(), "", "nope")
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.NotFound {
		t.Fatalf("missing message: %v", err)
	}
}

func TestGraph_TokenIsCachedPerTenantAndClientUntilTwoMinutesBeforeExpiry(t *testing.T) {
	f := mailtest.NewFakeGraph(t, graphSecret)
	cache := NewTokenCache()
	c := graphClientFor(f, graphSecret, cache)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if err := c.Test(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if f.TokenCalls != 1 {
		t.Fatalf("token requested %d times for 3 calls", f.TokenCalls)
	}
	// a second client object with the same tenant and client shares the cache
	if err := graphClientFor(f, graphSecret, cache).Test(ctx); err != nil || f.TokenCalls != 1 {
		t.Fatalf("shared cache: %v calls=%d", err, f.TokenCalls)
	}
	// a different client id is a different token
	other := graphClientFor(f, graphSecret, cache)
	other.cfg.ClientID = "client-2"
	if err := other.Test(ctx); err == nil {
		t.Fatal("the fake only knows client-1")
	}

	// age the cached token to 90 seconds before expiry: it must be replaced
	key := c.cacheKey()
	cache.mu.Lock()
	cache.m[key] = cachedToken{token: cache.m[key].token, expires: time.Now().Add(90 * time.Second)}
	cache.mu.Unlock()
	callsBefore := f.TokenCalls
	if err := c.Test(ctx); err != nil {
		t.Fatal(err)
	}
	if f.TokenCalls != callsBefore+1 {
		t.Fatalf("token within 2 minutes of expiry was reused (calls %d -> %d)", callsBefore, f.TokenCalls)
	}
	// 10 minutes left: reused
	cache.mu.Lock()
	cache.m[key] = cachedToken{token: cache.m[key].token, expires: time.Now().Add(10 * time.Minute)}
	cache.mu.Unlock()
	callsBefore = f.TokenCalls
	_ = c.Test(ctx)
	if f.TokenCalls != callsBefore {
		t.Fatal("a fresh token was not reused")
	}
}

func TestGraph_ExpiresInUnderTwoMinutesIsNeverCached(t *testing.T) {
	f := mailtest.NewFakeGraph(t, graphSecret)
	f.ExpiresIn = 100
	c := graphClientFor(f, graphSecret, NewTokenCache())
	_ = c.Test(context.Background())
	_ = c.Test(context.Background())
	if f.TokenCalls != 2 {
		t.Fatalf("calls %d", f.TokenCalls)
	}
}

func TestGraph_WrongSecretIsAuthFailedWithoutTheSecret(t *testing.T) {
	f := mailtest.NewFakeGraph(t, graphSecret)
	const bad = "the-wrong-secret-QQ7"
	err := graphClientFor(f, bad, NewTokenCache()).Test(context.Background())
	e, ok := err.(*apperr.Error)
	if !ok || e.Code != apperr.AuthFailed {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error(), bad) {
		t.Fatalf("secret in error: %v", err)
	}
}

func TestGraph_UnreachableIsMailUnreachable(t *testing.T) {
	f := mailtest.NewFakeGraph(t, graphSecret)
	c := graphClientFor(f, graphSecret, NewTokenCache())
	f.Close()
	err := c.Test(context.Background())
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.MailUnreachable || strings.Contains(err.Error(), graphSecret) {
		t.Fatalf("got %v", err)
	}
}

func TestGraph_Send(t *testing.T) {
	f := mailtest.NewFakeGraph(t, graphSecret)
	c := graphClientFor(f, graphSecret, NewTokenCache())
	err := c.Send(context.Background(), SendRequest{
		To: []string{"a@x.example"}, Cc: []string{"b@x.example"}, Subject: "Report", Body: "Hello",
		Attachments: []File{{Name: "r.xlsx", Data: pdfBytes}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Sent) != 1 || f.SentPath[0] != "sendMail" {
		t.Fatalf("sent: %v %v", f.Sent, f.SentPath)
	}
	raw, _ := json.Marshal(f.Sent[0])
	for _, want := range []string{`"subject":"Report"`, `"a@x.example"`, `"b@x.example"`, `"contentBytes"`, `fileAttachment`, `"saveToSentItems":true`, `"content":"Hello"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("sendMail body lacks %s: %s", want, raw)
		}
	}

	// reply uses the reply endpoint of the original message
	if err := c.Send(context.Background(), SendRequest{To: []string{"a@x.example"}, Subject: "Re", Body: "ok", ReplyToID: "m1"}); err != nil {
		t.Fatal(err)
	}
	if f.SentPath[1] != "messages/m1/reply" {
		t.Fatalf("reply path %q", f.SentPath[1])
	}

	f.SendStatus = http.StatusBadRequest
	err = c.Send(context.Background(), SendRequest{To: []string{"a@x.example"}, Subject: "s", Body: "b"})
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.MailSendFailed {
		t.Fatalf("failed send: %v", err)
	}
	if err := c.Send(context.Background(), SendRequest{Subject: "s"}); err == nil {
		t.Fatal("send without recipient must fail")
	}
}
