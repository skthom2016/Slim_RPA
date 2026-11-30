// Package creds holds the credentials a main job passes with a start call. They live in memory for
// one batch and are never written anywhere.
package creds

import "fmt"

// Server points a mailbox at another IMAP/SMTP server. Only the rehearsal sets it, to local test servers.
type Server struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	SMTPHost string `json:"smtpHost"`
	SMTPPort int    `json:"smtpPort"`
	TLS      string `json:"tls"`
	SMTPTLS  string `json:"smtpTls"`
}

func (s Server) imap() map[string]any {
	m := map[string]any{"host": s.Host, "port": s.Port, "smtpHost": s.SMTPHost, "smtpPort": s.SMTPPort, "user": s.User, "password": s.Password}
	if s.TLS != "" {
		m["tls"] = s.TLS
	}
	if s.SMTPTLS != "" {
		m["smtpTls"] = s.SMTPTLS
	}
	return m
}

type Gmail struct {
	User        string  `json:"user"`
	AppPassword string  `json:"appPassword"`
	Server      *Server `json:"server,omitempty"`
}

type Outlook struct {
	TenantID     string `json:"tenantId"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	Mailbox      string `json:"mailbox"`
	// Server, when set, replaces the Graph sign-in by a local IMAP/SMTP test server (rehearsal only).
	Server *Server `json:"server,omitempty"`
}

type Fusion struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

type Extraction struct {
	APIKey string `json:"apiKey"`
}

// Credentials is the "credentials" object of a start call.
type Credentials struct {
	Gmail      *Gmail      `json:"gmail,omitempty"`
	Outlook    *Outlook    `json:"outlook,omitempty"`
	Fusion     *Fusion     `json:"fusion,omitempty"`
	Extraction *Extraction `json:"extraction,omitempty"`
}

// String never shows a value, so an accidental log line cannot leak one.
func (Credentials) String() string { return "credentials{redacted}" }

// GoString is the %#v form.
func (Credentials) GoString() string { return "credentials{redacted}" }

// Account is the integration service's mail account object.
type Account map[string]any

// Mailbox builds the account for the named mailbox ("gmail" or "outlook").
func (c Credentials) Mailbox(name string) (Account, error) {
	switch name {
	case "gmail":
		if c.Gmail != nil && c.Gmail.Server != nil {
			return Account{"name": "gmail", "kind": "imap", "imap": c.Gmail.Server.imap()}, nil
		}
		if c.Gmail == nil || c.Gmail.User == "" || c.Gmail.AppPassword == "" {
			return nil, fmt.Errorf("CREDENTIAL_MISSING: gmail")
		}
		return Account{"name": "gmail", "kind": "imap", "imap": map[string]any{
			"host": "imap.gmail.com", "port": 993, "smtpHost": "smtp.gmail.com", "smtpPort": 465,
			"user": c.Gmail.User, "password": c.Gmail.AppPassword}}, nil
	case "outlook":
		o := c.Outlook
		if o != nil && o.Server != nil {
			return Account{"name": "outlook", "kind": "imap", "imap": o.Server.imap()}, nil
		}
		if o == nil || o.TenantID == "" || o.ClientID == "" || o.ClientSecret == "" || o.Mailbox == "" {
			return nil, fmt.Errorf("CREDENTIAL_MISSING: outlook")
		}
		return Account{"name": "outlook", "kind": "graph-app", "graph": map[string]any{
			"tenantId": o.TenantID, "clientId": o.ClientID, "clientSecret": o.ClientSecret, "mailbox": o.Mailbox}}, nil
	}
	return nil, fmt.Errorf("unknown mailbox %q", name)
}
