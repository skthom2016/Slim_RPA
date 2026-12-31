// Package api serves the integration service's HTTP endpoints.
package api

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"

	"tracto/integration-service/internal/apperr"
	"tracto/integration-service/internal/guard"
	"tracto/integration-service/internal/mail"
	"tracto/integration-service/internal/store"
)

// Server holds what the handlers need.
type Server struct {
	Guard *guard.Guard
	Store *store.Store
	Mail  *mail.Factory
	Log   *log.Logger
}

const maxBody = 8 << 20

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			s.fail(w, r, apperr.New(apperr.InvalidRequest, "use GET"))
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	post := func(path string, h func(context.Context, *http.Request) (any, []string, error)) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				s.fail(w, r, apperr.New(apperr.InvalidRequest, "use POST"))
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
			defer cancel()
			out, secrets, err := h(ctx, r)
			if err != nil {
				s.fail(w, r, err, secrets...)
				return
			}
			s.logf("%s %s 200", r.Method, r.URL.Path)
			writeJSON(w, http.StatusOK, out)
		})
	}
	post("/mail/test", s.mailTest)
	post("/mail/fetch", s.mailFetch)
	post("/mail/save", s.mailSave)
	post("/mail/processed", s.mailProcessed)
	post("/mail/send", s.mailSend)
	post("/files/exists", s.filesExists)
	post("/files/list", s.filesList)
	post("/files/mkdirs", s.filesMkdirs)
	post("/files/copy", s.filesCopy)
	post("/files/move", s.filesMove)
	post("/files/delete", s.filesDelete)
	post("/files/hash", s.filesHash)
	post("/workitems/add", s.wiAdd)
	post("/workitems/claim", s.wiClaim)
	post("/workitems/update", s.wiUpdate)
	post("/workitems/list", s.wiList)
	post("/workitems/reset", s.wiReset)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.fail(w, r, apperr.New(apperr.NotFound, "no such endpoint"))
	})
	return mux
}

func (s *Server) logf(format string, args ...any) {
	if s.Log != nil {
		s.Log.Printf(format, args...)
	}
}

// fail answers with the error format. The message is cleaned of every secret of the request, and
// only the method, the path, the code and the cleaned message are logged, never a body.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error, secrets ...string) {
	code, msg := apperr.Of(err)
	msg = apperr.Redact(msg, secrets)
	s.logf("%s %s %s: %s", r.Method, r.URL.Path, code, msg)
	writeJSON(w, apperr.Status(code), map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// decode reads the JSON body into v. An error never quotes the body.
func decode(r *http.Request, v any) error {
	b, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxBody))
	if err != nil {
		return apperr.New(apperr.InvalidRequest, "the request body could not be read")
	}
	if err := json.Unmarshal(b, v); err != nil {
		return apperr.New(apperr.InvalidRequest, "the request body is not valid JSON of the expected shape")
	}
	return nil
}

// dbErr hides database detail.
func dbErr(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*apperr.Error); ok {
		return err
	}
	return apperr.New(apperr.Internal, "database error")
}
