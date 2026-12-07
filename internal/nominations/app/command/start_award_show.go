package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type StartAwardShow struct {
	MessageID string
	By        domain.MemberID
	Kind      domain.AwardShowKind
	Period    string
	At        time.Time
	Seed      int64
}

type StartAwardShowHandler struct {
	Groups port.GroupStore
}

func (h StartAwardShowHandler) Handle(ctx context.Context, cmd StartAwardShow, present port.Present[domain.AwardShowStartOutcome]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		outcome, err := group.StartAwardShow(cmd.By, cmd.Kind, cmd.Period, cmd.At, cmd.Seed)
		return present(group, outcome, err)
	})
}
