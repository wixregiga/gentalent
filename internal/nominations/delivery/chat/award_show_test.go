package chat_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gentalent/internal/nominations/delivery/chat"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type fakeCardCall struct {
	firstPhoto  string
	secondPhoto string
	firstName   string
	secondName  string
	destination string
}

type fakeCardMaker struct {
	calls []fakeCardCall
	err   error
	empty bool
}

func (m *fakeCardMaker) ComposeFaceOffCard(firstPhoto, secondPhoto, firstName, secondName, destination string) (string, error) {
	m.calls = append(m.calls, fakeCardCall{
		firstPhoto:  firstPhoto,
		secondPhoto: secondPhoto,
		firstName:   firstName,
		secondName:  secondName,
		destination: destination,
	})
	if m.err != nil {
		return "", m.err
	}
	if m.empty {
		return "", nil
	}
	return destination, nil
}

func (m *fakeCardMaker) CrownPhoto(source, destination string) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	return destination, nil
}

func awardSettings(pacing domain.AwardShowPacing) domain.Settings {
	s := oneAtATime
	s.GroupOpenNominationLimit = 5
	s.MemberOpenNominationLimit = 5
	s.Creator = alex.ID
	s.FaceOffWindow = 24 * time.Hour
	s.AwardShowPacing = pacing
	s.AwardShowPacingSpan = 10 * 24 * time.Hour
	s.AwardShowTiebreak = domain.TiebreakCreator
	s.Timezone = time.UTC
	return s
}

func newAwardHarness(t *testing.T, settings domain.Settings, cards port.AwardCardMaker, change ...func(*chat.Config)) *harness {
	t.Helper()
	h := &harness{t: t, now: start}
	ids := make([]domain.MemberID, len(roster))
	for i, member := range roster {
		ids[i] = member.ID
	}
	h.ports = newFakePorts(t, ids, settings)
	seed := int64(42)
	config := chat.Config{
		Members:         roster,
		Settings:        settings,
		PhotoLayout:     chat.Individual,
		MediaDir:        "/media",
		SingleBangVotes: true,
		Now:             func() time.Time { return h.now },
		RandSeed:        func() int64 { return seed },
	}
	for _, apply := range change {
		apply(&config)
	}
	p := h.ports
	h.bot = chat.NewBot(config, chat.Ports{
		Groups:    p,
		Outbox:    p,
		Feedback:  p,
		Gifs:      p,
		Cards:     cards,
		ReadPorts: chat.ReadPorts{Standing: p, Names: p, Unrelayed: p, Entries: p},
	})
	return h
}

func certifyAt(t *testing.T, h *harness, at time.Time, name string, strip string) {
	t.Helper()
	h.now = at
	h.send(alex, "!gt "+name+". A pitch")
	if strip != "" {
		last := &h.ports.nominations[len(h.ports.nominations)-1]
		last.Photos = domain.PhotosFound
		last.Strip = strip
	}
	h.send(blair, "!!Y")
	h.send(casey, "!!Y")
	h.send(alex, "!final")
}

func voteThroughAwardShow(t *testing.T, h *harness, choice string) []port.Reply {
	t.Helper()
	for range 10 {
		h.send(alex, choice)
		h.send(blair, choice)
		h.send(casey, choice)
		h.now = h.now.Add(domain.ResultDelay)
		if err := h.bot.CloseDueFaceOff(context.Background(), h.now); err != nil {
			t.Fatalf("CloseDueFaceOff: %v", err)
		}
		replies := h.fresh()
		if len(replies) == 0 {
			t.Fatal("expected close replies")
		}
		if _, active := h.ports.group().ActiveAwardShow(); !active {
			return replies
		}
		if _, open := h.ports.group().OpenFaceOff(); !open {
			h.send(blair, "!gtawards next")
		}
	}
	t.Fatal("award show did not complete")
	return nil
}

