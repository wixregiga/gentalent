package main

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSameCheckAIModeMergesDuplicateAndReportsBusyAndShutdown(t *testing.T) {
	cfg := testConfig(t)
	cfg.SamePersonMode = "ai"
	chat := newFakeChat(cfg.group(), armedAt)
	agent := newBlockingAgent()
	b := startBot(t, cfg, chat, agent)

	chat.say(alexID, "!gt Ada Lovelace. Engines")
	chat.say(blairID, "!gt Ada Lovlace. Typo")
	b.cycle()
	chat.say(caseyID, "!gtsame 1 2")
	b.cycle()
	b.waitStarted(1)

	running, err := b.databases.bot.SameChecksRunning(t.Context())
	if err != nil || len(running) != 1 || running[0] != 1 {
		t.Fatalf("running same check should report busy: %+v, %v", running, err)
	}

	close(agent.release)
	select {
	case result := <-b.engine.same.results:
		if result.Failure != "" || !result.Same || result.Provider != "fake:test" {
			t.Fatalf("unexpected same judge result: %+v", result)
		}
		if err := b.engine.receiveSame(t.Context(), result); err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("same check never finished")
	}
	b.cycle()

	sent := b.sentTexts()
	if !strings.Contains(sent[len(sent)-1], "Same person confirmed: Ada Lovlace (#2) merged into Ada Lovelace (#1).") {
		t.Fatalf("expected merge announcement, got %q", sent)
	}
	if agent.sameJudgements() != 1 {
		t.Fatalf("same judge should run once, ran %d", agent.sameJudgements())
	}

	cfg2 := testConfig(t)
	cfg2.SamePersonMode = "ai"
	chat2 := newFakeChat(cfg2.group(), armedAt)
	agent2 := newBlockingAgent()
	b2 := startBot(t, cfg2, chat2, agent2)
	chat2.say(alexID, "!gt Grace Hopper. Compilers")
	chat2.say(blairID, "!gt Grace Hoper. Compilers")
	chat2.say(caseyID, "!gtsame 1 2")

	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- b2.engine.run(ctx, false) }()
	b2.waitStarted(1)
	cancel()
	if err := <-stopped; err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if _, canceled := agent2.counts(); canceled != 1 {
		t.Fatalf("expected shutdown to cancel running same check, got %d canceled", canceled)
	}
	if err := b2.databases.close(); err != nil {
		t.Fatal(err)
	}

	restarted := startBot(t, cfg2, chat2, agent2)
	if err := restarted.engine.run(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	sent2 := restarted.sentTexts()
	if !strings.Contains(sent2[len(sent2)-1], "interrupted") {
		t.Fatalf("expected interrupted notice after restart, got %q", sent2)
	}
	if agent2.sameJudgements() != 1 {
		t.Fatalf("interrupted same check must never rerun, ran %d", agent2.sameJudgements())
	}
}

func TestReactionVotingOnNameFixesAndVoteModeSameChecks(t *testing.T) {
	cfg := testConfig(t)
	cfg.AllowNameFixes = true
	cfg.SamePersonMode = "vote"
	cfg.LikeEmojis = []string{"👍", "❤️"}
	cfg.DislikeEmojis = []string{"👎", "😢", "😠", "😡"}
	chat := newFakeChat(cfg.group(), armedAt)
	b := startBot(t, cfg, chat, newBlockingAgent())

	chat.say(alexID, "!gt Ada Lovlace. Typo")
	b.cycle()
	chat.say(alexID, "!gtfix 1 Ada Lovelace")
	b.cycle()
	b.cycle()

	fixMsg, err := b.databases.inbox.TaggedMessage(t.Context(), "fix/1")
	if err != nil || fixMsg == "" {
		t.Fatalf("expected reconciled fix/1 message, got %q, %v", fixMsg, err)
	}
	chat.react(fixMsg, blairID, "❤️")
	chat.react(fixMsg, caseyID, "👍")
	b.cycle()

	standing, err := b.databases.bot.StatusReport(t.Context())
	if err != nil || !strings.Contains(standing, "Ada Lovelace") {
		t.Fatalf("expected reactions to rename Ada Lovlace -> Ada Lovelace, got %q (%v)", standing, err)
	}

	chat.say(blairID, "!gt Ada Lovelase. Second typo")
	b.cycle()
	chat.say(alexID, "!gtsame 1 2")
	b.cycle()
	b.cycle()

	sameMsg, err := b.databases.inbox.TaggedMessage(t.Context(), "same/1")
	if err != nil || sameMsg == "" {
		t.Fatalf("expected reconciled same/1 message, got %q, %v", sameMsg, err)
	}
	chat.react(sameMsg, caseyID, "❤️")
	b.cycle()

	sent := b.sentTexts()
	if !strings.Contains(sent[len(sent)-1], "Same person confirmed: Ada Lovelase (#2) merged into Ada Lovelace (#1).") {
		t.Fatalf("expected reaction-confirmed merge message, got %q", sent)
	}
}

func TestWhoPhotoReactionTriggersNominationAndPhotosAfterDelayAndSurvivesTransientError(t *testing.T) {
	var mu sync.Mutex
	now := armedAt
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}
	cfg := testConfig(t)
	cfg.WhoNominateDelaySeconds = 30
	cfg.WhoNominateHours = 24
	chat := newFakeChat(cfg.group(), armedAt)
	agent := newBlockingAgent()
	b := startBotWithClock(t, cfg, chat, agent, clock)

	chat.say(alexID, "!!gtwho woman who calculated NASA orbital trajectories")
	b.cycle()
	b.waitStarted(1)
	close(agent.release)
	select {
	case result := <-b.engine.who.results:
		if err := b.engine.receiveWho(t.Context(), result); err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("who search never finished")
	}
	b.cycle()
	b.cycle()

	whoPhotoMsg, err := b.databases.inbox.TaggedMessage(t.Context(), "who-photo/1")
	if err != nil || whoPhotoMsg == "" {
		t.Fatalf("expected reconciled who-photo/1 message, got %q, %v", whoPhotoMsg, err)
	}

	chat.react(whoPhotoMsg, alexID, "❤️")
	b.cycle()

	advance(20 * time.Second)
	chat.unreadable(whoPhotoMsg)
	b.cycle()

	chat.mu.Lock()
	delete(chat.unread, whoPhotoMsg)
	chat.mu.Unlock()

	advance(10 * time.Second)
	b.cycle()

	b.waitStarted(1)
	select {
	case result := <-b.engine.photos.results:
		if err := b.engine.attach(t.Context(), result); err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("photo search from liked who nomination never finished")
	}
	b.cycle()

	sent := b.sentTexts()
	joined := strings.Join(sent, "\n")
	if !strings.Contains(joined, "Ada Lovelace") || !strings.Contains(joined, "Photos for Ada Lovelace (#1).") {
		t.Fatalf("expected auto-nomination and AI photos after dwell delay, got %q", sent)
	}
}
