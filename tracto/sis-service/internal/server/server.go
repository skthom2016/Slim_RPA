// Package server is the HTTP face of the SIS service: the four start calls and the batch views.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"tracto/sis-service/internal/flows"
	"tracto/sis-service/internal/store"
)

// Server routes the calls.
type Server struct {
	Env *flows.Env
}

type flow struct {
	name string
	run  func(*flows.Env, context.Context, *store.Batch, flows.Request)
	need func(ctx context.Context, req flows.Request, e *flows.Env) error // checks the credentials the flow cannot work without
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

func ok(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { ok(w, 200, map[string]string{"status": "ok"}) })

	def := map[string]flow{
		"/maildispatch/start": {"maildispatch", (*flows.Env).Dispatch, s.needMailboxes},
		"/padvice/start":      {"padvice", (*flows.Env).PAdvice, func(context.Context, flows.Request, *flows.Env) error { return nil }},
		"/bankcheck/start":    {"bankcheck", (*flows.Env).BankCheck, needFusion},
		"/carun/start":        {"carun", (*flows.Env).CARun, needFusion},
	}
	for path, f := range def {
		mux.HandleFunc("POST "+path, s.start(f))
	}
	mux.HandleFunc("GET /batches", func(w http.ResponseWriter, r *http.Request) {
		ok(w, 200, map[string]any{"batches": s.Env.Store.List(30)})
	})
	mux.HandleFunc("GET /batches/{id}", func(w http.ResponseWriter, r *http.Request) {
		b, found := s.Env.Store.Get(r.PathValue("id"))
		if !found {
			fail(w, 404, "NOT_FOUND", "no such batch")
			return
		}
		ok(w, 200, b)
	})
	mux.HandleFunc("POST /demochain/start", s.chain(def))
	mux.HandleFunc("POST /mail/test", s.mailTest)
	return mux
}

func needFusion(_ context.Context, req flows.Request, _ *flows.Env) error {
	f := req.Credentials.Fusion
	if f == nil || f.User == "" || f.Password == "" {
		return fmt.Errorf("fusion")
	}
	return nil
}

func (s *Server) needMailboxes(ctx context.Context, req flows.Request, e *flows.Env) error {
	c, err := e.Config(ctx)
	if err != nil {
		return fmt.Errorf("configuration: %v", err)
	}
	ents, err := c.Select(req.Entities)
	if err != nil {
		return err
	}
	for _, ent := range ents {
		if _, err := req.Credentials.Mailbox(ent.Mailbox); err != nil {
			return fmt.Errorf("%s", strings.TrimPrefix(err.Error(), "CREDENTIAL_MISSING: "))
		}
	}
	return nil
}

func (s *Server) start(f flow) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req flows.Request
		dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
		if err := dec.Decode(&req); err != nil && err != io.EOF {
			// The message never echoes the body: it may hold credentials.
			fail(w, 400, "INVALID_BODY", "the request body is not valid JSON")
			return
		}
		req.Normalize()
		if _, err := s.Env.Day(req); err != nil {
			fail(w, 400, "INVALID_DATE", err.Error())
			return
		}
		if c, err := s.Env.Config(r.Context()); err != nil {
			fail(w, 500, "CONFIG_UNREADABLE", err.Error())
			return
		} else if _, err := c.Select(req.Entities); err != nil {
			fail(w, 400, "INVALID_ENTITY", err.Error())
			return
		}
		if err := f.need(r.Context(), req, s.Env); err != nil {
			fail(w, 400, "CREDENTIAL_MISSING", "missing credentials for "+err.Error())
			return
		}
		if s.Env.Store.Running(f.name) {
			fail(w, 409, "BUSY", "this flow is already running")
			return
		}
		b := s.Env.Store.Create(f.name, map[string]any{"date": req.Date, "entities": req.Entities, "force": req.Force})
		go func() {
			defer func() {
				if rec := recover(); rec != nil {
					s.Env.Log.Error("flow panicked", "flow", f.name)
					b.Finish(store.Failed, map[string]any{"error": "INTERNAL: the flow stopped unexpectedly"})
				}
			}()
			f.run(s.Env, context.Background(), b, req)
		}()
		ok(w, 202, map[string]any{"accepted": true, "batchId": b.ID})
	}
}

