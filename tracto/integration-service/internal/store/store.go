// Package store holds the processed-message record and the work items in PostgreSQL.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"tracto/integration-service/internal/apperr"
)

// Statuses a work item may have.
var Statuses = map[string]bool{"Pending": true, "Running": true, "Done": true, "Failed": true, "Held": true, "Duplicate": true}

// Store wraps the database.
type Store struct{ DB *sql.DB }

// Item is a work item.
type Item struct {
	ID        string          `json:"id"`
	Queue     string          `json:"queue"`
	Key       string          `json:"key"`
	Status    string          `json:"status"`
	Attempts  int             `json:"attempts"`
	Reason    string          `json:"reason"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// MarkProcessed records a message as processed.
func (s *Store) MarkProcessed(ctx context.Context, account, id string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO processed_messages (account, message_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, account, id)
	return err
}

// Processed returns which of ids are recorded for account.
func (s *Store) Processed(ctx context.Context, account string, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT message_id FROM processed_messages WHERE account=$1 AND message_id = ANY($2)`, account, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// Add inserts a work item; created is false when the key exists in the queue.
func (s *Store) Add(ctx context.Context, queue, key string, payload json.RawMessage) (id string, created bool, err error) {
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	if !json.Valid(payload) {
		return "", false, apperr.New(apperr.InvalidRequest, "payload is not valid JSON")
	}
	newID := uuid.NewString()
	err = s.DB.QueryRowContext(ctx, `INSERT INTO work_items (id, queue, key, payload) VALUES ($1,$2,$3,$4)
		ON CONFLICT (queue, key) DO NOTHING RETURNING id`, newID, queue, key, string(payload)).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if err != sql.ErrNoRows {
		return "", false, err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM work_items WHERE queue=$1 AND key=$2`, queue, key).Scan(&id)
	return id, false, err
}

const cols = `id, queue, key, status, attempts, reason, payload, created_at, updated_at`

func scan(rows *sql.Rows) ([]Item, error) {
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var it Item
		var p []byte
		if err := rows.Scan(&it.ID, &it.Queue, &it.Key, &it.Status, &it.Attempts, &it.Reason, &p, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		it.Payload = p
		items = append(items, it)
	}
	return items, rows.Err()
}

// Claim moves up to limit items of the queue with the given status to Running and returns them,
// oldest first. Two callers never get the same item.
func (s *Store) Claim(ctx context.Context, queue, status string, limit int) ([]Item, error) {
	if limit <= 0 {
		limit = 1
	}
	rows, err := s.DB.QueryContext(ctx, `UPDATE work_items SET status='Running', updated_at=now()
		WHERE id IN (SELECT id FROM work_items WHERE queue=$1 AND status=$2 ORDER BY created_at, key LIMIT $3 FOR UPDATE SKIP LOCKED)
		RETURNING `+cols, queue, status, limit)
	if err != nil {
		return nil, err
	}
	items, err := scan(rows)
	if err != nil {
		return nil, err
	}
	sortItems(items)
	return items, nil
}

func sortItems(items []Item) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && (items[j].CreatedAt.Before(items[j-1].CreatedAt) || (items[j].CreatedAt.Equal(items[j-1].CreatedAt) && items[j].Key < items[j-1].Key)); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

// Update sets the status and reason of an item and adds attemptsDelta to its attempts.
func (s *Store) Update(ctx context.Context, id, status, reason string, attemptsDelta int) error {
	if _, err := uuid.Parse(id); err != nil {
		return apperr.New(apperr.NotFound, "work item not found")
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE work_items SET status=$2, reason=$3, attempts=attempts+$4, updated_at=now() WHERE id=$1`, id, status, reason, attemptsDelta)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New(apperr.NotFound, "work item not found")
	}
	return nil
}

// List returns the items of a queue, optionally of one status.
func (s *Store) List(ctx context.Context, queue, status string) ([]Item, error) {
	q := `SELECT ` + cols + ` FROM work_items WHERE queue=$1`
	args := []any{queue}
	if status != "" {
		q += ` AND status=$2`
		args = append(args, status)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY created_at, key`, args...)
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

// Reset clears the queue and the whole processed-message record.
func (s *Store) Reset(ctx context.Context, queue string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM work_items WHERE queue=$1`, queue); err != nil {
		return fmt.Errorf("clear queue: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM processed_messages`); err != nil {
		return fmt.Errorf("clear processed: %w", err)
	}
	return tx.Commit()
}
