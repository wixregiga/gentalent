package chat

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"gentalent/internal/nominations/app/command"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

const awardShowUsage = "Award shows: !gtawards · !gtawards status · !gtawards case · !gtawards next · !gtawards clear · !gtawards champions · !gtawards month [YYYY-MM] · !gtawards year [YYYY] · !gtawards all · !gtawards cancel"

type ChampionMediaJob struct {
	Show          int
	Kind          string
	Period        string
	ChampionName  string
	Dir           string
	FallbackPhoto string
}

type ChampionMediaResult struct {
	Show     int
	Path     string
	Provider string
	Failure  string
}

func (b *Bot) CheckAwardShows(ctx context.Context, now time.Time) error {
	if err := b.advanceFaceOffs(ctx, now); err != nil {
		return err
	}
	return b.AutoStartAwardShow(ctx, now)
}

func (b *Bot) advanceFaceOffs(ctx context.Context, at time.Time) error {
	if err := b.CloseDueFaceOff(ctx, at); err != nil {
		return err
	}
	return b.OpenDueFaceOff(ctx, at)
}

func messageTime(msg Message, now time.Time) time.Time {
	if !msg.SentAt.IsZero() && msg.SentAt.Before(now) {
		return msg.SentAt
	}
	return now
}

func (b *Bot) faceOffWindow() time.Duration {
	if b.config.Settings.FaceOffWindow > 0 {
		return b.config.Settings.FaceOffWindow
	}
	return 24 * time.Hour
}

func (b *Bot) advanceDueFaceOffsFor(ctx context.Context, msg Message, now time.Time) error {
	standing, err := b.standing.Handle(ctx)
	if err != nil {
		return err
	}
	at := messageTime(msg, now)
	if fo := standing.OpenFaceOff; fo != nil {
		allVoted := !fo.AllVotedAt.IsZero() && at.Sub(fo.AllVotedAt) >= domain.ResultDelay
		expired := !at.Before(fo.OpenedAt.Add(b.faceOffWindow()))
		if allVoted || expired {
			if err := b.CloseDueFaceOff(ctx, now); err != nil {
				return err
			}
			return b.OpenDueFaceOff(ctx, now)
		}
		return nil
	}
	if show := standing.ActiveAwardShow; show != nil && show.WaitingToOpen && !at.Before(show.NextScheduledAt) {
		return b.OpenDueFaceOff(ctx, now)
	}
	return nil
}

func (b *Bot) awardMediaRoot() string {
	if b.config.AwardMediaDir != "" {
		return b.config.AwardMediaDir
	}
	if b.config.MediaDir != "" {
		return filepath.Join(b.config.MediaDir, "awards")
	}
	return ""
}

func (b *Bot) CloseDueFaceOff(ctx context.Context, now time.Time) error {
	cmd := command.CloseDueFaceOff{Now: now, Seed: b.config.RandSeed()}
	return b.closeDueFaceOff.Handle(ctx, cmd, present(b, eventKey("faceoff-close", now), nil, wording.faceOffClosed))
}

func (b *Bot) OpenDueFaceOff(ctx context.Context, now time.Time) error {
	cmd := command.OpenDueFaceOff{Now: now}
	return b.openDueFaceOff.Handle(ctx, cmd, present(b, eventKey("faceoff-open", now), nil, wording.faceOffOpened))
}

func (b *Bot) AutoStartAwardShow(ctx context.Context, now time.Time) error {
	cmd := command.AutoStartAwardShow{Now: now, Seed: b.config.RandSeed()}
	return b.autoStartAwardShow.Handle(ctx, cmd, present(b, eventKey("award-auto-start", now), nil, wording.awardShowStarted))
}

func (b *Bot) ClaimChampionMedia(ctx context.Context) ([]ChampionMediaJob, error) {
	claimed, err := b.claimChampionMedia.Handle(ctx)
	if err != nil {
		return nil, err
	}
	root := b.awardMediaRoot()
	jobs := make([]ChampionMediaJob, len(claimed))
	for i, item := range claimed {
		dir := ""
		if root != "" {
			dir = filepath.Join(root, fmt.Sprintf("show-%d", item.Show))
		}
		jobs[i] = ChampionMediaJob{
			Show:          int(item.Show),
			Kind:          string(item.Kind),
			Period:        item.Period,
			ChampionName:  item.ChampionName,
			Dir:           dir,
			FallbackPhoto: item.FallbackPhoto,
		}
	}
	return jobs, nil
}

