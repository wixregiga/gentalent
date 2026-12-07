package domain_test

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"
	_ "time/tzdata"

	"gentalent/internal/nominations/domain"
)

var (
	alan     = domain.Person{ID: "alanturing", Name: "Alan Turing"}
	margaret = domain.Person{ID: "margarethamilton", Name: "Margaret Hamilton"}
	marie    = domain.Person{ID: "mariecurie", Name: "Marie Curie"}
	hedy     = domain.Person{ID: "hedylamarr", Name: "Hedy Lamarr"}

	octoberDay  = time.Date(2026, 10, 12, 15, 0, 0, 0, time.UTC)
	novemberDay = time.Date(2026, 11, 10, 15, 0, 0, 0, time.UTC)
	decemberDay = time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	showTime    = time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC)

	everyone = []domain.Person{ada, grace, katherine, dorothy, alan, margaret, marie, hedy}
)

func awardSettings(pacing domain.AwardShowPacing) domain.Settings {
	settings := severalAtOnce
	settings.Creator = alex.ID
	settings.AwardShowPacing = pacing
	return settings
}

func certifiedAt(number domain.NominationNumber, person domain.Person, at time.Time) domain.Nomination {
	nomination := finalized(number, person, domain.Certified)
	nomination.FinalizedAt = at
	return nomination
}

func certifiedIn(at time.Time, people ...domain.Person) []domain.Nomination {
	history := make([]domain.Nomination, len(people))
	for i, person := range people {
		history[i] = certifiedAt(domain.NominationNumber(i+1), person, at.Add(time.Duration(i)*time.Hour))
	}
	return history
}

func awardGroup(t *testing.T, settings domain.Settings, shows []domain.AwardShow, history ...domain.Nomination) *domain.Group {
	t.Helper()
	group, err := domain.NewGroup("group-test", memberIDs, settings, personsOf(history), history, nil, nil, nil, nil, shows, nil)
	if err != nil {
		t.Fatalf("NewGroup: %v", err)
	}
	return group
}

func startShow(t *testing.T, group *domain.Group, by domain.MemberID, kind domain.AwardShowKind, period string, at time.Time, seed int64) (domain.AwardShow, *domain.FaceOff) {
	t.Helper()
	outcome, err := group.StartAwardShow(by, kind, period, at, seed)
	if err != nil {
		t.Fatalf("StartAwardShow(%s %q): %v", kind, period, err)
	}
	show := showNumbered(t, group, outcome.Show)
	if outcome.Opened == 0 {
		return show, nil
	}
	opened := faceOffNumbered(t, group, outcome.Opened)
	return show, &opened
}

func showNumbered(t *testing.T, group *domain.Group, number domain.AwardShowNumber) domain.AwardShow {
	t.Helper()
	show, ok := group.AwardShow(number)
	if !ok {
		t.Fatalf("AwardShow %d does not exist", number)
	}
	return show
}

func faceOffNumbered(t *testing.T, group *domain.Group, number domain.FaceOffNumber) domain.FaceOff {
	t.Helper()
	faceOff, ok := group.FaceOff(number)
	if !ok {
		t.Fatalf("FaceOff %d does not exist", number)
	}
	return faceOff
}

func voteFaceOff(t *testing.T, group *domain.Group, at time.Time, choices map[domain.MemberID]domain.FaceOffChoice) {
	t.Helper()
	for _, voter := range slices.Sorted(maps.Keys(choices)) {
		if _, err := group.CastFaceOffVote(voter, 0, choices[voter], at); err != nil {
			t.Fatalf("CastFaceOffVote(%s): %v", voter, err)
		}
	}
}

func playOut(t *testing.T, group *domain.Group, voters []domain.MemberID, from time.Time) time.Time {
	t.Helper()
	at := from
	for range 64 {
		if _, active := group.ActiveAwardShow(); !active {
			return at
		}
		if _, open := group.OpenFaceOff(); !open {
			if _, _, err := group.SummonNextFaceOff(voters[0], at); err != nil {
				t.Fatalf("SummonNextFaceOff: %v", err)
			}
		}
		choices := map[domain.MemberID]domain.FaceOffChoice{}
		for _, voter := range voters {
			choices[voter] = domain.ChoiceFirst
		}
		voteFaceOff(t, group, at, choices)
		at = at.Add(domain.ResultDelay)
		if _, closed, err := group.CloseDueFaceOff(at, 7); err != nil || !closed {
			t.Fatalf("CloseDueFaceOff after every vote: closed=%v err=%v", closed, err)
		}
		at = at.Add(time.Minute)
	}
	t.Fatal("the AwardShow never finished")
	return at
}

func openFaceOff(t *testing.T, group *domain.Group) domain.FaceOff {
	t.Helper()
	faceOff, ok := group.OpenFaceOff()
	if !ok {
		t.Fatal("no FaceOff is open")
	}
	return faceOff
}

func TestOneActiveAwardShowPerGroup(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace, alan)...)
	first, _ := startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)

	_, err := group.StartAwardShow(alex.ID, domain.AwardAllTime, "", showTime.Add(time.Hour), 2)
	refused := refusal(t, err, domain.OneActiveAwardShowPerGroup)
	if refused.AwardShow != first.Number || refused.Period != "2026-11" {
		t.Fatalf("the refusal must name the active AwardShow, got %+v", refused)
	}
	if len(group.AwardShows()) != 1 || len(group.FaceOffs()) != 2 {
		t.Fatalf("a refused start changed the Group: %d shows, %d face-offs", len(group.AwardShows()), len(group.FaceOffs()))
	}

	if _, err := group.CancelAwardShow(alex.ID, showTime.Add(2*time.Hour)); err != nil {
		t.Fatalf("CancelAwardShow: %v", err)
	}
	startShow(t, group, alex.ID, domain.AwardAllTime, "", showTime.Add(3*time.Hour), 3)

	history := certifiedIn(novemberDay, ada, grace)
	twoActive := []domain.AwardShow{
		{Number: 1, Kind: domain.AwardAllTime, Status: domain.AwardShowActive, Entrants: []domain.PersonID{ada.ID, grace.ID}},
		{Number: 2, Kind: domain.AwardMonthly, Period: "2026-11", Status: domain.AwardShowActive, Entrants: []domain.PersonID{ada.ID, grace.ID}},
	}
	_, err = domain.NewGroup("group-test", memberIDs, awardSettings(domain.AwardPacingRandom), personsOf(history), history, nil, nil, nil, nil, twoActive, nil)
	if refused := refusal(t, err, domain.OneActiveAwardShowPerGroup); refused.AwardShow != 1 {
		t.Fatalf("loading two active AwardShows must name the first, got %+v", refused)
	}
}

func TestOneOpenFaceOffPerAwardShow(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingRandom), nil, certifiedIn(novemberDay, ada, grace, alan)...)
	_, startedOpen := startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	if startedOpen == nil || startedOpen.Status != domain.FaceOffOpen || !startedOpen.OpenedAt.Equal(showTime) {
		t.Fatalf("an on-demand AwardShow opens its first FaceOff at once, got %+v", startedOpen)
	}

	_, _, err := group.SummonNextFaceOff(blair.ID, showTime.Add(time.Minute))
	refused := refusal(t, err, domain.OneOpenFaceOffPerAwardShow)
	if refused.FaceOff != startedOpen.Number {
		t.Fatalf("the refusal must name the open FaceOff %d, got %+v", startedOpen.Number, refused)
	}

	at := showTime.Add(time.Hour)
	voteFaceOff(t, group, at, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceFirst, blair.ID: domain.ChoiceFirst, casey.ID: domain.ChoiceSecond})
	closed, ok, err := group.CloseDueFaceOff(at.Add(domain.ResultDelay), 9)
	if err != nil || !ok {
		t.Fatalf("CloseDueFaceOff: ok=%v err=%v", ok, err)
	}
	if closed.NextOpened != 0 || closed.NextScheduled == 0 {
		t.Fatalf("random pacing schedules the next FaceOff instead of opening it, got %+v", closed)
	}
	_, summoned, err := group.SummonNextFaceOff(blair.ID, at.Add(2*time.Minute))
	if err != nil || summoned.Number != closed.NextScheduled || summoned.Status != domain.FaceOffOpen {
		t.Fatalf("once FaceOff %d closes the next may be summoned: %+v, %v", closed.Closed, summoned, err)
	}

	history := certifiedIn(novemberDay, ada, grace, alan)
	show := []domain.AwardShow{{Number: 1, Kind: domain.AwardAllTime, Status: domain.AwardShowActive, Entrants: []domain.PersonID{ada.ID, grace.ID, alan.ID}}}
	faceOffs := []domain.FaceOff{
		{Number: 1, Show: 1, Round: 1, Slot: 1, First: grace.ID, Second: alan.ID, Status: domain.FaceOffOpen},
		{Number: 2, Show: 1, Round: 2, First: ada.ID, SecondFrom: 1, Status: domain.FaceOffOpen},
	}
	_, err = domain.NewGroup("group-test", memberIDs, awardSettings(domain.AwardPacingRandom), personsOf(history), history, nil, nil, nil, nil, show, faceOffs)
	refusal(t, err, domain.OneOpenFaceOffPerAwardShow)
}

