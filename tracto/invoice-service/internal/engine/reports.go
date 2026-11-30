package engine

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tracto/invoice-service/internal/sheets"
	"tracto/invoice-service/internal/store"
)

// Activities named in the exception report.
const (
	ActDownloadReport = "Download report"
	ActValidateReport = "Validate report"
)

// reportsRequest runs invoice-report-child once per row of the Reports sheet.
func (e *Engine) reportsRequest(ctx context.Context, r *store.Run) (*sheets.ProcessRequest, error) {
	return &sheets.ProcessRequest{
		Source: batchSource(r, "Reports"),
		Child:  sheets.Child{ArtifactID: "invoice-report-child", Version: "latest"},
		Params: map[string]string{
			"companyCode": "Company code", "customerCode": "Customer code",
			"billingFrom": "Billing from", "billingTo": "Billing to", "runFolder": "Run folder",
		},
		Outputs:        map[string]string{"list.path": "List path"},
		StatusColumn:   "Status",
		MessageColumn:  "Result",
		SuccessMessage: "List downloaded",
		TimeoutSeconds: 180,
	}, nil
}

// listedInvoice is one valid line of a downloaded invoice list.
type listedInvoice struct {
	Invoice, Company, Customer, Client string
}

// reportsFinish validates every downloaded list and writes the run's invoices: one row each in
// the Invoices sheet and in the database. Blank and duplicate invoice numbers are exceptions.
func (e *Engine) reportsFinish(ctx context.Context, r *store.Run, _ sheets.BatchStatus) (string, error) {
	rows, err := e.Sheets.Rows(ctx, batchSource(r, "Reports"))
	if err != nil {
		return "", fmt.Errorf("reading the Reports sheet: %w", err)
	}
	reports, err := e.Store.Reports(ctx, r.ID)
	if err != nil {
		return "", err
	}
	byRow := map[int]sheets.Row{}
	for _, row := range rows {
		byRow[row.Number] = row
	}

	var listed []listedInvoice
	seen := map[string]string{} // invoice -> where it was first seen
	for _, rep := range reports {
		row := byRow[rep.SheetRow]
		rep.Status, rep.ListPath = row.Values["Status"], row.Values["List path"]
		label := fmt.Sprintf("company %s", rep.CompanyCode)
		if rep.Status != "Done" || rep.ListPath == "" {
			msg := strings.TrimSpace(row.Values["Result"])
			if msg == "" {
				msg = "the report was not downloaded"
			}
			rep.Status, rep.Error = "Failed", msg
			e.exception(ctx, r.ID, "", ActDownloadReport, fmt.Sprintf("Report for %s: %s", label, msg))
			if err := e.Store.SaveReport(ctx, rep); err != nil {
				return "", err
			}
			continue
		}
		lines, problems, err := readList(rep.ListPath)
		if err != nil {
			rep.Status, rep.Error = "Failed", err.Error()
			e.exception(ctx, r.ID, "", ActValidateReport, fmt.Sprintf("Report for %s: %v", label, err))
			if err := e.Store.SaveReport(ctx, rep); err != nil {
				return "", err
			}
			continue
		}
		for _, p := range problems {
			e.exception(ctx, r.ID, "", ActValidateReport, fmt.Sprintf("Report for %s: %s", label, p))
		}
		count := 0
		for _, l := range lines {
			where := fmt.Sprintf("line %d of %s", l.line, filepath.Base(rep.ListPath))
			if first, dup := seen[l.inv.Invoice]; dup {
				e.exception(ctx, r.ID, l.inv.Invoice, ActValidateReport,
					fmt.Sprintf("Duplicate invoice %s on %s (also on %s); kept once", l.inv.Invoice, where, first))
				continue
			}
			seen[l.inv.Invoice] = where
			listed = append(listed, l.inv)
			count++
		}
		if count == 0 && len(problems) == 0 {
			e.exception(ctx, r.ID, "", ActValidateReport, fmt.Sprintf("Report for %s lists no invoices", label))
		}
		rep.Status, rep.InvoiceCount, rep.Error = "Valid", count, ""
		if err := e.Store.SaveReport(ctx, rep); err != nil {
			return "", err
		}
	}

	folder := filepath.ToSlash(r.RunFolder)
	var updates []sheets.RowUpdate
	for i, inv := range listed {
		row := i + 2
		updates = append(updates, sheets.RowUpdate{Row: row, Values: map[string]string{
			"Invoice": inv.Invoice, "Company code": inv.Company, "Customer code": inv.Customer,
			"Client": inv.Client, "Run folder": folder,
		}})
		if err := e.Store.SaveInvoice(ctx, store.Invoice{RunID: r.ID, Invoice: inv.Invoice, CompanyCode: inv.Company,
			CustomerCode: inv.Customer, Client: inv.Client, SheetRow: row, Status: "Listed"}); err != nil {
			return "", err
		}
	}
	if err := e.Sheets.Update(ctx, batchSource(r, "Invoices"), updates); err != nil {
		return "", fmt.Errorf("writing the Invoices sheet: %w", err)
	}
	e.Log.Printf("%s: %d invoice(s) listed from %d report(s)", r.ID, len(listed), len(reports))
	return PhaseInvoices, nil
}

type listLine struct {
	line int
	inv  listedInvoice
}

// readList reads a downloaded invoice list (CSV). It returns the lines with an invoice number,
// and a problem per line with a blank one. A missing, empty or headless file is an error.
func readList(path string) ([]listLine, []string, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("report file %s is missing", filepath.Base(path))
	}
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	cr := csv.NewReader(f)
	cr.FieldsPerRecord = -1
	header, err := cr.Read()
	if err == io.EOF {
		return nil, nil, fmt.Errorf("report file %s is empty", filepath.Base(path))
	}
	if err != nil {
		return nil, nil, fmt.Errorf("report file %s cannot be read: %v", filepath.Base(path), err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.TrimSpace(strings.TrimPrefix(h, string(rune(0xFEFF))))] = i
	}
	if _, ok := col["Invoice"]; !ok {
		return nil, nil, fmt.Errorf("report file %s has no Invoice column", filepath.Base(path))
	}
	get := func(rec []string, name string) string {
		if i, ok := col[name]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	var lines []listLine
	var problems []string
	for n := 2; ; n++ {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("report file %s line %d: %v", filepath.Base(path), n, err)
		}
		inv := listedInvoice{Invoice: get(rec, "Invoice"), Company: get(rec, "Company code"),
			Customer: get(rec, "Customer code"), Client: get(rec, "Client")}
		if inv.Invoice == "" {
			problems = append(problems, fmt.Sprintf("blank invoice number on line %d", n))
			continue
		}
		lines = append(lines, listLine{line: n, inv: inv})
	}
	return lines, problems, nil
}
