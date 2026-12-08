package b

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tracto/finance-service/internal/store"
)

// CollectedDonation is a collected donation as the finance app shows it.
type CollectedDonation struct {
	Portal     string `json:"portal"`
	Txn        string `json:"txn"`
	Donor      string `json:"donor"`
	Amount     string `json:"amount"`
	Fee        string `json:"fee"`
	DonatedOn  string `json:"donatedOn"`
	Payout     string `json:"payout"`
	SettledOn  string `json:"settledOn"`
	SystemID   int    `json:"systemId"`
	LoadStatus string `json:"loadStatus"`
	LoadNote   string `json:"loadNote"`
	RedatedTo  string `json:"redatedTo"`
}

// CollectedView is what the finance app's Donations page shows of process B's own data.
type CollectedView struct {
	Donations []CollectedDonation `json:"donations"`
	Files     []map[string]any    `json:"files"`
	Merged    []string            `json:"merged"`
	Reports   []string            `json:"reports"`
}

// Collected lists every donation collected so far, the files of the last collection, the merged
// files and the months that have a reconciliation report.
func (s *Service) Collected(ctx context.Context) (CollectedView, error) {
	v := CollectedView{Donations: []CollectedDonation{}, Files: []map[string]any{}, Merged: []string{}, Reports: []string{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT portal, txn_id, donor, amount_cents, fee_cents, donated_on, COALESCE(payout_id,''),
		COALESCE(to_char(settled_on,'YYYY-MM-DD'),''), COALESCE(system_id,0), load_status, load_note, COALESCE(to_char(redated_to,'YYYY-MM-DD'),'')
		FROM finance.donations ORDER BY donated_on, portal, txn_id`)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var d CollectedDonation
		var amt, fee int64
		var on time.Time
		if err := rows.Scan(&d.Portal, &d.Txn, &d.Donor, &amt, &fee, &on, &d.Payout, &d.SettledOn, &d.SystemID, &d.LoadStatus, &d.LoadNote, &d.RedatedTo); err != nil {
			return v, err
		}
		if p := PortalByKey(d.Portal); p != nil {
			d.Portal = p.Name
		}
		d.Amount, d.Fee, d.DonatedOn = money(amt), money(fee), on.Format("2006-01-02")
		v.Donations = append(v.Donations, d)
	}
	frows, err := s.DB.QueryContext(ctx, `SELECT portal, kind, path, rows_read, collected_at FROM finance.collect_files
		WHERE collect_run = (SELECT collect_run FROM finance.collect_files ORDER BY id DESC LIMIT 1) ORDER BY id`)
	if err == nil {
		defer frows.Close()
		for frows.Next() {
			var portal, kind, path string
			var n int
			var at time.Time
			if frows.Scan(&portal, &kind, &path, &n, &at) == nil {
				name := portal
				if p := PortalByKey(portal); p != nil {
					name = p.Name
				}
				v.Files = append(v.Files, map[string]any{"portal": name, "kind": kind, "file": filepath.Base(path), "path": path, "rows": n, "collectedAt": at.UTC().Format(time.RFC3339)})
			}
		}
	}
	if entries, err := os.ReadDir(s.Folder("merged")); err == nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".csv") {
				v.Merged = append(v.Merged, e.Name())
			}
		}
	}
	if entries, err := os.ReadDir(s.Folder("reconciliation")); err == nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				v.Reports = append(v.Reports, strings.TrimSuffix(strings.TrimPrefix(e.Name(), "reconciliation_"), ".json"))
			}
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(v.Reports)))
	return v, nil
}

// Report reads the reconciliation report of a month (YYYY-MM).
func (s *Service) Report(month string) (ReconResult, error) {
	var r ReconResult
	if _, err := time.Parse("2006-01", month); err != nil {
		return r, fmt.Errorf("month %q is not YYYY-MM", month)
	}
	if err := store.ReadJSON(s.Folder("reconciliation", "reconciliation_"+month+".json"), &r); err != nil {
		return r, fmt.Errorf("no reconciliation report for %s yet", month)
	}
	return r, nil
}

// File returns the path of a merged file or report the finance app may open, or "".
func (s *Service) File(kind, name string) string {
	if name != filepath.Base(name) || strings.ContainsAny(name, `\/:`) {
		return ""
	}
	var p string
	switch {
	case kind == "merged" && strings.HasSuffix(name, ".csv"):
		p = s.Folder("merged", name)
	case kind == "reconciliation" && strings.HasSuffix(name, ".csv"):
		p = s.Folder("reconciliation", name)
	default:
		return ""
	}
	if store.Exists(p) {
		return p
	}
	return ""
}

// Reset empties process B's tables and its folder under poc-data.
func (s *Service) Reset(ctx context.Context) error {
	if err := ResetTables(ctx, s.DB); err != nil {
		return err
	}
	if err := os.RemoveAll(s.Folder()); err != nil {
		return err
	}
	// raw is one of the browser worker's file roots: it must exist.
	return os.MkdirAll(s.Folder("raw"), 0o755)
}
