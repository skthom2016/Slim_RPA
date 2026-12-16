package engine

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tracto/invoice-service/internal/orch"
	"tracto/invoice-service/internal/pdf"
	"tracto/invoice-service/internal/sheets"
	"tracto/invoice-service/internal/store"
)

// Activities named in the exception report.
const (
	ActSignIn            = "Sign in"
	ActFindInvoice       = "Find invoice"
	ActDownloadDocuments = "Download documents"
)

// Invoice statuses during the documents phases.
const (
	StatusListed    = "Listed"
	StatusChecked   = "Checked"
	StatusRetry     = "Retry"
	StatusPackaged  = "Packaged"
	StatusException = "Exception"
)

// document is one of the four documents of an invoice, in merge order.
type document struct {
	Name   string // as on the portal and in the PDF Title
	Column string // column of the Invoices sheet
	File   string // standard file name in the package folder
	Step   int    // the step that downloads it in invoice-docs-child 1.0.1 (used when a run's script cannot be read)
	pathOf func(v *store.Invoice) *string
}

var documents = []document{
	{"Timesheet", "Timesheet", "Timesheet.pdf", 9, func(v *store.Invoice) *string { return &v.TimesheetPath }},
	{"Annexure", "Annexure", "Annexure.pdf", 10, func(v *store.Invoice) *string { return &v.AnnexurePath }},
	{"Draft Invoice", "Draft", "Draft_Invoice.pdf", 11, func(v *store.Invoice) *string { return &v.DraftPath }},
	{"Final Invoice", "Final", "Final_Invoice.pdf", 12, func(v *store.Invoice) *string { return &v.FinalPath }},
}

// docsSteps are the invoice-docs-child steps that mean something to the checks, by step number.
type docsSteps struct {
	findInvoice int         // the wait for the "Invoice <number>" heading
	download    map[int]int // a download step -> index in documents
}

// stepsOfVersion101 are the steps of invoice-docs-child 1.0.1, used when the script a run executed
// cannot be read or recognised.
func stepsOfVersion101() docsSteps {
	ds := docsSteps{findInvoice: 8, download: map[int]int{}}
	for i, d := range documents {
		ds.download[d.Step] = i
	}
	return ds
}

// docsStepsOf finds the steps in a version of invoice-docs-child: the wait for the invoice heading
// and the download of each document, by action and link name. Versions differ only in where these
// steps are (a version slowed for recording has delays in between). ok is false when the script
// does not have the invoice check and all four downloads.
func docsStepsOf(steps []orch.Step) (ds docsSteps, ok bool) {
	ds.download = map[int]int{}
	for _, s := range steps {
		switch {
		case s.Action == "wait" && strings.HasPrefix(s.Name, "Invoice ") && ds.findInvoice == 0:
			ds.findInvoice = s.Number
		case s.Action == "download":
			for i, d := range documents {
				if s.Name == d.Name {
					ds.download[s.Number] = i
				}
			}
		}
	}
	return ds, ds.findInvoice > 0 && len(ds.download) == len(documents)
}

// childSteps returns the steps of the invoice-docs-child version a run executed, or those of 1.0.1.
func (e *Engine) childSteps(ctx context.Context, runID string) docsSteps {
	steps, err := e.Orch.RunSteps(ctx, runID)
	if err != nil {
		e.Log.Printf("reading the script of run %s: %v; using the steps of invoice-docs-child 1.0.1", runID, err)
		return stepsOfVersion101()
	}
	ds, ok := docsStepsOf(steps)
	if !ok {
		e.Log.Printf("the script of run %s has no invoice check and four downloads; using the steps of invoice-docs-child 1.0.1", runID)
		return stepsOfVersion101()
	}
	return ds
}

func (e *Engine) invoicesRequest(ctx context.Context, r *store.Run) (*sheets.ProcessRequest, error) {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	if len(invs) == 0 {
		return nil, nil
	}
	return &sheets.ProcessRequest{
		Source:         batchSource(r, "Invoices"),
		Child:          sheets.Child{ArtifactID: "invoice-docs-child", Version: "latest"},
		Params:         map[string]string{"invoice": "Invoice", "runFolder": "Run folder"},
		Outputs:        map[string]string{"timesheet.path": "Timesheet", "annexure.path": "Annexure", "draft.path": "Draft", "final.path": "Final"},
		StatusColumn:   "Status",
		DoneValues:     []string{"Done", StatusException},
		MessageColumn:  "Result",
		SuccessMessage: "Documents downloaded",
		TimeoutSeconds: 240,
	}, nil
}

// invoicesSkip: no invoice was listed, so there is nothing to download.
func (e *Engine) invoicesSkip(ctx context.Context, r *store.Run) (string, error) {
	return PhasePackaging, nil
}