func TestOneCompletedAwardShowPerPeriod(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace, alan)...)
	startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	at := playOut(t, group, memberIDs, showTime)

	_, err := group.StartAwardShow(alex.ID, domain.AwardMonthly, "2026-11", at, 2)
	refused := refusal(t, err, domain.OneCompletedAwardShowPerPeriod)
	if refused.AwardShow != 1 || refused.Period != "2026-11" {
		t.Fatalf("the refusal must name the completed AwardShow and its period, got %+v", refused)
	}
	startShow(t, group, alex.ID, domain.AwardAllTime, "", at, 3)
	playOut(t, group, memberIDs, at)
	startShow(t, group, alex.ID, domain.AwardAllTime, "", at.Add(time.Hour), 4)

	cancelled := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace)...)
	startShow(t, cancelled, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	if _, err := cancelled.CancelAwardShow(alex.ID, showTime.Add(time.Hour)); err != nil {
		t.Fatalf("CancelAwardShow: %v", err)
	}
	rerun, _ := startShow(t, cancelled, alex.ID, domain.AwardMonthly, "2026-11", showTime.Add(2*time.Hour), 2)
	if rerun.Number != 2 || rerun.Period != "2026-11" {
		t.Fatalf("a cancelled period runs again, got %+v", rerun)
	}

	history := certifiedIn(novemberDay, ada, grace)
	twice := []domain.AwardShow{
		{Number: 1, Kind: domain.AwardMonthly, Period: "2026-11", Status: domain.AwardShowCompleted, Champion: ada.ID},
		{Number: 2, Kind: domain.AwardMonthly, Period: "2026-11", Status: domain.AwardShowCompleted, Champion: grace.ID},
	}
	_, err = domain.NewGroup("group-test", memberIDs, awardSettings(domain.AwardPacingRandom), personsOf(history), history, nil, nil, nil, nil, twice, nil)
	refusal(t, err, domain.OneCompletedAwardShowPerPeriod)
}

func TestFaceOffWindowAtLeastOneHour(t *testing.T) {
	settings := awardSettings(domain.AwardPacingRandom)
	settings.FaceOffWindow = 30 * time.Minute
	_, err := loaded(settings)
	var short domain.FaceOffWindowBelowAnHour
	if !errors.As(err, &short) || short.Value != 30*time.Minute {
		t.Fatalf("a 30 minute FaceOff window must be refused, got %v", err)
	}
	settings.FaceOffWindow = time.Hour
	if _, err := loaded(settings); err != nil {
		t.Fatalf("a one hour FaceOff window is allowed: %v", err)
	}
}

func TestAwardShowSettingsValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*domain.Settings)
		target any
	}{
		{"unknown pacing", func(s *domain.Settings) { s.AwardShowPacing = "weekly" }, new(domain.InvalidAwardShowPacing)},
		{"unknown tiebreak", func(s *domain.Settings) { s.AwardShowTiebreak = "loudest" }, new(domain.InvalidTiebreakPolicy)},
		{"negative pacing span", func(s *domain.Settings) { s.AwardShowPacingSpan = -time.Hour }, new(domain.AwardShowPacingSpanBelowZero)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings := awardSettings(domain.AwardPacingRandom)
			tc.change(&settings)
			if _, err := loaded(settings); !errors.As(err, tc.target) {
				t.Fatalf("want %T, got %v", tc.target, err)
			}
		})
	}

	settings := awardSettings("")
	group := awardGroup(t, settings, nil, certifiedIn(novemberDay, ada, grace)...)
	if group.Timezone() != time.UTC {
		t.Fatalf("the default timezone is UTC, got %v", group.Timezone())
	}
	started, _ := startShow(t, group, "", domain.AwardMonthly, "2026-11", showTime, 1)
	if started.Pacing != domain.AwardPacingRandom || !started.PacingDeadline.Equal(showTime.Add(domain.DefaultAwardShowPacingSpan)) {
		t.Fatalf("unset pacing defaults to random over 28 days, got %+v", started)
	}
}

func TestAwardShowNeedsAtLeastTwoEntrants(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil,
		certifiedAt(1, ada, novemberDay), certifiedAt(2, grace, octoberDay), finalized(3, alan, domain.Rejected))
	_, err := group.StartAwardShow(alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	refused := refusal(t, err, domain.AwardShowNeedsAtLeastTwoEntrants)
	if refused.Room != 1 {
		t.Fatalf("the refusal must count the one eligible Person, got %+v", refused)
	}
	if len(group.AwardShows()) != 0 {
		t.Fatal("a refused start must not record an AwardShow")
	}
	if err := group.AssertAwardShowNeedsAtLeastTwoEntrants([]domain.PersonID{ada.ID, ada.ID}); err == nil {
		t.Fatal("the same Person twice is one entrant")
	}
	if err := group.AssertAwardShowNeedsAtLeastTwoEntrants([]domain.PersonID{ada.ID, grace.ID}); err != nil {
		t.Fatalf("two distinct Persons are enough: %v", err)
	}
	started, _ := startShow(t, group, alex.ID, domain.AwardAllTime, "", showTime, 1)
	if len(started.Entrants) != 2 {
		t.Fatalf("the all-time pool holds every certified Person, got %v", started.Entrants)
	}
}

func TestAwardShowEntersOnlyCertifiedPersons(t *testing.T) {
	rejected := finalized(3, alan, domain.Rejected)
	rejected.FinalizedAt = novemberDay
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil,
		certifiedAt(1, ada, novemberDay), certifiedAt(2, grace, novemberDay.Add(time.Hour)), rejected,
		open(4, katherine, blair), certifiedAt(5, dorothy, octoberDay))
	started, _ := startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	entrants := slices.Sorted(slices.Values(started.Entrants))
	if !slices.Equal(entrants, []domain.PersonID{ada.ID, grace.ID}) {
		t.Fatalf("only Persons certified in November enter, got %v", entrants)
	}

	for _, outsider := range []domain.PersonID{alan.ID, katherine.ID, dorothy.ID} {
		refused := refusal(t, group.AssertAwardShowEntersOnlyCertifiedPersons(domain.AwardMonthly, "2026-11", []domain.PersonID{ada.ID, outsider}), domain.AwardShowEntersOnlyCertifiedPersons)
		if refused.Ref.Person != outsider || refused.Period != "2026-11" {
			t.Fatalf("the refusal must name %s, got %+v", outsider, refused)
		}
	}
	if err := group.AssertAwardShowEntersOnlyCertifiedPersons(domain.AwardAllTime, "", []domain.PersonID{dorothy.ID, ada.ID}); err != nil {
		t.Fatalf("an all-time AwardShow enters Persons certified in any month: %v", err)
	}
}

func TestYearlyAwardShowEntersMonthlyChampions(t *testing.T) {
	history := []domain.Nomination{
		certifiedAt(1, ada, octoberDay),
		certifiedAt(2, grace, novemberDay),
		certifiedAt(3, alan, novemberDay.Add(time.Hour)),
		certifiedAt(4, katherine, time.Date(2025, 12, 5, 12, 0, 0, 0, time.UTC)),
		certifiedAt(5, dorothy, time.Date(2025, 12, 6, 12, 0, 0, 0, time.UTC)),
	}
	shows := []domain.AwardShow{
		{Number: 1, Kind: domain.AwardMonthly, Period: "2025-12", Status: domain.AwardShowCompleted, Champion: katherine.ID, Entrants: []domain.PersonID{katherine.ID, dorothy.ID}},
		{Number: 2, Kind: domain.AwardMonthly, Period: "2026-10", Status: domain.AwardShowCompleted, Champion: ada.ID, Entrants: []domain.PersonID{ada.ID, dorothy.ID}},
		{Number: 3, Kind: domain.AwardMonthly, Period: "2026-11", Status: domain.AwardShowCompleted, Champion: grace.ID, Entrants: []domain.PersonID{grace.ID, alan.ID}},
		{Number: 4, Kind: domain.AwardMonthly, Period: "2026-09", Status: domain.AwardShowCancelled, Entrants: []domain.PersonID{dorothy.ID, alan.ID}},
	}
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), shows, history...)
	started, _ := startShow(t, group, alex.ID, domain.AwardYearly, "2026", showTime, 1)
	if entrants := slices.Sorted(slices.Values(started.Entrants)); !slices.Equal(entrants, []domain.PersonID{ada.ID, grace.ID}) {
		t.Fatalf("only 2026 monthly champions enter the 2026 yearly AwardShow, got %v", entrants)
	}
	refused := refusal(t, group.AssertYearlyAwardShowEntersMonthlyChampions(domain.AwardYearly, "2026", []domain.PersonID{ada.ID, alan.ID}), domain.YearlyAwardShowEntersMonthlyChampions)
	if refused.Ref.Person != alan.ID {
		t.Fatalf("the refusal must name Alan Turing, got %+v", refused)
	}
	if err := group.AssertYearlyAwardShowEntersMonthlyChampions(domain.AwardMonthly, "2026-11", []domain.PersonID{alan.ID}); err != nil {
		t.Fatalf("a monthly AwardShow is not limited to champions: %v", err)
	}
}

