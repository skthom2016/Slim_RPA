// Package store keeps the batches of the flows: one batch per start call, one item per entity, file
// or document, each with a status and a reason. Batches are held in memory and written to
// PostgreSQL as they change, so the console still shows them after a restart.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Item statuses.
const (
	Pending   = "Pending"
	Running   = "Running"
	Done      = "Done"
	Failed    = "Failed"
	Held      = "Held"
	Duplicate = "Duplicate"
)

// Item is one entity, file or document of a batch.
type Item struct {
	Key      string         `json:"key"`
	Status   string         `json:"status"`
	Reason   string         `json:"reason,omitempty"`
	Attempts int            `json:"attempts"`
	Detail   map[string]any `json:"detail,omitempty"`
}

// Batch is one run of a flow.
type Batch struct {
	ID      string         `json:"id"`
	Flow    string         `json:"flow"`
	Status  string         `json:"status"` // Running, Done, Failed
	Params  map[string]any `json:"params"`
	Items   []*Item        `json:"items"`
	Result  map[string]any `json:"result,omitempty"`
	Started time.Time      `json:"started"`
	Ended   *time.Time     `json:"ended,omitempty"`

	mu sync.Mutex
	st *Store
}

// Store holds the batches.
type Store struct {
	mu      sync.Mutex
	db      *sql.DB
	batches map[string]*Batch
	order   []string
}

var identRE = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Open connects to PostgreSQL and creates the table. With an empty url the store is memory only.
func Open(ctx context.Context, url, schema string) (*Store, error) {
	s := &Store{batches: map[string]*Batch{}}
	if url == "" {
		return s, nil
	}
	if !identRE.MatchString(schema) {
		return nil, fmt.Errorf("invalid schema name %q", schema)
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL is not valid")
	}
	boot := stdlib.OpenDB(*cfg)
	_, err = boot.ExecContext(ctx, `CREATE SCHEMA IF NOT EXISTS `+schema)
	boot.Close()
	if err != nil {
		return nil, fmt.Errorf("create schema %s: database refused", schema)
	}
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = map[string]string{}
	}
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(4)
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS batches (
		id uuid PRIMARY KEY, flow text NOT NULL, status text NOT NULL,
		started timestamptz NOT NULL, ended timestamptz, doc jsonb NOT NULL)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("create table batches: database refused")
	}
	s.db = db
	return s, nil
}

// Close releases the database pool.
func (s *Store) Close() {
	if s.db != nil {
		s.db.Close()
	}
}

// Create starts a batch.
func (s *Store) Create(flow string, params map[string]any) *Batch {
	b := &Batch{ID: uuid.NewString(), Flow: flow, Status: "Running", Params: params, Started: time.Now().UTC(), st: s}
	s.mu.Lock()
	s.batches[b.ID] = b
	s.order = append(s.order, b.ID)
	s.mu.Unlock()
	b.save()
	return b
}

// Running reports whether a batch of the flow is still running.
func (s *Store) Running(flow string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.batches {
		b.mu.Lock()
		running := b.Flow == flow && b.Status == "Running"
		b.mu.Unlock()
		if running {
			return true
		}
	}
	return false
}

// Get returns a copy of a batch.
func (s *Store) Get(id string) (*Batch, bool) {
	s.mu.Lock()
	b, ok := s.batches[id]
	s.mu.Unlock()
	if !ok {
		return nil, false
	}
	return b.snapshot(), true
}

// List returns the latest batches, newest first.
func (s *Store) List(limit int) []*Batch {
	s.mu.Lock()
	ids := append([]string(nil), s.order...)
	s.mu.Unlock()
	var out []*Batch
	for i := len(ids) - 1; i >= 0 && len(out) < limit; i-- {
		if b, ok := s.Get(ids[i]); ok {
			out = append(out, b)
		}
	}
	return out
}

func (b *Batch) snapshot() *Batch {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := &Batch{ID: b.ID, Flow: b.Flow, Status: b.Status, Params: b.Params, Result: b.Result, Started: b.Started, Ended: b.Ended}
	for _, it := range b.Items {
		cp := *it
		c.Items = append(c.Items, &cp)
	}
	return c
}

// SetItem adds the item or updates its status and reason. A detail map is merged into the item's.
func (b *Batch) SetItem(key, status, reason string, detail map[string]any) {
	b.mu.Lock()
	var it *Item
	for _, x := range b.Items {
		if x.Key == key {
			it = x
		}
	}
	if it == nil {
		it = &Item{Key: key}
		b.Items = append(b.Items, it)
	}
	if status == Running {
		it.Attempts++
	}
	it.Status, it.Reason = status, reason
	if len(detail) > 0 {
		if it.Detail == nil {
			it.Detail = map[string]any{}
		}
		for k, v := range detail {
			it.Detail[k] = v
		}
	}
	b.mu.Unlock()
	b.save()
}

// Finish ends the batch with a result summary.
func (b *Batch) Finish(status string, result map[string]any) {
	b.mu.Lock()
	now := time.Now().UTC()
	b.Status, b.Result, b.Ended = status, result, &now
	b.mu.Unlock()
	b.save()
}

// SetResult updates the running summary without ending the batch.
func (b *Batch) SetResult(result map[string]any) {
	b.mu.Lock()
	b.Result = result
	b.mu.Unlock()
	b.save()
}

func (b *Batch) save() {
	if b.st == nil || b.st.db == nil {
		return
	}
	snap := b.snapshot()
	doc, _ := json.Marshal(snap)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = b.st.db.ExecContext(ctx, `INSERT INTO batches (id, flow, status, started, ended, doc) VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (id) DO UPDATE SET status=EXCLUDED.status, ended=EXCLUDED.ended, doc=EXCLUDED.doc`,
		snap.ID, snap.Flow, snap.Status, snap.Started, snap.Ended, doc)
}

// Counts returns how many items have each status.
func (b *Batch) Counts() map[string]int {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[string]int{}
	for _, it := range b.Items {
		out[it.Status]++
	}
	return out
}
