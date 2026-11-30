package xlsx

import (
	"path/filepath"
	"testing"
)

func TestWriteAndRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "book.xlsx")
	err := Write(p, []Sheet{
		{Name: "Reports", Header: []string{"Company code", "Status"}, Rows: [][]string{{"1000", ""}, {"2000", "Done"}}},
		{Name: "Invoices", Header: []string{"Invoice", "Status"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Read(p, "Reports")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0][0] != "Company code" || rows[1][0] != "1000" || rows[2][1] != "Done" {
		t.Fatalf("rows %v", rows)
	}
	inv, err := Read(p, "Invoices")
	if err != nil || len(inv) != 1 || inv[0][1] != "Status" {
		t.Fatalf("invoices %v %v", inv, err)
	}
	if Write(p, nil) == nil {
		t.Error("empty workbook accepted")
	}
}
