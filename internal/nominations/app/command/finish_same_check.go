package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type FinishSameCheck struct {
	Number   domain.SameCheckNumber
	Done     bool
	Same     bool
	Reason   string
	Provider string
	At       time.Time
}

type FinishSameCheckHandler struct {
	Groups port.GroupStore
}

func (h FinishSameCheckHandler) Handle(ctx context.Context, cmd FinishSameCheck, present port.Present[domain.SameCheck]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		if cmd.Done {
			check, err := group.ResolveSameCheck(cmd.Number, cmd.Same, cmd.Reason, cmd.Provider, cmd.At)
			return present(group, check, err)
		}
		check, err := group.FailSameCheck(cmd.Number, cmd.At)
		return present(group, check, err)
	})
}
