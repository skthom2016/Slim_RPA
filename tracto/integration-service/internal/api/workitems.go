package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"tracto/integration-service/internal/apperr"
	"tracto/integration-service/internal/store"
)

func need(vals ...string) error {
	for _, v := range vals {
		if strings.TrimSpace(v) == "" {
			return apperr.New(apperr.InvalidRequest, "a required field is empty")
		}
	}
	return nil
}

func (s *Server) wiAdd(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Queue   string          `json:"queue"`
		Key     string          `json:"key"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	if err := need(in.Queue, in.Key); err != nil {
		return nil, nil, apperr.New(apperr.InvalidRequest, "queue and key are required")
	}
	id, created, err := s.Store.Add(ctx, in.Queue, in.Key, in.Payload)
	if err != nil {
		return nil, nil, dbErr(err)
	}
	return map[string]any{"id": id, "created": created}, nil, nil
}

func (s *Server) wiClaim(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Queue  string `json:"queue"`
		Status string `json:"status"`
		Limit  int    `json:"limit"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	if in.Queue == "" {
		return nil, nil, apperr.New(apperr.InvalidRequest, "queue is required")
	}
	if in.Status == "" {
		in.Status = "Pending"
	}
	if !store.Statuses[in.Status] {
		return nil, nil, apperr.New(apperr.InvalidRequest, "unknown status")
	}
	items, err := s.Store.Claim(ctx, in.Queue, in.Status, in.Limit)
	if err != nil {
		return nil, nil, dbErr(err)
	}
	return map[string]any{"items": items}, nil, nil
}

func (s *Server) wiUpdate(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		ID            string `json:"id"`
		Status        string `json:"status"`
		Reason        string `json:"reason"`
		AttemptsDelta int    `json:"attemptsDelta"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	if in.ID == "" || !store.Statuses[in.Status] {
		return nil, nil, apperr.New(apperr.InvalidRequest, "id and a valid status are required")
	}
	if err := s.Store.Update(ctx, in.ID, in.Status, in.Reason, in.AttemptsDelta); err != nil {
		return nil, nil, dbErr(err)
	}
	return map[string]bool{"ok": true}, nil, nil
}

func (s *Server) wiList(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Queue  string `json:"queue"`
		Status string `json:"status"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	if in.Queue == "" {
		return nil, nil, apperr.New(apperr.InvalidRequest, "queue is required")
	}
	if in.Status != "" && !store.Statuses[in.Status] {
		return nil, nil, apperr.New(apperr.InvalidRequest, "unknown status")
	}
	items, err := s.Store.List(ctx, in.Queue, in.Status)
	if err != nil {
		return nil, nil, dbErr(err)
	}
	return map[string]any{"items": items}, nil, nil
}

func (s *Server) wiReset(ctx context.Context, r *http.Request) (any, []string, error) {
	var in struct {
		Queue string `json:"queue"`
	}
	if err := decode(r, &in); err != nil {
		return nil, nil, err
	}
	if in.Queue == "" {
		return nil, nil, apperr.New(apperr.InvalidRequest, "queue is required")
	}
	if err := s.Store.Reset(ctx, in.Queue); err != nil {
		return nil, nil, dbErr(err)
	}
	return map[string]bool{"ok": true}, nil, nil
}
