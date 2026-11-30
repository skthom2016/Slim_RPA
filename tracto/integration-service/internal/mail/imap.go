package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"tracto/integration-service/internal/apperr"
)

// dialIMAP opens the connection in the mode of the account.
func dialIMAP(host, addr, mode string) (*imapclient.Client, error) {
	d := &net.Dialer{Timeout: 20 * time.Second}
	switch strings.ToLower(mode) {
	case "none":
		return imapclient.DialInsecure(addr, &imapclient.Options{Dialer: d})
	case "starttls":
		return imapclient.DialStartTLS(addr, &imapclient.Options{Dialer: d, TLSConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}})
	case "insecure":
		return imapclient.DialTLS(addr, &imapclient.Options{Dialer: d, TLSConfig: &tls.Config{ServerName: host, InsecureSkipVerify: true}})
	}
	return imapclient.DialTLS(addr, &imapclient.Options{Dialer: d, TLSConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}})
}

type imapClient struct{ cfg IMAPConfig }

func (c *imapClient) addr() string {
	port := c.cfg.Port
	if port == 0 {
		port = 993
		if m := strings.ToLower(c.cfg.TLS); m == "none" || m == "starttls" {
			port = 143
		}
	}
	return net.JoinHostPort(c.cfg.Host, strconv.Itoa(port))
}

// connect dials, signs in and returns the client with a function that closes it. The connection
// is closed when ctx ends.
func (c *imapClient) connect(ctx context.Context) (*imapclient.Client, func(), error) {
	if c.cfg.Host == "" || c.cfg.User == "" || c.cfg.Password == "" {
		return nil, nil, apperr.New(apperr.InvalidRequest, "imap account needs host, user and password")
	}
	cl, err := dialIMAP(c.cfg.Host, c.addr(), c.cfg.TLS)
	if err != nil {
		return nil, nil, apperr.New(apperr.MailUnreachable, "cannot reach the mail server "+c.cfg.Host)
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = cl.Close()
		case <-done:
		}
	}()
	closeFn := func() {
		close(done)
		_ = cl.Logout().Wait()
		_ = cl.Close()
	}
	if err := cl.Login(c.cfg.User, c.cfg.Password).Wait(); err != nil {
		closeFn()
		var ie *imap.Error
		if errors.As(err, &ie) {
			return nil, nil, apperr.New(apperr.AuthFailed, "the mail server refused the user or password")
		}
		return nil, nil, apperr.New(apperr.MailUnreachable, "cannot reach the mail server "+c.cfg.Host)
	}
	return cl, closeFn, nil
}

func folderName(f string) string {
	if f == "" || strings.EqualFold(f, "inbox") {
		return "INBOX"
	}
	return f
}

// open connects and selects the folder read-only, so nothing is marked read.
func (c *imapClient) open(ctx context.Context, folder string) (*imapclient.Client, func(), error) {
	cl, closeFn, err := c.connect(ctx)
	if err != nil {
		return nil, nil, err
	}
	if _, err := cl.Select(folderName(folder), &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		closeFn()
		return nil, nil, apperr.New(apperr.NotFound, "folder "+folder+" not found")
	}
	return cl, closeFn, nil
}

func (c *imapClient) Test(ctx context.Context) error {
	_, closeFn, err := c.connect(ctx)
	if err != nil {
		return err
	}
	closeFn()
	return nil
}

var peekAll = &imap.FetchItemBodySection{Peek: true}
var peekMsgID = &imap.FetchItemBodySection{
	Specifier: imap.PartSpecifierHeader, HeaderFields: []string{"Message-ID"}, Peek: true,
}

func idFor(uid imap.UID, header []byte) string {
	if i := strings.Index(strings.ToLower(string(header)), "message-id:"); i >= 0 {
		v := string(header[i+len("message-id:"):])
		// the value ends at the first line that does not continue it
		var val strings.Builder
		for n, line := range strings.Split(v, "\n") {
			line = strings.TrimRight(line, "\r")
			if n > 0 && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				break
			}
			val.WriteString(strings.TrimSpace(line))
		}
		if s := val.String(); s != "" {
			return s
		}
	}
	return "uid:" + strconv.FormatUint(uint64(uid), 10)
}

