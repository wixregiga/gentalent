package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type AbandonInterruptedSameChecksHandler struct {
	Groups port.GroupStore
}

func (h AbandonInterruptedSameChecksHandler) Handle(ctx context.Context, at time.Time, present port.Present[[]domain.SameCheck]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		abandoned, err := group.AbandonInterruptedSameChecks(at)
		return present(group, abandoned, err)
	})
}
