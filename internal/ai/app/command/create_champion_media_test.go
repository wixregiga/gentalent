package command

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"gentalent/internal/ai/domain"
	"gentalent/internal/ai/port"
)

type fakeChampionPortraitAgent struct {
	answer domain.ChampionPortraitAnswer
	err    error
	tasks  []port.Task
	onRun  func()
}

func (a *fakeChampionPortraitAgent) FindPortrait(_ context.Context, task port.Task) (domain.ChampionPortraitAnswer, error) {
	a.tasks = append(a.tasks, task)
	if a.onRun != nil {
		a.onRun()
	}
	return a.answer, a.err
}

type fakeCrownDecorator struct {
	calls [][2]string
	err   error
	onRun func()
}

func (d *fakeCrownDecorator) Crown(_ context.Context, source, destination string) error {
	d.calls = append(d.calls, [2]string{source, destination})
	if d.onRun != nil {
		d.onRun()
	}
	return d.err
}

var adaPortrait = domain.ChampionPortraitAnswer{
	Found:     true,
	PhotoFile: "champion.jpg",
	Source:    "https://example.org/ada-portrait",
	Summary:   "Iconic portrait of Ada Lovelace.",
}

func newChampionCreator(
	t *testing.T,
	providers []domain.Provider,
	agents map[string]port.ChampionPortraitAgent,
	images port.ImageTool,
	crown port.CrownDecorator,
) *ChampionPortraitCreator {
	t.Helper()
	creator, err := NewChampionPortraitCreator(providers, agents, images, crown)
	if err != nil {
		t.Fatal(err)
	}
	return creator
}

