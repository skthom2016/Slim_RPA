package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tracto/sis-mock/internal/demogen"
	"tracto/sis-mock/internal/envfile"
	"tracto/sis-mock/internal/fusionxml"
	"tracto/sis-mock/internal/paths"
	"tracto/sis-mock/internal/scenario"
)

type rig struct {
	t   *testing.T
	h   http.Handler
	sc  *scenario.Scenario
	out string
	s   *Server
}

func newRig(t *testing.T) *rig {
	t.Helper()
	envfile.Load()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("database settings: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Skip("database is not reachable")
	}
	rb := make([]byte, 5)
	_, _ = rand.Read(rb)
	schema := "mockfusion_t_" + hex.EncodeToString(rb)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
		pool.Close()
	})
	if err := migrate(ctx, pool, schema); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	sc, err := scenario.Load(filepath.Join(paths.Root(), "demo-data", "scenario.json"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, "config")
	out := filepath.Join(dir, "out")
	if _, err := demogen.Generate(sc, out, cfgDir); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Schema: schema, User: "tester", Password: "secret-pass", ConfigDir: cfgDir, ScenarioDir: filepath.Join(out, "fusion")}
	s := newServer(cfg, pool, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	return &rig{t: t, h: s.Handler(), sc: sc, out: out, s: s}
}

func (r *rig) do(method, path string, body []byte, ctype string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	req.SetBasicAuth("tester", "secret-pass")
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, req)
	return w
}

func (r *rig) upload(kind, entity, date string, data []byte) *httptest.ResponseRecorder {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	_ = mw.WriteField("kind", kind)
	_ = mw.WriteField("entity", entity)
	_ = mw.WriteField("date", date)
	fw, _ := mw.CreateFormFile("file", "report.xml")
	_, _ = fw.Write(data)
	_ = mw.Close()
	return r.do("POST", "/uploads", b.Bytes(), mw.FormDataContentType())
}

func (r *rig) file(entity, name string) []byte {
	b, err := os.ReadFile(filepath.Join(r.out, "fusion", entity, name))
	if err != nil {
		r.t.Fatal(err)
	}
	return b
}

func (r *rig) check(entity string) map[string]string {
	w := r.do("GET", "/reports/bank-statement-check?entity="+entity+"&from=2026-11-29&to=2026-11-29", nil, "")
	if w.Code != 200 {
		r.t.Fatalf("check: %d %s", w.Code, w.Body.String())
	}
	doc, err := fusionxml.Parse(w.Body.Bytes())
	if err != nil {
		r.t.Fatal(err)
	}
	m := map[string]string{}
	for _, row := range doc.Rows {
		n, _ := row.Get("BANK_ACCOUNT_NAME")
		a, _ := row.Get("AVAILABLE")
		m[n] = a
	}
	return m
}

func (r *rig) rows(path string) int {
	w := r.do("GET", path, nil, "")
	if w.Code != 200 {
		r.t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/xml" {
		r.t.Fatalf("%s: content type %q", path, ct)
	}
	d, err := fusionxml.Parse(w.Body.Bytes())
	if err != nil {
		r.t.Fatal(err)
	}
	return len(d.Rows)
}

func TestUnauthorized(t *testing.T) {
	r := newRig(t)
	for _, c := range []struct{ user, pass string }{{"", ""}, {"tester", "wrong"}, {"other", "secret-pass"}} {
		req := httptest.NewRequest("GET", "/uploads", nil)
		if c.user != "" {
			req.SetBasicAuth(c.user, c.pass)
		}
		w := httptest.NewRecorder()
		r.h.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Errorf("credentials %q: status %d, want 401", c.user, w.Code)
		}
	}
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, req)
	if w.Code != 401 || w.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("page without credentials: %d", w.Code)
	}
	req = httptest.NewRequest("GET", "/healthz", nil)
	w = httptest.NewRecorder()
	r.h.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Errorf("healthz: %d", w.Code)
	}
	if w := r.do("GET", "/", nil, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Load scenario data") {
		t.Errorf("page with credentials: %d", w.Code)
	}
}

