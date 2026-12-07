package programs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gentalent/internal/ai/port"
)

const championJSON = `{"found":true,"photo_file":"champion.jpg","source_url":"https://example.org/ada-portrait","summary":"Iconic studio portrait of Ada Lovelace."}`

const championNotFoundJSON = `{"found":false,"photo_file":"","source_url":"","summary":""}`

func TestDecodeChampionPortraitAnswerUnwrapsEveryCLIShape(t *testing.T) {
	quoted := strconv.Quote(championJSON)
	shapes := map[string]string{
		"codex output file":        championJSON + "\n",
		"claude envelope":          `{"type":"result","subtype":"success","is_error":false,"result":"","structured_output":` + championJSON + `}`,
		"result object":            `{"type":"result","result":` + championJSON + `}`,
		"result string":            `{"type":"result","result":` + quoted + `}`,
		"result string with fence": `{"result":` + strconv.Quote("Done:\n```json\n"+championJSON+"\n```") + `}`,
		"fenced block":             "Saved portrait.\n```json\n" + championJSON + "\n```",
		"prose around object":      "Here is the answer: " + championJSON + " Done.",
	}
	for label, output := range shapes {
		answer, err := decodeChampionPortraitAnswer(output)
		if err != nil {
			t.Errorf("%s: %v", label, err)
			continue
		}
		if !answer.Found || answer.PhotoFile != "champion.jpg" || answer.Source != "https://example.org/ada-portrait" || answer.Summary != "Iconic studio portrait of Ada Lovelace." {
			t.Errorf("%s: got %+v", label, answer)
		}
	}
}

func TestDecodeChampionPortraitAnswerReadsNotFoundAndRejectsInvalid(t *testing.T) {
	answer, err := decodeChampionPortraitAnswer(championNotFoundJSON)
	if err != nil || answer.Found || answer.PhotoFile != "" {
		t.Fatalf("not found got %+v, %v", answer, err)
	}

	invalid := map[string]string{
		"empty":         "  \n",
		"no found flag": `{"photo_file":"champion.jpg","source_url":"","summary":""}`,
		"missing photo": strings.Replace(championJSON, `"champion.jpg"`, `""`, 1),
		"escaping path": strings.Replace(championJSON, `"champion.jpg"`, `"../secret.jpg"`, 1),
		"found string":  strings.Replace(championJSON, `"found":true`, `"found":"yes"`, 1),
	}
	for label, output := range invalid {
		if _, err := decodeChampionPortraitAnswer(output); err == nil {
			t.Errorf("%s accepted", label)
		}
	}
}

func TestEveryProviderFindsChampionPortraitWithChampionSchema(t *testing.T) {
	setSecretKeys(t)
	claude := installFake(t, "claude", printWho(`{"type":"result","structured_output":%s}`, championJSON))
	task := taskIn(t)
	got, err := (Claude{}).FindPortrait(context.Background(), task)
	if err != nil || !got.Found || got.PhotoFile != "champion.jpg" {
		t.Fatalf("claude got %+v, %v", got, err)
	}
	want := []string{"-p", "--model", "the-model", "--effort", "low", "--no-session-persistence", "--disable-slash-commands",
		"--permission-mode", "bypassPermissions", "--add-dir", task.Raw, "--output-format", "json", "--json-schema", championSchema, "the prompt"}
	if args := claude.args(t); strings.Join(args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("claude args %q", args)
	}
	requireEnvironmentHasNoKeys(t, claude)

	agy := installFake(t, "agy", printWho("%s", championJSON))
	task = taskIn(t)
	got, err = (Agy{}).FindPortrait(context.Background(), task)
	if err != nil || !got.Found || got.PhotoFile != "champion.jpg" {
		t.Fatalf("agy got %+v, %v", got, err)
	}
	schema := filepath.Join(task.Folder, "champion.schema.json")
	if written, err := os.ReadFile(schema); err != nil || string(written) != championSchema {
		t.Fatalf("agy schema %q, %v", written, err)
	}
	requireEnvironmentHasNoKeys(t, agy)

	codex := installFake(t, "codex", strings.Replace(codexWritesOutputFile, manifestJSON, championJSON, 1))
	task = taskIn(t)
	got, err = (Codex{}).FindPortrait(context.Background(), task)
	if err != nil || !got.Found || got.PhotoFile != "champion.jpg" {
		t.Fatalf("codex got %+v, %v", got, err)
	}
	schema = filepath.Join(task.Folder, "champion.schema.json")
	if written, err := os.ReadFile(schema); err != nil || string(written) != championSchema {
		t.Fatalf("codex schema %q, %v", written, err)
	}
	requireEnvironmentHasNoKeys(t, codex)

	agents := ChampionPortraitAgents()
	for _, key := range []string{"codex", "claude", "agy"} {
		if agents[key] == nil {
			t.Errorf("ChampionPortraitAgents missing %s", key)
		}
	}
}

func symlinkedRawFolder(t *testing.T) (task, outside string) {
	t.Helper()
	outside = t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "keep.jpg"), []byte("a photo the bot never made"), 0o644); err != nil {
		t.Fatal(err)
	}
	task = t.TempDir()
	if err := os.Symlink(outside, filepath.Join(task, "raw")); err != nil {
		t.Fatal(err)
	}
	return task, outside
}

func TestRawFolderThatIsASymlinkIsNeverEmptied(t *testing.T) {
	task, outside := symlinkedRawFolder(t)
	if err := emptyRawFolder(filepath.Join(task, "raw")); err == nil {
		t.Fatal("a raw folder that is a symbolic link is refused")
	}
	if _, err := os.Stat(filepath.Join(outside, "keep.jpg")); err != nil {
		t.Fatalf("the folder the link points at keeps its files: %v", err)
	}

	claude := installFake(t, "claude", printWho(`{"type":"result","structured_output":%s}`, championJSON))
	if _, err := (Claude{}).FindPortrait(context.Background(), port.Task{Model: "the-model", Prompt: "the prompt", Folder: task, Raw: filepath.Join(task, "raw")}); err == nil {
		t.Fatal("a search into a symlinked raw folder is refused")
	}
	if _, err := os.Stat(filepath.Join(claude.dir, "args")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the AI program never runs against a symlinked raw folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "keep.jpg")); err != nil {
		t.Fatalf("the folder the link points at keeps its files: %v", err)
	}

	real := filepath.Join(t.TempDir(), "raw")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "old.jpg"), []byte("an earlier search"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := emptyRawFolder(real); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(real); len(entries) != 0 {
		t.Fatalf("a real raw folder is emptied, still holds %v", entries)
	}
}

func TestCheckRefusesPhotosReachedThroughSymlinks(t *testing.T) {
	task, outside := symlinkedRawFolder(t)
	images := ImageMagick{identify: "/nonexistent/identify", convert: "/nonexistent/convert"}
	if err := images.Check(context.Background(), filepath.Join(task, "raw", "keep.jpg")); err == nil || !strings.Contains(err.Error(), "missing or invalid raw image file") {
		t.Fatalf("a photo inside a symlinked raw folder is refused before identify runs, got %v", err)
	}

	raw := filepath.Join(t.TempDir(), "raw")
	if err := os.MkdirAll(raw, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "keep.jpg"), filepath.Join(raw, "linked.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := images.Check(context.Background(), filepath.Join(raw, "linked.jpg")); err == nil || !strings.Contains(err.Error(), "missing or invalid raw image file") {
		t.Fatalf("a photo that is a symbolic link is refused before identify runs, got %v", err)
	}
}
