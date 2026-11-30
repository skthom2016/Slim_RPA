package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tracto/sis-mock/internal/fusionxml"
)

//go:embed index.html
var indexHTML []byte

type apiError struct {
	status    int
	code, msg string
}

func (e *apiError) Error() string { return e.msg }

func errf(status int, code, f string, a ...any) *apiError {
	return &apiError{status, code, fmt.Sprintf(f, a...)}
}

// Server is the mock Fusion HTTP service.
type Server struct {
	cfg  Config
	db   *pgxpool.Pool
	log  *slog.Logger
	user [32]byte
	pass [32]byte
}

func newServer(cfg Config, db *pgxpool.Pool, log *slog.Logger) *Server {
	return &Server{cfg: cfg, db: db, log: log, user: sha256.Sum256([]byte(cfg.User)), pass: sha256.Sum256([]byte(cfg.Password))}
}

func (s *Server) tbl(name string) string { return s.cfg.Schema + "." + name }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) int {
	var ae *apiError
	if !errors.As(err, &ae) {
		ae = errf(500, "INTERNAL", "internal error")
	}
	writeJSON(w, ae.status, map[string]any{"error": map[string]string{"code": ae.code, "message": ae.msg}})
	return ae.status
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) { r.status = code; r.ResponseWriter.WriteHeader(code) }

func (s *Server) authorized(r *http.Request) bool {
	u, p, ok := r.BasicAuth()
	if !ok {
		return false
	}
	uh, ph := sha256.Sum256([]byte(u)), sha256.Sum256([]byte(p))
	a := subtle.ConstantTimeCompare(uh[:], s.user[:])
	b := subtle.ConstantTimeCompare(ph[:], s.pass[:])
	return a&b == 1
}

type handlerFunc func(w http.ResponseWriter, r *http.Request) error

// Handler returns the full HTTP handler with sign-in and request logging.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	h := func(f handlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if err := f(w, r); err != nil {
				st := writeErr(w, err)
				if rec, ok := w.(*statusRecorder); ok {
					rec.status = st
				}
			}
		}
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})
	mux.HandleFunc("GET /entities", h(s.handleEntities))
	mux.HandleFunc("POST /uploads", h(s.handleUpload))
	mux.HandleFunc("GET /uploads", h(s.handleListUploads))
	mux.HandleFunc("DELETE /uploads/{id}", h(s.handleDeleteUpload))
	mux.HandleFunc("POST /admin/load-scenario", h(s.handleLoadScenario))
	mux.HandleFunc("POST /admin/reset", h(s.handleReset))
	mux.HandleFunc("GET /reports/bank-statement", h(s.handleStatement))
	mux.HandleFunc("GET /reports/bank-statement-check", h(s.handleCheck))
	mux.HandleFunc("GET /reports/outstanding", h(s.handleOutstanding))
	mux.HandleFunc("GET /reports/unapplied", h(s.handleUnapplied))
	mux.HandleFunc("POST /receipts", h(s.handlePostReceipt))
	mux.HandleFunc("GET /receipts", h(s.handleListReceipts))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			writeJSON(w, 200, map[string]string{"status": "ok"})
			return
		}
		if !s.authorized(r) {
			w.Header().Set("WWW-Authenticate", `Basic realm="Mock Fusion"`)
			writeJSON(w, 401, map[string]any{"error": map[string]string{"code": "UNAUTHORIZED", "message": "sign-in required"}})
			s.log.Info("request", "method", r.Method, "path", r.URL.Path, "entity", r.URL.Query().Get("entity"), "status", 401)
			return
		}
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		mux.ServeHTTP(rec, r)
		s.log.Info("request", "method", r.Method, "path", r.URL.Path, "entity", r.URL.Query().Get("entity"), "status", rec.status)
	})
}

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

// normDate returns the yyyy-MM-dd prefix of a value, or "".
func normDate(v string) string {
	if dateRe.MatchString(v) {
		return v[:10]
	}
	return ""
}

func parseDate(name, v string) (string, error) {
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return "", errf(400, "INVALID_DATE", "%s %q must be yyyy-MM-dd", name, v)
	}
	return v, nil
}

func (s *Server) handleEntities(w http.ResponseWriter, r *http.Request) error {
	list, err := s.loadEntities()
	if err != nil {
		return errf(500, "CONFIG_UNREADABLE", "%v", err)
	}
	out := []map[string]any{}
	for _, e := range list {
		var names []string
		for _, a := range e.Accounts {
			names = append(names, a.Name)
		}
		out = append(out, map[string]any{"entity": e.Entity, "legalEntity": e.Legal, "accounts": names})
	}
	writeJSON(w, 200, map[string]any{"entities": out})
	return nil
}

