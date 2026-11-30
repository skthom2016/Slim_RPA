// Package fusionxml reads and writes the DATA_DS / G_1 XML of the Oracle Fusion reports.
package fusionxml

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

const (
	KindStatement   = "bank-statement"
	KindOutstanding = "outstanding"
	KindUnapplied   = "unapplied"
)

var StatementColumns = []string{"STATEMENT_NUMBER", "LINE_NUMBER", "TXN_DATE", "VALUE_DATE", "TRANSACTION_CODE_DESC",
	"TRANSACTION_TYPE", "ACCOUNT_SERVICER_REF", "CUSTOMER_REFERENCE", "CLEARING_SYSTEM_REF", "STRUCTURED_PAYMENT_REFERENCE",
	"ADDITIONAL_ENTRY_INFO", "RECONCILIATION_REFERENCE", "DEPOSIT", "PAYMENT", "LEGAL_ENTITY", "BANK_ACCOUNT_NAME",
	"BANK_ACCOUNT_NUM", "PERIOD_START_DATE", "PERIOD_TO_DATE", "OPENING_BALANCE", "CLOSING_BALANCE"}

var OutstandingColumns = []string{"ORGANIZATION_ID", "PARTY_NAME", "BAL_FUNC_AMT", "INVOICE_NUMBER", "DUE_DATE",
	"INVOICE_AMOUNT", "CUSTOMER_NUMBER", "REC_ACCOUNT", "CUSTOMER_TRX_ID", "PAYMENT_SCHEDULE_ID", "INVOICE_DATE"}

var UnappliedColumns = []string{"RECEIPT_NUMBER", "RECEIPT_DATE", "CURRENCY_CODE", "CASH_RECEIPT_ID", "ENTERED_AMOUNT",
	"UNAPPLIED_AMOUNT", "LEGAL_ENTITY", "BANK_NAME", "BANK_ACCOUNT_NUM", "INSTRUMENT_UTR_NUMBER", "ACCOUNTING_DATE",
	"CUSTOMER_NUMBER", "CUSTOMER_NAME", "TYPE", "COA"}

var CheckColumns = []string{"LEGAL_ENTITY", "BANK_ACCOUNT_NAME", "PERIOD_FROM_DATE", "PERIOD_TO_DATE", "AVAILABLE"}

// Required lists the columns a row of an uploaded report must carry (the ones the flows read).
var Required = map[string][]string{
	KindStatement: {"STATEMENT_NUMBER", "LINE_NUMBER", "VALUE_DATE", "DEPOSIT", "LEGAL_ENTITY", "BANK_ACCOUNT_NAME",
		"BANK_ACCOUNT_NUM", "PERIOD_START_DATE", "PERIOD_TO_DATE"},
	KindOutstanding: {"PARTY_NAME", "BAL_FUNC_AMT", "INVOICE_NUMBER", "INVOICE_AMOUNT", "INVOICE_DATE"},
	KindUnapplied:   {"RECEIPT_NUMBER", "RECEIPT_DATE", "UNAPPLIED_AMOUNT", "CUSTOMER_NAME"},
}

// Columns returns every column of a report kind.
func Columns(kind string) []string {
	switch kind {
	case KindStatement:
		return StatementColumns
	case KindOutstanding:
		return OutstandingColumns
	case KindUnapplied:
		return UnappliedColumns
	}
	return nil
}

// ValidKind reports whether kind is one of the three uploadable kinds.
func ValidKind(kind string) bool { return Columns(kind) != nil }

// Field is one child element of a row.
type Field struct{ Name, Value string }

// Row is one G_1 element.
type Row []Field

// Get returns the value of a column and whether it is present.
func (r Row) Get(name string) (string, bool) {
	for _, f := range r {
		if f.Name == name {
			return f.Value, true
		}
	}
	return "", false
}

// Doc is a parsed report.
type Doc struct {
	Params []Field
	Rows   []Row
}

// Param returns a parameter element value.
func (d Doc) Param(name string) string {
	for _, p := range d.Params {
		if p.Name == name {
			return p.Value
		}
	}
	return ""
}

// Parse reads a DATA_DS document.
func Parse(data []byte) (Doc, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var doc Doc
	rootSeen := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return doc, fmt.Errorf("the file is not valid XML: %v", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if !rootSeen {
			if se.Name.Local != "DATA_DS" {
				return doc, fmt.Errorf("the root element is %q, expected DATA_DS", se.Name.Local)
			}
			rootSeen = true
			continue
		}
		if se.Name.Local == "G_1" {
			row, err := readRow(dec)
			if err != nil {
				return doc, err
			}
			doc.Rows = append(doc.Rows, row)
		} else {
			text, err := readText(dec)
			if err != nil {
				return doc, err
			}
			doc.Params = append(doc.Params, Field{se.Name.Local, text})
		}
	}
	if !rootSeen {
		return doc, fmt.Errorf("the file has no DATA_DS root element")
	}
	return doc, nil
}

func readRow(dec *xml.Decoder) (Row, error) {
	var row Row
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("the file is not valid XML: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			text, err := readText(dec)
			if err != nil {
				return nil, err
			}
			row = append(row, Field{t.Name.Local, text})
		case xml.EndElement:
			return row, nil
		}
	}
}

// readText reads until the end of the current element and returns its text.
func readText(dec *xml.Decoder) (string, error) {
	var sb strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return "", fmt.Errorf("the file is not valid XML: %v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			sb.Write(t)
		}
	}
	return strings.TrimSpace(sb.String()), nil
}

// MissingColumn returns the first required column missing from any row and the 1-based row number.
func MissingColumn(kind string, rows []Row) (string, int) {
	for i, r := range rows {
		for _, c := range Required[kind] {
			if _, ok := r.Get(c); !ok {
				return c, i + 1
			}
		}
	}
	return "", 0
}

// Write builds a DATA_DS document: parameters first, then one G_1 per row.
func Write(params []Field, rows []Row) []byte {
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<DATA_DS>\n")
	for _, p := range params {
		fmt.Fprintf(&b, "  <%s>%s</%s>\n", p.Name, esc(p.Value), p.Name)
	}
	for _, r := range rows {
		b.WriteString("  <G_1>\n")
		for _, f := range r {
			fmt.Fprintf(&b, "    <%s>%s</%s>\n", f.Name, esc(f.Value), f.Name)
		}
		b.WriteString("  </G_1>\n")
	}
	b.WriteString("</DATA_DS>\n")
	return b.Bytes()
}

func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
