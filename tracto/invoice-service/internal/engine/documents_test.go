package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"

	"tracto/invoice-service/internal/orch"
	"tracto/invoice-service/internal/store"
)

// writePDF writes a one-page PDF with the portal's metadata (Title = document, Subject = invoice).
func writePDF(path, title, subject string, pages int) error {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetTitle(title, false)
	p.SetSubject(subject, false)
	p.SetFont("Helvetica", "", 12)
	for range pages {
		p.AddPage()
		p.Cell(40, 10, subject+" "+title)
	}
	return p.OutputFileAndClose(path)
}

// docsChild plays invoice-docs-child 1.0.1 against the portal's seed: INV10099 is unknown (step 8),
// INV10005 has no Annexure (step 10), INV10006's Draft Invoice is a 0-byte file.
var docsChild = docsChildAt(8, []int{9, 10, 11, 12})

// docsChildAt plays a version of invoice-docs-child whose invoice check is step find and whose four
// downloads are the steps in download (in the order of documents).
func docsChildAt(find int, download []int) func(p map[string]string) childResult {
	return func(p map[string]string) childResult {
		inv := p["invoice"]
		if inv == "INV10099" {
			return childResult{Failed: true, Step: find, Message: "No element matched any of the declared locator strategies."}
		}
		dir := filepath.Join(p["runFolder"], "downloads", inv)
		_ = os.MkdirAll(dir, 0o755)
		out := map[string]string{}
		for i, d := range documents {
			if inv == "INV10005" && d.Name == "Annexure" {
				return childResult{Failed: true, Step: download[i], Message: "No element matched any of the declared locator strategies."}
			}
			path := filepath.Join(dir, inv+"_"+strings.TrimSuffix(d.File, ".pdf")+"_2026-11-30_08-20-0"+string(rune('0'+i))+".pdf")
			if inv == "INV10006" && d.Name == "Draft Invoice" {
				_ = os.WriteFile(path, nil, 0o644)
			} else if err := writePDF(path, d.Name, inv, 1+i%2); err != nil {
				return childResult{Failed: true, Message: err.Error()}
			}
			out[strings.ToLower(strings.Fields(d.Name)[0])+".path"] = filepath.ToSlash(path)
		}
		return childResult{Outputs: out}
	}
}

// demoSteps reads the steps of a published invoice-docs-child version from the demo folder.
func demoSteps(t *testing.T, version string) []orch.Step {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "demo", "invoice-package", "invoice-docs-child_"+version+".json"))
	if err != nil {
		t.Fatal(err)
	}
	steps, err := orch.ScriptSteps(raw)
	if err != nil {
		t.Fatal(err)
	}
	return steps
}

func TestDocsStepsOfFindsTheStepsInEachVersion(t *testing.T) {
	for _, tc := range []struct {
		version  string
		find     int
		download []int
	}{
		{"1.0.1", 8, []int{9, 10, 11, 12}},
		{"1.0.2", 14, []int{16, 18, 20, 22}}, // slowed for recording: delays between the steps
	} {
		ds, ok := docsStepsOf(demoSteps(t, tc.version))
		if !ok || ds.findInvoice != tc.find {
			t.Errorf("%s: find invoice = %d, ok %v; want %d", tc.version, ds.findInvoice, ok, tc.find)
			continue
		}
		for i, n := range tc.download {
			if got, found := ds.download[n]; !found || got != i {
				t.Errorf("%s: step %d -> document %d (%v), want %s", tc.version, n, got, found, documents[i].Name)
			}
		}
	}
	if _, ok := docsStepsOf([]orch.Step{{Number: 1, Action: "navigate"}}); ok {
		t.Error("a script without the invoice check and the four downloads was recognised")
	}
}

