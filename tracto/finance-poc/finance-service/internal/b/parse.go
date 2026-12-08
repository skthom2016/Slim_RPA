package b

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Local is the organisation's time zone: a donation's date is the day it was made there.
var Local = time.FixedZone("IST", 5*3600+1800)

// Donation is one donation in the common format every portal's report is turned into.
type Donation struct {
	Portal    string
	Txn       string
	Donor     string
	Email     string
	Amount    int64 // cents, gross
	Fee       int64 // cents
	DonatedOn time.Time
}

// PayoutLine says that one donation was in one payout, paid on a day, with its net amount.
type PayoutLine struct {
	Portal string
	Payout string
	PaidOn time.Time
	Txn    string
	Net    int64 // cents
}

// Portal describes one giving portal: its name, its child script, and how to read its files.
type Portal struct {
	Key         string // brightgive
	Name        string // BrightGive
	Script      string // child script id
	sep         rune
	donHeader   []string
	payHeader   []string
	readDon     func(rec map[string]string) (Donation, error)
	readPayLine func(rec map[string]string) (PayoutLine, error)
}

// Portals is every portal process B collects from, in the order they are collected.
var Portals = []*Portal{
	{
		Key: "brightgive", Name: "BrightGive", Script: "finance-b-portal-brightgive", sep: ',',
		donHeader: []string{"Transaction ID", "Donor Name", "Donor Email", "Amount", "Fee", "Date"},
		payHeader: []string{"Payout ID", "Paid On", "Transaction ID", "Amount", "Fee", "Net"},
		readDon: func(r map[string]string) (Donation, error) {
			return donation(r["Transaction ID"], r["Donor Name"], r["Donor Email"], r["Amount"], r["Fee"], ".", r["Date"], "02/01/2006")
		},
		readPayLine: func(r map[string]string) (PayoutLine, error) {
			return payLine(r["Payout ID"], r["Paid On"], "02/01/2006", r["Transaction ID"], r["Net"], ".")
		},
	},
	{
		Key: "openheart", Name: "OpenHeart", Script: "finance-b-portal-openheart", sep: ';',
		donHeader: []string{"id", "donor", "email", "gross", "fee", "currency", "donated_at"},
		payHeader: []string{"payout_id", "settled_on", "donation_id", "net"},
		readDon: func(r map[string]string) (Donation, error) {
			if c := r["currency"]; c != "INR" {
				return Donation{}, fmt.Errorf("currency %q is not INR", c)
			}
			// donated_at is a UTC timestamp; the donation's day is the day in the organisation's zone.
			at, err := time.Parse(time.RFC3339, strings.TrimSpace(r["donated_at"]))
			if err != nil {
				return Donation{}, fmt.Errorf("donated_at %q is not a timestamp", r["donated_at"])
			}
			return donation(r["id"], r["donor"], r["email"], r["gross"], r["fee"], ",", at.In(Local).Format("2006-01-02"), "2006-01-02")
		},
		readPayLine: func(r map[string]string) (PayoutLine, error) {
			return payLine(r["payout_id"], r["settled_on"], "2006-01-02", r["donation_id"], r["net"], ",")
		},
	},
	{
		Key: "kindly", Name: "Kindly Collect", Script: "finance-b-portal-kindly", sep: '\t',
		donHeader: []string{"Ref", "Supporter", "Email", "Gross", "Fee", "Net", "Received"},
		payHeader: []string{"Settlement Ref", "Settled", "Ref", "Net"},
		readDon: func(r map[string]string) (Donation, error) {
			day := strings.TrimSpace(r["Received"])
			if len(day) > 11 {
				day = day[:11] // "05 Oct 2026 10:00": the time is not needed
			}
			return donation(r["Ref"], r["Supporter"], r["Email"], r["Gross"], r["Fee"], ".", day, "02 Jan 2006")
		},
		readPayLine: func(r map[string]string) (PayoutLine, error) {
			return payLine(r["Settlement Ref"], r["Settled"], "02 Jan 2006", r["Ref"], r["Net"], ".")
		},
	},
}

