package engine

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/store"
)

// toApproval starts a run, waits for approval and decides: every package approved except reject.
func toApproval(t *testing.T, rg *rig, reject ...string) string {
	t.Helper()
	ctx := context.Background()
	r, err := rg.e.StartRun(ctx, rg.config, testCreds)
	if err != nil {
		t.Fatal(err)
	}
	rg.waitState(t, r.ID, store.StateAwaitingApproval)
	invs, _ := rg.e.Store.Invoices(ctx, r.ID)
	d := map[string]string{}
	for _, v := range invs {
		if v.Status == StatusAwaitingReview {
			d[v.Invoice] = StatusApproved
		}
	}
	for _, n := range reject {
		d[n] = StatusRejected
	}
	if err := rg.e.Decide(ctx, r.ID, d); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func TestReleaseMailsApprovedPackages(t *testing.T) {
	rg := newRig(t)
	ctx := context.Background()
	rg.mail.fail = func(m mail.Message, attempt int) error {
		switch {
		case strings.Contains(m.Subject, "INV10003") && attempt == 1:
			return &mail.Error{Code: mail.CodeSendFailed, Message: "Microsoft Graph answered 503 to the send"}
		case strings.Contains(m.Subject, "INV10004"):
			return &mail.Error{Code: mail.CodeSendFailed, Message: "Microsoft Graph answered 400 to the send"}
		}
		return nil
	}
	id := toApproval(t, rg, "INV10002")

	_, err := rg.e.Release(ctx, id, mail.Creds{})
	refusal(t, err, http.StatusBadRequest, "MAIL_SETTINGS_MISSING")
	if _, err := rg.e.Release(ctx, id, testCreds); err != nil {
		t.Fatal(err)
	}
	rg.waitState(t, id, store.StateCompleted)
	_, err = rg.e.Release(ctx, id, testCreds)
	refusal(t, err, http.StatusConflict, "NOT_DECIDED")

	byInv := map[string]mail.Message{}
	for _, m := range rg.mail.sent {
		for _, n := range []string{"INV10001", "INV10003", "INV10007"} {
			if strings.HasPrefix(m.Subject, "Invoice "+n+" ") {
				byInv[n] = m
			}
		}
	}
	m := byInv["INV10001"]
	if m.Subject != "Invoice INV10001 - Astqeria Logixtics - October 2026" || m.To[0] != "client@example.com" ||
		m.Attachments[0].Name != "INV10001.pdf" || !strings.Contains(m.HTMLBody, "Dear Astqeria Logixtics,<br><br>Invoice INV10001 for October 2026.") {
		t.Errorf("client mail %+v", m)
	}
	if len(byInv) != 3 {
		t.Errorf("mails for %v", rg.mail.subjects())
	}

	invs, _ := rg.e.Store.Invoices(ctx, id)
	got := map[string]store.Invoice{}
	for _, v := range invs {
		got[v.Invoice] = v
	}
	for _, n := range []string{"INV10001", "INV10003", "INV10007"} {
		if v := got[n]; v.MailStatus != StatusMailed || v.MailSentAt.IsZero() || v.MailTo != "client@example.com" {
			t.Errorf("%s: %s at %v to %s", n, v.MailStatus, v.MailSentAt, v.MailTo)
		}
	}
	if v := got["INV10004"]; v.MailStatus != StatusMailFailed || v.FailedActivity != ActSendMail {
		t.Errorf("INV10004: %+v", v)
	}
	if v := got["INV10008"]; v.MailStatus != "NoRecipient" || v.FailedActivity != ActFindRecipient || !v.MailSentAt.IsZero() {
		t.Errorf("INV10008: %+v", v)
	}
	if v := got["INV10002"]; v.Decision != StatusRejected || v.MailStatus != "" {
		t.Errorf("rejected INV10002 was mailed: %+v", v)
	}
	ex := exceptionTexts(t, rg, id)
	if !contains(ex, "Find recipient: INV10008 No client email for 2000/C006") || !contains(ex, "Send mail: INV10004 MAIL_SEND_FAILED") {
		t.Errorf("exceptions %v", ex)
	}
	if rg.mail.tries["Invoice INV10003 - Blueqfin Retzail - October 2026"] != 2 {
		t.Errorf("INV10003 tries %v", rg.mail.tries)
	}
}

func TestPeriodAndTemplates(t *testing.T) {
	reps := []store.Report{{CompanyCode: "1000", BillingFrom: "2026-10-01", BillingTo: "2026-10-31"},
		{CompanyCode: "2000", BillingFrom: "2026-10-01", BillingTo: "2026-10-15"}}
	if p := period(reps, "1000"); p != "October 2026" {
		t.Errorf("whole month: %q", p)
	}
	if p := period(reps, "2000"); p != "01 Oct 2026 to 15 Oct 2026" {
		t.Errorf("part month: %q", p)
	}
	if h := textToHTML(`Dear <A&B>,\nLine`); h != "<p>Dear &lt;A&amp;B&gt;,<br>Line</p>" {
		t.Errorf("html %q", h)
	}
}