func TestOnDemandAwardShowStartedOnlyByCreator(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace)...)
	_, err := group.StartAwardShow(blair.ID, domain.AwardAllTime, "", showTime, 1)
	refusal(t, err, domain.OnDemandAwardShowStartedOnlyByCreator)
	if len(group.AwardShows()) != 0 {
		t.Fatal("a refused start must not record an AwardShow")
	}
	startShow(t, group, alex.ID, domain.AwardAllTime, "", showTime, 1)

	settings := awardSettings(domain.AwardPacingImmediate)
	settings.Creator = ""
	uncreated := awardGroup(t, settings, nil, certifiedIn(novemberDay, ada, grace)...)
	_, err = uncreated.StartAwardShow(alex.ID, domain.AwardAllTime, "", showTime, 1)
	refusal(t, err, domain.OnDemandAwardShowStartedOnlyByCreator)
	if _, err := uncreated.StartAwardShow("", domain.AwardMonthly, "2026-11", showTime, 1); err != nil {
		t.Fatalf("a scheduled AwardShow needs no creator: %v", err)
	}
}

func TestAwardShowCancelledOnlyByCreator(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace, alan, katherine)...)
	started, _ := startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)

	_, err := group.CancelAwardShow(blair.ID, showTime.Add(time.Hour))
	refusal(t, err, domain.AwardShowCancelledOnlyByCreator)
	if _, active := group.ActiveAwardShow(); !active {
		t.Fatal("a refused cancel must leave the AwardShow running")
	}

	cancelled, err := group.CancelAwardShow(alex.ID, showTime.Add(time.Hour))
	if err != nil || cancelled.Status != domain.AwardShowCancelled || !cancelled.EndedAt.Equal(showTime.Add(time.Hour)) {
		t.Fatalf("the creator cancels the AwardShow: %+v, %v", cancelled, err)
	}
	for _, faceOff := range group.FaceOffsOf(started.Number) {
		if faceOff.Status != domain.FaceOffCancelled {
			t.Fatalf("every undecided FaceOff is cancelled with its AwardShow, got %+v", faceOff)
		}
	}
	_, err = group.CancelAwardShow(alex.ID, showTime.Add(2*time.Hour))
	refusal(t, err, domain.NoActiveAwardShow)
}

func TestScheduledFaceOffOpensWhenDue(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingRandom), nil, certifiedIn(novemberDay, ada, grace, alan, katherine)...)
	started, startedOpen := startShow(t, group, "", domain.AwardMonthly, "2026-11", showTime, 42)
	if startedOpen != nil {
		t.Fatalf("a randomly paced scheduled AwardShow opens nothing at once, got %+v", startedOpen)
	}
	waiting, ok := group.WaitingFaceOff()
	if !ok {
		t.Fatal("the first FaceOff must wait for its time")
	}
	latest := started.PacingDeadline.Add(-3 * group.FaceOffWindow())
	if waiting.ScheduledAt.Before(showTime.Add(domain.FaceOffMinimumGap)) || waiting.ScheduledAt.After(latest) {
		t.Fatalf("FaceOff %d is scheduled at %v, outside [%v, %v]", waiting.Number, waiting.ScheduledAt, showTime.Add(domain.FaceOffMinimumGap), latest)
	}

	if _, _, opened, err := group.OpenDueFaceOff(waiting.ScheduledAt.Add(-time.Second)); opened || err != nil {
		t.Fatalf("a FaceOff must not open before its time: opened=%v err=%v", opened, err)
	}
	refused := refusal(t, group.AssertScheduledFaceOffOpensWhenDue(waiting, showTime), domain.ScheduledFaceOffOpensWhenDue)
	if !refused.Next.Equal(waiting.ScheduledAt) || refused.FaceOff != waiting.Number {
		t.Fatalf("the refusal must carry the scheduled time, got %+v", refused)
	}
	_, opened, ok, err := group.OpenDueFaceOff(waiting.ScheduledAt)
	if err != nil || !ok || opened.Number != waiting.Number || !opened.OpenedAt.Equal(waiting.ScheduledAt) {
		t.Fatalf("the FaceOff opens once its time arrives: %+v, ok=%v, err=%v", opened, ok, err)
	}

	at := waiting.ScheduledAt.Add(time.Hour)
	voteFaceOff(t, group, at, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceSecond, blair.ID: domain.ChoiceSecond, casey.ID: domain.ChoiceSecond})
	closed, _, err := group.CloseDueFaceOff(at.Add(domain.ResultDelay), 5)
	if err != nil || closed.NextScheduled == 0 {
		t.Fatalf("closing a FaceOff schedules the next: %+v, %v", closed, err)
	}
	next := faceOffNumbered(t, group, closed.NextScheduled)
	if !next.ScheduledAt.After(at) || next.ScheduledAt.After(started.PacingDeadline.Add(-2*group.FaceOffWindow())) {
		t.Fatalf("the next FaceOff is scheduled at %v, which leaves no room before %v", next.ScheduledAt, started.PacingDeadline)
	}
	if _, _, opened, _ := group.OpenDueFaceOff(at.Add(2 * domain.ResultDelay)); opened {
		t.Fatal("the next FaceOff must wait for its own time")
	}
	_, summoned, err := group.SummonNextFaceOff(casey.ID, at.Add(2*domain.ResultDelay))
	if err != nil || summoned.Number != next.Number || !summoned.OpenedAt.Equal(at.Add(2*domain.ResultDelay)) {
		t.Fatalf("any Member summons the waiting FaceOff early: %+v, %v", summoned, err)
	}
}

func TestFaceOffVotesChangeUntilClose(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingRandom), nil, certifiedIn(novemberDay, ada, grace, alan)...)
	startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	at := showTime.Add(time.Minute)

	for _, step := range []struct {
		choice domain.FaceOffChoice
		change domain.VoteChange
	}{
		{domain.ChoiceFirst, domain.VoteRecorded},
		{domain.ChoiceSecond, domain.VoteChanged},
		{domain.ChoiceNone, domain.VoteCleared},
	} {
		outcome, err := group.CastFaceOffVote(alex.ID, 0, step.choice, at)
		if err != nil || outcome.Change != step.change {
			t.Fatalf("voting %q: want %s, got %+v, %v", step.choice, step.change, outcome, err)
		}
		if got := openFaceOff(t, group).Votes[alex.ID]; got != step.choice {
			t.Fatalf("the FaceOff holds %q, want %q", got, step.choice)
		}
	}
	if _, err := group.CastFaceOffVote(alex.ID, 0, "third", at); !errors.As(err, new(domain.InvalidFaceOffChoice)) {
		t.Fatalf("an unknown choice is refused, got %v", err)
	}
	if _, err := group.CastFaceOffVote("member-stranger", 0, domain.ChoiceFirst, at); err == nil {
		t.Fatal("only Members vote")
	}

	faceOff := openFaceOff(t, group)
	expired := faceOff.OpenedAt.Add(group.FaceOffWindow())
	_, err := group.CastFaceOffVote(blair.ID, 0, domain.ChoiceFirst, expired)
	refusal(t, err, domain.FaceOffVotesChangeUntilClose)

	voteFaceOff(t, group, at, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceFirst, blair.ID: domain.ChoiceFirst, casey.ID: domain.ChoiceFirst})
	changed, err := group.CastFaceOffVote(casey.ID, 0, domain.ChoiceSecond, at.Add(30*time.Second))
	if err != nil || changed.Change != domain.VoteChanged || !changed.AllVoted {
		t.Fatalf("a vote changes after everyone voted until the FaceOff closes: %+v, %v", changed, err)
	}
	if _, ok, err := group.CloseDueFaceOff(at.Add(domain.ResultDelay), 1); !ok || err != nil {
		t.Fatalf("CloseDueFaceOff: ok=%v err=%v", ok, err)
	}
	closed, _ := group.FaceOff(faceOff.Number)
	refusal(t, group.AssertFaceOffVotesChangeUntilClose(closed, at.Add(domain.ResultDelay)), domain.FaceOffVotesChangeUntilClose)
	_, err = group.CastFaceOffVote(casey.ID, 0, domain.ChoiceFirst, at.Add(2*domain.ResultDelay))
	refusal(t, err, domain.NoOpenFaceOff)
}

func TestRemovedFaceOffReactionClearsOnlyItsVote(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingRandom), nil, certifiedIn(novemberDay, ada, grace, alan)...)
	startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	number := openFaceOff(t, group).Number
	at := showTime.Add(time.Minute)

	if _, err := group.CastFaceOffVote(alex.ID, 0, domain.ChoiceFirst, at); err != nil {
		t.Fatal(err)
	}
	outcomes, err := group.CountFaceOffReactions(number, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceSecond, blair.ID: domain.ChoiceSecond}, at)
	if err != nil || len(outcomes) != 2 {
		t.Fatalf("two reactions cast two votes, got %+v, %v", outcomes, err)
	}
	if _, err := group.CastFaceOffVote(alex.ID, 0, domain.ChoiceFirst, at); err != nil {
		t.Fatal(err)
	}
	outcomes, err = group.CountFaceOffReactions(number, map[domain.MemberID]domain.FaceOffChoice{}, at.Add(time.Minute))
	if err != nil || len(outcomes) != 1 || outcomes[0].Member != blair.ID || outcomes[0].Change != domain.VoteCleared {
		t.Fatalf("removing both reactions clears only Blair's reaction vote, got %+v, %v", outcomes, err)
	}
	faceOff := openFaceOff(t, group)
	if faceOff.Votes[alex.ID] != domain.ChoiceFirst || faceOff.Votes[blair.ID] != domain.ChoiceNone {
		t.Fatalf("Alex's text vote stays and Blair's reaction vote clears, got %v", faceOff.Votes)
	}
	if len(faceOff.Reactions) != 0 {
		t.Fatalf("the removed reactions are forgotten, got %v", faceOff.Reactions)
	}
	refusal(t, group.AssertRemovedFaceOffReactionClearsOnlyItsVote(faceOff, alex.ID, domain.ChoiceSecond), domain.RemovedFaceOffReactionClearsOnlyItsVote)

	if outcomes, err := group.CountFaceOffReactions(number+100, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceFirst}, at); err != nil || outcomes != nil {
		t.Fatalf("reactions on an unknown FaceOff change nothing, got %+v, %v", outcomes, err)
	}

	if _, err := group.CastFaceOffVote(casey.ID, number, domain.ChoiceFirst, at); err != nil {
		t.Fatal(err)
	}
	same := map[domain.MemberID]domain.FaceOffChoice{casey.ID: domain.ChoiceFirst}
	if outcomes, err := group.CountFaceOffReactions(number, same, at.Add(2*time.Minute)); err != nil || len(outcomes) != 0 {
		t.Fatalf("a reaction that repeats a typed vote casts nothing, got %+v, %v", outcomes, err)
	}
	if source := openFaceOff(t, group).VoteSources[casey.ID]; source != domain.VoteByText {
		t.Fatalf("Casey's vote still comes from what she typed, got %q", source)
	}
	if outcomes, err := group.CountFaceOffReactions(number, map[domain.MemberID]domain.FaceOffChoice{}, at.Add(3*time.Minute)); err != nil || len(outcomes) != 0 {
		t.Fatalf("removing that reaction clears nothing, got %+v, %v", outcomes, err)
	}
	if vote := openFaceOff(t, group).Votes[casey.ID]; vote != domain.ChoiceFirst {
		t.Fatalf("Casey typed !1, added and removed 1️⃣, and her typed vote stays, got %q", vote)
	}
}

