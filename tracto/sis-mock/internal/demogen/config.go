package demogen

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/xuri/excelize/v2"

	"tracto/sis-mock/internal/scenario"
)

func writeBook(path, sheet string, header []string, rows [][]any) error {
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	hdr := make([]any, len(header))
	for i, h := range header {
		hdr[i] = h
	}
	if err := f.SetSheetRow(sheet, "A1", &hdr); err != nil {
		return err
	}
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		r := r
		if err := f.SetSheetRow(sheet, cell, &r); err != nil {
			return err
		}
	}
	return f.SaveAs(path)
}

// WriteConfig writes the configuration workbooks of the demo entities into dir.
func WriteConfig(sc *scenario.Scenario, dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var written []string
	put := func(name, sheet string, header []string, rows [][]any) error {
		p := filepath.Join(dir, name)
		if err := writeBook(p, sheet, header, rows); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		written = append(written, p)
		return nil
	}

	var bank [][]any
	var ents [][]any
	for _, e := range sc.Entities {
		for _, a := range e.BankAccounts {
			bank = append(bank, []any{e.Entity, e.LegalEntity, a.Name, a.Number})
		}
		filter := e.MailFilter
		if filter == "" {
			filter = "Payment Advice"
		}
		ents = append(ents, []any{e.Entity, e.Mailbox, filter, "", e.Layout, e.LegalEntity, e.OrgID})
	}
	if err := put("bankmaster.xlsx", "BankMaster", []string{"Entity", "LegalEntity", "BankAccountName", "BankAccountNumber"}, bank); err != nil {
		return written, err
	}
	if err := put("entities.xlsx", "Entities", []string{"Entity", "Mailbox", "MailFilter", "SenderDomain", "Layout", "LegalEntity", "OrgId"}, ents); err != nil {
		return written, err
	}
	settings := [][]any{
		{"RunRoot", ""},
		{"ReportReceivers", "operator@example.com"},
		{"BankCheckRetryMinutes", 2},
		{"BankCheckRetryLimit", 5},
		{"MatchTolerance", 0},
	}
	if err := put("masterconfig.xlsx", "Settings", []string{"Key", "Value"}, settings); err != nil {
		return written, err
	}
	for _, e := range sc.Entities {
		var rows [][]any
		for _, c := range sc.Customers {
			if c.Entity != e.Entity {
				continue
			}
			for _, a := range c.Aliases {
				rows = append(rows, []any{c.Name, a})
			}
		}
		if err := put("customer_alias_"+e.Entity+".xlsx", "Alias", []string{"CustomerName", "Alias"}, rows); err != nil {
			return written, err
		}
	}
	return written, nil
}
