package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"sort"
	"sync"
	"testing"

	"github.com/xuri/excelize/v2"
)

func invoiceBook(t *testing.T, statuses ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "invoices.xlsx")
	f := excelize.NewFile()
	f.NewSheet("Invoices")
	header := []any{"Id", "Customer", "Status"}
	_ = f.SetSheetRow("Invoices", "A1", &header)
	for i, s := range statuses {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		row := []any{349230 + i, "Cust \"" + string(rune('A'+i)) + "\"", s}
		if err := f.SetSheetRow("Invoices", cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func src(path string) string {
	return `{"source":{"type":"xlsx","path":` + jsonString(path) + `,"sheet":"Invoices"}}`
}

func next(t *testing.T, h http.Handler, body string) map[string]any {
	t.Helper()
	rec := post(t, h, "/row/next", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var got map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	return got
}

func statusOf(t *testing.T, h http.Handler, path string) []string {
	t.Helper()
	rec := post(t, h, "/batch", `{"source":{"type":"xlsx","path":`+jsonString(path)+`,"sheet":"Invoices"}}`)
	var b BatchResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	var out []string
	for _, r := range b.Rows {
		out = append(out, r.Values["Status"])
	}
	return out
}

func TestRowNext_HandsOutEachPendingRowOnceThenDone(t *testing.T) {
	path := invoiceBook(t, "Done", "", "Failed", "Retry", "")
	h := New()

	first := next(t, h, src(path))
	if first["done"] != false || first["row"] != float64(3) || first["Id"] != "349231" ||
		first["Customer"] != `Cust "B"` || first["Status"] != "Working" {
		t.Fatalf("first reply %v", first)
	}
	// A status that is not a done value ("Retry") still needs work.
	second := next(t, h, src(path))
	if second["row"] != float64(5) || second["Id"] != "349233" {
		t.Fatalf("second reply %v", second)
	}
	third := next(t, h, src(path))
	if third["row"] != float64(6) {
		t.Fatalf("third reply %v", third)
	}
	last := next(t, h, src(path))
	if len(last) != 1 || last["done"] != true {
		t.Fatalf("want only done=true, got %v", last)
	}
	got := statusOf(t, h, path)
	want := []string{"Done", "Working", "Failed", "Working", "Working"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("statuses %v, want %v", got, want)
		}
	}
}

func TestRowReset_ClearsWorkingSoRowsAreHandedOutAgain(t *testing.T) {
	path := invoiceBook(t, "Done", "Working", "", "working")
	h := New()

	rec := post(t, h, "/row/reset", src(path))
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"reset\":2}\n" {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if got := next(t, h, src(path)); got["row"] != float64(3) {
		t.Fatalf("after reset the first stuck row comes back: %v", got)
	}
}

func TestRowNext_StatusColumnAndValuesCanBeNamed(t *testing.T) {
	path := invoiceBook(t, "OK", "", "")
	h := New()
	body := `{"source":{"type":"xlsx","path":` + jsonString(path) + `,"sheet":"Invoices"},
		"status":{"column":"Status","doneValues":["OK"],"working":"In progress"}}`
	got := next(t, h, body)
	if got["row"] != float64(3) || got["Status"] != "In progress" {
		t.Fatalf("got %v", got)
	}
}

func TestRowNext_UnknownStatusColumnIsRejected(t *testing.T) {
	path := invoiceBook(t, "")
	h := New()
	rec := post(t, h, "/row/next", `{"source":{"type":"xlsx","path":`+jsonString(path)+`,"sheet":"Invoices"},"status":{"column":"State"}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400: %s", rec.Code, rec.Body)
	}
	rec = post(t, h, "/row/reset", `{"source":{"type":"xlsx","path":`+jsonString(path)+`,"sheet":"Invoices"},"status":{"column":"State"}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reset: got %d, want 400", rec.Code)
	}
}

func TestRowNext_TwoLoopsAtOnceNeverGetTheSameRow(t *testing.T) {
	statuses := make([]string, 20)
	path := invoiceBook(t, statuses...)
	h := New()

	var mu sync.Mutex
	var rows []int
	var wg sync.WaitGroup
	for w := 0; w < 2; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				got := next(t, h, src(path))
				if got["done"] == true {
					return
				}
				mu.Lock()
				rows = append(rows, int(got["row"].(float64)))
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	sort.Ints(rows)
	if len(rows) != 20 {
		t.Fatalf("got %d rows, want 20: %v", len(rows), rows)
	}
	for i, r := range rows {
		if r != i+2 {
			t.Fatalf("a row was handed out twice or skipped: %v", rows)
		}
	}
}
