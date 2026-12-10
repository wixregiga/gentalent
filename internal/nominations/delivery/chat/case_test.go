package chat_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"gentalent/internal/nominations/delivery/chat"
	"gentalent/internal/nominations/domain"
)

func caseChatBot(t *testing.T, singleBangAI, allowCase bool) (*chat.Bot, *fakePorts, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 2, 18, 0, 0, 0, time.UTC)
	settings := domain.Settings{
		GroupOpenNominationLimit:     3,
		MemberOpenNominationLimit:    3,
		SingleMessageNominationLimit: 3,
		NameFixAgreementPercentage:   100,
		NameFixWindow:                24 * time.Hour,
		SamePersonMode:               domain.SameModeAI,
		SamePersonAgreementPercentage: 100,
		SamePersonWindow:             24 * time.Hour,
		Creator:                      alex.ID,
		FaceOffWindow:                24 * time.Hour,
		RenominationLimit:            1,
		AwardShowPacing:              domain.AwardPacingImmediate,
		AwardShowPacingSpan:          28 * 24 * time.Hour,
		AwardShowTiebreak:            domain.TiebreakCreator,
		AllowFaceOffCase:             allowCase,
		Timezone:                     time.UTC,
	}
	ports := newFakePorts(t, []domain.MemberID{alex.ID, blair.ID, casey.ID}, settings)
	ports.persons = []domain.Person{
		{ID: "p-ada", Name: "Ada Lovelace", Spellings: []domain.Spelling{"adalovelace"}},
		{ID: "p-grace", Name: "Grace Hopper", Spellings: []domain.Spelling{"gracehopper"}},
	}
	nov := time.Date(2026, 11, 10, 15, 0, 0, 0, time.UTC)
	ports.nominations = []domain.Nomination{
		{
			Number: 1, Person: "p-ada", Nominator: alex.ID, Status: domain.Certified,
			NominatedAt: nov, FinalizedAt: nov.Add(time.Minute),
			Votes: map[domain.MemberID]domain.Vote{alex.ID: domain.Yes, blair.ID: domain.Yes, casey.ID: domain.Yes},
			Strip: "/saved/ada.jpg",
		},
		{
			Number: 2, Person: "p-grace", Nominator: blair.ID, Status: domain.Certified,
			NominatedAt: nov.Add(time.Hour), FinalizedAt: nov.Add(61 * time.Minute),
			Votes: map[domain.MemberID]domain.Vote{alex.ID: domain.Yes, blair.ID: domain.Yes, casey.ID: domain.Yes},
			Strip: "/saved/grace.jpg",
		},
	}
	cfg := chat.Config{
		Members:          []chat.Member{alex, blair, casey},
		Settings:         settings,
		MediaDir:         t.TempDir(),
		SingleBangAI:     singleBangAI,
		SingleBangVotes:  true,
		Now:              func() time.Time { return now },
		RandSeed:         func() int64 { return 7 },
	}
	bot := chat.NewBot(cfg, chat.Ports{
		Groups:    ports,
		Outbox:    ports,
		Feedback:  ports,
		Gifs:      ports,
		ReadPorts: chat.ReadPorts{Standing: ports, Names: ports, Unrelayed: ports, Entries: ports},
	})
	return bot, ports, &now
}

