package programs

import (
	"context"
	"time"

	"gentalent/internal/ai/domain"
	"gentalent/internal/ai/port"
)

var talentCase = job{
	schemaFile: "case.schema.json",
	schema:     caseSchema,
	timeout:    120 * time.Second,
}

func (Agy) MakeCase(ctx context.Context, task port.Task) (domain.CaseAnswer, error) {
	output, err := runAgy(ctx, task, talentCase)
	if err != nil {
		return domain.CaseAnswer{}, err
	}
	return decodeCaseAnswer(output)
}

func (Claude) MakeCase(ctx context.Context, task port.Task) (domain.CaseAnswer, error) {
	output, err := runClaude(ctx, task, talentCase)
	if err != nil {
		return domain.CaseAnswer{}, err
	}
	return decodeCaseAnswer(output)
}

func (Codex) MakeCase(ctx context.Context, task port.Task) (domain.CaseAnswer, error) {
	output, err := runCodex(ctx, task, talentCase)
	if err != nil {
		return domain.CaseAnswer{}, err
	}
	return decodeCaseAnswer(output)
}

func CaseAgents() map[string]port.CaseAgent {
	return map[string]port.CaseAgent{
		"codex":  Codex{},
		"claude": Claude{},
		"agy":    Agy{},
	}
}
