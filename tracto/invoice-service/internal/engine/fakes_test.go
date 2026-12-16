package engine

import (
	"context"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/orch"
	"tracto/invoice-service/internal/pg/pgtest"
	"tracto/invoice-service/internal/sheets"
	"tracto/invoice-service/internal/store"
	"tracto/invoice-service/internal/xlsx"
)

// childResult is what a fake child run does with one row.
type childResult struct {
	Failed  bool
	Message string
	Outputs map[string]string // output name (e.g. "list.path") -> value
	Step    int               // failing step, read back through FailedStep
}

// fakeSheets is a sheet service over real .xlsx files. A batch runs at once: the child function
// decides each pending row's result.
type fakeSheets struct {
	mu       sync.Mutex
	children map[string]func(params map[string]string) childResult // by artifact id
	batches  map[string]sheets.BatchStatus
	requests []sheets.ProcessRequest
	runs     map[string]childResult // child run id -> result
	n        int
}

func newFakeSheets() *fakeSheets {
	return &fakeSheets{children: map[string]func(map[string]string) childResult{},
		batches: map[string]sheets.BatchStatus{}, runs: map[string]childResult{}}
}

func (f *fakeSheets) Rows(_ context.Context, src sheets.Source) ([]sheets.Row, error) {
	rows, err := xlsx.Read(src.Path, src.Sheet)
	if err != nil {
		return nil, &sheets.Error{Status: 400, Body: err.Error()}
	}
	if len(rows) == 0 {
		return nil, &sheets.Error{Status: 400, Body: fmt.Sprintf("sheet %q has no header row 1", src.Sheet)}
	}
	var out []sheets.Row
	for i, r := range rows[1:] {
		vals := map[string]string{}
		empty := true
		for c, h := range rows[0] {
			if c < len(r) {
				vals[h] = r[c]
				if r[c] != "" {
					empty = false
				}
			} else {
				vals[h] = ""
			}
		}
		if !empty {
			out = append(out, sheets.Row{Number: i + 2, Values: vals})
		}
	}
	return out, nil
}

func (f *fakeSheets) Update(_ context.Context, src sheets.Source, rows []sheets.RowUpdate) error {
	book, err := excelize.OpenFile(src.Path)
	if err != nil {
		return err
	}
	defer book.Close()
	hdr, err := book.GetRows(src.Sheet)
	if err != nil || len(hdr) == 0 {
		return fmt.Errorf("no header in %s", src.Sheet)
	}
	col := map[string]int{}
	for i, h := range hdr[0] {
		col[h] = i + 1
	}
	for _, r := range rows {
		for k, v := range r.Values {
			c, ok := col[k]
			if !ok {
				return fmt.Errorf("column %q not found in header", k)
			}
			cell, _ := excelize.CoordinatesToCellName(c, r.Row)
			_ = book.SetCellStr(src.Sheet, cell, v)
		}
	}
	return book.Save()
}

func (f *fakeSheets) StartProcess(ctx context.Context, req sheets.ProcessRequest) (string, error) {
	f.mu.Lock()
	f.n++
	id := fmt.Sprintf("batch-%d", f.n)
	f.requests = append(f.requests, req)
	child := f.children[req.Child.ArtifactID]
	f.mu.Unlock()
	if child == nil {
		return "", fmt.Errorf("no fake child %s", req.Child.ArtifactID)
	}
	done := req.DoneValues
	if len(done) == 0 {
		done = []string{"Done"}
	}
	rows, err := f.Rows(ctx, req.Source)
	if err != nil {
		return "", err
	}
	st := sheets.BatchStatus{BatchID: id, State: sheets.BatchCompleted}
	var updates []sheets.RowUpdate
	for _, row := range rows {
		isDone := false
		for _, d := range done {
			if row.Values[req.StatusColumn] == d {
				isDone = true
			}
		}
		if isDone {
			continue
		}
		params := map[string]string{}
		for p, c := range req.Params {
			params[p] = row.Values[c]
		}
		res := child(params)
		f.mu.Lock()
		f.n++
		runID := fmt.Sprintf("run-%d", f.n)
		f.runs[runID] = res
		f.mu.Unlock()
		item := sheets.Item{Row: row.Number, RunID: runID, State: sheets.ItemDone}
		vals := map[string]string{req.StatusColumn: "Done"}
		if req.MessageColumn != "" {
			vals[req.MessageColumn] = req.SuccessMessage
		}
		if res.Failed {
			item.State, item.Message = sheets.ItemFailed, res.Message
			vals[req.StatusColumn] = "Failed"
			if req.MessageColumn != "" {
				vals[req.MessageColumn] = res.Message
			}
			st.State = sheets.BatchCompletedWithErrors
		} else {
			for out, colName := range req.Outputs {
				vals[colName] = res.Outputs[out]
			}
		}
		updates = append(updates, sheets.RowUpdate{Row: row.Number, Values: vals})
		st.Items = append(st.Items, item)
	}
	st.Total = len(st.Items)
	if err := f.Update(ctx, req.Source, updates); err != nil {
		return "", err
	}
	f.mu.Lock()
	f.batches[id] = st
	f.mu.Unlock()
	return id, nil
}

func (f *fakeSheets) Process(_ context.Context, id string) (sheets.BatchStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.batches[id]
	if !ok {
		return st, fmt.Errorf("no batch %s", id)
	}
	return st, nil
}

func (f *fakeSheets) requestsFor(artifact string) []sheets.ProcessRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []sheets.ProcessRequest
	for _, r := range f.requests {
		if r.Child.ArtifactID == artifact {
			out = append(out, r)
		}
	}
	return out
}