func TestAwardShowMakeCaseFlowSendsAckThenTextThenTwoPortraits(t *testing.T) {
	ctx := context.Background()
	bot, ports, now := caseChatBot(t, true, true)

	if _, err := bot.Handle(ctx, chat.Message{ID: "m-start", Sender: string(alex.ID), Text: "!gtawards month 2026-11", SentAt: *now}); err != nil {
		t.Fatalf("start show: %v", err)
	}
	ports.outbox = nil

	*now = now.Add(time.Minute)
	if _, err := bot.Handle(ctx, chat.Message{ID: "m-case", Sender: string(blair.ID), Text: "!gtawards case", SentAt: *now}); err != nil {
		t.Fatalf("request case: %v", err)
	}
	if len(ports.outbox) != 1 || !strings.Contains(ports.outbox[0].Text, "Making the case for #1") {
		t.Fatalf("expected immediate ack, got %+v", ports.outbox)
	}
	ports.outbox = nil

	jobs, err := bot.ClaimCases(ctx)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("ClaimCases: jobs=%+v err=%v", jobs, err)
	}
	if jobs[0].Context != "November 2026 Award Show" || jobs[0].FirstFallbackPhoto == "" || jobs[0].SecondFallbackPhoto == "" {
		t.Fatalf("unexpected claimed job: %+v", jobs[0])
	}

	if _, err := bot.Handle(ctx, chat.Message{ID: "m-dup", Sender: string(casey.ID), Text: "!gtawards case", SentAt: now.Add(time.Second)}); err != nil {
		t.Fatalf("duplicate while creating: %v", err)
	}
	if len(ports.outbox) != 1 || !strings.Contains(ports.outbox[0].Text, "Already making the case") {
		t.Fatalf("expected already-making reply, got %+v", ports.outbox)
	}
	ports.outbox = nil

	err = bot.ReceiveCase(ctx, chat.CaseResult{
		Number:      jobs[0].Number,
		FirstCase:   strings.Repeat("a", 450),
		SecondCase:  strings.Repeat("b", 450),
		Pick:        strings.Repeat("c", 280),
		FirstPhoto:  "/cases/1/first.jpg",
		SecondPhoto: "/cases/1/second.jpg",
		Provider:    "agy:gemini-4-neon",
	})
	if err != nil {
		t.Fatalf("ReceiveCase: %v", err)
	}
	if len(ports.outbox) != 3 {
		t.Fatalf("expected text + 2 portrait replies, got %d: %+v", len(ports.outbox), ports.outbox)
	}
	if ports.outbox[0].Attachment != "" || utf8.RuneCountInString(ports.outbox[0].Text) > 800 {
		t.Fatalf("expected concise <=800 char text first, got len=%d reply=%+v", utf8.RuneCountInString(ports.outbox[0].Text), ports.outbox[0])
	}
	if ports.outbox[1].Attachment != "/cases/1/first.jpg" || ports.outbox[1].Text != "" {
		t.Fatalf("expected #1 photo-only second, got %+v", ports.outbox[1])
	}
	if ports.outbox[2].Attachment != "/cases/1/second.jpg" || ports.outbox[2].Text != "" {
		t.Fatalf("expected #2 photo-only third, got %+v", ports.outbox[2])
	}
}

func TestAwardShowMakeCaseRespectsSingleBangAIAndAllowsRetryAfterFailure(t *testing.T) {
	ctx := context.Background()
	bot, ports, now := caseChatBot(t, false, true)

	if _, err := bot.Handle(ctx, chat.Message{ID: "m-start", Sender: string(alex.ID), Text: "!gtawards month 2026-11", SentAt: *now}); err != nil {
		t.Fatalf("start show: %v", err)
	}
	ports.outbox = nil

	if _, err := bot.Handle(ctx, chat.Message{ID: "m-single", Sender: string(blair.ID), Text: "!gtawards case", SentAt: now.Add(time.Minute)}); err != nil {
		t.Fatalf("single bang when SingleBangAI=false: %v", err)
	}
	if len(ports.outbox) != 0 || len(ports.cases) != 0 {
		t.Fatalf("expected single-bang case ignored when SingleBangAI=false, got outbox=%+v cases=%+v", ports.outbox, ports.cases)
	}

	if _, err := bot.Handle(ctx, chat.Message{ID: "m-double", Sender: string(blair.ID), Text: "!!gtawards case", SentAt: now.Add(2 * time.Minute)}); err != nil {
		t.Fatalf("double bang case: %v", err)
	}
	jobs, err := bot.ClaimCases(ctx)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("ClaimCases: %+v err=%v", jobs, err)
	}
	ports.outbox = nil

	if err := bot.ReceiveCase(ctx, chat.CaseResult{Number: jobs[0].Number, Failure: "provider error"}); err != nil {
		t.Fatalf("ReceiveCase failure: %v", err)
	}
	if len(ports.outbox) != 1 || !strings.Contains(ports.outbox[0].Text, "Try again") {
		t.Fatalf("expected retry prompt on failure, got %+v", ports.outbox)
	}
	ports.outbox = nil

	if _, err := bot.Handle(ctx, chat.Message{ID: "m-retry", Sender: string(casey.ID), Text: "!!gtawards case", SentAt: now.Add(3 * time.Minute)}); err != nil {
		t.Fatalf("retry after failure: %v", err)
	}
	if len(ports.cases) != 2 || len(ports.outbox) != 1 || !strings.Contains(ports.outbox[0].Text, "Making the case") {
		t.Fatalf("expected retry to create Case #2, got cases=%+v outbox=%+v", ports.cases, ports.outbox)
	}
}
