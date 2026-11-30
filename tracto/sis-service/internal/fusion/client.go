// Package fusion is the client of the Oracle Fusion reports (the mock now, the real service later).
package fusion

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client calls the report service with basic authentication.
type Client struct {
	Base, User, Password string
	HTTP                 *http.Client
}

// New returns a client.
func New(base, user, password string) *Client {
	return &Client{Base: base, User: user, Password: password, HTTP: &http.Client{Timeout: 120 * time.Second}}
}

// Error is a failure of a report call.
type Error struct {
	Status int
	Code   string
	Msg    string
}

func (e *Error) Error() string { return e.Code + ": " + e.Msg }

func (c *Client) do(ctx context.Context, method, path string, q url.Values, body io.Reader, ctype string) ([]byte, error) {
	u := c.Base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	req.SetBasicAuth(c.User, c.Password)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, &Error{Code: "FUSION_UNREACHABLE", Msg: "report service not reachable"}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	switch {
	case resp.StatusCode == 401:
		return nil, &Error{Status: 401, Code: "FUSION_AUTH_FAILED", Msg: "report service refused the sign-in"}
	case resp.StatusCode == 404:
		return nil, &Error{Status: 404, Code: "FUSION_NOT_FOUND", Msg: strings.TrimSpace(string(data))}
	case resp.StatusCode/100 != 2:
		return nil, &Error{Status: resp.StatusCode, Code: fmt.Sprintf("FUSION_HTTP_%d", resp.StatusCode), Msg: "report service error"}
	}
	return data, nil
}

// Report downloads a report as XML.
func (c *Client) Report(ctx context.Context, name string, q url.Values) ([]byte, error) {
	return c.do(ctx, http.MethodGet, "/reports/"+name, q, nil, "")
}

// Rows is a parsed report: the parameter elements and the rows of the columns.
type Rows struct {
	Headers []string
	Rows    []map[string]string
	Params  map[string]string
}

// Parse reads a DATA_DS document: elements other than G_1 are parameters, each G_1 is a row.
func Parse(data []byte) (*Rows, error) {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	out := &Rows{Params: map[string]string{}}
	seen := map[string]bool{}
	depth := 0
	var cur map[string]string
	var name string
	var text strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("report XML: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch {
			case depth == 2 && t.Name.Local == "G_1":
				cur = map[string]string{}
			case depth == 2, depth == 3 && cur != nil:
				name = t.Name.Local
				text.Reset()
			}
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			switch {
			case depth == 3 && cur != nil:
				cur[name] = strings.TrimSpace(text.String())
				if !seen[name] {
					seen[name] = true
					out.Headers = append(out.Headers, name)
				}
			case depth == 2 && t.Name.Local == "G_1":
				out.Rows = append(out.Rows, cur)
				cur = nil
			case depth == 2:
				out.Params[t.Name.Local] = strings.TrimSpace(text.String())
			}
			depth--
		}
	}
	return out, nil
}

// PostReceipt stores a receipt; alreadyExists is true when the number was stored before.
func (c *Client) PostReceipt(ctx context.Context, receipt any) (alreadyExists bool, err error) {
	b, _ := json.Marshal(receipt)
	data, err := c.do(ctx, http.MethodPost, "/receipts", nil, strings.NewReader(string(b)), "application/json")
	if err != nil {
		return false, err
	}
	var out struct {
		AlreadyExists bool `json:"alreadyExists"`
	}
	_ = json.Unmarshal(data, &out)
	return out.AlreadyExists, nil
}
