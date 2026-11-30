// Package api is the invoice service's HTTP interface. A failure is
// {"error":{"code":"...","message":"..."}}; a mail credential is never echoed.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-pdf/fpdf"

	"tracto/invoice-service/internal/engine"
	"tracto/invoice-service/internal/mail"
)

// Server holds what the handlers use.
type Server struct {
	Mail   mail.Sender
	Engine *engine.Engine // set to serve the run routes
	mux    *http.ServeMux
}

func New(s *Server) *Server {
	s.mux = http.NewServeMux()
	s.mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("POST /mail/test", s.mailTest)
	if s.Engine != nil {
		s.RegisterRuns()
		s.RegisterApproval()
	}
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// Handle adds a route; later stories register theirs through it.
func (s *Server) Handle(pattern string, h http.HandlerFunc) { s.mux.HandleFunc(pattern, h) }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError sends {"error":{"code","message"}}.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

// WriteJSON sends v with the status.
func WriteJSON(w http.ResponseWriter, status int, v any) { writeJSON(w, status, v) }

// DecodeJSON reads a JSON body into v, answering 400 itself when it cannot.
func DecodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		WriteError(w, http.StatusBadRequest, "INVALID_REQUEST", "the body is not valid JSON")
		return false
	}
	return true
}

// mailTest sends one mail with a small generated PDF attached, to prove the app registration.
//
//	POST /mail/test {"mail": {tenantId, clientId, clientSecret, from}, "to": "..."}
func (s *Server) mailTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mail mail.Creds `json:"mail"`
		To   string     `json:"to"`
	}
	if !DecodeJSON(w, r, &req) {
		return
	}
	if f := req.Mail.Missing(); f != "" {
		WriteError(w, http.StatusBadRequest, "MAIL_SETTINGS_MISSING", f+" is empty")
		return
	}
	to := strings.TrimSpace(req.To)
	if to == "" {
		to = req.Mail.From
	}
	dir, err := os.MkdirTemp("", "invoice-mail-test")
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	defer os.RemoveAll(dir)
	pdfPath := filepath.Join(dir, "mail-test.pdf")
	if err := testPDF(pdfPath); err != nil {
		WriteError(w, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	err = s.Mail.Send(r.Context(), req.Mail, mail.Message{
		To:          []string{to},
		Subject:     "Invoice service test mail",
		HTMLBody:    "<p>This test mail was sent by the invoice service through Microsoft Graph.</p>",
		Attachments: []mail.Attachment{{Path: pdfPath}},
	})
	if err != nil {
		log.Printf("test mail to %s failed: %v", to, err)
		code := mail.Code(err)
		if code == "" {
			code = mail.CodeSendFailed
		}
		status := http.StatusBadGateway
		if code == mail.CodeInvalid {
			status = http.StatusBadRequest
		}
		WriteError(w, status, code, messageOf(err))
		return
	}
	log.Printf("test mail sent to %s", to)
	writeJSON(w, http.StatusOK, map[string]string{"sent": "true", "to": to})
}

func messageOf(err error) string {
	if e, ok := errors.AsType[*mail.Error](err); ok {
		return e.Message
	}
	return err.Error()
}

func testPDF(path string) error {
	p := fpdf.New("P", "mm", "A4", "")
	p.AddPage()
	p.SetFont("Helvetica", "", 14)
	p.Cell(0, 10, "Invoice service test attachment")
	return p.OutputFileAndClose(path)
}
