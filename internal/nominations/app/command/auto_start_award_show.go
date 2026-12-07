package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type AutoStartAwardShow struct {
	Now  time.Time
	Seed int64
}

type AutoStartAwardShowHandler struct {
	Groups port.GroupStore
}

func (h AutoStartAwardShowHandler) Handle(ctx context.Context, cmd AutoStartAwardShow, present port.Present[domain.AwardShowStartOutcome]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		kind, period, due := group.NextDueAutoAwardShow(cmd.Now)
		if !due {
			return nil, nil
		}
		outcome, err := group.StartAwardShow("", kind, period, cmd.Now, cmd.Seed)
		return present(group, outcome, err)
	})
}
