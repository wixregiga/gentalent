package chat_test

import (
	"slices"
	"strings"
	"testing"

	"gentalent/internal/nominations/delivery/chat"
	"gentalent/internal/nominations/domain"
)

func TestSpaceDelimitedVotesAndMixedRanges(t *testing.T) {
	h := newHarness(t, severalOpen(10, 10), func(c *chat.Config) { c.SingleBangVotes = true })
	h.send(alex, "!gt Ada Lovelace. A !gt Grace Hopper. B !gt Katherine Johnson. C")
	h.send(alex, "!gt Alan Turing. D !gt Hedy Lamarr. E !gt Nikola Tesla. F")

	reply := h.say(blair, "!Y 1   3-4  !N #5\t6. They're all generational to me")
	for _, want := range []string{"Ada Lovelace (#1)", "Katherine Johnson (#3)", "Alan Turing (#4)", "Hedy Lamarr (#5)", "Nikola Tesla (#6)"} {
		contains(t, reply, want)
	}
	if h.nomination(1).Votes[blair.ID] != domain.Yes ||
		h.nomination(2).Votes[blair.ID] != domain.NotVoted ||
		h.nomination(3).Votes[blair.ID] != domain.Yes ||
		h.nomination(4).Votes[blair.ID] != domain.Yes ||
		h.nomination(5).Votes[blair.ID] != domain.No ||
		h.nomination(6).Votes[blair.ID] != domain.No {
		t.Fatalf("unexpected votes after space-delimited mixed list: 1=%q 2=%q 3=%q 4=%q 5=%q 6=%q",
			h.nomination(1).Votes[blair.ID], h.nomination(2).Votes[blair.ID], h.nomination(3).Votes[blair.ID],
			h.nomination(4).Votes[blair.ID], h.nomination(5).Votes[blair.ID], h.nomination(6).Votes[blair.ID])
	}
	var parsedCommands []string
	for _, notice := range h.notices {
		if notice.Kind == chat.ParseNoticeMultiNumberParsed {
			parsedCommands = append(parsedCommands, notice.Command)
		}
	}
	if len(parsedCommands) != 2 {
		t.Fatalf("expected two multi_number_parsed notices for both clauses, got %+v", h.notices)
	}

	h.say(blair, "!C 1 3-4")
	if h.nomination(1).Votes[blair.ID] != domain.NotVoted ||
		h.nomination(3).Votes[blair.ID] != domain.NotVoted ||
		h.nomination(4).Votes[blair.ID] != domain.NotVoted ||
		h.nomination(5).Votes[blair.ID] != domain.No {
		t.Fatalf("clear did not clear exactly 1, 3, 4")
	}

	reply = h.say(casey, "!Y 1 1-2")
	if strings.Count(reply, "Ada Lovelace (#1)") != 1 || !strings.Contains(reply, "Grace Hopper (#2)") {
		t.Fatalf("duplicate ref across space-delimited tokens should deduplicate cleanly, got %q", reply)
	}
}

