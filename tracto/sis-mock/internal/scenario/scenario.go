// Package scenario holds the demo scenario file, its loader and its validation.
package scenario

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"time"
)

type BankAccount struct {
	Name   string `json:"name"`
	Number string `json:"number"`
}

type Entity struct {
	Entity       string        `json:"entity"`
	LegalEntity  string        `json:"legalEntity"`
	OrgID        string        `json:"orgId"`
	Mailbox      string        `json:"mailbox"`
	Layout       string        `json:"layout"`
	Currency     string        `json:"currency"`
	BankName     string        `json:"bankName"`
	BankCode     string        `json:"bankCode"`
	MailFilter   string        `json:"mailFilter"`
	BankAccounts []BankAccount `json:"bankAccounts"`
}

type Customer struct {
	Entity  string   `json:"entity"`
	Name    string   `json:"name"`
	Bank    string   `json:"bank"`
	Aliases []string `json:"aliases"`
}

type Invoice struct {
	Entity   string  `json:"entity"`
	Customer string  `json:"customer"`
	Number   string  `json:"number"`
	Date     string  `json:"date"`
	Amount   float64 `json:"amount"`
	Balance  float64 `json:"balance"`
}

type Line struct {
	Invoice   string  `json:"invoice"`
	Date      string  `json:"date"`
	Amount    float64 `json:"amount"`
	Deduction float64 `json:"deduction"`
}

// Net is the amount credited for the line.
func (l Line) Net() float64 { return l.Amount - l.Deduction }

type Mail struct {
	ID           int     `json:"id"`
	Entity       string  `json:"entity"`
	Mailbox      string  `json:"mailbox"`
	From         string  `json:"from"`
	Subject      string  `json:"subject"`
	Body         string  `json:"body"`
	Attachment   string  `json:"attachment"`
	Layout       string  `json:"layout"`
	Customer     string  `json:"customer"`
	AdviceNumber string  `json:"adviceNumber"`
	AdviceDate   string  `json:"adviceDate"`
	ValueDate    string  `json:"valueDate"`
	UTR          string  `json:"utr"`
	Total        float64 `json:"total"`
	Lines        []Line  `json:"lines"`
	DuplicateOf  int     `json:"duplicateOf"`
	Expected     string  `json:"expected"`
}

type Deposit struct {
	Entity      string  `json:"entity"`
	BankAccount string  `json:"bankAccount"`
	ValueDate   string  `json:"valueDate"`
	Amount      float64 `json:"amount"`
	Reference   string  `json:"reference"`
	Info        string  `json:"info"`
	Customer    string  `json:"customer"`
	Mails       []int   `json:"mails"`
	// Expected is "matched", "unmatched" or "no-advice". Empty means derived from Mails.
	Expected string `json:"expected"`
}

// Extra is a statement line that belongs to no advice (a payment out).
type Extra struct {
	Entity      string  `json:"entity"`
	BankAccount string  `json:"bankAccount"`
	ValueDate   string  `json:"valueDate"`
	Amount      float64 `json:"amount"`
	Info        string  `json:"info"`
}

type Unapplied struct {
	Entity      string  `json:"entity"`
	Number      string  `json:"number"`
	Date        string  `json:"date"`
	Customer    string  `json:"customer"`
	Amount      float64 `json:"amount"`
	UTR         string  `json:"utr"`
	BankAccount string  `json:"bankAccount"`
}

type Scenario struct {
	Date            string      `json:"date"`
	Entities        []Entity    `json:"entities"`
	Customers       []Customer  `json:"customers"`
	Invoices        []Invoice   `json:"invoices"`
	Mails           []Mail      `json:"mails"`
	Deposits        []Deposit   `json:"deposits"`
	StatementExtras []Extra     `json:"statementExtras"`
	Unapplied       []Unapplied `json:"unapplied"`
}

// Outcomes a mail may expect.
var Outcomes = []string{"matched", "advice-not-allocated", "duplicate", "no-attachment", "matched-invoice-not-open", "matched-alias-missing", "unmatched"}

// Load reads and decodes a scenario file.
func Load(path string) (*Scenario, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Scenario
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	return &s, nil
}

// Cents converts an amount to whole cents.
func Cents(f float64) int64 { return int64(math.Round(f * 100)) }

func (s *Scenario) EntityByName(name string) *Entity {
	for i := range s.Entities {
		if s.Entities[i].Entity == name {
			return &s.Entities[i]
		}
	}
	return nil
}

func (s *Scenario) MailByID(id int) *Mail {
	for i := range s.Mails {
		if s.Mails[i].ID == id {
			return &s.Mails[i]
		}
	}
	return nil
}

