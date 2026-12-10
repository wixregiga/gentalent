package domain

import (
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

type AwardShowNumber int

type FaceOffNumber int

type AwardShowKind string

const (
	AwardMonthly AwardShowKind = "monthly"
	AwardYearly  AwardShowKind = "yearly"
	AwardAllTime AwardShowKind = "all_time"
)

type AwardShowStatus string

const (
	AwardShowActive    AwardShowStatus = "active"
	AwardShowCompleted AwardShowStatus = "completed"
	AwardShowCancelled AwardShowStatus = "cancelled"
)

type ChampionMediaStatus string

const (
	ChampionMediaNone      ChampionMediaStatus = ""
	ChampionMediaRequested ChampionMediaStatus = "requested"
	ChampionMediaCreating  ChampionMediaStatus = "creating"
	ChampionMediaReady     ChampionMediaStatus = "ready"
	ChampionMediaFailed    ChampionMediaStatus = "failed"
)

type FaceOffStatus string

const (
	FaceOffWaiting   FaceOffStatus = "waiting"
	FaceOffOpen      FaceOffStatus = "open"
	FaceOffDecided   FaceOffStatus = "decided"
	FaceOffCancelled FaceOffStatus = "cancelled"
)

type FaceOffChoice string

const (
	ChoiceNone   FaceOffChoice = ""
	ChoiceFirst  FaceOffChoice = "first"
	ChoiceSecond FaceOffChoice = "second"
)

type FaceOffReactionSource string

const (
	ReactionOnText FaceOffReactionSource = "text"
	ReactionOnCard FaceOffReactionSource = "card"
)

type FaceOffReactionState string

const (
	ReactionNone     FaceOffReactionState = ""
	ReactionFirst    FaceOffReactionState = "first"
	ReactionSecond   FaceOffReactionState = "second"
	ReactionConflict FaceOffReactionState = "conflict"
)

type VoteSource string

const (
	VoteByText     VoteSource = "text"
	VoteByReaction VoteSource = "reaction"
)

type FaceOffDecision string

const (
	DecisionVotes    FaceOffDecision = "votes"
	DecisionCreator  FaceOffDecision = "creator"
	DecisionCoinFlip FaceOffDecision = "coin_flip"
	DecisionMerged   FaceOffDecision = "merged"
)

const FaceOffMinimumGap = time.Hour

const pacingStream uint64 = 0x9e3779b97f4a7c15

type AwardShow struct {
	Number                AwardShowNumber
	Kind                  AwardShowKind
	Period                string
	Status                AwardShowStatus
	StartedBy             MemberID
	StartedAt             time.Time
	EndedAt               time.Time
	Pacing                AwardShowPacing
	PacingDeadline        time.Time
	Entrants              []PersonID
	Champion              PersonID
	ChampionMedia         ChampionMediaStatus
	ChampionMediaPath     string
	ChampionMediaProvider string
}

type FaceOff struct {
	Number      FaceOffNumber
	Show        AwardShowNumber
	Round       int
	Slot        int
	First       PersonID
	Second      PersonID
	FirstFrom   FaceOffNumber
	SecondFrom  FaceOffNumber
	Status      FaceOffStatus
	ScheduledAt time.Time
	OpenedAt    time.Time
	AllVotedAt  time.Time
	DecidedAt   time.Time
	Votes           map[MemberID]FaceOffChoice
	VoteSources     map[MemberID]VoteSource
	Reactions       map[MemberID]FaceOffChoice
	ReactionSources map[FaceOffReactionSource]map[MemberID]FaceOffReactionState
	Winner          PersonID
	DecidedBy       FaceOffDecision
	Case            CaseNumber
}

type AwardShowStartOutcome struct {
	Show   AwardShowNumber
	Opened FaceOffNumber
}

type FaceOffVoteOutcome struct {
	Show     AwardShowNumber
	FaceOff  FaceOffNumber
	Member   MemberID
	Change   VoteChange
	AllVoted bool
}

type FaceOffCloseOutcome struct {
	Show          AwardShowNumber
	Closed        FaceOffNumber
	Winner        PersonID
	NextOpened    FaceOffNumber
	NextScheduled FaceOffNumber
	Completed     bool
}

type AwardMergeEffects struct {
	Show      AwardShowNumber
	Decided   []FaceOffNumber
	Opened    FaceOffNumber
	Completed bool
	Cancelled bool
}

type AwardPlacement struct {
	Person PersonID
	Rank   string
}

type InvalidAwardShowPeriod struct {
	Kind   AwardShowKind
	Period string
}

func (e InvalidAwardShowPeriod) Error() string {
	return fmt.Sprintf("%q is not a %s award show period", e.Period, e.Kind)
}

type InvalidFaceOffChoice struct {
	Value FaceOffChoice
}

func (e InvalidFaceOffChoice) Error() string {
	return fmt.Sprintf("unknown face-off choice %q", e.Value)
}

func (s AwardShow) Active() bool {
	return s.Status == AwardShowActive
}

func (s AwardShow) clone() AwardShow {
	s.Entrants = slices.Clone(s.Entrants)
	return s
}

func (f FaceOff) Ready() bool {
	return f.First != "" && f.Second != ""
}

func (f FaceOff) Undecided() bool {
	return f.Status == FaceOffWaiting || f.Status == FaceOffOpen
}

func (f FaceOff) Count(choice FaceOffChoice) int {
	count := 0
	for _, given := range f.Votes {
		if given == choice {
			count++
		}
	}
	return count
}

func (f FaceOff) PersonFor(choice FaceOffChoice) PersonID {
	switch choice {
	case ChoiceFirst:
		return f.First
	case ChoiceSecond:
		return f.Second
	}
	return ""
}

func cloneReactionSources(sources map[FaceOffReactionSource]map[MemberID]FaceOffReactionState) map[FaceOffReactionSource]map[MemberID]FaceOffReactionState {
	if sources == nil {
		return nil
	}
	cloned := make(map[FaceOffReactionSource]map[MemberID]FaceOffReactionState, len(sources))
	for source, byMember := range sources {
		cloned[source] = maps.Clone(byMember)
	}
	return cloned
}

func (f FaceOff) clone() FaceOff {
	f.Votes = maps.Clone(f.Votes)
	f.VoteSources = maps.Clone(f.VoteSources)
	f.Reactions = maps.Clone(f.Reactions)
	f.ReactionSources = cloneReactionSources(f.ReactionSources)
	return f
}

func cloneAwardShows(shows []AwardShow) []AwardShow {
	copies := make([]AwardShow, len(shows))
	for i, show := range shows {
		copies[i] = show.clone()
	}
	return copies
}

func cloneFaceOffs(faceOffs []FaceOff) []FaceOff {
	copies := make([]FaceOff, len(faceOffs))
	for i, faceOff := range faceOffs {
		copies[i] = faceOff.clone()
	}
	return copies
}

func validChoice(choice FaceOffChoice) bool {
	return choice == ChoiceNone || choice == ChoiceFirst || choice == ChoiceSecond
}

func newPacing(seed int64) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(seed), uint64(seed)^pacingStream))
}

func (g *Group) AwardShows() []AwardShow {
	return cloneAwardShows(g.awardShows)
}

func (g *Group) AwardShow(number AwardShowNumber) (AwardShow, bool) {
	if i, ok := g.awardShowIndex(number); ok {
		return g.awardShows[i].clone(), true
	}
	return AwardShow{}, false
}

