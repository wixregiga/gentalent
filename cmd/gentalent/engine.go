package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	aicommand "gentalent/internal/ai/app/command"
	aiport "gentalent/internal/ai/port"
	mcommand "gentalent/internal/messaging/app/command"
	mquery "gentalent/internal/messaging/app/query"
	mdomain "gentalent/internal/messaging/domain"
	msqlite "gentalent/internal/messaging/infra/sqlite"
	"gentalent/internal/messaging/port"
	"gentalent/internal/nominations/delivery/chat"
	"gentalent/internal/nominations/domain"
	nport "gentalent/internal/nominations/port"
	"gentalent/internal/shared/logging"
)

type engine struct {
	bot                *chat.Bot
	inbox              *msqlite.Store
	poller             mcommand.Poller
	replies            mcommand.Enqueuer
	reactions          mquery.ReactionReader
	flusher            mcommand.Flusher
	photos             photoSearches
	who                whoSearches
	same               sameChecks
	champion           championMediaSearches
	cases              caseSearches
	monitor            *platformMonitor
	pollEvery          time.Duration
	faceOffWindow      time.Duration
	autoMonthly        bool
	autoYearly         bool
	timezone           *time.Location
	lastAutoAwardCheck time.Time
	lastAutoPeriods    string
	faceOffState       faceOffReactionState
	now                func() time.Time
	log                *slog.Logger
}

type faceOffReactionState struct {
	number      int
	bySource    map[domain.FaceOffReactionSource]map[string][]string
	pendingSave map[domain.FaceOffReactionSource]map[string][]string
	seen        string
}

type platform struct {
	reader   port.PollReader
	sender   port.Sender
	delivery port.MessageReader
}

type aiAgents struct {
	finder           *aicommand.Finder
	identifier       *aicommand.Identifier
	sameJudge        *aicommand.SameJudge
	championPortrait aiport.ChampionMediaCreator
	crownedPhoto     aiport.ChampionMediaCreator
	caseMaker        aiport.CaseCreator
}

const (
	reactionFetchers    = 4
	autoAwardCheckEvery = time.Minute
)

func newEngine(cfg groupConfig, w *workerDatabases, p platform, ai aiAgents, log *slog.Logger) *engine {
	return newEngineWithWorkerSlots(cfg, w, p, ai, nil, nil, nil, nil, nil, log)
}

func newEngineWithSlots(cfg groupConfig, w *workerDatabases, p platform, ai aiAgents, photoSlots, whoSlots chan struct{}, log *slog.Logger) *engine {
	return newEngineWithWorkerSlots(cfg, w, p, ai, photoSlots, whoSlots, nil, nil, nil, log)
}

