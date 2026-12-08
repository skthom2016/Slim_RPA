package b

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// API is a small JSON client for the donation system and the bank.
type API struct {
	Base   string
	Key    string // sent as X-Api-Key
	System string // name used in errors: "the donation system", "the bank"
	HTTP   *http.Client
}

// NewAPI returns a client for base.
func NewAPI(base, key, system string) *API {
	return &API{Base: strings.TrimRight(base, "/"), Key: key, System: system, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

func (a *API) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.Base+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Api-Key", a.Key)
	resp, err := a.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%s cannot be reached at %s", a.System, a.Base)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Error == "" {
			e.Error = strings.TrimSpace(string(raw))
		}
		return fmt.Errorf("%s refused %s %s (%d): %s", a.System, method, path, resp.StatusCode, e.Error)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// ---------- donation system ----------

// LoadResult is the donation system's answer for one donation sent to it.
type LoadResult struct {
	ExternalRef string `json:"externalRef"`
	Status      string `json:"status"` // created, exists, rejected
	ID          int    `json:"id"`
	Amount      string `json:"amount"` // for exists: the amount it holds
	Reason      string `json:"reason"`
}

// ExternalRef is how a portal donation is known in the donation system.
func ExternalRef(portal, txn string) string { return portal + ":" + txn }

func (a *API) loadDonations(ctx context.Context, ds []storedDonation) ([]LoadResult, error) {
	type in struct {
		ExternalRef string `json:"externalRef"`
		Portal      string `json:"portal"`
		Donor       string `json:"donor"`
		Email       string `json:"email"`
		Amount      string `json:"amount"`
		Date        string `json:"date"`
	}
	req := struct {
		Donations []in `json:"donations"`
	}{}
	for _, d := range ds {
		req.Donations = append(req.Donations, in{ExternalRef(d.Portal, d.Txn), d.Portal, d.Donor, d.Email, money(d.Amount), d.DonatedOn.Format("2006-01-02")})
	}
	var resp struct {
		Results []LoadResult `json:"results"`
	}
	err := a.do(ctx, http.MethodPost, "/api/donations/batch", req, &resp)
	return resp.Results, err
}

// RedateResult is the donation system's answer for one date change.
type RedateResult struct {
	ExternalRef string `json:"externalRef"`
	Status      string `json:"status"` // changed, unchanged, notFound, rejected
	From        string `json:"from"`
	To          string `json:"to"`
	Reason      string `json:"reason"`
}

func (a *API) redate(ctx context.Context, changes map[string]string) ([]RedateResult, error) {
	type ch struct {
		ExternalRef string `json:"externalRef"`
		Date        string `json:"date"`
	}
	req := struct {
		Changes []ch `json:"changes"`
	}{}
	for ref, d := range changes {
		req.Changes = append(req.Changes, ch{ref, d})
	}
	var resp struct {
		Results []RedateResult `json:"results"`
	}
	err := a.do(ctx, http.MethodPost, "/api/donations/redate", req, &resp)
	return resp.Results, err
}

// systemDonation is a donation as the donation system holds it.
type systemDonation struct {
	ExternalRef string `json:"externalRef"`
	Amount      string `json:"amount"`
	Date        string `json:"date"`
}

func (a *API) donationsByRef(ctx context.Context, refs []string) (map[string]systemDonation, error) {
	out := map[string]systemDonation{}
	if len(refs) == 0 {
		return out, nil
	}
	var resp struct {
		Donations []systemDonation `json:"donations"`
	}
	if err := a.do(ctx, http.MethodGet, "/api/donations?ref="+url.QueryEscape(strings.Join(refs, ",")), nil, &resp); err != nil {
		return nil, err
	}
	for _, d := range resp.Donations {
		out[d.ExternalRef] = d
	}
	return out, nil
}

// ---------- bank ----------

// BankTx is one line of the bank statement.
type BankTx struct {
	ID          string `json:"id"`
	BookingDate string `json:"bookingDate"`
	Amount      string `json:"amount"`
	Description string `json:"description"`
}

func (a *API) statement(ctx context.Context, account string, from, to time.Time) ([]BankTx, error) {
	var resp struct {
		Transactions []BankTx `json:"transactions"`
	}
	path := fmt.Sprintf("/v1/accounts/%s/transactions?from=%s&to=%s", url.PathEscape(account), from.Format("2006-01-02"), to.Format("2006-01-02"))
	err := a.do(ctx, http.MethodGet, path, nil, &resp)
	return resp.Transactions, err
}

// money formats cents as 1234.50.
func money(c int64) string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	return fmt.Sprintf("%s%d.%02d", sign, c/100, c%100)
}
