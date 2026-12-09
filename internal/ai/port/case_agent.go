package port

import (
	"context"

	"gentalent/internal/ai/domain"
)

type CaseAgent interface {
	MakeCase(ctx context.Context, task Task) (domain.CaseAnswer, error)
}

type CaseCreator interface {
	MakeCase(ctx context.Context, subject domain.CaseSubject) (domain.CaseResult, error)
}
