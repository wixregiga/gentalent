package command_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"gentalent/internal/ai/app/command"
	"gentalent/internal/ai/domain"
	"gentalent/internal/ai/port"
)

type fakeCaseAgent struct {
	run func(context.Context, port.Task) (domain.CaseAnswer, error)
}

func (f fakeCaseAgent) MakeCase(ctx context.Context, task port.Task) (domain.CaseAnswer, error) {
	return f.run(ctx, task)
}

type caseFakeImages struct {
	checkErr func(string) error
}

func (f *caseFakeImages) Check(_ context.Context, path string) error {
	if f.checkErr != nil {
		return f.checkErr(path)
	}
	return nil
}

func (f *caseFakeImages) Optimize(_ context.Context, _, _ string) error { return nil }

func (f *caseFakeImages) Stitch(_ context.Context, _ []string, _ string) error { return nil }

func TestCaseMakerPrefersConfiguredOrderAndFallsBackOnError(t *testing.T) {
	var seen []string
	var capturedPrompt string
	agents := map[string]port.CaseAgent{
		"agy": fakeCaseAgent{run: func(ctx context.Context, task port.Task) (domain.CaseAnswer, error) {
			seen = append(seen, "agy:"+task.Model)
			capturedPrompt = task.Prompt
			return domain.CaseAnswer{}, errors.New("agy temporary failure")
		}},
		"codex": fakeCaseAgent{run: func(ctx context.Context, task port.Task) (domain.CaseAnswer, error) {
			seen = append(seen, "codex:"+task.Model)
			return domain.NewCaseAnswer("Ada wrote the first algorithm.", "Grace pioneered compilers.", "Pick: Ada Lovelace for foundational vision.", "first.jpg", "second.jpg")
		}},
	}
	images := &caseFakeImages{}
	maker, err := command.NewCaseMaker(
		[]domain.Provider{{CLI: "agy", Model: "gemini-4-neon"}, {CLI: "codex", Model: "gpt-6"}},
		agents,
		images,
	)
	if err != nil {
		t.Fatalf("NewCaseMaker: %v", err)
	}

	dir := t.TempDir()
	res, err := maker.MakeCase(context.Background(), domain.CaseSubject{
		FirstName:  "Ada Lovelace",
		SecondName: "Grace Hopper",
		Context:    "November 2026 Award Show",
		Dir:        dir,
	})
	if err != nil {
		t.Fatalf("MakeCase: %v", err)
	}
	if len(seen) != 2 || seen[0] != "agy:gemini-4-neon" || seen[1] != "codex:gpt-6" {
		t.Fatalf("expected agy then codex fallback, got %v", seen)
	}
	if res.Provider != "codex:gpt-6" || res.FirstPhoto != filepath.Join(dir, "first.jpg") || res.SecondPhoto != filepath.Join(dir, "second.jpg") {
		t.Fatalf("unexpected result: %+v", res)
	}

	var decoded map[string]string
	if err := json.Unmarshal([]byte(capturedPrompt), &decoded); err != nil {
		t.Fatalf("prompt should be JSON: %v", err)
	}
	if !strings.Contains(decoded["question"], "Who is more talented: Ada Lovelace vs Grace Hopper?") {
		t.Fatalf("prompt missing question: %+v", decoded)
	}
	if !strings.Contains(decoded["instruction"], "800") || !strings.Contains(decoded["instruction"], "18+") {
		t.Fatalf("prompt missing conciseness or adult portrait instruction: %+v", decoded)
	}
}

func TestCaseMakerFallsBackPerContestantPhotoGracefully(t *testing.T) {
	agents := map[string]port.CaseAgent{
		"agy": fakeCaseAgent{run: func(ctx context.Context, task port.Task) (domain.CaseAnswer, error) {
			return domain.NewCaseAnswer("Ada case.", "Grace case.", "Pick: Grace.", "first.jpg", "")
		}},
	}
	images := &caseFakeImages{
		checkErr: func(path string) error {
			if strings.HasSuffix(path, "first.jpg") {
				return errors.New("corrupt image")
			}
			return nil
		},
	}
	maker, err := command.NewCaseMaker([]domain.Provider{{CLI: "agy", Model: "gemini-4-neon"}}, agents, images)
	if err != nil {
		t.Fatalf("NewCaseMaker: %v", err)
	}

	res, err := maker.MakeCase(context.Background(), domain.CaseSubject{
		FirstName:           "Ada Lovelace",
		SecondName:          "Grace Hopper",
		Dir:                 t.TempDir(),
		FirstFallbackPhoto:  "/saved/ada.jpg",
		SecondFallbackPhoto: "",
	})
	if err != nil {
		t.Fatalf("MakeCase: %v", err)
	}
	if res.FirstPhoto != "/saved/ada.jpg" {
		t.Fatalf("expected first photo to fall back to /saved/ada.jpg, got %q", res.FirstPhoto)
	}
	if res.SecondPhoto != "" {
		t.Fatalf("expected empty second photo when missing and no fallback, got %q", res.SecondPhoto)
	}
}
