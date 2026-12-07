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
	defaultLikeEmojis        = []string{"👍", "❤️"}
	defaultDislikeEmojis     = []string{"👎", "😢", "😠", "😡"}
	defaultAwardChoiceEmojis = []string{"1️⃣", "2️⃣"}
	unstyled                 = strings.NewReplacer("\U0001F3FB", "", "\U0001F3FC", "", "\U0001F3FD", "", "\U0001F3FE", "", "\U0001F3FF", "", "\uFE0E", "", "\uFE0F", "")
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

func DefaultAwardChoiceEmojis() []string {
	return slices.Clone(defaultAwardChoiceEmojis)
}

func (c Config) awardChoiceDisplay() (string, string) {
	emojis := c.AwardChoiceEmojis
	if len(emojis) < 2 {
		emojis = defaultAwardChoiceEmojis
	}
	return emojis[0], emojis[1]
}

func (c Config) awardChoiceEmojis() map[string]domain.FaceOffChoice {
	first, second := c.awardChoiceDisplay()
	configured := make(map[string]domain.FaceOffChoice, 2)
	if norm := NormalizeEmoji(first); norm != "" {
		configured[norm] = domain.ChoiceFirst
	}
	if norm := NormalizeEmoji(second); norm != "" {
		configured[norm] = domain.ChoiceSecond
	}
	return configured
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
	return b.sameReactions.Handle(ctx, cmd, present(b, key, nil, func(w wording, res command.CountSameCheckReactionsOutcome) []port.Reply {
		var replies []port.Reply
		for _, outcome := range res.Outcomes {
			if outcome.Status == domain.SamePending && !b.config.AnnounceReactionVotes {
				continue
			}
			member, _ := b.member(string(outcome.Member))
			check, _ := w.group.SameCheck(outcome.Check)
			check.Status = outcome.Status
			replies = append(replies, port.Reply{Text: w.sameAnswered(check, member, outcome.IgnoredNo)})
		}
		return append(replies, w.awardMergeReplies(res.Award)...)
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

func (b *Bot) faceOffReactionStates(byMember map[string][]string) map[domain.MemberID]domain.FaceOffReactionState {
	configured := b.config.awardChoiceEmojis()
	states := map[domain.MemberID]domain.FaceOffReactionState{}
	for sender, keys := range byMember {
		member, ok := b.member(sender)
		if !ok {
			continue
		}
		if state := faceOffReactionState(configured, keys); state != domain.ReactionNone {
			states[member.ID] = state
		}
	}
	return states
}

func (b *Bot) faceOffReactionChoices(byMember map[string][]string) map[domain.MemberID]domain.FaceOffChoice {
	configured := b.config.awardChoiceEmojis()
	choices := map[domain.MemberID]domain.FaceOffChoice{}
	for sender, keys := range byMember {
		member, ok := b.member(sender)
		if !ok {
			continue
		}
		if choice := faceOffReactionChoice(configured, keys); choice != domain.ChoiceNone {
			choices[member.ID] = choice
		}
	}
	return choices
}

func (b *Bot) CountFaceOffReactions(ctx context.Context, faceOff int, byMember map[string][]string) error {
	cmd := command.CountFaceOffReactions{FaceOff: domain.FaceOffNumber(faceOff), Reactions: b.faceOffReactionChoices(byMember), At: b.config.Now()}
	return b.runFaceOffReactions(ctx, faceOff, cmd)
}

func (b *Bot) CountFaceOffSourceReactions(ctx context.Context, faceOff int, bySource map[domain.FaceOffReactionSource]map[string][]string) error {
	sources := make(map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState, len(bySource))
	for source, byMember := range bySource {
		sources[source] = b.faceOffReactionStates(byMember)
	}
	cmd := command.CountFaceOffReactions{FaceOff: domain.FaceOffNumber(faceOff), Sources: sources, At: b.config.Now()}
	return b.runFaceOffReactions(ctx, faceOff, cmd)
}

func (b *Bot) runFaceOffReactions(ctx context.Context, faceOff int, cmd command.CountFaceOffReactions) error {
	key := eventKey(fmt.Sprintf("faceoff-reactions/%d", faceOff), cmd.At)
	return b.faceOffReactions.Handle(ctx, cmd, present(b, key, nil, func(w wording, outcomes []domain.FaceOffVoteOutcome) []port.Reply {
		if !b.config.AnnounceReactionVotes {
			return nil
		}
		return w.faceOffVoteReplies(outcomes)
	}))
}

func faceOffReactionState(configured map[string]domain.FaceOffChoice, keys []string) domain.FaceOffReactionState {
	found := domain.ReactionNone
	for _, key := range keys {
		choice := configured[NormalizeEmoji(key)]
		if choice == domain.ChoiceNone {
			continue
		}
		state := domain.ReactionFirst
		if choice == domain.ChoiceSecond {
			state = domain.ReactionSecond
		}
		if found != domain.ReactionNone && found != state {
			return domain.ReactionConflict
		}
		found = state
	}
	return found
}

func faceOffReactionChoice(configured map[string]domain.FaceOffChoice, keys []string) domain.FaceOffChoice {
	switch faceOffReactionState(configured, keys) {
	case domain.ReactionFirst:
		return domain.ChoiceFirst
	case domain.ReactionSecond:
		return domain.ChoiceSecond
	default:
		return domain.ChoiceNone
	}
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
