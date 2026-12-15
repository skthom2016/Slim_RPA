package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"

	"tracto/sheet-service/internal/sheet"
)

// RowStatus says which column tracks a row's progress and which of its values mean the row is
// finished. Working is written into the column when a row is handed out.
type RowStatus struct {
	Column     string   `json:"column"`
	DoneValues []string `json:"doneValues"`
	Working    string   `json:"working"`
}

// RowRequest is the body of /row/next and /row/reset.
type RowRequest struct {
	Source sheet.Config `json:"source"`
	Status *RowStatus   `json:"status"`
}

// The status a request gets when it leaves parts out.
const (
	defaultStatusColumn = "Status"
	defaultWorking      = "Working"
)

var defaultDoneValues = []string{"Done", "Failed"}

func (r *RowRequest) status() RowStatus {
	s := RowStatus{}
	if r.Status != nil {
		s = *r.Status
	}
	if strings.TrimSpace(s.Column) == "" {
		s.Column = defaultStatusColumn
	}
	if strings.TrimSpace(s.Working) == "" {
		s.Working = defaultWorking
	}
	if s.DoneValues == nil {
		s.DoneValues = defaultDoneValues
	}
	return s
}

// One lock per sheet, so two loops on the same sheet never get the same row: the read that finds
// a row and the write that marks it Working happen together.
var (
	sheetLocksMu sync.Mutex
	sheetLocks   = map[string]*sync.Mutex{}
)

func lockSheet(cfg sheet.Config) func() {
	key := strings.ToLower(strings.TrimSpace(cfg.Path)) + "|" + strings.ToLower(strings.TrimSpace(cfg.Sheet))
	sheetLocksMu.Lock()
	m, ok := sheetLocks[key]
	if !ok {
		m = &sync.Mutex{}
		sheetLocks[key] = m
	}
	sheetLocksMu.Unlock()
	m.Lock()
	return m.Unlock
}

// eachRow reads the whole sheet in batches and calls visit for every data row, in sheet order,
// until visit returns false or the data ends. It returns the header.
func eachRow(ctx context.Context, src sheet.Source, headerRow int, visit func(sheet.Row) bool) ([]string, error) {
	start := headerRow + 1
	var header []string
	for {
		b, err := src.ReadRows(ctx, start, start+maxBatchSize-1)
		if err != nil {
			return nil, err
		}
		header = b.Header
		for _, row := range b.Rows {
			if !visit(row) {
				return header, nil
			}
		}
		if b.EndOfData {
			return header, nil
		}
		start = b.EndRow + 1
	}
}

func openRows(w http.ResponseWriter, req *RowRequest) (sheet.Source, RowStatus, int, bool) {
	st := req.status()
	headerRow := req.Source.HeaderRow
	if headerRow <= 0 {
		headerRow = 1
	}
	src, err := sheet.Open(req.Source)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return nil, st, 0, false
	}
	return src, st, headerRow, true
}

// rowNext hands out the first row that still needs work and marks it Working in the same call.
// The reply is flat: done, row, and one field per header, so a script reads ${next.Id}.
func rowNext(w http.ResponseWriter, r *http.Request) {
	var req RowRequest
	if !decode(w, r, &req) {
		return
	}
	src, st, headerRow, ok := openRows(w, &req)
	if !ok {
		return
	}
	defer lockSheet(req.Source)()

	done := map[string]bool{norm(st.Working): true}
	for _, v := range st.DoneValues {
		done[norm(v)] = true
	}
	var found *sheet.Row
	header, err := eachRow(r.Context(), src, headerRow, func(row sheet.Row) bool {
		if done[norm(row.Values[st.Column])] {
			return true
		}
		found = &row
		return false
	})
	if err != nil {
		fail(w, statusFor(err), err)
		return
	}
	if !hasHeader(header, st.Column) {
		fail(w, http.StatusBadRequest, errors.New("column \""+st.Column+"\" not found in header"))
		return
	}
	if found == nil {
		writeJSON(w, http.StatusOK, map[string]any{"done": true})
		return
	}
	if err := src.Write(r.Context(), []sheet.CellUpdate{{Row: found.Number, Column: st.Column, Value: st.Working}}); err != nil {
		fail(w, statusFor(err), err)
		return
	}

	reply := map[string]any{}
	for _, h := range header {
		reply[h] = strings.TrimSpace(found.Values[h])
	}
	reply[st.Column] = st.Working
	// done and row always mean the reply's own fields, even when a column has that name.
	reply["done"] = false
	reply["row"] = found.Number
	writeJSON(w, http.StatusOK, reply)
}

// rowReset clears Working from every row, so rows left Working by a run that stopped are handed
// out again. A loop calls it once before it starts.
func rowReset(w http.ResponseWriter, r *http.Request) {
	var req RowRequest
	if !decode(w, r, &req) {
		return
	}
	src, st, headerRow, ok := openRows(w, &req)
	if !ok {
		return
	}
	defer lockSheet(req.Source)()

	var cells []sheet.CellUpdate
	header, err := eachRow(r.Context(), src, headerRow, func(row sheet.Row) bool {
		if norm(row.Values[st.Column]) == norm(st.Working) {
			cells = append(cells, sheet.CellUpdate{Row: row.Number, Column: st.Column, Value: ""})
		}
		return true
	})
	if err != nil {
		fail(w, statusFor(err), err)
		return
	}
	if !hasHeader(header, st.Column) {
		fail(w, http.StatusBadRequest, errors.New("column \""+st.Column+"\" not found in header"))
		return
	}
	if len(cells) > 0 {
		if err := src.Write(r.Context(), cells); err != nil {
			fail(w, statusFor(err), err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"reset": len(cells)})
}

func norm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func hasHeader(header []string, name string) bool { return slices.Contains(header, name) }
