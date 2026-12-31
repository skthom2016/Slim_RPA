package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tracto/integration-service/internal/guard"
	"tracto/integration-service/internal/mail"
	"tracto/integration-service/internal/mailtest"
	"tracto/integration-service/internal/pg/pgtest"
	"tracto/integration-service/internal/store"
)

const graphSecret = "graph-secret-ABC123xyz"

type rig struct {
	t     *testing.T
	srv   *Server
	h     http.Handler
	root  string
	fake  *mailtest.FakeGraph
	logs  *bytes.Buffer
	sdb   *store.Store
	graph map[string]any // a ready graph account object
}

func newRig(t *testing.T) *rig {
	t.Helper()
	db, _, _ := pgtest.Integration(t)
	g, err := guard.New(filepath.Join(t.TempDir(), "root"))
	if err != nil {
		t.Fatal(err)
	}
	fake := mailtest.NewFakeGraph(t, graphSecret)
	logs := &bytes.Buffer{}
	srv := &Server{Guard: g, Store: &store.Store{DB: db}, Mail: mail.NewFactory(fake.URL+"/v1.0", fake.URL), Log: log.New(logs, "", 0)}
	return &rig{t: t, srv: srv, h: srv.Handler(), root: g.Root(), fake: fake, logs: logs, sdb: srv.Store,
		graph: map[string]any{"name": "outlook", "kind": "graph-app",
			"graph": map[string]any{"tenantId": mailtest.Tenant, "clientId": mailtest.Client, "clientSecret": graphSecret, "mailbox": mailtest.Mailbox}}}
}

