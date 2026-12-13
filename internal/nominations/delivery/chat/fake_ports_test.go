package chat_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type fakePorts struct {
	t           *testing.T
	members     []domain.MemberID
	settings    domain.Settings
	nominations []domain.Nomination
	shames      []domain.Shame
	persons     []domain.Person
	nameFixes   []domain.NameFix
	whoSearches []domain.WhoSearch
	sameChecks  []domain.SameCheck
	awardShows  []domain.AwardShow
	faceOffs    []domain.FaceOff
	cases       []domain.Case
	afk         map[domain.MemberID]time.Time
	handled     map[string]bool
	outbox      []port.Reply
	relayed     map[string]bool
	feedback      []port.Feedback
	gifs          []string
	standingCalls int
	applyCalls    int
}

func newFakePorts(t *testing.T, members []domain.MemberID, settings domain.Settings) *fakePorts {
	return &fakePorts{t: t, members: members, settings: settings, handled: map[string]bool{}, relayed: map[string]bool{}}
}

func (f *fakePorts) group() *domain.Group {
	f.t.Helper()
	group, err := domain.NewGroupWithAFK("group-test", f.members, f.afk, f.settings, f.persons, f.nominations, f.shames, f.nameFixes, f.whoSearches, f.sameChecks, f.awardShows, f.faceOffs, f.cases...)
	if err != nil {
		f.t.Fatalf("load the Group: %v", err)
	}
	return group
}

func (f *fakePorts) claim(messageID string) bool {
	if messageID == "" {
		return false
	}
	if f.handled[messageID] {
		return true
	}
	f.handled[messageID] = true
	return false
}

func (f *fakePorts) queue(replies []port.Reply) {
	for _, reply := range replies {
		if slices.ContainsFunc(f.outbox, func(queued port.Reply) bool { return queued.Key == reply.Key }) {
			f.t.Fatalf("reply key %s queued twice", reply.Key)
		}
		f.outbox = append(f.outbox, reply)
	}
}

func (f *fakePorts) Apply(_ context.Context, messageID string, change port.Change) error {
	if f.handled[messageID] {
		return nil
	}
	f.applyCalls++
	group := f.group()
	replies, err := change(group)
	if err != nil {
		return err
	}
	f.claim(messageID)
	f.persons, f.nominations, f.shames, f.nameFixes, f.whoSearches, f.sameChecks, f.awardShows, f.faceOffs, f.cases, f.afk =
		group.Persons(), group.Nominations(), group.Shames(), group.NameFixes(), group.WhoSearches(), group.SameChecks(), group.AwardShows(), group.FaceOffs(), group.Cases(), group.AFKMembers()
	f.queue(replies)
	return nil
}

func (f *fakePorts) Answer(_ context.Context, messageID string, replies []port.Reply) error {
	if !f.claim(messageID) {
		f.queue(replies)
	}
	return nil
}

func (f *fakePorts) Log(_ context.Context, entry port.Feedback, replies []port.Reply) error {
	if !f.claim(entry.MessageID) {
		f.feedback = append(f.feedback, entry)
		f.queue(replies)
	}
	return nil
}

func (f *fakePorts) MarkRelayed(_ context.Context, keys []string) error {
	for _, key := range keys {
		f.relayed[key] = true
	}
	return nil
}

func (f *fakePorts) Unrelayed(context.Context) ([]port.Reply, error) {
	var replies []port.Reply
	for _, reply := range f.outbox {
		if !f.relayed[reply.Key] {
			replies = append(replies, reply)
		}
	}
	return replies, nil
}

func (f *fakePorts) Feedback(context.Context) ([]port.Feedback, error) {
	return f.feedback, nil
}

func (f *fakePorts) Pick(uses map[string]int) (string, error) {
	for _, gif := range f.gifs {
		if uses[gif] == 0 {
			return "/bank/" + gif, nil
		}
	}
	return "", nil
}

func (f *fakePorts) name(id domain.PersonID) string {
	for _, person := range f.persons {
		if person.ID == id {
			return person.Name
		}
	}
	f.t.Fatalf("no Person %s", id)
	return ""
}