// storeUpload validates and stores one report file, replacing the one of the same kind, entity and date.
func (s *Server) storeUpload(ctx context.Context, kind, entity, date, fileName string, data []byte) (map[string]any, error) {
	if !fusionxml.ValidKind(kind) {
		return nil, errf(400, "INVALID_KIND", "kind must be bank-statement, outstanding or unapplied")
	}
	if _, err := s.entity(entity); err != nil {
		return nil, err
	}
	if _, err := parseDate("date", date); err != nil {
		return nil, err
	}
	doc, err := fusionxml.Parse(data)
	if err != nil {
		return nil, errf(422, "INVALID_XML", "%v", err)
	}
	if col, n := fusionxml.MissingColumn(kind, doc.Rows); col != "" {
		return nil, errf(422, "MISSING_COLUMN", "row %d of the %s report has no column %s", n, kind, col)
	}
	ps, pe := "", ""
	if kind == fusionxml.KindStatement {
		for _, r := range doc.Rows {
			a, _ := r.Get("PERIOD_START_DATE")
			b, _ := r.Get("PERIOD_TO_DATE")
			a, b = normDate(a), normDate(b)
			if a != "" && (ps == "" || a < ps) {
				ps = a
			}
			if b != "" && (pe == "" || b > pe) {
				pe = b
			}
		}
	}
	var id int64
	var inserted bool
	err = s.db.QueryRow(ctx, `INSERT INTO `+s.tbl("uploads")+` (kind, entity, upload_date, file_name, xml, row_count, period_start, period_end)
		VALUES ($1,$2,$3::date,$4,$5,$6,NULLIF($7::text,'')::date,NULLIF($8::text,'')::date)
		ON CONFLICT (kind, entity, upload_date) DO UPDATE SET file_name=EXCLUDED.file_name, xml=EXCLUDED.xml,
		  row_count=EXCLUDED.row_count, period_start=EXCLUDED.period_start, period_end=EXCLUDED.period_end, created_at=now()
		RETURNING id, (xmax = 0)`, kind, entity, date, fileName, string(data), len(doc.Rows), ps, pe).Scan(&id, &inserted)
	if err != nil {
		s.log.Error("store upload failed", "err", err)
		return nil, errf(500, "DATABASE", "could not store the upload")
	}
	return map[string]any{"id": id, "kind": kind, "entity": entity, "date": date, "rowCount": len(doc.Rows), "replaced": !inserted}, nil
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		return errf(400, "INVALID_FORM", "the upload must be multipart form data")
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return errf(400, "FILE_REQUIRED", "the file field is required")
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return errf(400, "INVALID_FORM", "the file could not be read")
	}
	res, err := s.storeUpload(r.Context(), r.FormValue("kind"), r.FormValue("entity"), r.FormValue("date"), hdr.Filename, data)
	if err != nil {
		return err
	}
	writeJSON(w, 200, res)
	return nil
}

func (s *Server) handleListUploads(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.db.Query(r.Context(), `SELECT id, kind, entity, to_char(upload_date,'YYYY-MM-DD'), file_name, row_count,
		to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"') FROM `+s.tbl("uploads")+` ORDER BY upload_date DESC, entity, kind`)
	if err != nil {
		return errf(500, "DATABASE", "could not list uploads")
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var kind, entity, date, name, at string
		var n int
		if err := rows.Scan(&id, &kind, &entity, &date, &name, &n, &at); err != nil {
			return errf(500, "DATABASE", "could not list uploads")
		}
		out = append(out, map[string]any{"id": id, "kind": kind, "entity": entity, "date": date, "fileName": name, "rowCount": n, "createdAt": at})
	}
	writeJSON(w, 200, map[string]any{"uploads": out})
	return nil
}

