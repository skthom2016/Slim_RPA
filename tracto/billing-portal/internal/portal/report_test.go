package portal

import (
	"encoding/csv"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func report(company, customer, from, to string) url.Values {
	return url.Values{"company": {company}, "customer": {customer}, "from": {from}, "to": {to}}
}

func TestReportFormHasLabelledFields(t *testing.T) {
	s := newTest()
	body := do(s, http.MethodGet, "/report", nil, signIn(t, s)).Body.String()
	for _, want := range []string{
		`<label for="company">Company code</label>`, `<label for="customer">Customer code</label>`,
		`<label for="from">Billing from</label>`, `<label for="to">Billing to</label>`, `>Run report</button>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("report form lacks %s", want)
		}
	}
	if strings.Contains(body, "Report results") {
		t.Error("results shown before a search")
	}
	// The billing period is filled in with the month the invoices are in, as date fields.
	for _, want := range []string{`id="from" name="from" type="date" value="2026-10-01"`, `id="to" name="to" type="date" value="2026-10-31"`} {
		if !strings.Contains(body, want) {
			t.Errorf("report form lacks %s", want)
		}
	}
}

func TestRunReportCompany1000AllCustomers(t *testing.T) {
	s := newTest()
	c := signIn(t, s)
	rec := do(s, http.MethodPost, "/report", report("1000", "", "2026-10-01", "2026-10-31"), c)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "<h2>Report results</h2>") {
		t.Fatalf("code %d", rec.Code)
	}
	for _, inv := range []string{"INV10001", "INV10002", "INV10003", "INV10005", "INV10099"} {
		if !strings.Contains(body, "<td>"+inv+"</td>") {
			t.Errorf("%s missing", inv)
		}
	}
	if strings.Contains(body, "INV10004") {
		t.Error("company 2000 invoice listed")
	}
	if !strings.Contains(body, `>Export CSV</a>`) || !strings.Contains(body, `href="/report/export?company=1000`) {
		t.Error("export link missing")
	}
	if !strings.Contains(body, "INR ") {
		t.Error("amount without currency")
	}
}

func TestExportCSV(t *testing.T) {
	s := newTest()
	c := signIn(t, s)
	q := report("2000", "C004", "2026-10-01", "2026-10-31")
	rec := do(s, http.MethodGet, "/report/export?"+q.Encode(), nil, c)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content type %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="invoice-list-2000.csv"` {
		t.Errorf("disposition %q", cd)
	}
	rows, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Invoice", "Company code", "Customer code", "Client", "Invoice date", "Amount"}
	if strings.Join(rows[0], "|") != strings.Join(want, "|") {
		t.Errorf("header %v", rows[0])
	}
	var got []string
	for _, r := range rows[1:] {
		got = append(got, r[0])
	}
	if strings.Join(got, ",") != "INV10006,INV10007,INV10007" {
		t.Errorf("rows %v (INV10007 should be written twice)", got)
	}
}

func TestExportIncludesGhost(t *testing.T) {
	s := newTest()
	c := signIn(t, s)
	rec := do(s, http.MethodGet, "/report/export?"+report("1000", "*", "2026-10-01", "2026-10-31").Encode(), nil, c)
	if !strings.Contains(rec.Body.String(), "INV10099,1000,C001") {
		t.Errorf("ghost invoice missing:\n%s", rec.Body.String())
	}
}

func TestReportMessages(t *testing.T) {
	s := newTest()
	c := signIn(t, s)
	cases := []struct {
		form url.Values
		msg  string
	}{
		{report("", "", "2026-10-01", "2026-10-31"), "Company code is required"},
		{report("9999", "", "2026-10-01", "2026-10-31"), "Company code 9999 does not exist"},
		{report("1000", "C003", "2026-10-01", "2026-10-31"), "Customer code C003 does not exist for company 1000"},
		{report("1000", "", "01/10/2026", "2026-10-31"), "Billing from must be yyyy-mm-dd"},
		{report("1000", "", "2026-10-31", "2026-10-01"), "Billing to must not be before Billing from"},
	}
	for _, tc := range cases {
		rec := do(s, http.MethodPost, "/report", tc.form, c)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.msg) {
			t.Errorf("%v: %d, want message %q", tc.form, rec.Code, tc.msg)
		}
	}
	rec := do(s, http.MethodPost, "/report", report("1000", "", "2026-01-01", "2026-01-31"), c)
	if !strings.Contains(rec.Body.String(), "No invoices found") || strings.Contains(rec.Body.String(), "Export CSV") {
		t.Error("empty result should say so and offer no export")
	}
}

func TestExportNeedsSession(t *testing.T) {
	rec := do(newTest(), http.MethodGet, "/report/export?"+report("1000", "", "2026-10-01", "2026-10-31").Encode(), nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestMoney(t *testing.T) {
	for in, want := range map[float64]string{0: "INR 0.00", 999.5: "INR 999.50", 1000: "INR 1,000.00", 1234567.891: "INR 1,234,567.89"} {
		if got := money("INR", in); got != want {
			t.Errorf("money(%v) = %q want %q", in, got, want)
		}
	}
}
