// Package mapping turns an extraction result into the standard advice table of an entity.
package mapping

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"tracto/sis-service/internal/extract"
	"tracto/sis-service/internal/xl"
)

// IN24 is the Indian hand-off layout, AU15 the International one.
var IN24 = []string{
	"AdviceNumber", "AdviceDate", "ValueDate", "BeneficiaryName", "BeneficiaryBankAccountNumber",
	"BeneficiaryBankName", "BeneficiaryBankIFSCCode", "CustomerName", "CustomerBank", "TotalCreditedAmount",
	"UTR / TransactionReferenceNumber", "File name", "InvoiceNumber", "InvoiceDate", "InvoiceAmount",
	"GST Tax Amount", "GST TDS", "Retention", "TDS", "WCT_TDS", "Other Deduction", "NetAmount",
	"BOTGeneratedID", "Status",
}

var AU15 = []string{
	"ValueDate", "BeneficiaryName", "BeneficiaryBankAccountNumber", "BeneficiaryBankName",
	"BeneficiaryBankBSBCode", "CustomerName", "CustomerBank", "UTR / TransactionReferenceNumber",
	"InvoiceNumber", "InvoiceDate", "InvoiceAmount", "Other Deduction", "NetAmount", "TotalCreditedAmount", "File name",
}

// Headers returns the columns of a layout.
func Headers(layout string) []string {
	if layout == "AU15" {
		return AU15
	}
	return IN24
}

// Options returns the number and date columns of a layout.
func Options() xl.Options {
	return xl.Options{
		Numeric: map[string]bool{"TotalCreditedAmount": true, "InvoiceAmount": true, "Other Deduction": true, "NetAmount": true,
			"GST Tax Amount": true, "GST TDS": true, "Retention": true, "TDS": true, "WCT_TDS": true},
		Dates: map[string]bool{"AdviceDate": true, "ValueDate": true, "InvoiceDate": true},
	}
}

// Problem is why a document cannot be written to the table.
type Problem struct{ Code, Msg string }

func (p *Problem) Error() string { return p.Code + ": " + p.Msg }

var dateLayouts = []string{
	"2006-01-02", "02/01/2006", "2/1/2006", "02-01-2006", "2-1-2006", "02.01.2006", "02-Jan-2006", "2-Jan-2006",
	"02 Jan 2006", "2 Jan 2006", "02-Jan-06", "January 2, 2006", "2 January 2006", "02 January 2006", "2006/01/02", "20060102",
}

// Date returns v as yyyy-MM-dd, reading ambiguous numeric dates day first. An empty or unreadable
// value gives "".
func Date(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if i := strings.IndexAny(v, "T "); i > 7 {
		if t, err := time.Parse("2006-01-02", v[:i]); err == nil {
			return t.Format("2006-01-02")
		}
	}
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, v); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// Amount reads a number with thousands separators and currency marks; ok is false when it is not one.
func Amount(v string) (float64, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	neg := strings.HasPrefix(v, "(") && strings.HasSuffix(v, ")")
	r := strings.NewReplacer(",", "", " ", "", "$", "", "₹", "", "(", "", ")", "", "INR", "", "AUD", "", "Rs.", "", "Rs", "")
	n, err := strconv.ParseFloat(r.Replace(v), 64)
	if err != nil {
		return 0, false
	}
	if neg {
		n = -n
	}
	return n, true
}

func money(n float64) string { return strconv.FormatFloat(math.Round(n*100)/100, 'f', 2, 64) }

// Rows builds the rows of one advice, one per invoice line, and checks the document. The file name
// is the advice's identity in the table, so it must be unique per advice.
func Rows(d extract.Doc, layout, fileName string) ([]xl.Row, *Problem) {
	s := d.Summary
	total, ok := Amount(s["TotalCreditedAmount"])
	if !ok || total <= 0 {
		return nil, &Problem{"NO_AMOUNT", "the advice has no readable total credited amount"}
	}
	if len(d.Lines) == 0 {
		return nil, &Problem{"NO_INVOICE_LINES", "the advice has no invoice lines"}
	}
	utr := strings.TrimSpace(s["UTR / TransactionReferenceNumber"])
	if utr == "" {
		return nil, &Problem{"NO_UTR", "the advice has no UTR or transaction reference"}
	}
	var rows []xl.Row
	var sumNet float64
	for i, l := range d.Lines {
		inv, ok := Amount(l["InvoiceAmount"])
		if !ok {
			return nil, &Problem{"LINE_NO_AMOUNT", fmt.Sprintf("invoice line %d has no readable amount", i+1)}
		}
		if strings.TrimSpace(l["InvoiceNumber"]) == "" {
			return nil, &Problem{"LINE_NO_INVOICE", fmt.Sprintf("invoice line %d has no invoice number", i+1)}
		}
		ded, _ := Amount(l["Other Deduction"])
		net, hasNet := Amount(l["NetAmount"])
		if !hasNet {
			net = inv - ded
		}
		sumNet += net
		r := xl.Row{
			"AdviceNumber": s["AdviceNumber"], "AdviceDate": Date(s["AdviceDate"]), "ValueDate": Date(s["ValueDate"]),
			"BeneficiaryName": s["BeneficiaryName"], "BeneficiaryBankAccountNumber": s["BeneficiaryBankAccountNumber"],
			"BeneficiaryBankName": s["BeneficiaryBankName"], "BeneficiaryBankIFSCCode": s["BeneficiaryBankIFSCCode"],
			"BeneficiaryBankBSBCode": s["BeneficiaryBankBSBCode"], "CustomerName": s["CustomerName"], "CustomerBank": s["CustomerBank"],
			"TotalCreditedAmount": money(total), "UTR / TransactionReferenceNumber": utr, "File name": fileName,
			"InvoiceNumber": strings.TrimSpace(l["InvoiceNumber"]), "InvoiceDate": Date(l["InvoiceDate"]),
			"InvoiceAmount": money(inv), "Other Deduction": money(ded), "NetAmount": money(net),
		}
		rows = append(rows, r)
	}
	if math.Abs(sumNet-total) > 0.01 {
		return nil, &Problem{"LINES_DO_NOT_SUM", fmt.Sprintf("the invoice lines add up to %s, the advice says %s", money(sumNet), money(total))}
	}
	return rows, nil
}
