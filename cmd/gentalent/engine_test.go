package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	aicommand "gentalent/internal/ai/app/command"
	aidomain "gentalent/internal/ai/domain"
	"gentalent/internal/ai/infra/programs"
	aiport "gentalent/internal/ai/port"
	mcommand "gentalent/internal/messaging/app/command"
	mdomain "gentalent/internal/messaging/domain"
	msqlite "gentalent/internal/messaging/infra/sqlite"
	"gentalent/internal/messaging/infra/worker"
	"gentalent/internal/messaging/port"
	"gentalent/internal/nominations/delivery/chat"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/infra/files"
	nsqlite "gentalent/internal/nominations/infra/sqlite"
	nport "gentalent/internal/nominations/port"
	"gentalent/internal/shared/logging"
	"gentalent/internal/shared/sqlitedb"
)

const (
	alexID  = "member-alex"
	blairID = "member-blair"
	caseyID = "member-casey"
	devonID = "member-devon"
)

var armedAt = time.Now().UTC()

func testConfig(t *testing.T) groupConfig {
	t.Helper()
	dir := t.TempDir()
	return groupConfig{
		ChatID: "group-chat", AccountID: "test-account", OwnerID: alexID,
		Members: []configMember{
			{ID: alexID, Name: "Alex", Platform: "android"},
			{ID: blairID, Name: "Blair", Platform: "iphone"},
			{ID: caseyID, Name: "Casey", Platform: "unknown"},
		},
		NominationsDatabase: filepath.Join(dir, "nominations.sqlite3"),
		MessagingDatabase:   filepath.Join(dir, "messaging.sqlite3"),
		MediaDir:            filepath.Join(dir, "media"),
		GifDir:              filepath.Join(dir, "media", "shame-gifs"),
		PollSeconds:         1, PhotoLayout: "individual", PhotoSearchWorkers: 2,
		GroupOpenNominationLimit: 2, MemberOpenNominationLimit: 1, SingleMessageNominationLimit: 3, RenominationLimit: 1,
		NameFixAgreementPercent: 100, NameFixHours: 24, WhoSearchDailyLimit: 5,
		SamePersonMode: "ai", SamePersonAgreementPercent: 100, SamePersonHours: 24,
		WhoNominateDelaySeconds: 30, WhoNominateHours: 24,
		LikeEmojis: chat.DefaultLikeEmojis(), DislikeEmojis: chat.DefaultDislikeEmojis(),
		AwardsAutoMonthly: true, AwardsAutoYearly: true, AwardsPacing: "random", AwardsPacingDays: 28,
		AwardsFaceOffHours: 24, AwardsTiebreak: "creator", AwardsChoiceEmojis: chat.DefaultAwardChoiceEmojis(),
		AwardsChampionMediaMode: "ai_portrait", AwardsMakeCase: true,
	}
}

type testBot struct {
	t         *testing.T
	cfg       groupConfig
	chat      *fakeChat
	agent     *blockingAgent
	databases *workerDatabases
	engine    *engine
}

func startBot(t *testing.T, cfg groupConfig, chat *fakeChat, agent *blockingAgent) *testBot {
	t.Helper()
	return startBotWithClock(t, cfg, chat, agent, time.Now)
}

func startBotWithClock(t *testing.T, cfg groupConfig, chat *fakeChat, agent *blockingAgent, now func() time.Time) *testBot {
	t.Helper()
	return startBotWithOptions(t, cfg, chat, agent, botOptions{now: now})
}

type botOptions struct {
	now           func() time.Time
	reader        port.PollReader
	portrait      aiport.ChampionPortraitAgent
	crowned       aiport.ChampionMediaCreator
	caseMaker     aiport.CaseCreator
	championSlots chan struct{}
	caseSlots     chan struct{}
}

func startBotWithOptions(t *testing.T, cfg groupConfig, chat *fakeChat, agent *blockingAgent, opts botOptions) *testBot {
	t.Helper()
	if opts.now == nil {
		opts.now = time.Now
	}
	if opts.reader == nil {
		opts.reader = chat
	}
	databases, err := openWorker(t.Context(), cfg, true, opts.now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { databases.close() })
	armer := mcommand.Armer{Platform: chat, Store: databases.inbox, Now: func() time.Time { return armedAt }}
	if _, err := armer.Arm(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	providers := []aidomain.Provider{{CLI: "fake", Model: "test"}}
	finder, err := aicommand.NewFinder(providers, map[string]aiport.Agent{"fake": agent}, copyingImages{}, programs.SearchFiles{})
	if err != nil {
		t.Fatal(err)
	}
	identifier, err := aicommand.NewIdentifier(providers, map[string]aiport.WhoAgent{"fake": agent}, copyingImages{})
	if err != nil {
		t.Fatal(err)
	}
	sameJudge, err := aicommand.NewSameJudge(providers, map[string]aiport.SameAgent{"fake": agent})
	if err != nil {
		t.Fatal(err)
	}
	ai := aiAgents{finder: finder, identifier: identifier, sameJudge: sameJudge, crownedPhoto: opts.crowned, caseMaker: opts.caseMaker}
	if opts.portrait != nil {
		portrait, err := aicommand.NewChampionPortraitCreator(providers, map[string]aiport.ChampionPortraitAgent{"fake": opts.portrait}, copyingImages{}, programs.NewPureGoCrownOverlay())
		if err != nil {
			t.Fatal(err)
		}
		ai.championPortrait = portrait
	}
	on := platform{reader: opts.reader, sender: chat, delivery: chat}
	e := newEngineWithWorkerSlots(cfg, databases, on, ai, nil, nil, nil, opts.championSlots, opts.caseSlots, slog.New(slog.NewTextHandler(io.Discard, nil)))
	e.pollEvery = 10 * time.Millisecond
	return &testBot{t: t, cfg: cfg, chat: chat, agent: agent, databases: databases, engine: e}
}

func newTestBot(t *testing.T) *testBot {
	t.Helper()
	cfg := testConfig(t)
	return startBot(t, cfg, newFakeChat(cfg.group(), armedAt), newBlockingAgent())
}

func (b *testBot) cycle() {
	b.t.Helper()
	if err := b.engine.cycle(b.t.Context()); err != nil {
		b.t.Fatalf("cycle: %v", err)
	}
}

func (b *testBot) sentTexts() []string {
	var texts []string
	for _, reply := range b.chat.delivered() {
		texts = append(texts, reply.Text)
	}
	return texts
}

func (b *testBot) waitStarted(n int) {
	b.t.Helper()
	for range n {
		select {
		case <-b.agent.started:
		case <-time.After(5 * time.Second):
			b.t.Fatal("AI search did not start")
		}
	}
}

func (b *testBot) votes(number int) int {
	b.t.Helper()
	every, err := b.databases.bot.Nominations(b.t.Context())
	if err != nil {
		b.t.Fatal(err)
	}
	for _, nomination := range every {
		if nomination.Number == number {
			return nomination.Votes
		}
	}
	b.t.Fatalf("nomination %d does not exist", number)
	return 0
}

func assertSentOnce(t *testing.T, replies []string) {
	t.Helper()
	seen := map[string]bool{}
	for _, text := range replies {
		if seen[text] {
			t.Fatalf("reply sent twice: %q in %q", text, replies)
		}
		seen[text] = true
	}
}

func TestMessagesApplyInOrderSoStatusShowsTheVoteBeforeIt(t *testing.T) {
	b := newTestBot(t)
	b.chat.say(blairID, "!gt Grace Hopper. Wrote the first compiler")
	b.chat.say(caseyID, "!!Y")
	b.chat.say(alexID, "!gtstatus")
	b.cycle()

	sent := b.sentTexts()
	if len(sent) != 3 {
		t.Fatalf("want announcement, vote and status, got %q", sent)
	}
	for _, text := range sent {
		if !strings.HasPrefix(text, "@gentalent-bot says: ") {
			t.Fatalf("B140 every text reply carries the prefix once: %q", text)
		}
	}
	if !strings.Contains(sent[0], "Grace Hopper") || !strings.Contains(sent[1], "2/3") || !strings.Contains(sent[2], "2/3 votes in") {
		t.Fatalf("D6 replies out of message order: %q", sent)
	}
	b.cycle()
	if got := b.sentTexts(); len(got) != 3 {
		t.Fatalf("the bot answered its own replies or a handled message again: %q", got)
	}
}

func TestRelayAfterACrashBetweenStepsSendsEachReplyOnce(t *testing.T) {
	b := newTestBot(t)
	ctx := t.Context()
	e := b.engine

	b.chat.say(blairID, "!gt Grace Hopper. Wrote the first compiler")
	if err := e.poller.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	first, err := e.inbox.Next(ctx)
	if err != nil || first == nil {
		t.Fatalf("inbox: %v %v", first, err)
	}
	if _, err := e.bot.Handle(ctx, chatMessage(*first)); err != nil {
		t.Fatal(err)
	}
	b.cycle()

	b.chat.say(caseyID, "!!Y")
	if err := e.poller.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	second, err := e.inbox.Next(ctx)
	if err != nil || second == nil {
		t.Fatalf("inbox: %v %v", second, err)
	}
	if _, err := e.bot.Handle(ctx, chatMessage(*second)); err != nil {
		t.Fatal(err)
	}
	if err := e.relay(ctx); err != nil {
		t.Fatal(err)
	}
	b.cycle()

	b.chat.say(alexID, "!!N")
	if err := e.poller.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	third, err := e.inbox.Next(ctx)
	if err != nil || third == nil {
		t.Fatalf("inbox: %v %v", third, err)
	}
	if _, err := e.bot.Handle(ctx, chatMessage(*third)); err != nil {
		t.Fatal(err)
	}
	unrelayed, err := e.bot.Unrelayed(ctx)
	if err != nil || len(unrelayed) == 0 {
		t.Fatalf("unrelayed: %v %v", unrelayed, err)
	}
	if err := e.replies.Enqueue(ctx, []mcommand.Outgoing{{Key: unrelayed[0].Key, Text: unrelayed[0].Text}}); err != nil {
		t.Fatal(err)
	}
	b.cycle()
	b.cycle()

	sent := b.sentTexts()
	assertSentOnce(t, sent)
	if len(sent) != 3 || b.votes(1) != 3 {
		t.Fatalf("want one reply per message and every vote counted once, got %q and %d votes", sent, b.votes(1))
	}
}

func TestTwoPhotoSearchesRunWhileAVoteIsApplied(t *testing.T) {
	b := newTestBot(t)
	b.chat.say(blairID, "!!gt Grace Hopper. Wrote the first compiler")
	b.chat.say(caseyID, "!!gt Ada Lovelace. Wrote the first program")
	b.cycle()
	b.waitStarted(2)

	b.chat.say(alexID, "!!Y 1")
	b.cycle()
	sent := b.sentTexts()
	if len(sent) != 3 || !strings.Contains(sent[2], "2/3") {
		t.Fatalf("the vote waited for the photo searches: %q", sent)
	}

	close(b.agent.release)
	for range 2 {
		select {
		case result := <-b.engine.photos.results:
			if result.Failure != "" || len(result.Photos) != aidomain.PhotoCount || result.Provider != "fake:test" || result.Sources == "" {
				t.Fatalf("photo result %+v", result)
			}
			if err := b.engine.attach(t.Context(), result); err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("photo search never finished")
		}
	}
	b.cycle()
	photos := 0
	for _, reply := range b.chat.delivered() {
		if reply.Text == "" && reply.Attachment != "" {
			photos++
			if !strings.Contains(reply.Attachment, filepath.Join(workerMediaDir(b.cfg.MediaDir, b.cfg.NominationsDatabase, true), "nominations")) {
				t.Fatalf("D26 photos belong in the nomination's folder: %s", reply.Attachment)
			}
		}
	}
	if photos != 2*aidomain.PhotoCount {
		t.Fatalf("want three photos per nomination, got %d in %+v", photos, b.chat.delivered())
	}
	if runs, _ := b.agent.counts(); runs != 2 {
		t.Fatalf("photos-searched-at-most-once-per-nomination: %d searches", runs)
	}
}

func TestShutdownCancelsSearchesAndTheNextStartAbandonsThem(t *testing.T) {
	cfg := testConfig(t)
	chat := newFakeChat(cfg.group(), armedAt)
	agent := newBlockingAgent()
	b := startBot(t, cfg, chat, agent)
	chat.say(blairID, "!!gt Grace Hopper. Wrote the first compiler")

	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error)
	go func() { stopped <- b.engine.run(ctx, false) }()
	b.waitStarted(1)
	cancel()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatalf("shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the engine did not stop")
	}
	if _, canceled := agent.counts(); canceled != 1 {
		t.Fatal("shutdown left the photo search running")
	}
	if err := b.databases.close(); err != nil {
		t.Fatalf("close databases: %v", err)
	}

	restarted := startBot(t, cfg, chat, agent)
	if err := restarted.engine.run(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	sent := restarted.sentTexts()
	if !strings.Contains(sent[len(sent)-1], "interrupted") {
		t.Fatalf("D7 the Group is told the search was interrupted: %q", sent)
	}
	if runs, _ := agent.counts(); runs != 1 {
		t.Fatalf("D7 an interrupted search is never rerun: %d runs", runs)
	}
}

