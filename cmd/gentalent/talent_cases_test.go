package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	aidomain "gentalent/internal/ai/domain"
	"gentalent/internal/nominations/domain"
)

type blockingCaseCreator struct {
	started chan aidomain.CaseSubject
	release chan struct{}
	result  aidomain.CaseResult
	err     error
}

func (b *blockingCaseCreator) MakeCase(ctx context.Context, subject aidomain.CaseSubject) (aidomain.CaseResult, error) {
	b.started <- subject
	select {
	case <-b.release:
		return b.result, b.err
	case <-ctx.Done():
		return aidomain.CaseResult{}, ctx.Err()
	}
}

func TestConfigCaseProvidersPrefersAgyAndHonorsOverrideAndToggle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	raw := `{
		"beeper_url": "http://localhost:23373",
		"token_file": "tok",
		"media_dir": "media",
		"ai_providers": [
			{"cli": "codex", "model": "gpt-6.1-sol"},
			{"cli": "claude", "model": "sonnet"},
			{"cli": "agy", "model": "gemini-4-neon"}
		],
		"groups": [
			{
				"name": "main",
				"chat_id": "chat-1",
				"account_id": "acc-1",
				"owner_id": "m1",
				"members": [
					{"id": "m1", "name": "Alex", "platform": "android"},
					{"id": "m2", "name": "Blair", "platform": "iphone"}
				]
			},
			{
				"name": "quiet",
				"chat_id": "chat-2",
				"account_id": "acc-1",
				"owner_id": "m1",
				"awards_make_case": false,
				"members": [
					{"id": "m1", "name": "Alex", "platform": "android"},
					{"id": "m2", "name": "Blair", "platform": "iphone"}
				]
			}
		]
	}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	got, err := cfg.caseProviders("")
	if err != nil {
		t.Fatalf("caseProviders: %v", err)
	}
	want := []aidomain.Provider{
		{CLI: "agy", Model: "gemini-4-neon"},
		{CLI: "codex", Model: "gpt-6.1-sol"},
		{CLI: "claude", Model: "sonnet"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expected agy-first ordering:\ngot  %+v\nwant %+v", got, want)
	}

	cfg.AwardsCaseProviders = []configProvider{{CLI: "agy", Model: "gemini-4-carbon"}}
	overridden, err := cfg.caseProviders("")
	if err != nil {
		t.Fatalf("caseProviders override: %v", err)
	}
	wantOverride := []aidomain.Provider{
		{CLI: "agy", Model: "gemini-4-carbon"},
		{CLI: "codex", Model: "gpt-6.1-sol"},
		{CLI: "claude", Model: "sonnet"},
		{CLI: "agy", Model: "gemini-4-neon"},
	}
	if !reflect.DeepEqual(overridden, wantOverride) {
		t.Fatalf("expected override then remaining fallback:\ngot  %+v\nwant %+v", overridden, wantOverride)
	}

	groups, err := cfg.resolveGroups()
	if err != nil {
		t.Fatalf("resolveGroups: %v", err)
	}
	if !groups[0].AwardsMakeCase || !groups[0].settings().AllowFaceOffCase {
		t.Fatal("expected default awards_make_case=true on first group")
	}
	if groups[1].AwardsMakeCase || groups[1].settings().AllowFaceOffCase {
		t.Fatal("expected awards_make_case=false override on second group")
	}
}

func TestEngineRunsMakeCaseInBackgroundReportsBusyAndDeliversEvenAfterFaceOffCloses(t *testing.T) {
	cfg := awardConfig(t)
	cfg.AwardsPacing = string(domain.AwardPacingImmediate)
	cfg.SingleBangAI = false
	cfg.SingleBangVotes = true
	cfg.AwardsMakeCase = true

	clock := &testClock{now: armedAt}
	chatLog := newFakeChat(cfg.group(), armedAt)

	firstPortrait := filepath.Join(t.TempDir(), "first.jpg")
	secondPortrait := filepath.Join(t.TempDir(), "second.jpg")
	if err := os.WriteFile(firstPortrait, []byte("img1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondPortrait, []byte("img2"), 0o600); err != nil {
		t.Fatal(err)
	}

	creator := &blockingCaseCreator{
		started: make(chan aidomain.CaseSubject, 1),
		release: make(chan struct{}),
		result: aidomain.CaseResult{
			FirstCase:   "Ada wrote the first algorithm.",
			SecondCase:  "Grace invented compilers.",
			Pick:        "Ada Lovelace by a nose.",
			FirstPhoto:  firstPortrait,
			SecondPhoto: secondPortrait,
			Provider:    "agy:gemini-4-neon",
		},
	}

	bot := startBotWithOptions(t, cfg, chatLog, newBlockingAgent(), botOptions{
		now:       clock.Now,
		caseMaker: creator,
	})
	defer bot.engine.cases.stop(func() {})

	bot.certify(alexID, "Ada Lovelace", blairID, caseyID)
	bot.certify(blairID, "Grace Hopper", alexID, caseyID)

	chatLog.say(alexID, "!gtawards all")
	bot.cycle()

	beforeCase := len(chatLog.delivered())
	chatLog.say(blairID, "!!gtawards case")
	bot.cycle()

	select {
	case subject := <-creator.started:
		if subject.FirstName == "" || subject.SecondName == "" || subject.Context != "All-Time Award Show" {
			t.Fatalf("unexpected case subject: %+v", subject)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("case worker did not start")
	}

	if running := bot.busy(); len(running) == 0 || !strings.Contains(strings.Join(running, " "), "cases 1") {
		t.Fatalf("expected busy to report running case 1, got %v", running)
	}

	chatLog.say(alexID, "!1")
	chatLog.say(blairID, "!1")
	chatLog.say(caseyID, "!1")
	bot.cycle()
	clock.advance(2 * time.Minute)
	bot.cycle()

	close(creator.release)
	select {
	case res := <-bot.engine.cases.results:
		if err := bot.engine.receiveCase(t.Context(), res); err != nil {
			t.Fatalf("receiveCase: %v", err)
		}
		if err := bot.engine.relay(t.Context()); err != nil {
			t.Fatalf("relay: %v", err)
		}
		if err := bot.engine.flusher.Flush(t.Context()); err != nil {
			t.Fatalf("flush: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("case result did not arrive")
	}

	sent := bot.sentSince(beforeCase)
	joined := joinedTexts(sent)
	if !strings.Contains(joined, "Making the case for #1") {
		t.Fatalf("expected immediate ack in %q", joined)
	}
	if !strings.Contains(joined, "Ada Lovelace by a nose.") {
		t.Fatalf("expected delivered case text after FaceOff closed in %q", joined)
	}
	attachments := 0
	for _, msg := range sent {
		if msg.Attachment == firstPortrait || msg.Attachment == secondPortrait {
			attachments++
		}
	}
	if attachments != 2 {
		t.Fatalf("expected both portraits delivered, got %d in %+v", attachments, sent)
	}
	if running := bot.busy(); strings.Contains(strings.Join(running, " "), "cases") {
		t.Fatalf("expected cases clear from busy after delivery, got %v", running)
	}
}
