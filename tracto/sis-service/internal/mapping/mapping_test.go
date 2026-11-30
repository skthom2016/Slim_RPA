package mapping

import (
	"path/filepath"
	"testing"

	"tracto/sis-service/internal/extract"
	"tracto/sis-service/internal/xl"
)

func doc(total string, lines ...map[string]string) extract.Doc {
	return extract.Doc{Summary: map[string]string{"TotalCreditedAmount": total, "UTR / TransactionReferenceNumber": "U1", "CustomerName": "Alpha",
		"AdviceDate": "05/11/2026", "ValueDate": "2026-11-06"}, Lines: lines}
}

func TestDateReadsDayFirst(t *testing.T) {
	cases := map[string]string{"05/11/2026": "2026-11-05", "5-Nov-2026": "2026-11-05", "2026-11-05": "2026-11-05", "05.11.2026": "2026-11-05", "": "", "nonsense": ""}
	for in, want := range cases {
		if got := Date(in); got != want {
			t.Errorf("Date(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAmount(t *testing.T) {
	for in, want := range map[string]float64{"1,200.50": 1200.5, "₹ 640": 640, "(75.50)": -75.5, "300": 300} {
		got, ok := Amount(in)
		if !ok || got != want {
			t.Errorf("Amount(%q) = %v %v, want %v", in, got, ok, want)
		}
	}
	if _, ok := Amount("abc"); ok {
		t.Error("abc is not an amount")
	}
}

func TestRowsOneRowPerLineAndNetDerived(t *testing.T) {
	rows, p := Rows(doc("480", map[string]string{"InvoiceNumber": "I1", "InvoiceAmount": "300"}, map[string]string{"InvoiceNumber": "I2", "InvoiceAmount": "180"}), "IN24", "f1")
	if p != nil || len(rows) != 2 {
		t.Fatalf("%v %v", p, rows)
	}
	if rows[0]["NetAmount"] != "300.00" || rows[0]["File name"] != "f1" || rows[0]["AdviceDate"] != "2026-11-05" {
		t.Fatalf("%v", rows[0])
	}
}

func TestProblems(t *testing.T) {
	line := map[string]string{"InvoiceNumber": "I1", "InvoiceAmount": "100"}
	cases := map[string]extract.Doc{
		"NO_AMOUNT":        doc("", line),
		"NO_INVOICE_LINES": doc("100"),
		"LINES_DO_NOT_SUM": doc("150", line),
		"LINE_NO_INVOICE":  doc("100", map[string]string{"InvoiceAmount": "100"}),
	}
	for code, d := range cases {
		if _, p := Rows(d, "IN24", "f"); p == nil || p.Code != code {
			t.Errorf("want %s, got %v", code, p)
		}
	}
	d := doc("100", line)
	d.Summary["UTR / TransactionReferenceNumber"] = ""
	if _, p := Rows(d, "AU15", "f"); p == nil || p.Code != "NO_UTR" {
		t.Errorf("want NO_UTR, got %v", p)
	}
}

func TestWorkbookRoundTripKeepsHeadersAndRows(t *testing.T) {
	rows, _ := Rows(doc("100", map[string]string{"InvoiceNumber": "I1", "InvoiceAmount": "100"}), "AU15", "f")
	path := filepath.Join(t.TempDir(), "x.xlsx")
	if err := xl.Write(path, Options(), xl.Sheet{Name: "S", Headers: Headers("AU15"), Rows: rows}); err != nil {
		t.Fatal(err)
	}
	h, got, err := xl.ReadFirst(path, "")
	if err != nil || len(h) != 15 || len(got) != 1 {
		t.Fatalf("%v %v %v", err, h, got)
	}
	if Date(got[0]["ValueDate"]) != "2026-11-06" || got[0]["InvoiceNumber"] != "I1" {
		t.Fatalf("a date written as a true date must read back as the same day: %v", got[0])
	}
	if len(Headers("IN24")) != 24 || len(Headers("AU15")) != 15 {
		t.Fatal("layout sizes")
	}
}
