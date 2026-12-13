package chat

import (
	"context"
	"fmt"

	"gentalent/internal/nominations/domain"
)

func (c Config) votePrefix() string {
	if c.SingleBangVotes {
		return "!"
	}
	return "!!"
}

func (c Config) nominateUsage() string {
	if c.SingleBangAI {
		return "Nominate: !gt Name. Pitch"
	}
	return "Nominate: !gt Name. Pitch  \nWith photos: !!gt Name. Pitch"
}

func (c Config) whoCommand() string {
	if c.SingleBangAI {
		return "!gtwho"
	}
	return "!!gtwho"
}

func (c Config) awardCaseCommand() string {
	if c.SingleBangAI {
		return "!gtawards case"
	}
	return "!!gtawards case"
}

func awardCaseHelp(c Config) string {
	if !c.Settings.AllowFaceOffCase {
		return ""
	}
	return "Make the case on an open face-off: " + c.awardCaseCommand()
}

func (r *Reader) openFaceOffMoreLine() string {
	if r.config.Settings.AllowFaceOffCase {
		return fmt.Sprintf("More: %s · !gtawards champions · !gtawards cancel", r.config.awardCaseCommand())
	}
	return "More: !gtawards champions · !gtawards cancel"
}

func (c Config) voteHelpKeys() string {
	v := c.votePrefix()
	return fmt.Sprintf("Vote: %sY yes · %sN no · %sC clear", v, v, v)
}

func (b *Bot) help(ctx context.Context, from Member, msg Message, match []string) error {
	members := len(b.config.Members)
	rule := "Any NO denies forever."
	renominate, fix, same, who := "", "", "", ""
	if b.config.Settings.WhoSearchDailyLimit > 0 {
		who = "Who is that? " + b.config.whoCommand() + " a description of them"
	}
	if b.config.Settings.AllowNameFixes {
		fix = "Fix a misspelled name: !gtfix 12 Ada Lovelace · agree !gtfixyes 12 · stop !gtfixno 12"
	}
	if b.config.Settings.SamePersonMode == domain.SameModeAI {
		same = "Check if two nominees are the same person: !gtsame 12 34"
	} else if b.config.Settings.SamePersonMode == domain.SameModeVote {
		same = "Check if two nominees are the same person: !gtsame 12 34 · agree !gtsameyes 1 · stop !gtsameno 1"
	}
	if b.config.Settings.AllowRenomination {
		rule = "Any NO rejects."
		times := "1 time"
		if b.config.Settings.RenominationLimit != 1 {
			times = fmt.Sprintf("%d times", b.config.Settings.RenominationLimit)
		}
		renominate = fmt.Sprintf("Renominate the rejected (up to %s): !gtrenominate Name. Pitch", times)
	}
	v := b.config.votePrefix()
	return b.say(ctx, msg, sections(
		lines(
			"How GenTalent works",
			fmt.Sprintf("%d/%d YES certifies. %s", members, members, rule),
			"Change or clear your vote until the last vote is in.",
			"Then the result posts in 1 minute, or the nominator sends !final.",
		),
		lines(
			b.config.nominateUsage(),
			b.config.voteHelpKeys(),
			fmt.Sprintf("Name a Nomination by number or name: %sY 12 · %sN 12-14 · %sY Ada Lovelace", v, v, v),
			renominate,
			fix,
			same,
			"Finish early: !final (nominator) · !final 12",
			"Status: !gtstatus",
			"Lists: !gtlist · !gtlist losers",
			"Award shows: !gtawards · !gtawards next · !gtawards champions",
			awardCaseHelp(b.config),
			fmt.Sprintf("Face-off vote: %s1 first · %s2 second · %s0 clear", v, v, v),
			who,
			"Step away: !gtafk · back !gtback",
			"Shame: reply to a message with !gtshame reason, or !gtshame @Name reason",
			"Ideas for the bot: !gtfeedback your idea",
		),
	))
}
