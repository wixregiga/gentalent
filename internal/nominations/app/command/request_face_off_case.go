package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type RequestFaceOffCase struct {
	MessageID string
	By        domain.MemberID
	Context   string
	At        time.Time
}

type RequestFaceOffCaseHandler struct {
	Groups port.GroupStore
}

func (h RequestFaceOffCaseHandler) Handle(ctx context.Context, cmd RequestFaceOffCase, present port.Present[domain.Case]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		created, _, err := group.RequestFaceOffCase(cmd.By, cmd.Context, cmd.At)
		return present(group, created, err)
	})
}
