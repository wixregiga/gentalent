package programs

import (
	"encoding/json"
	"errors"

	"gentalent/internal/ai/domain"
)

const championSchema = `{"type":"object","properties":{` +
	`"found":{"type":"boolean","description":"true when a clear portrait photo of the public figure was saved in raw_dir."},` +
	`"photo_file":{"type":"string","description":"Filename of the portrait photo saved in raw_dir; empty when not found."},` +
	`"source_url":{"type":"string","description":"The page or image source URL for the portrait; empty when none."},` +
	`"summary":{"type":"string","description":"Short one-line description of the portrait; empty when none."}},` +
	`"required":["found","photo_file","source_url","summary"],"additionalProperties":false}`

type championPortraitPayload struct {
	Found     *bool  `json:"found"`
	PhotoFile string `json:"photo_file"`
	SourceURL string `json:"source_url"`
	Summary   string `json:"summary"`
}

func isChampionPortraitAnswer(object map[string]any) bool {
	_, hasFound := object["found"]
	return hasFound
}

func decodeChampionPortraitAnswer(output string) (domain.ChampionPortraitAnswer, error) {
	payload, err := parseJSON(output)
	if err != nil {
		return domain.ChampionPortraitAnswer{}, err
	}
	object, err := agentObject(payload, isChampionPortraitAnswer)
	if err != nil {
		return domain.ChampionPortraitAnswer{}, err
	}
	encoded, err := json.Marshal(object)
	if err != nil {
		return domain.ChampionPortraitAnswer{}, err
	}
	var decoded championPortraitPayload
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return domain.ChampionPortraitAnswer{}, err
	}
	if decoded.Found == nil {
		return domain.ChampionPortraitAnswer{}, errors.New("agent output has no found flag")
	}
	return domain.NewChampionPortraitAnswer(*decoded.Found, decoded.PhotoFile, decoded.SourceURL, decoded.Summary)
}
