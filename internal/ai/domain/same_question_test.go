package domain

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestNewSameAnswerValidatesAndNormalizesReason(t *testing.T) {
	answer, err := NewSameAnswer(true, "  Stage   name and\nlegal name match.  ")
	if err != nil {
		t.Fatalf("NewSameAnswer: %v", err)
	}
	if !answer.Same || answer.Reason != "Stage name and legal name match." {
		t.Fatalf("unexpected answer: %+v", answer)
	}
	if _, err := NewSameAnswer(false, "   \n\t "); err == nil {
		t.Fatal("blank reason must be refused")
	}
	if _, err := NewSameAnswer(true, strings.Repeat("x", reasonLimit+1)); err == nil {
		t.Fatal("overlong reason must be refused")
	}
}

func TestSameQuestionRawFolder(t *testing.T) {
	q := SameQuestion{Dir: filepath.Join("/state", "media", "same", "4")}
	if want := filepath.Join("/state", "media", "same", "4", "raw"); q.Raw() != want {
		t.Fatalf("want %s, got %s", want, q.Raw())
	}
}
