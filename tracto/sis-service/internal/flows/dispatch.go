package flows

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"tracto/sis-service/internal/cfg"
	"tracto/sis-service/internal/integ"
	"tracto/sis-service/internal/store"
)

type dispatchCounts struct {
	Read, Filed, NoAttachment, Duplicates, Failed int
}

// Dispatch is flow 2: read each entity's mailbox and file every payment advice.
func (e *Env) Dispatch(ctx context.Context, b *store.Batch, req Request) {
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
	for _, ent := range ents {
		b.SetItem(ent.Name, store.Pending, "", nil)
	}
	totals := dispatchCounts{}
	rows := [][]string{{"Entity", "Mails read", "PDFs filed", "No attachment", "Duplicates", "Failed", "Status"}}
	failedItems := 0
	for _, ent := range ents {
		b.SetItem(ent.Name, store.Running, "", nil)
		n, reason := e.dispatchEntity(ctx, req, c, ent, day)
		totals.Read += n.Read
		totals.Filed += n.Filed
		totals.NoAttachment += n.NoAttachment
		totals.Duplicates += n.Duplicates
		totals.Failed += n.Failed
		status := store.Done
		if reason != "" {
			status = store.Failed
			failedItems++
		}
		b.SetItem(ent.Name, status, reason, map[string]any{"read": n.Read, "filed": n.Filed, "noAttachment": n.NoAttachment, "duplicates": n.Duplicates, "failed": n.Failed})
		rows = append(rows, []string{ent.Name, fmt.Sprint(n.Read), fmt.Sprint(n.Filed), fmt.Sprint(n.NoAttachment), fmt.Sprint(n.Duplicates), fmt.Sprint(n.Failed), status + " " + reason})
	}
	subject := fmt.Sprintf("SIS payment advice dispatch %s: %d filed", Folder(day), totals.Filed)
	if failedItems == len(ents) && len(ents) > 0 {
		subject = fmt.Sprintf("SIS payment advice dispatch %s: FAILED for every entity", Folder(day))
	}
	mailErr := e.SendReport(ctx, req.Credentials, ents, c.Receivers(), subject, table(rows), nil)
	res := map[string]any{"mailsRead": totals.Read, "pdfsFiled": totals.Filed, "noAttachment": totals.NoAttachment,
		"duplicates": totals.Duplicates, "failed": totals.Failed, "reportMailSent": mailErr == nil}
	if mailErr != nil {
		res["reportMailError"] = mailErr.Error()
	}
	status := store.Done
	if failedItems > 0 {
		status = store.Failed
	}
	b.Finish(status, res)
}

func (e *Env) dispatchEntity(ctx context.Context, req Request, c *cfg.Config, ent cfg.Entity, day time.Time) (dispatchCounts, string) {
	var n dispatchCounts
	acct, err := req.Credentials.Mailbox(ent.Mailbox)
	if err != nil {
		return n, err.Error()
	}
	base := e.AdviceDir(day, ent.Name)
	pdfDir := filepath.Join(base, "PDF_JPEG")
	bodyDir := filepath.Join(base, "MailBody")
	if err := e.Integ.Mkdirs(ctx, pdfDir, bodyDir, filepath.Join(base, "XLS"), filepath.Join(base, "Output")); err != nil {
		return n, err.Error()
	}
	msgs, err := e.Integ.Fetch(ctx, acct, ent.MailFilter, 100)
	if err != nil {
		return n, err.Error()
	}
	aliases := c.Aliases(ent.Name)
	stamp := e.Now().In(e.S.Zone).Format("02 Jan 2006 15 04 05")
	seq := 0
	for _, m := range msgs {
		n.Read++
		ok := e.dispatchMessage(ctx, acct, ent, day, m, aliases, pdfDir, bodyDir, stamp, &seq, &n)
		if !ok {
			n.Failed++
		}
	}
	if n.Failed > 0 {
		return n, fmt.Sprintf("%d mail(s) could not be filed", n.Failed)
	}
	return n, ""
}

func isPDF(a integ.Attachment) bool {
	return strings.EqualFold(filepath.Ext(a.Name), ".pdf") || strings.EqualFold(a.Type, "application/pdf")
}

func (e *Env) dispatchMessage(ctx context.Context, acct map[string]any, ent cfg.Entity, day time.Time, m integ.Message,
	aliases map[string][]string, pdfDir, bodyDir, stamp string, seq *int, n *dispatchCounts) bool {

	account, _ := acct["name"].(string)
	hasPDF := false
	for _, a := range m.Attachments {
		if isPDF(a) {
			hasPDF = true
		}
	}
	if !hasPDF {
		*seq++
		if _, err := e.Integ.Save(ctx, acct, m.ID, "eml", bodyDir); err != nil {
			e.Log.Warn("mail body not saved", "entity", ent.Name, "error", err.Error())
			return false
		}
		n.NoAttachment++
		return e.Integ.Processed(ctx, account, m.ID) == nil
	}

	text := m.Subject + " " + m.Body + " " + m.From
	for _, a := range m.Attachments {
		text += " " + a.Name
	}
	customer := cfg.FindCustomer(aliases, text)
	if customer == "" {
		customer = "Others"
	}
	saved, err := e.Integ.Save(ctx, acct, m.ID, "attachments", pdfDir)
	if err != nil {
		e.Log.Warn("attachments not saved", "entity", ent.Name, "error", err.Error())
		return false
	}
	allOK := true
	for _, f := range saved {
		if !strings.EqualFold(filepath.Ext(f.Name), ".pdf") {
			_ = e.Integ.Delete(ctx, f.Path) // only PDF advices are filed in this demo
			continue
		}
		*seq++
		target := filepath.Join(pdfDir, fmt.Sprintf("%s_%s_%d.pdf", customer, stamp, *seq))
		path, err := e.Integ.Move(ctx, f.Path, target)
		if err != nil {
			allOK = false
			continue
		}
		key := Folder(day) + "|" + ent.Name + "|" + f.SHA256
		payload := map[string]any{"entity": ent.Name, "date": day.Format("2006-01-02"), "path": path, "customer": customer,
			"mailbox": account, "messageId": m.MessageID, "subject": m.Subject, "sha256": f.SHA256}
		_, created, err := e.Integ.AddItem(ctx, Queue, key, payload)
		if err != nil {
			allOK = false
			continue
		}
		if !created {
			_ = e.Integ.Delete(ctx, path)
			n.Duplicates++
			continue
		}
		n.Filed++
	}
	if !allOK {
		return false
	}
	return e.Integ.Processed(ctx, account, m.ID) == nil
}
