package port

import (
	"context"

	"gentalent/internal/ai/domain"
)

type ChampionPortraitAgent interface {
	FindPortrait(ctx context.Context, task Task) (domain.ChampionPortraitAnswer, error)
}

type ChampionMediaCreator interface {
	Create(ctx context.Context, subject domain.ChampionSubject) (domain.ChampionMediaResult, error)
}

type CrownDecorator interface {
	Crown(ctx context.Context, source, destination string) error
}
