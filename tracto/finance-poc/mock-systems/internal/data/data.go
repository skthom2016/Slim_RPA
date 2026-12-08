// Package data holds the tables of the three dummy systems process B works against, and their
// seed data: the giving portals (schema portals), the donation management system (schema donsys)
// and the bank (schema bank). Reset puts every table back to the seed.
package data

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const schemaSQL = `
CREATE SCHEMA IF NOT EXISTS portals;
CREATE SCHEMA IF NOT EXISTS donsys;
CREATE SCHEMA IF NOT EXISTS bank;

CREATE TABLE IF NOT EXISTS portals.users (
  portal   text NOT NULL,
  username text NOT NULL,
  password text NOT NULL,
  PRIMARY KEY (portal, username)
);
CREATE TABLE IF NOT EXISTS portals.payouts (
  portal    text NOT NULL,
  payout_id text NOT NULL,
  paid_on   date NOT NULL,
  PRIMARY KEY (portal, payout_id)
);
CREATE TABLE IF NOT EXISTS portals.donations (
  portal       text NOT NULL,
  txn_id       text NOT NULL,
  donor        text NOT NULL,
  email        text NOT NULL,
  amount_cents bigint NOT NULL,
  fee_cents    bigint NOT NULL,
  donated_at   timestamptz NOT NULL,
  payout_id    text,
  PRIMARY KEY (portal, txn_id)
);

CREATE TABLE IF NOT EXISTS donsys.donations (
  id                serial PRIMARY KEY,
  external_ref      text UNIQUE,
  portal            text NOT NULL DEFAULT '',
  donor             text NOT NULL,
  email             text NOT NULL DEFAULT '',
  amount_cents      bigint NOT NULL,
  donation_date     date NOT NULL,
  original_date     date,
  source            text NOT NULL,
  created_at        timestamptz NOT NULL DEFAULT now(),
  date_changed_at   timestamptz
);

CREATE TABLE IF NOT EXISTS bank.transactions (
  id           serial PRIMARY KEY,
  booked_on    date NOT NULL,
  amount_cents bigint NOT NULL,
  description  text NOT NULL
);
`

// Migrate creates the schemas and tables when they are missing.
func Migrate(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, schemaSQL)
	return err
}

