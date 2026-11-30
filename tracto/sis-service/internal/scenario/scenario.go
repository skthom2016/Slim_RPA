// Package scenario reads the demo scenario file. The stub extractor and the rehearsal check use it.
package scenario

import (
	"encoding/json"
	"os"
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
	BankAccounts []BankAccount `json:"bankAccounts"`
}

type Customer struct {
	Entity  string   `json:"entity"`
	Name    string   `json:"name"`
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
	Invoice string  `json:"invoice"`
	Date    string  `json:"date"`
	Amount  float64 `json:"amount"`
}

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
}

// Scenario is the whole file.
type Scenario struct {
	Date      string     `json:"date"`
	Entities  []Entity   `json:"entities"`
	Customers []Customer `json:"customers"`
	Invoices  []Invoice  `json:"invoices"`
	Mails     []Mail     `json:"mails"`
	Deposits  []Deposit  `json:"deposits"`
}

// Load reads path.
func Load(path string) (*Scenario, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Scenario
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Entity returns the named entity.
func (s *Scenario) Entity(name string) (Entity, bool) {
	for _, e := range s.Entities {
		if e.Entity == name {
			return e, true
		}
	}
	return Entity{}, false
}
