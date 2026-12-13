package chat

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gentalent/internal/nominations/app/command"
	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type PhotoLayout string

const (
	Individual PhotoLayout = "individual"
	Stitched   PhotoLayout = "stitched"
)

type Member struct {
	ID   domain.MemberID
	Name string
}

type Config struct {
	Members               []Member
	Settings              domain.Settings
	PhotoLayout            PhotoLayout
	MediaDir               string
	AwardMediaDir          string
	AnnounceReactionVotes  bool
	SingleBangAI          bool
	SingleBangVotes       bool
	LikeEmojis             []string
	DislikeEmojis          []string
	AwardChoiceEmojis      []string
	AwardChampionMediaMode string
	Now                    func() time.Time
	RandSeed               func() int64
}

type Ports struct {
	Groups   port.GroupStore
	Outbox   port.Outbox
	Feedback port.FeedbackStore
	Gifs     port.GifBank
	Cards    port.AwardCardMaker
	ReadPorts
}

type Bot struct {
	*Reader
	cards                port.AwardCardMaker
	nominate             command.NominateHandler
	renominate           command.RenominateHandler
	castVote             command.CastVoteHandler
	finalize             command.FinalizeHandler
	due                  command.FinalizeDueHandler
	reactions            command.CountReactionsHandler
	shame                command.ShameHandler
	proposeFixes         command.ProposeNameFixesHandler
	answerFix            command.AnswerNameFixHandler
	fixReactions         command.CountNameFixReactionsHandler
	expireFixes          command.ExpireNameFixesHandler
	proposeSame          command.ProposeSameCheckHandler
	answerSame           command.AnswerSameCheckHandler
	sameReactions        command.CountSameCheckReactionsHandler
	claimSame            command.ClaimSameChecksHandler
	finishSame           command.FinishSameCheckHandler
	abandonSame          command.AbandonInterruptedSameChecksHandler
	expireSame           command.ExpireSameChecksHandler
	claim                command.ClaimPhotoSearchesHandler
	finish               command.FinishPhotoSearchHandler
	abandon              command.AbandonInterruptedSearchesHandler
	whoSearch            command.SearchWhoHandler
	claimWho             command.ClaimWhoSearchesHandler
	finishWho            command.FinishWhoSearchHandler
	abandonWho           command.AbandonInterruptedWhoSearchesHandler
	whoReactions         command.CountWhoReactionsHandler
	nominateWho          command.NominateLikedWhoSearchesHandler
	startAwardShow       command.StartAwardShowHandler
	autoStartAwardShow   command.AutoStartAwardShowHandler
	cancelAwardShow      command.CancelAwardShowHandler
	openDueFaceOff       command.OpenDueFaceOffHandler
	summonNextFaceOff    command.SummonNextFaceOffHandler
	castFaceOffVote      command.CastFaceOffVoteHandler
	faceOffReactions     command.CountFaceOffReactionsHandler
	closeDueFaceOff      command.CloseDueFaceOffHandler
	claimChampionMedia   command.ClaimChampionMediaHandler
	finishChampionMedia  command.FinishChampionMediaHandler
	abandonChampionMedia command.AbandonInterruptedChampionMediaHandler
	requestFaceOffCase   command.RequestFaceOffCaseHandler
	claimCases           command.ClaimCasesHandler
	finishCase           command.FinishCaseHandler
	abandonCases         command.AbandonInterruptedCasesHandler
	markAFK              command.MarkAFKHandler
	markBack             command.MarkBackHandler
	feedback             command.RecordFeedbackHandler
	answer               command.AnswerHandler
	relayed              command.MarkRelayedHandler
}

