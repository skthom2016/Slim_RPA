// Package extract calls the document extraction service for one PDF, or answers from the scenario in
// stub mode. It is the only place that knows the extraction service's reply shape.
package extract

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tracto/sis-service/internal/scenario"
)

// Doc is one advice read from a PDF: the header fields and one map per invoice line.
type Doc struct {
	Summary map[string]string
	Lines   []map[string]string
}

// Result is what extraction returns for one file.
type Result struct {
	Docs []Doc
	Raw  []byte // the reply as received, kept against the document
	Mode string // live or stub
}

// Error is an extraction failure. Retry is true for back-pressure (503, 504), where the document is
// fine and the item should be held and tried again.
type Error struct {
	Code  string
	Msg   string
	Retry bool
}

func (e *Error) Error() string { return e.Code + ": " + e.Msg }

// IsRetry reports whether err is back-pressure.
func IsRetry(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Retry
}

// Extractor reads a PDF.
type Extractor interface {
	Extract(ctx context.Context, pdfPath string) (*Result, error)
	Mode() string
}

// ---------------------------------------------------------------- live

// Live calls the extraction service.
type Live struct {
	URL, PromptID, APIKey string
	HTTP                  *http.Client
}

// NewLive returns a live extractor.
func NewLive(url, promptID, apiKey string) *Live {
	return &Live{URL: strings.TrimRight(url, "/"), PromptID: promptID, APIKey: apiKey, HTTP: &http.Client{Timeout: 300 * time.Second}}
}

func (l *Live) Mode() string { return "live" }

// Health reports whether the service answers.
func (l *Live) Health(ctx context.Context) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, l.URL+"/healthz", nil)
	resp, err := l.HTTP.Do(req)
	if err != nil {
		return &Error{Code: "EXTRACTION_UNREACHABLE", Msg: "extraction service not reachable"}
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return &Error{Code: "EXTRACTION_UNHEALTHY", Msg: fmt.Sprintf("health check answered %d", resp.StatusCode)}
	}
	return nil
}

func (l *Live) Extract(ctx context.Context, pdfPath string) (*Result, error) {
	data, err := os.ReadFile(pdfPath)
	if err != nil {
		return nil, &Error{Code: "FILE_UNREADABLE", Msg: err.Error()}
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, &Error{Code: "NOT_A_PDF", Msg: "the file does not start with %PDF-"}
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("prompt_id", l.PromptID)
	_ = w.WriteField("file_path", pdfPath)
	fw, _ := w.CreateFormFile("pdf", filepath.Base(pdfPath))
	_, _ = fw.Write(data)
	_ = w.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.URL+"/api/extract", &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	if l.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+l.APIKey)
	}
	resp, err := l.HTTP.Do(req)
	if err != nil {
		return nil, &Error{Code: "EXTRACTION_UNREACHABLE", Msg: "extraction service not reachable", Retry: true}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	switch resp.StatusCode {
	case 200:
	case 202:
		return nil, &Error{Code: "CALLBACK_MODE", Msg: "the service answered 202 (callback mode), which is not supported yet"}
	case 503, 504:
		return nil, &Error{Code: "EXTRACTION_BUSY", Msg: fmt.Sprintf("the service answered %d", resp.StatusCode), Retry: true}
	case 422:
		return nil, &Error{Code: "EXTRACTION_REJECTED", Msg: serviceMessage(raw)}
	default:
		return nil, &Error{Code: fmt.Sprintf("EXTRACTION_HTTP_%d", resp.StatusCode), Msg: serviceMessage(raw)}
	}
	docs, err := ParseReply(raw)
	if err != nil {
		return nil, &Error{Code: "EXTRACTION_BAD_REPLY", Msg: err.Error()}
	}
	return &Result{Docs: docs, Raw: raw, Mode: "live"}, nil
}

func serviceMessage(raw []byte) string {
	var m struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(raw, &m) == nil {
		switch e := m.Error.(type) {
		case string:
			return e
		case map[string]any:
			if s, ok := e["message"].(string); ok {
				return s
			}
		}
	}
	return "the service refused the document"
}

