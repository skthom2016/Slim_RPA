package store_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"tracto/integration-service/internal/apperr"
	"tracto/integration-service/internal/pg/pgtest"
	"tracto/integration-service/internal/store"
)

func newStore(t *testing.T) *store.Store {
	db, _, _ := pgtest.Integration(t)
	return &store.Store{DB: db}
}

func TestWorkItems_AddIsIdempotentPerKey(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	id1, created, err := s.Add(ctx, "q", "k1", json.RawMessage(`{"a":1}`))
	if err != nil || !created || id1 == "" {
		t.Fatalf("first add: %v %v %q", err, created, id1)
	}
	id2, created, err := s.Add(ctx, "q", "k1", json.RawMessage(`{"a":2}`))
	if err != nil || created || id2 != id1 {
		t.Fatalf("second add: %v created=%v id=%q want %q", err, created, id2, id1)
	}
	// same key in another queue is a different item
	if _, created, _ := s.Add(ctx, "q2", "k1", nil); !created {
		t.Fatal("same key in another queue should be created")
	}
	items, _ := s.List(ctx, "q", "")
	if len(items) != 1 || string(items[0].Payload) != `{"a": 1}` && string(items[0].Payload) != `{"a":1}` {
		t.Fatalf("payload kept? %+v", items)
	}
	if _, _, err := s.Add(ctx, "q", "bad", json.RawMessage(`{`)); err == nil {
		t.Fatal("invalid payload accepted")
	}
}

func TestWorkItems_ClaimUpdateListReset(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	for _, k := range []string{"a", "b", "c"} {
		if _, _, err := s.Add(ctx, "q", k, nil); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Claim(ctx, "q", "Pending", 2)
	if err != nil || len(got) != 2 {
		t.Fatalf("claim: %v %d", err, len(got))
	}
	if got[0].Key != "a" || got[1].Key != "b" || got[0].Status != "Running" {
		t.Fatalf("claim order/status: %+v", got)
	}
	running, _ := s.List(ctx, "q", "Running")
	pending, _ := s.List(ctx, "q", "Pending")
	if len(running) != 2 || len(pending) != 1 {
		t.Fatalf("running %d pending %d", len(running), len(pending))
	}
	if err := s.Update(ctx, got[0].ID, "Failed", "no match", 1); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(ctx, got[0].ID, "Failed", "still no match", 1); err != nil {
		t.Fatal(err)
	}
	failed, _ := s.List(ctx, "q", "Failed")
	if len(failed) != 1 || failed[0].Attempts != 2 || failed[0].Reason != "still no match" {
		t.Fatalf("failed: %+v", failed)
	}
	err = s.Update(ctx, "00000000-0000-0000-0000-000000000000", "Done", "", 0)
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.NotFound {
		t.Fatalf("unknown id: %v", err)
	}
	err = s.Update(ctx, "not-a-uuid", "Done", "", 0)
	if e, ok := err.(*apperr.Error); !ok || e.Code != apperr.NotFound {
		t.Fatalf("bad id: %v", err)
	}

	// reset clears the queue and the processed record, not other queues
	_, _, _ = s.Add(ctx, "other", "x", nil)
	_ = s.MarkProcessed(ctx, "gmail", "<m1>")
	if err := s.Reset(ctx, "q"); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.List(ctx, "q", ""); len(l) != 0 {
		t.Fatalf("queue not cleared: %d", len(l))
	}
	if l, _ := s.List(ctx, "other", ""); len(l) != 1 {
		t.Fatalf("other queue touched: %d", len(l))
	}
	if m, _ := s.Processed(ctx, "gmail", []string{"<m1>"}); len(m) != 0 {
		t.Fatal("processed record not cleared")
	}
}

func TestWorkItems_ConcurrentClaimsNeverShareAnItem(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	for i := 0; i < 20; i++ {
		_, _, _ = s.Add(ctx, "q", string(rune('a'+i)), nil)
	}
	var mu sync.Mutex
	seen := map[string]int{}
	var wg sync.WaitGroup
	for w := 0; w < 5; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				items, err := s.Claim(ctx, "q", "Pending", 3)
				if err != nil {
					t.Error(err)
					return
				}
				if len(items) == 0 {
					return
				}
				mu.Lock()
				for _, it := range items {
					seen[it.ID]++
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(seen) != 20 {
		t.Fatalf("claimed %d of 20", len(seen))
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("item %s claimed %d times", id, n)
		}
	}
}

func TestProcessed(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	if err := s.MarkProcessed(ctx, "gmail", "<a>"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkProcessed(ctx, "gmail", "<a>"); err != nil {
		t.Fatalf("marking twice must not fail: %v", err)
	}
	_ = s.MarkProcessed(ctx, "outlook", "<b>")
	m, err := s.Processed(ctx, "gmail", []string{"<a>", "<b>", "<c>"})
	if err != nil || len(m) != 1 || !m["<a>"] {
		t.Fatalf("got %v %v", m, err)
	}
}
