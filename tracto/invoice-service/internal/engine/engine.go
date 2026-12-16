// Package engine runs an invoice run through its phases: it starts the browser children through
// the sheet service, follows each batch, and does the checks, merging, reconciliation, mail and
// archiving in between. A run's state is in the database; mail credentials are in memory only.
package engine

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/orch"
	"tracto/invoice-service/internal/sheets"
	"tracto/invoice-service/internal/store"
)

// Phases, in order.
const (
	PhaseReports          = "Reports"
	PhaseInvoices         = "Invoices"
	PhaseInvoicesRetry    = "InvoicesRetry"
	PhasePackaging        = "Packaging"
	PhaseReview           = "Review"
	PhaseAwaitingApproval = "AwaitingApproval"
	PhaseRelease          = "Release"
	PhaseArchive          = "Archive"
	PhaseSummary          = "Summary"
	PhaseDone             = "Done"
)

// SheetService is what the engine uses of the sheet service.
type SheetService interface {
	Rows(ctx context.Context, src sheets.Source) ([]sheets.Row, error)
	Update(ctx context.Context, src sheets.Source, rows []sheets.RowUpdate) error
	StartProcess(ctx context.Context, req sheets.ProcessRequest) (string, error)
	Process(ctx context.Context, batchID string) (sheets.BatchStatus, error)
}

// Orchestrator is what the engine uses of the Orchestrator.
type Orchestrator interface {
	QueueJob(ctx context.Context, artifactID, version string, params map[string]string, businessJobID string) (string, error)
	FailedStep(ctx context.Context, runID string) (orch.Failure, error)
	RunSteps(ctx context.Context, runID string) ([]orch.Step, error)
}

// Error is a refusal with an HTTP status and a code, for the API to pass on.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func refuse(status int, code, format string, a ...any) error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, a...)}
}

type Engine struct {
	Store     *store.Store
	Sheets    SheetService
	Orch      Orchestrator
	Mail      mail.Sender
	PublicURL string

	Poll      time.Duration // how often a batch is polled (default 3 s)
	RetryWait time.Duration // wait before a failed mail is sent again (default 30 s)
	Now       func() time.Time
	Log       *log.Logger

	mu      sync.Mutex
	creds   map[string]mail.Creds // run id -> mail credentials, never stored
	running map[string]bool       // runs with a loop going
	wg      sync.WaitGroup
}

func (e *Engine) init() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.creds == nil {
		e.creds = map[string]mail.Creds{}
		e.running = map[string]bool{}
	}
	if e.Poll == 0 {
		e.Poll = 3 * time.Second
	}
	if e.RetryWait == 0 {
		e.RetryWait = 30 * time.Second
	}
	if e.Now == nil {
		e.Now = time.Now
	}
	if e.Log == nil {
		e.Log = log.Default()
	}
}

func (e *Engine) setCreds(runID string, c mail.Creds) {
	e.mu.Lock()
	e.creds[runID] = c
	e.mu.Unlock()
}

func (e *Engine) credsFor(runID string) (mail.Creds, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	c, ok := e.creds[runID]
	return c, ok
}

// blank treats an unresolved script reference (a job parameter left empty) as no value.
func blank(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "${") {
		return ""
	}
	return s
}

// StartRun reads the configuration workbook, creates the run, its folders and its batch workbook,
// and starts the run in the background. It returns at once.
func (e *Engine) StartRun(ctx context.Context, configPath string, creds mail.Creds) (store.Run, error) {
	e.init()
	if f := creds.Missing(); f != "" {
		return store.Run{}, refuse(http.StatusBadRequest, "MAIL_SETTINGS_MISSING", "%s is empty", f)
	}
	configPath = blank(configPath)
	if configPath == "" {
		return store.Run{}, refuse(http.StatusBadRequest, "CONFIG_INVALID", "configPath is empty")
	}
	active, err := e.Store.RunsInState(ctx, store.StateRunning)
	if err != nil {
		return store.Run{}, err
	}
	if len(active) > 0 {
		return store.Run{}, refuse(http.StatusConflict, "RUN_ACTIVE", "%s is still running", active[0].ID)
	}
	cfg, err := e.readConfig(ctx, configPath)
	if err != nil {
		return store.Run{}, err
	}

	now := e.Now()
	id := "RUN-" + now.Format("20060102-150405")
	for n := 2; ; n++ {
		if _, err := e.Store.Run(ctx, id); errors.Is(err, store.ErrNotFound) {
			break
		}
		id = fmt.Sprintf("RUN-%s-%d", now.Format("20060102-150405"), n)
	}
	runFolder := filepath.Join(cfg.WorkFolder, "Runs", id)
	for _, d := range []string{runFolder, filepath.Join(runFolder, "reports"), filepath.Join(runFolder, "downloads")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return store.Run{}, refuse(http.StatusBadRequest, "CONFIG_INVALID", "cannot create the run folder %s: %v", d, err)
		}
	}
	r := store.Run{
		ID: id, ConfigPath: configPath, WorkFolder: cfg.WorkFolder, RunFolder: runFolder,
		StartedAt: now, Phase: PhaseReports, State: store.StateRunning,
		Settings: cfg.Settings, Mapping: cfg.Mapping,
	}
	reports := cfg.reports(id, now)
	if err := writeBatchWorkbook(r, reports); err != nil {
		return store.Run{}, fmt.Errorf("creating the batch workbook: %w", err)
	}
	if err := e.Store.CreateRun(ctx, r); err != nil {
		return store.Run{}, err
	}
	for _, rep := range reports {
		if err := e.Store.SaveReport(ctx, rep); err != nil {
			return store.Run{}, err
		}
	}
	e.setCreds(id, creds)
	e.Log.Printf("%s: started from %s with %d report(s)", id, configPath, len(reports))
	e.startLoop(id)
	return r, nil
}

