package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"tracto/orchestrator/internal/vault"
)

// A desktop worker whose session is locked is not given desktop work: the keys would go nowhere.
// The job stays queued and is offered once the worker reports an unlocked session.
func TestPull_LockedDesktopWorkerGetsNoWork(t *testing.T) {
	e := newEnv(t)
	e.publish("s1", "1.0.0", flatScript("s1", "1.0.0")) // targetRuntime desktop
	e.register("w1")
	e.noSettle()
	runID := e.create("s1", "1.0.0", nil)

	out := e.must(http.StatusOK, "POST", "/jobs/pull",
		map[string]any{"workerId": "w1", "runtimeType": "desktop", "sessionState": "locked"})
	if str(out, "result") != "NoPendingJob" {
		t.Fatalf("a locked desktop worker must get nothing: %v", out)
	}
	if got := e.runState(runID); got != "QUEUED" {
		t.Fatalf("the job must stay queued, state is %s", got)
	}

	out = e.must(http.StatusOK, "POST", "/jobs/pull",
		map[string]any{"workerId": "w1", "runtimeType": "desktop", "sessionState": "interactive"})
	if str(out, "result") != "JobOffered" || str(out, "runId") != runID {
		t.Fatalf("an unlocked worker must be offered the job: %v", out)
	}
}

// A worker that reports no session state (an older worker) is treated as unlocked.
func TestPull_NoSessionStateIsNotBlocked(t *testing.T) {
	e := newEnv(t)
	e.publish("s1", "1.0.0", flatScript("s1", "1.0.0"))
	e.register("w1")
	e.create("s1", "1.0.0", nil)
	if o := e.pull("w1"); o.result != "JobOffered" {
		t.Fatalf("got %+v", o)
	}
}

