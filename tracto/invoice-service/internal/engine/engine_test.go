package engine

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/store"
	"tracto/invoice-service/internal/xlsx"
)

func TestStartRunCreatesFoldersWorkbookAndReports(t *testing.T) {
	rg := newRig(t)
	r, err := rg.e.StartRun(context.Background(), rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	rg.e.Wait()
	if r.ID != "RUN-20261130-081500" {
		t.Errorf("run id %s", r.ID)
	}
	for _, d := range []string{"", "reports", "downloads"} {
		if _, err := os.Stat(filepath.Join(rg.work, "Runs", r.ID, d)); err != nil {
			t.Errorf("folder %q: %v", d, err)
		}
	}
	rows, err := xlsx.Read(filepath.Join(r.RunFolder, "invoice-batch.xlsx"), "Reports")
	if err != nil {
		t.Fatal(err)
	}
	// Two active rows; blank customer -> "*", blank dates -> the previous calendar month.
	if len(rows) != 3 || rows[1][0] != "1000" || rows[1][1] != "*" || rows[1][2] != "2026-10-01" || rows[1][3] != "2026-10-31" || rows[2][0] != "2000" {
		t.Fatalf("Reports sheet %v", rows)
	}
	reps, _ := rg.e.Store.Reports(context.Background(), r.ID)
	if len(reps) != 2 || reps[1].SheetRow != 3 {
		t.Fatalf("reports %+v", reps)
	}
	got, _ := rg.e.Store.Run(context.Background(), r.ID)
	if got.Settings[SettingReviewer] != "reviewer@contoso.test" || len(got.Mapping) != 4 {
		t.Errorf("settings %v mapping %d", got.Settings, len(got.Mapping))
	}
}

func TestRunIDIsUniqueWithinASecond(t *testing.T) {
	rg := newRig(t)
	a, err := rg.e.StartRun(context.Background(), rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	rg.waitState(t, a.ID, store.StateAwaitingApproval)
	b, err := rg.e.StartRun(context.Background(), rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	rg.e.Wait()
	if b.ID != a.ID+"-2" {
		t.Errorf("second id %s", b.ID)
	}
}

func refusal(t *testing.T, err error, status int, code string) {
	t.Helper()
	e, ok := errors.AsType[*Error](err)
	if !ok || e.Status != status || e.Code != code {
		t.Fatalf("want %d %s, got %v", status, code, err)
	}
}

func TestStartRunRefusals(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	_, err := rg.e.StartRun(ctx, rg.config, mail.Creds{TenantID: "t"})
	refusal(t, err, http.StatusBadRequest, "MAIL_SETTINGS_MISSING")
	_, err = rg.e.StartRun(ctx, "${param.configPath}", testCreds)
	refusal(t, err, http.StatusBadRequest, "CONFIG_INVALID")
	_, err = rg.e.StartRun(ctx, filepath.Join(rg.work, "missing.xlsx"), testCreds)
	refusal(t, err, http.StatusBadRequest, "CONFIG_INVALID")

	rg.writeConfig(t, [][]string{{"1000", "", "", "", "No"}})
	_, err = rg.e.StartRun(ctx, rg.config, testCreds)
	refusal(t, err, http.StatusBadRequest, "CONFIG_INVALID")
	rg.writeConfig(t, [][]string{{"1000", "", "01/10/2026", "", "Yes"}})
	_, err = rg.e.StartRun(ctx, rg.config, testCreds)
	refusal(t, err, http.StatusBadRequest, "CONFIG_INVALID")

	if runs, _ := rg.e.Store.RunsInState(ctx, store.StateRunning, store.StateAwaitingApproval, store.StateFailed); len(runs) != 0 {
		t.Errorf("a refused start saved %d run(s)", len(runs))
	}
}

func TestOnlyOneRunAtATime(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	// A run left Running in the database (as after a crash) blocks a new one.
	if err := rg.e.Store.CreateRun(ctx, store.Run{ID: "RUN-OLD", StartedAt: rg.e.Now(), Phase: PhaseInvoices, State: store.StateRunning}); err != nil {
		t.Fatal(err)
	}
	_, err := rg.e.StartRun(ctx, rg.config, testCreds)
	refusal(t, err, http.StatusConflict, "RUN_ACTIVE")
}

func TestMailPhaseWaitsForCredentialsAfterARestart(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	r, err := rg.e.StartRun(ctx, rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	rg.waitState(t, r.ID, store.StateAwaitingApproval)

	// Put the run back in a mail phase and restart the engine: credentials are gone.
	got, _ := rg.e.Store.Run(ctx, r.ID)
	got.State, got.Phase = store.StateRunning, PhaseReview
	_ = rg.e.Store.SaveRun(ctx, got)
	fresh := &Engine{Store: rg.e.Store, Sheets: rg.sheets, Orch: rg.orch, Mail: rg.mail, Poll: rg.e.Poll, Log: rg.e.Log, Now: rg.e.Now}
	if err := fresh.ResumeAll(ctx); err != nil {
		t.Fatal(err)
	}
	fresh.Wait()
	waiting, _ := fresh.Store.Run(ctx, r.ID)
	if waiting.State != store.StateRunning || waiting.Message != "Mail credentials needed: run invoice-main with resumeRunId="+r.ID {
		t.Fatalf("state %s message %q", waiting.State, waiting.Message)
	}
	if _, err := fresh.Resume(ctx, r.ID, testCreds); err != nil {
		t.Fatal(err)
	}
	rg.waitState(t, r.ID, store.StateAwaitingApproval)

	_, err = fresh.Resume(ctx, "RUN-NOPE", testCreds)
	refusal(t, err, http.StatusNotFound, "RUN_NOT_FOUND")
}
