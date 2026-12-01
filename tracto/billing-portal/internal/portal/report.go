package portal

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const dateLayout = "2006-01-02"

type reportForm struct {
	Company, Customer, From, To string
}

type reportRow struct {
	Number, CustomerCode, Client, Date, Amount string
}

type reportView struct {
	Form      reportForm
	Searched  bool
	Rows      []reportRow
	ExportURL string
}

func formFrom(get func(string) string) reportForm {
	return reportForm{
		Company:  strings.TrimSpace(get("company")),
		Customer: strings.TrimSpace(get("customer")),
		From:     strings.TrimSpace(get("from")),
		To:       strings.TrimSpace(get("to")),
	}
}

// parse checks the form and returns the date range, or a message for the user.
func (s *Server) parse(f reportForm) (from, to time.Time, msg string) {
	if f.Company == "" {
		return from, to, "Company code is required"
	}
	if _, ok := s.store.Company(f.Company); !ok {
		return from, to, fmt.Sprintf("Company code %s does not exist", f.Company)
	}
	if f.Customer != "" && f.Customer != "*" {
		cu, ok := s.store.Customer(f.Customer)
		if !ok || cu.Company != f.Company {
			return from, to, fmt.Sprintf("Customer code %s does not exist for company %s", f.Customer, f.Company)
		}
	}
	var err error
	if from, err = time.ParseInLocation(dateLayout, f.From, time.Local); err != nil {
		return from, to, "Billing from must be yyyy-mm-dd"
	}
	if to, err = time.ParseInLocation(dateLayout, f.To, time.Local); err != nil {
		return from, to, "Billing to must be yyyy-mm-dd"
	}
	if to.Before(from) {
		return from, to, "Billing to must not be before Billing from"
	}
	return from, to, ""
}

// reportPage shows the form with the billing period filled in: the month the portal's invoices
// are dated in. Both dates can be changed.
func (s *Server) reportPage(w http.ResponseWriter, r *http.Request) {
	from, to := s.store.Period()
	view := reportView{Form: reportForm{From: from.Format(dateLayout), To: to.Format(dateLayout)}}
	s.render(w, "report", http.StatusOK, pageData{Title: "Invoice report", SignedIn: true, Data: view})
}

func (s *Server) runReport(w http.ResponseWriter, r *http.Request) {
	f := formFrom(r.PostFormValue)
	view := reportView{Form: f}
	from, to, msg := s.parse(f)
	if msg != "" {
		s.render(w, "report", http.StatusBadRequest, pageData{Title: "Invoice report", SignedIn: true, Error: msg, Data: view})
		return
	}
	view.Searched = true
	for _, inv := range s.store.Report(f.Company, f.Customer, from, to) {
		view.Rows = append(view.Rows, reportRow{
			Number: inv.Number, CustomerCode: inv.Customer.Code, Client: inv.Customer.Name,
			Date: inv.Date.Format(dateLayout), Amount: money(inv.Company.Currency, inv.Total()),
		})
	}
	if len(view.Rows) > 0 {
		q := url.Values{"company": {f.Company}, "customer": {f.Customer}, "from": {f.From}, "to": {f.To}}
		view.ExportURL = "/report/export?" + q.Encode()
	}
	s.render(w, "report", http.StatusOK, pageData{Title: "Invoice report", SignedIn: true, Data: view})
}

// exportReport sends the report as CSV. Ghost invoices are included, and an invoice planted as a
// duplicate is written twice, as a faulty ERP export would.
func (s *Server) exportReport(w http.ResponseWriter, r *http.Request) {
	f := formFrom(r.URL.Query().Get)
	from, to, msg := s.parse(f)
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="invoice-list-%s.csv"`, f.Company))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Invoice", "Company code", "Customer code", "Client", "Invoice date", "Amount"})
	for _, inv := range s.store.Report(f.Company, f.Customer, from, to) {
		rec := []string{inv.Number, inv.Company.Code, inv.Customer.Code, inv.Customer.Name,
			inv.Date.Format(dateLayout), strconv.FormatFloat(inv.Total(), 'f', 2, 64)}
		_ = cw.Write(rec)
		if inv.DuplicateInReport {
			_ = cw.Write(rec)
		}
	}
	cw.Flush()
}

// money formats an amount as "INR 45,000.00".
func money(currency string, v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return currency + " " + b.String() + "." + frac
}
