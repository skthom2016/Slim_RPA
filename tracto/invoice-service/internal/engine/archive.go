package engine

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"

	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/store"
)

func archiveDir(r *store.Run) string { return filepath.Join(r.WorkFolder, "Archive") }

func reportsArchiveDir(r *store.Run) string {
	return filepath.Join(archiveDir(r), "_reports", r.StartedAt.Format("2006-01-02"), r.ID)
}

// safeName makes a client name usable as a folder name.
func safeName(s string) string {
	s = strings.Map(func(c rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, c) || c < 32 {
			return '_'
		}
		return c
	}, strings.TrimSpace(s))
	s = strings.TrimRight(s, ". ")
	if s == "" {
		return "Unknown client"
	}
	return s
}

// archive moves every package (mailed, rejected or not mailed) to Archive\<client>\<invoice>\<date>\
// and copies the run's workbooks and lists to Archive\_reports\<date>\<runId>\.
func (e *Engine) archive(ctx context.Context, r *store.Run) (string, error) {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return "", err
	}
	date := e.Now().Format("2006-01-02")
	for i := range invs {
		v := &invs[i]
		if !isPackaged(*v) || v.ArchivePath != "" {
			continue
		}
		dst := filepath.Join(archiveDir(r), safeName(v.Client), v.Invoice, date)
		if _, err := os.Stat(dst); err == nil { // archived already today by an earlier run
			dst = filepath.Join(archiveDir(r), safeName(v.Client), v.Invoice, date+"_"+r.ID)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := os.Rename(v.PackageFolder, dst); err != nil {
			return "", fmt.Errorf("archiving %s: %w", v.Invoice, err)
		}
		v.ArchivePath, v.Status = dst, StatusArchived
		if err := e.Store.SaveInvoice(ctx, *v); err != nil {
			return "", err
		}
	}
	_ = os.Remove(packagesDir(r)) // only when nothing is left in it

	// The exception report now has the decisions, mail results and archive paths.
	if err := e.writeExceptionReport(ctx, r); err != nil {
		return "", fmt.Errorf("writing the exception report: %w", err)
	}
	dst := reportsArchiveDir(r)
	if err := os.MkdirAll(filepath.Join(dst, "reports"), 0o755); err != nil {
		return "", err
	}
	for _, f := range []string{"invoice-batch.xlsx", ExceptionReport} {
		if err := copyFile(filepath.Join(r.RunFolder, f), filepath.Join(dst, f)); err != nil {
			return "", fmt.Errorf("archiving %s: %w", f, err)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(r.RunFolder, "reports")); err == nil {
		for _, en := range entries {
			if !en.IsDir() {
				_ = copyFile(filepath.Join(r.RunFolder, "reports", en.Name()), filepath.Join(dst, "reports", en.Name()))
			}
		}
	}
	e.Log.Printf("%s: archived to %s", r.ID, archiveDir(r))
	return PhaseSummary, nil
}

var summaryMail = template.Must(template.New("summary").Parse(`<p>The invoice run <b>{{.RunID}}</b> has finished.</p>
<table cellpadding="4" style="border-collapse:collapse">
<tr><td>Invoices identified</td><td><b>{{.Identified}}</b></td></tr>
<tr><td>Processed successfully</td><td><b>{{.Processed}}</b></td></tr>
<tr><td>Approved / rejected</td><td><b>{{.Approved}} / {{.Rejected}}</b></td></tr>
<tr><td>Emails sent</td><td><b>{{.Mailed}}</b></td></tr>
<tr><td>With exceptions</td><td><b>{{.Exceptions}}</b></td></tr>
<tr><td>Total processing time</td><td><b>{{.Time}}</b></td></tr>
<tr><td>Archive</td><td>{{.Archive}}</td></tr>
<tr><td>Exception report</td><td>{{.Report}}</td></tr>
</table>
<p>The exception report is attached.</p>`))

// summary mails the execution summary to the internal team and ends the run.
func (e *Engine) summary(ctx context.Context, r *store.Run) (string, error) {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return "", err
	}
	exc, err := e.Store.Exceptions(ctx, r.ID)
	if err != nil {
		return "", err
	}
	processed, approved, rejected, mailed := 0, 0, 0, 0
	for _, v := range invs {
		if isPackaged(v) {
			processed++
		}
		switch v.Decision {
		case StatusApproved:
			approved++
		case StatusRejected:
			rejected++
		}
		if v.MailStatus == StatusMailed {
			mailed++
		}
	}
	withExc := invoicesWithExceptions(exc)
	report := filepath.Join(reportsArchiveDir(r), ExceptionReport)
	took := duration(e.Now().Sub(r.StartedAt))
	data := map[string]any{
		"RunID": r.ID, "Identified": len(invs), "Processed": processed, "Approved": approved, "Rejected": rejected,
		"Mailed": mailed, "Exceptions": len(withExc), "Time": took, "Archive": archiveDir(r), "Report": report,
	}
	s := r.Summary
	if s == nil {
		s = map[string]any{}
	}
	for k, v := range map[string]any{"identified": len(invs), "processed": processed, "approved": approved, "rejected": rejected,
		"mailed": mailed, "withExceptions": len(withExc), "processingTime": took, "archive": archiveDir(r), "exceptionReport": report} {
		s[k] = v
	}
	r.Summary = s

	var body bytes.Buffer
	_ = summaryMail.Execute(&body, data)
	err = e.sendWithRetry(ctx, r.ID, mail.Message{
		To:          []string{r.Settings[SettingTeam]},
		Subject:     "Invoice run " + r.ID + " completed",
		HTMLBody:    body.String(),
		Attachments: []mail.Attachment{{Path: report}},
	})
	if err != nil {
		e.Log.Printf("%s: summary mail not sent: %v", r.ID, err)
		s["summaryMail"] = "not sent: " + err.Error()
		r.Message = "Summary mail not sent: " + err.Error()
	} else {
		s["summaryMail"] = "sent to " + r.Settings[SettingTeam]
		e.Log.Printf("%s: summary mailed to %s", r.ID, r.Settings[SettingTeam])
	}
	if err := e.Store.SaveRun(ctx, *r); err != nil {
		return "", err
	}
	return PhaseDone, nil
}
