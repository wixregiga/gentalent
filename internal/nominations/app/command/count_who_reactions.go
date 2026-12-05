package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type CountWhoReactions struct {
	Search    domain.WhoSearchNumber
	Reactions map[domain.MemberID]domain.ReactionSignal
	At        time.Time
}

type CountWhoReactionsHandler struct {
	Groups port.GroupStore
}

func (h CountWhoReactionsHandler) Handle(ctx context.Context, cmd CountWhoReactions) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		return nil, group.CountWhoReactions(cmd.Search, cmd.Reactions, cmd.At)
	})
}