func TestAwardShowMonthlyYearlyAndAllTimeEndToEnd(t *testing.T) {
	cards := &fakeCardMaker{}
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), cards)

	oct := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	certifyAt(t, h, oct, "Ada Lovelace", "/media/ada.jpg")
	certifyAt(t, h, oct.Add(time.Hour), "Grace Hopper", "/media/grace.jpg")

	nov := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	certifyAt(t, h, nov, "Alan Turing", "/media/alan.jpg")
	certifyAt(t, h, nov.Add(time.Hour), "Katherine Johnson", "/media/katherine.jpg")

	h.now = time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC)

	octReplies := h.send(alex, "!gtawards month 2026-10")
	if len(octReplies) != 2 {
		t.Fatalf("want split card and text replies on start, got %+v", octReplies)
	}
	if octReplies[0].Tag != "faceoff-card/1" || octReplies[0].Text != "" {
		t.Fatalf("want attachment-only faceoff-card/1 first, got %+v", octReplies[0])
	}
	if octReplies[1].Tag != "faceoff/1" || octReplies[1].Attachment != "" {
		t.Fatalf("want text-only faceoff/1 second, got %+v", octReplies[1])
	}
	wantPrefix := filepath.Join("/media", "awards", "show-1", "faceoff-1-")
	if !strings.HasPrefix(octReplies[0].Attachment, wantPrefix) || !strings.HasSuffix(octReplies[0].Attachment, ".jpg") || len(cards.calls) != 1 {
		t.Fatalf("want composed card matching %s*.jpg, got %q (calls: %+v)", wantPrefix, octReplies[0].Attachment, cards.calls)
	}
	contains(t, octReplies[1].Text, "October 2026 Award Show started (2 entrants)!", "Final:", "#1 ", "vs #2 ", "!1", "!2", "!0", "1️⃣", "2️⃣", "24 hours")

	octOpen, _ := h.ports.group().OpenFaceOff()
	octWinner, _ := h.ports.group().CanonicalPerson(octOpen.First)
	octClose := voteThroughAwardShow(t, h, "!1")
	contains(t, octClose[0].Text, "👑 "+octWinner.Name+" is the October 2026 Award Show Champion!", "Champion: "+octWinner.Name, "Runner-up:")

	contains(t, h.say(alex, "!gtawards month 2026-10"), "October 2026 Award Show already crowned a Champion: "+octWinner.Name)

	novReplies := h.send(alex, "!gtawards month")
	if len(novReplies) != 2 || novReplies[0].Tag != "faceoff-card/2" || novReplies[1].Tag != "faceoff/2" {
		t.Fatalf("omitting period defaults to previous month (2026-11) with split card+text, got %+v", novReplies)
	}
	contains(t, novReplies[1].Text, "November 2026 Award Show started (2 entrants)!")
	novOpen, _ := h.ports.group().OpenFaceOff()
	novWinner, _ := h.ports.group().CanonicalPerson(novOpen.First)
	voteThroughAwardShow(t, h, "!1")

	h.now = time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)
	yearReplies := h.send(alex, "!gtawards year")
	if len(yearReplies) != 2 || yearReplies[0].Tag != "faceoff-card/3" || yearReplies[1].Tag != "faceoff/3" {
		t.Fatalf("omitting year defaults to previous year (2026) with split card+text, got %+v", yearReplies)
	}
	contains(t, yearReplies[1].Text, "2026 Award Show started (2 entrants)!")
	yearOpen, _ := h.ports.group().OpenFaceOff()
	yearWinner, _ := h.ports.group().CanonicalPerson(yearOpen.First)
	if yearWinner.Name != octWinner.Name && yearWinner.Name != novWinner.Name {
		t.Fatalf("yearly show must enter monthly champions, got %q", yearWinner.Name)
	}
	voteThroughAwardShow(t, h, "!1")

	allReplies := h.send(alex, "!gtawards all")
	if len(allReplies) != 2 || allReplies[0].Tag != "faceoff-card/4" || allReplies[1].Tag != "faceoff/4" {
		t.Fatalf("all-time show start with split card+text, got %+v", allReplies)
	}
	contains(t, allReplies[1].Text, "All-Time Award Show started (4 entrants)!", "Semifinals:")
	allFinal := voteThroughAwardShow(t, h, "!1")
	contains(t, allFinal[0].Text, "All-Time Award Show Champion!", "Champion:", "Runner-up:", "Semifinalist:")

	listReply := h.say(alex, "!gtlist")
	contains(t, listReply, "🏆 "+yearWinner.Name+" 👑×")
	if !strings.Contains(listReply, "👑") {
		t.Fatalf("winners list should mark champions with crown:\n%s", listReply)
	}

	champsReply := h.say(blair, "!gtawards champions")
	contains(t, champsReply, "Award Show Champions (4)", "Monthly:", "Yearly:", "All-Time:", "October 2026 (Monthly)", "November 2026 (Monthly)", "2026 (Yearly)")

	idleReply := h.say(casey, "!gtawards")
	contains(t, idleReply, "No award show is running right now.", "Recent Champions:", "!gtawards champions")

	beforeCalls := h.ports.standingCalls
	snapshot, err := h.bot.PollSnapshot(context.Background())
	if err != nil {
		t.Fatalf("PollSnapshot: %v", err)
	}
	if h.ports.standingCalls-beforeCalls != 1 {
		t.Fatalf("PollSnapshot must call Standing once, called %d times", h.ports.standingCalls-beforeCalls)
	}
	if snapshot.ActiveAwardShow || snapshot.OpenFaceOff != 0 || !snapshot.HasAwardShowHistory || len(snapshot.SettledPeriods) != 3 {
		t.Fatalf("unexpected snapshot after completed shows: %+v", snapshot)
	}
}

