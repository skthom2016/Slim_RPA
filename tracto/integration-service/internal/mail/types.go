// Package mail reads, saves and sends mail through IMAP/SMTP (Gmail) and Microsoft Graph.
package mail

import (
	"context"
	"strings"
	"time"

	"tracto/integration-service/internal/apperr"
)

// Account describes a mailbox. Kind is "imap" or "graph-app".
type Account struct {
	Name  string       `json:"name"`
	Kind  string       `json:"kind"`
	IMAP  *IMAPConfig  `json:"imap,omitempty"`
	Graph *GraphConfig `json:"graph,omitempty"`
}

// IMAPConfig holds the IMAP and SMTP settings of an account.
type IMAPConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	SMTPHost string `json:"smtpHost"`
	SMTPPort int    `json:"smtpPort"`
	// TLS is the IMAP transport: "tls" (default, implicit TLS), "starttls", or the test-only
	// "none" (plain TCP) and "insecure" (implicit TLS without certificate verification). The two
	// test-only modes are accepted for loopback hosts only.
	TLS string `json:"tls,omitempty"`
	// SMTPTLS is the SMTP transport with the same values; the default is "tls" on port 465 and
	// "starttls" otherwise.
	SMTPTLS  string `json:"smtpTls,omitempty"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// GraphConfig holds the application credentials of a Microsoft Graph account.
type GraphConfig struct {
	TenantID     string `json:"tenantId"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	Mailbox      string `json:"mailbox"`
}

// Secrets lists the values of the account that must never be shown.
func (a Account) Secrets() []string {
	var s []string
	if a.IMAP != nil {
		s = append(s, a.IMAP.Password)
	}
	if a.Graph != nil {
		s = append(s, a.Graph.ClientSecret)
	}
	return s
}

// Attachment is the description of an attachment in a list.
type Attachment struct {
	Name string `json:"name"`
	Size int    `json:"size"`
	Type string `json:"type"`
}

// Message is one message in a fetch reply.
type Message struct {
	ID          string       `json:"id"`
	MessageID   string       `json:"messageId"`
	From        string       `json:"from"`
	Subject     string       `json:"subject"`
	Date        string       `json:"date"`
	Body        string       `json:"body"`
	Attachments []Attachment `json:"attachments"`
}

// FetchOptions narrow a fetch.
type FetchOptions struct {
	Folder          string
	Max             int
	SubjectContains string
	SinceDays       int
	// Skip reports which of the ids are not to be returned (already processed).
	Skip func(ids []string) (map[string]bool, error)
}

// File is an attachment with its content.
type File struct {
	Name string
	Type string
	Data []byte
}

// SendRequest is a mail to send.
type SendRequest struct {
	To          []string
	Cc          []string
	Subject     string
	Body        string
	Attachments []File
	ReplyToID   string
}

// Client is a mailbox.
type Client interface {
	Test(ctx context.Context) error
	Fetch(ctx context.Context, o FetchOptions) ([]Message, error)
	// Attachments returns the attachments of a message with their content.
	Attachments(ctx context.Context, folder, id string) ([]File, error)
	// Raw returns the message as an .eml.
	Raw(ctx context.Context, folder, id string) ([]byte, error)
	Send(ctx context.Context, r SendRequest) error
}

// Factory builds Clients and shares the Graph token cache.
type Factory struct {
	GraphBaseURL string
	GraphLogin   string
	Tokens       *TokenCache
	HTTP         HTTPDoer
}

// NewFactory returns a Factory.
func NewFactory(graphBase, graphLogin string) *Factory {
	return &Factory{GraphBaseURL: graphBase, GraphLogin: graphLogin, Tokens: NewTokenCache(), HTTP: defaultHTTP()}
}

// New returns the client for an account.
func (f *Factory) New(a Account) (Client, error) {
	switch a.Kind {
	case "imap":
		if a.IMAP == nil {
			return nil, apperr.New(apperr.InvalidRequest, "imap account needs an imap object")
		}
		if err := a.IMAP.validate(); err != nil {
			return nil, err
		}
		return &imapClient{cfg: *a.IMAP}, nil
	case "graph-app":
		g := a.Graph
		if g == nil || g.TenantID == "" || g.ClientID == "" || g.ClientSecret == "" || g.Mailbox == "" {
			return nil, apperr.New(apperr.InvalidRequest, "graph account needs tenantId, clientId, clientSecret and mailbox")
		}
		return &graphClient{cfg: *g, base: f.GraphBaseURL, login: f.GraphLogin, tokens: f.Tokens, http: f.HTTP}, nil
	}
	return nil, apperr.New(apperr.InvalidRequest, "account kind must be imap or graph-app")
}

func sinceTime(days int) time.Time {
	return time.Now().AddDate(0, 0, -days)
}

func isLoopback(host string) bool {
	switch strings.ToLower(strings.Trim(host, "[]")) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

var tlsModes = map[string]bool{"": true, "tls": true, "starttls": true, "none": true, "insecure": true}

// checkTLS validates a transport mode: it must be known, and the unverified modes ("none" and
// "insecure") are only allowed for a loopback host.
func checkTLS(field, mode, host string) error {
	m := strings.ToLower(mode)
	if !tlsModes[m] {
		return apperr.New(apperr.InvalidRequest, field+` must be "tls", "starttls", "none" or "insecure"`)
	}
	if (m == "none" || m == "insecure") && !isLoopback(host) {
		return apperr.New(apperr.InvalidRequest, field+" "+m+" is only allowed for 127.0.0.1, localhost or ::1")
	}
	return nil
}

func (c *IMAPConfig) validate() error {
	if c.Host != "" {
		if err := checkTLS("imap.tls", c.TLS, c.Host); err != nil {
			return err
		}
	} else if m := strings.ToLower(c.TLS); m == "none" || m == "insecure" {
		return apperr.New(apperr.InvalidRequest, "imap.tls "+m+" is only allowed for 127.0.0.1, localhost or ::1")
	}
	if c.SMTPHost != "" {
		return checkTLS("imap.smtpTls", c.SMTPTLS, c.SMTPHost)
	}
	if m := strings.ToLower(c.SMTPTLS); m == "none" || m == "insecure" {
		return apperr.New(apperr.InvalidRequest, "imap.smtpTls "+m+" is only allowed for 127.0.0.1, localhost or ::1")
	}
	return nil
}