func (s *Server) handleDeleteUpload(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return errf(400, "INVALID_ID", "the upload id must be a number")
	}
	tag, err := s.db.Exec(r.Context(), `DELETE FROM `+s.tbl("uploads")+` WHERE id=$1`, id)
	if err != nil {
		return errf(500, "DATABASE", "could not remove the upload")
	}
	if tag.RowsAffected() == 0 {
		return errf(404, "UPLOAD_NOT_FOUND", "upload %d does not exist", id)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
	return nil
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.db.Exec(r.Context(), `TRUNCATE `+s.tbl("receipt_applications")+`, `+s.tbl("receipts")+`, `+s.tbl("uploads")+` RESTART IDENTITY`); err != nil {
		return errf(500, "DATABASE", "could not reset")
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
	return nil
}

func (s *Server) handleLoadScenario(w http.ResponseWriter, r *http.Request) error {
	b, err := os.ReadFile(filepath.Join(s.cfg.ScenarioDir, "manifest.json"))
	if err != nil {
		return errf(404, "SCENARIO_NOT_FOUND", "no generated Fusion files found; run the demo-data gen command first")
	}
	var man struct {
		Date  string                                `json:"date"`
		Files []struct{ Kind, Entity, File string } `json:"files"`
	}
	if err := json.Unmarshal(b, &man); err != nil {
		return errf(500, "SCENARIO_INVALID", "manifest.json is not valid")
	}
	loaded := []map[string]any{}
	for _, f := range man.Files {
		data, err := os.ReadFile(filepath.Join(s.cfg.ScenarioDir, filepath.FromSlash(f.File)))
		if err != nil {
			return errf(404, "SCENARIO_NOT_FOUND", "generated file %s is missing", f.File)
		}
		res, err := s.storeUpload(r.Context(), f.Kind, f.Entity, man.Date, filepath.Base(f.File), data)
		if err != nil {
			return err
		}
		loaded = append(loaded, res)
	}
	writeJSON(w, 200, map[string]any{"loaded": len(loaded), "uploads": loaded})
	return nil
}

func writeXML(w http.ResponseWriter, params []fusionxml.Field, rows []fusionxml.Row) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(200)
	_, _ = w.Write(fusionxml.Write(params, rows))
}

func rangeParams(r *http.Request, loDefault, hiDefault string) (string, string, error) {
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	lo, hi := loDefault, hiDefault
	if from != "" {
		if _, err := parseDate("from", from); err != nil {
			return "", "", err
		}
		lo = from
	}
	if to != "" {
		if _, err := parseDate("to", to); err != nil {
			return "", "", err
		}
		hi = to
	}
	return lo, hi, nil
}

func (s *Server) loadDocs(ctx context.Context, q string, args ...any) ([]fusionxml.Doc, error) {
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, errf(500, "DATABASE", "could not read uploads")
	}
	defer rows.Close()
	var docs []fusionxml.Doc
	for rows.Next() {
		var x string
		if err := rows.Scan(&x); err != nil {
			return nil, errf(500, "DATABASE", "could not read uploads")
		}
		d, err := fusionxml.Parse([]byte(x))
		if err != nil {
			return nil, errf(500, "STORED_XML_INVALID", "a stored file cannot be read")
		}
		docs = append(docs, d)
	}
	return docs, nil
}

func (s *Server) handleStatement(w http.ResponseWriter, r *http.Request) error {
	ent, err := s.entity(r.URL.Query().Get("entity"))
	if err != nil {
		return err
	}
	lo, hi, err := rangeParams(r, "0001-01-01", "9999-12-31")
	if err != nil {
		return err
	}
	docs, err := s.loadDocs(r.Context(), `SELECT xml FROM `+s.tbl("uploads")+` WHERE kind='bank-statement' AND entity=$1 AND
		((upload_date BETWEEN $2::date AND $3::date) OR (period_start >= $2::date AND period_end <= $3::date)) ORDER BY upload_date`, ent.Entity, lo, hi)
	if err != nil {
		return err
	}
	var rows []fusionxml.Row
	for _, d := range docs {
		rows = append(rows, d.Rows...)
	}
	params := []fusionxml.Field{{Name: "P_LE_NAME", Value: ent.Legal},
		{Name: "P_START_DATE", Value: r.URL.Query().Get("from")}, {Name: "P_END_DATE", Value: r.URL.Query().Get("to")}}
	writeXML(w, params, rows)
	return nil
}

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) error {
	ent, err := s.entity(r.URL.Query().Get("entity"))
	if err != nil {
		return err
	}
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if from == "" || to == "" {
		return errf(400, "DATES_REQUIRED", "from and to are required")
	}
	if _, err := parseDate("from", from); err != nil {
		return err
	}
	if _, err := parseDate("to", to); err != nil {
		return err
	}
	docs, err := s.loadDocs(r.Context(), `SELECT xml FROM `+s.tbl("uploads")+` WHERE kind='bank-statement' AND entity=$1`, ent.Entity)
	if err != nil {
		return err
	}
	available := map[string]bool{}
	for _, d := range docs {
		for _, row := range d.Rows {
			name, _ := row.Get("BANK_ACCOUNT_NAME")
			ps, _ := row.Get("PERIOD_START_DATE")
			pe, _ := row.Get("PERIOD_TO_DATE")
			ps, pe = normDate(ps), normDate(pe)
			if ps != "" && pe != "" && ps >= from && pe <= to {
				available[name] = true
			}
		}
	}
	var rows []fusionxml.Row
	for _, a := range ent.Accounts {
		av := "N"
		if available[a.Name] {
			av = "Y"
		}
		rows = append(rows, fusionxml.Row{{Name: "LEGAL_ENTITY", Value: ent.Legal}, {Name: "BANK_ACCOUNT_NAME", Value: a.Name},
			{Name: "PERIOD_FROM_DATE", Value: from}, {Name: "PERIOD_TO_DATE", Value: to}, {Name: "AVAILABLE", Value: av}})
	}
	params := []fusionxml.Field{{Name: "P_LE_NAME", Value: ent.Legal}, {Name: "P_BANK_NAME", Value: ""},
		{Name: "P_START_DATE", Value: from}, {Name: "P_END_DATE", Value: to}}
	writeXML(w, params, rows)
	return nil
}

