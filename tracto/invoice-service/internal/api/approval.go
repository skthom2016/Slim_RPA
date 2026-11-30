package api

import (
	"errors"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"tracto/invoice-service/internal/engine"
	"tracto/invoice-service/internal/store"
)

// RegisterApproval adds the approval page, its submit, and the files it links to.
func (s *Server) RegisterApproval() {
	s.Handle("GET /runs/{runId}/approval", s.approvalPage)
	s.Handle("POST /runs/{runId}/approval", s.approvalSubmit)
	s.Handle("GET /runs/{runId}/packages/{file}", s.packageFile)
	s.Handle("GET /runs/{runId}/exception-report", s.exceptionReport)
}

type approvalRow struct {
	Invoice, Client, Size, Decision string
	Pages                           int
}

type approvalView struct {
	Run                              store.Run
	Listed, Packages, WithExceptions int
	Matched, Missing, Unmatched      int
	Rows                             []approvalRow
	Exceptions                       []store.Exception
	Decided                          bool
	DecidedAt                        string
	Error                            string
	Chosen                           map[string]string
}

var approvalTmpl = template.Must(template.New("approval").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>Invoice packages for review</title>
<style>
* { box-sizing: border-box; }
body { margin: 0; font-family: "Segoe UI", Arial, sans-serif; background: #f3f5f8; color: #1d2733; }
.bar { padding: 10px 24px; background: #0b3a66; color: #fff; font-weight: 600; font-size: 18px; }
main { padding: 24px; max-width: 1100px; }
h1 { font-size: 22px; margin: 0 0 6px; } h2 { font-size: 17px; margin: 24px 0 10px; }
.run { color: #44515f; margin-bottom: 16px; }
.stats { display: flex; gap: 12px; margin-bottom: 8px; flex-wrap: wrap; }
.stat { background: #fff; border: 1px solid #d6dde6; border-radius: 6px; padding: 10px 16px; min-width: 120px; }
.stat b { display: block; font-size: 22px; }
table { border-collapse: collapse; width: 100%; background: #fff; }
th, td { text-align: left; padding: 8px 10px; border-bottom: 1px solid #e1e6ec; font-size: 14px; }
th { background: #e9eef4; } td.num { text-align: right; }
a { color: #0b5cad; }
button { padding: 9px 18px; background: #0b5cad; color: #fff; border: 0; border-radius: 4px; font-size: 15px; cursor: pointer; margin-top: 16px; }
.error { background: #fde8e8; border: 1px solid #f3b3b3; color: #8a1c1c; padding: 8px 12px; border-radius: 4px; }
.done { background: #e7f6ec; border: 1px solid #a9dcb9; color: #1d5e34; padding: 8px 12px; border-radius: 4px; }
.approved { color: #1d5e34; font-weight: 600; } .rejected { color: #8a1c1c; font-weight: 600; }
label { margin-right: 14px; }
</style></head>
<body><div class="bar">Invoice approval</div>
<main>
<h1>Invoice packages for review</h1>
<div class="run">{{.Run.ID}} &middot; started {{.Run.StartedAt.Format "2006-01-02 15:04"}} &middot; <a href="/runs/{{.Run.ID}}/exception-report">Exception report</a></div>
<div class="stats">
  <div class="stat">Invoices listed<b>{{.Listed}}</b></div>
  <div class="stat">Packages<b>{{.Packages}}</b></div>
  <div class="stat">With exceptions<b>{{.WithExceptions}}</b></div>
  <div class="stat">Matched<b>{{.Matched}}</b></div>
  <div class="stat">Missing package<b>{{.Missing}}</b></div>
  <div class="stat">Unmatched<b>{{.Unmatched}}</b></div>
</div>
{{if .Error}}<p class="error" role="alert">{{.Error}}</p>{{end}}
{{if .Decided}}<p class="done" role="status">Submitted at {{.DecidedAt}}. Approved packages are being mailed to the clients.</p>{{end}}
<form method="post" action="/runs/{{.Run.ID}}/approval">
<table>
<thead><tr><th>Invoice</th><th>Client</th><th class="num">Pages</th><th class="num">Size</th><th>Package</th><th>Decision</th></tr></thead>
<tbody>
{{range .Rows}}<tr>
<td>{{.Invoice}}</td><td>{{.Client}}</td><td class="num">{{.Pages}}</td><td class="num">{{.Size}}</td>
<td><a href="/runs/{{$.Run.ID}}/packages/{{.Invoice}}.pdf" target="_blank">View PDF</a></td>
<td>{{if $.Decided}}<span class="{{if eq .Decision "Approved"}}approved{{else}}rejected{{end}}">{{.Decision}}</span>{{else}}
<label><input type="radio" name="{{.Invoice}}" value="Approved" aria-label="Approve {{.Invoice}}"{{if eq (index $.Chosen .Invoice) "Approved"}} checked{{end}}> Approve</label>
<label><input type="radio" name="{{.Invoice}}" value="Rejected" aria-label="Reject {{.Invoice}}"{{if eq (index $.Chosen .Invoice) "Rejected"}} checked{{end}}> Reject</label>{{end}}</td>
</tr>{{else}}<tr><td colspan="6">No package to review.</td></tr>{{end}}
</tbody></table>
{{if not .Decided}}{{if .Rows}}<button type="submit">Submit decisions</button>{{end}}{{end}}
</form>
{{if .Exceptions}}<h2>Exceptions (not for review)</h2>
<table><thead><tr><th>Invoice</th><th>Failed activity</th><th>Error</th></tr></thead><tbody>
{{range .Exceptions}}<tr><td>{{.Invoice}}</td><td>{{.Activity}}</td><td>{{.Error}}</td></tr>{{end}}
</tbody></table>{{end}}
</main></body></html>`))

func (s *Server) approvalView(r *http.Request, runID string) (approvalView, error) {
	ctx := r.Context()
	run, err := s.Engine.Store.Run(ctx, runID)
	if err != nil {
		return approvalView{}, err
	}
	invs, err := s.Engine.Store.Invoices(ctx, runID)
	if err != nil {
		return approvalView{}, err
	}
	exc, err := s.Engine.Store.Exceptions(ctx, runID)
	if err != nil {
		return approvalView{}, err
	}
	v := approvalView{Run: run, Listed: len(invs), Exceptions: exc, Decided: !run.DecidedAt.IsZero(), Chosen: map[string]string{}}
	if v.Decided {
		v.DecidedAt = run.DecidedAt.Format("2006-01-02 15:04:05")
	}
	num := func(k string) int {
		f, _ := run.Summary[k].(float64)
		return int(f)
	}
	v.Matched, v.Missing, v.Unmatched = num("matched"), num("missingPackage"), num("unmatched")
	seen := map[string]bool{}
	for _, x := range exc {
		if x.Invoice != "" && x.Activity != engine.ActValidateReport { // a duplicate report line is not the invoice's problem
			seen[x.Invoice] = true
		}
	}
	v.WithExceptions = len(seen)
	for _, inv := range invs {
		if inv.MergedPath == "" || inv.Status == engine.StatusException {
			continue
		}
		v.Rows = append(v.Rows, approvalRow{Invoice: inv.Invoice, Client: inv.Client, Pages: inv.PageCount,
			Size: sizeText(inv.SizeBytes), Decision: inv.Decision})
	}
	v.Packages = len(v.Rows)
	return v, nil
}

func sizeText(b int64) string { return strconv.FormatInt((b+1023)/1024, 10) + " KB" }

func (s *Server) renderApproval(w http.ResponseWriter, status int, v approvalView) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := approvalTmpl.Execute(w, v); err != nil {
		log.Printf("approval page: %v", err)
	}
}

func (s *Server) approvalPage(w http.ResponseWriter, r *http.Request) {
	v, err := s.approvalView(r, r.PathValue("runId"))
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "No such run", http.StatusNotFound)
		return
	}
	if err != nil {
		engineError(w, err)
		return
	}
	s.renderApproval(w, http.StatusOK, v)
}

// approvalSubmit takes the page's form (invoice=Approved|Rejected) or JSON {"decisions":{...}}.
func (s *Server) approvalSubmit(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("runId")
	isJSON := strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
	decisions := map[string]string{}
	if isJSON {
		var req struct {
			Decisions map[string]string `json:"decisions"`
		}
		if !DecodeJSON(w, r, &req) {
			return
		}
		decisions = req.Decisions
	} else {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		for k, vals := range r.PostForm {
			if len(vals) > 0 {
				decisions[k] = vals[0]
			}
		}
	}
	err := s.Engine.Decide(r.Context(), runID, decisions)
	if isJSON {
		if err != nil {
			engineError(w, err)
			return
		}
		WriteJSON(w, http.StatusAccepted, map[string]string{"runId": runID, "state": "Decided"})
		return
	}
	if err != nil {
		v, verr := s.approvalView(r, runID)
		if verr != nil {
			engineError(w, err)
			return
		}
		status := http.StatusInternalServerError
		if e, ok := errors.AsType[*engine.Error](err); ok {
			v.Error, status = e.Message, e.Status
		} else {
			v.Error = err.Error()
		}
		v.Chosen = decisions
		s.renderApproval(w, status, v)
		return
	}
	http.Redirect(w, r, "/runs/"+runID+"/approval", http.StatusSeeOther)
}

// packageFile serves an invoice's merged PDF (GET /runs/{runId}/packages/{invoice}.pdf).
func (s *Server) packageFile(w http.ResponseWriter, r *http.Request) {
	runID, file := r.PathValue("runId"), r.PathValue("file")
	invoice := strings.TrimSuffix(file, ".pdf")
	v, err := s.Engine.Store.Invoice(r.Context(), runID, invoice)
	if err != nil || !strings.HasSuffix(file, ".pdf") || v.MergedPath == "" {
		http.NotFound(w, r)
		return
	}
	path := v.MergedPath
	if v.ArchivePath != "" {
		path = filepath.Join(v.ArchivePath, invoice+".pdf")
	}
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+invoice+`.pdf"`)
	http.ServeFile(w, r, path)
}

func (s *Server) exceptionReport(w http.ResponseWriter, r *http.Request) {
	run, err := s.Engine.Store.Run(r.Context(), r.PathValue("runId"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(run.RunFolder, engine.ExceptionReport)
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="Exception_Report_`+run.ID+`.xlsx"`)
	http.ServeFile(w, r, path)
}
