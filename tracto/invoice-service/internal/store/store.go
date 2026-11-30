// Package store keeps the invoice service's runs in PostgreSQL (schema invoicing): the run, its
// reports, its invoices and its exceptions. Mail credentials are never stored.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Run states.
const (
	StateRunning          = "Running"
	StateAwaitingApproval = "AwaitingApproval"
	StateCompleted        = "Completed"
	StateFailed           = "Failed"
)

// ErrNotFound is returned when a run or invoice does not exist.
var ErrNotFound = errors.New("not found")

type Run struct {
	ID             string
	ConfigPath     string
	WorkFolder     string
	RunFolder      string
	StartedAt      time.Time
	FinishedAt     time.Time // zero while running
	Phase          string
	State          string
	Message        string
	CurrentBatchID string
	BatchRestarts  int
	DocsRetried    bool
	DecidedAt      time.Time
	Settings       map[string]string   // the Settings sheet, Name -> Value
	Mapping        []map[string]string // the Customer_Mapping rows
	Summary        map[string]any
}

type Report struct {
	RunID        string
	SheetRow     int
	CompanyCode  string
	CustomerCode string
	BillingFrom  string
	BillingTo    string
	Status       string
	ListPath     string
	InvoiceCount int
	Error        string
}

type Invoice struct {
	RunID          string
	Invoice        string
	CompanyCode    string
	CustomerCode   string
	Client         string
	SheetRow       int
	Status         string
	FailedActivity string
	Error          string
	ErrorAt        time.Time
	Attempts       int
	TimesheetPath  string
	AnnexurePath   string
	DraftPath      string
	FinalPath      string
	PackageFolder  string
	MergedPath     string
	PageCount      int
	SizeBytes      int64
	Decision       string
	DecidedAt      time.Time
	MailTo         string
	MailStatus     string
	MailError      string
	MailSentAt     time.Time
	ArchivePath    string
}

type Exception struct {
	ID       int64
	RunID    string
	Invoice  string
	Activity string
	Error    string
	At       time.Time
}

type Store struct{ db *sql.DB }

func New(db *sql.DB) *Store { return &Store{db: db} }

func (s *Store) Close() error { return s.db.Close() }

// --- runs ---

const runCols = `id, config_path, work_folder, run_folder, started_at, finished_at, phase, state, message,
	current_batch_id, batch_restarts, docs_retried, decided_at, settings, mapping, summary`

func (s *Store) CreateRun(ctx context.Context, r Run) error {
	settings, mapping, summary, err := runJSON(r)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO runs (`+runCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		r.ID, r.ConfigPath, r.WorkFolder, r.RunFolder, r.StartedAt, nullTime(r.FinishedAt), r.Phase, r.State, r.Message,
		r.CurrentBatchID, r.BatchRestarts, r.DocsRetried, nullTime(r.DecidedAt), settings, mapping, summary)
	return err
}

// SaveRun writes every field of the run.
func (s *Store) SaveRun(ctx context.Context, r Run) error {
	settings, mapping, summary, err := runJSON(r)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE runs SET config_path=$2, work_folder=$3, run_folder=$4, started_at=$5,
		finished_at=$6, phase=$7, state=$8, message=$9, current_batch_id=$10, batch_restarts=$11, docs_retried=$12,
		decided_at=$13, settings=$14, mapping=$15, summary=$16 WHERE id=$1`,
		r.ID, r.ConfigPath, r.WorkFolder, r.RunFolder, r.StartedAt, nullTime(r.FinishedAt), r.Phase, r.State, r.Message,
		r.CurrentBatchID, r.BatchRestarts, r.DocsRetried, nullTime(r.DecidedAt), settings, mapping, summary)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Run(ctx context.Context, id string) (Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runCols+` FROM runs WHERE id=$1`, id)
	if err != nil {
		return Run{}, err
	}
	list, err := scanRuns(rows)
	if err != nil {
		return Run{}, err
	}
	if len(list) == 0 {
		return Run{}, ErrNotFound
	}
	return list[0], nil
}

// RunsInState lists the runs in any of the given states, oldest first.
func (s *Store) RunsInState(ctx context.Context, states ...string) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runCols+` FROM runs WHERE state = ANY($1) ORDER BY started_at`, states)
	if err != nil {
		return nil, err
	}
	return scanRuns(rows)
}