func TestAFailingMessageWaitsForTheNextPollWithoutStoppingTheBot(t *testing.T) {
	b := newTestBot(t)
	b.chat.say(blairID, "!gt Grace Hopper. Wrote the first compiler")
	b.cycle()

	gifs := b.breakGifBank()
	b.chat.say(alexID, "!gtshame @Blair for that pitch")
	b.chat.say(caseyID, "!gtstatus")
	if err := b.engine.cycle(t.Context()); err == nil {
		t.Fatal("D22 the failing message is reported")
	}
	if sent := b.sentTexts(); len(sent) != 1 {
		t.Fatalf("a later message jumped the failing one: %q", sent)
	}

	if err := os.Remove(gifs); err != nil {
		t.Fatal(err)
	}
	b.cycle()
	sent := b.sentTexts()
	if len(sent) != 3 || !strings.Contains(sent[1], "SHAME") || !strings.Contains(sent[2], "Grace Hopper") {
		t.Fatalf("D22 the failed message is retried first, then the rest: %q", sent)
	}
}

func (b *testBot) breakGifBank() string {
	b.t.Helper()
	gifs := filepath.Join(b.cfg.MediaDir, "shame-gifs")
	if err := os.MkdirAll(b.cfg.MediaDir, 0o700); err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(gifs, []byte("not a folder"), 0o600); err != nil {
		b.t.Fatal(err)
	}
	return gifs
}

