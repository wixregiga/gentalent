package domain_test

import (
	"maps"
	"slices"
	"testing"
	"time"

	"gentalent/internal/nominations/domain"
)

func afkSettings() domain.Settings {
	s := severalAtOnce
	s.Creator = alex.ID
	s.AllowRenomination = true
	s.AllowNameFixes = true
	s.WhoSearchDailyLimit = 5
	s.SamePersonMode = domain.SameModeVote
	return s
}

func TestAtLeastTwoActiveMembers(t *testing.T) {
	settings := afkSettings()
	group := newGroup(t, settings)

	out, err := group.MarkAFK(casey.ID, casey.ID, today)
	if err != nil || !out.Changed || out.Target != casey.ID {
		t.Fatalf("first AFK in 3-member group must succeed, got %+v, %v", out, err)
	}
	if !group.IsAFK(casey.ID) || len(group.ActiveMembers()) != 2 {
		t.Fatalf("want Casey AFK and 2 active members, got afk=%v active=%v", group.IsAFK(casey.ID), group.ActiveMembers())
	}

	before := snapshot(group)
	beforeAFK := group.AFKMembers()
	_, err = group.MarkAFK(blair.ID, blair.ID, today.Add(time.Minute))
	refusal(t, err, domain.AtLeastTwoActiveMembers)
	wantUnchanged(t, group, before)
	if !maps.Equal(group.AFKMembers(), beforeAFK) {
		t.Fatalf("refused MarkAFK changed AFK map: want %v, got %v", beforeAFK, group.AFKMembers())
	}

	pair := newGroup(t, settings)
	_ = pair
	pairGroup, err := domain.NewGroup("pair", []domain.MemberID{alex.ID, blair.ID}, settings, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewGroup pair: %v", err)
	}
	_, err = pairGroup.MarkAFK(blair.ID, blair.ID, today)
	refusal(t, err, domain.AtLeastTwoActiveMembers)
	if pairGroup.IsAFK(blair.ID) {
		t.Fatal("2-member group must never allow any member to go AFK")
	}

	_, err = domain.NewGroupWithAFK(
		"group-test",
		memberIDs,
		map[domain.MemberID]time.Time{blair.ID: today, casey.ID: today},
		settings,
		nil, nil, nil, nil, nil, nil, nil, nil,
	)
	refusal(t, err, domain.AtLeastTwoActiveMembers)
}

func TestAfkMarkedOnlyBySelfOrCreator(t *testing.T) {
	group := newGroup(t, afkSettings())

	out, err := group.MarkAFK(casey.ID, casey.ID, today)
	if err != nil || !out.Changed {
		t.Fatalf("self MarkAFK: got %+v, %v", out, err)
	}
	again, err := group.MarkAFK(casey.ID, casey.ID, today.Add(time.Minute))
	if err != nil || again.Changed {
		t.Fatalf("repeat MarkAFK must be a no-op, got %+v, %v", again, err)
	}
	if _, err := group.MarkBack(casey.ID, casey.ID); err != nil {
		t.Fatalf("MarkBack self: %v", err)
	}

	before := snapshot(group)
	_, err = group.MarkAFK(blair.ID, casey.ID, today)
	refused := refusal(t, err, domain.AfkMarkedOnlyBySelfOrCreator)
	if refused.Member != casey.ID {
		t.Fatalf("want refusal naming Casey, got %+v", refused)
	}
	wantUnchanged(t, group, before)
	if group.IsAFK(casey.ID) {
		t.Fatal("refused non-creator MarkAFK must not mark Casey AFK")
	}

	out, err = group.MarkAFK(alex.ID, casey.ID, today)
	if err != nil || !out.Changed || !group.IsAFK(casey.ID) {
		t.Fatalf("creator MarkAFK target must succeed, got %+v, %v", out, err)
	}
}

