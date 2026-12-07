package domain_test

import (
	"errors"
	"testing"
	"time"

	"gentalent/internal/nominations/domain"
)

func whoLimit(limit int) domain.Settings {
	settings := oneAtATime
	settings.WhoSearchDailyLimit = limit
	return settings
}

func searchWho(t *testing.T, group *domain.Group, by member, at time.Time) domain.WhoSearch {
	t.Helper()
	search, err := group.SearchWho(by.ID, "the woman who wrote the first computer program", at)
	if err != nil {
		t.Fatalf("%s's who search at %s: %v", by.Name, at, err)
	}
	if search.By != by.ID || search.Status != domain.WhoRequested || !search.StartedAt.Equal(at) {
		t.Fatalf("a started who search is requested, by its Member, at its time, got %+v", search)
	}
	return search
}

func TestWhoSearchesWithinDailyLimit(t *testing.T) {
	group := newGroup(t, whoLimit(2))
	first := searchWho(t, group, alex, today)
	second := searchWho(t, group, alex, today.Add(time.Hour))
	if first.Number == second.Number {
		t.Fatalf("each who search has its own number, got %d twice", first.Number)
	}

	before := snapshot(group)
	_, err := group.SearchWho(alex.ID, "the man who sailed around the world alone", today.Add(2*time.Hour))
	refused := refusal(t, err, domain.WhoSearchesWithinDailyLimit)
	if refused.Limit != 2 || !refused.Next.Equal(today.Add(24*time.Hour)) {
		t.Fatalf("the refusal names the limit and when the oldest counted search leaves the day, got limit %d, next %s", refused.Limit, refused.Next)
	}
	wantUnchanged(t, group, before)

	searchWho(t, group, blair, today.Add(2*time.Hour))

	if _, err := group.ClaimWhoSearches(); err != nil {
		t.Fatal(err)
	}
	if _, err := group.FailWhoSearch(first.Number); err != nil {
		t.Fatal(err)
	}
	_, err = group.SearchWho(alex.ID, "the man who sailed around the world alone", today.Add(3*time.Hour))
	refusal(t, err, domain.WhoSearchesWithinDailyLimit)

	searchWho(t, group, alex, today.Add(24*time.Hour))

	off := newGroup(t, whoLimit(0))
	_, err = off.SearchWho(alex.ID, "the woman who wrote the first computer program", today)
	if refused := refusal(t, err, domain.WhoSearchesWithinDailyLimit); refused.Limit != 0 {
		t.Fatalf("a limit of 0 allows no who searches, got limit %d", refused.Limit)
	}
}

