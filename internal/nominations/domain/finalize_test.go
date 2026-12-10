package domain_test

import (
	"testing"
	"time"

	"gentalent/internal/nominations/domain"
)

func locked(number domain.NominationNumber, person domain.Person, nominator member, last domain.Vote, at time.Time) domain.Nomination {
	nomination := open(number, person, nominator)
	for _, member := range members {
		nomination.Votes[member.ID] = domain.Yes
	}
	nomination.Votes[casey.ID] = last
	nomination.LockedAt = at
	return nomination
}

var severalAtOnce = domain.Settings{GroupOpenNominationLimit: 3, MemberOpenNominationLimit: 3, SingleMessageNominationLimit: 3, NameFixAgreementPercentage: 100, NameFixWindow: 24 * time.Hour, SamePersonAgreementPercentage: 100, SamePersonWindow: 24 * time.Hour, FaceOffWindow: 24 * time.Hour, RenominationLimit: 1}

func TestCertifiedByUnanimousYes(t *testing.T) {
	group := newGroup(t, severalAtOnce, locked(1, ada, alex, domain.Yes, today), locked(2, grace, alex, domain.No, today))
	finalized, err := group.Finalize(alex.ID, nil, today)
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if len(finalized) != 2 || finalized[0].Status != domain.Certified || finalized[1].Status != domain.Rejected {
		t.Fatalf("B84 unanimous yes certifies and any no rejects, in number order, got %+v", finalized)
	}
	if finalized[0].FinalizedAt != today || len(finalized[1].Votes) != 3 {
		t.Fatalf("B88 the outcome is dated and the votes stay, got %+v", finalized[1])
	}

	forged := finalized[1]
	forged.Status = domain.Certified
	_, err = loaded(severalAtOnce, forged)
	refused := refusal(t, err, domain.CertifiedByUnanimousYes)
	wantNumbers(t, refused.Numbers, 2)
}

func TestFinalizedOnlyWhenAllVotesAreIn(t *testing.T) {
	group := newGroup(t, severalAtOnce, open(1, ada, alex), open(2, grace, alex))
	before := snapshot(group)

	_, err := group.Finalize(alex.ID, nil, today)
	refused := refusal(t, err, domain.FinalizedOnlyWhenAllVotesAreIn)
	wantNumbers(t, refused.Numbers, 1, 2)

	_, err = group.Finalize(blair.ID, nil, today)
	refused = refusal(t, err, domain.FinalizedOnlyWhenAllVotesAreIn)
	wantNumbers(t, refused.Numbers, 1, 2)
	wantUnchanged(t, group, before)

	nothing := newGroup(t, oneAtATime, finalized(1, ada, domain.Certified))
	if got, err := nothing.Finalize(alex.ID, nil, today); err != nil || len(got) != 0 {
		t.Fatalf("B80 a bare !final with nothing open is silent, got %+v, %v", got, err)
	}

	four, err := domain.NewGroup("group-four", []domain.MemberID{alex.ID, blair.ID, casey.ID, devon.ID}, severalAtOnce, nil, nil, nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("four-member group: %v", err)
	}
	if _, err := four.Nominate(alex.ID, candidates(ada), today); err != nil {
		t.Fatal(err)
	}
	if _, err := four.CastVote(blair.ID, []domain.Ballot{{Vote: domain.Yes}}, today); err != nil {
		t.Fatal(err)
	}
	if _, err := four.CastVote(casey.ID, []domain.Ballot{{Vote: domain.Yes}}, today); err != nil {
		t.Fatal(err)
	}
	_, err = four.Finalize(alex.ID, nil, today)
	refused = refusal(t, err, domain.FinalizedOnlyWhenAllVotesAreIn)
	wantNumbers(t, refused.Numbers, 1)

	if _, err := four.CastVote(devon.ID, []domain.Ballot{{Vote: domain.Yes}}, today); err != nil {
		t.Fatal(err)
	}
	done, err := four.Finalize(alex.ID, nil, today)
	if err != nil || len(done) != 1 || done[0].Status != domain.Certified {
		t.Fatalf("want Nomination 1 certified after fourth vote, got %+v, %v", done, err)
	}
}

func TestFinalizedEarlyOnlyByNominator(t *testing.T) {
	group := newGroup(t, severalAtOnce, locked(1, ada, alex, domain.Yes, today), open(2, grace, blair))
	before := snapshot(group)

	_, err := group.Finalize(casey.ID, nil, today)
	refused := refusal(t, err, domain.FinalizedEarlyOnlyByNominator)
	wantNumbers(t, refused.Numbers, 1)

	_, err = group.Finalize(blair.ID, []domain.Ref{{Number: 1}}, today)
	refusal(t, err, domain.FinalizedEarlyOnlyByNominator)

	_, err = group.Finalize(blair.ID, nil, today)
	refused = refusal(t, err, domain.FinalizedOnlyWhenAllVotesAreIn)
	wantNumbers(t, refused.Numbers, 2)
	wantUnchanged(t, group, before)

	finalized, err := group.Finalize(alex.ID, []domain.Ref{{Person: ada.ID}}, today)
	if err != nil || len(finalized) != 1 || finalized[0].Number != 1 {
		t.Fatalf("B83 the nominator finalizes their locked Nomination by name, got %+v, %v", finalized, err)
	}
}

