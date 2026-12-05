package domain

import (
	"fmt"
	"path/filepath"
)

const reasonLimit = 300

type SameCandidate struct {
	Name      string
	Spellings []string
	Pitches   []string
}

type SameQuestion struct {
	First  SameCandidate
	Second SameCandidate
	Dir    string
}

func (q SameQuestion) Raw() string {
	return filepath.Join(q.Dir, "raw")
}

type SameAnswer struct {
	Same   bool
	Reason string
}

type SameVerdict struct {
	Same     bool
	Reason   string
	Provider string
}

func NewSameAnswer(same bool, reason string) (SameAnswer, error) {
	checked, err := oneLine("reason", reason, reasonLimit)
	if err != nil {
		return SameAnswer{}, fmt.Errorf("same answer: %w", err)
	}
	return SameAnswer{Same: same, Reason: checked}, nil
}
