package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type OpenDueFaceOff struct {
	Now time.Time
}

type OpenDueFaceOffHandler struct {
	Groups port.GroupStore
}

func (h OpenDueFaceOffHandler) Handle(ctx context.Context, cmd OpenDueFaceOff, present port.Present[domain.FaceOff]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		_, faceOff, opened, err := group.OpenDueFaceOff(cmd.Now)
		if !opened && err == nil {
			return nil, nil
		}
		return present(group, faceOff, err)
	})
}
