package chat

import (
	"context"
	"fmt"
	"os"
	"strings"

	"gentalent/internal/nominations/app/command"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

func (b *Bot) final(ctx context.Context, from Member, msg Message, match []string) ([]ParseNotice, error) {
	var (
		named        []domain.Ref
		notices      []ParseNotice
		multiClauses [][]domain.NominationNumber
	)
	if body := strings.TrimSpace(match[1]); body == "" {
		replied, unknown := msg.replyReference()
		if unknown {
			if refused, err := b.refuseUnnamed(ctx, msg, "!final"); refused || err != nil {
				return nil, err
			}
		}
		if !replied.Unnamed() {
			named = []domain.Ref{replied}
		}
	} else {
		known, err := b.names.Handle(ctx)
		if err != nil {
			return nil, err
		}
		reference := names(known).finalizing(body)
		switch {
		case reference.refused != "":
			return nil, b.say(ctx, msg, reference.refused)
		case len(reference.refs) == 0:
			return nil, nil
		}
		stepNotices, multi := clauseNotices("final", msg.ID, reference)
		notices = append(notices, stepNotices...)
		if len(multi) >= 2 {
			multiClauses = append(multiClauses, multi)
		}
		named = reference.refs
	}
	cmd := command.Finalize{MessageID: msg.ID, By: from.ID, Named: named, At: b.config.Now()}
	err := b.finalize.Handle(ctx, cmd, presentWithRefusal(b, msg.ID, nil, func(refusal domain.Refusal) {
		if notice, ok := secondaryRefusalNotice("final", msg.ID, multiClauses, refusal); ok {
			notices = append(notices, notice)
		}
	}, wording.verdicts))
	return notices, err
}

func (w wording) verdicts(finalized []domain.Nomination) []port.Reply {
	if len(finalized) == 0 {
		return nil
	}
	members := len(w.bot.config.Members)
	verdicts := make([]string, len(finalized))
	var strips []port.Reply
	for i, nomination := range finalized {
		if nomination.Status == domain.Certified {
			verdicts[i] = fmt.Sprintf("Congratulations %s! You are officially a Generational Talent!", w.name(nomination.Number))
		} else {
			line := fmt.Sprintf("Rejected: %s did not get a unanimous vote (%d/%d yes).", w.name(nomination.Number), nomination.Count(domain.Yes), members)
			if w.bot.config.Settings.AllowRenomination {
				if left := w.group.RenominationsRemaining(nomination.Person); left > 0 {
					line = lines(line, fmt.Sprintf("Renominate (%d left): !gtrenominate %s. Pitch", left, w.person(nomination.Person)))
				} else {
					line = lines(line, w.person(nomination.Person)+" can't be renominated again.")
				}
			}
			verdicts[i] = line
		}
		if strip := w.verdictStrip(nomination); strip != "" {
			strips = append(strips, port.Reply{Attachment: strip})
		}
	}
	return append([]port.Reply{{Text: lines(verdicts...)}}, strips...)
}

func (w wording) verdictStrip(nomination domain.Nomination) string {
	if w.bot.config.PhotoLayout != Individual || nomination.Photos != domain.PhotosFound || nomination.Strip == "" {
		return ""
	}
	if info, err := os.Stat(nomination.Strip); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return nomination.Strip
}
