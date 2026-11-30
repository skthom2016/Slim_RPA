// Package xl reads and writes the workbooks the flows exchange.
package xl

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/xuri/excelize/v2"
)

var (
	dateStyles = map[*excelize.File]int{}
	writeMu    sync.Mutex
)

func dateStyle(f *excelize.File) int {
	if id, ok := dateStyles[f]; ok {
		return id
	}
	fmtCode := "dd-mmm-yyyy"
	id, _ := f.NewStyle(&excelize.Style{CustomNumFmt: &fmtCode})
	dateStyles[f] = id
	return id
}

// Row is one data row keyed by header name.
type Row map[string]string

// Sheet is a worksheet to write: its name, header order and rows.
type Sheet struct {
	Name    string
	Headers []string
	Rows    []Row
}

// ReadFirst reads the first sheet of path (or the sheet named name when not empty), returning the
// headers in order and the data rows. Blank trailing rows are skipped.
func ReadFirst(path, name string) ([]string, []Row, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	sheet := name
	if sheet == "" {
		sheet = f.GetSheetName(0)
	}
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, nil
	}
	headers := make([]string, len(rows[0]))
	for i, h := range rows[0] {
		headers[i] = strings.TrimSpace(h)
	}
	var out []Row
	for _, r := range rows[1:] {
		row := Row{}
		empty := true
		for i, h := range headers {
			if h == "" {
				continue
			}
			v := ""
			if i < len(r) {
				v = r[i]
			}
			if strings.TrimSpace(v) != "" {
				empty = false
			}
			row[h] = v
		}
		if !empty {
			out = append(out, row)
		}
	}
	return headers, out, nil
}

// Options say which columns are stored as numbers and which as true dates (values in yyyy-MM-dd).
type Options struct {
	Numeric map[string]bool
	Dates   map[string]bool
}

// Write creates path with the sheets in order, replacing any file already there. The write goes to
// a temporary file first, so a reader never sees a half-written workbook. Cells hold the text given,
// except where the options name the column as numeric or as a date and the value parses.
func Write(path string, opt Options, sheets ...Sheet) error {
	writeMu.Lock()
	defer writeMu.Unlock()
	f := excelize.NewFile()
	defer func() { delete(dateStyles, f); f.Close() }()
	for i, s := range sheets {
		name := s.Name
		if i == 0 {
			if err := f.SetSheetName(f.GetSheetName(0), name); err != nil {
				return err
			}
		} else if _, err := f.NewSheet(name); err != nil {
			return err
		}
		for c, h := range s.Headers {
			cell, _ := excelize.CoordinatesToCellName(c+1, 1)
			if err := f.SetCellValue(name, cell, h); err != nil {
				return err
			}
		}
		for r, row := range s.Rows {
			for c, h := range s.Headers {
				v, ok := row[h]
				if !ok || v == "" {
					continue
				}
				cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
				if opt.Numeric[h] {
					if n, err := parseNumber(v); err == nil {
						if err := f.SetCellValue(name, cell, n); err != nil {
							return err
						}
						continue
					}
				}
				if opt.Dates[h] {
					if t, err := time.Parse("2006-01-02", v); err == nil {
						if err := f.SetCellValue(name, cell, t); err != nil {
							return err
						}
						_ = f.SetCellStyle(name, cell, cell, dateStyle(f))
						continue
					}
				}
				if err := f.SetCellValue(name, cell, v); err != nil {
					return err
				}
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	_ = os.Remove(path)
	return os.Rename(tmp, path)
}

func parseNumber(v string) (float64, error) {
	var n float64
	_, err := fmt.Sscanf(strings.ReplaceAll(strings.TrimSpace(v), ",", ""), "%f", &n)
	return n, err
}