func TestRoundTrip(t *testing.T) {
	r := newRig(t)
	for _, e := range r.sc.Entities {
		stmt := r.file(e.Entity, "bankstatement.xml")
		out := r.file(e.Entity, "outstanding_report.xml")
		una := r.file(e.Entity, "unapplied.xml")
		for kind, data := range map[string][]byte{"bank-statement": stmt, "outstanding": out, "unapplied": una} {
			w := r.upload(kind, e.Entity, r.sc.Date, data)
			if w.Code != 200 {
				t.Fatalf("upload %s %s: %d %s", kind, e.Entity, w.Code, w.Body.String())
			}
		}
		want := func(b []byte) int { d, _ := fusionxml.Parse(b); return len(d.Rows) }
		if n := r.rows("/reports/bank-statement?entity=" + e.Entity + "&from=2026-11-29&to=2026-11-30"); n != want(stmt) || n == 0 {
			t.Errorf("%s statement rows %d, want %d", e.Entity, n, want(stmt))
		}
		if n := r.rows("/reports/outstanding?entity=" + e.Entity + "&asOf=" + r.sc.Date); n != want(out) || n == 0 {
			t.Errorf("%s outstanding rows %d, want %d", e.Entity, n, want(out))
		}
		if n := r.rows("/reports/unapplied?entity=" + e.Entity + "&date=" + r.sc.Date); n != want(una) || n == 0 {
			t.Errorf("%s unapplied rows %d, want %d", e.Entity, n, want(una))
		}
	}
	// the downloaded outstanding report has the parameters of the real report
	w := r.do("GET", "/reports/outstanding?entity=DEMOIN&asOf=2026-11-30", nil, "")
	d, _ := fusionxml.Parse(w.Body.Bytes())
	if d.Param("P_ORG_ID") == "" || d.Param("P_AS_OF_DATE") != "2026-11-30" {
		t.Errorf("outstanding parameters missing: %+v", d.Params)
	}
}

func TestEmptyReportsAndUnknownEntity(t *testing.T) {
	r := newRig(t)
	for _, p := range []string{"/reports/bank-statement?entity=DEMOIN&from=2026-11-29&to=2026-11-29", "/reports/outstanding?entity=DEMOIN&asOf=2026-11-30", "/reports/unapplied?entity=DEMOAU&date=2026-11-30"} {
		if n := r.rows(p); n != 0 {
			t.Errorf("%s: %d rows, want 0", p, n)
		}
	}
	for _, p := range []string{"/reports/bank-statement?entity=NOPE", "/reports/bank-statement-check?entity=NOPE&from=2026-11-29&to=2026-11-29", "/reports/outstanding?entity=NOPE", "/reports/unapplied?entity=NOPE"} {
		w := r.do("GET", p, nil, "")
		if w.Code != 404 || !strings.Contains(w.Body.String(), "NOPE") {
			t.Errorf("%s: %d %s", p, w.Code, w.Body.String())
		}
	}
	if w := r.upload("bank-statement", "NOPE", "2026-11-30", []byte("<DATA_DS/>")); w.Code != 404 {
		t.Errorf("upload for unknown entity: %d", w.Code)
	}
}