func newEngineWithWorkerSlots(cfg groupConfig, w *workerDatabases, p platform, ai aiAgents, photoSlots, whoSlots, sameSlots, championSlots, caseSlots chan struct{}, log *slog.Logger) *engine {
	group := cfg.group()
	var same sameChecks
	if ai.sameJudge != nil {
		same = newSameChecksWithSlots(ai.sameJudge, cfg.PhotoSearchWorkers, sameSlots, log)
	}
	var champion championMediaSearches
	if creator := ai.championCreator(cfg.AwardsChampionMediaMode); creator != nil {
		champion = newChampionMediaSearchesWithSlots(creator, cfg.PhotoSearchWorkers, championSlots, log)
	}
	var cases caseSearches
	if ai.caseMaker != nil {
		cases = newCaseSearchesWithSlots(ai.caseMaker, cfg.PhotoSearchWorkers, caseSlots, log)
	}
	return &engine{
		bot:           w.bot,
		inbox:         w.inbox,
		poller:        mcommand.Poller{Platform: p.reader, Store: w.inbox, Group: group},
		replies:       mcommand.Enqueuer{Store: w.inbox},
		reactions:     mquery.ReactionReader{Replies: w.inbox, Platform: p.reader, Group: group},
		flusher:       mcommand.Flusher{Store: w.inbox, Sender: p.sender, Reader: p.delivery},
		photos:        newPhotoSearchesWithSlots(ai.finder, cfg.PhotoSearchWorkers, photoSlots, log),
		who:           newWhoSearchesWithSlots(ai.identifier, cfg.PhotoSearchWorkers, whoSlots, log),
		same:          same,
		champion:      champion,
		cases:         cases,
		pollEvery:     cfg.pollEvery(),
		faceOffWindow: time.Duration(cfg.AwardsFaceOffHours) * time.Hour,
		autoMonthly:   cfg.AwardsAutoMonthly,
		autoYearly:    cfg.AwardsAutoYearly,
		timezone:      cfg.location(),
		now:           w.now,
		log:           log,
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
	defer e.cases.stop(cancel)
	defer e.champion.stop(cancel)
	defer e.same.stop(cancel)
	defer e.who.stop(cancel)
	defer e.photos.stop(cancel)
	if err := e.bot.AbandonInterruptedSearches(ctx); err != nil {
		return fmt.Errorf("abandon interrupted searches: %w", err)
	}
	if err := e.bot.AbandonInterruptedChampionMedia(ctx); err != nil {
		return fmt.Errorf("abandon interrupted champion media: %w", err)
	}
	if err := e.bot.AbandonInterruptedCases(ctx); err != nil {
		return fmt.Errorf("abandon interrupted cases: %w", err)
	}
	if err := errors.Join(e.claimPhotoSearches(ctx), e.claimWhoSearches(ctx), e.claimSameChecks(ctx), e.claimChampionMedia(ctx), e.claimCases(ctx)); err != nil {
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
		case result := <-e.champion.results:
			e.report(ctx, errors.Join(e.receiveChampionMedia(ctx, result), e.relay(ctx)))
		case result := <-e.cases.results:
			e.report(ctx, errors.Join(e.receiveCase(ctx, result), e.relay(ctx)))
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
	for e.photos.running > 0 || e.who.running > 0 || e.same.running > 0 || e.champion.running > 0 || e.cases.running > 0 {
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
		case result := <-e.champion.results:
			if err := e.receiveChampionMedia(ctx, result); err != nil {
				return err
			}
		case result := <-e.cases.results:
			if err := e.receiveCase(ctx, result); err != nil {
				return err
			}
		}
	}
	return errors.Join(e.relay(ctx), e.flush(ctx))
}

func (e *engine) report(ctx context.Context, err error) {
	if err != nil && ctx.Err() == nil {
		e.log.ErrorContext(ctx, "transient error; the next poll retries", "error", err)
	}
}

func (e *engine) cycle(ctx context.Context) error {
	attached := errors.Join(e.attachKept(ctx), e.receiveKeptWho(ctx), e.receiveKeptSame(ctx), e.receiveKeptChampionMedia(ctx), e.receiveKeptCases(ctx))
	pollErr := e.poller.Poll(ctx)
	if e.monitor != nil {
		e.monitor.tick(ctx)
	}
	if pollErr != nil {
		return errors.Join(attached, fmt.Errorf("poll: %w", pollErr))
	}
	preSnapshot, preSnapshotErr := e.bot.PollSnapshot(ctx)
	if preSnapshotErr != nil {
		preSnapshotErr = fmt.Errorf("poll snapshot: %w", preSnapshotErr)
	}
	var (
		faceOffChanged       bool
		faceOffPersistFailed bool
		faceOffFetchFailed   bool
		faceOffErr           error
	)
	if preSnapshotErr == nil {
		faceOffChanged, faceOffPersistFailed, faceOffFetchFailed, faceOffErr = e.syncFaceOffReactions(ctx, preSnapshot.OpenFaceOff)
	}
	var (
		handled int
		inbox   error
	)
	if preSnapshotErr == nil && !faceOffPersistFailed {
		handled, inbox = e.applyInbox(ctx)
	}
	snapshot, snapshotErr := preSnapshot, preSnapshotErr
	if preSnapshotErr == nil && (handled > 0 || inbox != nil || faceOffChanged) {
		snapshot, snapshotErr = e.bot.PollSnapshot(ctx)
		if snapshotErr != nil {
			snapshotErr = fmt.Errorf("poll snapshot: %w", snapshotErr)
		}
	}
	var reactions error
	if snapshotErr == nil && !faceOffPersistFailed {
		if snapshot.OpenFaceOff != e.faceOffState.number {
			e.faceOffState = faceOffReactionState{}
		}
		if snapshot.OpenFaceOff != preSnapshot.OpenFaceOff {
			faceOffChanged = false
		}
		reactions = e.countReactions(ctx, snapshot)
	}
	now := e.now()
	due := e.bot.FinalizeDue(ctx, now)
	lapsed := errors.Join(e.bot.ExpireNameFixes(ctx, now), e.bot.ExpireSameChecks(ctx, now))
	likedWho := e.bot.NominateLikedWhoSearches(ctx, now)
	settled, settledErr := e.relayed(ctx)
	var awards error
	awardsRan := false
	if inbox == nil && snapshotErr == nil && !faceOffPersistFailed && !faceOffFetchFailed {
		awardsRan, awards = e.checkAwardShows(ctx, now, snapshot, faceOffChanged, handled > 0 || settled > 0)
	}
	var championClaim error
	if snapshotErr != nil || len(snapshot.ChampionMediaRequested) > 0 || awardsRan {
		championClaim = e.claimChampionMedia(ctx)
	}
	var caseClaim error
	if snapshotErr != nil || len(snapshot.CasesRequested) > 0 || handled > 0 {
		caseClaim = e.claimCases(ctx)
	}
	claimed := errors.Join(e.claimPhotoSearches(ctx), e.claimWhoSearches(ctx), e.claimSameChecks(ctx), championClaim, caseClaim)
	relay := e.relay(ctx)
	return errors.Join(attached, faceOffErr, inbox, snapshotErr, reactions, due, lapsed, likedWho, settledErr, awards, claimed, relay, e.flush(ctx))
}

func (e *engine) flush(ctx context.Context) error {
	notices, err := e.flusher.Flush(ctx)
	for _, notice := range notices {
		switch notice.Kind {
		case mcommand.DeliveryMissingPending:
			e.log.WarnContext(ctx, "pending reply no longer resolves; check the thread, then use resolve-send",
				logging.KeyReplyKey, notice.Key, logging.KeyError, notice.Err)
		case mcommand.DeliveryDuplicateMessage:
			e.log.WarnContext(ctx, "message is already recorded for another reply; check the thread, then use resolve-send",
				logging.KeyReplyKey, notice.Key, logging.KeyMessage, notice.MessageID)
		case mcommand.DeliveryRecorded:
			e.log.InfoContext(ctx, "reply delivery",
				logging.KeyReplyKey, notice.Key, logging.KeyStatus, notice.Status, logging.KeyMessage, notice.MessageID)
		}
	}
	return err
}

func (e *engine) checkAwardShows(ctx context.Context, now time.Time, snapshot chat.PollSnapshot, faceOffChanged, nudged bool) (bool, error) {
	var errs []error
	ran := false
	dueClose := false
	if snapshot.OpenFaceOff != 0 {
		allVotedLongEnough := !snapshot.OpenFaceOffAllVotedAt.IsZero() && now.Sub(snapshot.OpenFaceOffAllVotedAt) >= domain.ResultDelay
		expired := !now.Before(snapshot.OpenFaceOffOpenedAt.Add(e.faceOffWindow))
		dueClose = allVotedLongEnough || expired
		if dueClose || faceOffChanged {
			ran = true
			errs = append(errs, e.bot.CloseDueFaceOff(ctx, now))
		}
	}
	if dueClose || (snapshot.WaitingFaceOff && !now.Before(snapshot.NextFaceOffAt)) {
		ran = true
		errs = append(errs, e.bot.OpenDueFaceOff(ctx, now))
	}
	if e.autoStartWorthChecking(now, snapshot, nudged) {
		ran = true
		errs = append(errs, e.bot.AutoStartAwardShow(ctx, now))
	}
	return ran, errors.Join(errs...)
}

func (e *engine) autoStartWorthChecking(now time.Time, snapshot chat.PollSnapshot, nudged bool) bool {
	if snapshot.ActiveAwardShow || (!e.autoMonthly && !e.autoYearly) {
		return false
	}
	local := now.In(e.timezone)
	prevYear, prevMonth := local.Year(), int(local.Month())-1
	if prevMonth == 0 {
		prevYear--
		prevMonth = 12
	}
	month := fmt.Sprintf("%04d-%02d", prevYear, prevMonth)
	year := fmt.Sprintf("%04d", local.Year()-1)
	settled := func(kind domain.AwardShowKind, period string) bool {
		return slices.Contains(snapshot.SettledPeriods, nport.PeriodKey{Kind: kind, Period: period})
	}
	if !snapshot.HasAwardShowHistory && (!e.autoMonthly || settled(domain.AwardMonthly, month)) && (!e.autoYearly || settled(domain.AwardYearly, year)) {
		return false
	}
	periods := month + " " + year
	if !nudged && periods == e.lastAutoPeriods && !e.lastAutoAwardCheck.IsZero() && now.Sub(e.lastAutoAwardCheck) < autoAwardCheckEvery {
		return false
	}
	e.lastAutoPeriods = periods
	e.lastAutoAwardCheck = now
	return true
}

func (e *engine) applyInbox(ctx context.Context) (int, error) {
	handled := 0
	for {
		incoming, err := e.inbox.Next(ctx)
		if err != nil || incoming == nil {
			return handled, err
		}
		if err := e.apply(ctx, *incoming); err != nil {
			return handled, fmt.Errorf("message %s waits for the next poll: %w", incoming.ID, err)
		}
		handled++
	}
}

func (e *engine) apply(ctx context.Context, incoming mdomain.Incoming) error {
	notices, err := e.bot.Handle(ctx, chatMessage(incoming))
	e.logParseNotices(ctx, notices)
	if err != nil {
		return err
	}
	if err := e.relay(ctx); err != nil {
		return err
	}
	return e.inbox.Handled(ctx, incoming.ID)
}

func (e *engine) logParseNotices(ctx context.Context, notices []chat.ParseNotice) {
	for _, notice := range notices {
		switch notice.Kind {
		case chat.ParseNoticeStoppedBeforeNumber:
			e.log.WarnContext(ctx, "vote number list stopped before another number",
				logging.KeySignal, notice.Kind,
				logging.KeyCommand, notice.Command,
				logging.KeyMessageID, notice.MessageID,
				logging.KeyNumbers, notice.Numbers,
				logging.KeyDelimiter, notice.Delimiter)
		case chat.ParseNoticeMultiNumberRefused:
			e.log.WarnContext(ctx, "multi-number command refused on secondary number",
				logging.KeySignal, notice.Kind,
				logging.KeyCommand, notice.Command,
				logging.KeyMessageID, notice.MessageID,
				logging.KeyNumbers, notice.Numbers,
				logging.KeyRefusedNumber, notice.RefusedNumber,
				logging.KeyRule, notice.Rule)
		case chat.ParseNoticeMultiNumberParsed:
			e.log.InfoContext(ctx, "space-delimited number list parsed",
				logging.KeySignal, notice.Kind,
				logging.KeyCommand, notice.Command,
				logging.KeyMessageID, notice.MessageID,
				logging.KeyNumbers, notice.Numbers)
		}
	}
}

func chatMessage(incoming mdomain.Incoming) chat.Message {
	message := chat.Message{ID: incoming.ID, Sender: incoming.Sender, Text: incoming.Text, SentAt: incoming.SentAt, Mentions: incoming.Mentions}
	if linked := incoming.Linked; linked != nil {
		message.ReplyTo = &chat.Quoted{
			ID: linked.ID, Author: linked.Sender, Text: linked.Text, SentAt: linked.SentAt, HasAttachment: linked.HasAttachment,
			FromBot: linked.FromBot, Missing: linked.Missing, Announces: announcedNomination(linked.Tag), FaceOff: announcedFaceOff(linked.Tag),
		}
	}
	return message
}

func (e *engine) relay(ctx context.Context) error {
	_, err := e.relayed(ctx)
	return err
}

func (e *engine) relayed(ctx context.Context) (int, error) {
	replies, err := e.bot.Unrelayed(ctx)
	if err != nil || len(replies) == 0 {
		return 0, err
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
		return 0, fmt.Errorf("relay replies: %w", err)
	}
	return len(replies), e.bot.MarkRelayed(ctx, keys)
}

const (
	announcementTagPrefix = "announces/"
	faceOffTagPrefix      = "faceoff/"
	faceOffCardTagPrefix  = "faceoff-card/"
)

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

func announcedFaceOff(tag string) int {
	for _, prefix := range []string{faceOffTagPrefix, faceOffCardTagPrefix} {
		if rest, ok := strings.CutPrefix(tag, prefix); ok {
			number, err := strconv.Atoi(rest)
			if err == nil && number >= 1 {
				return number
			}
			return 0
		}
	}
	return 0
}

type reactionFetch struct {
	byMember map[string][]string
	err      error
}

func (e *engine) fetchReactions(ctx context.Context, tags []string) []reactionFetch {
	fetched := make([]reactionFetch, len(tags))
	if len(tags) < 2 {
		for i, tag := range tags {
			fetched[i].byMember, fetched[i].err = e.reactions.Reactions(ctx, tag)
		}
		return fetched
	}
	slots := make(chan struct{}, min(len(tags), reactionFetchers))
	var group sync.WaitGroup
	for i, tag := range tags {
		group.Go(func() {
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				fetched[i].err = ctx.Err()
				return
			}
			defer func() { <-slots }()
			fetched[i].byMember, fetched[i].err = e.reactions.Reactions(ctx, tag)
		})
	}
	group.Wait()
	return fetched
}