func TestRunOnceRaisesAnErrorAndStopsTheSearchItStarted(t *testing.T) {
	b := newTestBot(t)
	b.chat.say(blairID, "!gt Grace Hopper. Wrote the first compiler")
	b.cycle()
	b.breakGifBank()
	b.chat.say(caseyID, "!!gt Ada Lovelace. Wrote the first program")
	b.chat.say(alexID, "!gtshame @Blair for that pitch")

	stopped := make(chan error)
	go func() { stopped <- b.engine.run(t.Context(), true) }()
	select {
	case err := <-stopped:
		if err == nil {
			t.Fatal("B166 run --once lets the failure raise")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("run --once hung on its photo search after an error")
	}
	if runs, canceled := b.agent.counts(); runs != canceled {
		t.Fatalf("the search started by the failed run was left running: %d runs, %d canceled", runs, canceled)
	}
}

func TestAnUnreadableAnnouncementLeavesReactionVotesAlone(t *testing.T) {
	b := newTestBot(t)
	b.chat.say(blairID, "!gt Grace Hopper. Wrote the first compiler")
	b.cycle()
	b.cycle()
	announcement := "sent-1"
	b.chat.react(announcement, caseyID, "👍🏽")
	b.cycle()
	if b.votes(1) != 2 {
		t.Fatalf("B66 a thumbs up on the announcement is a yes: %d votes", b.votes(1))
	}

	b.chat.unreadable(announcement)
	b.cycle()
	if b.votes(1) != 2 {
		t.Fatalf("B75 a failed read changed votes: %d votes", b.votes(1))
	}
}

func TestAVoteThatRepliesToAnAnnouncementCountsOnThatNomination(t *testing.T) {
	b := newTestBot(t)
	b.chat.say(blairID, "!gt Grace Hopper. Wrote the first compiler")
	b.chat.say(caseyID, "!gt Katherine Johnson. Orbital math")
	b.cycle()
	sent := b.chat.delivered()
	if len(sent) != 2 {
		t.Fatalf("want two announcements, got %q", b.sentTexts())
	}
	b.cycle()

	b.chat.say(alexID, "!!Y")
	b.chat.reply(alexID, "!!N", "sent-1")
	b.cycle()

	replies := b.sentTexts()[2:]
	if len(replies) != 2 {
		t.Fatalf("want a refusal and a vote reply, got %q", replies)
	}
	if !strings.Contains(replies[0], "Grace Hopper") || !strings.Contains(replies[0], "Katherine Johnson") {
		t.Fatalf("the unnamed vote must be refused listing both Nominations, got %q", replies[0])
	}
	if !strings.Contains(replies[1], "Grace Hopper") || strings.Contains(replies[1], "Katherine Johnson") {
		t.Fatalf("the reply to the first announcement must vote on that Nomination only, got %q", replies[1])
	}
}

func TestAReplyToAnUnreconciledAnnouncementNeverVotesOnAnotherNomination(t *testing.T) {
	b := newTestBot(t)
	b.chat.say(blairID, "!gt Grace Hopper. Wrote the first compiler")
	b.chat.say(alexID, "!!Y 1")
	b.chat.say(caseyID, "!!Y 1")
	b.chat.say(blairID, "!final 1")
	b.chat.say(blairID, "!gt Ada Lovelace. Wrote the first program")
	b.cycle()

	b.chat.reply(caseyID, "!!N", "sent-1")
	b.cycle()
	if votes := b.votes(2); votes != 1 {
		t.Fatalf("D36 a reply to Grace Hopper's announcement, sent but not yet reconciled, voted on Ada Lovelace: %d votes", votes)
	}
	sent := b.sentTexts()
	if !strings.Contains(sent[len(sent)-1], "Which Nomination? Name one") {
		t.Fatalf("Q7 the vote is refused with the open Nominations: %q", sent[len(sent)-1])
	}
}

func TestReactionsOnEveryOpenTagAreFetchedTogetherAndCountedOnTheirOwnNomination(t *testing.T) {
	cfg := testConfig(t)
	fake := newFakeChat(cfg.group(), armedAt)
	reader := newGatedReader(fake)
	b := startBotWithOptions(t, cfg, fake, newBlockingAgent(), botOptions{reader: reader})
	b.chat.say(blairID, "!gt Grace Hopper. Wrote the first compiler")
	b.chat.say(caseyID, "!gt Alan Turing. Broke Enigma")
	b.cycle()
	b.cycle()
	b.chat.react(b.sentID("Grace Hopper"), alexID, "👍")
	b.chat.react(b.sentID("Alan Turing"), alexID, "👎")

	reader.expectTogether(2)
	b.cycle()
	if grace, alan := b.votes(1), b.votes(2); grace != 2 || alan != 2 {
		t.Fatalf("both announcements' reactions count, each on its own nomination: %d %d\n%s", grace, alan, strings.Join(b.sentTexts(), "\n---\n"))
	}
}

func TestAutoStartIsCheckedOnlyWhileAPeriodIsUnsettledAndAtMostOnceAMinuteWhenIdle(t *testing.T) {
	e := &engine{autoMonthly: true, autoYearly: true, timezone: time.UTC}
	at := time.Date(2026, time.March, 10, 12, 0, 0, 0, time.UTC)
	open := chat.PollSnapshot{}
	if !e.autoStartWorthChecking(at, open, false) {
		t.Fatal("the first idle cycle checks for a due award show")
	}
	if e.autoStartWorthChecking(at.Add(3*time.Second), open, false) {
		t.Fatal("an idle cycle within a minute skips the check")
	}
	if !e.autoStartWorthChecking(at.Add(6*time.Second), open, true) {
		t.Fatal("a handled message or finalization checks at once")
	}
	if !e.autoStartWorthChecking(at.Add(6*time.Second+autoAwardCheckEvery), open, false) {
		t.Fatal("an idle cycle checks again after a minute")
	}
	if !e.autoStartWorthChecking(time.Date(2026, time.April, 1, 0, 0, 1, 0, time.UTC), open, false) {
		t.Fatal("a new month checks at once")
	}
	if e.autoStartWorthChecking(at.Add(time.Hour), chat.PollSnapshot{ActiveAwardShow: true}, true) {
		t.Fatal("an active award show never auto-starts another")
	}
	settled := chat.PollSnapshot{SettledPeriods: []nport.PeriodKey{{Kind: domain.AwardMonthly, Period: "2026-02"}, {Kind: domain.AwardYearly, Period: "2025"}}}
	if e.autoStartWorthChecking(at.Add(2*time.Hour), settled, true) {
		t.Fatal("settled periods without history are never checked")
	}
	withHistory := chat.PollSnapshot{HasAwardShowHistory: true, SettledPeriods: settled.SettledPeriods}
	if !e.autoStartWorthChecking(at.Add(2*time.Hour), withHistory, false) {
		t.Fatal("when award show history exists, periodic check runs to discover earlier unsettled periods")
	}
	if e.autoStartWorthChecking(at.Add(2*time.Hour+10*time.Second), withHistory, false) {
		t.Fatal("with award show history, idle cycles still throttle to once a minute")
	}
	e.autoYearly = false
	if e.autoStartWorthChecking(at.Add(3*time.Hour), chat.PollSnapshot{SettledPeriods: settled.SettledPeriods[:1]}, true) {
		t.Fatal("a turned-off yearly show never needs a check")
	}
	if (&engine{timezone: time.UTC}).autoStartWorthChecking(at, open, true) {
		t.Fatal("with both automatic shows off nothing is checked")
	}
}

func TestAMonthlyAwardShowStartsItselfOnceTheMonthEnds(t *testing.T) {
	cfg := testConfig(t)
	cfg.Timezone, cfg.AwardsAutoYearly = "UTC", false
	clock := &testClock{now: armedAt}
	b := startBotWithOptions(t, cfg, newFakeChat(cfg.group(), armedAt), newBlockingAgent(), botOptions{now: clock.Now})
	b.certify(blairID, "Grace Hopper", alexID, caseyID)
	b.certify(caseyID, "Alan Turing", alexID, blairID)
	b.cycle()
	if b.snapshot().ActiveAwardShow {
		t.Fatal("no award show starts while its month is still running")
	}
	month := armedAt.UTC()
	clock.set(time.Date(month.Year(), month.Month()+1, 1, 0, 0, 30, 0, time.UTC))
	before := len(b.chat.delivered())
	b.cycle()
	if !b.snapshot().ActiveAwardShow || !strings.Contains(joinedTexts(b.sentSince(before)), "started") {
		t.Fatalf("the month's award show starts itself once it ends: %s", joinedTexts(b.sentSince(before)))
	}
	clock.advance(2 * autoAwardCheckEvery)
	before = len(b.chat.delivered())
	b.cycle()
	if strings.Contains(joinedTexts(b.sentSince(before)), "started") {
		t.Fatalf("one award show per month: %s", joinedTexts(b.sentSince(before)))
	}
}

func TestEngineFaceOffSplitCardReactionsVoteSentAtAndReplyBinding(t *testing.T) {
	cfg := awardConfig(t)
	cfg.AwardsPacing = "immediate"
	cfg.SingleBangVotes = true
	clock := &testClock{now: armedAt}
	fake := newFakeChat(cfg.group(), armedAt)
	agent := newBlockingAgent()
	close(agent.release)
	b := startBotWithOptions(t, cfg, fake, agent, botOptions{now: clock.Now})

	certifyWithPhoto := func(nominator, name string, voters ...string) {
		t.Helper()
		b.chat.sayAt(nominator, "!!gt "+name+". Fictional pioneer", clock.Now())
		b.cycle()
		select {
		case result := <-b.engine.photos.results:
			if err := writeTestJPEG(result.Strip); err != nil {
				t.Fatal(err)
			}
			if err := b.engine.attach(t.Context(), result); err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("photo search for %s did not finish", name)
		}
		for _, voter := range voters {
			b.chat.sayAt(voter, "!!Y", clock.Now())
		}
		b.chat.sayAt(nominator, "!final", clock.Now())
		b.cycle()
		clock.advance(time.Minute)
	}

	certifyWithPhoto(alexID, "Ada Lovelace", blairID, caseyID)
	certifyWithPhoto(blairID, "Grace Hopper", alexID, caseyID)
	certifyWithPhoto(caseyID, "Alan Turing", alexID, blairID)
	certifyWithPhoto(alexID, "Katherine Johnson", blairID, caseyID)

	beforeStart := len(b.chat.delivered())
	b.chat.sayAt(alexID, "!gtawards all", clock.Now())
	b.cycle()
	b.cycle()

	startReplies := b.sentSince(beforeStart)
	if len(startReplies) != 2 {
		t.Fatalf("want split card and text replies on start, got %+v", startReplies)
	}
	if startReplies[0].Attachment == "" || startReplies[0].Text != "" || startReplies[0].Tag != "faceoff-card/1" {
		t.Fatalf("want attachment-only faceoff-card/1 first, got %+v", startReplies[0])
	}
	if startReplies[1].Attachment != "" || !strings.Contains(startReplies[1].Text, "Vote:") || startReplies[1].Tag != "faceoff/1" {
		t.Fatalf("want text-only faceoff/1 second, got %+v", startReplies[1])
	}

	sentAll := b.chat.delivered()
	var cardID, textID string
	for i, msg := range sentAll {
		if msg.Tag == "faceoff-card/1" {
			cardID = "sent-" + strconv.Itoa(i+1)
		}
		if msg.Tag == "faceoff/1" {
			textID = "sent-" + strconv.Itoa(i+1)
		}
	}
	if cardID == "" || textID == "" {
		t.Fatalf("could not find faceoff-card/1 and faceoff/1 message IDs in %+v", sentAll)
	}

	b.chat.react(cardID, alexID, "1️⃣")
	b.chat.react(textID, blairID, "2️⃣")
	b.cycle()

	snap := b.snapshot()
	if snap.OpenFaceOff != 1 {
		t.Fatalf("expected face-off 1 still open with 2/3 votes, got %+v", snap)
	}
	statusMid, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusMid, "Votes: 2/3 in (#1: 1 · #2: 1)") {
		t.Fatalf("reactions on faceoff-card/1 and faceoff/1 must both count:\n%s", statusMid)
	}

	beforeClose := len(b.chat.delivered())
	deadline := snap.OpenFaceOffOpenedAt.Add(time.Duration(cfg.AwardsFaceOffHours) * time.Hour)
	b.chat.sayAt(caseyID, "!2", deadline.Add(-2*time.Second))
	clock.set(deadline.Add(5 * time.Second))
	b.cycle()
	b.cycle()

	closeText := joinedTexts(b.sentSince(beforeClose))
	if !strings.Contains(closeText, "(2–1)") {
		t.Fatalf("Casey's !2 sent 2s before deadline must count on face-off 1 (2-1):\n%s", closeText)
	}
	afterClose := b.snapshot()
	if afterClose.OpenFaceOff != 2 {
		t.Fatalf("expected face-off 1 closed and face-off 2 open, got %+v", afterClose)
	}
	status2, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(status2, "Votes: 0/3 in") {
		t.Fatalf("late-processed vote sent before deadline must not leak onto face-off 2:\n%s", status2)
	}

	beforeStale := len(b.chat.delivered())
	b.chat.replyAt(alexID, "!1", textID, clock.Now().Add(time.Second))
	b.chat.replyAt(blairID, "!1", cardID, clock.Now().Add(2*time.Second))
	b.cycle()

	staleReplies := b.sentSince(beforeStale)
	if len(staleReplies) != 2 {
		t.Fatalf("expected refusal replies for both stale face-off 1 replies, got %+v", staleReplies)
	}
	for _, r := range staleReplies {
		if !strings.Contains(r.Text, "No face-off is open right now") {
			t.Fatalf("stale reply to faceoff/1 or faceoff-card/1 must be refused, got %+v", r)
		}
	}
	statusAfterStale, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusAfterStale, "Votes: 0/3 in") {
		t.Fatalf("stale replies must not vote on face-off 2:\n%s", statusAfterStale)
	}

	beforeUnreadable := len(b.chat.delivered())
	b.chat.unreadable(textID)
	b.chat.unreadable(cardID)
	b.chat.replyAt(caseyID, "!1", textID, clock.Now().Add(3*time.Second))
	b.chat.replyAt(alexID, "!1", cardID, clock.Now().Add(4*time.Second))
	b.cycle()

	unreadableReplies := b.sentSince(beforeUnreadable)
	if len(unreadableReplies) != 2 {
		t.Fatalf("expected refusal replies for both unreadable stale face-off 1 quotes, got %+v", unreadableReplies)
	}
	for _, r := range unreadableReplies {
		if !strings.Contains(r.Text, "No face-off is open right now") {
			t.Fatalf("unreadable stale quote to faceoff/1 or faceoff-card/1 must be refused, got %+v", r)
		}
	}
	statusAfterUnreadable, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusAfterUnreadable, "Votes: 0/3 in") {
		t.Fatalf("unreadable stale quotes must not redirect votes onto face-off 2:\n%s", statusAfterUnreadable)
	}
}

