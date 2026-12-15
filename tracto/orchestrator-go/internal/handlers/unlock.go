package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"tracto/orchestrator/internal/auth"
	"tracto/orchestrator/internal/vault"
)

// Unlocking a locked machine for desktop work.
//
// A desktop worker reports the state of its session with every job pull. When it is locked and a
// desktop run is waiting, the Orchestrator opens an unlock request for that worker. The unlock
// service on the machine (a Windows service, outside the user's session) polls for it, receives
// the robot account's password sealed for that one request, hands it to Windows, and reports the
// result. The desktop worker then reports an unlocked session and receives the waiting run.

const (
	unlockOpen      = "Open"
	unlockSent      = "Sent"
	unlockSucceeded = "Succeeded"
	unlockFailed    = "Failed"
	unlockExpired   = "Expired"
)

// unlockSettings are the per-worker settings.
type unlockSettings struct {
	Enabled     bool
	Username    string
	Secret      string
	WaitSeconds int
	MaxFailures int
	Failures    int
	Blocked     bool
	// SettleSeconds: how long after the last locked report a desktop job is still held.
	SettleSeconds int
}

func loadUnlockSettings(db *sql.DB, workerID string) (unlockSettings, bool) {
	var s unlockSettings
	err := db.QueryRow(`SELECT UnlockEnabled,UnlockUsername,UnlockSecret,UnlockWaitSeconds,UnlockMaxFailures,UnlockFailures,UnlockBlocked,UnlockSettleSeconds
		FROM WorkerRecords WHERE WorkerId=$1`, workerID).
		Scan(&s.Enabled, &s.Username, &s.Secret, &s.WaitSeconds, &s.MaxFailures, &s.Failures, &s.Blocked, &s.SettleSeconds)
	return s, err == nil
}

// unlockJournal writes an UNLOCK_* entry against the waiting run, in the journal and in the
// telemetry the run's timeline is built from, so the run shows an "Unlock machine" step.
func unlockJournal(db *sql.DB, runID, eventType string, payload map[string]any) {
	b, _ := json.Marshal(payload)
	now := time.Now().UTC()
	_, _ = db.Exec(`INSERT INTO JournalEntries(Id,RunId,AttemptId,EventType,OccurredAt,Payload) VALUES($1,$2,$3,$4,$5,$6)`,
		uuid.NewString(), runID, nil, eventType, now.Format(time.RFC3339Nano), string(b))
	worker, _ := payload["workerId"].(string)
	_, _ = db.Exec(`INSERT INTO TelemetryEvents(Id,RunId,WorkerId,EventType,OccurredAt,Metadata) VALUES($1,$2,$3,$4,$5,$6)`,
		uuid.NewString(), runID, nullText(worker), eventType, now, string(b))
}

func unlockEvent(db *sql.DB, kind, worker, actor string, detail map[string]any) {
	b, _ := json.Marshal(detail)
	_, _ = db.Exec(`INSERT INTO CredentialEvents(EventId,At,Kind,Credential,Actor,Detail) VALUES($1,$2,$3,$4,$5,$6)`,
		uuid.NewString(), time.Now().UTC(), kind, worker, actor, string(b))
}

// failWaitingRun ends a queued run whose machine could not be unlocked.
func failWaitingRun(db *sql.DB, runID, msg string) {
	now := time.Now().UTC()
	res, err := db.Exec(`UPDATE RunRecords SET State='Failed',UpdatedAt=$1 WHERE Id=$2 AND State='Queued'`, now, runID)
	if err != nil {
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}
	_, _ = db.Exec(`INSERT INTO RunLogs(Id,RunId,WorkerId,Level,Message,OccurredAt,ReceivedAt) VALUES($1,$2,'','Error',$3,$4,$4)`,
		uuid.NewString(), runID, msg, now)
	unlockJournal(db, runID, "UNLOCK_FAILED", map[string]any{"message": msg})
	advanceSegments(db, runID, "Failed")
}