func TestDocumentsPhaseUsesTheStepsOfTheVersionThatRan(t *testing.T) {
	rg := newRig(t)
	rg.orch.steps = demoSteps(t, "1.0.2")
	rg.sheets.children["invoice-docs-child"] = docsChildAt(14, []int{16, 18, 20, 22})
	ctx := context.Background()
	r, err := rg.e.StartRun(ctx, rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	rg.waitState(t, r.ID, store.StateAwaitingApproval)
	invs, _ := rg.e.Store.Invoices(ctx, r.ID)
	status := map[string]store.Invoice{}
	for _, v := range invs {
		status[v.Invoice] = v
	}
	want := map[string][3]string{
		"INV10099": {ActFindInvoice, "Invoice not found in the billing portal", "1"},
		"INV10005": {"Download Annexure", "Annexure not available", "2"},
	}
	for n, w := range want {
		v := status[n]
		if v.Status != StatusException || v.FailedActivity != w[0] || v.Error != w[1] || string(rune('0'+v.Attempts)) != w[2] {
			t.Errorf("%s: %s / %s / %s after %d attempt(s)", n, v.Status, v.FailedActivity, v.Error, v.Attempts)
		}
	}
}

func TestDocumentsPhaseChecksRetriesAndFiles(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	r, err := rg.e.StartRun(ctx, rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	got := rg.waitState(t, r.ID, store.StateAwaitingApproval)
	if !got.DocsRetried {
		t.Error("the retry did not run")
	}

	reqs := rg.sheets.requestsFor("invoice-docs-child")
	if len(reqs) != 2 {
		t.Fatalf("%d documents batches, want 2 (first attempt and one retry)", len(reqs))
	}
	if reqs[0].DoneValues[1] != StatusException || reqs[0].Outputs["annexure.path"] != "Annexure" {
		t.Errorf("request %+v", reqs[0])
	}

	invs, _ := rg.e.Store.Invoices(ctx, r.ID)
	status := map[string]store.Invoice{}
	for _, v := range invs {
		status[v.Invoice] = v
	}
	for _, n := range []string{"INV10001", "INV10002", "INV10003", "INV10004", "INV10007", "INV10008"} {
		v := status[n]
		if v.PackageFolder == "" || v.Status == StatusException || v.Attempts != 1 { // packaged (later phases move it on)
			t.Errorf("%s: %s after %d attempt(s), %s", n, v.Status, v.Attempts, v.Error)
			continue
		}
		for _, d := range documents {
			p := filepath.Join(packagesDir(&got), n, d.File)
			if _, err := os.Stat(p); err != nil || *d.pathOf(&v) != p {
				t.Errorf("%s %s: %v (%s)", n, d.File, err, *d.pathOf(&v))
			}
		}
	}
	want := map[string][3]string{
		"INV10099": {ActFindInvoice, "Invoice not found in the billing portal", "1"},
		"INV10005": {"Download Annexure", "Annexure not available", "2"},
		"INV10006": {ActDownloadDocuments, "Draft Invoice is empty", "2"},
	}
	for n, w := range want {
		v := status[n]
		if v.Status != StatusException || v.FailedActivity != w[0] || v.Error != w[1] || string(rune('0'+v.Attempts)) != w[2] {
			t.Errorf("%s: %s / %s / %s after %d attempt(s)", n, v.Status, v.FailedActivity, v.Error, v.Attempts)
		}
		txt, err := os.ReadFile(filepath.Join(exceptionsDir(&got), n, "error.txt"))
		if err != nil || !strings.Contains(string(txt), "Error: "+w[1]) {
			t.Errorf("%s error.txt: %q %v", n, txt, err)
		}
	}
	// What arrived for INV10005 before the failure (its Timesheet) is in its exception folder.
	entries, _ := os.ReadDir(filepath.Join(exceptionsDir(&got), "INV10005"))
	if len(entries) != 2 {
		t.Errorf("INV10005 exception folder holds %d files, want the Timesheet and error.txt", len(entries))
	}
	ex := exceptionTexts(t, rg, r.ID)
	if len(ex) != 4 || !contains(ex, "Find invoice: INV10099") || !contains(ex, "Download Annexure: INV10005 Annexure not available") ||
		!contains(ex, "INV10006 Draft Invoice is empty") {
		t.Errorf("exceptions %v", ex)
	}
}

func TestCheckFiles(t *testing.T) {
	dir := t.TempDir()
	mk := func(name, title, subject string) string {
		p := filepath.Join(dir, name)
		if err := writePDF(p, title, subject, 1); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := store.Invoice{Invoice: "INV1",
		TimesheetPath: mk("t.pdf", "Timesheet", "INV1"), AnnexurePath: mk("a.pdf", "Annexure", "INV1"),
		DraftPath: mk("d.pdf", "Draft Invoice", "INV1"), FinalPath: mk("f.pdf", "Final Invoice", "INV1")}
	if msg := checkFiles(&good); msg != "" {
		t.Fatalf("good files: %s", msg)
	}
	other := good
	other.FinalPath = mk("f2.pdf", "Final Invoice", "INV2")
	if msg := checkFiles(&other); msg != "Final Invoice belongs to INV2, not INV1" {
		t.Errorf("other invoice: %s", msg)
	}
	swapped := good
	swapped.AnnexurePath = good.TimesheetPath
	if msg := checkFiles(&swapped); msg != "Annexure is the wrong document (Timesheet)" {
		t.Errorf("swapped: %s", msg)
	}
	junk := good
	junk.DraftPath = filepath.Join(dir, "junk.pdf")
	_ = os.WriteFile(junk.DraftPath, []byte("not a pdf"), 0o644)
	if msg := checkFiles(&junk); msg != "Draft Invoice is not a readable PDF" {
		t.Errorf("junk: %s", msg)
	}
	missing := good
	missing.TimesheetPath = ""
	if msg := checkFiles(&missing); msg != "Timesheet missing" {
		t.Errorf("missing: %s", msg)
	}
}