type failOnceReplyWriter struct {
	port.ReplyWriter
	failed bool
}

func (w *failOnceReplyWriter) Enqueue(ctx context.Context, outgoing []mdomain.Outgoing) error {
	if !w.failed {
		w.failed = true
		return errors.New("injected relay failure")
	}
	return w.ReplyWriter.Enqueue(ctx, outgoing)
}

func TestEngineDefersFaceOffClosureWhenInboxRelayFailsMidDelayedBatch(t *testing.T) {
	cfg := awardConfig(t)
	cfg.AwardsPacing = "immediate"
	cfg.SingleBangVotes = true
	clock := &testClock{now: armedAt}
	b := startBotWithOptions(t, cfg, newFakeChat(cfg.group(), armedAt), newBlockingAgent(), botOptions{now: clock.Now})
	b.certify(alexID, "Ada Lovelace", blairID, caseyID)
	b.certify(blairID, "Grace Hopper", alexID, caseyID)
	b.certify(caseyID, "Alan Turing", alexID, blairID)
	b.certify(alexID, "Katherine Johnson", blairID, caseyID)

	b.chat.sayAt(alexID, "!gtawards all", clock.Now())
	b.cycle()
	snap := b.snapshot()
	if snap.OpenFaceOff != 1 {
		t.Fatalf("expected face-off 1 open, got %+v", snap)
	}

	beforeBatch := len(b.chat.delivered())
	deadline := snap.OpenFaceOffOpenedAt.Add(time.Duration(cfg.AwardsFaceOffHours) * time.Hour)
	clock.set(deadline.Add(5 * time.Second))
	b.chat.sayAt(blairID, "!2", deadline.Add(-2*time.Second))
	b.chat.sayAt(caseyID, "!2", deadline.Add(-time.Second))

	b.engine.replies.Store = &failOnceReplyWriter{ReplyWriter: b.engine.replies.Store}
	if err := b.engine.cycle(t.Context()); err == nil {
		t.Fatal("expected first cycle to return the injected relay failure")
	}
	if mid := b.snapshot(); mid.OpenFaceOff != 1 {
		t.Fatalf("face-off 1 must stay open until inbox drains, got %+v", mid)
	}

	b.cycle()
	b.cycle()
	batchText := joinedTexts(b.sentSince(beforeBatch))
	if !strings.Contains(batchText, "(2–0)") {
		t.Fatalf("both timely votes must apply before wall-time closure on retry (2-0):\n%s", batchText)
	}
	if after := b.snapshot(); after.OpenFaceOff != 2 {
		t.Fatalf("expected face-off 2 open after retry drained inbox, got %+v", after)
	}
}

func TestEngineDelayedBatchAppliesMultipleTimelyVotesRefusesLateUnquotedAndClosesAtWallTime(t *testing.T) {
	cfg := awardConfig(t)
	cfg.AwardsPacing = "immediate"
	cfg.SingleBangVotes = true
	clock := &testClock{now: armedAt}
	b := startBotWithOptions(t, cfg, newFakeChat(cfg.group(), armedAt), newBlockingAgent(), botOptions{now: clock.Now})
	b.certify(alexID, "Ada Lovelace", blairID, caseyID)
	b.certify(blairID, "Grace Hopper", alexID, caseyID)
	b.certify(caseyID, "Alan Turing", alexID, blairID)
	b.certify(alexID, "Katherine Johnson", blairID, caseyID)

	b.chat.sayAt(alexID, "!gtawards all", clock.Now())
	b.cycle()
	snap := b.snapshot()
	if snap.OpenFaceOff != 1 {
		t.Fatalf("expected face-off 1 open, got %+v", snap)
	}

	beforeBatch := len(b.chat.delivered())
	deadline := snap.OpenFaceOffOpenedAt.Add(time.Duration(cfg.AwardsFaceOffHours) * time.Hour)
	clock.set(deadline.Add(5 * time.Second))
	b.chat.sayAt(blairID, "!2", deadline.Add(-2*time.Second))
	b.chat.sayAt(caseyID, "!2", deadline.Add(-time.Second))
	b.chat.sayAt(alexID, "!1", deadline.Add(time.Second))
	b.cycle()
	b.cycle()

	batchText := joinedTexts(b.sentSince(beforeBatch))
	if !strings.Contains(batchText, "Voting on this face-off is closed.") {
		t.Fatalf("late unquoted vote after deadline must be refused as closed:\n%s", batchText)
	}
	if !strings.Contains(batchText, "(2–0)") {
		t.Fatalf("both timely votes must count on face-off 1 without late vote (2-0):\n%s", batchText)
	}
	after := b.snapshot()
	if after.OpenFaceOff != 2 {
		t.Fatalf("expected face-off 2 open after wall-time closure, got %+v", after)
	}
	status2, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(status2, "Votes: 0/3 in") {
		t.Fatalf("late unquoted vote must not leak onto face-off 2:\n%s", status2)
	}
}

