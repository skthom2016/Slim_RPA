// Package api is the finance service's HTTP interface.
//
//	GET  /health              is the service up
//	POST /claims/run/start    A1: approved claims to draft bills
//	POST /payrun/start        A2: approved bills to a bank payment file
//	POST /donations/collect/start     B: collect from the portals and load the new donations
//	POST /donations/month-end/start   B: re-date the month's donations to their settlement dates
//	POST /donations/reconcile/start   B: portal against donation system against bank, per payout
//	GET  /donations/collected         B: every donation collected, with its status
//	GET  /donations/reconciliation    B: the report of a month (?month=YYYY-MM)
//	GET  /donations/files/{kind}/{name}  B: a merged file or a report as CSV
//	POST /donations/reset             B: empty process B's tables and folder (demo reset)
//
// Both runs do their work inside the call (seconds at this size) and reply with a message that
// says what was done or why nothing was done. Each item is logged to the calling job's run log.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"tracto/finance-service/internal/a1"
	"tracto/finance-service/internal/a2"
	"tracto/finance-service/internal/b"
	"tracto/finance-service/internal/orch"
	"tracto/finance-service/internal/store"
)

// Config is what the handlers need.
type Config struct {
	Dirs       store.Dirs
	Orch       *orch.Client // nil: log to the console only
	A1Artifact string       // script id of the A1 main job, to find its run
	A2Artifact string       // script id of the A2 main job
	Org        string       // organisation name on the bills
	OrgAccount string       // organisation account in the payment file header

	B          *b.Service        // nil: process B is not configured
	BNote      string            // why process B is not configured
	BArtifacts map[string]string // collect, monthend, reconcile: script ids of B's main jobs
}

// Handler returns the service's routes.
func Handler(cfg Config) http.Handler {
	mux := http.NewServeMux()
	var a1Lock, a2Lock sync.Mutex

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "dataDir": cfg.Dirs.Data})
	})

	mux.HandleFunc("POST /claims/run/start", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RunID string `json:"runId"`
		}
		if !decode(w, r, &req) {
			return
		}
		if !a1Lock.TryLock() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": store.ErrBusy.Error()})
			return
		}
		defer a1Lock.Unlock()
		lg := runLog(r.Context(), cfg, req.RunID, cfg.A1Artifact, "[A1]")
		res, err := a1.Run(cfg.Dirs, a1.Options{Org: cfg.Org}, lg)
		if err != nil {
			lg.Warn("A1 stopped: " + err.Error())
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error(), "partial": res})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("POST /payrun/start", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RunID       string `json:"runId"`
			PaymentDate string `json:"paymentDate"`
		}
		if !decode(w, r, &req) {
			return
		}
		if !a2Lock.TryLock() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": store.ErrBusy.Error()})
			return
		}
		defer a2Lock.Unlock()
		lg := runLog(r.Context(), cfg, req.RunID, cfg.A2Artifact, "[A2]")
		res, err := a2.Run(cfg.Dirs, a2.Options{PaymentDate: strings.TrimSpace(req.PaymentDate), OrgAccount: cfg.OrgAccount}, lg)
		if err != nil {
			if errors.Is(err, a2.ErrInvalid) {
				lg.Warn("A2 not started: " + err.Error())
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			lg.Warn("A2 stopped: " + err.Error())
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error(), "partial": res})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	registerB(mux, cfg)
	return mux
}