func TestSpaceDelimitedListTerminatorsAndBanter(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		wantNotice chat.DelimiterClass
	}{
		{"comma before number", "!Y 1, 2", chat.DelimiterComma},
		{"semicolon before number", "!Y 1; 2", chat.DelimiterSemicolon},
		{"colon before number", "!Y 1: 2", chat.DelimiterColon},
		{"period before number", "!Y 1. 2", chat.DelimiterPeriod},
		{"exclamation before number", "!Y 1! 2", chat.DelimiterExclaim},
		{"question before number", "!Y 1? 2", chat.DelimiterQuestion},
		{"spaced dash before number", "!Y 1 - 2 out of 10", chat.DelimiterSpacedDash},
		{"newline before number", "!Y 1\n2", chat.DelimiterNewline},
		{"comma before words stays quiet", "!Y 1, great pick", chat.DelimiterNone},
		{"ratio token ends list", "!Y 1 10/10", chat.DelimiterNone},
		{"decimal token ends list", "!Y 1 9.5 out of 10", chat.DelimiterNone},
		{"percent token ends list", "!Y 1 100%", chat.DelimiterNone},
		{"ordinal token ends list", "!Y 1 2nd", chat.DelimiterNone},
		{"decade token ends list", "!Y 1 1990s", chat.DelimiterNone},
		{"words end list", "!Y 1 absolute legend 2", chat.DelimiterNone},
		{"trailing dash word ends list", "!Y 1 2-ish", chat.DelimiterNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, severalOpen(5, 5), func(cfg *chat.Config) { cfg.SingleBangVotes = true })
			h.send(alex, "!gt Ada Lovelace. A !gt Grace Hopper. B")
			reply := h.say(blair, c.text)
			contains(t, reply, "Ada Lovelace (#1)")
			if h.nomination(1).Votes[blair.ID] != domain.Yes || h.nomination(2).Votes[blair.ID] != domain.NotVoted {
				t.Fatalf("%q: want vote only on #1, got #1=%q #2=%q", c.text, h.nomination(1).Votes[blair.ID], h.nomination(2).Votes[blair.ID])
			}
			var stopped []chat.ParseNotice
			for _, notice := range h.notices {
				if notice.Kind == chat.ParseNoticeStoppedBeforeNumber {
					stopped = append(stopped, notice)
				}
			}
			if c.wantNotice == chat.DelimiterNone {
				if len(stopped) != 0 {
					t.Fatalf("%q: expected no stopped_before_number notice, got %+v", c.text, stopped)
				}
				return
			}
			if len(stopped) != 1 || stopped[0].Delimiter != c.wantNotice || !slices.Equal(stopped[0].Numbers, []domain.NominationNumber{1}) {
				t.Fatalf("%q: want stopped notice delimiter=%q numbers=[1], got %+v", c.text, c.wantNotice, stopped)
			}
		})
	}
}

func TestSpaceDelimitedMalformedMidListOrCapRefusesWholeMessage(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{"reversed range mid-list", "!Y 1 3-2", "Name Nominations by number"},
		{"zero mid-list", "!Y 1 0", "Name Nominations by number"},
		{"overflow mid-list", "!Y 1 99999999999999999999", "There is no Nomination 99999999999999999999."},
		{"clause cap across tokens", "!Y 1-30 31-60", "Name Nominations by number"},
		{"final reversed range mid-list", "!final 1 3-2", "Name Nominations by number"},
		{"final clause cap across tokens", "!final 1-30 31-60", "Name Nominations by number"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, severalOpen(5, 5), func(cfg *chat.Config) { cfg.SingleBangVotes = true })
			h.send(alex, "!gt Ada Lovelace. A !gt Grace Hopper. B")
			h.send(blair, "!Y 1 2")
			h.send(casey, "!Y 1")
			reply := h.say(casey, c.text)
			contains(t, reply, c.want)
			if h.nomination(2).Votes[casey.ID] != domain.NotVoted {
				t.Fatalf("%q: refused message must not record votes", c.text)
			}
			if !h.nomination(1).Open() {
				t.Fatalf("%q: refused message must not finalize", c.text)
			}
		})
	}
}

func TestSpaceDelimitedSecondaryRefusalIsAllOrNoneAndEmitsNotice(t *testing.T) {
	h := newHarness(t, severalOpen(5, 5), func(cfg *chat.Config) { cfg.SingleBangVotes = true })
	h.send(alex, "!gt Ada Lovelace. A !gt Grace Hopper. B")
	h.send(blair, "!Y 1")
	h.send(casey, "!Y 1")
	h.send(alex, "!final 1")

	reply := h.say(blair, "!Y 2 1 out of 10")
	contains(t, reply, "Finished already: Ada Lovelace (#1).")
	if h.nomination(2).Votes[blair.ID] != domain.NotVoted {
		t.Fatal("refusal on secondary number must not record vote on #2")
	}
	var refused []chat.ParseNotice
	for _, notice := range h.notices {
		if notice.Kind == chat.ParseNoticeMultiNumberRefused {
			refused = append(refused, notice)
		}
	}
	if len(refused) != 1 || refused[0].Command != "vote" || refused[0].RefusedNumber != 1 || refused[0].Rule != domain.NominationClosed {
		t.Fatalf("expected multi_number_refused for #1 (closed), got %+v", h.notices)
	}

	reply = h.say(blair, "!Y 2 99")
	contains(t, reply, "There is no Nomination 99.")
	if h.nomination(2).Votes[blair.ID] != domain.NotVoted {
		t.Fatal("unknown secondary number must not record vote on #2")
	}
	refused = nil
	for _, notice := range h.notices {
		if notice.Kind == chat.ParseNoticeMultiNumberRefused {
			refused = append(refused, notice)
		}
	}
	if len(refused) != 1 || refused[0].RefusedNumber != 99 || refused[0].Rule != domain.UnknownNomination {
		t.Fatalf("expected multi_number_refused for #99 (unknown), got %+v", h.notices)
	}
}

