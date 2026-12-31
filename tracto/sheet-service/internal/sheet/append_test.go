package sheet

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGSheet_AppendReadsTheRowItWasGiven(t *testing.T) {
	var sent, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, ":append") {
			b, _ := io.ReadAll(r.Body)
			sent, query = string(b), r.URL.RawQuery
			_, _ = w.Write([]byte(`{"updates":{"updatedRange":"'My Sheet'!A7:B7"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"values":[["Id","Name","Status"]]}`))
	}))
	t.Cleanup(srv.Close)

	row, err := gsource(t, srv).Append(context.Background(), []map[string]string{{"Name": "Item"}})
	if err != nil || row != 7 {
		t.Fatalf("row %d, err %v", row, err)
	}
	if sent != `{"values":[[null,"Item"]]}` || !strings.Contains(query, "insertDataOption=INSERT_ROWS") {
		t.Fatalf("sent %s with %s", sent, query)
	}
}

func TestGraph_AppendWritesBelowTheUsedRange(t *testing.T) {
	f := newFakeGraph(t, [][]string{{"Id", "Name"}, {"1", "a"}})
	src := graphSrc(t, f)

	row, err := src.Append(context.Background(), []map[string]string{{"Id": "2", "Name": "b"}, {"Name": "c"}})
	if err != nil || row != 3 {
		t.Fatalf("row %d, err %v", row, err)
	}
	if f.cell(3, 1) != "2" || f.cell(3, 2) != "b" || f.cell(4, 2) != "c" || f.cell(4, 1) != "" {
		t.Fatalf("wrong cells: %v", f.grid)
	}
}
