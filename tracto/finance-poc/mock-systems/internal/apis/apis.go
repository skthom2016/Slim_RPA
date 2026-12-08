// Package apis serves the dummy bank's statement API and the dummy donation management system's
// API. NeeliRPA reads the bank through its API (it never signs in to the bank's website) and
// loads and re-dates donations through the donation system's API. The finance app's Donations
// pages use the same donation system API.
package apis

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func cents(c int64) string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	return fmt.Sprintf("%s%d.%02d", sign, c/100, c%100)
}

func parseDate(s string) (time.Time, error) { return time.Parse("2006-01-02", strings.TrimSpace(s)) }

// ---------- bank ----------

// Bank returns the bank statement API:
//
//	GET /v1/accounts/{account}/transactions?from=YYYY-MM-DD&to=YYYY-MM-DD   header X-Api-Key
func Bank(db *sql.DB, account, apiKey string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/accounts/{account}/transactions", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Api-Key")), []byte(apiKey)) != 1 {
			fail(w, http.StatusUnauthorized, "missing or wrong API key")
			return
		}
		if r.PathValue("account") != account {
			fail(w, http.StatusNotFound, "no such account")
			return
		}
		from, err1 := parseDate(r.URL.Query().Get("from"))
		to, err2 := parseDate(r.URL.Query().Get("to"))
		if err1 != nil || err2 != nil {
			fail(w, http.StatusBadRequest, "from and to are required, as YYYY-MM-DD")
			return
		}
		rows, err := db.QueryContext(r.Context(), `SELECT id, booked_on, amount_cents, description FROM bank.transactions
			WHERE booked_on BETWEEN $1 AND $2 ORDER BY booked_on, id`, from, to)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		defer rows.Close()
		type tx struct {
			ID          string `json:"id"`
			BookedOn    string `json:"bookingDate"`
			Amount      string `json:"amount"`
			Currency    string `json:"currency"`
			Description string `json:"description"`
		}
		out := []tx{}
		for rows.Next() {
			var id int
			var on time.Time
			var c int64
			var d string
			if err := rows.Scan(&id, &on, &c, &d); err != nil {
				fail(w, 500, err.Error())
				return
			}
			out = append(out, tx{ID: fmt.Sprintf("TX%06d", id), BookedOn: on.Format("2006-01-02"), Amount: cents(c), Currency: "INR", Description: d})
		}
		writeJSON(w, http.StatusOK, map[string]any{"account": account, "from": from.Format("2006-01-02"), "to": to.Format("2006-01-02"), "transactions": out})
	})
	return mux
}

// ---------- donation management system ----------

type donation struct {
	ID           int    `json:"id"`
	ExternalRef  string `json:"externalRef,omitempty"`
	Portal       string `json:"portal,omitempty"`
	Donor        string `json:"donor"`
	Email        string `json:"email,omitempty"`
	Amount       string `json:"amount"`
	Date         string `json:"date"`
	OriginalDate string `json:"originalDate,omitempty"`
	Source       string `json:"source"`
	CreatedAt    string `json:"createdAt"`
	DateChanged  string `json:"dateChangedAt,omitempty"`
}

const donationCols = `id, COALESCE(external_ref,''), portal, donor, email, amount_cents, donation_date, COALESCE(to_char(original_date,'YYYY-MM-DD'),''), source, created_at, date_changed_at`

func scanDonation(s interface{ Scan(...any) error }) (donation, error) {
	var d donation
	var c int64
	var on time.Time
	var created time.Time
	var changed sql.NullTime
	if err := s.Scan(&d.ID, &d.ExternalRef, &d.Portal, &d.Donor, &d.Email, &c, &on, &d.OriginalDate, &d.Source, &created, &changed); err != nil {
		return d, err
	}
	d.Amount, d.Date, d.CreatedAt = cents(c), on.Format("2006-01-02"), created.UTC().Format(time.RFC3339)
	if changed.Valid {
		d.DateChanged = changed.Time.UTC().Format(time.RFC3339)
	}
	return d, nil
}

// parseCents reads "75.00" (or 75) into cents.
func parseCents(v json.RawMessage) (int64, error) {
	s := strings.Trim(strings.TrimSpace(string(v)), `"`)
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return 0, errors.New("amount must be a positive number")
	}
	return int64(f*100 + 0.5), nil
}

