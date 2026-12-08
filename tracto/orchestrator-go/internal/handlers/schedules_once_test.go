package handlers

import (
	"net/http"
	"testing"
	"time"

	"tracto/orchestrator/internal/cronspec"
)

// tomorrowAt is a run-once time a day ahead, in Kolkata, at hh:mm.
func tomorrowAt(hhmm string) string {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	return time.Now().In(loc).AddDate(0, 0, 1).Format("2006-01-02") + "T" + hhmm
}

func once(wall string) map[string]any {
	return map[string]any{
		"runOnceAt": wall, "timeZone": "Asia/Kolkata",
		"artifactId": "report", "version": "1.0.0",
	}
}

func TestCreateRunOnce_NextRunIsThatTimeInTheZone(t *testing.T) {
	h, _ := testRouter(t)
	wall := tomorrowAt("12:20")
	code, got := call(t, h, "POST", "/admin/schedules", once(wall))
	if code != http.StatusCreated {
		t.Fatalf("got %d: %v", code, got)
	}
	want, _, _ := cronspec.OnceAt(wall, "Asia/Kolkata")
	if got["runOnceAt"] != wall || got["cronExpression"] != "" || got["nextRunAt"] != cronspec.Format(want) {
		t.Errorf("got %v, want runOnceAt %s and nextRunAt %s", got, wall, cronspec.Format(want))
	}
	if s, _ := got["nextRunLocal"].(string); len(s) < 16 || s[11:16] != "12:20" {
		t.Errorf("nextRunLocal = %v", got["nextRunLocal"])
	}
}

func TestCreateRunOnce_AcceptsASpaceAndSeconds(t *testing.T) {
	h, _ := testRouter(t)
	wall := tomorrowAt("09:05")
	code, got := call(t, h, "POST", "/admin/schedules", once(wall[:10]+" 09:05:00"))
	if code != http.StatusCreated || got["runOnceAt"] != wall {
		t.Fatalf("got %d %v, want runOnceAt %s", code, got, wall)
	}
}

func TestCreateRunOnce_RefusesWhatCannotFire(t *testing.T) {
	h, _ := testRouter(t)
	loc, _ := time.LoadLocation("Asia/Kolkata")
	past := time.Now().In(loc).Add(-time.Hour).Format(cronspec.OnceLayout)
	for name, body := range map[string]map[string]any{
		"in the past":     once(past),
		"not a date":      once("next Monday"),
		"seconds not :00": once(tomorrowAt("12:20") + ":30"),
		"no time zone":    func() map[string]any { b := once(tomorrowAt("12:20")); delete(b, "timeZone"); return b }(),
		"cron and once":   func() map[string]any { b := once(tomorrowAt("12:20")); b["cronExpression"] = "0 8 * * *"; return b }(),
		"neither":         {"timeZone": "Asia/Kolkata", "artifactId": "report", "version": "1.0.0"},
	} {
		if code, out := call(t, h, "POST", "/admin/schedules", body); code != http.StatusBadRequest {
			t.Errorf("%s: got %d %v, want 400", name, code, out)
		}
	}
}

func TestUpdate_SwitchesBetweenRepeatAndOnce(t *testing.T) {
	h, _ := testRouter(t)
	_, created := call(t, h, "POST", "/admin/schedules", valid())
	id := created["scheduleId"].(string)

	wall := tomorrowAt("12:20")
	code, got := call(t, h, "PATCH", "/admin/schedules/"+id, map[string]any{"runOnceAt": wall})
	if code != http.StatusOK || got["runOnceAt"] != wall || got["cronExpression"] != "" {
		t.Fatalf("to once: %d %v", code, got)
	}
	want, _, _ := cronspec.OnceAt(wall, "Asia/Kolkata")
	if got["nextRunAt"] != cronspec.Format(want) {
		t.Errorf("nextRunAt = %v, want %s", got["nextRunAt"], cronspec.Format(want))
	}

	code, got = call(t, h, "PATCH", "/admin/schedules/"+id, map[string]any{"cronExpression": "0 8 * * *"})
	if code != http.StatusOK || got["runOnceAt"] != nil || got["cronExpression"] != "0 8 * * *" {
		t.Fatalf("back to repeat: %d %v", code, got)
	}
}

func TestUpdate_AFiredRunOnceNeedsANewTimeToRunAgain(t *testing.T) {
	h, d := testRouter(t)
	_, created := call(t, h, "POST", "/admin/schedules", once(tomorrowAt("12:20")))
	id := created["scheduleId"].(string)
	// As the scheduler leaves it after firing: switched off, its time gone by.
	if _, err := d.Exec(`UPDATE ScheduleRecords SET Enabled=FALSE, NextRunAt=NULL, RunOnceAt='2026-01-05T10:00' WHERE ScheduleId=$1`, id); err != nil {
		t.Fatal(err)
	}

	// Its parameters can still be edited while it is off.
	if code, got := call(t, h, "PATCH", "/admin/schedules/"+id, map[string]any{"params": map[string]string{"a": "b"}}); code != http.StatusOK {
		t.Fatalf("editing a fired schedule: %d %v", code, got)
	}
	// Switching it back on with the old time is refused: that time has passed.
	if code, got := call(t, h, "PATCH", "/admin/schedules/"+id, map[string]any{"enabled": true}); code != http.StatusBadRequest {
		t.Fatalf("enable with a past time: got %d %v, want 400", code, got)
	}
	wall := tomorrowAt("07:00")
	code, got := call(t, h, "PATCH", "/admin/schedules/"+id, map[string]any{"enabled": true, "runOnceAt": wall})
	if code != http.StatusOK || got["enabled"] != true || got["runOnceAt"] != wall || got["nextRunAt"] == nil {
		t.Fatalf("enable with a new time: %d %v", code, got)
	}
}
