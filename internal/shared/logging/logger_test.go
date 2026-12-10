package logging_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"gentalent/internal/shared/logging"
)

func TestNewWritesStructuredTextAndGroupScope(t *testing.T) {
	var buf bytes.Buffer
	base := logging.New(&buf, logging.Options{})
	grouped := logging.ForGroup(base, "alpha")
	grouped.Warn("vote notice", logging.KeySignal, "comma_before_number")
	got := buf.String()
	for _, want := range []string{"level=WARN", `msg="vote notice"`, "group=alpha", "signal=comma_before_number"} {
		if !strings.Contains(got, want) {
			t.Fatalf("text log missing %q:\n%s", want, got)
		}
	}
}

func TestNewSupportsJSONFormatAndLevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	logger := logging.New(&buf, logging.Options{Level: slog.LevelWarn, Format: logging.JSON, Group: "beta"})
	logger.Info("ignored")
	logger.Warn("kept", logging.KeyReplyKey, "k1")
	var record map[string]any
	if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
		t.Fatalf("json output invalid: %v\n%s", err, buf.String())
	}
	if record["msg"] != "kept" || record[logging.KeyGroup] != "beta" || record[logging.KeyReplyKey] != "k1" {
		t.Fatalf("unexpected record: %+v", record)
	}
}

func TestNilWriterAndNilBaseNeverPanic(t *testing.T) {
	logging.New(nil, logging.Options{}).Warn("silent")
	logging.ForGroup(nil, "alpha").Info("silent")
	logging.Discard().Error("silent")
}