func (g *Group) ActiveAwardShow() (AwardShow, bool) {
	if i, ok := g.activeAwardShowIndex(); ok {
		return g.awardShows[i].clone(), true
	}
	return AwardShow{}, false
}

func (g *Group) FaceOffs() []FaceOff {
	return cloneFaceOffs(g.faceOffs)
}

func (g *Group) FaceOff(number FaceOffNumber) (FaceOff, bool) {
	if i, ok := g.faceOffIndex(number); ok {
		return g.faceOffs[i].clone(), true
	}
	return FaceOff{}, false
}

func (g *Group) FaceOffsOf(show AwardShowNumber) []FaceOff {
	var faceOffs []FaceOff
	for _, faceOff := range g.faceOffs {
		if faceOff.Show == show {
			faceOffs = append(faceOffs, faceOff.clone())
		}
	}
	return faceOffs
}

func (g *Group) OpenFaceOff() (FaceOff, bool) {
	s, ok := g.activeAwardShowIndex()
	if !ok {
		return FaceOff{}, false
	}
	if i, ok := g.openFaceOffIndex(g.awardShows[s].Number); ok {
		return g.faceOffs[i].clone(), true
	}
	return FaceOff{}, false
}

func (g *Group) WaitingFaceOff() (FaceOff, bool) {
	s, ok := g.activeAwardShowIndex()
	if !ok {
		return FaceOff{}, false
	}
	if i, ok := g.readyFaceOffIndex(g.awardShows[s].Number); ok {
		return g.faceOffs[i].clone(), true
	}
	return FaceOff{}, false
}

func (g *Group) FaceOffWindow() time.Duration {
	return g.settings.FaceOffWindow
}

func (g *Group) Creator() MemberID {
	return g.settings.Creator
}

func (g *Group) Timezone() *time.Location {
	return g.settings.Timezone
}

func (g *Group) FaceOffDeadline(faceOff FaceOff) time.Time {
	deadline := faceOff.OpenedAt.Add(g.settings.FaceOffWindow)
	if !faceOff.AllVotedAt.IsZero() {
		if early := faceOff.AllVotedAt.Add(ResultDelay); early.Before(deadline) {
			return early
		}
	}
	return deadline
}

func (g *Group) StartAwardShow(by MemberID, kind AwardShowKind, period string, at time.Time, seed int64) (AwardShowStartOutcome, error) {
	next := g.clone()
	if by != "" {
		if err := next.requireMember(by); err != nil {
			return AwardShowStartOutcome{}, err
		}
	}
	if err := next.AssertOnDemandAwardShowStartedOnlyByCreator(by); err != nil {
		return AwardShowStartOutcome{}, err
	}
	if _, err := parseAwardPeriod(kind, period); err != nil {
		return AwardShowStartOutcome{}, err
	}
	if s, ok := next.activeAwardShowIndex(); ok {
		active := next.awardShows[s]
		return AwardShowStartOutcome{}, Refusal{Rule: OneActiveAwardShowPerGroup, AwardShow: active.Number, Period: active.Period}
	}
	if done, ok := next.completedAwardShowFor(kind, period); ok {
		return AwardShowStartOutcome{}, Refusal{Rule: OneCompletedAwardShowPerPeriod, AwardShow: done.Number, Period: period}
	}
	entrants := next.awardShowPool(kind, period)
	if err := next.AssertAwardShowEntersOnlyCertifiedPersons(kind, period, entrants); err != nil {
		return AwardShowStartOutcome{}, err
	}
	if err := next.AssertYearlyAwardShowEntersMonthlyChampions(kind, period, entrants); err != nil {
		return AwardShowStartOutcome{}, err
	}
	if err := next.AssertAwardShowNeedsAtLeastTwoEntrants(entrants); err != nil {
		return AwardShowStartOutcome{}, err
	}
	pacing := newPacing(seed)
	pacing.Shuffle(len(entrants), func(i, j int) { entrants[i], entrants[j] = entrants[j], entrants[i] })
	show := AwardShow{
		Number:         next.nextAwardShowNumber(),
		Kind:           kind,
		Period:         period,
		Status:         AwardShowActive,
		StartedBy:      by,
		StartedAt:      at,
		Pacing:         next.settings.AwardShowPacing,
		PacingDeadline: at.Add(next.settings.AwardShowPacingSpan),
		Entrants:       entrants,
	}
	next.awardShows = append(next.awardShows, show)
	next.faceOffs = append(next.faceOffs, bracket(show.Number, entrants, next.nextFaceOffNumber())...)
	var opened FaceOffNumber
	if i, ok := next.readyFaceOffIndex(show.Number); ok {
		if by != "" || show.Pacing == AwardPacingImmediate {
			next.openFaceOffAt(i, at)
			opened = next.faceOffs[i].Number
		} else {
			next.faceOffs[i].ScheduledAt = next.pacedAt(show, at, next.remainingFaceOffs(show.Number), pacing)
		}
	}
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return AwardShowStartOutcome{}, err
	}
	*g = *next
	return AwardShowStartOutcome{Show: show.Number, Opened: opened}, nil
}

func (g *Group) CancelAwardShow(by MemberID, at time.Time) (AwardShow, error) {
	next := g.clone()
	if err := next.requireMember(by); err != nil {
		return AwardShow{}, err
	}
	if err := next.AssertAwardShowCancelledOnlyByCreator(by); err != nil {
		return AwardShow{}, err
	}
	s, ok := next.activeAwardShowIndex()
	if !ok {
		return AwardShow{}, Refusal{Rule: NoActiveAwardShow}
	}
	show := &next.awardShows[s]
	show.Status = AwardShowCancelled
	show.EndedAt = at
	for i := range next.faceOffs {
		if faceOff := &next.faceOffs[i]; faceOff.Show == show.Number && faceOff.Undecided() {
			faceOff.Status = FaceOffCancelled
		}
	}
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return AwardShow{}, err
	}
	*g = *next
	return next.awardShows[s].clone(), nil
}

func (g *Group) OpenDueFaceOff(now time.Time) (AwardShow, FaceOff, bool, error) {
	next := g.clone()
	s, ok := next.activeAwardShowIndex()
	if !ok {
		return AwardShow{}, FaceOff{}, false, nil
	}
	number := next.awardShows[s].Number
	if _, open := next.openFaceOffIndex(number); open {
		return AwardShow{}, FaceOff{}, false, nil
	}
	i, ok := next.readyFaceOffIndex(number)
	if !ok || next.AssertScheduledFaceOffOpensWhenDue(next.faceOffs[i], now) != nil {
		return AwardShow{}, FaceOff{}, false, nil
	}
	next.openFaceOffAt(i, now)
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return AwardShow{}, FaceOff{}, false, err
	}
	*g = *next
	return next.awardShows[s].clone(), next.faceOffs[i].clone(), true, nil
}

