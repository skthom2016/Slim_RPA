package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type JobHandler struct{ db *sql.DB }

func NewJobHandler(db *sql.DB) *JobHandler { return &JobHandler{db: db} }

// POST /jobs
func (h *JobHandler) CreateJob(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ScriptArtifactId      string            `json:"scriptArtifactId"`
		ScriptVersion         string            `json:"scriptVersion"`
		SchemaVersion         string            `json:"schemaVersion"`
		InputRefs             []string          `json:"inputRefs"`
		SecretRefs            []string          `json:"secretRefs"`
		Deadline              *string           `json:"deadline"`
		EventId               *string           `json:"eventId"`
		TriggerType           string            `json:"triggerType"`
		ContinuationScriptRef *string           `json:"continuationScriptRef"`
		BusinessJobId         *string           `json:"businessJobId"`
		Params                map[string]string `json:"params"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	// ContinuationScriptRef is forbidden at intake
	if req.ContinuationScriptRef != nil {
		errResp(w, http.StatusBadRequest, "CONTINUATION_SCRIPT_REF_FORBIDDEN",
			"continuationScriptRef must not be set at job creation")
		return
	}
	if req.SchemaVersion != "1" {
		errResp(w, http.StatusUnprocessableEntity, "UNSUPPORTED_SCHEMA",
			"only schemaVersion '1' is supported")
		return
	}

	// "latest" becomes the version number it points at, here and now. The run, its segments and the
	// queued job all carry that number, so a later move of the tag does not change this run.
	requested := req.ScriptVersion
	resolved, found, err := ResolveVersion(h.db, req.ScriptArtifactId, req.ScriptVersion)
	if err != nil {
		errResp(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if !found {
		errResp(w, http.StatusUnprocessableEntity, "ARTIFACT_NOT_FOUND",
			"artifact "+req.ScriptArtifactId+": the tag '"+LatestAlias+"' has not been set; move it to a published version first")
		return
	}
	req.ScriptVersion = resolved

	// Check artifact exists and is not deleted
	var isDeleted bool
	err = h.db.QueryRow(
		`SELECT IsDeleted FROM ArtifactRecords WHERE ArtifactId=$1 AND Version=$2`,
		req.ScriptArtifactId, req.ScriptVersion,
	).Scan(&isDeleted)
	if err == sql.ErrNoRows {
		errResp(w, http.StatusUnprocessableEntity, "ARTIFACT_NOT_FOUND",
			"artifact "+req.ScriptArtifactId+"/"+req.ScriptVersion+" not found")
		return
	}
	if err != nil {
		errResp(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	if isDeleted {
		errResp(w, http.StatusUnprocessableEntity, "ARTIFACT_NOT_FOUND",
			"artifact is deleted")
		return
	}

	// Deadline validation
	if req.Deadline != nil {
		dl, err := time.Parse(time.RFC3339, *req.Deadline)
		if err != nil || dl.Before(time.Now().UTC()) {
			errResp(w, http.StatusUnprocessableEntity, "DEADLINE_IN_PAST",
				"deadline must be a future UTC timestamp")
			return
		}
	}

	// EventId dedup (5-minute window)
	if req.EventId != nil && *req.EventId != "" {
		window := time.Now().UTC().Add(-5 * time.Minute).Format(time.RFC3339Nano)
		var existingRunId string
		err := h.db.QueryRow(
			`SELECT Id FROM RunRecords WHERE EventId=$1 AND CreatedAt>=$2`,
			*req.EventId, window,
		).Scan(&existingRunId)
		if err == nil {
			// Duplicate — return idempotent response
			var state string
			h.db.QueryRow(`SELECT State FROM RunRecords WHERE Id=$1`, existingRunId).Scan(&state)
			respond(w, http.StatusOK, map[string]string{
				"runId": existingRunId,
				"state": strings.ToUpper(state),
			})
			return
		}
	}

	spec := runSpec{
		ArtifactId:    req.ScriptArtifactId,
		Version:       req.ScriptVersion,
		SchemaVersion: req.SchemaVersion,
		TriggerType:   req.TriggerType,
		InputRefs:     req.InputRefs,
		SecretRefs:    req.SecretRefs,
		Params:        req.Params,
		Deadline:      req.Deadline,
		EventId:       req.EventId,
		BusinessJobId: req.BusinessJobId,
	}
	runID, state, segments, err := enqueueRun(h.db, spec)
	if err != nil {
		errResp(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	out := map[string]any{"runId": runID, "state": state}
	if segments > 0 {
		out["segments"] = segments
	}
	if requested == LatestAlias {
		// Say which version "latest" meant for this run.
		out["scriptVersion"] = req.ScriptVersion
	}
	respond(w, http.StatusOK, out)
}

// scriptRuntimeType returns the targetRuntime declared by a stored script ("desktop",
// "browser", "terminal"), lower-cased, or "" when it cannot be determined. A run with an
// empty RuntimeType can be pulled by any worker, so a declared runtime keeps browser jobs
// away from desktop workers and the reverse.
func scriptRuntimeType(db *sql.DB, artifactID, version string) string {
	var payload []byte
	if err := db.QueryRow(
		`SELECT Payload FROM ArtifactContents WHERE ArtifactId=$1 AND Version=$2`,
		artifactID, version).Scan(&payload); err != nil {
		return ""
	}
	var doc struct {
		TargetRuntime string `json:"targetRuntime"`
		Script        struct {
			TargetRuntime string `json:"targetRuntime"`
		} `json:"script"`
	}
	if json.Unmarshal(payload, &doc) != nil {
		return ""
	}
	rt := doc.Script.TargetRuntime
	if rt == "" {
		rt = doc.TargetRuntime
	}
	return strings.ToLower(strings.TrimSpace(rt))
}

// maxPullWaitMs caps how long a pull is held; the workers' HTTP clients give up after 30 seconds.
const maxPullWaitMs = 25_000

// waitForRun waits until a run this worker could take is queued, the wait is over or the worker
// hung up. It reports whether such a run is there.
func waitForRun(ctx context.Context, db *sql.DB, runtimeType string, waitMs int) bool {
	waitMs = min(waitMs, maxPullWaitMs)
	deadline := time.Now().Add(time.Duration(waitMs) * time.Millisecond)
	for {
		var n int
		db.QueryRowContext(ctx, `SELECT COUNT(*) FROM RunRecords WHERE State='Queued' AND (RuntimeType='' OR RuntimeType=$1)
		    AND (WorkerId IS NULL OR OfferExpiresAt IS NULL OR OfferExpiresAt <= $2)`, runtimeType, time.Now().UTC()).Scan(&n)
		if n > 0 {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// POST /jobs/pull
func (h *JobHandler) PullJob(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WorkerId             string   `json:"workerId"`
		RuntimeType          string   `json:"runtimeType"`
		CapabilityNames      []string `json:"capabilityNames"`
		InteractiveSessionId *string  `json:"interactiveSessionId"`
		SessionState         string   `json:"sessionState"`
		// WaitMs holds the pull open until a run for this worker is queued or the time is up
		// (at most maxPullWaitMs), so a run starts within a moment instead of at the next poll.
		WaitMs int `json:"waitMs"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	// A pull is a sign of life: it is what the worker list shows as the last heartbeat, and what
	// restart recovery measures a worker's absence against.
	h.db.Exec(`UPDATE WorkerRecords SET LastHeartbeatAt=$1 WHERE WorkerId=$2`, time.Now().UTC(), req.WorkerId)

	// Record the state of the worker's machine session. Desktop work is not handed to a worker
	// whose session is locked: keys sent to a locked screen go nowhere, and the run would still
	// report success. The job stays queued and the worker asks again on its next pull.
	sessionState := strings.ToLower(strings.TrimSpace(req.SessionState))
	if sessionState != "" {
		recordSessionState(h.db, req.WorkerId, sessionState, "pull")
		noteWorkerSession(h.db, req.WorkerId, req.RuntimeType, sessionState, "pull")
	}
	byService := strings.EqualFold(req.RuntimeType, "desktop") && serviceSaysLocked(h.db, req.WorkerId)
	if (sessionState == "locked" || byService) && strings.EqualFold(req.RuntimeType, "desktop") {
		var waiting int
		h.db.QueryRow(`SELECT COUNT(*) FROM RunRecords WHERE State='Queued' AND RuntimeType IN ('','desktop')`).Scan(&waiting)
		if waiting > 0 {
			log.Printf("[session] HOLD worker=%s pull=%q service-says-locked=%v: %d desktop run(s) waiting, none handed out", req.WorkerId, sessionState, byService, waiting)
		}
		respond(w, http.StatusOK, map[string]string{"result": "NoPendingJob"})
		return
	}

	// After an unlock the desktop needs a moment to settle: hold until no locked report has been
	// seen for the worker's wait after unlock.
	if strings.EqualFold(req.RuntimeType, "desktop") && stillSettling(h.db, req.WorkerId) {
		var waiting int
		h.db.QueryRow(`SELECT COUNT(*) FROM RunRecords WHERE State='Queued' AND RuntimeType IN ('','desktop')`).Scan(&waiting)
		if waiting > 0 {
			log.Printf("[session] SETTLE worker=%s: unlocked a moment ago, %d desktop run(s) still waiting", req.WorkerId, waiting)
		}
		respond(w, http.StatusOK, map[string]string{"result": "NoPendingJob"})
		return
	}

	// Worker must be AVAILABLE
	var wState string
	err := h.db.QueryRow(`SELECT State FROM WorkerRecords WHERE WorkerId=$1`, req.WorkerId).Scan(&wState)
	if err == sql.ErrNoRows {
		errResp(w, http.StatusBadRequest, "WORKER_NOT_FOUND", "worker not registered")
		return
	}
	if strings.EqualFold(wState, "Leased") || strings.EqualFold(wState, "Running") {
		respond(w, http.StatusOK, map[string]string{"result": "QueueFull"})
		return
	}

	// Auto-expire stale leases whose run has already reached a terminal state.
	// This handles the case where result submission timed out and the lease was never cleaned up.
	h.db.Exec(`
		UPDATE LeaseRecords SET State='Expired'
		WHERE WorkerId=$1 AND State<>'Expired'
		AND RunId IN (
			SELECT Id FROM RunRecords
			WHERE State IN ('Succeeded','Failed','Cancelled','TimedOut','Unknown','HandedOff')
		)`, req.WorkerId)

	// Worker must not hold an active lease
	var leaseCount int
	h.db.QueryRow(`SELECT COUNT(*) FROM LeaseRecords WHERE WorkerId=$1 AND State<>'Expired'`, req.WorkerId).Scan(&leaseCount)
	if leaseCount > 0 {
		respond(w, http.StatusOK, map[string]string{"result": "QueueFull"})
		return
	}

	if req.WaitMs > 0 && !waitForRun(r.Context(), h.db, req.RuntimeType, req.WaitMs) {
		respond(w, http.StatusOK, map[string]string{"result": "NoPendingJob"})
		return
	}
	// A desktop machine may have locked, or be settling after an unlock, while the pull was held.
	if req.WaitMs > 0 && strings.EqualFold(req.RuntimeType, "desktop") &&
		(serviceSaysLocked(h.db, req.WorkerId) || stillSettling(h.db, req.WorkerId)) {
		respond(w, http.StatusOK, map[string]string{"result": "NoPendingJob"})
		return
	}

	// Find the oldest QUEUED run matching this worker's runtime. The row is locked until the
	// lease is written, and a run another worker has locked is skipped, so two workers pulling at
	// the same moment take two different runs (or one gets NoPendingJob), never the same one.
	tx, err := h.db.Begin()
	if err != nil {
		dbErr(w, err)
		return
	}
	defer tx.Rollback()
	//
	// A run stays Queued from the moment it is offered until its worker accepts it, so a run that
	// holds an offer which has not yet run out is skipped too: without that, a second worker
	// pulling a moment after the first would be offered the same run. The offer is recorded on the
	// run row itself (WorkerId and OfferExpiresAt), because when a worker finally locks a row that
	// another has just released, PostgreSQL re-checks this row's own columns, not other tables.
	query := `SELECT Id,AttemptId,ScriptArtifactId,ScriptVersion,InputRefsJson,SecretRefsJson,InteractiveSessionId
	          FROM RunRecords
	          WHERE State='Queued' AND (RuntimeType='' OR RuntimeType=$1)
	            AND (WorkerId IS NULL OR OfferExpiresAt IS NULL OR OfferExpiresAt <= $2)
	          ORDER BY CreatedAt ASC LIMIT 1
	          FOR UPDATE SKIP LOCKED`
	var runID, attemptID, artifactID, artifactVersion string
	var inputJSON, secretJSON sql.NullString
	var interactiveSessionId sql.NullString

	err = tx.QueryRow(query, req.RuntimeType, time.Now().UTC()).Scan(
		&runID, &attemptID, &artifactID, &artifactVersion,
		&inputJSON, &secretJSON, &interactiveSessionId,
	)
	if err == sql.ErrNoRows {
		respond(w, http.StatusOK, map[string]string{"result": "NoPendingJob"})
		return
	}
	if err != nil {
		errResp(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}

	// Headed job requires interactiveSessionId from worker
	if interactiveSessionId.Valid && interactiveSessionId.String != "" {
		if req.InteractiveSessionId == nil || *req.InteractiveSessionId == "" {
			respond(w, http.StatusOK, map[string]string{"result": "NoPendingJob"})
			return
		}
	}

	// Fetch artifact hash
	var artifactHash string
	h.db.QueryRow(`SELECT ContentHash FROM ArtifactRecords WHERE ArtifactId=$1 AND Version=$2`,
		artifactID, artifactVersion).Scan(&artifactHash)

	params := loadParams(h.db, runID)

	now := time.Now().UTC().Format(time.RFC3339Nano)
	expiresAt := time.Now().UTC().Add(30 * time.Second).Format(time.RFC3339Nano)
	leaseID := uuid.NewString()
	newAttemptID := uuid.NewString()

	x := newTx(tx)

	// Insert lease record (Offered)
	x.exec(`
		INSERT INTO LeaseRecords(LeaseId,RunId,AttemptId,WorkerId,ArtifactId,ArtifactVersion,ArtifactHash,
		    OfferedAt,ExpiresAt,State,InteractiveSessionId)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		leaseID, runID, newAttemptID, req.WorkerId, artifactID, artifactVersion, artifactHash,
		now, expiresAt, "Offered", interactiveSessionId,
	)

	// Update run: adopt new AttemptId as fence, record worker
	x.exec(`UPDATE RunRecords SET AttemptId=$1, WorkerId=$2, OfferExpiresAt=$3, UpdatedAt=$4 WHERE Id=$5`,
		newAttemptID, req.WorkerId, expiresAt, now, runID)

	if strings.EqualFold(req.RuntimeType, "desktop") {
		log.Printf("[session] OFFER run=%s to worker=%s, the worker reported session=%q", runID, req.WorkerId, sessionState)
	}

	// Journal: LEASE_OFFERED
	jID := uuid.NewString()
	p, _ := json.Marshal(map[string]string{"leaseId": leaseID, "workerId": req.WorkerId})
	x.exec(`INSERT INTO JournalEntries(Id,RunId,AttemptId,EventType,OccurredAt,Payload) VALUES($1,$2,$3,$4,$5,$6)`,
		jID, runID, newAttemptID, "LEASE_OFFERED", now, string(p))

	if err := x.commit(); err != nil {
		dbErr(w, err)
		return
	}

	// Build inputRefs / secretRefs arrays
	var inputRefs, secretRefs []string
	if inputJSON.Valid {
		json.Unmarshal([]byte(inputJSON.String), &inputRefs)
	}
	if secretJSON.Valid {
		json.Unmarshal([]byte(secretJSON.String), &secretRefs)
	}

	respond(w, http.StatusOK, map[string]any{
		"result":          "JobOffered",
		"runId":           runID,
		"attemptId":       newAttemptID,
		"leaseId":         leaseID,
		"artifactId":      artifactID,
		"artifactVersion": artifactVersion,
		"artifactHash":    artifactHash,
		"inputRefs":       inputRefs,
		"secretRefs":      secretRefs,
		"params":          params,
	})
}

// GET /jobs/{runId}
func (h *JobHandler) GetJob(w http.ResponseWriter, r *http.Request) {
	runID := chi.URLParam(r, "runId")
	var state, runtimeType, artifactID, version string
	var parentID sql.NullString
	var segmentIndex sql.NullInt64
	err := h.db.QueryRow(`SELECT State,RuntimeType,ScriptArtifactId,ScriptVersion,ParentRunId,SegmentIndex
	    FROM RunRecords WHERE Id=$1`, runID).
		Scan(&state, &runtimeType, &artifactID, &version, &parentID, &segmentIndex)
	if err == sql.ErrNoRows {
		errResp(w, http.StatusNotFound, "NOT_FOUND", "run not found")
		return
	}
	if err != nil {
		errResp(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	resp := map[string]any{
		"runId":            runID,
		"state":            strings.ToUpper(state),
		"scriptArtifactId": artifactID,
		"scriptVersion":    version,
		"runtimeType":      runtimeType,
		"params":           loadParams(h.db, runID),
		"outputs":          loadOutputs(h.db, runID),
	}
	if runtimeType == segmentedRuntime {
		resp["segments"] = segmentStatuses(h.db, runID, artifactID, version)
		if s := loadSegmentedScript(h.db, artifactID, version); s != nil && len(s.Loops) > 0 {
			resp["loops"] = loopSummaries(h.db, runID, s)
			resp["segmentRuns"] = segmentRuns(h.db, runID)
		}
	}
	if parentID.Valid && parentID.String != "" {
		resp["parentRunId"] = parentID.String
		resp["segmentIndex"] = segmentIndex.Int64
	}
	respond(w, http.StatusOK, resp)
}

// GET /jobs?state=Queued&limit=50&includeSegments=false
// Lists runs, newest first. Optional query params:
//
//	state            — filter by state (case-insensitive); omit for all states
//	limit            — max rows returned (default 50, max 200)
//	includeSegments  — also list the child runs of segmented scripts (default false)
func (h *JobHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	stateFilter := r.URL.Query().Get("state")
	includeSegments := r.URL.Query().Get("includeSegments") == "true"
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		fmt.Sscanf(l, "%d", &limit)
		if limit < 1 {
			limit = 1
		}
		if limit > 200 {
			limit = 200
		}
	}

	type jobRow struct {
		RunId            string  `json:"runId"`
		State            string  `json:"state"`
		ScriptArtifactId string  `json:"scriptArtifactId"`
		ScriptVersion    string  `json:"scriptVersion"`
		TriggerType      string  `json:"triggerType"`
		RuntimeType      string  `json:"runtimeType"`
		WorkerId         *string `json:"workerId,omitempty"`
		CreatedAt        string  `json:"createdAt"`
		UpdatedAt        *string `json:"updatedAt,omitempty"`
		NeedsAttention   bool    `json:"needsAttention"`
		ParentRunId      *string `json:"parentRunId,omitempty"`
	}

	query := `SELECT Id, State, ScriptArtifactId, ScriptVersion, TriggerType, RuntimeType,
	                 WorkerId, CreatedAt, UpdatedAt, NeedsAttention, ParentRunId
	          FROM RunRecords WHERE 1=1`
	var args []any
	if stateFilter != "" {
		query += ` AND UPPER(State)=UPPER(` + argN(args) + `)`
		args = append(args, stateFilter)
	}
	if !includeSegments {
		query += ` AND ParentRunId IS NULL`
	}
	query += ` ORDER BY CreatedAt DESC LIMIT ` + argN(args)
	args = append(args, limit)

	rows, err := h.db.Query(query, args...)
	if err != nil {
		errResp(w, http.StatusInternalServerError, "DB_ERROR", err.Error())
		return
	}
	defer rows.Close()

	jobs := []jobRow{}
	for rows.Next() {
		var j jobRow
		var workerID, updatedAt, parentID sql.NullString
		if err := rows.Scan(
			&j.RunId, &j.State, &j.ScriptArtifactId, &j.ScriptVersion,
			&j.TriggerType, &j.RuntimeType, &workerID, &j.CreatedAt, &updatedAt, &j.NeedsAttention, &parentID,
		); err != nil {
			dbErr(w, err)
			return
		}
		j.State = strings.ToUpper(j.State)
		if workerID.Valid {
			j.WorkerId = &workerID.String
		}
		if updatedAt.Valid {
			j.UpdatedAt = &updatedAt.String
		}
		if parentID.Valid && parentID.String != "" {
			j.ParentRunId = &parentID.String
		}
		jobs = append(jobs, j)
	}

	respond(w, http.StatusOK, map[string]any{
		"jobs":  jobs,
		"count": len(jobs),
	})
}
