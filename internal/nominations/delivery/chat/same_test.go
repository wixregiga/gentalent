package chat_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"gentalent/internal/nominations/delivery/chat"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

func sameChatSettings(mode domain.SamePersonMode, pct int) domain.Settings {
	s := fixesAllowed(100)
	s.WhoSearchDailyLimit = 5
	s.SamePersonMode = mode
	s.SamePersonAgreementPercentage = pct
	s.SamePersonWindow = 24 * time.Hour
	s.WhoNominateDelay = 30 * time.Second
	s.WhoNominateWindow = 24 * time.Hour
	return s
}

func TestSingleBangAIAndSingleBangVotesToggles(t *testing.T) {
	enabled := newHarness(t, sameChatSettings(domain.SameModeAI, 100), func(c *chat.Config) {
		c.SingleBangAI = true
		c.SingleBangVotes = true
	})
	contains(t, enabled.say(alex, "!gthelp"), "Nominate: !gt Name. Pitch", "Vote: !Y yes", "Who is that? !gtwho", "!gtsame 12 34")

	reply := enabled.say(alex, "!gt Ada Lovelace. Wrote the first program")
	contains(t, reply, "Photos are on the way.")
	if nom := enabled.nomination(1); nom.Photos != domain.PhotosRequested {
		t.Fatalf("expected PhotosRequested when SingleBangAI is true, got %+v", nom)
	}

	enabled.silent(blair, "!yesterday I saw a movie")
	enabled.silent(blair, "!noone was home")
	contains(t, enabled.say(blair, "!Y"), "Blair has voted for Ada Lovelace")
	contains(t, enabled.say(blair, "!c"), "cleared their vote")
	contains(t, enabled.say(blair, "!no"), "voted against Ada Lovelace")
	contains(t, enabled.say(casey, "!yes"), "3/3 votes in.")
	enabled.say(alex, "!final 1")

	contains(t, enabled.say(blair, "!gtrenominate Ada Lovelace. Second try"), "Photos are on the way.")
	if nom := enabled.nomination(2); nom.Photos != domain.PhotosRequested {
		t.Fatalf("expected !gtrenominate to request photos when SingleBangAI is true, got %+v", nom)
	}
	contains(t, enabled.say(casey, "!gtwho woman who pioneered compilers"), "Looking up who that is.")
	contains(t, enabled.say(alex, "!gtstatus"), "Vote: !Y yes · !N no · !C clear")

	disabled := newHarness(t, sameChatSettings(domain.SameModeAI, 100), func(c *chat.Config) {
		c.SingleBangAI = false
		c.SingleBangVotes = false
	})
	contains(t, disabled.say(alex, "!gt Grace Hopper. Compilers"), "1/3 votes are in.")
	if nom := disabled.nomination(1); nom.Photos != domain.NoPhotos {
		t.Fatalf("expected NoPhotos when SingleBangAI is false, got %+v", nom)
	}
	disabled.silent(blair, "!Y")
	disabled.silent(casey, "!gtwho compiler pioneer")
	contains(t, disabled.say(alex, "!gtstatus"), "Add photos: !!gt Grace Hopper")
	contains(t, disabled.say(blair, "!!Y"), "Blair has voted for Grace Hopper")
}

func TestConfigurableReactionEmojisWorkAcrossAllYesNoActions(t *testing.T) {
	h := newHarness(t, sameChatSettings(domain.SameModeVote, 100), func(c *chat.Config) {
		c.AnnounceReactionVotes = true
		c.LikeEmojis = []string{"👍", "❤️", "🔥"}
		c.DislikeEmojis = []string{"👎", "😢", "😠", "😡"}
	})
	h.send(alex, "!gt Ada Lovelace. Engines")
	if err := h.bot.CountReactions(context.Background(), 1, map[string][]string{
		string(blair.ID): {"❤️"},
		string(casey.ID): {"😢"},
	}); err != nil {
		t.Fatalf("CountReactions: %v", err)
	}
	nom := h.nomination(1)
	if nom.Votes[blair.ID] != domain.Yes || nom.Votes[casey.ID] != domain.No {
		t.Fatalf("expected ❤️=Yes and 😢=No on nomination, got %+v", nom.Votes)
	}
	if err := h.bot.CountReactions(context.Background(), 1, map[string][]string{
		string(blair.ID): {"🔥"},
		string(casey.ID): {"😡️"},
	}); err != nil {
		t.Fatalf("CountReactions custom/styled: %v", err)
	}
	nom = h.nomination(1)
	if nom.Votes[blair.ID] != domain.Yes || nom.Votes[casey.ID] != domain.No {
		t.Fatalf("expected 🔥=Yes and 😡️=No on nomination, got %+v", nom.Votes)
	}

	h.fresh()
	fixReplies := h.send(alex, "!gtfix 1 Ada Augusta Lovelace")
	if len(fixReplies) != 1 || fixReplies[0].Tag != "fix/1" {
		t.Fatalf("expected fix/1 tag on fix proposal, got %+v", fixReplies)
	}
	if err := h.bot.CountNameFixReactions(context.Background(), 1, map[string][]string{
		string(blair.ID): {"❤️"},
		string(casey.ID): {"👍🏾"},
	}); err != nil {
		t.Fatalf("CountNameFixReactions: %v", err)
	}
	if got := h.nominee(1); got != "Ada Augusta Lovelace" {
		t.Fatalf("expected ❤️ and 👍🏾 reactions to complete name fix, got %q", got)
	}

	h.send(blair, "!gt Ada Lovlace. Second entry")
	sameReplies := h.send(alex, "!gtsame 1 2")
	if len(sameReplies) != 1 || sameReplies[0].Tag != "same/1" {
		t.Fatalf("expected same/1 tag on vote-mode same check, got %+v", sameReplies)
	}
	if err := h.bot.CountSameCheckReactions(context.Background(), 1, map[string][]string{
		string(casey.ID): {"😠"},
	}); err != nil {
		t.Fatalf("CountSameCheckReactions: %v", err)
	}
	check, _ := h.ports.group().SameCheck(1)
	if check.Status != domain.SameStopped {
		t.Fatalf("expected 😠 reaction to stop vote-mode same check, got %+v", check)
	}
}

