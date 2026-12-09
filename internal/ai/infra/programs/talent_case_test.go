package programs

import (
	"testing"
)

func TestDecodeCaseAnswerFromCLIEnvelope(t *testing.T) {
	raw := `{"type":"result","structured_output":{"first_case":"Ada envisioned general-purpose computing.","second_case":"Grace built the first compiler.","pick":"Pick: Ada Lovelace for sheer foresight.","first_photo_file":"first.jpg","second_photo_file":"second.png"}}`
	answer, err := decodeCaseAnswer(raw)
	if err != nil {
		t.Fatalf("decodeCaseAnswer: %v", err)
	}
	if answer.FirstCase != "Ada envisioned general-purpose computing." ||
		answer.SecondCase != "Grace built the first compiler." ||
		answer.Pick != "Pick: Ada Lovelace for sheer foresight." ||
		answer.FirstPhotoFile != "first.jpg" ||
		answer.SecondPhotoFile != "second.png" {
		t.Fatalf("unexpected decoded answer: %+v", answer)
	}
}
