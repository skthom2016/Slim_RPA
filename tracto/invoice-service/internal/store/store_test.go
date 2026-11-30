package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"tracto/invoice-service/internal/pg/pgtest"
)

func newStore(t *testing.T) *Store {
	db, _, _ := pgtest.Invoicing(t)
	return New(db)
}

func TestRunRoundTrip(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	start := time.Date(2026, 11, 30, 8, 15, 0, 0, time.UTC)
	r := Run{ID: "RUN-20261130-081500", ConfigPath: "H:/Neelitech/Slim_RPA-invoice/tracto/demo/invoice-package/invoice-config.xlsx", WorkFolder: "H:/Neelitech/Slim_RPA-invoice/tracto/demo/invoice-package",
		RunFolder: "H:/Neelitech/Slim_RPA-invoice/tracto/demo/invoice-package/Runs/RUN-20261130-081500", StartedAt: start, Phase: "Reports", State: StateRunning,
		Settings: map[string]string{"Work folder": "H:/Neelitech/Slim_RPA-invoice/tracto/demo/invoice-package"},
		Mapping:  []map[string]string{{"Company code": "1000", "Customer code": "C001"}}}
	if err := s.CreateRun(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.Phase, r.CurrentBatchID, r.DocsRetried = "Invoices", "b-1", true
	r.Summary = map[string]any{"listed": 9.0}
	r.FinishedAt = start.Add(time.Hour)
	if err := s.SaveRun(ctx, r); err != nil {
		t.Fatal(err)
	}
	got, err := s.Run(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Phase != "Invoices" || got.CurrentBatchID != "b-1" || !got.DocsRetried || got.Settings["Work folder"] != "H:/Neelitech/Slim_RPA-invoice/tracto/demo/invoice-package" ||
		got.Mapping[0]["Customer code"] != "C001" || got.Summary["listed"] != 9.0 || !got.FinishedAt.Equal(start.Add(time.Hour)) {
		t.Fatalf("round trip: %+v", got)
	}
	if !got.DecidedAt.IsZero() {
		t.Error("decided_at should be empty")
	}
	running, err := s.RunsInState(ctx, StateRunning, StateAwaitingApproval)
	if err != nil || len(running) != 1 {
		t.Fatalf("RunsInState: %d %v", len(running), err)
	}
	if _, err := s.Run(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing run: %v", err)
	}
	if err := s.SaveRun(ctx, Run{ID: "nope"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("save missing run: %v", err)
	}
}

func TestReportsInvoicesExceptions(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	if err := s.CreateRun(ctx, Run{ID: "R1", StartedAt: time.Now(), Phase: "Reports", State: StateRunning}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveReport(ctx, Report{RunID: "R1", SheetRow: 2, CompanyCode: "1000", CustomerCode: "*", BillingFrom: "2026-10-01", BillingTo: "2026-10-31"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveReport(ctx, Report{RunID: "R1", SheetRow: 2, CompanyCode: "1000", CustomerCode: "*", Status: "Done", ListPath: "x.csv", InvoiceCount: 5}); err != nil {
		t.Fatal(err)
	}
	reps, _ := s.Reports(ctx, "R1")
	if len(reps) != 1 || reps[0].InvoiceCount != 5 || reps[0].ListPath != "x.csv" {
		t.Fatalf("reports %+v", reps)
	}

	sent := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	for i, n := range []string{"INV10002", "INV10001"} {
		if err := s.SaveInvoice(ctx, Invoice{RunID: "R1", Invoice: n, CompanyCode: "1000", CustomerCode: "C001", SheetRow: 3 - i, Status: "Listed"}); err != nil {
			t.Fatal(err)
		}
	}
	v, err := s.Invoice(ctx, "R1", "INV10001")
	if err != nil {
		t.Fatal(err)
	}
	v.Status, v.MergedPath, v.PageCount, v.SizeBytes, v.MailSentAt = "Mailed", "m.pdf", 5, 48000, sent
	if err := s.SaveInvoice(ctx, v); err != nil {
		t.Fatal(err)
	}
	list, _ := s.Invoices(ctx, "R1")
	if len(list) != 2 || list[0].Invoice != "INV10001" || list[0].Status != "Mailed" || !list[0].MailSentAt.Equal(sent) || list[0].PageCount != 5 {
		t.Fatalf("invoices %+v", list)
	}

	for _, a := range []string{"Validate report", "Find invoice"} {
		if err := s.AddException(ctx, Exception{RunID: "R1", Invoice: "INV10099", Activity: a, Error: "x", At: sent}); err != nil {
			t.Fatal(err)
		}
	}
	ex, _ := s.Exceptions(ctx, "R1")
	if len(ex) != 2 || ex[0].Activity != "Validate report" {
		t.Fatalf("exceptions %+v", ex)
	}
}