type missingMessageReader struct {
	port.PollReader
	missing string
}

func (r missingMessageReader) Retrieve(ctx context.Context, id string) (mdomain.Message, error) {
	if id == r.missing {
		return mdomain.Message{}, port.ErrMessageMissing
	}
	return r.PollReader.Retrieve(ctx, id)
}

func TestEngineSplitFaceOffReactionOutagePreservesPriorVotesAndHandlesDeletedCard(t *testing.T) {
	cfg := awardConfig(t)
	cfg.AwardsPacing = "immediate"
	clock := &testClock{now: armedAt}
	fake := newFakeChat(cfg.group(), armedAt)
	agent := newBlockingAgent()
	close(agent.release)
	b := startBotWithOptions(t, cfg, fake, agent, botOptions{now: clock.Now})

	certifyWithPhoto := func(nominator, name string, voters ...string) {
		t.Helper()
		b.chat.sayAt(nominator, "!!gt "+name+". Fictional pioneer", clock.Now())
		b.cycle()
		select {
		case result := <-b.engine.photos.results:
			if err := writeTestJPEG(result.Strip); err != nil {
				t.Fatal(err)
			}
			if err := b.engine.attach(t.Context(), result); err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("photo search for %s did not finish", name)
		}
		for _, voter := range voters {
			b.chat.sayAt(voter, "!!Y", clock.Now())
		}
		b.chat.sayAt(nominator, "!final", clock.Now())
		b.cycle()
		clock.advance(time.Minute)
	}

	certifyWithPhoto(alexID, "Ada Lovelace", blairID, caseyID)
	certifyWithPhoto(blairID, "Grace Hopper", alexID, caseyID)

	b.chat.sayAt(alexID, "!gtawards all", clock.Now())
	b.cycle()
	b.cycle()

	sentAll := b.chat.delivered()
	var cardID, textID string
	for i, msg := range sentAll {
		if msg.Tag == "faceoff-card/1" {
			cardID = "sent-" + strconv.Itoa(i+1)
		}
		if msg.Tag == "faceoff/1" {
			textID = "sent-" + strconv.Itoa(i+1)
		}
	}
	if cardID == "" || textID == "" {
		t.Fatalf("expected faceoff-card/1 and faceoff/1 messages, got %+v", sentAll)
	}

	b.chat.react(cardID, alexID, "1️⃣")
	b.cycle()

	status1, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(status1, "Votes: 1/3 in (#1: 1 · #2: 0)") {
		t.Fatalf("expected Alex's card reaction recorded:\n%s", status1)
	}

	b.chat.unreadable(cardID)
	b.chat.react(textID, alexID, "2️⃣")
	conflictEngine := newEngineWithWorkerSlots(b.cfg, b.databases, platform{reader: b.chat, sender: b.chat, delivery: b.chat}, aiAgents{}, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := conflictEngine.cycle(t.Context()); err != nil {
		t.Fatalf("conflict cycle during card outage: %v", err)
	}
	statusConflict, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusConflict, "Votes: 0/3 in (#1: 0 · #2: 0)") {
		t.Fatalf("conflicting opposite text reaction across restart while card is unreachable must cancel rather than count as #2:\n%s", statusConflict)
	}

	b.chat.setReactions(textID, alexID)
	b.chat.setReactions(textID, blairID, "2️⃣")
	recovered := newEngineWithWorkerSlots(b.cfg, b.databases, platform{reader: missingMessageReader{PollReader: b.chat, missing: ""}, sender: b.chat, delivery: b.chat}, aiAgents{}, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	fake.mu.Lock()
	delete(fake.unread, cardID)
	fake.mu.Unlock()
	if err := recovered.cycle(t.Context()); err != nil {
		t.Fatalf("recovered cycle: %v", err)
	}
	statusBoth, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusBoth, "Votes: 2/3 in (#1: 1 · #2: 1)") {
		t.Fatalf("expected Alex on card and Blair on text both active:\n%s", statusBoth)
	}

	b.chat.unreadable(textID)
	deletedCardWhileTextTimeout := newEngineWithWorkerSlots(b.cfg, b.databases, platform{reader: missingMessageReader{PollReader: b.chat, missing: cardID}, sender: b.chat, delivery: b.chat}, aiAgents{}, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := deletedCardWhileTextTimeout.cycle(t.Context()); err != nil {
		t.Fatalf("cycle when card is confirmed deleted and text times out: %v", err)
	}

	statusDeleted, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusDeleted, "Votes: 1/3 in (#1: 0 · #2: 1)") {
		t.Fatalf("confirmed deleted card across restart while text times out must clear Alex's card reaction and preserve Blair's text vote:\n%s", statusDeleted)
	}
}

func TestEnginePreservesSameMessageConflictsAcrossSourcesAndCountsSwitchOnClosingPoll(t *testing.T) {
	cfg := awardConfig(t)
	cfg.AwardsPacing = "immediate"
	clock := &testClock{now: armedAt}
	fake := newFakeChat(cfg.group(), armedAt)
	agent := newBlockingAgent()
	close(agent.release)
	b := startBotWithOptions(t, cfg, fake, agent, botOptions{now: clock.Now})

	certifyWithPhoto := func(nominator, name string, voters ...string) {
		t.Helper()
		b.chat.sayAt(nominator, "!!gt "+name+". Fictional pioneer", clock.Now())
		b.cycle()
		select {
		case result := <-b.engine.photos.results:
			if err := writeTestJPEG(result.Strip); err != nil {
				t.Fatal(err)
			}
			if err := b.engine.attach(t.Context(), result); err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("photo search for %s did not finish", name)
		}
		for _, voter := range voters {
			b.chat.sayAt(voter, "!!Y", clock.Now())
		}
		b.chat.sayAt(nominator, "!final", clock.Now())
		b.cycle()
		clock.advance(time.Minute)
	}

	certifyWithPhoto(alexID, "Ada Lovelace", blairID, caseyID)
	certifyWithPhoto(blairID, "Grace Hopper", alexID, caseyID)

	b.chat.sayAt(alexID, "!gtawards all", clock.Now())
	b.cycle()
	b.cycle()

	sentAll := b.chat.delivered()
	var cardID, textID, faceOffText string
	for i, msg := range sentAll {
		if msg.Tag == "faceoff-card/1" {
			cardID = "sent-" + strconv.Itoa(i+1)
		}
		if msg.Tag == "faceoff/1" {
			textID = "sent-" + strconv.Itoa(i+1)
			faceOffText = msg.Text
		}
	}
	if cardID == "" || textID == "" {
		t.Fatalf("expected faceoff-card/1 and faceoff/1 messages, got %+v", sentAll)
	}
	secondChoiceName := "Grace Hopper"
	if strings.Contains(faceOffText, "#2 Ada Lovelace") {
		secondChoiceName = "Ada Lovelace"
	}

	b.chat.react(cardID, alexID, "1️⃣")
	b.chat.setReactions(textID, alexID, "1️⃣", "2️⃣")
	b.cycle()

	statusConflict, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusConflict, "Votes: 0/3 in (#1: 0 · #2: 0)") {
		t.Fatalf("same-message 1️⃣+2️⃣ conflict on text must block card 1️⃣ vote, got:\n%s", statusConflict)
	}

	b.chat.unreadable(textID)
	restarted := newEngineWithWorkerSlots(b.cfg, b.databases, platform{reader: b.chat, sender: b.chat, delivery: b.chat}, aiAgents{}, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := restarted.cycle(t.Context()); err != nil {
		t.Fatalf("restarted cycle during text outage: %v", err)
	}
	statusOutage, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusOutage, "Votes: 0/3 in (#1: 0 · #2: 0)") {
		t.Fatalf("persisted same-message text conflict must keep blocking card 1️⃣ during text outage:\n%s", statusOutage)
	}

	fake.mu.Lock()
	delete(fake.unread, textID)
	fake.mu.Unlock()
	b.chat.setReactions(textID, alexID, "1️⃣")
	b.chat.setReactions(cardID, alexID, "1️⃣")
	b.chat.setReactions(cardID, blairID, "1️⃣")
	b.chat.setReactions(cardID, caseyID, "2️⃣")
	if err := restarted.cycle(t.Context()); err != nil {
		t.Fatalf("all-voted cycle: %v", err)
	}
	statusAllVoted, err := b.databases.bot.StatusReport(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusAllVoted, "Votes: 3/3 in (#1: 2 · #2: 1)") {
		t.Fatalf("expected all 3 votes counted (#1: 2, #2: 1), got:\n%s", statusAllVoted)
	}

	clock.advance(domain.ResultDelay + 2*time.Second)
	b.chat.setReactions(textID, alexID, "2️⃣")
	b.chat.setReactions(cardID, alexID, "2️⃣")
	beforeClose := len(b.chat.delivered())
	if err := restarted.cycle(t.Context()); err != nil {
		t.Fatalf("closing cycle with late-polled switch: %v", err)
	}
	closingReplies := b.sentSince(beforeClose)
	var verdict string
	for _, r := range closingReplies {
		verdict += r.Text + "\n"
	}
	if !strings.Contains(verdict, "Champion: "+secondChoiceName) {
		t.Fatalf("closing poll after deadline must count Alex's switch to #2 %s, got:\n%s", secondChoiceName, verdict)
	}
}

