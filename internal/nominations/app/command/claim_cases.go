package command

import (
	"context"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type ClaimedCase struct {
	Number              domain.CaseNumber
	First               domain.PersonID
	Second              domain.PersonID
	FirstName           string
	SecondName          string
	Context             string
	FirstFallbackPhoto  string
	SecondFallbackPhoto string
}

type ClaimCasesHandler struct {
	Groups  port.GroupStore
	Pending port.StandingReader
}

func (h ClaimCasesHandler) Handle(ctx context.Context) ([]ClaimedCase, error) {
	if h.Pending != nil {
		standing, err := h.Pending.Standing(ctx)
		if err != nil {
			return nil, err
		}
		if len(standing.CasesRequested) == 0 {
			return nil, nil
		}
	}
	var jobs []ClaimedCase
	err := h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		claimed, err := group.ClaimCases()
		if err != nil {
			return nil, err
		}
		jobs = make([]ClaimedCase, len(claimed))
		for i, item := range claimed {
			first, _ := group.CanonicalPerson(item.First)
			second, _ := group.CanonicalPerson(item.Second)
			jobs[i] = ClaimedCase{
				Number:              item.Number,
				First:               first.ID,
				Second:              second.ID,
				FirstName:           first.Name,
				SecondName:          second.Name,
				Context:             item.Context,
				FirstFallbackPhoto:  group.BestPhotoOf(first.ID),
				SecondFallbackPhoto: group.BestPhotoOf(second.ID),
			}
		}
		return nil, nil
	})
	return jobs, err
}