// DonationSystem returns the donation management system's API:
//
//	GET  /api/donations[?from=&to=&ref=a,b]   list
//	POST /api/donations/batch                 create many; a known externalRef is not created again
//	POST /api/donations/redate                change dates in bulk
//
// Writes need the header X-Api-Key.
func DonationSystem(db *sql.DB, apiKey string) http.Handler {
	mux := http.NewServeMux()
	authorised := func(w http.ResponseWriter, r *http.Request) bool {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Api-Key")), []byte(apiKey)) != 1 {
			fail(w, http.StatusUnauthorized, "missing or wrong API key")
			return false
		}
		return true
	}

	mux.HandleFunc("GET /api/donations", func(w http.ResponseWriter, r *http.Request) {
		q := `SELECT ` + donationCols + ` FROM donsys.donations WHERE true`
		var args []any
		if v := r.URL.Query().Get("from"); v != "" {
			args = append(args, v)
			q += fmt.Sprintf(" AND donation_date >= $%d", len(args))
		}
		if v := r.URL.Query().Get("to"); v != "" {
			args = append(args, v)
			q += fmt.Sprintf(" AND donation_date <= $%d", len(args))
		}
		if v := r.URL.Query().Get("ref"); v != "" {
			args = append(args, strings.Split(v, ","))
			q += fmt.Sprintf(" AND external_ref = ANY($%d)", len(args))
		}
		rows, err := db.QueryContext(r.Context(), q+" ORDER BY donation_date, id", args...)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		defer rows.Close()
		out := []donation{}
		for rows.Next() {
			d, err := scanDonation(rows)
			if err != nil {
				fail(w, 500, err.Error())
				return
			}
			out = append(out, d)
		}
		writeJSON(w, http.StatusOK, map[string]any{"donations": out})
	})

	mux.HandleFunc("POST /api/donations/batch", func(w http.ResponseWriter, r *http.Request) {
		if !authorised(w, r) {
			return
		}
		var req struct {
			Donations []struct {
				ExternalRef string          `json:"externalRef"`
				Portal      string          `json:"portal"`
				Donor       string          `json:"donor"`
				Email       string          `json:"email"`
				Amount      json.RawMessage `json:"amount"`
				Date        string          `json:"date"`
			} `json:"donations"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			fail(w, http.StatusBadRequest, "body is not valid JSON")
			return
		}
		type result struct {
			ExternalRef string `json:"externalRef"`
			Status      string `json:"status"` // created, exists, rejected
			ID          int    `json:"id,omitempty"`
			Amount      string `json:"amount,omitempty"` // for exists: the amount the system holds
			Reason      string `json:"reason,omitempty"`
		}
		var out []result
		for _, d := range req.Donations {
			res := result{ExternalRef: d.ExternalRef}
			amt, err := parseCents(d.Amount)
			on, derr := parseDate(d.Date)
			switch {
			case strings.TrimSpace(d.ExternalRef) == "" || strings.TrimSpace(d.Donor) == "":
				res.Status, res.Reason = "rejected", "externalRef and donor are required"
			case err != nil:
				res.Status, res.Reason = "rejected", err.Error()
			case derr != nil:
				res.Status, res.Reason = "rejected", "date must be YYYY-MM-DD"
			default:
				var held int64
				e := db.QueryRowContext(r.Context(), `SELECT id, amount_cents FROM donsys.donations WHERE external_ref=$1`, d.ExternalRef).Scan(&res.ID, &held)
				if e == nil {
					res.Status, res.Amount = "exists", cents(held)
					break
				}
				e = db.QueryRowContext(r.Context(), `INSERT INTO donsys.donations (external_ref, portal, donor, email, amount_cents, donation_date, source)
					VALUES ($1,$2,$3,$4,$5,$6,'Online portal (NeeliRPA)') ON CONFLICT (external_ref) DO NOTHING RETURNING id`,
					d.ExternalRef, d.Portal, d.Donor, d.Email, amt, on).Scan(&res.ID)
				if e != nil {
					res.Status, res.Reason = "rejected", e.Error()
				} else {
					res.Status = "created"
				}
			}
			out = append(out, res)
		}
		writeJSON(w, http.StatusOK, map[string]any{"results": out})
	})

	mux.HandleFunc("POST /api/donations/redate", func(w http.ResponseWriter, r *http.Request) {
		if !authorised(w, r) {
			return
		}
		var req struct {
			Changes []struct {
				ExternalRef string `json:"externalRef"`
				Date        string `json:"date"`
			} `json:"changes"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			fail(w, http.StatusBadRequest, "body is not valid JSON")
			return
		}
		type result struct {
			ExternalRef string `json:"externalRef"`
			Status      string `json:"status"` // changed, unchanged, notFound, rejected
			From        string `json:"from,omitempty"`
			To          string `json:"to,omitempty"`
			Reason      string `json:"reason,omitempty"`
		}
		var out []result
		for _, c := range req.Changes {
			res := result{ExternalRef: c.ExternalRef}
			on, err := parseDate(c.Date)
			if err != nil {
				res.Status, res.Reason = "rejected", "date must be YYYY-MM-DD"
				out = append(out, res)
				continue
			}
			var cur time.Time
			if err := db.QueryRowContext(r.Context(), `SELECT donation_date FROM donsys.donations WHERE external_ref=$1`, c.ExternalRef).Scan(&cur); err != nil {
				res.Status = "notFound"
				out = append(out, res)
				continue
			}
			res.From, res.To = cur.Format("2006-01-02"), on.Format("2006-01-02")
			if cur.Equal(on) {
				res.Status = "unchanged"
				out = append(out, res)
				continue
			}
			if _, err := db.ExecContext(r.Context(), `UPDATE donsys.donations SET original_date=COALESCE(original_date, donation_date),
				donation_date=$2, date_changed_at=now() WHERE external_ref=$1`, c.ExternalRef, on); err != nil {
				res.Status, res.Reason = "rejected", err.Error()
			} else {
				res.Status = "changed"
			}
			out = append(out, res)
		}
		writeJSON(w, http.StatusOK, map[string]any{"results": out})
	})
	return mux
}