func (b *Bot) ReceiveChampionMedia(ctx context.Context, result ChampionMediaResult) error {
	number := domain.AwardShowNumber(result.Show)
	done := result.Failure == "" && result.Path != ""
	cmd := command.FinishChampionMedia{
		Show:     number,
		Done:     done,
		Path:     result.Path,
		Provider: result.Provider,
	}
	return b.finishChampionMedia.Handle(ctx, cmd, present(b, fmt.Sprintf("champion-media/%d", number), nil, func(w wording, show domain.AwardShow) []port.Reply {
		if !done || show.ChampionMediaPath == "" {
			return nil
		}
		return []port.Reply{{
			Text:       fmt.Sprintf("👑 %s · %s Champion", w.canonicalPerson(show.Champion), awardShowTitle(show.Kind, show.Period)),
			Attachment: show.ChampionMediaPath,
			Tag:        fmt.Sprintf("champion/%d", show.Number),
		}}
	}))
}

func (b *Bot) AbandonInterruptedChampionMedia(ctx context.Context) error {
	now := b.config.Now()
	return b.abandonChampionMedia.Handle(ctx, present(b, eventKey("champion-media-abandoned", now), nil, func(w wording, abandoned []domain.AwardShow) []port.Reply {
		return nil
	}))
}

func (b *Bot) awardShow(ctx context.Context, from Member, msg Message, match []string) error {
	bang := "!"
	raw := ""
	if len(match) > 2 {
		bang = match[1]
		raw = match[2]
	} else if len(match) > 1 {
		raw = match[1]
	}
	fields := strings.Fields(raw)
	if len(fields) > 0 && strings.EqualFold(fields[0], "case") {
		return b.requestCase(ctx, from, msg, bang, fields[1:])
	}
	if len(fields) > 0 && strings.EqualFold(fields[0], "clear") {
		if len(fields) > 1 {
			return b.say(ctx, msg, "Use !gtawards clear.")
		}
		return b.castFaceOffVoteAt(ctx, from, msg, domain.ChoiceNone)
	}
	now := b.config.Now()
	if len(fields) > 0 && strings.EqualFold(fields[0], "cancel") {
		if len(fields) > 1 {
			return b.say(ctx, msg, "Use !gtawards cancel.")
		}
		cmd := command.CancelAwardShow{MessageID: msg.ID, By: from.ID, At: now}
		return b.cancelAwardShow.Handle(ctx, cmd, present(b, msg.ID, nil, wording.awardShowCancelled))
	}
	if len(fields) == 0 || strings.EqualFold(fields[0], "status") {
		if len(fields) > 1 {
			return b.say(ctx, msg, awardShowUsage)
		}
		if err := b.advanceDueFaceOffsFor(ctx, msg, now); err != nil {
			return err
		}
		standing, err := b.standing.Handle(ctx)
		if err != nil {
			return err
		}
		return b.say(ctx, msg, b.awardShowStatusText(standing))
	}
	switch strings.ToLower(fields[0]) {
	case "month":
		if len(fields) > 2 {
			return b.say(ctx, msg, "Use !gtawards month or !gtawards month YYYY-MM.")
		}
		period := b.previousMonth(now)
		if len(fields) == 2 {
			period = fields[1]
			if !validMonthlyPeriod(period) {
				return b.say(ctx, msg, "Use YYYY-MM for a monthly award show, e.g. !gtawards month 2026-11.")
			}
		}
		if err := b.advanceDueFaceOffsFor(ctx, msg, now); err != nil {
			return err
		}
		cmd := command.StartAwardShow{MessageID: msg.ID, By: from.ID, Kind: domain.AwardMonthly, Period: period, At: now, Seed: b.config.RandSeed()}
		return b.startAwardShow.Handle(ctx, cmd, present(b, msg.ID, nil, wording.awardShowStarted))
	case "year":
		if len(fields) > 2 {
			return b.say(ctx, msg, "Use !gtawards year or !gtawards year YYYY.")
		}
		period := b.previousYear(now)
		if len(fields) == 2 {
			period = fields[1]
			if !validYearlyPeriod(period) {
				return b.say(ctx, msg, "Use YYYY for a yearly award show, e.g. !gtawards year 2026.")
			}
		}
		if err := b.advanceDueFaceOffsFor(ctx, msg, now); err != nil {
			return err
		}
		cmd := command.StartAwardShow{MessageID: msg.ID, By: from.ID, Kind: domain.AwardYearly, Period: period, At: now, Seed: b.config.RandSeed()}
		return b.startAwardShow.Handle(ctx, cmd, present(b, msg.ID, nil, wording.awardShowStarted))
	case "all":
		if len(fields) > 1 {
			return b.say(ctx, msg, "Use !gtawards all.")
		}
		if err := b.advanceDueFaceOffsFor(ctx, msg, now); err != nil {
			return err
		}
		cmd := command.StartAwardShow{MessageID: msg.ID, By: from.ID, Kind: domain.AwardAllTime, Period: "", At: now, Seed: b.config.RandSeed()}
		return b.startAwardShow.Handle(ctx, cmd, present(b, msg.ID, nil, wording.awardShowStarted))
	case "next":
		if len(fields) > 1 {
			return b.say(ctx, msg, "Use !gtawards next.")
		}
		if err := b.advanceDueFaceOffsFor(ctx, msg, now); err != nil {
			return err
		}
		cmd := command.SummonNextFaceOff{MessageID: msg.ID, By: from.ID, At: now}
		return b.summonNextFaceOff.Handle(ctx, cmd, present(b, msg.ID, nil, wording.faceOffOpened))
	case "champions":
		if len(fields) > 1 {
			return b.say(ctx, msg, "Use !gtawards champions.")
		}
		if err := b.advanceDueFaceOffsFor(ctx, msg, now); err != nil {
			return err
		}
		standing, err := b.standing.Handle(ctx)
		if err != nil {
			return err
		}
		return b.say(ctx, msg, b.championsText(standing))
	default:
		return b.say(ctx, msg, awardShowUsage)
	}
}

