package main

import (
	"context"
	"image/jpeg"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	mdomain "gentalent/internal/messaging/domain"
	"gentalent/internal/nominations/delivery/chat"
	"gentalent/internal/nominations/domain"
)

func awardConfig(t *testing.T) groupConfig {
	t.Helper()
	cfg := testConfig(t)
	cfg.AwardsAutoMonthly, cfg.AwardsAutoYearly = false, false
	cfg.Timezone = "UTC"
	return cfg
}

func (b *testBot) certify(nominator, name string, voters ...string) {
	b.t.Helper()
	b.chat.say(nominator, "!gt "+name+". A fictional pioneer")
	for _, voter := range voters {
		b.chat.say(voter, "!!Y")
	}
	b.chat.say(nominator, "!final")
	b.cycle()
}

func (b *testBot) snapshot() chat.PollSnapshot {
	b.t.Helper()
	snapshot, err := b.databases.bot.PollSnapshot(b.t.Context())
	if err != nil {
		b.t.Fatal(err)
	}
	return snapshot
}

func (b *testBot) sentID(contains string) string {
	b.t.Helper()
	sent := b.chat.delivered()
	for i := len(sent) - 1; i >= 0; i-- {
		if strings.Contains(sent[i].Text, contains) {
			return "sent-" + strconv.Itoa(i+1)
		}
	}
	b.t.Fatalf("no reply contains %q in %q", contains, b.sentTexts())
	return ""
}

func (b *testBot) sentSince(from int) []mdomain.Outgoing {
	return b.chat.delivered()[from:]
}

func (b *testBot) busy() []string {
	b.t.Helper()
	running, err := groupBusy(b.t.Context(), b.cfg, true)
	if err != nil {
		b.t.Fatal(err)
	}
	return running
}

func (b *testBot) waitPortrait(agent *portraitAgent) string {
	b.t.Helper()
	select {
	case folder := <-agent.started:
		return folder
	case <-time.After(5 * time.Second):
		b.t.Fatal("champion media did not start")
		return ""
	}
}

func joinedTexts(replies []mdomain.Outgoing) string {
	texts := make([]string, len(replies))
	for i, reply := range replies {
		texts[i] = reply.Text
	}
	return strings.Join(texts, "\n---\n")
}

