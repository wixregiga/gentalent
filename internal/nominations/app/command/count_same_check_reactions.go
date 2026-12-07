package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type CountSameCheckReactions struct {
	Check     domain.SameCheckNumber
	Reactions map[domain.MemberID]domain.Vote
	At        time.Time
}

type CountSameCheckReactionsOutcome struct {
	Outcomes []domain.SameReactionOutcome
	Award    domain.AwardMergeEffects
}

type CountSameCheckReactionsHandler struct {
	Groups port.GroupStore
}

func (h CountSameCheckReactionsHandler) Handle(ctx context.Context, cmd CountSameCheckReactions, present port.Present[CountSameCheckReactionsOutcome]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		show, active := group.ActiveAwardShow()
		faceOffs := group.FaceOffsOf(show.Number)
		outcomes, err := group.CountSameCheckReactions(cmd.Check, cmd.Reactions, cmd.At)
		return present(group, CountSameCheckReactionsOutcome{Outcomes: outcomes, Award: group.AwardEffectsSince(show, active, faceOffs)}, err)
	})
}
