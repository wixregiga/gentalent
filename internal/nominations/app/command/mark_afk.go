package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type MarkAFK struct {
	MessageID string
	By        domain.MemberID
	Target    domain.MemberID
	At        time.Time
}

type MarkAFKHandler struct {
	Groups port.GroupStore
}

func (h MarkAFKHandler) Handle(ctx context.Context, cmd MarkAFK, present port.Present[domain.AFKOutcome]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		outcome, err := group.MarkAFK(cmd.By, cmd.Target, cmd.At)
		return present(group, outcome, err)
	})
}