func (b *Bot) faceOffVote(ctx context.Context, from Member, msg Message, match []string) error {
	if !b.config.SingleBangVotes && len(match) > 1 && match[1] == "!" {
		return nil
	}
	choice := domain.ChoiceNone
	switch match[2] {
	case "1":
		choice = domain.ChoiceFirst
	case "2":
		choice = domain.ChoiceSecond
	}
	return b.castFaceOffVoteAt(ctx, from, msg, choice)
}

func (b *Bot) castFaceOffVoteAt(ctx context.Context, from Member, msg Message, choice domain.FaceOffChoice) error {
	now := b.config.Now()
	voteAt := messageTime(msg, now)
	var target domain.FaceOffNumber
	if msg.ReplyTo != nil && msg.ReplyTo.FaceOff > 0 {
		target = domain.FaceOffNumber(msg.ReplyTo.FaceOff)
	}
	cmd := command.CastFaceOffVote{MessageID: msg.ID, By: from.ID, Target: target, Choice: choice, At: voteAt}
	return b.castFaceOffVote.Handle(ctx, cmd, present(b, msg.ID, nil, wording.faceOffVoteReply))
}

func (r *Reader) timezone() *time.Location {
	if r.config.Settings.Timezone != nil {
		return r.config.Settings.Timezone
	}
	return time.UTC
}

func (r *Reader) previousMonth(now time.Time) string {
	local := now.In(r.timezone())
	year, month := local.Year(), int(local.Month())
	if month == 1 {
		return fmt.Sprintf("%04d-12", year-1)
	}
	return fmt.Sprintf("%04d-%02d", year, month-1)
}

func (r *Reader) previousYear(now time.Time) string {
	return fmt.Sprintf("%04d", now.In(r.timezone()).Year()-1)
}

func validMonthlyPeriod(period string) bool {
	if len(period) != 7 || period[4] != '-' {
		return false
	}
	year, yearOK := calendarDigits(period[:4])
	month, monthOK := calendarDigits(period[5:])
	return yearOK && monthOK && year >= 1 && month >= 1 && month <= 12
}

func validYearlyPeriod(period string) bool {
	year, ok := calendarDigits(period)
	return len(period) == 4 && ok && year >= 1
}

func calendarDigits(text string) (int, bool) {
	if text == "" {
		return 0, false
	}
	value := 0
	for _, digit := range text {
		if digit < '0' || digit > '9' {
			return 0, false
		}
		value = value*10 + int(digit-'0')
	}
	return value, true
}

func awardShowTitle(kind domain.AwardShowKind, period string) string {
	switch kind {
	case domain.AwardMonthly:
		if t, err := time.Parse("2006-01", period); err == nil {
			return t.Format("January 2006") + " Award Show"
		}
		return literal(period) + " Award Show"
	case domain.AwardYearly:
		return literal(period) + " Award Show"
	case domain.AwardAllTime:
		return "All-Time Award Show"
	}
	return "Award Show"
}