func TestCountFaceOffSourceReactionsTracksSourcesAndConflicts(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingRandom), nil, certifiedIn(novemberDay, ada, grace, alan)...)
	startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	number := openFaceOff(t, group).Number
	at := showTime.Add(time.Minute)

	if _, err := group.CountFaceOffSourceReactions(number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
		domain.ReactionOnCard: {alex.ID: domain.ReactionFirst},
		domain.ReactionOnText: {blair.ID: domain.ReactionSecond},
	}, at); err != nil {
		t.Fatal(err)
	}
	split := openFaceOff(t, group)
	if split.Votes[alex.ID] != domain.ChoiceFirst || split.Votes[blair.ID] != domain.ChoiceSecond {
		t.Fatalf("split source reactions count per source, got votes=%v sources=%v", split.Votes, split.ReactionSources)
	}
	if _, err := group.CountFaceOffSourceReactions(number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
		domain.ReactionOnText: {alex.ID: domain.ReactionSecond, blair.ID: domain.ReactionSecond},
	}, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	conflict := openFaceOff(t, group)
	if conflict.Votes[alex.ID] != domain.ChoiceNone || conflict.Votes[blair.ID] != domain.ChoiceSecond {
		t.Fatalf("opposite reaction on text while card is unobserved must clear conflicting reaction vote, got %v", conflict.Votes)
	}
	if _, err := group.CountFaceOffSourceReactions(number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
		domain.ReactionOnCard: {},
	}, at.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	cardCleared := openFaceOff(t, group)
	if cardCleared.Votes[alex.ID] != domain.ChoiceSecond || cardCleared.Votes[blair.ID] != domain.ChoiceSecond {
		t.Fatalf("clearing card while text stays unobserved preserves text reactions, got %v", cardCleared.Votes)
	}
	if _, err := group.CountFaceOffSourceReactions(number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
		domain.ReactionOnCard: {alex.ID: domain.ReactionFirst},
		domain.ReactionOnText: {alex.ID: domain.ReactionConflict, blair.ID: domain.ReactionSecond},
	}, at.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	sameMsgConflict := openFaceOff(t, group)
	if sameMsgConflict.Votes[alex.ID] != domain.ChoiceNone || sameMsgConflict.Votes[blair.ID] != domain.ChoiceSecond {
		t.Fatalf("same-message conflict on text must cancel ReactionFirst on card, got votes=%v sources=%v", sameMsgConflict.Votes, sameMsgConflict.ReactionSources)
	}
	if _, err := group.CountFaceOffSourceReactions(number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
		domain.ReactionOnText: {blair.ID: domain.ReactionSecond},
	}, at.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	resolved := openFaceOff(t, group)
	if resolved.Votes[alex.ID] != domain.ChoiceFirst || resolved.Votes[blair.ID] != domain.ChoiceSecond {
		t.Fatalf("clearing text conflict resolves Alex back to card ReactionFirst, got %v", resolved.Votes)
	}
}

func TestCountFaceOffSourceReactionsCountsUntilFaceOffCloses(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace)...)
	startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	opened := openFaceOff(t, group)
	at := showTime.Add(time.Minute)

	if _, err := group.CountFaceOffSourceReactions(opened.Number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
		domain.ReactionOnText: {
			alex.ID:  domain.ReactionFirst,
			blair.ID: domain.ReactionFirst,
			casey.ID: domain.ReactionFirst,
		},
	}, at); err != nil {
		t.Fatal(err)
	}
	deadline := at.Add(domain.ResultDelay)
	switchedAt := deadline.Add(2 * time.Second)
	outcomes, err := group.CountFaceOffSourceReactions(opened.Number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
		domain.ReactionOnText: {
			alex.ID:  domain.ReactionFirst,
			blair.ID: domain.ReactionSecond,
			casey.ID: domain.ReactionSecond,
		},
	}, switchedAt)
	if err != nil || len(outcomes) != 2 {
		t.Fatalf("reactions counted on the closing poll before CloseDueFaceOff must still update votes, got %+v, %v", outcomes, err)
	}
	closedOutcome, closed, err := group.CloseDueFaceOff(switchedAt, 1)
	if err != nil || !closed || closedOutcome.Winner != opened.Second {
		t.Fatalf("CloseDueFaceOff must decide using updated switched majority (%s), got %+v ok=%v err=%v", opened.Second, closedOutcome, closed, err)
	}
	afterClose, err := group.CountFaceOffSourceReactions(opened.Number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
		domain.ReactionOnText: {alex.ID: domain.ReactionSecond, blair.ID: domain.ReactionSecond, casey.ID: domain.ReactionSecond},
	}, switchedAt.Add(time.Minute))
	if err != nil || afterClose != nil {
		t.Fatalf("reactions after FaceOff closes must be ignored, got %+v, %v", afterClose, err)
	}
}

func TestFaceOffVoteCountsOnlyOnTheFaceOffItNames(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace, alan, katherine)...)
	startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	opened := openFaceOff(t, group)
	at := showTime.Add(time.Minute)

	_, err := group.CastFaceOffVote(alex.ID, opened.Number+1, domain.ChoiceFirst, at)
	if refused := refusal(t, err, domain.NoOpenFaceOff); refused.FaceOff != opened.Number+1 {
		t.Fatalf("the refusal names the FaceOff the vote was for, got %+v", refused)
	}
	_, err = group.CastFaceOffVote(alex.ID, opened.Number, domain.ChoiceFirst, opened.OpenedAt.Add(-time.Second))
	if refused := refusal(t, err, domain.NoOpenFaceOff); refused.FaceOff != opened.Number {
		t.Fatalf("a vote sent before the FaceOff opened is refused for that FaceOff, got %+v", refused)
	}
	if votes := openFaceOff(t, group).Votes; len(votes) != 0 {
		t.Fatalf("refused votes count nowhere, got %v", votes)
	}
	outcome, err := group.CastFaceOffVote(alex.ID, opened.Number, domain.ChoiceFirst, at)
	if err != nil || outcome.FaceOff != opened.Number || outcome.Change != domain.VoteRecorded {
		t.Fatalf("a vote naming the open FaceOff counts, got %+v, %v", outcome, err)
	}
	if source := openFaceOff(t, group).VoteSources[alex.ID]; source != domain.VoteByText {
		t.Fatalf("a typed vote is a text vote, got %q", source)
	}
}

func TestFaceOffClosedWhenDue(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingRandom), nil, certifiedIn(novemberDay, ada, grace, alan, katherine)...)
	startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	faceOff := openFaceOff(t, group)

	voteFaceOff(t, group, showTime.Add(time.Hour), map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceFirst, blair.ID: domain.ChoiceSecond})
	if _, closed, err := group.CloseDueFaceOff(showTime.Add(23*time.Hour), 1); closed || err != nil {
		t.Fatalf("a FaceOff missing a vote stays open within its window: closed=%v err=%v", closed, err)
	}
	everyVote := showTime.Add(23 * time.Hour)
	voteFaceOff(t, group, everyVote, map[domain.MemberID]domain.FaceOffChoice{casey.ID: domain.ChoiceFirst})
	if _, closed, _ := group.CloseDueFaceOff(everyVote.Add(59*time.Second), 1); closed {
		t.Fatal("a FaceOff stays open for a minute after the last vote")
	}
	refused := refusal(t, group.AssertFaceOffClosedWhenDue(openFaceOff(t, group), everyVote.Add(59*time.Second)), domain.FaceOffClosedWhenDue)
	if !refused.Next.Equal(everyVote.Add(domain.ResultDelay)) {
		t.Fatalf("the refusal carries when the FaceOff closes, got %v", refused.Next)
	}
	outcome, closed, err := group.CloseDueFaceOff(everyVote.Add(domain.ResultDelay), 1)
	if err != nil || !closed || outcome.Closed != faceOff.Number || !faceOffNumbered(t, group, outcome.Closed).DecidedAt.Equal(everyVote.Add(domain.ResultDelay)) {
		t.Fatalf("a FaceOff closes a minute after every vote: %+v, closed=%v, err=%v", outcome, closed, err)
	}

	if _, _, err := group.SummonNextFaceOff(blair.ID, everyVote.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	second := openFaceOff(t, group)
	voteFaceOff(t, group, second.OpenedAt, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceSecond})
	if _, closed, _ := group.CloseDueFaceOff(second.OpenedAt.Add(group.FaceOffWindow()-time.Second), 1); closed {
		t.Fatal("a FaceOff stays open until its window expires")
	}
	expired, closed, err := group.CloseDueFaceOff(second.OpenedAt.Add(group.FaceOffWindow()), 1)
	if err != nil || !closed || expired.Winner != second.Second {
		t.Fatalf("a FaceOff closes when its window expires: %+v, closed=%v, err=%v", expired, closed, err)
	}
}

