package flows

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tracto/sis-service/internal/cfg"
	"tracto/sis-service/internal/extract"
	"tracto/sis-service/internal/integ"
	"tracto/sis-service/internal/mapping"
	"tracto/sis-service/internal/store"
	"tracto/sis-service/internal/xl"
)

type advicePayload struct {
	Entity   string `json:"entity"`
	Date     string `json:"date"`
	Path     string `json:"path"`
	Customer string `json:"customer"`
}

// PAdvice is flow 4: extract every pending PDF and write the standard table.
func (e *Env) PAdvice(ctx context.Context, b *store.Batch, req Request) {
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
	day, _ := e.Day(req)
	ex, err := e.NewExtractor(req)
	if err != nil {
		b.Finish(store.Failed, map[string]any{"error": "EXTRACTOR_UNAVAILABLE: " + err.Error()})
		return
	}
	if live, ok := ex.(*extract.Live); ok {
		if err := live.Health(ctx); err != nil {
			b.Finish(store.Failed, map[string]any{"error": err.Error(), "mode": ex.Mode()})
			return
		}
	}

	claimed, err := e.Integ.Claim(ctx, Queue, 500)
	if err != nil {
		b.Finish(store.Failed, map[string]any{"error": err.Error()})
		return
	}
	byEntity := map[string][]integ.WorkItem{}
	selected := map[string]cfg.Entity{}
	for _, ent := range ents {
		selected[ent.Name] = ent
	}
	for _, it := range claimed {
		var p advicePayload
		_ = json.Unmarshal(it.Payload, &p)
		if _, ok := selected[p.Entity]; !ok || p.Date != day.Format("2006-01-02") {
			_ = e.Integ.Update(ctx, it.ID, store.Pending, "", 0) // not part of this run: give it back
			continue
		}
		byEntity[p.Entity] = append(byEntity[p.Entity], it)
		b.SetItem(p.Entity+"/"+filepath.Base(p.Path), store.Pending, "", nil)
	}

	var done, failed, held, advices int
	rows := [][]string{{"Entity", "Documents", "Done", "Failed", "Held", "Advices"}}
	var attach []string
	for _, ent := range ents {
		items := byEntity[ent.Name]
		var d, f, h, a int
		var problems [][2]string
		for _, it := range items {
			var p advicePayload
			_ = json.Unmarshal(it.Payload, &p)
			key := ent.Name + "/" + filepath.Base(p.Path)
			b.SetItem(key, store.Running, "", nil)
			n, status, reason := e.extractOne(ctx, ex, ent, day, p)
			_ = e.Integ.Update(ctx, it.ID, status, reason, 1)
			b.SetItem(key, status, reason, map[string]any{"advices": n})
			switch status {
			case store.Done:
				d++
				a += n
			case store.Held:
				h++
			default:
				f++
				problems = append(problems, [2]string{filepath.Base(p.Path), reason})
			}
		}
		if len(items) > 0 {
			if path, err := e.writeConsolidated(ctx, ent, day, problems); err != nil {
				e.Log.Warn("consolidated workbook not written", "entity", ent.Name, "error", err.Error())
			} else if path != "" {
				attach = append(attach, path)
			}
		}
		done, failed, held, advices = done+d, failed+f, held+h, advices+a
		rows = append(rows, []string{ent.Name, fmt.Sprint(len(items)), fmt.Sprint(d), fmt.Sprint(f), fmt.Sprint(h), fmt.Sprint(a)})
	}
	body := table(rows) + "\nExtraction mode: " + ex.Mode() + "\n"
	subject := fmt.Sprintf("SIS PDF advice extraction %s: %d done, %d failed", Folder(day), done, failed)
	mailErr := e.SendReport(ctx, req.Credentials, ents, c.Receivers(), subject, body, attach)
	res := map[string]any{"documentsDone": done, "documentsFailed": failed, "documentsHeld": held, "advices": advices,
		"mode": ex.Mode(), "reportMailSent": mailErr == nil}
	if mailErr != nil {
		res["reportMailError"] = mailErr.Error()
	}
	status := store.Done
	if failed > 0 || held > 0 {
		status = store.Failed
	}
	b.Finish(status, res)
}