// latestDoc returns the newest upload of a kind and entity dated on or before the given day.
func (s *Server) latestDoc(ctx context.Context, kind, entity, day string) (*fusionxml.Doc, error) {
	docs, err := s.loadDocs(ctx, `SELECT xml FROM `+s.tbl("uploads")+` WHERE kind=$1 AND entity=$2 AND upload_date <= $3::date
		ORDER BY upload_date DESC LIMIT 1`, kind, entity, day)
	if err != nil || len(docs) == 0 {
		return nil, err
	}
	return &docs[0], nil
}

func (s *Server) handleOutstanding(w http.ResponseWriter, r *http.Request) error {
	ent, err := s.entity(r.URL.Query().Get("entity"))
	if err != nil {
		return err
	}
	asOf := r.URL.Query().Get("asOf")
	day := "9999-12-31"
	if asOf != "" {
		if day, err = parseDate("asOf", asOf); err != nil {
			return err
		}
	}
	d, err := s.latestDoc(r.Context(), fusionxml.KindOutstanding, ent.Entity, day)
	if err != nil {
		return err
	}
	var rows []fusionxml.Row
	if d != nil {
		rows = d.Rows
	}
	writeXML(w, []fusionxml.Field{{Name: "P_ORG_ID", Value: ent.OrgID}, {Name: "P_AS_OF_DATE", Value: asOf}}, rows)
	return nil
}

func (s *Server) handleUnapplied(w http.ResponseWriter, r *http.Request) error {
	ent, err := s.entity(r.URL.Query().Get("entity"))
	if err != nil {
		return err
	}
	date := r.URL.Query().Get("date")
	day := "9999-12-31"
	if date != "" {
		if day, err = parseDate("date", date); err != nil {
			return err
		}
	}
	d, err := s.latestDoc(r.Context(), fusionxml.KindUnapplied, ent.Entity, day)
	if err != nil {
		return err
	}
	var rows []fusionxml.Row
	if d != nil {
		rows = d.Rows
	}
	writeXML(w, []fusionxml.Field{{Name: "P_LEGAL_ENTITY", Value: ent.Legal}}, rows)
	return nil
}

type receiptIn struct {
	Number       string  `json:"number"`
	Date         string  `json:"date"`
	Entity       string  `json:"entity"`
	Customer     string  `json:"customer"`
	Amount       float64 `json:"amount"`
	UTR          string  `json:"utr"`
	BankAccount  string  `json:"bankAccount"`
	Applications []struct {
		Invoice string  `json:"invoice"`
		Amount  float64 `json:"amount"`
	} `json:"applications"`
}

