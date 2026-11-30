package flows

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tracto/sis-service/internal/cfg"
	"tracto/sis-service/internal/fusion"
	"tracto/sis-service/internal/recon"
	"tracto/sis-service/internal/store"
	"tracto/sis-service/internal/xl"
)

var (
	outstandingNumeric = map[string]bool{"BAL_FUNC_AMT": true, "INVOICE_AMOUNT": true}
	unappliedNumeric   = map[string]bool{"ENTERED_AMOUNT": true, "UNAPPLIED_AMOUNT": true}
)

type carunCounts struct {
	Deposits, Receipts, Allocated, NotAllocated, Applied, NotApplied, DepositsNoAdvice int
}

// CARun is flow 5: download the open invoices and unapplied receipts, match the advices to the bank
// statement and the invoices, post the receipts and write the reports.
func (e *Env) CARun(ctx context.Context, b *store.Batch, req Request) {
	c, err := e.Config(ctx)
	if err != nil {
		b.Finish(store.Failed, map[string]any{"error": "CONFIG_UNREADABLE: " + err.Error()})
		return
	}
	ents, err := c.Select(req.Entities)
	if err != nil {
		b.Finish(store.Failed, map[string]any{"error": err.Error()})
		return
	}
	fc, err := e.fusionFor(req)
	if err != nil {
		b.Finish(store.Failed, map[string]any{"error": err.Error()})
		return
	}
	day, _ := e.Day(req)
	for _, ent := range ents {
		b.SetItem(ent.Name, store.Pending, "", nil)
	}
	var tot carunCounts
	rows := [][]string{{"Entity", "Bank transactions", "Receipts created", "Advices allocated", "Advices not allocated", "Invoices applied", "Invoices not applied", "Deposits without advice", "Status"}}
	var attach []string
	failed := 0
	for _, ent := range ents {
		b.SetItem(ent.Name, store.Running, "", nil)
		n, files, reason := e.caEntity(ctx, fc, c, ent, day)
		attach = append(attach, files...)
		status := store.Done
		if reason != "" {
			status = store.Failed
			failed++
		}
		b.SetItem(ent.Name, status, reason, map[string]any{"bankTransactions": n.Deposits, "receiptsCreated": n.Receipts,
			"advicesAllocated": n.Allocated, "advicesNotAllocated": n.NotAllocated, "invoicesApplied": n.Applied,
			"invoicesNotApplied": n.NotApplied, "depositsWithoutAdvice": n.DepositsNoAdvice})
		tot.Deposits += n.Deposits
		tot.Receipts += n.Receipts
		tot.Allocated += n.Allocated
		tot.NotAllocated += n.NotAllocated
		tot.Applied += n.Applied
		tot.NotApplied += n.NotApplied
		tot.DepositsNoAdvice += n.DepositsNoAdvice
		rows = append(rows, []string{ent.Name, fmt.Sprint(n.Deposits), fmt.Sprint(n.Receipts), fmt.Sprint(n.Allocated), fmt.Sprint(n.NotAllocated),
			fmt.Sprint(n.Applied), fmt.Sprint(n.NotApplied), fmt.Sprint(n.DepositsNoAdvice), status + " " + reason})
	}
	exceptions := tot.NotAllocated + tot.NotApplied + tot.DepositsNoAdvice
	outcome := "completed"
	if failed > 0 {
		outcome = "FAILED for some entities"
	} else if exceptions > 0 {
		outcome = "completed with exceptions"
	}
	subject := fmt.Sprintf("SIS collection accounting run %s: %s", Folder(day), outcome)
	mailErr := e.SendReport(ctx, req.Credentials, ents, c.Receivers(), subject, table(rows), attach)
	res := map[string]any{"outcome": outcome, "bankTransactions": tot.Deposits, "receiptsCreated": tot.Receipts,
		"advicesAllocated": tot.Allocated, "advicesNotAllocated": tot.NotAllocated, "invoicesApplied": tot.Applied,
		"invoicesNotApplied": tot.NotApplied, "depositsWithoutAdvice": tot.DepositsNoAdvice, "reportMailSent": mailErr == nil}
	if mailErr != nil {
		res["reportMailError"] = mailErr.Error()
	}
	status := store.Done
	if failed > 0 {
		status = store.Failed
	}
	b.Finish(status, res)
}

