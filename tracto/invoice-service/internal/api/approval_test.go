package api

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tracto/invoice-service/internal/engine"
	"tracto/invoice-service/internal/orch"
	"tracto/invoice-service/internal/pg/pgtest"
	"tracto/invoice-service/internal/store"
)

type fakeOrch struct{ queued []string }

func (f *fakeOrch) QueueJob(_ context.Context, artifact, _ string, p map[string]string, _ string) (string, error) {
	f.queued = append(f.queued, artifact+":"+p["runId"])
	return "job-1", nil
}

func (f *fakeOrch) FailedStep(context.Context, string) (orch.Failure, error) {
	return orch.Failure{}, nil
}

func (f *fakeOrch) RunSteps(context.Context, string) ([]orch.Step, error) {
	return nil, nil
}

// approvalRig: a run awaiting approval with two packages and one exception.
func approvalRig(t *testing.T) (*Server, *fakeOrch, string) {
	t.Helper()
	db, _, _ := pgtest.Invoicing(t)
	st := store.New(db)
	ctx := context.Background()
	dir := t.TempDir()
	run := store.Run{ID: "RUN-1", RunFolder: dir, WorkFolder: dir, StartedAt: time.Now(), Phase: engine.PhaseAwaitingApproval,
		State: store.StateAwaitingApproval, Summary: map[string]any{"matched": 2, "missingPackage": 1, "unmatched": 0}}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	for i, n := range []string{"INV10001", "INV10002"} {
		pdfPath := filepath.Join(dir, n+".pdf")
		_ = os.WriteFile(pdfPath, []byte("%PDF-1.4 "+n), 0o644)
		if err := st.SaveInvoice(ctx, store.Invoice{RunID: "RUN-1", Invoice: n, CompanyCode: "1000", CustomerCode: "C001",
			Client: "Astqeria Logixtics", SheetRow: i + 2, Status: engine.StatusAwaitingReview, MergedPath: pdfPath,
			PageCount: 6, SizeBytes: 48000}); err != nil {
			t.Fatal(err)
		}
	}
	_ = st.SaveInvoice(ctx, store.Invoice{RunID: "RUN-1", Invoice: "INV10099", SheetRow: 4, Status: engine.StatusException,
		FailedActivity: "Find invoice", Error: "Invoice not found in the billing portal"})
	_ = st.AddException(ctx, store.Exception{RunID: "RUN-1", Invoice: "INV10099", Activity: "Find invoice",
		Error: "Invoice not found in the billing portal", At: time.Now()})
	fo := &fakeOrch{}
	eng := &engine.Engine{Store: st, Orch: fo, Log: log.New(io.Discard, "", 0)}
	return New(&Server{Engine: eng}), fo, dir
}

func form(h http.Handler, path string, v url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestApprovalPageAndSubmit(t *testing.T) {
	srv, fo, _ := approvalRig(t)
	body := get(srv, "/runs/RUN-1/approval").Body.String()
	for _, want := range []string{"Invoice packages for review", "<td>INV10001</td>", `href="/runs/RUN-1/packages/INV10002.pdf"`,
		`aria-label="Approve INV10001"`, `aria-label="Reject INV10002"`, "Submit decisions", "Invoice not found in the billing portal",
		"Matched<b>2</b>", "47 KB"} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	rec := form(srv, "/runs/RUN-1/approval", url.Values{"INV10001": {"Approved"}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Choose Approve or Reject for every package") ||
		!strings.Contains(rec.Body.String(), `value="Approved" aria-label="Approve INV10001" checked`) {
		t.Errorf("partial submit: %d", rec.Code)
	}

	rec = form(srv, "/runs/RUN-1/approval", url.Values{"INV10001": {"Approved"}, "INV10002": {"Rejected"}})
	if rec.Code != http.StatusSeeOther || len(fo.queued) != 1 || fo.queued[0] != "invoice-release-main:RUN-1" {
		t.Fatalf("submit: %d, queued %v", rec.Code, fo.queued)
	}
	after := get(srv, "/runs/RUN-1/approval").Body.String()
	if !strings.Contains(after, "Submitted at") || strings.Contains(after, "Submit decisions") || !strings.Contains(after, `class="rejected">Rejected`) {
		t.Error("page after submit is not read-only")
	}
	if rec := form(srv, "/runs/RUN-1/approval", url.Values{"INV10001": {"Approved"}, "INV10002": {"Approved"}}); rec.Code != http.StatusConflict {
		t.Errorf("second submit: %d", rec.Code)
	}
}

func TestApprovalJSONAndFiles(t *testing.T) {
	srv, _, _ := approvalRig(t)
	req := httptest.NewRequest(http.MethodPost, "/runs/RUN-1/approval", strings.NewReader(`{"decisions":{"INV10001":"Approved"}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var e struct {
		Error struct{ Code string } `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	if rec.Code != http.StatusBadRequest || e.Error.Code != "DECISION_MISSING" {
		t.Errorf("json partial: %d %s", rec.Code, rec.Body)
	}

	pdfRec := get(srv, "/runs/RUN-1/packages/INV10001.pdf")
	if pdfRec.Code != http.StatusOK || pdfRec.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(pdfRec.Body.String(), "%PDF") {
		t.Errorf("package: %d %q", pdfRec.Code, pdfRec.Header().Get("Content-Type"))
	}
	for _, p := range []string{"/runs/RUN-1/packages/INV10099.pdf", "/runs/RUN-1/packages/INV10001.txt", "/runs/RUN-1/exception-report", "/runs/NOPE/approval"} {
		if rec := get(srv, p); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}