func (e *engine) syncFaceOffReactions(ctx context.Context, faceOff int) (bool, bool, bool, error) {
	if faceOff == 0 {
		e.faceOffState = faceOffReactionState{}
		return false, false, false, nil
	}
	if e.faceOffState.number != faceOff {
		e.faceOffState = faceOffReactionState{
			number:   faceOff,
			bySource: map[domain.FaceOffReactionSource]map[string][]string{},
		}
	}
	tags := []string{fmt.Sprintf("faceoff/%d", faceOff), fmt.Sprintf("faceoff-card/%d", faceOff)}
	fetched := e.fetchReactions(ctx, tags)
	textFetch, cardFetch := fetched[0], fetched[1]
	fetchFailed := false
	if textFetch.err != nil {
		e.log.WarnContext(ctx, "reaction check skipped", "face_off", faceOff, "error", textFetch.err)
		if !errors.Is(textFetch.err, port.ErrMessageMissing) {
			fetchFailed = true
		}
	}
	if cardFetch.err != nil {
		e.log.WarnContext(ctx, "reaction check skipped", "face_off_card", faceOff, "error", cardFetch.err)
		if !errors.Is(cardFetch.err, port.ErrMessageMissing) {
			fetchFailed = true
		}
	}
	observed := map[domain.FaceOffReactionSource]map[string][]string{}
	textFresh, textAbsent := observeFaceOffSource(textFetch, domain.ReactionOnText, observed)
	cardFresh, cardAbsent := observeFaceOffSource(cardFetch, domain.ReactionOnCard, observed)
	toPersist := make(map[domain.FaceOffReactionSource]map[string][]string, 2)
	for source, byMember := range e.faceOffState.pendingSave {
		toPersist[source] = cloneReactionMap(byMember)
	}
	if textFresh || cardFresh {
		if textAbsent && toPersist[domain.ReactionOnText] == nil {
			toPersist[domain.ReactionOnText] = map[string][]string{}
		}
		if cardAbsent && toPersist[domain.ReactionOnCard] == nil {
			toPersist[domain.ReactionOnCard] = map[string][]string{}
		}
		for source, byMember := range observed {
			toPersist[source] = cloneReactionMap(byMember)
		}
	}
	if len(toPersist) == 0 {
		return false, false, fetchFailed, nil
	}
	if err := e.bot.CountFaceOffSourceReactions(ctx, faceOff, toPersist); err != nil {
		e.faceOffState.pendingSave = toPersist
		return false, true, fetchFailed, fmt.Errorf("count reactions on face-off %d: %w", faceOff, err)
	}
	e.faceOffState.pendingSave = nil
	return e.noteFaceOffSourceReactions(toPersist), false, fetchFailed, nil
}