func (e *Env) caEntity(ctx context.Context, fc *fusion.Client, c *cfg.Config, ent cfg.Entity, day time.Time) (carunCounts, []string, string) {
	var n carunCounts
	stDir := e.P("Bank Statement", Folder(day), ent.Name)
	stPath := filepath.Join(stDir, "bank_statements_downloaded.xlsx")
	if _, err := os.Stat(stPath); err != nil {
		return n, nil, "STATEMENT_MISSING: the bank statement of the day has not been downloaded"
	}
	hand := e.HandoffPath(day, ent.Name)
	if _, err := os.Stat(hand); err != nil {
		return n, nil, "HANDOFF_MISSING: no Extracted payment advices.xlsx for the day"
	}

	date := day.Format("2006-01-02")
	outRaw, err := fc.Report(ctx, "outstanding", url.Values{"entity": {ent.Name}, "asOf": {date}})
	if err != nil {
		return n, nil, err.Error()
	}
	outRows, err := fusion.Parse(outRaw)
	if err != nil {
		return n, nil, err.Error()
	}
	if err := e.saveReport(e.P("Outstanding Statement", Folder(day), ent.Name), "outstanding_report.xml", "outstanding.xlsx", outRaw, outRows, ent.Name, outstandingNumeric); err != nil {
		return n, nil, err.Error()
	}
	unRaw, err := fc.Report(ctx, "unapplied", url.Values{"entity": {ent.Name}, "date": {date}})
	if err != nil {
		return n, nil, err.Error()
	}
	unRows, err := fusion.Parse(unRaw)
	if err != nil {
		return n, nil, err.Error()
	}
	if err := e.saveReport(e.P("Unapplied Statement", Folder(day), ent.Name), "unapplied.xml", "unapplied.xlsx", unRaw, unRows, ent.Name, unappliedNumeric); err != nil {
		return n, nil, err.Error()
	}

	_, stRows, err := xl.ReadFirst(stPath, "")
	if err != nil {
		return n, nil, "STATEMENT_UNREADABLE: " + err.Error()
	}
	_, advRows, err := xl.ReadFirst(hand, "")
	if err != nil {
		return n, nil, "HANDOFF_UNREADABLE: " + err.Error()
	}

	aliases := c.Aliases(ent.Name)
	deposits, advices, invoices := buildInputs(stRows, advRows, outRows.Rows)
	res := recon.Run(deposits, advices, invoices, recon.Options{Tolerance: c.Float("MatchTolerance", 0), Aliases: aliases})

	// Receipts: one per matched deposit, numbered in statement order; a number posted before is not posted again.
	posted := 0
	for i := range res.Matches {
		m := &res.Matches[i]
		m.Receipt = fmt.Sprintf("%s Receipt %s %d", ent.Name, day.Format("02-01-2006"), i+1)
		var apps []map[string]any
		for _, a := range m.Applications {
			apps = append(apps, map[string]any{"invoice": a.Invoice, "amount": a.Amount})
		}
		customer := m.Advices[0].Customer
		_, perr := fc.PostReceipt(ctx, map[string]any{"number": m.Receipt, "date": date, "entity": ent.Name, "customer": customer,
			"amount": m.Deposit.Amount, "utr": m.Advices[0].UTR, "bankAccount": m.Deposit.BankAccount, "applications": apps})
		if perr != nil {
			return n, nil, "RECEIPT_NOT_POSTED: " + perr.Error()
		}
		posted++
	}

	files, err := e.writeRecon(ent, day, stRows, res, aliases)
	if err != nil {
		return n, nil, "REPORT_NOT_WRITTEN: " + err.Error()
	}
	n.Deposits = countDeposits(stRows)
	n.Receipts = posted
	for _, m := range res.Matches {
		n.Allocated += len(m.Advices)
		for _, a := range m.Applications {
			if a.Applied {
				n.Applied++
			}
		}
	}
	n.NotAllocated = len(res.AdvicesNotAlloc)
	n.NotApplied = len(res.InvoicesNotApplied)
	n.DepositsNoAdvice = len(res.DepositsNoAdvice)
	return n, files, ""
}

