// Package server builds the orchestrator's HTTP router, so the binary and the tests serve the
// same API.
package server

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"tracto/orchestrator/internal/auth"
	"tracto/orchestrator/internal/handlers"
	"tracto/orchestrator/internal/middleware"
	"tracto/orchestrator/internal/scheduler"
	"tracto/orchestrator/internal/services"
	"tracto/orchestrator/internal/vault"
)

// Config is what the router needs besides the database.
type Config struct {
	JWTSecret string            // empty: parse-only JWT mode (development)
	AdminCIDR string            // empty: no admin address restriction
	HmacKeys  map[string]string // keyId -> secret for callbacks
	Vault     *vault.Vault      // master key of the credential store; nil: the store is locked
}

// NewRouter returns the orchestrator API over database.
func NewRouter(database *sql.DB, logger *slog.Logger, cfg Config) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Use(middleware.AuditLogging(database, logger))
	r.Use(middleware.JWTAuth(cfg.JWTSecret, database, logger))
	r.Use(middleware.AdminIPAllowlist(cfg.AdminCIDR, database, logger))

	// Health
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"Healthy"}`))
	})

	// Workers
	wh := handlers.NewWorkerHandler(database)
	r.Post("/workers/register", wh.Register)
	r.Post("/workers/{workerId}/offline", wh.MarkOffline)

	// Jobs
	jh := handlers.NewJobHandler(database)
	r.Post("/jobs", jh.CreateJob)
	r.Get("/jobs", jh.ListJobs)
	r.Post("/jobs/pull", jh.PullJob)
	r.Get("/jobs/{runId}", jh.GetJob)

	// Lease & heartbeat
	lh := handlers.NewLeaseHandler(database)
	r.Post("/jobs/{runId}/lease/accept", lh.AcceptLease)
	r.Post("/jobs/{runId}/heartbeat", lh.Heartbeat)

	// Result
	rsh := handlers.NewResultHandler(database)
	r.Post("/jobs/{runId}/result", rsh.CommitResult)

	// Reconcile
	rch := handlers.NewReconcileHandler(database)
	r.Post("/jobs/{runId}/reconcile", rch.Reconcile)

	// Cancel
	ch := handlers.NewCancelHandler(database)
	r.Post("/jobs/{runId}/cancel", ch.Cancel)

	// Artifacts
	ah := handlers.NewArtifactHandler(database)
	r.Get("/artifacts", ah.List)
	r.Put("/artifacts/{id}/versions/{version}", ah.Publish)
	r.Get("/artifacts/{id}/versions/{version}", ah.Get)
	r.Delete("/artifacts/{id}/versions/{version}", ah.Delete)
	r.Get("/artifacts/{id}/aliases", ah.GetAliases)
	r.Put("/artifacts/{id}/aliases/{alias}", ah.SetAlias)

	// Callbacks
	cbh := handlers.NewCallbackHandler(database, cfg.HmacKeys)
	r.Post("/callbacks", cbh.Receive)

	// Admin
	adh := handlers.NewAdminHandler(database)
	r.Get("/admin/runs", adh.ListUnknownRuns)
	r.Post("/admin/runs/{runId}/resolve", adh.ResolveRun)
	r.Get("/admin/security-events", adh.SecurityEvents)
	r.Get("/workers", wh.List)

	// Admin: telemetry
	th := handlers.NewTelemetryHandler(database)
	r.Get("/admin/telemetry", th.List)
	r.Get("/admin/telemetry/{runId}", th.GetByRun)

	// Run logs: what a runtime warned or failed about while it ran a job
	lgh := handlers.NewLogHandler(database)
	r.Post("/jobs/{runId}/logs", lgh.Append)
	r.Get("/admin/logs", lgh.List)
	r.Get("/admin/logs/{runId}", lgh.GetByRun)

	// Admin: schedules
	sh := handlers.NewScheduleHandler(database)
	r.Post("/admin/schedules", sh.Create)
	r.Get("/admin/schedules", sh.List)
	r.Get("/admin/schedules/completed", sh.Completed)
	r.Patch("/admin/schedules/{scheduleId}", sh.Update)
	r.Delete("/admin/schedules/{scheduleId}", sh.Delete)

	// Admin: continuation mappings
	cnh := handlers.NewContinuationHandler(database)
	r.Post("/admin/continuations", cnh.Create)
	r.Get("/admin/continuations", cnh.List)
	r.Delete("/admin/continuations/{mappingId}", cnh.Delete)

	// Sign-in, users, secrets, and groups with their variables. These routes check the signed-in user themselves
	// (a session token, not a worker token), so the worker token check skips them.
	sess := auth.NewService(database, cfg.JWTSecret)
	au := handlers.NewAuthHandler(database, sess)
	r.Post("/auth/login", au.Login)
	r.Post("/auth/logout", sess.Require("", au.Logout))
	r.Get("/auth/me", sess.Require("", au.Me))
	r.Post("/auth/password", sess.Require("", au.ChangePassword))
	r.Get("/admin/users", sess.Require(auth.PermUsers, au.ListUsers))
	r.Post("/admin/users", sess.Require(auth.PermUsers, au.CreateUser))
	r.Put("/admin/users/{username}", sess.Require(auth.PermUsers, au.UpdateUser))

	v := cfg.Vault
	if v == nil {
		v = vault.Locked()
	}
	// Unlocking a locked machine: the unlock service on the PC uses the worker token, the settings
	// and history use a signed-in user with the permission "Unlock machines".
	ulh := handlers.NewUnlockHandler(database, v)
	r.Post("/workers/{workerId}/unlock/poll", ulh.Poll)
	r.Post("/workers/{workerId}/unlock/{requestId}/result", ulh.Result)
	r.Get("/admin/unlock/workers/{workerId}", sess.Require(auth.PermView, ulh.GetSettings))
	r.Put("/admin/unlock/workers/{workerId}", sess.Require(auth.PermUnlock, ulh.PutSettings))
	r.Post("/admin/unlock/workers/{workerId}/reset", sess.Require(auth.PermUnlock, ulh.Reset))
	r.Get("/admin/unlock/requests", sess.Require(auth.PermView, ulh.ListRequests))

	ch2 := handlers.NewCredentialHandler(database, v)
	r.Get("/admin/credential-groups", sess.Require(auth.PermView, ch2.ListGroups))
	r.Post("/admin/credential-groups", sess.Require(auth.PermGroups, ch2.CreateGroup))
	r.Put("/admin/credential-groups/{name}", sess.Require(auth.PermGroups, ch2.UpdateGroup))
	r.Delete("/admin/credential-groups/{name}", sess.Require(auth.PermGroups, ch2.DeleteGroup))
	r.Get("/admin/credential-groups/{name}", sess.Require(auth.PermView, ch2.GetGroup))
	r.Put("/admin/credential-groups/{name}/variables", sess.Require(auth.PermSettings, ch2.PutVariables))
	r.Get("/admin/secrets", sess.Require(auth.PermView, ch2.ListSecrets))
	r.Post("/admin/secrets", sess.Require(auth.PermEdit, ch2.CreateSecret))
	r.Post("/admin/secrets/import", sess.Require(auth.PermEdit, ch2.ImportSecrets))
	r.Put("/admin/secrets/{name}", sess.Require(auth.PermEdit, ch2.UpdateSecret))
	r.Delete("/admin/secrets/{name}", sess.Require(auth.PermEdit, ch2.DeleteSecret))
	r.Get("/admin/secrets/{name}/events", sess.Require(auth.PermView, ch2.Events))
	revealRoute := func(h http.HandlerFunc) http.HandlerFunc {
		return sess.Require("", func(w http.ResponseWriter, r *http.Request) {
			p := auth.PrincipalFrom(r.Context())
			if !p.Has(auth.PermReveal) {
				ch2.RevealDenied(chi.URLParam(r, "name"), p.Username)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				w.Write([]byte(`{"error":"FORBIDDEN","message":"This needs the permission ` + auth.PermReveal + `"}`))
				return
			}
			h(w, r)
		})
	}
	r.Post("/admin/secrets/{name}/reveal", revealRoute(ch2.RevealSecret("reveal")))
	r.Post("/admin/secrets/{name}/copy", revealRoute(ch2.RevealSecret("copy")))

	// What a running job reads: the variables its script names (worker token, like the rest of /jobs)
	rc := handlers.NewRunCredentialHandler(database, v)
	r.Post("/jobs/{runId}/env", rc.Env)

	return r
}

// StartBackground starts the monitors and the scheduler; they stop when ctx ends.
func StartBackground(ctx context.Context, database *sql.DB, logger *slog.Logger) {
	go services.LeaseExpiryMonitor(ctx, database, logger)
	go services.DeadlineMonitor(ctx, database, logger)
	go scheduler.New(database, logger).Run(ctx)
}
