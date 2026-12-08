package scheduler

import (
	"database/sql"
	"testing"
)

// addOnce adds an enabled run-once schedule: no cron expression, a wall-clock time in zone.
func addOnce(t *testing.T, d *sql.DB, id, wall, zone, next string) {
	t.Helper()
	var n any
	if next != "" {
		n = next
	}
	if _, err := d.Exec(`INSERT INTO ScheduleRecords(ScheduleId,CronExpression,TimeZone,ArtifactId,Version,ParamsJson,Enabled,
		OverlapPolicy,GraceSeconds,NextRunAt,CreatedAt,RunOnceAt) VALUES($1,'',$2,'report','1.0.0','{}',TRUE,'skip',900,$3,
		'2026-01-01T00:00:00Z',$4)`, id, zone, n, wall); err != nil {
		t.Fatal(err)
	}
}

func enabled(t *testing.T, d *sql.DB, id string) bool {
	t.Helper()
	var on bool
	if err := d.QueryRow(`SELECT Enabled FROM ScheduleRecords WHERE ScheduleId=$1`, id).Scan(&on); err != nil {
		t.Fatal(err)
	}
	return on
}

func TestRunOnce_FiresOnceAtItsLocalTimeAndSwitchesOff(t *testing.T) {
	d := openDB(t)
	publish(t, d, "report", "1.0.0")
	// 12:20 in Kolkata is 06:50 UTC.
	addOnce(t, d, "o1", "2026-12-07T12:20", "Asia/Kolkata", "2026-12-07T06:50:00Z")
	s := newScheduler(d)

	s.Tick(at(t, "2026-12-07T06:49:50Z"))
	if got := runs(t, d); len(got) != 0 {
		t.Fatalf("fired before its time: %+v", got)
	}
	s.Tick(at(t, "2026-12-07T06:50:10Z"))
	s.Tick(at(t, "2026-12-07T06:50:25Z"))
	s.Tick(at(t, "2027-12-07T06:50:10Z")) // a year later: nothing more

	got := runs(t, d)
	if len(got) != 1 {
		t.Fatalf("got %d runs, want 1: %+v", len(got), got)
	}
	if got[0].trigger != "Schedule" || got[0].event != "o1:2026-12-07T06:50:00Z" {
		t.Errorf("run = %+v", got[0])
	}
	if enabled(t, d, "o1") {
		t.Error("a run-once schedule should switch itself off when it fires")
	}
	st := stateOf(t, d, "o1")
	if st.next != "" || st.status != "Queued" || st.lastRun != got[0].id || st.lastFire != "2026-12-07T06:50:00Z" {
		t.Errorf("state = %+v", st)
	}
}

func TestRunOnce_WithoutANextRunGetsOneAndWaits(t *testing.T) {
	d := openDB(t)
	publish(t, d, "report", "1.0.0")
	addOnce(t, d, "o2", "2026-12-07T12:20", "Asia/Kolkata", "")
	s := newScheduler(d)

	s.Tick(at(t, "2026-12-07T05:00:00Z"))
	if got := runs(t, d); len(got) != 0 {
		t.Fatalf("fired early: %+v", got)
	}
	if st := stateOf(t, d, "o2"); st.next != "2026-12-07T06:50:00Z" {
		t.Errorf("next = %q, want 2026-12-07T06:50:00Z", st.next)
	}
	if !enabled(t, d, "o2") {
		t.Error("still waiting, so it should still be on")
	}
	s.Tick(at(t, "2026-12-07T06:50:05Z"))
	if got := runs(t, d); len(got) != 1 {
		t.Fatalf("got %d runs, want 1", len(got))
	}
}

func TestRunOnce_MissedBeyondGraceIsSkippedAndSwitchedOff(t *testing.T) {
	d := openDB(t)
	publish(t, d, "report", "1.0.0")
	addOnce(t, d, "o3", "2026-12-07T12:20", "Asia/Kolkata", "2026-12-07T06:50:00Z")
	s := newScheduler(d)

	s.Tick(at(t, "2026-12-07T08:00:00Z")) // 70 minutes late, grace is 15

	if got := runs(t, d); len(got) != 0 {
		t.Fatalf("a fire past the grace window ran: %+v", got)
	}
	if enabled(t, d, "o3") {
		t.Error("a missed run-once schedule should switch itself off")
	}
	if st := stateOf(t, d, "o3"); st.status != "Skipped" || st.errText == "" {
		t.Errorf("state = %+v", st)
	}
}

func TestRunOnce_BadZoneIsSwitchedOffWithTheReason(t *testing.T) {
	d := openDB(t)
	publish(t, d, "report", "1.0.0")
	addOnce(t, d, "o4", "2026-12-07T12:20", "Mars/Olympus", "2026-12-07T06:50:00Z")
	s := newScheduler(d)

	s.Tick(at(t, "2026-12-07T06:50:05Z"))

	if got := runs(t, d); len(got) != 0 {
		t.Fatalf("ran with a bad zone: %+v", got)
	}
	if enabled(t, d, "o4") {
		t.Error("should be switched off")
	}
	if st := stateOf(t, d, "o4"); st.status != "Disabled" || st.errText == "" {
		t.Errorf("state = %+v", st)
	}
}