func (g *Group) SummonNextFaceOff(by MemberID, at time.Time) (AwardShow, FaceOff, error) {
	next := g.clone()
	if err := next.requireMember(by); err != nil {
		return AwardShow{}, FaceOff{}, err
	}
	s, ok := next.activeAwardShowIndex()
	if !ok {
		return AwardShow{}, FaceOff{}, Refusal{Rule: NoActiveAwardShow}
	}
	number := next.awardShows[s].Number
	if open, ok := next.openFaceOffIndex(number); ok {
		return AwardShow{}, FaceOff{}, Refusal{Rule: OneOpenFaceOffPerAwardShow, AwardShow: number, FaceOff: next.faceOffs[open].Number}
	}
	i, ok := next.readyFaceOffIndex(number)
	if !ok {
		if next.remainingFaceOffs(number) > 0 {
			return AwardShow{}, FaceOff{}, Refusal{Rule: AwardShowNotReady, AwardShow: number}
		}
		return AwardShow{}, FaceOff{}, Refusal{Rule: NoWaitingFaceOff, AwardShow: number}
	}
	next.openFaceOffAt(i, at)
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return AwardShow{}, FaceOff{}, err
	}
	*g = *next
	return next.awardShows[s].clone(), next.faceOffs[i].clone(), nil
}

func (g *Group) CastFaceOffVote(by MemberID, target FaceOffNumber, choice FaceOffChoice, at time.Time) (FaceOffVoteOutcome, error) {
	next := g.clone()
	if err := next.requireMember(by); err != nil {
		return FaceOffVoteOutcome{}, err
	}
	if !validChoice(choice) {
		return FaceOffVoteOutcome{}, InvalidFaceOffChoice{Value: choice}
	}
	s, ok := next.activeAwardShowIndex()
	if !ok {
		return FaceOffVoteOutcome{}, Refusal{Rule: NoActiveAwardShow}
	}
	i, ok := next.openFaceOffIndex(next.awardShows[s].Number)
	if !ok {
		return FaceOffVoteOutcome{}, Refusal{Rule: NoOpenFaceOff, AwardShow: next.awardShows[s].Number}
	}
	open := next.faceOffs[i]
	if target != 0 && open.Number != target {
		return FaceOffVoteOutcome{}, Refusal{Rule: NoOpenFaceOff, AwardShow: open.Show, FaceOff: target}
	}
	if !at.IsZero() && at.Before(open.OpenedAt) {
		return FaceOffVoteOutcome{}, Refusal{Rule: NoOpenFaceOff, AwardShow: open.Show, FaceOff: open.Number}
	}
	if err := next.AssertFaceOffVotesChangeUntilClose(open, at); err != nil {
		return FaceOffVoteOutcome{}, err
	}
	outcome := next.faceOffVote(i, by, choice, VoteByText, at)
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return FaceOffVoteOutcome{}, err
	}
	*g = *next
	return outcome, nil
}

func cleanFaceOffChoices(choices map[MemberID]FaceOffChoice) map[MemberID]FaceOffChoice {
	cleaned := map[MemberID]FaceOffChoice{}
	for member, choice := range choices {
		if validChoice(choice) && choice != ChoiceNone {
			cleaned[member] = choice
		}
	}
	return cleaned
}

func validReactionState(state FaceOffReactionState) bool {
	return state == ReactionFirst || state == ReactionSecond || state == ReactionConflict
}

func cleanFaceOffReactionStates(states map[MemberID]FaceOffReactionState) map[MemberID]FaceOffReactionState {
	cleaned := map[MemberID]FaceOffReactionState{}
	for member, state := range states {
		if validReactionState(state) {
			cleaned[member] = state
		}
	}
	return cleaned
}

func reactionStatesFromChoices(choices map[MemberID]FaceOffChoice) map[MemberID]FaceOffReactionState {
	states := map[MemberID]FaceOffReactionState{}
	for member, choice := range choices {
		switch choice {
		case ChoiceFirst:
			states[member] = ReactionFirst
		case ChoiceSecond:
			states[member] = ReactionSecond
		}
	}
	return states
}

func CombinedFaceOffReactions(sources map[FaceOffReactionSource]map[MemberID]FaceOffReactionState) map[MemberID]FaceOffChoice {
	combined := map[MemberID]FaceOffChoice{}
	conflicts := map[MemberID]bool{}
	for _, byMember := range sources {
		for member, state := range byMember {
			if !validReactionState(state) || conflicts[member] {
				continue
			}
			if state == ReactionConflict {
				delete(combined, member)
				conflicts[member] = true
				continue
			}
			choice := ChoiceFirst
			if state == ReactionSecond {
				choice = ChoiceSecond
			}
			if prev, exists := combined[member]; exists && prev != choice {
				delete(combined, member)
				conflicts[member] = true
				continue
			}
			combined[member] = choice
		}
	}
	return combined
}

func (g *Group) CountFaceOffReactions(number FaceOffNumber, reactions map[MemberID]FaceOffChoice, at time.Time) ([]FaceOffVoteOutcome, error) {
	next := g.clone()
	i, ok := next.faceOffIndex(number)
	if !ok || next.faceOffs[i].Status != FaceOffOpen {
		return nil, nil
	}
	cleaned := cleanFaceOffChoices(reactions)
	sources := map[FaceOffReactionSource]map[MemberID]FaceOffReactionState{}
	if len(cleaned) > 0 {
		sources[ReactionOnText] = reactionStatesFromChoices(cleaned)
	}
	next.faceOffs[i].ReactionSources = sources
	var outcomes []FaceOffVoteOutcome
	for _, member := range next.members {
		faceOff := &next.faceOffs[i]
		before, after := faceOff.Reactions[member.ID], cleaned[member.ID]
		if !validChoice(after) {
			after = ChoiceNone
		}
		if before == after {
			continue
		}
		record(&faceOff.Reactions, member.ID, after)
		if after == ChoiceNone && next.AssertRemovedFaceOffReactionClearsOnlyItsVote(*faceOff, member.ID, before) != nil {
			continue
		}
		if faceOff.Votes[member.ID] == after {
			continue
		}
		outcomes = append(outcomes, next.faceOffVote(i, member.ID, after, VoteByReaction, at))
	}
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return nil, err
	}
	*g = *next
	return outcomes, nil
}

func (g *Group) CountFaceOffSourceReactions(number FaceOffNumber, observed map[FaceOffReactionSource]map[MemberID]FaceOffReactionState, at time.Time) ([]FaceOffVoteOutcome, error) {
	next := g.clone()
	i, ok := next.faceOffIndex(number)
	if !ok || next.faceOffs[i].Status != FaceOffOpen {
		return nil, nil
	}
	faceOff := &next.faceOffs[i]
	if faceOff.ReactionSources == nil {
		faceOff.ReactionSources = map[FaceOffReactionSource]map[MemberID]FaceOffReactionState{}
		if len(faceOff.Reactions) > 0 {
			if seeded := reactionStatesFromChoices(cleanFaceOffChoices(faceOff.Reactions)); len(seeded) > 0 {
				faceOff.ReactionSources[ReactionOnText] = seeded
			}
		}
	}
	for source, byMember := range observed {
		if source != ReactionOnText && source != ReactionOnCard {
			continue
		}
		cleaned := cleanFaceOffReactionStates(byMember)
		if len(cleaned) == 0 {
			delete(faceOff.ReactionSources, source)
			continue
		}
		faceOff.ReactionSources[source] = cleaned
	}
	combined := CombinedFaceOffReactions(faceOff.ReactionSources)
	var outcomes []FaceOffVoteOutcome
	for _, member := range next.members {
		faceOff := &next.faceOffs[i]
		before, after := faceOff.Reactions[member.ID], combined[member.ID]
		if !validChoice(after) {
			after = ChoiceNone
		}
		if before == after {
			continue
		}
		record(&faceOff.Reactions, member.ID, after)
		if after == ChoiceNone && next.AssertRemovedFaceOffReactionClearsOnlyItsVote(*faceOff, member.ID, before) != nil {
			continue
		}
		if faceOff.Votes[member.ID] == after {
			continue
		}
		outcomes = append(outcomes, next.faceOffVote(i, member.ID, after, VoteByReaction, at))
	}
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return nil, err
	}
	*g = *next
	return outcomes, nil
}

