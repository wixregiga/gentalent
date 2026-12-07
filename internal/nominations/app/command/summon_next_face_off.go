package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type SummonNextFaceOff struct {
	MessageID string
	By        domain.MemberID
	At        time.Time
}

type SummonNextFaceOffHandler struct {
	Groups port.GroupStore
}

func (h SummonNextFaceOffHandler) Handle(ctx context.Context, cmd SummonNextFaceOff, present port.Present[domain.FaceOff]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		_, faceOff, err := group.SummonNextFaceOff(cmd.By, cmd.At)
		return present(group, faceOff, err)
	})
}