type countingGroupStore struct {
	*nsqlite.Store
	applies int
	callers []string
}

func (c *countingGroupStore) Apply(ctx context.Context, messageID string, change nport.Change) error {
	c.applies++
	var pcs [12]uintptr
	n := runtime.Callers(2, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	for {
		f, more := frames.Next()
		if strings.Contains(f.Function, "engine") || strings.Contains(f.Function, "Bot") || !more {
			c.callers = append(c.callers, f.Function)
			break
		}
	}
	return c.Store.Apply(ctx, messageID, change)
}

func (c *countingGroupStore) claimChampionMediaCalls() int {
	count := 0
	for _, caller := range c.callers {
		if strings.Contains(caller, "ClaimChampionMedia") {
			count++
		}
	}
	return count
}

func TestEngineSkipsNoOpClaimChampionMediaOnOrdinaryChatAndClaimsAtomicallyOnCompletion(t *testing.T) {
	ctx := t.Context()
	cfg := awardConfig(t)
	cfg.AwardsPacing = "immediate"
	cfg.AwardsChampionMediaMode = "ai_portrait"
	clock := &testClock{now: armedAt}
	paths := cfg.databases(true)
	binding := worker.Binding(cfg.group())

	msgDB, err := sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer msgDB.Close()
	if err := sqlitedb.Migrate(ctx, msgDB, msqlite.Migrations()); err != nil {
		t.Fatal(err)
	}
	inbox := msqlite.New(msgDB)
	if err := inbox.StartWorker(ctx, binding); err != nil {
		t.Fatal(err)
	}
	fake := newFakeChat(cfg.group(), armedAt)
	if _, err := (mcommand.Armer{Platform: fake, Store: inbox, Now: func() time.Time { return armedAt }}).Arm(ctx, true); err != nil {
		t.Fatal(err)
	}

	nomDB, err := sqlitedb.Open(ctx, paths.nominations, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer nomDB.Close()
	if err := sqlitedb.Migrate(ctx, nomDB, nsqlite.Migrations()); err != nil {
		t.Fatal(err)
	}
	rawStore, err := nsqlite.NewStore(ctx, nomDB, domain.GroupID(binding), cfg.memberIDs(), cfg.settings())
	if err != nil {
		t.Fatal(err)
	}
	counted := &countingGroupStore{Store: rawStore}

	readDB, err := sqlitedb.Open(ctx, paths.nominations, sqlitedb.ReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	defer readDB.Close()

	chatCfg := cfg.chat(clock.Now)
	chatCfg.MediaDir = workerMediaDir(cfg.MediaDir, paths.nominations, true)
	chatCfg.AwardMediaDir = awardMediaDir(cfg.MediaDir, paths.nominations, true)
	bot := chat.NewBot(chatCfg, chat.Ports{
		Groups:    counted,
		Outbox:    counted,
		Feedback:  counted,
		Gifs:      files.NewGifBank(cfg.GifDir),
		Cards:     files.NewAwardCardMaker(),
		ReadPorts: readPorts(nsqlite.NewReader(readDB)),
	})
	w := &workerDatabases{bot: bot, inbox: inbox, now: clock.Now}

	portrait := newPortraitAgent()
	providers := []aidomain.Provider{{CLI: "fake", Model: "test"}}
	portraitCreator, err := aicommand.NewChampionPortraitCreator(providers, map[string]aiport.ChampionPortraitAgent{"fake": portrait}, copyingImages{}, programs.NewPureGoCrownOverlay())
	if err != nil {
		t.Fatal(err)
	}
	on := platform{reader: fake, sender: fake, delivery: fake}
	e := newEngineWithWorkerSlots(cfg, w, on, aiAgents{championPortrait: portraitCreator}, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	e.pollEvery = 10 * time.Millisecond

	for _, person := range []string{"Ada Lovelace", "Grace Hopper"} {
		for _, line := range []struct {
			who  string
			text string
		}{
			{alexID, "!gt " + person + ". Pioneer"},
			{blairID, "!!Y"},
			{caseyID, "!!Y"},
			{alexID, "!final"},
		} {
			clock.advance(time.Second)
			fake.sayAt(line.who, line.text, clock.Now())
		}
		if err := e.cycle(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}

	savedChampion := e.champion
	e.champion = championMediaSearches{}
	clock.advance(time.Second)
	fake.sayAt(alexID, "hello without champion worker", clock.Now())
	counted.callers = nil
	beforeNoWorker := counted.applies
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}
	noWorkerApplies := counted.applies - beforeNoWorker

	e.champion = savedChampion
	clock.advance(time.Second)
	fake.sayAt(blairID, "hello with champion worker", clock.Now())
	counted.callers = nil
	beforeWithWorker := counted.applies
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}
	withWorkerApplies := counted.applies - beforeWithWorker
	if counted.claimChampionMediaCalls() != 0 || withWorkerApplies != noWorkerApplies {
		t.Fatalf("ordinary chat must trigger zero ClaimChampionMedia Apply transactions (claim=%d, without worker=%d, with worker=%d, callers=%v)",
			counted.claimChampionMediaCalls(), noWorkerApplies, withWorkerApplies, counted.callers)
	}

	counted.callers = nil
	clock.advance(time.Second)
	fake.sayAt(alexID, "!gtawards all", clock.Now())
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}
	for _, voter := range []string{alexID, blairID, caseyID} {
		clock.advance(time.Second)
		fake.sayAt(voter, "!!1", clock.Now())
	}
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}
	clock.advance(domain.ResultDelay)
	beforeComplete := len(fake.delivered())
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}
	if counted.claimChampionMediaCalls() != 1 {
		t.Fatalf("completing an award show must claim champion media atomically once, got %d in %v", counted.claimChampionMediaCalls(), counted.callers)
	}

	select {
	case <-portrait.started:
	case <-time.After(5 * time.Second):
		t.Fatal("expected champion portrait job to be claimed on show completion")
	}
	go func() { portrait.release <- struct{}{} }()
	if err := e.once(ctx); err != nil {
		t.Fatal(err)
	}
	var posted bool
	for _, reply := range fake.delivered()[beforeComplete:] {
		if strings.HasSuffix(reply.Attachment, "champion.jpg") {
			posted = true
		}
	}
	if !posted {
		t.Fatalf("expected completed show to claim, generate, and post champion.jpg, got %+v", fake.delivered()[beforeComplete:])
	}
}

type failOnceFaceOffApplyStore struct {
	*nsqlite.Store
	failNext bool
}

func (s *failOnceFaceOffApplyStore) Apply(ctx context.Context, messageID string, change nport.Change) error {
	if s.failNext {
		s.failNext = false
		return errors.New("injected sqlite apply failure")
	}
	return s.Store.Apply(ctx, messageID, change)
}

