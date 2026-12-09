package programs

import (
	"encoding/json"

	"gentalent/internal/ai/domain"
)

const caseSchema = `{"type":"object","properties":{` +
	`"first_case":{"type":"string","description":"Concise 1-2 sentence case for first_name (under 260 characters)."},` +
	`"second_case":{"type":"string","description":"Concise 1-2 sentence case for second_name (under 260 characters)."},` +
	`"pick":{"type":"string","description":"Short clear verdict naming who is more talented and why (under 180 characters)."},` +
	`"first_photo_file":{"type":"string","description":"Filename of first_name portrait saved in raw_dir; empty if none found."},` +
	`"second_photo_file":{"type":"string","description":"Filename of second_name portrait saved in raw_dir; empty if none found."}},` +
	`"required":["first_case","second_case","pick","first_photo_file","second_photo_file"],"additionalProperties":false}`

type casePayload struct {
	FirstCase       string `json:"first_case"`
	SecondCase      string `json:"second_case"`
	Pick            string `json:"pick"`
	FirstPhotoFile  string `json:"first_photo_file"`
	SecondPhotoFile string `json:"second_photo_file"`
}

func isCaseAnswer(object map[string]any) bool {
	_, hasFirst := object["first_case"]
	_, hasSecond := object["second_case"]
	_, hasPick := object["pick"]
	return hasFirst && hasSecond && hasPick
}

func decodeCaseAnswer(output string) (domain.CaseAnswer, error) {
	payload, err := parseJSON(output)
	if err != nil {
		return domain.CaseAnswer{}, err
	}
	object, err := agentObject(payload, isCaseAnswer)
	if err != nil {
		return domain.CaseAnswer{}, err
	}
	encoded, err := json.Marshal(object)
	if err != nil {
		return domain.CaseAnswer{}, err
	}
	var decoded casePayload
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return domain.CaseAnswer{}, err
	}
	return domain.NewCaseAnswer(decoded.FirstCase, decoded.SecondCase, decoded.Pick, decoded.FirstPhotoFile, decoded.SecondPhotoFile)
}