func TestFaceOffDecidedByMajority(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace, alan, katherine)...)
	startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 3)
	first := openFaceOff(t, group)

	at := showTime.Add(time.Hour)
	voteFaceOff(t, group, at, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceSecond, blair.ID: domain.ChoiceFirst, casey.ID: domain.ChoiceFirst})
	outcome, _, err := group.CloseDueFaceOff(at.Add(domain.ResultDelay), 1)
	decided := faceOffNumbered(t, group, outcome.Closed)
	if err != nil || decided.Winner != first.First || decided.DecidedBy != domain.DecisionVotes {
		t.Fatalf("two votes beat the creator's one: %+v, %v", decided, err)
	}
	if outcome.NextOpened == 0 {
		t.Fatal("immediate pacing opens the next FaceOff at once")
	}
	var final domain.FaceOff
	for _, faceOff := range group.FaceOffsOf(outcome.Show) {
		if faceOff.FirstFrom == first.Number || faceOff.SecondFrom == first.Number {
			final = faceOff
		}
	}
	if final.First != first.First && final.Second != first.First {
		t.Fatalf("the winner advances into the FaceOff it feeds, got %+v", final)
	}

	forged := decided
	forged.Winner = forged.Second
	refusal(t, group.AssertFaceOffDecidedByMajority(forged), domain.FaceOffDecidedByMajority)
}

func TestCreatorVoteBreaksFaceOffTie(t *testing.T) {
	history := certifiedIn(novemberDay, ada, grace)
	pair, err := domain.NewGroup("group-two", []domain.MemberID{alex.ID, blair.ID}, awardSettings(domain.AwardPacingImmediate), personsOf(history), history, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	startShow(t, pair, alex.ID, domain.AwardAllTime, "", showTime, 1)
	faceOff := openFaceOff(t, pair)
	voteFaceOff(t, pair, showTime, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceSecond, blair.ID: domain.ChoiceFirst})
	outcome, _, err := pair.CloseDueFaceOff(showTime.Add(domain.ResultDelay), 1)
	broken := faceOffNumbered(t, pair, outcome.Closed)
	if err != nil || broken.Winner != faceOff.Second || broken.DecidedBy != domain.DecisionCreator {
		t.Fatalf("the creator's vote breaks a 1-1 tie: %+v, %v", broken, err)
	}
	crowned := showNumbered(t, pair, outcome.Show)
	if !outcome.Completed || crowned.Champion != faceOff.Second || crowned.ChampionMedia != domain.ChampionMediaRequested {
		t.Fatalf("the final FaceOff crowns the Champion: %+v", crowned)
	}
	forged := broken
	forged.Winner = forged.First
	refusal(t, pair.AssertCreatorVoteBreaksFaceOffTie(forged), domain.CreatorVoteBreaksFaceOffTie)

	winners := map[domain.PersonID]bool{}
	for seed := range int64(16) {
		group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace)...)
		startShow(t, group, alex.ID, domain.AwardAllTime, "", showTime, 1)
		voteFaceOff(t, group, showTime, map[domain.MemberID]domain.FaceOffChoice{blair.ID: domain.ChoiceFirst, casey.ID: domain.ChoiceSecond})
		outcome, closed, err := group.CloseDueFaceOff(showTime.Add(group.FaceOffWindow()), seed)
		if err != nil || !closed || faceOffNumbered(t, group, outcome.Closed).DecidedBy != domain.DecisionCoinFlip {
			t.Fatalf("a tie without the creator's vote falls to a coin flip: %+v, %v", outcome, err)
		}
		winners[outcome.Winner] = true
	}
	if len(winners) != 2 {
		t.Fatalf("the coin flip must land both ways across seeds, got %v", winners)
	}

	settings := awardSettings(domain.AwardPacingImmediate)
	settings.AwardShowTiebreak = domain.TiebreakCoinFlip
	coin := awardGroup(t, settings, nil, certifiedIn(novemberDay, ada, grace)...)
	startShow(t, coin, alex.ID, domain.AwardAllTime, "", showTime, 1)
	voteFaceOff(t, coin, showTime, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceSecond, blair.ID: domain.ChoiceFirst})
	flipped, _, err := coin.CloseDueFaceOff(showTime.Add(coin.FaceOffWindow()), 3)
	tossed := faceOffNumbered(t, coin, flipped.Closed)
	if err != nil || tossed.DecidedBy != domain.DecisionCoinFlip {
		t.Fatalf("under coin flip tiebreak the creator's vote does not decide: %+v, %v", tossed, err)
	}
	if err := coin.AssertCreatorVoteBreaksFaceOffTie(tossed); err != nil {
		t.Fatalf("the creator rule binds only under creator tiebreak: %v", err)
	}
}

func TestChampionMediaCreatedAtMostOncePerAwardShow(t *testing.T) {
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace, alan)...)
	startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
	if claimed, err := group.ClaimChampionMedia(); err != nil || len(claimed) != 0 {
		t.Fatalf("no media is claimed before a Champion is crowned: %+v, %v", claimed, err)
	}
	playOut(t, group, memberIDs, showTime)

	claimed, err := group.ClaimChampionMedia()
	if err != nil || len(claimed) != 1 || claimed[0].ChampionMedia != domain.ChampionMediaCreating || claimed[0].Champion == "" {
		t.Fatalf("the first claim returns the job: %+v, %v", claimed, err)
	}
	again, err := group.ClaimChampionMedia()
	if err != nil || len(again) != 0 {
		t.Fatalf("the second claim returns nothing: %+v, %v", again, err)
	}
	refusal(t, group.AssertChampionMediaCreatedAtMostOncePerAwardShow(claimed[0]), domain.ChampionMediaCreatedAtMostOncePerAwardShow)

	ready, err := group.AttachChampionMedia(claimed[0].Number, "/media/champion.jpg", "claude")
	if err != nil || ready.ChampionMedia != domain.ChampionMediaReady || ready.ChampionMediaPath != "/media/champion.jpg" || ready.ChampionMediaProvider != "claude" {
		t.Fatalf("AttachChampionMedia: %+v, %v", ready, err)
	}
	if _, err := group.AttachChampionMedia(claimed[0].Number, "/media/other.jpg", "claude"); err == nil {
		t.Fatal("finished media cannot be attached twice")
	}

	interrupted := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace)...)
	startShow(t, interrupted, alex.ID, domain.AwardAllTime, "", showTime, 1)
	playOut(t, interrupted, memberIDs, showTime)
	if _, err := interrupted.ClaimChampionMedia(); err != nil {
		t.Fatal(err)
	}
	abandoned, err := interrupted.AbandonInterruptedChampionMedia()
	if err != nil || len(abandoned) != 1 || abandoned[0].ChampionMedia != domain.ChampionMediaFailed {
		t.Fatalf("interrupted media fails: %+v, %v", abandoned, err)
	}
	if reclaimed, _ := interrupted.ClaimChampionMedia(); len(reclaimed) != 0 {
		t.Fatalf("failed media is never claimed again, got %+v", reclaimed)
	}
	if _, err := interrupted.FailChampionMedia(abandoned[0].Number); err == nil {
		t.Fatal("only media being created can fail")
	}
}

