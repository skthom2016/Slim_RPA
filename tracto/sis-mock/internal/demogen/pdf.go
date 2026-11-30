package demogen

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"tracto/sis-mock/internal/scenario"
)

func commas(f float64) string {
	s := fmt.Sprintf("%.2f", f)
	intPart, frac, _ := strings.Cut(s, ".")
	neg := strings.HasPrefix(intPart, "-")
	intPart = strings.TrimPrefix(intPart, "-")
	var out []byte
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(c))
	}
	r := string(out) + "." + frac
	if neg {
		r = "-" + r
	}
	return r
}

func fmtDate(iso, layout string) string {
	t, err := time.Parse(dateLayout, iso)
	if err != nil {
		return iso
	}
	return t.Format(layout)
}

// SourceMail returns the mail whose advice the PDF of m shows (the original for a duplicate).
func SourceMail(sc *scenario.Scenario, m *scenario.Mail) *scenario.Mail {
	if m.DuplicateOf != 0 {
		if o := sc.MailByID(m.DuplicateOf); o != nil {
			return o
		}
	}
	return m
}

func beneficiaryAccount(sc *scenario.Scenario, m *scenario.Mail) string {
	e := sc.EntityByName(m.Entity)
	for _, d := range sc.Deposits {
		for _, id := range d.Mails {
			if id == m.ID {
				if a := e.Account(d.BankAccount); a != nil {
					return a.Number
				}
			}
		}
	}
	return e.BankAccounts[0].Number
}

type kv struct{ k, v string }

// RenderPDF writes the advice of a mail as a text based PDF. The output is deterministic.
func RenderPDF(sc *scenario.Scenario, m *scenario.Mail) ([]byte, error) {
	m = SourceMail(sc, m)
	e := sc.EntityByName(m.Entity)
	cust := sc.CustomerByName(m.Entity, m.Customer)
	bank := ""
	if cust != nil {
		bank = cust.Bank
	}
	benAcc := beneficiaryAccount(sc, m)

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)
	pdf.SetCatalogSort(true)
	fixed := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	pdf.SetCreationDate(fixed)
	pdf.SetModificationDate(fixed)
	pdf.SetTitle("Payment advice "+m.AdviceNumber, false)
	pdf.SetAuthor(m.Customer, false)
	pdf.SetMargins(18, 18, 18)
	pdf.AddPage()

	var head []kv
	var cols []string
	var total string
	cur := e.Currency
	switch m.Layout {
	case "B":
		pdf.SetFont("Helvetica", "B", 16)
		pdf.CellFormat(0, 9, "PAYMENT NOTIFICATION", "", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 11)
		pdf.CellFormat(0, 6, "Payer: "+m.Customer, "", 1, "L", false, 0, "")
		pdf.Ln(4)
		head = []kv{
			{"Reference No", m.AdviceNumber},
			{"Document Date", fmtDate(m.AdviceDate, "02 Jan 2006")},
			{"Payment Date", fmtDate(m.ValueDate, "02 Jan 2006")},
			{"Transaction Reference (UTR)", m.UTR},
			{"Payer Name", m.Customer},
			{"Payer Bank", bank},
			{"Payee", e.LegalEntity},
			{"Payee Account", benAcc},
			{"Payee Bank", e.BankName},
			{"Bank Code", e.BankCode},
		}
		cols = []string{"Invoice No", "Date", "Gross", "Deductions", "Net paid"}
		total = "Total paid: " + cur + " " + commas(m.Total)
	default:
		pdf.SetFont("Helvetica", "B", 16)
		pdf.CellFormat(0, 9, "REMITTANCE ADVICE", "", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 11)
		pdf.CellFormat(0, 6, "From: "+m.Customer, "", 1, "L", false, 0, "")
		pdf.Ln(4)
		codeLabel := "IFSC Code"
		if e.Layout == "AU15" {
			codeLabel = "BSB Code"
		}
		head = []kv{
			{"Advice Number", m.AdviceNumber},
			{"Advice Date", fmtDate(m.AdviceDate, "02-01-2006")},
			{"Value Date", fmtDate(m.ValueDate, "02-01-2006")},
			{"UTR No", m.UTR},
			{"Customer Name", m.Customer},
			{"Customer Bank", bank},
			{"Beneficiary Name", e.LegalEntity},
			{"Beneficiary Account No", benAcc},
			{"Beneficiary Bank", e.BankName},
			{codeLabel, e.BankCode},
		}
		cols = []string{"Invoice Number", "Invoice Date", "Invoice Amount", "Deduction", "Net Amount"}
		total = "Total Credited Amount: " + cur + " " + commas(m.Total)
	}

	for _, h := range head {
		pdf.SetFont("Helvetica", "B", 10)
		pdf.CellFormat(62, 6.5, h.k+":", "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 10)
		pdf.CellFormat(0, 6.5, h.v, "", 1, "L", false, 0, "")
	}
	pdf.Ln(6)
	w := []float64{38, 32, 36, 32, 36}
	pdf.SetFont("Helvetica", "B", 10)
	for i, c := range cols {
		pdf.CellFormat(w[i], 7, c, "1", 0, "L", false, 0, "")
	}
	pdf.Ln(-1)
	pdf.SetFont("Helvetica", "", 10)
	dl := "02-01-2006"
	if m.Layout == "B" {
		dl = "02 Jan 2006"
	}
	for _, l := range m.Lines {
		vals := []string{l.Invoice, fmtDate(l.Date, dl), commas(l.Amount), commas(l.Deduction), commas(l.Net())}
		for i, v := range vals {
			al := "L"
			if i >= 2 {
				al = "R"
			}
			pdf.CellFormat(w[i], 7, v, "1", 0, al, false, 0, "")
		}
		pdf.Ln(-1)
	}
	pdf.Ln(4)
	pdf.SetFont("Helvetica", "B", 11)
	pdf.CellFormat(0, 8, total, "", 1, "L", false, 0, "")
	pdf.Ln(6)
	pdf.SetFont("Helvetica", "", 8)
	pdf.CellFormat(0, 5, "This is a computer generated advice for demonstration. No signature is required.", "", 1, "L", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
