package domain

import "time"

type Rule string

const (
	GroupHasAtLeastTwoMembers                  Rule = "group-has-at-least-two-members"
	AtLeastTwoActiveMembers                    Rule = "at-least-two-active-members"
	AfkMarkedOnlyBySelfOrCreator               Rule = "afk-marked-only-by-self-or-creator"
	BackMarkedOnlyBySelfOrCreator              Rule = "back-marked-only-by-self-or-creator"
	VoteReturnsAfkMember                       Rule = "vote-returns-afk-member"
	OneOpenNominationPerPerson                 Rule = "one-open-nomination-per-person"
	CertifiedByUnanimousYes                    Rule = "certified-by-unanimous-yes"
	OpenNominationsWithinGroupLimit            Rule = "open-nominations-within-group-limit"
	OpenNominationsWithinMemberLimit           Rule = "open-nominations-within-member-limit"
	NominationsPerMessageWithinLimit           Rule = "nominations-per-message-within-limit"
	MessageNominatesAllOrNone                  Rule = "message-nominates-all-or-none"
	RenominatedOnlyThroughRenomination         Rule = "renominated-only-through-renomination"
	RenominatedOnlyWhenRejected                Rule = "renominated-only-when-rejected"
	RenominatedOnlyWhenGroupAllows             Rule = "renominated-only-when-group-allows"
	RenominatedWithinRenominationLimit         Rule = "renominated-within-renomination-limit"
	BannedPersonNeverRenominated               Rule = "banned-person-never-renominated"
	FinalRejectionBansRenomination             Rule = "final-rejection-bans-renomination"
	PhotosSearchedAtMostOncePerNomination      Rule = "photos-searched-at-most-once-per-nomination"
	VoteNamesItsNomination                     Rule = "vote-names-its-nomination"
	VotesChangeUntilTheLastVote                Rule = "votes-change-until-the-last-vote"
	RemovedReactionClearsOnlyItsVote           Rule = "removed-reaction-clears-only-its-vote"
	FinalizedOnlyWhenAllVotesAreIn             Rule = "finalized-only-when-all-votes-are-in"
	FinalizedEarlyOnlyByNominator              Rule = "finalized-early-only-by-nominator"
	FinalizedAMinuteAfterTheLastVote           Rule = "finalized-a-minute-after-the-last-vote"
	OneShamePerMemberPerNomination             Rule = "one-shame-per-member-per-nomination"
	ShameNamesItsNomination                    Rule = "shame-names-its-nomination"
	ShameOnlyMembers                           Rule = "shame-only-members"
	NoSelfShame                                Rule = "no-self-shame"
	NothingToShame                             Rule = "nothing-to-shame"
	UnknownNomination                          Rule = "unknown-nomination"
	NominationClosed                           Rule = "nomination-closed"
	NoOpenNomination                           Rule = "no-open-nomination"
	CloseSpellingNamesOnlyAnOpenNomination     Rule = "close-spelling-names-only-an-open-nomination"
	CloseSpellingNamesOneNomination            Rule = "close-spelling-names-one-nomination"
	OnePendingNameFixPerPerson                 Rule = "one-pending-name-fix-per-person"
	NameFixedOnlyWhenGroupAllows               Rule = "name-fixed-only-when-group-allows"
	NameFixedOnlyWhenEnoughMembersAgree        Rule = "name-fixed-only-when-enough-members-agree"
	NameFixedOncePerPerson                     Rule = "name-fixed-once-per-person"
	NameFixNeverTakesAnotherPersonsSpelling    Rule = "name-fix-never-takes-another-persons-spelling"
	EarlierSpellingsStillNameThePerson         Rule = "earlier-spellings-still-name-the-person"
	NameFixStoppedWhenAgreementIsOutOfReach    Rule = "name-fix-stopped-when-agreement-is-out-of-reach"
	NameFixLapsesAfterTheNameFixWindow         Rule = "name-fix-lapses-after-the-name-fix-window"
	NameFixWithdrawnByItsProposer              Rule = "name-fix-withdrawn-by-its-proposer"
	NoPendingNameFix                           Rule = "no-pending-name-fix"
	NameUnchanged                              Rule = "name-unchanged"
	WhoSearchesWithinDailyLimit                Rule = "who-searches-within-daily-limit"
	PublicFigureSpelledAsAPersonIsThatPerson   Rule = "public-figure-spelled-as-a-person-is-that-person"
	SameCheckOnlyWhenGroupAllows               Rule = "same-check-only-when-group-allows"
	SameCheckComparesDistinctPersons           Rule = "same-check-compares-distinct-persons"
	OneActiveSameCheckPerPair                  Rule = "one-active-same-check-per-pair"
	NoPendingSameCheck                         Rule = "no-pending-same-check"
	NominationMerged                           Rule = "nomination-merged"
	MergedPersonKeepsEarlierStanding           Rule = "merged-person-keeps-earlier-standing"
	PriorNoVoterConfirmsSamePerson             Rule = "prior-no-voter-confirms-same-person"
	DuplicateNominatorConfirmsSamePerson       Rule = "duplicate-nominator-confirms-same-person"
	DuplicateNominatorNoNeverStopsSameCheck    Rule = "duplicate-nominator-no-never-stops-same-check"
	SameCheckStoppedWhenAgreementIsOutOfReach  Rule = "same-check-stopped-when-agreement-is-out-of-reach"
	SameCheckLapsesAfterTheSamePersonWindow    Rule = "same-check-lapses-after-the-same-person-window"
	WhoLikeNominatesOnlyForTheSearcher         Rule = "who-like-nominates-only-for-the-searcher"
	WhoLikeNominatesAfterTheDelay              Rule = "who-like-nominates-after-the-delay"
	OneActiveAwardShowPerGroup                 Rule = "one-active-award-show-per-group"
	OneOpenFaceOffPerAwardShow                 Rule = "one-open-face-off-per-award-show"
	OneCompletedAwardShowPerPeriod             Rule = "one-completed-award-show-per-period"
	FaceOffWindowAtLeastOneHour                Rule = "face-off-window-at-least-one-hour"
	AwardShowNeedsAtLeastTwoEntrants           Rule = "award-show-needs-at-least-two-entrants"
	AwardShowEntersOnlyCertifiedPersons        Rule = "award-show-enters-only-certified-persons"
	YearlyAwardShowEntersMonthlyChampions      Rule = "yearly-award-show-enters-monthly-champions"
	OnDemandAwardShowStartedOnlyByCreator      Rule = "on-demand-award-show-started-only-by-creator"
	AwardShowCancelledOnlyByCreator            Rule = "award-show-cancelled-only-by-creator"
	ScheduledFaceOffOpensWhenDue               Rule = "scheduled-face-off-opens-when-due"
	FaceOffVotesChangeUntilClose               Rule = "face-off-votes-change-until-close"
	RemovedFaceOffReactionClearsOnlyItsVote    Rule = "removed-face-off-reaction-clears-only-its-vote"
	FaceOffClosedWhenDue                       Rule = "face-off-closed-when-due"
	FaceOffDecidedByMajority                   Rule = "face-off-decided-by-majority"
	CreatorVoteBreaksFaceOffTie                Rule = "creator-vote-breaks-face-off-tie"
	ChampionMediaCreatedAtMostOncePerAwardShow Rule = "champion-media-created-at-most-once-per-award-show"
	NoActiveAwardShow                          Rule = "no-active-award-show"
	NoOpenFaceOff                              Rule = "no-open-face-off"
	NoWaitingFaceOff                           Rule = "no-waiting-face-off"
	AwardShowNotReady                          Rule = "award-show-not-ready"
	FaceOffCaseOnlyWhenGroupAllows             Rule = "face-off-case-only-when-group-allows"
	FaceOffCaseOnlyWhileOpen                   Rule = "face-off-case-only-while-open"
	FaceOffCaseMadeAtMostOnce                  Rule = "face-off-case-made-at-most-once"
)

type Refusal struct {
	Rule        Rule
	Member      MemberID
	Numbers     []NominationNumber
	Ref         Ref
	Limit       int
	Used        int
	Room        int
	Renominable bool
	Fix         NameFixNumber
	SameCheck   SameCheckNumber
	Next        time.Time
	AwardShow   AwardShowNumber
	FaceOff     FaceOffNumber
	Case        CaseNumber
	CaseStatus  CaseStatus
	Period      string
}

func (r Refusal) Error() string {
	return "refused by " + string(r.Rule)
}