// Resume continues a run with fresh mail credentials: after a service restart, or when a mail
// phase stopped for want of them.
func (e *Engine) Resume(ctx context.Context, runID string, creds mail.Creds) (store.Run, error) {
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
	switch r.State {
	case store.StateCompleted, store.StateFailed:
		return r, refuse(http.StatusConflict, "RUN_FINISHED", "%s is %s", runID, r.State)
	}
	e.setCreds(runID, creds)
	if r.State == store.StateRunning {
		e.Log.Printf("%s: resumed in phase %s", runID, r.Phase)
		e.startLoop(runID)
	}
	return r, nil
}

// ResumeAll picks up every running run after a service start. Phases that need mail wait for
// credentials (invoice-main with resumeRunId).
func (e *Engine) ResumeAll(ctx context.Context) error {
	e.init()
	runs, err := e.Store.RunsInState(ctx, store.StateRunning)
	if err != nil {
		return err
	}
	for _, r := range runs {
		e.Log.Printf("%s: picked up in phase %s after a restart", r.ID, r.Phase)
		e.startLoop(r.ID)
	}
	return nil
}

// Wait blocks until every run loop has returned (for tests and shutdown).
func (e *Engine) Wait() { e.wg.Wait() }

func (e *Engine) startLoop(runID string) {
	e.mu.Lock()
	if e.running[runID] {
		e.mu.Unlock()
		return
	}
	e.running[runID] = true
	e.mu.Unlock()
	e.wg.Go(func() {
		defer func() {
			e.mu.Lock()
			delete(e.running, runID)
			e.mu.Unlock()
		}()
		e.loop(context.Background(), runID)
	})
}

// phase describes one step of a run. A batch phase has request (and optionally prepare) and
// finish; a service phase has do. mail marks a phase that sends mail.
type phase struct {
	prepare func(ctx context.Context, r *store.Run) error                                  // once, before the batch
	request func(ctx context.Context, r *store.Run) (*sheets.ProcessRequest, error)        // nil request: nothing to run
	finish  func(ctx context.Context, r *store.Run, st sheets.BatchStatus) (string, error) // after the batch
	skip    func(ctx context.Context, r *store.Run) (string, error)                        // when request is nil
	do      func(ctx context.Context, r *store.Run) (string, error)                        // a service phase
	mail    bool
}

func (e *Engine) phases() map[string]phase {
	return map[string]phase{
		PhaseReports:       {request: e.reportsRequest, finish: e.reportsFinish},
		PhaseInvoices:      {request: e.invoicesRequest, finish: e.invoicesFinish, skip: e.invoicesSkip},
		PhaseInvoicesRetry: {prepare: e.retryPrepare, request: e.invoicesRequest, finish: e.retryFinish, skip: e.invoicesSkip},
		PhasePackaging:     {do: e.packaging},
		PhaseReview:        {do: e.review, mail: true},
		PhaseRelease:       {do: e.release, mail: true},
		PhaseArchive:       {do: e.archive},
		PhaseSummary:       {do: e.summary, mail: true},
	}
}

const maxBatchRestarts = 2

