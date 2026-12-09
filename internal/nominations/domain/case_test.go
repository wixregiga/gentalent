package domain_test

import (
	"errors"
	"testing"
	"time"

	"gentalent/internal/nominations/domain"
)

func caseTestGroup(t *testing.T, pacing domain.AwardShowPacing, allowCase bool) *domain.Group {
	t.Helper()
	settings := awardSettings(pacing)
	settings.AllowFaceOffCase = allowCase
	history := certifiedIn(novemberDay, ada, grace)
	return awardGroup(t, settings, nil, history...)
}

func openFaceOffGroup(t *testing.T, allowCase bool) *domain.Group {
	t.Helper()
	group := caseTestGroup(t, domain.AwardPacingImmediate, allowCase)
	if _, err := group.StartAwardShow(alex.ID, domain.AwardMonthly, "2026-11", showTime, 42); err != nil {
		t.Fatalf("start award show: %v", err)
	}
	return group
}

func TestFaceOffCaseOnlyWhenGroupAllows(t *testing.T) {
	group := openFaceOffGroup(t, false)
	_, _, err := group.RequestFaceOffCase(blair.ID, "November 2026 Award Show", showTime.Add(time.Minute))
	var refused domain.Refusal
	if !errors.As(err, &refused) || refused.Rule != domain.FaceOffCaseOnlyWhenGroupAllows {
		t.Fatalf("expected %s refusal, got %v", domain.FaceOffCaseOnlyWhenGroupAllows, err)
	}
	if len(group.Cases()) != 0 {
		t.Fatalf("expected no Case recorded, got %d", len(group.Cases()))
	}
}

func TestFaceOffCaseOnlyWhileOpen(t *testing.T) {
	idle := caseTestGroup(t, domain.AwardPacingImmediate, true)
	_, _, err := idle.RequestFaceOffCase(blair.ID, "Award Show", showTime)
	var refused domain.Refusal
	if !errors.As(err, &refused) || refused.Rule != domain.FaceOffCaseOnlyWhileOpen {
		t.Fatalf("expected %s when idle, got %v", domain.FaceOffCaseOnlyWhileOpen, err)
	}

	waiting := caseTestGroup(t, domain.AwardPacingRandom, true)
	if _, err := waiting.StartAwardShow("", domain.AwardMonthly, "2026-11", showTime, 42); err != nil {
		t.Fatalf("auto-start award show: %v", err)
	}
	_, _, err = waiting.RequestFaceOffCase(blair.ID, "November 2026 Award Show", showTime.Add(time.Minute))
	if !errors.As(err, &refused) || refused.Rule != domain.FaceOffCaseOnlyWhileOpen {
		t.Fatalf("expected %s while waiting for scheduled FaceOff, got %v", domain.FaceOffCaseOnlyWhileOpen, err)
	}
}