func TestChampionPortraitCreatorOptimizesAndCrownsPortrait(t *testing.T) {
	var _ port.ChampionMediaCreator = (*ChampionPortraitCreator)(nil)
	agent := &fakeChampionPortraitAgent{answer: adaPortrait}
	images := &fakeImages{}
	crown := &fakeCrownDecorator{}
	creator := newChampionCreator(t, []domain.Provider{claude}, map[string]port.ChampionPortraitAgent{"claude": agent}, images, crown)
	dir := t.TempDir()

	got, err := creator.Create(context.Background(), domain.ChampionSubject{
		Name:   "Ada Lovelace",
		Period: "March 2026",
		Dir:    dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(dir, "champion.jpg")
	want := domain.ChampionMediaResult{
		Path:     wantPath,
		Provider: "claude:sonnet",
		Sources:  adaPortrait.Source,
		Summary:  adaPortrait.Summary,
	}
	if got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}

	raw := filepath.Join(dir, "raw", "champion.jpg")
	staged := filepath.Join(dir, "optimized.jpg")
	if strings.Join(images.checked, ",") != raw {
		t.Fatalf("checked %v, want %s", images.checked, raw)
	}
	if len(images.optimized) != 1 || images.optimized[0] != [2]string{raw, staged} {
		t.Fatalf("optimized %v, want [%s -> %s]", images.optimized, raw, staged)
	}
	if len(crown.calls) != 1 || crown.calls[0] != [2]string{staged, wantPath} {
		t.Fatalf("crown calls %v, want [%s -> %s]", crown.calls, staged, wantPath)
	}
	task := agent.tasks[0]
	for _, snippet := range []string{`"name":"Ada Lovelace"`, `"period":"March 2026"`, `"raw_dir":"` + filepath.Join(dir, "raw") + `"`, "prime/heyday portrait"} {
		if !strings.Contains(task.Prompt, snippet) {
			t.Errorf("prompt missing %q: %s", snippet, task.Prompt)
		}
	}
}

func TestChampionPortraitCreatorFallsBackToNextProvider(t *testing.T) {
	first := &fakeChampionPortraitAgent{err: errors.New("codex rate limit")}
	second := &fakeChampionPortraitAgent{answer: domain.ChampionPortraitAnswer{Found: true, PhotoFile: "bad.jpg"}}
	third := &fakeChampionPortraitAgent{answer: adaPortrait}
	images := &fakeImages{failCheck: "bad.jpg"}
	crown := &fakeCrownDecorator{}
	creator := newChampionCreator(
		t,
		[]domain.Provider{codex, claude, agy},
		map[string]port.ChampionPortraitAgent{"codex": first, "claude": second, "agy": third},
		images,
		crown,
	)
	dir := t.TempDir()

	got, err := creator.Create(context.Background(), domain.ChampionSubject{Name: "Ada Lovelace", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "agy" || got.Path != filepath.Join(dir, "champion.jpg") {
		t.Fatalf("got %+v", got)
	}
	if len(first.tasks) != 1 || len(second.tasks) != 1 || len(third.tasks) != 1 {
		t.Fatalf("task counts: %d %d %d", len(first.tasks), len(second.tasks), len(third.tasks))
	}
}

func TestChampionPortraitCreatorFallsBackToCrownedFallbackPhotoWhenAllAIFail(t *testing.T) {
	first := &fakeChampionPortraitAgent{err: errors.New("codex down")}
	second := &fakeChampionPortraitAgent{answer: domain.ChampionPortraitAnswer{Found: false}}
	crown := &fakeCrownDecorator{}
	creator := newChampionCreator(
		t,
		[]domain.Provider{codex, claude},
		map[string]port.ChampionPortraitAgent{"codex": first, "claude": second},
		&fakeImages{},
		crown,
	)
	dir := t.TempDir()
	fallback := filepath.Join(dir, "nomination.jpg")

	got, err := creator.Create(context.Background(), domain.ChampionSubject{
		Name:          "Grace Hopper",
		Dir:           dir,
		FallbackPhoto: fallback,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(dir, "champion.jpg")
	if got != (domain.ChampionMediaResult{Path: wantPath, Provider: "fallback"}) {
		t.Fatalf("got %+v", got)
	}
	if len(crown.calls) != 1 || crown.calls[0] != [2]string{fallback, wantPath} {
		t.Fatalf("crown calls %v", crown.calls)
	}
}

func TestChampionPortraitCreatorReturnsAggregatedErrorWhenAllFailWithoutFallback(t *testing.T) {
	first := &fakeChampionPortraitAgent{err: errors.New("codex exited 1")}
	second := &fakeChampionPortraitAgent{answer: domain.ChampionPortraitAnswer{Found: false}}
	creator := newChampionCreator(
		t,
		[]domain.Provider{codex, claude},
		map[string]port.ChampionPortraitAgent{"codex": first, "claude": second},
		&fakeImages{},
		&fakeCrownDecorator{},
	)

	_, err := creator.Create(context.Background(), domain.ChampionSubject{Name: "Grace Hopper", Dir: t.TempDir()})
	want := "all configured subscription AI providers failed: codex (m1): codex exited 1 | claude (sonnet): no champion portrait found"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v\nwant %s", err, want)
	}
}

func TestChampionPortraitCreatorStopsImmediatelyWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	first := &fakeChampionPortraitAgent{err: errors.New("killed"), onRun: cancel}
	second := &fakeChampionPortraitAgent{answer: adaPortrait}
	crown := &fakeCrownDecorator{}
	creator := newChampionCreator(
		t,
		[]domain.Provider{codex, claude},
		map[string]port.ChampionPortraitAgent{"codex": first, "claude": second},
		&fakeImages{},
		crown,
	)

	_, err := creator.Create(ctx, domain.ChampionSubject{
		Name:          "Ada Lovelace",
		Dir:           t.TempDir(),
		FallbackPhoto: "/some/fallback.jpg",
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got err %v, want context.Canceled", err)
	}
	if len(second.tasks) != 0 || len(crown.calls) != 0 {
		t.Fatalf("second ran %d times, crown ran %d times", len(second.tasks), len(crown.calls))
	}
}

func TestChampionPortraitCreatorValidatesConstructorAndInputs(t *testing.T) {
	agents := map[string]port.ChampionPortraitAgent{"claude": &fakeChampionPortraitAgent{}}
	if _, err := NewChampionPortraitCreator(nil, agents, &fakeImages{}, &fakeCrownDecorator{}); err == nil {
		t.Error("empty providers accepted")
	}
	if _, err := NewChampionPortraitCreator([]domain.Provider{claude, {CLI: "unknown"}}, agents, &fakeImages{}, &fakeCrownDecorator{}); err == nil {
		t.Error("missing agent accepted")
	}
	if _, err := NewChampionPortraitCreator([]domain.Provider{claude}, agents, nil, &fakeCrownDecorator{}); err == nil {
		t.Error("nil images accepted")
	}
	if _, err := NewChampionPortraitCreator([]domain.Provider{claude}, agents, &fakeImages{}, nil); err == nil {
		t.Error("nil crown accepted")
	}

	creator := newChampionCreator(t, []domain.Provider{claude}, agents, &fakeImages{}, &fakeCrownDecorator{})
	if _, err := creator.Create(context.Background(), domain.ChampionSubject{Name: " ", Dir: t.TempDir()}); err == nil {
		t.Error("blank name accepted")
	}
	if _, err := creator.Create(context.Background(), domain.ChampionSubject{Name: "Ada Lovelace", Dir: ""}); err == nil {
		t.Error("blank dir accepted")
	}
}

func TestCrownedPhotoCreatorHandlesFallbackAndEmptyFallback(t *testing.T) {
	var _ port.ChampionMediaCreator = (*CrownedPhotoCreator)(nil)
	if _, err := NewCrownedPhotoCreator(nil); err == nil {
		t.Fatal("nil crown accepted")
	}

	crown := &fakeCrownDecorator{}
	creator, err := NewCrownedPhotoCreator(crown)
	if err != nil {
		t.Fatal(err)
	}

	emptyResult, err := creator.Create(context.Background(), domain.ChampionSubject{Name: "Ada Lovelace", Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if emptyResult != (domain.ChampionMediaResult{}) || len(crown.calls) != 0 {
		t.Fatalf("got %+v, crown calls %v", emptyResult, crown.calls)
	}

	dir := t.TempDir()
	fallback := filepath.Join(dir, "photo.jpg")
	got, err := creator.Create(context.Background(), domain.ChampionSubject{
		Name:          "Ada Lovelace",
		Dir:           dir,
		FallbackPhoto: fallback,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(dir, "champion.jpg")
	if got != (domain.ChampionMediaResult{Path: wantPath, Provider: "crowned_photo"}) {
		t.Fatalf("got %+v", got)
	}
	if len(crown.calls) != 1 || crown.calls[0] != [2]string{fallback, wantPath} {
		t.Fatalf("crown calls %v", crown.calls)
	}
}