func TestEngineDefersFaceOffClosureWhenPersistingObservedReactionFails(t *testing.T) {
	ctx := t.Context()
	cfg := awardConfig(t)
	cfg.AwardsPacing = "immediate"
	clock := &testClock{now: armedAt}
	paths := cfg.databases(true)
	binding := worker.Binding(cfg.group())

	msgDB, err := sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer msgDB.Close()
	if err := sqlitedb.Migrate(ctx, msgDB, msqlite.Migrations()); err != nil {
		t.Fatal(err)
	}
	inbox := msqlite.New(msgDB)
	if err := inbox.StartWorker(ctx, binding); err != nil {
		t.Fatal(err)
	}
	fake := newFakeChat(cfg.group(), armedAt)
	if _, err := (mcommand.Armer{Platform: fake, Store: inbox, Now: func() time.Time { return armedAt }}).Arm(ctx, true); err != nil {
		t.Fatal(err)
	}

	nomDB, err := sqlitedb.Open(ctx, paths.nominations, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer nomDB.Close()
	if err := sqlitedb.Migrate(ctx, nomDB, nsqlite.Migrations()); err != nil {
		t.Fatal(err)
	}
	rawStore, err := nsqlite.NewStore(ctx, nomDB, domain.GroupID(binding), cfg.memberIDs(), cfg.settings())
	if err != nil {
		t.Fatal(err)
	}
	guarded := &failOnceFaceOffApplyStore{Store: rawStore}

	readDB, err := sqlitedb.Open(ctx, paths.nominations, sqlitedb.ReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	defer readDB.Close()

	chatCfg := cfg.chat(clock.Now)
	chatCfg.MediaDir = workerMediaDir(cfg.MediaDir, paths.nominations, true)
	chatCfg.AwardMediaDir = awardMediaDir(cfg.MediaDir, paths.nominations, true)
	bot := chat.NewBot(chatCfg, chat.Ports{
		Groups:    guarded,
		Outbox:    rawStore,
		Feedback:  rawStore,
		Gifs:      files.NewGifBank(cfg.GifDir),
		Cards:     files.NewAwardCardMaker(),
		ReadPorts: readPorts(nsqlite.NewReader(readDB)),
	})
	w := &workerDatabases{bot: bot, inbox: inbox, now: clock.Now}
	e := newEngineWithWorkerSlots(cfg, w, platform{reader: fake, sender: fake, delivery: fake}, aiAgents{}, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	for _, person := range []string{"Ada Lovelace", "Grace Hopper"} {
		for _, line := range []struct {
			who  string
			text string
		}{
			{alexID, "!gt " + person + ". Fictional pioneer"},
			{blairID, "!!Y"},
			{caseyID, "!!Y"},
			{alexID, "!final"},
		} {
			clock.advance(time.Second)
			fake.sayAt(line.who, line.text, clock.Now())
		}
		if err := e.cycle(ctx); err != nil {
			t.Fatal(err)
		}
	}

	clock.advance(time.Second)
	fake.sayAt(alexID, "!gtawards all", clock.Now())
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}

	var textID, faceOffText string
	for i, msg := range fake.delivered() {
		if msg.Tag == "faceoff/1" {
			textID = "sent-" + strconv.Itoa(i+1)
			faceOffText = msg.Text
		}
	}
	if textID == "" {
		t.Fatalf("expected faceoff/1 message, got %+v", fake.delivered())
	}
	secondChoiceName := "Grace Hopper"
	if strings.Contains(faceOffText, "#2 Ada Lovelace") {
		secondChoiceName = "Ada Lovelace"
	}

	fake.setReactions(textID, alexID, "1️⃣")
	fake.setReactions(textID, blairID, "1️⃣")
	fake.setReactions(textID, caseyID, "2️⃣")
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}

	clock.advance(domain.ResultDelay + 2*time.Second)
	fake.setReactions(textID, alexID, "2️⃣")
	guarded.failNext = true
	beforeFailedClose := len(fake.delivered())
	err = e.cycle(ctx)
	if err == nil || !strings.Contains(err.Error(), "injected sqlite apply failure") {
		t.Fatalf("expected cycle error when persisting reaction fails, got %v", err)
	}
	for _, r := range fake.delivered()[beforeFailedClose:] {
		if strings.Contains(r.Text, "Champion:") {
			t.Fatalf("face-off must not close on stale tally when persisting reaction failed, got %+v", r)
		}
	}
	statusOpen, err := bot.StatusReport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusOpen, "Votes: 3/3 in (#1: 2 · #2: 1)") {
		t.Fatalf("expected face-off to remain open with stale 2-1 tally pending retry, got:\n%s", statusOpen)
	}

	fake.unreadable(textID)
	clock.advance(time.Second)
	fake.sayAt(blairID, "!gtawards status", clock.Now())
	guarded.failNext = true
	err = e.cycle(ctx)
	if err == nil || !strings.Contains(err.Error(), "injected sqlite apply failure") {
		t.Fatalf("second cycle with unreadable source and status command must still retry pending reaction save first, got %v", err)
	}
	for _, r := range fake.delivered()[beforeFailedClose:] {
		if strings.Contains(r.Text, "Champion:") {
			t.Fatalf("status command must not close face-off on stale tally while pending reaction save still fails, got %+v", r)
		}
	}

	if err := e.cycle(ctx); err != nil {
		t.Fatalf("retry cycle after reaction persistence failure with source still unreadable: %v", err)
	}
	var verdict string
	for _, r := range fake.delivered()[beforeFailedClose:] {
		verdict += r.Text + "\n"
	}
	if !strings.Contains(verdict, "Champion: "+secondChoiceName) {
		t.Fatalf("retry cycle must apply pending Alex's switched #2 vote before status command and crown %s, got:\n%s", secondChoiceName, verdict)
	}
}

