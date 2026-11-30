// Package portal is the billing portal's web application: sign-in, invoice report and invoice
// documents. Pages are server-rendered HTML forms whose fields carry labels and whose buttons
// carry visible text, so browser scripts name every element by label or role.
package portal

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"html/template"
	"log"
	"net/http"
	"sync"
	"time"

	"tracto/billing-portal/internal/data"
)

//go:embed templates/*.html static/*
var assets embed.FS

const (
	sessionCookie = "billing_session"
	sessionLife   = 8 * time.Hour
)

// Config holds the portal's sign-in.
type Config struct {
	Username string
	Password string
}

// Server serves the portal.
type Server struct {
	cfg   Config
	store *data.Store
	pages map[string]*template.Template
	mux   *http.ServeMux
	now   func() time.Time

	mu       sync.Mutex
	sessions map[string]time.Time // session id -> expiry
}

// New builds the portal over the given invoices. It panics if a template does not parse, which is a build error.
func New(cfg Config, store *data.Store) *Server {
	s := &Server{cfg: cfg, store: store, now: time.Now, sessions: map[string]time.Time{}, pages: map[string]*template.Template{}}
	for _, name := range []string{"login", "report", "documents"} {
		s.pages[name] = template.Must(template.ParseFS(assets, "templates/layout.html", "templates/"+name+".html"))
	}

	s.mux = http.NewServeMux()
	s.mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	s.mux.Handle("GET /static/", http.FileServerFS(assets))
	s.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/report", http.StatusSeeOther)
	})
	s.mux.HandleFunc("GET /login", s.loginPage)
	s.mux.HandleFunc("POST /login", s.login)
	s.mux.HandleFunc("POST /logout", s.logout)
	s.mux.Handle("GET /report", s.signedIn(s.reportPage))
	s.mux.Handle("POST /report", s.signedIn(s.runReport))
	s.mux.Handle("GET /report/export", s.signedIn(s.exportReport))
	s.mux.Handle("GET /documents", s.signedIn(s.documentsPage))
	s.mux.Handle("GET /documents/{invoice}/{doc}", s.signedIn(s.download))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// page data shared by every template.
type pageData struct {
	Title    string
	SignedIn bool
	Error    string
	Data     any
}

func (s *Server) render(w http.ResponseWriter, name string, status int, d pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.pages[name].ExecuteTemplate(w, "layout", d); err != nil {
		log.Printf("rendering %s: %v", name, err)
	}
}

// --- sessions ---

func (s *Server) newSession() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	id := hex.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, exp := range s.sessions { // drop expired sessions while we are here
		if now.After(exp) {
			delete(s.sessions, k)
		}
	}
	s.sessions[id] = now.Add(sessionLife)
	return id
}

func (s *Server) validSession(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.sessions[c.Value]
	return ok && s.now().Before(exp)
}

func (s *Server) signedIn(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.validSession(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	})
}

// --- sign-in ---

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, "login", http.StatusOK, pageData{Title: "Sign in"})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	user, pass := r.PostFormValue("username"), r.PostFormValue("password")
	okUser := subtle.ConstantTimeCompare([]byte(user), []byte(s.cfg.Username)) == 1
	okPass := subtle.ConstantTimeCompare([]byte(pass), []byte(s.cfg.Password)) == 1
	if !okUser || !okPass {
		log.Printf("sign-in refused for user %q", user) // never the password
		s.render(w, "login", http.StatusUnauthorized, pageData{Title: "Sign in", Error: "User name or password is wrong"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: s.newSession(), Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(sessionLife.Seconds()),
	})
	log.Printf("signed in: %q", user)
	http.Redirect(w, r, "/report", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.mu.Lock()
		delete(s.sessions, c.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
