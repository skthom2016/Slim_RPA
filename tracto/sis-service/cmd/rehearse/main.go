// Command rehearse runs the whole mock demo scenario end to end on test ports and compares the
// outcome with the expected results of the scenario. It starts (with go run) the integration service,
// mock Fusion and the SIS service, serves the scenario mails from local IMAP servers, captures the
// report mails with a local SMTP server, and stops everything afterwards.
//
//	go run ./cmd/rehearse            (from tracto/sis-service)
//
// It reads and writes no real mailbox and leaves no state: it uses a scratch folder and scratch
// database schemas, which it removes at the end.
package main

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"tracto/sis-service/internal/envfile"
	"tracto/sis-service/internal/mapping"
	"tracto/sis-service/internal/xl"
)

type result struct {
	name   string
	ok     bool
	detail string
}

var results []result

func expect(name string, ok bool, format string, a ...any) {
	results = append(results, result{name, ok, fmt.Sprintf(format, a...)})
}

type scenario struct {
	Date     string `json:"date"`
	Entities []struct {
		Entity, Mailbox, Layout string
	} `json:"entities"`
	Mails []struct {
		ID         int     `json:"id"`
		Entity     string  `json:"entity"`
		Mailbox    string  `json:"mailbox"`
		From       string  `json:"from"`
		Subject    string  `json:"subject"`
		Body       string  `json:"body"`
		Attachment string  `json:"attachment"`
		Total      float64 `json:"total"`
	} `json:"mails"`
}

type expected struct {
	Mails []struct {
		ID                 int      `json:"id"`
		Entity             string   `json:"entity"`
		Outcome            string   `json:"outcome"`
		Filed              string   `json:"filed"`
		ReceiptCreated     bool     `json:"receiptCreated"`
		InvoicesApplied    []string `json:"invoicesApplied"`
		InvoicesNotApplied []string `json:"invoicesNotApplied"`
		AliasMissing       bool     `json:"aliasMissing"`
	} `json:"mails"`
	Deposits []map[string]any `json:"deposits"`
}