// recordUnlockFailure counts a failed or expired unlock. At the allowed number it blocks further
// attempts and ends the waiting run.
func recordUnlockFailure(db *sql.DB, workerID, runID, reason string) {
	var failures, max int
	err := db.QueryRow(`UPDATE WorkerRecords SET UnlockFailures=UnlockFailures+1 WHERE WorkerId=$1
		RETURNING UnlockFailures,UnlockMaxFailures`, workerID).Scan(&failures, &max)
	if err != nil {
		return
	}
	if failures >= max {
		_, _ = db.Exec(`UPDATE WorkerRecords SET UnlockBlocked=TRUE WHERE WorkerId=$1`, workerID)
		unlockEvent(db, "UNLOCK_BLOCKED", workerID, "system", map[string]any{"failures": failures})
		failWaitingRun(db, runID, fmt.Sprintf(
			"The machine of worker %s could not be unlocked (%s). Unlocking is stopped after %d failed attempts; an administrator must reset it.",
			workerID, reason, max))
	}
}

// serviceFreshSeconds is how long a report of the unlock service counts as current.
const serviceFreshSeconds = 15

// recordSessionState stores the reported state of a worker's session and, when it differs from
// the one stored before for that source, adds a line to the history. source is "pull" (the
// worker's own job pull) or "service" (the unlock service on the machine). The two are kept apart
// because they can disagree: the service reads Windows' session information, which sees a locked
// screen that the worker's own check can miss.
func recordSessionState(db *sql.DB, workerID, state, source string) {
	if state == "" {
		return
	}
	now := time.Now().UTC()
	var before string
	if source == "service" {
		_ = db.QueryRow(`SELECT ServiceSessionState FROM WorkerRecords WHERE WorkerId=$1`, workerID).Scan(&before)
		_, _ = db.Exec(`UPDATE WorkerRecords SET ServiceSessionState=$1,ServiceReportedAt=$2 WHERE WorkerId=$3`, state, now, workerID)
	} else {
		_ = db.QueryRow(`SELECT SessionState FROM WorkerRecords WHERE WorkerId=$1`, workerID).Scan(&before)
		_, _ = db.Exec(`UPDATE WorkerRecords SET SessionState=$1,SessionReportedAt=$2 WHERE WorkerId=$3`, state, now, workerID)
	}
	if state == "locked" {
		_, _ = db.Exec(`UPDATE WorkerRecords SET LastLockedAt=$1 WHERE WorkerId=$2`, now, workerID)
	}
	if before != state {
		_, _ = db.Exec(`INSERT INTO WorkerSessionHistory(WorkerId,State,Source,ObservedAt) VALUES($1,$2,$3,$4)`, workerID, state, source, now)
	}
}

// serviceSaysLocked is true when the unlock service reported a locked session a moment ago.
func serviceSaysLocked(db *sql.DB, workerID string) bool {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM WorkerRecords WHERE WorkerId=$1 AND ServiceSessionState='locked'
		AND ServiceReportedAt > $2`, workerID, time.Now().UTC().Add(-serviceFreshSeconds*time.Second)).Scan(&n)
	return n > 0
}

// stillSettling is true while the worker's wait after an unlock has not passed: a locked report
// was seen less than UnlockSettleSeconds ago.
func stillSettling(db *sql.DB, workerID string) bool {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM WorkerRecords WHERE WorkerId=$1 AND UnlockSettleSeconds>0
		AND LastLockedAt IS NOT NULL AND LastLockedAt > now() - make_interval(secs => UnlockSettleSeconds)`, workerID).Scan(&n)
	return n > 0
}

// effectiveSessionState is what the worker list shows: locked when either source says so.
func effectiveSessionState(pull string, serviceLocked bool, service string) string {
	if pull == "locked" || serviceLocked {
		return "locked"
	}
	if pull != "" {
		return pull
	}
	return service
}

