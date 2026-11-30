package orch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestQueueJob(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/jobs" || body["scriptArtifactId"] != "invoice-release-main" || body["scriptVersion"] != "latest" ||
			body["businessJobId"] != "RUN-1" || body["params"].(map[string]any)["runId"] != "RUN-1" {
			t.Errorf("request %s %v", r.URL.Path, body)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"runId":"r-9","state":"QUEUED"}`))
	}))
	defer srv.Close()
	id, err := New(srv.URL).QueueJob(context.Background(), "invoice-release-main", "latest", map[string]string{"runId": "RUN-1"}, "RUN-1")
	if err != nil || id != "r-9" {
		t.Fatalf("%q %v", id, err)
	}
}

// The reply shape of GET /admin/logs/{runId} as the Orchestrator sends it for a failed browser run.
const failedLogs = `{"runId":"p","count":5,"logs":[
 {"level":"Info","stepId":"step.7","message":"[step.7] OK (129 ms)"},
 {"level":"Warning","stepId":null,"message":"[ActionExecutor] Step step.8 (browser.element.wait) failed"},
 {"level":"Error","stepId":"step.8","message":"[step.8] FAILED INTERNAL (null): No element matched any of the declared locator strategies."},
 {"level":"Error","stepId":"step.8","message":"[step.8] page at failure: url=http://localhost:5180/documents"},
 {"level":"Info","stepId":null,"message":"leaving the browser open"}]}`

func TestFailedStep(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/admin/logs/failed":
			_, _ = w.Write([]byte(failedLogs))
		case "/admin/logs/ok":
			_, _ = w.Write([]byte(`{"logs":[{"level":"Info","stepId":"step.1","message":"[step.1] OK"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(srv.URL)
	f, err := c.FailedStep(context.Background(), "failed")
	if err != nil || f.Step != 8 || f.Message != "No element matched any of the declared locator strategies." {
		t.Fatalf("%+v %v", f, err)
	}
	f, err = c.FailedStep(context.Background(), "ok")
	if err != nil || f.Step != 0 {
		t.Fatalf("ok run: %+v %v", f, err)
	}
	if _, err := c.FailedStep(context.Background(), "missing"); err == nil {
		t.Error("404 gave no error")
	}
}
