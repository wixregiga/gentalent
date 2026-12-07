package command

import (
	"context"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type ClaimedChampionMedia struct {
	Show          domain.AwardShowNumber
	Kind          domain.AwardShowKind
	Period        string
	Champion      domain.PersonID
	ChampionName  string
	FallbackPhoto string
}

type ClaimChampionMediaHandler struct {
	Groups  port.GroupStore
	Pending port.StandingReader
}

func (h ClaimChampionMediaHandler) Handle(ctx context.Context) ([]ClaimedChampionMedia, error) {
	if h.Pending != nil {
		standing, err := h.Pending.Standing(ctx)
		if err != nil {
			return nil, err
		}
		if len(standing.ChampionMediaRequested) == 0 {
			return nil, nil
		}
	}
	var jobs []ClaimedChampionMedia
	err := h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		claimed, err := group.ClaimChampionMedia()
		if err != nil {
			return nil, err
		}
		jobs = make([]ClaimedChampionMedia, len(claimed))
		for i, show := range claimed {
			champion, _ := group.CanonicalPerson(show.Champion)
			jobs[i] = ClaimedChampionMedia{
				Show:          show.Number,
				Kind:          show.Kind,
				Period:        show.Period,
				Champion:      champion.ID,
				ChampionName:  champion.Name,
				FallbackPhoto: group.BestPhotoOf(champion.ID),
			}
		}
		return nil, nil
	})
	return jobs, err
}
