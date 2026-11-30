package data

import (
	"testing"
	"time"
)

var now = time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

func TestDatesFallInThePreviousMonth(t *testing.T) {
	st := Seed(now)
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	for _, inv := range st.Invoices {
		if inv.Date.Before(from) || inv.Date.After(to) {
			t.Errorf("%s dated %s", inv.Number, inv.Date.Format("2006-01-02"))
		}
		if !inv.PeriodFrom.Equal(from) || !inv.PeriodTo.Equal(to) {
			t.Errorf("%s period %s..%s", inv.Number, inv.PeriodFrom, inv.PeriodTo)
		}
		for _, d := range inv.Days {
			if d.Date.Weekday() == time.Saturday || d.Date.Weekday() == time.Sunday {
				t.Errorf("%s timesheet has a weekend day %s", inv.Number, d.Date)
			}
		}
	}
	if got := st.Invoices[0].Period(); got != "October 2026" {
		t.Errorf("period = %q", got)
	}
	// January rolls back to December of the year before.
	if p := Seed(time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)).Invoices[0].Period(); p != "December 2026" {
		t.Errorf("January seed period = %q", p)
	}
}

func TestPlantedCases(t *testing.T) {
	st := Seed(now)
	by := map[string]Invoice{}
	for _, inv := range st.Invoices {
		by[inv.Number] = inv
	}
	if len(by) != 10 {
		t.Fatalf("%d invoices", len(by))
	}
	if !by["INV10099"].Ghost {
		t.Error("INV10099 should be a ghost")
	}
	if _, ok := st.Invoice("INV10099"); ok {
		t.Error("documents lookup found the ghost")
	}
	if by["INV10005"].HasDoc("annexure") || !by["INV10005"].HasDoc("timesheet") {
		t.Error("INV10005 should lack only the annexure")
	}
	if !by["INV10006"].EmptyDocs["draft"] {
		t.Error("INV10006 draft should be empty")
	}
	if !by["INV10007"].DuplicateInReport {
		t.Error("INV10007 should be duplicated")
	}
	if by["INV10008"].Customer.Code != "C003" || by["INV10010"].Company.Code != "3000" {
		t.Error("INV10008/INV10010 customer or company changed")
	}
}

func TestTotalsComeFromLines(t *testing.T) {
	inv, _ := Seed(now).Invoice("INV10001")
	if inv.Lines[0].Quantity != inv.TotalHours() {
		t.Errorf("hours line %v != timesheet %v", inv.Lines[0].Quantity, inv.TotalHours())
	}
	want := inv.Lines[0].Amount() + inv.Lines[1].Amount()
	if inv.Subtotal() != want {
		t.Errorf("subtotal %v want %v", inv.Subtotal(), want)
	}
	if inv.Total() != round2(want*1.18) {
		t.Errorf("total %v", inv.Total())
	}
}

func TestReportFilters(t *testing.T) {
	st := Seed(now)
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	numbers := func(list []Invoice) []string {
		var out []string
		for _, inv := range list {
			out = append(out, inv.Number)
		}
		return out
	}
	eq := func(got []string, want ...string) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}
	if got := numbers(st.Report("1000", "", from, to)); !eq(got, "INV10001", "INV10002", "INV10003", "INV10005", "INV10099") {
		t.Errorf("company 1000: %v", got)
	}
	if got := numbers(st.Report("2000", "*", from, to)); !eq(got, "INV10004", "INV10006", "INV10007", "INV10008") {
		t.Errorf("company 2000: %v", got)
	}
	if got := numbers(st.Report("2000", "C004", from, to)); !eq(got, "INV10006", "INV10007") {
		t.Errorf("company 2000 C004: %v", got)
	}
	if got := st.Report("1000", "", from.AddDate(0, -2, 0), from.AddDate(0, 0, -1)); len(got) != 0 {
		t.Errorf("earlier months: %v", numbers(got))
	}
}
