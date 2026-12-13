package chat

import (
	"context"
	"fmt"
	"strings"

	"gentalent/internal/nominations/app/command"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

func (b *Bot) afkTarget(from Member, msg Message, body, cmd string) (domain.MemberID, string) {
	body = strings.TrimSpace(body)
	if body == "" {
		return from.ID, ""
	}
	tagged, after, ok := b.tagged(body, msg.Mentions)
	if !ok && !strings.HasPrefix(body, "@") {
		tagged, after, ok = b.tagged("@"+body, msg.Mentions)
	}
	if !ok || after != "" {
		return "", fmt.Sprintf("Unknown Member. Use %s or %s @Name.", cmd, cmd)
	}
	return tagged, ""
}

func (b *Bot) markAFKCmd(ctx context.Context, from Member, msg Message, match []string) error {
	target, refused := b.afkTarget(from, msg, match[1], "!gtafk")
	if refused != "" {
		return b.say(ctx, msg, refused)
	}
	cmd := command.MarkAFK{MessageID: msg.ID, By: from.ID, Target: target, At: b.config.Now()}
	return b.markAFK.Handle(ctx, cmd, present(b, msg.ID, nil, func(w wording, outcome domain.AFKOutcome) []port.Reply {
		if !outcome.Changed {
			return []port.Reply{{Text: w.member(outcome.Target) + " is already AFK."}}
		}
		line := w.member(outcome.Target) + " is AFK."
		if from.ID != outcome.Target {
			line = fmt.Sprintf("%s marked %s AFK.", w.member(from.ID), w.member(outcome.Target))
		}
		if outcome.ClinchedFaceOff != 0 {
			if faceOff, ok := w.group.FaceOff(outcome.ClinchedFaceOff); ok {
				return []port.Reply{{Text: lines(line, fmt.Sprintf("Open face-off clinched (%d/%d votes in). Result in 1 minute.", len(faceOff.Votes), len(w.bot.config.Members)))}}
			}
		}
		return []port.Reply{{Text: line}}
	}))
}

func (b *Bot) markBackCmd(ctx context.Context, from Member, msg Message, match []string) error {
	target, refused := b.afkTarget(from, msg, match[1], "!gtback")
	if refused != "" {
		return b.say(ctx, msg, refused)
	}
	cmd := command.MarkBack{MessageID: msg.ID, By: from.ID, Target: target}
	return b.markBack.Handle(ctx, cmd, present(b, msg.ID, nil, func(w wording, outcome domain.AFKOutcome) []port.Reply {
		if !outcome.Changed {
			return []port.Reply{{Text: w.member(outcome.Target) + " is already active."}}
		}
		if from.ID == outcome.Target {
			return []port.Reply{{Text: w.member(outcome.Target) + " is back."}}
		}
		return []port.Reply{{Text: fmt.Sprintf("%s marked %s back.", w.member(from.ID), w.member(outcome.Target))}}
	}))
}