func (f *fakePorts) Standing(context.Context) (port.Standing, error) {
	f.standingCalls++
	standing := port.Standing{AFK: maps.Clone(f.afk)}
	latest := map[domain.PersonID]domain.Nomination{}
	var order []domain.PersonID
	for _, n := range f.nominations {
		if n.MergedInto != "" {
			continue
		}
		view := port.NominationView{Number: n.Number, Person: f.name(n.Person), Nominator: n.Nominator, Status: n.Status, Votes: n.Votes, LockedAt: n.LockedAt, Photos: n.Photos}
		if n.Open() {
			standing.Open = append(standing.Open, view)
		}
		if n.Photos == domain.PhotosSearching {
			standing.Searching = append(standing.Searching, n.Number)
		}
		standing.Latest = view
		if n.Open() {
			continue
		}
		if _, seen := latest[n.Person]; !seen {
			order = append(order, n.Person)
		}
		latest[n.Person] = n
	}
	for _, search := range f.whoSearches {
		if search.Status == domain.WhoSearching {
			standing.WhoSearching = append(standing.WhoSearching, search.Number)
		}
		if search.Status == domain.WhoFound && search.Figure.Person == "" && search.ReactionStatus != domain.WhoReactionNominated {
			standing.WatchableWho = append(standing.WatchableWho, port.WatchableWho{Number: search.Number, StartedAt: search.StartedAt})
		}
	}
	for _, fix := range f.nameFixes {
		if fix.Pending() {
			standing.PendingFixes = append(standing.PendingFixes, fix.Number)
		}
	}
	for _, check := range f.sameChecks {
		switch check.Status {
		case domain.SameJudging:
			standing.SameJudging = append(standing.SameJudging, check.Number)
		case domain.SamePending:
			standing.PendingSameChecks = append(standing.PendingSameChecks, check.Number)
		}
	}
	slices.SortFunc(order, func(a, b domain.PersonID) int { return int(latest[a].Number - latest[b].Number) })
	for _, id := range order {
		switch latest[id].Status {
		case domain.Certified:
			standing.Certified = append(standing.Certified, f.name(id))
		case domain.Rejected:
			standing.Rejected = append(standing.Rejected, f.name(id))
		}
	}
	group := f.group()
	if active, ok := group.ActiveAwardShow(); ok {
		remaining := 0
		for _, faceOff := range group.FaceOffsOf(active.Number) {
			if faceOff.Undecided() {
				remaining++
			}
		}
		view := &port.AwardShowView{
			Number:            active.Number,
			Kind:              active.Kind,
			Period:            active.Period,
			Pacing:            active.Pacing,
			RemainingFaceOffs: remaining,
		}
		if open, ok := group.OpenFaceOff(); ok {
			first, _ := group.CanonicalPerson(open.First)
			second, _ := group.CanonicalPerson(open.Second)
			standing.OpenFaceOff = &port.FaceOffView{
				Number:     open.Number,
				Show:       open.Show,
				Round:      open.Round,
				FirstName:  first.Name,
				SecondName: second.Name,
				Votes:      maps.Clone(open.Votes),
				OpenedAt:   open.OpenedAt,
				AllVotedAt: open.AllVotedAt,
			}
		} else if waiting, ok := group.WaitingFaceOff(); ok {
			view.WaitingToOpen = true
			view.NextScheduledAt = waiting.ScheduledAt
		}
		standing.ActiveAwardShow = view
	}
	standing.ChampionCounts = map[string]int{}
	shows := group.AwardShows()
	standing.HasAwardShowHistory = len(shows) > 0
	for _, show := range shows {
		if show.ChampionMedia == domain.ChampionMediaCreating {
			standing.ChampionMediaCreating = append(standing.ChampionMediaCreating, show.Number)
		}
		if show.ChampionMedia == domain.ChampionMediaRequested {
			standing.ChampionMediaRequested = append(standing.ChampionMediaRequested, show.Number)
		}
		if show.Status != domain.AwardShowActive && show.Kind != domain.AwardAllTime {
			key := port.PeriodKey{Kind: show.Kind, Period: show.Period}
			if !slices.Contains(standing.SettledPeriods, key) {
				standing.SettledPeriods = append(standing.SettledPeriods, key)
			}
		}
		if show.Status != domain.AwardShowCompleted {
			continue
		}
		if show.Kind != domain.AwardAllTime {
			standing.CompletedPeriods = append(standing.CompletedPeriods, port.PeriodKey{Kind: show.Kind, Period: show.Period})
		}
		if show.Champion != "" {
			if champ, ok := group.CanonicalPerson(show.Champion); ok {
				standing.ChampionCounts[champ.Name]++
				standing.RecentChampions = append(standing.RecentChampions, port.ChampionView{
					Show:       show.Number,
					Kind:       show.Kind,
					Period:     show.Period,
					PersonName: champ.Name,
					EndedAt:    show.EndedAt,
				})
			}
		}
	}
	slices.SortFunc(standing.RecentChampions, func(a, b port.ChampionView) int {
		if !a.EndedAt.Equal(b.EndedAt) {
			if b.EndedAt.After(a.EndedAt) {
				return 1
			}
			return -1
		}
		return int(b.Show - a.Show)
	})
	for _, item := range group.Cases() {
		switch item.Status {
		case domain.CaseCreating:
			standing.CasesCreating = append(standing.CasesCreating, item.Number)
		case domain.CaseRequested:
			standing.CasesRequested = append(standing.CasesRequested, item.Number)
		}
	}
	return standing, nil
}

func (f *fakePorts) Names(context.Context) ([]port.Name, error) {
	latest := map[domain.PersonID]domain.Nomination{}
	for _, nomination := range f.nominations {
		if nomination.MergedInto == "" {
			latest[nomination.Person] = nomination
		}
	}
	var names []port.Name
	for _, person := range f.persons {
		if person.MergedInto != "" {
			continue
		}
		for _, spelling := range person.Spellings {
			names = append(names, port.Name{Alias: string(spelling), Person: person.ID, Display: person.Name, Open: latest[person.ID].Open()})
		}
	}
	slices.SortFunc(names, func(a, b port.Name) int {
		if order := int(latest[b.Person].Number - latest[a.Person].Number); order != 0 {
			return order
		}
		return strings.Compare(a.Alias, b.Alias)
	})
	return names, nil
}