func TestAnAwardShowRunsFromTheCommandThroughReactionsAndTimersToTheChampionPortrait(t *testing.T) {
	cfg := awardConfig(t)
	clock := &testClock{now: armedAt}
	portrait := newPortraitAgent()
	b := startBotWithOptions(t, cfg, newFakeChat(cfg.group(), armedAt), newBlockingAgent(), botOptions{now: clock.Now, portrait: portrait})
	b.certify(blairID, "Grace Hopper", alexID, caseyID)
	b.certify(caseyID, "Alan Turing", alexID, blairID)
	b.certify(alexID, "Ada Lovelace", blairID, caseyID)

	b.chat.say(alexID, "!!gtawards all")
	b.cycle()
	b.cycle()
	opened := b.snapshot()
	if opened.OpenFaceOff == 0 || !opened.ActiveAwardShow {
		t.Fatalf("!!gtawards all opens the first face-off at once: %+v\n%s", opened, strings.Join(b.sentTexts(), "\n---\n"))
	}
	announcement := b.sentID("Vote:")
	if !strings.Contains(b.chat.delivered()[len(b.chat.delivered())-1].Text, "1️⃣") {
		t.Fatalf("the face-off tells members which reactions vote: %q", b.sentTexts())
	}
	b.chat.react(announcement, alexID, "1️⃣")
	b.chat.react(announcement, blairID, "1⃣")
	b.chat.say(caseyID, "!!2")
	b.cycle()
	voted := b.snapshot()
	if voted.OpenFaceOff != opened.OpenFaceOff || voted.OpenFaceOffAllVotedAt.IsZero() {
		t.Fatalf("faceoff/%d reactions and a !!2 count as every vote: %+v", opened.OpenFaceOff, voted)
	}
	b.cycle()
	if b.snapshot().OpenFaceOff != opened.OpenFaceOff {
		t.Fatal("the face-off waits a minute after everyone votes before it closes")
	}

	clock.advance(domain.ResultDelay)
	before := len(b.chat.delivered())
	b.cycle()
	closed := b.snapshot()
	if closed.OpenFaceOff != 0 || !closed.WaitingFaceOff || closed.NextFaceOffAt.IsZero() {
		t.Fatalf("a minute after every vote the face-off closes and random pacing schedules the next: %+v\n%s", closed, joinedTexts(b.sentSince(before)))
	}
	if len(b.sentSince(before)) == 0 {
		t.Fatal("closing a face-off posts its verdict")
	}

	clock.set(closed.NextFaceOffAt.Add(-time.Second))
	b.cycle()
	if b.snapshot().OpenFaceOff != 0 {
		t.Fatal("the next face-off waits for its scheduled time")
	}
	clock.set(closed.NextFaceOffAt)
	b.cycle()
	final := b.snapshot()
	if final.OpenFaceOff == 0 || final.OpenFaceOff == opened.OpenFaceOff {
		t.Fatalf("the scheduled face-off opens on its time: %+v", final)
	}

	clock.advance(time.Duration(cfg.AwardsFaceOffHours) * time.Hour)
	before = len(b.chat.delivered())
	b.cycle()
	crowned := b.sentSince(before)
	if !strings.Contains(joinedTexts(crowned), "Champion!") {
		t.Fatalf("an unanswered final closes when its window ends and crowns a Champion: %s", joinedTexts(crowned))
	}
	if b.snapshot().ActiveAwardShow {
		t.Fatal("crowning the Champion completes the award show")
	}
	folder := b.waitPortrait(portrait)
	if want := filepath.Join(awardMediaDir(cfg.MediaDir, cfg.NominationsDatabase, true), "show-1"); folder != want {
		t.Fatalf("champion media works in the show's folder: %s, want %s", folder, want)
	}
	if running := b.busy(); len(running) != 1 || running[0] != "champion media for award shows 1" {
		t.Fatalf("busy reports the champion media in flight: %q", running)
	}

	go func() { portrait.release <- struct{}{} }()
	before = len(b.chat.delivered())
	if err := b.engine.once(t.Context()); err != nil {
		t.Fatal(err)
	}
	media := b.sentSince(before)
	if len(media) != 1 || !strings.Contains(media[0].Text, "Champion") || media[0].Attachment != filepath.Join(folder, "champion.jpg") {
		t.Fatalf("once waits for the champion portrait and posts it: %+v", media)
	}
	file, err := os.Open(media[0].Attachment)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := jpeg.Decode(file); err != nil {
		t.Fatalf("the crowned portrait is a real JPEG: %v", err)
	}
	if running := b.busy(); len(running) != 0 {
		t.Fatalf("finished champion media is no longer busy: %q", running)
	}
	b.cycle()
	if runs, _, _ := portrait.counts(); runs != 1 {
		t.Fatalf("champion media is created once per award show, ran %d times", runs)
	}
}

func crownedShow(t *testing.T, b *testBot, clock *testClock) {
	t.Helper()
	b.certify(blairID, "Grace Hopper", alexID, caseyID)
	b.certify(caseyID, "Alan Turing", alexID, blairID)
	b.chat.say(alexID, "!!gtawards all")
	b.chat.say(alexID, "!!1")
	b.chat.say(blairID, "!!1")
	b.chat.say(caseyID, "!!2")
	b.cycle()
	clock.advance(domain.ResultDelay)
}