func TestBackMarkedOnlyBySelfOrCreator(t *testing.T) {
	group := newGroup(t, afkSettings())
	if _, err := group.MarkAFK(casey.ID, casey.ID, today); err != nil {
		t.Fatal(err)
	}

	_, err := group.MarkBack(blair.ID, casey.ID)
	refused := refusal(t, err, domain.BackMarkedOnlyBySelfOrCreator)
	if refused.Member != casey.ID || !group.IsAFK(casey.ID) {
		t.Fatalf("non-creator MarkBack must be refused and keep Casey AFK, got %+v", refused)
	}

	out, err := group.MarkBack(alex.ID, casey.ID)
	if err != nil || !out.Changed || group.IsAFK(casey.ID) {
		t.Fatalf("creator MarkBack must succeed, got %+v, %v", out, err)
	}

	noop, err := group.MarkBack(casey.ID, casey.ID)
	if err != nil || noop.Changed {
		t.Fatalf("MarkBack when already active must be a no-op, got %+v, %v", noop, err)
	}
}

func TestVoteReturnsAfkMember(t *testing.T) {
	run := func(name string, setup func(*testing.T, *domain.Group), act func(*domain.Group) error, shouldClear bool) {
		t.Run(name, func(t *testing.T) {
			group := newGroup(t, afkSettings())
			setup(t, group)
			if _, err := group.MarkAFK(casey.ID, casey.ID, today); err != nil {
				t.Fatalf("MarkAFK: %v", err)
			}
			if err := act(group); err != nil {
				t.Fatalf("action: %v", err)
			}
			if got := group.IsAFK(casey.ID); got == shouldClear {
				t.Fatalf("%s: want IsAFK=%v, got %v", name, !shouldClear, got)
			}
		})
	}

	run("CastVote", func(t *testing.T, g *domain.Group) {
		if _, err := g.Nominate(alex.ID, candidates(ada), today); err != nil {
			t.Fatal(err)
		}
	}, func(g *domain.Group) error {
		_, err := g.CastVote(casey.ID, []domain.Ballot{{Vote: domain.Yes}}, today.Add(time.Minute))
		return err
	}, true)

	run("CountReactions", func(t *testing.T, g *domain.Group) {
		if _, err := g.Nominate(alex.ID, candidates(ada), today); err != nil {
			t.Fatal(err)
		}
	}, func(g *domain.Group) error {
		_, err := g.CountReactions(1, map[domain.MemberID]domain.Vote{casey.ID: domain.Yes}, today.Add(time.Minute))
		return err
	}, true)

	run("Nominate", func(t *testing.T, g *domain.Group) {}, func(g *domain.Group) error {
		_, err := g.Nominate(casey.ID, candidates(ada), today.Add(time.Minute))
		return err
	}, true)

	run("Renominate", func(t *testing.T, g *domain.Group) {
		if _, err := g.Nominate(alex.ID, candidates(ada), today); err != nil {
			t.Fatal(err)
		}
		if _, err := g.CastVote(blair.ID, []domain.Ballot{{Vote: domain.No}}, today); err != nil {
			t.Fatal(err)
		}
		if _, err := g.CastVote(casey.ID, []domain.Ballot{{Vote: domain.Yes}}, today); err != nil {
			t.Fatal(err)
		}
		if _, err := g.Finalize(alex.ID, nil, today); err != nil {
			t.Fatal(err)
		}
	}, func(g *domain.Group) error {
		_, err := g.Renominate(casey.ID, candidates(ada), today.Add(time.Minute))
		return err
	}, true)

	t.Run("AwardShowFaceOffVoteAndReactions", func(t *testing.T) {
		for _, mode := range []string{"text", "reactions", "source_reactions"} {
			t.Run(mode, func(t *testing.T) {
				group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace)...)
				startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
				if _, err := group.MarkAFK(casey.ID, casey.ID, showTime); err != nil {
					t.Fatal(err)
				}
				var err error
				switch mode {
				case "text":
					_, err = group.CastFaceOffVote(casey.ID, 0, domain.ChoiceFirst, showTime.Add(time.Minute))
				case "reactions":
					_, err = group.CountFaceOffReactions(1, map[domain.MemberID]domain.FaceOffChoice{casey.ID: domain.ChoiceFirst}, showTime.Add(time.Minute))
				case "source_reactions":
					_, err = group.CountFaceOffSourceReactions(1, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
						domain.ReactionOnCard: {casey.ID: domain.ReactionSecond},
					}, showTime.Add(time.Minute))
				}
				if err != nil {
					t.Fatalf("%s: %v", mode, err)
				}
				if group.IsAFK(casey.ID) {
					t.Fatalf("%s must mark Casey back from AFK", mode)
				}
			})
		}
	})

	run("AgreeToNameFix", func(t *testing.T, g *domain.Group) {
		if _, err := g.Nominate(alex.ID, candidates(ada), today); err != nil {
			t.Fatal(err)
		}
		if _, err := g.ProposeNameFix(alex.ID, proposal(1, "Ada L."), today); err != nil {
			t.Fatal(err)
		}
	}, func(g *domain.Group) error {
		_, err := g.AgreeToNameFix(casey.ID, 1, today.Add(time.Minute))
		return err
	}, true)

	run("StopNameFix", func(t *testing.T, g *domain.Group) {
		if _, err := g.Nominate(alex.ID, candidates(ada), today); err != nil {
			t.Fatal(err)
		}
		if _, err := g.ProposeNameFix(alex.ID, proposal(1, "Ada L."), today); err != nil {
			t.Fatal(err)
		}
	}, func(g *domain.Group) error {
		_, err := g.StopNameFix(casey.ID, 1, today.Add(time.Minute))
		return err
	}, true)

	run("AgreeToSameCheck", func(t *testing.T, g *domain.Group) {
		if _, err := g.Nominate(alex.ID, candidates(ada), today); err != nil {
			t.Fatal(err)
		}
		if _, err := g.Nominate(blair.ID, candidates(adaAlt), today); err != nil {
			t.Fatal(err)
		}
		if _, err := g.ProposeSameCheck(alex.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today); err != nil {
			t.Fatal(err)
		}
	}, func(g *domain.Group) error {
		_, err := g.AgreeToSameCheck(casey.ID, 1, today.Add(time.Minute))
		return err
	}, true)

	run("RejectSameCheck", func(t *testing.T, g *domain.Group) {
		if _, err := g.Nominate(alex.ID, candidates(ada), today); err != nil {
			t.Fatal(err)
		}
		if _, err := g.Nominate(blair.ID, candidates(adaAlt), today); err != nil {
			t.Fatal(err)
		}
		if _, err := g.ProposeSameCheck(alex.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today); err != nil {
			t.Fatal(err)
		}
	}, func(g *domain.Group) error {
		_, _, err := g.RejectSameCheck(casey.ID, 1, today.Add(time.Minute))
		return err
	}, true)

	run("ShameDoesNotClearAFK", func(t *testing.T, g *domain.Group) {
		if _, err := g.Nominate(alex.ID, candidates(ada), today); err != nil {
			t.Fatal(err)
		}
	}, func(g *domain.Group) error {
		_, err := g.Shame(domain.Shame{By: casey.ID, Target: alex.ID, At: today.Add(time.Minute)}, domain.Ref{Number: 1})
		return err
	}, false)

	run("SearchWhoDoesNotClearAFK", func(t *testing.T, g *domain.Group) {}, func(g *domain.Group) error {
		_, err := g.SearchWho(casey.ID, "computer pioneer", today.Add(time.Minute))
		return err
	}, false)
}

