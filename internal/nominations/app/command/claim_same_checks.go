package command

import (
	"context"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type ClaimedCandidate struct {
	Name      string
	Spellings []string
	Pitches   []string
}

type ClaimedSameCheck struct {
	Number    domain.SameCheckNumber
	First     ClaimedCandidate
	Second    ClaimedCandidate
	Original  domain.NominationNumber
	Duplicate domain.NominationNumber
}

type ClaimSameChecksHandler struct {
	Groups port.GroupStore
}

func (h ClaimSameChecksHandler) Handle(ctx context.Context) ([]ClaimedSameCheck, error) {
	var checks []ClaimedSameCheck
	err := h.Groups.Apply(ctx, "", func(group *domain.Group) ([]port.Reply, error) {
		claimed, err := group.ClaimSameChecks()
		if err != nil {
			return nil, err
		}
		checks = make([]ClaimedSameCheck, len(claimed))
		nominations := group.Nominations()
		for i, check := range claimed {
			checks[i] = ClaimedSameCheck{
				Number:    check.Number,
				First:     claimedCandidate(group, check.Original, nominations),
				Second:    claimedCandidate(group, check.Duplicate, nominations),
				Original:  check.OriginalNomination,
				Duplicate: check.DuplicateNomination,
			}
		}
		return nil, nil
	})
	return checks, err
}

func claimedCandidate(group *domain.Group, id domain.PersonID, nominations []domain.Nomination) ClaimedCandidate {
	person, _ := group.Person(id)
	spellings := make([]string, len(person.Spellings))
	for i, s := range person.Spellings {
		spellings[i] = string(s)
	}
	var pitches []string
	for _, n := range nominations {
		if n.Person == id && n.Pitch != "" {
			pitches = append(pitches, n.Pitch)
		}
	}
	return ClaimedCandidate{Name: person.Name, Spellings: spellings, Pitches: pitches}
}
