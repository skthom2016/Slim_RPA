package demogen

import "tracto/sis-mock/internal/scenario"

type ExpMail struct {
	ID                 int      `json:"id"`
	Entity             string   `json:"entity"`
	Mailbox            string   `json:"mailbox"`
	Subject            string   `json:"subject"`
	Attachment         string   `json:"attachment"`
	Customer           string   `json:"customer"`
	AdviceNumber       string   `json:"adviceNumber"`
	UTR                string   `json:"utr"`
	Total              float64  `json:"total"`
	Invoices           []string `json:"invoices"`
	Outcome            string   `json:"outcome"`
	Filed              string   `json:"filed"` // pdf, eml or duplicate
	WorkItem           bool     `json:"workItem"`
	DuplicateOf        int      `json:"duplicateOf,omitempty"`
	DepositIndex       int      `json:"depositIndex"` // 1-based position in deposits, 0 when none
	ReceiptCreated     bool     `json:"receiptCreated"`
	InvoicesApplied    []string `json:"invoicesApplied"`
	InvoicesNotApplied []string `json:"invoicesNotApplied"`
	AliasMissing       bool     `json:"aliasMissing"`
}

type ExpDeposit struct {
	Index          int     `json:"index"`
	Entity         string  `json:"entity"`
	BankAccount    string  `json:"bankAccount"`
	ValueDate      string  `json:"valueDate"`
	Amount         float64 `json:"amount"`
	Customer       string  `json:"customer"`
	Reference      string  `json:"reference"`
	Info           string  `json:"info"`
	Mails          []int   `json:"mails"`
	Outcome        string  `json:"outcome"` // matched, unmatched, no-advice
	ReceiptCreated bool    `json:"receiptCreated"`
}

type Expected struct {
	Date     string         `json:"date"`
	Mails    []ExpMail      `json:"mails"`
	Deposits []ExpDeposit   `json:"deposits"`
	Summary  map[string]int `json:"summary"`
}

// BuildExpected derives the expected result of every mail and deposit from the scenario.
func BuildExpected(sc *scenario.Scenario) Expected {
	ex := Expected{Date: sc.Date, Summary: map[string]int{}}
	depOf := map[int]int{}
	for i, d := range sc.Deposits {
		for _, id := range d.Mails {
			depOf[id] = i + 1
		}
	}
	for _, m := range sc.Mails {
		em := ExpMail{ID: m.ID, Entity: m.Entity, Mailbox: m.Mailbox, Subject: m.Subject, Attachment: m.Attachment,
			Customer: m.Customer, AdviceNumber: m.AdviceNumber, UTR: m.UTR, Total: m.Total, Outcome: m.Expected,
			DuplicateOf: m.DuplicateOf, DepositIndex: depOf[m.ID],
			Invoices: []string{}, InvoicesApplied: []string{}, InvoicesNotApplied: []string{}}
		for _, l := range m.Lines {
			em.Invoices = append(em.Invoices, l.Invoice)
		}
		switch m.Expected {
		case "no-attachment":
			em.Filed = "eml"
		case "duplicate":
			em.Filed = "duplicate"
		default:
			em.Filed = "pdf"
			em.WorkItem = true
		}
		switch m.Expected {
		case "matched", "matched-invoice-not-open", "matched-alias-missing":
			em.ReceiptCreated = true
			for _, l := range m.Lines {
				if sc.OpenInvoice(m.Entity, l.Invoice) {
					em.InvoicesApplied = append(em.InvoicesApplied, l.Invoice)
				} else {
					em.InvoicesNotApplied = append(em.InvoicesNotApplied, l.Invoice)
				}
			}
		}
		em.AliasMissing = m.Expected == "matched-alias-missing"
		ex.Mails = append(ex.Mails, em)
		ex.Summary["mail:"+m.Expected]++
		if em.WorkItem {
			ex.Summary["workItems"]++
		}
		if em.ReceiptCreated {
			ex.Summary["mailsWithReceipt"]++
		}
	}
	for i, d := range sc.Deposits {
		out := d.DepositOutcome()
		ed := ExpDeposit{Index: i + 1, Entity: d.Entity, BankAccount: d.BankAccount, ValueDate: d.ValueDate, Amount: d.Amount,
			Customer: d.Customer, Reference: d.Reference, Info: d.Info, Mails: append([]int{}, d.Mails...),
			Outcome: out, ReceiptCreated: out == "matched"}
		ex.Deposits = append(ex.Deposits, ed)
		ex.Summary["deposit:"+out]++
		if ed.ReceiptCreated {
			ex.Summary["receipts"]++
		}
	}
	return ex
}