// Empty reports whether nothing has been seeded yet.
func Empty(ctx context.Context, db *sql.DB) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM portals.users`).Scan(&n)
	return n == 0, err
}

// Portal user names and passwords. They are dummy values for the demo; NeeliRPA reads its copy
// from secrets in the Orchestrator, never from a script.
var Users = []struct{ Portal, Username, Password string }{
	{"brightgive", "demo-org-finance", "Bright#Give2026"},
	{"openheart", "finance@demo-org.example", "Open*Heart77"},
	{"kindly", "demoorg", "Kindly!Collect5"},
}

type donation struct {
	portal, txn, donor, email string
	amount, fee               int64 // cents
	at                        string
	payout                    string
}

var payouts = []struct{ portal, id, paid string }{
	{"brightgive", "PA-71", "2026-10-15"},
	{"brightgive", "PA-77", "2026-11-03"},
	{"openheart", "PB-5", "2026-10-10"},
	{"openheart", "PB-6", "2026-10-27"},
	{"openheart", "PB-7", "2026-11-07"},
	{"kindly", "KC-12", "2026-10-09"},
	{"kindly", "KC-14", "2026-10-30"},
}

var donations = []donation{
	{"brightgive", "A-880", "Diya Rao", "diya.rao@example.org", 2500, 75, "2026-10-12T09:14:00+05:30", "PA-71"},
	{"brightgive", "A-881", "Ethan Brooks", "ethan.brooks@example.org", 4000, 120, "2026-10-13T18:40:00+05:30", "PA-71"},
	{"brightgive", "A-901", "Asha Menon", "asha.menon@example.org", 5000, 150, "2026-10-28T11:02:00+05:30", "PA-77"},
	{"brightgive", "A-902", "Ben Carter", "ben.carter@example.org", 10000, 300, "2026-10-29T20:31:00+05:30", "PA-77"},
	{"openheart", "B-17", "Chen Wei", "chen.wei@example.org", 2000, 60, "2026-10-02T07:55:00+05:30", "PB-5"},
	{"openheart", "B-18", "Farah Khan", "farah.khan@example.org", 7500, 225, "2026-10-20T13:20:00+05:30", "PB-6"},
	{"openheart", "B-19", "Grace Lee", "grace.lee@example.org", 3000, 90, "2026-10-31T22:10:00+05:30", "PB-7"},
	{"kindly", "C-3001", "Hari Das", "hari.das@example.org", 20000, 600, "2026-10-05T10:00:00+05:30", "KC-12"},
	{"kindly", "C-3002", "Isla Moore", "isla.moore@example.org", 1500, 45, "2026-10-22T16:45:00+05:30", "KC-14"},
	{"kindly", "C-3003", "Jon Park", "jon.park@example.org", 6000, 180, "2026-10-30T12:30:00+05:30", ""},
}

// The donation system already holds one portal donation, keyed in by hand with a wrong amount,
// and two donations from other channels.
var donsysSeed = []struct {
	ref, portal, donor, email string
	amount                    int64
	date, source              string
}{
	{"openheart:B-18", "openheart", "Farah Khan", "farah.khan@example.org", 7000, "2026-10-20", "Entered by hand"},
	{"", "", "Kiran Shah", "kiran.shah@example.org", 25000, "2026-10-08", "Cheque"},
	{"", "", "Lena Fischer", "lena.fischer@example.org", 5000, "2026-10-16", "Bank transfer"},
}

// The bank account's statement. Each portal payout arrives as one net amount. PA-77 arrived
// 0.50 short, and KC-14 has not arrived.
var bankSeed = []struct {
	on     string
	amount int64
	desc   string
}{
	{"2026-10-01", -120000, "RENT OCT 2026 HARBOUR PROPERTIES"},
	{"2026-10-08", 25000, "CHQ DEP 004512 K SHAH"},
	{"2026-10-09", 19400, "KINDLY COLLECT SETTLEMENT KC-12"},
	{"2026-10-10", 1940, "OPENHEART PAYOUT PB-5"},
	{"2026-10-15", 6305, "BRIGHTGIVE PAYOUT PA-71"},
	{"2026-10-16", 5000, "TRF FROM L FISCHER"},
	{"2026-10-27", 7275, "OPENHEART PAYOUT PB-6"},
	{"2026-10-31", 312, "INTEREST OCT 2026"},
	{"2026-11-01", -120000, "RENT NOV 2026 HARBOUR PROPERTIES"},
	{"2026-11-03", 14500, "BRIGHTGIVE PAYOUT PA-77"},
	{"2026-11-07", 2910, "OPENHEART PAYOUT PB-7"},
}

// Reset empties every table and loads the seed.
func Reset(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	exec := func(q string, args ...any) {
		if err == nil {
			_, err = tx.ExecContext(ctx, q, args...)
		}
	}
	exec(`TRUNCATE portals.users, portals.payouts, portals.donations, donsys.donations, bank.transactions RESTART IDENTITY`)
	for _, u := range Users {
		exec(`INSERT INTO portals.users VALUES ($1,$2,$3)`, u.Portal, u.Username, u.Password)
	}
	for _, p := range payouts {
		exec(`INSERT INTO portals.payouts VALUES ($1,$2,$3)`, p.portal, p.id, p.paid)
	}
	for _, d := range donations {
		var payout any
		if d.payout != "" {
			payout = d.payout
		}
		exec(`INSERT INTO portals.donations VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, d.portal, d.txn, d.donor, d.email, d.amount, d.fee, d.at, payout)
	}
	for _, s := range donsysSeed {
		var ref any
		if s.ref != "" {
			ref = s.ref
		}
		exec(`INSERT INTO donsys.donations (external_ref, portal, donor, email, amount_cents, donation_date, source, created_at)
		      VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, ref, s.portal, s.donor, s.email, s.amount, s.date, s.source, time.Date(2026, 10, 21, 9, 0, 0, 0, time.UTC))
	}
	for _, b := range bankSeed {
		exec(`INSERT INTO bank.transactions (booked_on, amount_cents, description) VALUES ($1,$2,$3)`, b.on, b.amount, b.desc)
	}
	if err != nil {
		return fmt.Errorf("reset the demo data: %w", err)
	}
	return tx.Commit()
}
