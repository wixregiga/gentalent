package domain

import "time"

type AFKOutcome struct {
	Target          MemberID
	Changed         bool
	ClinchedFaceOff FaceOffNumber
}

func (g *Group) AFKMembers() map[MemberID]time.Time {
	afk := map[MemberID]time.Time{}
	for _, member := range g.members {
		if member.AFK {
			afk[member.ID] = member.AFKAt
		}
	}
	return afk
}

func (g *Group) IsAFK(id MemberID) bool {
	for _, member := range g.members {
		if member.ID == id {
			return member.AFK
		}
	}
	return false
}

func (g *Group) ActiveMembers() []MemberID {
	active := make([]MemberID, 0, len(g.members))
	for _, member := range g.members {
		if !member.AFK {
			active = append(active, member.ID)
		}
	}
	return active
}

func (g *Group) MarkAFK(by, target MemberID, at time.Time) (AFKOutcome, error) {
	next := g.clone()
	if err := next.requireMember(by); err != nil {
		return AFKOutcome{}, err
	}
	if err := next.requireMember(target); err != nil {
		return AFKOutcome{}, err
	}
	if err := next.AssertAfkMarkedOnlyBySelfOrCreator(by, target); err != nil {
		return AFKOutcome{}, err
	}
	i, _ := next.memberIndex(target)
	if next.members[i].AFK {
		return AFKOutcome{Target: target}, nil
	}
	next.members[i].AFK = true
	next.members[i].AFKAt = at
	clinched := next.refreshOpenFaceOffClinch(at)
	if err := next.ensureInvariants(); err != nil {
		return AFKOutcome{}, err
	}
	*g = *next
	return AFKOutcome{Target: target, Changed: true, ClinchedFaceOff: clinched}, nil
}

func (g *Group) MarkBack(by, target MemberID) (AFKOutcome, error) {
	next := g.clone()
	if err := next.requireMember(by); err != nil {
		return AFKOutcome{}, err
	}
	if err := next.requireMember(target); err != nil {
		return AFKOutcome{}, err
	}
	if err := next.AssertBackMarkedOnlyBySelfOrCreator(by, target); err != nil {
		return AFKOutcome{}, err
	}
	if !next.clearAFK(target) {
		return AFKOutcome{Target: target}, nil
	}
	if err := next.ensureInvariants(); err != nil {
		return AFKOutcome{}, err
	}
	*g = *next
	return AFKOutcome{Target: target, Changed: true}, nil
}

func (g *Group) EnsureAtLeastTwoActiveMembers() error {
	active := 0
	for _, member := range g.members {
		if !member.AFK {
			active++
		}
	}
	if active < 2 {
		return Refusal{Rule: AtLeastTwoActiveMembers}
	}
	return nil
}

func (g *Group) AssertAfkMarkedOnlyBySelfOrCreator(by, target MemberID) error {
	if by != target && (g.settings.Creator == "" || by != g.settings.Creator) {
		return Refusal{Rule: AfkMarkedOnlyBySelfOrCreator, Member: target}
	}
	return nil
}

func (g *Group) AssertBackMarkedOnlyBySelfOrCreator(by, target MemberID) error {
	if by != target && (g.settings.Creator == "" || by != g.settings.Creator) {
		return Refusal{Rule: BackMarkedOnlyBySelfOrCreator, Member: target}
	}
	return nil
}

func (g *Group) AssertVoteReturnsAfkMember(by MemberID) error {
	if g.IsAFK(by) {
		return Refusal{Rule: VoteReturnsAfkMember, Member: by}
	}
	return nil
}

func (g *Group) WaitingOnlyOnAFK(nomination Nomination) bool {
	if !nomination.Open() || nomination.Locked() {
		return false
	}
	hasUnvotedAFK := false
	for _, member := range g.members {
		voted := nomination.Votes[member.ID] != NotVoted
		if !member.AFK && !voted {
			return false
		}
		if member.AFK && !voted {
			hasUnvotedAFK = true
		}
	}
	return hasUnvotedAFK
}

func (g *Group) IsSingleActiveTarget(number NominationNumber) bool {
	open := g.open()
	if len(open) == 1 {
		return open[0].Number == number
	}
	active := g.openWaitingOnActive()
	return len(active) == 1 && active[0].Number == number
}

func (g *Group) openWaitingOnActive() []Nomination {
	var waiting []Nomination
	for _, nomination := range g.open() {
		if !g.WaitingOnlyOnAFK(nomination) {
			waiting = append(waiting, nomination)
		}
	}
	return waiting
}

func (g *Group) openWaitingOnActiveOf(member MemberID) []Nomination {
	var waiting []Nomination
	for _, nomination := range g.openOf(member) {
		if !g.WaitingOnlyOnAFK(nomination) {
			waiting = append(waiting, nomination)
		}
	}
	return waiting
}

func (g *Group) hasAFK() bool {
	for _, member := range g.members {
		if member.AFK {
			return true
		}
	}
	return false
}

func (g *Group) clearAFK(member MemberID) bool {
	i, ok := g.memberIndex(member)
	if !ok || !g.members[i].AFK {
		return false
	}
	g.members[i].AFK = false
	g.members[i].AFKAt = time.Time{}
	g.refreshOpenFaceOffClinch(time.Time{})
	return true
}

func (g *Group) memberIndex(id MemberID) (int, bool) {
	for i, member := range g.members {
		if member.ID == id {
			return i, true
		}
	}
	return 0, false
}
