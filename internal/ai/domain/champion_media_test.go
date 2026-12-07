package domain

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestChampionSubjectBuildsPathsInsideItsFolder(t *testing.T) {
	dir := t.TempDir()
	subject := ChampionSubject{
		Name:          "Ada Lovelace",
		Period:        "March 2026",
		Dir:           dir,
		FallbackPhoto: filepath.Join(dir, "nomination.jpg"),
	}
	if got := subject.Raw(); got != filepath.Join(dir, "raw") {
		t.Fatalf("Raw() = %q", got)
	}
	if got := subject.PortraitPath(); got != filepath.Join(dir, "champion.jpg") {
		t.Fatalf("PortraitPath() = %q", got)
	}
	if got := subject.SourcesPath(); got != filepath.Join(dir, "sources.json") {
		t.Fatalf("SourcesPath() = %q", got)
	}
}

func TestChampionPortraitAnswerDropsFieldsWhenNotFound(t *testing.T) {
	answer, err := NewChampionPortraitAnswer(false, "../secret.jpg", "https://example.org/ada", "guessed portrait")
	if err != nil {
		t.Fatal(err)
	}
	if answer != (ChampionPortraitAnswer{}) {
		t.Fatalf("not-found answer kept fields: %+v", answer)
	}
}

func TestChampionPortraitAnswerRequiresASafePhotoFileWhenFound(t *testing.T) {
	for _, file := range []string{"", "  ", "../champion.jpg", "sub/champion.jpg", `sub\champion.jpg`, ".", "..", "/etc/passwd", strings.Repeat("a", 121)} {
		if _, err := NewChampionPortraitAnswer(true, file, "https://example.org/ada", "Portrait."); err == nil {
			t.Errorf("photo_file %q accepted", file)
		}
	}
}

func TestChampionPortraitAnswerNormalizesValidFields(t *testing.T) {
	answer, err := NewChampionPortraitAnswer(true, " champion.jpg ", " https://example.org/ada\n", "  Iconic\n  portrait.\t")
	if err != nil {
		t.Fatal(err)
	}
	want := ChampionPortraitAnswer{
		Found:     true,
		PhotoFile: "champion.jpg",
		Source:    "https://example.org/ada",
		Summary:   "Iconic portrait.",
	}
	if answer != want {
		t.Fatalf("got %+v\nwant %+v", answer, want)
	}

	minimal, err := NewChampionPortraitAnswer(true, "champion.png", "javascript:alert(1)", "   ")
	if err != nil {
		t.Fatal(err)
	}
	if !minimal.Found || minimal.PhotoFile != "champion.png" || minimal.Source != "" || minimal.Summary != "" {
		t.Fatalf("got %+v", minimal)
	}
}

func TestChampionPortraitAnswerRejectsInvalidSummary(t *testing.T) {
	cases := map[string]string{
		"control character": "Portrait \x00 text",
		"escape sequence":   "Portrait \x1b[31mred\x1b[0m",
		"too long":          strings.Repeat("a", 601),
	}
	for label, summary := range cases {
		if _, err := NewChampionPortraitAnswer(true, "champion.jpg", "", summary); err == nil {
			t.Errorf("%s accepted", label)
		}
	}
}