// noteWorkerSession is called when a desktop worker or its unlock service reports the session
// state. An unlocked session closes any open unlock request as succeeded and clears the failures.
// A locked one, with a desktop run waiting, opens a request when unlocking is on.
func noteWorkerSession(db *sql.DB, workerID, runtimeType, state, source string) {
	now := time.Now().UTC()
	if state == "interactive" {
		if source == "pull" && serviceSaysLocked(db, workerID) {
			return // the service still sees a locked screen
		}
		res, err := db.Exec(`UPDATE UnlockRequests SET State='Succeeded',FinishedAt=$1 WHERE WorkerId=$2 AND State IN ('Open','Sent')`, now, workerID)
		if err == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				_, _ = db.Exec(`UPDATE WorkerRecords SET UnlockFailures=0 WHERE WorkerId=$1`, workerID)
			}
		}
		return
	}
	if state != "locked" || !strings.EqualFold(runtimeType, "desktop") {
		return
	}
	ensureUnlockRequest(db, workerID)
}

// ensureUnlockRequest opens a request for the oldest queued desktop run when the worker is locked
// and unlocking is on, and closes one that has run out of time.
func ensureUnlockRequest(db *sql.DB, workerID string) {
	s, ok := loadUnlockSettings(db, workerID)
	if !ok || !s.Enabled || s.Blocked || s.Username == "" || s.Secret == "" {
		return
	}
	var runID string
	err := db.QueryRow(`SELECT Id FROM RunRecords WHERE State='Queued' AND RuntimeType IN ('','desktop')
		ORDER BY CreatedAt ASC LIMIT 1`).Scan(&runID)
	if err != nil {
		return // nothing waiting for the desktop
	}
	now := time.Now().UTC()

	var openID, openRun string
	var expires time.Time
	err = db.QueryRow(`SELECT Id,RunId,ExpiresAt FROM UnlockRequests WHERE WorkerId=$1 AND State IN ('Open','Sent')
		ORDER BY CreatedAt DESC LIMIT 1`, workerID).Scan(&openID, &openRun, &expires)
	if err == nil {
		if now.Before(expires) {
			return // still within its time
		}
		_, _ = db.Exec(`UPDATE UnlockRequests SET State='Expired',FinishedAt=$1,Error='no unlock within the wait limit' WHERE Id=$2`, now, openID)
		unlockJournal(db, openRun, "UNLOCK_EXPIRED", map[string]any{"requestId": openID, "workerId": workerID})
		recordUnlockFailure(db, workerID, openRun, "it did not unlock within the wait limit")
		if s2, _ := loadUnlockSettings(db, workerID); s2.Blocked {
			return
		}
	}
	id := uuid.NewString()
	if _, err := db.Exec(`INSERT INTO UnlockRequests(Id,WorkerId,RunId,State,CreatedAt,ExpiresAt) VALUES($1,$2,$3,'Open',$4,$5)`,
		id, workerID, runID, now, now.Add(time.Duration(s.WaitSeconds)*time.Second)); err != nil {
		return
	}
	unlockJournal(db, runID, "UNLOCK_REQUESTED", map[string]any{"requestId": id, "workerId": workerID})
	unlockEvent(db, "UNLOCK_REQUESTED", workerID, "system", map[string]any{"requestId": id, "runId": runID})
}

// UnlockHandler serves the unlock service on the machine and the administrators' settings.
type UnlockHandler struct {
	db    *sql.DB
	vault *vault.Vault
}

func NewUnlockHandler(db *sql.DB, v *vault.Vault) *UnlockHandler { return &UnlockHandler{db: db, vault: v} }

