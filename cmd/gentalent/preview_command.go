package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	mcommand "gentalent/internal/messaging/app/command"
	"gentalent/internal/messaging/infra/preview"
	"gentalent/internal/messaging/infra/worker"
	"gentalent/internal/nominations/delivery/chat"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/shared/logging"
)

func runPreview(ctx context.Context, call invocation, args []string) error {
	flags := newFlags(call, "preview")
	stateDirFlag := flags.String("state-dir", ".preview", "worktree-local directory for isolated preview state")
	once := flags.Bool("once", false, "run one poll and stop")
	keepState := flags.Bool("keep-state", false, "resume existing preview state instead of starting fresh")
	if _, err := parseFlags(flags, args); err != nil {
		return err
	}

	rawDir := strings.TrimSpace(*stateDirFlag)
	if rawDir == "" {
		return usageError{errors.New("state-dir cannot be empty")}
	}
	dir, err := filepath.Abs(expandHome(rawDir))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create preview directory: %w", err)
	}

	lock, err := worker.LockDatabase(filepath.Join(dir, "preview"))
	if err != nil {
		return err
	}
	defer lock.Close()

	dataDir := filepath.Join(dir, "state")
	inboxPath := filepath.Join(dir, "inbox.jsonl")
	if !*keepState {
		if err := os.RemoveAll(dataDir); err != nil {
			return fmt.Errorf("reset preview state directory: %w", err)
		}
		if err := os.Remove(inboxPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("reset preview inbox: %w", err)
		}
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("create preview state directory: %w", err)
	}

	g := previewGroupConfig(dataDir)
	databases, err := openWorker(ctx, g, false, time.Now)
	if err != nil {
		return err
	}
	defer databases.close()

	feed := preview.NewFeed(inboxPath, g.group(), time.Now)
	armed, err := (mcommand.Armer{Platform: feed, Store: databases.inbox, Now: time.Now}).Arm(ctx, true)
	if err != nil {
		return err
	}
	if armed {
		baseline, err := databases.inbox.Baseline(ctx)
		if err != nil {
			return err
		}
		if err := feed.Append(preview.Entry{
			ID:     "preview-1",
			Sender: "member-alex",
			Text:   "!gt Ada Lovelace. Wrote the first published computer program.",
			SentAt: baseline.ArmedAt.UTC().Format(time.RFC3339Nano),
		}); err != nil {
			return err
		}
	}

	on := platform{reader: feed, sender: preview.Sender{Output: call.out}}
	baseLog := logging.New(call.errs, logging.Options{})
	e := newEngine(g, databases, on, aiAgents{}, baseLog)

	fmt.Fprintf(call.out, "DRY RUN: isolated worktree preview in %s (fictional inbox: %s; no Beeper).\n", dataDir, inboxPath)

	stopping, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = runEngines(stopping, []*engine{e}, []string{g.Name}, *once)
	if stopping.Err() != nil && ctx.Err() == nil {
		fmt.Fprintln(call.out, "Stopped. Preview state is saved; restart preview to run again.")
	}
	return err
}

func previewGroupConfig(dataDir string) groupConfig {
	return groupConfig{
		Name:      "preview",
		ChatID:    "preview-group",
		AccountID: "preview-account",
		OwnerID:   "member-alex",
		Members: []configMember{
			{ID: "member-alex", Name: "Alex", Platform: "android"},
			{ID: "member-blair", Name: "Blair", Platform: "iphone"},
			{ID: "member-casey", Name: "Casey", Platform: "unknown"},
		},
		NominationsDatabase:          filepath.Join(dataDir, "nominations.sqlite3"),
		MessagingDatabase:            filepath.Join(dataDir, "messaging.sqlite3"),
		MediaDir:                     filepath.Join(dataDir, "media"),
		GifDir:                       filepath.Join(dataDir, "media", "shame-gifs"),
		PollSeconds:                  1,
		PhotoLayout:                  chat.Individual,
		PhotoSearchWorkers:           1,
		GroupOpenNominationLimit:     2,
		MemberOpenNominationLimit:    1,
		SingleMessageNominationLimit: 3,
		RenominationLimit:            1,
		NameFixAgreementPercent:      100,
		NameFixHours:                 24,
		WhoSearchDailyLimit:          0,
		SingleBangAI:                 false,
		SingleBangVotes:              true,
		LikeEmojis:                   chat.DefaultLikeEmojis(),
		DislikeEmojis:                chat.DefaultDislikeEmojis(),
		SamePersonMode:               string(domain.SameModeVote),
		SamePersonAgreementPercent:   100,
		SamePersonHours:              24,
		WhoNominateDelaySeconds:      5,
		WhoNominateHours:             0,
		AwardsAutoMonthly:            false,
		AwardsAutoYearly:             false,
		AwardsPacing:                 string(domain.AwardPacingRandom),
		AwardsPacingDays:             28,
		AwardsFaceOffHours:           24,
		AwardsTiebreak:               string(domain.TiebreakCreator),
		AwardsChoiceEmojis:           chat.DefaultAwardChoiceEmojis(),
		AwardsChampionMediaMode:      crownedPhotoMode,
		AwardsMakeCase:               false,
	}
}