// fakeOrch records queued jobs and answers FailedStep from the fake child runs.
type fakeOrch struct {
	mu     sync.Mutex
	queued []queuedJob
	sheets *fakeSheets
	steps  []orch.Step // what RunSteps answers for every run; nil: a script it cannot read
}

type queuedJob struct {
	Artifact string
	Params   map[string]string
}

func (o *fakeOrch) QueueJob(_ context.Context, artifact, _ string, params map[string]string, _ string) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.queued = append(o.queued, queuedJob{artifact, params})
	return fmt.Sprintf("job-%d", len(o.queued)), nil
}

func (o *fakeOrch) FailedStep(_ context.Context, runID string) (orch.Failure, error) {
	o.sheets.mu.Lock()
	defer o.sheets.mu.Unlock()
	r := o.sheets.runs[runID]
	return orch.Failure{Step: r.Step, Message: r.Message}, nil
}

func (o *fakeOrch) RunSteps(_ context.Context, _ string) ([]orch.Step, error) {
	if o.steps == nil {
		return nil, fmt.Errorf("no script")
	}
	return o.steps, nil
}

func (o *fakeOrch) jobs(artifact string) []queuedJob {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []queuedJob
	for _, j := range o.queued {
		if j.Artifact == artifact {
			out = append(out, j)
		}
	}
	return out
}

// fakeMail records the messages; fail decides a send's error.
type fakeMail struct {
	mu    sync.Mutex
	sent  []mail.Message
	fail  func(m mail.Message, attempt int) error
	tries map[string]int
}

func (m *fakeMail) Send(_ context.Context, _ mail.Creds, msg mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tries == nil {
		m.tries = map[string]int{}
	}
	key := msg.Subject
	m.tries[key]++
	if m.fail != nil {
		if err := m.fail(msg, m.tries[key]); err != nil {
			return err
		}
	}
	m.sent = append(m.sent, msg)
	return nil
}

func (m *fakeMail) subjects() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for _, s := range m.sent {
		out = append(out, s.Subject)
	}
	return out
}

var testCreds = mail.Creds{TenantID: "t", ClientID: "c", ClientSecret: "secret-value", From: "sender@contoso.test"}

type rig struct {
	e      *Engine
	sheets *fakeSheets
	orch   *fakeOrch
	mail   *fakeMail
	work   string
	config string
}

// newRig builds an engine over a throwaway schema, a work folder and a configuration workbook.
func newRig(t *testing.T) *rig {
	t.Helper()
	db, _, _ := pgtest.Invoicing(t)
	work := t.TempDir()
	fs := newFakeSheets()
	rg := &rig{sheets: fs, orch: &fakeOrch{sheets: fs}, mail: &fakeMail{}, work: work,
		config: filepath.Join(work, "invoice-config.xlsx")}
	rg.e = &Engine{Store: store.New(db), Sheets: fs, Orch: rg.orch, Mail: rg.mail, PublicURL: "http://localhost:5185",
		Poll: 10 * time.Millisecond, RetryWait: time.Millisecond, Log: log.New(io.Discard, "", 0),
		Now: func() time.Time { return time.Date(2026, 11, 30, 8, 15, 0, 0, time.Local) }}
	rg.writeConfig(t, [][]string{{"1000", "", "", "", "Yes"}, {"2000", "", "", "", "Yes"}, {"3000", "", "", "", "No"}})
	defaultChildren(rg)
	return rg
}

func (rg *rig) writeConfig(t *testing.T, reportRuns [][]string) {
	t.Helper()
	err := xlsx.Write(rg.config, []xlsx.Sheet{
		{Name: "Report_Runs", Header: []string{"Company code", "Customer code", "Billing from", "Billing to", "Active"}, Rows: reportRuns},
		{Name: "Customer_Mapping", Header: []string{"Company code", "Customer code", "Client name", "Client email"}, Rows: [][]string{
			{"1000", "C001", "Astqeria Logixtics", "client@example.com"},
			{"1000", "C002", "Blueqfin Retzail", "client@example.com"},
			{"2000", "C003", "Cedqar Healxth", "client@example.com"},
			{"2000", "C004", "Dunqmore Enerxgy", "client@example.com"},
		}},
		{Name: "Settings", Header: []string{"Name", "Value"}, Rows: [][]string{
			{"Reviewer email", "reviewer@contoso.test"},
			{"Internal team email", "team@contoso.test"},
			{"Work folder", filepath.ToSlash(rg.work)},
			{"Mail subject template", "Invoice {invoice} - {client} - {period}"},
			{"Mail body template", "Dear {client},\n\nInvoice {invoice} for {period}."},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// waitState waits until the run reaches the state (or fails the test).
func (rg *rig) waitState(t *testing.T, runID string, states ...string) store.Run {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		r, err := rg.e.Store.Run(context.Background(), runID)
		if err == nil && slices.Contains(states, r.State) {
			return r
		}
		time.Sleep(20 * time.Millisecond)
	}
	r, _ := rg.e.Store.Run(context.Background(), runID)
	t.Fatalf("run %s did not reach %v: state %s phase %s message %q", runID, states, r.State, r.Phase, r.Message)
	return r
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if strings.Contains(x, s) {
			return true
		}
	}
	return false
}

// defaultChildren plays the browser children as the billing portal's seed would have them behave.
func defaultChildren(rg *rig) {
	rg.sheets.children["invoice-report-child"] = reportChild(portalLists, "")
	rg.sheets.children["invoice-docs-child"] = docsChild
}