func (e *Engine) loop(ctx context.Context, runID string) {
	table := e.phases()
	for {
		r, err := e.Store.Run(ctx, runID)
		if err != nil {
			e.Log.Printf("%s: loading the run: %v", runID, err)
			return
		}
		if r.State != store.StateRunning {
			return
		}
		ph, ok := table[r.Phase]
		if !ok {
			e.failRun(ctx, &r, fmt.Errorf("unknown phase %q", r.Phase))
			return
		}
		if ph.mail {
			if _, ok := e.credsFor(runID); !ok {
				r.Message = "Mail credentials needed: run invoice-main with resumeRunId=" + runID
				_ = e.Store.SaveRun(ctx, r)
				e.Log.Printf("%s: %s", runID, r.Message)
				return
			}
		}

		var next string
		if ph.do != nil {
			next, err = ph.do(ctx, &r)
		} else {
			var wait bool
			next, wait, err = e.batchStep(ctx, &r, ph)
			if err == nil && wait {
				time.Sleep(e.Poll)
				continue
			}
		}
		if err != nil {
			e.failRun(ctx, &r, err)
			return
		}
		if next == "" { // the phase stays (for example a mail that must wait for credentials)
			return
		}
		e.advance(ctx, &r, next)
	}
}

// batchStep starts or follows the phase's batch. wait means poll again later.
func (e *Engine) batchStep(ctx context.Context, r *store.Run, ph phase) (next string, wait bool, err error) {
	if r.CurrentBatchID == "" {
		if ph.prepare != nil && r.BatchRestarts == 0 {
			if err := ph.prepare(ctx, r); err != nil {
				return "", false, err
			}
		}
		req, err := ph.request(ctx, r)
		if err != nil {
			return "", false, err
		}
		if req == nil { // nothing to run
			if ph.skip != nil {
				n, err := ph.skip(ctx, r)
				return n, false, err
			}
			n, err := ph.finish(ctx, r, sheets.BatchStatus{State: sheets.BatchCompleted})
			return n, false, err
		}
		id, err := e.Sheets.StartProcess(ctx, *req)
		if err != nil {
			return "", false, fmt.Errorf("starting the %s batch: %w", req.Child.ArtifactID, err)
		}
		r.CurrentBatchID, r.Message = id, ""
		if err := e.Store.SaveRun(ctx, *r); err != nil {
			return "", false, err
		}
		e.Log.Printf("%s: %s batch %s started (%s)", r.ID, r.Phase, id, req.Child.ArtifactID)
		return "", true, nil
	}
	st, err := e.Sheets.Process(ctx, r.CurrentBatchID)
	if err != nil {
		e.Log.Printf("%s: reading batch %s: %v", r.ID, r.CurrentBatchID, err)
		return "", true, nil // the sheet service may be restarting; try again
	}
	if !st.Finished() {
		return "", true, nil
	}
	switch st.State {
	case sheets.BatchInterrupted, sheets.BatchStopped, sheets.BatchCancelled:
		if r.BatchRestarts >= maxBatchRestarts {
			return "", false, fmt.Errorf("the %s batch ended %s: %s", r.Phase, st.State, st.Message)
		}
		r.BatchRestarts++
		r.CurrentBatchID = ""
		e.Log.Printf("%s: batch %s ended %s (%s); starting it again", r.ID, st.BatchID, st.State, st.Message)
		return "", true, e.Store.SaveRun(ctx, *r)
	}
	next, err = ph.finish(ctx, r, st)
	r.CurrentBatchID, r.BatchRestarts = "", 0
	return next, false, err
}

func (e *Engine) advance(ctx context.Context, r *store.Run, next string) {
	e.Log.Printf("%s: %s -> %s", r.ID, r.Phase, next)
	r.Phase = next
	if next != PhaseDone { // a message left by the last phase (a summary mail not sent) stays on the finished run
		r.Message = ""
	}
	switch next {
	case PhaseAwaitingApproval:
		r.State = store.StateAwaitingApproval
	case PhaseDone:
		r.State = store.StateCompleted
		r.FinishedAt = e.Now()
		e.mu.Lock()
		delete(e.creds, r.ID)
		e.mu.Unlock()
	}
	if err := e.Store.SaveRun(ctx, *r); err != nil {
		e.Log.Printf("%s: saving: %v", r.ID, err)
	}
}

func (e *Engine) failRun(ctx context.Context, r *store.Run, err error) {
	e.Log.Printf("%s: failed in phase %s: %v", r.ID, r.Phase, err)
	r.State, r.Message, r.FinishedAt = store.StateFailed, err.Error(), e.Now()
	_ = e.Store.SaveRun(ctx, *r)
}

// exception records an exception for the run (invoice "" for a run- or report-level one).
func (e *Engine) exception(ctx context.Context, runID, invoice, activity, msg string) {
	if err := e.Store.AddException(ctx, store.Exception{RunID: runID, Invoice: invoice, Activity: activity, Error: msg, At: e.Now()}); err != nil {
		e.Log.Printf("%s: recording an exception: %v", runID, err)
	}
}

// batchSource is the run's batch workbook, sheet name given.
func batchSource(r *store.Run, sheet string) sheets.Source {
	return sheets.Source{Path: filepath.ToSlash(filepath.Join(r.RunFolder, "invoice-batch.xlsx")), Sheet: sheet}
}
