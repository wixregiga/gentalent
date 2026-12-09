package domain_test

import (
	"testing"

	"gentalent/internal/ai/domain"
)

func TestNewCaseAnswerValidatesFieldsAndFilenames(t *testing.T) {
	answer, err := domain.NewCaseAnswer("  Invented algorithms.  ", "Built compilers.", "Pick: Ada Lovelace.", "first.jpg", "second.png")
	if err != nil {
		t.Fatalf("valid case answer failed: %v", err)
	}
	if answer.FirstCase != "Invented algorithms." || answer.SecondCase != "Built compilers." || answer.Pick != "Pick: Ada Lovelace." {
		t.Fatalf("unexpected cleaned text: %+v", answer)
	}
	if answer.FirstPhotoFile != "first.jpg" || answer.SecondPhotoFile != "second.png" {
		t.Fatalf("unexpected photo filenames: %+v", answer)
	}

	if _, err := domain.NewCaseAnswer("", "Built compilers.", "Pick: Grace.", "", ""); err == nil {
		t.Fatal("expected empty first_case to fail")
	}
	if _, err := domain.NewCaseAnswer("Ada.", "", "Pick: Ada.", "", ""); err == nil {
		t.Fatal("expected empty second_case to fail")
	}
	if _, err := domain.NewCaseAnswer("Ada.", "Grace.", "", "", ""); err == nil {
		t.Fatal("expected empty pick to fail")
	}
	if _, err := domain.NewCaseAnswer("Ada.", "Grace.", "Pick: Ada.", "../escape.jpg", ""); err == nil {
		t.Fatal("expected path traversal in first_photo_file to fail")
	}
	if _, err := domain.NewCaseAnswer("Ada.", "Grace.", "Pick: Ada.", "", "sub/second.jpg"); err == nil {
		t.Fatal("expected subdirectory in second_photo_file to fail")
	}
}