func championPeriodLabel(kind domain.AwardShowKind, period string) string {
	switch kind {
	case domain.AwardMonthly:
		if t, err := time.Parse("2006-01", period); err == nil {
			return t.Format("January 2006") + " (Monthly)"
		}
		return literal(period) + " (Monthly)"
	case domain.AwardYearly:
		return literal(period) + " (Yearly)"
	case domain.AwardAllTime:
		return "All-Time"
	}
	return literal(period)
}

func rawPersonName(group *domain.Group, id domain.PersonID) string {
	if person, ok := group.CanonicalPerson(id); ok {
		return person.Name
	}
	if person, ok := group.Person(id); ok {
		return person.Name
	}
	return ""
}

func (w wording) faceOffRoundLabel(faceOff domain.FaceOff) string {
	rounds := 0
	for _, f := range w.group.FaceOffsOf(faceOff.Show) {
		rounds = max(rounds, f.Round)
	}
	switch rounds - faceOff.Round {
	case 0:
		return "Final"
	case 1:
		return "Semifinals"
	case 2:
		return "Quarterfinals"
	}
	return fmt.Sprintf("Round %d", faceOff.Round)
}

func faceOffCardFingerprint(firstPhoto, secondPhoto, firstName, secondName string) string {
	h := sha256.New()
	for _, part := range []string{firstPhoto, secondPhoto, firstName, secondName} {
		fmt.Fprintf(h, "%d:%s\x00", len(part), part)
	}
	sum := h.Sum(nil)
	return fmt.Sprintf("%x", sum[:4])
}

func (w wording) faceOffCard(show domain.AwardShow, faceOff domain.FaceOff) string {
	root := w.bot.awardMediaRoot()
	if w.bot.cards == nil || root == "" {
		return ""
	}
	firstPhoto := w.group.BestPhotoOf(faceOff.First)
	secondPhoto := w.group.BestPhotoOf(faceOff.Second)
	firstName := rawPersonName(w.group, faceOff.First)
	secondName := rawPersonName(w.group, faceOff.Second)
	fingerprint := faceOffCardFingerprint(firstPhoto, secondPhoto, firstName, secondName)
	dest := filepath.Join(root, fmt.Sprintf("show-%d", show.Number), fmt.Sprintf("faceoff-%d-%s.jpg", faceOff.Number, fingerprint))
	path, err := w.bot.cards.ComposeFaceOffCard(firstPhoto, secondPhoto, firstName, secondName, dest)
	if err != nil {
		return ""
	}
	return path
}

func (w wording) faceOffAnnouncement(show domain.AwardShow, faceOff domain.FaceOff, intro string) []port.Reply {
	round := w.faceOffRoundLabel(faceOff)
	first := w.canonicalPerson(faceOff.First)
	second := w.canonicalPerson(faceOff.Second)
	v := w.bot.config.votePrefix()
	e1, e2 := w.bot.config.awardChoiceDisplay()
	header := fmt.Sprintf("%s · %s", awardShowTitle(show.Kind, show.Period), round)
	matchup := fmt.Sprintf("#1 %s vs #2 %s", first, second)
	if intro != "" {
		header = intro
		matchup = fmt.Sprintf("%s: #1 %s vs #2 %s", round, first, second)
	}
	body := sections(
		lines(header, matchup),
		lines(
			fmt.Sprintf("Vote: %s1 or %s for %s · %s2 or %s for %s · %s0 clear", v, e1, first, v, e2, second, v),
			fmt.Sprintf("Closes in %s, or 1 minute after everyone votes.", window(w.group.FaceOffWindow())),
		),
	)
	textReply := port.Reply{
		Text: body,
		Tag:  fmt.Sprintf("faceoff/%d", faceOff.Number),
	}
	if cardPath := w.faceOffCard(show, faceOff); cardPath != "" {
		return []port.Reply{
			{Attachment: cardPath, Tag: fmt.Sprintf("faceoff-card/%d", faceOff.Number)},
			textReply,
		}
	}
	return []port.Reply{textReply}
}

func (w wording) awardShowStarted(outcome domain.AwardShowStartOutcome) []port.Reply {
	show, ok := w.group.AwardShow(outcome.Show)
	if !ok {
		return nil
	}
	intro := fmt.Sprintf("%s started (%d entrants)!", awardShowTitle(show.Kind, show.Period), len(show.Entrants))
	if outcome.Opened != 0 {
		if faceOff, ok := w.group.FaceOff(outcome.Opened); ok {
			return w.faceOffAnnouncement(show, faceOff, intro)
		}
	}
	nextLine := "Send !gtawards next to start the first face-off now."
	if waiting, ok := w.group.WaitingFaceOff(); ok && !waiting.ScheduledAt.IsZero() {
		nextLine = fmt.Sprintf("First face-off scheduled for %s (or send !gtawards next).", w.formatScheduled(waiting.ScheduledAt))
	}
	return []port.Reply{{Text: sections(lines(intro, nextLine), "Check status anytime with !gtawards.")}}
}