// invoicesFinish checks the first download of every invoice. Invoices that failed for a missing
// or bad document are retried once; the rest are filed.
func (e *Engine) invoicesFinish(ctx context.Context, r *store.Run, st sheets.BatchStatus) (string, error) {
	retry, err := e.checkDocuments(ctx, r, st, StatusListed)
	if err != nil {
		return "", err
	}
	if retry > 0 && !r.DocsRetried {
		e.Log.Printf("%s: %d invoice(s) to retry", r.ID, retry)
		return PhaseInvoicesRetry, nil
	}
	return PhasePackaging, e.fileDocuments(ctx, r)
}

// retryPrepare clears what the first attempt left for each invoice to retry and marks its row
// pending again.
func (e *Engine) retryPrepare(ctx context.Context, r *store.Run) error {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return err
	}
	var updates []sheets.RowUpdate
	for _, v := range invs {
		if v.Status != StatusRetry {
			continue
		}
		dir := e.downloadsDir(r, v.Invoice)
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("clearing %s: %w", dir, err)
		}
		updates = append(updates, sheets.RowUpdate{Row: v.SheetRow, Values: map[string]string{
			"Status": StatusRetry, "Result": "Retry: " + v.Error, "Timesheet": "", "Annexure": "", "Draft": "", "Final": "",
		}})
	}
	if err := e.Sheets.Update(ctx, batchSource(r, "Invoices"), updates); err != nil {
		return fmt.Errorf("marking rows for retry: %w", err)
	}
	r.DocsRetried = true
	return e.Store.SaveRun(ctx, *r)
}

func (e *Engine) retryFinish(ctx context.Context, r *store.Run, st sheets.BatchStatus) (string, error) {
	if _, err := e.checkDocuments(ctx, r, st, StatusRetry); err != nil {
		return "", err
	}
	return PhasePackaging, e.fileDocuments(ctx, r)
}

// checkDocuments looks at every invoice in status `from` after a documents batch. It returns how
// many are left in status Retry.
func (e *Engine) checkDocuments(ctx context.Context, r *store.Run, st sheets.BatchStatus, from string) (int, error) {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return 0, err
	}
	rows, err := e.Sheets.Rows(ctx, batchSource(r, "Invoices"))
	if err != nil {
		return 0, fmt.Errorf("reading the Invoices sheet: %w", err)
	}
	sheetRow := map[int]sheets.Row{}
	for _, row := range rows {
		sheetRow[row.Number] = row
	}
	item := map[int]sheets.Item{}
	for _, it := range st.Items {
		item[it.Row] = it
	}

	retry := 0
	var markException []sheets.RowUpdate
	for i := range invs {
		v := &invs[i]
		if v.Status != from {
			continue
		}
		v.Attempts++
		it, ran := item[v.SheetRow]
		row := sheetRow[v.SheetRow]
		switch {
		case !ran:
			v.Status, v.FailedActivity, v.Error = StatusRetry, ActDownloadDocuments, "the documents were not downloaded"
		case it.State != sheets.ItemDone:
			activity, msg, final := e.childFailure(ctx, it)
			v.FailedActivity, v.Error = activity, msg
			if final {
				v.Status = StatusException
				markException = append(markException, sheets.RowUpdate{Row: v.SheetRow, Values: map[string]string{"Status": StatusException, "Result": msg}})
			} else {
				v.Status = StatusRetry
			}
		default:
			for _, d := range documents {
				*d.pathOf(v) = row.Values[d.Column]
			}
			if msg := checkFiles(v); msg != "" {
				v.Status, v.FailedActivity, v.Error = StatusRetry, ActDownloadDocuments, msg
			} else {
				v.Status, v.FailedActivity, v.Error = StatusChecked, "", ""
			}
		}
		if v.Status == StatusRetry {
			retry++
		}
		v.ErrorAt = time.Time{}
		if v.Error != "" {
			v.ErrorAt = e.Now()
		}
		if err := e.Store.SaveInvoice(ctx, *v); err != nil {
			return 0, err
		}
	}
	if err := e.Sheets.Update(ctx, batchSource(r, "Invoices"), markException); err != nil {
		return 0, fmt.Errorf("marking exceptions: %w", err)
	}
	return retry, nil
}