func main() {
	keep := flag.Bool("keep", false, "keep the scratch folder and the service logs")
	only := flag.String("until", "", "stop after this step: dispatch, padvice, bankcheck, carun")
	flag.Parse()

	tracto, err := findTracto()
	must(err)
	_, _ = envfile.Load(filepath.Join(tracto, "sis-service", ".env"))
	_, _ = envfile.Load(filepath.Join(tracto, "sheet-service", ".env")) // TRACTO_SECRET_KEY for the sheet service
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		fatal("DATABASE_URL is not set (tracto/sis-service/.env)")
	}

	var sc scenario
	var ex expected
	loadJSON(filepath.Join(tracto, "sis-mock", "demo-data", "scenario.json"), &sc)
	loadJSON(filepath.Join(tracto, "sis-mock", "demo-data", "out", "expected.json"), &ex)

	tmp, err := os.MkdirTemp("", "sis-rehearse-")
	must(err)
	suffix := fmt.Sprintf("%x", rand.Uint32())
	schemas := []string{"rehearse_int_" + suffix, "rehearse_fus_" + suffix, "rehearse_sis_" + suffix, "rehearse_sheet_" + suffix}
	var procs []*exec.Cmd
	defer func() {
		for _, p := range procs {
			_ = exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprint(p.Process.Pid)).Run()
			_, _ = p.Process.Wait()
		}
		dropSchemas(dbURL, schemas)
		if *keep {
			fmt.Println("kept:", tmp)
		} else {
			_ = os.RemoveAll(tmp)
		}
	}()

	// ---- start the services with go run (no built executable) on test ports ----
	const intPort, fusPort, sisPort, sheetPort = 5198, 5197, 5199, 5196
	runRoot := filepath.Join(tmp, "run")
	fusUser, fusPass := "rehearse", "r-"+hex.EncodeToString([]byte(suffix))
	cfgDir := filepath.Join(tracto, "sis-mock", "config")
	outDir := filepath.Join(tracto, "sis-mock", "demo-data", "out")

	start := func(name, dir, pkg string, env ...string) {
		cmd := exec.Command("go", "run", pkg)
		cmd.Dir = filepath.Join(tracto, dir)
		cmd.Env = append(os.Environ(), env...)
		logf, _ := os.Create(filepath.Join(tmp, name+".log"))
		cmd.Stdout, cmd.Stderr = logf, logf
		must(cmd.Start())
		procs = append(procs, cmd)
	}
	start("sheet", "sheet-service", ".", "SHEET_SERVICE_PORT="+fmt.Sprint(sheetPort), "DATABASE_URL="+dbURL, "SHEET_SERVICE_SCHEMA="+schemas[3])
	start("integration", "integration-service", ".", "INTEGRATION_PORT="+fmt.Sprint(intPort), "DATABASE_URL="+dbURL, "INTEGRATION_SCHEMA="+schemas[0],
		"SIS_DEMO_ROOT="+runRoot, "SIS_TIMEZONE=Asia/Kolkata")
	start("mockfusion", "sis-mock", "./mock-fusion", "MOCK_FUSION_PORT="+fmt.Sprint(fusPort), "DATABASE_URL="+dbURL, "MOCK_FUSION_SCHEMA="+schemas[1],
		"FUSION_USER="+fusUser, "FUSION_PASSWORD="+fusPass, "MOCK_FUSION_CONFIG_DIR="+cfgDir, "MOCK_FUSION_SCENARIO_DIR="+filepath.Join(outDir, "fusion"))
	start("sis", "sis-service", ".", "SIS_PORT="+fmt.Sprint(sisPort), "DATABASE_URL="+dbURL, "SIS_SCHEMA="+schemas[2], "SIS_DEMO_ROOT="+runRoot,
		"SIS_CONFIG_DIR="+cfgDir, "SIS_SCENARIO="+filepath.Join(tracto, "sis-mock", "demo-data", "scenario.json"), "SIS_DEMO_OUT="+outDir,
		"INTEGRATION_URL=http://127.0.0.1:"+fmt.Sprint(intPort), "SHEET_SERVICE_URL=http://127.0.0.1:"+fmt.Sprint(sheetPort), "MOCK_FUSION_URL=http://127.0.0.1:"+fmt.Sprint(fusPort),
		"EXTRACTION_MODE=stub", "BANKCHECK_RETRY_SECONDS=2", "SIS_TIMEZONE=Asia/Kolkata")
	waitHealth(fmt.Sprintf("http://127.0.0.1:%d/health", sheetPort), 240*time.Second)
	for _, p := range []int{intPort, fusPort, sisPort} {
		waitHealth(fmt.Sprintf("http://127.0.0.1:%d/healthz", p), 240*time.Second)
	}

	// ---- local mail servers: one IMAP server holding both mailboxes, one SMTP capture ----
	imapPort := startIMAP(sc, outDir)
	smtp := startSMTP()
	srv := func(user string) map[string]any {
		return map[string]any{"user": user, "password": "local-test", "host": "127.0.0.1", "port": imapPort,
			"smtpHost": "127.0.0.1", "smtpPort": smtp.port, "tls": "none", "smtpTls": "none"}
	}
	credentials := map[string]any{
		"gmail":   map[string]any{"server": srv("gmail-user")},
		"outlook": map[string]any{"server": srv("outlook-user")},
		"fusion":  map[string]any{"user": fusUser, "password": fusPass},
	}
	sis := "http://127.0.0.1:" + fmt.Sprint(sisPort)
	fus := "http://127.0.0.1:" + fmt.Sprint(fusPort)
	start1 := func(path string) string {
		var out struct {
			BatchID string `json:"batchId"`
		}
		status := postJSON(sis+path, map[string]any{"date": sc.Date, "credentials": credentials}, &out)
		if status != 202 {
			fatal("%s answered %d", path, status)
		}
		return out.BatchID
	}
	stopAfter := func(step string) bool { return *only != "" && *only == step }

	// ================= flow 2: mail dispatch =================
	b := waitBatch(sis, start1("/maildispatch/start"), 90*time.Second, nil)
	pdfs := 0
	for _, m := range ex.Mails {
		if m.Filed == "pdf" {
			pdfs++
		}
	}
	expect("dispatch: batch finished with no failed item", b.Status == "Done", "status %s %v", b.Status, b.Result)
	expect("dispatch: every expected PDF filed", num(b.Result["pdfsFiled"]) == pdfs, "filed %v, want %d", b.Result["pdfsFiled"], pdfs)
	expect("dispatch: one duplicate recognised", num(b.Result["duplicates"]) == 1, "duplicates %v", b.Result["duplicates"])
	expect("dispatch: one mail without attachment saved", num(b.Result["noAttachment"]) == 1, "noAttachment %v", b.Result["noAttachment"])
	expect("dispatch: report mail sent", b.Result["reportMailSent"] == true, "%v", b.Result["reportMailError"])
	for _, e := range sc.Entities {
		dir := filepath.Join(runRoot, "Payment Advices", folder(sc.Date), e.Entity)
		n := count(filepath.Join(dir, "PDF_JPEG"), ".pdf")
		want := 0
		for _, m := range ex.Mails {
			if m.Entity == e.Entity && m.Filed == "pdf" {
				want++
			}
		}
		expect("dispatch: "+e.Entity+" PDF_JPEG holds the filed PDFs", n == want, "%d files, want %d", n, want)
	}
	expect("dispatch: Zulu Hospitality (no alias) filed as Others", anyFile(filepath.Join(runRoot, "Payment Advices", folder(sc.Date), "DEMOAU", "PDF_JPEG"), "Others_"), "no Others_ file")
	b2 := waitBatch(sis, start1("/maildispatch/start"), 60*time.Second, nil)
	expect("dispatch: a rerun reads and files nothing again", num(b2.Result["mailsRead"]) == 0 && num(b2.Result["pdfsFiled"]) == 0, "read %v filed %v", b2.Result["mailsRead"], b2.Result["pdfsFiled"])
	if stopAfter("dispatch") {
		finish(smtp)
		return
	}

	// ================= flow 4: PDF extraction =================
	b = waitBatch(sis, start1("/padvice/start"), 120*time.Second, nil)
	expect("padvice: batch finished with no failed document", b.Status == "Done", "status %s %v", b.Status, b.Result)
	expect("padvice: every document done", num(b.Result["documentsDone"]) == pdfs && num(b.Result["documentsFailed"]) == 0, "done %v failed %v", b.Result["documentsDone"], b.Result["documentsFailed"])
	for _, e := range sc.Entities {
		hand := filepath.Join(runRoot, "ExtractedPaymentAdvices", "PDF_JPEG", "ML_ExtractedFiles", folder(sc.Date), e.Entity, "Extracted payment advices.xlsx")
		headers, rows, err := xl.ReadFirst(hand, "")
		want := 0
		for _, m := range ex.Mails {
			if m.Entity == e.Entity && m.Filed == "pdf" {
				want++
			}
		}
		expect("padvice: "+e.Entity+" hand-off workbook has the layout's columns", err == nil && strings.Join(headers, "|") == strings.Join(mapping.Headers(e.Layout), "|"), "err=%v columns=%d", err, len(headers))
		files := map[string]bool{}
		for _, r := range rows {
			files[r["File name"]] = true
		}
		expect("padvice: "+e.Entity+" one advice per filed PDF", len(files) == want, "%d advices, want %d", len(files), want)
	}
	if stopAfter("padvice") {
		finish(smtp)
		return
	}

	// ================= flow 1: bank check, with the upload while it retries =================
	id := start1("/bankcheck/start")
	held := waitBatch(sis, id, 30*time.Second, func(x *batch) bool { return x.hasStatus("Held") })
	expect("bankcheck: before the upload the statements are reported unavailable", held.hasStatus("Held"), "items %v", held.statuses())
	status := postJSONAuth(fus+"/admin/load-scenario", fusUser, fusPass, nil, nil)
	expect("bankcheck: scenario files uploaded to mock Fusion", status/100 == 2, "status %d", status)
	b = waitBatch(sis, id, 90*time.Second, nil)
	expect("bankcheck: after the upload every entity is available and downloaded", b.Status == "Done", "status %s items %v", b.Status, b.statuses())
	for _, e := range sc.Entities {
		p := filepath.Join(runRoot, "Bank Statement", folder(sc.Date), e.Entity, "bank_statements_downloaded.xlsx")
		_, rows, err := xl.ReadFirst(p, "")
		expect("bankcheck: "+e.Entity+" statement converted to a workbook", err == nil && len(rows) > 0, "err=%v rows=%d", err, len(rows))
	}
	expect("bankcheck: an unavailable mail and an available mail were sent", smtp.has("not available") && smtp.has("now available"), "mails %v", smtp.subjects())
	if stopAfter("bankcheck") {
		finish(smtp)
		return
	}

	// ================= flow 5: collection accounting run =================
	b = waitBatch(sis, start1("/carun/start"), 120*time.Second, nil)
	expect("carun: run completed", b.Status == "Done", "status %s %v", b.Status, b.Result)
	wantReceipts, wantNotAllocated, wantNotApplied := 0, 0, 0
	for _, m := range ex.Mails {
		if m.ReceiptCreated {
			wantReceipts++
		}
		wantNotApplied += len(m.InvoicesNotApplied)
		if m.Filed == "pdf" && m.Outcome != "matched" && m.Outcome != "matched-invoice-not-open" && m.Outcome != "matched-alias-missing" && m.Outcome != "duplicate" {
			wantNotAllocated++
		}
	}
	// A deposit matched to two advices is one receipt: count receipts by deposit.
	deps := map[string]bool{}
	for _, d := range ex.Deposits {
		if m, ok := d["mails"].([]any); ok && len(m) > 0 {
			deps[fmt.Sprint(d["entity"], d["index"], d["amount"])] = true
		}
	}
	rc := getReceipts(fus, fusUser, fusPass)
	expect("carun: receipts posted to mock Fusion", len(rc) == num(b.Result["receiptsCreated"]) && len(rc) > 0, "mock holds %d, run says %v", len(rc), b.Result["receiptsCreated"])
	expect("carun: advices not allocated match the scenario", num(b.Result["advicesNotAllocated"]) == wantNotAllocated, "got %v, want %d", b.Result["advicesNotAllocated"], wantNotAllocated)
	expect("carun: invoices not applied match the scenario", num(b.Result["invoicesNotApplied"]) == wantNotApplied, "got %v, want %d", b.Result["invoicesNotApplied"], wantNotApplied)
	expect("carun: deposits without an advice reported", num(b.Result["depositsWithoutAdvice"]) >= 1, "got %v", b.Result["depositsWithoutAdvice"])
	for _, e := range sc.Entities {
		p := filepath.Join(runRoot, "Reports", folder(sc.Date), e.Entity, "FinalReconcilReport.xlsx")
		_, err := os.Stat(p)
		expect("carun: "+e.Entity+" reconciliation report written", err == nil, "%v", err)
	}
	b = waitBatch(sis, start1("/carun/start"), 120*time.Second, nil)
	rc2 := getReceipts(fus, fusUser, fusPass)
	expect("carun: a second run posts no receipt twice", len(rc2) == len(rc), "%d then %d", len(rc), len(rc2))
	expect("carun: result mail sent", smtp.has("collection accounting run"), "mails %v", smtp.subjects())

	finish(smtp)
}

