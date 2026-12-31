package mail

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"tracto/integration-service/internal/apperr"
)

type fakeSMTP struct {
	addr     net.Addr
	mu       sync.Mutex
	user     string
	pass     string
	from     string
	rcpts    []string
	data     []byte
	refuseTo string
}

func startSMTP(t *testing.T, user, pass string) *fakeSMTP {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "127.0.0.1"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeSMTP{addr: ln.Addr(), user: user, pass: pass}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

func (s *fakeSMTP) serve(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(c)
	say := func(l string) { c.Write([]byte(l + "\r\n")) }
	say("220 fake ESMTP")
	authed := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		up := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(up, "EHLO"), strings.HasPrefix(up, "HELO"):
			say("250-fake")
			say("250 AUTH PLAIN")
		case strings.HasPrefix(up, "AUTH PLAIN"):
			parts := strings.Fields(line)
			raw, _ := base64.StdEncoding.DecodeString(parts[len(parts)-1])
			f := strings.Split(string(raw), "\x00")
			if len(f) == 3 && f[1] == s.user && f[2] == s.pass {
				authed = true
				say("235 ok")
			} else {
				say("535 5.7.8 authentication failed")
			}
		case strings.HasPrefix(up, "MAIL FROM:"):
			if !authed && s.user != "" {
				say("530 auth required")
				continue
			}
			s.mu.Lock()
			s.from = strings.Trim(line[len("MAIL FROM:"):], "<> ")
			s.mu.Unlock()
			say("250 ok")
		case strings.HasPrefix(up, "RCPT TO:"):
			to := strings.Trim(line[len("RCPT TO:"):], "<> ")
			if s.refuseTo != "" && to == s.refuseTo {
				say("550 no such user")
				continue
			}
			s.mu.Lock()
			s.rcpts = append(s.rcpts, to)
			s.mu.Unlock()
			say("250 ok")
		case up == "DATA":
			say("354 go")
			var buf bytes.Buffer
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				buf.WriteString(strings.TrimPrefix(l, "."))
			}
			s.mu.Lock()
			s.data = buf.Bytes()
			s.mu.Unlock()
			say("250 queued")
		case up == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func smtpAccount(s *fakeSMTP, pass string) *imapClient {
	a := s.addr.(*net.TCPAddr)
	return &imapClient{cfg: IMAPConfig{SMTPHost: "127.0.0.1", SMTPPort: a.Port, SMTPTLS: "insecure", User: "demo@example.test", Password: pass}}
}

func TestSMTP_SendWithAttachment(t *testing.T) {
	s := startSMTP(t, "demo@example.test", "smtp-pass-123")
	err := smtpAccount(s, "smtp-pass-123").Send(context.Background(), SendRequest{
		To: []string{"a@x.example"}, Cc: []string{"b@x.example"},
		Subject: "Report ₹ 30 Nov", Body: "Line one\nLine two",
		Attachments: []File{{Name: "Final Report.xlsx", Data: pdfBytes}},
		ReplyToID:   "<orig@example.test>",
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.from != "demo@example.test" || strings.Join(s.rcpts, ",") != "a@x.example,b@x.example" {
		t.Fatalf("envelope: %q %v", s.from, s.rcpts)
	}
	p, err := ParseRFC822(s.data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Subject != "Report ₹ 30 Nov" || p.Body != "Line one\nLine two" {
		t.Fatalf("subject %q body %q", p.Subject, p.Body)
	}
	if len(p.Files) != 1 || p.Files[0].Name != "Final Report.xlsx" || !bytes.Equal(p.Files[0].Data, pdfBytes) {
		t.Fatalf("attachment: %+v", p.Files)
	}
	if !bytes.Contains(s.data, []byte("In-Reply-To: <orig@example.test>")) {
		t.Fatal("reply header missing")
	}
}

func TestSMTP_Failures(t *testing.T) {
	s := startSMTP(t, "demo@example.test", "smtp-pass-123")
	req := SendRequest{To: []string{"a@x.example"}, Subject: "s", Body: "b"}

	err := smtpAccount(s, "WRONG-smtp-pass").Send(context.Background(), req)
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.MailSendFailed || strings.Contains(err.Error(), "WRONG-smtp-pass") {
		t.Fatalf("auth failure: %v", err)
	}
	s.refuseTo = "bad@x.example"
	req.To = []string{"bad@x.example"}
	err = smtpAccount(s, "smtp-pass-123").Send(context.Background(), req)
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.MailSendFailed {
		t.Fatalf("refused recipient: %v", err)
	}
	req.To = nil
	if err := smtpAccount(s, "smtp-pass-123").Send(context.Background(), req); err == nil {
		t.Fatal("no recipient must fail")
	}
	// nothing listening
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	c := &imapClient{cfg: IMAPConfig{SMTPHost: "127.0.0.1", SMTPPort: port, SMTPTLS: "insecure", User: "u@x.example", Password: "pw-unreachable"}}
	req.To = []string{"a@x.example"}
	err = c.Send(context.Background(), req)
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.MailSendFailed || strings.Contains(err.Error(), "pw-unreachable") {
		t.Fatalf("unreachable: %v", err)
	}
}

func TestBuildMessage_RejectsHeaderInjection(t *testing.T) {
	_, _, err := buildMessage("a@b.example", SendRequest{To: []string{"x@y.example\r\nBcc: z@y.example"}}, "<id@x>")
	if err == nil {
		t.Fatal("injection in recipient accepted")
	}
	raw, _, err := buildMessage("a@b.example", SendRequest{To: []string{"x@y.example"}, Subject: "hi\r\nBcc: evil@y.example", Body: "b"}, "<id@x>")
	if err != nil || bytes.Contains(raw, []byte("\r\nBcc:")) {
		t.Fatalf("subject injection: %v", err)
	}
}

func TestSMTP_NoAuthWhenUserIsEmptyAndPlainModes(t *testing.T) {
	s := startSMTP(t, "", "")
	a := s.addr.(*net.TCPAddr)
	c := &imapClient{cfg: IMAPConfig{SMTPHost: "127.0.0.1", SMTPPort: a.Port, SMTPTLS: "insecure"}}
	if err := c.Send(context.Background(), SendRequest{To: []string{"a@x.example"}, Subject: "s", Body: "b"}); err != nil {
		t.Fatal(err)
	}
	if s.user != "" || !strings.Contains(string(s.data), "From: sis-demo@localhost") {
		t.Fatalf("data: %s", s.data)
	}
	// verified TLS against the self-signed fake must fail (the default mode verifies)
	c.cfg.SMTPTLS = "tls"
	c.cfg.SMTPPort = a.Port
	if err := c.Send(context.Background(), SendRequest{To: []string{"a@x.example"}, Subject: "s", Body: "b"}); err == nil {
		t.Fatal("verified mode accepted an unverifiable certificate")
	}
}

func TestLoopbackOnlyRuleForUnverifiedModes(t *testing.T) {
	f := NewFactory("", "")
	for _, host := range []string{"imap.gmail.com", "192.168.1.5", "127.0.0.2", "localhost.evil.example", "10.0.0.1"} {
		for _, mode := range []string{"none", "insecure", "NONE"} {
			for _, field := range []string{"imap", "smtp"} {
				cfg := IMAPConfig{Host: "127.0.0.1", User: "u", Password: "p"}
				if field == "imap" {
					cfg.Host, cfg.TLS = host, mode
				} else {
					cfg.SMTPHost, cfg.SMTPTLS = host, mode
				}
				_, err := f.New(Account{Name: "x", Kind: "imap", IMAP: &cfg})
				if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.InvalidRequest {
					t.Errorf("%s %s %s: want INVALID_REQUEST, got %v", field, host, mode, err)
				}
			}
		}
	}
	for _, host := range []string{"127.0.0.1", "localhost", "::1", "LOCALHOST"} {
		cfg := IMAPConfig{Host: host, TLS: "none", SMTPHost: host, SMTPTLS: "insecure", User: "u", Password: "p"}
		if _, err := f.New(Account{Name: "x", Kind: "imap", IMAP: &cfg}); err != nil {
			t.Errorf("%s refused: %v", host, err)
		}
	}
	// verified modes are fine for any host; unknown values are refused
	cfg := IMAPConfig{Host: "imap.gmail.com", TLS: "starttls", SMTPHost: "smtp.gmail.com", SMTPTLS: "tls", User: "u", Password: "p"}
	if _, err := f.New(Account{Name: "x", Kind: "imap", IMAP: &cfg}); err != nil {
		t.Errorf("verified modes refused: %v", err)
	}
	cfg.TLS = "ssl3"
	if _, err := f.New(Account{Name: "x", Kind: "imap", IMAP: &cfg}); err == nil {
		t.Error("unknown tls value accepted")
	}
	// the send path refuses too, even if a client object is built directly
	c := &imapClient{cfg: IMAPConfig{SMTPHost: "smtp.gmail.com", SMTPPort: 25, SMTPTLS: "none", User: "u", Password: "p"}}
	err := c.Send(context.Background(), SendRequest{To: []string{"a@x.example"}})
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.InvalidRequest {
		t.Errorf("send with none to a real host: %v", err)
	}
}
