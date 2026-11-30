package sheets

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRowsPages(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls++
		if r.URL.Path != "/batch" {
			t.Errorf("path %s", r.URL.Path)
		}
		if body["startRow"] == nil {
			_, _ = w.Write([]byte(`{"rows":[{"row":2,"values":{"Invoice":"INV10001"}}],"endOfData":false,"nextStartRow":1002}`))
			return
		}
		_, _ = w.Write([]byte(`{"rows":[{"row":1002,"values":{"Invoice":"INV10002"}}],"endOfData":true,"nextStartRow":0}`))
	}))
	defer srv.Close()
	rows, err := New(srv.URL).Rows(context.Background(), Source{Path: "x.xlsx", Sheet: "Invoices"})
	if err != nil || len(rows) != 2 || rows[1].Values["Invoice"] != "INV10002" || calls != 2 {
		t.Fatalf("rows %+v err %v calls %d", rows, err, calls)
	}
}

func TestStartProcessAndStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/process/start":
			var req ProcessRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Child.ArtifactID != "invoice-docs-child" || req.Params["invoice"] != "Invoice" || req.DoneValues[1] != "Exception" {
				t.Errorf("request %+v", req)
			}
			_, _ = w.Write([]byte(`{"batchId":"b-1","state":"Running","total":2}`))
		case r.Method == http.MethodGet && r.URL.Path == "/process/b-1":
			_, _ = w.Write([]byte(`{"batchId":"b-1","state":"CompletedWithErrors","total":2,"items":[
				{"row":2,"label":"INV10001","runId":"r-1","state":"Done"},
				{"row":3,"label":"INV10099","runId":"r-2","state":"Failed","message":"step 8 failed"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, ctx := New(srv.URL), context.Background()
	id, err := c.StartProcess(ctx, ProcessRequest{
		Source: Source{Path: "x.xlsx", Sheet: "Invoices"}, Child: Child{"invoice-docs-child", "latest"},
		Params: map[string]string{"invoice": "Invoice"}, StatusColumn: "Status", DoneValues: []string{"Done", "Exception"},
	})
	if err != nil || id != "b-1" {
		t.Fatalf("start: %q %v", id, err)
	}
	st, err := c.Process(ctx, id)
	if err != nil || !st.Finished() || len(st.Items) != 2 || st.Items[1].RunID != "r-2" || st.Items[1].State != ItemFailed {
		t.Fatalf("status %+v %v", st, err)
	}
}

func TestErrorReply(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"batch already running"}`, http.StatusConflict)
	}))
	defer srv.Close()
	_, err := New(srv.URL).StartProcess(context.Background(), ProcessRequest{})
	var e *Error
	if !errors.As(err, &e) || e.Status != http.StatusConflict {
		t.Fatalf("err %v", err)
	}
	if New("http://127.0.0.1:1").Update(context.Background(), Source{}, []RowUpdate{{Row: 2}}) == nil {
		t.Error("unreachable service gave no error")
	}
}
