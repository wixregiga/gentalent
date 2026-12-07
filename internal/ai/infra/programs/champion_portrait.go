package programs

import (
	"context"
	"time"

	"gentalent/internal/ai/domain"
	"gentalent/internal/ai/port"
)

var championPortrait = job{
	schemaFile: "champion.schema.json",
	schema:     championSchema,
	timeout:    90 * time.Second,
}

func (Agy) FindPortrait(ctx context.Context, task port.Task) (domain.ChampionPortraitAnswer, error) {
	output, err := runAgy(ctx, task, championPortrait)
	if err != nil {
		return domain.ChampionPortraitAnswer{}, err
	}
	return decodeChampionPortraitAnswer(output)
}

func (Claude) FindPortrait(ctx context.Context, task port.Task) (domain.ChampionPortraitAnswer, error) {
	output, err := runClaude(ctx, task, championPortrait)
	if err != nil {
		return domain.ChampionPortraitAnswer{}, err
	}
	return decodeChampionPortraitAnswer(output)
}

func (Codex) FindPortrait(ctx context.Context, task port.Task) (domain.ChampionPortraitAnswer, error) {
	output, err := runCodex(ctx, task, championPortrait)
	if err != nil {
		return domain.ChampionPortraitAnswer{}, err
	}
	return decodeChampionPortraitAnswer(output)
}

func ChampionPortraitAgents() map[string]port.ChampionPortraitAgent {
	return map[string]port.ChampionPortraitAgent{
		"codex":  Codex{},
		"claude": Claude{},
		"agy":    Agy{},
	}
}