// The reported state is stored and listed with the time it was reported.
func TestWorkers_ListShowsSessionState(t *testing.T) {
	e := newEnv(t)
	e.register("w1")
	e.must(http.StatusOK, "POST", "/jobs/pull",
		map[string]any{"workerId": "w1", "runtimeType": "desktop", "sessionState": "locked"})
	_, raw := e.raw("GET", "/workers", nil)
	body := string(raw)
	for _, want := range []string{`"sessionState":"locked"`, `"sessionReportedAt":"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in %s", want, body)
		}
	}
}

// ── unlocking a locked machine ──────────────────────────────────────────────

const robotPassword = "Robot#Pass-42"

// unlockEnv is an environment with a desktop worker, a robot password secret and unlocking turned on.
func unlockEnv(t *testing.T, maxFailures int) (*env, string) {
	t.Helper()
	e := newAuthEnv(t)
	e.publish("s1", "1.0.0", flatScript("s1", "1.0.0"))
	e.register("w1")
	e.noSettle()
	e.must(http.StatusCreated, "POST", "/admin/secrets", map[string]any{"name": "robot-pw", "kind": "text", "value": robotPassword})
	e.must(http.StatusOK, "PUT", "/admin/unlock/workers/w1", map[string]any{
		"enabled": true, "username": "robot", "secret": "robot-pw", "waitSeconds": 60, "maxFailures": maxFailures, "settleSeconds": 0})
	return e, e.create("s1", "1.0.0", nil)
}

func (e *env) pullAs(state string) map[string]any {
	return e.must(http.StatusOK, "POST", "/jobs/pull",
		map[string]any{"workerId": "w1", "runtimeType": "desktop", "sessionState": state})
}

// poll is what the unlock service sends; the reply is opened with the key it made.
func (e *env) poll(state string) (id string, opened map[string]string) {
	e.t.Helper()
	_, pub := testJobKey(e.t)
	out := e.must(http.StatusOK, "POST", "/workers/w1/unlock/poll", map[string]any{"sessionState": state, "publicKey": pub})
	req, _ := out["request"].(map[string]any)
	if req == nil {
		return "", nil
	}
	id = str(req, "id")
	b, _ := json.Marshal(req["encrypted"])
	var s vault.SealedReply
	if err := json.Unmarshal(b, &s); err != nil {
		e.t.Fatal(err)
	}
	priv, _ := testJobKey(e.t)
	plain, err := vault.OpenReply(priv, &s, id)
	if err != nil {
		e.t.Fatalf("open the unlock request: %v", err)
	}
	if err := json.Unmarshal(plain, &opened); err != nil {
		e.t.Fatal(err)
	}
	return id, opened
}

func (e *env) requestState(id string) string {
	var s string
	if err := e.db.QueryRow(`SELECT State FROM UnlockRequests WHERE Id=$1`, id).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// A locked worker with a waiting job gets an unlock request. The service receives the account and
// the password sealed for that request, once, and a successful unlock releases the job.
func TestUnlock_RequestIsSealedOnceAndTheJobIsReleased(t *testing.T) {
	e, runID := unlockEnv(t, 3)

	if out := e.pullAs("locked"); str(out, "result") != "NoPendingJob" {
		t.Fatalf("a locked worker must get nothing: %v", out)
	}
	if n := e.count(`SELECT COUNT(*) FROM UnlockRequests WHERE RunId=$1 AND State='Open'`, runID); n != 1 {
		t.Fatalf("expected one open request, got %d", n)
	}
	// a second pull while the request is open adds no second request
	e.pullAs("locked")
	if n := e.count(`SELECT COUNT(*) FROM UnlockRequests`); n != 1 {
		t.Fatalf("expected still one request, got %d", n)
	}

	id, got := e.poll("locked")
	if id == "" || got["username"] != "robot" || got["password"] != robotPassword {
		t.Fatalf("the service must receive the account and password: %v", got)
	}
	if id2, _ := e.poll("locked"); id2 != "" {
		t.Fatal("a request must be handed out only once")
	}
	if got := e.requestState(id); got != "Sent" {
		t.Fatalf("state %s", got)
	}

	e.must(http.StatusOK, "POST", "/workers/w1/unlock/"+id+"/result", map[string]any{"succeeded": true})
	out := e.pullAs("interactive")
	if str(out, "result") != "JobOffered" || str(out, "runId") != runID {
		t.Fatalf("the job must be released once unlocked: %v", out)
	}
	for _, ev := range []string{"UNLOCK_REQUESTED", "UNLOCK_SENT", "UNLOCK_SUCCEEDED"} {
		if n := e.count(`SELECT COUNT(*) FROM JournalEntries WHERE RunId=$1 AND EventType=$2`, runID, ev); n != 1 {
			t.Fatalf("expected one %s journal entry, got %d", ev, n)
		}
	}
	for _, ev := range []string{"UNLOCK_REQUESTED", "UNLOCK_SENT", "UNLOCK_SUCCEEDED"} {
		if n := e.count(`SELECT COUNT(*) FROM TelemetryEvents WHERE RunId=$1 AND EventType=$2`, runID, ev); n != 1 {
			t.Fatalf("the run timeline must show %s once, got %d", ev, n)
		}
	}
	if n := e.count(`SELECT COUNT(*) FROM CredentialEvents WHERE Kind='READ_FOR_UNLOCK'`); n != 1 {
		t.Fatalf("the password read must be in the audit trail, got %d", n)
	}
}

// The password is never handed out when it should not be.
func TestUnlock_NoPasswordWhenUnlockedDisabledOrNothingWaits(t *testing.T) {
	e, _ := unlockEnv(t, 3)
	e.pullAs("locked")
	if id, _ := e.poll("interactive"); id != "" {
		t.Fatal("no request while the session is unlocked")
	}
	e.must(http.StatusOK, "PUT", "/admin/unlock/workers/w1", map[string]any{"enabled": false})
	if id, _ := e.poll("locked"); id != "" {
		t.Fatal("no request when unlocking is off")
	}

	e2 := newAuthEnv(t)
	e2.register("w1")
	e2.must(http.StatusCreated, "POST", "/admin/secrets", map[string]any{"name": "robot-pw", "kind": "text", "value": robotPassword})
	e2.must(http.StatusOK, "PUT", "/admin/unlock/workers/w1", map[string]any{"enabled": true, "username": "robot", "secret": "robot-pw"})
	if id, _ := e2.poll("locked"); id != "" {
		t.Fatal("no request when no job is waiting")
	}
}

// After the allowed number of failed unlocks the attempts stop and the waiting job fails, until
// an administrator resets it.
func TestUnlock_FailuresBlockAndFailTheRun(t *testing.T) {
	e, runID := unlockEnv(t, 2)
	for i := 0; i < 2; i++ {
		e.pullAs("locked")
		id, _ := e.poll("locked")
		if id == "" {
			t.Fatalf("attempt %d: expected a request", i+1)
		}
		e.must(http.StatusOK, "POST", "/workers/w1/unlock/"+id+"/result", map[string]any{"succeeded": false, "error": "wrong password"})
	}
	if got := e.runState(runID); got != "FAILED" {
		t.Fatalf("the waiting run must fail, state %s", got)
	}
	e.create("s1", "1.0.0", nil)
	e.pullAs("locked")
	if id, _ := e.poll("locked"); id != "" {
		t.Fatal("no more attempts once blocked")
	}
	_, out := e.call("GET", "/admin/unlock/workers/w1", nil)
	if out["blocked"] != true {
		t.Fatalf("the worker must show as blocked: %v", out)
	}
	e.must(http.StatusOK, "POST", "/admin/unlock/workers/w1/reset", nil)
	e.pullAs("locked")
	if id, _ := e.poll("locked"); id == "" {
		t.Fatal("after a reset the unlock is attempted again")
	}
}

// A request nobody completes runs out, counts as a failure, and a new one is opened.
func TestUnlock_ARequestThatRunsOutIsReplaced(t *testing.T) {
	e, _ := unlockEnv(t, 3)
	e.pullAs("locked")
	if _, err := e.db.Exec(`UPDATE UnlockRequests SET ExpiresAt = now() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	e.pullAs("locked")
	if n := e.count(`SELECT COUNT(*) FROM UnlockRequests WHERE State='Expired'`); n != 1 {
		t.Fatalf("the old request must be expired, got %d", n)
	}
	if n := e.count(`SELECT COUNT(*) FROM UnlockRequests WHERE State='Open'`); n != 1 {
		t.Fatalf("a new request must be open, got %d", n)
	}
	if n := e.count(`SELECT COUNT(*) FROM WorkerRecords WHERE WorkerId='w1' AND UnlockFailures=1`); n != 1 {
		t.Fatal("the expiry must count as a failure")
	}
}

// Only a user with the permission "Unlock machines" may change the settings. The settings never
// return the password, only the name of its secret.
func TestUnlock_SettingsNeedThePermission(t *testing.T) {
	e, _ := unlockEnv(t, 3)
	viewer := e.addUser("dana", "Viewer", "Start#Pass1", nil)
	code, _ := e.as(viewer).call("PUT", "/admin/unlock/workers/w1", map[string]any{"enabled": false})
	if code != http.StatusForbidden {
		t.Fatalf("a viewer must be refused, got %d", code)
	}
	_, raw := e.raw("GET", "/admin/unlock/workers/w1", nil)
	if strings.Contains(string(raw), robotPassword) {
		t.Fatal("the settings must not show the password")
	}
	e.must(http.StatusBadRequest, "PUT", "/admin/unlock/workers/w1", map[string]any{"enabled": true, "username": "robot", "secret": "no-such-secret"})
}

// The last heartbeat of a worker moves on with every pull and every registration; it is not frozen
// at the day the worker was first created.
func TestWorkers_LastHeartbeatFollowsThePulls(t *testing.T) {
	e := newEnv(t)
	e.register("w1")
	if _, err := e.db.Exec(`UPDATE WorkerRecords SET LastHeartbeatAt = now() - interval '10 days' WHERE WorkerId='w1'`); err != nil {
		t.Fatal(err)
	}
	e.pull("w1")
	if n := e.count(`SELECT COUNT(*) FROM WorkerRecords WHERE WorkerId='w1' AND LastHeartbeatAt > now() - interval '1 minute'`); n != 1 {
		t.Fatal("a pull must refresh the last heartbeat")
	}
	if _, err := e.db.Exec(`UPDATE WorkerRecords SET LastHeartbeatAt = now() - interval '10 days' WHERE WorkerId='w1'`); err != nil {
		t.Fatal(err)
	}
	e.register("w1")
	if n := e.count(`SELECT COUNT(*) FROM WorkerRecords WHERE WorkerId='w1' AND LastHeartbeatAt > now() - interval '1 minute'`); n != 1 {
		t.Fatal("a registration must refresh the last heartbeat")
	}
}

// A change of the reported session state is kept in a history, once per change, with its source.
func TestWorkers_SessionChangesAreKeptInAHistory(t *testing.T) {
	e := newEnv(t)
	e.register("w1")
	for _, st := range []string{"interactive", "interactive", "locked", "locked", "interactive"} {
		e.must(http.StatusOK, "POST", "/jobs/pull", map[string]any{"workerId": "w1", "runtimeType": "desktop", "sessionState": st})
	}
	if n := e.count(`SELECT COUNT(*) FROM WorkerSessionHistory WHERE WorkerId='w1'`); n != 3 {
		t.Fatalf("expected 3 changes (interactive, locked, interactive), got %d", n)
	}
	if n := e.count(`SELECT COUNT(*) FROM WorkerSessionHistory WHERE WorkerId='w1' AND Source='pull'`); n != 3 {
		t.Fatal("the source must be recorded")
	}
}

// The unlock service reads Windows' session information, which sees a locked screen that the
// worker's own check can miss. A job is held when the service says locked, even if the worker's
// pull says interactive, and the worker list shows the session as locked.
func TestPull_HeldWhenTheServiceSaysLocked(t *testing.T) {
	e := newAuthEnv(t)
	e.publish("s1", "1.0.0", flatScript("s1", "1.0.0"))
	e.register("w1")
	e.noSettle()
	runID := e.create("s1", "1.0.0", nil)
	_, pub := testJobKey(t)

	e.must(http.StatusOK, "POST", "/workers/w1/unlock/poll", map[string]any{"sessionState": "locked", "publicKey": pub})
	out := e.pullAs("interactive") // the worker's own check missed the lock
	if str(out, "result") != "NoPendingJob" {
		t.Fatalf("the job must be held while the service says locked: %v", out)
	}
	_, raw := e.raw("GET", "/workers", nil)
	if !strings.Contains(string(raw), `"sessionState":"locked"`) {
		t.Fatalf("the worker list must show locked: %s", raw)
	}

	// the service reports the unlock: now it is handed out
	e.must(http.StatusOK, "POST", "/workers/w1/unlock/poll", map[string]any{"sessionState": "interactive", "publicKey": pub})
	out = e.pullAs("interactive")
	if str(out, "result") != "JobOffered" || str(out, "runId") != runID {
		t.Fatalf("expected the job once the service says unlocked: %v", out)
	}
}

// A stale locked report of the service does not hold jobs for ever.
func TestPull_ServiceReportGoesStale(t *testing.T) {
	e := newAuthEnv(t)
	e.publish("s1", "1.0.0", flatScript("s1", "1.0.0"))
	e.register("w1")
	e.noSettle()
	e.create("s1", "1.0.0", nil)
	_, pub := testJobKey(t)
	e.must(http.StatusOK, "POST", "/workers/w1/unlock/poll", map[string]any{"sessionState": "locked", "publicKey": pub})
	if _, err := e.db.Exec(`UPDATE WorkerRecords SET ServiceReportedAt = now() - interval '5 minutes' WHERE WorkerId='w1'`); err != nil {
		t.Fatal(err)
	}
	if out := e.pullAs("interactive"); str(out, "result") != "JobOffered" {
		t.Fatalf("a report from minutes ago must not hold the job: %v", out)
	}
}

// noSettle turns off the wait after an unlock, for tests that are not about it.
func (e *env) noSettle() {
	e.t.Helper()
	if _, err := e.db.Exec(`UPDATE WorkerRecords SET UnlockSettleSeconds=0`); err != nil {
		e.t.Fatal(err)
	}
}

// After an unlock the desktop is given a moment: a job is held until no locked report has been
// seen for the worker's wait after unlock, and handed out once that time has passed.
func TestPull_WaitsAfterAnUnlock(t *testing.T) {
	e := newEnv(t)
	e.publish("s1", "1.0.0", flatScript("s1", "1.0.0"))
	e.register("w1") // the default wait is 5 seconds
	runID := e.create("s1", "1.0.0", nil)

	e.pullAs("locked")
	if out := e.pullAs("interactive"); str(out, "result") != "NoPendingJob" {
		t.Fatalf("a job must wait after the unlock: %v", out)
	}
	if _, err := e.db.Exec(`UPDATE WorkerRecords SET LastLockedAt = now() - interval '6 seconds' WHERE WorkerId='w1'`); err != nil {
		t.Fatal(err)
	}
	out := e.pullAs("interactive")
	if str(out, "result") != "JobOffered" || str(out, "runId") != runID {
		t.Fatalf("expected the job once the wait has passed: %v", out)
	}
}

// The wait is a setting of the worker: 0 hands the job out at once, and the range is checked.
func TestPull_WaitAfterUnlockIsASetting(t *testing.T) {
	e := newAuthEnv(t)
	e.publish("s1", "1.0.0", flatScript("s1", "1.0.0"))
	e.register("w1")
	_, out := e.call("GET", "/admin/unlock/workers/w1", nil)
	if out["settleSeconds"] != float64(5) {
		t.Fatalf("the default wait after unlock is 5 seconds: %v", out)
	}
	e.must(http.StatusBadRequest, "PUT", "/admin/unlock/workers/w1", map[string]any{"enabled": false, "settleSeconds": 500})
	e.must(http.StatusOK, "PUT", "/admin/unlock/workers/w1", map[string]any{"enabled": false, "settleSeconds": 0})
	e.create("s1", "1.0.0", nil)
	e.pullAs("locked")
	if out := e.pullAs("interactive"); str(out, "result") != "JobOffered" {
		t.Fatalf("with no wait the job goes out at once: %v", out)
	}
}