func TestOpenNominationsWaitingOnlyOnAfkBypassLimits(t *testing.T) {
	settings := oneAtATime
	settings.Creator = alex.ID
	group := newGroup(t, settings)

	if _, err := group.Nominate(alex.ID, candidates(ada), today); err != nil {
		t.Fatal(err)
	}
	if _, err := group.CastVote(blair.ID, []domain.Ballot{{Vote: domain.Yes}}, today); err != nil {
		t.Fatal(err)
	}
	if _, err := group.MarkAFK(casey.ID, casey.ID, today); err != nil {
		t.Fatal(err)
	}
	nom1 := nomination(t, group, 1)
	if !group.WaitingOnlyOnAFK(nom1) {
		t.Fatal("nomination 1 should be waiting only on AFK member Casey")
	}

	if _, err := group.Nominate(alex.ID, candidates(grace), today.Add(time.Minute)); err != nil {
		t.Fatalf("nomination 1 waiting only on AFK must bypass group and member open limits: %v", err)
	}

	_, err := group.Nominate(blair.ID, candidates(katherine), today.Add(2*time.Minute))
	refusal(t, err, domain.OpenNominationsWithinGroupLimit)

	if _, err := group.CastVote(blair.ID, []domain.Ballot{{Nomination: domain.Ref{Number: 1}, Vote: domain.NotVoted}}, today.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if group.WaitingOnlyOnAFK(nomination(t, group, 1)) {
		t.Fatal("clearing an active member's vote stops the nomination from waiting only on AFK")
	}

	if _, err := group.CastVote(blair.ID, []domain.Ballot{{Nomination: domain.Ref{Number: 1}, Vote: domain.Yes}}, today.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if nom := nomination(t, group, 1); nom.Locked() || nom.Status != domain.Nominated {
		t.Fatalf("nomination 1 must stay open for Casey instead of certifying without them: %+v", nom)
	}

	outcomes, err := group.CastVote(casey.ID, []domain.Ballot{{Nomination: domain.Ref{Number: 1}, Vote: domain.Yes}}, today.Add(5*time.Minute))
	if err != nil || len(outcomes) != 1 || !outcomes[0].Locks || group.IsAFK(casey.ID) {
		t.Fatalf("Casey voting on 1 must auto-return and lock 1, got %+v, %v", outcomes, err)
	}
	finalized, err := group.Finalize(alex.ID, []domain.Ref{{Number: 1}}, today.Add(5*time.Minute))
	if err != nil || len(finalized) != 1 || finalized[0].Status != domain.Certified {
		t.Fatalf("Finalize after Casey's vote must certify 1, got %+v, %v", finalized, err)
	}
}

func TestUnnamedVoteTargetsSingleActiveNominationWithAfkParked(t *testing.T) {
	settings := oneAtATime
	settings.Creator = alex.ID
	group := newGroup(t, settings)

	if _, err := group.Nominate(alex.ID, candidates(ada), today); err != nil {
		t.Fatal(err)
	}
	if _, err := group.CastVote(blair.ID, []domain.Ballot{{Vote: domain.Yes}}, today); err != nil {
		t.Fatal(err)
	}
	if _, err := group.MarkAFK(casey.ID, casey.ID, today); err != nil {
		t.Fatal(err)
	}
	if _, err := group.Nominate(alex.ID, candidates(grace), today.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !group.IsSingleActiveTarget(2) || group.IsSingleActiveTarget(1) {
		t.Fatalf("want nomination 2 as single active target, got 1=%v 2=%v", group.IsSingleActiveTarget(1), group.IsSingleActiveTarget(2))
	}

	outcomes, err := group.CastVote(blair.ID, []domain.Ballot{{Vote: domain.Yes}}, today.Add(2*time.Minute))
	if err != nil || len(outcomes) != 1 || outcomes[0].Number != 2 {
		t.Fatalf("unnamed vote from active Blair must count on #2, got %+v, %v", outcomes, err)
	}

	if _, err := group.Nominate(alex.ID, candidates(katherine), today.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := group.CastVote(blair.ID, []domain.Ballot{{Nomination: domain.Ref{Number: 3}, Vote: domain.Yes}}, today.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	_, err = group.CastVote(blair.ID, []domain.Ballot{{Vote: domain.No}}, today.Add(4*time.Minute))
	refused := refusal(t, err, domain.VoteNamesItsNomination)
	if !slices.Equal(refused.Numbers, []domain.NominationNumber{1, 2, 3}) {
		t.Fatalf("refusal when 0 active-waiting nominations must list open nominations [1 2 3], got %+v", refused.Numbers)
	}

	_, err = group.CastVote(casey.ID, []domain.Ballot{{Vote: domain.Yes}}, today.Add(5*time.Minute))
	refusal(t, err, domain.VoteNamesItsNomination)
	if !group.IsAFK(casey.ID) {
		t.Fatal("refused unnamed vote from AFK member must roll back AFK status cleanly")
	}

	single := newGroup(t, settings)
	if _, err := single.Nominate(alex.ID, candidates(ada), today); err != nil {
		t.Fatal(err)
	}
	if _, err := single.CastVote(blair.ID, []domain.Ballot{{Vote: domain.Yes}}, today); err != nil {
		t.Fatal(err)
	}
	if _, err := single.MarkAFK(casey.ID, casey.ID, today); err != nil {
		t.Fatal(err)
	}
	res, err := single.CastVote(casey.ID, []domain.Ballot{{Vote: domain.Yes}}, today.Add(time.Minute))
	if err != nil || len(res) != 1 || !res[0].Locks || single.IsAFK(casey.ID) {
		t.Fatalf("unnamed vote from returning Casey with 1 open nomination must count and lock, got %+v, %v", res, err)
	}
}

func TestFaceOffClosesEarlyOnlyOnClinchedGroupMajorityWhileAfk(t *testing.T) {
	t.Run("three member 2-0 clinches and closes after 1m", func(t *testing.T) {
		group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace)...)
		startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
		if _, err := group.MarkAFK(casey.ID, casey.ID, showTime); err != nil {
			t.Fatal(err)
		}
		at := showTime.Add(time.Minute)
		out1, err := group.CastFaceOffVote(alex.ID, 0, domain.ChoiceFirst, at)
		if err != nil || out1.AllVoted {
			t.Fatalf("first vote alone does not clinch: %+v, %v", out1, err)
		}
		out2, err := group.CastFaceOffVote(blair.ID, 0, domain.ChoiceFirst, at.Add(time.Second))
		if err != nil || !out2.AllVoted {
			t.Fatalf("2-0 in 3-member group with Casey AFK must clinch early close: %+v, %v", out2, err)
		}
		if _, closed, _ := group.CloseDueFaceOff(at.Add(59*time.Second), 1); closed {
			t.Fatal("must wait 1 minute after clinching")
		}
		closedOut, closed, err := group.CloseDueFaceOff(at.Add(time.Second+domain.ResultDelay), 1)
		if err != nil || !closed || closedOut.Winner != faceOffNumbered(t, group, 1).First {
			t.Fatalf("clinched face-off must close 1m later, got %+v closed=%v err=%v", closedOut, closed, err)
		}
	})

	t.Run("three member 1-1 split waits for AFK or 24h window", func(t *testing.T) {
		group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace)...)
		startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
		if _, err := group.MarkAFK(casey.ID, casey.ID, showTime); err != nil {
			t.Fatal(err)
		}
		at := showTime.Add(time.Minute)
		voteFaceOff(t, group, at, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceFirst, blair.ID: domain.ChoiceSecond})
		if fo := openFaceOff(t, group); !fo.AllVotedAt.IsZero() {
			t.Fatalf("1-1 split must not set AllVotedAt: %+v", fo)
		}
		if _, closed, _ := group.CloseDueFaceOff(at.Add(time.Hour), 1); closed {
			t.Fatal("1-1 split must stay open before 24h window")
		}
		refusal(t, group.AssertFaceOffClosedWhenDue(openFaceOff(t, group), at.Add(time.Hour)), domain.FaceOffClosedWhenDue)
		if _, closed, err := group.CloseDueFaceOff(showTime.Add(group.FaceOffWindow()), 1); err != nil || !closed {
			t.Fatalf("must close when 24h window expires, got closed=%v err=%v", closed, err)
		}
	})

	t.Run("active member 2-0 does not close early until AFK", func(t *testing.T) {
		group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace)...)
		startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
		at := showTime.Add(time.Minute)
		voteFaceOff(t, group, at, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceFirst, blair.ID: domain.ChoiceFirst})
		if fo := openFaceOff(t, group); !fo.AllVotedAt.IsZero() {
			t.Fatal("2-0 while Casey is active must wait for Casey")
		}
		afkOut, err := group.MarkAFK(casey.ID, casey.ID, at.Add(time.Minute))
		if err != nil || afkOut.ClinchedFaceOff != 1 || openFaceOff(t, group).AllVotedAt.IsZero() {
			t.Fatalf("MarkAFK after 2-0 must clinch face-off 1, got %+v, err=%v", afkOut, err)
		}
		if _, err := group.MarkBack(casey.ID, casey.ID); err != nil {
			t.Fatal(err)
		}
		if !openFaceOff(t, group).AllVotedAt.IsZero() {
			t.Fatal("MarkBack before close must clear AllVotedAt so Casey can vote")
		}
	})

	t.Run("changing clinched vote back to split clears AllVotedAt", func(t *testing.T) {
		group := awardGroup(t, awardSettings(domain.AwardPacingImmediate), nil, certifiedIn(novemberDay, ada, grace)...)
		startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
		if _, err := group.MarkAFK(casey.ID, casey.ID, showTime); err != nil {
			t.Fatal(err)
		}
		at := showTime.Add(time.Minute)
		voteFaceOff(t, group, at, map[domain.MemberID]domain.FaceOffChoice{alex.ID: domain.ChoiceFirst, blair.ID: domain.ChoiceFirst})
		if openFaceOff(t, group).AllVotedAt.IsZero() {
			t.Fatal("expected AllVotedAt set on 2-0")
		}
		if _, err := group.CastFaceOffVote(blair.ID, 0, domain.ChoiceSecond, at.Add(10*time.Second)); err != nil {
			t.Fatal(err)
		}
		if !openFaceOff(t, group).AllVotedAt.IsZero() {
			t.Fatal("changing vote from 2-0 to 1-1 must clear AllVotedAt")
		}
	})

	t.Run("four member group requires 3-0 not 2-1 to clinch", func(t *testing.T) {
		fourIDs := []domain.MemberID{alex.ID, blair.ID, casey.ID, devon.ID}
		history := certifiedIn(novemberDay, ada, grace)
		group, err := domain.NewGroup("group-four", fourIDs, awardSettings(domain.AwardPacingImmediate), personsOf(history), history, nil, nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		startShow(t, group, alex.ID, domain.AwardMonthly, "2026-11", showTime, 1)
		if _, err := group.MarkAFK(devon.ID, devon.ID, showTime); err != nil {
			t.Fatal(err)
		}
		at := showTime.Add(time.Minute)
		voteFaceOff(t, group, at, map[domain.MemberID]domain.FaceOffChoice{
			alex.ID:  domain.ChoiceFirst,
			blair.ID: domain.ChoiceFirst,
			casey.ID: domain.ChoiceSecond,
		})
		if !openFaceOff(t, group).AllVotedAt.IsZero() {
			t.Fatal("2-1 in 4-member group is not a majority of 4")
		}
		out, err := group.CastFaceOffVote(casey.ID, 0, domain.ChoiceFirst, at.Add(10*time.Second))
		if err != nil || !out.AllVoted {
			t.Fatalf("3-0 in 4-member group must clinch: %+v, %v", out, err)
		}
	})
}
