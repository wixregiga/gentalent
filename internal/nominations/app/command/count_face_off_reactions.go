package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type CountFaceOffReactions struct {
	FaceOff   domain.FaceOffNumber
	Reactions map[domain.MemberID]domain.FaceOffChoice
	Sources   map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState
	At        time.Time
}

type CountFaceOffReactionsHandler struct {
	Groups port.GroupStore
}

func (h CountFaceOffReactionsHandler) Handle(ctx context.Context, cmd CountFaceOffReactions, present port.Present[[]domain.FaceOffVoteOutcome]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		var (
			outcomes []domain.FaceOffVoteOutcome
			err      error
		)
		if cmd.Sources != nil {
			outcomes, err = group.CountFaceOffSourceReactions(cmd.FaceOff, cmd.Sources, cmd.At)
		} else {
			outcomes, err = group.CountFaceOffReactions(cmd.FaceOff, cmd.Reactions, cmd.At)
		}
		return present(group, outcomes, err)
	})
}