// mailTest checks each mailbox the credentials cover without reading any mail.
func (s *Server) mailTest(w http.ResponseWriter, r *http.Request) {
	var req flows.Request
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		fail(w, 400, "INVALID_BODY", "the request body is not valid JSON")
		return
	}
	out := map[string]any{}
	for _, name := range []string{"gmail", "outlook"} {
		acct, err := req.Credentials.Mailbox(name)
		if err != nil {
			out[name] = map[string]any{"ok": false, "code": "CREDENTIAL_MISSING"}
			continue
		}
		var reply map[string]any
		if err := s.Env.Integ.Call(r.Context(), "/mail/test", map[string]any{"account": acct}, &reply); err != nil {
			code := "ERROR"
			if ie, isInteg := err.(interface{ Error() string }); isInteg {
				code = strings.SplitN(ie.Error(), ":", 2)[0]
			}
			out[name] = map[string]any{"ok": false, "code": code}
			continue
		}
		out[name] = map[string]any{"ok": true}
	}
	ok(w, 200, out)
}

// chain runs the flows in the order of the daily chain (mail dispatch, PDF extraction, bank check,
// collection accounting run) and stops at the first flow that ends with a failed or held item.
func (s *Server) chain(def map[string]flow) http.HandlerFunc {
	order := []string{"/maildispatch/start", "/padvice/start", "/bankcheck/start", "/carun/start"}
	return func(w http.ResponseWriter, r *http.Request) {
		var req flows.Request
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil && err != io.EOF {
			fail(w, 400, "INVALID_BODY", "the request body is not valid JSON")
			return
		}
		req.Normalize()
		if _, err := s.Env.Day(req); err != nil {
			fail(w, 400, "INVALID_DATE", err.Error())
			return
		}
		if c, err := s.Env.Config(r.Context()); err != nil {
			fail(w, 500, "CONFIG_UNREADABLE", err.Error())
			return
		} else if _, err := c.Select(req.Entities); err != nil {
			fail(w, 400, "INVALID_ENTITY", err.Error())
			return
		}
		for _, p := range order {
			if err := def[p].need(r.Context(), req, s.Env); err != nil {
				fail(w, 400, "CREDENTIAL_MISSING", "missing credentials for "+err.Error())
				return
			}
			if s.Env.Store.Running(def[p].name) {
				fail(w, 409, "BUSY", def[p].name+" is already running")
				return
			}
		}
		if s.Env.Store.Running("demochain") {
			fail(w, 409, "BUSY", "the chain is already running")
			return
		}
		cb := s.Env.Store.Create("demochain", map[string]any{"date": req.Date, "entities": req.Entities})
		go func() {
			defer func() {
				if rec := recover(); rec != nil {
					cb.Finish(store.Failed, map[string]any{"error": "INTERNAL: the chain stopped unexpectedly"})
				}
			}()
			for _, p := range order {
				f := def[p]
				cb.SetItem(f.name, store.Pending, "", nil)
			}
			for _, p := range order {
				f := def[p]
				b := s.Env.Store.Create(f.name, map[string]any{"date": req.Date, "entities": req.Entities, "chain": cb.ID})
				cb.SetItem(f.name, store.Running, "", map[string]any{"batchId": b.ID})
				f.run(s.Env, context.Background(), b, req)
				snap, _ := s.Env.Store.Get(b.ID)
				if snap.Status != store.Done {
					cb.SetItem(f.name, store.Failed, "the flow ended with failed or held items", map[string]any{"batchId": b.ID, "result": snap.Result})
					cb.Finish(store.Failed, map[string]any{"stoppedAt": f.name})
					return
				}
				cb.SetItem(f.name, store.Done, "", map[string]any{"batchId": b.ID, "result": snap.Result})
			}
			cb.Finish(store.Done, map[string]any{"flows": len(order)})
		}()
		ok(w, 202, map[string]any{"accepted": true, "batchId": cb.ID})
	}
}
