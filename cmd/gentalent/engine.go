package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	aicommand "gentalent/internal/ai/app/command"
	mcommand "gentalent/internal/messaging/app/command"
	mquery "gentalent/internal/messaging/app/query"
	mdomain "gentalent/internal/messaging/domain"
	msqlite "gentalent/internal/messaging/infra/sqlite"
	"gentalent/internal/messaging/port"
	"gentalent/internal/nominations/delivery/chat"
)

type engine struct {
	bot       *chat.Bot
	inbox     *msqlite.Store
	poller    mcommand.Poller
	replies   mcommand.Enqueuer
	reactions mquery.ReactionReader
	flusher   mcommand.Flusher
	photos    photoSearches
	who       whoSearches
	same      sameChecks
	monitor   *platformMonitor
	pollEvery time.Duration
	now       func() time.Time
	log       *slog.Logger
}

type platform struct {
	reader   port.PollReader
	sender   port.Sender
	delivery port.MessageReader
}

type aiAgents struct {
	finder     *aicommand.Finder
	identifier *aicommand.Identifier
	sameJudge  *aicommand.SameJudge
}

func newEngine(cfg groupConfig, w *workerDatabases, p platform, ai aiAgents, log *slog.Logger) *engine {
	return newEngineWithWorkerSlots(cfg, w, p, ai, nil, nil, nil, log)
}

func newEngineWithSlots(cfg groupConfig, w *workerDatabases, p platform, ai aiAgents, photoSlots, whoSlots chan struct{}, log *slog.Logger) *engine {
	return newEngineWithWorkerSlots(cfg, w, p, ai, photoSlots, whoSlots, nil, log)
}

func newEngineWithWorkerSlots(cfg groupConfig, w *workerDatabases, p platform, ai aiAgents, photoSlots, whoSlots, sameSlots chan struct{}, log *slog.Logger) *engine {
	group := cfg.group()
	var same sameChecks
	if ai.sameJudge != nil {
		same = newSameChecksWithSlots(ai.sameJudge, cfg.PhotoSearchWorkers, sameSlots, log)
	}
	return &engine{
		bot:       w.bot,
		inbox:     w.inbox,
		poller:    mcommand.Poller{Platform: p.reader, Store: w.inbox, Group: group},
		replies:   mcommand.Enqueuer{Store: w.inbox},
		reactions: mquery.ReactionReader{Replies: w.inbox, Platform: p.reader, Group: group},
		flusher:   mcommand.Flusher{Store: w.inbox, Sender: p.sender, Reader: p.delivery, Log: log},
		photos:    newPhotoSearchesWithSlots(ai.finder, cfg.PhotoSearchWorkers, photoSlots, log),
		who:       newWhoSearchesWithSlots(ai.identifier, cfg.PhotoSearchWorkers, whoSlots, log),
		same:      same,
		pollEvery: cfg.pollEvery(),
		now:       w.now,
		log:       log,
	}
}

func runEngines(ctx context.Context, engines []*engine, names []string, once bool) error {
	if len(engines) == 1 {
		return prefixGroupError(names[0], engines[0].run(ctx, once))
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make([]error, len(engines))
	var group sync.WaitGroup
	for i, e := range engines {
		group.Go(func() {
			err := e.run(runCtx, once)
			if err != nil {
				errs[i] = prefixGroupError(names[i], err)
				if !once {
					cancel()
				}
			}
		})
	}
	group.Wait()
	return errors.Join(errs...)
}

func (e *engine) run(ctx context.Context, once bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer e.same.stop(cancel)
	defer e.who.stop(cancel)
	defer e.photos.stop(cancel)
	if err := e.bot.AbandonInterruptedSearches(ctx); err != nil {
		return fmt.Errorf("abandon interrupted searches: %w", err)
	}
	if err := errors.Join(e.claimPhotoSearches(ctx), e.claimWhoSearches(ctx), e.claimSameChecks(ctx)); err != nil {
		return err
	}
	if once {
		return e.once(ctx)
	}
	next := time.NewTimer(0)
	defer next.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case result := <-e.photos.results:
			e.report(ctx, errors.Join(e.attach(ctx, result), e.relay(ctx)))
		case result := <-e.who.results:
			e.report(ctx, errors.Join(e.receiveWho(ctx, result), e.relay(ctx)))
		case result := <-e.same.results:
			e.report(ctx, errors.Join(e.receiveSame(ctx, result), e.relay(ctx)))
		case <-next.C:
			e.report(ctx, e.cycle(ctx))
			next.Reset(e.pollEvery)
		}
	}
}

func (e *engine) once(ctx context.Context) error {
	if err := e.cycle(ctx); err != nil {
		return err
	}
	for e.photos.running > 0 || e.who.running > 0 || e.same.running > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case result := <-e.photos.results:
			if err := e.attach(ctx, result); err != nil {
				return err
			}
		case result := <-e.who.results:
			if err := e.receiveWho(ctx, result); err != nil {
				return err
			}
		case result := <-e.same.results:
			if err := e.receiveSame(ctx, result); err != nil {
				return err
			}
		}
	}
	return errors.Join(e.relay(ctx), e.flusher.Flush(ctx))
}

