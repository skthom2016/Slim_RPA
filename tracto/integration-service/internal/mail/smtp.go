package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"tracto/integration-service/internal/apperr"
)

func (c *imapClient) Send(ctx context.Context, r SendRequest) error {
	fail := func(msg string) error { return apperr.New(apperr.MailSendFailed, msg) }
	host := c.cfg.SMTPHost
	if host == "" {
		return fail("no SMTP host is set for the account")
	}
	port := c.cfg.SMTPPort
	if port == 0 {
		port = 465
	}
	mode := strings.ToLower(c.cfg.SMTPTLS)
	if mode == "" {
		if port == 465 {
			mode = "tls"
		} else {
			mode = "starttls"
		}
	}
	if err := checkTLS("imap.smtpTls", mode, host); err != nil {
		return err
	}
	verified := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	unverified := &tls.Config{ServerName: host, InsecureSkipVerify: true}
	from := c.cfg.User
	if from == "" {
		from = "sis-demo@localhost"
	}
	msg, rcpts, err := buildMessage(from, r, fmt.Sprintf("<%s@%s>", randHex(12), hostOf(from)))
	if err != nil {
		return apperr.New(apperr.InvalidRequest, err.Error())
	}

	d := &net.Dialer{Timeout: 20 * time.Second}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	var conn net.Conn
	switch mode {
	case "tls":
		conn, err = tls.DialWithDialer(d, "tcp", addr, verified)
	case "insecure":
		conn, err = tls.DialWithDialer(d, "tcp", addr, unverified)
	default: // starttls and none connect in plain text first
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fail("cannot reach the SMTP server " + host)
	}
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
	cl, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return fail("the SMTP server did not greet")
	}
	defer cl.Close()
	if mode == "starttls" {
		if err := cl.StartTLS(verified); err != nil {
			return fail("the SMTP server did not accept STARTTLS")
		}
	}
	if c.cfg.User != "" { // an empty user means a server that needs no sign-in (local capture)
		if err := cl.Auth(plainAuth{user: c.cfg.User, pass: c.cfg.Password}); err != nil {
			return fail("the SMTP server refused the user or password")
		}
	}
	if err := cl.Mail(from); err != nil {
		return fail("the SMTP server refused the sender")
	}
	for _, rc := range rcpts {
		if err := cl.Rcpt(rc); err != nil {
			return fail("the SMTP server refused the recipient " + rc)
		}
	}
	w, err := cl.Data()
	if err != nil {
		return fail("the SMTP server refused the message")
	}
	if _, err := w.Write(msg); err != nil {
		return fail("sending the message failed")
	}
	if err := w.Close(); err != nil {
		return fail("the SMTP server did not accept the message")
	}
	_ = cl.Quit()
	return nil
}

// plainAuth is AUTH PLAIN over a connection that is already encrypted.
type plainAuth struct{ user, pass string }

func (a plainAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.user + "\x00" + a.pass), nil
}
func (a plainAuth) Next([]byte, bool) ([]byte, error) { return nil, nil }

func hostOf(user string) string {
	if _, h, ok := strings.Cut(user, "@"); ok && h != "" {
		return h
	}
	return "localhost"
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func clean(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

func wrap76(b []byte) string {
	enc := base64.StdEncoding.EncodeToString(b)
	var sb strings.Builder
	for len(enc) > 76 {
		sb.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	sb.WriteString(enc + "\r\n")
	return sb.String()
}

// buildMessage makes the RFC 822 text of a mail and the envelope recipients.
func buildMessage(from string, r SendRequest, messageID string) ([]byte, []string, error) {
	if len(r.To) == 0 {
		return nil, nil, fmt.Errorf("at least one recipient is required")
	}
	var rcpts []string
	for _, a := range append(append([]string{}, r.To...), r.Cc...) {
		a = strings.TrimSpace(a)
		if a == "" || strings.ContainsAny(a, "\r\n<>,") {
			return nil, nil, fmt.Errorf("bad recipient address")
		}
		rcpts = append(rcpts, a)
	}
	var b bytes.Buffer
	h := func(k, v string) { b.WriteString(k + ": " + clean(v) + "\r\n") }
	h("From", from)
	h("To", strings.Join(r.To, ", "))
	if len(r.Cc) > 0 {
		h("Cc", strings.Join(r.Cc, ", "))
	}
	h("Subject", mime.QEncoding.Encode("utf-8", clean(r.Subject)))
	h("Date", time.Now().Format(time.RFC1123Z))
	h("Message-ID", messageID)
	if strings.HasPrefix(r.ReplyToID, "<") && !strings.ContainsAny(r.ReplyToID, "\r\n") {
		h("In-Reply-To", r.ReplyToID)
		h("References", r.ReplyToID)
	}
	h("MIME-Version", "1.0")
	bodyPart := func() {
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		b.WriteString(wrap76([]byte(r.Body)))
	}
	if len(r.Attachments) == 0 {
		bodyPart()
		return b.Bytes(), rcpts, nil
	}
	boundary := "=_" + randHex(12)
	h("Content-Type", `multipart/mixed; boundary="`+boundary+`"`)
	b.WriteString("\r\n--" + boundary + "\r\n")
	bodyPart()
	for _, f := range r.Attachments {
		ct := f.Type
		if ct == "" {
			ct = mime.TypeByExtension(strings.ToLower(extOf(f.Name)))
		}
		if ct == "" {
			ct = "application/octet-stream"
		}
		name := mime.QEncoding.Encode("utf-8", clean(f.Name))
		b.WriteString("\r\n--" + boundary + "\r\n")
		b.WriteString("Content-Type: " + ct + "; name=\"" + name + "\"\r\n")
		b.WriteString("Content-Disposition: attachment; filename=\"" + name + "\"\r\n")
		b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		b.WriteString(wrap76(f.Data))
	}
	b.WriteString("\r\n--" + boundary + "--\r\n")
	return b.Bytes(), rcpts, nil
}

func extOf(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i:]
	}
	return ""
}
