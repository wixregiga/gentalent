package domain

import (
	"path/filepath"
	"strings"
)

const (
	championPortraitFile = "champion.jpg"
	championSourcesFile  = "sources.json"
)

type ChampionSubject struct {
	Name          string
	Period        string
	Dir           string
	FallbackPhoto string
}

func (s ChampionSubject) Raw() string {
	return filepath.Join(s.Dir, rawFolder)
}

func (s ChampionSubject) PortraitPath() string {
	return filepath.Join(s.Dir, championPortraitFile)
}

func (s ChampionSubject) SourcesPath() string {
	return filepath.Join(s.Dir, championSourcesFile)
}

type ChampionPortraitAnswer struct {
	Found     bool
	PhotoFile string
	Source    string
	Summary   string
}

func NewChampionPortraitAnswer(found bool, photoFile, source, summary string) (ChampionPortraitAnswer, error) {
	if !found {
		return ChampionPortraitAnswer{}, nil
	}
	file, err := rawFilename("photo_file", photoFile)
	if err != nil {
		return ChampionPortraitAnswer{}, err
	}
	checkedSummary := ""
	if strings.TrimSpace(summary) != "" {
		checkedSummary, err = oneLine("summary", summary, blurbLimit)
		if err != nil {
			return ChampionPortraitAnswer{}, err
		}
	}
	return ChampionPortraitAnswer{
		Found:     true,
		PhotoFile: file,
		Source:    sourceLink(source),
		Summary:   checkedSummary,
	}, nil
}

type ChampionMediaResult struct {
	Path     string
	Provider string
	Sources  string
	Summary  string
}