func (g *Group) CloseDueFaceOff(now time.Time, seed int64) (FaceOffCloseOutcome, bool, error) {
	next := g.clone()
	s, ok := next.activeAwardShowIndex()
	if !ok {
		return FaceOffCloseOutcome{}, false, nil
	}
	i, ok := next.openFaceOffIndex(next.awardShows[s].Number)
	if !ok || next.AssertFaceOffClosedWhenDue(next.faceOffs[i], now) != nil {
		return FaceOffCloseOutcome{}, false, nil
	}
	pacing := newPacing(seed)
	winner, decision := next.faceOffVerdict(next.faceOffs[i], pacing)
	next.decideFaceOff(i, winner, decision, now)
	next.settleVacantFaceOffs(s, now)
	completed := next.awardShows[s].Status == AwardShowCompleted
	closed := next.faceOffs[i].clone()
	if err := next.AssertFaceOffDecidedByMajority(closed); err != nil {
		return FaceOffCloseOutcome{}, false, err
	}
	if err := next.AssertCreatorVoteBreaksFaceOffTie(closed); err != nil {
		return FaceOffCloseOutcome{}, false, err
	}
	opened, scheduled := next.proceed(s, now, pacing)
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return FaceOffCloseOutcome{}, false, err
	}
	*g = *next
	return FaceOffCloseOutcome{
		Show:          closed.Show,
		Closed:        closed.Number,
		Winner:        closed.Winner,
		NextOpened:    opened,
		NextScheduled: scheduled,
		Completed:     completed,
	}, true, nil
}

func (g *Group) ClaimChampionMedia() ([]AwardShow, error) {
	next := g.clone()
	var claimed []AwardShow
	for i := range next.awardShows {
		show := &next.awardShows[i]
		if show.Status != AwardShowCompleted || next.AssertChampionMediaCreatedAtMostOncePerAwardShow(*show) != nil {
			continue
		}
		show.ChampionMedia = ChampionMediaCreating
		claimed = append(claimed, show.clone())
	}
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return nil, err
	}
	*g = *next
	return claimed, nil
}

func (g *Group) AttachChampionMedia(number AwardShowNumber, path, provider string) (AwardShow, error) {
	next, s, err := g.creatingChampionMedia(number)
	if err != nil {
		return AwardShow{}, err
	}
	show := &next.awardShows[s]
	show.ChampionMedia = ChampionMediaReady
	show.ChampionMediaPath = path
	show.ChampionMediaProvider = provider
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return AwardShow{}, err
	}
	*g = *next
	return show.clone(), nil
}

func (g *Group) FailChampionMedia(number AwardShowNumber) (AwardShow, error) {
	next, s, err := g.creatingChampionMedia(number)
	if err != nil {
		return AwardShow{}, err
	}
	show := &next.awardShows[s]
	show.ChampionMedia = ChampionMediaFailed
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return AwardShow{}, err
	}
	*g = *next
	return show.clone(), nil
}

func (g *Group) AbandonInterruptedChampionMedia() ([]AwardShow, error) {
	next := g.clone()
	var abandoned []AwardShow
	for i := range next.awardShows {
		if show := &next.awardShows[i]; show.ChampionMedia == ChampionMediaCreating {
			show.ChampionMedia = ChampionMediaFailed
			abandoned = append(abandoned, show.clone())
		}
	}
	if err := errors.Join(
		next.EnsureGroupHasAtLeastTwoMembers(),
		next.EnsureNominationLimitNotLessThanOne(),
		next.EnsureOneOpenNominationPerPerson(),
		next.EnsureCertifiedByUnanimousYes(),
		next.EnsureOnePendingNameFixPerPerson(),
		next.EnsureNameFixAgreementPercentageWithinRange(),
		next.EnsureNameFixWindowAtLeastOneHour(),
		next.EnsureOneActiveSameCheckPerPair(),
		next.EnsureSamePersonAgreementPercentageWithinRange(),
		next.EnsureSamePersonWindowAtLeastOneHour(),
		next.EnsureWhoNominateDelayNotNegative(),
		next.EnsureOneActiveAwardShowPerGroup(),
		next.EnsureOneOpenFaceOffPerAwardShow(),
		next.EnsureOneCompletedAwardShowPerPeriod(),
		next.EnsureFaceOffWindowAtLeastOneHour(),
		next.EnsureRenominationLimitWithinRange(),
	); err != nil {
		return nil, err
	}
	*g = *next
	return abandoned, nil
}

func (g *Group) AwardShowPlacements(number AwardShowNumber) []AwardPlacement {
	s, ok := g.awardShowIndex(number)
	if !ok {
		return nil
	}
	show := g.awardShows[s]
	var decided []FaceOff
	rounds := 0
	for _, faceOff := range g.faceOffs {
		if faceOff.Show != number {
			continue
		}
		rounds = max(rounds, faceOff.Round)
		if faceOff.Status == FaceOffDecided && faceOff.DecidedBy != DecisionMerged {
			decided = append(decided, faceOff)
		}
	}
	slices.SortStableFunc(decided, func(a, b FaceOff) int {
		if a.Round != b.Round {
			return b.Round - a.Round
		}
		return int(a.Number - b.Number)
	})
	placed := map[PersonID]bool{}
	var placements []AwardPlacement
	if show.Champion != "" {
		champion := g.canonical(show.Champion)
		placed[champion] = true
		placements = append(placements, AwardPlacement{Person: champion, Rank: "Champion"})
	}
	for _, faceOff := range decided {
		loser := faceOff.First
		if faceOff.Winner == faceOff.First {
			loser = faceOff.Second
		}
		loser = g.canonical(loser)
		if placed[loser] {
			continue
		}
		placed[loser] = true
		placements = append(placements, AwardPlacement{Person: loser, Rank: placementRank(rounds, faceOff.Round)})
	}
	return placements
}

func placementRank(rounds, round int) string {
	switch rounds - round {
	case 0:
		return "Runner-up"
	case 1:
		return "Semifinalist"
	case 2:
		return "Quarterfinalist"
	}
	return fmt.Sprintf("Round of %d", 1<<(rounds-round+1))
}

func (g *Group) BestPhotoOf(person PersonID) string {
	person = g.canonical(person)
	for i := len(g.nominations) - 1; i >= 0; i-- {
		if n := g.nominations[i]; n.Person == person && n.MergedInto == "" && n.Strip != "" {
			return n.Strip
		}
	}
	for i := len(g.nominations) - 1; i >= 0; i-- {
		if n := g.nominations[i]; n.Strip != "" && g.canonical(n.Person) == person {
			return n.Strip
		}
	}
	return ""
}

