package engine

import (
	"context"

	"tracto/invoice-service/internal/store"
)

// Phases not built yet. Each later story replaces its part of this file.

func (e *Engine) packaging(ctx context.Context, r *store.Run) (string, error) {
	return PhaseReview, nil
}

func (e *Engine) review(ctx context.Context, r *store.Run) (string, error) {
	return PhaseAwaitingApproval, nil
}

func (e *Engine) release(ctx context.Context, r *store.Run) (string, error) { return PhaseArchive, nil }

func (e *Engine) archive(ctx context.Context, r *store.Run) (string, error) { return PhaseSummary, nil }

func (e *Engine) summary(ctx context.Context, r *store.Run) (string, error) { return PhaseDone, nil }
