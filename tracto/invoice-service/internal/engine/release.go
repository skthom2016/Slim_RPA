package engine

import (
	"context"
	"errors"
	"html"
	"net/http"
	"strings"
	"time"

	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/store"
)

const (
	ActFindRecipient = "Find recipient"
	ActSendMail      = "Send mail"
)

// Release starts steps 16 to 20 for a run whose decisions are in. It is called by
// invoice-release-main with the mail credentials, and returns at once.
func (e *Engine) Release(ctx context.Context, runID string, creds mail.Creds) (store.Run, error) {
	e.init()
	if f := creds.Missing(); f != "" {
		return store.Run{}, refuse(http.StatusBadRequest, "MAIL_SETTINGS_MISSING", "%s is empty", f)
	}
	r, err := e.Store.Run(ctx, runID)
	if errors.Is(err, store.ErrNotFound) {
		return store.Run{}, refuse(http.StatusNotFound, "RUN_NOT_FOUND", "no run %s", runID)
	}
	if err != nil {
		return store.Run{}, err
	}
	if r.State != store.StateAwaitingApproval || r.DecidedAt.IsZero() {
		return r, refuse(http.StatusConflict, "NOT_DECIDED", "%s has no submitted decisions to release (state %s, phase %s)", runID, r.State, r.Phase)
	}
	e.setCreds(runID, creds)
	r.State, r.Phase, r.Message = store.StateRunning, PhaseRelease, ""
	if err := e.Store.SaveRun(ctx, r); err != nil {
		return r, err
	}
	e.Log.Printf("%s: release started", runID)
	e.startLoop(runID)
	return r, nil
}

// recipient finds the client's address in the Customer_Mapping rows read at the start.
func recipient(r *store.Run, company, customer string) (email, client string) {
	for _, m := range r.Mapping {
		if strings.TrimSpace(m["Company code"]) == company && strings.TrimSpace(m["Customer code"]) == customer {
			return strings.TrimSpace(m["Client email"]), strings.TrimSpace(m["Client name"])
		}
	}
	return "", ""
}

// period describes the billing period of the invoice's report: "October 2026" for a whole
// month, otherwise "01 Oct 2026 to 15 Oct 2026".
func period(reports []store.Report, company string) string {
	for _, rep := range reports {
		if rep.CompanyCode != company {
			continue
		}
		from, err1 := time.Parse("2006-01-02", rep.BillingFrom)
		to, err2 := time.Parse("2006-01-02", rep.BillingTo)
		if err1 != nil || err2 != nil {
			return rep.BillingFrom + " to " + rep.BillingTo
		}
		if from.Day() == 1 && to.Equal(from.AddDate(0, 1, -1)) {
			return from.Format("January 2006")
		}
		return from.Format("02 Jan 2006") + " to " + to.Format("02 Jan 2006")
	}
	return ""
}

// fill replaces {invoice}, {client} and {period} in a template.
func fill(tmpl, invoice, client, per string) string {
	return strings.NewReplacer("{invoice}", invoice, "{client}", client, "{period}", per).Replace(tmpl)
}

// textToHTML turns the plain-text body template into HTML, keeping its line breaks.
func textToHTML(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), `\n`, "\n")
	return "<p>" + strings.ReplaceAll(html.EscapeString(s), "\n", "<br>") + "</p>"
}

// release mails every approved package to its client, then retries the failed ones once.
func (e *Engine) release(ctx context.Context, r *store.Run) (string, error) {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return "", err
	}
	reports, err := e.Store.Reports(ctx, r.ID)
	if err != nil {
		return "", err
	}
	creds, _ := e.credsFor(r.ID)
	send := func(v *store.Invoice) {
		to, client := recipient(r, v.CompanyCode, v.CustomerCode)
		if client == "" {
			client = v.Client
		}
		per := period(reports, v.CompanyCode)
		err := e.Mail.Send(ctx, creds, mail.Message{
			To:          []string{to},
			Subject:     fill(r.Settings[SettingSubject], v.Invoice, client, per),
			HTMLBody:    textToHTML(fill(r.Settings[SettingBody], v.Invoice, client, per)),
			Attachments: []mail.Attachment{{Name: v.Invoice + ".pdf", Path: v.MergedPath}},
		})
		v.MailTo = to
		if err != nil {
			v.Status, v.MailStatus, v.MailError = StatusMailFailed, StatusMailFailed, err.Error()
			e.Log.Printf("%s: mail for %s to %s failed: %v", r.ID, v.Invoice, to, err)
			return
		}
		v.Status, v.MailStatus, v.MailError, v.MailSentAt = StatusMailed, StatusMailed, "", e.Now()
		e.Log.Printf("%s: %s mailed to %s", r.ID, v.Invoice, to)
	}

	var failed []int
	for i := range invs {
		v := &invs[i]
		if v.Decision != StatusApproved || v.MailStatus == StatusMailed || v.MailStatus == "NoRecipient" {
			continue
		}
		if to, _ := recipient(r, v.CompanyCode, v.CustomerCode); to == "" {
			v.MailStatus, v.FailedActivity = "NoRecipient", ActFindRecipient
			v.Error = "No client email for " + v.CompanyCode + "/" + v.CustomerCode
			v.ErrorAt = e.Now()
			e.exception(ctx, r.ID, v.Invoice, ActFindRecipient, v.Error)
		} else {
			send(v)
			if v.MailStatus == StatusMailFailed {
				failed = append(failed, i)
			}
		}
		if err := e.Store.SaveInvoice(ctx, *v); err != nil {
			return "", err
		}
	}
	if len(failed) > 0 {
		time.Sleep(e.RetryWait)
		for _, i := range failed {
			v := &invs[i]
			send(v)
			if v.MailStatus == StatusMailFailed {
				v.FailedActivity, v.Error, v.ErrorAt = ActSendMail, v.MailError, e.Now()
				e.exception(ctx, r.ID, v.Invoice, ActSendMail, v.MailError)
			}
			if err := e.Store.SaveInvoice(ctx, *v); err != nil {
				return "", err
			}
		}
	}
	return PhaseArchive, nil
}