func TestAwardShowRandomPacingSummonAndScheduledOpen(t *testing.T) {
	settings := awardSettings(domain.AwardPacingRandom)
	settings.AwardShowAutoMonthly = true
	h := newAwardHarness(t, settings, nil)

	nov := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	certifyAt(t, h, nov, "Ada Lovelace", "")
	certifyAt(t, h, nov.Add(time.Hour), "Grace Hopper", "")
	certifyAt(t, h, nov.Add(2*time.Hour), "Alan Turing", "")
	certifyAt(t, h, nov.Add(3*time.Hour), "Katherine Johnson", "")

	h.now = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if err := h.bot.CheckAwardShows(context.Background(), h.now); err != nil {
		t.Fatalf("CheckAwardShows: %v", err)
	}
	autoReplies := h.fresh()
	if len(autoReplies) != 1 {
		t.Fatalf("auto-start with random pacing queues intro reply, got %+v", autoReplies)
	}
	contains(t, autoReplies[0].Text, "November 2026 Award Show started (4 entrants)!", "First face-off scheduled for", "!gtawards next")

	waiting, ok := h.ports.group().WaitingFaceOff()
	if !ok || waiting.ScheduledAt.IsZero() {
		t.Fatalf("expected scheduled waiting face-off, got %+v, %v", waiting, ok)
	}

	snap, err := h.bot.PollSnapshot(context.Background())
	if err != nil {
		t.Fatalf("PollSnapshot: %v", err)
	}
	if !snap.ActiveAwardShow || !snap.WaitingFaceOff || snap.OpenFaceOff != 0 || !snap.NextFaceOffAt.Equal(waiting.ScheduledAt) {
		t.Fatalf("waiting snapshot mismatch: %+v", snap)
	}

	statusWithWaiting := h.say(blair, "!gtstatus")
	contains(t, statusWithWaiting, "Award Show: November 2026 Award Show", "!gtawards next")
	awardsStatus := h.say(blair, "!gtawards status")
	contains(t, awardsStatus, "November 2026 Award Show", "Bracket progress: 3 face-offs remaining", "!gtawards next")

	h.now = waiting.ScheduledAt
	if err := h.bot.OpenDueFaceOff(context.Background(), h.now); err != nil {
		t.Fatalf("OpenDueFaceOff: %v", err)
	}
	openedReplies := h.fresh()
	if len(openedReplies) != 1 || openedReplies[0].Tag != "faceoff/1" || openedReplies[0].Attachment != "" {
		t.Fatalf("scheduled face-off opens text-only with nil Cards, got %+v", openedReplies)
	}
	contains(t, openedReplies[0].Text, "November 2026 Award Show · Semifinals", "#1 ", "vs #2 ")

	snap, err = h.bot.PollSnapshot(context.Background())
	if err != nil {
		t.Fatalf("PollSnapshot: %v", err)
	}
	if snap.OpenFaceOff != 1 || snap.OpenFaceOffOpenedAt.IsZero() || snap.WaitingFaceOff {
		t.Fatalf("open snapshot mismatch: %+v", snap)
	}

	contains(t, h.say(casey, "!gtawards next"), "A face-off is already open:")

	h.send(alex, "!1")
	h.send(blair, "!1")
	h.send(casey, "!1")
	h.now = h.now.Add(domain.ResultDelay)
	if err := h.bot.CloseDueFaceOff(context.Background(), h.now); err != nil {
		t.Fatalf("CloseDueFaceOff: %v", err)
	}
	closeReplies := h.fresh()
	if len(closeReplies) != 1 {
		t.Fatalf("random pacing close schedules next instead of opening, got %+v", closeReplies)
	}
	contains(t, closeReplies[0].Text, "Semifinals result:", "Next face-off scheduled for", "!gtawards next")

	summoned := h.send(casey, "!gtawards next")
	if len(summoned) != 1 || summoned[0].Tag != "faceoff/2" {
		t.Fatalf("any member can summon next face-off early, got %+v", summoned)
	}
	contains(t, summoned[0].Text, "Semifinals", "#1 ", "vs #2 ")
}

func TestFaceOffCardErrorFallsBackToTextOnly(t *testing.T) {
	cards := &fakeCardMaker{err: errors.New("ffmpeg unavailable")}
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), cards)
	certifyAt(t, h, start, "Ada Lovelace", "/media/ada.jpg")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "/media/grace.jpg")

	replies := h.send(alex, "!gtawards all")
	if len(replies) != 1 {
		t.Fatalf("card error must not fail start, got %+v", replies)
	}
	if replies[0].Attachment != "" || replies[0].Tag != "faceoff/1" {
		t.Fatalf("want text-only fallback with faceoff tag, got %+v", replies[0])
	}
	if len(cards.calls) != 1 {
		t.Fatalf("expected one card call, got %d", len(cards.calls))
	}
}

