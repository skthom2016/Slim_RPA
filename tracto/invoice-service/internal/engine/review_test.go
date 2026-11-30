package engine

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/store"
)

func TestReviewMailAndDecisions(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	r, err := rg.e.StartRun(ctx, rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	got := rg.waitState(t, r.ID, store.StateAwaitingApproval)

	if len(rg.mail.sent) != 1 {
		t.Fatalf("%d mails sent, want the reviewer mail", len(rg.mail.sent))
	}
	m := rg.mail.sent[0]
	if m.To[0] != "reviewer@contoso.test" || m.Subject != "Invoice packages awaiting review - "+r.ID ||
		!strings.Contains(m.HTMLBody, "http://localhost:5185/runs/"+r.ID+"/approval") ||
		len(m.Attachments) != 1 || m.Attachments[0].Path != filepath.Join(got.RunFolder, ExceptionReport) {
		t.Errorf("reviewer mail %+v", m)
	}

	invs, _ := rg.e.Store.Invoices(ctx, r.ID)
	decisions := map[string]string{}
	for _, v := range invs {
		if v.Status == StatusAwaitingReview {
			decisions[v.Invoice] = StatusApproved
		}
	}
	if len(decisions) != 6 {
		t.Fatalf("%d awaiting review, want 6", len(decisions))
	}
	decisions["INV10002"] = StatusRejected
	partial := map[string]string{"INV10001": StatusApproved}
	refusal(t, rg.e.Decide(ctx, r.ID, partial), http.StatusBadRequest, "DECISION_MISSING")
	if err := rg.e.Decide(ctx, r.ID, decisions); err != nil {
		t.Fatal(err)
	}
	refusal(t, rg.e.Decide(ctx, r.ID, decisions), http.StatusConflict, "ALREADY_DECIDED")
	refusal(t, rg.e.Decide(ctx, "RUN-NOPE", decisions), http.StatusNotFound, "RUN_NOT_FOUND")

	jobs := rg.orch.jobs("invoice-release-main")
	if len(jobs) != 1 || jobs[0].Params["runId"] != r.ID {
		t.Errorf("release jobs %+v", jobs)
	}
	v, _ := rg.e.Store.Invoice(ctx, r.ID, "INV10002")
	if v.Decision != StatusRejected || v.Status != StatusRejected || v.DecidedAt.IsZero() {
		t.Errorf("INV10002 %+v", v)
	}
}

func TestReviewMailFailureKeepsTheRunInReview(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	rg.mail.fail = func(m mail.Message, attempt int) error {
		return &mail.Error{Code: mail.CodeAuthFailed, Message: "Microsoft refused the application sign-in (401)"}
	}
	r, err := rg.e.StartRun(ctx, rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	rg.e.Wait()
	got, _ := rg.e.Store.Run(ctx, r.ID)
	if got.State != store.StateRunning || got.Phase != PhaseReview || !strings.Contains(got.Message, "Reviewer mail not sent: MAIL_AUTH_FAILED") ||
		!strings.Contains(got.Message, "resumeRunId="+r.ID) {
		t.Fatalf("state %s phase %s message %q", got.State, got.Phase, got.Message)
	}
	if rg.mail.tries["Invoice packages awaiting review - "+r.ID] != 2 {
		t.Errorf("tries %v, want the send and one retry", rg.mail.tries)
	}
	refusal(t, rg.e.Decide(ctx, r.ID, map[string]string{}), http.StatusConflict, "NOT_AWAITING_APPROVAL")

	// With the mail working again, resuming sends it and the run waits for approval.
	rg.mail.fail = nil
	if _, err := rg.e.Resume(ctx, r.ID, testCreds); err != nil {
		t.Fatal(err)
	}
	rg.waitState(t, r.ID, store.StateAwaitingApproval)
}

func TestSendWithRetryNeedsCredentials(t *testing.T) {
	e := &Engine{Mail: &fakeMail{}, RetryWait: time.Millisecond}
	e.init()
	if err := e.sendWithRetry(context.Background(), "RUN-X", mail.Message{}); err == nil {
		t.Fatal("no error without credentials")
	}
}
