package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type ProposeSameCheck struct {
	MessageID string
	By        domain.MemberID
	First     domain.Ref
	Second    domain.Ref
	At        time.Time
}

type ProposeSameCheckHandler struct {
	Groups port.GroupStore
}

func (h ProposeSameCheckHandler) Handle(ctx context.Context, cmd ProposeSameCheck, present port.Present[domain.SameCheck]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		check, err := group.ProposeSameCheck(cmd.By, cmd.First, cmd.Second, cmd.At)
		return present(group, check, err)
	})
}
