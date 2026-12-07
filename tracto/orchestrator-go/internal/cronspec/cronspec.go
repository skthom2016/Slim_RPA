// Package cronspec turns a cron expression and an IANA time zone into fire times.
package cronspec

import (
	"fmt"
	"strings"
	"time"
	// Windows has no zone database of its own, so a named zone needs the one built into the binary.
	_ "time/tzdata"

	"github.com/robfig/cron/v3"
)

// Limits and defaults shared by the schedule API and the scheduler.
const (
	// DefaultGraceSeconds is how late a fire may still run when a schedule sets no grace window.
	DefaultGraceSeconds = 900
	MinGraceSeconds     = 60
	MaxGraceSeconds     = 86400

	OverlapSkip  = "skip"
	OverlapQueue = "queue"
)

// Parse reads a five-field cron expression (or an @hourly-style descriptor) as wall-clock time
// in the named IANA zone, for example "Asia/Kolkata". The zone is a separate argument so it is
// never guessed: a CRON_TZ= or TZ= prefix inside the expression is refused.
func Parse(expr, zone string) (cron.Schedule, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, fmt.Errorf("cronExpression is required")
	}
	up := strings.ToUpper(expr)
	if strings.HasPrefix(up, "CRON_TZ=") || strings.HasPrefix(up, "TZ=") {
		return nil, fmt.Errorf("put the time zone in timeZone, not in the expression")
	}
	loc, err := loadZone(zone)
	if err != nil {
		return nil, err
	}
	// The expression is read as plain wall-clock time ("08:00") and mapped to real instants by
	// zoned below, because the cron library's own zone handling skips a schedule on the day
	// clocks go forward and fires it twice on the day they go back.
	inner, err := cron.ParseStandard("CRON_TZ=UTC " + expr)
	if err != nil {
		return nil, fmt.Errorf("invalid cronExpression %q: %v", expr, err)
	}
	return zoned{inner: inner, loc: loc}, nil
}

// zoned fires a wall-clock schedule in one time zone.
//
//   - A wall-clock time that does not exist (clocks went forward over it) fires once, moved
//     later by the length of the gap (02:30 becomes 03:30 when 02:00 jumps to 03:00).
//   - A wall-clock time that happens twice (clocks went back over it) fires once, the first time.
type zoned struct {
	inner cron.Schedule
	loc   *time.Location
}

// Next returns the first fire time strictly after t.
func (z zoned) Next(t time.Time) time.Time {
	lt := t.In(z.loc)
	wall := time.Date(lt.Year(), lt.Month(), lt.Day(), lt.Hour(), lt.Minute(), lt.Second(), 0, time.UTC)
	for i := 0; i < 10; i++ {
		w := z.inner.Next(wall)
		if w.IsZero() {
			return w
		}
		if inst := wallInstant(w, z.loc); inst.After(t) {
			return inst
		}
		wall = w
	}
	return time.Time{}
}

// wallInstant is the instant a wall-clock time (the fields of w, to the minute) happens in loc.
// A time in the gap where clocks went forward lands the length of the gap later; a time that
// happens twice, where clocks went back, is the first of the two.
func wallInstant(w time.Time, loc *time.Location) time.Time {
	inst := time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), 0, 0, loc)
	if l := inst.In(loc); l.Hour() != w.Hour() || l.Minute() != w.Minute() {
		// Go maps a time in the gap to an instant before it; use the offset from before the
		// change so it lands the length of the gap later instead.
		wallUTC := time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), 0, 0, time.UTC)
		_, off := wallUTC.Add(-24 * time.Hour).In(loc).Zone()
		inst = wallUTC.Add(-time.Duration(off) * time.Second)
		return inst
	}
	// Go does not say which of two instants it picks for a time that happens twice; take the
	// earlier one when the offset before the change also gives this wall-clock time.
	_, offNow := inst.Zone()
	_, offBefore := inst.Add(-24 * time.Hour).In(loc).Zone()
	if offBefore > offNow {
		earlier := inst.Add(-time.Duration(offBefore-offNow) * time.Second)
		if l := earlier.In(loc); l.Hour() == w.Hour() && l.Minute() == w.Minute() {
			inst = earlier
		}
	}
	return inst
}

// loadZone checks and loads a named IANA zone.
func loadZone(zone string) (*time.Location, error) {
	zone = strings.TrimSpace(zone)
	if zone == "" {
		return nil, fmt.Errorf("timeZone is required, for example \"Asia/Kolkata\" or \"UTC\"")
	}
	if strings.EqualFold(zone, "local") {
		return nil, fmt.Errorf("timeZone must be a named zone such as \"Asia/Kolkata\" or \"UTC\", not \"Local\"")
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, fmt.Errorf("unknown timeZone %q", zone)
	}
	return loc, nil
}

// OnceLayout is how a run-once time is written and stored: a wall-clock date and time to the
// minute, read in the schedule's time zone.
const OnceLayout = "2006-01-02T15:04"

// OnceAt reads a run-once time ("2026-12-07T12:20"; a space for the T and ":00" seconds are
// accepted too) in the named zone. It returns the instant in UTC and the time in OnceLayout.
func OnceAt(wall, zone string) (time.Time, string, error) {
	wall = strings.TrimSpace(wall)
	if wall == "" {
		return time.Time{}, "", fmt.Errorf("runOnceAt is required")
	}
	loc, err := loadZone(zone)
	if err != nil {
		return time.Time{}, "", err
	}
	norm := strings.Replace(wall, " ", "T", 1)
	if len(norm) == len(OnceLayout)+3 && strings.HasSuffix(norm, ":00") {
		norm = norm[:len(OnceLayout)]
	}
	w, err := time.Parse(OnceLayout, norm)
	if err != nil {
		return time.Time{}, "", fmt.Errorf("runOnceAt %q must be a date and time such as \"2026-12-07T12:20\"", wall)
	}
	return wallInstant(w, loc).UTC(), norm, nil
}

// Next returns the first fire time strictly after t, in UTC.
func Next(expr, zone string, t time.Time) (time.Time, error) {
	sched, err := Parse(expr, zone)
	if err != nil {
		return time.Time{}, err
	}
	n := sched.Next(t)
	if n.IsZero() {
		return time.Time{}, fmt.Errorf("cronExpression %q never fires", expr)
	}
	return n.UTC(), nil
}

// Format is the one text form used for fire times stored in the database. Fixed-width UTC, so
// two stored times compare correctly as text.
func Format(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// ParseTime reads a time written by Format.
func ParseTime(s string) (time.Time, error) { return time.Parse("2006-01-02T15:04:05Z", s) }
