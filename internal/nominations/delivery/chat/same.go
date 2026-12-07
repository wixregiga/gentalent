package chat

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gentalent/internal/nominations/app/command"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

const (
	sameUsage       = "Check if two nominees are the same person: !gtsame 12 34 or !gtsame First Name -> Second Name"
	sameAnswerUsage = "Answer a same check by number: !gtsameyes 1 or !gtsameno 1"
	sameReasonLimit = 200
)

var (
	sameSeparatorLead = regexp.MustCompile(`(?i)^(?:->|→|=|&|,|:|;|\.|\s+|(?:and|is)(?:\s+|$))+`)
	sameArrowSpace    = regexp.MustCompile(`\s*(?:->|→|=)\s*`)
	sameNumberPattern = regexp.MustCompile(`^#?(\d+)$`)
)

func (b *Bot) proposeSameCheck(ctx context.Context, from Member, msg Message, match []string) error {
	raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(msg.Text), "!"))
	raw = strings.TrimPrefix(raw, "!")
	if len(raw) >= 6 {
		raw = strings.TrimSpace(raw[6:])
	}
	known, err := b.names.Handle(ctx)
	if err != nil {
		return err
	}
	first, second, problem := parseSameTargets(names(known), raw, msg)
	if problem != "" {
		return b.say(ctx, msg, problem)
	}
	cmd := command.ProposeSameCheck{MessageID: msg.ID, By: from.ID, First: first, Second: second, At: b.config.Now()}
	return b.proposeSame.Handle(ctx, cmd, present(b, msg.ID, nil, func(w wording, res command.ProposeSameCheckOutcome) []port.Reply {
		check, _ := w.group.SameCheck(res.Check)
		tag := ""
		if check.Pending() {
			tag = fmt.Sprintf("same/%d", check.Number)
		}
		replies := []port.Reply{{Text: w.sameProposed(check), Tag: tag}}
		return append(replies, w.awardMergeReplies(res.Award)...)
	}))
}

func (b *Bot) answerSameCheck(ctx context.Context, from Member, msg Message, match []string) error {
	agrees := strings.EqualFold(match[1], "yes")
	body := strings.TrimSpace(match[2])
	var number domain.SameCheckNumber
	if body == "" {
		standing, err := b.standing.Handle(ctx)
		if err != nil {
			return err
		}
		switch len(standing.PendingSameChecks) {
		case 0:
			return b.say(ctx, msg, "No same check is waiting right now.")
		case 1:
			number = standing.PendingSameChecks[0]
		default:
			return b.say(ctx, msg, sameAnswerUsage)
		}
	} else {
		parsed := sameNumberPattern.FindStringSubmatch(body)
		if parsed == nil {
			return b.say(ctx, msg, sameAnswerUsage)
		}
		n, err := strconv.Atoi(parsed[1])
		if err != nil || n < 1 {
			return b.say(ctx, msg, sameAnswerUsage)
		}
		number = domain.SameCheckNumber(n)
	}
	cmd := command.AnswerSameCheck{MessageID: msg.ID, By: from.ID, Check: number, Agrees: agrees, At: b.config.Now()}
	return b.answerSame.Handle(ctx, cmd, present(b, msg.ID, nil, func(w wording, res command.AnswerSameCheckOutcome) []port.Reply {
		check, _ := w.group.SameCheck(res.Check)
		replies := []port.Reply{{Text: w.sameAnswered(check, from, res.IgnoredNo)}}
		return append(replies, w.awardMergeReplies(res.Award)...)
	}))
}

func (b *Bot) ClaimSameChecks(ctx context.Context) ([]SameCheck, error) {
	claimed, err := b.claimSame.Handle(ctx)
	if err != nil {
		return nil, err
	}
	checks := make([]SameCheck, len(claimed))
	for i, check := range claimed {
		checks[i] = SameCheck{
			Number: int(check.Number),
			First: SameCandidate{
				Name:      check.First.Name,
				Spellings: check.First.Spellings,
				Pitches:   check.First.Pitches,
			},
			Second: SameCandidate{
				Name:      check.Second.Name,
				Spellings: check.Second.Spellings,
				Pitches:   check.Second.Pitches,
			},
			Original:  int(check.Original),
			Duplicate: int(check.Duplicate),
			Dir:       filepath.Join(b.config.MediaDir, "same", strconv.Itoa(int(check.Number))),
		}
	}
	return checks, nil
}