func (g *Group) NextDueAutoAwardShow(now time.Time) (AwardShowKind, string, bool) {
	if _, active := g.activeAwardShowIndex(); active {
		return "", "", false
	}
	local := now.In(g.settings.Timezone)
	lastYear, lastMonth := monthBefore(local.Year(), int(local.Month()))
	fromYear, fromMonth := lastYear, lastMonth
	fromAnnual := local.Year() - 1
	if earliest, ok := g.earliestAwardShowStart(); ok {
		started := earliest.In(g.settings.Timezone)
		fromYear, fromMonth = monthBefore(started.Year(), int(started.Month()))
		fromAnnual = min(fromAnnual, started.Year()-1)
	}
	if g.settings.AwardShowAutoMonthly {
		for year, month := fromYear, fromMonth; year < lastYear || (year == lastYear && month <= lastMonth); year, month = monthAfter(year, month) {
			period := monthlyPeriod(year, month)
			if !g.awardPeriodSettled(AwardMonthly, period) && len(g.awardShowPool(AwardMonthly, period)) >= 2 {
				return AwardMonthly, period, true
			}
		}
	}
	if g.settings.AwardShowAutoYearly {
		for year := fromAnnual; year <= local.Year()-1; year++ {
			period := fmt.Sprintf("%04d", year)
			if !g.awardPeriodSettled(AwardYearly, period) && len(g.awardShowPool(AwardYearly, period)) >= 2 {
				return AwardYearly, period, true
			}
		}
	}
	return "", "", false
}

func (g *Group) earliestAwardShowStart() (time.Time, bool) {
	var earliest time.Time
	for _, show := range g.awardShows {
		if show.StartedAt.IsZero() {
			continue
		}
		if earliest.IsZero() || show.StartedAt.Before(earliest) {
			earliest = show.StartedAt
		}
	}
	return earliest, !earliest.IsZero()
}

func (g *Group) EnsureOneActiveAwardShowPerGroup() error {
	var first AwardShowNumber
	for _, show := range g.awardShows {
		if !show.Active() {
			continue
		}
		if first != 0 {
			return Refusal{Rule: OneActiveAwardShowPerGroup, AwardShow: first}
		}
		first = show.Number
	}
	return nil
}

func (g *Group) EnsureOneOpenFaceOffPerAwardShow() error {
	open := map[AwardShowNumber]FaceOffNumber{}
	for _, faceOff := range g.faceOffs {
		if faceOff.Status != FaceOffOpen {
			continue
		}
		if first, twice := open[faceOff.Show]; twice {
			return Refusal{Rule: OneOpenFaceOffPerAwardShow, AwardShow: faceOff.Show, FaceOff: first}
		}
		open[faceOff.Show] = faceOff.Number
	}
	return nil
}

func (g *Group) EnsureOneCompletedAwardShowPerPeriod() error {
	type period struct {
		kind   AwardShowKind
		period string
	}
	completed := map[period]AwardShowNumber{}
	for _, show := range g.awardShows {
		if show.Status != AwardShowCompleted || show.Kind == AwardAllTime {
			continue
		}
		key := period{show.Kind, show.Period}
		if first, twice := completed[key]; twice {
			return Refusal{Rule: OneCompletedAwardShowPerPeriod, AwardShow: first, Period: show.Period}
		}
		completed[key] = show.Number
	}
	return nil
}

func (g *Group) EnsureFaceOffWindowAtLeastOneHour() error {
	if g.settings.FaceOffWindow < time.Hour {
		return FaceOffWindowBelowAnHour{Value: g.settings.FaceOffWindow}
	}
	return nil
}

func (g *Group) AssertAwardShowNeedsAtLeastTwoEntrants(entrants []PersonID) error {
	distinct := map[PersonID]bool{}
	for _, entrant := range entrants {
		distinct[g.canonical(entrant)] = true
	}
	if len(distinct) < 2 {
		return Refusal{Rule: AwardShowNeedsAtLeastTwoEntrants, Limit: 2, Room: len(distinct)}
	}
	return nil
}

func (g *Group) AssertAwardShowEntersOnlyCertifiedPersons(kind AwardShowKind, period string, entrants []PersonID) error {
	within, err := parseAwardPeriod(kind, period)
	if err != nil {
		return err
	}
	for _, entrant := range entrants {
		if !g.certifiedNow(entrant) || (kind == AwardMonthly && !g.certifiedWithin(entrant, within)) {
			return Refusal{Rule: AwardShowEntersOnlyCertifiedPersons, Ref: Ref{Person: entrant}, Period: period}
		}
	}
	return nil
}

func (g *Group) AssertYearlyAwardShowEntersMonthlyChampions(kind AwardShowKind, period string, entrants []PersonID) error {
	if kind != AwardYearly {
		return nil
	}
	champions := g.monthlyChampionsOf(period)
	for _, entrant := range entrants {
		if !slices.Contains(champions, entrant) {
			return Refusal{Rule: YearlyAwardShowEntersMonthlyChampions, Ref: Ref{Person: entrant}, Period: period}
		}
	}
	return nil
}

func (g *Group) AssertOnDemandAwardShowStartedOnlyByCreator(by MemberID) error {
	if by != "" && (g.settings.Creator == "" || by != g.settings.Creator) {
		return Refusal{Rule: OnDemandAwardShowStartedOnlyByCreator}
	}
	return nil
}

func (g *Group) AssertAwardShowCancelledOnlyByCreator(by MemberID) error {
	if g.settings.Creator == "" || by != g.settings.Creator {
		return Refusal{Rule: AwardShowCancelledOnlyByCreator}
	}
	return nil
}

func (g *Group) AssertScheduledFaceOffOpensWhenDue(faceOff FaceOff, now time.Time) error {
	if now.Before(faceOff.ScheduledAt) {
		return Refusal{Rule: ScheduledFaceOffOpensWhenDue, AwardShow: faceOff.Show, FaceOff: faceOff.Number, Next: faceOff.ScheduledAt}
	}
	return nil
}

func (g *Group) AssertFaceOffVotesChangeUntilClose(faceOff FaceOff, at time.Time) error {
	if faceOff.Status != FaceOffOpen || g.AssertFaceOffClosedWhenDue(faceOff, at) == nil {
		return Refusal{Rule: FaceOffVotesChangeUntilClose, AwardShow: faceOff.Show, FaceOff: faceOff.Number}
	}
	return nil
}

func (g *Group) AssertRemovedFaceOffReactionClearsOnlyItsVote(faceOff FaceOff, member MemberID, removed FaceOffChoice) error {
	if faceOff.VoteSources[member] != VoteByReaction || faceOff.Votes[member] != removed {
		return Refusal{Rule: RemovedFaceOffReactionClearsOnlyItsVote, AwardShow: faceOff.Show, FaceOff: faceOff.Number}
	}
	return nil
}

func (g *Group) AssertFaceOffClosedWhenDue(faceOff FaceOff, now time.Time) error {
	allVoted := !faceOff.AllVotedAt.IsZero() && now.Sub(faceOff.AllVotedAt) >= ResultDelay
	expired := !now.Before(faceOff.OpenedAt.Add(g.settings.FaceOffWindow))
	if faceOff.Status != FaceOffOpen || (!allVoted && !expired) {
		return Refusal{Rule: FaceOffClosedWhenDue, AwardShow: faceOff.Show, FaceOff: faceOff.Number, Next: g.FaceOffDeadline(faceOff)}
	}
	return nil
}

func (g *Group) AssertFaceOffDecidedByMajority(faceOff FaceOff) error {
	first, second := faceOff.Count(ChoiceFirst), faceOff.Count(ChoiceSecond)
	if (first > second && faceOff.Winner != faceOff.First) || (second > first && faceOff.Winner != faceOff.Second) {
		return Refusal{Rule: FaceOffDecidedByMajority, AwardShow: faceOff.Show, FaceOff: faceOff.Number}
	}
	return nil
}

