package chat

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"gentalent/internal/nominations/app/command"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

var (
	defaultLikeEmojis    = []string{"👍", "❤️"}
	defaultDislikeEmojis = []string{"👎", "😢", "😠", "😡"}
	unstyled             = strings.NewReplacer("\U0001F3FB", "", "\U0001F3FC", "", "\U0001F3FD", "", "\U0001F3FE", "", "\U0001F3FF", "", "\uFE0E", "", "\uFE0F", "")
)

func NormalizeEmoji(key string) string {
	return unstyled.Replace(strings.TrimSpace(key))
}

func DefaultLikeEmojis() []string {
	return slices.Clone(defaultLikeEmojis)
}

func DefaultDislikeEmojis() []string {
	return slices.Clone(defaultDislikeEmojis)
}

func (c Config) reactionEmojis() map[string]domain.Vote {
	likes := c.LikeEmojis
	if likes == nil {
		likes = defaultLikeEmojis
	}
	dislikes := c.DislikeEmojis
	if dislikes == nil {
		dislikes = defaultDislikeEmojis
	}
	configured := make(map[string]domain.Vote, len(likes)+len(dislikes))
	for _, emoji := range likes {
		if norm := NormalizeEmoji(emoji); norm != "" {
			configured[norm] = domain.Yes
		}
	}
	for _, emoji := range dislikes {
		if norm := NormalizeEmoji(emoji); norm != "" {
			configured[norm] = domain.No
		}
	}
	return configured
}

func (b *Bot) CountReactions(ctx context.Context, nomination int, byMember map[string][]string) error {
	votes := b.memberVotes(byMember)
	at := b.config.Now()
	cmd := command.CountReactions{Nomination: domain.NominationNumber(nomination), Reactions: votes, At: at}
	key := eventKey(fmt.Sprintf("reactions/%d", nomination), at)
	return b.reactions.Handle(ctx, cmd, present(b, key, nil, func(w wording, outcomes []domain.VoteOutcome) []port.Reply {
		if !b.config.AnnounceReactionVotes {
			return nil
		}
		return w.voteReplies(outcomes)
	}))
}

func (b *Bot) CountNameFixReactions(ctx context.Context, fix int, byMember map[string][]string) error {
	votes := b.memberVotes(byMember)
	at := b.config.Now()
	cmd := command.CountNameFixReactions{Fix: domain.NameFixNumber(fix), Reactions: votes, At: at}
	key := eventKey(fmt.Sprintf("fix-reactions/%d", fix), at)
	return b.fixReactions.Handle(ctx, cmd, present(b, key, nil, func(w wording, outcomes []domain.NameFixReactionOutcome) []port.Reply {
		var replies []port.Reply
		for _, outcome := range outcomes {
			if outcome.Status == domain.NameFixPending && !b.config.AnnounceReactionVotes {
				continue
			}
			member, _ := b.member(string(outcome.Member))
			fix, _ := w.group.NameFix(outcome.Fix)
			fix.Status = outcome.Status
			replies = append(replies, port.Reply{Text: w.nameFixAnswered(fix, member)})
		}
		return replies
	}))
}

func (b *Bot) CountSameCheckReactions(ctx context.Context, check int, byMember map[string][]string) error {
	votes := b.memberVotes(byMember)
	at := b.config.Now()
	cmd := command.CountSameCheckReactions{Check: domain.SameCheckNumber(check), Reactions: votes, At: at}
	key := eventKey(fmt.Sprintf("same-reactions/%d", check), at)
	return b.sameReactions.Handle(ctx, cmd, present(b, key, nil, func(w wording, outcomes []domain.SameReactionOutcome) []port.Reply {
		var replies []port.Reply
		for _, outcome := range outcomes {
			if outcome.Status == domain.SamePending && !b.config.AnnounceReactionVotes {
				continue
			}
			member, _ := b.member(string(outcome.Member))
			check, _ := w.group.SameCheck(outcome.Check)
			check.Status = outcome.Status
			replies = append(replies, port.Reply{Text: w.sameAnswered(check, member, outcome.IgnoredNo)})
		}
		return replies
	}))
}

func (b *Bot) CountWhoReactions(ctx context.Context, search int, byMember map[string][]string) error {
	configured := b.config.reactionEmojis()
	signals := map[domain.MemberID]domain.ReactionSignal{}
	for sender, keys := range byMember {
		member, ok := b.member(sender)
		if !ok {
			continue
		}
		if signal := reactionSignal(configured, keys); signal.Vote != domain.NotVoted {
			signals[member.ID] = signal
		}
	}
	cmd := command.CountWhoReactions{Search: domain.WhoSearchNumber(search), Reactions: signals, At: b.config.Now()}
	return b.whoReactions.Handle(ctx, cmd)
}

func (b *Bot) NominateLikedWhoSearches(ctx context.Context, now time.Time) error {
	cmd := command.NominateLikedWhoSearches{At: now}
	return b.nominateWho.Handle(ctx, cmd, present(b, eventKey("who-like", now), nil, func(w wording, outcomes []domain.WhoNominationOutcome) []port.Reply {
		return w.whoNominationReplies(outcomes, now)
	}))
}

func (r *Reader) OpenAnnouncements(ctx context.Context) ([]int, error) {
	standing, err := r.standing.Handle(ctx)
	if err != nil {
		return nil, err
	}
	numbers := make([]int, len(standing.Open))
	for i, open := range standing.Open {
		numbers[i] = int(open.Number)
	}
	return numbers, nil
}

func (b *Bot) memberVotes(byMember map[string][]string) map[domain.MemberID]domain.Vote {
	configured := b.config.reactionEmojis()
	votes := map[domain.MemberID]domain.Vote{}
	for sender, keys := range byMember {
		member, ok := b.member(sender)
		if !ok {
			continue
		}
		if signal := reactionSignal(configured, keys); signal.Vote != domain.NotVoted {
			votes[member.ID] = signal.Vote
		}
	}
	return votes
}

func reactionSignal(configured map[string]domain.Vote, keys []string) domain.ReactionSignal {
	found := domain.NotVoted
	var likes []string
	for _, key := range keys {
		norm := NormalizeEmoji(key)
		vote := configured[norm]
		if vote == domain.NotVoted {
			continue
		}
		if found != domain.NotVoted && found != vote {
			return domain.ReactionSignal{}
		}
		found = vote
		if vote == domain.Yes && !slices.Contains(likes, norm) {
			likes = append(likes, norm)
		}
	}
	if found == domain.NotVoted {
		return domain.ReactionSignal{}
	}
	if found == domain.Yes {
		slices.Sort(likes)
		return domain.ReactionSignal{Vote: domain.Yes, Emoji: strings.Join(likes, "+")}
	}
	return domain.ReactionSignal{Vote: domain.No}
}