func finish(smtp *smtpCapture) {
	failed := 0
	for _, r := range results {
		mark := "PASS"
		if !r.ok {
			mark = "FAIL"
			failed++
		}
		fmt.Printf("%s  %s", mark, r.name)
		if !r.ok {
			fmt.Printf("  (%s)", r.detail)
		}
		fmt.Println()
	}
	fmt.Printf("\n%d checks, %d failed\n", len(results), failed)
	if failed > 0 {
		defer os.Exit(1)
	}
}

// ---------------------------------------------------------------- helpers

type batch struct {
	ID     string         `json:"id"`
	Status string         `json:"status"`
	Result map[string]any `json:"result"`
	Items  []struct {
		Key    string `json:"key"`
		Status string `json:"status"`
		Reason string `json:"reason"`
	} `json:"items"`
}

func (b *batch) hasStatus(s string) bool {
	for _, i := range b.Items {
		if i.Status == s {
			return true
		}
	}
	return false
}

func (b *batch) statuses() []string {
	var out []string
	for _, i := range b.Items {
		out = append(out, i.Key+"="+i.Status)
	}
	return out
}

// waitBatch polls until the batch ends or, when stop is given, until stop is true.
func waitBatch(sis, id string, limit time.Duration, stop func(*batch) bool) *batch {
	deadline := time.Now().Add(limit)
	var b batch
	for time.Now().Before(deadline) {
		resp, err := http.Get(sis + "/batches/" + id)
		if err == nil {
			data, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			b = batch{}
			_ = json.Unmarshal(data, &b)
			if stop != nil && stop(&b) {
				return &b
			}
			if stop == nil && b.Status != "" && b.Status != "Running" {
				return &b
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return &b
}

func postJSON(url string, body, out any) int { return postJSONAuth(url, "", "", body, out) }

func postJSONAuth(url, user, pass string, body, out any) int {
	var r io.Reader = http.NoBody
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(http.MethodPost, url, r)
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fatal("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if out != nil {
		_ = json.Unmarshal(data, out)
	}
	return resp.StatusCode
}

func getReceipts(fus, user, pass string) []map[string]any {
	req, _ := http.NewRequest(http.MethodGet, fus+"/receipts", nil)
	req.SetBasicAuth(user, pass)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var wrapped struct {
		Receipts []map[string]any `json:"receipts"`
	}
	if json.Unmarshal(data, &wrapped) == nil && wrapped.Receipts != nil {
		return wrapped.Receipts
	}
	var list []map[string]any
	_ = json.Unmarshal(data, &list)
	return list
}

func waitHealth(url string, limit time.Duration) {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if resp, err := http.Get(url); err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	fatal("%s did not become healthy", url)
}

func num(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	}
	return -1
}

func folder(date string) string {
	t, _ := time.Parse("2006-01-02", date)
	return t.Format("02 Jan 2006")
}

func count(dir, ext string) int {
	n := 0
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ext) {
			n++
		}
	}
	return n
}