func (w wording) awardShowCancelled(show domain.AwardShow) []port.Reply {
	return []port.Reply{{Text: fmt.Sprintf("Cancelled the %s.", awardShowTitle(show.Kind, show.Period))}}
}

func (w wording) faceOffOpened(faceOff domain.FaceOff) []port.Reply {
	show, ok := w.group.AwardShow(faceOff.Show)
	if !ok {
		return nil
	}
	return w.faceOffAnnouncement(show, faceOff, "")
}

func (w wording) faceOffChoiceLabel(faceOff domain.FaceOff, choice domain.FaceOffChoice) (int, string) {
	if choice == domain.ChoiceSecond {
		return 2, w.canonicalPerson(faceOff.Second)
	}
	return 1, w.canonicalPerson(faceOff.First)
}

func (w wording) faceOffVoteReply(outcome domain.FaceOffVoteOutcome) []port.Reply {
	return w.faceOffVoteReplies([]domain.FaceOffVoteOutcome{outcome})
}

func (w wording) faceOffVoteReplies(outcomes []domain.FaceOffVoteOutcome) []port.Reply {
	if len(outcomes) == 0 {
		return nil
	}
	parts := make([]string, len(outcomes))
	for i, outcome := range outcomes {
		parts[i] = w.faceOffVoteText(outcome)
	}
	return []port.Reply{{Text: sections(parts...)}}
}

func (w wording) faceOffVoteText(outcome domain.FaceOffVoteOutcome) string {
	faceOff, _ := w.group.FaceOff(outcome.FaceOff)
	voter := w.member(outcome.Member)
	members := len(w.bot.config.Members)
	tally := fmt.Sprintf("%d/%d votes in.", len(faceOff.Votes), members)
	cast := faceOff.Votes[outcome.Member]
	switch outcome.Change {
	case "":
		if cast == domain.ChoiceNone {
			return fmt.Sprintf("%s has no vote to clear on this face-off.", voter)
		}
		num, name := w.faceOffChoiceLabel(faceOff, cast)
		return lines(fmt.Sprintf("%s already voted for #%d %s.", voter, num, name), tally)
	case domain.VoteCleared:
		return lines(fmt.Sprintf("%s cleared their face-off vote.", voter), tally)
	case domain.VoteChanged:
		num, name := w.faceOffChoiceLabel(faceOff, cast)
		headline := fmt.Sprintf("%s changed their vote to #%d %s.", voter, num, name)
		if outcome.AllVoted {
			return lines(headline, fmt.Sprintf("%d/%d votes in. Result in 1 minute.", len(faceOff.Votes), members))
		}
		return lines(headline, tally)
	default:
		num, name := w.faceOffChoiceLabel(faceOff, cast)
		headline := fmt.Sprintf("%s voted for #%d %s.", voter, num, name)
		if outcome.AllVoted {
			return lines(headline, fmt.Sprintf("%d/%d votes in. Result in 1 minute.", len(faceOff.Votes), members))
		}
		return lines(headline, tally)
	}
}

func (w wording) faceOffClosed(outcome domain.FaceOffCloseOutcome) []port.Reply {
	show, ok := w.group.AwardShow(outcome.Show)
	if !ok {
		return nil
	}
	closed, ok := w.group.FaceOff(outcome.Closed)
	if !ok {
		return nil
	}
	verdict := w.faceOffVerdictLine(closed, outcome.Completed)
	if outcome.Completed {
		winner := w.canonicalPerson(outcome.Winner)
		placements := w.group.AwardShowPlacements(show.Number)
		placementLines := make([]string, 0, len(placements)+1)
		placementLines = append(placementLines, "Final standings:")
		for _, p := range placements {
			placementLines = append(placementLines, fmt.Sprintf("%s: %s", p.Rank, w.canonicalPerson(p.Person)))
		}
		return []port.Reply{{
			Text: sections(
				lines(verdict, fmt.Sprintf("👑 %s is the %s Champion!", winner, awardShowTitle(show.Kind, show.Period))),
				lines(placementLines...),
			),
		}}
	}
	if outcome.NextOpened != 0 {
		if next, ok := w.group.FaceOff(outcome.NextOpened); ok {
			return append([]port.Reply{{Text: verdict}}, w.faceOffAnnouncement(show, next, "")...)
		}
	}
	if outcome.NextScheduled != 0 {
		nextLine := "Send !gtawards next to start the next face-off early."
		if next, ok := w.group.FaceOff(outcome.NextScheduled); ok && !next.ScheduledAt.IsZero() {
			nextLine = fmt.Sprintf("Next face-off scheduled for %s (or send !gtawards next).", w.formatScheduled(next.ScheduledAt))
		}
		return []port.Reply{{Text: lines(verdict, nextLine)}}
	}
	return []port.Reply{{Text: verdict}}
}