func TestAwardShowBracketDecidesWithByes(t *testing.T) {
	for _, n := range []int{2, 3, 4, 5, 6, 7, 8} {
		for seed := range int64(5) {
			people := everyone[:n]
			group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, people...)...)
			started, _ := startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, seed)
			faceOffs := group.FaceOffsOf(started.Number)
			if len(faceOffs) != n-1 {
				t.Fatalf("%d entrants need %d FaceOffs, got %d", n, n-1, len(faceOffs))
			}
			rounds := 0
			for size := 1; size < n; size *= 2 {
				rounds++
			}
			fed := map[domain.FaceOffNumber]int{}
			seated := map[domain.PersonID]int{}
			for i, faceOff := range faceOffs {
				if i > 0 && (faceOff.Round < faceOffs[i-1].Round || (faceOff.Round == faceOffs[i-1].Round && faceOff.Slot <= faceOffs[i-1].Slot)) {
					t.Fatalf("FaceOffs are numbered in round and slot order, got %+v", faceOffs)
				}
				fed[faceOff.FirstFrom]++
				fed[faceOff.SecondFrom]++
				for _, person := range []domain.PersonID{faceOff.First, faceOff.Second} {
					if person != "" {
						seated[person]++
					}
				}
			}
			if faceOffs[len(faceOffs)-1].Round != rounds {
				t.Fatalf("%d entrants play %d rounds, the final is in round %d", n, rounds, faceOffs[len(faceOffs)-1].Round)
			}
			for _, faceOff := range faceOffs[:len(faceOffs)-1] {
				if fed[faceOff.Number] != 1 {
					t.Fatalf("FaceOff %d must feed exactly one later FaceOff, feeds %d", faceOff.Number, fed[faceOff.Number])
				}
			}
			for _, person := range people {
				if seated[person.ID] != 1 {
					t.Fatalf("%s must be seated once in the opening bracket, seated %d times", person.Name, seated[person.ID])
				}
			}

			playOut(t, group, memberIDs, showTime)
			show, _ := group.AwardShow(started.Number)
			if show.Status != domain.AwardShowCompleted || !slices.Contains(show.Entrants, show.Champion) {
				t.Fatalf("the bracket crowns an entrant: %+v", show)
			}
			placements := group.AwardShowPlacements(show.Number)
			if len(placements) != n || placements[0].Rank != "Champion" || placements[1].Rank != "Runner-up" {
				t.Fatalf("every entrant is placed, got %+v", placements)
			}
			for _, nomination := range group.Nominations() {
				if nomination.Status != domain.Certified {
					t.Fatalf("an AwardShow never revokes a certification, got %+v", nomination)
				}
			}
		}
	}
}

func TestAwardShowSeedShufflesEntrants(t *testing.T) {
	orders := map[string]bool{}
	for seed := range int64(12) {
		group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, everyone...)...)
		again := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, everyone...)...)
		first, _ := startShow(t, group, alex.ID, domain.AwardAllTime, "", showTime, seed)
		second, _ := startShow(t, again, alex.ID, domain.AwardAllTime, "", showTime, seed)
		if !slices.Equal(first.Entrants, second.Entrants) {
			t.Fatalf("the same seed draws the same bracket, got %v and %v", first.Entrants, second.Entrants)
		}
		key := ""
		for _, entrant := range first.Entrants {
			key += string(entrant) + ","
		}
		orders[key] = true
	}
	if len(orders) < 2 {
		t.Fatal("different seeds must draw different brackets")
	}
}

func TestSameCheckMergeMidAwardShow(t *testing.T) {
	settings := sameSettings(domain.SameModeVote, 100)
	settings.Creator = alex.ID
	settings.AwardShowPacing = domain.AwardPacingImmediate

	var group *domain.Group
	for seed := range int64(64) {
		candidate := awardGroup(t, settings, nil, certifiedIn(novemberDay, ada, adaAlt, grace)...)
		_, startedOpen := startShow(t, candidate, alex.ID, domain.AwardAllTime, "", showTime, seed)
		opening := *startedOpen
		if (opening.First == ada.ID && opening.Second == adaAlt.ID) || (opening.First == adaAlt.ID && opening.Second == ada.ID) {
			group = candidate
			break
		}
	}
	if group == nil {
		t.Fatal("no seed paired Ada Lovelace with her duplicate")
	}
	opening := openFaceOff(t, group)
	check, err := group.ProposeSameCheck(alex.ID, domain.Ref{Person: ada.ID}, domain.Ref{Person: adaAlt.ID}, showTime.Add(time.Hour))
	if err != nil || check.Status != domain.SameMerged {
		t.Fatalf("the duplicate's nominator merges at once: %+v, %v", check, err)
	}
	merged, _ := group.FaceOff(opening.Number)
	if merged.Status != domain.FaceOffDecided || merged.DecidedBy != domain.DecisionMerged || merged.Winner != ada.ID {
		t.Fatalf("a FaceOff between one Person advances them, got %+v", merged)
	}
	show, _ := group.ActiveAwardShow()
	if entrants := slices.Sorted(slices.Values(show.Entrants)); !slices.Equal(entrants, []domain.PersonID{ada.ID, grace.ID}) {
		t.Fatalf("the merged entrant appears once, got %v", show.Entrants)
	}
	final := openFaceOff(t, group)
	if final.FirstFrom != opening.Number && final.SecondFrom != opening.Number {
		t.Fatalf("the final opens next, got %+v", final)
	}
	for _, faceOff := range group.FaceOffs() {
		if faceOff.Undecided() && (faceOff.First == adaAlt.ID || faceOff.Second == adaAlt.ID) {
			t.Fatalf("no live FaceOff names the duplicate, got %+v", faceOff)
		}
	}

	pair := awardGroup(t, settings, nil, certifiedIn(novemberDay, ada, adaAlt)...)
	_, finalOpen := startShow(t, pair, alex.ID, domain.AwardAllTime, "", showTime, 1)
	effects := mergeDuringShow(t, pair, ada.ID, adaAlt.ID, showTime.Add(time.Hour))
	if effects.Show != 1 || !slices.Equal(effects.Decided, []domain.FaceOffNumber{finalOpen.Number}) || effects.Opened != 0 || !effects.Completed || effects.Cancelled {
		t.Fatalf("merging the finalists reports the decided final and the completed AwardShow, got %+v", effects)
	}
	if none := pair.AwardEffectsSince(domain.AwardShow{}, false, nil); none.Show != 0 || none.Decided != nil || none.Completed {
		t.Fatalf("with no AwardShow running beforehand there are no effects, got %+v", none)
	}
	crowned, _ := pair.AwardShow(1)
	if crowned.Status != domain.AwardShowCompleted || crowned.Champion != ada.ID || crowned.ChampionMedia != domain.ChampionMediaRequested {
		t.Fatalf("merging the two finalists crowns the surviving Person, got %+v", crowned)
	}
}

func fourEntrantShow(t *testing.T, history []domain.Nomination, persons []domain.Person, first, second, third, fourth domain.PersonID) *domain.Group {
	t.Helper()
	settings := sameSettings(domain.SameModeVote, 100)
	settings.Creator = alex.ID
	settings.AwardShowPacing = domain.AwardPacingImmediate
	show := domain.AwardShow{
		Number: 1, Kind: domain.AwardAllTime, Status: domain.AwardShowActive, StartedBy: alex.ID, StartedAt: showTime,
		Pacing: domain.AwardPacingImmediate, PacingDeadline: showTime, Entrants: []domain.PersonID{first, second, third, fourth},
	}
	faceOffs := []domain.FaceOff{
		{Number: 1, Show: 1, Round: 1, Slot: 0, First: first, Second: second, Status: domain.FaceOffOpen, OpenedAt: showTime},
		{Number: 2, Show: 1, Round: 1, Slot: 1, First: third, Second: fourth, Status: domain.FaceOffWaiting},
		{Number: 3, Show: 1, Round: 2, Slot: 0, FirstFrom: 1, SecondFrom: 2, Status: domain.FaceOffWaiting},
	}
	group, err := domain.NewGroup("group-test", memberIDs, settings, persons, history, nil, nil, nil, nil, []domain.AwardShow{show}, faceOffs)
	if err != nil {
		t.Fatalf("NewGroup: %v", err)
	}
	return group
}

func mergeDuringShow(t *testing.T, group *domain.Group, original, duplicate domain.PersonID, at time.Time) domain.AwardMergeEffects {
	t.Helper()
	before, active := group.ActiveAwardShow()
	faceOffs := group.FaceOffsOf(before.Number)
	check, err := group.ProposeSameCheck(alex.ID, domain.Ref{Person: original}, domain.Ref{Person: duplicate}, at)
	if err != nil || check.Status != domain.SameMerged {
		t.Fatalf("the duplicate's nominator merges at once: %+v, %v", check, err)
	}
	return group.AwardEffectsSince(before, active, faceOffs)
}

func TestMergedAliasesOnDifferentPathsKeepTheEarliestSeat(t *testing.T) {
	history := certifiedIn(novemberDay, ada, grace, adaAlt, alan)
	group := fourEntrantShow(t, history, personsOf(history), ada.ID, grace.ID, adaAlt.ID, alan.ID)

	effects := mergeDuringShow(t, group, ada.ID, adaAlt.ID, showTime.Add(time.Hour))
	if !slices.Equal(effects.Decided, []domain.FaceOffNumber{2}) || effects.Opened != 0 || effects.Completed || effects.Cancelled {
		t.Fatalf("only the duplicate's FaceOff is decided, got %+v", effects)
	}
	walkover := faceOffNumbered(t, group, 2)
	if walkover.Status != domain.FaceOffDecided || walkover.DecidedBy != domain.DecisionMerged || walkover.Winner != alan.ID {
		t.Fatalf("the duplicate seat's opponent advances, got %+v", walkover)
	}
	kept := faceOffNumbered(t, group, 1)
	if kept.Status != domain.FaceOffOpen || kept.First != ada.ID || kept.Second != grace.ID {
		t.Fatalf("Ada Lovelace keeps her earliest seat, got %+v", kept)
	}
	final := faceOffNumbered(t, group, 3)
	if final.First != "" || final.Second != alan.ID {
		t.Fatalf("Alan Turing waits in the final, got %+v", final)
	}
	show, _ := group.ActiveAwardShow()
	if entrants := slices.Sorted(slices.Values(show.Entrants)); !slices.Equal(entrants, []domain.PersonID{ada.ID, alan.ID, grace.ID}) {
		t.Fatalf("the merged entrant appears once, got %v", show.Entrants)
	}

	voteFaceOff(t, group, showTime.Add(2*time.Hour), map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceFirst, blair.ID: domain.ChoiceFirst, casey.ID: domain.ChoiceFirst})
	if _, closed, err := group.CloseDueFaceOff(showTime.Add(3*time.Hour), 1); err != nil || !closed {
		t.Fatalf("CloseDueFaceOff: %v %v", closed, err)
	}
	if final := openFaceOff(t, group); final.Number != 3 || final.First != ada.ID || final.Second != alan.ID {
		t.Fatalf("the final opens between the two path winners, got %+v", final)
	}
}

