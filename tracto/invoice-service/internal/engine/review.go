package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"time"

	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/store"
)

// sendWithRetry sends a message, and once more after RetryWait if the first send fails.
func (e *Engine) sendWithRetry(ctx context.Context, runID string, m mail.Message) error {
	creds, ok := e.credsFor(runID)
	if !ok {
		return errors.New("mail credentials needed")
	}
	err := e.Mail.Send(ctx, creds, m)
	if err == nil {
		return nil
	}
	e.Log.Printf("%s: mail %q failed, retrying in %s: %v", runID, m.Subject, e.RetryWait, err)
	time.Sleep(e.RetryWait)
	return e.Mail.Send(ctx, creds, m)
}

var reviewMail = template.Must(template.New("review").Parse(`<p>Invoice packages are ready for review.</p>
<table cellpadding="4" style="border-collapse:collapse">
<tr><td>Run</td><td><b>{{.RunID}}</b></td></tr>
<tr><td>Invoices listed</td><td>{{.Listed}}</td></tr>
<tr><td>Packages to review</td><td>{{.Packages}}</td></tr>
<tr><td>Invoices with exceptions</td><td>{{.Exceptions}}</td></tr>
</table>
<p><a href="{{.Link}}">Open the approval page</a> to approve or reject each package.</p>
<p>The exception report is attached.</p>`))

// review marks every merged invoice as awaiting review and mails the reviewer the approval link.
func (e *Engine) review(ctx context.Context, r *store.Run) (string, error) {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return "", err
	}
	packages, withExc := 0, 0
	for _, v := range invs {
		switch v.Status {
		case StatusMerged:
			v.Status = StatusAwaitingReview
			if err := e.Store.SaveInvoice(ctx, v); err != nil {
				return "", err
			}
			packages++
		case StatusAwaitingReview:
			packages++
		case StatusException:
			withExc++
		}
	}
	var body bytes.Buffer
	_ = reviewMail.Execute(&body, map[string]any{
		"RunID": r.ID, "Listed": len(invs), "Packages": packages, "Exceptions": withExc,
		"Link": e.PublicURL + "/runs/" + r.ID + "/approval",
	})
	msg := mail.Message{
		To:          []string{r.Settings[SettingReviewer]},
		Subject:     "Invoice packages awaiting review - " + r.ID,
		HTMLBody:    body.String(),
		Attachments: []mail.Attachment{{Path: filepath.Join(r.RunFolder, ExceptionReport)}},
	}
	if err := e.sendWithRetry(ctx, r.ID, msg); err != nil {
		r.Message = "Reviewer mail not sent: " + err.Error() + ". Run invoice-main with resumeRunId=" + r.ID + " to send it again."
		e.Log.Printf("%s: %s", r.ID, r.Message)
		return "", e.Store.SaveRun(ctx, *r) // stays in Review
	}
	e.Log.Printf("%s: reviewer mail sent to %s (%d package(s))", r.ID, r.Settings[SettingReviewer], packages)
	return PhaseAwaitingApproval, nil
}

// Decide records the reviewer's decisions (invoice -> "Approved" or "Rejected") for every
// package and queues invoice-release-main.
func (e *Engine) Decide(ctx context.Context, runID string, decisions map[string]string) error {
	e.init()
	r, err := e.Store.Run(ctx, runID)
	if errors.Is(err, store.ErrNotFound) {
		return refuse(http.StatusNotFound, "RUN_NOT_FOUND", "no run %s", runID)
	}
	if err != nil {
		return err
	}
	if !r.DecidedAt.IsZero() {
		return refuse(http.StatusConflict, "ALREADY_DECIDED", "the decisions for %s were submitted at %s", runID, r.DecidedAt.Format("2006-01-02 15:04:05"))
	}
	if r.State != store.StateAwaitingApproval {
		return refuse(http.StatusConflict, "NOT_AWAITING_APPROVAL", "%s is not awaiting approval (state %s, phase %s)", runID, r.State, r.Phase)
	}
	invs, err := e.Store.Invoices(ctx, runID)
	if err != nil {
		return err
	}
	var pending []store.Invoice
	for _, v := range invs {
		if v.Status == StatusAwaitingReview {
			d := decisions[v.Invoice]
			if d != StatusApproved && d != StatusRejected {
				return refuse(http.StatusBadRequest, "DECISION_MISSING", "Choose Approve or Reject for every package (%s has none)", v.Invoice)
			}
			pending = append(pending, v)
		}
	}
	now := e.Now()
	for _, v := range pending {
		v.Decision, v.DecidedAt, v.Status = decisions[v.Invoice], now, decisions[v.Invoice]
		if err := e.Store.SaveInvoice(ctx, v); err != nil {
			return err
		}
	}
	r.DecidedAt = now
	if err := e.Store.SaveRun(ctx, r); err != nil {
		return err
	}
	if _, err := e.Orch.QueueJob(ctx, "invoice-release-main", "latest", map[string]string{"runId": runID}, runID); err != nil {
		return fmt.Errorf("decisions saved, but invoice-release-main could not be queued: %w", err)
	}
	e.Log.Printf("%s: %d decision(s) recorded; release queued", runID, len(pending))
	return nil
}
