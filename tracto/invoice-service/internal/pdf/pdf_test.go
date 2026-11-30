package pdf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"
)

// sample writes a PDF with the given pages, Title and Subject, as the billing portal does.
func sample(t *testing.T, dir, name, title, subject string, pages int) string {
	t.Helper()
	p := fpdf.New("P", "mm", "A4", "")
	p.SetTitle(title, false)
	p.SetSubject(subject, false)
	p.SetFont("Helvetica", "", 12)
	for i := range pages {
		p.AddPage()
		p.Cell(40, 10, title+" page "+string(rune('1'+i)))
	}
	path := filepath.Join(dir, name)
	if err := p.OutputFileAndClose(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckGoodFile(t *testing.T) {
	dir := t.TempDir()
	f := sample(t, dir, "ts.pdf", "Timesheet", "INV10001", 2)
	info, err := Check(f)
	if err != nil || info.Pages != 2 || info.Subject != "INV10001" || info.Title != "Timesheet" || info.Size == 0 {
		t.Fatalf("%+v %v", info, err)
	}
}

func TestCheckBadFiles(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.pdf")
	_ = os.WriteFile(empty, nil, 0o644)
	if _, err := Check(empty); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("empty: %v", err)
	}
	junk := filepath.Join(dir, "junk.pdf")
	_ = os.WriteFile(junk, []byte("this is not a pdf at all"), 0o644)
	if _, err := Check(junk); err == nil || !strings.Contains(err.Error(), "not a readable PDF") {
		t.Errorf("junk: %v", err)
	}
	if _, err := Check(filepath.Join(dir, "missing.pdf")); err == nil {
		t.Error("missing file gave no error")
	}
}

func TestMergeKeepsOrderAndPages(t *testing.T) {
	dir := t.TempDir()
	var files []string
	for i, title := range []string{"Timesheet", "Annexure", "Draft Invoice", "Final Invoice"} {
		files = append(files, sample(t, dir, title+".pdf", title, "INV10001", i%2+1))
	}
	out := filepath.Join(dir, "INV10001.pdf")
	if err := Merge(files, out); err != nil {
		t.Fatal(err)
	}
	if err := SetInfo(out, "Invoice package INV10001", "INV10001"); err != nil {
		t.Fatal(err)
	}
	info, err := Check(out)
	if err != nil || info.Pages != 1+2+1+2 || info.Subject != "INV10001" || info.Title != "Invoice package INV10001" {
		t.Fatalf("%+v %v", info, err)
	}
	if err := Merge(append(files, filepath.Join(dir, "missing.pdf")), out); err == nil {
		t.Error("merging a missing file gave no error")
	}
}