// extractOne reads one PDF and writes its workbook. It returns the number of advices, the item
// status and the reason.
func (e *Env) extractOne(ctx context.Context, ex extract.Extractor, ent cfg.Entity, day time.Time, p advicePayload) (int, string, string) {
	base := strings.TrimSuffix(filepath.Base(p.Path), filepath.Ext(p.Path))
	out := filepath.Join(e.AdviceDir(day, ent.Name), "Output", "PDF_JPEG", "Extracted Files")
	res, err := ex.Extract(ctx, p.Path)
	if err != nil {
		if extract.IsRetry(err) {
			return 0, store.Held, err.Error()
		}
		e.toException(ctx, ent, day, p.Path)
		return 0, store.Failed, err.Error()
	}
	var all []xl.Row
	for i, d := range res.Docs {
		name := base
		if len(res.Docs) > 1 {
			name = fmt.Sprintf("%s_%d", base, i+1)
		}
		rows, prob := mapping.Rows(d, ent.Layout, name)
		if prob != nil {
			e.toException(ctx, ent, day, p.Path)
			return 0, store.Failed, prob.Error()
		}
		all = append(all, rows...)
	}
	opt := mapping.Options()
	if err := xl.Write(filepath.Join(out, base+".xlsx"), opt, xl.Sheet{Name: "Extracted", Headers: mapping.Headers(ent.Layout), Rows: all}); err != nil {
		return 0, store.Failed, "WORKBOOK_NOT_WRITTEN: " + err.Error()
	}
	if len(res.Raw) > 0 {
		_ = os.WriteFile(filepath.Join(out, base+".reply.json"), res.Raw, 0o644)
	}
	return len(res.Docs), store.Done, ""
}

func (e *Env) toException(ctx context.Context, ent cfg.Entity, day time.Time, path string) {
	dst := filepath.Join(e.AdviceDir(day, ent.Name), "Output", "Exception", filepath.Base(path))
	_ = e.Integ.Mkdirs(ctx, filepath.Dir(dst))
	if _, err := e.Integ.Copy(ctx, path, dst); err != nil {
		e.Log.Warn("exception copy failed", "entity", ent.Name, "error", err.Error())
	}
}

var dateCols = []string{"AdviceDate", "ValueDate", "InvoiceDate"}

// writeConsolidated builds the day's workbook for the entity from the per-document workbooks and
// writes it once: the advice rows on the first sheet, the exceptions on a later one. The hand-off
// copy is written only when its content would change.
func (e *Env) writeConsolidated(ctx context.Context, ent cfg.Entity, day time.Time, problems [][2]string) (string, error) {
	dir := filepath.Join(e.AdviceDir(day, ent.Name), "Output", "PDF_JPEG", "Extracted Files")
	files, _ := filepath.Glob(filepath.Join(dir, "*.xlsx"))
	sort.Strings(files)
	var rows []xl.Row
	for _, f := range files {
		_, r, err := xl.ReadFirst(f, "")
		if err != nil {
			return "", err
		}
		for _, row := range r {
			for _, col := range dateCols {
				if v, ok := row[col]; ok {
					row[col] = mapping.Date(v)
				}
			}
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return "", nil
	}
	// Problems of earlier runs stay on the sheet: read the previous one.
	hand := e.HandoffPath(day, ent.Name)
	prev := map[string]string{}
	if _, pr, err := xl.ReadFirst(hand, "Exceptions"); err == nil {
		for _, r := range pr {
			prev[r["File"]] = r["Reason"]
		}
	}
	for _, p := range problems {
		prev[p[0]] = p[1]
	}
	var errRows []xl.Row
	for f, r := range prev {
		errRows = append(errRows, xl.Row{"File": f, "Reason": r})
	}
	sort.Slice(errRows, func(i, j int) bool { return errRows[i]["File"] < errRows[j]["File"] })

	main := filepath.Join(e.AdviceDir(day, ent.Name), "Output", "PDF_JPEG", "Extracted payment advices.xlsx")
	sheets := []xl.Sheet{
		{Name: "Extracted payment advices", Headers: mapping.Headers(ent.Layout), Rows: rows},
		{Name: "Exceptions", Headers: []string{"File", "Reason"}, Rows: errRows},
	}
	if same(hand, rows) {
		return hand, nil
	}
	if err := xl.Write(main, mapping.Options(), sheets...); err != nil {
		return "", err
	}
	if err := xl.Write(hand, mapping.Options(), sheets...); err != nil {
		return "", err
	}
	return hand, nil
}

// same reports whether the hand-off workbook already holds exactly these advice rows.
func same(path string, rows []xl.Row) bool {
	_, old, err := xl.ReadFirst(path, "")
	if err != nil || len(old) != len(rows) {
		return false
	}
	for i := range rows {
		if old[i]["File name"] != rows[i]["File name"] || old[i]["InvoiceNumber"] != rows[i]["InvoiceNumber"] {
			return false
		}
	}
	return true
}
