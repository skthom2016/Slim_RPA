// Package b is process B: online donations into the donation management system.
//
//	Collect      each portal's child script signs in and downloads the donation and payout
//	             reports; the files are read, merged into one format and the new donations are
//	             loaded into the donation system
//	Month-end    each donation of the month is re-dated to the day its payout was settled
//	Reconcile    per payout: the portal's total against the donation system's, and the payout's
//	             net amount against the bank statement
package b

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tracto/finance-service/internal/orch"
	"tracto/finance-service/internal/store"
)

// Service holds what process B needs.
type Service struct {
	DB          *sql.DB
	Orch        *orch.Client
	Donsys      *API
	Bank        *API
	BankAccount string
	DataDir     string // poc-data; process B writes under poc-data/donations
	ChildWait   time.Duration
}

// ErrInvalid marks a request that is wrong rather than a run that failed.
var ErrInvalid = errors.New("invalid request")

// Folder returns poc-data/donations/<parts>.
func (s *Service) Folder(parts ...string) string {
	return filepath.Join(append([]string{s.DataDir, "donations"}, parts...)...)
}

func day(t time.Time) string { return t.Format("02 Jan 2006") }

func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// ParseMonth reads "2026-10"; empty means the month before today.
func ParseMonth(s string, now time.Time) (time.Time, time.Time, error) {
	s = strings.TrimSpace(s)
	var first time.Time
	if s == "" {
		y, m, _ := now.In(Local).Date()
		first = time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	} else {
		t, err := time.Parse("2006-01", s)
		if err != nil {
			return first, first, fmt.Errorf("%w: month %q is not YYYY-MM", ErrInvalid, s)
		}
		first = t
	}
	return first, first.AddDate(0, 1, -1), nil
}

// ParseRange reads from and to (YYYY-MM-DD). Empty from is the first day of last month; empty
// to is today.
func ParseRange(fromS, toS string, now time.Time) (time.Time, time.Time, error) {
	y, m, d := now.In(Local).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	from := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	to := today
	var err error
	if strings.TrimSpace(fromS) != "" {
		if from, err = time.Parse("2006-01-02", strings.TrimSpace(fromS)); err != nil {
			return from, to, fmt.Errorf("%w: from %q is not YYYY-MM-DD", ErrInvalid, fromS)
		}
	}
	if strings.TrimSpace(toS) != "" {
		if to, err = time.Parse("2006-01-02", strings.TrimSpace(toS)); err != nil {
			return from, to, fmt.Errorf("%w: to %q is not YYYY-MM-DD", ErrInvalid, toS)
		}
	}
	if to.Before(from) {
		return from, to, fmt.Errorf("%w: to is before from", ErrInvalid)
	}
	return from, to, nil
}

// ---------- collect ----------

// PortalResult is what happened with one portal.
type PortalResult struct {
	Portal       string `json:"portal"`
	Status       string `json:"status"` // collected, failed
	ChildRun     string `json:"childRun,omitempty"`
	Donations    int    `json:"donations"`
	NewDonations int    `json:"newDonations"`
	Payouts      int    `json:"payouts"`
	Reason       string `json:"reason,omitempty"`
}

// CollectResult is the reply of a collect run.
type CollectResult struct {
	State       string         `json:"state"`
	Message     string         `json:"message"`
	From        string         `json:"from"`
	To          string         `json:"to"`
	Portals     []PortalResult `json:"portals"`
	MergedFile  string         `json:"mergedFile,omitempty"`
	Loaded      int            `json:"loaded"`
	AlreadyHeld int            `json:"alreadyInSystem"`
	Rejected    int            `json:"rejected"`
}