func (e *engine) report(ctx context.Context, err error) {
	if err != nil && ctx.Err() == nil {
		e.log.ErrorContext(ctx, "transient error; the next poll retries", "error", err)
	}
}

func (e *engine) cycle(ctx context.Context) error {
	attached := errors.Join(e.attachKept(ctx), e.receiveKeptWho(ctx), e.receiveKeptSame(ctx))
	pollErr := e.poller.Poll(ctx)
	if e.monitor != nil {
		e.monitor.tick(ctx)
	}
	if pollErr != nil {
		return errors.Join(attached, fmt.Errorf("poll: %w", pollErr))
	}
	inbox := e.applyInbox(ctx)
	reactions := e.countReactions(ctx)
	now := e.now()
	due := e.bot.FinalizeDue(ctx, now)
	lapsed := errors.Join(e.bot.ExpireNameFixes(ctx, now), e.bot.ExpireSameChecks(ctx, now))
	likedWho := e.bot.NominateLikedWhoSearches(ctx, now)
	claimed := errors.Join(e.claimPhotoSearches(ctx), e.claimWhoSearches(ctx), e.claimSameChecks(ctx))
	relay := e.relay(ctx)
	return errors.Join(attached, inbox, reactions, due, lapsed, likedWho, claimed, relay, e.flusher.Flush(ctx))
}

func (e *engine) applyInbox(ctx context.Context) error {
	for {
		incoming, err := e.inbox.Next(ctx)
		if err != nil || incoming == nil {
			return err
		}
		if err := e.apply(ctx, *incoming); err != nil {
			return fmt.Errorf("message %s waits for the next poll: %w", incoming.ID, err)
		}
	}
}

func (e *engine) apply(ctx context.Context, incoming mdomain.Incoming) error {
	if err := e.bot.Handle(ctx, chatMessage(incoming)); err != nil {
		return err
	}
	if err := e.relay(ctx); err != nil {
		return err
	}
	return e.inbox.Handled(ctx, incoming.ID)
}

func chatMessage(incoming mdomain.Incoming) chat.Message {
	message := chat.Message{ID: incoming.ID, Sender: incoming.Sender, Text: incoming.Text, SentAt: incoming.SentAt, Mentions: incoming.Mentions}
	if linked := incoming.Linked; linked != nil {
		message.ReplyTo = &chat.Quoted{
			ID: linked.ID, Author: linked.Sender, Text: linked.Text, SentAt: linked.SentAt, HasAttachment: linked.HasAttachment,
			FromBot: linked.FromBot, Missing: linked.Missing, Announces: announcedNomination(linked.Tag),
		}
	}
	return message
}

func (e *engine) relay(ctx context.Context) error {
	replies, err := e.bot.Unrelayed(ctx)
	if err != nil || len(replies) == 0 {
		return err
	}
	outgoing := make([]mcommand.Outgoing, len(replies))
	keys := make([]string, len(replies))
	for i, reply := range replies {
		tag := reply.Tag
		if tag == "" {
			tag = announcementTag(reply.Announces)
		}
		outgoing[i] = mcommand.Outgoing{Key: reply.Key, Text: reply.Text, Attachment: reply.Attachment, Tag: tag}
		keys[i] = reply.Key
	}
	if err := e.replies.Enqueue(ctx, outgoing); err != nil {
		return fmt.Errorf("relay replies: %w", err)
	}
	return e.bot.MarkRelayed(ctx, keys)
}

const announcementTagPrefix = "announces/"

func announcementTag(nomination int) string {
	if nomination == 0 {
		return ""
	}
	return announcementTagPrefix + strconv.Itoa(nomination)
}

func announcedNomination(tag string) int {
	number, err := strconv.Atoi(strings.TrimPrefix(tag, announcementTagPrefix))
	if !strings.HasPrefix(tag, announcementTagPrefix) || err != nil || number < 1 {
		return 0
	}
	return number
}

