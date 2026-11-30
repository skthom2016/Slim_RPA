package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"tracto/invoice-service/internal/pdf"
	"tracto/invoice-service/internal/store"
	"tracto/invoice-service/internal/xlsx"
)

const (
	ActMerge        = "Merge"
	ExceptionReport = "Exception_Report.xlsx"
)

// Invoice statuses after the documents phases.
const (
	StatusMerged         = "Merged"
	StatusAwaitingReview = "AwaitingReview"
	StatusApproved       = "Approved"
	StatusRejected       = "Rejected"
	StatusMailed         = "Mailed"
	StatusMailFailed     = "MailFailed"
	StatusArchived       = "Archived"
)

// packaging merges every packaged invoice, reconciles the reports against the packages, writes
// the exception report and opens the packages folder on the desktop.
func (e *Engine) packaging(ctx context.Context, r *store.Run) (string, error) {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return "", err
	}
	for i := range invs {
		v := &invs[i]
		if v.Status != StatusPackaged {
			continue
		}
		if err := e.merge(r, v); err != nil {
			v.Status, v.FailedActivity, v.Error, v.ErrorAt = StatusException, ActMerge, err.Error(), e.Now()
			e.exception(ctx, r.ID, v.Invoice, ActMerge, v.Error)
			if ferr := e.fileException(r, v); ferr != nil {
				return "", ferr
			}
			for _, d := range documents {
				_ = copyFile(*d.pathOf(v), filepath.Join(exceptionsDir(r), v.Invoice, d.File))
			}
		}
		if err := e.Store.SaveInvoice(ctx, *v); err != nil {
			return "", err
		}
	}

	rec, err := e.reconcile(ctx, r)
	if err != nil {
		return "", err
	}
	r.Summary = rec.summary(r)
	if err := e.Store.SaveRun(ctx, *r); err != nil {
		return "", err
	}
	if err := e.writeExceptionReport(ctx, r); err != nil {
		return "", fmt.Errorf("writing the exception report: %w", err)
	}
	if rec.Matched > 0 {
		if _, err := e.Orch.QueueJob(ctx, "invoice-open-folder", "latest",
			map[string]string{"folder": filepath.FromSlash(packagesDir(r))}, r.ID); err != nil {
			e.Log.Printf("%s: opening the packages folder: %v", r.ID, err) // only a convenience
		}
	}
	e.Log.Printf("%s: %d matched, %d missing, %d unmatched", r.ID, rec.Matched, rec.Missing, rec.Unmatched)
	return PhaseReview, nil
}

// merge joins the four documents in order into <package folder>/<invoice>.pdf and checks it.
func (e *Engine) merge(r *store.Run, v *store.Invoice) error {
	var files []string
	sum := 0
	for _, d := range documents {
		p := *d.pathOf(v)
		info, err := pdf.Check(p)
		if err != nil {
			return fmt.Errorf("%s cannot be merged: %v", d.Name, err)
		}
		sum += info.Pages
		files = append(files, p)
	}
	out := filepath.Join(v.PackageFolder, v.Invoice+".pdf")
	if err := pdf.Merge(files, out); err != nil {
		return fmt.Errorf("the merge failed: %v", err)
	}
	if err := pdf.SetInfo(out, "Invoice package "+v.Invoice, v.Invoice); err != nil {
		return fmt.Errorf("the merged file cannot be labelled: %v", err)
	}
	info, err := pdf.Check(out)
	switch {
	case err != nil:
		return fmt.Errorf("the merged file does not open: %v", err)
	case info.Pages != sum:
		return fmt.Errorf("the merged file has %d pages, the documents %d", info.Pages, sum)
	case info.Size == 0:
		return fmt.Errorf("the merged file is empty")
	}
	v.Status, v.MergedPath, v.PageCount, v.SizeBytes = StatusMerged, out, info.Pages, info.Size
	return nil
}

// recon is one line of the reconciliation.
type recon struct {
	Invoice, Result, Reason string
}

type reconciliation struct {
	Lines                       []recon
	Matched, Missing, Unmatched int
}

// isPackaged reports whether the invoice has a merged package (at any later status).
func isPackaged(v store.Invoice) bool { return v.MergedPath != "" && v.Status != StatusException }

// reconcile compares the invoices of the reports with the merged packages in the run's packages
// folder.
func (e *Engine) reconcile(ctx context.Context, r *store.Run) (reconciliation, error) {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return reconciliation{}, err
	}
	var rec reconciliation
	inReport := map[string]bool{}
	for _, v := range invs {
		inReport[v.Invoice] = true
		if isPackaged(v) {
			if _, err := os.Stat(v.MergedPath); err == nil || v.ArchivePath != "" {
				rec.Lines = append(rec.Lines, recon{v.Invoice, "Matched", ""})
				rec.Matched++
				continue
			}
		}
		reason := v.Error
		if reason == "" {
			reason = "no merged package"
		}
		rec.Lines = append(rec.Lines, recon{v.Invoice, "Missing package", reason})
		rec.Missing++
	}
	entries, _ := os.ReadDir(packagesDir(r))
	for _, en := range entries {
		if !en.IsDir() || inReport[en.Name()] {
			continue
		}
		if _, err := os.Stat(filepath.Join(packagesDir(r), en.Name(), en.Name()+".pdf")); err == nil {
			rec.Lines = append(rec.Lines, recon{en.Name(), "Unmatched", "a package with no line in any report"})
			rec.Unmatched++
		}
	}
	return rec, nil
}