// Collect runs the portal children one after another, reads their files and loads the new
// donations into the donation system.
func (s *Service) Collect(ctx context.Context, from, to time.Time, lg store.Logger) (CollectResult, error) {
	res := CollectResult{State: "Completed", From: from.Format("2006-01-02"), To: to.Format("2006-01-02")}
	if s.Orch == nil {
		return res, errors.New("collecting needs the Orchestrator to run the portal scripts, and FINANCE_ORCHESTRATOR_URL is off")
	}
	stamp := time.Now().In(Local).Format("20060102-150405")
	runDir := s.Folder("raw", stamp)
	lg.Info(fmt.Sprintf("Collecting donations made %s to %s from %d portal(s). Files go to %s.", day(from), day(to), len(Portals), runDir))

	for _, p := range Portals {
		pr := s.collectPortal(ctx, p, from, to, stamp, runDir, lg)
		res.Portals = append(res.Portals, pr)
	}

	// One file in the common format, for finance to see.
	merged, n, err := s.writeMerged(ctx, from, to)
	if err != nil {
		return res, fmt.Errorf("write the merged file: %w", err)
	}
	res.MergedFile = merged
	lg.Info(fmt.Sprintf("Merged %d donation(s) from all portals into one file: %s.", n, merged))

	if err := s.load(ctx, &res, lg); err != nil {
		return res, err
	}

	var ok, failed []string
	for _, p := range res.Portals {
		if p.Status == "collected" {
			ok = append(ok, p.Portal)
		} else {
			failed = append(failed, p.Portal+" ("+p.Reason+")")
		}
	}
	res.Message = fmt.Sprintf("Collected from %d of %d portal(s). Loaded %d new donation(s) into the donation system; %d already there; %d rejected.",
		len(ok), len(Portals), res.Loaded, res.AlreadyHeld, res.Rejected)
	if len(failed) > 0 {
		res.Message += " Not collected: " + strings.Join(failed, "; ") + "."
	}
	lg.Info(res.Message)
	return res, nil
}

func (s *Service) collectPortal(ctx context.Context, p *Portal, from, to time.Time, stamp, runDir string, lg store.Logger) PortalResult {
	pr := PortalResult{Portal: p.Name, Status: "failed"}
	failf := func(format string, a ...any) PortalResult {
		pr.Reason = fmt.Sprintf(format, a...)
		lg.Warn(fmt.Sprintf("%s: not collected: %s. The other portals carry on.", p.Name, pr.Reason))
		return pr
	}
	folder := filepath.Join(runDir, p.Key)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return failf("cannot create %s: %v", folder, err)
	}
	params := map[string]string{"from": from.Format("2006-01-02"), "to": to.Format("2006-01-02"), "folder": folder}
	childID, err := s.Orch.Submit(ctx, p.Script, "latest", "b1-"+stamp+"-"+p.Key, params)
	if err != nil {
		return failf("its script %s could not be started: %v", p.Script, err)
	}
	pr.ChildRun = childID
	lg.Info(fmt.Sprintf("%s: started run %s of %s to sign in and download the reports.", p.Name, short(childID), p.Script))

	wctx, cancel := context.WithTimeout(ctx, s.ChildWait)
	defer cancel()
	run, err := s.Orch.Wait(wctx, childID, 2*time.Second)
	if err != nil {
		return failf("%v", err)
	}
	if run.State != "SUCCEEDED" {
		reason := s.Orch.FirstError(ctx, childID)
		if reason == "" {
			reason = "no error was logged"
		}
		return failf("run %s ended %s: %s", short(childID), run.State, explain(reason))
	}

	donPath, payPath := run.Outputs["donations.path"], run.Outputs["payouts.path"]
	if donPath == "" || payPath == "" {
		return failf("run %s did not return the paths of both downloaded files", short(childID))
	}
	donData, err := os.ReadFile(donPath)
	if err != nil {
		return failf("cannot read %s: %v", donPath, err)
	}
	payData, err := os.ReadFile(payPath)
	if err != nil {
		return failf("cannot read %s: %v", payPath, err)
	}
	dons, problems, err := p.ParseDonations(donData)
	if err != nil {
		return failf("the donation report %s cannot be read: %v", filepath.Base(donPath), err)
	}
	for _, pb := range problems {
		lg.Warn(fmt.Sprintf("%s donation report %s, %s: skipped.", p.Name, filepath.Base(donPath), pb))
	}
	lines, pproblems, err := p.ParsePayouts(payData)
	if err != nil {
		return failf("the payout report %s cannot be read: %v", filepath.Base(payPath), err)
	}
	for _, pb := range pproblems {
		lg.Warn(fmt.Sprintf("%s payout report %s, %s: skipped.", p.Name, filepath.Base(payPath), pb))
	}

	for _, d := range dons {
		isNew, err := upsertDonation(ctx, s.DB, d)
		if err != nil {
			return failf("store donation %s: %v", d.Txn, err)
		}
		if isNew {
			pr.NewDonations++
		}
	}
	unknown, err := recordPayouts(ctx, s.DB, lines)
	if err != nil {
		return failf("store payouts: %v", err)
	}
	for _, u := range unknown {
		lg.Warn(fmt.Sprintf("%s: payout %s lists %s, which is in no donation report collected so far.", p.Name, u.Payout, u.Txn))
	}
	payouts := map[string]bool{}
	for _, l := range lines {
		payouts[l.Payout] = true
	}
	pr.Status, pr.Donations, pr.Payouts = "collected", len(dons), len(payouts)
	s.recordFile(ctx, stamp, p.Key, "donations", donPath, len(dons), donData, childID)
	s.recordFile(ctx, stamp, p.Key, "payouts", payPath, len(lines), payData, childID)
	lg.Info(fmt.Sprintf("%s: %d donation(s) read (%d new) from %s; %d payout(s) from %s.",
		p.Name, len(dons), pr.NewDonations, filepath.Base(donPath), len(payouts), filepath.Base(payPath)))
	return pr
}

