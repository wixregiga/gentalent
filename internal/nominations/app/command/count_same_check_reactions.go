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

type CountSameCheckReactionsHandler struct {
	Groups port.GroupStore
}

func (h CountSameCheckReactionsHandler) Handle(ctx context.Context, cmd CountSameCheckReactions, present port.Present[[]domain.SameReactionOutcome]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		outcomes, err := group.CountSameCheckReactions(cmd.Check, cmd.Reactions, cmd.At)
		return present(group, outcomes, err)
	})
}
