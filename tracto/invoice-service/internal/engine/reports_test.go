package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tracto/invoice-service/internal/store"
	"tracto/invoice-service/internal/xlsx"
)

// portalLists are the CSV exports of the billing portal's seed for each company.
var portalLists = map[string][]string{
	"1000": {"INV10001,1000,C001,Astqeria Logixtics", "INV10002,1000,C001,Astqeria Logixtics", "INV10003,1000,C002,Blueqfin Retzail",
		"INV10005,1000,C002,Blueqfin Retzail", "INV10099,1000,C001,Astqeria Logixtics"},
	"2000": {"INV10004,2000,C003,Cedqar Healxth", "INV10006,2000,C004,Dunqmore Enerxgy", "INV10007,2000,C004,Dunqmore Enerxgy",
		"INV10007,2000,C004,Dunqmore Enerxgy", "INV10008,2000,C006,Fairqway Marixne"},
}

// reportChild plays invoice-report-child: it writes the company's list into <runFolder>/reports.
func reportChild(lists map[string][]string, failCompany string) func(map[string]string) childResult {
	return func(p map[string]string) childResult {
		if p["companyCode"] == failCompany {
			return childResult{Failed: true, Message: "step 5 failed: Invoice report heading not found", Step: 5}
		}
		var b strings.Builder
		b.WriteString("Invoice,Company code,Customer code,Client,Invoice date,Amount\n")
		for _, l := range lists[p["companyCode"]] {
			b.WriteString(l + ",2026-10-30,1000.00\n")
		}
		path := filepath.Join(p["runFolder"], "reports", "invoice-list-"+p["companyCode"]+".csv")
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			return childResult{Failed: true, Message: err.Error()}
		}
		return childResult{Outputs: map[string]string{"list.path": filepath.ToSlash(path)}}
	}
}

func exceptionTexts(t *testing.T, rg *rig, runID string) []string {
	t.Helper()
	ex, err := rg.e.Store.Exceptions(context.Background(), runID)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ex {
		out = append(out, e.Activity+": "+e.Invoice+" "+e.Error)
	}
	return out
}

func TestReportsPhaseListsInvoicesOnceWithExceptions(t *testing.T) {
	rg := newRig(t)
	rg.sheets.children["invoice-report-child"] = reportChild(portalLists, "")
	r, err := rg.e.StartRun(context.Background(), rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	rg.waitState(t, r.ID, store.StateAwaitingApproval)

	req := rg.sheets.requestsFor("invoice-report-child")[0]
	if req.Params["customerCode"] != "Customer code" || req.Outputs["list.path"] != "List path" || req.Source.Sheet != "Reports" {
		t.Errorf("request %+v", req)
	}
	invs, _ := rg.e.Store.Invoices(context.Background(), r.ID)
	var got []string
	for _, v := range invs {
		got = append(got, v.Invoice)
	}
	want := "INV10001,INV10002,INV10003,INV10005,INV10099,INV10004,INV10006,INV10007,INV10008"
	if strings.Join(got, ",") != want {
		t.Fatalf("invoices %v", got)
	}
	if invs[8].Client != "Fairqway Marixne" || invs[8].CustomerCode != "C006" || invs[8].SheetRow != 10 {
		t.Errorf("last invoice %+v", invs[8])
	}
	var ex []string
	for _, x := range exceptionTexts(t, rg, r.ID) {
		if strings.HasPrefix(x, ActValidateReport) {
			ex = append(ex, x)
		}
	}
	if len(ex) != 1 || !strings.Contains(ex[0], "Duplicate invoice INV10007 on line 5 of invoice-list-2000.csv (also on line 4") {
		t.Errorf("exceptions %v", ex)
	}
	rows, _ := xlsx.Read(filepath.Join(r.RunFolder, "invoice-batch.xlsx"), "Invoices")
	if len(rows) != 10 || rows[1][0] != "INV10001" || rows[9][0] != "INV10008" || !strings.HasSuffix(rows[1][4], r.ID) {
		t.Errorf("Invoices sheet %v", rows)
	}
	reps, _ := rg.e.Store.Reports(context.Background(), r.ID)
	if reps[0].Status != "Valid" || reps[0].InvoiceCount != 5 || reps[1].InvoiceCount != 4 {
		t.Errorf("reports %+v", reps)
	}
}

func TestAFailedReportDoesNotStopTheOthers(t *testing.T) {
	rg := newRig(t)
	rg.sheets.children["invoice-report-child"] = reportChild(portalLists, "1000")
	r, err := rg.e.StartRun(context.Background(), rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	rg.waitState(t, r.ID, store.StateAwaitingApproval)
	invs, _ := rg.e.Store.Invoices(context.Background(), r.ID)
	if len(invs) != 4 {
		t.Errorf("%d invoices, want the 4 of company 2000", len(invs))
	}
	if ex := exceptionTexts(t, rg, r.ID); !contains(ex, "Download report:  Report for company 1000: step 5 failed") {
		t.Errorf("exceptions %v", ex)
	}
}

func TestBlankLinesAndBadFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, []byte(body), 0o644)
		return p
	}
	lines, problems, err := readList(write("a.csv", "\ufeffInvoice,Client\nINV1,A\n,B\nINV2,C\n"))
	if err != nil || len(lines) != 2 || len(problems) != 1 || problems[0] != "blank invoice number on line 3" {
		t.Errorf("blank line: %v %v %v", lines, problems, err)
	}
	for name, body := range map[string]string{"empty.csv": "", "nohdr.csv": "Number,Client\n1,A\n"} {
		if _, _, err := readList(write(name, body)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, _, err := readList(filepath.Join(dir, "missing.csv")); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("missing: %v", err)
	}
}
