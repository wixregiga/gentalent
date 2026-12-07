package command

import (
	"context"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type AbandonInterruptedChampionMediaHandler struct {
	Groups port.GroupStore
}

func (h AbandonInterruptedChampionMediaHandler) Handle(ctx context.Context, present port.Present[[]domain.AwardShow]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		abandoned, err := group.AbandonInterruptedChampionMedia()
		return present(group, abandoned, err)
	})
}
