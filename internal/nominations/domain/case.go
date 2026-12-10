package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type CaseNumber int

type CaseStatus string

const (
	CaseRequested CaseStatus = "requested"
	CaseCreating  CaseStatus = "creating"
	CaseReady     CaseStatus = "ready"
	CaseFailed    CaseStatus = "failed"
)

type Case struct {
	Number      CaseNumber
	First       PersonID
	Second      PersonID
	RequestedBy MemberID
	RequestedAt time.Time
	Context     string
	Status      CaseStatus
	Text        string
	FirstPhoto  string
	SecondPhoto string
	Provider    string
}

func (c Case) Active() bool {
	return c.Status == CaseRequested || c.Status == CaseCreating
}

func (g *Group) Cases() []Case {
	return slices.Clone(g.cases)
}

func (g *Group) Case(number CaseNumber) (Case, bool) {
	if i, ok := g.caseIndex(number); ok {
		return g.cases[i], true
	}
	return Case{}, false
}

func (g *Group) RequestFaceOffCase(by MemberID, context string, at time.Time) (Case, FaceOff, error) {
	next := g.clone()
	if err := next.requireMember(by); err != nil {
		return Case{}, FaceOff{}, err
	}
	if err := next.AssertFaceOffCaseOnlyWhenGroupAllows(); err != nil {
		return Case{}, FaceOff{}, err
	}
	if err := next.AssertFaceOffCaseOnlyWhileOpen(); err != nil {
		return Case{}, FaceOff{}, err
	}
	s, _ := next.activeAwardShowIndex()
	i, _ := next.openFaceOffIndex(next.awardShows[s].Number)
	faceOff := &next.faceOffs[i]
	if err := next.AssertFaceOffCaseMadeAtMostOnce(*faceOff); err != nil {
		return Case{}, FaceOff{}, err
	}
	created := Case{
		Number:      next.nextCaseNumber(),
		First:       next.canonical(faceOff.First),
		Second:      next.canonical(faceOff.Second),
		RequestedBy: by,
		RequestedAt: at,
		Context:     strings.TrimSpace(context),
		Status:      CaseRequested,
	}
	next.cases = append(next.cases, created)
	faceOff.Case = created.Number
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
		return Case{}, FaceOff{}, err
	}
	*g = *next
	return created, faceOff.clone(), nil
}

func (g *Group) ClaimCases() ([]Case, error) {
	next := g.clone()
	var claimed []Case
	for i := range next.cases {
		if next.cases[i].Status != CaseRequested {
			continue
		}
		next.cases[i].Status = CaseCreating
		claimed = append(claimed, next.cases[i])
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

func (g *Group) FinishCase(number CaseNumber, text, firstPhoto, secondPhoto, provider string) (Case, error) {
	next, i, err := g.creatingCase(number)
	if err != nil {
		return Case{}, err
	}
	cleaned := strings.TrimSpace(text)
	if cleaned == "" {
		return Case{}, fmt.Errorf("Case %d needs text to finish ready", number)
	}
	c := &next.cases[i]
	c.Status = CaseReady
	c.Text = cleaned
	c.FirstPhoto = strings.TrimSpace(firstPhoto)
	c.SecondPhoto = strings.TrimSpace(secondPhoto)
	c.Provider = strings.TrimSpace(provider)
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
		return Case{}, err
	}
	*g = *next
	return *c, nil
}

func (g *Group) FailCase(number CaseNumber) (Case, error) {
	next, i, err := g.creatingCase(number)
	if err != nil {
		return Case{}, err
	}
	c := &next.cases[i]
	c.Status = CaseFailed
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
		return Case{}, err
	}
	*g = *next
	return *c, nil
}

func (g *Group) AbandonInterruptedCases() ([]Case, error) {
	next := g.clone()
	var abandoned []Case
	for i := range next.cases {
		if next.cases[i].Status != CaseCreating {
			continue
		}
		next.cases[i].Status = CaseFailed
		abandoned = append(abandoned, next.cases[i])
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

func (g *Group) AssertFaceOffCaseOnlyWhenGroupAllows() error {
	if !g.settings.AllowFaceOffCase {
		return Refusal{Rule: FaceOffCaseOnlyWhenGroupAllows}
	}
	return nil
}

func (g *Group) AssertFaceOffCaseOnlyWhileOpen() error {
	s, ok := g.activeAwardShowIndex()
	if !ok {
		return Refusal{Rule: FaceOffCaseOnlyWhileOpen}
	}
	if _, open := g.openFaceOffIndex(g.awardShows[s].Number); !open {
		return Refusal{Rule: FaceOffCaseOnlyWhileOpen, AwardShow: g.awardShows[s].Number}
	}
	return nil
}

func (g *Group) AssertFaceOffCaseMadeAtMostOnce(faceOff FaceOff) error {
	if faceOff.Case == 0 {
		return nil
	}
	existing, ok := g.Case(faceOff.Case)
	if !ok || existing.Status == CaseFailed {
		return nil
	}
	return Refusal{
		Rule:       FaceOffCaseMadeAtMostOnce,
		AwardShow:  faceOff.Show,
		FaceOff:    faceOff.Number,
		Case:       existing.Number,
		CaseStatus: existing.Status,
	}
}

func (g *Group) loadCases() error {
	seen := map[CaseNumber]bool{}
	for _, c := range g.cases {
		if c.Number < 1 {
			return fmt.Errorf("Case %d has an invalid number", c.Number)
		}
		if seen[c.Number] {
			return fmt.Errorf("Case %d is loaded twice", c.Number)
		}
		seen[c.Number] = true
		switch c.Status {
		case CaseRequested, CaseCreating, CaseReady, CaseFailed:
		default:
			return fmt.Errorf("Case %d has unknown status %q", c.Number, c.Status)
		}
		if _, known := g.persons[c.First]; !known {
			return fmt.Errorf("Case %d names first Person %s, who is not loaded", c.Number, c.First)
		}
		if _, known := g.persons[c.Second]; !known {
			return fmt.Errorf("Case %d names second Person %s, who is not loaded", c.Number, c.Second)
		}
		if c.Status == CaseReady && strings.TrimSpace(c.Text) == "" {
			return fmt.Errorf("Case %d is ready without text", c.Number)
		}
	}
	slices.SortFunc(g.cases, func(a, b Case) int { return int(a.Number - b.Number) })
	for _, faceOff := range g.faceOffs {
		if faceOff.Case != 0 && !seen[faceOff.Case] {
			return fmt.Errorf("FaceOff %d names Case %d, which is not loaded", faceOff.Number, faceOff.Case)
		}
	}
	return nil
}

func (g *Group) creatingCase(number CaseNumber) (*Group, int, error) {
	next := g.clone()
	i, ok := next.caseIndex(number)
	if !ok {
		return nil, 0, fmt.Errorf("Case %d does not exist", number)
	}
	if next.cases[i].Status != CaseCreating {
		return nil, 0, fmt.Errorf("Case %d is %s, not creating", number, next.cases[i].Status)
	}
	return next, i, nil
}

func (g *Group) caseIndex(number CaseNumber) (int, bool) {
	return slices.BinarySearchFunc(g.cases, number, func(c Case, target CaseNumber) int {
		return int(c.Number - target)
	})
}

func (g *Group) nextCaseNumber() CaseNumber {
	if len(g.cases) == 0 {
		return 1
	}
	return g.cases[len(g.cases)-1].Number + 1
}
