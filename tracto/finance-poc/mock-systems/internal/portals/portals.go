// Package portals serves the three dummy online giving portals. Each one has its own look, its
// own sign-in page, its own way to ask for a report and its own file layout, as real portals do:
//
//	BrightGive      CSV, dates dd/mm/yyyy, one page with two download buttons
//	OpenHeart       semicolon-separated, decimal commas, ISO timestamps, a report drop-down
//	Kindly Collect  tab-separated text, dates "05 Oct 2026", one page per statement
package portals

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Local is the organisation's time zone; portal dates are shown in it.
var Local = time.FixedZone("IST", 5*3600+1800)

type row struct {
	Txn, Donor, Email string
	Amount, Fee       int64
	At                time.Time
	Payout            string
	PaidOn            time.Time
}

// Portal is one giving portal.
type Portal struct {
	Key  string // brightgive, openheart, kindly
	Name string
	db   *sql.DB

	mu       sync.Mutex
	sessions map[string]string // cookie value -> user name
}

// New returns the portal with the given key.
func New(key string, db *sql.DB) *Portal {
	names := map[string]string{"brightgive": "BrightGive", "openheart": "OpenHeart", "kindly": "Kindly Collect"}
	return &Portal{Key: key, Name: names[key], db: db, sessions: map[string]string{}}
}

func (p *Portal) cookieName() string { return p.Key + "_session" }

func (p *Portal) user(r *http.Request) string {
	c, err := r.Cookie(p.cookieName())
	if err != nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sessions[c.Value]
}

func (p *Portal) signIn(w http.ResponseWriter, r *http.Request, user, pass string) bool {
	var stored string
	err := p.db.QueryRowContext(r.Context(), `SELECT password FROM portals.users WHERE portal=$1 AND username=$2`, p.Key, user).Scan(&stored)
	if err != nil || stored != pass {
		log.Printf("[%s] sign-in refused for %q", p.Key, user)
		return false
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	p.mu.Lock()
	p.sessions[tok] = user
	p.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: p.cookieName(), Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
	log.Printf("[%s] %s signed in", p.Key, user)
	return true
}

func (p *Portal) signOut(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(p.cookieName()); err == nil {
		p.mu.Lock()
		delete(p.sessions, c.Value)
		p.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: p.cookieName(), Value: "", Path: "/", MaxAge: -1})
}

// donations returns the donations made between from and to (local dates, inclusive).
func (p *Portal) donations(ctx context.Context, from, to time.Time) ([]row, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT d.txn_id, d.donor, d.email, d.amount_cents, d.fee_cents, d.donated_at, COALESCE(d.payout_id,''), COALESCE(p.paid_on, '0001-01-01')
		FROM portals.donations d LEFT JOIN portals.payouts p ON p.portal=d.portal AND p.payout_id=d.payout_id
		WHERE d.portal=$1 ORDER BY d.donated_at`, p.Key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.Txn, &x.Donor, &x.Email, &x.Amount, &x.Fee, &x.At, &x.Payout, &x.PaidOn); err != nil {
			return nil, err
		}
		day := dateOnly(x.At.In(Local))
		if !day.Before(from) && !day.After(to) {
			out = append(out, x)
		}
	}
	return out, rows.Err()
}

// payoutLines returns one line per donation in the payouts paid between from and to.
func (p *Portal) payoutLines(ctx context.Context, from, to time.Time) ([]row, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT d.txn_id, d.donor, d.email, d.amount_cents, d.fee_cents, d.donated_at, p.payout_id, p.paid_on
		FROM portals.payouts p JOIN portals.donations d ON d.portal=p.portal AND d.payout_id=p.payout_id
		WHERE p.portal=$1 AND p.paid_on BETWEEN $2 AND $3 ORDER BY p.paid_on, p.payout_id, d.txn_id`, p.Key, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.Txn, &x.Donor, &x.Email, &x.Amount, &x.Fee, &x.At, &x.Payout, &x.PaidOn); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func parseRange(r *http.Request, fromKey, toKey string) (time.Time, time.Time, error) {
	from, err1 := time.Parse("2006-01-02", strings.TrimSpace(r.FormValue(fromKey)))
	to, err2 := time.Parse("2006-01-02", strings.TrimSpace(r.FormValue(toKey)))
	if err1 != nil || err2 != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("choose both dates")
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, fmt.Errorf("the end date is before the start date")
	}
	return from, to, nil
}