func TestSameCommandAIModeParsingAndLifecycle(t *testing.T) {
	h := newHarness(t, sameChatSettings(domain.SameModeAI, 100), func(c *chat.Config) {
		c.SingleBangAI = true
		c.SingleBangVotes = true
	})
	h.send(alex, "!gt Ada Lovelace. Mathematician")
	if _, err := h.bot.Handle(context.Background(), chat.Message{ID: "msg-vote-n", Sender: string(blair.ID), Text: "!N", SentAt: h.now}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.bot.Handle(context.Background(), chat.Message{ID: "msg-vote-c", Sender: string(casey.ID), Text: "!N", SentAt: h.now}); err != nil {
		t.Fatal(err)
	}
	h.send(alex, "!final 1")
	annReplies := h.send(blair, "!!gt Ada Lovlace. Same pioneer")
	var secondAnnouncement port.Reply
	for _, r := range annReplies {
		if r.Announces == 2 {
			secondAnnouncement = r
		}
	}
	if secondAnnouncement.Announces != 2 {
		t.Fatalf("expected announcement 2, got %+v", annReplies)
	}

	propReply := h.handle(chat.Message{
		ID:      "msg-same-reply",
		Sender:  string(casey.ID),
		Text:    "!gtsame Ada Lovelace",
		SentAt:  h.now,
		ReplyTo: &chat.Quoted{Announces: 2},
	})
	if len(propReply) != 1 {
		t.Fatalf("expected one reply for !gtsame, got %+v", propReply)
	}
	contains(t, propReply[0].Text, "Checking whether Ada Lovlace (#2) and Ada Lovelace (#1) are the same person.")

	claimed, err := h.bot.ClaimSameChecks(context.Background())
	if err != nil || len(claimed) != 1 {
		t.Fatalf("ClaimSameChecks: %+v, %v", claimed, err)
	}
	if claimed[0].First.Name != "Ada Lovelace" || claimed[0].Second.Name != "Ada Lovlace" || claimed[0].Dir != "/media/same/1" {
		t.Fatalf("unexpected claimed check: %+v", claimed[0])
	}
	if err := h.bot.ReceiveSame(context.Background(), chat.SameResult{
		Number:   1,
		Same:     true,
		Reason:   "Both describe Ada Lovelace with a missing letter.",
		Provider: "codex:gpt",
	}); err != nil {
		t.Fatalf("ReceiveSame: %v", err)
	}
	resReplies := h.fresh()
	if len(resReplies) != 1 {
		t.Fatalf("expected one resolution reply, got %+v", resReplies)
	}
	contains(t, resReplies[0].Text, "Same person confirmed: Ada Lovlace (#2) merged into Ada Lovelace (#1). Standing (rejected) and history kept.")

	h.send(casey, "!gt Juno Vale. Composer")
	h.fresh()
	h.send(alex, "!gtsame Ada Lovelace -> Juno Vale")
	h.fresh()
	if _, err := h.bot.ClaimSameChecks(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := h.bot.ReceiveSame(context.Background(), chat.SameResult{
		Number:   2,
		Same:     false,
		Reason:   "Two distinct people.",
		Provider: "claude:sonnet",
	}); err != nil {
		t.Fatal(err)
	}
	notSameReplies := h.fresh()
	contains(t, notSameReplies[0].Text, "Not the same person: Juno Vale (#3) and Ada Lovelace (#1) stay separate.")
}

func TestSameCommandVoteModeAnswersAndExpiration(t *testing.T) {
	h := newHarness(t, sameChatSettings(domain.SameModeVote, 100), func(c *chat.Config) {
		c.SingleBangAI = true
		c.SingleBangVotes = true
	})
	h.send(alex, "!gt Ada Lovelace. Engines")
	h.send(blair, "!gt Ada Lovlace. Typo")

	proposed := h.say(alex, "!gtsame 2 1")
	contains(t, proposed, "Same person check #1: merge Ada Lovlace (#2) into Ada Lovelace (#1)?", "Agree: !gtsameyes 1 · Stop: !gtsameno 1")

	ignored := h.say(blair, "!gtsameno")
	contains(t, ignored, "Blair's no does not stop the check")

	merged := h.say(casey, "!gtsameyes 1")
	contains(t, merged, "Same person confirmed: Ada Lovlace (#2) merged into Ada Lovelace (#1).")

	h.send(casey, "!gt Grace Hopper. Compilers")
	h.fresh()
	h.say(alex, "!gtsame 1 -> Grace Hopper")
	h.now = h.now.Add(24 * time.Hour)
	if err := h.bot.ExpireSameChecks(context.Background(), h.now); err != nil {
		t.Fatal(err)
	}
	lapsed := h.fresh()
	if len(lapsed) != 1 || !strings.Contains(lapsed[0].Text, "Same person check #2 lapsed") {
		t.Fatalf("expected lapse reply, got %+v", lapsed)
	}
}

func TestWhoSplitRepliesAndLikeDwellNomination(t *testing.T) {
	h := newHarness(t, sameChatSettings(domain.SameModeAI, 100), func(c *chat.Config) {
		c.SingleBangAI = true
		c.SingleBangVotes = true
		c.Settings.WhoNominateDelay = 30 * time.Second
		c.Settings.WhoNominateWindow = 2 * time.Hour
	})
	search := h.startWho(alex, "NASA human computer who calculated orbital trajectories")
	if err := h.bot.ReceiveWho(context.Background(), chat.WhoResult{
		Number:   search.Number,
		Name:     "Katherine Johnson",
		Blurb:    "Calculated trajectories for NASA missions.",
		Photo:    "/media/who/1/photo.jpg",
		Provider: "codex:gpt",
	}); err != nil {
		t.Fatal(err)
	}
	replies := h.fresh()
	if len(replies) != 2 || replies[0].Tag != "who/1" || replies[1].Tag != "who-photo/1" || replies[1].Attachment != "/media/who/1/photo.jpg" {
		t.Fatalf("expected split text and photo tags, got %+v", replies)
	}

	watchable, err := h.bot.WatchableWhoSearches(context.Background())
	if err != nil || len(watchable) != 1 {
		t.Fatalf("expected 1 watchable who search, got %+v, %v", watchable, err)
	}

	if err := h.bot.CountWhoReactions(context.Background(), 1, map[string][]string{
		string(blair.ID): {"👍"},
	}); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(40 * time.Second)
	if err := h.bot.NominateLikedWhoSearches(context.Background(), h.now); err != nil {
		t.Fatal(err)
	}
	if len(h.fresh()) != 0 {
		t.Fatal("non-searcher liking must not nominate")
	}

	if err := h.bot.CountWhoReactions(context.Background(), 1, map[string][]string{
		string(alex.ID): {"👍"},
	}); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(30 * time.Second)
	if err := h.bot.NominateLikedWhoSearches(context.Background(), h.now); err != nil {
		t.Fatal(err)
	}
	nomReplies := h.fresh()
	if len(nomReplies) != 1 || !strings.Contains(nomReplies[0].Text, "Katherine Johnson") || !strings.Contains(nomReplies[0].Text, "Photos are on the way.") {
		t.Fatalf("expected automatic nomination with AI photos for searcher, got %+v", nomReplies)
	}

	search2 := h.startWho(blair, "another mathematician")
	if err := h.bot.ReceiveWho(context.Background(), chat.WhoResult{
		Number:   search2.Number,
		Name:     "Dorothy Vaughan",
		Blurb:    "Led the West Area Computing unit.",
		Photo:    "/media/who/2/photo.jpg",
		Provider: "codex:gpt",
	}); err != nil {
		t.Fatal(err)
	}
	h.fresh()
	h.now = h.now.Add(3 * time.Hour)
	watchable, err = h.bot.WatchableWhoSearches(context.Background())
	if err != nil || len(watchable) != 0 {
		t.Fatalf("searches past WhoNominateWindow should not be watched, got %+v, %v", watchable, err)
	}
}
