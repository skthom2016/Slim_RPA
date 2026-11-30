// Package demogen builds every generated demo artifact from the scenario: Fusion XML, PDFs, mail pack,
// configuration workbooks and the expected results.
package demogen

import (
	"fmt"
	"time"

	"tracto/sis-mock/internal/fusionxml"
	"tracto/sis-mock/internal/scenario"
)

const dateLayout = "2006-01-02"

func money(f float64) string { return fmt.Sprintf("%.2f", f) }

func addDays(d string, n int) string {
	t, err := time.Parse(dateLayout, d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, n).Format(dateLayout)
}

// PreviousDay is the day before the scenario date; the statements cover it.
func PreviousDay(sc *scenario.Scenario) string { return addDays(sc.Date, -1) }

func row(cols []string, vals map[string]string) fusionxml.Row {
	r := make(fusionxml.Row, 0, len(cols))
	for _, c := range cols {
		r = append(r, fusionxml.Field{Name: c, Value: vals[c]})
	}
	return r
}

// Statement builds the bank statement XML of one entity: the deposits of the scenario plus payments
// that belong to no advice, with the period set to the previous day.
func Statement(sc *scenario.Scenario, entity string) []byte {
	e := sc.EntityByName(entity)
	prev := PreviousDay(sc)
	var rows []fusionxml.Row
	for ai, acc := range e.BankAccounts {
		type line struct {
			date, ref, info  string
			deposit, payment float64
		}
		var lines []line
		for _, d := range sc.Deposits {
			if d.Entity == entity && d.BankAccount == acc.Name {
				lines = append(lines, line{d.ValueDate, d.Reference, d.Info, d.Amount, 0})
			}
		}
		for _, x := range sc.StatementExtras {
			if x.Entity == entity && x.BankAccount == acc.Name {
				lines = append(lines, line{x.ValueDate, "", x.Info, 0, x.Amount})
			}
		}
		if len(lines) == 0 {
			continue
		}
		opening := 1000000.00 + 250000.00*float64(ai)
		closing := opening
		for _, l := range lines {
			closing += l.deposit - l.payment
		}
		stmt := fmt.Sprintf("STMT-%s-%02d-%s", entity, ai+1, prev[0:4]+prev[5:7]+prev[8:10])
		for i, l := range lines {
			code, typ := "Credit transfer", "CREDIT"
			dep, pay := money(l.deposit), ""
			if l.payment > 0 {
				code, typ = "Debit transfer", "DEBIT"
				dep, pay = "", money(l.payment)
			}
			rows = append(rows, row(fusionxml.StatementColumns, map[string]string{
				"STATEMENT_NUMBER": stmt, "LINE_NUMBER": fmt.Sprint(i + 1), "TXN_DATE": l.date, "VALUE_DATE": l.date,
				"TRANSACTION_CODE_DESC": code, "TRANSACTION_TYPE": typ, "ACCOUNT_SERVICER_REF": l.ref,
				"CUSTOMER_REFERENCE": "NONREF", "CLEARING_SYSTEM_REF": fmt.Sprintf("CLR%02d%04d", ai+1, i+1),
				"STRUCTURED_PAYMENT_REFERENCE": "", "ADDITIONAL_ENTRY_INFO": l.info, "RECONCILIATION_REFERENCE": l.ref,
				"DEPOSIT": dep, "PAYMENT": pay, "LEGAL_ENTITY": e.LegalEntity, "BANK_ACCOUNT_NAME": acc.Name,
				"BANK_ACCOUNT_NUM": acc.Number, "PERIOD_START_DATE": prev, "PERIOD_TO_DATE": prev,
				"OPENING_BALANCE": money(opening), "CLOSING_BALANCE": money(closing),
			}))
		}
	}
	return fusionxml.Write(nil, rows)
}

// Outstanding builds the open invoices of one entity.
func Outstanding(sc *scenario.Scenario, entity string) []byte {
	e := sc.EntityByName(entity)
	var rows []fusionxml.Row
	n := 0
	for _, inv := range sc.Invoices {
		if inv.Entity != entity {
			continue
		}
		n++
		rows = append(rows, row(fusionxml.OutstandingColumns, map[string]string{
			"ORGANIZATION_ID": e.OrgID, "PARTY_NAME": inv.Customer, "BAL_FUNC_AMT": money(inv.Balance),
			"INVOICE_NUMBER": inv.Number, "DUE_DATE": addDays(inv.Date, 30), "INVOICE_AMOUNT": money(inv.Amount),
			"CUSTOMER_NUMBER": sc.CustomerNumber(entity, inv.Customer), "REC_ACCOUNT": "11001.000.000",
			"CUSTOMER_TRX_ID": fmt.Sprint(700000 + n), "PAYMENT_SCHEDULE_ID": fmt.Sprint(800000 + n), "INVOICE_DATE": inv.Date,
		}))
	}
	params := []fusionxml.Field{{Name: "P_ORG_ID", Value: e.OrgID}, {Name: "P_AS_OF_DATE", Value: sc.Date}}
	return fusionxml.Write(params, rows)
}

// UnappliedReport builds the unapplied receipts of one entity.
func UnappliedReport(sc *scenario.Scenario, entity string) []byte {
	e := sc.EntityByName(entity)
	var rows []fusionxml.Row
	n := 0
	for _, u := range sc.Unapplied {
		if u.Entity != entity {
			continue
		}
		n++
		num := ""
		if a := e.Account(u.BankAccount); a != nil {
			num = a.Number
		}
		rows = append(rows, row(fusionxml.UnappliedColumns, map[string]string{
			"RECEIPT_NUMBER": u.Number, "RECEIPT_DATE": u.Date, "CURRENCY_CODE": e.Currency,
			"CASH_RECEIPT_ID": fmt.Sprint(900000 + n), "ENTERED_AMOUNT": money(u.Amount), "UNAPPLIED_AMOUNT": money(u.Amount),
			"LEGAL_ENTITY": e.LegalEntity, "BANK_NAME": e.BankName, "BANK_ACCOUNT_NUM": num,
			"INSTRUMENT_UTR_NUMBER": u.UTR, "ACCOUNTING_DATE": u.Date, "CUSTOMER_NUMBER": sc.CustomerNumber(entity, u.Customer),
			"CUSTOMER_NAME": u.Customer, "TYPE": "STANDARD", "COA": "DEMO.01.000.000",
		}))
	}
	return fusionxml.Write([]fusionxml.Field{{Name: "P_LEGAL_ENTITY", Value: e.LegalEntity}}, rows)
}