func anyFile(dir, prefix string) bool {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			return true
		}
	}
	return false
}

func findTracto() (string, error) {
	wd, _ := os.Getwd()
	for d := wd; d != filepath.Dir(d); d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "sis-service", "go.mod")); err == nil {
			return d, nil
		}
	}
	return "", fmt.Errorf("run this from tracto/sis-service")
}

func loadJSON(path string, v any) {
	b, err := os.ReadFile(path)
	if err != nil {
		fatal("%s: %v (run the demo data generator first: go run ./demo-data/cmd/gen in tracto/sis-mock)", path, err)
	}
	must(json.Unmarshal(b, v))
}

func must(err error) {
	if err != nil {
		fatal("%v", err)
	}
}

func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
	os.Exit(2)
}

func dropSchemas(url string, schemas []string) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return
	}
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	for _, s := range schemas {
		_, _ = db.Exec(`DROP SCHEMA IF EXISTS ` + s + ` CASCADE`)
	}
	var _ *sql.DB = db
}

// ---------------------------------------------------------------- local IMAP

func startIMAP(sc scenario, outDir string) int {
	mem := imapmemserver.New()
	users := map[string]*imapmemserver.User{}
	for _, name := range []string{"gmail", "outlook"} {
		u := imapmemserver.NewUser(name+"-user", "local-test")
		must(u.Create("INBOX", nil))
		mem.AddUser(u)
		users[name] = u
	}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		InsecureAuth: true,
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	go srv.Serve(ln)
	for _, name := range []string{"gmail", "outlook"} {
		c, err := imapclient.DialInsecure(ln.Addr().String(), nil)
		must(err)
		must(c.Login(name+"-user", "local-test").Wait())
		for _, m := range sc.Mails {
			if m.Mailbox != name {
				continue
			}
			msg := buildMessage(m.ID, m.From, name+"@example.test", m.Subject, m.Body, m.Attachment, outDir, name)
			cmd := c.Append("INBOX", int64(len(msg)), &imap.AppendOptions{Time: time.Now()})
			_, err := cmd.Write(msg)
			must(err)
			must(cmd.Close())
			_, err = cmd.Wait()
			must(err)
		}
		_ = c.Logout().Wait()
		c.Close()
	}
	return ln.Addr().(*net.TCPAddr).Port
}