func TestEntrantMergedIntoARejectedPersonLeavesTheAwardShow(t *testing.T) {
	history := append([]domain.Nomination{finalized(1, ada, domain.Rejected)}, certifiedIn(novemberDay, adaAlt, grace, alan, katherine)...)
	for i := range history[1:] {
		history[i+1].Number = domain.NominationNumber(i + 2)
	}
	group := fourEntrantShow(t, history, personsOf(history), adaAlt.ID, grace.ID, alan.ID, katherine.ID)

	effects := mergeDuringShow(t, group, ada.ID, adaAlt.ID, showTime.Add(time.Hour))
	if !slices.Equal(effects.Decided, []domain.FaceOffNumber{1}) || effects.Opened != 2 || effects.Completed || effects.Cancelled {
		t.Fatalf("the vacated FaceOff is decided and the next one opens, got %+v", effects)
	}
	walkover := faceOffNumbered(t, group, 1)
	if walkover.Status != domain.FaceOffDecided || walkover.DecidedBy != domain.DecisionMerged || walkover.Winner != grace.ID {
		t.Fatalf("Grace Hopper advances past the seat no certified Person holds, got %+v", walkover)
	}
	show, _ := group.ActiveAwardShow()
	if slices.Contains(show.Entrants, ada.ID) || slices.Contains(show.Entrants, adaAlt.ID) || len(show.Entrants) != 3 {
		t.Fatalf("a Person who is not certified is no longer an entrant, got %v", show.Entrants)
	}
	for _, faceOff := range group.FaceOffs() {
		if faceOff.Undecided() && (faceOff.First == ada.ID || faceOff.Second == ada.ID) {
			t.Fatalf("no live FaceOff seats the rejected Person, got %+v", faceOff)
		}
	}

	finals := append([]domain.Nomination{finalized(1, ada, domain.Rejected), finalized(2, grace, domain.Rejected)}, certifiedIn(novemberDay, adaAlt, graceAlt)...)
	finals[2].Number, finals[3].Number = 3, 4
	settings := sameSettings(domain.SameModeVote, 100)
	settings.Creator = alex.ID
	settings.AwardShowPacing = domain.AwardPacingImmediate
	pair := domain.AwardShow{
		Number: 1, Kind: domain.AwardAllTime, Status: domain.AwardShowActive, StartedBy: alex.ID, StartedAt: showTime,
		Pacing: domain.AwardPacingImmediate, PacingDeadline: showTime, Entrants: []domain.PersonID{adaAlt.ID, graceAlt.ID},
	}
	final := domain.FaceOff{Number: 1, Show: 1, Round: 1, First: adaAlt.ID, Second: graceAlt.ID, Status: domain.FaceOffOpen, OpenedAt: showTime}
	crowning, err := domain.NewGroup("group-test", memberIDs, settings, personsOf(finals), finals, nil, nil, nil, nil, []domain.AwardShow{pair}, []domain.FaceOff{final})
	if err != nil {
		t.Fatal(err)
	}
	effects = mergeDuringShow(t, crowning, ada.ID, adaAlt.ID, showTime.Add(time.Hour))
	if !slices.Equal(effects.Decided, []domain.FaceOffNumber{1}) || !effects.Completed || effects.Cancelled {
		t.Fatalf("a finalist losing certification completes the AwardShow, got %+v", effects)
	}
	if crowned, _ := crowning.AwardShow(1); crowned.Champion != graceAlt.ID || crowned.Status != domain.AwardShowCompleted {
		t.Fatalf("the remaining finalist is champion, got %+v", crowned)
	}
}

func TestFaceOffAgainstAVacatedSeatIsDecidedWhenItsFeederCloses(t *testing.T) {
	history := append([]domain.Nomination{finalized(1, ada, domain.Rejected)}, certifiedIn(novemberDay, adaAlt, grace, alan, katherine)...)
	for i := range history[1:] {
		history[i+1].Number = domain.NominationNumber(i + 2)
	}
	group := fourEntrantShow(t, history, personsOf(history), adaAlt.ID, grace.ID, alan.ID, katherine.ID)
	everyoneFirst := map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceFirst, blair.ID: domain.ChoiceFirst, casey.ID: domain.ChoiceFirst}
	voteFaceOff(t, group, showTime.Add(time.Minute), everyoneFirst)
	if _, closed, err := group.CloseDueFaceOff(showTime.Add(time.Hour), 1); err != nil || !closed {
		t.Fatalf("CloseDueFaceOff: %v %v", closed, err)
	}
	if final := faceOffNumbered(t, group, 3); final.First != adaAlt.ID {
		t.Fatalf("Ada Lovlace reaches the final, got %+v", final)
	}

	effects := mergeDuringShow(t, group, ada.ID, adaAlt.ID, showTime.Add(2*time.Hour))
	if len(effects.Decided) != 0 || effects.Completed || effects.Cancelled {
		t.Fatalf("the final still waits for its other semifinal, got %+v", effects)
	}
	if final := faceOffNumbered(t, group, 3); final.First != "" || final.Status != domain.FaceOffWaiting {
		t.Fatalf("the merged finalist's seat is vacated, got %+v", final)
	}

	voteFaceOff(t, group, showTime.Add(3*time.Hour), everyoneFirst)
	closed, ok, err := group.CloseDueFaceOff(showTime.Add(4*time.Hour), 1)
	if err != nil || !ok || !closed.Completed || closed.Winner != alan.ID {
		t.Fatalf("closing the other semifinal crowns its winner over the vacated seat, got %+v, %v, %v", closed, ok, err)
	}
	show := showNumbered(t, group, 1)
	if show.Status != domain.AwardShowCompleted || show.Champion != alan.ID {
		t.Fatalf("Alan Turing is champion, got %+v", show)
	}
	if final := faceOffNumbered(t, group, 3); final.DecidedBy != domain.DecisionMerged || final.Winner != alan.ID {
		t.Fatalf("the final is decided by the merge, got %+v", final)
	}
}

func TestAwardShowWithNoEligibleFinalistIsCancelled(t *testing.T) {
	history := append([]domain.Nomination{finalized(1, ada, domain.Rejected)}, certifiedIn(novemberDay, adaAlt, juno)...)
	history[1].Number, history[2].Number = 2, 3
	history[2].MergedInto = adaAlt.ID
	persons := personsOf(history)
	for i := range persons {
		if persons[i].ID == juno.ID {
			persons[i].MergedInto = adaAlt.ID
			persons[i].Spellings = nil
		}
	}
	settings := sameSettings(domain.SameModeVote, 100)
	settings.Creator = alex.ID
	settings.AwardShowPacing = domain.AwardPacingImmediate
	show := domain.AwardShow{
		Number: 1, Kind: domain.AwardAllTime, Status: domain.AwardShowActive, StartedBy: alex.ID, StartedAt: showTime,
		Pacing: domain.AwardPacingImmediate, PacingDeadline: showTime, Entrants: []domain.PersonID{adaAlt.ID, juno.ID},
	}
	final := domain.FaceOff{Number: 1, Show: 1, Round: 1, First: adaAlt.ID, Second: juno.ID, Status: domain.FaceOffOpen, OpenedAt: showTime}
	group, err := domain.NewGroup("group-test", memberIDs, settings, persons, history, nil, nil, nil, nil, []domain.AwardShow{show}, []domain.FaceOff{final})
	if err != nil {
		t.Fatal(err)
	}

	effects := mergeDuringShow(t, group, ada.ID, adaAlt.ID, showTime.Add(time.Hour))
	if !effects.Cancelled || effects.Completed || len(effects.Decided) != 0 || effects.Opened != 0 {
		t.Fatalf("a final whose two seats both lose certification cancels the AwardShow, got %+v", effects)
	}
	cancelled, _ := group.AwardShow(1)
	if cancelled.Status != domain.AwardShowCancelled || cancelled.EndedAt.IsZero() || cancelled.Champion != "" {
		t.Fatalf("the AwardShow ends without a champion, got %+v", cancelled)
	}
	if faceOff := faceOffNumbered(t, group, 1); faceOff.Status != domain.FaceOffCancelled {
		t.Fatalf("the final is cancelled, got %+v", faceOff)
	}
}

