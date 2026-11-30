package flows

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tracto/sis-service/internal/cfg"
	"tracto/sis-service/internal/fusion"
	"tracto/sis-service/internal/store"
	"tracto/sis-service/internal/xl"
)

var checkHeaders = []string{"LEGAL_ENTITY", "BANK_ACCOUNT_NAME", "PERIOD_FROM_DATE", "PERIOD_TO_DATE", "AVAILABLE"}

// fusionFor builds the report client from the request's credentials.
func (e *Env) fusionFor(req Request) (*fusion.Client, error) {
	if req.Credentials.Fusion == nil || req.Credentials.Fusion.User == "" || req.Credentials.Fusion.Password == "" {
		return nil, fmt.Errorf("CREDENTIAL_MISSING: fusion")
	}
	return fusion.New(e.S.FusionURL, req.Credentials.Fusion.User, req.Credentials.Fusion.Password), nil
}

// retryEvery is how long to wait between checks of an entity whose statement is missing.
func (e *Env) retryEvery(c *cfg.Config) time.Duration {
	if e.S.BankCheckRetry > 0 {
		return e.S.BankCheckRetry
	}
	return time.Duration(c.Float("BankCheckRetryMinutes", 5) * float64(time.Minute))
}

// BankCheck is flow 1: check which statements have arrived, mail the missing ones, keep checking,
// and download each statement as soon as all the entity's accounts have one.
func (e *Env) BankCheck(ctx context.Context, b *store.Batch, req Request) {
	c, err := e.Config(ctx)
	if err != nil {
		b.Finish(store.Failed, map[string]any{"error": "CONFIG_UNREADABLE: " + err.Error()})
		return
	}
	ents, err := c.Select(req.Entities)
	if err != nil {
		b.Finish(store.Failed, map[string]any{"error": err.Error()})
		return
	}
	fc, err := e.fusionFor(req)
	if err != nil {
		b.Finish(store.Failed, map[string]any{"error": err.Error()})
		return
	}
	day, _ := e.Day(req)
	for _, ent := range ents {
		b.SetItem(ent.Name, store.Pending, "", nil)
	}
	limit := int(c.Float("BankCheckRetryLimit", 3))
	pending := ents
	mailedMissing := false
	checks := 0
	for {
		checks++
		var still []cfg.Entity
		var missingRows, availableRows [][]string
		for _, ent := range pending {
			b.SetItem(ent.Name, store.Running, "", map[string]any{"check": checks})
			missing, err := e.checkEntity(ctx, fc, ent, day)
			switch {
			case err != nil:
				b.SetItem(ent.Name, store.Failed, err.Error(), nil)
			case len(missing) > 0:
				still = append(still, ent)
				b.SetItem(ent.Name, store.Held, "statement not available for: "+strings.Join(missing, ", "), map[string]any{"missing": missing})
				missingRows = append(missingRows, []string{ent.Name, strings.Join(missing, ", ")})
			default:
				if err := e.downloadStatement(ctx, fc, ent, day); err != nil {
					b.SetItem(ent.Name, store.Failed, err.Error(), nil)
					continue
				}
				b.SetItem(ent.Name, store.Done, "all bank statements available and downloaded", map[string]any{"missing": []string{}})
				availableRows = append(availableRows, []string{ent.Name, "all accounts available"})
			}
		}
		if len(missingRows) > 0 && !mailedMissing {
			mailedMissing = true
			_ = e.SendReport(ctx, req.Credentials, ents, c.Receivers(),
				fmt.Sprintf("SIS bank statements not available %s", Folder(day)),
				table(append([][]string{{"Entity", "Accounts without a statement"}}, missingRows...)), nil)
		}
		if len(availableRows) > 0 && mailedMissing {
			_ = e.SendReport(ctx, req.Credentials, ents, c.Receivers(),
				fmt.Sprintf("SIS bank statements now available %s", Folder(day)),
				table(append([][]string{{"Entity", "Result"}}, availableRows...)), nil)
		}
		pending = still
		b.SetResult(map[string]any{"checks": checks, "stillMissing": len(pending)})
		if len(pending) == 0 || checks > limit {
			break
		}
		select {
		case <-ctx.Done():
			b.Finish(store.Failed, map[string]any{"error": "stopped", "checks": checks})
			return
		case <-time.After(e.retryEvery(c)):
		}
	}
	counts := b.Counts()
	status := store.Done
	if counts[store.Held] > 0 || counts[store.Failed] > 0 {
		status = store.Failed
	}
	b.Finish(status, map[string]any{"checks": checks, "available": counts[store.Done], "missing": counts[store.Held], "failed": counts[store.Failed]})
}