// SignInCheckStep is the step of every portal script that waits for the first page after
// signing in. When it fails, the portal did not accept the sign-in.
const SignInCheckStep = 5

// explain turns a portal script's first error into a reason a finance officer can act on.
func explain(reason string) string {
	reason = strings.TrimRight(strings.TrimSpace(reason), ". ")
	if strings.HasPrefix(reason, fmt.Sprintf("[step.%d]", SignInCheckStep)) {
		return "the portal did not accept the sign-in (no page appeared after signing in). " +
			"Check its user name and password in the NeeliRPA group 'Donation portals'"
	}
	return strings.Replace(reason, " FAILED INTERNAL (null):", "", 1)
}

func (s *Service) recordFile(ctx context.Context, run, portal, kind, path string, rows int, data []byte, child string) {
	sum := sha256.Sum256(data)
	_, _ = s.DB.ExecContext(ctx, `INSERT INTO finance.collect_files (collect_run, portal, kind, path, rows_read, sha256, child_run)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, run, portal, kind, path, rows, hex.EncodeToString(sum[:]), child)
}

// MergedHeader is the common format.
var MergedHeader = []string{"Portal", "Transaction ID", "Donor", "Email", "Amount", "Fee", "Net", "Donated on", "Payout", "Settled on"}

func (s *Service) writeMerged(ctx context.Context, from, to time.Time) (string, int, error) {
	ds, err := listDonations(ctx, s.DB, `donated_on BETWEEN $1 AND $2`, from, to)
	if err != nil {
		return "", 0, err
	}
	var sb strings.Builder
	w := csv.NewWriter(&sb)
	_ = w.Write(MergedHeader)
	for _, d := range ds {
		settled := ""
		if d.SettledOn != nil {
			settled = d.SettledOn.Format("2006-01-02")
		}
		name := d.Portal
		if p := PortalByKey(d.Portal); p != nil {
			name = p.Name
		}
		_ = w.Write([]string{name, d.Txn, d.Donor, d.Email, money(d.Amount), money(d.Fee), money(d.Amount - d.Fee),
			d.DonatedOn.Format("2006-01-02"), d.PayoutID, settled})
	}
	w.Flush()
	path := s.Folder("merged", fmt.Sprintf("donations_%s_%s.csv", from.Format("20060102"), to.Format("20060102")))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", 0, err
	}
	return path, len(ds), store.WriteFile(path, []byte(sb.String()))
}

func (s *Service) load(ctx context.Context, res *CollectResult, lg store.Logger) error {
	pending, err := listDonations(ctx, s.DB, `load_status = 'new'`)
	if err != nil {
		return err
	}
	if len(pending) == 0 {
		lg.Info("Nothing new to load: every donation collected is already in the donation system.")
		return nil
	}
	results, err := s.Donsys.loadDonations(ctx, pending)
	if err != nil {
		return fmt.Errorf("load into the donation system: %w", err)
	}
	byRef := map[string]storedDonation{}
	for _, d := range pending {
		byRef[ExternalRef(d.Portal, d.Txn)] = d
	}
	for _, r := range results {
		d, ok := byRef[r.ExternalRef]
		if !ok {
			continue
		}
		label := fmt.Sprintf("%s (%s, %s)", d.Txn, d.Donor, money(d.Amount))
		status, note := "", ""
		switch r.Status {
		case "created":
			status = "loaded"
			res.Loaded++
			lg.Info(fmt.Sprintf("Loaded %s into the donation system as donation #%d, dated %s.", label, r.ID, day(d.DonatedOn)))
		case "exists":
			status = "existed"
			res.AlreadyHeld++
			if r.Amount != money(d.Amount) {
				note = fmt.Sprintf("the donation system holds %s, the portal says %s", r.Amount, money(d.Amount))
				lg.Warn(fmt.Sprintf("%s is already in the donation system as #%d, but with %s. Not changed; the reconciliation reports the difference.", label, r.ID, r.Amount))
			} else {
				lg.Info(fmt.Sprintf("%s is already in the donation system as #%d: not loaded again.", label, r.ID))
			}
		default:
			status, note = "rejected", r.Reason
			res.Rejected++
			lg.Warn(fmt.Sprintf("%s was refused by the donation system: %s.", label, r.Reason))
		}
		var sysID any
		if r.ID > 0 {
			sysID = r.ID
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE finance.donations SET load_status=$3, load_note=$4, system_id=COALESCE($5, system_id), updated_at=now()
			WHERE portal=$1 AND txn_id=$2`, d.Portal, d.Txn, status, note, sysID); err != nil {
			return err
		}
	}
	return nil
}

