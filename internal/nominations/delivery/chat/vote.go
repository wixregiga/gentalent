package chat

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"gentalent/internal/nominations/app/command"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

var (
	voteStartDouble = regexp.MustCompile(`(?i)(?:^|\s)!!(yes|y|no|n|clear|c)(?:$|[\s!.,;:\-\x{2014}\x{2013}])`)
	voteStartSingle = regexp.MustCompile(`(?i)(?:^|\s)!{1,2}(yes|y|no|n|clear|c)(?:$|[\s!.,;:\-\x{2014}\x{2013}])`)
	voteWords       = map[string]domain.Vote{"yes": domain.Yes, "y": domain.Yes, "no": domain.No, "n": domain.No, "clear": domain.NotVoted, "c": domain.NotVoted}
)

func (b *Bot) vote(ctx context.Context, from Member, msg Message, match []string) error {
	if !b.config.SingleBangVotes && len(match) > 1 && match[1] == "!" {
		return nil
	}
	text := strings.TrimSpace(msg.Text)
	known, err := b.names.Handle(ctx)
	if err != nil {
		return err
	}
	announced, unknown := msg.replyReference()
	pattern := voteStartDouble
	if b.config.SingleBangVotes {
		pattern = voteStartSingle
	}
	starts := pattern.FindAllStringSubmatchIndex(text, -1)
	var ballots []domain.Ballot
	for i, start := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		choice := voteWords[strings.ToLower(text[start[2]:start[3]])]
		named := names(known).voting(text[start[1]:end])
		if named.refused == "" && len(named.refs) == 0 && unknown {
			if refused, err := b.refuseUnnamed(ctx, msg, b.config.votePrefix()+"Y"); refused || err != nil {
				return err
			}
		}
		switch {
		case named.refused != "":
			return b.say(ctx, msg, named.refused)
		case len(named.refs) == 0:
			ballots = append(ballots, domain.Ballot{Nomination: announced, Vote: choice})
		}
		for _, ref := range named.refs {
			ballots = append(ballots, domain.Ballot{Nomination: ref, Vote: choice})
		}
	}
	cmd := command.CastVote{MessageID: msg.ID, By: from.ID, Ballots: ballots, At: b.config.Now()}
	return b.castVote.Handle(ctx, cmd, present(b, msg.ID, nil, func(w wording, outcomes []domain.VoteOutcome) []port.Reply {
		return w.voteReplies(outcomes)
	}))
}

func (w wording) voteReplies(outcomes []domain.VoteOutcome) []port.Reply {
	if len(outcomes) == 0 {
		return nil
	}
	parts := make([]string, len(outcomes))
	for i, outcome := range outcomes {
		parts[i] = w.voteText(outcome)
	}
	return []port.Reply{{Text: sections(parts...)}}
}

func (w wording) voteText(outcome domain.VoteOutcome) string {
	if outcome.ByCloseSpelling {
		return lines("I think you meant "+w.name(outcome.Number)+".", w.countedText(outcome))
	}
	return w.countedText(outcome)
}

func (w wording) countedText(outcome domain.VoteOutcome) string {
	nomination := w.nomination(outcome.Number)
	voter, name := w.member(outcome.Member), w.name(outcome.Number)
	cast := nomination.Votes[outcome.Member]
	switch {
	case outcome.Change == domain.VoteCleared:
		return lines(voter+" cleared their vote on "+name+".", w.votesIn(nomination))
	case outcome.Change == domain.VoteChanged:
		return lines(fmt.Sprintf("%s changed their vote to %s on %s.", voter, strings.ToUpper(string(cast)), name), w.votesIn(nomination))
	}
	headline := voter + " has voted for " + name + " to be a generational talent!"
	if cast == domain.No {
		headline = voter + " has voted against " + name + " being a generational talent."
	}
	if !outcome.Locks {
		return lines(headline, w.votesIn(nomination))
	}
	members := len(w.bot.config.Members)
	return lines(headline, fmt.Sprintf("%d/%d votes in. Result in 1 minute.", members, members),
		"Finish now: !final ("+w.member(nomination.Nominator)+")")
}
