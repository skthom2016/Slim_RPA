package engine

import (
	"context"

	"tracto/invoice-service/internal/sheets"
	"tracto/invoice-service/internal/store"
)

// Phases not built yet. Each later story replaces its part of this file.

func (e *Engine) reportsRequest(ctx context.Context, r *store.Run) (*sheets.ProcessRequest, error) {
	return nil, nil
}

func (e *Engine) reportsFinish(ctx context.Context, r *store.Run, st sheets.BatchStatus) (string, error) {
	return PhaseInvoices, nil
}

func (e *Engine) invoicesRequest(ctx context.Context, r *store.Run) (*sheets.ProcessRequest, error) {
	return nil, nil
}

func (e *Engine) invoicesFinish(ctx context.Context, r *store.Run, st sheets.BatchStatus) (string, error) {
	return PhasePackaging, nil
}

func (e *Engine) invoicesSkip(ctx context.Context, r *store.Run) (string, error) {
	return PhasePackaging, nil
}

func (e *Engine) retryPrepare(ctx context.Context, r *store.Run) error { return nil }

func (e *Engine) retryFinish(ctx context.Context, r *store.Run, st sheets.BatchStatus) (string, error) {
	return PhasePackaging, nil
}

func (e *Engine) packaging(ctx context.Context, r *store.Run) (string, error) {
	return PhaseReview, nil
}

func (e *Engine) review(ctx context.Context, r *store.Run) (string, error) {
	return PhaseAwaitingApproval, nil
}

func (e *Engine) release(ctx context.Context, r *store.Run) (string, error) { return PhaseArchive, nil }

func (e *Engine) archive(ctx context.Context, r *store.Run) (string, error) { return PhaseSummary, nil }

func (e *Engine) summary(ctx context.Context, r *store.Run) (string, error) { return PhaseDone, nil }