func period(day time.Time) (string, string) {
	d := day.AddDate(0, 0, -1).Format("2006-01-02")
	return d, d
}

// checkEntity downloads the check report, writes it and returns the accounts with no statement.
func (e *Env) checkEntity(ctx context.Context, fc *fusion.Client, ent cfg.Entity, day time.Time) ([]string, error) {
	from, to := period(day)
	raw, err := fc.Report(ctx, "bank-statement-check", url.Values{"entity": {ent.Name}, "from": {from}, "to": {to}})
	if err != nil {
		return nil, err
	}
	rows, err := fusion.Parse(raw)
	if err != nil {
		return nil, err
	}
	dir := e.P("Bank Statement", Folder(day), ent.Name+"_check")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "bankstatementcheck.xml"), raw, 0o644); err != nil {
		return nil, err
	}
	var xrows []xl.Row
	var missing []string
	for _, r := range rows.Rows {
		xrows = append(xrows, xl.Row(r))
		if !strings.EqualFold(r["AVAILABLE"], "Y") {
			missing = append(missing, r["BANK_ACCOUNT_NAME"])
		}
	}
	if len(xrows) == 0 {
		return nil, fmt.Errorf("NO_BANK_ACCOUNTS: the report lists no bank account for %s", ent.Name)
	}
	if err := xl.Write(filepath.Join(dir, "bank_statements_check.xlsx"), xl.Options{}, xl.Sheet{Name: "Sheet1", Headers: checkHeaders, Rows: xrows}); err != nil {
		return nil, err
	}
	return missing, nil
}

var statementNumeric = map[string]bool{"DEPOSIT": true, "PAYMENT": true, "OPENING_BALANCE": true, "CLOSING_BALANCE": true,
	"LINE_NUMBER": true}

// downloadStatement saves the statement XML and its workbook for the day.
func (e *Env) downloadStatement(ctx context.Context, fc *fusion.Client, ent cfg.Entity, day time.Time) error {
	from, to := period(day)
	raw, err := fc.Report(ctx, "bank-statement", url.Values{"entity": {ent.Name}, "from": {from}, "to": {to}})
	if err != nil {
		return err
	}
	rows, err := fusion.Parse(raw)
	if err != nil {
		return err
	}
	dir := e.P("Bank Statement", Folder(day), ent.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "bankstatement.xml"), raw, 0o644); err != nil {
		return err
	}
	return writeReportWorkbook(filepath.Join(dir, "bank_statements_downloaded.xlsx"), rows, ent.Name, e.Now(), statementNumeric)
}

// writeReportWorkbook writes the rows of a report with the columns entity_name and created_on added.
func writeReportWorkbook(path string, rows *fusion.Rows, entity string, now time.Time, numeric map[string]bool) error {
	headers := append(append([]string{}, rows.Headers...), "entity_name", "created_on")
	var out []xl.Row
	stamp := now.Format("2006-01-02 15:04:05")
	for _, r := range rows.Rows {
		row := xl.Row{}
		for k, v := range r {
			row[k] = v
		}
		row["entity_name"], row["created_on"] = entity, stamp
		out = append(out, row)
	}
	return xl.Write(path, xl.Options{Numeric: numeric}, xl.Sheet{Name: "Sheet1", Headers: headers, Rows: out})
}

func atof(s string) float64 {
	n, _ := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 64)
	return n
}