func TestCheckBeforeAfterAndRemoval(t *testing.T) {
	r := newRig(t)
	for acct, v := range r.check("DEMOIN") {
		if v != "N" {
			t.Errorf("before upload %s = %s", acct, v)
		}
	}
	if len(r.check("DEMOIN")) != 2 {
		t.Fatal("expected one row per bank account (2)")
	}
	w := r.upload("bank-statement", "DEMOIN", r.sc.Date, r.file("DEMOIN", "bankstatement.xml"))
	if w.Code != 200 {
		t.Fatalf("upload: %s", w.Body.String())
	}
	var up struct{ ID int64 }
	_ = json.Unmarshal(w.Body.Bytes(), &up)
	for acct, v := range r.check("DEMOIN") {
		if v != "Y" {
			t.Errorf("after upload %s = %s", acct, v)
		}
	}
	for acct, v := range r.check("DEMOAU") {
		if v != "N" {
			t.Errorf("other entity %s = %s", acct, v)
		}
	}
	// a period outside the range stays N
	w = r.do("GET", "/reports/bank-statement-check?entity=DEMOIN&from=2026-11-20&to=2026-11-21", nil, "")
	if strings.Contains(w.Body.String(), ">Y<") {
		t.Error("a range without the statement period must be N")
	}
	if w := r.do("DELETE", "/uploads/"+itoa(up.ID), nil, ""); w.Code != 200 {
		t.Fatalf("delete: %d", w.Code)
	}
	for acct, v := range r.check("DEMOIN") {
		if v != "N" {
			t.Errorf("after removal %s = %s", acct, v)
		}
	}
	if w := r.do("DELETE", "/uploads/"+itoa(up.ID), nil, ""); w.Code != 404 {
		t.Errorf("delete again: %d", w.Code)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestPartialUploadLeavesOtherAccountN(t *testing.T) {
	r := newRig(t)
	e := r.sc.EntityByName("DEMOAU")
	acct := e.BankAccounts[0]
	row := fusionxml.Row{}
	vals := map[string]string{"STATEMENT_NUMBER": "S1", "LINE_NUMBER": "1", "VALUE_DATE": "2026-11-29", "DEPOSIT": "10.00",
		"LEGAL_ENTITY": e.LegalEntity, "BANK_ACCOUNT_NAME": acct.Name, "BANK_ACCOUNT_NUM": acct.Number,
		"PERIOD_START_DATE": "2026-11-29", "PERIOD_TO_DATE": "2026-11-29"}
	for _, c := range fusionxml.StatementColumns {
		row = append(row, fusionxml.Field{Name: c, Value: vals[c]})
	}
	if w := r.upload("bank-statement", "DEMOAU", r.sc.Date, fusionxml.Write(nil, []fusionxml.Row{row})); w.Code != 200 {
		t.Fatalf("upload: %s", w.Body.String())
	}
	got := r.check("DEMOAU")
	if got[acct.Name] != "Y" || got[e.BankAccounts[1].Name] != "N" {
		t.Errorf("partial upload gave %v", got)
	}
}

func TestBadUploadIs422(t *testing.T) {
	r := newRig(t)
	// a statement row without BANK_ACCOUNT_NAME
	bad := fusionxml.Write(nil, []fusionxml.Row{{{Name: "STATEMENT_NUMBER", Value: "S1"}, {Name: "LINE_NUMBER", Value: "1"},
		{Name: "VALUE_DATE", Value: "2026-11-29"}, {Name: "DEPOSIT", Value: "1.00"}, {Name: "LEGAL_ENTITY", Value: "x"}}})
	w := r.upload("bank-statement", "DEMOIN", r.sc.Date, bad)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "BANK_ACCOUNT_NAME") {
		t.Errorf("missing column: %d %s", w.Code, w.Body.String())
	}
	if w := r.upload("outstanding", "DEMOIN", r.sc.Date, []byte("<OTHER><G_1/></OTHER>")); w.Code != 422 {
		t.Errorf("wrong root: %d", w.Code)
	}
	if w := r.upload("outstanding", "DEMOIN", r.sc.Date, []byte("not xml at all <")); w.Code != 422 {
		t.Errorf("not xml: %d", w.Code)
	}
	if w := r.upload("nonsense", "DEMOIN", r.sc.Date, bad); w.Code != 400 {
		t.Errorf("bad kind: %d", w.Code)
	}
	if w := r.do("GET", "/uploads", nil, ""); strings.Contains(w.Body.String(), `"kind"`) {
		t.Error("a rejected upload must not be stored")
	}
	// an empty but valid report is accepted
	if w := r.upload("unapplied", "DEMOIN", r.sc.Date, []byte("<DATA_DS></DATA_DS>")); w.Code != 200 {
		t.Errorf("empty report: %d %s", w.Code, w.Body.String())
	}
}

func TestUploadReplaces(t *testing.T) {
	r := newRig(t)
	data := r.file("DEMOIN", "outstanding_report.xml")
	r.upload("outstanding", "DEMOIN", r.sc.Date, data)
	w := r.upload("outstanding", "DEMOIN", r.sc.Date, []byte("<DATA_DS></DATA_DS>"))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"replaced":true`) {
		t.Fatalf("second upload: %d %s", w.Code, w.Body.String())
	}
	var list struct{ Uploads []map[string]any }
	_ = json.Unmarshal(r.do("GET", "/uploads", nil, "").Body.Bytes(), &list)
	if len(list.Uploads) != 1 || list.Uploads[0]["rowCount"].(float64) != 0 {
		t.Errorf("uploads after replace: %v", list.Uploads)
	}
}

func TestLoadScenarioAndReset(t *testing.T) {
	r := newRig(t)
	w := r.do("POST", "/admin/load-scenario", nil, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"loaded":6`) {
		t.Fatalf("load: %d %s", w.Code, w.Body.String())
	}
	for _, v := range r.check("DEMOAU") {
		if v != "Y" {
			t.Error("scenario statements should make every account available")
		}
	}
	if w := r.do("POST", "/admin/reset", nil, ""); w.Code != 200 {
		t.Fatal("reset failed")
	}
	for _, v := range r.check("DEMOAU") {
		if v != "N" {
			t.Error("after reset every account is N")
		}
	}
}

