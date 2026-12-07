package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type CloseDueFaceOff struct {
	Now  time.Time
	Seed int64
}

type CloseDueFaceOffHandler struct {
	Groups port.GroupStore
}

func (h CloseDueFaceOffHandler) Handle(ctx context.Context, cmd CloseDueFaceOff, present port.Present[domain.FaceOffCloseOutcome]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		outcome, closed, err := group.CloseDueFaceOff(cmd.Now, cmd.Seed)
		if !closed && err == nil {
			return nil, nil
		}
		return present(group, outcome, err)
	})
}
