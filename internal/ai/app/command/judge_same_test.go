package command

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"gentalent/internal/ai/domain"
	"gentalent/internal/ai/port"
)

type fakeSameAgent struct {
	answer domain.SameAnswer
	err    error
	tasks  []port.Task
}

func (a *fakeSameAgent) JudgeSame(_ context.Context, task port.Task) (domain.SameAnswer, error) {
	a.tasks = append(a.tasks, task)
	return a.answer, a.err
}

func TestSameJudgeFallsBackAcrossProvidersAndFormatsPrompt(t *testing.T) {
	providers := []domain.Provider{
		{CLI: "codex", Model: "gpt-5"},
		{CLI: "claude", Model: "sonnet"},
		{CLI: "agy", Model: "flash"},
	}
	failing := &fakeSameAgent{err: errors.New("rate limit")}
	working := &fakeSameAgent{answer: domain.SameAnswer{Same: true, Reason: "Missing accent on the surname."}}
	unused := &fakeSameAgent{answer: domain.SameAnswer{Same: false, Reason: "Unused."}}

	judge, err := NewSameJudge(providers, map[string]port.SameAgent{
		"codex":  failing,
		"claude": working,
		"agy":    unused,
	})
	if err != nil {
		t.Fatalf("NewSameJudge: %v", err)
	}

	verdict, err := judge.Judge(context.Background(), domain.SameQuestion{
		First:  domain.SameCandidate{Name: "Ada Lovelace", Spellings: []string{"adalovelace"}, Pitches: []string{"Engines"}},
		Second: domain.SameCandidate{Name: "Ada Lovlace", Spellings: []string{"adalovlace"}, Pitches: []string{"Mathematician"}},
		Dir:    t.TempDir(),
	})
	if err != nil {
		t.Fatalf("Judge: %v", err)
	}
	if !verdict.Same || verdict.Provider != "claude:sonnet" || verdict.Reason != "Missing accent on the surname." {
		t.Fatalf("unexpected verdict: %+v", verdict)
	}
	if len(unused.tasks) != 0 || len(failing.tasks) != 1 || len(working.tasks) != 1 {
		t.Fatalf("unexpected call counts: failing=%d working=%d unused=%d", len(failing.tasks), len(working.tasks), len(unused.tasks))
	}
	var payload sameRequest
	if err := json.Unmarshal([]byte(working.tasks[0].Prompt), &payload); err != nil {
		t.Fatalf("invalid prompt JSON: %v", err)
	}
	if payload.First.Name != "Ada Lovelace" || payload.Second.Name != "Ada Lovlace" {
		t.Fatalf("prompt missing candidates: %+v", payload)
	}
}

func TestSameJudgeReturnsErrorWhenNoProviderSucceeds(t *testing.T) {
	judge, err := NewSameJudge(
		[]domain.Provider{{CLI: "codex", Model: "gpt-5"}},
		map[string]port.SameAgent{"codex": &fakeSameAgent{err: errors.New("boom")}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := judge.Judge(context.Background(), domain.SameQuestion{
		First:  domain.SameCandidate{Name: "Ada Lovelace"},
		Second: domain.SameCandidate{Name: "Grace Hopper"},
		Dir:    t.TempDir(),
	}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected failure details, got %v", err)
	}

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := judge.Judge(cancelledCtx, domain.SameQuestion{
		First:  domain.SameCandidate{Name: "Ada Lovelace"},
		Second: domain.SameCandidate{Name: "Grace Hopper"},
		Dir:    t.TempDir(),
	}); err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("expected interrupted error, got %v", err)
	}
}