func TestPublicFigureSpelledAsAPersonIsThatPerson(t *testing.T) {
	fixed := domain.Person{ID: ada.ID, Name: ada.Name, Spellings: []domain.Spelling{spelling("Ada Lovelase"), spelling(ada.Name)}}
	cast[ada.ID] = ada
	group, err := domain.NewGroup("group-test", memberIDs, whoLimit(5), []domain.Person{fixed}, []domain.Nomination{finalized(4, ada, domain.Certified)}, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	figure := func(name string) domain.PublicFigure {
		return domain.PublicFigure{Name: name, Spelling: spelling(name), Blurb: name + " did remarkable work.", Source: "https://example.org/" + string(spelling(name)), Photo: "/media/who/1/photo.jpg"}
	}
	receive := func(name string, forged domain.PersonID) domain.WhoSearch {
		t.Helper()
		search := searchWho(t, group, alex, today)
		if _, err := group.ReceivePublicFigure(search.Number, figure(name)); err == nil {
			t.Fatal("a public figure is received only by a claimed who search")
		}
		if _, err := group.ClaimWhoSearches(); err != nil {
			t.Fatal(err)
		}
		answer := figure(name)
		answer.Person = forged
		found, err := group.ReceivePublicFigure(search.Number, answer)
		if err != nil {
			t.Fatal(err)
		}
		if found.Status != domain.WhoFound || found.Figure.Name != name || found.Figure.Blurb == "" || found.Figure.Photo == "" {
			t.Fatalf("a received public figure is found with its blurb and photo, got %+v", found)
		}
		if _, err := group.ReceivePublicFigure(search.Number, answer); err == nil {
			t.Fatal("a who search receives its public figure once")
		}
		return found
	}

	if got := receive(ada.Name, grace.ID); got.Figure.Person != ada.ID {
		t.Fatalf("a public figure spelled as a Person is that Person, whatever the caller says, got %q", got.Figure.Person)
	}
	if got := receive("Ada Lovelase", ""); got.Figure.Person != ada.ID {
		t.Fatalf("an earlier spelling still names the Person, got %q", got.Figure.Person)
	}
	if got := receive(grace.Name, ada.ID); got.Figure.Person != "" {
		t.Fatalf("a public figure no spelling names is not a Person in the Group, got %q", got.Figure.Person)
	}
}

func TestWhoNominateDelayNotNegative(t *testing.T) {
	settings := whoLimit(5)
	settings.WhoNominateDelay = -time.Second
	var delayErr domain.WhoNominateDelayBelowZero
	if _, err := loaded(settings); !errors.As(err, &delayErr) {
		t.Fatalf("negative delay refused: %v", err)
	}
	settings.WhoNominateDelay = 0
	settings.WhoNominateWindow = -time.Hour
	var winErr domain.WhoNominateWindowBelowZero
	if _, err := loaded(settings); !errors.As(err, &winErr) {
		t.Fatalf("negative window refused: %v", err)
	}
}

func TestWhoLikeNominatesOnlyForTheSearcher(t *testing.T) {
	settings := whoLimit(5)
	settings.WhoNominateDelay = 30 * time.Second
	settings.WhoNominateWindow = 24 * time.Hour
	group := newGroup(t, settings)
	search := searchWho(t, group, alex, today)
	if _, err := group.ClaimWhoSearches(); err != nil {
		t.Fatal(err)
	}
	if _, err := group.ReceivePublicFigure(search.Number, domain.PublicFigure{
		Name: "Dorothy Vaughan", Spelling: spelling("Dorothy Vaughan"), Blurb: "NASA mathematician.", Photo: "/media/who/1/photo.jpg",
	}); err != nil {
		t.Fatal(err)
	}

	if err := group.CountWhoReactions(search.Number, map[domain.MemberID]domain.ReactionSignal{
		blair.ID: {Vote: domain.Yes, Emoji: "👍"},
		casey.ID: {Vote: domain.Yes, Emoji: "❤️"},
	}, today.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	outcomes, err := group.NominateLikedWhoSearches(today.Add(2 * time.Minute))
	if err != nil || len(outcomes) != 0 {
		t.Fatalf("other members liking must not trigger nomination: %+v, %v", outcomes, err)
	}
	if err := group.CountWhoReactions(search.Number, map[domain.MemberID]domain.ReactionSignal{
		alex.ID: {Vote: domain.Yes, Emoji: "👍"},
	}, today.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	got, _ := group.WhoSearch(search.Number)
	if got.ReactionStatus != domain.WhoReactionWaiting || !got.LikedAt.Equal(today.Add(2*time.Minute)) {
		t.Fatalf("searcher liking starts waiting timer: %+v", got)
	}
}

func TestWhoLikeNominatesAfterTheDelay(t *testing.T) {
	settings := whoLimit(5)
	settings.GroupOpenNominationLimit = 1
	settings.MemberOpenNominationLimit = 1
	settings.WhoNominateDelay = 30 * time.Second
	settings.WhoNominateWindow = 24 * time.Hour
	group := newGroup(t, settings)
	newFound := func(name string, at time.Time) domain.WhoSearch {
		t.Helper()
		s, err := group.SearchWho(alex.ID, "clue for "+name, at)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := group.ClaimWhoSearches(); err != nil {
			t.Fatal(err)
		}
		found, err := group.ReceivePublicFigure(s.Number, domain.PublicFigure{
			Name: name, Spelling: spelling(name), Blurb: "Remarkable pioneer.", Photo: "/media/who/photo.jpg",
		})
		if err != nil {
			t.Fatal(err)
		}
		return found
	}

	s1 := newFound("Dorothy Vaughan", today)
	t1 := today.Add(time.Minute)
	if err := group.CountWhoReactions(s1.Number, map[domain.MemberID]domain.ReactionSignal{
		alex.ID: {Vote: domain.Yes, Emoji: "👍"},
	}, t1); err != nil {
		t.Fatal(err)
	}
	if outcomes, err := group.NominateLikedWhoSearches(t1.Add(29 * time.Second)); err != nil || len(outcomes) != 0 {
		t.Fatalf("must not nominate before delay completes: %+v, %v", outcomes, err)
	}
	if err := group.CountWhoReactions(s1.Number, map[domain.MemberID]domain.ReactionSignal{
		alex.ID: {Vote: domain.Yes, Emoji: "❤️"},
	}, t1.Add(20*time.Second)); err != nil {
		t.Fatal(err)
	}
	if outcomes, err := group.NominateLikedWhoSearches(t1.Add(35 * time.Second)); err != nil || len(outcomes) != 0 {
		t.Fatalf("switching like emoji resets timer: %+v, %v", outcomes, err)
	}
	if err := group.CountWhoReactions(s1.Number, nil, t1.Add(40*time.Second)); err != nil {
		t.Fatal(err)
	}
	if got, _ := group.WhoSearch(s1.Number); got.ReactionStatus != domain.WhoReactionNone {
		t.Fatalf("unliking cancels wait: %+v", got)
	}
	t2 := t1.Add(time.Minute)
	if err := group.CountWhoReactions(s1.Number, map[domain.MemberID]domain.ReactionSignal{
		alex.ID: {Vote: domain.Yes, Emoji: "👍"},
	}, t2); err != nil {
		t.Fatal(err)
	}
	outcomes, err := group.NominateLikedWhoSearches(t2.Add(30 * time.Second))
	if err != nil || len(outcomes) != 1 || outcomes[0].Refusal != nil || outcomes[0].Nomination != 1 {
		t.Fatalf("expected nomination after delay, got %+v, %v", outcomes, err)
	}
	if nom, _ := group.Nomination(1); nom.Photos != domain.PhotosRequested || nom.Nominator != alex.ID {
		t.Fatalf("liked who nomination requests AI photos for searcher: %+v", nom)
	}

	s2 := newFound("Katherine Johnson", today.Add(5*time.Minute))
	t3 := today.Add(6 * time.Minute)
	if err := group.CountWhoReactions(s2.Number, map[domain.MemberID]domain.ReactionSignal{
		alex.ID: {Vote: domain.Yes, Emoji: "👍"},
	}, t3); err != nil {
		t.Fatal(err)
	}
	refused, err := group.NominateLikedWhoSearches(t3.Add(30 * time.Second))
	if err != nil || len(refused) != 1 || refused[0].Refusal == nil {
		t.Fatalf("group limit triggers one refusal outcome, got %+v, %v", refused, err)
	}
	if err := group.CountWhoReactions(s2.Number, map[domain.MemberID]domain.ReactionSignal{
		alex.ID: {Vote: domain.Yes, Emoji: "👍"},
	}, t3.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if repeat, err := group.NominateLikedWhoSearches(t3.Add(2 * time.Minute)); err != nil || len(repeat) != 0 {
		t.Fatalf("refused search stays quiet while reaction unchanged, got %+v, %v", repeat, err)
	}
	if err := group.CountWhoReactions(s2.Number, nil, t3.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got, _ := group.WhoSearch(s2.Number); got.ReactionStatus != domain.WhoReactionNone {
		t.Fatalf("unliking clears refused status, got %+v", got)
	}

	s3 := newFound("Grace Hopper", today.Add(10*time.Minute))
	if err := group.CountWhoReactions(s3.Number, map[domain.MemberID]domain.ReactionSignal{
		alex.ID: {Vote: domain.Yes, Emoji: "👍"},
	}, today.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if expired, err := group.NominateLikedWhoSearches(today.Add(25 * time.Hour)); err != nil || len(expired) != 0 {
		t.Fatalf("expired window clears wait without nominating: %+v, %v", expired, err)
	}
	if got, _ := group.WhoSearch(s3.Number); got.ReactionStatus != domain.WhoReactionNone {
		t.Fatalf("expired search clears reaction wait: %+v", got)
	}
}