func (e *engine) countReactions(ctx context.Context, snapshot chat.PollSnapshot) error {
	var tags []string
	for _, nomination := range snapshot.OpenAnnouncements {
		tags = append(tags, announcementTag(nomination))
	}
	for _, fix := range snapshot.PendingNameFixes {
		tags = append(tags, fmt.Sprintf("fix/%d", fix))
	}
	for _, check := range snapshot.PendingSameChecks {
		tags = append(tags, fmt.Sprintf("same/%d", check))
	}
	for _, item := range snapshot.WatchableWho {
		tags = append(tags, fmt.Sprintf("who/%d", item.Number), fmt.Sprintf("who-photo/%d", item.Number))
	}
	fetched := e.fetchReactions(ctx, tags)
	next := 0
	take := func(kind string, number int) map[string][]string {
		result := fetched[next]
		next++
		if result.err != nil {
			e.log.WarnContext(ctx, "reaction check skipped", kind, number, "error", result.err)
			return nil
		}
		return result.byMember
	}
	var errs []error
	for _, nomination := range snapshot.OpenAnnouncements {
		if byMember := take("nomination", nomination); byMember != nil {
			if err := e.bot.CountReactions(ctx, nomination, byMember); err != nil {
				errs = append(errs, fmt.Errorf("count reactions on nomination %d: %w", nomination, err))
			}
		}
	}
	for _, fix := range snapshot.PendingNameFixes {
		if byMember := take("name_fix", fix); byMember != nil {
			if err := e.bot.CountNameFixReactions(ctx, fix, byMember); err != nil {
				errs = append(errs, fmt.Errorf("count reactions on name fix %d: %w", fix, err))
			}
		}
	}
	for _, check := range snapshot.PendingSameChecks {
		if byMember := take("same_check", check); byMember != nil {
			if err := e.bot.CountSameCheckReactions(ctx, check, byMember); err != nil {
				errs = append(errs, fmt.Errorf("count reactions on same check %d: %w", check, err))
			}
		}
	}
	for _, item := range snapshot.WatchableWho {
		textErr, photoErr := fetched[next].err, fetched[next+1].err
		textReactions, photoReactions := take("who_search", item.Number), take("who_search_photo", item.Number)
		if textErr != nil || photoErr != nil || (textReactions == nil && photoReactions == nil) {
			continue
		}
		if err := e.bot.CountWhoReactions(ctx, item.Number, mergeReactionMaps(textReactions, photoReactions)); err != nil {
			errs = append(errs, fmt.Errorf("count reactions on who search %d: %w", item.Number, err))
		}
	}
	return errors.Join(errs...)
}

