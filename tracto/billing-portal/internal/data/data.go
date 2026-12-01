// Package data holds the billing portal's invented invoices. The seed is fixed except for its
// dates, which fall in the calendar month before "now", so a report for the previous month
// always finds them. Some invoices carry planted faults that drive the demo's exception paths.
package data

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Document keys, in merge order, and their display names.
var (
	DocKeys  = []string{"timesheet", "annexure", "draft", "final"}
	DocNames = map[string]string{
		"timesheet": "Timesheet",
		"annexure":  "Annexure",
		"draft":     "Draft Invoice",
		"final":     "Final Invoice",
	}
	// DocFileNames are the names the portal sends: <invoice>_<file name>.pdf.
	DocFileNames = map[string]string{
		"timesheet": "Timesheet",
		"annexure":  "Annexure",
		"draft":     "Draft_Invoice",
		"final":     "Final_Invoice",
	}
)

type Company struct {
	Code     string
	Name     string
	Currency string
	Address  string
}

type Customer struct {
	Code    string
	Company string // company code
	Name    string
	Address string
}

type Day struct {
	Date  time.Time
	Hours float64
}

type Line struct {
	Description string
	Quantity    float64
	Unit        string
	Rate        float64
}

func (l Line) Amount() float64 { return round2(l.Quantity * l.Rate) }

type Invoice struct {
	Number     string
	Company    Company
	Customer   Customer
	Date       time.Time
	PeriodFrom time.Time
	PeriodTo   time.Time
	Consultant string
	Role       string
	Days       []Day
	Lines      []Line
	TaxRate    float64 // percent

	// Planted faults.
	Ghost             bool            // listed by the report, unknown to the documents page
	MissingDocs       map[string]bool // document keys with no link
	EmptyDocs         map[string]bool // document keys served as a 0-byte file
	DuplicateInReport bool            // written twice in the report export
}

func (inv Invoice) TotalHours() float64 {
	var h float64
	for _, d := range inv.Days {
		h += d.Hours
	}
	return h
}

func (inv Invoice) Subtotal() float64 {
	var s float64
	for _, l := range inv.Lines {
		s += l.Amount()
	}
	return round2(s)
}

func (inv Invoice) Tax() float64   { return round2(inv.Subtotal() * inv.TaxRate / 100) }
func (inv Invoice) Total() float64 { return round2(inv.Subtotal() + inv.Tax()) }

// Period is the billing period as text, for example "October 2026".
func (inv Invoice) Period() string { return inv.PeriodFrom.Format("January 2006") }

// HasDoc reports whether the documents page shows a link for the document.
func (inv Invoice) HasDoc(key string) bool { return !inv.MissingDocs[key] }

// Store is the seed for one point in time.
type Store struct {
	Companies []Company
	Customers []Customer
	Invoices  []Invoice // in invoice-number order
}

var companies = []Company{
	{"1000", "Neeli Services India Pvt Ltd", "INR", "4th Floor, Tech Park, Kochi 682030, India"},
	{"2000", "Neeli Services Middle East FZ-LLC", "AED", "Office 1204, Business Bay, Dubai, UAE"},
	{"3000", "Neeli Services UK Ltd", "GBP", "21 King Street, Manchester M2 4LQ, United Kingdom"},
}

var customers = []Customer{
	{"C001", "1000", "Astqeria Logixtics", "Plot 12, Logistics Park, Chennai 600058"},
	{"C002", "1000", "Blueqfin Retzail", "88 MG Road, Bengaluru 560001"},
	{"C003", "2000", "Cedqar Healxth", "Healthcare City, Building 27, Dubai"},
	{"C004", "2000", "Dunqmore Enerxgy", "Al Reem Island, Tower B, Abu Dhabi"},
	{"C005", "3000", "Elmqwood Foxods", "Unit 4, Trafford Park, Manchester M17 1AB"},
	{"C006", "2000", "Fairqway Marixne", "Port Rashid, Warehouse 9, Dubai"},
}

// invoice spec: number, company, customer, consultant, role, working days, hourly rate, extra lines, faults.
type spec struct {
	number, company, customer, consultant, role string
	days                                        int
	rate                                        float64
	extras                                      []Line
	ghost, duplicate                            bool
	missing, empty                              []string
}

