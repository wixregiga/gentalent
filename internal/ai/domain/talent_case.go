package domain

import (
	"path/filepath"
	"strings"
)

const (
	CaseTextLimit   = 800
	casePartLimit   = 500
	casePickLimit   = 350
	caseFirstPhoto  = "first.jpg"
	caseSecondPhoto = "second.jpg"
)

type CaseSubject struct {
	FirstName           string
	SecondName          string
	Context             string
	Dir                 string
	FirstFallbackPhoto  string
	SecondFallbackPhoto string
}

func (s CaseSubject) Raw() string {
	return filepath.Join(s.Dir, rawFolder)
}

func (s CaseSubject) FirstPhotoPath() string {
	return filepath.Join(s.Dir, caseFirstPhoto)
}

func (s CaseSubject) SecondPhotoPath() string {
	return filepath.Join(s.Dir, caseSecondPhoto)
}

type CaseAnswer struct {
	FirstCase       string
	SecondCase      string
	Pick            string
	FirstPhotoFile  string
	SecondPhotoFile string
}

func NewCaseAnswer(firstCase, secondCase, pick, firstPhotoFile, secondPhotoFile string) (CaseAnswer, error) {
	checkedFirst, err := oneLine("first_case", firstCase, casePartLimit)
	if err != nil {
		return CaseAnswer{}, err
	}
	checkedSecond, err := oneLine("second_case", secondCase, casePartLimit)
	if err != nil {
		return CaseAnswer{}, err
	}
	checkedPick, err := oneLine("pick", pick, casePickLimit)
	if err != nil {
		return CaseAnswer{}, err
	}
	firstFile := strings.TrimSpace(firstPhotoFile)
	if firstFile != "" {
		if firstFile, err = rawFilename("first_photo_file", firstFile); err != nil {
			return CaseAnswer{}, err
		}
	}
	secondFile := strings.TrimSpace(secondPhotoFile)
	if secondFile != "" {
		if secondFile, err = rawFilename("second_photo_file", secondFile); err != nil {
			return CaseAnswer{}, err
		}
	}
	return CaseAnswer{
		FirstCase:       checkedFirst,
		SecondCase:      checkedSecond,
		Pick:            checkedPick,
		FirstPhotoFile:  firstFile,
		SecondPhotoFile: secondFile,
	}, nil
}

type CaseResult struct {
	FirstCase   string
	SecondCase  string
	Pick        string
	FirstPhoto  string
	SecondPhoto string
	Provider    string
}
