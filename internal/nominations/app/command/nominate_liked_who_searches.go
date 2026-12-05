package command

import (
	"context"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type NominateLikedWhoSearches struct {
	At time.Time
}

type NominateLikedWhoSearchesHandler struct {
	Groups port.GroupStore
}

func (h NominateLikedWhoSearchesHandler) Handle(ctx context.Context, cmd NominateLikedWhoSearches, present port.Present[[]domain.WhoNominationOutcome]) error {
	return h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		outcomes, err := group.NominateLikedWhoSearches(cmd.At)
		return present(group, outcomes, err)
	})
}