var specs = []spec{
	{number: "INV10001", company: "1000", customer: "C001", consultant: "Anita Menon", role: "Senior Consultant", days: 10, rate: 2400,
		extras: []Line{{"Travel to client site", 1, "lot", 18500}}},
	{number: "INV10002", company: "1000", customer: "C001", consultant: "Rahul Nair", role: "Developer", days: 12, rate: 1800,
		extras: []Line{{"Cloud environment charges", 1, "month", 12000}}},
	{number: "INV10003", company: "1000", customer: "C002", consultant: "Priya Raman", role: "Business Analyst", days: 8, rate: 2100},
	{number: "INV10004", company: "2000", customer: "C003", consultant: "Omar Haddad", role: "Project Manager", days: 11, rate: 310,
		extras: []Line{{"Software licence", 2, "seat", 450}}},
	{number: "INV10005", company: "1000", customer: "C002", consultant: "Deepak Iyer", role: "Consultant", days: 9, rate: 2000,
		missing: []string{"annexure"}},
	{number: "INV10006", company: "2000", customer: "C004", consultant: "Sara Khan", role: "Data Engineer", days: 10, rate: 290,
		empty: []string{"draft"}},
	{number: "INV10007", company: "2000", customer: "C004", consultant: "Yusuf Ali", role: "Support Engineer", days: 12, rate: 240,
		extras: []Line{{"On-call support", 4, "weekend", 600}}, duplicate: true},
	{number: "INV10008", company: "2000", customer: "C006", consultant: "Leena Joseph", role: "QA Lead", days: 8, rate: 270},
	{number: "INV10010", company: "3000", customer: "C005", consultant: "James Carter", role: "Consultant", days: 10, rate: 95},
	{number: "INV10099", company: "1000", customer: "C001", consultant: "Unknown", role: "Consultant", days: 8, rate: 2000, ghost: true},
}

// Seed builds the invoices for the calendar month before now.
func Seed(now time.Time) *Store {
	loc := now.Location()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -1, 0)
	last := first.AddDate(0, 1, -1)
	workdays := workingDays(first, last)

	st := &Store{Companies: companies, Customers: customers}
	for i, sp := range specs {
		co, _ := st.Company(sp.company)
		cu, _ := st.Customer(sp.customer)
		n := min(sp.days, len(workdays))
		days := make([]Day, n)
		for d := range n {
			hours := 8.0
			if (d+i)%5 == 3 {
				hours = 7.5
			}
			days[d] = Day{Date: workdays[d], Hours: hours}
		}
		inv := Invoice{
			Number: sp.number, Company: co, Customer: cu,
			Date:       last.AddDate(0, 0, -(i % 3)),
			PeriodFrom: first, PeriodTo: last,
			Consultant: sp.consultant, Role: sp.role,
			Days:    days,
			TaxRate: taxRate(co.Code),
			Ghost:   sp.ghost, DuplicateInReport: sp.duplicate,
			MissingDocs: set(sp.missing), EmptyDocs: set(sp.empty),
		}
		inv.Lines = append([]Line{{
			Description: fmt.Sprintf("Professional services - %s (%s)", sp.consultant, sp.role),
			Quantity:    inv.TotalHours(), Unit: "hour", Rate: sp.rate,
		}}, sp.extras...)
		st.Invoices = append(st.Invoices, inv)
	}
	sort.Slice(st.Invoices, func(a, b int) bool { return st.Invoices[a].Number < st.Invoices[b].Number })
	return st
}

func (st *Store) Company(code string) (Company, bool) {
	for _, c := range st.Companies {
		if c.Code == code {
			return c, true
		}
	}
	return Company{}, false
}

func (st *Store) Customer(code string) (Customer, bool) {
	for _, c := range st.Customers {
		if c.Code == code {
			return c, true
		}
	}
	return Customer{}, false
}

// Period is the billing period the invoices are in (the calendar month before the seed time).
func (st *Store) Period() (from, to time.Time) {
	if len(st.Invoices) == 0 {
		return time.Time{}, time.Time{}
	}
	return st.Invoices[0].PeriodFrom, st.Invoices[0].PeriodTo
}

// Invoice finds an invoice the documents page knows; ghosts are not found.
func (st *Store) Invoice(number string) (Invoice, bool) {
	for _, inv := range st.Invoices {
		if inv.Number == number && !inv.Ghost {
			return inv, true
		}
	}
	return Invoice{}, false
}

// Report lists the invoices of a company, optionally one customer ("" or "*" means all), whose
// invoice date is within [from, to]. Ghost invoices are included; duplicates appear once here
// (the export writes them twice).
func (st *Store) Report(company, customer string, from, to time.Time) []Invoice {
	var out []Invoice
	for _, inv := range st.Invoices {
		if inv.Company.Code != company {
			continue
		}
		if customer != "" && customer != "*" && inv.Customer.Code != customer {
			continue
		}
		d := inv.Date
		if d.Before(from) || d.After(to) {
			continue
		}
		out = append(out, inv)
	}
	return out
}

func taxRate(company string) float64 {
	switch company {
	case "1000":
		return 18 // GST
	case "2000":
		return 5 // UAE VAT
	default:
		return 20 // UK VAT
	}
}

func workingDays(from, to time.Time) []time.Time {
	var out []time.Time
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			out = append(out, d)
		}
	}
	return out
}

func set(keys []string) map[string]bool {
	m := map[string]bool{}
	for _, k := range keys {
		m[k] = true
	}
	return m
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
