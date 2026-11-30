// Package flows holds the four flows of the demo: mail dispatch, PDF extraction, bank check and the
// collection accounting run.
package flows

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"tracto/sis-service/internal/cfg"
	"tracto/sis-service/internal/creds"
	"tracto/sis-service/internal/extract"
	"tracto/sis-service/internal/integ"
	"tracto/sis-service/internal/scenario"
	"tracto/sis-service/internal/settings"
	"tracto/sis-service/internal/sheetsvc"
	"tracto/sis-service/internal/store"
)

// Queue is the work item queue of the PDF advices.
const Queue = "advices"

// Request is the body of a start call.
type Request struct {
	Date        string            `json:"date"`
	Entities    []string          `json:"entities"`
	Force       bool              `json:"force"`
	Credentials creds.Credentials `json:"credentials"`
}

// Normalize trims the entity list, drops empty names (a main job passes an empty parameter as "")
// and splits a comma separated name.
func (r *Request) Normalize() {
	var out []string
	for _, n := range r.Entities {
		for _, p := range strings.Split(n, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	r.Entities = out
	r.Date = strings.TrimSpace(r.Date)
}

// Env is what every flow needs.
type Env struct {
	S     settings.Settings
	Integ *integ.Client
	Sheet *sheetsvc.Client
	Store *store.Store
	Log   *slog.Logger
	Now   func() time.Time

	// NewExtractor builds the extractor of one padvice run; tests replace it.
	NewExtractor func(req Request) (extract.Extractor, error)
}

// NewEnv returns an Env with the real extractor selection.
func NewEnv(s settings.Settings, st *store.Store, log *slog.Logger) *Env {
	e := &Env{S: s, Integ: integ.New(s.IntegrationURL), Sheet: sheetsvc.New(s.SheetURL), Store: st, Log: log, Now: time.Now}
	e.NewExtractor = func(req Request) (extract.Extractor, error) {
		if s.ExtractionMode == "live" {
			key := ""
			if req.Credentials.Extraction != nil {
				key = req.Credentials.Extraction.APIKey
			}
			return extract.NewLive(s.ExtractionURL, s.ExtractionPrompt, key), nil
		}
		sc, err := scenario.Load(s.ScenarioPath)
		if err != nil {
			return nil, fmt.Errorf("stub mode needs the scenario file: %w", err)
		}
		return extract.NewStub(sc, s.DemoOutDir)
	}
	return e
}

// Config reads the configuration workbooks through the sheet service.
func (e *Env) Config(ctx context.Context) (*cfg.Config, error) {
	return cfg.Load(ctx, e.Sheet, e.S.ConfigDir)
}

// Day returns the run date: the request's, or today in the service's zone.
func (e *Env) Day(req Request) (time.Time, error) {
	if req.Date == "" {
		n := e.Now().In(e.S.Zone)
		return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, e.S.Zone), nil
	}
	t, err := time.ParseInLocation("2006-01-02", req.Date, e.S.Zone)
	if err != nil {
		return t, fmt.Errorf("date must be yyyy-MM-dd")
	}
	return t, nil
}

// Folder is the date folder name, for example "27 Nov 2026".
func Folder(d time.Time) string { return d.Format("02 Jan 2006") }

// P joins path parts under the run data folder.
func (e *Env) P(parts ...string) string {
	return filepath.Join(append([]string{e.S.Root}, parts...)...)
}

// AdviceDir is the entity's folder of filed advices for the day.
func (e *Env) AdviceDir(d time.Time, entity string) string {
	return e.P("Payment Advices", Folder(d), entity)
}

// HandoffPath is the workbook collection accounting loads.
func (e *Env) HandoffPath(d time.Time, entity string) string {
	return e.P("ExtractedPaymentAdvices", "PDF_JPEG", "ML_ExtractedFiles", Folder(d), entity, "Extracted payment advices.xlsx")
}

// sender picks the account the report mails go out from: the first mailbox the credentials cover.
func sender(c creds.Credentials, ents []cfg.Entity) (creds.Account, bool) {
	for _, ent := range ents {
		if a, err := c.Mailbox(ent.Mailbox); err == nil {
			return a, true
		}
	}
	return nil, false
}

// SendReport sends a result mail; a failure is logged and returned, never fatal to the batch.
func (e *Env) SendReport(ctx context.Context, c creds.Credentials, ents []cfg.Entity, to []string, subject, body string, files []string) error {
	if len(to) == 0 {
		return fmt.Errorf("no report receivers are set in masterconfig.xlsx")
	}
	acct, ok := sender(c, ents)
	if !ok {
		return fmt.Errorf("no mailbox credentials to send from")
	}
	if err := e.Integ.Send(ctx, acct, to, subject, body, files); err != nil {
		e.Log.Warn("report mail not sent", "subject", subject, "error", err.Error())
		return err
	}
	return nil
}

func table(rows [][]string) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(strings.Join(r, " | "))
		b.WriteString("\n")
	}
	return b.String()
}
