package programs

import (
	"encoding/json"
	"errors"

	"gentalent/internal/ai/domain"
)

const sameSchema = `{"type":"object","properties":{` +
	`"same":{"type":"boolean","description":"true only when both entries refer to the same real-world person."},` +
	`"reason":{"type":"string","description":"One concise sentence under 200 characters explaining why."}},` +
	`"required":["same","reason"],"additionalProperties":false}`

type samePayload struct {
	Same   *bool  `json:"same"`
	Reason string `json:"reason"`
}

func isSameAnswer(object map[string]any) bool {
	_, hasSame := object["same"]
	return hasSame
}

func decodeSameAnswer(output string) (domain.SameAnswer, error) {
	payload, err := parseJSON(output)
	if err != nil {
		return domain.SameAnswer{}, err
	}
	object, err := agentObject(payload, isSameAnswer)
	if err != nil {
		return domain.SameAnswer{}, err
	}
	encoded, err := json.Marshal(object)
	if err != nil {
		return domain.SameAnswer{}, err
	}
	var decoded samePayload
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return domain.SameAnswer{}, err
	}
	if decoded.Same == nil {
		return domain.SameAnswer{}, errors.New("agent output has no same flag")
	}
	return domain.NewSameAnswer(*decoded.Same, decoded.Reason)
}