func (b *Bot) ReceiveSame(ctx context.Context, result SameResult) error {
	number := domain.SameCheckNumber(result.Number)
	cmd := command.FinishSameCheck{
		Number:   number,
		Done:     result.Failure == "",
		Same:     result.Same,
		Reason:   inline(result.Reason, sameReasonLimit),
		Provider: result.Provider,
		At:       b.config.Now(),
	}
	return b.finishSame.Handle(ctx, cmd, present(b, fmt.Sprintf("same-result/%d", number), nil, func(w wording, res command.FinishSameCheckOutcome) []port.Reply {
		check, _ := w.group.SameCheck(res.Check)
		replies := []port.Reply{{Text: w.sameFinished(check)}}
		return append(replies, w.awardMergeReplies(res.Award)...)
	}))
}

func (b *Bot) abandonInterruptedSameChecks(ctx context.Context, now time.Time) error {
	return b.abandonSame.Handle(ctx, now, present(b, eventKey("same-abandoned", now), nil, func(w wording, abandoned []domain.SameCheck) []port.Reply {
		replies := make([]port.Reply, len(abandoned))
		for i, check := range abandoned {
			replies[i] = port.Reply{Text: fmt.Sprintf("The same person check for %s and %s was interrupted.", w.sameSide(check.Duplicate, check.DuplicateNomination), w.sameSide(check.Original, check.OriginalNomination))}
		}
		return replies
	}))
}

func (b *Bot) ExpireSameChecks(ctx context.Context, now time.Time) error {
	return b.expireSame.Handle(ctx, command.ExpireSameChecks{Now: now}, present(b, eventKey("same-lapse", now), nil, func(w wording, lapsed []domain.SameCheck) []port.Reply {
		replies := make([]port.Reply, 0, len(lapsed))
		for _, check := range lapsed {
			replies = append(replies, port.Reply{Text: fmt.Sprintf("Same person check #%d lapsed without enough agreement. %s and %s stay separate.", check.Number, w.sameSide(check.Duplicate, check.DuplicateNomination), w.sameSide(check.Original, check.OriginalNomination))})
		}
		return replies
	}))
}

func parseSameTargets(known names, body string, msg Message) (domain.Ref, domain.Ref, string) {
	normalized := strings.TrimSpace(sameArrowSpace.ReplaceAllString(body, " "))
	if normalized == "" {
		return domain.Ref{}, domain.Ref{}, sameUsage
	}
	firstRef, ok := known.named(normalized)
	if !ok {
		if near := known.unnamed(normalized); near.refused != "" {
			return domain.Ref{}, domain.Ref{}, near.refused
		}
		return domain.Ref{}, domain.Ref{}, sameUsage
	}
	if firstRef.refused != "" {
		return domain.Ref{}, domain.Ref{}, firstRef.refused
	}
	if len(firstRef.refs) != 1 {
		return domain.Ref{}, domain.Ref{}, sameUsage
	}
	rest := strings.TrimSpace(sameSeparatorLead.ReplaceAllString(firstRef.rest, ""))
	if rest == "" {
		replied, unknown := msg.replyReference()
		if !replied.Unnamed() {
			return firstRef.refs[0], replied, ""
		}
		if unknown {
			return domain.Ref{}, domain.Ref{}, "Which other Nomination? Name both, e.g. !gtsame 12 34."
		}
		return domain.Ref{}, domain.Ref{}, sameUsage
	}
	secondRef, ok := known.named(rest)
	if !ok {
		if near := known.unnamed(rest); near.refused != "" {
			return domain.Ref{}, domain.Ref{}, near.refused
		}
		return domain.Ref{}, domain.Ref{}, sameUsage
	}
	if secondRef.refused != "" {
		return domain.Ref{}, domain.Ref{}, secondRef.refused
	}
	if len(secondRef.refs) != 1 || strings.TrimSpace(secondRef.rest) != "" {
		return domain.Ref{}, domain.Ref{}, sameUsage
	}
	return firstRef.refs[0], secondRef.refs[0], ""
}

func (w wording) sameSide(person domain.PersonID, nom domain.NominationNumber) string {
	name := w.person(person)
	if name == "" {
		name = w.person(w.group.Canonical(person))
	}
	if nom != 0 {
		return fmt.Sprintf("%s (#%d)", name, nom)
	}
	return name
}

func (w wording) sameMergedLine(check domain.SameCheck) string {
	orig := w.sameSide(check.Original, check.OriginalNomination)
	dup := w.sameSide(check.Duplicate, check.DuplicateNomination)
	standing := "open"
	if latest, ok := w.latestOf(check.Original); ok && !latest.Open() {
		standing = string(latest.Status)
	}
	return fmt.Sprintf("Same person confirmed: %s merged into %s. Standing (%s) and history kept.", dup, orig, standing)
}

