package api

import (
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"strings"

	"tracto/invoice-service/internal/engine"
	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/store"
)

// RegisterRuns adds the run routes. s.Engine must be set.
func (s *Server) RegisterRuns() {
	s.Handle("POST /runs", s.startRun)
	s.Handle("GET /runs/{runId}", s.getRun)
	s.Handle("POST /runs/{runId}/release", s.release)
}

// release starts mail, archive and summary for a decided run (called by invoice-release-main).
//
//	POST /runs/{runId}/release {"mail": {...}}
func (s *Server) release(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mail mail.Creds `json:"mail"`
	}
	if !DecodeJSON(w, r, &req) {
		return
	}
	run, err := s.Engine.Release(r.Context(), r.PathValue("runId"), req.Mail)
	if err != nil {
		engineError(w, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, map[string]string{"runId": run.ID, "state": run.State, "phase": run.Phase})
}

// engineError answers an engine refusal with its status and code, anything else with 500.
func engineError(w http.ResponseWriter, err error) {
	if e, ok := errors.AsType[*engine.Error](err); ok {
		WriteError(w, e.Status, e.Code, e.Message)
		return
	}
	log.Printf("internal error: %v", err)
	WriteError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
}

// startRun starts a run, or continues resumeRunId with fresh mail credentials.
//
//	POST /runs {"configPath": "...", "resumeRunId": "", "mail": {...}}
func (s *Server) startRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConfigPath  string     `json:"configPath"`
		ResumeRunID string     `json:"resumeRunId"`
		Mail        mail.Creds `json:"mail"`
	}
	if !DecodeJSON(w, r, &req) {
		return
	}
	resume := strings.TrimSpace(req.ResumeRunID)
	if strings.HasPrefix(resume, "${") { // the job parameter was left empty
		resume = ""
	}
	if resume != "" {
		run, err := s.Engine.Resume(r.Context(), resume, req.Mail)
		if err != nil {
			engineError(w, err)
			return
		}
		WriteJSON(w, http.StatusAccepted, map[string]string{"runId": run.ID, "state": run.State, "phase": run.Phase})
		return
	}
	run, err := s.Engine.StartRun(r.Context(), req.ConfigPath, req.Mail)
	if err != nil {
		engineError(w, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, map[string]string{
		"runId": run.ID, "state": run.State, "phase": run.Phase, "runFolder": filepath.ToSlash(run.RunFolder),
	})
}

type invoiceView struct {
	Invoice        string `json:"invoice"`
	Client         string `json:"client"`
	Status         string `json:"status"`
	FailedActivity string `json:"failedActivity,omitempty"`
	Error          string `json:"error,omitempty"`
	Decision       string `json:"decision,omitempty"`
	MailStatus     string `json:"mailStatus,omitempty"`
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("runId")
	run, err := s.Engine.Store.Run(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "RUN_NOT_FOUND", "no run "+id)
		return
	}
	if err != nil {
		engineError(w, err)
		return
	}
	invs, err := s.Engine.Store.Invoices(r.Context(), id)
	if err != nil {
		engineError(w, err)
		return
	}
	exc, err := s.Engine.Store.Exceptions(r.Context(), id)
	if err != nil {
		engineError(w, err)
		return
	}
	counts := map[string]int{"listed": len(invs), "exceptions": len(exc)}
	views := []invoiceView{}
	for _, v := range invs {
		switch v.Status {
		case "Merged", "AwaitingReview", "Approved", "Rejected", "Mailed", "MailFailed", "Archived":
			counts["merged"]++
		}
		switch v.Decision {
		case "Approved":
			counts["approved"]++
		case "Rejected":
			counts["rejected"]++
		}
		if v.MailStatus == "Mailed" {
			counts["mailed"]++
		}
		views = append(views, invoiceView{v.Invoice, v.Client, v.Status, v.FailedActivity, v.Error, v.Decision, v.MailStatus})
	}
	out := map[string]any{
		"runId": run.ID, "state": run.State, "phase": run.Phase, "message": run.Message,
		"startedAt": run.StartedAt, "runFolder": filepath.ToSlash(run.RunFolder),
		"counts": counts, "invoices": views,
	}
	if !run.FinishedAt.IsZero() {
		out["finishedAt"] = run.FinishedAt
	}
	if run.Summary != nil {
		out["summary"] = run.Summary
	}
	WriteJSON(w, http.StatusOK, out)
}