// PortalByKey finds a portal.
func PortalByKey(key string) *Portal {
	for _, p := range Portals {
		if p.Key == key {
			return p
		}
	}
	return nil
}

func donation(txn, donor, email, amount, fee, dec, day, layout string) (Donation, error) {
	d := Donation{Txn: strings.TrimSpace(txn), Donor: strings.TrimSpace(donor), Email: strings.TrimSpace(email)}
	var err error
	if d.Txn == "" || d.Donor == "" {
		return d, fmt.Errorf("transaction id or donor is empty")
	}
	if d.Amount, err = parseMoney(amount, dec); err != nil || d.Amount <= 0 {
		return d, fmt.Errorf("amount %q is not a positive amount", amount)
	}
	if d.Fee, err = parseMoney(fee, dec); err != nil || d.Fee < 0 {
		return d, fmt.Errorf("fee %q is not an amount", fee)
	}
	if d.DonatedOn, err = time.Parse(layout, strings.TrimSpace(day)); err != nil {
		return d, fmt.Errorf("date %q is not in the portal's date format", day)
	}
	return d, nil
}

func payLine(payout, paid, layout, txn, net, dec string) (PayoutLine, error) {
	l := PayoutLine{Payout: strings.TrimSpace(payout), Txn: strings.TrimSpace(txn)}
	var err error
	if l.Payout == "" || l.Txn == "" {
		return l, fmt.Errorf("payout or transaction id is empty")
	}
	if l.PaidOn, err = time.Parse(layout, strings.TrimSpace(paid)); err != nil {
		return l, fmt.Errorf("payout date %q is not in the portal's date format", paid)
	}
	if l.Net, err = parseMoney(net, dec); err != nil {
		return l, fmt.Errorf("net amount %q is not an amount", net)
	}
	return l, nil
}

// parseMoney reads "1250.50" (dec ".") or "1250,50" (dec ",") into cents.
func parseMoney(s, dec string) (int64, error) {
	s = strings.TrimSpace(s)
	if dec == "," {
		s = strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
	} else {
		s = strings.ReplaceAll(s, ",", "")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	if f < 0 {
		return -int64(-f*100 + 0.5), nil
	}
	return int64(f*100 + 0.5), nil
}

// records reads a delimited file and checks its header has the portal's columns.
func records(data []byte, sep rune, want []string) ([]map[string]string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	header, err := r.Read()
	if err == io.EOF {
		return nil, fmt.Errorf("the file is empty")
	}
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, h := range header {
		idx[strings.TrimSpace(h)] = i
	}
	for _, w := range want {
		if _, ok := idx[w]; !ok {
			return nil, fmt.Errorf("column %q is missing: the portal's file layout has changed", w)
		}
	}
	var out []map[string]string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
			continue
		}
		m := map[string]string{}
		for name, i := range idx {
			if i < len(rec) {
				m[name] = rec[i]
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// ParseDonations reads a portal's donation report. Rows that cannot be read are returned as
// problems, one per row, so the rest still load.
func (p *Portal) ParseDonations(data []byte) ([]Donation, []string, error) {
	recs, err := records(data, p.sep, p.donHeader)
	if err != nil {
		return nil, nil, err
	}
	var out []Donation
	var problems []string
	for i, r := range recs {
		d, err := p.readDon(r)
		if err != nil {
			problems = append(problems, fmt.Sprintf("row %d: %v", i+2, err))
			continue
		}
		d.Portal = p.Key
		out = append(out, d)
	}
	return out, problems, nil
}

// ParsePayouts reads a portal's payout report.
func (p *Portal) ParsePayouts(data []byte) ([]PayoutLine, []string, error) {
	recs, err := records(data, p.sep, p.payHeader)
	if err != nil {
		return nil, nil, err
	}
	var out []PayoutLine
	var problems []string
	for i, r := range recs {
		l, err := p.readPayLine(r)
		if err != nil {
			problems = append(problems, fmt.Sprintf("row %d: %v", i+2, err))
			continue
		}
		l.Portal = p.Key
		out = append(out, l)
	}
	return out, problems, nil
}
