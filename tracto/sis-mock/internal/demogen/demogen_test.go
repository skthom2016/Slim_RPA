package demogen

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tracto/sis-mock/internal/fusionxml"
	"tracto/sis-mock/internal/paths"
	"tracto/sis-mock/internal/scenario"
)

func load(t *testing.T) *scenario.Scenario {
	t.Helper()
	sc, err := scenario.Load(filepath.Join(paths.Root(), "demo-data", "scenario.json"))
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func TestScenarioIsValid(t *testing.T) {
	if p := load(t).Validate(); len(p) > 0 {
		t.Fatalf("scenario problems: %v", p)
	}
}

func TestValidationCatchesProblems(t *testing.T) {
	sc := load(t)
	sc.Mails[0].Total = 151
	if len(sc.Validate()) == 0 {
		t.Error("a total that differs from its lines must be reported")
	}
	sc = load(t)
	sc.Deposits[0].Amount = 999
	if len(sc.Validate()) == 0 {
		t.Error("a deposit that differs from its mails must be reported")
	}
}

func TestGenerationIsDeterministicAndDuplicateIsIdentical(t *testing.T) {
	sc := load(t)
	d := t.TempDir()
	if _, err := Generate(sc, filepath.Join(d, "a"), filepath.Join(d, "ca")); err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(sc, filepath.Join(d, "b"), filepath.Join(d, "cb")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"mails/gmail/1_alpha_1.pdf", "mails/outlook/6_delta_6.pdf", "mails/outlook/10_zulu_10.pdf",
		"fusion/DEMOIN/bankstatement.xml", "fusion/DEMOAU/outstanding_report.xml", "expected.json", "mails/gmail/mails.txt"} {
		a, _ := os.ReadFile(filepath.Join(d, "a", rel))
		b, _ := os.ReadFile(filepath.Join(d, "b", rel))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", rel)
		}
	}
	m6, _ := os.ReadFile(filepath.Join(d, "a", "mails/outlook/6_delta_6.pdf"))
	m9, _ := os.ReadFile(filepath.Join(d, "a", "mails/outlook/9_delta_6.pdf"))
	if !bytes.Equal(m6, m9) {
		t.Error("mail 9 must repeat mail 6 byte for byte")
	}
	if !bytes.HasPrefix(m6, []byte("%PDF-")) || bytes.Contains(m6, []byte("/Encrypt")) {
		t.Error("the PDF must start with %PDF- and not be encrypted")
	}
	if !bytes.Contains(m6, []byte("Alpha")) && !bytes.Contains(m6, []byte("Delta Pharma")) {
		t.Error("the PDF must hold its text uncompressed")
	}
	if _, err := os.Stat(filepath.Join(d, "a", "mails/gmail/5_.pdf")); err == nil {
		t.Error("mail 5 has no attachment")
	}
}

func TestFusionShapes(t *testing.T) {
	sc := load(t)
	for _, e := range sc.Entities {
		for kind, data := range map[string][]byte{"bank-statement": Statement(sc, e.Entity), "outstanding": Outstanding(sc, e.Entity), "unapplied": UnappliedReport(sc, e.Entity)} {
			doc, err := fusionxml.Parse(data)
			if err != nil || len(doc.Rows) == 0 {
				t.Fatalf("%s %s: %v rows=%d", e.Entity, kind, err, len(doc.Rows))
			}
			if c, _ := fusionxml.MissingColumn(kind, doc.Rows); c != "" {
				t.Errorf("%s %s misses %s", e.Entity, kind, c)
			}
			if len(doc.Rows[0]) != len(fusionxml.Columns(kind)) {
				t.Errorf("%s %s has %d columns, want %d", e.Entity, kind, len(doc.Rows[0]), len(fusionxml.Columns(kind)))
			}
		}
		st, _ := fusionxml.Parse(Statement(sc, e.Entity))
		for _, r := range st.Rows {
			if v, _ := r.Get("PERIOD_START_DATE"); v != "2026-11-29" {
				t.Errorf("period start %s, want the day before the scenario date", v)
			}
		}
		// INV-5001 is not among the open invoices
		out, _ := fusionxml.Parse(Outstanding(sc, e.Entity))
		for _, r := range out.Rows {
			if v, _ := r.Get("INVOICE_NUMBER"); v == "INV-5001" {
				t.Error("INV-5001 must not be open")
			}
		}
	}
}

func TestExpectedAndConfig(t *testing.T) {
	sc := load(t)
	ex := BuildExpected(sc)
	if len(ex.Mails) != 10 || len(ex.Deposits) != 7 {
		t.Fatalf("expected %d mails %d deposits", len(ex.Mails), len(ex.Deposits))
	}
	if ex.Summary["workItems"] != 8 || ex.Summary["receipts"] != 5 {
		t.Errorf("summary %v", ex.Summary)
	}
	m7 := ex.Mails[6]
	if len(m7.InvoicesNotApplied) != 1 || m7.InvoicesNotApplied[0] != "INV-5001" || !m7.ReceiptCreated {
		t.Errorf("mail 7: %+v", m7)
	}
	d := t.TempDir()
	if _, err := WriteConfig(sc, d); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(d, "customer_alias_DEMOAU.xlsx"))
	if err != nil || len(b) == 0 {
		t.Fatal("alias workbook missing")
	}
	// Zulu Hospitality must be missing from the DEMOAU alias workbook
	for _, c := range sc.Customers {
		if c.Entity == "DEMOAU" && c.Name == "Zulu Hospitality" && len(c.Aliases) != 0 {
			t.Error("Zulu must have no aliases")
		}
	}
	if strings.Contains(MailsText(sc, "gmail"), "Mail 6") {
		t.Error("mails.txt of gmail holds an outlook mail")
	}
}
