package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type CastFaceOffVote struct {
	MessageID string
	By        domain.MemberID
	Target    domain.FaceOffNumber
	Choice    domain.FaceOffChoice
	At        time.Time
}

type CastFaceOffVoteHandler struct {
	Groups port.GroupStore
}

func (h CastFaceOffVoteHandler) Handle(ctx context.Context, cmd CastFaceOffVote, present port.Present[domain.FaceOffVoteOutcome]) error {
	return h.Groups.Apply(ctx, cmd.MessageID, func(group *domain.Group) ([]port.Reply, error) {
		outcome, err := group.CastFaceOffVote(cmd.By, cmd.Target, cmd.Choice, cmd.At)
		return present(group, outcome, err)
	})
}