func TestFinalSupportsSpaceDelimitedListsWhileShameAndSameStaySingleRef(t *testing.T) {
	settings := severalOpen(10, 10)
	settings.SamePersonMode = domain.SameModeVote
	h := newHarness(t, settings, func(cfg *chat.Config) {
		cfg.SingleBangVotes = true
	})
	h.send(alex, "!gt Ada Lovelace. A !gt Grace Hopper. B !gt Katherine Johnson. C")
	h.send(alex, "!gt Alan Turing. D !gt Hedy Lamarr. E")
	h.send(blair, "!Y 1-5")
	h.send(casey, "!Y 1-5")

	reply := h.say(alex, "!final 1 3-4. ship them")
	contains(t, reply, "Ada Lovelace (#1)", "Katherine Johnson (#3)", "Alan Turing (#4)")
	if h.nomination(1).Open() || !h.nomination(2).Open() || h.nomination(3).Open() || h.nomination(4).Open() || !h.nomination(5).Open() {
		t.Fatal("expected only #1, #3, #4 to be finalized")
	}

	sameReply := h.say(blair, "!gtsame 2 5")
	contains(t, sameReply, "Same person check #1")

	shameReply := h.say(blair, "!gtshame @Casey 2 5 bad take")
	contains(t, shameReply, "Grace Hopper (#2)", "Reason: 5 bad take")
}

func TestHelpLeavesSpaceDelimitedUnadvertised(t *testing.T) {
	h := newHarness(t, oneAtATime, func(cfg *chat.Config) { cfg.SingleBangVotes = true })
	reply := h.say(alex, "!gthelp")
	contains(t, reply, "Name a Nomination by number or name: !Y 12 · !N 12-14 · !Y Ada Lovelace")
}

func TestFinalSecondaryRefusalAndCommaStopEmitNotices(t *testing.T) {
	h := newHarness(t, severalOpen(5, 5), func(cfg *chat.Config) { cfg.SingleBangVotes = true })
	h.send(alex, "!gt Ada Lovelace. A !gt Grace Hopper. B")
	h.send(blair, "!Y 1 2")
	h.send(casey, "!Y 1")

	reply := h.say(alex, "!final 1 2")
	contains(t, reply, "All 3 votes must be in before finalizing.", "Nomination 2: Grace Hopper")
	if !h.nomination(1).Open() || !h.nomination(2).Open() {
		t.Fatal("refused !final 1 2 must keep both Nominations open")
	}
	var refused []chat.ParseNotice
	for _, notice := range h.notices {
		if notice.Kind == chat.ParseNoticeMultiNumberRefused {
			refused = append(refused, notice)
		}
	}
	if len(refused) != 1 || refused[0].Command != "final" || refused[0].RefusedNumber != 2 || refused[0].Rule != domain.FinalizedOnlyWhenAllVotesAreIn {
		t.Fatalf("expected final multi_number_refused for #2, got %+v", h.notices)
	}

	reply = h.say(alex, "!final 1, 2")
	contains(t, reply, "Congratulations Ada Lovelace (#1)!")
	if h.nomination(1).Open() || !h.nomination(2).Open() {
		t.Fatal("!final 1, 2 must stop at comma and finalize only #1")
	}
	var stopped []chat.ParseNotice
	for _, notice := range h.notices {
		if notice.Kind == chat.ParseNoticeStoppedBeforeNumber {
			stopped = append(stopped, notice)
		}
	}
	if len(stopped) != 1 || stopped[0].Command != "final" || stopped[0].Delimiter != chat.DelimiterComma || !slices.Equal(stopped[0].Numbers, []domain.NominationNumber{1}) {
		t.Fatalf("expected final stopped_before_number (comma) on [1], got %+v", h.notices)
	}
}
