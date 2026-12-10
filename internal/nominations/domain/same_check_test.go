package domain_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"gentalent/internal/nominations/domain"
)

func sameSettings(mode domain.SamePersonMode, percentage int) domain.Settings {
	return domain.Settings{
		GroupOpenNominationLimit:      3,
		MemberOpenNominationLimit:     2,
		SingleMessageNominationLimit:  3,
		AllowRenomination:             true,
		AllowNameFixes:                true,
		NameFixAgreementPercentage:    100,
		NameFixWindow:                 24 * time.Hour,
		SamePersonMode:                mode,
		SamePersonAgreementPercentage: percentage,
		SamePersonWindow:              24 * time.Hour, FaceOffWindow: 24 * time.Hour, RenominationLimit: 1,
	}
}

var (
	adaAlt   = domain.Person{ID: "adalov", Name: "Ada Lovlace"}
	graceAlt = domain.Person{ID: "gracehop", Name: "Grace Hoper"}
	juno     = domain.Person{ID: "junovale", Name: "Juno Vale"}
	remy     = domain.Person{ID: "remyquill", Name: "Remy Quill"}
)

func TestOneActiveSameCheckPerPair(t *testing.T) {
	group := newGroup(t, sameSettings(domain.SameModeVote, 100), open(1, ada, alex), open(2, adaAlt, blair), open(3, juno, casey))
	first, err := group.ProposeSameCheck(casey.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	if err != nil {
		t.Fatalf("ProposeSameCheck: %v", err)
	}
	_, err = group.ProposeSameCheck(alex.ID, domain.Ref{Number: 2}, domain.Ref{Number: 1}, today)
	if refused := refusal(t, err, domain.OneActiveSameCheckPerPair); refused.SameCheck != first.Number {
		t.Fatalf("expected existing check %d, got %+v", first.Number, refused)
	}

	if _, _, err := group.RejectSameCheck(casey.ID, first.Number, today.Add(time.Minute)); err != nil {
		t.Fatalf("RejectSameCheck withdraw: %v", err)
	}
	second, err := group.ProposeSameCheck(alex.ID, domain.Ref{Number: 2}, domain.Ref{Number: 1}, today.Add(2*time.Minute))
	if err != nil || second.Number != 2 {
		t.Fatalf("new check after ended check: %+v, %v", second, err)
	}

	aiGroup := newGroup(t, sameSettings(domain.SameModeAI, 100), open(1, ada, alex), open(2, adaAlt, blair), open(3, juno, casey))
	if _, err := aiGroup.ProposeSameCheck(casey.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today); err != nil {
		t.Fatal(err)
	}
	if _, err := aiGroup.ProposeSameCheck(casey.ID, domain.Ref{Number: 1}, domain.Ref{Number: 3}, today); err != nil {
		t.Fatal(err)
	}
	if _, err := aiGroup.ProposeSameCheck(casey.ID, domain.Ref{Number: 2}, domain.Ref{Number: 3}, today); err != nil {
		t.Fatal(err)
	}
	if _, err := aiGroup.ClaimSameChecks(); err != nil {
		t.Fatal(err)
	}
	if resolved, err := aiGroup.ResolveSameCheck(1, true, "Same pioneer.", "fake:test", today.Add(time.Minute)); err != nil || resolved.Status != domain.SameMerged {
		t.Fatalf("resolving pair 1-2 with concurrent 1-3 and 2-3 running: %+v, %v", resolved, err)
	}
	if resolved2, err := aiGroup.ResolveSameCheck(2, true, "Same pioneer.", "fake:test", today.Add(2*time.Minute)); err != nil || resolved2.Status != domain.SameMerged {
		t.Fatalf("resolving pair 1-3 merges juno into ada: %+v, %v", resolved2, err)
	}
	if stopped, err := aiGroup.ResolveSameCheck(3, true, "Same pioneer.", "fake:test", today.Add(3*time.Minute)); err != nil || stopped.Status != domain.SameStopped {
		t.Fatalf("already-merged pair 2-3 stops cleanly: %+v, %v", stopped, err)
	}
}

func TestSamePersonAgreementPercentageWithinRange(t *testing.T) {
	for _, percentage := range []int{-1, 0, 101} {
		var out domain.SameAgreementPercentageOutOfRange
		if _, err := loaded(sameSettings(domain.SameModeVote, percentage)); !errors.As(err, &out) || out.Value != percentage {
			t.Fatalf("percentage %d: %v", percentage, err)
		}
	}
	for _, percentage := range []int{1, 100} {
		if _, err := loaded(sameSettings(domain.SameModeVote, percentage)); err != nil {
			t.Fatalf("percentage %d: %v", percentage, err)
		}
	}
}

func TestSamePersonWindowAtLeastOneHour(t *testing.T) {
	settings := sameSettings(domain.SameModeVote, 100)
	settings.SamePersonWindow = time.Hour - time.Second
	var below domain.SamePersonWindowBelowAnHour
	if _, err := loaded(settings); !errors.As(err, &below) {
		t.Fatalf("window under an hour: %v", err)
	}
	settings.SamePersonWindow = time.Hour
	if _, err := loaded(settings); err != nil {
		t.Fatalf("one-hour window: %v", err)
	}
}

func TestSameCheckOnlyWhenGroupAllows(t *testing.T) {
	group := newGroup(t, sameSettings(domain.SameModeOff, 100), open(1, ada, alex), open(2, adaAlt, blair))
	_, err := group.ProposeSameCheck(casey.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	refusal(t, err, domain.SameCheckOnlyWhenGroupAllows)
}

func TestSameCheckComparesDistinctPersons(t *testing.T) {
	group := newGroup(t, sameSettings(domain.SameModeAI, 100), finalized(1, ada, domain.Rejected), open(2, ada, blair))
	_, err := group.ProposeSameCheck(casey.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	refusal(t, err, domain.SameCheckComparesDistinctPersons)
	_, err = group.ProposeSameCheck(casey.ID, domain.Ref{Person: ada.ID}, domain.Ref{Number: 2}, today)
	refusal(t, err, domain.SameCheckComparesDistinctPersons)
}

func TestMergedPersonKeepsEarlierStanding(t *testing.T) {
	rejectedFirst := finalized(1, ada, domain.Rejected)
	openDuplicate := open(2, adaAlt, blair)
	pendingFix := domain.NameFix{
		Number:     1,
		Nomination: 2,
		Person:     adaAlt.ID,
		From:       adaAlt.Name,
		To:         "Ada Lovelace",
		Spelling:   spelling("Ada Lovelace"),
		Proposer:   blair.ID,
		Answers:    map[domain.MemberID]domain.Vote{blair.ID: domain.Yes},
		ProposedAt: monday,
		Status:     domain.NameFixPending,
	}
	cast[ada.ID] = ada
	cast[adaAlt.ID] = adaAlt
	group, err := domain.NewGroup(
		"group-test",
		memberIDs,
		sameSettings(domain.SameModeAI, 100),
		[]domain.Person{
			{ID: ada.ID, Name: ada.Name, Spellings: []domain.Spelling{spelling(ada.Name)}},
			{ID: adaAlt.ID, Name: adaAlt.Name, Spellings: []domain.Spelling{spelling(adaAlt.Name)}},
		},
		[]domain.Nomination{rejectedFirst, openDuplicate},
		nil,
		[]domain.NameFix{pendingFix},
		nil,
		nil,
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	check, err := group.ProposeSameCheck(casey.ID, domain.Ref{Number: 2}, domain.Ref{Number: 1}, today)
	if err != nil {
		t.Fatal(err)
	}
	if check.Original != ada.ID || check.Duplicate != adaAlt.ID {
		t.Fatalf("earlier person stays original regardless of argument order: %+v", check)
	}
	if _, err := group.ClaimSameChecks(); err != nil {
		t.Fatal(err)
	}
	resolved, err := group.ResolveSameCheck(check.Number, true, "Misspelling of Ada Lovelace.", "fake:test", today.Add(time.Minute))
	if err != nil || resolved.Status != domain.SameMerged {
		t.Fatalf("ResolveSameCheck: %+v, %v", resolved, err)
	}
	if openCount := len(group.Open()); openCount != 0 {
		t.Fatalf("merging an open duplicate closes its open slot, got %d open", openCount)
	}
	if got := group.Spellings()[spelling(adaAlt.Name)]; got != ada.ID {
		t.Fatalf("duplicate spelling transfers permanently to original, got %q", got)
	}
	if nom2, _ := group.Nomination(2); nom2.MergedInto != ada.ID || nom2.Open() {
		t.Fatalf("duplicate nomination marked merged: %+v", nom2)
	}
	if orig, _ := group.Person(ada.ID); orig.Name != ada.Name {
		t.Fatalf("original keeps display name, got %q", orig.Name)
	}
	if nom1, _ := group.Nomination(1); nom1.Status != domain.Rejected {
		t.Fatalf("original standing kept as rejected, got %s", nom1.Status)
	}
	if fix, _ := group.NameFix(1); fix.Status != domain.NameFixStopped {
		t.Fatalf("pending name fix on duplicate stopped on merge, got %+v", fix)
	}
	if _, err := group.Nominate(blair.ID, candidates(grace), today.Add(2*time.Minute)); err != nil {
		t.Fatalf("member open limit freed when duplicate merged: %v", err)
	}
	_, err = group.Nominate(alex.ID, []domain.Candidate{{Spelling: spelling(adaAlt.Name), Name: adaAlt.Name}}, today.Add(3*time.Minute))
	refusal(t, err, domain.RenominatedOnlyThroughRenomination)
	if _, err := group.ProposeNameFix(alex.ID, domain.NameFixProposal{Nomination: 1, Name: "Ada Augusta Lovelace", Spelling: spelling("Ada Augusta Lovelace")}, today.Add(4*time.Minute)); err != nil {
		t.Fatalf("original name fix still available and untouched: %v", err)
	}

	certifiedGroup := newGroup(t, sameSettings(domain.SameModeAI, 100), finalized(1, katherine, domain.Certified), finalized(2, dorothy, domain.Rejected))
	c, err := certifiedGroup.ProposeSameCheck(blair.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := certifiedGroup.ClaimSameChecks(); err != nil {
		t.Fatal(err)
	}
	if _, err := certifiedGroup.ResolveSameCheck(c.Number, true, "Same.", "fake:test", today.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n1, _ := certifiedGroup.Nomination(1); n1.Status != domain.Certified {
		t.Fatalf("certified standing preserved, got %s", n1.Status)
	}
}

func TestPriorNoVoterConfirmsSamePerson(t *testing.T) {
	group := newGroup(t, sameSettings(domain.SameModeVote, 100), finalized(1, ada, domain.Rejected), open(2, adaAlt, blair))
	check, err := group.ProposeSameCheck(alex.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	if err != nil || check.Status != domain.SamePending {
		t.Fatalf("alex voted yes on earlier nomination so vote mode waits: %+v, %v", check, err)
	}
	merged, err := group.AgreeToSameCheck(casey.ID, check.Number, today.Add(time.Minute))
	if err != nil || merged.Status != domain.SameMerged {
		t.Fatalf("casey voted No on earlier rejected nomination so agreeing merges immediately: %+v, %v", merged, err)
	}
}

func TestDuplicateNominatorConfirmsSamePerson(t *testing.T) {
	group := newGroup(t, sameSettings(domain.SameModeVote, 100), finalized(1, ada, domain.Certified), open(2, adaAlt, blair))
	check, err := group.ProposeSameCheck(casey.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	if err != nil || check.Status != domain.SamePending {
		t.Fatalf("casey is not duplicate nominator so check waits: %+v, %v", check, err)
	}
	merged, err := group.AgreeToSameCheck(blair.ID, check.Number, today.Add(time.Minute))
	if err != nil || merged.Status != domain.SameMerged {
		t.Fatalf("duplicate nominator agreeing merges immediately: %+v, %v", merged, err)
	}

	second := newGroup(t, sameSettings(domain.SameModeVote, 100), finalized(1, grace, domain.Certified), open(2, graceAlt, blair))
	immediate, err := second.ProposeSameCheck(blair.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	if err != nil || immediate.Status != domain.SameMerged {
		t.Fatalf("duplicate nominator proposing merges immediately: %+v, %v", immediate, err)
	}
}

func TestDuplicateNominatorNoNeverStopsSameCheck(t *testing.T) {
	group := newGroup(t, sameSettings(domain.SameModeVote, 100), finalized(1, ada, domain.Certified), open(2, adaAlt, blair))
	check, err := group.ProposeSameCheck(alex.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	if err != nil {
		t.Fatal(err)
	}
	stillPending, ignoredNo, err := group.RejectSameCheck(blair.ID, check.Number, today.Add(time.Minute))
	if err != nil || !ignoredNo || !stillPending.Pending() {
		t.Fatalf("duplicate nominator No never stops the check: %+v, ignored=%v, err=%v", stillPending, ignoredNo, err)
	}
	merged, err := group.AgreeToSameCheck(casey.ID, check.Number, today.Add(2*time.Minute))
	if err != nil || merged.Status != domain.SameMerged {
		t.Fatalf("other non-conflicted eligible member (2 of 2) merges despite duplicate nominator No: %+v, %v", merged, err)
	}

	fourMembers := []domain.MemberID{alex.ID, blair.ID, casey.ID, devon.ID}
	cast[remy.ID] = remy
	cast[graceAlt.ID] = graceAlt
	groupWithdrawing, err := domain.NewGroup(
		"group-withdraw",
		fourMembers,
		sameSettings(domain.SameModeVote, 50),
		[]domain.Person{
			{ID: remy.ID, Name: remy.Name, Spellings: []domain.Spelling{spelling(remy.Name)}},
			{ID: graceAlt.ID, Name: graceAlt.Name, Spellings: []domain.Spelling{spelling(graceAlt.Name)}},
		},
		[]domain.Nomination{finalized(1, remy, domain.Certified), open(3, graceAlt, blair)},
		nil, nil, nil, nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	c, err := groupWithdrawing.ProposeSameCheck(casey.ID, domain.Ref{Number: 1}, domain.Ref{Number: 3}, today)
	if err != nil || !c.Pending() {
		t.Fatalf("expected pending check requiring 2 of 3 eligible, got %+v, %v", c, err)
	}
	withdrawn, ignoredNo, err := groupWithdrawing.RejectSameCheck(casey.ID, c.Number, today.Add(time.Minute))
	if err != nil || ignoredNo || withdrawn.Status != domain.SameWithdrawn {
		t.Fatalf("proposer No withdraws: %+v, ignored=%v, err=%v", withdrawn, ignoredNo, err)
	}
}

func TestSameCheckStoppedWhenAgreementIsOutOfReach(t *testing.T) {
	group := newGroup(t, sameSettings(domain.SameModeVote, 100), finalized(1, ada, domain.Certified), open(2, adaAlt, blair))
	check, err := group.ProposeSameCheck(alex.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	if err != nil {
		t.Fatal(err)
	}
	outcomes, err := group.CountSameCheckReactions(check.Number, map[domain.MemberID]domain.Vote{casey.ID: domain.No}, today.Add(time.Minute))
	if err != nil || len(outcomes) != 1 || outcomes[0].Status != domain.SameStopped {
		t.Fatalf("casey reaction No stops 100%% vote check immediately: %+v, %v", outcomes, err)
	}
	if got, _ := group.SameCheck(outcomes[0].Check); got.Status != domain.SameStopped {
		t.Fatalf("expected SameCheck %d to be stopped, got %+v", outcomes[0].Check, got)
	}

	fourMembers := []domain.MemberID{alex.ID, blair.ID, casey.ID, devon.ID}
	cast[ada.ID] = ada
	cast[adaAlt.ID] = adaAlt
	fourGroup, err := domain.NewGroup(
		"group-four",
		fourMembers,
		sameSettings(domain.SameModeVote, 67),
		[]domain.Person{
			{ID: ada.ID, Name: ada.Name, Spellings: []domain.Spelling{spelling(ada.Name)}},
			{ID: adaAlt.ID, Name: adaAlt.Name, Spellings: []domain.Spelling{spelling(adaAlt.Name)}},
		},
		[]domain.Nomination{finalized(1, ada, domain.Certified), open(2, adaAlt, blair)},
		nil, nil, nil, nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	fourCheck, err := fourGroup.ProposeSameCheck(alex.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	if err != nil || fourCheck.Status != domain.SamePending {
		t.Fatal(err)
	}
	stopped, _, err := fourGroup.RejectSameCheck(casey.ID, fourCheck.Number, today.Add(time.Minute))
	if err != nil || stopped.Status != domain.SameStopped {
		t.Fatalf("3 eligible members at 67%% need 3; 1 No makes it out of reach and stops check: %+v, %v", stopped, err)
	}

	fixGroup := newGroup(t, fixing(100), open(1, adaAlt, blair))
	fix := propose(t, fixGroup, alex, proposal(1, "Ada Lovelace"))
	fixOutcomes, err := fixGroup.CountNameFixReactions(fix.Number, map[domain.MemberID]domain.Vote{
		blair.ID: domain.Yes,
		casey.ID: domain.Yes,
	}, today.Add(time.Minute))
	if err != nil || len(fixOutcomes) != 2 {
		t.Fatalf("expected 2 reaction outcomes on fix, got %+v, %v", fixOutcomes, err)
	}
	if updated, _ := fixGroup.NameFix(fix.Number); updated.Status != domain.NameFixed {
		t.Fatalf("reactions complete name fix: %+v", updated)
	}
}

func TestSameCheckLapsesAfterTheSamePersonWindow(t *testing.T) {
	group := newGroup(t, sameSettings(domain.SameModeVote, 100), finalized(1, ada, domain.Certified), open(2, adaAlt, blair))
	check, err := group.ProposeSameCheck(alex.ID, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
	if err != nil {
		t.Fatal(err)
	}
	if lapsed, err := group.ExpireSameChecks(today.Add(24*time.Hour - time.Second)); err != nil || len(lapsed) != 0 {
		t.Fatalf("check stays pending before window closes: %+v, %v", lapsed, err)
	}
	lapsed, err := group.ExpireSameChecks(today.Add(24 * time.Hour))
	if err != nil || !slices.EqualFunc(lapsed, []domain.SameCheckNumber{check.Number}, func(c domain.SameCheck, n domain.SameCheckNumber) bool {
		return c.Number == n && c.Status == domain.SameLapsed
	}) {
		t.Fatalf("check lapses at window end: %+v, %v", lapsed, err)
	}
	if got, _ := group.Person(adaAlt.ID); got.MergedInto != "" {
		t.Fatalf("lapsed check leaves persons separate: %+v", got)
	}
}