// childFailure turns a failed child run into an activity and a message. final means the invoice
// is not retried (it does not exist in the portal).
func (e *Engine) childFailure(ctx context.Context, it sheets.Item) (activity, msg string, final bool) {
	detail := strings.TrimSpace(it.Message)
	f, err := e.Orch.FailedStep(ctx, it.RunID)
	if err != nil {
		e.Log.Printf("reading the failure of run %s: %v", it.RunID, err)
	}
	if f.Message != "" {
		detail = f.Message
	}
	if f.Step > 0 {
		ds := e.childSteps(ctx, it.RunID)
		if i, ok := ds.download[f.Step]; ok {
			return "Download " + documents[i].Name, documents[i].Name + " not available", false
		}
		switch {
		case f.Step == ds.findInvoice:
			return ActFindInvoice, "Invoice not found in the billing portal", true
		case f.Step < ds.findInvoice:
			return ActSignIn, "Billing portal: " + detail, false
		}
	}
	if detail == "" {
		detail = "the download failed"
	}
	return ActDownloadDocuments, detail, false
}

// checkFiles checks the four downloaded files of an invoice. It returns the first problem, or "".
func checkFiles(v *store.Invoice) string {
	for _, d := range documents {
		p := *d.pathOf(v)
		if p == "" {
			return d.Name + " missing"
		}
		info, err := pdf.Check(p)
		switch {
		case os.IsNotExist(err):
			return d.Name + " missing"
		case err != nil && info.Size == 0:
			return d.Name + " is empty"
		case err != nil:
			return d.Name + " is not a readable PDF"
		case info.Subject != v.Invoice:
			return fmt.Sprintf("%s belongs to %s, not %s", d.Name, info.Subject, v.Invoice)
		case info.Title != d.Name:
			return fmt.Sprintf("%s is the wrong document (%s)", d.Name, info.Title)
		}
	}
	return ""
}

func (e *Engine) downloadsDir(r *store.Run, invoice string) string {
	return filepath.Join(r.RunFolder, "downloads", invoice)
}

func packagesDir(r *store.Run) string { return filepath.Join(r.WorkFolder, "Invoice_Packages", r.ID) }

func exceptionsDir(r *store.Run) string { return filepath.Join(r.WorkFolder, "Exceptions", r.ID) }

// fileDocuments ends the documents phases: checked invoices get their package folder with the
// standard names; the others become exceptions, with whatever arrived and an error.txt.
func (e *Engine) fileDocuments(ctx context.Context, r *store.Run) error {
	invs, err := e.Store.Invoices(ctx, r.ID)
	if err != nil {
		return err
	}
	var updates []sheets.RowUpdate
	for i := range invs {
		v := &invs[i]
		switch v.Status {
		case StatusChecked:
			dir := filepath.Join(packagesDir(r), v.Invoice)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			for _, d := range documents {
				dst := filepath.Join(dir, d.File)
				if err := copyFile(*d.pathOf(v), dst); err != nil {
					return fmt.Errorf("filing %s of %s: %w", d.Name, v.Invoice, err)
				}
				*d.pathOf(v) = dst
			}
			v.Status, v.PackageFolder = StatusPackaged, dir
		case StatusRetry, StatusException:
			if v.Status == StatusRetry {
				v.Status = StatusException
				updates = append(updates, sheets.RowUpdate{Row: v.SheetRow, Values: map[string]string{"Status": StatusException, "Result": v.Error}})
			}
			if v.FailedActivity == "" {
				v.FailedActivity = ActDownloadDocuments
			}
			e.exception(ctx, r.ID, v.Invoice, v.FailedActivity, v.Error)
			if err := e.fileException(r, v); err != nil {
				return err
			}
		default:
			continue
		}
		if err := e.Store.SaveInvoice(ctx, *v); err != nil {
			return err
		}
	}
	if err := e.Sheets.Update(ctx, batchSource(r, "Invoices"), updates); err != nil {
		return fmt.Errorf("marking exceptions: %w", err)
	}
	return nil
}

// fileException copies whatever was downloaded for the invoice to its exception folder and writes
// error.txt there.
func (e *Engine) fileException(r *store.Run, v *store.Invoice) error {
	dir := filepath.Join(exceptionsDir(r), v.Invoice)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if entries, err := os.ReadDir(e.downloadsDir(r, v.Invoice)); err == nil {
		for _, en := range entries {
			if !en.IsDir() {
				_ = copyFile(filepath.Join(e.downloadsDir(r, v.Invoice), en.Name()), filepath.Join(dir, en.Name()))
			}
		}
	}
	at := v.ErrorAt
	if at.IsZero() {
		at = e.Now()
	}
	text := fmt.Sprintf("Invoice: %s\r\nFailed activity: %s\r\nError: %s\r\nTime: %s\r\n",
		v.Invoice, v.FailedActivity, v.Error, at.Format("2006-01-02 15:04:05"))
	return os.WriteFile(filepath.Join(dir, "error.txt"), []byte(text), 0o644)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