func TestFaceOffTextVotingReactionsAndCoexistenceWithNomination(t *testing.T) {
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil, func(c *chat.Config) {
		c.SingleBangVotes = true
		c.AnnounceReactionVotes = false
	})
	certifyAt(t, h, start, "Ada Lovelace", "")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "")

	h.send(alex, "!gtawards all")
	h.send(alex, "!gt Alan Turing. Computing")

	statusBoth := h.say(blair, "!gtstatus")
	contains(t, statusBoth, "Nomination 3: Alan Turing", "Award Show: All-Time Award Show · Final")

	contains(t, h.say(blair, "!y"), "voted for Alan Turing")
	contains(t, h.say(blair, "!1"), "@Blair voted for #1")
	contains(t, h.say(blair, "!1"), "@Blair already voted for #1")

	contains(t, h.say(blair, "!c"), "@Blair cleared their vote on Alan Turing")
	openFO, _ := h.ports.group().OpenFaceOff()
	if openFO.Votes[blair.ID] != domain.ChoiceFirst {
		t.Fatalf("!c must not clear face-off vote, got %q", openFO.Votes[blair.ID])
	}
	if h.nomination(3).Votes[blair.ID] != domain.NotVoted {
		t.Fatalf("!c must clear nomination vote, got %q", h.nomination(3).Votes[blair.ID])
	}

	h.send(blair, "!y")
	contains(t, h.say(blair, "!0"), "@Blair cleared their face-off vote.")
	openFO, _ = h.ports.group().OpenFaceOff()
	if openFO.Votes[blair.ID] != domain.ChoiceNone {
		t.Fatalf("!0 must clear face-off vote, got %q", openFO.Votes[blair.ID])
	}
	if h.nomination(3).Votes[blair.ID] != domain.Yes {
		t.Fatalf("!0 must not clear nomination vote, got %q", h.nomination(3).Votes[blair.ID])
	}

	contains(t, h.say(blair, "!gtawards clear"), "@Blair has no vote to clear on this face-off.")
	contains(t, h.say(blair, "!2"), "@Blair voted for #2")
	contains(t, h.say(blair, "!gtawards clear"), "@Blair cleared their face-off vote.")

	ctx := context.Background()
	if err := h.bot.CountFaceOffReactions(ctx, 1, map[string][]string{
		string(alex.ID):  {"1️⃣"},
		string(blair.ID): {"2\u20E3"},
		string(casey.ID): {"1️⃣", "2️⃣"},
	}); err != nil {
		t.Fatalf("CountFaceOffReactions: %v", err)
	}
	if replies := h.fresh(); len(replies) != 0 {
		t.Fatalf("reactions are silent when AnnounceReactionVotes is false, got %+v", replies)
	}
	openFO, _ = h.ports.group().OpenFaceOff()
	if openFO.Votes[alex.ID] != domain.ChoiceFirst || openFO.Votes[blair.ID] != domain.ChoiceSecond || openFO.Votes[casey.ID] != domain.ChoiceNone {
		t.Fatalf("reaction votes mismatch (both-choice ignored): %+v", openFO.Votes)
	}

	if err := h.bot.CountFaceOffReactions(ctx, 1, map[string][]string{
		string(alex.ID):  {"2️⃣"},
		string(blair.ID): {"😂"},
		string(casey.ID): {"😂"},
	}); err != nil {
		t.Fatalf("CountFaceOffReactions switch/remove: %v", err)
	}
	openFO, _ = h.ports.group().OpenFaceOff()
	if openFO.Votes[alex.ID] != domain.ChoiceSecond || openFO.Votes[blair.ID] != domain.ChoiceNone || openFO.Votes[casey.ID] != domain.ChoiceNone {
		t.Fatalf("reaction switch and removal mismatch: %+v", openFO.Votes)
	}
}

func TestFaceOffSingleBangDisabledRequiresDoubleBang(t *testing.T) {
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil, func(c *chat.Config) {
		c.SingleBangVotes = false
		c.AnnounceReactionVotes = true
	})
	certifyAt(t, h, start, "Ada Lovelace", "")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "")
	startReplies := h.send(alex, "!gtawards all")
	contains(t, startReplies[0].Text, "!!1", "!!2", "!!0")

	h.silent(alex, "!1")
	h.silent(alex, "!0")
	contains(t, h.say(alex, "!!1"), "@Alex voted for #1")
	contains(t, h.say(alex, "!!2"), "@Alex changed their vote to #2")
	contains(t, h.say(alex, "!!0"), "@Alex cleared their face-off vote.")

	if err := h.bot.CountFaceOffReactions(context.Background(), 1, map[string][]string{
		string(blair.ID): {"1️⃣"},
	}); err != nil {
		t.Fatalf("CountFaceOffReactions: %v", err)
	}
	replies := h.fresh()
	if len(replies) != 1 {
		t.Fatalf("expected announced reaction reply, got %+v", replies)
	}
	contains(t, replies[0].Text, "@Blair voted for #1")
}

func TestAwardShowCreatorGuardsAndRefusals(t *testing.T) {
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil)
	certifyAt(t, h, start, "Ada Lovelace", "")

	contains(t, h.say(blair, "!gtawards all"), "Only @Alex can start an award show.")
	contains(t, h.say(blair, "!gtawards month 2026-11"), "Only @Alex can start an award show.")
	contains(t, h.say(blair, "!gtawards year 2026"), "Only @Alex can start an award show.")
	contains(t, h.say(alex, "!gtawards all"), "at least 2 eligible certified Generational Talents (only 1 is eligible)")
	contains(t, h.say(alex, "!gtawards month not-a-month"), "Use YYYY-MM")
	contains(t, h.say(alex, "!gtawards year nope"), "Use YYYY")
	contains(t, h.say(alex, "!gtawards cancel"), "No award show is running right now.")
	contains(t, h.say(alex, "!1"), "No award show is running right now.")
	contains(t, h.say(alex, "!gtawards bogus"), "Award shows: !gtawards")

	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "")
	h.send(alex, "!gtawards all")
	contains(t, h.say(alex, "!gtawards all"), "An award show is already running (All-Time Award Show).")
	contains(t, h.say(blair, "!gtawards cancel"), "Only @Alex can cancel an award show.")
	contains(t, h.say(alex, "!gtawards cancel"), "Cancelled the All-Time Award Show.")
	if _, active := h.ports.group().ActiveAwardShow(); active {
		t.Fatal("cancelled show must not remain active")
	}
}

