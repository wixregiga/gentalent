package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type ExpireSameChecks struct {
	Now time.Time
}

type ExpireSameChecksHandler struct {
	Groups port.GroupStore
}

func (h ExpireSameChecksHandler) Handle(ctx context.Context, cmd ExpireSameChecks, present port.Present[[]domain.SameCheck]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		lapsed, err := group.ExpireSameChecks(cmd.Now)
		return present(group, lapsed, err)
	})
}