func (g *Group) AssertCreatorVoteBreaksFaceOffTie(faceOff FaceOff) error {
	if g.settings.AwardShowTiebreak != TiebreakCreator || faceOff.Count(ChoiceFirst) != faceOff.Count(ChoiceSecond) {
		return nil
	}
	if chosen := faceOff.PersonFor(faceOff.Votes[g.settings.Creator]); chosen != "" && faceOff.Winner != chosen {
		return Refusal{Rule: CreatorVoteBreaksFaceOffTie, AwardShow: faceOff.Show, FaceOff: faceOff.Number}
	}
	return nil
}

func (g *Group) AssertChampionMediaCreatedAtMostOncePerAwardShow(show AwardShow) error {
	if show.ChampionMedia != ChampionMediaRequested {
		return Refusal{Rule: ChampionMediaCreatedAtMostOncePerAwardShow, AwardShow: show.Number}
	}
	return nil
}

func bracket(show AwardShowNumber, entrants []PersonID, first FaceOffNumber) []FaceOff {
	type seat struct {
		person PersonID
		from   FaceOffNumber
	}
	size := 1
	for size < len(entrants) {
		size *= 2
	}
	half := size / 2
	byes := size - len(entrants)
	spread := make([]int, 0, half)
	for pair := 0; pair < half; pair += 2 {
		spread = append(spread, pair)
	}
	for pair := 1; pair < half; pair += 2 {
		spread = append(spread, pair)
	}
	bye := make([]bool, half)
	for _, pair := range spread[:byes] {
		bye[pair] = true
	}
	seats := make([]seat, size)
	seated := 0
	for pair := range half {
		seats[2*pair] = seat{person: entrants[seated]}
		seated++
		if !bye[pair] {
			seats[2*pair+1] = seat{person: entrants[seated]}
			seated++
		}
	}
	var faceOffs []FaceOff
	number := first
	for round := 1; len(seats) > 1; round++ {
		advancing := make([]seat, len(seats)/2)
		for slot := range advancing {
			a, b := seats[2*slot], seats[2*slot+1]
			if b == (seat{}) {
				advancing[slot] = a
				continue
			}
			faceOffs = append(faceOffs, FaceOff{
				Number:      number,
				Show:        show,
				Round:       round,
				Slot:        slot,
				First:       a.person,
				Second:      b.person,
				FirstFrom:   a.from,
				SecondFrom:  b.from,
				Status:      FaceOffWaiting,
				Votes:           map[MemberID]FaceOffChoice{},
				VoteSources:     map[MemberID]VoteSource{},
				Reactions:       map[MemberID]FaceOffChoice{},
				ReactionSources: map[FaceOffReactionSource]map[MemberID]FaceOffReactionState{},
			})
			advancing[slot] = seat{from: number}
			number++
		}
		seats = advancing
	}
	return faceOffs
}

type awardPeriod struct {
	year  int
	month int
}

