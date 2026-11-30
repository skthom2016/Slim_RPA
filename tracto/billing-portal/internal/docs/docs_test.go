package docs

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"tracto/billing-portal/internal/data"
)

func seed() *data.Store { return data.Seed(time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)) }

func TestEveryDocumentIsAValidPDFWithMetadata(t *testing.T) {
	st := seed()
	conf := model.NewDefaultConfiguration()
	ctx := context.Background()
	for _, inv := range st.Invoices {
		if inv.Ghost {
			continue
		}
		for _, key := range data.DocKeys {
			b, err := Build(inv, key)
			if err != nil {
				t.Fatalf("%s %s: %v", inv.Number, key, err)
			}
			if err := api.Validate(ctx, bytes.NewReader(b), conf, nil); err != nil {
				t.Errorf("%s %s: not a valid PDF: %v", inv.Number, key, err)
			}
			n, err := api.PageCount(ctx, bytes.NewReader(b), conf)
			if err != nil || n < 1 {
				t.Errorf("%s %s: %d pages, %v", inv.Number, key, n, err)
			}
			info, err := api.PDFInfo(ctx, bytes.NewReader(b), inv.Number+".pdf", nil, false, conf)
			if err != nil {
				t.Fatalf("%s %s: info: %v", inv.Number, key, err)
			}
			if info.Subject != inv.Number || info.Title != data.DocNames[key] {
				t.Errorf("%s %s: subject %q title %q", inv.Number, key, info.Subject, info.Title)
			}
		}
	}
}

func TestUnknownDocument(t *testing.T) {
	inv, _ := seed().Invoice("INV10001")
	if _, err := Build(inv, "receipt"); err == nil {
		t.Fatal("expected an error")
	}
}

// TestWriteSamples writes the four documents of INV10001 to a folder for a person to look at:
//
//	DOCS_SAMPLE_DIR=C:\temp\samples go test ./internal/docs -run TestWriteSamples
func TestWriteSamples(t *testing.T) {
	dir := os.Getenv("DOCS_SAMPLE_DIR")
	if dir == "" {
		t.Skip("DOCS_SAMPLE_DIR not set")
	}
	inv, _ := seed().Invoice("INV10001")
	for _, key := range data.DocKeys {
		b, err := Build(inv, key)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, inv.Number+"_"+data.DocFileNames[key]+".pdf"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNum(t *testing.T) {
	for in, want := range map[float64]string{0: "0.00", 1234.5: "1,234.50", 1234567: "1,234,567.00", -1500: "-1,500.00"} {
		if got := num(in, 2); got != want {
			t.Errorf("num(%v) = %q want %q", in, got, want)
		}
	}
}