func (s *Scenario) CustomerByName(entity, name string) *Customer {
	for i := range s.Customers {
		if s.Customers[i].Entity == entity && s.Customers[i].Name == name {
			return &s.Customers[i]
		}
	}
	return nil
}

// CustomerNumber returns a stable customer number derived from the position in the scenario.
func (s *Scenario) CustomerNumber(entity, name string) string {
	for i := range s.Customers {
		if s.Customers[i].Entity == entity && s.Customers[i].Name == name {
			return fmt.Sprintf("%d", 10001+i)
		}
	}
	return "10000"
}

func (e *Entity) Account(name string) *BankAccount {
	for i := range e.BankAccounts {
		if e.BankAccounts[i].Name == name {
			return &e.BankAccounts[i]
		}
	}
	return nil
}

// OpenInvoice reports whether the invoice is in the entity's open invoices.
func (s *Scenario) OpenInvoice(entity, number string) bool {
	for _, i := range s.Invoices {
		if i.Entity == entity && i.Number == number {
			return true
		}
	}
	return false
}

// DepositOutcome returns "matched", "unmatched" or "no-advice".
func (d Deposit) DepositOutcome() string {
	if d.Expected != "" {
		return d.Expected
	}
	if len(d.Mails) == 0 {
		return "no-advice"
	}
	return "matched"
}

var digits = regexp.MustCompile(`^\d{10,12}$`)

func isDate(s string) bool { _, err := time.Parse("2006-01-02", s); return err == nil }