func NewBot(config Config, ports Ports) *Bot {
	return &Bot{
		Reader:               NewReader(config, ports.ReadPorts),
		cards:                ports.Cards,
		nominate:             command.NominateHandler{Groups: ports.Groups},
		renominate:           command.RenominateHandler{Groups: ports.Groups},
		castVote:             command.CastVoteHandler{Groups: ports.Groups},
		finalize:             command.FinalizeHandler{Groups: ports.Groups},
		due:                  command.FinalizeDueHandler{Groups: ports.Groups},
		reactions:            command.CountReactionsHandler{Groups: ports.Groups},
		shame:                command.ShameHandler{Groups: ports.Groups, Gifs: ports.Gifs},
		proposeFixes:         command.ProposeNameFixesHandler{Groups: ports.Groups},
		answerFix:            command.AnswerNameFixHandler{Groups: ports.Groups},
		fixReactions:         command.CountNameFixReactionsHandler{Groups: ports.Groups},
		expireFixes:          command.ExpireNameFixesHandler{Groups: ports.Groups},
		proposeSame:          command.ProposeSameCheckHandler{Groups: ports.Groups},
		answerSame:           command.AnswerSameCheckHandler{Groups: ports.Groups},
		sameReactions:        command.CountSameCheckReactionsHandler{Groups: ports.Groups},
		claimSame:            command.ClaimSameChecksHandler{Groups: ports.Groups},
		finishSame:           command.FinishSameCheckHandler{Groups: ports.Groups},
		abandonSame:          command.AbandonInterruptedSameChecksHandler{Groups: ports.Groups},
		expireSame:           command.ExpireSameChecksHandler{Groups: ports.Groups},
		claim:                command.ClaimPhotoSearchesHandler{Groups: ports.Groups},
		finish:               command.FinishPhotoSearchHandler{Groups: ports.Groups},
		abandon:              command.AbandonInterruptedSearchesHandler{Groups: ports.Groups},
		whoSearch:            command.SearchWhoHandler{Groups: ports.Groups},
		claimWho:             command.ClaimWhoSearchesHandler{Groups: ports.Groups},
		finishWho:            command.FinishWhoSearchHandler{Groups: ports.Groups},
		abandonWho:           command.AbandonInterruptedWhoSearchesHandler{Groups: ports.Groups},
		whoReactions:         command.CountWhoReactionsHandler{Groups: ports.Groups},
		nominateWho:          command.NominateLikedWhoSearchesHandler{Groups: ports.Groups},
		startAwardShow:       command.StartAwardShowHandler{Groups: ports.Groups},
		autoStartAwardShow:   command.AutoStartAwardShowHandler{Groups: ports.Groups},
		cancelAwardShow:      command.CancelAwardShowHandler{Groups: ports.Groups},
		openDueFaceOff:       command.OpenDueFaceOffHandler{Groups: ports.Groups},
		summonNextFaceOff:    command.SummonNextFaceOffHandler{Groups: ports.Groups},
		castFaceOffVote:      command.CastFaceOffVoteHandler{Groups: ports.Groups},
		faceOffReactions:     command.CountFaceOffReactionsHandler{Groups: ports.Groups},
		closeDueFaceOff:      command.CloseDueFaceOffHandler{Groups: ports.Groups},
		claimChampionMedia:   command.ClaimChampionMediaHandler{Groups: ports.Groups, Pending: ports.Standing},
		finishChampionMedia:  command.FinishChampionMediaHandler{Groups: ports.Groups},
		abandonChampionMedia: command.AbandonInterruptedChampionMediaHandler{Groups: ports.Groups},
		requestFaceOffCase:   command.RequestFaceOffCaseHandler{Groups: ports.Groups},
		claimCases:           command.ClaimCasesHandler{Groups: ports.Groups, Pending: ports.Standing},
		finishCase:           command.FinishCaseHandler{Groups: ports.Groups},
		abandonCases:         command.AbandonInterruptedCasesHandler{Groups: ports.Groups},
		markAFK:              command.MarkAFKHandler{Groups: ports.Groups},
		markBack:             command.MarkBackHandler{Groups: ports.Groups},
		feedback:             command.RecordFeedbackHandler{Feedback: ports.Feedback},
		answer:               command.AnswerHandler{Outbox: ports.Outbox},
		relayed:              command.MarkRelayedHandler{Outbox: ports.Outbox},
	}
}

type route struct {
	pattern     *regexp.Regexp
	checkAwards bool
	run         func(b *Bot, ctx context.Context, from Member, msg Message, match []string) ([]ParseNotice, error)
}

func plainRoute(fn func(b *Bot, ctx context.Context, from Member, msg Message, match []string) error) func(b *Bot, ctx context.Context, from Member, msg Message, match []string) ([]ParseNotice, error) {
	return func(b *Bot, ctx context.Context, from Member, msg Message, match []string) ([]ParseNotice, error) {
		return nil, fn(b, ctx, from, msg, match)
	}
}