func TestEngineFlushesPendingReactionBeforeNewerTextClear(t *testing.T) {
	ctx := t.Context()
	cfg := awardConfig(t)
	cfg.AwardsPacing = "immediate"
	clock := &testClock{now: armedAt}
	paths := cfg.databases(true)
	binding := worker.Binding(cfg.group())

	msgDB, err := sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer msgDB.Close()
	if err := sqlitedb.Migrate(ctx, msgDB, msqlite.Migrations()); err != nil {
		t.Fatal(err)
	}
	inbox := msqlite.New(msgDB)
	if err := inbox.StartWorker(ctx, binding); err != nil {
		t.Fatal(err)
	}
	fake := newFakeChat(cfg.group(), armedAt)
	if _, err := (mcommand.Armer{Platform: fake, Store: inbox, Now: func() time.Time { return armedAt }}).Arm(ctx, true); err != nil {
		t.Fatal(err)
	}

	nomDB, err := sqlitedb.Open(ctx, paths.nominations, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer nomDB.Close()
	if err := sqlitedb.Migrate(ctx, nomDB, nsqlite.Migrations()); err != nil {
		t.Fatal(err)
	}
	rawStore, err := nsqlite.NewStore(ctx, nomDB, domain.GroupID(binding), cfg.memberIDs(), cfg.settings())
	if err != nil {
		t.Fatal(err)
	}
	guarded := &failOnceFaceOffApplyStore{Store: rawStore}

	readDB, err := sqlitedb.Open(ctx, paths.nominations, sqlitedb.ReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	defer readDB.Close()

	chatCfg := cfg.chat(clock.Now)
	chatCfg.MediaDir = workerMediaDir(cfg.MediaDir, paths.nominations, true)
	chatCfg.AwardMediaDir = awardMediaDir(cfg.MediaDir, paths.nominations, true)
	bot := chat.NewBot(chatCfg, chat.Ports{
		Groups:    guarded,
		Outbox:    rawStore,
		Feedback:  rawStore,
		Gifs:      files.NewGifBank(cfg.GifDir),
		Cards:     files.NewAwardCardMaker(),
		ReadPorts: readPorts(nsqlite.NewReader(readDB)),
	})
	w := &workerDatabases{bot: bot, inbox: inbox, now: clock.Now}
	e := newEngineWithWorkerSlots(cfg, w, platform{reader: fake, sender: fake, delivery: fake}, aiAgents{}, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	for _, person := range []string{"Ada Lovelace", "Grace Hopper"} {
		for _, line := range []struct {
			who  string
			text string
		}{
			{alexID, "!gt " + person + ". Fictional pioneer"},
			{blairID, "!!Y"},
			{caseyID, "!!Y"},
			{alexID, "!final"},
		} {
			clock.advance(time.Second)
			fake.sayAt(line.who, line.text, clock.Now())
		}
		if err := e.cycle(ctx); err != nil {
			t.Fatal(err)
		}
	}

	clock.advance(time.Second)
	fake.sayAt(alexID, "!gtawards all", clock.Now())
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.cycle(ctx); err != nil {
		t.Fatal(err)
	}

	var textID string
	for i, msg := range fake.delivered() {
		if msg.Tag == "faceoff/1" {
			textID = "sent-" + strconv.Itoa(i+1)
		}
	}
	if textID == "" {
		t.Fatalf("expected faceoff/1 message, got %+v", fake.delivered())
	}

	fake.setReactions(textID, alexID, "2️⃣")
	guarded.failNext = true
	if err := e.cycle(ctx); err == nil {
		t.Fatal("expected reaction save failure on Poll 1")
	}

	fake.unreadable(textID)
	clock.advance(time.Second)
	fake.sayAt(alexID, "!!0", clock.Now())
	if err := e.cycle(ctx); err != nil {
		t.Fatalf("Poll 2 after reaction failure and text clear: %v", err)
	}

	statusCleared, err := bot.StatusReport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(statusCleared, "Votes: 0/3 in (#1: 0 · #2: 0)") {
		t.Fatalf("flushed pending #2 reaction must apply before newer !!0 clear so vote remains cleared, got:\n%s", statusCleared)
	}
}

func TestEngineSyncsFreshFaceOffReactionBeforeStatusClosesDueFaceOff(t *testing.T) {
	ctx := t.Context()
	cfg := awardConfig(t)
	cfg.AwardsPacing = "immediate"
	clock := &testClock{now: armedAt}
	b := startBotWithOptions(t, cfg, newFakeChat(cfg.group(), armedAt), newBlockingAgent(), botOptions{now: clock.Now})
	b.certify(alexID, "Ada Lovelace", blairID, caseyID)
	b.certify(blairID, "Grace Hopper", alexID, caseyID)

	clock.advance(time.Second)
	b.chat.sayAt(alexID, "!gtawards all", clock.Now())
	b.cycle()
	b.cycle()

	var textID, faceOffText string
	for i, msg := range b.chat.delivered() {
		if msg.Tag == "faceoff/1" {
			textID = "sent-" + strconv.Itoa(i+1)
			faceOffText = msg.Text
		}
	}
	if textID == "" {
		t.Fatalf("expected faceoff/1 message, got %+v", b.chat.delivered())
	}
	secondChoiceName := "Grace Hopper"
	if strings.Contains(faceOffText, "#2 Ada Lovelace") {
		secondChoiceName = "Ada Lovelace"
	}

	b.chat.setReactions(textID, alexID, "1️⃣")
	b.chat.setReactions(textID, blairID, "1️⃣")
	b.chat.setReactions(textID, caseyID, "2️⃣")
	b.cycle()

	clock.advance(domain.ResultDelay + 2*time.Second)
	b.chat.setReactions(textID, alexID, "2️⃣")
	b.chat.sayAt(blairID, "!gtawards status", clock.Now())
	beforeClose := len(b.chat.delivered())
	if err := b.engine.cycle(ctx); err != nil {
		t.Fatalf("closing poll with switched reaction and !gtawards status: %v", err)
	}

	verdict := joinedTexts(b.sentSince(beforeClose))
	if !strings.Contains(verdict, "Champion: "+secondChoiceName) || !strings.Contains(verdict, "(2–1)") {
		t.Fatalf("!gtawards status in closing poll must crown switched #2 %s (2-1), got:\n%s", secondChoiceName, verdict)
	}
}

func TestBusySucceedsOnSchema4BallotWithoutAwardShowsTable(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	config := writeConfig(t, dir, nil)
	cfg, err := loadConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	paths := cfg.flatGroup().databases(true)
	migrateDatabase(t, paths.nominations, nsqlite.Migrations()[:4])

	if code, out, errs := gentalent(t, "--config", config, "busy", "--live"); code != 0 || !strings.Contains(out, "No AI search is running.") {
		t.Fatalf("busy --live on schema-4 ballot without award_shows table must succeed: %d %q %q", code, out, errs)
	}

	nomDB, err := sqlitedb.Open(ctx, paths.nominations, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := nomDB.ExecContext(ctx, "INSERT INTO who_searches(number, searcher, description, started_at, status) VALUES (1, 'member-alex', 'fictional pioneer', '2026-11-01T12:00:00Z', 'searching')"); err != nil {
		nomDB.Close()
		t.Fatal(err)
	}
	if err := nomDB.Close(); err != nil {
		t.Fatal(err)
	}

	if code, _, errs := gentalent(t, "--config", config, "busy", "--live"); code != 1 || !strings.Contains(errs, "who searches 1") {
		t.Fatalf("busy --live on schema-4 ballot must still detect running who searches: %d %q", code, errs)
	}
}

func TestEngineDefersAutomaticFaceOffClosureOnTransientReactionFetchError(t *testing.T) {
	ctx := t.Context()
	cfg := awardConfig(t)
	cfg.AwardsPacing = "immediate"
	clock := &testClock{now: armedAt}
	b := startBotWithOptions(t, cfg, newFakeChat(cfg.group(), armedAt), newBlockingAgent(), botOptions{now: clock.Now})
	b.certify(alexID, "Ada Lovelace", blairID, caseyID)
	b.certify(blairID, "Grace Hopper", alexID, caseyID)

	clock.advance(time.Second)
	b.chat.sayAt(alexID, "!gtawards all", clock.Now())
	b.cycle()
	b.cycle()

	var textID, faceOffText string
	for i, msg := range b.chat.delivered() {
		if msg.Tag == "faceoff/1" {
			textID = "sent-" + strconv.Itoa(i+1)
			faceOffText = msg.Text
		}
	}
	if textID == "" {
		t.Fatalf("expected faceoff/1 message, got %+v", b.chat.delivered())
	}
	secondChoiceName := "Grace Hopper"
	if strings.Contains(faceOffText, "#2 Ada Lovelace") {
		secondChoiceName = "Ada Lovelace"
	}

	b.chat.setReactions(textID, alexID, "1️⃣")
	b.chat.setReactions(textID, blairID, "1️⃣")
	b.chat.setReactions(textID, caseyID, "2️⃣")
	b.cycle()

	clock.advance(domain.ResultDelay + 2*time.Second)
	b.chat.setReactions(textID, alexID, "2️⃣")
	b.chat.unreadable(textID)
	beforeOutage := len(b.chat.delivered())
	if err := b.engine.cycle(ctx); err != nil {
		t.Fatalf("transient reaction fetch error must not stall cycle: %v", err)
	}
	for _, r := range b.chat.delivered()[beforeOutage:] {
		if strings.Contains(r.Text, "Champion:") {
			t.Fatalf("automatic face-off closure must defer when reaction fetch fails, got %+v", r)
		}
	}
	if snap := b.snapshot(); snap.OpenFaceOff != 1 {
		t.Fatalf("expected face-off 1 to stay open while reaction fetch fails, got %+v", snap)
	}

	b.chat.readable(textID)
	if err := b.engine.cycle(ctx); err != nil {
		t.Fatalf("recovery cycle after reaction fetch heals: %v", err)
	}
	verdict := joinedTexts(b.sentSince(beforeOutage))
	if !strings.Contains(verdict, "Champion: "+secondChoiceName) || !strings.Contains(verdict, "(2–1)") {
		t.Fatalf("recovered cycle must apply Alex's switched #2 vote and crown %s (2-1), got:\n%s", secondChoiceName, verdict)
	}
}

func TestEngineLogsParseNoticesThroughSharedLoggerWithoutPersonalData(t *testing.T) {
	cfg := testConfig(t)
	cfg.GroupOpenNominationLimit = 5
	cfg.MemberOpenNominationLimit = 5
	cfg.SingleBangVotes = true
	b := startBot(t, cfg, newFakeChat(cfg.group(), armedAt), newBlockingAgent())
	var logBuf bytes.Buffer
	b.engine.log = logging.New(&logBuf, logging.Options{})

	b.chat.say(alexID, "!gt Ada Lovelace. A !gt Grace Hopper. B")
	b.cycle()
	b.chat.say(blairID, "!Y 1 2 secret banter phrase")
	b.cycle()
	b.chat.say(caseyID, "!Y 1, 2 secret banter phrase")
	b.cycle()
	b.chat.say(caseyID, "!Y 1 99 secret banter phrase")
	b.cycle()

	logged := logBuf.String()
	for _, want := range []string{
		"signal=multi_number_parsed",
		"signal=stopped_before_number",
		"delimiter=comma",
		"signal=multi_number_refused",
		"refused_number=99",
		"rule=unknown-nomination",
		"command=vote",
	} {
		if !strings.Contains(logged, want) {
			t.Fatalf("expected %q in structured logs:\n%s", want, logged)
		}
	}
	for _, forbidden := range []string{"secret banter phrase", "Ada Lovelace", "Grace Hopper", "Blair", "Casey"} {
		if strings.Contains(logged, forbidden) {
			t.Fatalf("structured logs must not leak %q:\n%s", forbidden, logged)
		}
	}
}