func TestFaceOffCaseMadeAtMostOnce(t *testing.T) {
	group := openFaceOffGroup(t, true)

	first, faceOff, err := group.RequestFaceOffCase(blair.ID, "November 2026 Award Show", showTime.Add(time.Minute))
	if err != nil {
		t.Fatalf("request first case: %v", err)
	}
	if first.Number != 1 || first.Status != domain.CaseRequested || faceOff.Case != 1 {
		t.Fatalf("unexpected first case %+v on face-off %+v", first, faceOff)
	}

	var refused domain.Refusal
	_, _, err = group.RequestFaceOffCase(casey.ID, "November 2026 Award Show", showTime.Add(2*time.Minute))
	if !errors.As(err, &refused) || refused.Rule != domain.FaceOffCaseMadeAtMostOnce || refused.CaseStatus != domain.CaseRequested {
		t.Fatalf("expected %s while requested, got %v", domain.FaceOffCaseMadeAtMostOnce, err)
	}

	claimed, err := group.ClaimCases()
	if err != nil || len(claimed) != 1 || claimed[0].Status != domain.CaseCreating {
		t.Fatalf("claim cases: %+v, err=%v", claimed, err)
	}
	_, _, err = group.RequestFaceOffCase(casey.ID, "November 2026 Award Show", showTime.Add(3*time.Minute))
	if !errors.As(err, &refused) || refused.Rule != domain.FaceOffCaseMadeAtMostOnce || refused.CaseStatus != domain.CaseCreating {
		t.Fatalf("expected %s while creating, got %v", domain.FaceOffCaseMadeAtMostOnce, err)
	}

	if _, err := group.FailCase(first.Number); err != nil {
		t.Fatalf("fail first case: %v", err)
	}
	retried, faceOff, err := group.RequestFaceOffCase(casey.ID, "November 2026 Award Show", showTime.Add(4*time.Minute))
	if err != nil {
		t.Fatalf("retry after failure: %v", err)
	}
	if retried.Number != 2 || faceOff.Case != 2 {
		t.Fatalf("expected Case 2 after failure retry, got %+v on %+v", retried, faceOff)
	}

	claimed, err = group.ClaimCases()
	if err != nil || len(claimed) != 1 || claimed[0].Number != 2 {
		t.Fatalf("claim retried case: %+v, err=%v", claimed, err)
	}
	abandoned, err := group.AbandonInterruptedCases()
	if err != nil || len(abandoned) != 1 || abandoned[0].Status != domain.CaseFailed {
		t.Fatalf("abandon interrupted case: %+v, err=%v", abandoned, err)
	}

	third, faceOff, err := group.RequestFaceOffCase(alex.ID, "November 2026 Award Show", showTime.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("retry after interruption: %v", err)
	}
	if third.Number != 3 || faceOff.Case != 3 {
		t.Fatalf("expected Case 3 after interruption retry, got %+v on %+v", third, faceOff)
	}
	if _, err := group.ClaimCases(); err != nil {
		t.Fatalf("claim third case: %v", err)
	}
	ready, err := group.FinishCase(third.Number, "Ada vs Grace: close call, Ada takes it.", "/tmp/a.jpg", "/tmp/b.jpg", "agy:gemini")
	if err != nil {
		t.Fatalf("finish third case: %v", err)
	}
	if ready.Status != domain.CaseReady || ready.FirstPhoto != "/tmp/a.jpg" || ready.SecondPhoto != "/tmp/b.jpg" {
		t.Fatalf("unexpected ready case: %+v", ready)
	}

	_, _, err = group.RequestFaceOffCase(blair.ID, "November 2026 Award Show", showTime.Add(6*time.Minute))
	if !errors.As(err, &refused) || refused.Rule != domain.FaceOffCaseMadeAtMostOnce || refused.CaseStatus != domain.CaseReady {
		t.Fatalf("expected %s once ready, got %v", domain.FaceOffCaseMadeAtMostOnce, err)
	}
}

func TestCaseCompletesAfterFaceOffCloses(t *testing.T) {
	group := openFaceOffGroup(t, true)
	created, faceOff, err := group.RequestFaceOffCase(blair.ID, "November 2026 Award Show", showTime.Add(time.Minute))
	if err != nil {
		t.Fatalf("request case: %v", err)
	}
	if _, err := group.ClaimCases(); err != nil {
		t.Fatalf("claim cases: %v", err)
	}
	for i, voter := range []domain.MemberID{alex.ID, blair.ID, casey.ID} {
		if _, err := group.CastFaceOffVote(voter, faceOff.Number, domain.ChoiceFirst, showTime.Add(time.Duration(i+2)*time.Minute)); err != nil {
			t.Fatalf("cast vote: %v", err)
		}
	}
	outcome, closed, err := group.CloseDueFaceOff(showTime.Add(6*time.Minute), 99)
	if err != nil || !closed || outcome.Closed != faceOff.Number {
		t.Fatalf("expected face-off to close, got outcome=%+v closed=%v err=%v", outcome, closed, err)
	}

	ready, err := group.FinishCase(created.Number, "Concise comparison and pick.", "/tmp/1.jpg", "/tmp/2.jpg", "agy:gemini")
	if err != nil {
		t.Fatalf("finish case after face-off closed: %v", err)
	}
	if ready.Status != domain.CaseReady || ready.Text != "Concise comparison and pick." {
		t.Fatalf("unexpected finished case: %+v", ready)
	}
}