func (s *Server) handlePostReceipt(w http.ResponseWriter, r *http.Request) error {
	var in receiptIn
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		return errf(400, "INVALID_BODY", "the body is not valid JSON")
	}
	if in.Number == "" {
		return errf(400, "NUMBER_REQUIRED", "number is required")
	}
	if in.Amount <= 0 {
		return errf(400, "INVALID_AMOUNT", "amount must be greater than zero")
	}
	if _, err := parseDate("date", in.Date); err != nil {
		return err
	}
	ent, err := s.entity(in.Entity)
	if err != nil {
		return err
	}
	open := map[string]bool{}
	d, err := s.latestDoc(r.Context(), fusionxml.KindOutstanding, ent.Entity, "9999-12-31")
	if err != nil {
		return err
	}
	if d != nil {
		for _, row := range d.Rows {
			if v, ok := row.Get("INVOICE_NUMBER"); ok {
				open[v] = true
			}
		}
	}
	tx, err := s.db.Begin(r.Context())
	if err != nil {
		return errf(500, "DATABASE", "could not store the receipt")
	}
	defer tx.Rollback(r.Context())
	var id int64
	err = tx.QueryRow(r.Context(), `INSERT INTO `+s.tbl("receipts")+` (number, receipt_date, entity, customer, amount, utr, bank_account)
		VALUES ($1,$2::date,$3,$4,$5::numeric,$6,$7) ON CONFLICT (number) DO NOTHING RETURNING id`,
		in.Number, in.Date, ent.Entity, in.Customer, fmt.Sprintf("%.2f", in.Amount), in.UTR, in.BankAccount).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 200, map[string]bool{"alreadyExists": true})
		return nil
	}
	if err != nil {
		return errf(500, "DATABASE", "could not store the receipt")
	}
	for _, a := range in.Applications {
		if _, err := tx.Exec(r.Context(), `INSERT INTO `+s.tbl("receipt_applications")+` (receipt_id, invoice, amount, unapplied) VALUES ($1,$2,$3::numeric,$4)`,
			id, a.Invoice, fmt.Sprintf("%.2f", a.Amount), !open[a.Invoice]); err != nil {
			return errf(500, "DATABASE", "could not store the receipt")
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		return errf(500, "DATABASE", "could not store the receipt")
	}
	writeJSON(w, 200, map[string]bool{"stored": true})
	return nil
}

func (s *Server) handleListReceipts(w http.ResponseWriter, r *http.Request) error {
	entity := r.URL.Query().Get("entity")
	rows, err := s.db.Query(r.Context(), `SELECT id, number, to_char(receipt_date,'YYYY-MM-DD'), entity, customer, amount::float8, utr, bank_account,
		to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"') FROM `+s.tbl("receipts")+`
		WHERE ($1::text = '' OR entity = $1::text) ORDER BY id DESC`, entity)
	if err != nil {
		return errf(500, "DATABASE", "could not list receipts")
	}
	type app struct {
		Invoice   string  `json:"invoice"`
		Amount    float64 `json:"amount"`
		Unapplied bool    `json:"unapplied"`
	}
	type rec struct {
		ID           int64   `json:"-"`
		Number       string  `json:"number"`
		Date         string  `json:"date"`
		Entity       string  `json:"entity"`
		Customer     string  `json:"customer"`
		Amount       float64 `json:"amount"`
		UTR          string  `json:"utr"`
		BankAccount  string  `json:"bankAccount"`
		CreatedAt    string  `json:"createdAt"`
		Applications []app   `json:"applications"`
	}
	list := []*rec{}
	byID := map[int64]*rec{}
	ids := []int64{}
	for rows.Next() {
		x := &rec{Applications: []app{}}
		if err := rows.Scan(&x.ID, &x.Number, &x.Date, &x.Entity, &x.Customer, &x.Amount, &x.UTR, &x.BankAccount, &x.CreatedAt); err != nil {
			rows.Close()
			return errf(500, "DATABASE", "could not list receipts")
		}
		list = append(list, x)
		byID[x.ID] = x
		ids = append(ids, x.ID)
	}
	rows.Close()
	if len(ids) > 0 {
		ar, err := s.db.Query(r.Context(), `SELECT receipt_id, invoice, amount::float8, unapplied FROM `+s.tbl("receipt_applications")+` WHERE receipt_id = ANY($1) ORDER BY id`, ids)
		if err != nil {
			return errf(500, "DATABASE", "could not list receipts")
		}
		for ar.Next() {
			var rid int64
			var a app
			if err := ar.Scan(&rid, &a.Invoice, &a.Amount, &a.Unapplied); err != nil {
				ar.Close()
				return errf(500, "DATABASE", "could not list receipts")
			}
			byID[rid].Applications = append(byID[rid].Applications, a)
		}
		ar.Close()
	}
	writeJSON(w, 200, map[string]any{"receipts": list})
	return nil
}
