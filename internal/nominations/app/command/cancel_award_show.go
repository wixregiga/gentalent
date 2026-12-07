package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type CancelAwardShow struct {
	MessageID string
	By        domain.MemberID
	At        time.Time
}

type CancelAwardShowHandler struct {
	Groups port.GroupStore
}

func (h CancelAwardShowHandler) Handle(ctx context.Context, cmd CancelAwardShow, present port.Present[domain.AwardShow]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		show, err := group.CancelAwardShow(cmd.By, cmd.At)
		return present(group, show, err)
	})
}