func parseAwardPeriod(kind AwardShowKind, period string) (awardPeriod, error) {
	invalid := InvalidAwardShowPeriod{Kind: kind, Period: period}
	switch kind {
	case AwardMonthly:
		if len(period) != 7 || period[4] != '-' {
			return awardPeriod{}, invalid
		}
		year, yearOK := calendarDigits(period[:4])
		month, monthOK := calendarDigits(period[5:])
		if !yearOK || !monthOK || year < 1 || month < 1 || month > 12 {
			return awardPeriod{}, invalid
		}
		return awardPeriod{year: year, month: month}, nil
	case AwardYearly:
		year, ok := calendarDigits(period)
		if len(period) != 4 || !ok || year < 1 {
			return awardPeriod{}, invalid
		}
		return awardPeriod{year: year}, nil
	case AwardAllTime:
		if period == "" {
			return awardPeriod{}, nil
		}
	}
	return awardPeriod{}, invalid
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

func (p awardPeriod) contains(at time.Time, zone *time.Location) bool {
	if p.year == 0 {
		return true
	}
	local := at.In(zone)
	return local.Year() == p.year && (p.month == 0 || int(local.Month()) == p.month)
}

func monthlyPeriod(year, month int) string {
	return fmt.Sprintf("%04d-%02d", year, month)
}

func monthBefore(year, month int) (int, int) {
	if month == 1 {
		return year - 1, 12
	}
	return year, month - 1
}

func monthAfter(year, month int) (int, int) {
	if month == 12 {
		return year + 1, 1
	}
	return year, month + 1
}

func (g *Group) awardShowPool(kind AwardShowKind, period string) []PersonID {
	if kind == AwardYearly {
		return g.monthlyChampionsOf(period)
	}
	within, err := parseAwardPeriod(kind, period)
	if err != nil {
		return nil
	}
	var pool []PersonID
	seen := map[PersonID]bool{}
	for _, nomination := range g.nominations {
		if nomination.Status != Certified {
			continue
		}
		if kind == AwardMonthly && !within.contains(nomination.FinalizedAt, g.settings.Timezone) {
			continue
		}
		person := g.canonical(nomination.Person)
		if seen[person] {
			continue
		}
		seen[person] = true
		if g.certifiedNow(person) {
			pool = append(pool, person)
		}
	}
	return pool
}

func (g *Group) monthlyChampionsOf(year string) []PersonID {
	var champions []PersonID
	for _, show := range g.awardShows {
		if show.Kind != AwardMonthly || show.Status != AwardShowCompleted || !strings.HasPrefix(show.Period, year+"-") {
			continue
		}
		champion := g.canonical(show.Champion)
		if champion != "" && !slices.Contains(champions, champion) && g.certifiedNow(champion) {
			champions = append(champions, champion)
		}
	}
	return champions
}

func (g *Group) certifiedNow(person PersonID) bool {
	if person == "" || g.canonical(person) != person {
		return false
	}
	if status, ok := g.finalizedStanding(person); ok {
		return status == Certified
	}
	for i := len(g.nominations) - 1; i >= 0; i-- {
		nomination := g.nominations[i]
		if (nomination.Status == Certified || nomination.Status == Rejected) && g.canonical(nomination.Person) == person {
			return nomination.Status == Certified
		}
	}
	return false
}

func (g *Group) certifiedWithin(person PersonID, within awardPeriod) bool {
	for _, nomination := range g.nominations {
		if nomination.Status == Certified && within.contains(nomination.FinalizedAt, g.settings.Timezone) &&
			g.canonical(nomination.Person) == person {
			return true
		}
	}
	return false
}

func (g *Group) completedAwardShowFor(kind AwardShowKind, period string) (AwardShow, bool) {
	if kind == AwardAllTime {
		return AwardShow{}, false
	}
	for _, show := range g.awardShows {
		if show.Kind == kind && show.Period == period && show.Status == AwardShowCompleted {
			return show, true
		}
	}
	return AwardShow{}, false
}

func (g *Group) awardPeriodSettled(kind AwardShowKind, period string) bool {
	return slices.ContainsFunc(g.awardShows, func(show AwardShow) bool {
		return show.Kind == kind && show.Period == period && show.Status != AwardShowActive
	})
}

func (g *Group) faceOffVerdict(faceOff FaceOff, pacing *rand.Rand) (PersonID, FaceOffDecision) {
	first, second := faceOff.Count(ChoiceFirst), faceOff.Count(ChoiceSecond)
	switch {
	case first > second:
		return faceOff.First, DecisionVotes
	case second > first:
		return faceOff.Second, DecisionVotes
	}
	if g.settings.AwardShowTiebreak == TiebreakCreator {
		if chosen := faceOff.PersonFor(faceOff.Votes[g.settings.Creator]); chosen != "" {
			return chosen, DecisionCreator
		}
	}
	if pacing.IntN(2) == 0 {
		return faceOff.First, DecisionCoinFlip
	}
	return faceOff.Second, DecisionCoinFlip
}

func (g *Group) faceOffVote(i int, member MemberID, choice FaceOffChoice, source VoteSource, at time.Time) FaceOffVoteOutcome {
	faceOff := &g.faceOffs[i]
	outcome := FaceOffVoteOutcome{Show: faceOff.Show, FaceOff: faceOff.Number, Member: member}
	before := faceOff.Votes[member]
	if choice == ChoiceNone {
		source = ""
	}
	record(&faceOff.VoteSources, member, source)
	if before != choice {
		outcome.Change = VoteRecorded
		switch {
		case choice == ChoiceNone:
			outcome.Change = VoteCleared
		case before != ChoiceNone:
			outcome.Change = VoteChanged
		}
		record(&faceOff.Votes, member, choice)
		if len(faceOff.Votes) < len(g.members) {
			faceOff.AllVotedAt = time.Time{}
		} else if faceOff.AllVotedAt.IsZero() {
			faceOff.AllVotedAt = at
		}
	}
	outcome.AllVoted = !faceOff.AllVotedAt.IsZero()
	return outcome
}

func (g *Group) decideFaceOff(i int, winner PersonID, decision FaceOffDecision, at time.Time) {
	decided := &g.faceOffs[i]
	decided.Status = FaceOffDecided
	decided.Winner = winner
	decided.DecidedBy = decision
	decided.DecidedAt = at
	for k := range g.faceOffs {
		feeder := &g.faceOffs[k]
		if feeder.Show != decided.Show {
			continue
		}
		switch decided.Number {
		case feeder.FirstFrom:
			feeder.First = winner
			return
		case feeder.SecondFrom:
			feeder.Second = winner
			return
		}
	}
	s, _ := g.awardShowIndex(decided.Show)
	show := &g.awardShows[s]
	show.Status = AwardShowCompleted
	show.Champion = winner
	show.EndedAt = at
	show.ChampionMedia = ChampionMediaRequested
}

func (g *Group) proceed(s int, at time.Time, pacing *rand.Rand) (FaceOffNumber, FaceOffNumber) {
	show := g.awardShows[s]
	if !show.Active() {
		return 0, 0
	}
	if _, open := g.openFaceOffIndex(show.Number); open {
		return 0, 0
	}
	i, ok := g.readyFaceOffIndex(show.Number)
	if !ok {
		return 0, 0
	}
	if show.Pacing == AwardPacingImmediate {
		g.openFaceOffAt(i, at)
		return g.faceOffs[i].Number, 0
	}
	if !g.faceOffs[i].ScheduledAt.IsZero() {
		return 0, 0
	}
	g.faceOffs[i].ScheduledAt = g.pacedAt(show, at, g.remainingFaceOffs(show.Number), pacing)
	return 0, g.faceOffs[i].Number
}

func (g *Group) pacedAt(show AwardShow, from time.Time, remaining int, pacing *rand.Rand) time.Time {
	remaining = max(remaining, 1)
	budget := show.PacingDeadline.Sub(from) - time.Duration(remaining)*g.settings.FaceOffWindow
	if budget <= 0 {
		return from
	}
	slice := budget / time.Duration(remaining)
	gap := min(FaceOffMinimumGap, slice)
	return from.Add(gap + time.Duration(pacing.Int64N(int64(slice-gap)+1)))
}

func (g *Group) mergeAwardEntrants(at time.Time) {
	s, ok := g.activeAwardShowIndex()
	if !ok {
		return
	}
	show := &g.awardShows[s]
	entrants := make([]PersonID, 0, len(show.Entrants))
	for _, entrant := range show.Entrants {
		if entrant = g.canonical(entrant); g.certifiedNow(entrant) && !slices.Contains(entrants, entrant) {
			entrants = append(entrants, entrant)
		}
	}
	show.Entrants = entrants
	g.reseatAwardShow(show.Number)
	g.settleVacantFaceOffs(s, at)
	g.proceed(s, at, newPacing(at.UnixNano()))
}

func (g *Group) settleVacantFaceOffs(s int, at time.Time) {
	for g.awardShows[s].Active() {
		if !g.settleMergedFaceOff(s, at) {
			return
		}
	}
}

func (g *Group) reseatAwardShow(show AwardShowNumber) {
	seatedIn := map[PersonID]FaceOffNumber{}
	for _, i := range g.undecidedFaceOffsInBracketOrder(show) {
		faceOff := &g.faceOffs[i]
		for _, seat := range []*PersonID{&faceOff.First, &faceOff.Second} {
			if *seat == "" {
				continue
			}
			person := g.canonical(*seat)
			if first, seated := seatedIn[person]; !g.certifiedNow(person) || (seated && first != faceOff.Number) {
				person = ""
			} else {
				seatedIn[person] = faceOff.Number
			}
			*seat = person
		}
	}
}

func (g *Group) settleMergedFaceOff(s int, at time.Time) bool {
	show := g.awardShows[s]
	for _, i := range g.undecidedFaceOffsInBracketOrder(show.Number) {
		faceOff := g.faceOffs[i]
		firstVacant := faceOff.First == "" && !g.seatAwaitsFeeder(show.Number, faceOff.FirstFrom)
		secondVacant := faceOff.Second == "" && !g.seatAwaitsFeeder(show.Number, faceOff.SecondFrom)
		switch {
		case faceOff.First != "" && faceOff.First == faceOff.Second:
			g.decideFaceOff(i, faceOff.First, DecisionMerged, at)
		case faceOff.First != "" && secondVacant:
			g.decideFaceOff(i, faceOff.First, DecisionMerged, at)
		case faceOff.Second != "" && firstVacant:
			g.decideFaceOff(i, faceOff.Second, DecisionMerged, at)
		case firstVacant && secondVacant:
			g.cancelVacantFaceOff(s, i, at)
		default:
			continue
		}
		return true
	}
	return false
}

func (g *Group) seatAwaitsFeeder(show AwardShowNumber, from FaceOffNumber) bool {
	if from == 0 {
		return false
	}
	i, ok := g.faceOffIndex(from)
	return ok && g.faceOffs[i].Show == show && g.faceOffs[i].Undecided()
}

func (g *Group) cancelVacantFaceOff(s, i int, at time.Time) {
	cancelled := &g.faceOffs[i]
	cancelled.Status = FaceOffCancelled
	for _, feeder := range g.faceOffs {
		if feeder.Show == cancelled.Show && (feeder.FirstFrom == cancelled.Number || feeder.SecondFrom == cancelled.Number) {
			return
		}
	}
	show := &g.awardShows[s]
	show.Status = AwardShowCancelled
	show.EndedAt = at
	for k := range g.faceOffs {
		if faceOff := &g.faceOffs[k]; faceOff.Show == show.Number && faceOff.Undecided() {
			faceOff.Status = FaceOffCancelled
		}
	}
}

func (g *Group) undecidedFaceOffsInBracketOrder(show AwardShowNumber) []int {
	var order []int
	for i, faceOff := range g.faceOffs {
		if faceOff.Show == show && faceOff.Undecided() {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		x, y := g.faceOffs[a], g.faceOffs[b]
		if x.Round != y.Round {
			return x.Round - y.Round
		}
		if x.Slot != y.Slot {
			return x.Slot - y.Slot
		}
		return int(x.Number - y.Number)
	})
	return order
}

func (g *Group) AwardEffectsSince(beforeShow AwardShow, hadActive bool, beforeFaceOffs []FaceOff) AwardMergeEffects {
	if !hadActive {
		return AwardMergeEffects{}
	}
	effects := AwardMergeEffects{Show: beforeShow.Number}
	was := map[FaceOffNumber]FaceOffStatus{}
	for _, faceOff := range beforeFaceOffs {
		was[faceOff.Number] = faceOff.Status
	}
	for _, faceOff := range g.faceOffs {
		if faceOff.Show != beforeShow.Number || faceOff.Status == was[faceOff.Number] {
			continue
		}
		switch faceOff.Status {
		case FaceOffDecided:
			effects.Decided = append(effects.Decided, faceOff.Number)
		case FaceOffOpen:
			effects.Opened = faceOff.Number
		}
	}
	if s, ok := g.awardShowIndex(beforeShow.Number); ok {
		effects.Completed = g.awardShows[s].Status == AwardShowCompleted
		effects.Cancelled = g.awardShows[s].Status == AwardShowCancelled
	}
	return effects
}

func (g *Group) openFaceOffAt(i int, at time.Time) {
	faceOff := &g.faceOffs[i]
	faceOff.Status = FaceOffOpen
	faceOff.OpenedAt = at
	faceOff.AllVotedAt = time.Time{}
}

func (g *Group) remainingFaceOffs(show AwardShowNumber) int {
	remaining := 0
	for _, faceOff := range g.faceOffs {
		if faceOff.Show == show && faceOff.Undecided() {
			remaining++
		}
	}
	return remaining
}

func (g *Group) activeAwardShowIndex() (int, bool) {
	for i, show := range g.awardShows {
		if show.Active() {
			return i, true
		}
	}
	return 0, false
}

func (g *Group) openFaceOffIndex(show AwardShowNumber) (int, bool) {
	for i, faceOff := range g.faceOffs {
		if faceOff.Show == show && faceOff.Status == FaceOffOpen {
			return i, true
		}
	}
	return 0, false
}

func (g *Group) readyFaceOffIndex(show AwardShowNumber) (int, bool) {
	for i, faceOff := range g.faceOffs {
		if faceOff.Show == show && faceOff.Status == FaceOffWaiting && faceOff.Ready() {
			return i, true
		}
	}
	return 0, false
}

func (g *Group) creatingChampionMedia(number AwardShowNumber) (*Group, int, error) {
	next := g.clone()
	s, ok := next.awardShowIndex(number)
	if !ok || next.awardShows[s].ChampionMedia != ChampionMediaCreating {
		return nil, 0, fmt.Errorf("champion media for AwardShow %d is not being created", number)
	}
	return next, s, nil
}

func (g *Group) awardShowIndex(number AwardShowNumber) (int, bool) {
	return slices.BinarySearchFunc(g.awardShows, number, func(s AwardShow, target AwardShowNumber) int {
		return int(s.Number - target)
	})
}

func (g *Group) faceOffIndex(number FaceOffNumber) (int, bool) {
	return slices.BinarySearchFunc(g.faceOffs, number, func(f FaceOff, target FaceOffNumber) int {
		return int(f.Number - target)
	})
}

func (g *Group) nextAwardShowNumber() AwardShowNumber {
	if len(g.awardShows) == 0 {
		return 1
	}
	return g.awardShows[len(g.awardShows)-1].Number + 1
}

func (g *Group) nextFaceOffNumber() FaceOffNumber {
	if len(g.faceOffs) == 0 {
		return 1
	}
	return g.faceOffs[len(g.faceOffs)-1].Number + 1
}

func (g *Group) loadAwardShows() error {
	slices.SortFunc(g.awardShows, func(a, b AwardShow) int { return int(a.Number - b.Number) })
	slices.SortFunc(g.faceOffs, func(a, b FaceOff) int { return int(a.Number - b.Number) })
	known := func(person PersonID) bool {
		_, ok := g.persons[person]
		return person == "" || ok
	}
	for i, show := range g.awardShows {
		if i > 0 && g.awardShows[i-1].Number == show.Number {
			return fmt.Errorf("AwardShow %d is loaded twice", show.Number)
		}
		if _, err := parseAwardPeriod(show.Kind, show.Period); err != nil {
			return fmt.Errorf("AwardShow %d: %w", show.Number, err)
		}
		if !known(show.Champion) {
			return fmt.Errorf("AwardShow %d crowns Person %s, who is not loaded", show.Number, show.Champion)
		}
		for _, entrant := range show.Entrants {
			if entrant == "" || !known(entrant) {
				return fmt.Errorf("AwardShow %d enters Person %q, who is not loaded", show.Number, entrant)
			}
		}
	}
	for i, faceOff := range g.faceOffs {
		if i > 0 && g.faceOffs[i-1].Number == faceOff.Number {
			return fmt.Errorf("FaceOff %d is loaded twice", faceOff.Number)
		}
		if _, ok := g.awardShowIndex(faceOff.Show); !ok {
			return fmt.Errorf("FaceOff %d belongs to AwardShow %d, which is not loaded", faceOff.Number, faceOff.Show)
		}
		for _, person := range []PersonID{faceOff.First, faceOff.Second, faceOff.Winner} {
			if !known(person) {
				return fmt.Errorf("FaceOff %d names Person %s, who is not loaded", faceOff.Number, person)
			}
		}
		if len(g.faceOffs[i].ReactionSources) > 0 {
			normalized := map[FaceOffReactionSource]map[MemberID]FaceOffReactionState{}
			for source, byMember := range g.faceOffs[i].ReactionSources {
				if source != ReactionOnText && source != ReactionOnCard {
					continue
				}
				if cleaned := cleanFaceOffReactionStates(byMember); len(cleaned) > 0 {
					normalized[source] = cleaned
				}
			}
			g.faceOffs[i].ReactionSources = normalized
			g.faceOffs[i].Reactions = CombinedFaceOffReactions(normalized)
		} else if len(g.faceOffs[i].Reactions) > 0 {
			cleaned := cleanFaceOffChoices(g.faceOffs[i].Reactions)
			g.faceOffs[i].Reactions = cleaned
			g.faceOffs[i].ReactionSources = map[FaceOffReactionSource]map[MemberID]FaceOffReactionState{}
			if states := reactionStatesFromChoices(cleaned); len(states) > 0 {
				g.faceOffs[i].ReactionSources[ReactionOnText] = states
			}
		} else {
			if g.faceOffs[i].Reactions == nil {
				g.faceOffs[i].Reactions = map[MemberID]FaceOffChoice{}
			}
			if g.faceOffs[i].ReactionSources == nil {
				g.faceOffs[i].ReactionSources = map[FaceOffReactionSource]map[MemberID]FaceOffReactionState{}
			}
		}
	}
	return nil
}