func buildMessage(id int, from, to, subject, body, attachment, outDir, mailbox string) []byte {
	if from == "" {
		from = "sender@example.test"
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "Message-ID: <rehearse-%d@example.test>\r\nFrom: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\n",
		id, from, to, mime.QEncoding.Encode("utf-8", subject), time.Now().Add(time.Duration(id)*time.Second).Format(time.RFC1123Z))
	if attachment == "" {
		fmt.Fprintf(&b, "Content-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n", body)
		return b.Bytes()
	}
	files, _ := filepath.Glob(filepath.Join(outDir, "mails", mailbox, "*"+attachment))
	var data []byte
	for _, f := range files {
		if strings.HasPrefix(filepath.Base(f), fmt.Sprintf("%d_", id)) {
			data, _ = os.ReadFile(f)
		}
	}
	if data == nil && len(files) > 0 {
		data, _ = os.ReadFile(files[0])
	}
	enc := base64.StdEncoding.EncodeToString(data)
	var wrapped strings.Builder
	for len(enc) > 76 {
		wrapped.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	wrapped.WriteString(enc)
	fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=\"BND\"\r\n\r\n--BND\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n--BND\r\n", body)
	fmt.Fprintf(&b, "Content-Type: application/pdf; name=\"%s\"\r\nContent-Disposition: attachment; filename=\"%s\"\r\nContent-Transfer-Encoding: base64\r\n\r\n%s\r\n--BND--\r\n", attachment, attachment, wrapped.String())
	return b.Bytes()
}

