// Package sheetsvc is the client of the sheet service. The configuration workbooks a person edits are
// read through it.
package sheetsvc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"tracto/sis-service/internal/xl"
)

// Client calls the sheet service.
type Client struct {
	Base string
	HTTP *http.Client
}

// New returns a client for base.
func New(base string) *Client {
	return &Client{Base: base, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

// batchSize is how many rows one call asks for (the service caps a batch at 5000).
const batchSize = 1000

// ReadAll reads every data row of a sheet of a workbook, keyed by the header names.
func (c *Client) ReadAll(ctx context.Context, path, sheet string) ([]xl.Row, error) {
	var out []xl.Row
	start := 0
	for {
		body := map[string]any{"source": map[string]any{"path": path, "sheet": sheet}}
		if start > 0 {
			body["startRow"], body["endRow"] = start, start+batchSize-1
		} else {
			body["endRow"] = batchSize + 1
		}
		b, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/batch", bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, fmt.Errorf("SHEET_SERVICE_UNREACHABLE: the sheet service is not reachable")
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			return nil, fmt.Errorf("SHEET_SERVICE_HTTP_%d: could not read sheet %q: %s", resp.StatusCode, sheet, short(data))
		}
		var r struct {
			Rows []struct {
				Values map[string]string `json:"values"`
			} `json:"rows"`
			EndOfData    bool `json:"endOfData"`
			NextStartRow int  `json:"nextStartRow"`
		}
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, fmt.Errorf("SHEET_SERVICE_BAD_REPLY: %w", err)
		}
		for _, row := range r.Rows {
			out = append(out, xl.Row(row.Values))
		}
		if r.EndOfData || r.NextStartRow <= 0 {
			return out, nil
		}
		start = r.NextStartRow
	}
}

func short(b []byte) string {
	if len(b) > 200 {
		b = b[:200]
	}
	return string(b)
}
