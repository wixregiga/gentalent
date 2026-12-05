package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type CountNameFixReactions struct {
	Fix       domain.NameFixNumber
	Reactions map[domain.MemberID]domain.Vote
	At        time.Time
}

type CountNameFixReactionsHandler struct {
	Groups port.GroupStore
}

func (h CountNameFixReactionsHandler) Handle(ctx context.Context, cmd CountNameFixReactions, present port.Present[[]domain.NameFixReactionOutcome]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		outcomes, err := group.CountNameFixReactions(cmd.Fix, cmd.Reactions, cmd.At)
		return present(group, outcomes, err)
	})
}
