package command

import (
	"context"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type MarkBack struct {
	MessageID string
	By        domain.MemberID
	Target    domain.MemberID
}

type MarkBackHandler struct {
	Groups port.GroupStore
}

func (h MarkBackHandler) Handle(ctx context.Context, cmd MarkBack, present port.Present[domain.AFKOutcome]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		outcome, err := group.MarkBack(cmd.By, cmd.Target)
		return present(group, outcome, err)
	})
}
