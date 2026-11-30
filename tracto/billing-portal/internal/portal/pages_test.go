package portal

import (
	"net/http"
	"strings"
	"testing"
)

func TestDocumentsFormHasLabelledField(t *testing.T) {
	s := newTest()
	body := do(s, http.MethodGet, "/documents", nil, signIn(t, s)).Body.String()
	if !strings.Contains(body, `<label for="invoice">Invoice number</label>`) || !strings.Contains(body, `>Open</button>`) {
		t.Fatal("documents form lacks its field or button")
	}
}

func TestKnownInvoiceShowsFourLinks(t *testing.T) {
	s := newTest()
	body := do(s, http.MethodGet, "/documents?invoice=INV10001", nil, signIn(t, s)).Body.String()
	if !strings.Contains(body, "<h2>Invoice INV10001</h2>") {
		t.Error("heading missing")
	}
	for _, l := range []string{`>Timesheet</a>`, `>Annexure</a>`, `>Draft Invoice</a>`, `>Final Invoice</a>`} {
		if !strings.Contains(body, l) {
			t.Errorf("link %s missing", l)
		}
	}
}

func TestUnknownInvoiceNotFound(t *testing.T) {
	s := newTest()
	rec := do(s, http.MethodGet, "/documents?invoice=INV10099", nil, signIn(t, s))
	body := rec.Body.String()
	if !strings.Contains(body, "Invoice INV10099 not found") || strings.Contains(body, "<h2>Invoice INV10099</h2>") {
		t.Fatalf("ghost invoice page: %d", rec.Code)
	}
}

func TestMissingAnnexure(t *testing.T) {
	s := newTest()
	c := signIn(t, s)
	body := do(s, http.MethodGet, "/documents?invoice=INV10005", nil, c).Body.String()
	if strings.Contains(body, `>Annexure</a>`) || !strings.Contains(body, `>Timesheet</a>`) {
		t.Error("INV10005 should show every link but the Annexure")
	}
	if rec := do(s, http.MethodGet, "/documents/INV10005/annexure.pdf", nil, c); rec.Code != http.StatusNotFound {
		t.Errorf("annexure URL: %d", rec.Code)
	}
}

func TestDownload(t *testing.T) {
	s := newTest()
	c := signIn(t, s)
	rec := do(s, http.MethodGet, "/documents/INV10001/draft.pdf", nil, c)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("draft: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="INV10001_Draft_Invoice.pdf"` {
		t.Errorf("disposition %q", cd)
	}
	if !strings.HasPrefix(rec.Body.String(), "%PDF-") {
		t.Error("not a PDF")
	}
	empty := do(s, http.MethodGet, "/documents/INV10006/draft.pdf", nil, c)
	if empty.Code != http.StatusOK || empty.Body.Len() != 0 || empty.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("INV10006 draft: %d, %d bytes", empty.Code, empty.Body.Len())
	}
	for _, p := range []string{"/documents/INV10099/final.pdf", "/documents/INV10001/receipt.pdf"} {
		if rec := do(s, http.MethodGet, p, nil, c); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	if rec := do(s, http.MethodGet, "/documents/INV10001/final.pdf", nil); rec.Code != http.StatusSeeOther {
		t.Errorf("download without session: %d", rec.Code)
	}
}
