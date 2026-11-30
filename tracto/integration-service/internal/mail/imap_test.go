package mail

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"tracto/integration-service/internal/apperr"
)

const testPassword = "imap-pass-w0rd-XYZ"

// startIMAP runs an in-memory IMAP server holding the three test messages and points the client at it.
func startIMAP(t *testing.T) (host string, port int) {
	t.Helper()
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("demo@example.test", testPassword)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		InsecureAuth: true,
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })

	c, err := imapclient.DialInsecure(ln.Addr().String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Login("demo@example.test", testPassword).Wait(); err != nil {
		t.Fatal(err)
	}
	for _, m := range [][]byte{msgPDF(), msgNoAttachment(), msgHostile()} {
		cmd := c.Append("INBOX", int64(len(m)), &imap.AppendOptions{Time: time.Now()})
		if _, err := cmd.Write(m); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", addr.Port
}

func imapAccount(host string, port int, password string) *imapClient {
	return &imapClient{cfg: IMAPConfig{Host: host, Port: port, TLS: "none", User: "demo@example.test", Password: password}}
}

func TestIMAP_FetchOldestFirstWithAttachmentsAndProcessedSkip(t *testing.T) {
	host, port := startIMAP(t)
	c := imapAccount(host, port, testPassword)
	ctx := context.Background()

	if err := c.Test(ctx); err != nil {
		t.Fatal(err)
	}
	msgs, err := c.Fetch(ctx, FetchOptions{Folder: "Inbox", Max: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 3 {
		t.Fatalf("got %d messages", len(msgs))
	}
	wantIDs := []string{"<pdf-1@example.test>", "<plain-2@example.test>", "<evil-3@example.test>"}
	for i, m := range msgs {
		if m.ID != wantIDs[i] || m.MessageID != wantIDs[i] {
			t.Errorf("message %d id %q messageId %q, want %q", i, m.ID, m.MessageID, wantIDs[i])
		}
	}
	if m := msgs[0]; m.From != "ap@alpha.example" || m.Subject != "Payment advice ALPHA" || !strings.HasPrefix(m.Body, "Please find") ||
		len(m.Attachments) != 1 || m.Attachments[0].Name != "alpha_1.pdf" || m.Attachments[0].Size != len(pdfBytes) || m.Attachments[0].Type != "application/pdf" {
		t.Errorf("pdf message: %+v", m)
	}
	if m := msgs[1]; len(m.Attachments) != 0 || m.Attachments == nil {
		t.Errorf("no-attachment message should have an empty list: %+v", m.Attachments)
	}
	if m := msgs[0]; m.Date != "2026-11-30T04:30:00Z" {
		t.Errorf("date %q", m.Date)
	}

	// a processed message is not returned, whether or not it was read
	skip := func(ids []string) (map[string]bool, error) {
		out := map[string]bool{}
		for _, id := range ids {
			if id == "<pdf-1@example.test>" {
				out[id] = true
			}
		}
		return out, nil
	}
	msgs, err = c.Fetch(ctx, FetchOptions{Max: 100, Skip: skip})
	if err != nil || len(msgs) != 2 || msgs[0].ID != "<plain-2@example.test>" {
		t.Fatalf("skip: %v %+v", err, msgs)
	}
	// max counts only unprocessed messages
	msgs, _ = c.Fetch(ctx, FetchOptions{Max: 1, Skip: skip})
	if len(msgs) != 1 || msgs[0].ID != "<plain-2@example.test>" {
		t.Fatalf("max: %+v", msgs)
	}
}

func TestIMAP_SubjectAndSinceNarrowing(t *testing.T) {
	host, port := startIMAP(t)
	c := imapAccount(host, port, testPassword)
	ctx := context.Background()
	msgs, err := c.Fetch(ctx, FetchOptions{SubjectContains: "advice beta"})
	if err != nil || len(msgs) != 1 || msgs[0].ID != "<plain-2@example.test>" {
		t.Fatalf("subject filter (case-insensitive): %v %+v", err, msgs)
	}
	if msgs, _ := c.Fetch(ctx, FetchOptions{SubjectContains: "nothing like this"}); len(msgs) != 0 {
		t.Fatalf("expected none, got %d", len(msgs))
	}
	if msgs, err := c.Fetch(ctx, FetchOptions{SinceDays: 1}); err != nil || len(msgs) != 3 {
		t.Fatalf("sinceDays=1: %v %d", err, len(msgs))
	}
}

func TestIMAP_AttachmentsAndRawAndUIDFallback(t *testing.T) {
	host, port := startIMAP(t)
	c := imapAccount(host, port, testPassword)
	ctx := context.Background()

	files, err := c.Attachments(ctx, "", "<pdf-1@example.test>")
	if err != nil || len(files) != 1 || files[0].Name != "alpha_1.pdf" || !bytes.Equal(files[0].Data, pdfBytes) {
		t.Fatalf("attachments: %v %+v", err, files)
	}
	files, err = c.Attachments(ctx, "", "<evil-3@example.test>")
	if err != nil || len(files) != 2 || files[0].Name != `..\..\Windows\CON.pdf` {
		t.Fatalf("hostile attachments: %v %+v", err, files)
	}
	raw, err := c.Raw(ctx, "", "<plain-2@example.test>")
	if err != nil || !bytes.Contains(raw, []byte("Paid 100 against INV-2001.")) {
		t.Fatalf("raw: %v", err)
	}
	// uid:<n> addresses a message directly (UID 1 is the first appended)
	files, err = c.Attachments(ctx, "", "uid:1")
	if err != nil || len(files) != 1 {
		t.Fatalf("uid:1: %v %+v", err, files)
	}
	_, err = c.Raw(ctx, "", "<missing@example.test>")
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.NotFound {
		t.Fatalf("missing: %v", err)
	}
}

func TestIMAP_MessageWithoutMessageIDGetsUID(t *testing.T) {
	if got := idFor(7, []byte("\r\n")); got != "uid:7" {
		t.Fatal(got)
	}
	if got := idFor(7, []byte("Message-ID: <a@b>\r\n\r\n")); got != "<a@b>" {
		t.Fatal(got)
	}
	if got := idFor(7, []byte("Message-ID:\r\n <folded@b>\r\n\r\n")); got != "<folded@b>" {
		t.Fatal(got)
	}
}

func TestIMAP_ErrorsAndNoPasswordInThem(t *testing.T) {
	host, port := startIMAP(t)
	const wrong = "WrongPassw0rd-secret"
	err := imapAccount(host, port, wrong).Test(context.Background())
	e, ok := err.(*apperr.Error)
	if !ok || e.Code != apperr.AuthFailed {
		t.Fatalf("wrong password: %v", err)
	}
	if strings.Contains(err.Error(), wrong) || strings.Contains(err.Error(), testPassword) {
		t.Fatalf("password in error: %v", err)
	}

	// nothing listens on this port
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	closedPort := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	err = imapAccount("127.0.0.1", closedPort, wrong).Test(context.Background())
	e, ok = err.(*apperr.Error)
	if !ok || e.Code != apperr.MailUnreachable || strings.Contains(err.Error(), wrong) {
		t.Fatalf("unreachable: %v", err)
	}
	// a folder that does not exist
	if _, err := imapAccount(host, port, testPassword).Fetch(context.Background(), FetchOptions{Folder: "Nope"}); err == nil {
		t.Fatal("expected an error for a missing folder")
	}
}
