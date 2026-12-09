package command

import (
	"context"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type AbandonInterruptedCasesHandler struct {
	Groups port.GroupStore
}

func (h AbandonInterruptedCasesHandler) Handle(ctx context.Context, present port.Present[[]domain.Case]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		abandoned, err := group.AbandonInterruptedCases()
		return present(group, abandoned, err)
	})
}
