package programs

import (
	"strconv"
	"strings"
	"testing"
)

const sameJSON = `{"same":true,"reason":"Both refer to Ada Lovelace, missing one letter."}`

func TestDecodeSameAnswerUnwrapsCLIFormats(t *testing.T) {
	quoted := strconv.Quote(sameJSON)
	shapes := map[string]string{
		"codex output":             sameJSON + "\n",
		"claude envelope":          `{"type":"result","subtype":"success","is_error":false,"structured_output":` + sameJSON + `}`,
		"agy result string":        `{"result":` + quoted + `}`,
		"result string with fence": `{"result":` + strconv.Quote("Result:\n```json\n"+sameJSON+"\n```") + `}`,
		"distinct false":           `{"same":false,"reason":"Two separate astronomers with the same surname."}`,
	}
	for label, output := range shapes {
		answer, err := decodeSameAnswer(output)
		if err != nil {
			t.Errorf("%s: %v", label, err)
			continue
		}
		if label == "distinct false" {
			if answer.Same {
				t.Errorf("%s: expected Same=false, got %+v", label, answer)
			}
			continue
		}
		if !answer.Same || !strings.Contains(answer.Reason, "Ada Lovelace") {
			t.Errorf("%s: unexpected answer %+v", label, answer)
		}
	}
}

func TestDecodeSameAnswerRefusesMalformedOutput(t *testing.T) {
	for label, output := range map[string]string{
		"empty":        " ",
		"no same flag": `{"reason":"Same person."}`,
		"same as text": `{"same":"true","reason":"Same person."}`,
		"blank reason": `{"same":true,"reason":"   "}`,
	} {
		if _, err := decodeSameAnswer(output); err == nil {
			t.Errorf("%s: expected error", label)
		}
	}
}