func TestAwardShowTiebreakCreatorAndCoinFlip(t *testing.T) {
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil)
	certifyAt(t, h, start, "Ada Lovelace", "")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "")

	h.send(alex, "!gtawards all")
	openFO, _ := h.ports.group().OpenFaceOff()
	firstPerson, _ := h.ports.group().CanonicalPerson(openFO.First)

	h.send(alex, "!1")
	h.send(blair, "!2")
	h.now = h.now.Add(24 * time.Hour)
	if err := h.bot.CloseDueFaceOff(context.Background(), h.now); err != nil {
		t.Fatalf("CloseDueFaceOff creator tiebreak: %v", err)
	}
	creatorReplies := h.fresh()
	if len(creatorReplies) != 1 {
		t.Fatalf("expected 1 reply on creator tiebreak, got %+v", creatorReplies)
	}
	contains(t, creatorReplies[0].Text, "creator tiebreak by @Alex", "👑 "+firstPerson.Name+" is the All-Time Award Show Champion!")

	h.send(alex, "!gtawards all")
	h.send(blair, "!1")
	h.send(casey, "!2")
	h.now = h.now.Add(24 * time.Hour)
	if err := h.bot.CloseDueFaceOff(context.Background(), h.now); err != nil {
		t.Fatalf("CloseDueFaceOff coin flip: %v", err)
	}
	flipReplies := h.fresh()
	if len(flipReplies) != 1 {
		t.Fatalf("expected 1 reply on coin flip, got %+v", flipReplies)
	}
	contains(t, flipReplies[0].Text, "coin flip", "Champion!")
}

func TestAwardShowChampionMediaLifecycleAndAbandon(t *testing.T) {
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil)
	certifyAt(t, h, start, "Ada Lovelace", "/media/ada-strip.jpg")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "/media/grace-strip.jpg")

	h.send(alex, "!gtawards all")
	voteThroughAwardShow(t, h, "!1")

	ctx := context.Background()
	jobs, err := h.bot.ClaimChampionMedia(ctx)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("ClaimChampionMedia: %+v, %v", jobs, err)
	}
	job := jobs[0]
	wantDir := filepath.Join("/media", "awards", "show-1")
	if job.Show != 1 || job.Kind != "all_time" || job.Dir != wantDir || job.FallbackPhoto == "" {
		t.Fatalf("unexpected champion media job: %+v", job)
	}
	running, err := h.bot.ChampionMediaRunning(ctx)
	if err != nil || len(running) != 1 || running[0] != 1 {
		t.Fatalf("ChampionMediaRunning: %+v, %v", running, err)
	}

	portraitPath := filepath.Join(wantDir, "champion.jpg")
	if err := h.bot.ReceiveChampionMedia(ctx, chat.ChampionMediaResult{
		Show:     1,
		Path:     portraitPath,
		Provider: "ai_portrait",
	}); err != nil {
		t.Fatalf("ReceiveChampionMedia: %v", err)
	}
	mediaReplies := h.fresh()
	if len(mediaReplies) != 1 || mediaReplies[0].Attachment != portraitPath || mediaReplies[0].Tag != "champion/1" {
		t.Fatalf("expected champion portrait attachment reply, got %+v", mediaReplies)
	}
	contains(t, mediaReplies[0].Text, "👑 "+job.ChampionName, "All-Time Award Show Champion")

	running, err = h.bot.ChampionMediaRunning(ctx)
	if err != nil || len(running) != 0 {
		t.Fatalf("no champion media should be running after receive, got %+v, %v", running, err)
	}

	h.send(alex, "!gtawards all")
	voteThroughAwardShow(t, h, "!2")
	jobs, err = h.bot.ClaimChampionMedia(ctx)
	if err != nil || len(jobs) != 1 || jobs[0].Show != 2 {
		t.Fatalf("second ClaimChampionMedia: %+v, %v", jobs, err)
	}
	if err := h.bot.AbandonInterruptedChampionMedia(ctx); err != nil {
		t.Fatalf("AbandonInterruptedChampionMedia: %v", err)
	}
	if replies := h.fresh(); len(replies) != 0 {
		t.Fatalf("abandon should not spam chat, got %+v", replies)
	}
	running, err = h.bot.ChampionMediaRunning(ctx)
	if err != nil || len(running) != 0 {
		t.Fatalf("running after abandon: %+v, %v", running, err)
	}
	show2, _ := h.ports.group().AwardShow(2)
	if show2.ChampionMedia != domain.ChampionMediaFailed {
		t.Fatalf("want failed champion media after abandon, got %q", show2.ChampionMedia)
	}
}

