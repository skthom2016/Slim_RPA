package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tracto/invoice-service/internal/pdf"
	"tracto/invoice-service/internal/store"
	"tracto/invoice-service/internal/xlsx"
)

func TestPackagingMergesReconcilesAndReports(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	r, err := rg.e.StartRun(ctx, rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	got := rg.waitState(t, r.ID, store.StateAwaitingApproval)

	invs, _ := rg.e.Store.Invoices(ctx, r.ID)
	merged := 0
	for _, v := range invs {
		if v.Status != StatusMerged && v.Status != StatusAwaitingReview {
			continue
		}
		merged++
		want := filepath.Join(packagesDir(&got), v.Invoice, v.Invoice+".pdf")
		info, err := pdf.Check(want)
		// The fake documents have 1, 2, 1 and 2 pages.
		if v.MergedPath != want || err != nil || info.Pages != 6 || v.PageCount != 6 || info.Subject != v.Invoice ||
			info.Title != "Invoice package "+v.Invoice || v.SizeBytes != info.Size {
			t.Errorf("%s: %s %+v %v", v.Invoice, v.MergedPath, info, err)
		}
	}
	if merged != 6 {
		t.Errorf("%d merged, want 6", merged)
	}
	if got.Summary["matched"] != 6.0 || got.Summary["missingPackage"] != 3.0 || got.Summary["unmatched"] != 0.0 {
		t.Errorf("summary %v", got.Summary)
	}

	report := filepath.Join(got.RunFolder, ExceptionReport)
	for sheet, rows := range map[string]int{"Summary": 15, "Processed": 7, "Exceptions": 5, "Reconciliation": 10} {
		data, err := xlsx.Read(report, sheet)
		if err != nil || len(data) != rows {
			t.Errorf("%s: %d rows (want %d) %v", sheet, len(data), rows, err)
		}
	}
	rec, _ := xlsx.Read(report, "Reconciliation")
	if rec[1][1] != "Matched" || !strings.Contains(strings.Join(rec[len(rec)-1], "|"), "Missing package") {
		t.Errorf("reconciliation %v", rec)
	}

	jobs := rg.orch.jobs("invoice-open-folder")
	if len(jobs) != 1 || jobs[0].Params["folder"] != filepath.FromSlash(packagesDir(&got)) {
		t.Errorf("open-folder jobs %+v", jobs)
	}
}

func TestMergeFailureIsAnException(t *testing.T) {
	dir := t.TempDir()
	e := &Engine{Now: time.Now}
	v := store.Invoice{Invoice: "INV1", PackageFolder: dir}
	for i, d := range documents {
		p := filepath.Join(dir, d.File)
		if i == 2 {
			_ = os.WriteFile(p, []byte("%PDF-1.4 broken"), 0o644)
		} else if err := writePDF(p, d.Name, "INV1", 1); err != nil {
			t.Fatal(err)
		}
		*d.pathOf(&v) = p
	}
	err := e.merge(&store.Run{}, &v)
	if err == nil || !strings.Contains(err.Error(), "Draft Invoice cannot be merged") || v.Status == StatusMerged {
		t.Fatalf("merge of a broken file: %v (%s)", err, v.Status)
	}
}

func TestUnmatchedPackage(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	r := store.Run{ID: "RUN-X", WorkFolder: rg.work, RunFolder: filepath.Join(rg.work, "Runs", "RUN-X"), StartedAt: time.Now(),
		Phase: PhasePackaging, State: store.StateRunning}
	if err := rg.e.Store.CreateRun(ctx, r); err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(packagesDir(&r), "INV77777")
	_ = os.MkdirAll(stray, 0o755)
	if err := writePDF(filepath.Join(stray, "INV77777.pdf"), "Invoice package INV77777", "INV77777", 1); err != nil {
		t.Fatal(err)
	}
	rec, err := rg.e.reconcile(ctx, &r)
	if err != nil || rec.Unmatched != 1 || rec.Lines[0].Invoice != "INV77777" {
		t.Fatalf("%+v %v", rec, err)
	}
}

func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{42 * time.Second: "42 s", 14*time.Minute + 32*time.Second: "14 min 32 s", 2*time.Hour + 61*time.Second: "2 h 1 min 1 s"} {
		if got := duration(d); got != want {
			t.Errorf("%v: %q", d, got)
		}
	}
}
