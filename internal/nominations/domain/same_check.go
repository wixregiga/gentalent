package domain

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

type SameCheckNumber int

type SameCheckStatus string

const (
	SameRequested SameCheckStatus = "requested"
	SameJudging   SameCheckStatus = "judging"
	SamePending   SameCheckStatus = "pending"
	SameMerged    SameCheckStatus = "merged"
	SameNotSame   SameCheckStatus = "not-same"
	SameStopped   SameCheckStatus = "stopped"
	SameWithdrawn SameCheckStatus = "withdrawn"
	SameLapsed    SameCheckStatus = "lapsed"
	SameFailed    SameCheckStatus = "failed"
)

type SameCheck struct {
	Number              SameCheckNumber
	Original            PersonID
	Duplicate           PersonID
	OriginalNomination  NominationNumber
	DuplicateNomination NominationNumber
	Mode                SamePersonMode
	Proposer            MemberID
	Answers             map[MemberID]Vote
	Reactions           map[MemberID]Vote
	ProposedAt          time.Time
	Status              SameCheckStatus
	Reason              string
	Provider            string
	EndedAt             time.Time
}

type SameReactionOutcome struct {
	Check     SameCheckNumber
	Member    MemberID
	Status    SameCheckStatus
	IgnoredNo bool
}

func (c SameCheck) Active() bool {
	return c.Status == SameRequested || c.Status == SameJudging || c.Status == SamePending
}

func (c SameCheck) Pending() bool {
	return c.Status == SamePending
}

func (c SameCheck) Count(answer Vote) int {
	count := 0
	for _, given := range c.Answers {
		if given == answer {
			count++
		}
	}
	return count
}

func (c SameCheck) clone() SameCheck {
	c.Answers = maps.Clone(c.Answers)
	c.Reactions = maps.Clone(c.Reactions)
	return c
}

func cloneSameChecks(checks []SameCheck) []SameCheck {
	copies := make([]SameCheck, len(checks))
	for i, check := range checks {
		copies[i] = check.clone()
	}
	return copies
}

func (g *Group) SameChecks() []SameCheck {
	return cloneSameChecks(g.sameChecks)
}

func (g *Group) SameCheck(number SameCheckNumber) (SameCheck, bool) {
	if i, ok := g.sameIndex(number); ok {
		return g.sameChecks[i].clone(), true
	}
	return SameCheck{}, false
}

func (g *Group) ProposeSameCheck(by MemberID, first, second Ref, at time.Time) (SameCheck, error) {
	next := g.clone()
	if err := next.requireMember(by); err != nil {
		return SameCheck{}, err
	}
	if err := next.AssertSameCheckOnlyWhenGroupAllows(); err != nil {
		return SameCheck{}, err
	}
	p1, n1, err := next.resolveSameTarget(first)
	if err != nil {
		return SameCheck{}, err
	}
	p2, n2, err := next.resolveSameTarget(second)
	if err != nil {
		return SameCheck{}, err
	}
	if err := next.AssertSameCheckComparesDistinctPersons(p1, p2); err != nil {
		return SameCheck{}, err
	}
	orig, origNom, dup, dupNom := p1, n1, p2, n2
	if next.earliestNomination(p2) < next.earliestNomination(p1) {
		orig, origNom, dup, dupNom = p2, n2, p1, n1
	}
	pairA, pairB := orderedPair(orig, dup)
	for _, existing := range next.sameChecks {
		if !existing.Active() {
			continue
		}
		ea, eb := orderedPair(next.canonical(existing.Original), next.canonical(existing.Duplicate))
		if ea == pairA && eb == pairB {
			return SameCheck{}, Refusal{Rule: OneActiveSameCheckPerPair, SameCheck: existing.Number, Numbers: []NominationNumber{existing.DuplicateNomination, existing.OriginalNomination}}
		}
	}
	status := SameRequested
	if next.settings.SamePersonMode == SameModeVote {
		status = SamePending
	}
	check := SameCheck{
		Number:              next.nextSameNumber(),
		Original:            orig,
		Duplicate:           dup,
		OriginalNomination:  origNom,
		DuplicateNomination: dupNom,
		Mode:                next.settings.SamePersonMode,
		Proposer:            by,
		Answers:             map[MemberID]Vote{},
		Reactions:           map[MemberID]Vote{},
		ProposedAt:          at,
		Status:              status,
	}
	next.sameChecks = append(next.sameChecks, check)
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
		return SameCheck{}, err
	}
	if status == SamePending {
		agreed, err := next.AgreeToSameCheck(by, check.Number, at)
		if err != nil {
			return SameCheck{}, err
		}
		*g = *next
		return agreed, nil
	}
	*g = *next
	return next.sameChecks[len(next.sameChecks)-1].clone(), nil
}

