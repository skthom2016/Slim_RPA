package recon

import "testing"

func dep(key string, amt float64, ref, info string) Deposit {
	return Deposit{Key: key, Amount: amt, Reference: ref, Info: info, BankAccount: "ACC"}
}

func adv(file, cust, utr string, total float64, inv ...string) Advice {
	a := Advice{File: file, Customer: cust, UTR: utr, Total: total}
	for _, i := range inv {
		a.Lines = append(a.Lines, Line{Invoice: i, Amount: total / float64(len(inv))})
	}
	return a
}

func TestTwoAdvicesOneDeposit(t *testing.T) {
	res := Run(
		[]Deposit{dep("1", 250, "", "ALPHA FOODS UTR1 UTR2")},
		[]Advice{adv("a1", "Alpha Foods", "UTR1", 150, "INV-1"), adv("a2", "Alpha Foods", "UTR2", 100, "INV-2")},
		[]Invoice{{Number: "INV-1"}, {Number: "INV-2"}}, Options{})
	if len(res.Matches) != 1 || len(res.Matches[0].Advices) != 2 {
		t.Fatalf("want one deposit matched to two advices, got %+v", res)
	}
	if len(res.AdvicesNotAlloc) != 0 || len(res.DepositsNoAdvice) != 0 {
		t.Fatalf("nothing should be left over: %+v", res)
	}
}

func TestSumMatchByCustomerWhenNoUTRInDeposit(t *testing.T) {
	res := Run(
		[]Deposit{dep("1", 250, "", "PAYMENT ALPHA FOODS")},
		[]Advice{adv("a1", "Alpha Foods", "U1", 150, "INV-1"), adv("a2", "Alpha Foods", "U2", 100, "INV-2"), adv("a3", "Alpha Foods", "U3", 75.5, "INV-3")},
		[]Invoice{{Number: "INV-1"}, {Number: "INV-2"}, {Number: "INV-3"}}, Options{})
	if len(res.Matches) != 1 || res.Matches[0].By != "CUSTOMER_AMOUNT" || len(res.Matches[0].Advices) != 2 {
		t.Fatalf("want the 150 and 100 advices matched by customer and amount, got %+v", res.Matches)
	}
	if len(res.AdvicesNotAlloc) != 1 || res.AdvicesNotAlloc[0].File != "a3" {
		t.Fatalf("the 75.50 advice must stay unallocated: %+v", res.AdvicesNotAlloc)
	}
}

func TestShortPaymentLeavesBothSidesUnmatched(t *testing.T) {
	res := Run([]Deposit{dep("1", 295, "", "FOXTROT ENERGY")}, []Advice{adv("a1", "Foxtrot Energy", "U9", 300, "INV-6")}, nil, Options{})
	if len(res.Matches) != 0 || len(res.DepositsNoAdvice) != 1 || len(res.AdvicesNotAlloc) != 1 {
		t.Fatalf("a 295 deposit against a 300 advice must not match: %+v", res)
	}
	res = Run([]Deposit{dep("1", 295, "", "FOXTROT ENERGY")}, []Advice{adv("a1", "Foxtrot Energy", "U9", 300, "INV-6")}, nil, Options{Tolerance: 5})
	if len(res.Matches) != 1 {
		t.Fatalf("with a tolerance of 5 they match: %+v", res)
	}
}

func TestInvoiceNotOpenStillCreatesTheReceipt(t *testing.T) {
	res := Run([]Deposit{dep("1", 640, "UTR5", "ECHO STEEL")}, []Advice{adv("a1", "Echo Steel", "UTR5", 640, "INV-5001")},
		[]Invoice{{Number: "INV-9"}}, Options{})
	if len(res.Matches) != 1 || len(res.InvoicesNotApplied) != 1 || res.InvoicesNotApplied[0].Reason != "INVOICE_NOT_OPEN" {
		t.Fatalf("receipt expected, invoice not applied: %+v", res)
	}
}

func TestUTRMatchesWithoutAlias(t *testing.T) {
	res := Run([]Deposit{dep("1", 220, "UTR10", "")}, []Advice{adv("a1", "Zulu Hospitality", "UTR10", 220, "INV-7001")},
		[]Invoice{{Number: "INV-7001"}}, Options{Aliases: map[string][]string{}})
	if len(res.Matches) != 1 || res.Matches[0].By != "UTR" {
		t.Fatalf("matched by UTR expected: %+v", res)
	}
	if len(res.AliasMissing) != 1 || res.AliasMissing[0] != "Zulu Hospitality" {
		t.Fatalf("alias must be reported missing: %+v", res.AliasMissing)
	}
}

func TestDepositWithoutAdviceAndAdviceUsedOnce(t *testing.T) {
	res := Run([]Deposit{dep("1", 410, "", "GOLF MINING"), dep("2", 100, "U1", "")}, []Advice{adv("a1", "Alpha", "U1", 100, "I")}, nil, Options{})
	if len(res.DepositsNoAdvice) != 1 || res.DepositsNoAdvice[0].Key != "1" || len(res.Matches) != 1 {
		t.Fatalf("%+v", res)
	}
	res = Run([]Deposit{dep("1", 100, "U1", ""), dep("2", 100, "U1", "")}, []Advice{adv("a1", "Alpha", "U1", 100, "I")}, nil, Options{})
	if len(res.Matches) != 1 || len(res.DepositsNoAdvice) != 1 {
		t.Fatalf("one advice must explain only one deposit: %+v", res)
	}
}