// ---------------------------------------------------------------- local SMTP capture

type smtpCapture struct {
	port int
	mu   sync.Mutex
	subj []string
}

func (s *smtpCapture) has(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.subj {
		if strings.Contains(strings.ToLower(x), strings.ToLower(text)) {
			return true
		}
	}
	return false
}

func (s *smtpCapture) subjects() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.subj...)
}

func startSMTP() *smtpCapture {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	s := &smtpCapture{port: ln.Addr().(*net.TCPAddr).Port}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

func (s *smtpCapture) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	w := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
	w("220 localhost ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"):
			w("250-localhost")
			w("250 AUTH PLAIN")
		case strings.HasPrefix(cmd, "HELO"), strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "RCPT"), cmd == "RSET", cmd == "NOOP":
			w("250 OK")
		case strings.HasPrefix(cmd, "AUTH"):
			w("235 OK")
		case cmd == "DATA":
			w("354 go ahead")
			var data strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				data.WriteString(l)
			}
			subject := ""
			for _, h := range strings.Split(data.String(), "\r\n") {
				if h == "" {
					break
				}
				if strings.HasPrefix(strings.ToLower(h), "subject:") {
					subject = strings.TrimSpace(h[8:])
				}
			}
			if dec, err := new(mime.WordDecoder).DecodeHeader(subject); err == nil {
				subject = dec
			}
			s.mu.Lock()
			s.subj = append(s.subj, subject)
			s.mu.Unlock()
			w("250 queued")
		case cmd == "QUIT":
			w("221 bye")
			return
		default:
			w("250 OK")
		}
	}
}

var _ = context.Background