func (w wording) awardMergeReplies(effects domain.AwardMergeEffects) []port.Reply {
	if effects.Show == 0 || (!effects.Cancelled && !effects.Completed && effects.Opened == 0 && len(effects.Decided) == 0) {
		return nil
	}
	if effects.Cancelled {
		return []port.Reply{{Text: fmt.Sprintf("Award Show #%d was cancelled after a merge left no eligible matchup.", effects.Show)}}
	}
	show, ok := w.group.AwardShow(effects.Show)
	if !ok {
		return nil
	}
	if effects.Completed {
		var final domain.FaceOff
		hasFinal := false
		for _, num := range effects.Decided {
			if fo, found := w.group.FaceOff(num); found {
				if !hasFinal || fo.Round > final.Round || (fo.Round == final.Round && fo.Number > final.Number) {
					final = fo
					hasFinal = true
				}
			}
		}
		if hasFinal {
			return w.faceOffClosed(domain.FaceOffCloseOutcome{
				Show:      show.Number,
				Closed:    final.Number,
				Winner:    show.Champion,
				Completed: true,
			})
		}
		winner := w.canonicalPerson(show.Champion)
		placements := w.group.AwardShowPlacements(show.Number)
		placementLines := make([]string, 0, len(placements)+1)
		placementLines = append(placementLines, "Final standings:")
		for _, p := range placements {
			placementLines = append(placementLines, fmt.Sprintf("%s: %s", p.Rank, w.canonicalPerson(p.Person)))
		}
		return []port.Reply{{
			Text: sections(
				fmt.Sprintf("👑 %s is the %s Champion!", winner, awardShowTitle(show.Kind, show.Period)),
				lines(placementLines...),
			),
		}}
	}
	if effects.Opened != 0 {
		next, found := w.group.FaceOff(effects.Opened)
		if !found {
			return nil
		}
		var replies []port.Reply
		if len(effects.Decided) > 0 {
			verdicts := make([]string, 0, len(effects.Decided))
			for _, num := range effects.Decided {
				if fo, ok := w.group.FaceOff(num); ok {
					verdicts = append(verdicts, w.faceOffVerdictLine(fo, false))
				}
			}
			if len(verdicts) > 0 {
				replies = append(replies, port.Reply{Text: lines(verdicts...)})
			}
		}
		return append(replies, w.faceOffAnnouncement(show, next, "")...)
	}
	parts := make([]string, 0, len(effects.Decided)+1)
	for _, num := range effects.Decided {
		if fo, ok := w.group.FaceOff(num); ok {
			parts = append(parts, fmt.Sprintf("Merge decided face-off #%d: %s advances.", fo.Number, w.canonicalPerson(fo.Winner)))
		}
	}
	if waiting, ok := w.group.WaitingFaceOff(); ok {
		if !waiting.ScheduledAt.IsZero() {
			parts = append(parts, fmt.Sprintf("Next face-off scheduled for %s (or send !gtawards next).", w.formatScheduled(waiting.ScheduledAt)))
		} else {
			parts = append(parts, "Next face-off is waiting. Send !gtawards next to start it now.")
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return []port.Reply{{Text: lines(parts...)}}
}

func (w wording) faceOffVerdictLine(faceOff domain.FaceOff, final bool) string {
	winner := w.canonicalPerson(faceOff.Winner)
	loserID := faceOff.Second
	winVotes, loseVotes := faceOff.Count(domain.ChoiceFirst), faceOff.Count(domain.ChoiceSecond)
	if faceOff.Winner == faceOff.Second {
		loserID = faceOff.First
		winVotes, loseVotes = loseVotes, winVotes
	}
	loser := w.canonicalPerson(loserID)
	round := w.faceOffRoundLabel(faceOff)
	verb := "advances over"
	if final {
		verb = "defeats"
	}
	switch faceOff.DecidedBy {
	case domain.DecisionCreator:
		return fmt.Sprintf("%s result: %s %s %s (%d–%d, creator tiebreak by %s).", round, winner, verb, loser, winVotes, loseVotes, w.member(w.group.Creator()))
	case domain.DecisionCoinFlip:
		return fmt.Sprintf("%s result: %s %s %s (%d–%d, coin flip).", round, winner, verb, loser, winVotes, loseVotes)
	case domain.DecisionMerged:
		return fmt.Sprintf("%s result: %s advances (merged).", round, winner)
	default:
		return fmt.Sprintf("%s result: %s %s %s (%d–%d).", round, winner, verb, loser, winVotes, loseVotes)
	}
}

func (w wording) formatScheduled(at time.Time) string {
	return at.In(w.bot.timezone()).Format("Jan 2, 3:04 PM MST")
}

func (r *Reader) formatScheduled(at time.Time) string {
	return at.In(r.timezone()).Format("Jan 2, 3:04 PM MST")
}

func (r *Reader) awardStatusSummary(standing port.Standing) string {
	show := standing.ActiveAwardShow
	if show == nil {
		return ""
	}
	title := awardShowTitle(show.Kind, show.Period)
	if open := standing.OpenFaceOff; open != nil {
		v := r.config.votePrefix()
		e1, e2 := r.config.awardChoiceDisplay()
		round := fmt.Sprintf("Round %d", open.Round)
		if show.RemainingFaceOffs == 1 {
			round = "Final"
		}
		matchLine := fmt.Sprintf("Award Show: %s · %s · #1 %s vs #2 %s", title, round, literal(open.FirstName), literal(open.SecondName))
		voteLine := r.faceOffProgressLine(*open, standing.AFK)
		keys := fmt.Sprintf("Face-off vote: %s1/%s · %s2/%s · %s0 clear · !gtawards", v, e1, v, e2, v)
		return lines(matchLine, voteLine, keys)
	}
	progress := fmt.Sprintf("Award Show: %s (%d face-offs remaining)", title, show.RemainingFaceOffs)
	if show.RemainingFaceOffs == 1 {
		progress = fmt.Sprintf("Award Show: %s (1 face-off remaining)", title)
	}
	if show.WaitingToOpen && !show.NextScheduledAt.IsZero() {
		return lines(progress, fmt.Sprintf("Next face-off scheduled for %s. Send !gtawards next to start it early.", r.formatScheduled(show.NextScheduledAt)))
	}
	if show.WaitingToOpen {
		return lines(progress, "Next face-off is waiting. Send !gtawards next to start it now.")
	}
	return progress
}

func (r *Reader) faceOffDeadline(open port.FaceOffView) time.Time {
	if open.OpenedAt.IsZero() || r.config.Settings.FaceOffWindow <= 0 {
		if !open.AllVotedAt.IsZero() {
			return open.AllVotedAt.Add(domain.ResultDelay)
		}
		return time.Time{}
	}
	deadline := open.OpenedAt.Add(r.config.Settings.FaceOffWindow)
	if !open.AllVotedAt.IsZero() {
		if early := open.AllVotedAt.Add(domain.ResultDelay); early.Before(deadline) {
			return early
		}
	}
	return deadline
}

func formatRemaining(remaining time.Duration) string {
	secs := max(0, int(math.Round(remaining.Seconds())))
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	mins := (secs + 30) / 60
	if mins < 60 {
		return fmt.Sprintf("%dm", mins)
	}
	hours, rem := mins/60, mins%60
	if rem == 0 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh %dm", hours, rem)
}

func (r *Reader) faceOffProgressLine(open port.FaceOffView, afk map[domain.MemberID]time.Time) string {
	members := len(r.config.Members)
	firstVotes, secondVotes := 0, 0
	for _, choice := range open.Votes {
		if choice == domain.ChoiceFirst {
			firstVotes++
		} else if choice == domain.ChoiceSecond {
			secondVotes++
		}
	}
	deadline := r.faceOffDeadline(open)
	if !open.AllVotedAt.IsZero() && len(open.Votes) == members {
		left := max(0, int(math.Round(deadline.Sub(r.config.Now()).Seconds())))
		return fmt.Sprintf("Votes: %d/%d in (#1: %d · #2: %d). Result in about %ds.", len(open.Votes), members, firstVotes, secondVotes, left)
	}
	ballot := make([]string, 0, members)
	for _, member := range r.config.Members {
		switch open.Votes[member.ID] {
		case domain.ChoiceFirst:
			ballot = append(ballot, "#1 "+literal(member.Name))
		case domain.ChoiceSecond:
			ballot = append(ballot, "#2 "+literal(member.Name))
		default:
			if _, isAFK := afk[member.ID]; isAFK {
				ballot = append(ballot, "💤 "+literal(member.Name))
			} else {
				ballot = append(ballot, "⏳ "+literal(member.Name))
			}
		}
	}
	if !open.AllVotedAt.IsZero() {
		left := max(0, int(math.Round(deadline.Sub(r.config.Now()).Seconds())))
		return fmt.Sprintf("Votes: %d/%d in (#1: %d · #2: %d): %s. Result in about %ds.", len(open.Votes), members, firstVotes, secondVotes, strings.Join(ballot, " · "), left)
	}
	line := fmt.Sprintf("Votes: %d/%d in (#1: %d · #2: %d): %s", len(open.Votes), members, firstVotes, secondVotes, strings.Join(ballot, " · "))
	if !deadline.IsZero() {
		line += fmt.Sprintf(" · closes in %s", formatRemaining(deadline.Sub(r.config.Now())))
	}
	return line
}

func (r *Reader) awardShowStatusText(standing port.Standing) string {
	if show := standing.ActiveAwardShow; show != nil {
		title := awardShowTitle(show.Kind, show.Period)
		remaining := fmt.Sprintf("Bracket progress: %d face-offs remaining", show.RemainingFaceOffs)
		if show.RemainingFaceOffs == 1 {
			remaining = "Bracket progress: 1 face-off remaining (Final)"
		}
		if open := standing.OpenFaceOff; open != nil {
			v := r.config.votePrefix()
			e1, e2 := r.config.awardChoiceDisplay()
			round := fmt.Sprintf("Round %d", open.Round)
			if show.RemainingFaceOffs == 1 {
				round = "Final"
			}
			return sections(
				lines(
					fmt.Sprintf("%s · %s", title, round),
					fmt.Sprintf("#1 %s vs #2 %s", literal(open.FirstName), literal(open.SecondName)),
					r.faceOffProgressLine(*open, standing.AFK),
					remaining,
				),
				lines(
					fmt.Sprintf("Vote: %s1 or %s for %s · %s2 or %s for %s · %s0 clear", v, e1, literal(open.FirstName), v, e2, literal(open.SecondName), v),
					r.openFaceOffMoreLine(),
				),
			)
		}
		waitLine := "Next face-off is waiting. Send !gtawards next to open it now."
		if show.WaitingToOpen && !show.NextScheduledAt.IsZero() {
			waitLine = fmt.Sprintf("Next face-off drops at %s. Send !gtawards next to open it early.", r.formatScheduled(show.NextScheduledAt))
		}
		return sections(
			lines(title, remaining, waitLine),
			"More: !gtawards next · !gtawards champions · !gtawards cancel",
		)
	}
	recent := []string{"No award show is running right now."}
	if len(standing.RecentChampions) == 0 {
		recent = append(recent, "No Champions crowned yet.")
	} else {
		recent = append(recent, "Recent Champions:")
		limit := min(len(standing.RecentChampions), 5)
		for _, champ := range standing.RecentChampions[:limit] {
			recent = append(recent, fmt.Sprintf("👑 %s · %s", literal(champ.PersonName), championPeriodLabel(champ.Kind, champ.Period)))
		}
	}
	return sections(
		lines(recent...),
		lines("Start (creator): !gtawards month · !gtawards year · !gtawards all", "History: !gtawards champions"),
	)
}

func (r *Reader) championsText(standing port.Standing) string {
	if len(standing.RecentChampions) == 0 {
		return "No Award Show Champions yet."
	}
	var monthly, yearly, allTime []string
	for _, champ := range standing.RecentChampions {
		entry := fmt.Sprintf("👑 %s · %s", literal(champ.PersonName), championPeriodLabel(champ.Kind, champ.Period))
		switch champ.Kind {
		case domain.AwardMonthly:
			monthly = append(monthly, entry)
		case domain.AwardYearly:
			yearly = append(yearly, entry)
		case domain.AwardAllTime:
			allTime = append(allTime, entry)
		}
	}
	blocks := []string{fmt.Sprintf("Award Show Champions (%d)", len(standing.RecentChampions))}
	if len(monthly) > 0 {
		blocks = append(blocks, lines(append([]string{"Monthly:"}, monthly...)...))
	}
	if len(yearly) > 0 {
		blocks = append(blocks, lines(append([]string{"Yearly:"}, yearly...)...))
	}
	if len(allTime) > 0 {
		blocks = append(blocks, lines(append([]string{"All-Time:"}, allTime...)...))
	}
	return sections(blocks...)
}
