package b

import (
	"context"
	"database/sql"
	"time"
)

const schemaSQL = `
CREATE SCHEMA IF NOT EXISTS finance;

-- Every donation the portals reported, in the common format, and what became of it.
CREATE TABLE IF NOT EXISTS finance.donations (
  portal        text NOT NULL,
  txn_id        text NOT NULL,
  donor         text NOT NULL,
  email         text NOT NULL,
  amount_cents  bigint NOT NULL,
  fee_cents     bigint NOT NULL,
  donated_on    date NOT NULL,
  payout_id     text,
  settled_on    date,
  system_id     integer,          -- id in the donation management system once loaded
  load_status   text NOT NULL DEFAULT 'new', -- new, loaded, existed, rejected
  load_note     text NOT NULL DEFAULT '',
  redated_to    date,             -- the settlement date written by month-end
  first_seen    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (portal, txn_id)
);

-- Every payout the portals reported.
CREATE TABLE IF NOT EXISTS finance.payouts (
  portal     text NOT NULL,
  payout_id  text NOT NULL,
  paid_on    date NOT NULL,
  net_cents  bigint NOT NULL,
  PRIMARY KEY (portal, payout_id)
);

-- Every file a portal child downloaded.
CREATE TABLE IF NOT EXISTS finance.collect_files (
  id           serial PRIMARY KEY,
  collect_run  text NOT NULL,
  portal       text NOT NULL,
  kind         text NOT NULL,     -- donations, payouts
  path         text NOT NULL,
  rows_read    integer NOT NULL,
  sha256       text NOT NULL,
  child_run    text NOT NULL,
  collected_at timestamptz NOT NULL DEFAULT now()
);
`

// Migrate creates the finance schema's tables when they are missing.
func Migrate(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, schemaSQL)
	return err
}

// ResetTables empties the finance tables.
func ResetTables(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `TRUNCATE finance.donations, finance.payouts, finance.collect_files RESTART IDENTITY`)
	return err
}

// upsertDonation records a donation. One already known keeps its load status and system id;
// its reported fields are refreshed.
func upsertDonation(ctx context.Context, db *sql.DB, d Donation) (isNew bool, err error) {
	var inserted bool
	err = db.QueryRowContext(ctx, `INSERT INTO finance.donations (portal, txn_id, donor, email, amount_cents, fee_cents, donated_on)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (portal, txn_id) DO UPDATE SET donor=EXCLUDED.donor, email=EXCLUDED.email,
		  amount_cents=EXCLUDED.amount_cents, fee_cents=EXCLUDED.fee_cents, donated_on=EXCLUDED.donated_on, updated_at=now()
		RETURNING (xmax = 0)`, d.Portal, d.Txn, d.Donor, d.Email, d.Amount, d.Fee, d.DonatedOn).Scan(&inserted)
	return inserted, err
}

// recordPayouts stores the payouts in lines and links each donation to its payout. It returns
// the lines whose donation is not known (not in any donation report collected so far).
func recordPayouts(ctx context.Context, db *sql.DB, lines []PayoutLine) ([]PayoutLine, error) {
	type key struct{ portal, id string }
	nets := map[key]int64{}
	paid := map[key]time.Time{}
	for _, l := range lines {
		k := key{l.Portal, l.Payout}
		nets[k] += l.Net
		paid[k] = l.PaidOn
	}
	for k, net := range nets {
		if _, err := db.ExecContext(ctx, `INSERT INTO finance.payouts VALUES ($1,$2,$3,$4)
			ON CONFLICT (portal, payout_id) DO UPDATE SET paid_on=EXCLUDED.paid_on, net_cents=EXCLUDED.net_cents`,
			k.portal, k.id, paid[k], net); err != nil {
			return nil, err
		}
	}
	var unknown []PayoutLine
	for _, l := range lines {
		res, err := db.ExecContext(ctx, `UPDATE finance.donations SET payout_id=$3, settled_on=$4, updated_at=now()
			WHERE portal=$1 AND txn_id=$2`, l.Portal, l.Txn, l.Payout, l.PaidOn)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			unknown = append(unknown, l)
		}
	}
	return unknown, nil
}

// storedDonation is a row of finance.donations.
type storedDonation struct {
	Donation
	PayoutID   string
	SettledOn  *time.Time
	SystemID   int
	LoadStatus string
}

func listDonations(ctx context.Context, db *sql.DB, where string, args ...any) ([]storedDonation, error) {
	rows, err := db.QueryContext(ctx, `SELECT portal, txn_id, donor, email, amount_cents, fee_cents, donated_on,
		COALESCE(payout_id,''), settled_on, COALESCE(system_id,0), load_status
		FROM finance.donations WHERE `+where+` ORDER BY donated_on, portal, txn_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storedDonation
	for rows.Next() {
		var s storedDonation
		var settled sql.NullTime
		if err := rows.Scan(&s.Portal, &s.Txn, &s.Donor, &s.Email, &s.Amount, &s.Fee, &s.DonatedOn,
			&s.PayoutID, &settled, &s.SystemID, &s.LoadStatus); err != nil {
			return nil, err
		}
		if settled.Valid {
			t := settled.Time
			s.SettledOn = &t
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
