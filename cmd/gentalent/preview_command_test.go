package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gentalent/internal/messaging/infra/worker"
)

func TestPreviewUsesDryRunSenderAndWorktreeLocalStateWithoutBeeper(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "preview-root")
	code, out, errs := gentalent(t, "preview", "--state-dir", dir, "--once")
	if code != 0 {
		t.Fatalf("preview exit = %d, out = %q, errs = %q", code, out, errs)
	}
	if !strings.Contains(out, "DRY RUN: isolated worktree preview") {
		t.Fatalf("missing dry-run banner in %q", out)
	}
	if !strings.Contains(out, "PREVIEW: @gentalent-bot says:") || !strings.Contains(out, "Ada Lovelace") {
		t.Fatalf("missing PREVIEW reply for Ada Lovelace in %q", out)
	}
	for _, wantFile := range []string{
		filepath.Join(dir, "inbox.jsonl"),
		filepath.Join(dir, "state", "dryrun-nominations.sqlite3"),
		filepath.Join(dir, "state", "dryrun-messaging.sqlite3"),
	} {
		if _, err := os.Stat(wantFile); err != nil {
			t.Fatalf("expected %s: %v", wantFile, err)
		}
	}
	for _, liveFile := range []string{
		filepath.Join(dir, "state", "nominations.sqlite3"),
		filepath.Join(dir, "state", "messaging.sqlite3"),
	} {
		if _, err := os.Stat(liveFile); err == nil {
			t.Fatalf("unexpected non-dryrun database %s", liveFile)
		}
	}
}

func TestPreviewKeepStateProcessesAppendedFictionalVote(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "preview-root")
	if code, out, errs := gentalent(t, "preview", "--state-dir", dir, "--once"); code != 0 {
		t.Fatalf("initial preview failed: %d %q %q", code, out, errs)
	}

	inboxPath := filepath.Join(dir, "inbox.jsonl")
	file, err := os.OpenFile(inboxPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("{\"sender\":\"member-blair\",\"text\":\"!Y 1\"}\n"); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	code, out, errs := gentalent(t, "preview", "--state-dir", dir, "--keep-state", "--once")
	if code != 0 {
		t.Fatalf("keep-state preview exit = %d, out = %q, errs = %q", code, out, errs)
	}
	if !strings.Contains(out, "PREVIEW: @gentalent-bot says:") || !strings.Contains(out, "2/3 votes in") {
		t.Fatalf("expected vote PREVIEW reply in %q", out)
	}
	if strings.Contains(out, "Wrote the first published computer program") {
		t.Fatalf("keep-state replayed initial nomination announcement: %q", out)
	}
}

func TestPreviewResetStartsCleanWhenKeepStateIsFalse(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "preview-root")
	code1, out1, errs1 := gentalent(t, "preview", "--state-dir", dir, "--once")
	if code1 != 0 || !strings.Contains(out1, "PREVIEW: @gentalent-bot says:") || !strings.Contains(out1, "Ada Lovelace") {
		t.Fatalf("first run failed: %d %q %q", code1, out1, errs1)
	}
	code2, out2, errs2 := gentalent(t, "preview", "--state-dir", dir, "--once")
	if code2 != 0 || !strings.Contains(out2, "PREVIEW: @gentalent-bot says:") || !strings.Contains(out2, "Ada Lovelace") {
		t.Fatalf("second fresh run failed: %d %q %q", code2, out2, errs2)
	}
}

func TestPreviewDoubleBangNominationDoesNotPanicWithoutAI(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "preview-root")
	if code, out, errs := gentalent(t, "preview", "--state-dir", dir, "--once"); code != 0 {
		t.Fatalf("initial preview failed: %d %q %q", code, out, errs)
	}

	inboxPath := filepath.Join(dir, "inbox.jsonl")
	file, err := os.OpenFile(inboxPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("{\"sender\":\"member-blair\",\"text\":\"!!gt Grace Hopper. Compiler pioneer\"}\n"); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	code, out, errs := gentalent(t, "preview", "--state-dir", dir, "--keep-state", "--once")
	if code != 0 {
		t.Fatalf("double-bang preview exit = %d, out = %q, errs = %q", code, out, errs)
	}
	if !strings.Contains(out, "PREVIEW: @gentalent-bot says:") || !strings.Contains(out, "Grace Hopper") {
		t.Fatalf("missing PREVIEW reply for Grace Hopper in %q", out)
	}
}

func TestPreviewRefusesConcurrentRunOnSameStateDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "preview-root")
	stateDir := filepath.Join(dir, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(stateDir, "keep-me")
	if err := os.WriteFile(sentinel, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock, err := worker.LockDatabase(filepath.Join(dir, "preview"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()

	code, out, errs := gentalent(t, "preview", "--state-dir", dir, "--once")
	if code != 1 || out != "" || !strings.Contains(errs, "another GenTalent operation is using this database") {
		t.Fatalf("concurrent preview = %d, out = %q, errs = %q", code, out, errs)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("refused concurrent preview removed state sentinel: %v", err)
	}
}