// ---------- month-end ----------

// MonthEndResult is the reply of a month-end run.
type MonthEndResult struct {
	State     string `json:"state"`
	Message   string `json:"message"`
	Month     string `json:"month"`
	Changed   int    `json:"changed"`
	Unchanged int    `json:"unchanged"`
	NoPayout  int    `json:"awaitingPayout"`
	Problems  int    `json:"problems"`
}

// MonthEnd changes the date of each donation made in the month to the day its payout was settled.
func (s *Service) MonthEnd(ctx context.Context, first, last time.Time, lg store.Logger) (MonthEndResult, error) {
	res := MonthEndResult{State: "Completed", Month: first.Format("2006-01")}
	ds, err := listDonations(ctx, s.DB, `donated_on BETWEEN $1 AND $2`, first, last)
	if err != nil {
		return res, err
	}
	if len(ds) == 0 {
		res.Message = fmt.Sprintf("Nothing to do: no portal donations collected for %s. Run the collection first.", first.Format("January 2006"))
		lg.Info(res.Message)
		return res, nil
	}
	changes := map[string]string{}
	byRef := map[string]storedDonation{}
	for _, d := range ds {
		label := fmt.Sprintf("%s (%s, %s)", d.Txn, d.Donor, money(d.Amount))
		switch {
		case d.LoadStatus != "loaded" && d.LoadStatus != "existed":
			res.Problems++
			lg.Warn(fmt.Sprintf("%s is not in the donation system (%s), so its date cannot be corrected.", label, d.LoadStatus))
		case d.SettledOn == nil:
			res.NoPayout++
			lg.Warn(fmt.Sprintf("%s: no payout yet, so no settlement date. Its date stays %s; it is corrected by a later month-end run once paid out.", label, day(d.DonatedOn)))
		default:
			ref := ExternalRef(d.Portal, d.Txn)
			changes[ref] = d.SettledOn.Format("2006-01-02")
			byRef[ref] = d
		}
	}
	if len(changes) > 0 {
		results, err := s.Donsys.redate(ctx, changes)
		if err != nil {
			return res, fmt.Errorf("change dates in the donation system: %w", err)
		}
		sort.Slice(results, func(i, j int) bool { return results[i].ExternalRef < results[j].ExternalRef })
		for _, r := range results {
			d := byRef[r.ExternalRef]
			label := fmt.Sprintf("%s (%s, %s)", d.Txn, d.Donor, money(d.Amount))
			switch r.Status {
			case "changed":
				res.Changed++
				lg.Info(fmt.Sprintf("%s: date changed from %s to %s, the day payout %s was settled.", label, r.From, r.To, d.PayoutID))
				_, _ = s.DB.ExecContext(ctx, `UPDATE finance.donations SET redated_to=$3, updated_at=now() WHERE portal=$1 AND txn_id=$2`, d.Portal, d.Txn, r.To)
			case "unchanged":
				res.Unchanged++
			default:
				res.Problems++
				lg.Warn(fmt.Sprintf("%s: the donation system did not change the date (%s %s).", label, r.Status, r.Reason))
			}
		}
	}
	res.Message = fmt.Sprintf("Month-end %s: %d donation date(s) corrected to the settlement date, %d already correct, %d awaiting a payout, %d problem(s).",
		first.Format("January 2006"), res.Changed, res.Unchanged, res.NoPayout, res.Problems)
	lg.Info(res.Message)
	return res, nil
}