func TestNextDueAutoAwardShow(t *testing.T) {
	eastern := time.FixedZone("UTC-5", -5*60*60)
	settings := awardSettings(domain.AwardPacingImmediate)
	settings.AwardShowAutoMonthly = true
	settings.AwardShowAutoYearly = true
	settings.Timezone = eastern
	history := []domain.Nomination{
		certifiedAt(1, ada, octoberDay),
		certifiedAt(2, grace, novemberDay),
		certifiedAt(3, alan, decemberDay),
		certifiedAt(4, katherine, decemberDay.Add(time.Hour)),
		certifiedAt(5, dorothy, time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)),
	}
	shows := []domain.AwardShow{
		{Number: 1, Kind: domain.AwardMonthly, Period: "2026-10", Status: domain.AwardShowCompleted, Champion: ada.ID, Entrants: []domain.PersonID{ada.ID, dorothy.ID}},
		{Number: 2, Kind: domain.AwardMonthly, Period: "2026-11", Status: domain.AwardShowCompleted, Champion: grace.ID, Entrants: []domain.PersonID{grace.ID, dorothy.ID}},
	}
	group := awardGroup(t, settings, shows, history...)

	newYearsEve := time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC)
	if kind, period, due := group.NextDueAutoAwardShow(newYearsEve); due {
		t.Fatalf("on New Year's Eve in the Group's timezone nothing is due, got %s %s", kind, period)
	}
	newYear := time.Date(2027, 1, 1, 6, 0, 0, 0, time.UTC)
	kind, period, due := group.NextDueAutoAwardShow(newYear)
	if !due || kind != domain.AwardMonthly || period != "2026-12" {
		t.Fatalf("December's monthly AwardShow comes before the yearly one, got %s %q %v", kind, period, due)
	}
	started, _ := startShow(t, group, "", kind, period, newYear, 1)
	if entrants := slices.Sorted(slices.Values(started.Entrants)); !slices.Equal(entrants, []domain.PersonID{alan.ID, katherine.ID}) {
		t.Fatalf("a certification late on November 30th local time belongs to November, got %v", entrants)
	}
	if _, _, due := group.NextDueAutoAwardShow(newYear.Add(time.Hour)); due {
		t.Fatal("nothing is due while an AwardShow runs")
	}
	at := playOut(t, group, memberIDs, newYear)

	kind, period, due = group.NextDueAutoAwardShow(at)
	if !due || kind != domain.AwardYearly || period != "2026" {
		t.Fatalf("the 2026 yearly AwardShow follows December's, got %s %q %v", kind, period, due)
	}
	yearly, _ := startShow(t, group, "", kind, period, at, 2)
	if len(yearly.Entrants) != 3 {
		t.Fatalf("the yearly AwardShow enters October, November and December champions, got %v", yearly.Entrants)
	}
	if _, err := group.CancelAwardShow(alex.ID, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if kind, period, due := group.NextDueAutoAwardShow(at.Add(2 * time.Hour)); due {
		t.Fatalf("a cancelled period is not started again automatically, got %s %s", kind, period)
	}
}

func TestAwardPeriodsFollowTheCalendarAcrossSkippedMidnights(t *testing.T) {
	havana, err := time.LoadLocation("America/Havana")
	if err != nil {
		t.Fatal(err)
	}
	settings := awardSettings(domain.AwardPacingImmediate)
	settings.Timezone = havana
	settings.AwardShowAutoMonthly = true
	history := []domain.Nomination{
		certifiedAt(1, ada, time.Date(2012, 4, 1, 5, 30, 0, 0, time.UTC)),
		certifiedAt(2, grace, time.Date(2012, 4, 30, 12, 0, 0, 0, time.UTC)),
		certifiedAt(3, alan, time.Date(2012, 4, 1, 4, 30, 0, 0, time.UTC)),
	}
	loadedShow := domain.AwardShow{Number: 1, Kind: domain.AwardMonthly, Period: "2012-04", Status: domain.AwardShowCancelled}
	if _, err := domain.NewGroup("group-test", memberIDs, settings, personsOf(history), history, nil, nil, nil, nil, []domain.AwardShow{loadedShow}, nil); err != nil {
		t.Fatalf("April 2012 in Havana, whose first midnight never happened, is a period: %v", err)
	}
	group := awardGroup(t, settings, nil, history...)
	may := time.Date(2012, 5, 1, 12, 0, 0, 0, time.UTC)
	kind, period, due := group.NextDueAutoAwardShow(may)
	if !due || kind != domain.AwardMonthly || period != "2012-04" {
		t.Fatalf("April 2012 is due in May, got %s %q %v", kind, period, due)
	}
	show, _ := startShow(t, group, "", kind, period, may, 1)
	if entrants := slices.Sorted(slices.Values(show.Entrants)); !slices.Equal(entrants, []domain.PersonID{ada.ID, grace.ID}) {
		t.Fatalf("April holds the certifications from 01:30 on April 1st onward, not 23:30 on March 31st, got %v", entrants)
	}
}

func TestAutomaticPeriodBlockedByARunningAwardShowIsStartedLater(t *testing.T) {
	settings := awardSettings(domain.AwardPacingImmediate)
	settings.Timezone = time.UTC
	settings.AwardShowAutoMonthly = true
	history := []domain.Nomination{
		certifiedAt(1, ada, time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)),
		certifiedAt(2, grace, time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)),
		certifiedAt(3, alan, time.Date(2027, 1, 8, 12, 0, 0, 0, time.UTC)),
		certifiedAt(4, katherine, time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC)),
		certifiedAt(5, dorothy, time.Date(2027, 2, 3, 12, 0, 0, 0, time.UTC)),
		certifiedAt(6, margaret, time.Date(2027, 2, 14, 12, 0, 0, 0, time.UTC)),
	}
	december := domain.AwardShow{
		Number: 1, Kind: domain.AwardMonthly, Period: "2026-12", Status: domain.AwardShowCompleted,
		StartedAt: time.Date(2027, 1, 1, 6, 0, 0, 0, time.UTC), Champion: ada.ID, Entrants: []domain.PersonID{ada.ID, grace.ID},
	}
	group := awardGroup(t, settings, []domain.AwardShow{december}, history...)
	startShow(t, group, alex.ID, domain.AwardAllTime, "", time.Date(2027, 1, 25, 12, 0, 0, 0, time.UTC), 1)
	for _, during := range []time.Time{time.Date(2027, 2, 1, 6, 0, 0, 0, time.UTC), time.Date(2027, 2, 28, 23, 0, 0, 0, time.UTC)} {
		if kind, period, due := group.NextDueAutoAwardShow(during); due {
			t.Fatalf("nothing starts while the all-time AwardShow runs, got %s %s at %v", kind, period, during)
		}
	}
	march := time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)
	if _, err := group.CancelAwardShow(alex.ID, march); err != nil {
		t.Fatal(err)
	}
	kind, period, due := group.NextDueAutoAwardShow(march.Add(time.Hour))
	if !due || kind != domain.AwardMonthly || period != "2027-01" {
		t.Fatalf("January, blocked all of February, is started in March before February, got %s %q %v", kind, period, due)
	}
	startShow(t, group, "", kind, period, march.Add(time.Hour), 2)
	at := playOut(t, group, memberIDs, march.Add(time.Hour))
	kind, period, due = group.NextDueAutoAwardShow(at)
	if !due || kind != domain.AwardMonthly || period != "2027-02" {
		t.Fatalf("February follows January, got %s %q %v", kind, period, due)
	}

	fresh := awardGroup(t, settings, nil, certifiedIn(time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC), ada, grace)...)
	if kind, period, due := fresh.NextDueAutoAwardShow(march); due {
		t.Fatalf("a Group that never held an AwardShow only looks at last month, got %s %s", kind, period)
	}
}

func TestBestPhotoOf(t *testing.T) {
	older := certifiedAt(1, ada, octoberDay)
	older.Strip = "/photos/1/strip.jpg"
	newer := certifiedAt(2, grace, novemberDay)
	none := certifiedAt(3, alan, novemberDay)
	group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, older, newer, none)
	if got := group.BestPhotoOf(ada.ID); got != "/photos/1/strip.jpg" {
		t.Fatalf("Ada Lovelace's saved strip, got %q", got)
	}
	if got := group.BestPhotoOf(alan.ID); got != "" {
		t.Fatalf("a Person without a strip has no photo, got %q", got)
	}
}

func TestAwardShowLoadRefusesDanglingReferences(t *testing.T) {
	history := certifiedIn(novemberDay, ada, grace)
	settings := awardSettings(domain.AwardPacingRandom)
	show := domain.AwardShow{Number: 1, Kind: domain.AwardAllTime, Status: domain.AwardShowActive, Entrants: []domain.PersonID{ada.ID, grace.ID}}
	for _, tc := range []struct {
		name     string
		shows    []domain.AwardShow
		faceOffs []domain.FaceOff
	}{
		{"face-off of a missing show", nil, []domain.FaceOff{{Number: 1, Show: 9, First: ada.ID, Second: grace.ID, Status: domain.FaceOffWaiting}}},
		{"unknown entrant", []domain.AwardShow{{Number: 1, Kind: domain.AwardAllTime, Status: domain.AwardShowActive, Entrants: []domain.PersonID{"nobody"}}}, nil},
		{"unknown contestant", []domain.AwardShow{show}, []domain.FaceOff{{Number: 1, Show: 1, First: ada.ID, Second: "nobody", Status: domain.FaceOffWaiting}}},
		{"malformed period", []domain.AwardShow{{Number: 1, Kind: domain.AwardMonthly, Period: "2026-13", Status: domain.AwardShowCancelled}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := domain.NewGroup("group-test", memberIDs, settings, personsOf(history), history, nil, nil, nil, nil, tc.shows, tc.faceOffs); err == nil {
				t.Fatal("NewGroup must refuse the dangling reference")
			}
		})
	}
	group := awardGroup(t, settings, nil, history...)
	if _, err := group.StartAwardShow(alex.ID, domain.AwardMonthly, "November", showTime, 1); !errors.As(err, new(domain.InvalidAwardShowPeriod)) {
		t.Fatalf("a malformed period is refused, got %v", err)
	}
}
