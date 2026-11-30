// Package docs builds the four PDF documents of an invoice from the seed data: the timesheet,
// the annexure, the draft invoice (watermarked DRAFT) and the final invoice. Every document
// carries the invoice number as its Subject and the document name as its Title, so a checker
// can tell which invoice and which document a file is.
package docs

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/go-pdf/fpdf"

	"tracto/billing-portal/internal/data"
)

const dateLayout = "02 Jan 2006"

// Build returns the PDF for one document key ("timesheet", "annexure", "draft", "final").
func Build(inv data.Invoice, key string) ([]byte, error) {
	name, ok := data.DocNames[key]
	if !ok {
		return nil, fmt.Errorf("unknown document %q", key)
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetTitle(name, false)
	pdf.SetSubject(inv.Number, false)
	pdf.SetAuthor(inv.Company.Name, false)
	pdf.SetCreator("Billing Portal", false)
	pdf.SetMargins(18, 18, 18)
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-14)
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, 5, fmt.Sprintf("%s - %s - page %d", inv.Number, name, pdf.PageNo()), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()

	switch key {
	case "timesheet":
		timesheet(pdf, inv)
	case "annexure":
		annexure(pdf, inv)
	case "draft":
		invoice(pdf, inv, true)
	case "final":
		invoice(pdf, inv, false)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func header(pdf *fpdf.Fpdf, inv data.Invoice, title string) {
	pdf.SetTextColor(11, 58, 102)
	pdf.SetFont("Helvetica", "B", 15)
	pdf.CellFormat(0, 7, inv.Company.Name, "", 1, "L", false, 0, "")
	pdf.SetTextColor(70, 80, 90)
	pdf.SetFont("Helvetica", "", 9)
	pdf.CellFormat(0, 5, inv.Company.Address, "", 1, "L", false, 0, "")
	pdf.Ln(6)
	pdf.SetTextColor(20, 30, 40)
	pdf.SetFont("Helvetica", "B", 18)
	pdf.CellFormat(0, 9, title, "", 1, "L", false, 0, "")
	pdf.SetDrawColor(11, 58, 102)
	pdf.SetLineWidth(0.6)
	pdf.Line(18, pdf.GetY()+1, 192, pdf.GetY()+1)
	pdf.SetDrawColor(205, 213, 222)
	pdf.SetLineWidth(0.2)
	pdf.Ln(5)
}

func field(pdf *fpdf.Fpdf, label, value string) {
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(40, 6, label, "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	pdf.CellFormat(0, 6, value, "", 1, "L", false, 0, "")
}

func tableHeader(pdf *fpdf.Fpdf, widths []float64, cols []string, aligns string) {
	pdf.SetFont("Helvetica", "B", 9)
	pdf.SetFillColor(233, 238, 244)
	pdf.SetTextColor(20, 30, 40)
	for i, c := range cols {
		pdf.CellFormat(widths[i], 7, c, "B", 0, string(aligns[i]), true, 0, "")
	}
	pdf.Ln(-1)
	pdf.SetFont("Helvetica", "", 9)
}

func row(pdf *fpdf.Fpdf, widths []float64, cells []string, aligns string) {
	for i, c := range cells {
		pdf.CellFormat(widths[i], 6.5, c, "B", 0, string(aligns[i]), false, 0, "")
	}
	pdf.Ln(-1)
}

func timesheet(pdf *fpdf.Fpdf, inv data.Invoice) {
	header(pdf, inv, "Timesheet")
	field(pdf, "Invoice", inv.Number)
	field(pdf, "Client", inv.Customer.Name+" ("+inv.Customer.Code+")")
	field(pdf, "Consultant", inv.Consultant+", "+inv.Role)
	field(pdf, "Period", inv.PeriodFrom.Format(dateLayout)+" to "+inv.PeriodTo.Format(dateLayout))
	pdf.Ln(4)
	w := []float64{35, 30, 79, 30}
	tableHeader(pdf, w, []string{"Date", "Day", "Activity", "Hours"}, "LLLR")
	for _, d := range inv.Days {
		row(pdf, w, []string{d.Date.Format(dateLayout), d.Date.Weekday().String(), "Client engagement - " + inv.Role, num(d.Hours, 1)}, "LLLR")
	}
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(w[0]+w[1]+w[2], 8, "Total hours", "", 0, "R", false, 0, "")
	pdf.CellFormat(w[3], 8, num(inv.TotalHours(), 1), "", 1, "R", false, 0, "")
	pdf.Ln(10)
	pdf.SetFont("Helvetica", "", 9)
	pdf.CellFormat(87, 6, "Submitted by: "+inv.Consultant, "T", 0, "L", false, 0, "")
	pdf.CellFormat(87, 6, "Approved by: "+inv.Customer.Name, "T", 1, "R", false, 0, "")
}

func annexure(pdf *fpdf.Fpdf, inv data.Invoice) {
	header(pdf, inv, "Annexure")
	field(pdf, "Annexure to", "Invoice "+inv.Number)
	field(pdf, "Client", inv.Customer.Name+" ("+inv.Customer.Code+")")
	field(pdf, "Period", inv.Period())
	pdf.Ln(4)
	w := []float64{10, 80, 18, 16, 24, 26}
	tableHeader(pdf, w, []string{"#", "Description", "Qty", "Unit", "Rate", "Amount"}, "LLRLRR")
	for i, l := range inv.Lines {
		row(pdf, w, []string{strconv.Itoa(i + 1), clip(l.Description, 52), num(l.Quantity, 1), l.Unit, num(l.Rate, 2), num(l.Amount(), 2)}, "LLRLRR")
	}
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(148, 8, "Subtotal ("+inv.Company.Currency+")", "", 0, "R", false, 0, "")
	pdf.CellFormat(26, 8, num(inv.Subtotal(), 2), "", 1, "R", false, 0, "")
	pdf.Ln(6)
	pdf.SetFont("Helvetica", "", 9)
	pdf.MultiCell(0, 5, "This annexure details the services and charges billed on invoice "+inv.Number+
		". Hours are taken from the approved timesheet for "+inv.Period()+".", "", "L", false)
}

func invoice(pdf *fpdf.Fpdf, inv data.Invoice, draft bool) {
	if draft {
		watermark(pdf)
	}
	title := "Tax Invoice"
	if draft {
		title = "Draft Invoice"
	}
	header(pdf, inv, title)
	top := pdf.GetY()
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(90, 6, "Bill to", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	pdf.CellFormat(90, 5, inv.Customer.Name+" ("+inv.Customer.Code+")", "", 1, "L", false, 0, "")
	pdf.MultiCell(90, 5, inv.Customer.Address, "", "L", false)
	pdf.SetXY(110, top)
	for _, f := range [][2]string{
		{"Invoice no.", inv.Number},
		{"Invoice date", inv.Date.Format(dateLayout)},
		{"Due date", inv.Date.AddDate(0, 0, 30).Format(dateLayout)},
		{"Period", inv.Period()},
		{"Currency", inv.Company.Currency},
	} {
		pdf.SetX(110)
		pdf.SetFont("Helvetica", "B", 10)
		pdf.CellFormat(32, 6, f[0], "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 10)
		pdf.CellFormat(0, 6, f[1], "", 1, "L", false, 0, "")
	}
	pdf.SetY(max(pdf.GetY(), top+34))
	pdf.Ln(4)
	w := []float64{98, 22, 26, 28}
	tableHeader(pdf, w, []string{"Description", "Qty", "Rate", "Amount"}, "LRRR")
	for _, l := range inv.Lines {
		row(pdf, w, []string{clip(l.Description, 62), num(l.Quantity, 1) + " " + l.Unit, num(l.Rate, 2), num(l.Amount(), 2)}, "LRRR")
	}
	totals := [][2]string{
		{"Subtotal", num(inv.Subtotal(), 2)},
		{fmt.Sprintf("Tax %s%%", num(inv.TaxRate, 0)), num(inv.Tax(), 2)},
		{"Total (" + inv.Company.Currency + ")", num(inv.Total(), 2)},
	}
	pdf.Ln(2)
	for i, t := range totals {
		style := ""
		if i == len(totals)-1 {
			style = "B"
		}
		pdf.SetFont("Helvetica", style, 10)
		pdf.CellFormat(146, 7, t[0], "", 0, "R", false, 0, "")
		pdf.CellFormat(28, 7, t[1], "", 1, "R", false, 0, "")
	}
	pdf.Ln(8)
	pdf.SetFont("Helvetica", "", 9)
	pdf.MultiCell(0, 5, "Payment within 30 days to "+inv.Company.Name+", account 0042-118-7730, quoting "+inv.Number+
		". Supporting timesheet and annexure are attached to this invoice package.", "", "L", false)
	if draft {
		pdf.Ln(4)
		pdf.SetTextColor(160, 30, 30)
		pdf.SetFont("Helvetica", "B", 9)
		pdf.CellFormat(0, 5, "Draft for review - not valid for payment.", "", 1, "L", false, 0, "")
	}
}

func watermark(pdf *fpdf.Fpdf) {
	pdf.SetAlpha(0.12, "Normal")
	pdf.SetFont("Helvetica", "B", 110)
	pdf.SetTextColor(200, 30, 30)
	pdf.TransformBegin()
	pdf.TransformRotate(45, 105, 160)
	pdf.Text(42, 190, "DRAFT")
	pdf.TransformEnd()
	pdf.SetAlpha(1, "Normal")
	pdf.SetTextColor(20, 30, 40)
}

// num formats a number with thousands separators and the given decimals.
func num(v float64, decimals int) string {
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	whole, frac, hasFrac := strings.Cut(s, ".")
	neg := strings.HasPrefix(whole, "-")
	whole = strings.TrimPrefix(whole, "-")
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if hasFrac {
		b.WriteByte('.')
		b.WriteString(frac)
	}
	return b.String()
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}