// ParseReply reads a single result or a multi-document result.
func ParseReply(raw []byte) ([]Doc, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, fmt.Errorf("reply is not JSON")
	}
	var parts []json.RawMessage
	if mi, ok := top["multi_invoice"]; ok && string(mi) == "true" {
		var inv []json.RawMessage
		if err := json.Unmarshal(top["invoices"], &inv); err != nil {
			return nil, fmt.Errorf("multi_invoice reply without invoices")
		}
		parts = inv
	} else {
		parts = []json.RawMessage{raw}
	}
	var docs []Doc
	for _, p := range parts {
		var one struct {
			Extractor struct {
				Summary map[string]any   `json:"summary"`
				Detail  []map[string]any `json:"detail"`
			} `json:"extractor"`
		}
		if err := json.Unmarshal(p, &one); err != nil {
			return nil, err
		}
		d := Doc{Summary: flatten(one.Extractor.Summary)}
		for _, l := range one.Extractor.Detail {
			d.Lines = append(d.Lines, flatten(l))
		}
		docs = append(docs, d)
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("reply holds no document")
	}
	return docs, nil
}

func flatten(m map[string]any) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		switch t := v.(type) {
		case nil:
		case string:
			out[k] = t
		case float64:
			out[k] = strconv.FormatFloat(t, 'f', -1, 64)
		case bool:
			out[k] = strconv.FormatBool(t)
		case map[string]any:
			// a field that carries a review block: {"value": ..., "review": ...}
			if val, ok := t["value"]; ok {
				for kk, vv := range flatten(map[string]any{k: val}) {
					out[kk] = vv
				}
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- stub

// Stub answers from the scenario, keyed by the content hash of each generated PDF.
type Stub struct {
	byHash map[string]scenario.Mail
	sc     *scenario.Scenario
}

// NewStub hashes the PDFs generated for the scenario under outDir/mails/<mailbox>/.
func NewStub(sc *scenario.Scenario, outDir string) (*Stub, error) {
	s := &Stub{byHash: map[string]scenario.Mail{}, sc: sc}
	for _, m := range sc.Mails {
		if m.Attachment == "" {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(outDir, "mails", "*", "*"+m.Attachment))
		if len(matches) == 0 {
			matches, _ = filepath.Glob(filepath.Join(outDir, "mails", "*", m.Attachment))
		}
		for _, p := range matches {
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			h := sha256.Sum256(b)
			key := hex.EncodeToString(h[:])
			if _, exists := s.byHash[key]; !exists || m.DuplicateOf == 0 {
				s.byHash[key] = m
			}
		}
	}
	if len(s.byHash) == 0 {
		return nil, fmt.Errorf("no generated PDF found under %s; run the demo data generator", outDir)
	}
	return s, nil
}

func (s *Stub) Mode() string { return "stub" }

func (s *Stub) Extract(_ context.Context, pdfPath string) (*Result, error) {
	b, err := os.ReadFile(pdfPath)
	if err != nil {
		return nil, &Error{Code: "FILE_UNREADABLE", Msg: err.Error()}
	}
	h := sha256.Sum256(b)
	m, ok := s.byHash[hex.EncodeToString(h[:])]
	if !ok {
		return nil, &Error{Code: "STUB_UNKNOWN_DOCUMENT", Msg: "the document is not in the scenario, so the stub has nothing to return"}
	}
	ent, _ := s.sc.Entity(m.Entity)
	acct := scenario.BankAccount{}
	if len(ent.BankAccounts) > 0 {
		acct = ent.BankAccounts[0]
	}
	sum := map[string]string{
		"AdviceNumber": m.AdviceNumber, "AdviceDate": m.AdviceDate, "ValueDate": m.ValueDate,
		"BeneficiaryName": ent.LegalEntity, "BeneficiaryBankAccountNumber": acct.Number, "BeneficiaryBankName": "Demo Bank",
		"BeneficiaryBankIFSCCode": "DEMO0000001", "BeneficiaryBankBSBCode": "000-000",
		"CustomerName": m.Customer, "CustomerBank": "Customer Bank",
		"TotalCreditedAmount":              strconv.FormatFloat(m.Total, 'f', 2, 64),
		"UTR / TransactionReferenceNumber": m.UTR,
	}
	d := Doc{Summary: sum}
	for _, l := range m.Lines {
		amt := strconv.FormatFloat(l.Amount, 'f', 2, 64)
		d.Lines = append(d.Lines, map[string]string{"InvoiceNumber": l.Invoice, "InvoiceDate": l.Date, "InvoiceAmount": amt, "Other Deduction": "0", "NetAmount": amt})
	}
	raw, _ := json.Marshal(map[string]any{"stub": true, "mail": m.ID})
	return &Result{Docs: []Doc{d}, Raw: raw, Mode: "stub"}, nil
}