func money(c int64, sep string) string {
	s := fmt.Sprintf("%d.%02d", c/100, c%100)
	if c < 0 {
		s = fmt.Sprintf("-%d.%02d", -c/100, -c%100)
	}
	return strings.Replace(s, ".", sep, 1)
}

func attach(w http.ResponseWriter, name, ctype, body string) {
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write([]byte(body))
}

// Handler returns the portal's pages.
func (p *Portal) Handler() http.Handler {
	switch p.Key {
	case "brightgive":
		return p.brightGive()
	case "openheart":
		return p.openHeart()
	default:
		return p.kindly()
	}
}

// ---------- shared page frame ----------

var frame = template.Must(template.New("frame").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>{{.Title}}</title><link rel="icon" href="data:,">
<style>
body{margin:0;font-family:Segoe UI,Arial,sans-serif;background:{{.Bg}};color:#1d2630}
header{background:{{.Brand}};color:#fff;padding:14px 28px;display:flex;align-items:center;gap:24px}
header b{font-size:20px} header nav a{color:#fff;margin-right:16px;text-decoration:none;opacity:.9}
header .who{margin-left:auto;font-size:14px} header form{display:inline} header button{background:none;border:1px solid #fff8;color:#fff;border-radius:4px;padding:4px 10px;cursor:pointer}
main{max-width:760px;margin:36px auto;background:#fff;border-radius:{{.Radius}};padding:28px 32px;box-shadow:0 2px 10px #0001}
label{display:block;margin:14px 0 4px;font-weight:600;font-size:14px}
input,select{padding:8px 10px;border:1px solid #b9c2cc;border-radius:4px;font-size:15px;min-width:240px}
button.main{margin-top:18px;background:{{.Brand}};color:#fff;border:0;border-radius:4px;padding:9px 18px;font-size:15px;cursor:pointer;margin-right:10px}
.err{background:#fde8e8;color:#9b1c1c;padding:10px 12px;border-radius:4px;margin-bottom:10px}
.hint{color:#667;font-size:13px}
table{border-collapse:collapse;width:100%;margin-top:16px;font-size:14px} td,th{border-bottom:1px solid #e3e7ec;padding:6px 8px;text-align:left}
.row{display:flex;gap:18px}
</style></head><body>
<header><b>{{.Title}}</b>{{if .User}}<nav>{{.Nav}}</nav><span class="who">{{.User}}</span><form method="post" action="/logout"><button>Sign out</button></form>{{end}}</header>
<main>{{.Body}}</main></body></html>`))

type page struct {
	Title, Bg, Brand, Radius, User string
	Nav, Body                      template.HTML
}

func render(w http.ResponseWriter, pg page, body string, data any) {
	t := template.Must(template.New("body").Parse(body))
	var sb strings.Builder
	if err := t.Execute(&sb, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	pg.Body = template.HTML(sb.String())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = frame.Execute(w, pg)
}

func (p *Portal) requireUser(w http.ResponseWriter, r *http.Request) string {
	u := p.user(r)
	if u == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
	return u
}

func logout(p *Portal) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p.signOut(w, r)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

// ---------- BrightGive ----------

func (p *Portal) brightGive() http.Handler {
	mux := http.NewServeMux()
	pg := func(user string) page {
		return page{Title: "BrightGive for Charities", Bg: "#f1f6f2", Brand: "#1f7a4d", Radius: "10px", User: user,
			Nav: `<a href="/reports">Reports</a>`}
	}
	login := `<h1>Sign in to your charity account</h1>{{if .Err}}<div class="err">{{.Err}}</div>{{end}}
<form method="post" action="/login"><label for="u">User ID</label><input id="u" name="u" autocomplete="off">
<label for="p">Password</label><input id="p" name="p" type="password"><br><button class="main" type="submit">Sign in</button></form>`
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if p.user(r) != "" {
			http.Redirect(w, r, "/reports", http.StatusSeeOther)
			return
		}
		render(w, pg(""), login, map[string]string{})
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		if !p.signIn(w, r, r.FormValue("u"), r.FormValue("p")) {
			w.WriteHeader(http.StatusUnauthorized)
			render(w, pg(""), login, map[string]string{"Err": "The user ID or password is incorrect."})
			return
		}
		http.Redirect(w, r, "/reports", http.StatusSeeOther)
	})
	mux.HandleFunc("POST /logout", logout(p))
	mux.HandleFunc("GET /reports", func(w http.ResponseWriter, r *http.Request) {
		u := p.requireUser(w, r)
		if u == "" {
			return
		}
		render(w, pg(u), `<h1>Reports</h1><p class="hint">Donation and payout reports as CSV. Dates are inclusive.</p>
<form method="get" action="/reports/export"><div class="row"><div><label for="f">From</label><input id="f" name="from" type="date"></div>
<div><label for="t">To</label><input id="t" name="to" type="date"></div></div>
<button class="main" name="report" value="donations">Download donations</button><button class="main" name="report" value="payouts">Download payouts</button></form>`, nil)
	})
	mux.HandleFunc("GET /reports/export", func(w http.ResponseWriter, r *http.Request) {
		if p.requireUser(w, r) == "" {
			return
		}
		from, to, err := parseRange(r, "from", "to")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		span := from.Format("20060102") + "-" + to.Format("20060102")
		var b strings.Builder
		if r.FormValue("report") == "payouts" {
			rows, err := p.payoutLines(r.Context(), from, to)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			b.WriteString("Payout ID,Paid On,Transaction ID,Amount,Fee,Net\r\n")
			for _, x := range rows {
				fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%s\r\n", x.Payout, x.PaidOn.Format("02/01/2006"), x.Txn, money(x.Amount, "."), money(x.Fee, "."), money(x.Amount-x.Fee, "."))
			}
			attach(w, "brightgive-payouts-"+span+".csv", "text/csv", b.String())
			return
		}
		rows, err := p.donations(r.Context(), from, to)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		b.WriteString("Transaction ID,Donor Name,Donor Email,Amount,Fee,Date\r\n")
		for _, x := range rows {
			fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%s\r\n", x.Txn, x.Donor, x.Email, money(x.Amount, "."), money(x.Fee, "."), x.At.In(Local).Format("02/01/2006"))
		}
		attach(w, "brightgive-donations-"+span+".csv", "text/csv", b.String())
	})
	return mux
}

// ---------- OpenHeart ----------

func (p *Portal) openHeart() http.Handler {
	mux := http.NewServeMux()
	pg := func(user string) page {
		return page{Title: "OpenHeart · Fundraising", Bg: "#fbf1f3", Brand: "#b3264a", Radius: "2px", User: user,
			Nav: `<a href="/dashboard">Dashboard</a><a href="/exports">Exports</a>`}
	}
	login := `<h1>Log in</h1>{{if .Err}}<div class="err">{{.Err}}</div>{{end}}
<form method="post" action="/login"><label for="email">Email</label><input id="email" name="email" type="email" autocomplete="off">
<label for="pw">Password</label><input id="pw" name="pw" type="password"><br><button class="main" type="submit">Log in</button></form>`
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if p.user(r) != "" {
			http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
			return
		}
		render(w, pg(""), login, map[string]string{})
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		if !p.signIn(w, r, r.FormValue("email"), r.FormValue("pw")) {
			w.WriteHeader(http.StatusUnauthorized)
			render(w, pg(""), login, map[string]string{"Err": "We couldn't log you in. Check your email and password."})
			return
		}
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
	})
	mux.HandleFunc("POST /logout", logout(p))
	mux.HandleFunc("GET /dashboard", func(w http.ResponseWriter, r *http.Request) {
		u := p.requireUser(w, r)
		if u == "" {
			return
		}
		render(w, pg(u), `<h1>Dashboard</h1><p>Welcome back. Donation and payout files are on the Exports page in the menu.</p>`, nil)
	})
	mux.HandleFunc("GET /exports", func(w http.ResponseWriter, r *http.Request) {
		u := p.requireUser(w, r)
		if u == "" {
			return
		}
		render(w, pg(u), `<h1>Exports</h1><form method="get" action="/exports/file">
<label for="kind">Report</label><select id="kind" name="kind"><option value="donations">Donations</option><option value="payouts">Payouts</option></select>
<div class="row"><div><label for="start">Start date</label><input id="start" name="start" type="date"></div>
<div><label for="end">End date</label><input id="end" name="end" type="date"></div></div>
<button class="main" type="submit">Export</button></form><p class="hint">Files are semicolon-separated, amounts in INR with a decimal comma.</p>`, nil)
	})
	mux.HandleFunc("GET /exports/file", func(w http.ResponseWriter, r *http.Request) {
		if p.requireUser(w, r) == "" {
			return
		}
		from, to, err := parseRange(r, "start", "end")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		span := from.Format("2006-01-02") + "_" + to.Format("2006-01-02")
		var b strings.Builder
		if r.FormValue("kind") == "payouts" {
			rows, err := p.payoutLines(r.Context(), from, to)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			b.WriteString("payout_id;settled_on;donation_id;net\n")
			for _, x := range rows {
				fmt.Fprintf(&b, "%s;%s;%s;%s\n", x.Payout, x.PaidOn.Format("2006-01-02"), x.Txn, money(x.Amount-x.Fee, ","))
			}
			attach(w, "openheart_payouts_"+span+".csv", "text/csv", b.String())
			return
		}
		rows, err := p.donations(r.Context(), from, to)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		b.WriteString("id;donor;email;gross;fee;currency;donated_at\n")
		for _, x := range rows {
			fmt.Fprintf(&b, "%s;%s;%s;%s;%s;INR;%s\n", x.Txn, x.Donor, x.Email, money(x.Amount, ","), money(x.Fee, ","), x.At.UTC().Format(time.RFC3339))
		}
		attach(w, "openheart_donations_"+span+".csv", "text/csv", b.String())
	})
	return mux
}

// ---------- Kindly Collect ----------

func (p *Portal) kindly() http.Handler {
	mux := http.NewServeMux()
	pg := func(user string) page {
		return page{Title: "Kindly Collect", Bg: "#eef1f8", Brand: "#33408f", Radius: "6px", User: user,
			Nav: `<a href="/statements/donations">Donation statement</a><a href="/statements/settlements">Settlement statement</a>`}
	}
	login := `<h1>Welcome to Kindly Collect</h1>{{if .Err}}<div class="err">{{.Err}}</div>{{end}}
<form method="post" action="/login"><label for="username">Username</label><input id="username" name="username" autocomplete="off">
<label for="password">Password</label><input id="password" name="password" type="password"><br><button class="main" type="submit">Continue</button></form>`
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if p.user(r) != "" {
			http.Redirect(w, r, "/statements/donations", http.StatusSeeOther)
			return
		}
		render(w, pg(""), login, map[string]string{})
	})
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		if !p.signIn(w, r, r.FormValue("username"), r.FormValue("password")) {
			w.WriteHeader(http.StatusUnauthorized)
			render(w, pg(""), login, map[string]string{"Err": "Invalid username or password."})
			return
		}
		http.Redirect(w, r, "/statements/donations", http.StatusSeeOther)
	})
	mux.HandleFunc("POST /logout", logout(p))
	statement := func(kind, title string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			u := p.requireUser(w, r)
			if u == "" {
				return
			}
			render(w, pg(u), `<h1>`+title+`</h1><form method="get" action="/statements/`+kind+`/download">
<div class="row"><div><label for="pf">Period from</label><input id="pf" name="pf" type="date"></div>
<div><label for="pt">Period to</label><input id="pt" name="pt" type="date"></div></div>
<button class="main" type="submit">Download statement</button></form><p class="hint">Tab-separated text file.</p>`, nil)
		}
	}
	mux.HandleFunc("GET /statements/donations", statement("donations", "Donation statement"))
	mux.HandleFunc("GET /statements/settlements", statement("settlements", "Settlement statement"))
	mux.HandleFunc("GET /statements/{kind}/download", func(w http.ResponseWriter, r *http.Request) {
		if p.requireUser(w, r) == "" {
			return
		}
		from, to, err := parseRange(r, "pf", "pt")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		span := from.Format("02Jan2006") + "-" + to.Format("02Jan2006")
		var b strings.Builder
		if r.PathValue("kind") == "settlements" {
			rows, err := p.payoutLines(r.Context(), from, to)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			b.WriteString("Settlement Ref\tSettled\tRef\tNet\r\n")
			for _, x := range rows {
				fmt.Fprintf(&b, "%s\t%s\t%s\t%s\r\n", x.Payout, x.PaidOn.Format("02 Jan 2006"), x.Txn, money(x.Amount-x.Fee, "."))
			}
			attach(w, "KindlyCollect_Settlements_"+span+".txt", "text/tab-separated-values", b.String())
			return
		}
		rows, err := p.donations(r.Context(), from, to)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		b.WriteString("Ref\tSupporter\tEmail\tGross\tFee\tNet\tReceived\r\n")
		for _, x := range rows {
			fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\t%s\t%s\r\n", x.Txn, x.Donor, x.Email, money(x.Amount, "."), money(x.Fee, "."), money(x.Amount-x.Fee, "."), x.At.In(Local).Format("02 Jan 2006 15:04"))
		}
		attach(w, "KindlyCollect_Donations_"+span+".txt", "text/tab-separated-values", b.String())
	})
	return mux
}