func TestAwardShowHelpAndMarkdownSafety(t *testing.T) {
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil, func(c *chat.Config) {
		c.SingleBangVotes = true
	})
	helpSingle := h.say(alex, "!gthelp")
	contains(t, helpSingle, "Award shows: !gtawards · !gtawards next · !gtawards champions", "Face-off vote: !1 first · !2 second · !0 clear")

	hDouble := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil, func(c *chat.Config) {
		c.SingleBangVotes = false
	})
	helpDouble := hDouble.say(alex, "!gthelp")
	contains(t, helpDouble, "Face-off vote: !!1 first · !!2 second · !!0 clear")

	certifyAt(t, h, start, "Ada Lovelace", "")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "")
	h.send(alex, "!gtawards all")
	h.send(alex, "!gtawards")
	h.send(alex, "!gtstatus")
	h.send(alex, "!1")
	h.send(blair, "!2")
	h.send(casey, "!1")
	h.now = h.now.Add(domain.ResultDelay)
	h.send(alex, "!gtawards champions")
	h.send(alex, "!gtlist")

	for _, reply := range h.ports.outbox {
		for _, line := range strings.Split(reply.Text, "\n") {
			if markdownStart.MatchString(line) {
				t.Fatalf("award show reply line starts with Markdown syntax: %q in\n%s", line, reply.Text)
			}
		}
	}
}

func TestFaceOffVoteSentBeforeDeadlineCountsOnFaceOffOneAndReplyBindingRefusesStaleFaceOff(t *testing.T) {
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil)
	certifyAt(t, h, start, "Ada Lovelace", "")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "")
	certifyAt(t, h, start.Add(2*time.Hour), "Alan Turing", "")
	certifyAt(t, h, start.Add(3*time.Hour), "Katherine Johnson", "")

	h.now = start.Add(4 * time.Hour)
	h.send(alex, "!gtawards all")
	fo1, ok := h.ports.group().OpenFaceOff()
	if !ok || fo1.Number != 1 {
		t.Fatalf("expected face-off 1 open, got %+v %v", fo1, ok)
	}

	deadline := fo1.OpenedAt.Add(24 * time.Hour)
	h.now = deadline.Add(5 * time.Second)
	blairReply := h.handle(chat.Message{
		ID:     "msg-before-deadline-1",
		Sender: string(blair.ID),
		Text:   "!2",
		SentAt: deadline.Add(-2 * time.Second),
	})
	caseyReply := h.handle(chat.Message{
		ID:     "msg-before-deadline-2",
		Sender: string(casey.ID),
		Text:   "!2",
		SentAt: deadline.Add(-time.Second),
	})
	if len(blairReply) != 1 || len(caseyReply) != 1 || !strings.Contains(caseyReply[0].Text, "2/3 votes in.") {
		t.Fatalf("both timely votes must count before face-off 1 closes: blair=%+v casey=%+v", blairReply, caseyReply)
	}
	lateUnquoted := h.handle(chat.Message{
		ID:     "msg-after-deadline",
		Sender: string(alex.ID),
		Text:   "!1",
		SentAt: deadline.Add(time.Second),
	})
	if len(lateUnquoted) != 1 || !strings.Contains(lateUnquoted[0].Text, "Voting on this face-off is closed.") {
		t.Fatalf("late unquoted vote before closure must be refused as closed, got %+v", lateUnquoted)
	}
	if openNow, ok := h.ports.group().OpenFaceOff(); !ok || openNow.Number != 1 {
		t.Fatalf("late vote must not open face-off 2, got %+v %v", openNow, ok)
	}

	if err := h.bot.CloseDueFaceOff(context.Background(), h.now); err != nil {
		t.Fatalf("CloseDueFaceOff: %v", err)
	}
	closeReplies := h.fresh()
	if len(closeReplies) < 2 {
		t.Fatalf("expected close and next open replies, got %+v", closeReplies)
	}
	fo1After, _ := h.ports.group().FaceOff(1)
	if fo1After.Status != domain.FaceOffDecided || fo1After.Votes[blair.ID] != domain.ChoiceSecond || fo1After.Votes[casey.ID] != domain.ChoiceSecond || fo1After.Votes[alex.ID] != domain.ChoiceNone || fo1After.Winner != fo1.Second {
		t.Fatalf("both timely votes must count on face-off 1 without late vote: %+v", fo1After)
	}
	fo2, ok := h.ports.group().OpenFaceOff()
	if !ok || fo2.Number != 2 || len(fo2.Votes) != 0 {
		t.Fatalf("face-off 2 must open clean without leaked votes: %+v %v", fo2, ok)
	}

	staleReply := h.handle(chat.Message{
		ID:      "msg-stale-reply",
		Sender:  string(alex.ID),
		Text:    "!1",
		SentAt:  h.now.Add(time.Second),
		ReplyTo: &chat.Quoted{FaceOff: 1},
	})
	if len(staleReply) != 1 || !strings.Contains(staleReply[0].Text, "No face-off is open right now") {
		t.Fatalf("replying to old face-off 1 must be refused, got %+v", staleReply)
	}
	fo2After, _ := h.ports.group().OpenFaceOff()
	if len(fo2After.Votes) != 0 {
		t.Fatalf("stale reply must not cast a vote on face-off 2: %+v", fo2After.Votes)
	}
}

