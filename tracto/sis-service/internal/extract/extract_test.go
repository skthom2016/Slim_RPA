package extract

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestParseSingleAndMulti(t *testing.T) {
	single := `{"extractor":{"summary":{"AdviceNumber":"A1","TotalCreditedAmount":100.5},"detail":[{"InvoiceNumber":"I1","InvoiceAmount":100.5}]},"overall_color":"green"}`
	docs, err := ParseReply([]byte(single))
	if err != nil || len(docs) != 1 || docs[0].Summary["TotalCreditedAmount"] != "100.5" || docs[0].Lines[0]["InvoiceNumber"] != "I1" {
		t.Fatalf("%v %+v", err, docs)
	}
	multi := `{"multi_invoice":true,"invoices":[{"extractor":{"summary":{"AdviceNumber":"A1"},"detail":[]}},{"extractor":{"summary":{"AdviceNumber":"A2"},"detail":[]}}]}`
	docs, err = ParseReply([]byte(multi))
	if err != nil || len(docs) != 2 || docs[1].Summary["AdviceNumber"] != "A2" {
		t.Fatalf("%v %+v", err, docs)
	}
	if _, err := ParseReply([]byte("nope")); err == nil {
		t.Fatal("a reply that is not JSON must be an error")
	}
}

func TestReviewBlockValueIsUnwrapped(t *testing.T) {
	docs, err := ParseReply([]byte(`{"extractor":{"summary":{"UTR / TransactionReferenceNumber":{"value":"U1","review":{"color":"green"}}},"detail":[]}}`))
	if err != nil || docs[0].Summary["UTR / TransactionReferenceNumber"] != "U1" {
		t.Fatalf("%v %+v", err, docs)
	}
}

func TestLiveStatusMapping(t *testing.T) {
	pdf := filepath.Join(t.TempDir(), "a.pdf")
	_ = os.WriteFile(pdf, []byte("%PDF-1.4 test"), 0o644)
	for status, wantRetry := range map[int]bool{503: true, 504: true, 422: false, 502: false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		_, err := NewLive(srv.URL, "p", "").Extract(context.Background(), pdf)
		srv.Close()
		if err == nil || IsRetry(err) != wantRetry {
			t.Errorf("status %d: err=%v retry=%v want retry=%v", status, err, IsRetry(err), wantRetry)
		}
	}
	notPDF := filepath.Join(t.TempDir(), "b.pdf")
	_ = os.WriteFile(notPDF, []byte("hello"), 0o644)
	if _, err := NewLive("http://127.0.0.1:1", "p", "").Extract(context.Background(), notPDF); err == nil {
		t.Fatal("a file without %PDF- must be refused before any call")
	}
}