// registerB adds process B's routes. Its three runs share one lock: they work on the same data.
func registerB(mux *http.ServeMux, cfg Config) {
	var bLock sync.Mutex
	ready := func(w http.ResponseWriter) bool {
		if cfg.B == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "process B is not available: " + cfg.BNote})
			return false
		}
		return true
	}
	type request struct {
		RunID string `json:"runId"`
		From  string `json:"from"`
		To    string `json:"to"`
		Month string `json:"month"`
	}
	run := func(path, artifact, prefix string, work func(ctx context.Context, rq request, lg orch.RunLog) (any, error)) {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			var rq request
			if !decode(w, r, &rq) || !ready(w) {
				return
			}
			if !bLock.TryLock() {
				writeJSON(w, http.StatusConflict, map[string]string{"error": store.ErrBusy.Error()})
				return
			}
			defer bLock.Unlock()
			lg := runLog(r.Context(), cfg, rq.RunID, artifact, prefix)
			res, err := work(r.Context(), rq, lg)
			if err != nil {
				if errors.Is(err, b.ErrInvalid) {
					lg.Warn("Not started: " + err.Error())
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
					return
				}
				lg.Warn("Stopped: " + err.Error())
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error(), "partial": res})
				return
			}
			writeJSON(w, http.StatusOK, res)
		})
	}

	run("/donations/collect/start", cfg.BArtifacts["collect"], "[B collect]", func(ctx context.Context, rq request, lg orch.RunLog) (any, error) {
		from, to, err := b.ParseRange(rq.From, rq.To, time.Now())
		if err != nil {
			return nil, err
		}
		return cfg.B.Collect(ctx, from, to, lg)
	})
	run("/donations/month-end/start", cfg.BArtifacts["monthend"], "[B month-end]", func(ctx context.Context, rq request, lg orch.RunLog) (any, error) {
		first, last, err := b.ParseMonth(rq.Month, time.Now())
		if err != nil {
			return nil, err
		}
		return cfg.B.MonthEnd(ctx, first, last, lg)
	})
	run("/donations/reconcile/start", cfg.BArtifacts["reconcile"], "[B reconcile]", func(ctx context.Context, rq request, lg orch.RunLog) (any, error) {
		first, last, err := b.ParseMonth(rq.Month, time.Now())
		if err != nil {
			return nil, err
		}
		return cfg.B.Reconcile(ctx, first, last, lg)
	})

	mux.HandleFunc("GET /donations/collected", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w) {
			return
		}
		v, err := cfg.B.Collected(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, v)
	})
	mux.HandleFunc("GET /donations/reconciliation", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w) {
			return
		}
		rep, err := cfg.B.Report(r.URL.Query().Get("month"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, rep)
	})
	mux.HandleFunc("GET /donations/files/{kind}/{name}", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w) {
			return
		}
		name := r.PathValue("name")
		p := cfg.B.File(r.PathValue("kind"), name)
		if p == "" {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such file"})
			return
		}
		disp := "inline"
		if r.URL.Query().Get("download") != "" {
			disp = "attachment"
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", disp+`; filename="`+name+`"`)
		http.ServeFile(w, r, p)
	})
	mux.HandleFunc("POST /donations/reset", func(w http.ResponseWriter, r *http.Request) {
		if !ready(w) {
			return
		}
		if !bLock.TryLock() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": store.ErrBusy.Error()})
			return
		}
		defer bLock.Unlock()
		if err := cfg.B.Reset(r.Context()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "Process B's collected data and files were cleared."})
	})
}

// runLog finds the run to log to: the one named in the request, or else the running main job
// of the process's script. Called from outside a job, there is none and the console is used.
func runLog(ctx context.Context, cfg Config, runID, artifact, prefix string) orch.RunLog {
	lg := orch.RunLog{Client: cfg.Orch, RunID: strings.TrimSpace(runID), Prefix: prefix}
	if cfg.Orch == nil || lg.RunID != "" || artifact == "" {
		return lg
	}
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	id, err := cfg.Orch.FindRunning(c, artifact)
	switch {
	case err != nil:
		log.Printf("%s could not ask the orchestrator for the running %s job: %v", prefix, artifact, err)
	case id == "":
		log.Printf("%s no running %s job found; logging to this console only", prefix, artifact)
	default:
		lg.RunID = id
		log.Printf("%s logging to run %s", prefix, id)
	}
	return lg
}

// decode reads an optional JSON body. An empty body is the same as {}.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return false
	}
	if strings.TrimSpace(string(b)) == "" {
		return true
	}
	if err := json.Unmarshal(b, v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request body is not valid JSON: " + err.Error()})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
