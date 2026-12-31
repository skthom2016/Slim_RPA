package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestAppend_AddsRowsBelowTheData(t *testing.T) {
	path := workbook(t)
	h := New()
	src := `{"type":"xlsx","path":` + jsonString(path) + `,"sheet":"Data"}`

	rec := post(t, h, "/append", `{"source":`+src+`,"rows":[{"Style_ID":"4","Bot_Status":"NEW"},{"Style_ID":"=1+1"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var resp AppendResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp != (AppendResponse{Rows: 2, Row: 5, LastRow: 6}) {
		t.Fatalf("got %+v", resp)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for cell, want := range map[string]string{"A5": "4", "C5": "NEW", "B5": "", "A6": "=1+1", "A4": "3", "D4": "keep"} {
		if got, _ := f.GetCellValue("Data", cell); got != want {
			t.Errorf("%s = %q, want %q", cell, got, want)
		}
	}
	if formula, _ := f.GetCellFormula("Data", "A6"); formula != "" {
		t.Errorf("A6 became a formula: %q", formula)
	}
}

func TestAppend_SheetWithOnlyHeaders(t *testing.T) {
	path := workbook(t)
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := f.RemoveRow("Data", 2); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	rec := post(t, New(), "/append", `{"source":{"path":`+jsonString(path)+`,"sheet":"Data"},"rows":[{"Style_ID":"1"}]}`)
	var resp AppendResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if rec.Code != http.StatusOK || resp.Row != 2 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
}

func TestAppend_AndUpdate_RefuseWhatDoesNotFitAndWriteNothing(t *testing.T) {
	path := workbook(t)
	h := New()
	src := `{"path":` + jsonString(path) + `,"sheet":"Data"}`

	for route, body := range map[string]string{
		"/append": `{"source":` + src + `,"rows":[{"Style_ID":"4"},{"Nope":"x"}]}`,
		"/update": `{"source":` + src + `,"rows":[{"row":2,"values":{"Nope":"x"}}]}`,
	} {
		if rec := post(t, h, route, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d: %s", route, rec.Code, rec.Body)
		}
	}
	for _, body := range []string{`{"source":` + src + `,"rows":[]}`, `{"source":` + src + `,"rows":[{"Style_ID":""}]}`} {
		if rec := post(t, h, "/append", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", body, rec.Code)
		}
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got, _ := f.GetCellValue("Data", "A5"); got != "" {
		t.Errorf("A5 = %q, want nothing written", got)
	}
}