func (e *Env) saveReport(dir, xmlName, xlsxName string, raw []byte, rows *fusion.Rows, entity string, numeric map[string]bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, xmlName), raw, 0o644); err != nil {
		return err
	}
	return writeReportWorkbook(filepath.Join(dir, xlsxName), rows, entity, e.Now(), numeric)
}

func countDeposits(st []xl.Row) int {
	n := 0
	for _, r := range st {
		if atof(r["DEPOSIT"]) > 0 {
			n++
		}
	}
	return n
}

func buildInputs(st, adv []xl.Row, out []map[string]string) ([]recon.Deposit, []recon.Advice, []recon.Invoice) {
	var deposits []recon.Deposit
	for _, r := range st {
		amt := atof(r["DEPOSIT"])
		if amt <= 0 {
			continue
		}
		deposits = append(deposits, recon.Deposit{
			Key:    fmt.Sprintf("%s|%08.0f", r["STATEMENT_NUMBER"], atof(r["LINE_NUMBER"])),
			Amount: amt, BankAccount: r["BANK_ACCOUNT_NAME"], Row: r,
			Reference: strings.TrimSpace(r["CUSTOMER_REFERENCE"] + " " + r["STRUCTURED_PAYMENT_REFERENCE"] + " " + r["ACCOUNT_SERVICER_REF"]),
			Info:      strings.TrimSpace(r["ADDITIONAL_ENTRY_INFO"] + " " + r["RECONCILIATION_REFERENCE"]),
		})
	}
	byFile := map[string]*recon.Advice{}
	var order []string
	for _, r := range adv {
		f := r["File name"]
		a, ok := byFile[f]
		if !ok {
			a = &recon.Advice{File: f, Customer: r["CustomerName"], UTR: r["UTR / TransactionReferenceNumber"], Total: atof(r["TotalCreditedAmount"])}
			byFile[f] = a
			order = append(order, f)
		}
		net := atof(r["NetAmount"])
		if net == 0 {
			net = atof(r["InvoiceAmount"])
		}
		a.Lines = append(a.Lines, recon.Line{Invoice: r["InvoiceNumber"], Amount: net})
	}
	var advices []recon.Advice
	for _, f := range order {
		advices = append(advices, *byFile[f])
	}
	var invoices []recon.Invoice
	for _, r := range out {
		invoices = append(invoices, recon.Invoice{Number: r["INVOICE_NUMBER"], Party: r["PARTY_NAME"], Balance: atof(r["BAL_FUNC_AMT"]), TrxID: r["CUSTOMER_TRX_ID"]})
	}
	return deposits, advices, invoices
}

func yn(b bool) string {
	if b {
		return "Y"
	}
	return "N"
}