func (g *Group) ClaimSameChecks() ([]SameCheck, error) {
	next := g.clone()
	var claimed []SameCheck
	for i := range next.sameChecks {
		if check := &next.sameChecks[i]; check.Status == SameRequested {
			check.Status = SameJudging
			claimed = append(claimed, check.clone())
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
	return claimed, nil
}

func (g *Group) ResolveSameCheck(number SameCheckNumber, same bool, reason, provider string, at time.Time) (SameCheck, error) {
	next := g.clone()
	i, ok := next.sameIndex(number)
	if !ok || next.sameChecks[i].Status != SameJudging {
		return SameCheck{}, fmt.Errorf("same check %d is not running", number)
	}
	check := &next.sameChecks[i]
	orig := next.canonical(check.Original)
	dup := next.canonical(check.Duplicate)
	if orig == dup {
		check.Status, check.Reason, check.Provider, check.EndedAt = SameStopped, reason, provider, at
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
			return SameCheck{}, err
		}
		*g = *next
		return check.clone(), nil
	}
	if next.earliestNomination(dup) < next.earliestNomination(orig) {
		orig, dup = dup, orig
	}
	if same {
		prevStatus, hasStatus := next.finalizedStanding(orig)
		expectedSpellings := append(slices.Clone(next.persons[orig].Spellings), next.persons[dup].Spellings...)
		next.mergePersons(orig, dup, check.Number, at)
		if err := next.AssertMergedPersonKeepsEarlierStanding(orig, dup, prevStatus, hasStatus, expectedSpellings); err != nil {
			return SameCheck{}, err
		}
		check.Status = SameMerged
	} else {
		check.Status = SameNotSame
	}
	check.Reason = reason
	check.Provider = provider
	check.EndedAt = at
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
		return SameCheck{}, err
	}
	*g = *next
	return check.clone(), nil
}

func (g *Group) FailSameCheck(number SameCheckNumber, at time.Time) (SameCheck, error) {
	next := g.clone()
	i, ok := next.sameIndex(number)
	if !ok || next.sameChecks[i].Status != SameJudging {
		return SameCheck{}, fmt.Errorf("same check %d is not running", number)
	}
	check := &next.sameChecks[i]
	check.Status = SameFailed
	check.EndedAt = at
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
		return SameCheck{}, err
	}
	*g = *next
	return check.clone(), nil
}