func (w wording) sameProposed(check domain.SameCheck) string {
	orig := w.sameSide(check.Original, check.OriginalNomination)
	dup := w.sameSide(check.Duplicate, check.DuplicateNomination)
	switch check.Status {
	case domain.SameMerged:
		return w.sameMergedLine(check)
	case domain.SameRequested:
		return fmt.Sprintf("Checking whether %s and %s are the same person.", dup, orig)
	}
	return sections(
		lines(
			fmt.Sprintf("Same person check #%d: merge %s into %s?", check.Number, dup, orig),
			fmt.Sprintf("%s proposed it. Needs %d of %d eligible Members.", w.member(check.Proposer), w.group.SameAgreementNeeded(check.Duplicate), w.group.SameEligibleMembers(check.Duplicate)),
		),
		lines(
			fmt.Sprintf("Agree: !gtsameyes %d · Stop: !gtsameno %d", check.Number, check.Number),
			fmt.Sprintf("It lapses in %s without enough agreement.", window(w.group.SamePersonWindow())),
		),
	)
}

func (w wording) sameAnswered(check domain.SameCheck, from Member, ignoredNo bool) string {
	orig := w.sameSide(check.Original, check.OriginalNomination)
	dup := w.sameSide(check.Duplicate, check.DuplicateNomination)
	switch check.Status {
	case domain.SameMerged:
		return w.sameMergedLine(check)
	case domain.SameWithdrawn:
		return fmt.Sprintf("Same person check #%d withdrawn. %s and %s stay separate.", check.Number, dup, orig)
	case domain.SameStopped:
		return fmt.Sprintf("Same person check #%d stopped. %s and %s stay separate.", check.Number, dup, orig)
	}
	if ignoredNo {
		return lines(
			fmt.Sprintf("Same person check #%d: %s's no does not stop the check. %d of %d eligible agree; it needs %d.", check.Number, w.member(from.ID), w.group.SameAgreed(check), w.group.SameEligibleMembers(check.Duplicate), w.group.SameAgreementNeeded(check.Duplicate)),
			fmt.Sprintf("Agree: !gtsameyes %d · Stop: !gtsameno %d", check.Number, check.Number),
		)
	}
	said := "agrees"
	if check.Answers[from.ID] == domain.No {
		said = "says no"
	}
	return lines(
		fmt.Sprintf("Same person check #%d (%s → %s): %s %s. %d of %d eligible agree; it needs %d.", check.Number, dup, orig, w.member(from.ID), said, w.group.SameAgreed(check), w.group.SameEligibleMembers(check.Duplicate), w.group.SameAgreementNeeded(check.Duplicate)),
		fmt.Sprintf("Agree: !gtsameyes %d · Stop: !gtsameno %d", check.Number, check.Number),
	)
}

func (w wording) sameFinished(check domain.SameCheck) string {
	orig := w.sameSide(check.Original, check.OriginalNomination)
	dup := w.sameSide(check.Duplicate, check.DuplicateNomination)
	switch check.Status {
	case domain.SameMerged:
		reason := ""
		if check.Reason != "" {
			reason = literal(check.Reason)
		}
		return lines(w.sameMergedLine(check), reason)
	case domain.SameNotSame:
		reason := ""
		if check.Reason != "" {
			reason = literal(check.Reason)
		}
		return lines(fmt.Sprintf("Not the same person: %s and %s stay separate.", dup, orig), reason)
	case domain.SameStopped:
		return fmt.Sprintf("Same person check #%d stopped: %s and %s were already resolved.", check.Number, dup, orig)
	}
	return fmt.Sprintf("I couldn't check whether %s and %s are the same person. Try again later.", dup, orig)
}

func (w wording) pendingSameCheck(number domain.SameCheckNumber) string {
	check, _ := w.group.SameCheck(number)
	orig := w.sameSide(check.Original, check.OriginalNomination)
	dup := w.sameSide(check.Duplicate, check.DuplicateNomination)
	if !check.Pending() {
		return fmt.Sprintf("A same person check is already running for %s and %s (#%d).", dup, orig, check.Number)
	}
	return lines(
		fmt.Sprintf("A same person check is already waiting for %s and %s (#%d).", dup, orig, check.Number),
		fmt.Sprintf("Agree: !gtsameyes %d · Stop: !gtsameno %d", check.Number, check.Number),
	)
}