func scanRuns(rows *sql.Rows) ([]Run, error) {
	defer rows.Close()
	var out []Run
	for rows.Next() {
		var r Run
		var finished, decided sql.NullTime
		var settings, mapping []byte
		var summary []byte
		if err := rows.Scan(&r.ID, &r.ConfigPath, &r.WorkFolder, &r.RunFolder, &r.StartedAt, &finished, &r.Phase, &r.State,
			&r.Message, &r.CurrentBatchID, &r.BatchRestarts, &r.DocsRetried, &decided, &settings, &mapping, &summary); err != nil {
			return nil, err
		}
		r.FinishedAt, r.DecidedAt = finished.Time, decided.Time
		if err := json.Unmarshal(settings, &r.Settings); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(mapping, &r.Mapping); err != nil {
			return nil, err
		}
		if len(summary) > 0 {
			if err := json.Unmarshal(summary, &r.Summary); err != nil {
				return nil, err
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func runJSON(r Run) (settings, mapping, summary []byte, err error) {
	if r.Settings == nil {
		r.Settings = map[string]string{}
	}
	if r.Mapping == nil {
		r.Mapping = []map[string]string{}
	}
	if settings, err = json.Marshal(r.Settings); err != nil {
		return
	}
	if mapping, err = json.Marshal(r.Mapping); err != nil {
		return
	}
	if r.Summary != nil {
		summary, err = json.Marshal(r.Summary)
	}
	return
}

// --- reports ---

func (s *Store) SaveReport(ctx context.Context, r Report) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO run_reports (run_id, sheet_row, company_code, customer_code, billing_from,
		billing_to, status, list_path, invoice_count, error) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (run_id, sheet_row) DO UPDATE SET company_code=$3, customer_code=$4, billing_from=$5, billing_to=$6,
		status=$7, list_path=$8, invoice_count=$9, error=$10`,
		r.RunID, r.SheetRow, r.CompanyCode, r.CustomerCode, r.BillingFrom, r.BillingTo, r.Status, r.ListPath, r.InvoiceCount, r.Error)
	return err
}

func (s *Store) Reports(ctx context.Context, runID string) ([]Report, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT run_id, sheet_row, company_code, customer_code, billing_from, billing_to,
		status, list_path, invoice_count, error FROM run_reports WHERE run_id=$1 ORDER BY sheet_row`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Report
	for rows.Next() {
		var r Report
		if err := rows.Scan(&r.RunID, &r.SheetRow, &r.CompanyCode, &r.CustomerCode, &r.BillingFrom, &r.BillingTo,
			&r.Status, &r.ListPath, &r.InvoiceCount, &r.Error); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// --- invoices ---

const invCols = `run_id, invoice, company_code, customer_code, client, sheet_row, status, failed_activity, error, error_at,
	attempts, timesheet_path, annexure_path, draft_path, final_path, package_folder, merged_path, page_count, size_bytes,
	decision, decided_at, mail_to, mail_status, mail_error, mail_sent_at, archive_path`

// SaveInvoice inserts the invoice or replaces every field of it.
func (s *Store) SaveInvoice(ctx context.Context, v Invoice) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO invoices (`+invCols+`) VALUES
		($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26)
		ON CONFLICT (run_id, invoice) DO UPDATE SET company_code=$3, customer_code=$4, client=$5, sheet_row=$6, status=$7,
		failed_activity=$8, error=$9, error_at=$10, attempts=$11, timesheet_path=$12, annexure_path=$13, draft_path=$14,
		final_path=$15, package_folder=$16, merged_path=$17, page_count=$18, size_bytes=$19, decision=$20, decided_at=$21,
		mail_to=$22, mail_status=$23, mail_error=$24, mail_sent_at=$25, archive_path=$26`,
		v.RunID, v.Invoice, v.CompanyCode, v.CustomerCode, v.Client, v.SheetRow, v.Status, v.FailedActivity, v.Error,
		nullTime(v.ErrorAt), v.Attempts, v.TimesheetPath, v.AnnexurePath, v.DraftPath, v.FinalPath, v.PackageFolder,
		v.MergedPath, v.PageCount, v.SizeBytes, v.Decision, nullTime(v.DecidedAt), v.MailTo, v.MailStatus, v.MailError,
		nullTime(v.MailSentAt), v.ArchivePath)
	return err
}

// Invoices lists a run's invoices in sheet order.
func (s *Store) Invoices(ctx context.Context, runID string) ([]Invoice, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+invCols+` FROM invoices WHERE run_id=$1 ORDER BY sheet_row, invoice`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invoice
	for rows.Next() {
		var v Invoice
		var errAt, decided, sent sql.NullTime
		if err := rows.Scan(&v.RunID, &v.Invoice, &v.CompanyCode, &v.CustomerCode, &v.Client, &v.SheetRow, &v.Status,
			&v.FailedActivity, &v.Error, &errAt, &v.Attempts, &v.TimesheetPath, &v.AnnexurePath, &v.DraftPath, &v.FinalPath,
			&v.PackageFolder, &v.MergedPath, &v.PageCount, &v.SizeBytes, &v.Decision, &decided, &v.MailTo, &v.MailStatus,
			&v.MailError, &sent, &v.ArchivePath); err != nil {
			return nil, err
		}
		v.ErrorAt, v.DecidedAt, v.MailSentAt = errAt.Time, decided.Time, sent.Time
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) Invoice(ctx context.Context, runID, invoice string) (Invoice, error) {
	list, err := s.Invoices(ctx, runID)
	if err != nil {
		return Invoice{}, err
	}
	for _, v := range list {
		if v.Invoice == invoice {
			return v, nil
		}
	}
	return Invoice{}, ErrNotFound
}

// --- exceptions ---

func (s *Store) AddException(ctx context.Context, e Exception) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO exceptions (run_id, invoice, activity, error, at) VALUES ($1,$2,$3,$4,$5)`,
		e.RunID, e.Invoice, e.Activity, e.Error, e.At)
	return err
}

func (s *Store) Exceptions(ctx context.Context, runID string) ([]Exception, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, run_id, invoice, activity, error, at FROM exceptions
		WHERE run_id=$1 ORDER BY id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Exception
	for rows.Next() {
		var e Exception
		if err := rows.Scan(&e.ID, &e.RunID, &e.Invoice, &e.Activity, &e.Error, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func nullTime(t time.Time) sql.NullTime { return sql.NullTime{Time: t, Valid: !t.IsZero()} }