func TestCancelAndStatusCommandsNeverAutoStartAwardShows(t *testing.T) {
	settings := awardSettings(domain.AwardPacingImmediate)
	settings.AwardShowAutoMonthly = true
	h := newAwardHarness(t, settings, nil)
	nov := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	certifyAt(t, h, nov, "Ada Lovelace", "")
	certifyAt(t, h, nov.Add(time.Hour), "Grace Hopper", "")

	h.now = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	contains(t, h.say(alex, "!gtawards cancel"), "No award show is running right now.")
	status := h.say(alex, "!gtstatus")
	contains(t, status, "No vote right now", "Record: 2 certified, 0 rejected")
	if strings.Contains(status, "Award Show:") {
		t.Fatalf("!gtstatus must not auto-start an award show, got:\n%s", status)
	}
	contains(t, h.say(alex, "!gtawards"), "No award show is running right now.")
	contains(t, h.say(alex, "!gtlist"), "Ada Lovelace", "Grace Hopper")
	if shows := h.ports.group().AwardShows(); len(shows) != 0 {
		t.Fatalf("cancel, status, !gtawards, and list must not create or auto-start award shows, got %+v", shows)
	}

	if err := h.bot.CheckAwardShows(context.Background(), h.now); err != nil {
		t.Fatalf("CheckAwardShows: %v", err)
	}
	autoReplies := h.fresh()
	if len(autoReplies) == 0 || !strings.Contains(autoReplies[0].Text, "November 2026 Award Show started") {
		t.Fatalf("engine check must still auto-start November 2026 after !gtawards cancel, got %+v", autoReplies)
	}
}

func TestSameMergeAnnouncesNextFaceOffAndChampionInSameTransaction(t *testing.T) {
	settings := awardSettings(domain.AwardPacingImmediate)
	settings.SamePersonMode = domain.SameModeVote
	settings.SamePersonAgreementPercentage = 100
	settings.SamePersonWindow = 24 * time.Hour
	cards := &fakeCardMaker{}
	h := newAwardHarness(t, settings, cards)

	certifyAt(t, h, start, "Ada Lovelace", "/media/ada.jpg")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "/media/grace.jpg")
	certifyAt(t, h, start.Add(2*time.Hour), "Alan Turing", "/media/alan.jpg")
	certifyAt(t, h, start.Add(3*time.Hour), "Katherine Johnson", "/media/katherine.jpg")

	h.now = start.Add(4 * time.Hour)
	h.send(alex, "!gtawards all")
	fo1, ok := h.ports.group().OpenFaceOff()
	if !ok || fo1.Number != 1 {
		t.Fatalf("expected face-off 1 open, got %+v", fo1)
	}
	firstName, _ := h.ports.group().CanonicalPerson(fo1.First)
	secondName, _ := h.ports.group().CanonicalPerson(fo1.Second)

	mergeReplies := h.send(alex, "!gtsame "+firstName.Name+" -> "+secondName.Name)
	var hasSame, hasCard, hasText bool
	for _, r := range mergeReplies {
		if strings.Contains(r.Text, "Same person confirmed:") {
			hasSame = true
		}
		if r.Tag == "faceoff-card/2" && r.Attachment != "" {
			hasCard = true
		}
		if r.Tag == "faceoff/2" && strings.Contains(r.Text, "Vote:") {
			hasText = true
		}
	}
	if !hasSame || !hasCard || !hasText {
		t.Fatalf("semifinal merge must announce next face-off with card and text tags in same transaction, got %+v", mergeReplies)
	}

	h.send(alex, "!1")
	h.send(blair, "!1")
	h.send(casey, "!1")
	h.now = h.now.Add(domain.ResultDelay)
	if err := h.bot.CloseDueFaceOff(context.Background(), h.now); err != nil {
		t.Fatal(err)
	}
	h.fresh()

	finalFO, ok := h.ports.group().OpenFaceOff()
	if !ok || finalFO.Number != 3 {
		t.Fatalf("expected final face-off 3 open, got %+v", finalFO)
	}
	finalFirst, _ := h.ports.group().CanonicalPerson(finalFO.First)
	finalSecond, _ := h.ports.group().CanonicalPerson(finalFO.Second)

	finalMerge := h.send(alex, "!gtsame "+finalFirst.Name+" -> "+finalSecond.Name)
	joined := ""
	for _, r := range finalMerge {
		joined += r.Text + "\n"
	}
	contains(t, joined, "Same person confirmed:", "All-Time Award Show Champion!", "Final standings:", "Champion:")
	if _, active := h.ports.group().ActiveAwardShow(); active {
		t.Fatal("award show must complete when finalists merge")
	}
}