func TestFinalizeNamingSeveralFinalizesAllOrNone(t *testing.T) {
	group := newGroup(t, severalAtOnce, locked(1, ada, alex, domain.Yes, today), open(2, grace, alex), locked(3, katherine, alex, domain.No, today))
	before := snapshot(group)

	_, err := group.Finalize(alex.ID, []domain.Ref{{Number: 1}, {Number: 2}}, today)
	refusal(t, err, domain.FinalizedOnlyWhenAllVotesAreIn)
	wantUnchanged(t, group, before)

	finalized, err := group.Finalize(alex.ID, nil, today)
	if err != nil || len(finalized) != 2 || finalized[0].Number != 1 || finalized[1].Number != 3 {
		t.Fatalf("Q20 a bare !final finalizes every locked Nomination of the nominator, got %+v, %v", finalized, err)
	}
}

func TestFinalizedAMinuteAfterTheLastVote(t *testing.T) {
	group := newGroup(t, severalAtOnce, locked(1, ada, alex, domain.Yes, today), locked(2, grace, blair, domain.No, today.Add(30*time.Second)), open(3, katherine, casey))

	if got, err := group.FinalizeDue(today.Add(59 * time.Second)); err != nil || len(got) != 0 {
		t.Fatalf("B77 nothing is due at 59 seconds, got %+v, %v", got, err)
	}
	due, err := group.FinalizeDue(today.Add(time.Minute))
	if err != nil || len(due) != 1 || due[0].Number != 1 || due[0].Status != domain.Certified {
		t.Fatalf("B77 Q14 each Nomination keeps its own timer, got %+v, %v", due, err)
	}
	due, err = group.FinalizeDue(today.Add(90 * time.Second))
	if err != nil || len(due) != 1 || due[0].Number != 2 || due[0].Status != domain.Rejected {
		t.Fatalf("Q14 the second timer runs out on its own, got %+v, %v", due, err)
	}
	if got := nomination(t, group, 3); !got.Open() {
		t.Fatalf("an unlocked Nomination is never finalized by the timer, got %+v", got)
	}
}

func TestFinalRejectionBansRenomination(t *testing.T) {
	settings := severalAtOnce
	settings.AllowRenomination = true

	initial := newGroup(t, settings, locked(1, ada, alex, domain.No, today))
	if _, err := initial.Finalize(alex.ID, nil, today); err != nil {
		t.Fatal(err)
	}
	if p, _ := initial.Person(ada.ID); p.RenominationBanned || initial.RenominationsRemaining(ada.ID) != 1 {
		t.Fatalf("initial rejection must not ban, got %+v remaining=%d", p, initial.RenominationsRemaining(ada.ID))
	}

	group := newGroup(t, settings, finalized(1, ada, domain.Rejected), locked(2, ada, blair, domain.No, today),
		finalized(3, grace, domain.Rejected), locked(4, grace, casey, domain.No, today),
		finalized(5, katherine, domain.Rejected), locked(6, katherine, alex, domain.Yes, today))
	if _, err := group.Finalize(blair.ID, []domain.Ref{{Number: 2}}, today); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if p, _ := group.Person(ada.ID); !p.RenominationBanned {
		t.Fatal("Finalize rejecting final renomination must ban Ada")
	}
	if _, err := group.FinalizeDue(today.Add(time.Minute)); err != nil {
		t.Fatalf("FinalizeDue: %v", err)
	}
	if p, _ := group.Person(grace.ID); !p.RenominationBanned {
		t.Fatal("FinalizeDue rejecting final renomination must ban Grace")
	}
	if p, _ := group.Person(katherine.ID); p.RenominationBanned {
		t.Fatal("certifying final renomination must not ban Katherine")
	}
	for _, person := range []domain.Person{ada, grace} {
		_, err := group.Renominate(casey.ID, candidates(person), today)
		refusal(t, err, domain.BannedPersonNeverRenominated)
	}

	twoSettings := settings
	twoSettings.RenominationLimit = 2
	twoGroup := newGroup(t, twoSettings, finalized(1, ada, domain.Rejected), locked(2, ada, blair, domain.No, today))
	if _, err := twoGroup.Finalize(blair.ID, nil, today); err != nil {
		t.Fatal(err)
	}
	if p, _ := twoGroup.Person(ada.ID); p.RenominationBanned || twoGroup.RenominationsRemaining(ada.ID) != 1 {
		t.Fatalf("first rejected renomination under limit 2 must not ban, got %+v remaining=%d", p, twoGroup.RenominationsRemaining(ada.ID))
	}
	opened, err := twoGroup.Renominate(casey.ID, candidates(ada), today)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := twoGroup.CastVote(alex.ID, []domain.Ballot{{Nomination: domain.Ref{Number: opened[0].Number}, Vote: domain.No}}, today); err != nil {
		t.Fatal(err)
	}
	if _, err := twoGroup.CastVote(blair.ID, []domain.Ballot{{Nomination: domain.Ref{Number: opened[0].Number}, Vote: domain.Yes}}, today); err != nil {
		t.Fatal(err)
	}
	if _, err := twoGroup.Finalize(casey.ID, nil, today); err != nil {
		t.Fatal(err)
	}
	if p, _ := twoGroup.Person(ada.ID); !p.RenominationBanned {
		t.Fatal("second rejected renomination under limit 2 must ban")
	}
	raisedSettings := twoSettings
	raisedSettings.RenominationLimit = 3
	adaBanned, _ := twoGroup.Person(ada.ID)
	reopened, err := domain.NewGroup("group-test", memberIDs, raisedSettings, []domain.Person{adaBanned}, twoGroup.Nominations(), nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = reopened.Renominate(alex.ID, candidates(ada), today)
	refusal(t, err, domain.BannedPersonNeverRenominated)
}
