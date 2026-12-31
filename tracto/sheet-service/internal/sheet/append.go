package sheet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"sync"

	"github.com/xuri/excelize/v2"
)

// ErrInvalid means the request cannot be applied to this sheet, such as a column that is not in
// the header. Nothing is written.
var ErrInvalid = errors.New("invalid request")

type invalidError string

func (e invalidError) Error() string        { return string(e) }
func (e invalidError) Is(target error) bool { return target == ErrInvalid }

func invalidf(format string, args ...any) error { return invalidError(fmt.Sprintf(format, args...)) }

// rowCells turns rows given by column name into cells by column number (1-based), after checking
// every column of every row, so that a wrong name writes nothing.
func rowCells(header []string, rows []map[string]string) ([]map[int]string, int, error) {
	cols := columnIndex(header)
	out := make([]map[int]string, len(rows))
	width := 0
	for i, row := range rows {
		out[i] = map[int]string{}
		for name, value := range row {
			c, ok := cols[name]
			if !ok {
				return nil, 0, invalidf("column %q not found in header", name)
			}
			if value != "" {
				out[i][c] = value
				width = max(width, c)
			}
		}
		if len(out[i]) == 0 {
			return nil, 0, invalidf("row %d of the request has no value", i+1)
		}
	}
	return out, width, nil
}

// Append writes the rows below the last row that has a value and returns the first row number.
func (x *xlsxSource) Append(ctx context.Context, rows []map[string]string) (int, error) {
	l := x.lock()
	l.Lock()
	defer l.Unlock()

	f, err := excelize.OpenFile(x.cfg.Path)
	if err != nil {
		return 0, fmt.Errorf("open %s: %w", x.cfg.Path, err)
	}
	defer f.Close()

	header, err := x.headerOf(f)
	if err != nil {
		return 0, err
	}
	cells, _, err := rowCells(header, rows)
	if err != nil {
		return 0, err
	}

	it, err := f.Rows(x.cfg.Sheet)
	if err != nil {
		return 0, fmt.Errorf("read sheet %q: %w", x.cfg.Sheet, err)
	}
	last := x.cfg.HeaderRow
	for n := 1; it.Next(); n++ {
		if err := ctx.Err(); err != nil {
			it.Close()
			return 0, err
		}
		values, err := it.Columns()
		if err != nil {
			it.Close()
			return 0, fmt.Errorf("row %d: %w", n, err)
		}
		for _, v := range values {
			if v != "" {
				last = max(last, n)
				break
			}
		}
	}
	it.Close()

	first := last + 1
	for i, row := range cells {
		for c, v := range row {
			cell, err := excelize.CoordinatesToCellName(c, first+i)
			if err != nil {
				return 0, err
			}
			if err := f.SetCellStr(x.cfg.Sheet, cell, v); err != nil {
				return 0, fmt.Errorf("set %s: %w", cell, err)
			}
		}
	}
	return first, f.Save()
}

var updatedRangeRe = regexp.MustCompile(`![A-Z]+([0-9]+)(?::[A-Z]+[0-9]+)?$`)

// Append uses the Sheets append call, which is safe against other writers. INSERT_ROWS means it
// never writes over a cell.
func (g *gsheetSource) Append(ctx context.Context, rows []map[string]string) (int, error) {
	headerRows, err := g.values(ctx, fmt.Sprintf("%d:%d", g.cfg.HeaderRow, g.cfg.HeaderRow))
	if err != nil {
		return 0, err
	}
	if len(headerRows) == 0 {
		return 0, fmt.Errorf("sheet %q has no header row %d", g.cfg.Sheet, g.cfg.HeaderRow)
	}
	cells, width, err := rowCells(headerRows[0], rows)
	if err != nil {
		return 0, err
	}
	values := make([][]any, len(cells))
	for i, row := range cells {
		values[i] = make([]any, width)
		for c, v := range row {
			values[i][c-1] = v
		}
	}
	payload, _ := json.Marshal(map[string]any{"values": values})
	rng := fmt.Sprintf("%s!A%d", quoteSheet(g.cfg.Sheet), g.cfg.HeaderRow)
	endpoint := fmt.Sprintf("%s/v4/spreadsheets/%s/values/%s:append?valueInputOption=RAW&insertDataOption=INSERT_ROWS",
		g.base, url.PathEscape(g.id), url.PathEscape(rng))
	raw, err := g.do(ctx, http.MethodPost, endpoint, payload)
	if err != nil {
		return 0, err
	}
	var out struct {
		Updates struct {
			UpdatedRange string `json:"updatedRange"`
		} `json:"updates"`
	}
	_ = json.Unmarshal(raw, &out)
	m := updatedRangeRe.FindStringSubmatch(out.Updates.UpdatedRange)
	if m == nil {
		return 0, fmt.Errorf("sheets api did not say where the rows were written")
	}
	return strconv.Atoi(m[1])
}

// Appends to one SharePoint file are serialized, so two calls to this service never take the same row.
var graphAppendLocks sync.Map

func (g *graphSource) Append(ctx context.Context, rows []map[string]string) (int, error) {
	m, _ := graphAppendLocks.LoadOrStore(g.share, &sync.Mutex{})
	l := m.(*sync.Mutex)
	l.Lock()
	defer l.Unlock()

	wb, err := g.worksheet(ctx)
	if err != nil {
		return 0, err
	}
	ws := g.sheetURL(wb)
	lastCol, lastRow, err := g.bounds(ctx, ws)
	if err != nil {
		return 0, err
	}
	header, err := g.header(ctx, ws, lastCol)
	if err != nil {
		return 0, err
	}
	if _, _, err := rowCells(header, rows); err != nil {
		return 0, err
	}
	first := max(lastRow, g.cfg.HeaderRow) + 1
	var updates []CellUpdate
	for i, row := range rows {
		for name, v := range row {
			if v != "" {
				updates = append(updates, CellUpdate{Row: first + i, Column: name, Value: v})
			}
		}
	}
	return first, g.Write(ctx, updates)
}
