// Package recon is the demo's stand-in for the collection accounting run: it matches bank deposits
// to payment advices and the advices' invoice lines to open invoices.
package recon

import (
	"math"
	"sort"
	"strings"
)

// Line is one invoice line of an advice.
type Line struct {
	Invoice string
	Amount  float64 // the net amount of the line
}

// Advice is one payment advice (one File name of the hand-off workbook).
type Advice struct {
	File     string
	Customer string
	UTR      string
	Total    float64
	Lines    []Line
}

// Deposit is one credit line of the bank statement.
type Deposit struct {
	Key         string // statement number and line number
	Amount      float64
	Reference   string
	Info        string
	BankAccount string
	Row         map[string]string // the statement row as downloaded
}

// Invoice is one open invoice.
type Invoice struct {
	Number  string
	Party   string
	Balance float64
	TrxID   string
}

// Application is an invoice line applied to an open invoice, or refused.
type Application struct {
	Advice  string
	Invoice string
	Amount  float64
	Applied bool
	Reason  string // INVOICE_NOT_OPEN when not applied
}

// Match is a deposit with the advices that explain it.
type Match struct {
	Deposit      Deposit
	Advices      []Advice
	By           string // UTR or CUSTOMER_AMOUNT
	Applications []Application
	Receipt      string
}

// Result is the outcome of one run for one entity.
type Result struct {
	Matches            []Match
	DepositsNoAdvice   []Deposit
	AdvicesNotAlloc    []Advice
	InvoicesNotApplied []Application
	AliasMissing       []string // customers of matched advices that have no alias
}

// Options tune the matching.
type Options struct {
	Tolerance float64
	// Aliases maps a customer name to the aliases known for it, for finding the customer in a deposit.
	Aliases map[string][]string
}

func norm(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), " ")) }

func contains(text, needle string) bool {
	n := norm(needle)
	return n != "" && strings.Contains(text, n)
}

func (o Options) customerIn(text string, a Advice) bool {
	if contains(text, a.Customer) {
		return true
	}
	for _, al := range o.Aliases[a.Customer] {
		if contains(text, al) {
			return true
		}
	}
	return false
}

func sum(as []Advice) float64 {
	var t float64
	for _, a := range as {
		t += a.Total
	}
	return t
}

// subset finds the smallest subset of opt whose total, added to base, is within tol of target.
func subset(opt []Advice, base float64, target, tol float64) ([]Advice, bool) {
	n := len(opt)
	if n > 16 {
		opt, n = opt[:16], 16
	}
	var best []Advice
	found := false
	for mask := 1; mask < 1<<n; mask++ {
		var pick []Advice
		t := base
		for i := 0; i < n; i++ {
			if mask&(1<<i) != 0 {
				pick = append(pick, opt[i])
				t += opt[i].Total
			}
		}
		if math.Abs(t-target) <= tol && (!found || len(pick) < len(best)) {
			best, found = pick, true
		}
	}
	return best, found
}

// Run matches the deposits to the advices and the advice lines to the open invoices. An advice and a
// deposit are each used at most once. A deposit is matched to the advices whose UTR it names, and to
// further advices of the same customer when only the sum fits.
func Run(deposits []Deposit, advices []Advice, invoices []Invoice, o Options) Result {
	var res Result
	used := map[string]bool{}
	open := map[string]Invoice{}
	for _, inv := range invoices {
		open[norm(inv.Number)] = inv
	}
	sort.SliceStable(deposits, func(i, j int) bool { return deposits[i].Key < deposits[j].Key })
	for _, d := range deposits {
		if d.Amount <= 0 {
			continue
		}
		text := norm(d.Reference + " " + d.Info)
		var forced, optional []Advice
		for _, a := range advices {
			if used[a.File] {
				continue
			}
			switch {
			case contains(text, a.UTR):
				forced = append(forced, a)
			case o.customerIn(text, a):
				optional = append(optional, a)
			}
		}
		var chosen []Advice
		by := ""
		if len(forced) > 0 && math.Abs(sum(forced)-d.Amount) <= o.Tolerance {
			chosen, by = forced, "UTR"
		} else if len(forced)+len(optional) > 0 {
			// the advices of one customer, with the ones the UTR names always included
			groups := map[string][]Advice{}
			for _, a := range optional {
				groups[a.Customer] = append(groups[a.Customer], a)
			}
			var names []string
			for c := range groups {
				names = append(names, c)
			}
			sort.Strings(names)
			for _, c := range names {
				base := forced
				if len(forced) > 0 && forced[0].Customer != c {
					base = nil
				}
				if pick, ok := subset(groups[c], sum(base), d.Amount, o.Tolerance); ok {
					chosen, by = append(append([]Advice{}, base...), pick...), "CUSTOMER_AMOUNT"
					break
				}
			}
			if chosen == nil && len(forced) > 0 {
				if pick, ok := subset(nil, 0, d.Amount, o.Tolerance); ok {
					chosen = pick
				}
			}
		}
		if len(chosen) == 0 {
			res.DepositsNoAdvice = append(res.DepositsNoAdvice, d)
			continue
		}
		m := Match{Deposit: d, Advices: chosen, By: by}
		for _, a := range chosen {
			used[a.File] = true
			if len(o.Aliases[a.Customer]) == 0 {
				res.AliasMissing = appendOnce(res.AliasMissing, a.Customer)
			}
			for _, l := range a.Lines {
				ap := Application{Advice: a.File, Invoice: l.Invoice, Amount: l.Amount}
				if inv, ok := open[norm(l.Invoice)]; ok {
					ap.Applied = true
					_ = inv
				} else {
					ap.Reason = "INVOICE_NOT_OPEN"
					res.InvoicesNotApplied = append(res.InvoicesNotApplied, ap)
				}
				m.Applications = append(m.Applications, ap)
			}
		}
		res.Matches = append(res.Matches, m)
	}
	for _, a := range advices {
		if !used[a.File] {
			res.AdvicesNotAlloc = append(res.AdvicesNotAlloc, a)
		}
	}
	return res
}

func appendOnce(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}