var routes = []route{
	{pattern: regexp.MustCompile(`(?i)^!{1,2}gthelp\s*$`), run: plainRoute((*Bot).help)},
	{pattern: regexp.MustCompile(`(?i)^!{1,2}gtstatus\s*$`), checkAwards: true, run: plainRoute((*Bot).status)},
	{pattern: regexp.MustCompile(`(?is)^!{1,2}gtlist(?:\s+(.*))?$`), checkAwards: true, run: plainRoute((*Bot).list)},
	{pattern: regexp.MustCompile(`(?is)^!gtshame(?:\s+(.*))?$`), run: plainRoute((*Bot).shameOver)},
	{pattern: regexp.MustCompile(`(?is)^!gt(feedback|suggest)(?:\s+(.*))?$`), run: plainRoute((*Bot).recordFeedback)},
	{pattern: regexp.MustCompile(`(?is)^!gtafk(?:\s+(.*))?$`), checkAwards: true, run: plainRoute((*Bot).markAFKCmd)},
	{pattern: regexp.MustCompile(`(?is)^!gtback(?:\s+(.*))?$`), checkAwards: true, run: plainRoute((*Bot).markBackCmd)},
	{pattern: regexp.MustCompile(`(?is)^!{1,2}gtrenominate(?:\s.*)?$`), run: plainRoute((*Bot).renominateAll)},
	{pattern: regexp.MustCompile(`(?is)^!{1,2}gtfix(yes|no)(?:\s+(.*))?$`), run: plainRoute((*Bot).answerNameFix)},
	{pattern: regexp.MustCompile(`(?is)^!{1,2}gtfix(?:\s.*)?$`), run: plainRoute((*Bot).proposeNameFixes)},
	{pattern: regexp.MustCompile(`(?is)^!{1,2}gtsame(yes|no)(?:\s+(.*))?$`), run: plainRoute((*Bot).answerSameCheck)},
	{pattern: regexp.MustCompile(`(?is)^!{1,2}gtsame(?:\s.*)?$`), run: plainRoute((*Bot).proposeSameCheck)},
	{pattern: regexp.MustCompile(`(?is)^(!{1,2})gtwho(?:\s+(.*))?$`), run: plainRoute((*Bot).searchWho)},
	{pattern: regexp.MustCompile(`(?is)^(!{1,2})gtawards(?:\s+(.*))?$`), run: plainRoute((*Bot).awardShow)},
	{pattern: regexp.MustCompile(`(?is)^!{1,2}gt(?:\s+(.*))?$`), run: plainRoute((*Bot).nominateAll)},
	{pattern: regexp.MustCompile(`(?is)^(!{1,2})(?:yes|y|no|n|clear|c)(?:$|[\s!.,;:\-\x{2014}\x{2013}].*)$`), run: (*Bot).vote},
	{pattern: regexp.MustCompile(`(?is)^(!{1,2})(0|1|2)(?:\s|$)`), run: plainRoute((*Bot).faceOffVote)},
	{pattern: regexp.MustCompile(`(?is)^!final(?:\s+(.*))?$`), run: (*Bot).final},
}

func (b *Bot) Handle(ctx context.Context, msg Message) ([]ParseNotice, error) {
	now := b.config.Now()
	if err := b.FinalizeDue(ctx, now); err != nil {
		return nil, err
	}
	if err := b.ExpireNameFixes(ctx, now); err != nil {
		return nil, err
	}
	if err := b.ExpireSameChecks(ctx, now); err != nil {
		return nil, err
	}
	if err := b.NominateLikedWhoSearches(ctx, now); err != nil {
		return nil, err
	}
	from, ok := b.member(msg.Sender)
	text := strings.TrimSpace(msg.Text)
	if !ok || text == "" {
		return nil, nil
	}
	for _, r := range routes {
		if match := r.pattern.FindStringSubmatch(text); match != nil {
			if r.checkAwards {
				if err := b.advanceDueFaceOffsFor(ctx, msg, now); err != nil {
					return nil, fmt.Errorf("handle message %s: %w", msg.ID, err)
				}
			}
			notices, err := r.run(b, ctx, from, msg, match)
			if err != nil {
				return notices, fmt.Errorf("handle message %s: %w", msg.ID, err)
			}
			return notices, nil
		}
	}
	return nil, nil
}

func (b *Bot) FinalizeDue(ctx context.Context, now time.Time) error {
	return b.due.Handle(ctx, command.FinalizeDue{Now: now}, present(b, eventKey("verdict", now), nil, wording.verdicts))
}

func (b *Bot) MarkRelayed(ctx context.Context, keys []string) error {
	return b.relayed.Handle(ctx, keys)
}

func (b *Bot) say(ctx context.Context, msg Message, texts ...string) error {
	replies := make([]port.Reply, 0, len(texts))
	for _, text := range texts {
		replies = append(replies, port.Reply{Text: text})
	}
	return b.answer.Handle(ctx, msg.ID, keyed(msg.ID, replies))
}