func TestShutdownAbandonsChampionMediaAndTheNextStartNeverRerunsIt(t *testing.T) {
	cfg := awardConfig(t)
	clock := &testClock{now: armedAt}
	portrait := newPortraitAgent()
	fake := newFakeChat(cfg.group(), armedAt)
	b := startBotWithOptions(t, cfg, fake, newBlockingAgent(), botOptions{now: clock.Now, portrait: portrait})
	crownedShow(t, b, clock)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- b.engine.run(ctx, false) }()
	b.waitPortrait(portrait)
	if running := b.busy(); len(running) != 1 {
		t.Fatalf("busy protects the running champion media from a restart: %q", running)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, canceled, _ := portrait.counts(); canceled != 1 {
		t.Fatal("shutdown cancels the champion media it started")
	}
	b.databases.close()

	restarted := startBotWithOptions(t, cfg, fake, newBlockingAgent(), botOptions{now: clock.Now, portrait: portrait})
	before := len(fake.delivered())
	if err := restarted.engine.run(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if runs, _, _ := portrait.counts(); runs != 1 {
		t.Fatalf("interrupted champion media is abandoned, never rerun: %d runs", runs)
	}
	if running := restarted.busy(); len(running) != 0 {
		t.Fatalf("abandoned champion media is not busy: %q", running)
	}
	for _, reply := range fake.delivered()[before:] {
		if reply.Attachment != "" {
			t.Fatalf("abandoned champion media posts nothing: %+v", reply)
		}
	}
}

func TestTheChampionMediaModeChoosesWhichCreatorRuns(t *testing.T) {
	for _, mode := range []string{crownedPhotoMode, championPortraitMode} {
		t.Run(mode, func(t *testing.T) {
			cfg := awardConfig(t)
			cfg.AwardsChampionMediaMode = mode
			clock := &testClock{now: armedAt}
			portrait := newPortraitAgent()
			crowned := &recordingCreator{}
			b := startBotWithOptions(t, cfg, newFakeChat(cfg.group(), armedAt), newBlockingAgent(), botOptions{now: clock.Now, portrait: portrait, crowned: crowned})
			crownedShow(t, b, clock)
			if mode == championPortraitMode {
				go func() { portrait.release <- struct{}{} }()
			}
			before := len(b.chat.delivered())
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			if err := b.engine.once(ctx); err != nil {
				t.Fatalf("the chosen creator finishes the champion media: %v", err)
			}
			portraits, _, _ := portrait.counts()
			made := crowned.created()
			switch mode {
			case crownedPhotoMode:
				wantDir := filepath.Join(awardMediaDir(cfg.MediaDir, cfg.NominationsDatabase, true), "show-1")
				if portraits != 0 || len(made) != 1 || (made[0].Name != "Grace Hopper" && made[0].Name != "Alan Turing") || made[0].Dir != wantDir {
					t.Fatalf("crowned_photo crowns the Champion without an AI search: portraits %d, crowned %+v, want dir %s", portraits, made, wantDir)
				}
			default:
				if portraits != 1 || len(made) != 0 {
					t.Fatalf("ai_portrait searches for a portrait: portraits %d, crowned %+v", portraits, made)
				}
			}
			var posted bool
			for _, reply := range b.sentSince(before) {
				posted = posted || strings.HasSuffix(reply.Attachment, "champion.jpg")
			}
			if !posted {
				t.Fatalf("the Champion's media is posted: %s", joinedTexts(b.sentSince(before)))
			}
		})
	}
}

func TestAwardMediaDirIsolatesLiveDryRunAndSharedMediaGroups(t *testing.T) {
	ctx := t.Context()
	sharedMedia := filepath.Join(t.TempDir(), "shared-media")
	finishShowAndClaimDir := func(cfg groupConfig, live bool) string {
		t.Helper()
		clock := &testClock{now: armedAt}
		w, err := openWorker(ctx, cfg, live, clock.Now)
		if err != nil {
			t.Fatal(err)
		}
		defer w.close()
		send := func(id, sender, text string) {
			if _, err := w.bot.Handle(ctx, chat.Message{ID: id, Sender: sender, Text: text, SentAt: clock.Now()}); err != nil {
				t.Fatal(err)
			}
		}
		send("n1", alexID, "!gt Ada Lovelace. First programmer")
		send("v1b", blairID, "!!Y")
		send("v1c", caseyID, "!!Y")
		send("f1", alexID, "!final")
		send("n2", blairID, "!gt Grace Hopper. Compiler pioneer")
		send("v2a", alexID, "!!Y")
		send("v2c", caseyID, "!!Y")
		send("f2", blairID, "!final")
		send("start", alexID, "!gtawards all")
		send("fo1", alexID, "!!1")
		send("fo2", blairID, "!!1")
		send("fo3", caseyID, "!!1")
		clock.advance(domain.ResultDelay)
		if err := w.bot.CloseDueFaceOff(ctx, clock.Now()); err != nil {
			t.Fatal(err)
		}
		jobs, err := w.bot.ClaimChampionMedia(ctx)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("ClaimChampionMedia (live=%v): %+v, %v", live, jobs, err)
		}
		return jobs[0].Dir
	}

	groupA := awardConfig(t)
	groupA.MediaDir = sharedMedia
	liveDirA := finishShowAndClaimDir(groupA, true)
	dryRunDirA := finishShowAndClaimDir(groupA, false)
	if liveDirA == dryRunDirA {
		t.Fatalf("dry-run and live workers must use distinct AwardMediaDir: both got %q", liveDirA)
	}
	if !strings.Contains(liveDirA, "live-") || !strings.Contains(dryRunDirA, "dry-run-") {
		t.Fatalf("AwardMediaDir must namespace by mode: live=%q dry-run=%q", liveDirA, dryRunDirA)
	}

	groupB := awardConfig(t)
	groupB.MediaDir = sharedMedia
	liveDirB := finishShowAndClaimDir(groupB, true)
	if liveDirA == liveDirB {
		t.Fatalf("two groups sharing media_dir must use distinct AwardMediaDir: both got %q", liveDirA)
	}

	claimPhotoDir := func(cfg groupConfig, live bool) string {
		t.Helper()
		clock := &testClock{now: armedAt}
		w, err := openWorker(ctx, cfg, live, clock.Now)
		if err != nil {
			t.Fatal(err)
		}
		defer w.close()
		if _, err := w.bot.Handle(ctx, chat.Message{ID: "photo-1", Sender: alexID, Text: "!!gt Alan Turing. Mathematician", SentAt: clock.Now()}); err != nil {
			t.Fatal(err)
		}
		searches, err := w.bot.ClaimPhotoSearches(ctx)
		if err != nil || len(searches) != 1 {
			t.Fatalf("ClaimPhotoSearches (live=%v): %+v, %v", live, searches, err)
		}
		return searches[0].Dir
	}

	livePhotoA := claimPhotoDir(groupA, true)
	dryRunPhotoA := claimPhotoDir(groupA, false)
	livePhotoB := claimPhotoDir(groupB, true)
	if livePhotoA == dryRunPhotoA {
		t.Fatalf("dry-run and live workers must use distinct photo search dirs: both got %q", livePhotoA)
	}
	if !strings.Contains(livePhotoA, "live-") || !strings.Contains(dryRunPhotoA, "dry-run-") {
		t.Fatalf("photo search dir must namespace by mode: live=%q dry-run=%q", livePhotoA, dryRunPhotoA)
	}
	if livePhotoA == livePhotoB {
		t.Fatalf("two groups sharing media_dir must use distinct photo search dirs: both got %q", livePhotoA)
	}

	colliderA := "/tmp/gentalent-review/group-33704/nominations.sqlite3"
	colliderB := "/tmp/gentalent-review/group-74224/nominations.sqlite3"
	if workerMediaDir(sharedMedia, colliderA, true) == workerMediaDir(sharedMedia, colliderB, true) {
		t.Fatalf("groups with distinct nomination DB paths must never collide in workerMediaDir")
	}
	if awardMediaDir(sharedMedia, colliderA, true) == awardMediaDir(sharedMedia, colliderB, true) {
		t.Fatalf("groups with distinct nomination DB paths must never collide in awardMediaDir")
	}
}
