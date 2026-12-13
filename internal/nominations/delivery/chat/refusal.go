package chat

import (
	"fmt"
	"strconv"

	"gentalent/internal/nominations/domain"
)

func (w wording) refusal(r domain.Refusal) (string, bool) {
	first := domain.NominationNumber(0)
	if len(r.Numbers) > 0 {
		first = r.Numbers[0]
	}
	members := len(w.bot.config.Members)
	v := w.bot.config.votePrefix()
	switch r.Rule {
	case domain.OneOpenNominationPerPerson:
		if r.Ref.Person != "" {
			return "Named twice in this message: " + w.named(r.Ref) + ".", true
		}
		return lines("Already nominated: "+w.name(first)+", "+w.votesIn(w.nomination(first)), "Vote with "+v+"Y or "+v+"N."), true
	case domain.OpenNominationsWithinGroupLimit:
		if len(r.Numbers) == 1 {
			nomination := w.nomination(first)
			return fmt.Sprintf("Finish voting on %s first (%d/%d votes in). Respond with %sY or %sN.", w.name(first), len(nomination.Votes), members, v, v), true
		}
		return sections(lines(append([]string{fmt.Sprintf("Finish voting first: the Group's limit is %d open Nominations.", r.Limit)}, w.listed(r.Numbers)...)...),
			fmt.Sprintf("Vote by number: %sY %d or %sN %d", v, first, v, first)), true
	case domain.OpenNominationsWithinMemberLimit:
		return lines(append([]string{fmt.Sprintf("You already have %d open Nominations, your limit.", len(r.Numbers))}, w.listed(r.Numbers)...)...), true
	case domain.NominationsPerMessageWithinLimit:
		return fmt.Sprintf("At most %d people can be nominated in one message.", r.Limit), true
	case domain.MessageNominatesAllOrNone:
		return fmt.Sprintf("Only %d more can be nominated right now, so nobody was.", r.Room), true
	case domain.RenominatedOnlyThroughRenomination:
		return w.alreadyDecided(w.nomination(first), r.Renominable), true
	case domain.RenominatedOnlyWhenRejected:
		if len(r.Numbers) == 0 {
			name := w.named(r.Ref)
			return "Never nominated: " + name + ". Nominate: !gt " + name + ". Pitch", true
		}
		if nomination := w.nomination(first); nomination.Open() {
			return lines("Already nominated: "+w.name(first)+", "+w.votesIn(nomination), "Vote with "+v+"Y or "+v+"N."), true
		}
		return "Already a Generational Talent: " + w.name(first) + ".", true
	case domain.RenominatedOnlyWhenGroupAllows:
		return "Renomination is turned off for this Group.", true
	case domain.BannedPersonNeverRenominated:
		if len(r.Numbers) == 0 {
			return w.canonicalPerson(r.Ref.Person) + " is banned from renomination and can't be renominated again.", true
		}
		return w.name(first) + " is banned from renomination and can't be renominated again.", true
	case domain.RenominatedWithinRenominationLimit:
		if len(r.Numbers) == 0 {
			return fmt.Sprintf("No renominations left for %s (%d/%d used). They can't be renominated again.", w.canonicalPerson(r.Ref.Person), r.Used, r.Limit), true
		}
		return fmt.Sprintf("No renominations left for %s (%d/%d used). They can't be renominated again.", w.name(first), r.Used, r.Limit), true
	case domain.PhotosSearchedAtMostOncePerNomination:
		nomination := w.nomination(first)
		if w.bot.config.SingleBangAI {
			return lines("Already nominated: "+w.name(first)+", "+w.votesIn(nomination), "Photos were already requested for "+w.name(first)+". Vote with "+v+"Y or "+v+"N."), true
		}
		return fmt.Sprintf("Photos were already requested for %s (%d/%d votes in). Respond with %sY or %sN.", w.name(first), len(nomination.Votes), members, v, v), true
	case domain.VoteNamesItsNomination, domain.CloseSpellingNamesOneNomination:
		return lines(append([]string{fmt.Sprintf("Several Nominations are open. Name one, e.g. %sY %d", v, first)}, w.listed(r.Numbers)...)...), true
	case domain.VotesChangeUntilTheLastVote:
		nomination := w.nomination(first)
		return lines(fmt.Sprintf("Voting is locked: %d/%d votes are in on %s.", members, members, w.name(first)),
			"Result in under a minute, or "+w.member(nomination.Nominator)+" can send !final."), true
	case domain.FinalizedOnlyWhenAllVotesAreIn:
		return lines(append([]string{fmt.Sprintf("All %d votes must be in before finalizing.", members)}, w.listed(r.Numbers)...)...), true
	case domain.FinalizedEarlyOnlyByNominator:
		nominator := w.nomination(first).Nominator
		return fmt.Sprintf("Only %s (the initial nominator) can finalize %s early with !final.", w.member(nominator), w.name(first)), true
	case domain.OneShamePerMemberPerNomination:
		return "You already used your shame for " + w.name(first) + ".", true
	case domain.ShameNamesItsNomination:
		return lines(append([]string{fmt.Sprintf("Several Nominations are open. Name one, e.g. !gtshame @Name %d reason", first)}, w.listed(r.Numbers)...)...), true
	case domain.ShameOnlyMembers:
		return "You can only shame someone in this group.", true
	case domain.NoSelfShame:
		return "You can't shame yourself.", true
	case domain.NothingToShame:
		return "There's no nominee to shame anyone over yet.", true
	case domain.UnknownNomination:
		return noNomination(strconv.Itoa(int(r.Ref.Number))), true
	case domain.NominationClosed:
		return "Finished already: " + w.name(first) + ".", true
	case domain.NominationMerged:
		if target, ok := w.latestOf(r.Ref.Person); ok {
			return fmt.Sprintf("Merged into %s.", w.name(target.Number)), true
		}
		return fmt.Sprintf("Merged into %s.", w.person(r.Ref.Person)), true
	case domain.NoOpenNomination:
		return "No open Nomination for " + w.person(r.Ref.Person) + ".", true
	case domain.CloseSpellingNamesOnlyAnOpenNomination:
		if len(r.Ref.Close) == 0 {
			return "", false
		}
		return "No open Nomination for " + w.person(r.Ref.Close[0]) + ".", true
	case domain.NameFixedOnlyWhenGroupAllows:
		return "Name fixes are turned off for this Group.", true
	case domain.NameFixedOncePerPerson:
		return w.name(first) + " already had their one name fix.", true
	case domain.NameFixNeverTakesAnotherPersonsSpelling:
		if len(r.Numbers) == 0 {
			return "That spelling already names someone else. Pick a different spelling.", true
		}
		return "That spelling already names " + w.name(first) + ". Pick a different spelling.", true
	case domain.OnePendingNameFixPerPerson:
		return w.pendingNameFix(r.Fix), true
	case domain.NameUnchanged:
		return w.name(first) + " is already spelled that way.", true
	case domain.WhoSearchesWithinDailyLimit:
		return w.whoLimitReached(r), true
	case domain.NoPendingNameFix:
		return "No fix is waiting for " + w.name(first) + ". Propose one: !gtfix " + strconv.Itoa(int(first)) + " Correct Name", true
	case domain.SameCheckOnlyWhenGroupAllows:
		return "Same person checks are turned off for this Group.", true
	case domain.SameCheckComparesDistinctPersons:
		if len(r.Numbers) > 0 {
			return fmt.Sprintf("%s is already one person.", w.name(r.Numbers[0])), true
		}
		return "Pick two different people to compare.", true
	case domain.OneActiveSameCheckPerPair:
		return w.pendingSameCheck(r.SameCheck), true
	case domain.NoPendingSameCheck:
		return fmt.Sprintf("No same check #%d is waiting.", r.SameCheck), true
	case domain.OneActiveAwardShowPerGroup:
		if show, ok := w.group.AwardShow(r.AwardShow); ok {
			return fmt.Sprintf("An award show is already running (%s). Check !gtawards or cancel it with !gtawards cancel.", awardShowTitle(show.Kind, show.Period)), true
		}
		return "An award show is already running. Check !gtawards.", true
	case domain.OneOpenFaceOffPerAwardShow:
		if faceOff, ok := w.group.FaceOff(r.FaceOff); ok {
			return fmt.Sprintf("A face-off is already open: #1 %s vs #2 %s. Vote with %s1 or %s2.", w.canonicalPerson(faceOff.First), w.canonicalPerson(faceOff.Second), v, v), true
		}
		return "A face-off is already open. Check !gtawards.", true
	case domain.OneCompletedAwardShowPerPeriod:
		if show, ok := w.group.AwardShow(r.AwardShow); ok && show.Champion != "" {
			return fmt.Sprintf("%s already crowned a Champion: %s.", awardShowTitle(show.Kind, show.Period), w.canonicalPerson(show.Champion)), true
		}
		if r.Period != "" {
			return fmt.Sprintf("The %s award show already finished.", literal(r.Period)), true
		}
		return "That award show period already finished.", true
	case domain.AwardShowNeedsAtLeastTwoEntrants:
		if r.Room == 1 {
			return "An award show needs at least 2 eligible certified Generational Talents (only 1 is eligible).", true
		}
		return fmt.Sprintf("An award show needs at least 2 eligible certified Generational Talents (%d eligible).", r.Room), true
	case domain.AwardShowEntersOnlyCertifiedPersons:
		return "Only certified Generational Talents can enter an award show.", true
	case domain.YearlyAwardShowEntersMonthlyChampions:
		return "A yearly award show only enters that year's completed monthly Champions.", true
	case domain.OnDemandAwardShowStartedOnlyByCreator:
		if creator := w.group.Creator(); creator != "" {
			return fmt.Sprintf("Only %s can start an award show.", w.member(creator)), true
		}
		return "Only the Group creator can start an award show.", true
	case domain.AwardShowCancelledOnlyByCreator:
		if creator := w.group.Creator(); creator != "" {
			return fmt.Sprintf("Only %s can cancel an award show.", w.member(creator)), true
		}
		return "Only the Group creator can cancel an award show.", true
	case domain.ScheduledFaceOffOpensWhenDue:
		return "The next face-off isn't scheduled to open yet. Send !gtawards next to open it now.", true
	case domain.FaceOffVotesChangeUntilClose:
		return "Voting on this face-off is closed.", true
	case domain.NoActiveAwardShow:
		return "No award show is running right now.", true
	case domain.NoOpenFaceOff:
		return "No face-off is open right now. Check !gtawards or send !gtawards next.", true
	case domain.NoWaitingFaceOff:
		return "No face-off is waiting to open right now.", true
	case domain.AwardShowNotReady:
		return "The next face-off isn't ready yet.", true
	case domain.FaceOffClosedWhenDue:
		return "The current face-off isn't due to close yet.", true
	case domain.ChampionMediaCreatedAtMostOncePerAwardShow:
		return "Champion media was already created for that award show.", true
	case domain.FaceOffCaseOnlyWhenGroupAllows:
		return "Making the case for face-offs is turned off for this Group.", true
	case domain.FaceOffCaseOnlyWhileOpen:
		return "No face-off is open right now. Check !gtawards or send !gtawards next.", true
	case domain.FaceOffCaseMadeAtMostOnce:
		if r.CaseStatus == domain.CaseRequested || r.CaseStatus == domain.CaseCreating {
			return "Already making the case for this face-off. The answer follows here.", true
		}
		return "A case was already made for this face-off.", true
	case domain.AtLeastTwoActiveMembers:
		return "At least 2 active Members are required.", true
	case domain.AfkMarkedOnlyBySelfOrCreator:
		if creator := w.group.Creator(); creator != "" {
			return fmt.Sprintf("Only %s or %s can mark %s AFK.", w.member(r.Member), w.member(creator), w.member(r.Member)), true
		}
		return fmt.Sprintf("Only %s can mark %s AFK.", w.member(r.Member), w.member(r.Member)), true
	case domain.BackMarkedOnlyBySelfOrCreator:
		if creator := w.group.Creator(); creator != "" {
			return fmt.Sprintf("Only %s or %s can mark %s back.", w.member(r.Member), w.member(creator), w.member(r.Member)), true
		}
		return fmt.Sprintf("Only %s can mark %s back.", w.member(r.Member), w.member(r.Member)), true
	case domain.VoteReturnsAfkMember:
		return fmt.Sprintf("%s is back from AFK.", w.member(r.Member)), true
	}
	return "", false
}

func (w wording) alreadyDecided(latest domain.Nomination, renominable bool) string {
	if (domain.GenerationalTalent{}).SatisfiedBy(latest.Status) {
		return "Already a Generational Talent: " + w.name(latest.Number) + "."
	}
	if renominable {
		return lines("Rejected before: "+w.name(latest.Number)+".", "Renominate: !gtrenominate "+w.person(latest.Person)+". Pitch")
	}
	if w.bot.config.Settings.AllowRenomination {
		return "Rejected before: " + w.name(latest.Number) + ". They can't be renominated again."
	}
	return "Rejected before: " + w.name(latest.Number) + ". They can't be nominated again."
}