// POST /workers/{workerId}/unlock/poll   {"sessionState":"locked","publicKey":"<base64 DER>"}
//
// The unlock service asks for work. The answer is {"request":null}, or a request whose "encrypted"
// field opens to {"username":"...","password":"..."} with the request id as additional data. The
// password is only given while the session is reported locked, to a worker whose unlocking is on
// and not blocked, and only once per request.
func (h *UnlockHandler) Poll(w http.ResponseWriter, r *http.Request) {
	workerID := chi.URLParam(r, "workerId")
	var req struct {
		SessionState string `json:"sessionState"`
		PublicKey    string `json:"publicKey"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	state := strings.ToLower(strings.TrimSpace(req.SessionState))
	if _, ok := loadUnlockSettings(h.db, workerID); !ok {
		errResp(w, http.StatusNotFound, "WORKER_NOT_FOUND", "worker not registered")
		return
	}
	recordSessionState(h.db, workerID, state, "service")
	noteWorkerSession(h.db, workerID, "desktop", state, "service")
	if state != "locked" {
		respond(w, http.StatusOK, map[string]any{"request": nil})
		return
	}
	s, _ := loadUnlockSettings(h.db, workerID)
	if !s.Enabled || s.Blocked {
		respond(w, http.StatusOK, map[string]any{"request": nil})
		return
	}
	var id, runID string
	err := h.db.QueryRow(`SELECT Id,RunId FROM UnlockRequests WHERE WorkerId=$1 AND State='Open' AND ExpiresAt>$2
		ORDER BY CreatedAt ASC LIMIT 1`, workerID, time.Now().UTC()).Scan(&id, &runID)
	if err == sql.ErrNoRows {
		respond(w, http.StatusOK, map[string]any{"request": nil})
		return
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	key, err := vault.ParseWorkerKey(req.PublicKey)
	if err != nil {
		errResp(w, http.StatusBadRequest, "PUBLIC_KEY_INVALID", "The password is sent only in encrypted form: "+err.Error())
		return
	}
	if h.vault.IsLocked() {
		errResp(w, http.StatusServiceUnavailable, "CREDENTIAL_STORE_LOCKED", "The secret store is locked: set "+vault.EnvKey+" for the orchestrator")
		return
	}
	var kind, cipher, keyID string
	err = h.db.QueryRow(`SELECT Kind,ValueCipher,KeyId FROM Secrets WHERE Name=$1`, s.Secret).Scan(&kind, &cipher, &keyID)
	if err != nil || kind != "text" {
		errResp(w, http.StatusConflict, "UNLOCK_SECRET_MISSING", "The unlock password secret does not exist or is not a text secret")
		return
	}
	password, err := h.vault.Open(cipher, keyID, s.Secret)
	if err != nil {
		errResp(w, http.StatusInternalServerError, "OPEN_ERROR", err.Error())
		return
	}
	plain, _ := json.Marshal(map[string]string{"username": s.Username, "password": password})
	sealed, err := vault.SealReply(key, plain, id)
	clear(plain)
	if err != nil {
		errResp(w, http.StatusInternalServerError, "SEAL_ERROR", "Could not encrypt the reply")
		return
	}
	// Mark it sent before answering, so one request is handed out once.
	res, err := h.db.Exec(`UPDATE UnlockRequests SET State='Sent',SentAt=$1 WHERE Id=$2 AND State='Open'`, time.Now().UTC(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		respond(w, http.StatusOK, map[string]any{"request": nil})
		return
	}
	unlockJournal(h.db, runID, "UNLOCK_SENT", map[string]any{"requestId": id, "workerId": workerID})
	unlockEvent(h.db, "READ_FOR_UNLOCK", s.Secret, "worker:"+workerID, map[string]any{"requestId": id, "runId": runID})
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, map[string]any{"request": map[string]any{"id": id, "runId": runID, "encrypted": sealed}})
}

// POST /workers/{workerId}/unlock/{requestId}/result   {"succeeded":true,"error":""}
func (h *UnlockHandler) Result(w http.ResponseWriter, r *http.Request) {
	workerID := chi.URLParam(r, "workerId")
	id := chi.URLParam(r, "requestId")
	var req struct {
		Succeeded bool   `json:"succeeded"`
		Error     string `json:"error"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	var runID, state string
	err := h.db.QueryRow(`SELECT RunId,State FROM UnlockRequests WHERE Id=$1 AND WorkerId=$2`, id, workerID).Scan(&runID, &state)
	if err == sql.ErrNoRows {
		errResp(w, http.StatusNotFound, "NOT_FOUND", "unlock request not found for this worker")
		return
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	if state != unlockSent {
		errResp(w, http.StatusConflict, "WRONG_STATE", "the request is "+state+", not waiting for a result")
		return
	}
	now := time.Now().UTC()
	msg := req.Error
	if len(msg) > 300 {
		msg = msg[:300]
	}
	if req.Succeeded {
		// The service only reports success after it saw the session unlocked.
		recordSessionState(h.db, workerID, "interactive", "service")
		_, _ = h.db.Exec(`UPDATE UnlockRequests SET State='Succeeded',FinishedAt=$1 WHERE Id=$2`, now, id)
		_, _ = h.db.Exec(`UPDATE WorkerRecords SET UnlockFailures=0 WHERE WorkerId=$1`, workerID)
		unlockJournal(h.db, runID, "UNLOCK_SUCCEEDED", map[string]any{"requestId": id, "workerId": workerID})
		unlockEvent(h.db, "UNLOCK_SUCCEEDED", workerID, "worker:"+workerID, map[string]any{"requestId": id})
	} else {
		_, _ = h.db.Exec(`UPDATE UnlockRequests SET State='Failed',FinishedAt=$1,Error=$2 WHERE Id=$3`, now, msg, id)
		unlockJournal(h.db, runID, "UNLOCK_ATTEMPT_FAILED", map[string]any{"requestId": id, "workerId": workerID, "error": msg})
		unlockEvent(h.db, "UNLOCK_FAILED", workerID, "worker:"+workerID, map[string]any{"requestId": id, "error": msg})
		recordUnlockFailure(h.db, workerID, runID, "the sign-in was refused")
	}
	respond(w, http.StatusOK, map[string]string{"requestId": id})
}

// GET /admin/unlock/workers/{workerId}
func (h *UnlockHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	workerID := chi.URLParam(r, "workerId")
	s, ok := loadUnlockSettings(h.db, workerID)
	if !ok {
		errResp(w, http.StatusNotFound, "WORKER_NOT_FOUND", "worker not registered")
		return
	}
	respond(w, http.StatusOK, settingsJSON(workerID, s))
}

func settingsJSON(workerID string, s unlockSettings) map[string]any {
	return map[string]any{
		"workerId": workerID, "enabled": s.Enabled, "username": s.Username, "secret": s.Secret,
		"waitSeconds": s.WaitSeconds, "maxFailures": s.MaxFailures, "failures": s.Failures, "blocked": s.Blocked,
		"settleSeconds": s.SettleSeconds,
	}
}

// PUT /admin/unlock/workers/{workerId}
func (h *UnlockHandler) PutSettings(w http.ResponseWriter, r *http.Request) {
	workerID := chi.URLParam(r, "workerId")
	cur, ok := loadUnlockSettings(h.db, workerID)
	if !ok {
		errResp(w, http.StatusNotFound, "WORKER_NOT_FOUND", "worker not registered")
		return
	}
	var req struct {
		Enabled     bool   `json:"enabled"`
		Username    string `json:"username"`
		Secret      string `json:"secret"`
		WaitSeconds int    `json:"waitSeconds"`
		MaxFailures int    `json:"maxFailures"`
		// SettleSeconds is a pointer so that 0 (no wait) can be told from "not sent".
		SettleSeconds *int `json:"settleSeconds"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	settle := cur.SettleSeconds
	if req.SettleSeconds != nil {
		settle = *req.SettleSeconds
	}
	if settle < 0 || settle > 120 {
		errResp(w, http.StatusBadRequest, "INVALID_REQUEST", "settleSeconds must be between 0 and 120")
		return
	}
	req.Username, req.Secret = strings.TrimSpace(req.Username), strings.TrimSpace(req.Secret)
	if req.WaitSeconds == 0 {
		req.WaitSeconds = cur.WaitSeconds
	}
	if req.MaxFailures == 0 {
		req.MaxFailures = cur.MaxFailures
	}
	if req.WaitSeconds < 30 || req.WaitSeconds > 900 {
		errResp(w, http.StatusBadRequest, "INVALID_REQUEST", "waitSeconds must be between 30 and 900")
		return
	}
	if req.MaxFailures < 1 || req.MaxFailures > 5 {
		errResp(w, http.StatusBadRequest, "INVALID_REQUEST", "maxFailures must be between 1 and 5")
		return
	}
	if req.Enabled {
		if req.Username == "" || req.Secret == "" {
			errResp(w, http.StatusBadRequest, "INVALID_REQUEST", "turning unlocking on needs the Windows account name and the secret that holds its password")
			return
		}
		var kind string
		if err := h.db.QueryRow(`SELECT Kind FROM Secrets WHERE Name=$1`, req.Secret).Scan(&kind); err != nil || kind != "text" {
			errResp(w, http.StatusBadRequest, "UNKNOWN_SECRET", "the secret "+req.Secret+" does not exist or is not a text secret")
			return
		}
	}
	_, err := h.db.Exec(`UPDATE WorkerRecords SET UnlockEnabled=$1,UnlockUsername=$2,UnlockSecret=$3,UnlockWaitSeconds=$4,UnlockMaxFailures=$5,UnlockSettleSeconds=$6 WHERE WorkerId=$7`,
		req.Enabled, req.Username, req.Secret, req.WaitSeconds, req.MaxFailures, settle, workerID)
	if err != nil {
		dbErr(w, err)
		return
	}
	actor := "unknown"
	if p := auth.PrincipalFrom(r.Context()); p != nil {
		actor = p.Username
	}
	unlockEvent(h.db, "UNLOCK_SETTINGS_CHANGED", workerID, actor, map[string]any{
		"enabled": req.Enabled, "username": req.Username, "secret": req.Secret,
		"waitSeconds": req.WaitSeconds, "maxFailures": req.MaxFailures, "settleSeconds": settle})
	s, _ := loadUnlockSettings(h.db, workerID)
	respond(w, http.StatusOK, settingsJSON(workerID, s))
}

// POST /admin/unlock/workers/{workerId}/reset: clears the failure count and the block.
func (h *UnlockHandler) Reset(w http.ResponseWriter, r *http.Request) {
	workerID := chi.URLParam(r, "workerId")
	res, err := h.db.Exec(`UPDATE WorkerRecords SET UnlockFailures=0,UnlockBlocked=FALSE WHERE WorkerId=$1`, workerID)
	if err != nil {
		dbErr(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		errResp(w, http.StatusNotFound, "WORKER_NOT_FOUND", "worker not registered")
		return
	}
	actor := "unknown"
	if p := auth.PrincipalFrom(r.Context()); p != nil {
		actor = p.Username
	}
	unlockEvent(h.db, "UNLOCK_RESET", workerID, actor, nil)
	respond(w, http.StatusOK, map[string]string{"workerId": workerID})
}

// GET /admin/unlock/requests?workerId=...: the most recent requests, newest first.
func (h *UnlockHandler) ListRequests(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(`SELECT Id,WorkerId,RunId,State,CreatedAt,FinishedAt,COALESCE(Error,'')
		FROM UnlockRequests WHERE ($1='' OR WorkerId=$1) ORDER BY CreatedAt DESC LIMIT 100`, r.URL.Query().Get("workerId"))
	if err != nil {
		dbErr(w, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, worker, run, state, errText string
		var created time.Time
		var finished sql.NullTime
		if err := rows.Scan(&id, &worker, &run, &state, &created, &finished, &errText); err != nil {
			dbErr(w, err)
			return
		}
		item := map[string]any{"id": id, "workerId": worker, "runId": run, "state": state,
			"createdAt": created.UTC().Format(time.RFC3339), "error": errText}
		if finished.Valid {
			item["finishedAt"] = finished.Time.UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	respond(w, http.StatusOK, out)
}
