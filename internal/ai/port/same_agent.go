package port

import (
	"context"

	"gentalent/internal/ai/domain"
)

type SameAgent interface {
	JudgeSame(ctx context.Context, task Task) (domain.SameAnswer, error)
}