// call posts a JSON body and returns the status, the raw reply and the decoded reply.
func (r *rig) call(path string, body any) (int, string, map[string]any) {
	r.t.Helper()
	var b []byte
	switch v := body.(type) {
	case string:
		b = []byte(v)
	default:
		b, _ = json.Marshal(v)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, rec.Body.String(), out
}

func (r *rig) ok(path string, body any) map[string]any {
	r.t.Helper()
	code, raw, out := r.call(path, body)
	if code != 200 {
		r.t.Fatalf("%s: %d %s", path, code, raw)
	}
	return out
}

func (r *rig) wantErr(path string, body any, status int, code string) {
	r.t.Helper()
	st, raw, out := r.call(path, body)
	e, _ := out["error"].(map[string]any)
	if st != status || e == nil || e["code"] != code || e["message"] == "" {
		r.t.Fatalf("%s: want %d %s, got %d %s", path, status, code, st, raw)
	}
}

func (r *rig) p(parts ...string) string { return filepath.Join(append([]string{r.root}, parts...)...) }

func TestHealthz(t *testing.T) {
	r := newRig(t)
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	r.wantErr("/nothing", map[string]any{}, 404, "NOT_FOUND")
}

func TestFiles_GuardAndOperations(t *testing.T) {
	r := newRig(t)
	outside := t.TempDir()

	// every file call refuses a path outside the root or using ..
	for _, path := range []string{"/files/exists", "/files/list", "/files/delete", "/files/hash"} {
		r.wantErr(path, map[string]any{"path": outside}, 403, "PATH_NOT_ALLOWED")
		r.wantErr(path, map[string]any{"path": r.root + `\..\x`}, 403, "PATH_NOT_ALLOWED")
	}
	r.wantErr("/files/mkdirs", map[string]any{"paths": []string{r.p("ok"), outside}}, 403, "PATH_NOT_ALLOWED")
	if _, err := os.Stat(r.p("ok")); err == nil {
		t.Fatal("mkdirs created a folder although another path was refused")
	}
	r.wantErr("/files/copy", map[string]any{"from": outside, "to": r.p("a")}, 403, "PATH_NOT_ALLOWED")
	r.wantErr("/files/copy", map[string]any{"from": r.p("a"), "to": outside + `\x`}, 403, "PATH_NOT_ALLOWED")
	r.wantErr("/files/move", map[string]any{"from": r.p("a"), "to": outside + `\x`}, 403, "PATH_NOT_ALLOWED")
	r.wantErr("/files/exists", map[string]any{}, 400, "INVALID_REQUEST")
	r.wantErr("/files/exists", "not json", 400, "INVALID_REQUEST")

	// dated tree: only the missing folders are created
	date := r.p("Payment Advices", "27 Nov 2026", "DEMOIN")
	var paths []string
	for _, s := range []string{"PDF_JPEG", "MailBody", "XLS", "Output"} {
		paths = append(paths, filepath.Join(date, s))
	}
	out := r.ok("/files/mkdirs", map[string]any{"paths": paths})
	created, _ := out["created"].([]any)
	if len(created) != 7 { // Payment Advices, the date, the entity and the four leaves
		t.Fatalf("created %d: %v", len(created), created)
	}
	out = r.ok("/files/mkdirs", map[string]any{"paths": append(paths, filepath.Join(date, "Output", "Exception"))})
	created, _ = out["created"].([]any)
	if len(created) != 1 || created[0] != filepath.Join(date, "Output", "Exception") {
		t.Fatalf("second mkdirs created %v", created)
	}

	// write a file, exists, hash, list
	src := r.p("src.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	ex := r.ok("/files/exists", map[string]any{"path": src})
	if ex["exists"] != true || ex["isDir"] != false || ex["size"] != float64(5) {
		t.Fatalf("exists: %v", ex)
	}
	if ex := r.ok("/files/exists", map[string]any{"path": r.p("nope.txt")}); ex["exists"] != false {
		t.Fatalf("missing: %v", ex)
	}
	if ex := r.ok("/files/exists", map[string]any{"path": date}); ex["isDir"] != true {
		t.Fatalf("dir: %v", ex)
	}
	sum := sha256.Sum256([]byte("hello"))
	if h := r.ok("/files/hash", map[string]any{"path": src}); h["sha256"] != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash: %v", h)
	}

	// copy never overwrites: it returns the name it used
	dst := filepath.Join(date, "PDF_JPEG", "advice.txt")
	if got := r.ok("/files/copy", map[string]any{"from": src, "to": dst, "overwrite": false})["to"]; got != dst {
		t.Fatalf("first copy: %v", got)
	}
	if err := os.WriteFile(src, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := r.ok("/files/copy", map[string]any{"from": src, "to": dst})["to"]
	if second != filepath.Join(date, "PDF_JPEG", "advice (2).txt") {
		t.Fatalf("second copy used %v", second)
	}
	if b, _ := os.ReadFile(dst); string(b) != "hello" {
		t.Fatalf("existing file was overwritten: %q", b)
	}
	// into a folder keeps the source name
	if got := r.ok("/files/copy", map[string]any{"from": src, "to": filepath.Join(date, "XLS")})["to"]; got != filepath.Join(date, "XLS", "src.txt") {
		t.Fatalf("copy into folder: %v", got)
	}
	// overwrite true replaces
	if got := r.ok("/files/copy", map[string]any{"from": src, "to": dst, "overwrite": true})["to"]; got != dst {
		t.Fatalf("overwrite: %v", got)
	}
	if b, _ := os.ReadFile(dst); string(b) != "changed" {
		t.Fatalf("overwrite did not replace: %q", b)
	}
	r.wantErr("/files/copy", map[string]any{"from": r.p("missing.txt"), "to": dst}, 404, "NOT_FOUND")

	// list with a pattern
	l := r.ok("/files/list", map[string]any{"path": filepath.Join(date, "PDF_JPEG"), "pattern": "*.txt"})
	entries, _ := l["entries"].([]any)
	if len(entries) != 2 {
		t.Fatalf("list: %v", l)
	}
	first := entries[0].(map[string]any)
	if first["name"] != "advice (2).txt" && first["name"] != "advice.txt" || first["isDir"] != false {
		t.Fatalf("entry: %v", first)
	}
	if l := r.ok("/files/list", map[string]any{"path": filepath.Join(date, "PDF_JPEG"), "pattern": "*.pdf"}); len(l["entries"].([]any)) != 0 {
		t.Fatalf("pattern: %v", l)
	}
	r.wantErr("/files/list", map[string]any{"path": r.p("nofolder")}, 404, "NOT_FOUND")

	// move (no overwrite either), delete
	mv := r.ok("/files/move", map[string]any{"from": src, "to": filepath.Join(date, "XLS", "src.txt")})["to"]
	if mv != filepath.Join(date, "XLS", "src (2).txt") {
		t.Fatalf("move: %v", mv)
	}
	if _, err := os.Stat(src); err == nil {
		t.Fatal("source still exists after move")
	}
	r.ok("/files/delete", map[string]any{"path": mv})
	r.wantErr("/files/delete", map[string]any{"path": mv}, 404, "NOT_FOUND")
	r.wantErr("/files/delete", map[string]any{"path": r.root}, 403, "PATH_NOT_ALLOWED")
}

func TestFiles_SymlinkOutIsRefused(t *testing.T) {
	r := newRig(t)
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("x"), 0o644)
	if err := os.Symlink(outside, r.p("link")); err != nil {
		t.Skipf("cannot create a symlink: %v", err)
	}
	r.wantErr("/files/exists", map[string]any{"path": r.p("link", "secret.txt")}, 403, "PATH_NOT_ALLOWED")
}

func TestWorkItemsOverHTTP(t *testing.T) {
	r := newRig(t)
	a := r.ok("/workitems/add", map[string]any{"queue": "padvice", "key": "alpha_1.pdf", "payload": map[string]any{"entity": "DEMOIN"}})
	if a["created"] != true || a["id"] == "" {
		t.Fatalf("add: %v", a)
	}
	if b := r.ok("/workitems/add", map[string]any{"queue": "padvice", "key": "alpha_1.pdf"}); b["created"] != false || b["id"] != a["id"] {
		t.Fatalf("duplicate add: %v", b)
	}
	r.wantErr("/workitems/add", map[string]any{"queue": "padvice"}, 400, "INVALID_REQUEST")
	c := r.ok("/workitems/claim", map[string]any{"queue": "padvice", "limit": 5})
	items := c["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["status"] != "Running" {
		t.Fatalf("claim: %v", c)
	}
	if again := r.ok("/workitems/claim", map[string]any{"queue": "padvice", "limit": 5}); len(again["items"].([]any)) != 0 {
		t.Fatalf("second claim: %v", again)
	}
	r.ok("/workitems/update", map[string]any{"id": a["id"], "status": "Failed", "reason": "no match", "attemptsDelta": 1})
	r.wantErr("/workitems/update", map[string]any{"id": a["id"], "status": "Bogus"}, 400, "INVALID_REQUEST")
	r.wantErr("/workitems/update", map[string]any{"id": "00000000-0000-0000-0000-000000000000", "status": "Done"}, 404, "NOT_FOUND")
	l := r.ok("/workitems/list", map[string]any{"queue": "padvice", "status": "Failed"})["items"].([]any)
	it := l[0].(map[string]any)
	if len(l) != 1 || it["reason"] != "no match" || it["attempts"] != float64(1) || it["key"] != "alpha_1.pdf" || it["payload"].(map[string]any)["entity"] != "DEMOIN" {
		t.Fatalf("list: %v", l)
	}
	r.ok("/mail/processed", map[string]any{"account": "gmail", "id": "<x>"})
	r.ok("/workitems/reset", map[string]any{"queue": "padvice"})
	if l := r.ok("/workitems/list", map[string]any{"queue": "padvice"})["items"].([]any); len(l) != 0 {
		t.Fatalf("after reset: %v", l)
	}
	if m, _ := r.sdb.Processed(nil2(), "gmail", []string{"<x>"}); len(m) != 0 {
		t.Fatal("reset did not clear the processed record")
	}
}

func TestMail_GraphFetchSaveProcessedSend(t *testing.T) {
	r := newRig(t)
	if got := r.ok("/mail/test", map[string]any{"account": r.graph}); got["ok"] != true {
		t.Fatal(got)
	}
	out := r.ok("/mail/fetch", map[string]any{"account": r.graph, "folder": "Inbox", "max": 100, "subjectContains": "payment advice"})
	msgs := out["messages"].([]any)
	if len(msgs) != 2 || msgs[0].(map[string]any)["id"] != "m1" {
		t.Fatalf("fetch: %v", out)
	}
	m := msgs[0].(map[string]any)
	for _, k := range []string{"id", "messageId", "from", "subject", "date", "body", "attachments"} {
		if _, ok := m[k]; !ok {
			t.Errorf("record lacks %s", k)
		}
	}

	// save the attachment of a message; a second save never overwrites
	dir := r.p("Payment Advices", "30 Nov 2026", "DEMOIN", "PDF_JPEG")
	s1 := r.ok("/mail/save", map[string]any{"account": r.graph, "id": "m1", "what": "attachments", "folder": dir})["files"].([]any)
	if len(s1) != 1 {
		t.Fatalf("save: %v", s1)
	}
	f1 := s1[0].(map[string]any)
	sum := sha256.Sum256(mailtest.PDFBytes)
	if f1["name"] != "alpha_1.pdf" || f1["original"] != "alpha_1.pdf" || f1["path"] != filepath.Join(dir, "alpha_1.pdf") ||
		f1["size"] != float64(len(mailtest.PDFBytes)) || f1["sha256"] != hex.EncodeToString(sum[:]) {
		t.Fatalf("saved file: %v", f1)
	}
	s2 := r.ok("/mail/save", map[string]any{"account": r.graph, "id": "m1", "what": "attachments", "folder": dir})["files"].([]any)
	if s2[0].(map[string]any)["name"] != "alpha_1 (2).pdf" {
		t.Fatalf("second save: %v", s2)
	}
	eml := r.ok("/mail/save", map[string]any{"account": r.graph, "id": "m1", "what": "eml", "folder": filepath.Join(r.root, "Payment Advices", "30 Nov 2026", "DEMOIN", "MailBody")})["files"].([]any)
	if b, err := os.ReadFile(eml[0].(map[string]any)["path"].(string)); err != nil || !bytes.Equal(b, mailtest.MsgPDF()) {
		t.Fatalf("eml: %v", err)
	}
	r.wantErr("/mail/save", map[string]any{"account": r.graph, "id": "m1", "what": "attachments", "folder": t.TempDir()}, 403, "PATH_NOT_ALLOWED")
	r.wantErr("/mail/save", map[string]any{"account": r.graph, "id": "m1", "what": "bad", "folder": dir}, 400, "INVALID_REQUEST")
	r.wantErr("/mail/save", map[string]any{"account": r.graph, "id": "zzz", "what": "eml", "folder": dir}, 404, "NOT_FOUND")

	// processed messages are not returned again
	r.ok("/mail/processed", map[string]any{"account": "outlook", "id": "m1"})
	out = r.ok("/mail/fetch", map[string]any{"account": r.graph, "subjectContains": "payment advice"})
	msgs = out["messages"].([]any)
	if len(msgs) != 1 || msgs[0].(map[string]any)["id"] != "m2" {
		t.Fatalf("after processed: %v", out)
	}
	// the record is per account
	other := map[string]any{"name": "other", "kind": "graph-app", "graph": r.graph["graph"]}
	if got := r.ok("/mail/fetch", map[string]any{"account": other, "subjectContains": "payment advice"})["messages"].([]any); len(got) != 2 {
		t.Fatalf("other account: %d", len(got))
	}

	// send with an attachment from the root
	att := r.p("Reports", "report.xlsx")
	_ = os.MkdirAll(filepath.Dir(att), 0o755)
	_ = os.WriteFile(att, []byte("xlsx-bytes"), 0o644)
	r.ok("/mail/send", map[string]any{"account": r.graph, "to": []string{"a@x.example"}, "cc": []string{"b@x.example"},
		"subject": "Report", "body": "Hi", "attachments": []string{att}})
	if len(r.fake.Sent) != 1 || !strings.Contains(fmt.Sprint(r.fake.Sent[0]), "report.xlsx") {
		t.Fatalf("sent: %v", r.fake.Sent)
	}
	r.wantErr("/mail/send", map[string]any{"account": r.graph, "to": []string{"a@x.example"}, "attachments": []string{filepath.Join(t.TempDir(), "x.txt")}}, 403, "PATH_NOT_ALLOWED")
	r.wantErr("/mail/send", map[string]any{"account": r.graph, "to": []string{}}, 400, "INVALID_REQUEST")
	r.fake.SendStatus = 400
	r.wantErr("/mail/send", map[string]any{"account": r.graph, "to": []string{"a@x.example"}, "subject": "s"}, 502, "MAIL_SEND_FAILED")
}

func TestMail_AuthAndReachabilityCodes(t *testing.T) {
	r := newRig(t)
	bad := map[string]any{"name": "outlook", "kind": "graph-app",
		"graph": map[string]any{"tenantId": mailtest.Tenant, "clientId": mailtest.Client, "clientSecret": "wrong-secret-123", "mailbox": mailtest.Mailbox}}
	r.wantErr("/mail/test", map[string]any{"account": bad}, 401, "AUTH_FAILED")
	r.wantErr("/mail/test", map[string]any{"account": map[string]any{"name": "x", "kind": "carrier-pigeon"}}, 400, "INVALID_REQUEST")
	r.wantErr("/mail/test", map[string]any{"account": map[string]any{"kind": "imap", "imap": map[string]any{"host": "h", "user": "u", "password": "p"}}}, 400, "INVALID_REQUEST")
	r.wantErr("/mail/test", map[string]any{"account": map[string]any{"name": "g", "kind": "imap", "imap": map[string]any{"host": "127.0.0.1", "port": freePort(t), "user": "u", "password": "pw-1234"}}}, 502, "MAIL_UNREACHABLE")
}