func TestAwardShowPureCalendarArithmeticInDSTTimezone(t *testing.T) {
	havana, err := time.LoadLocation("America/Havana")
	if err != nil {
		t.Skipf("America/Havana timezone unavailable: %v", err)
	}
	settings := awardSettings(domain.AwardPacingImmediate)
	settings.Timezone = havana
	h := newAwardHarness(t, settings, nil)

	apr := time.Date(2012, time.April, 10, 12, 0, 0, 0, havana)
	certifyAt(t, h, apr, "Ada Lovelace", "")
	certifyAt(t, h, apr.Add(time.Hour), "Grace Hopper", "")

	h.now = time.Date(2012, time.May, 1, 0, 30, 0, 0, havana)
	explicit := h.send(alex, "!gtawards month 2012-04")
	if len(explicit) != 1 || !strings.Contains(explicit[0].Text, "April 2012 Award Show started") {
		t.Fatalf("2012-04 in America/Havana (skipped midnight) must be valid, got %+v", explicit)
	}
	h.send(alex, "!gtawards cancel")

	defaulted := h.send(alex, "!gtawards month")
	if len(defaulted) != 1 || !strings.Contains(defaulted[0].Text, "April 2012 Award Show started") {
		t.Fatalf("default previous month on 2012-05-01 in America/Havana must resolve to 2012-04, got %+v", defaulted)
	}
}

func TestFaceOffCardFingerprintChangesOnNameFixAndHonorsAwardMediaDir(t *testing.T) {
	settings := awardSettings(domain.AwardPacingImmediate)
	settings.AllowNameFixes = true
	settings.NameFixAgreementPercentage = 50
	cards := &fakeCardMaker{}
	h := newAwardHarness(t, settings, cards, func(c *chat.Config) {
		c.AwardMediaDir = "/isolated/awards/live-1234abcd"
	})
	certifyAt(t, h, start, "Ada Lovlace", "/media/ada.jpg")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "/media/grace.jpg")

	firstStart := h.send(alex, "!gtawards all")
	if len(firstStart) != 2 {
		t.Fatalf("expected card+text replies, got %+v", firstStart)
	}
	firstCard := firstStart[0].Attachment
	if !strings.HasPrefix(firstCard, filepath.Join("/isolated/awards/live-1234abcd", "show-1", "faceoff-1-")) {
		t.Fatalf("card path must use AwardMediaDir and input hash, got %q", firstCard)
	}
	h.send(alex, "!gtawards cancel")

	h.send(alex, "!gtfix 1 Ada Lovelace")
	h.send(blair, "!gtfixyes 1")

	secondStart := h.send(alex, "!gtawards all")
	if len(secondStart) != 2 {
		t.Fatalf("expected card+text replies on second show, got %+v", secondStart)
	}
	firstHash := strings.TrimPrefix(filepath.Base(firstCard), "faceoff-1-")
	secondHash := strings.TrimPrefix(filepath.Base(secondStart[0].Attachment), "faceoff-2-")
	if firstHash == secondHash {
		t.Fatalf("changing contestant name must change card fingerprint: %q vs %q", firstCard, secondStart[0].Attachment)
	}
	voteThroughAwardShow(t, h, "!1")
	jobs, err := h.bot.ClaimChampionMedia(context.Background())
	if err != nil || len(jobs) != 1 || jobs[0].Dir != filepath.Join("/isolated/awards/live-1234abcd", "show-2") {
		t.Fatalf("champion media job must use AwardMediaDir: %+v, %v", jobs, err)
	}
}

func TestNonCommandChatMessageSkipsAwardWriteTransactions(t *testing.T) {
	settings := awardSettings(domain.AwardPacingImmediate)
	settings.AwardShowAutoMonthly = true
	h := newAwardHarness(t, settings, nil)
	nov := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	certifyAt(t, h, nov, "Ada Lovelace", "")
	certifyAt(t, h, nov.Add(time.Hour), "Grace Hopper", "")

	h.now = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	beforeApply := h.ports.applyCalls
	h.silent(blair, "hello everyone just chatting")
	if h.ports.applyCalls-beforeApply != 4 {
		t.Fatalf("non-command chat must skip the 3 award write transactions (want 4 non-award timer checks, got %d)", h.ports.applyCalls-beforeApply)
	}
	if _, active := h.ports.group().ActiveAwardShow(); active {
		t.Fatal("non-command chat must not trigger award show auto-start")
	}
}

func TestAwardShowStatusDisplaysRemainingCloseTimeAndClampsToFaceOffWindow(t *testing.T) {
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil)
	certifyAt(t, h, start, "Ada Lovelace", "")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "")

	h.now = start.Add(2 * time.Hour)
	h.send(alex, "!gtawards all")
	h.now = h.now.Add(30 * time.Minute)
	waitingStatus := h.say(alex, "!gtawards")
	contains(t, waitingStatus, "closes in 23h 30m")

	h.now = start.Add(2*time.Hour + 24*time.Hour - 15*time.Second)
	h.send(alex, "!1")
	h.send(blair, "!1")
	h.send(casey, "!2")
	clampedStatus := h.say(alex, "!gtawards")
	contains(t, clampedStatus, "Result in about 15s.")
}
