// Package xlsx writes the invoice service's workbooks with excelize: the batch workbook the sheet
// service works on, and the exception report.
package xlsx

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/xuri/excelize/v2"
)

// Sheet is one worksheet: a header and its rows (each row in header order).
type Sheet struct {
	Name   string
	Header []string
	Rows   [][]string
	Widths []float64 // optional column widths
}

// Write creates (or replaces) a workbook with the sheets in order. Every cell is written as
// text, so codes such as 1000 and dates keep their form.
func Write(path string, sheets []Sheet) error {
	if len(sheets) == 0 {
		return fmt.Errorf("a workbook needs at least one sheet")
	}
	f := excelize.NewFile()
	defer f.Close()
	bold, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E9EEF4"}},
	})
	if err != nil {
		return err
	}
	text, err := f.NewStyle(&excelize.Style{NumFmt: 49}) // "@": text
	if err != nil {
		return err
	}
	for i, s := range sheets {
		if i == 0 {
			if err := f.SetSheetName("Sheet1", s.Name); err != nil {
				return err
			}
		} else if _, err := f.NewSheet(s.Name); err != nil {
			return err
		}
		for c, h := range s.Header {
			cell, _ := excelize.CoordinatesToCellName(c+1, 1)
			_ = f.SetCellStr(s.Name, cell, h)
			_ = f.SetCellStyle(s.Name, cell, cell, bold)
			col, _ := excelize.ColumnNumberToName(c + 1)
			w := 16.0
			if c < len(s.Widths) {
				w = s.Widths[c]
			}
			_ = f.SetColWidth(s.Name, col, col, w)
			_ = f.SetColStyle(s.Name, col, text)
		}
		for r, row := range s.Rows {
			for c, v := range row {
				cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
				if err := f.SetCellStr(s.Name, cell, v); err != nil {
					return err
				}
			}
		}
	}
	f.SetActiveSheet(0)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return f.SaveAs(path)
}

// Read returns every row of a sheet, the header first (for tests and checks).
func Read(path, sheet string) ([][]string, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.GetRows(sheet)
}
