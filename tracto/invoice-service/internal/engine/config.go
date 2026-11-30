package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"tracto/invoice-service/internal/sheets"
	"tracto/invoice-service/internal/store"
	"tracto/invoice-service/internal/xlsx"
)

// Settings names in the Settings sheet.
const (
	SettingReviewer   = "Reviewer email"
	SettingTeam       = "Internal team email"
	SettingWorkFolder = "Work folder"
	SettingSubject    = "Mail subject template"
	SettingBody       = "Mail body template"
)

type reportRow struct {
	Company, Customer, From, To string
}

type runConfig struct {
	WorkFolder string
	Settings   map[string]string
	Mapping    []map[string]string
	Reports    []reportRow
}

// readConfig reads the three sheets of the configuration workbook through the sheet service.
func (e *Engine) readConfig(ctx context.Context, path string) (runConfig, error) {
	read := func(sheet string) ([]sheets.Row, error) {
		rows, err := e.Sheets.Rows(ctx, sheets.Source{Path: path, Sheet: sheet})
		if err != nil {
			if se, ok := errors.AsType[*sheets.Error](err); ok {
				// The sheet service answered: the workbook or the sheet is missing or unreadable.
				return nil, refuse(http.StatusBadRequest, "CONFIG_INVALID", "%s of %s cannot be read: %s", sheet, path, sheetMessage(se.Body))
			}
			return nil, refuse(http.StatusBadGateway, "SHEET_SERVICE_UNREACHABLE", "reading %s: %v", sheet, err)
		}
		return rows, nil
	}
	var cfg runConfig

	settings, err := read("Settings")
	if err != nil {
		return cfg, err
	}
	cfg.Settings = map[string]string{}
	for _, r := range settings {
		if n := strings.TrimSpace(r.Values["Name"]); n != "" {
			cfg.Settings[n] = strings.TrimSpace(r.Values["Value"])
		}
	}
	cfg.WorkFolder = filepath.Clean(cfg.Settings[SettingWorkFolder])
	if cfg.Settings[SettingWorkFolder] == "" {
		return cfg, refuse(http.StatusBadRequest, "CONFIG_INVALID", "Settings: %s is empty", SettingWorkFolder)
	}
	for _, k := range []string{SettingReviewer, SettingTeam, SettingSubject, SettingBody} {
		if cfg.Settings[k] == "" {
			return cfg, refuse(http.StatusBadRequest, "CONFIG_INVALID", "Settings: %s is empty", k)
		}
	}

	runs, err := read("Report_Runs")
	if err != nil {
		return cfg, err
	}
	for _, r := range runs {
		v := r.Values
		if !yes(v["Active"]) {
			continue
		}
		company := strings.TrimSpace(v["Company code"])
		if company == "" {
			return cfg, refuse(http.StatusBadRequest, "CONFIG_INVALID", "Report_Runs row %d: Company code is empty", r.Number)
		}
		rep := reportRow{Company: company, Customer: strings.TrimSpace(v["Customer code"]),
			From: strings.TrimSpace(v["Billing from"]), To: strings.TrimSpace(v["Billing to"])}
		for _, d := range []string{rep.From, rep.To} {
			if d != "" {
				if _, err := time.Parse("2006-01-02", d); err != nil {
					return cfg, refuse(http.StatusBadRequest, "CONFIG_INVALID", "Report_Runs row %d: %q is not a yyyy-mm-dd date", r.Number, d)
				}
			}
		}
		cfg.Reports = append(cfg.Reports, rep)
	}
	if len(cfg.Reports) == 0 {
		return cfg, refuse(http.StatusBadRequest, "CONFIG_INVALID", "Report_Runs has no row with Active = Yes")
	}

	mapping, err := read("Customer_Mapping")
	if err != nil {
		return cfg, err
	}
	for _, r := range mapping {
		cfg.Mapping = append(cfg.Mapping, r.Values)
	}
	return cfg, nil
}

func yes(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "yes", "y", "true", "1":
		return true
	}
	return false
}

// reports turns the active rows into the run's reports: a blank customer becomes "*" (all
// customers) and blank dates the previous calendar month.
func (c runConfig) reports(runID string, now time.Time) []store.Report {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -1, 0)
	last := first.AddDate(0, 1, -1)
	var out []store.Report
	for i, r := range c.Reports {
		rep := store.Report{RunID: runID, SheetRow: i + 2, CompanyCode: r.Company, CustomerCode: r.Customer,
			BillingFrom: r.From, BillingTo: r.To}
		if rep.CustomerCode == "" {
			rep.CustomerCode = "*"
		}
		if rep.BillingFrom == "" {
			rep.BillingFrom = first.Format("2006-01-02")
		}
		if rep.BillingTo == "" {
			rep.BillingTo = last.Format("2006-01-02")
		}
		out = append(out, rep)
	}
	return out
}

var (
	reportsHeader  = []string{"Company code", "Customer code", "Billing from", "Billing to", "Run folder", "Status", "Result", "List path"}
	invoicesHeader = []string{"Invoice", "Company code", "Customer code", "Client", "Run folder", "Status", "Result", "Timesheet", "Annexure", "Draft", "Final"}
)

// writeBatchWorkbook creates the run's batch workbook with the Reports rows filled in and an empty
// Invoices sheet.
func writeBatchWorkbook(r store.Run, reports []store.Report) error {
	folder := filepath.ToSlash(r.RunFolder)
	var rows [][]string
	for _, rep := range reports {
		rows = append(rows, []string{rep.CompanyCode, rep.CustomerCode, rep.BillingFrom, rep.BillingTo, folder, "", "", ""})
	}
	return xlsx.Write(filepath.Join(r.RunFolder, "invoice-batch.xlsx"), []xlsx.Sheet{
		{Name: "Reports", Header: reportsHeader, Rows: rows, Widths: []float64{14, 15, 13, 13, 46, 10, 40, 70}},
		{Name: "Invoices", Header: invoicesHeader, Widths: []float64{12, 14, 15, 22, 46, 10, 40, 60, 60, 60, 60}},
	})
}

// sheetMessage takes the message out of a sheet-service error body ({"error":"..."}).
func sheetMessage(body string) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(body), &e) == nil && e.Error != "" {
		return e.Error
	}
	return strings.TrimSpace(body)
}