// ---------- reconcile ----------

// ReconRow is one line of the reconciliation report.
type ReconRow struct {
	Portal         string `json:"portal"`
	Payout         string `json:"payout"`
	PaidOn         string `json:"paidOn"`
	Donations      int    `json:"donations"`
	PortalTotal    string `json:"portalTotal"`
	SystemTotal    string `json:"systemTotal"`
	SystemCheck    string `json:"systemCheck"` // matched, different, missing in system
	PayoutNet      string `json:"payoutNet"`
	BankDate       string `json:"bankDate"`
	BankAmount     string `json:"bankAmount"`
	BankCheck      string `json:"bankCheck"` // arrived, different, not in bank, awaiting payout
	Notes          string `json:"notes"`
	NeedsAttention bool   `json:"needsAttention"`
}

// ReconResult is the reply of a reconcile run.
type ReconResult struct {
	State          string     `json:"state"`
	Message        string     `json:"message"`
	Month          string     `json:"month"`
	Report         string     `json:"report,omitempty"`
	Rows           []ReconRow `json:"rows"`
	Matched        int        `json:"matched"`
	NeedsAttention int        `json:"needsAttention"`
	GeneratedAt    string     `json:"generatedAt"`
}

// Reconcile compares, per payout of the month's donations, the portal's total with the donation
// system's, and the payout's net amount with the bank statement.
func (s *Service) Reconcile(ctx context.Context, first, last time.Time, lg store.Logger) (ReconResult, error) {
	res := ReconResult{State: "Completed", Month: first.Format("2006-01"), GeneratedAt: time.Now().UTC().Format(time.RFC3339)}
	month, err := listDonations(ctx, s.DB, `donated_on BETWEEN $1 AND $2`, first, last)
	if err != nil {
		return res, err
	}
	if len(month) == 0 {
		res.Message = fmt.Sprintf("Nothing to reconcile: no portal donations collected for %s. Run the collection first.", first.Format("January 2006"))
		lg.Info(res.Message)
		return res, nil
	}

	// Group: every payout that holds a donation of the month (with all its donations), and the
	// month's donations not paid out yet, one row each.
	type group struct {
		portal, payout string
		paidOn         *time.Time
		ds             []storedDonation
	}
	var groups []*group
	seen := map[string]*group{}
	for _, d := range month {
		if d.PayoutID == "" {
			groups = append(groups, &group{portal: d.Portal, ds: []storedDonation{d}})
			continue
		}
		k := d.Portal + "/" + d.PayoutID
		if seen[k] == nil {
			all, err := listDonations(ctx, s.DB, `portal=$1 AND payout_id=$2`, d.Portal, d.PayoutID)
			if err != nil {
				return res, err
			}
			seen[k] = &group{portal: d.Portal, payout: d.PayoutID, paidOn: d.SettledOn, ds: all}
			groups = append(groups, seen[k])
		}
	}

	sort.SliceStable(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if a.portal != b.portal {
			return a.portal < b.portal
		}
		if (a.paidOn == nil) != (b.paidOn == nil) {
			return a.paidOn != nil // paid out first, then not paid out yet
		}
		return a.paidOn != nil && a.paidOn.Before(*b.paidOn)
	})
	var refs []string
	for _, g := range groups {
		for _, d := range g.ds {
			refs = append(refs, ExternalRef(d.Portal, d.Txn))
		}
	}
	held, err := s.Donsys.donationsByRef(ctx, refs)
	if err != nil {
		return res, fmt.Errorf("read the donation system: %w", err)
	}
	bankTx, err := s.Bank.statement(ctx, s.BankAccount, first, last.AddDate(0, 0, 31))
	if err != nil {
		return res, fmt.Errorf("read the bank statement: %w", err)
	}

	for _, g := range groups {
		name := g.portal
		if p := PortalByKey(g.portal); p != nil {
			name = p.Name
		}
		row := ReconRow{Portal: name, Payout: g.payout, Donations: len(g.ds)}
		var portalTotal, systemTotal int64
		var notes, missing, diffs []string
		for _, d := range g.ds {
			portalTotal += d.Amount
			h, ok := held[ExternalRef(d.Portal, d.Txn)]
			if !ok {
				missing = append(missing, fmt.Sprintf("%s (%s, %s)", d.Txn, d.Donor, money(d.Amount)))
				continue
			}
			c, _ := parseMoney(h.Amount, ".")
			systemTotal += c
			if c != d.Amount {
				diffs = append(diffs, fmt.Sprintf("%s %s: portal %s, system %s", d.Txn, d.Donor, money(d.Amount), h.Amount))
			}
		}
		row.PortalTotal, row.SystemTotal = money(portalTotal), money(systemTotal)
		switch {
		case len(missing) > 0:
			row.SystemCheck = "missing in system"
			notes = append(notes, "not in the donation system: "+strings.Join(missing, ", "))
		case portalTotal != systemTotal || len(diffs) > 0:
			row.SystemCheck = "different"
		default:
			row.SystemCheck = "matched"
		}
		if len(diffs) > 0 {
			notes = append(notes, strings.Join(diffs, "; "))
		}

		if g.payout == "" {
			row.Payout = "(not paid out)"
			row.BankCheck = "awaiting payout"
			notes = append(notes, "no payout yet")
		} else {
			if g.paidOn != nil {
				row.PaidOn = g.paidOn.Format("2006-01-02")
			}
			var net int64
			_ = s.DB.QueryRowContext(ctx, `SELECT net_cents FROM finance.payouts WHERE portal=$1 AND payout_id=$2`, g.portal, g.payout).Scan(&net)
			row.PayoutNet = money(net)
			row.BankCheck = "not in bank"
			for _, t := range bankTx {
				if containsWord(t.Description, g.payout) {
					amt, _ := parseMoney(t.Amount, ".")
					row.BankDate, row.BankAmount = t.BookingDate, t.Amount
					if amt == net {
						row.BankCheck = "arrived"
					} else {
						row.BankCheck = "different"
						notes = append(notes, fmt.Sprintf("bank received %s, payout net is %s (difference %s)", t.Amount, money(net), money(amt-net)))
					}
					break
				}
			}
			if row.BankCheck == "not in bank" {
				notes = append(notes, fmt.Sprintf("no bank deposit found for payout %s of %s", g.payout, money(net)))
			}
		}
		row.Notes = strings.Join(notes, "; ")
		row.NeedsAttention = row.SystemCheck != "matched" || (row.BankCheck != "arrived" && row.BankCheck != "awaiting payout")
		sys := fmt.Sprintf("portal %s = donation system %s", row.PortalTotal, row.SystemTotal)
		if row.SystemCheck != "matched" {
			sys = fmt.Sprintf("portal %s but donation system %s (%s)", row.PortalTotal, row.SystemTotal, row.SystemCheck)
		}
		var bank string
		switch row.BankCheck {
		case "arrived":
			bank = fmt.Sprintf("net %s arrived in the bank on %s", row.PayoutNet, row.BankDate)
		case "different":
			bank = fmt.Sprintf("the bank received %s on %s for a net payout of %s", row.BankAmount, row.BankDate, row.PayoutNet)
		case "not in bank":
			bank = fmt.Sprintf("net %s is not in the bank statement", row.PayoutNet)
		default:
			bank = "not paid out yet"
		}
		msg := fmt.Sprintf("%s %s: %s; %s.", name, row.Payout, sys, bank)
		if row.NeedsAttention {
			res.NeedsAttention++
			if len(diffs) > 0 {
				msg += " " + strings.Join(diffs, "; ") + "."
			}
			if len(missing) > 0 {
				msg += " Not in the donation system: " + strings.Join(missing, ", ") + "."
			}
			lg.Warn(msg)
		} else {
			res.Matched++
			lg.Info(msg)
		}
		res.Rows = append(res.Rows, row)
	}

	path, err := s.writeReport(res)
	if err != nil {
		return res, fmt.Errorf("write the report: %w", err)
	}
	res.Report = path
	res.Message = fmt.Sprintf("Reconciliation %s: %d payout line(s) checked, %d matched, %d need attention. Report: %s.",
		first.Format("January 2006"), len(res.Rows), res.Matched, res.NeedsAttention, filepath.Base(path))
	lg.Info(res.Message)
	return res, nil
}

