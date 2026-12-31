package mail

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	netmail "net/mail"
	"regexp"
	"strings"
	"time"

	"golang.org/x/text/encoding/ianaindex"
)

// Parsed is a message read from RFC 822 text.
type Parsed struct {
	MessageID string
	From      string
	Subject   string
	Date      time.Time
	Body      string
	Files     []File
}

var wordDecoder = &mime.WordDecoder{CharsetReader: charsetReader}

func charsetReader(cs string, r io.Reader) (io.Reader, error) {
	enc, err := ianaindex.IANA.Encoding(cs)
	if err != nil || enc == nil {
		return nil, fmt.Errorf("unsupported charset %q", cs)
	}
	return enc.NewDecoder().Reader(r), nil
}

func decodeHeader(s string) string {
	if d, err := wordDecoder.DecodeHeader(s); err == nil {
		return d
	}
	return s
}

// ParseRFC822 reads a message with the standard library.
func ParseRFC822(raw []byte) (*Parsed, error) {
	m, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	p := &Parsed{
		MessageID: strings.TrimSpace(m.Header.Get("Message-Id")),
		Subject:   decodeHeader(m.Header.Get("Subject")),
	}
	if a, err := netmail.ParseAddressList(m.Header.Get("From")); err == nil && len(a) > 0 {
		p.From = a[0].Address
	} else {
		p.From = decodeHeader(m.Header.Get("From"))
	}
	if d, err := m.Header.Date(); err == nil {
		p.Date = d
	}
	var plain, htmlBody []string
	walk(m.Header, m.Body, true, p, &plain, &htmlBody)
	switch {
	case len(plain) > 0:
		p.Body = strings.TrimSpace(strings.Join(plain, "\n"))
	case len(htmlBody) > 0:
		p.Body = strings.TrimSpace(htmlToText(strings.Join(htmlBody, "\n")))
	}
	return p, nil
}

type hdr interface{ Get(string) string }

// stripWS removes whitespace so lenient base64 data still decodes.
type stripWS struct{ r io.Reader }

func (s *stripWS) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	out := p[:0]
	for _, c := range p[:n] {
		if c != '\r' && c != '\n' && c != ' ' && c != '\t' {
			out = append(out, c)
		}
	}
	return len(out), err
}

// walk reads one entity. top is true for the message itself, whose transfer encoding is still
// to be decoded; a part read through multipart.Part has its quoted-printable decoded already.
func walk(h hdr, body io.Reader, top bool, p *Parsed, plain, htmlBody *[]string) {
	ct := h.Get("Content-Type")
	if ct == "" {
		ct = "text/plain"
	}
	mt, params, err := mime.ParseMediaType(ct)
	if err != nil {
		mt, params = "application/octet-stream", map[string]string{}
	}
	disp, dparams, _ := mime.ParseMediaType(h.Get("Content-Disposition"))
	name := dparams["filename"]
	if name == "" {
		name = params["name"]
	}
	name = decodeHeader(name)

	if strings.HasPrefix(mt, "multipart/") {
		mr := multipart.NewReader(body, params["boundary"])
		for {
			part, err := mr.NextPart()
			if err != nil {
				return
			}
			walk(part.Header, part, false, p, plain, htmlBody)
		}
	}

	var r io.Reader = body
	switch strings.ToLower(strings.TrimSpace(h.Get("Content-Transfer-Encoding"))) {
	case "base64":
		r = base64.NewDecoder(base64.StdEncoding, &stripWS{body})
	case "quoted-printable":
		if top {
			r = quotedprintable.NewReader(body)
		}
	}
	data, _ := io.ReadAll(r)

	if strings.EqualFold(disp, "attachment") || name != "" || mt == "message/rfc822" {
		if name == "" {
			name = "attachment"
			if mt == "message/rfc822" {
				name = "message.eml"
			}
		}
		p.Files = append(p.Files, File{Name: name, Type: mt, Data: data})
		return
	}
	switch mt {
	case "text/plain":
		*plain = append(*plain, toUTF8(data, params["charset"]))
	case "text/html":
		*htmlBody = append(*htmlBody, toUTF8(data, params["charset"]))
	}
}

func toUTF8(b []byte, charset string) string {
	cs := strings.ToLower(strings.TrimSpace(charset))
	if cs == "" || cs == "utf-8" || cs == "us-ascii" {
		return string(b)
	}
	r, err := charsetReader(cs, bytes.NewReader(b))
	if err != nil {
		return string(b)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		return string(b)
	}
	return string(out)
}

var (
	scriptRE = regexp.MustCompile(`(?is)<(script|style).*?</(script|style)>`)
	brRE     = regexp.MustCompile(`(?i)<(br|/p|/div|/tr|/li)[^>]*>`)
	anyTagRE = regexp.MustCompile(`(?s)<[^>]*>`)
	blankRE  = regexp.MustCompile(`\n{3,}`)
)

func htmlToText(s string) string {
	s = scriptRE.ReplaceAllString(s, "")
	s = brRE.ReplaceAllString(s, "\n")
	s = anyTagRE.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return blankRE.ReplaceAllString(s, "\n\n")
}