// Validate returns every problem found; an empty list means the scenario is consistent.
func (s *Scenario) Validate() []string {
	var p []string
	add := func(f string, a ...any) { p = append(p, fmt.Sprintf(f, a...)) }
	if !isDate(s.Date) {
		add("date %q is not yyyy-MM-dd", s.Date)
	}
	okOutcome := map[string]bool{}
	for _, o := range Outcomes {
		okOutcome[o] = true
	}
	for _, e := range s.Entities {
		if e.Mailbox != "gmail" && e.Mailbox != "outlook" {
			add("entity %s: mailbox %q must be gmail or outlook", e.Entity, e.Mailbox)
		}
		if e.Layout != "IN24" && e.Layout != "AU15" {
			add("entity %s: layout %q must be IN24 or AU15", e.Entity, e.Layout)
		}
		if len(e.BankAccounts) == 0 {
			add("entity %s has no bank account", e.Entity)
		}
		for _, a := range e.BankAccounts {
			if !digits.MatchString(a.Number) {
				add("entity %s: account %s number must have 10 to 12 digits", e.Entity, a.Name)
			}
		}
	}
	for _, c := range s.Customers {
		if s.EntityByName(c.Entity) == nil {
			add("customer %s: unknown entity %s", c.Name, c.Entity)
		}
	}
	for _, inv := range s.Invoices {
		if s.CustomerByName(inv.Entity, inv.Customer) == nil {
			add("invoice %s: customer %s not in entity %s", inv.Number, inv.Customer, inv.Entity)
		}
	}
	seen := map[int]bool{}
	inDeposit := map[int]bool{}
	for _, d := range s.Deposits {
		for _, id := range d.Mails {
			inDeposit[id] = true
		}
	}
	for _, m := range s.Mails {
		w := fmt.Sprintf("mail %d", m.ID)
		if seen[m.ID] {
			add("%s: duplicate id", w)
		}
		seen[m.ID] = true
		e := s.EntityByName(m.Entity)
		if e == nil {
			add("%s: unknown entity %s", w, m.Entity)
			continue
		}
		if m.Mailbox != e.Mailbox {
			add("%s: mailbox %s differs from the entity's mailbox %s", w, m.Mailbox, e.Mailbox)
		}
		if !okOutcome[m.Expected] {
			add("%s: expected %q is not one of %s", w, m.Expected, strings.Join(Outcomes, ", "))
		}
		if e.MailFilter != "" && !strings.Contains(strings.ToLower(m.Subject), strings.ToLower(e.MailFilter)) {
			add("%s: subject does not contain the mail filter %q", w, e.MailFilter)
		}
		cust := s.CustomerByName(m.Entity, m.Customer)
		if cust == nil {
			add("%s: customer %s not in entity %s", w, m.Customer, m.Entity)
		} else {
			hay := strings.ToLower(m.Subject + " " + m.Body + " " + m.Attachment)
			if strings.Contains(hay, strings.ToLower(m.Customer)) == false {
				add("%s: subject, body and attachment name do not contain the customer name %q", w, m.Customer)
			}
			if m.Expected == "matched-alias-missing" && len(cust.Aliases) != 0 {
				add("%s: expects alias missing but customer %s has aliases", w, m.Customer)
			}
			if m.Expected != "matched-alias-missing" && len(cust.Aliases) == 0 {
				add("%s: customer %s has no alias but the outcome is %s", w, m.Customer, m.Expected)
			}
		}
		if m.Expected == "no-attachment" {
			if m.Attachment != "" || len(m.Lines) != 0 {
				add("%s: no-attachment mail must have no attachment and no lines", w)
			}
		} else {
			if m.Attachment == "" {
				add("%s: attachment missing", w)
			}
			if m.Layout != "A" && m.Layout != "B" {
				add("%s: layout %q must be A or B", w, m.Layout)
			}
			var sum int64
			for _, l := range m.Lines {
				sum += Cents(l.Net())
			}
			if len(m.Lines) == 0 || sum != Cents(m.Total) {
				add("%s: lines sum to %.2f but the total is %.2f", w, float64(sum)/100, m.Total)
			}
			for _, l := range m.Lines {
				open := s.OpenInvoice(m.Entity, l.Invoice)
				if m.Expected == "matched-invoice-not-open" {
					continue
				}
				if !open {
					add("%s: invoice %s is not among the open invoices", w, l.Invoice)
				}
			}
			if m.Expected == "matched-invoice-not-open" {
				any := false
				for _, l := range m.Lines {
					if !s.OpenInvoice(m.Entity, l.Invoice) {
						any = true
					}
				}
				if !any {
					add("%s: expects an invoice that is not open but all are open", w)
				}
			}
		}
		if m.DuplicateOf != 0 {
			o := s.MailByID(m.DuplicateOf)
			switch {
			case o == nil:
				add("%s: duplicateOf %d does not exist", w, m.DuplicateOf)
			case o.Entity != m.Entity || o.Attachment != m.Attachment || o.Total != m.Total || o.UTR != m.UTR || o.AdviceNumber != m.AdviceNumber || len(o.Lines) != len(m.Lines):
				add("%s: does not repeat mail %d (entity, attachment, advice, UTR, total and lines must be the same)", w, o.ID)
			}
			if m.Expected != "duplicate" {
				add("%s: duplicateOf is set so the outcome must be duplicate", w)
			}
		} else if m.Expected == "duplicate" {
			add("%s: outcome duplicate needs duplicateOf", w)
		}
		needsDeposit := m.Expected == "matched" || m.Expected == "matched-invoice-not-open" || m.Expected == "matched-alias-missing" || m.Expected == "unmatched"
		if needsDeposit && !inDeposit[m.ID] {
			add("%s: outcome %s but no deposit lists the mail", w, m.Expected)
		}
		if !needsDeposit && inDeposit[m.ID] {
			add("%s: outcome %s but a deposit lists the mail", w, m.Expected)
		}
	}
	for i, d := range s.Deposits {
		w := fmt.Sprintf("deposit %d (%s %.2f)", i+1, d.Entity, d.Amount)
		e := s.EntityByName(d.Entity)
		if e == nil {
			add("%s: unknown entity", w)
			continue
		}
		if e.Account(d.BankAccount) == nil {
			add("%s: unknown bank account %q", w, d.BankAccount)
		}
		if !isDate(d.ValueDate) {
			add("%s: valueDate %q is not yyyy-MM-dd", w, d.ValueDate)
		} else if s.Date != "" && d.ValueDate >= s.Date {
			add("%s: valueDate must be before the scenario date", w)
		}
		var sum int64
		for _, id := range d.Mails {
			m := s.MailByID(id)
			if m == nil {
				add("%s: mail %d does not exist", w, id)
				continue
			}
			if m.Entity != d.Entity {
				add("%s: mail %d belongs to entity %s", w, id, m.Entity)
			}
			sum += Cents(m.Total)
		}
		out := d.DepositOutcome()
		if out == "no-advice" && len(d.Mails) != 0 {
			add("%s: marked no-advice but lists mails", w)
		}
		if out == "matched" && sum != Cents(d.Amount) {
			add("%s: mails sum to %.2f, not the deposit amount", w, float64(sum)/100)
		}
		if out == "unmatched" && (len(d.Mails) == 0 || sum == Cents(d.Amount)) {
			add("%s: marked unmatched but the mails add up to it (or there are none)", w)
		}
	}
	for _, x := range s.StatementExtras {
		if e := s.EntityByName(x.Entity); e == nil || e.Account(x.BankAccount) == nil {
			add("statement extra %q: unknown entity or account", x.Info)
		}
	}
	for _, u := range s.Unapplied {
		if e := s.EntityByName(u.Entity); e == nil || e.Account(u.BankAccount) == nil {
			add("unapplied %s: unknown entity or account", u.Number)
		}
	}
	return p
}