func (rec reconciliation) summary(r *store.Run) map[string]any {
	s := r.Summary
	if s == nil {
		s = map[string]any{}
	}
	s["matched"], s["missingPackage"], s["unmatched"] = rec.Matched, rec.Missing, rec.Unmatched
	return s
}

// writeExceptionReport writes <run folder>/Exception_Report.xlsx from the database: Summary,
// Processed, Exceptions and Reconciliation.
func (e *Engine) writeExceptionReport(ctx context.Context, r *store.Run) error {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return err
	}
	exc, err := e.Store.Exceptions(ctx, r.ID)
	if err != nil {
		return err
	}
	reps, err := e.Store.Reports(ctx, r.ID)
	if err != nil {
		return err
	}
	rec, err := e.reconcile(ctx, r)
	if err != nil {
		return err
	}

	merged, approved, rejected, mailed := 0, 0, 0, 0
	var processed [][]string
	for _, v := range invs {
		if !isPackaged(v) {
			continue
		}
		merged++
		switch v.Decision {
		case "Approved":
			approved++
		case "Rejected":
			rejected++
		}
		sent := ""
		if !v.MailSentAt.IsZero() {
			sent = v.MailSentAt.Format("2006-01-02 15:04:05")
			mailed++
		}
		file := v.MergedPath
		if v.ArchivePath != "" {
			file = filepath.Join(v.ArchivePath, v.Invoice+".pdf")
		}
		processed = append(processed, []string{v.Invoice, v.CompanyCode, v.CustomerCode, v.Client,
			strconv.Itoa(v.PageCount), strconv.FormatInt((v.SizeBytes+1023)/1024, 10), filepath.ToSlash(file),
			v.Decision, v.MailTo, sent, v.MailStatus})
	}
	var exceptions [][]string
	for _, x := range exc {
		exceptions = append(exceptions, []string{x.Invoice, x.Activity, x.Error, x.At.Format("2006-01-02 15:04:05")})
	}
	var reconRows [][]string
	sort.SliceStable(rec.Lines, func(i, j int) bool { return rec.Lines[i].Result < rec.Lines[j].Result })
	for _, l := range rec.Lines {
		reconRows = append(reconRows, []string{l.Invoice, l.Result, l.Reason})
	}
	withExceptions := invoicesWithExceptions(exc)
	end := r.FinishedAt
	if end.IsZero() {
		end = e.Now()
	}
	summary := [][]string{
		{"Run id", r.ID},
		{"Started", r.StartedAt.Format("2006-01-02 15:04:05")},
		{"Reports run", strconv.Itoa(len(reps))},
		{"Invoices listed", strconv.Itoa(len(invs))},
		{"Merged", strconv.Itoa(merged)},
		{"Approved", strconv.Itoa(approved)},
		{"Rejected", strconv.Itoa(rejected)},
		{"Emails sent", strconv.Itoa(mailed)},
		{"Invoices with exceptions", strconv.Itoa(len(withExceptions))},
		{"Exceptions recorded", strconv.Itoa(len(exc))},
		{"Matched", strconv.Itoa(rec.Matched)},
		{"Missing package", strconv.Itoa(rec.Missing)},
		{"Unmatched", strconv.Itoa(rec.Unmatched)},
		{"Processing time", duration(end.Sub(r.StartedAt))},
	}
	return xlsx.Write(filepath.Join(r.RunFolder, ExceptionReport), []xlsx.Sheet{
		{Name: "Summary", Header: []string{"Item", "Value"}, Rows: summary, Widths: []float64{28, 40}},
		{Name: "Processed", Header: []string{"Invoice", "Company code", "Customer code", "Client", "Pages", "Size (KB)",
			"Merged file", "Decision", "Mailed to", "Sent at", "Mail status"}, Rows: processed,
			Widths: []float64{12, 14, 15, 22, 8, 10, 80, 11, 28, 20, 12}},
		{Name: "Exceptions", Header: []string{"Invoice", "Failed activity", "Error", "Time"}, Rows: exceptions,
			Widths: []float64{12, 22, 80, 20}},
		{Name: "Reconciliation", Header: []string{"Invoice", "Result", "Reason"}, Rows: reconRows, Widths: []float64{12, 18, 70}},
	})
}

// duration writes a time span as "14 min 32 s".
func duration(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	switch {
	case h > 0:
		return fmt.Sprintf("%d h %d min %d s", h, m, s)
	case m > 0:
		return fmt.Sprintf("%d min %d s", m, s)
	}
	return fmt.Sprintf("%d s", s)
}

// invoicesWithExceptions is the set of invoices that had a problem of their own. A duplicate
// line in a report is not one: the invoice itself was kept and processed.
func invoicesWithExceptions(exc []store.Exception) map[string]bool {
	out := map[string]bool{}
	for _, x := range exc {
		if x.Invoice != "" && x.Activity != ActValidateReport {
			out[x.Invoice] = true
		}
	}
	return out
}
