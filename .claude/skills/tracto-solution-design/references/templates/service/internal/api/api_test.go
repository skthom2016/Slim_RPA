package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for p, text := range map[string]string{filepath.Join(dir, "a.txt"): "one\ntwo\ntwo\n", filepath.Join(base, "outside.txt"): "two"} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	h := New(root)

	for _, c := range []struct {
		name, contentType, body string
		status                  int
		want                    map[string]any
	}{
		{"found", "application/json", `{"path":"a.txt","contains":"two"}`, 200, map[string]any{"found": true, "line": 2.0, "count": 2.0}},
		{"not found is not an error", "application/json; charset=utf-8", `{"path":"a.txt","contains":"x"}`, 200, map[string]any{"found": false, "line": 0.0, "count": 0.0}},
		{"missing file", "application/json", `{"path":"b.txt","contains":"x"}`, 404, nil},
		{"outside the root", "application/json", `{"path":"../outside.txt","contains":"two"}`, 403, nil},
		{"folder", "application/json", `{"path":".","contains":"two"}`, 400, nil},
		{"unknown field", "application/json", `{"path":"a.txt","contain":"two"}`, 400, nil},
		{"plain form", "text/plain", `{"path":"a.txt","contains":"two"}`, 400, nil},
	} {
		req := httptest.NewRequest(http.MethodPost, "/text/find", strings.NewReader(c.body))
		req.Header.Set("Content-Type", c.contentType)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.status {
			t.Errorf("%s: status %d, want %d: %s", c.name, rec.Code, c.status, rec.Body)
			continue
		}
		var got map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Errorf("%s: reply is not JSON: %s", c.name, rec.Body)
			continue
		}
		for k, v := range c.want {
			if got[k] != v {
				t.Errorf("%s: %s = %v, want %v", c.name, k, got[k], v)
			}
		}
		if c.want == nil && got["error"] == nil {
			t.Errorf("%s: no error in the reply: %s", c.name, rec.Body)
		}
	}
}

func TestSave(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	h := New(root)
	call := func(name, body string, status int, want string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/text/save", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != status || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %d %s, want %d with %s", name, rec.Code, rec.Body, status, want)
		}
	}
	holds := func(want string) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(dir, "a.txt"))
		if err != nil || string(got) != want {
			t.Errorf("a.txt holds %q (%v), want %q", got, err, want)
		}
		if all, _ := os.ReadDir(dir); len(all) != 1 {
			t.Errorf("a temporary file was left: %v", all)
		}
	}

	call("new", `{"path":"a.txt","text":"one"}`, 200, `"saved":true`)
	call("same again", `{"path":"a.txt","text":"one"}`, 200, `"saved":false`)
	call("different", `{"path":"a.txt","text":"two"}`, 409, "CONFLICT")
	holds("one")
	call("overwrite", `{"path":"a.txt","text":"two","overwrite":true}`, 200, `"saved":true`)
	holds("two")
	call("missing folder", `{"path":"no/a.txt","text":"x"}`, 404, "NOT_FOUND")
	call("outside the root", `{"path":"../b.txt","text":"x"}`, 403, "PATH_NOT_ALLOWED")

	// On Windows a file held open cannot be replaced, as with a workbook open in Excel.
	if runtime.GOOS == "windows" {
		open, err := os.Open(filepath.Join(dir, "a.txt"))
		if err != nil {
			t.Fatal(err)
		}
		defer open.Close()
		call("held open", `{"path":"a.txt","text":"three","overwrite":true}`, 409, "FILE_IN_USE")
		holds("two")
	}
}