// writeRecon writes BankStatement_Report.xlsx and FinalReconcilReport.xlsx and returns their paths.
func (e *Env) writeRecon(ent cfg.Entity, day time.Time, st []xl.Row, res recon.Result, aliases map[string][]string) ([]string, error) {
	dir := e.P("Reports", Folder(day), ent.Name)
	matchOf := map[string]*recon.Match{}
	for i := range res.Matches {
		m := &res.Matches[i]
		matchOf[fmt.Sprintf("%s|%08.0f", m.Deposit.Row["STATEMENT_NUMBER"], atof(m.Deposit.Row["LINE_NUMBER"]))] = m
	}

	bsHeaders := []string{"VALUE_DATE", "ADDITIONAL_ENTRY_INFO", "DEPOSIT", "LEGAL_ENTITY", "BANK_ACCOUNT_NAME", "BANK_ACCOUNT_NUM",
		"IS_MATCHED", "RECEIPT_CREATED", "MATCHED_INVOICE", "UTR_NUMBER", "CUSTOMER_NAME", "CUSTOMER_ALIAS", "CUSTOMER_ACCOUNT_NUMBER"}
	var bs, details []xl.Row
	for _, r := range st {
		row := xl.Row{"VALUE_DATE": r["VALUE_DATE"], "ADDITIONAL_ENTRY_INFO": r["ADDITIONAL_ENTRY_INFO"], "DEPOSIT": r["DEPOSIT"],
			"LEGAL_ENTITY": r["LEGAL_ENTITY"], "BANK_ACCOUNT_NAME": r["BANK_ACCOUNT_NAME"], "BANK_ACCOUNT_NUM": r["BANK_ACCOUNT_NUM"], "IS_MATCHED": "N", "RECEIPT_CREATED": "N"}
		if m, ok := matchOf[fmt.Sprintf("%s|%08.0f", r["STATEMENT_NUMBER"], atof(r["LINE_NUMBER"]))]; ok && atof(r["DEPOSIT"]) > 0 {
			var invs, utrs []string
			for _, a := range m.Applications {
				if a.Applied {
					invs = append(invs, a.Invoice)
				}
			}
			for _, a := range m.Advices {
				utrs = append(utrs, a.UTR)
			}
			row["IS_MATCHED"], row["RECEIPT_CREATED"] = "Y", "Y"
			row["MATCHED_INVOICE"], row["UTR_NUMBER"] = strings.Join(invs, ", "), strings.Join(utrs, ", ")
			row["CUSTOMER_NAME"] = m.Advices[0].Customer
			if al := aliases[m.Advices[0].Customer]; len(al) > 1 {
				row["CUSTOMER_ALIAS"] = al[1]
			}
		}
		bs = append(bs, row)
	}

	detHeaders := []string{"STATEMENT_LINE", "VALUE_DATE", "DEPOSIT", "IS_3_WAY_MATCHED", "PAYMENT_ADVICE_STATUS", "IS_INVOICE_POSTED", "RECEIPT_NUMBER", "UTR_NUMBER", "CUSTOMER_NAME", "MATCHED_BY"}
	for _, m := range res.Matches {
		all := true
		var utrs []string
		for _, a := range m.Applications {
			all = all && a.Applied
		}
		for _, a := range m.Advices {
			utrs = append(utrs, a.UTR)
		}
		details = append(details, xl.Row{"STATEMENT_LINE": m.Deposit.Key, "VALUE_DATE": m.Deposit.Row["VALUE_DATE"], "DEPOSIT": fmt.Sprintf("%.2f", m.Deposit.Amount),
			"IS_3_WAY_MATCHED": yn(all), "PAYMENT_ADVICE_STATUS": "Allocated", "IS_INVOICE_POSTED": yn(all), "RECEIPT_NUMBER": m.Receipt,
			"UTR_NUMBER": strings.Join(utrs, ", "), "CUSTOMER_NAME": m.Advices[0].Customer, "MATCHED_BY": m.By})
	}
	for _, d := range res.DepositsNoAdvice {
		details = append(details, xl.Row{"STATEMENT_LINE": d.Key, "VALUE_DATE": d.Row["VALUE_DATE"], "DEPOSIT": fmt.Sprintf("%.2f", d.Amount),
			"IS_3_WAY_MATCHED": "N", "PAYMENT_ADVICE_STATUS": "No advice", "IS_INVOICE_POSTED": "N"})
	}

	var applied, notApplied, noReceipt, notAlloc []xl.Row
	for _, m := range res.Matches {
		for _, a := range m.Applications {
			row := xl.Row{"RECEIPT_NUMBER": m.Receipt, "INVOICE_NUMBER": a.Invoice, "AMOUNT": fmt.Sprintf("%.2f", a.Amount), "ADVICE_FILE": a.Advice}
			if a.Applied {
				applied = append(applied, row)
			} else {
				row["REASON"] = a.Reason
				notApplied = append(notApplied, row)
			}
		}
	}
	for _, d := range res.DepositsNoAdvice {
		noReceipt = append(noReceipt, xl.Row{"STATEMENT_LINE": d.Key, "DEPOSIT": fmt.Sprintf("%.2f", d.Amount), "ADDITIONAL_ENTRY_INFO": d.Info, "REASON": "NO_PAYMENT_ADVICE"})
	}
	for _, a := range res.AdvicesNotAlloc {
		notAlloc = append(notAlloc, xl.Row{"ADVICE_FILE": a.File, "CUSTOMER_NAME": a.Customer, "UTR_NUMBER": a.UTR, "AMOUNT": fmt.Sprintf("%.2f", a.Total), "REASON": "NO_MATCHING_DEPOSIT"})
	}

	deposits := countDeposits(st)
	allocated, nApplied := 0, len(applied)
	for _, m := range res.Matches {
		allocated += len(m.Advices)
	}
	totalAdv := allocated + len(res.AdvicesNotAlloc)
	totalInv := len(applied) + len(notApplied)
	pct := func(a, b int) string {
		if b == 0 {
			return "0%"
		}
		return fmt.Sprintf("%.0f%%", 100*float64(a)/float64(b))
	}
	kpi := []xl.Row{
		{"Metric": "Bank transactions (deposits)", "Count": fmt.Sprint(deposits), "Percent": "100%"},
		{"Metric": "Receipts created", "Count": fmt.Sprint(len(res.Matches)), "Percent": pct(len(res.Matches), deposits)},
		{"Metric": "Payment advices allocated", "Count": fmt.Sprint(allocated), "Percent": pct(allocated, totalAdv)},
		{"Metric": "Invoices applied", "Count": fmt.Sprint(nApplied), "Percent": pct(nApplied, totalInv)},
	}
	sort.SliceStable(details, func(i, j int) bool { return details[i]["STATEMENT_LINE"] < details[j]["STATEMENT_LINE"] })

	bsPath := filepath.Join(dir, "BankStatement_Report.xlsx")
	if err := xl.Write(bsPath, xl.Options{Numeric: map[string]bool{"DEPOSIT": true}}, xl.Sheet{Name: "BankStatement", Headers: bsHeaders, Rows: bs}); err != nil {
		return nil, err
	}
	finalPath := filepath.Join(dir, "FinalReconcilReport.xlsx")
	num := xl.Options{Numeric: map[string]bool{"DEPOSIT": true, "AMOUNT": true, "Count": true}}
	err := xl.Write(finalPath, num,
		xl.Sheet{Name: "KPI_Dashboard", Headers: []string{"Metric", "Count", "Percent"}, Rows: kpi},
		xl.Sheet{Name: "Transaction_Details", Headers: detHeaders, Rows: details},
		xl.Sheet{Name: "Receipt_Applied", Headers: []string{"RECEIPT_NUMBER", "INVOICE_NUMBER", "AMOUNT", "ADVICE_FILE"}, Rows: applied},
		xl.Sheet{Name: "Receipt_Not_Created", Headers: []string{"STATEMENT_LINE", "DEPOSIT", "ADDITIONAL_ENTRY_INFO", "REASON"}, Rows: noReceipt},
		xl.Sheet{Name: "PA_Not_Allocated", Headers: []string{"ADVICE_FILE", "CUSTOMER_NAME", "UTR_NUMBER", "AMOUNT", "REASON"}, Rows: notAlloc},
		xl.Sheet{Name: "Invoice_Not_Applied", Headers: []string{"RECEIPT_NUMBER", "INVOICE_NUMBER", "AMOUNT", "ADVICE_FILE", "REASON"}, Rows: notApplied},
	)
	if err != nil {
		return nil, err
	}
	return []string{bsPath, finalPath}, nil
}