func containsWord(text, word string) bool {
	for _, f := range strings.FieldsFunc(strings.ToUpper(text), func(r rune) bool { return r == ' ' || r == ',' || r == '/' }) {
		if f == strings.ToUpper(word) {
			return true
		}
	}
	return false
}

func (s *Service) writeReport(res ReconResult) (string, error) {
	dir := s.Folder("reconciliation")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	var sb strings.Builder
	w := csv.NewWriter(&sb)
	_ = w.Write([]string{"Portal", "Payout", "Paid on", "Donations", "Portal total", "Donation system total", "Portal vs system",
		"Payout net", "Bank date", "Bank amount", "Payout vs bank", "Notes"})
	for _, r := range res.Rows {
		_ = w.Write([]string{r.Portal, r.Payout, r.PaidOn, fmt.Sprint(r.Donations), r.PortalTotal, r.SystemTotal, r.SystemCheck,
			r.PayoutNet, r.BankDate, r.BankAmount, r.BankCheck, r.Notes})
	}
	w.Flush()
	path := filepath.Join(dir, "reconciliation_"+res.Month+".csv")
	if err := store.WriteFile(path, []byte(sb.String())); err != nil {
		return "", err
	}
	res.Report = path
	js, _ := json.MarshalIndent(res, "", "  ")
	return path, store.WriteFile(filepath.Join(dir, "reconciliation_"+res.Month+".json"), js)
}
