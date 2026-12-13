package chat_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"gentalent/internal/nominations/domain"
)

func TestAfkAndBackCommands(t *testing.T) {
	settings := severalOpen(1, 1)
	settings.Creator = alex.ID
	h := newHarness(t, settings)

	contains(t, h.say(alex, "!gthelp"), "Step away: !gtafk · back !gtback")
	h.silent(alex, "!!gtafk")
	h.silent(alex, "!!gtback")
	contains(t, h.say(alex, "!gtafk unknown"), "Unknown Member")

	h.send(alex, "!gt Ada Lovelace. Engines")
	h.send(blair, "!!Y")
	contains(t, h.say(casey, "!gtafk"), "@Casey is AFK")
	contains(t, h.say(alex, "!gtstatus"), "AFK: @Casey", "💤 Casey", "(waiting on AFK)")

	h.send(alex, "!gt Grace Hopper. Compilers")
	if len(h.open()) != 2 {
		t.Fatalf("want 2 open nominations with Ada parked on AFK Casey, got %+v", h.open())
	}

	contains(t, h.say(casey, "!gtback"), "@Casey is back")
	if h.ports.group().IsAFK(casey.ID) {
		t.Fatal("Casey must be active after !gtback")
	}

	contains(t, h.say(blair, "!gtafk @Casey"), "Only", "@Casey", "AFK")
	if h.ports.group().IsAFK(casey.ID) {
		t.Fatal("non-creator !gtafk @Casey must fail")
	}
	contains(t, h.say(alex, "!gtafk @Casey"), "@Alex marked @Casey AFK")
	contains(t, h.say(blair, "!gtafk"), "At least 2 active Members")
	contains(t, h.say(alex, "!gtback @Casey"), "@Alex marked @Casey back")
}

func TestAfkAutoReturnAndReadOnlyStaysAfk(t *testing.T) {
	settings := severalOpen(2, 2)
	settings.Creator = alex.ID
	h := newHarness(t, settings)

	h.send(alex, "!gt Ada Lovelace. Engines")
	h.send(casey, "!gtafk")

	h.say(casey, "!gtstatus")
	h.say(casey, "!gtlist")
	h.say(casey, "!gthelp")
	h.silent(casey, "be back soon maybe")
	if !h.ports.group().IsAFK(casey.ID) {
		t.Fatal("read-only commands and casual chat must leave Casey AFK")
	}

	h.send(casey, "!!Y")
	if h.ports.group().IsAFK(casey.ID) {
		t.Fatal("!!Y must mark Casey back from AFK")
	}

	h.send(casey, "!gtafk")
	h.send(casey, "!gt Grace Hopper. Compilers")
	if h.ports.group().IsAFK(casey.ID) {
		t.Fatal("!gt must mark Casey back from AFK")
	}

	h.send(casey, "!gtafk")
	if err := h.bot.CountReactions(context.Background(), 2, map[string][]string{string(casey.ID): {"👍"}}); err != nil {
		t.Fatal(err)
	}
	if h.ports.group().IsAFK(casey.ID) {
		t.Fatal("nomination vote reaction must mark Casey back from AFK")
	}
}

func TestAfkAwardShowFaceOffClinchAndSplit(t *testing.T) {
	h := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil)
	certifyAt(t, h, start, "Ada Lovelace", "")
	certifyAt(t, h, start.Add(time.Hour), "Grace Hopper", "")
	certifyAt(t, h, start.Add(2*time.Hour), "Alan Turing", "")
	certifyAt(t, h, start.Add(3*time.Hour), "Katherine Johnson", "")

	h.now = start.Add(4 * time.Hour)
	h.send(alex, "!gtawards all")
	h.send(casey, "!gtafk")
	h.send(alex, "!1")
	reply := h.say(blair, "!1")
	contains(t, reply, "2/3 votes in. Result in 1 minute.")
	if strings.Contains(reply, "3/3 votes in") {
		t.Fatalf("clinched 2/3 face-off must not claim 3/3: %s", reply)
	}
	contains(t, h.say(alex, "!gtawards"), "2/3 in", "💤 Casey")

	h.now = h.now.Add(domain.ResultDelay)
	if err := h.bot.CloseDueFaceOff(context.Background(), h.now); err != nil {
		t.Fatal(err)
	}
	h.fresh()

	split := h.say(alex, "!1")
	_ = split
	h.send(blair, "!2")
	h.now = h.now.Add(domain.ResultDelay)
	if err := h.bot.CloseDueFaceOff(context.Background(), h.now); err != nil {
		t.Fatal(err)
	}
	if closed := h.fresh(); len(closed) != 0 {
		t.Fatalf("1-1 split while Casey AFK must not close early: %+v", closed)
	}

	h2 := newAwardHarness(t, awardSettings(domain.AwardPacingImmediate), nil)
	certifyAt(t, h2, start, "Ada Lovelace", "")
	certifyAt(t, h2, start.Add(time.Hour), "Grace Hopper", "")
	h2.now = start.Add(2 * time.Hour)
	h2.send(alex, "!gtawards all")
	h2.send(alex, "!1")
	h2.send(blair, "!1")
	afkReply := h2.say(casey, "!gtafk")
	contains(t, afkReply, "@Casey is AFK", "clinched", "2/3 votes in")
	h2.send(casey, "!2")
	if h2.ports.group().IsAFK(casey.ID) {
		t.Fatal("!2 on face-off must mark Casey back from AFK")
	}
}
