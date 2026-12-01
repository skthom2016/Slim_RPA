package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/store"
	"tracto/invoice-service/internal/xlsx"
)

// TestFullRun drives a run from start to the summary mail with the billing portal's planted data.
func TestFullRun(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	id := toApproval(t, rg, "INV10002")
	if _, err := rg.e.Release(ctx, id, testCreds); err != nil {
		t.Fatal(err)
	}
	r := rg.waitState(t, id, store.StateCompleted)
	if r.Phase != PhaseDone || r.FinishedAt.IsZero() || r.Message != "" {
		t.Errorf("run %s %s %q", r.Phase, r.FinishedAt, r.Message)
	}

	// Every package is archived by client, invoice and date; nothing is left to archive.
	invs, _ := rg.e.Store.Invoices(ctx, id)
	archived := 0
	for _, v := range invs {
		if v.MergedPath == "" {
			continue
		}
		want := filepath.Join(rg.work, "Archive", v.Client, v.Invoice, "2026-11-30")
		if v.ArchivePath != want || v.Status != StatusArchived {
			t.Errorf("%s archived at %q (%s)", v.Invoice, v.ArchivePath, v.Status)
			continue
		}
		for _, f := range []string{v.Invoice + ".pdf", "Timesheet.pdf", "Annexure.pdf", "Draft_Invoice.pdf", "Final_Invoice.pdf"} {
			if _, err := os.Stat(filepath.Join(want, f)); err != nil {
				t.Errorf("%s: %v", f, err)
			}
		}
		archived++
	}
	if archived != 6 {
		t.Errorf("%d archived, want 6 (5 approved and 1 rejected)", archived)
	}
	if _, err := os.Stat(packagesDir(&r)); !os.IsNotExist(err) {
		t.Errorf("packages folder still there: %v", err)
	}
	reports := filepath.Join(rg.work, "Archive", "_reports", "2026-11-30", id)
	for _, f := range []string{"invoice-batch.xlsx", ExceptionReport, filepath.Join("reports", "invoice-list-1000.csv")} {
		if _, err := os.Stat(filepath.Join(reports, f)); err != nil {
			t.Errorf("archived report %s: %v", f, err)
		}
	}
	processed, _ := xlsx.Read(filepath.Join(reports, ExceptionReport), "Processed")
	var inv1 []string
	for _, row := range processed {
		if row[0] == "INV10001" {
			inv1 = row
		}
	}
	if len(inv1) < 11 || inv1[7] != "Approved" || inv1[8] != "client@example.com" || inv1[10] != "Mailed" || !strings.Contains(inv1[6], "/Archive/") {
		t.Errorf("Processed row %v", inv1)
	}

	// The summary mail goes to the team with the counts and the exception report.
	var sum mail.Message
	for _, m := range rg.mail.sent {
		if m.Subject == "Invoice run "+id+" completed" {
			sum = m
		}
	}
	if sum.To == nil || sum.To[0] != "team@contoso.test" || sum.Attachments[0].Path != filepath.Join(reports, ExceptionReport) {
		t.Fatalf("summary mail %+v", sum)
	}
	for _, want := range []string{"Invoices identified</td><td><b>9", "Processed successfully</td><td><b>6", "Approved / rejected</td><td><b>5 / 1",
		"Emails sent</td><td><b>4", "With exceptions</td><td><b>4"} {
		if !strings.Contains(sum.HTMLBody, want) {
			t.Errorf("summary lacks %q", want)
		}
	}
	if r.Summary["mailed"] != 4.0 || r.Summary["summaryMail"] != "sent to team@contoso.test" {
		t.Errorf("summary %v", r.Summary)
	}
	// The approval page's PDF link still works once the package is archived.
	v, _ := rg.e.Store.Invoice(ctx, id, "INV10001")
	if _, err := os.Stat(filepath.Join(v.ArchivePath, "INV10001.pdf")); err != nil {
		t.Error(err)
	}
}

func TestSummaryMailFailureStillEndsTheRun(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	id := toApproval(t, rg)
	rg.mail.fail = func(m mail.Message, _ int) error {
		if strings.HasSuffix(m.Subject, " completed") {
			return &mail.Error{Code: mail.CodeSendFailed, Message: "Microsoft Graph answered 503 to the send"}
		}
		return nil
	}
	if _, err := rg.e.Release(ctx, id, testCreds); err != nil {
		t.Fatal(err)
	}
	r := rg.waitState(t, id, store.StateCompleted)
	if !strings.Contains(r.Message, "Summary mail not sent") {
		t.Errorf("message %q", r.Message)
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{"Astqeria Logixtics": "Astqeria Logixtics", `A/B: "C"?`: "A_B_ _C__", " . ": "Unknown client"} {
		if got := safeName(in); got != want {
			t.Errorf("safeName(%q) = %q", in, got)
		}
	}
}