func cloneReactionMap(src map[string][]string) map[string][]string {
	if src == nil {
		return nil
	}
	cloned := make(map[string][]string, len(src))
	for sender, keys := range src {
		cloned[sender] = slices.Clone(keys)
	}
	return cloned
}

func observeFaceOffSource(result reactionFetch, source domain.FaceOffReactionSource, observed map[domain.FaceOffReactionSource]map[string][]string) (fresh, absent bool) {
	if result.err == nil {
		if result.byMember != nil {
			observed[source] = result.byMember
			return true, false
		}
		return false, true
	}
	if errors.Is(result.err, port.ErrMessageMissing) {
		observed[source] = map[string][]string{}
		return true, false
	}
	return false, false
}

func (e *engine) noteFaceOffSourceReactions(observed map[domain.FaceOffReactionSource]map[string][]string) bool {
	if e.faceOffState.bySource == nil {
		e.faceOffState.bySource = map[domain.FaceOffReactionSource]map[string][]string{}
	}
	for source, byMember := range observed {
		e.faceOffState.bySource[source] = cloneReactionMap(byMember)
	}
	var parts []string
	for _, source := range []domain.FaceOffReactionSource{domain.ReactionOnText, domain.ReactionOnCard} {
		byMember := e.faceOffState.bySource[source]
		for _, sender := range slices.Sorted(maps.Keys(byMember)) {
			keys := byMember[sender]
			if len(keys) == 0 {
				continue
			}
			parts = append(parts, string(source)+":"+sender+"="+strings.Join(slices.Sorted(slices.Values(keys)), ","))
		}
	}
	seen := strings.Join(parts, ";")
	changed := seen != e.faceOffState.seen
	e.faceOffState.seen = seen
	return changed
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
