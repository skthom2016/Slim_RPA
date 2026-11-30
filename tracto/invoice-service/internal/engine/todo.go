package engine

import (
	"context"

	"tracto/invoice-service/internal/store"
)

// Phases not built yet. Each later story replaces its part of this file.

func (e *Engine) archive(ctx context.Context, r *store.Run) (string, error) { return PhaseSummary, nil }

func (e *Engine) summary(ctx context.Context, r *store.Run) (string, error) { return PhaseDone, nil }
