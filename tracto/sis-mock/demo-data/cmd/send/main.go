// Command send sends the scenario mails to the two demo mailboxes. Each mailbox's mails are sent
// from the other mailbox: Gmail-bound mails through Microsoft Graph, Outlook-bound mails through Gmail SMTP.
// Credentials come from environment variables (or a git-ignored .env) and are never printed.
package main

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/smtp"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tracto/sis-mock/internal/demogen"
	"tracto/sis-mock/internal/envfile"
	"tracto/sis-mock/internal/paths"
	"tracto/sis-mock/internal/scenario"
)

type creds struct {
	gmailUser, gmailPass                     string
	tenant, clientID, secret, outlookMailbox string
}

func main() {
	envfile.Load()
	root := paths.Root()
	sp := flag.String("scenario", filepath.Join(root, "demo-data", "scenario.json"), "scenario file")
	out := flag.String("out", filepath.Join(root, "demo-data", "out"), "generated output folder")
	only := flag.String("only", "", "comma separated mail numbers to send (default all)")
	dry := flag.Bool("dry-run", false, "print what would be sent")
	flag.Parse()

	sc, err := scenario.Load(*sp)
	if err != nil {
		fail(err)
	}
	want := map[int]bool{}
	if *only != "" {
		for _, p := range strings.Split(*only, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || sc.MailByID(n) == nil {
				fail(fmt.Errorf("mail %q is not in the scenario", p))
			}
			want[n] = true
		}
	}
	c := creds{
		gmailUser: os.Getenv("GMAIL_USER"), gmailPass: os.Getenv("GMAIL_APP_PASSWORD"),
		tenant: os.Getenv("OUTLOOK_TENANT_ID"), clientID: os.Getenv("OUTLOOK_CLIENT_ID"),
		secret: os.Getenv("OUTLOOK_CLIENT_SECRET"), outlookMailbox: os.Getenv("OUTLOOK_MAILBOX"),
	}
	if !*dry {
		var miss []string
		for k, v := range map[string]string{"GMAIL_USER": c.gmailUser, "GMAIL_APP_PASSWORD": c.gmailPass, "OUTLOOK_TENANT_ID": c.tenant,
			"OUTLOOK_CLIENT_ID": c.clientID, "OUTLOOK_CLIENT_SECRET": c.secret, "OUTLOOK_MAILBOX": c.outlookMailbox} {
			if v == "" {
				miss = append(miss, k)
			}
		}
		if len(miss) > 0 {
			fail(fmt.Errorf("missing environment variables: %s", strings.Join(miss, ", ")))
		}
	}
	var token string
	sent := 0
	for _, m := range sc.Mails {
		if len(want) > 0 && !want[m.ID] {
			continue
		}
		via, from := "Gmail SMTP", "gmail"
		if m.Mailbox == "gmail" {
			via, from = "Microsoft Graph", "outlook"
		}
		var path string
		if m.Attachment != "" {
			path = filepath.Join(*out, "mails", m.Mailbox, demogen.MailFileName(m))
			if _, err := os.Stat(path); err != nil {
				fail(fmt.Errorf("mail %d: %s not found; run the gen command first", m.ID, path))
			}
		}
		att := "none"
		if path != "" {
			att = filepath.Base(path)
		}
		if *dry {
			fmt.Printf("would send mail %d to the %s mailbox from the %s mailbox via %s: %q, attachment %s\n", m.ID, m.Mailbox, from, via, m.Subject, att)
			continue
		}
		var data []byte
		if path != "" {
			if data, err = os.ReadFile(path); err != nil {
				fail(err)
			}
		}
		if m.Mailbox == "gmail" {
			if token == "" {
				if token, err = graphToken(c); err != nil {
					fail(err)
				}
			}
			err = sendGraph(token, c.outlookMailbox, c.gmailUser, m, m.Attachment, data)
		} else {
			err = sendSMTP(c.gmailUser, c.gmailPass, c.outlookMailbox, m, m.Attachment, data)
		}
		if err != nil {
			fmt.Printf("FAILED mail %d: %v\n", m.ID, err)
			os.Exit(1)
		}
		fmt.Printf("sent mail %d to the %s mailbox from the %s mailbox via %s: %q, attachment %s\n", m.ID, m.Mailbox, from, via, m.Subject, att)
		sent++
		time.Sleep(time.Second)
	}
	if *dry {
		fmt.Println("dry run: nothing was sent")
	} else {
		fmt.Printf("sent %d mails\n", sent)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func graphToken(c creds) (string, error) {
	form := url.Values{"client_id": {c.clientID}, "client_secret": {c.secret}, "scope": {"https://graph.microsoft.com/.default"}, "grant_type": {"client_credentials"}}
	resp, err := http.PostForm("https://login.microsoftonline.com/"+url.PathEscape(c.tenant)+"/oauth2/v2.0/token", form)
	if err != nil {
		return "", fmt.Errorf("the Microsoft sign-in service is not reachable")
	}
	defer resp.Body.Close()
	var body struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if resp.StatusCode != 200 || body.AccessToken == "" {
		return "", fmt.Errorf("Outlook sign-in failed (HTTP %d %s); check the tenant, client id and secret", resp.StatusCode, body.Error)
	}
	return body.AccessToken, nil
}

func sendGraph(token, fromMailbox, to string, m scenario.Mail, attName string, att []byte) error {
	msg := map[string]any{
		"subject":      m.Subject,
		"body":         map[string]string{"contentType": "Text", "content": m.Body},
		"toRecipients": []any{map[string]any{"emailAddress": map[string]string{"address": to}}},
	}
	if att != nil {
		msg["attachments"] = []any{map[string]string{"@odata.type": "#microsoft.graph.fileAttachment", "name": attName,
			"contentType": "application/pdf", "contentBytes": base64.StdEncoding.EncodeToString(att)}}
	}
	b, _ := json.Marshal(map[string]any{"message": msg, "saveToSentItems": false})
	req, _ := http.NewRequest("POST", "https://graph.microsoft.com/v1.0/users/"+url.PathEscape(fromMailbox)+"/sendMail", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("Microsoft Graph is not reachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 202 {
		var e struct {
			Error struct{ Code string } `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("Graph refused the mail (HTTP %d %s)", resp.StatusCode, e.Error.Code)
	}
	return nil
}

func b64Lines(b []byte) string {
	s := base64.StdEncoding.EncodeToString(b)
	var sb strings.Builder
	for len(s) > 76 {
		sb.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	sb.WriteString(s + "\r\n")
	return sb.String()
}

func sendSMTP(user, pass, to string, m scenario.Mail, attName string, att []byte) error {
	const boundary = "demo-boundary-7f3a9c"
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s <%s>\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\n",
		mime.QEncoding.Encode("utf-8", m.Customer+" Accounts"), user, to, mime.QEncoding.Encode("utf-8", m.Subject), time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=%s\r\n\r\n", boundary)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n%s", boundary, b64Lines([]byte(m.Body)))
	if att != nil {
		fmt.Fprintf(&b, "--%s\r\nContent-Type: application/pdf; name=%q\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=%q\r\n\r\n%s",
			boundary, attName, attName, b64Lines(att))
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)

	conn, err := tls.Dial("tcp", "smtp.gmail.com:465", &tls.Config{ServerName: "smtp.gmail.com"})
	if err != nil {
		return fmt.Errorf("Gmail SMTP is not reachable")
	}
	c, err := smtp.NewClient(conn, "smtp.gmail.com")
	if err != nil {
		return fmt.Errorf("Gmail SMTP refused the connection")
	}
	defer c.Close()
	if err := c.Auth(smtp.PlainAuth("", user, pass, "smtp.gmail.com")); err != nil {
		return fmt.Errorf("Gmail sign-in failed; check GMAIL_USER and GMAIL_APP_PASSWORD")
	}
	if err := c.Mail(user); err != nil {
		return fmt.Errorf("Gmail refused the sender")
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("Gmail refused the recipient")
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("Gmail refused the message")
	}
	if _, err := io.Copy(w, &b); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("Gmail did not accept the message")
	}
	return c.Quit()
}