func (g *Group) AbandonInterruptedSameChecks(at time.Time) ([]SameCheck, error) {
	next := g.clone()
	var abandoned []SameCheck
	for i := range next.sameChecks {
		if check := &next.sameChecks[i]; check.Status == SameJudging {
			check.Status = SameFailed
			check.EndedAt = at
			abandoned = append(abandoned, check.clone())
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

func (g *Group) AgreeToSameCheck(by MemberID, number SameCheckNumber, at time.Time) (SameCheck, error) {
	next := g.clone()
	if err := next.requireMember(by); err != nil {
		return SameCheck{}, err
	}
	i, ok := next.sameIndex(number)
	if !ok || !next.sameChecks[i].Pending() {
		return SameCheck{}, Refusal{Rule: NoPendingSameCheck, SameCheck: number}
	}
	check := &next.sameChecks[i]
	check.Answers[by] = Yes
	orig := next.canonical(check.Original)
	dup := next.canonical(check.Duplicate)
	if orig == dup {
		check.Status, check.EndedAt = SameStopped, at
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
			return SameCheck{}, err
		}
		*g = *next
		return check.clone(), nil
	}
	if next.isPriorNoVoter(orig, by) || next.isDuplicateNominator(dup, by) || next.sameAgreed(*check) >= next.SameAgreementNeeded(dup) {
		prevStatus, hasStatus := next.finalizedStanding(orig)
		expectedSpellings := append(slices.Clone(next.persons[orig].Spellings), next.persons[dup].Spellings...)
		next.mergePersons(orig, dup, check.Number, at)
		check.Status, check.EndedAt = SameMerged, at
		if err := next.AssertMergedPersonKeepsEarlierStanding(orig, dup, prevStatus, hasStatus, expectedSpellings); err != nil {
			return SameCheck{}, err
		}
	}
	if err := next.AssertPriorNoVoterConfirmsSamePerson(*check, by); err != nil {
		return SameCheck{}, err
	}
	if err := next.AssertDuplicateNominatorConfirmsSamePerson(*check, by); err != nil {
		return SameCheck{}, err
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
		return SameCheck{}, err
	}
	*g = *next
	return next.sameChecks[i].clone(), nil
}

func (g *Group) RejectSameCheck(by MemberID, number SameCheckNumber, at time.Time) (SameCheck, bool, error) {
	next := g.clone()
	if err := next.requireMember(by); err != nil {
		return SameCheck{}, false, err
	}
	i, ok := next.sameIndex(number)
	if !ok || !next.sameChecks[i].Pending() {
		return SameCheck{}, false, Refusal{Rule: NoPendingSameCheck, SameCheck: number}
	}
	check := &next.sameChecks[i]
	check.Answers[by] = No
	ignoredNo := false
	switch {
	case by == check.Proposer:
		check.Status, check.EndedAt = SameWithdrawn, at
	case next.isDuplicateNominator(next.canonical(check.Duplicate), by):
		ignoredNo = true
	case next.sameOutOfReach(*check):
		check.Status, check.EndedAt = SameStopped, at
	}
	if err := next.AssertDuplicateNominatorNoNeverStopsSameCheck(*check, by); err != nil {
		return SameCheck{}, false, err
	}
	if err := next.AssertSameCheckStoppedWhenAgreementIsOutOfReach(*check); err != nil {
		return SameCheck{}, false, err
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
		return SameCheck{}, false, err
	}
	*g = *next
	return next.sameChecks[i].clone(), ignoredNo, nil
}

func (g *Group) CountSameCheckReactions(number SameCheckNumber, reactions map[MemberID]Vote, at time.Time) ([]SameReactionOutcome, error) {
	next := g.clone()
	i, ok := next.sameIndex(number)
	if !ok || !next.sameChecks[i].Pending() {
		return nil, nil
	}
	var outcomes []SameReactionOutcome
	for _, member := range next.members {
		check := &next.sameChecks[i]
		if !check.Pending() {
			break
		}
		before, after := check.Reactions[member.ID], reactions[member.ID]
		if before == after {
			continue
		}
		record(&check.Reactions, member.ID, after)
		switch after {
		case Yes:
			if check.Answers[member.ID] == Yes {
				continue
			}
			updated, err := next.AgreeToSameCheck(member.ID, check.Number, at)
			if err != nil {
				continue
			}
			outcomes = append(outcomes, SameReactionOutcome{Check: updated.Number, Member: member.ID, Status: updated.Status})
		case No:
			if check.Answers[member.ID] == No {
				continue
			}
			updated, ignoredNo, err := next.RejectSameCheck(member.ID, check.Number, at)
			if err != nil {
				continue
			}
			outcomes = append(outcomes, SameReactionOutcome{Check: updated.Number, Member: member.ID, Status: updated.Status, IgnoredNo: ignoredNo})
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
	return outcomes, nil
}

func (g *Group) ExpireSameChecks(now time.Time) ([]SameCheck, error) {
	next := g.clone()
	var lapsed []SameCheck
	for i := range next.sameChecks {
		check := &next.sameChecks[i]
		if check.Pending() && next.AssertSameCheckLapsesAfterTheSamePersonWindow(*check, now) == nil {
			check.Status, check.EndedAt = SameLapsed, now
			lapsed = append(lapsed, check.clone())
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
	return lapsed, nil
}

func orderedPair(first, second PersonID) (PersonID, PersonID) {
	if second < first {
		return second, first
	}
	return first, second
}

func (g *Group) EnsureOneActiveSameCheckPerPair() error {
	type pair struct{ a, b PersonID }
	active := map[pair]SameCheck{}
	for _, check := range g.sameChecks {
		if !check.Active() {
			continue
		}
		a, b := orderedPair(check.Original, check.Duplicate)
		if first, twice := active[pair{a, b}]; twice {
			return Refusal{Rule: OneActiveSameCheckPerPair, SameCheck: first.Number, Numbers: []NominationNumber{first.DuplicateNomination, first.OriginalNomination}}
		}
		active[pair{a, b}] = check
	}
	return nil
}

func (g *Group) EnsureSamePersonAgreementPercentageWithinRange() error {
	if percentage := g.settings.SamePersonAgreementPercentage; percentage <= 0 || percentage > 100 {
		return SameAgreementPercentageOutOfRange{Value: percentage}
	}
	return nil
}

func (g *Group) EnsureSamePersonWindowAtLeastOneHour() error {
	if g.settings.SamePersonWindow < time.Hour {
		return SamePersonWindowBelowAnHour{Value: g.settings.SamePersonWindow}
	}
	return nil
}

func (g *Group) AssertSameCheckOnlyWhenGroupAllows() error {
	if g.settings.SamePersonMode != SameModeAI && g.settings.SamePersonMode != SameModeVote {
		return Refusal{Rule: SameCheckOnlyWhenGroupAllows}
	}
	return nil
}

func (g *Group) AssertSameCheckComparesDistinctPersons(first, second PersonID) error {
	if g.canonical(first) == g.canonical(second) {
		refusal := Refusal{Rule: SameCheckComparesDistinctPersons, Ref: Ref{Person: g.canonical(first)}}
		if i, ok := g.latestOf(first); ok {
			refusal.Numbers = []NominationNumber{g.nominations[i].Number}
		}
		return refusal
	}
	return nil
}

func (g *Group) AssertMergedPersonKeepsEarlierStanding(original, duplicate PersonID, prevStatus CertificationStatus, hasPrevStatus bool, expectedSpellings []Spelling) error {
	afterStatus, hasAfter := g.finalizedStanding(original)
	if hasPrevStatus && (!hasAfter || afterStatus != prevStatus) {
		return Refusal{Rule: MergedPersonKeepsEarlierStanding, Ref: Ref{Person: original}}
	}
	if len(g.persons[duplicate].Spellings) != 0 || g.persons[duplicate].MergedInto != original {
		return Refusal{Rule: MergedPersonKeepsEarlierStanding, Ref: Ref{Person: duplicate}}
	}
	for _, s := range expectedSpellings {
		if named, ok := g.spelled(s); !ok || named != original {
			return Refusal{Rule: MergedPersonKeepsEarlierStanding, Ref: Ref{Person: original, Spelling: s}}
		}
	}
	return nil
}

func (g *Group) AssertPriorNoVoterConfirmsSamePerson(check SameCheck, by MemberID) error {
	if check.Answers[by] == Yes && g.isPriorNoVoter(g.canonical(check.Original), by) && check.Status != SameMerged {
		return Refusal{Rule: PriorNoVoterConfirmsSamePerson, SameCheck: check.Number}
	}
	return nil
}

func (g *Group) AssertDuplicateNominatorConfirmsSamePerson(check SameCheck, by MemberID) error {
	if check.Answers[by] == Yes && g.isDuplicateNominator(g.canonical(check.Duplicate), by) && check.Status != SameMerged {
		return Refusal{Rule: DuplicateNominatorConfirmsSamePerson, SameCheck: check.Number}
	}
	return nil
}

func (g *Group) AssertDuplicateNominatorNoNeverStopsSameCheck(check SameCheck, by MemberID) error {
	if by != check.Proposer && g.isDuplicateNominator(g.canonical(check.Duplicate), by) && check.Status != SamePending {
		return Refusal{Rule: DuplicateNominatorNoNeverStopsSameCheck, SameCheck: check.Number}
	}
	return nil
}

func (g *Group) AssertSameCheckStoppedWhenAgreementIsOutOfReach(check SameCheck) error {
	if check.Pending() && g.sameOutOfReach(check) {
		return Refusal{Rule: SameCheckStoppedWhenAgreementIsOutOfReach, SameCheck: check.Number}
	}
	return nil
}

func (g *Group) AssertSameCheckLapsesAfterTheSamePersonWindow(check SameCheck, now time.Time) error {
	if now.Before(check.ProposedAt.Add(g.settings.SamePersonWindow)) {
		return Refusal{Rule: SameCheckLapsesAfterTheSamePersonWindow, SameCheck: check.Number}
	}
	return nil
}

func (g *Group) SameEligibleMembers(duplicate PersonID) int {
	return len(g.sameEligibleMembers(g.canonical(duplicate)))
}

func (g *Group) SameAgreementNeeded(duplicate PersonID) int {
	total := len(g.sameEligibleMembers(g.canonical(duplicate)))
	if total == 0 {
		return 1
	}
	return (g.settings.SamePersonAgreementPercentage*total + 99) / 100
}

func (g *Group) SameAgreed(check SameCheck) int {
	return g.sameAgreed(check)
}

func (g *Group) SamePersonWindow() time.Duration {
	return g.settings.SamePersonWindow
}

func (g *Group) sameEligibleMembers(duplicate PersonID) []Member {
	var eligible []Member
	for _, member := range g.members {
		if !g.isDuplicateNominator(duplicate, member.ID) {
			eligible = append(eligible, member)
		}
	}
	return eligible
}

func (g *Group) sameAgreed(check SameCheck) int {
	count := 0
	for _, member := range g.sameEligibleMembers(g.canonical(check.Duplicate)) {
		if check.Answers[member.ID] == Yes {
			count++
		}
	}
	return count
}

func (g *Group) sameOutOfReach(check SameCheck) bool {
	eligible := g.sameEligibleMembers(g.canonical(check.Duplicate))
	noes := 0
	for _, member := range eligible {
		if check.Answers[member.ID] == No {
			noes++
		}
	}
	return len(eligible)-noes < g.SameAgreementNeeded(check.Duplicate)
}

func (g *Group) resolveSameTarget(ref Ref) (PersonID, NominationNumber, error) {
	switch {
	case ref.Number != 0:
		i, ok := g.index(ref.Number)
		if !ok {
			return "", 0, Refusal{Rule: UnknownNomination, Ref: ref}
		}
		person := g.canonical(g.nominations[i].Person)
		number := ref.Number
		if g.nominations[i].MergedInto != "" {
			if k, ok := g.latestOf(person); ok {
				number = g.nominations[k].Number
			}
		}
		return person, number, nil
	case ref.Person != "":
		if _, ok := g.persons[ref.Person]; !ok {
			return "", 0, Refusal{Rule: UnknownNomination, Ref: ref}
		}
		person := g.canonical(ref.Person)
		if k, ok := g.latestOf(person); ok {
			return person, g.nominations[k].Number, nil
		}
		return person, 0, nil
	}
	return "", 0, Refusal{Rule: UnknownNomination, Ref: ref}
}

func (g *Group) earliestNomination(person PersonID) NominationNumber {
	for _, n := range g.nominations {
		if n.Person == person && n.MergedInto == "" {
			return n.Number
		}
	}
	for _, n := range g.nominations {
		if n.Person == person {
			return n.Number
		}
	}
	return 0
}

func (g *Group) finalizedStanding(person PersonID) (CertificationStatus, bool) {
	for i := len(g.nominations) - 1; i >= 0; i-- {
		n := g.nominations[i]
		if n.Person == person && n.MergedInto == "" && !n.Open() {
			return n.Status, true
		}
	}
	return "", false
}

func (g *Group) isPriorNoVoter(original PersonID, by MemberID) bool {
	status, ok := g.finalizedStanding(original)
	if !ok || status != Rejected {
		return false
	}
	for i := len(g.nominations) - 1; i >= 0; i-- {
		n := g.nominations[i]
		if n.Person == original && n.MergedInto == "" && !n.Open() {
			return n.Votes[by] == No
		}
	}
	return false
}

func (g *Group) isDuplicateNominator(duplicate PersonID, by MemberID) bool {
	for i := len(g.nominations) - 1; i >= 0; i-- {
		n := g.nominations[i]
		if n.Person == duplicate && n.MergedInto == "" {
			return n.Nominator == by
		}
	}
	for i := len(g.nominations) - 1; i >= 0; i-- {
		if g.nominations[i].Person == duplicate {
			return g.nominations[i].Nominator == by
		}
	}
	return false
}

func (g *Group) mergePersons(original, duplicate PersonID, current SameCheckNumber, at time.Time) {
	orig := g.persons[original].clone()
	dup := g.persons[duplicate].clone()
	for _, spelling := range dup.Spellings {
		if !orig.SpelledAs(spelling) {
			orig.Spellings = append(orig.Spellings, spelling)
		}
	}
	dup.Spellings = nil
	dup.MergedInto = original
	g.persons[original] = orig
	g.persons[duplicate] = dup
	for id, person := range g.persons {
		if person.MergedInto == duplicate {
			flattened := person.clone()
			flattened.MergedInto = original
			g.persons[id] = flattened
		}
	}
	for i := range g.nominations {
		if g.nominations[i].Person == duplicate {
			g.nominations[i].MergedInto = original
		}
	}
	for i := range g.nameFixes {
		if g.nameFixes[i].Person == duplicate && g.nameFixes[i].Pending() {
			g.nameFixes[i].Status = NameFixStopped
			g.nameFixes[i].EndedAt = at
		}
	}
	for i := range g.sameChecks {
		check := &g.sameChecks[i]
		if check.Number == current {
			continue
		}
		if (check.Status == SameRequested || check.Status == SamePending) &&
			(check.Original == duplicate || check.Duplicate == duplicate || g.canonical(check.Original) == g.canonical(check.Duplicate)) {
			check.Status = SameStopped
			check.EndedAt = at
		}
	}
	g.mergeAwardEntrants(at)
}

func (g *Group) sameIndex(number SameCheckNumber) (int, bool) {
	return slices.BinarySearchFunc(g.sameChecks, number, func(c SameCheck, target SameCheckNumber) int {
		return int(c.Number - target)
	})
}

func (g *Group) nextSameNumber() SameCheckNumber {
	if len(g.sameChecks) == 0 {
		return 1
	}
	return g.sameChecks[len(g.sameChecks)-1].Number + 1
}