func TestReceiptIdempotenceAndUnappliedFlag(t *testing.T) {
	r := newRig(t)
	r.upload("outstanding", "DEMOAU", r.sc.Date, r.file("DEMOAU", "outstanding_report.xml"))
	body := []byte(`{"number":"DEMOAU Receipt 30-11-2026 1","date":"2026-11-30","entity":"DEMOAU","customer":"Echo Steel","amount":640,"utr":"R261129000501","bankAccount":"DEMOAU Collections AUD","applications":[{"invoice":"INV-5001","amount":640}]}`)
	w := r.do("POST", "/receipts", body, "application/json")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"stored":true`) {
		t.Fatalf("first post: %d %s", w.Code, w.Body.String())
	}
	other := bytes.ReplaceAll(body, []byte(`"amount":640`), []byte(`"amount":1`))
	w = r.do("POST", "/receipts", other, "application/json")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"alreadyExists":true`) {
		t.Fatalf("second post: %d %s", w.Code, w.Body.String())
	}
	good := []byte(`{"number":"DEMOAU Receipt 30-11-2026 2","date":"2026-11-30","entity":"DEMOAU","customer":"Delta Pharma","amount":1200,"utr":"u","bankAccount":"b","applications":[{"invoice":"INV-4001","amount":1200}]}`)
	if w := r.do("POST", "/receipts", good, "application/json"); w.Code != 200 {
		t.Fatalf("post: %s", w.Body.String())
	}
	var list struct {
		Receipts []struct {
			Number       string
			Amount       float64
			Applications []struct {
				Invoice   string
				Unapplied bool
			}
		}
	}
	if err := json.Unmarshal(r.do("GET", "/receipts?entity=DEMOAU", nil, "").Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Receipts) != 2 {
		t.Fatalf("receipts stored: %d, want 2", len(list.Receipts))
	}
	if list.Receipts[0].Number != "DEMOAU Receipt 30-11-2026 2" {
		t.Error("newest receipt must come first")
	}
	for _, rc := range list.Receipts {
		flag := rc.Applications[0].Unapplied
		if rc.Number == "DEMOAU Receipt 30-11-2026 1" && (!flag || rc.Amount != 640) {
			t.Errorf("INV-5001 must be flagged unapplied and the first record must stay: %+v", rc)
		}
		if rc.Number == "DEMOAU Receipt 30-11-2026 2" && flag {
			t.Error("INV-4001 is open and must not be flagged")
		}
	}
	var none struct{ Receipts []any }
	_ = json.Unmarshal(r.do("GET", "/receipts?entity=DEMOIN", nil, "").Body.Bytes(), &none)
	if len(none.Receipts) != 0 {
		t.Error("entity filter failed")
	}
	if w := r.do("POST", "/receipts", []byte(`{"number":"x","date":"2026-11-30","entity":"NOPE","amount":1}`), "application/json"); w.Code != 404 {
		t.Errorf("receipt for unknown entity: %d", w.Code)
	}
}