func (c *imapClient) Fetch(ctx context.Context, o FetchOptions) ([]Message, error) {
	cl, closeFn, err := c.open(ctx, o.Folder)
	if err != nil {
		return nil, err
	}
	defer closeFn()

	crit := &imap.SearchCriteria{}
	if o.SinceDays > 0 {
		crit.Since = sinceTime(o.SinceDays)
	}
	if o.SubjectContains != "" {
		crit.Header = append(crit.Header, imap.SearchCriteriaHeaderField{Key: "Subject", Value: o.SubjectContains})
	}
	sd, err := cl.UIDSearch(crit, nil).Wait()
	if err != nil {
		return nil, apperr.New(apperr.MailUnreachable, "the mail search failed")
	}
	uids := sd.AllUIDs()
	if len(uids) == 0 {
		return []Message{}, nil
	}
	var uidSet imap.UIDSet
	uidSet.AddNum(uids...)

	heads, err := cl.Fetch(uidSet, &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{peekMsgID}}).Collect()
	if err != nil {
		return nil, apperr.New(apperr.MailUnreachable, "reading the mail headers failed")
	}
	idOf := map[imap.UID]string{}
	for _, h := range heads {
		idOf[h.UID] = idFor(h.UID, h.FindBodySection(peekMsgID))
	}
	ordered := make([]imap.UID, 0, len(uids))
	ids := make([]string, 0, len(uids))
	for _, u := range uids {
		if id, ok := idOf[u]; ok {
			ordered = append(ordered, u)
			ids = append(ids, id)
		}
	}
	skip := map[string]bool{}
	if o.Skip != nil {
		if skip, err = o.Skip(ids); err != nil {
			return nil, err
		}
	}
	max := o.Max
	if max <= 0 {
		max = 100
	}
	var want imap.UIDSet
	var wantUIDs []imap.UID
	for _, u := range ordered {
		if skip[idOf[u]] {
			continue
		}
		if len(wantUIDs) >= max {
			break
		}
		wantUIDs = append(wantUIDs, u)
		want.AddNum(u)
	}
	if len(wantUIDs) == 0 {
		return []Message{}, nil
	}
	full, err := cl.Fetch(want, &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{peekAll}}).Collect()
	if err != nil {
		return nil, apperr.New(apperr.MailUnreachable, "reading the mail failed")
	}
	raw := map[imap.UID][]byte{}
	for _, m := range full {
		raw[m.UID] = m.FindBodySection(peekAll)
	}
	out := []Message{}
	for _, u := range wantUIDs {
		p, err := ParseRFC822(raw[u])
		if err != nil {
			return nil, apperr.New(apperr.MailUnreachable, fmt.Sprintf("message uid %d cannot be read", u))
		}
		if o.SubjectContains != "" && !strings.Contains(strings.ToLower(p.Subject), strings.ToLower(o.SubjectContains)) {
			continue
		}
		out = append(out, toMessage(idOf[u], p))
	}
	return out, nil
}

func toMessage(id string, p *Parsed) Message {
	m := Message{ID: id, MessageID: p.MessageID, From: p.From, Subject: p.Subject, Body: p.Body, Attachments: []Attachment{}}
	if !p.Date.IsZero() {
		m.Date = p.Date.UTC().Format(time.RFC3339)
	}
	for _, f := range p.Files {
		m.Attachments = append(m.Attachments, Attachment{Name: f.Name, Size: len(f.Data), Type: f.Type})
	}
	return m
}

// rawByID returns the message text for an id (a Message-ID header value or "uid:<n>").
func (c *imapClient) rawByID(ctx context.Context, folder, id string) ([]byte, error) {
	cl, closeFn, err := c.open(ctx, folder)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	var uid imap.UID
	if n, ok := strings.CutPrefix(id, "uid:"); ok {
		v, err := strconv.ParseUint(n, 10, 32)
		if err != nil {
			return nil, apperr.New(apperr.InvalidRequest, "bad message id")
		}
		uid = imap.UID(v)
	} else {
		sd, err := cl.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: id}}}, nil).Wait()
		if err != nil {
			return nil, apperr.New(apperr.MailUnreachable, "the mail search failed")
		}
		uids := sd.AllUIDs()
		if len(uids) == 0 {
			return nil, apperr.New(apperr.NotFound, "message not found")
		}
		uid = uids[0]
	}
	msgs, err := cl.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{peekAll}}).Collect()
	if err != nil {
		return nil, apperr.New(apperr.MailUnreachable, "reading the mail failed")
	}
	if len(msgs) == 0 || len(msgs[0].FindBodySection(peekAll)) == 0 {
		return nil, apperr.New(apperr.NotFound, "message not found")
	}
	return msgs[0].FindBodySection(peekAll), nil
}

func (c *imapClient) Raw(ctx context.Context, folder, id string) ([]byte, error) {
	return c.rawByID(ctx, folder, id)
}

func (c *imapClient) Attachments(ctx context.Context, folder, id string) ([]File, error) {
	raw, err := c.rawByID(ctx, folder, id)
	if err != nil {
		return nil, err
	}
	p, err := ParseRFC822(raw)
	if err != nil {
		return nil, apperr.New(apperr.MailUnreachable, "the message cannot be read")
	}
	return p.Files, nil
}