func (e *engine) countReactions(ctx context.Context) error {
	open, err := e.bot.OpenAnnouncements(ctx)
	if err != nil {
		return err
	}
	for _, nomination := range open {
		byMember, err := e.reactions.Reactions(ctx, announcementTag(nomination))
		if err != nil {
			e.log.WarnContext(ctx, "reaction check skipped", "nomination", nomination, "error", err)
			continue
		}
		if byMember == nil {
			continue
		}
		if err := e.bot.CountReactions(ctx, nomination, byMember); err != nil {
			return fmt.Errorf("count reactions on nomination %d: %w", nomination, err)
		}
	}
	fixes, err := e.bot.PendingNameFixes(ctx)
	if err != nil {
		return err
	}
	for _, fix := range fixes {
		byMember, err := e.reactions.Reactions(ctx, fmt.Sprintf("fix/%d", fix))
		if err != nil {
			e.log.WarnContext(ctx, "reaction check skipped", "name_fix", fix, "error", err)
			continue
		}
		if byMember == nil {
			continue
		}
		if err := e.bot.CountNameFixReactions(ctx, fix, byMember); err != nil {
			return fmt.Errorf("count reactions on name fix %d: %w", fix, err)
		}
	}
	checks, err := e.bot.PendingSameChecks(ctx)
	if err != nil {
		return err
	}
	for _, check := range checks {
		byMember, err := e.reactions.Reactions(ctx, fmt.Sprintf("same/%d", check))
		if err != nil {
			e.log.WarnContext(ctx, "reaction check skipped", "same_check", check, "error", err)
			continue
		}
		if byMember == nil {
			continue
		}
		if err := e.bot.CountSameCheckReactions(ctx, check, byMember); err != nil {
			return fmt.Errorf("count reactions on same check %d: %w", check, err)
		}
	}
	who, err := e.bot.WatchableWhoSearches(ctx)
	if err != nil {
		return err
	}
	for _, item := range who {
		textReactions, textErr := e.reactions.Reactions(ctx, fmt.Sprintf("who/%d", item.Number))
		if textErr != nil {
			e.log.WarnContext(ctx, "reaction check skipped", "who_search", item.Number, "error", textErr)
		}
		photoReactions, photoErr := e.reactions.Reactions(ctx, fmt.Sprintf("who-photo/%d", item.Number))
		if photoErr != nil {
			e.log.WarnContext(ctx, "reaction check skipped", "who_search_photo", item.Number, "error", photoErr)
		}
		if textErr != nil || photoErr != nil {
			continue
		}
		if textReactions == nil && photoReactions == nil {
			continue
		}
		merged := mergeReactionMaps(textReactions, photoReactions)
		if err := e.bot.CountWhoReactions(ctx, item.Number, merged); err != nil {
			return fmt.Errorf("count reactions on who search %d: %w", item.Number, err)
		}
	}
	return nil
}

func mergeReactionMaps(maps ...map[string][]string) map[string][]string {
	merged := map[string][]string{}
	for _, m := range maps {
		for sender, keys := range m {
			merged[sender] = append(merged[sender], keys...)
		}
	}
	return merged
}

func (e *engine) claimPhotoSearches(ctx context.Context) error {
	searches, err := e.bot.ClaimPhotoSearches(ctx)
	if err != nil {
		return fmt.Errorf("claim photo searches: %w", err)
	}
	for _, search := range searches {
		e.photos.start(ctx, search)
	}
	return nil
}

func (e *engine) attach(ctx context.Context, result chat.PhotoResult) error {
	if err := e.bot.AttachPhotos(ctx, result); err != nil {
		e.photos.kept = append(e.photos.kept, result)
		return fmt.Errorf("attach photos to nomination %d, retried next poll: %w", result.Nomination, err)
	}
	e.photos.running--
	return nil
}

func (e *engine) attachKept(ctx context.Context) error {
	kept := e.photos.kept
	e.photos.kept = nil
	var err error
	for _, result := range kept {
		err = errors.Join(err, e.attach(ctx, result))
	}
	return err
}

func (e *engine) claimWhoSearches(ctx context.Context) error {
	searches, err := e.bot.ClaimWhoSearches(ctx)
	if err != nil {
		return fmt.Errorf("claim who searches: %w", err)
	}
	for _, search := range searches {
		e.who.start(ctx, search)
	}
	return nil
}

func (e *engine) receiveWho(ctx context.Context, result chat.WhoResult) error {
	if err := e.bot.ReceiveWho(ctx, result); err != nil {
		e.who.kept = append(e.who.kept, result)
		return fmt.Errorf("answer who search %d, retried next poll: %w", result.Number, err)
	}
	e.who.running--
	return nil
}

func (e *engine) receiveKeptWho(ctx context.Context) error {
	kept := e.who.kept
	e.who.kept = nil
	var err error
	for _, result := range kept {
		err = errors.Join(err, e.receiveWho(ctx, result))
	}
	return err
}

func (e *engine) claimSameChecks(ctx context.Context) error {
	if e.same.run == nil {
		return nil
	}
	checks, err := e.bot.ClaimSameChecks(ctx)
	if err != nil {
		return fmt.Errorf("claim same checks: %w", err)
	}
	for _, check := range checks {
		e.same.start(ctx, check)
	}
	return nil
}

func (e *engine) receiveSame(ctx context.Context, result chat.SameResult) error {
	if err := e.bot.ReceiveSame(ctx, result); err != nil {
		e.same.kept = append(e.same.kept, result)
		return fmt.Errorf("answer same check %d, retried next poll: %w", result.Number, err)
	}
	e.same.running--
	return nil
}

func (e *engine) receiveKeptSame(ctx context.Context) error {
	kept := e.same.kept
	e.same.kept = nil
	var err error
	for _, result := range kept {
		err = errors.Join(err, e.receiveSame(ctx, result))
	}
	return err
}
