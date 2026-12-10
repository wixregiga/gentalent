package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	mdomain "gentalent/internal/messaging/domain"
	msqlite "gentalent/internal/messaging/infra/sqlite"
	"gentalent/internal/messaging/infra/worker"
	mport "gentalent/internal/messaging/port"
	nsqlite "gentalent/internal/nominations/infra/sqlite"
	"gentalent/internal/shared/sqlitedb"
)

func TestBackupCopiesEachExistingDatabaseBesideIt(t *testing.T) {
	dir := t.TempDir()
	config := writeConfig(t, dir, nil)
	if code, out, errs := gentalent(t, "--config", config, "backup", "--live", "--label", "before-abc1234"); code != 0 || out != "" {
		t.Fatalf("with no database yet, a backup copies nothing and succeeds: %d %q %q", code, out, errs)
	}

	cfg, err := loadConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	databases, err := openWorker(t.Context(), cfg.flatGroup(), true, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer databases.close()
	if err := databases.inbox.Enqueue(t.Context(), []mdomain.Outgoing{{Key: "reply-1", Text: "committed before the backup"}}); err != nil {
		t.Fatal(err)
	}

	code, out, errs := gentalent(t, "--config", config, "backup", "--live", "--label", "before-abc1234")
	if code != 0 {
		t.Fatalf("a backup while the bot holds the databases open succeeds: %d %q", code, errs)
	}
	backups := filepath.Join(dir, ".state", "backups")
	for _, name := range []string{"nominations", "messaging"} {
		matches, err := filepath.Glob(filepath.Join(backups, name+"-*-before-abc1234.sqlite3"))
		if err != nil || len(matches) != 1 {
			t.Fatalf("one %s backup named by its label: %v %v", name, matches, err)
		}
		if !strings.Contains(out, "Backed up "+name+".sqlite3 to "+matches[0]) {
			t.Fatalf("the backup of %s is reported: %q", name, out)
		}
		info, err := os.Stat(matches[0])
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("a backup holds the ballot, so only its owner reads it: %v %v", info, err)
		}
	}

	matches, _ := filepath.Glob(filepath.Join(backups, "messaging-*-before-abc1234.sqlite3"))
	copied, err := sqlitedb.Open(t.Context(), matches[0], sqlitedb.ReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	reply, err := msqlite.New(copied).Reply(t.Context(), "reply-1")
	if err != nil || reply.Text != "committed before the backup" {
		t.Fatalf("the backup holds every committed row: %+v %v", reply, err)
	}

	if code, _, errs := gentalent(t, "--config", config, "backup", "--live", "--label", "../escape"); code != 2 || !strings.Contains(errs, "--label") {
		t.Fatalf("a label that names another folder is refused: %d %q", code, errs)
	}
	if code, _, _ := gentalent(t, "--config", config, "backup", "--live"); code != 2 {
		t.Fatal("a backup without a label is refused")
	}
}

func migrateDatabase(t *testing.T, path string, migrations []sqlitedb.Migration) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sqlitedb.Open(context.Background(), path, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := sqlitedb.Migrate(context.Background(), db, migrations); err != nil {
		t.Fatal(err)
	}
}

func crashedMidWrite(t *testing.T, path string, migrations []sqlitedb.Migration) {
	t.Helper()
	db, err := sqlitedb.Open(context.Background(), path, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlitedb.Migrate(context.Background(), db, migrations); err != nil {
		db.Close()
		t.Fatal(err)
	}
	unwritten, err := os.ReadFile(path + "-wal")
	db.Close()
	if err != nil || len(unwritten) == 0 {
		t.Fatalf("the migration is still in the write-ahead file: %v", err)
	}
	if err := os.WriteFile(path+"-wal", unwritten, 0o600); err != nil {
		t.Fatal(err)
	}
}

func ballotState(t *testing.T, path string) (version int, tables []string) {
	t.Helper()
	db, err := sqlitedb.Open(context.Background(), path, sqlitedb.ReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if version, err = sqlitedb.Version(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query("SELECT type || ' ' || name || ' ' || COALESCE(sql, '') FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return version, tables
}

func TestRestoreIfNewerSchemaPutsBackTheBackupOnlyAfterAnUpgrade(t *testing.T) {
	dir := t.TempDir()
	config := writeConfig(t, dir, nil)
	cfg, err := loadConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	paths := cfg.flatGroup().databases(true)
	before := len(nsqlite.Migrations()) - 1
	migrateDatabase(t, paths.nominations, nsqlite.Migrations()[:before])
	beforeVersion, beforeTables := ballotState(t, paths.nominations)
	migrateDatabase(t, paths.messaging, msqlite.Migrations())
	if code, _, errs := gentalent(t, "--config", config, "backup", "--live", "--label", "before-abc1234"); code != 0 {
		t.Fatalf("backup: %d %q", code, errs)
	}
	messagingVersion, _ := ballotState(t, paths.messaging)

	crashedMidWrite(t, paths.nominations, nsqlite.Migrations())
	if version, upgradedTables := ballotState(t, paths.nominations); version != beforeVersion+1 || slices.Equal(upgradedTables, beforeTables) {
		t.Fatalf("the new build migrated the ballot, got version %d tables %v", version, upgradedTables)
	}
	held, err := worker.LockDatabase(paths.nominations)
	if err != nil {
		t.Fatal(err)
	}
	code, _, errs := gentalent(t, "--config", config, "restore", "--live", "--if-newer-schema", "--label", "before-abc1234")
	held.Close()
	if code != 1 || !strings.Contains(errs, "another GenTalent operation") {
		t.Fatalf("a restore while the bot holds the ballot is refused: %d %q", code, errs)
	}
	if version, _ := ballotState(t, paths.nominations); version != beforeVersion+1 {
		t.Fatalf("a refused restore leaves the ballot alone, got version %d", version)
	}

	if code, out, errs := gentalent(t, "--config", config, "restore", "--live", "--if-newer-schema", "--label", "before-abc1234"); code != 0 || !strings.Contains(out, "Restored nominations.sqlite3 from ") || !strings.Contains(out, "Restored messaging.sqlite3 from ") {
		t.Fatalf("upgrading any group database restores the paired group checkpoint: %d %q %q", code, out, errs)
	}
	for _, sidecar := range []string{paths.nominations + "-wal", paths.nominations + "-shm", paths.messaging + "-wal", paths.messaging + "-shm"} {
		if _, err := os.Stat(sidecar); err == nil {
			t.Fatalf("no write-ahead file of a replaced database is left to replay: %s", sidecar)
		}
	}
	if version, restoredTables := ballotState(t, paths.nominations); version != beforeVersion || !slices.Equal(restoredTables, beforeTables) {
		t.Fatalf("the ballot is back at version %d with pre-upgrade tables %v, got version %d tables %v", beforeVersion, beforeTables, version, restoredTables)
	}
	if version, _ := ballotState(t, paths.messaging); version != messagingVersion {
		t.Fatalf("the paired messaging database is back at version %d, got version %d", messagingVersion, version)
	}
	if info, err := os.Stat(paths.nominations); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the restored ballot stays private: %v %v", info, err)
	}

	if code, out, errs := gentalent(t, "--config", config, "restore", "--live", "--if-newer-schema", "--label", "before-abc1234"); code != 0 || strings.Contains(out, "Restored") || strings.Count(out, "Skipped") != 2 {
		t.Fatalf("at the backup's schema nothing is restored again: %d %q %q", code, out, errs)
	}

	migrateDatabase(t, paths.nominations, nsqlite.Migrations())
	stale := filepath.Join(filepath.Dir(paths.nominations), "backups", "nominations-20000101-000000-before-abc1234.sqlite3")
	if err := copyDatabase(t.Context(), paths.nominations, stale); err != nil {
		t.Fatal(err)
	}
	if code, out, errs := gentalent(t, "--config", config, "restore", "--live", "--label", "before-abc1234"); code != 0 || strings.Contains(out, stale) {
		t.Fatalf("the newest backup with the label is restored, not an older one: %d %q %q", code, out, errs)
	}
	if version, _ := ballotState(t, paths.nominations); version != beforeVersion {
		t.Fatalf("the newest backup holds version %d, got %d", beforeVersion, version)
	}

	if code, _, errs := gentalent(t, "--config", config, "restore", "--live", "--label", "before-0000000"); code != 1 || !strings.Contains(errs, "no backup labelled before-0000000") {
		t.Fatalf("a database without a backup under the label is reported and left alone: %d %q", code, errs)
	}
	if code, _, _ := gentalent(t, "--config", config, "restore", "--live"); code != 2 {
		t.Fatal("a restore without a label is refused")
	}

	empty := t.TempDir()
	if code, out, errs := gentalent(t, "--config", writeConfig(t, empty, nil), "restore", "--live", "--if-newer-schema", "--label", "before-abc1234"); code != 0 || strings.Count(out, "Skipped") != 2 {
		t.Fatalf("with no database and no backup there is nothing to restore: %d %q %q", code, out, errs)
	}
}

func TestRestoreIfNewerSchemaReconcilesMessagingAfterFailedMigratingDeploy(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	config := writeConfig(t, dir, nil)
	cfg, err := loadConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	paths := cfg.flatGroup().databases(true)
	before := len(nsqlite.Migrations()) - 1
	migrateDatabase(t, paths.nominations, nsqlite.Migrations()[:before])
	_, beforeTables := ballotState(t, paths.nominations)
	migrateDatabase(t, paths.messaging, msqlite.Migrations())

	msgDB, err := sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	msgStore := msqlite.New(msgDB)
	if _, err := msgStore.Arm(ctx, mport.Baseline{Cursor: "c1", ArmedAt: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	if err := msgStore.SavePage(ctx, "c1", "c1", []mport.InboxItem{{
		SortKey: "1",
		Message: mdomain.Incoming{ID: "msg-1", Sender: alexID, Text: "!gt Ada Lovelace. Pioneer", SentAt: time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := msgDB.Close(); err != nil {
		t.Fatal(err)
	}

	if code, _, errs := gentalent(t, "--config", config, "backup", "--live", "--label", "before-upgrade"); code != 0 {
		t.Fatalf("backup: %d %q", code, errs)
	}

	migrateDatabase(t, paths.nominations, nsqlite.Migrations())
	msgDB, err = sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	msgStore = msqlite.New(msgDB)
	if err := msgStore.SavePage(ctx, "c1", "c2", nil); err != nil {
		t.Fatal(err)
	}
	if err := msgStore.Handled(ctx, "msg-1"); err != nil {
		t.Fatal(err)
	}
	if next, err := msgStore.Next(ctx); err != nil || next != nil {
		t.Fatalf("before rollback, msg-1 was consumed from inbox: %+v %v", next, err)
	}
	if err := msgDB.Close(); err != nil {
		t.Fatal(err)
	}

	code, out, errs := gentalent(t, "--config", config, "restore", "--live", "--if-newer-schema", "--label", "before-upgrade")
	if code != 0 || !strings.Contains(out, "Restored nominations.sqlite3 from ") || !strings.Contains(out, "Restored messaging.sqlite3 from ") {
		t.Fatalf("paired rollback must restore both nominations and messaging: %d %q %q", code, out, errs)
	}
	if version, restoredTables := ballotState(t, paths.nominations); version != before || !slices.Equal(restoredTables, beforeTables) {
		t.Fatalf("nominations must roll back to version %d with pre-upgrade tables %v, got version %d (%v)", before, beforeTables, version, restoredTables)
	}

	restoredMsgDB, err := sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	defer restoredMsgDB.Close()
	restoredStore := msqlite.New(restoredMsgDB)
	baseline, err := restoredStore.Baseline(ctx)
	if err != nil || baseline.Cursor != "c1" {
		t.Fatalf("messaging cursor must roll back to c1, got %+v %v", baseline, err)
	}
	next, err := restoredStore.Next(ctx)
	if err != nil || next == nil || next.ID != "msg-1" {
		t.Fatalf("msg-1 must return to inbox for replay after rollback, got %+v %v", next, err)
	}
	var processed bool
	if err := restoredMsgDB.QueryRow("SELECT EXISTS(SELECT 1 FROM processed WHERE message_id = 'msg-1')").Scan(&processed); err != nil {
		t.Fatal(err)
	}
	if processed {
		t.Fatal("msg-1 must not remain marked processed after rollback")
	}
}

func TestBackupRequireStoppedAndTwoPhaseAtomicRestoreRecoversFromSplitFailure(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	config := writeConfig(t, dir, nil)
	cfg, err := loadConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	paths := cfg.flatGroup().databases(true)
	before := len(nsqlite.Migrations()) - 1
	migrateDatabase(t, paths.nominations, nsqlite.Migrations()[:before])
	_, beforeTables := ballotState(t, paths.nominations)
	migrateDatabase(t, paths.messaging, msqlite.Migrations())

	msgDB, err := sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	msgStore := msqlite.New(msgDB)
	if _, err := msgStore.Arm(ctx, mport.Baseline{Cursor: "c1", ArmedAt: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	if err := msgStore.SavePage(ctx, "c1", "c1", []mport.InboxItem{{
		SortKey: "1",
		Message: mdomain.Incoming{ID: "msg-1", Sender: alexID, Text: "!gt Ada Lovelace. Pioneer", SentAt: time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := msgDB.Close(); err != nil {
		t.Fatal(err)
	}

	heldMsg, err := worker.LockDatabase(paths.messaging)
	if err != nil {
		t.Fatal(err)
	}
	code, _, errs := gentalent(t, "--config", config, "backup", "--live", "--require-stopped", "--label", "before-upgrade")
	heldMsg.Close()
	if code != 1 || !strings.Contains(errs, "another GenTalent operation") {
		t.Fatalf("backup --require-stopped while messaging lock is held must fail before copying: %d %q", code, errs)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, ".state", "backups", "*-before-upgrade.sqlite3")); len(matches) != 0 {
		t.Fatalf("refused backup --require-stopped must create zero backups, got %v", matches)
	}

	if code, _, errs := gentalent(t, "--config", config, "backup", "--live", "--require-stopped", "--label", "before-upgrade"); code != 0 {
		t.Fatalf("backup --require-stopped: %d %q", code, errs)
	}

	upgradeAndConsume := func() {
		t.Helper()
		migrateDatabase(t, paths.nominations, nsqlite.Migrations())
		db, err := sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
		if err != nil {
			t.Fatal(err)
		}
		store := msqlite.New(db)
		if err := store.SavePage(ctx, "c1", "c2", nil); err != nil {
			t.Fatal(err)
		}
		if err := store.Handled(ctx, "msg-1"); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	upgradeAndConsume()

	origRename, origUndo := renameRestoreFile, undoRestoreFile
	t.Cleanup(func() {
		renameRestoreFile = origRename
		undoRestoreFile = origUndo
	})

	renameRestoreFile = func(src, dst string) error {
		if dst == paths.messaging {
			return errors.New("injected messaging rename failure")
		}
		return origRename(src, dst)
	}
	if _, err := restoreGroup(ctx, paths, "before-upgrade", true, false); err == nil {
		t.Fatal("expected restoreGroup to fail on injected messaging rename error")
	}
	if version, _ := ballotState(t, paths.nominations); version != before+1 {
		t.Fatalf("successful undo must return nominations to pre-restore version %d, got %d", before+1, version)
	}
	if _, err := os.Stat(restoreMarkerPath(paths.nominations)); !os.IsNotExist(err) {
		t.Fatalf("clean undo must clear pending restore marker, stat err=%v", err)
	}

	undoRestoreFile = func(src, dst string) error {
		if dst == paths.nominations {
			return errors.New("injected nominations undo failure")
		}
		return origUndo(src, dst)
	}
	_, splitErr := restoreGroup(ctx, paths, "before-upgrade", true, false)
	if splitErr == nil {
		t.Fatal("expected split failure when second rename and first undo both fail")
	}
	if !strings.Contains(splitErr.Error(), "displaced files preserved in ") {
		t.Fatalf("failed undo must name the preserved scratch dir in error, got %v", splitErr)
	}
	preservedDirs, _ := filepath.Glob(filepath.Join(filepath.Dir(paths.nominations), ".restore-*"))
	if len(preservedDirs) == 0 {
		t.Fatalf("failed undo must preserve .restore-* scratch directory with displaced prev files")
	}
	foundDisplacedNom := false
	for _, sdir := range preservedDirs {
		if _, err := os.Stat(filepath.Join(sdir, "prev-nominations.sqlite3")); err == nil {
			foundDisplacedNom = true
		}
	}
	if !foundDisplacedNom {
		t.Fatalf("expected displaced prev-nominations.sqlite3 preserved inside one of %v", preservedDirs)
	}
	if version, restoredTables := ballotState(t, paths.nominations); version != before || !slices.Equal(restoredTables, beforeTables) {
		t.Fatalf("split state leaves nominations at version %d while messaging stayed ahead, got %d (%v)", before, version, restoredTables)
	}
	if _, err := os.Stat(restoreMarkerPath(paths.nominations)); err != nil {
		t.Fatalf("split state must retain pending restore marker: %v", err)
	}

	if opened, err := openWorker(ctx, cfg.flatGroup(), true, time.Now); err == nil {
		opened.close()
		t.Fatal("openWorker must refuse to start while a pending restore marker exists")
	}
	if code, _, errs := gentalent(t, "--config", config, "backup", "--live", "--require-stopped", "--label", "after-split"); code != 1 || !strings.Contains(errs, "previous restore") {
		t.Fatalf("backup must refuse while a pending restore marker exists: %d %q", code, errs)
	}
	if code, _, errs := gentalent(t, "--config", config, "restore", "--live", "--if-newer-schema", "--label", "wrong-label"); code != 1 || !strings.Contains(errs, "before-upgrade") {
		t.Fatalf("mismatched label restore must refuse while pending marker requires before-upgrade: %d %q", code, errs)
	}
	if _, err := os.Stat(restoreMarkerPath(paths.nominations)); err != nil {
		t.Fatalf("refused mismatched-label restore must retain pending restore marker: %v", err)
	}

	renameRestoreFile = origRename
	undoRestoreFile = origUndo
	code, out, errs := gentalent(t, "--config", config, "restore", "--live", "--if-newer-schema", "--label", "before-upgrade")
	if code != 0 || !strings.Contains(out, "Restored nominations.sqlite3 from ") || !strings.Contains(out, "Restored messaging.sqlite3 from ") {
		t.Fatalf("retry with --if-newer-schema after split state must finish restoring both DBs: %d %q %q", code, out, errs)
	}
	if _, err := os.Stat(restoreMarkerPath(paths.nominations)); !os.IsNotExist(err) {
		t.Fatalf("successful retry must clear pending restore marker, stat err=%v", err)
	}
	opened, err := openWorker(ctx, cfg.flatGroup(), true, time.Now)
	if err != nil {
		t.Fatalf("openWorker must succeed after pending restore completes: %v", err)
	}
	if err := opened.close(); err != nil {
		t.Fatal(err)
	}

	restoredMsgDB, err := sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	defer restoredMsgDB.Close()
	baseline, err := msqlite.New(restoredMsgDB).Baseline(ctx)
	if err != nil || baseline.Cursor != "c1" {
		t.Fatalf("retried paired restore must roll messaging cursor back to c1, got %+v %v", baseline, err)
	}
	next, err := msqlite.New(restoredMsgDB).Next(ctx)
	if err != nil || next == nil || next.ID != "msg-1" {
		t.Fatalf("retried paired restore must recover msg-1 in inbox, got %+v %v", next, err)
	}
}

func TestAtomicBackupStagingPairedSelectionAndReplayGuard(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	config := writeConfig(t, dir, nil)
	cfg, err := loadConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	paths := cfg.flatGroup().databases(true)
	migrateDatabase(t, paths.nominations, nsqlite.Migrations())
	migrateDatabase(t, paths.messaging, msqlite.Migrations())

	origCopy := copyBackupFile
	origPublish := publishBackupFile
	t.Cleanup(func() {
		copyBackupFile = origCopy
		publishBackupFile = origPublish
	})

	copyBackupFile = func(ctx context.Context, src, dst string) error {
		if src == paths.messaging {
			return errors.New("injected messaging copy failure")
		}
		return origCopy(ctx, src, dst)
	}
	if err := backupGroup(ctx, cfg.flatGroup(), true, true, "20261102-120001", "before-partial", &strings.Builder{}); err == nil {
		t.Fatal("expected mid-backup copy error")
	}
	copyBackupFile = origCopy
	if matches, _ := filepath.Glob(filepath.Join(dir, ".state", "backups", "*-before-partial.sqlite3")); len(matches) != 0 {
		t.Fatalf("failed mid-backup must publish zero backup files, got %v", matches)
	}

	publishBackupFile = func(src, dst string) error {
		if strings.HasPrefix(filepath.Base(dst), "messaging-") {
			return errors.New("injected messaging publish failure")
		}
		return origPublish(src, dst)
	}
	if err := backupGroup(ctx, cfg.flatGroup(), true, true, "20261102-120002", "before-partial", &strings.Builder{}); err == nil {
		t.Fatal("expected mid-backup publish error")
	}
	publishBackupFile = origPublish
	if matches, _ := filepath.Glob(filepath.Join(dir, ".state", "backups", "*-before-partial.sqlite3")); len(matches) != 0 {
		t.Fatalf("failed backup publish must clean up earlier published files, got %v", matches)
	}

	if err := backupGroup(ctx, cfg.flatGroup(), true, true, "20261102-120003", "paired", &strings.Builder{}); err != nil {
		t.Fatalf("paired backup: %v", err)
	}
	if err := backupGroup(ctx, cfg.flatGroup(), true, true, "20261102-120003", "paired", &strings.Builder{}); err != nil {
		t.Fatalf("same-second retry backup must succeed with non-colliding suffix: %v", err)
	}
	firstNomBytes, err := os.ReadFile(filepath.Join(dir, ".state", "backups", "nominations-20261102-120003-paired.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	publishBackupFile = func(src, dst string) error {
		if strings.HasPrefix(filepath.Base(dst), "messaging-") {
			return errors.New("injected retry messaging publish failure")
		}
		return origPublish(src, dst)
	}
	if err := backupGroup(ctx, cfg.flatGroup(), true, true, "20261102-120003", "paired", &strings.Builder{}); err == nil {
		t.Fatal("expected third retry publish failure")
	}
	publishBackupFile = origPublish
	afterFailedRetryBytes, err := os.ReadFile(filepath.Join(dir, ".state", "backups", "nominations-20261102-120003-paired.sqlite3"))
	if err != nil || string(afterFailedRetryBytes) != string(firstNomBytes) {
		t.Fatalf("failed retry must never overwrite or delete earlier checkpoint files: err=%v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, ".state", "backups", "nominations-20261102-120003.002-paired*")); len(matches) != 0 {
		t.Fatalf("failed retry cleanup must remove only the new partial attempt, got %v", matches)
	}

	orphanNom := filepath.Join(dir, ".state", "backups", "nominations-20261102-120099-paired.sqlite3")
	if err := copyDatabase(ctx, paths.nominations, orphanNom); err != nil {
		t.Fatal(err)
	}
	reports, err := restoreGroup(ctx, paths, "paired", false, false)
	if err != nil {
		t.Fatalf("restoreGroup with newer unmanifested orphan must fall back to consistent checkpoint: %v", err)
	}
	if len(reports) != 2 || !strings.Contains(reports[0], "20261102-120003.001") || !strings.Contains(reports[1], "20261102-120003.001") {
		t.Fatalf("restoreGroup must pick newest consistent checkpoint 20261102-120003.001, got %v", reports)
	}

	if err := backupGroup(ctx, cfg.flatGroup(), true, true, "20261102-120050", "123-job", &strings.Builder{}); err != nil {
		t.Fatalf("backup with numeric-prefix label 123-job: %v", err)
	}
	if _, err := restoreGroup(ctx, paths, "job", false, false); err == nil {
		t.Fatalf("restoreGroup for label 'job' must never match backup labelled '123-job'")
	}

	nomOnly := filepath.Join(dir, ".state", "backups", "nominations-20261102-120102-disjoint.sqlite3")
	msgOnly := filepath.Join(dir, ".state", "backups", "messaging-20261102-120101-disjoint.sqlite3")
	if err := copyDatabase(ctx, paths.nominations, nomOnly); err != nil {
		t.Fatal(err)
	}
	if err := copyDatabase(ctx, paths.messaging, msgOnly); err != nil {
		t.Fatal(err)
	}
	if _, err := restoreGroup(ctx, paths, "disjoint", false, false); err == nil || !strings.Contains(err.Error(), "no consistent stopped checkpoint") {
		t.Fatalf("restoreGroup must refuse disjoint backup timestamps, got %v", err)
	}

	onlineWorker, err := openWorker(ctx, cfg.flatGroup(), true, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if err := backupGroup(ctx, cfg.flatGroup(), true, false, "20261102-120200", "online", &strings.Builder{}); err != nil {
		onlineWorker.close()
		t.Fatalf("online backup while openWorker runs must succeed for rehearsal: %v", err)
	}
	if err := onlineWorker.close(); err != nil {
		t.Fatal(err)
	}
	if manifests, _ := filepath.Glob(filepath.Join(dir, ".state", "backups", "*-checkpoint-*-online.txt")); len(manifests) != 0 {
		t.Fatalf("online backup must not write a checkpoint manifest, got %v", manifests)
	}
	if _, err := restoreGroup(ctx, paths, "online", false, false); err == nil || !strings.Contains(err.Error(), "no consistent stopped checkpoint") {
		t.Fatalf("restoreGroup must refuse to restore online backups without a consistent checkpoint, got %v", err)
	}

	secretDir := filepath.Join(dir, "secret")
	if err := os.MkdirAll(secretDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secretDir, "beeper.token"), []byte("test-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	liveWorker, err := openWorker(ctx, cfg.flatGroup(), true, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if err := liveWorker.inbox.Enqueue(ctx, []mdomain.Outgoing{{Key: "uncertain-live-key", Text: "check me"}}); err != nil {
		liveWorker.close()
		t.Fatal(err)
	}
	if _, err := liveWorker.inbox.Transition(ctx, "uncertain-live-key", mdomain.Queued, mdomain.Sending, ""); err != nil {
		liveWorker.close()
		t.Fatal(err)
	}
	if _, err := liveWorker.inbox.Transition(ctx, "uncertain-live-key", mdomain.Sending, mdomain.Uncertain, ""); err != nil {
		liveWorker.close()
		t.Fatal(err)
	}
	if code, out, errs := gentalent(t, "--config", config, "resolve-send", "--live", "--not-delivered", "uncertain-live-key"); code != 0 || !strings.Contains(out, "will not be resent") {
		liveWorker.close()
		t.Fatalf("resolve-send must succeed while live worker holds DB locks: %d %q %q", code, out, errs)
	}
	if err := liveWorker.close(); err != nil {
		t.Fatal(err)
	}

	excl, err := worker.LockDatabaseExclusive(paths.messaging)
	if err != nil {
		t.Fatal(err)
	}
	code, _, errs := gentalent(t, "--config", config, "resolve-send", "--live", "--not-delivered", "uncertain-live-key")
	excl.Close()
	if code != 1 || !strings.Contains(errs, "backup or restore") {
		t.Fatalf("resolve-send must refuse while exclusive backup/restore lock is held: %d %q", code, errs)
	}

	markerPath := restoreMarkerPath(paths.nominations)
	if err := writeRestoreMarker(markerPath, "paired"); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := gentalent(t, "--config", config, "resolve-send", "--live", "--not-delivered", "uncertain-live-key"); code != 1 || !strings.Contains(errs, "previous restore") {
		t.Fatalf("resolve-send must refuse while pending restore marker exists: %d %q", code, errs)
	}
	if err := os.Remove(markerPath); err != nil {
		t.Fatal(err)
	}
	if _, err := restoreGroup(ctx, paths, "paired", false, true); err != nil {
		t.Fatalf("reset to paired checkpoint before queued-only check: %v", err)
	}

	msgDB, err := sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	msgStore := msqlite.New(msgDB)
	if err := msgStore.Enqueue(ctx, []mdomain.Outgoing{{Key: "queued-only-1", Text: "not sent yet"}}); err != nil {
		t.Fatal(err)
	}
	if err := msgDB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := restoreGroup(ctx, paths, "paired", false, false); err != nil {
		t.Fatalf("unsent queued-only outbox rows must not block restore: %v", err)
	}

	msgDB, err = sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	msgStore = msqlite.New(msgDB)
	if err := msgStore.Enqueue(ctx, []mdomain.Outgoing{{Key: "sent-after-backup", Text: "hello friends"}}); err != nil {
		t.Fatal(err)
	}
	if state, err := msgStore.Transition(ctx, "sent-after-backup", mdomain.Queued, mdomain.Sending, ""); err != nil || state != mdomain.Sending {
		t.Fatalf("mark outbox row sending: %q %v", state, err)
	}
	if state, err := msgStore.Transition(ctx, "sent-after-backup", mdomain.Sending, mdomain.Pending, "pending-id-1"); err != nil || state != mdomain.Pending {
		t.Fatalf("mark outbox row pending: %q %v", state, err)
	}
	if state, err := msgStore.Transition(ctx, "sent-after-backup", mdomain.Pending, mdomain.Sent, "remote-id-1"); err != nil || state != mdomain.Sent {
		t.Fatalf("mark outbox row sent: %q %v", state, err)
	}
	if err := msgDB.Close(); err != nil {
		t.Fatal(err)
	}

	if code, _, errs := gentalent(t, "--config", config, "restore", "--live", "--label", "paired"); code != 1 || !strings.Contains(errs, "--allow-replay") {
		t.Fatalf("restore without --allow-replay must refuse rewinding past sent reply: %d %q", code, errs)
	}
	if _, err := os.Stat(restoreMarkerPath(paths.nominations)); !os.IsNotExist(err) {
		t.Fatalf("refused replay restore must leave no pending marker, stat err=%v", err)
	}
	checkDB, err := sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := msqlite.New(checkDB).Reply(ctx, "sent-after-backup")
	checkDB.Close()
	if err != nil || reply.State != mdomain.Sent {
		t.Fatalf("refused restore must leave live sent row untouched, got %+v %v", reply, err)
	}

	if code, out, errs := gentalent(t, "--config", config, "restore", "--live", "--allow-replay", "--label", "paired"); code != 0 || !strings.Contains(out, "Restored messaging.sqlite3") {
		t.Fatalf("restore with --allow-replay must succeed: %d %q %q", code, out, errs)
	}

	msgDB, err = sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	msgStore = msqlite.New(msgDB)
	if err := msgStore.Enqueue(ctx, []mdomain.Outgoing{{Key: "queued-before-failed-later", Text: "checked not delivered"}}); err != nil {
		t.Fatal(err)
	}
	if err := msgDB.Close(); err != nil {
		t.Fatal(err)
	}
	if err := backupGroup(ctx, cfg.flatGroup(), true, true, "20261102-120300", "failed-guard", &strings.Builder{}); err != nil {
		t.Fatalf("backup before resolve-send: %v", err)
	}
	msgDB, err = sqlitedb.Open(ctx, paths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	msgStore = msqlite.New(msgDB)
	if _, err := msgStore.Transition(ctx, "queued-before-failed-later", mdomain.Queued, mdomain.Sending, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := msgStore.Transition(ctx, "queued-before-failed-later", mdomain.Sending, mdomain.Uncertain, ""); err != nil {
		t.Fatal(err)
	}
	if err := msgDB.Close(); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := gentalent(t, "--config", config, "resolve-send", "--live", "--not-delivered", "queued-before-failed-later"); code != 0 {
		t.Fatalf("resolve-send --not-delivered: %d %q", code, errs)
	}
	if code, _, errs := gentalent(t, "--config", config, "restore", "--live", "--label", "failed-guard"); code != 1 || !strings.Contains(errs, "--allow-replay") {
		t.Fatalf("restore without --allow-replay must refuse rewinding a key resolved failed via --not-delivered: %d %q", code, errs)
	}
	if code, out, errs := gentalent(t, "--config", config, "restore", "--live", "--allow-replay", "--label", "failed-guard"); code != 0 || !strings.Contains(out, "Restored messaging.sqlite3") {
		t.Fatalf("restore with --allow-replay must override failed replay guard: %d %q %q", code, out, errs)
	}

	cleanRestoreState := func() {
		t.Helper()
		_ = os.Remove(restoreMarkerPath(paths.nominations))
		leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(paths.nominations), ".restore-*"))
		for _, p := range leftovers {
			_ = os.RemoveAll(p)
		}
	}
	cleanRestoreState()

	origSyncDir, origRemoveMarker := syncRestoreDir, removeRestoreMarker
	t.Cleanup(func() {
		syncRestoreDir = origSyncDir
		removeRestoreMarker = origRemoveMarker
	})

	syncRestoreDir = func(dirPath string) error {
		if dirPath == filepath.Dir(paths.nominations) {
			return errors.New("injected post-swap dir sync failure")
		}
		return origSyncDir(dirPath)
	}
	_, syncErr := restoreGroup(ctx, paths, "failed-guard", false, true)
	syncRestoreDir = origSyncDir
	if syncErr == nil || !strings.Contains(syncErr.Error(), "displaced files preserved in ") {
		t.Fatalf("post-swap dir sync failure must preserve scratch and name it, got %v", syncErr)
	}
	if dirs, _ := filepath.Glob(filepath.Join(filepath.Dir(paths.nominations), ".restore-*")); len(dirs) == 0 {
		t.Fatal("post-swap dir sync failure must retain .restore-* scratch dir with displaced files")
	}
	if _, err := os.Stat(restoreMarkerPath(paths.nominations)); err != nil {
		t.Fatalf("post-swap dir sync failure must leave .restore-pending intact: %v", err)
	}
	cleanRestoreState()

	removeRestoreMarker = func(path string) error {
		return errors.New("injected marker remove failure")
	}
	_, rmErr := restoreGroup(ctx, paths, "failed-guard", false, true)
	removeRestoreMarker = origRemoveMarker
	if rmErr == nil || !strings.Contains(rmErr.Error(), "displaced files preserved in ") {
		t.Fatalf("post-swap marker removal failure must preserve scratch and name it, got %v", rmErr)
	}
	if dirs, _ := filepath.Glob(filepath.Join(filepath.Dir(paths.nominations), ".restore-*")); len(dirs) == 0 {
		t.Fatal("post-swap marker removal failure must retain .restore-* scratch dir with displaced files")
	}
	if _, err := os.Stat(restoreMarkerPath(paths.nominations)); err != nil {
		t.Fatalf("post-swap marker removal failure must leave .restore-pending intact: %v", err)
	}
	cleanRestoreState()
}

func TestAbsentDatabaseCheckpointStatusLockAndStemCollision(t *testing.T) {
	ctx := t.Context()

	absentDir := t.TempDir()
	absentCfgPath := writeConfig(t, absentDir, nil)
	absentCfg, err := loadConfig(absentCfgPath)
	if err != nil {
		t.Fatal(err)
	}
	absentPaths := absentCfg.flatGroup().databases(true)
	if code, _, errs := gentalent(t, "--config", absentCfgPath, "backup", "--live", "--require-stopped", "--label", "before-first"); code != 0 {
		t.Fatalf("stopped backup of new empty group: %d %q", code, errs)
	}
	manifests, _ := filepath.Glob(filepath.Join(absentDir, ".state", "backups", "*-checkpoint-*-before-first.txt"))
	if len(manifests) != 1 {
		t.Fatalf("expected consistent manifest even with both DBs absent, got %v", manifests)
	}
	rawManifest, err := os.ReadFile(manifests[0])
	if err != nil || !strings.Contains(string(rawManifest), "nominations=absent") || !strings.Contains(string(rawManifest), "messaging=absent") {
		t.Fatalf("manifest must record absent databases, got %q %v", string(rawManifest), err)
	}

	migrateDatabase(t, absentPaths.nominations, nsqlite.Migrations())
	migrateDatabase(t, absentPaths.messaging, msqlite.Migrations())
	msgDB, err := sqlitedb.Open(ctx, absentPaths.messaging, sqlitedb.ReadWrite)
	if err != nil {
		t.Fatal(err)
	}
	msgStore := msqlite.New(msgDB)
	if err := msgStore.Enqueue(ctx, []mdomain.Outgoing{{Key: "first-deploy-sent", Text: "hi"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := msgStore.Transition(ctx, "first-deploy-sent", mdomain.Queued, mdomain.Sending, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := msgStore.Transition(ctx, "first-deploy-sent", mdomain.Sending, mdomain.Pending, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := msgStore.Transition(ctx, "first-deploy-sent", mdomain.Pending, mdomain.Sent, "r1"); err != nil {
		t.Fatal(err)
	}
	if err := msgDB.Close(); err != nil {
		t.Fatal(err)
	}

	if code, _, errs := gentalent(t, "--config", absentCfgPath, "restore", "--live", "--if-newer-schema", "--label", "before-first"); code != 1 || !strings.Contains(errs, "--allow-replay") {
		t.Fatalf("restore back to absent checkpoint must enforce replay guard on newly sent reply: %d %q", code, errs)
	}
	if code, out, errs := gentalent(t, "--config", absentCfgPath, "restore", "--live", "--if-newer-schema", "--allow-replay", "--label", "before-first"); code != 0 || !strings.Contains(out, "Removed nominations.sqlite3") || !strings.Contains(out, "Removed messaging.sqlite3") {
		t.Fatalf("restore with --allow-replay must remove DBs created during failed deploy: %d %q %q", code, out, errs)
	}
	if _, err := os.Stat(absentPaths.nominations); !os.IsNotExist(err) {
		t.Fatalf("expected nominations removed on restore to absent checkpoint, err=%v", err)
	}
	if _, err := os.Stat(absentPaths.messaging); !os.IsNotExist(err) {
		t.Fatalf("expected messaging removed on restore to absent checkpoint, err=%v", err)
	}

	dir := t.TempDir()
	nomPath := filepath.Join(dir, "state", "ballot")
	msgPath := filepath.Join(dir, "state", "ballot.sqlite3")
	cfgPath := writeConfig(t, dir, func(v map[string]any) {
		v["nominations_database"] = nomPath
		v["messaging_database"] = msgPath
	})
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	paths := cfg.flatGroup().databases(true)
	migrateDatabase(t, paths.nominations, nsqlite.Migrations())
	migrateDatabase(t, paths.messaging, msqlite.Migrations())

	if code, _, errs := gentalent(t, "--config", cfgPath, "backup", "--live", "--require-stopped", "--label", "same-stem"); code != 0 {
		t.Fatalf("backup with identical trimmed stem across ballot and ballot.sqlite3 must succeed: %d %q", code, errs)
	}
	if code, out, errs := gentalent(t, "--config", cfgPath, "restore", "--live", "--label", "same-stem"); code != 0 || !strings.Contains(out, "Restored ballot ") || !strings.Contains(out, "Restored ballot.sqlite3 ") {
		t.Fatalf("restore with identical trimmed stem must restore both DBs cleanly: %d %q %q", code, out, errs)
	}

	liveWorker, err := openWorker(ctx, cfg.flatGroup(), true, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if code, _, errs := gentalent(t, "--config", cfgPath, "status", "--live"); code != 0 {
		liveWorker.close()
		t.Fatalf("status --live must succeed while openWorker runs: %d %q", code, errs)
	}
	if err := liveWorker.close(); err != nil {
		t.Fatal(err)
	}

	excl, err := worker.LockDatabaseExclusive(paths.messaging)
	if err != nil {
		t.Fatal(err)
	}
	code, _, errs := gentalent(t, "--config", cfgPath, "status", "--live")
	excl.Close()
	if code != 1 || !strings.Contains(errs, "backup or restore") {
		t.Fatalf("status --live must refuse while restore holds exclusive writer lock: %d %q", code, errs)
	}

	marker := restoreMarkerPath(paths.nominations)
	if err := writeRestoreMarker(marker, "same-stem"); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := gentalent(t, "--config", cfgPath, "status", "--live"); code != 1 || !strings.Contains(errs, "previous restore") {
		t.Fatalf("status --live must refuse while pending restore marker exists: %d %q", code, errs)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
}

func TestCrossGroupStemIsolationInterruptedAbsentRetryAndReadOnlyStatus(t *testing.T) {
	ctx := t.Context()

	absentDir := t.TempDir()
	absentCfgPath := writeConfig(t, absentDir, nil)
	absentCfg, err := loadConfig(absentCfgPath)
	if err != nil {
		t.Fatal(err)
	}
	absentPaths := absentCfg.flatGroup().databases(true)
	if code, _, errs := gentalent(t, "--config", absentCfgPath, "backup", "--live", "--require-stopped", "--label", "before-first"); code != 0 {
		t.Fatalf("stopped backup of new empty group: %d %q", code, errs)
	}
	migrateDatabase(t, absentPaths.nominations, nsqlite.Migrations())
	migrateDatabase(t, absentPaths.messaging, msqlite.Migrations())

	origRemoveMarker := removeRestoreMarker
	t.Cleanup(func() {
		removeRestoreMarker = origRemoveMarker
	})
	removeRestoreMarker = func(string) error {
		return errors.New("injected marker remove failure")
	}
	_, rmErr := restoreGroup(ctx, absentPaths, "before-first", true, true)
	removeRestoreMarker = origRemoveMarker
	if rmErr == nil {
		t.Fatal("expected restoreGroup error when marker removal fails after removing DBs")
	}
	if _, err := os.Stat(absentPaths.nominations); !os.IsNotExist(err) {
		t.Fatalf("expected nominations removed before marker failure, stat err=%v", err)
	}
	if _, err := os.Stat(absentPaths.messaging); !os.IsNotExist(err) {
		t.Fatalf("expected messaging removed before marker failure, stat err=%v", err)
	}
	if _, err := os.Stat(restoreMarkerPath(absentPaths.nominations)); err != nil {
		t.Fatalf("expected pending restore marker retained after marker removal failure: %v", err)
	}
	if code, out, errs := gentalent(t, "--config", absentCfgPath, "restore", "--live", "--if-newer-schema", "--allow-replay", "--label", "before-first"); code != 0 || !strings.Contains(out, "Skipped") {
		t.Fatalf("retrying interrupted absent restore must succeed: %d %q %q", code, out, errs)
	}
	if _, err := os.Stat(restoreMarkerPath(absentPaths.nominations)); !os.IsNotExist(err) {
		t.Fatalf("retrying interrupted absent restore must clear pending marker, stat err=%v", err)
	}
	reopened, err := openWorker(ctx, absentCfg.flatGroup(), true, time.Now)
	if err != nil {
		t.Fatalf("openWorker must succeed after retried absent restore clears marker: %v", err)
	}
	if err := reopened.close(); err != nil {
		t.Fatal(err)
	}

	sharedRoot := t.TempDir()
	sharedState := filepath.Join(sharedRoot, "state")
	group1Dir := filepath.Join(sharedRoot, "g1")
	group2Dir := filepath.Join(sharedRoot, "g2")
	for _, d := range []string{group1Dir, group2Dir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cfg1Path := writeConfig(t, group1Dir, func(v map[string]any) {
		v["nominations_database"] = filepath.Join(sharedState, "ballot")
		v["messaging_database"] = filepath.Join(sharedState, "msg1.sqlite3")
	})
	cfg2Path := writeConfig(t, group2Dir, func(v map[string]any) {
		v["chat_id"] = "group-chat-2"
		v["nominations_database"] = filepath.Join(sharedState, "ballot.sqlite3")
		v["messaging_database"] = filepath.Join(sharedState, "msg2.sqlite3")
	})
	cfg1, err := loadConfig(cfg1Path)
	if err != nil {
		t.Fatal(err)
	}
	cfg2, err := loadConfig(cfg2Path)
	if err != nil {
		t.Fatal(err)
	}
	paths1 := cfg1.flatGroup().databases(true)
	paths2 := cfg2.flatGroup().databases(true)
	migrateDatabase(t, paths1.nominations, nsqlite.Migrations())
	migrateDatabase(t, paths1.messaging, msqlite.Migrations())

	if code, _, errs := gentalent(t, "--config", cfg1Path, "backup", "--live", "--require-stopped", "--label", "shared"); code != 0 {
		t.Fatalf("backup group1 (ballot): %d %q", code, errs)
	}
	if code, _, errs := gentalent(t, "--config", cfg2Path, "backup", "--live", "--require-stopped", "--label", "shared"); code != 0 {
		t.Fatalf("backup absent group2 (ballot.sqlite3): %d %q", code, errs)
	}
	if code, out, errs := gentalent(t, "--config", cfg1Path, "restore", "--live", "--label", "shared"); code != 0 || !strings.Contains(out, "Restored ballot from ") || !strings.Contains(out, "Restored msg1.sqlite3 from ") {
		t.Fatalf("group1 restore must not match group2 newer absent manifest: %d %q %q", code, out, errs)
	}
	if _, err := os.Stat(paths1.nominations); err != nil {
		t.Fatalf("group1 ballot DB must remain intact after restore: %v", err)
	}
	if _, err := os.Stat(paths1.messaging); err != nil {
		t.Fatalf("group1 messaging DB must remain intact after restore: %v", err)
	}

	if err := writeRestoreMarker(restoreMarkerPath(paths2.nominations), "shared"); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := gentalent(t, "--config", cfg1Path, "status", "--live"); code != 0 {
		t.Fatalf("group2 pending marker must not block group1 status: %d %q", code, errs)
	}
	w1, err := openWorker(ctx, cfg1.flatGroup(), true, time.Now)
	if err != nil {
		t.Fatalf("group2 pending marker must not block group1 openWorker: %v", err)
	}
	if err := w1.close(); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := gentalent(t, "--config", cfg2Path, "status", "--live"); code != 1 || !strings.Contains(errs, "previous restore") {
		t.Fatalf("group2 status must still see its own pending marker: %d %q", code, errs)
	}
	if err := os.Remove(restoreMarkerPath(paths2.nominations)); err != nil {
		t.Fatal(err)
	}

	emptyDir := t.TempDir()
	emptyCfg := writeConfig(t, emptyDir, nil)
	if code, _, errs := gentalent(t, "--config", emptyCfg, "status", "--live"); code == 0 || !strings.Contains(errs, "no database at") {
		t.Fatalf("status on empty dir must fail with missing database: %d %q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(emptyDir, ".state")); !os.IsNotExist(err) {
		t.Fatalf("status on empty dir must not create .state directory, stat err=%v", err)
	}

	if os.Geteuid() != 0 {
		roDir := t.TempDir()
		roCfgPath := writeConfig(t, roDir, nil)
		roCfg, err := loadConfig(roCfgPath)
		if err != nil {
			t.Fatal(err)
		}
		roPaths := roCfg.flatGroup().databases(true)
		roStateDir := filepath.Dir(roPaths.nominations)
		t.Cleanup(func() {
			_ = os.Chmod(roStateDir, 0o700)
		})
		migrateDatabase(t, roPaths.nominations, nsqlite.Migrations())
		migrateDatabase(t, roPaths.messaging, msqlite.Migrations())
		for _, dbPath := range []string{roPaths.nominations, roPaths.messaging} {
			db, err := sqlitedb.Open(ctx, dbPath, sqlitedb.ReadWrite)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, "PRAGMA journal_mode=DELETE;"); err != nil {
				db.Close()
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chmod(roStateDir, 0o500); err != nil {
			t.Fatal(err)
		}
		if code, _, errs := gentalent(t, "--config", roCfgPath, "status", "--live"); code != 0 {
			t.Fatalf("status --live on 0500 state dir without .writers.lock must succeed: %d %q", code, errs)
		}
		if err := os.Chmod(roStateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(roPaths.messaging+".writers.lock", nil, 0o400); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(roStateDir, 0o500); err != nil {
			t.Fatal(err)
		}
		if code, _, errs := gentalent(t, "--config", roCfgPath, "status", "--live"); code != 0 {
			t.Fatalf("status --live on 0500 state dir with 0400 .writers.lock must succeed: %d %q", code, errs)
		}
	}
}

func TestManifestFullPathValidationSplitAbsentDirSyncAndUnlockedStatusRace(t *testing.T) {
	ctx := t.Context()

	dirA := t.TempDir()
	dirB := t.TempDir()
	stateA := filepath.Join(dirA, "state")
	stateB := filepath.Join(dirB, "state")
	cfgAPath := writeConfig(t, dirA, func(v map[string]any) {
		v["nominations_database"] = filepath.Join(stateA, "ballot.sqlite3")
		v["messaging_database"] = filepath.Join(stateA, "messaging.sqlite3")
	})
	cfgBPath := writeConfig(t, dirB, func(v map[string]any) {
		v["chat_id"] = "group-chat-b"
		v["nominations_database"] = filepath.Join(stateB, "ballot.sqlite3")
		v["messaging_database"] = filepath.Join(stateB, "messaging.sqlite3")
	})
	cfgA, err := loadConfig(cfgAPath)
	if err != nil {
		t.Fatal(err)
	}
	cfgB, err := loadConfig(cfgBPath)
	if err != nil {
		t.Fatal(err)
	}
	pathsA := cfgA.flatGroup().databases(true)
	pathsB := cfgB.flatGroup().databases(true)
	migrateDatabase(t, pathsA.nominations, nsqlite.Migrations())
	migrateDatabase(t, pathsA.messaging, msqlite.Migrations())
	migrateDatabase(t, pathsB.nominations, nsqlite.Migrations())
	migrateDatabase(t, pathsB.messaging, msqlite.Migrations())

	if err := backupGroup(ctx, cfgA.flatGroup(), true, true, "20261102-120500", "shared", &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if err := backupGroup(ctx, cfgB.flatGroup(), true, true, "20261102-120500", "shared", &strings.Builder{}); err != nil {
		t.Fatal(err)
	}

	mixedDir := t.TempDir()
	mixedCfgPath := writeConfig(t, mixedDir, func(v map[string]any) {
		v["nominations_database"] = pathsA.nominations
		v["messaging_database"] = pathsB.messaging
	})
	if code, _, errs := gentalent(t, "--config", mixedCfgPath, "restore", "--live", "--label", "shared"); code == 0 || !strings.Contains(errs, "no consistent stopped checkpoint") {
		t.Fatalf("restore with changed messaging directory must refuse other group's backup: %d %q", code, errs)
	}

	tamperStamp := "20261102-120600"
	tamperLabel := "tampered"
	tamperNom := filepath.Join(stateA, "backups", "ballot-"+tamperStamp+"-"+tamperLabel+".sqlite3")
	tamperMsg := filepath.Join(stateA, "backups", "other-"+tamperStamp+"-"+tamperLabel+".sqlite3")
	if err := copyDatabase(ctx, pathsA.nominations, tamperNom); err != nil {
		t.Fatal(err)
	}
	if err := copyDatabase(ctx, pathsA.messaging, tamperMsg); err != nil {
		t.Fatal(err)
	}
	tamperManifest := checkpointManifestPath(pathsA.nominations, "ballot", tamperStamp, tamperLabel)
	if err := writeCheckpointManifest(tamperManifest, map[string]string{
		"nominations_file":        filepath.Base(pathsA.nominations),
		"messaging_file":          filepath.Base(pathsA.messaging),
		"nominations_path_sha256": pathDigest(pathsA.nominations),
		"messaging_path_sha256":   pathDigest(pathsA.messaging),
		"nominations":             filepath.Base(tamperNom),
		"messaging":               filepath.Base(tamperMsg),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := restoreGroup(ctx, pathsA, tamperLabel, false, true); err == nil || !strings.Contains(err.Error(), "no consistent stopped checkpoint") {
		t.Fatalf("restore must reject manifest entry whose filename does not match expected stem: %v", err)
	}

	splitRoot := t.TempDir()
	splitNomDir := filepath.Join(splitRoot, "nom")
	splitMsgDir := filepath.Join(splitRoot, "msg")
	splitCfgPath := writeConfig(t, splitRoot, func(v map[string]any) {
		v["nominations_database"] = filepath.Join(splitNomDir, "nominations.sqlite3")
		v["messaging_database"] = filepath.Join(splitMsgDir, "messaging.sqlite3")
	})
	splitCfg, err := loadConfig(splitCfgPath)
	if err != nil {
		t.Fatal(err)
	}
	splitPaths := splitCfg.flatGroup().databases(true)
	if code, _, errs := gentalent(t, "--config", splitCfgPath, "backup", "--live", "--require-stopped", "--label", "split-absent"); code != 0 {
		t.Fatalf("stopped absent backup in split dirs: %d %q", code, errs)
	}
	migrateDatabase(t, splitPaths.nominations, nsqlite.Migrations())
	migrateDatabase(t, splitPaths.messaging, msqlite.Migrations())

	origSync := syncRestoreDir
	origRemove := removeRestoreMarker
	t.Cleanup(func() {
		syncRestoreDir = origSync
		removeRestoreMarker = origRemove
	})
	removeRestoreMarker = func(string) error {
		return errors.New("injected marker remove failure")
	}
	if _, err := restoreGroup(ctx, splitPaths, "split-absent", true, true); err == nil {
		t.Fatal("expected injected marker remove failure")
	}
	var events []string
	removeRestoreMarker = func(path string) error {
		events = append(events, "remove:"+path)
		return origRemove(path)
	}
	syncRestoreDir = func(dirPath string) error {
		events = append(events, "sync:"+dirPath)
		return origSync(dirPath)
	}
	if _, err := restoreGroup(ctx, splitPaths, "split-absent", true, true); err != nil {
		t.Fatalf("split-dir absent retry must succeed: %v", err)
	}
	nomSyncIdx := slices.Index(events, "sync:"+splitNomDir)
	msgSyncIdx := slices.Index(events, "sync:"+splitMsgDir)
	rmIdx := slices.Index(events, "remove:"+restoreMarkerPath(splitPaths.nominations))
	if nomSyncIdx < 0 || msgSyncIdx < 0 || rmIdx < 0 || nomSyncIdx >= rmIdx || msgSyncIdx >= rmIdx {
		t.Fatalf("both split dirs must be synced before removing pending marker, got %v", events)
	}

	raceDir := t.TempDir()
	raceCfgPath := writeConfig(t, raceDir, nil)
	raceCfg, err := loadConfig(raceCfgPath)
	if err != nil {
		t.Fatal(err)
	}
	racePaths := raceCfg.flatGroup().databases(true)
	migrateDatabase(t, racePaths.nominations, nsqlite.Migrations())
	migrateDatabase(t, racePaths.messaging, msqlite.Migrations())
	_ = os.Remove(racePaths.nominations + ".writers.lock")
	_ = os.Remove(racePaths.messaging + ".writers.lock")

	origHook := afterStatusReadHook
	t.Cleanup(func() {
		afterStatusReadHook = origHook
	})

	var excl *os.File
	var hookCalls int
	afterStatusReadHook = func() {
		hookCalls++
		if hookCalls == 1 {
			var lockErr error
			excl, lockErr = worker.LockDatabaseExclusive(racePaths.messaging)
			if lockErr != nil {
				t.Errorf("LockDatabaseExclusive inside hook: %v", lockErr)
			}
		}
	}
	_, raceErr := readGroupStatus(ctx, raceCfg.flatGroup(), true)
	if excl != nil {
		excl.Close()
	}
	if raceErr == nil || !strings.Contains(raceErr.Error(), "backup or restore") {
		t.Fatalf("status that started unlocked must retry and fail if restore holds LOCK_EX, got %v", raceErr)
	}
	if hookCalls != 1 {
		t.Fatalf("expected second attempt to stop on LOCK_EX before completing read, hookCalls=%d", hookCalls)
	}

	_ = os.Remove(racePaths.nominations + ".writers.lock")
	_ = os.Remove(racePaths.messaging + ".writers.lock")
	hookCalls = 0
	afterStatusReadHook = func() {
		hookCalls++
		if hookCalls == 1 {
			if err := os.WriteFile(racePaths.messaging+".writers.lock", nil, 0o600); err != nil {
				t.Errorf("create writers lock in hook: %v", err)
			}
		}
	}
	if _, err := readGroupStatus(ctx, raceCfg.flatGroup(), true); err != nil {
		t.Fatalf("status must retry under shared lock and succeed when .writers.lock appears cleanly: %v", err)
	}
	if hookCalls != 2 {
		t.Fatalf("expected unlocked status to retry once under shared locks, hookCalls=%d", hookCalls)
	}

	freshDir := t.TempDir()
	freshCfgPath := writeConfig(t, freshDir, nil)
	freshCfg, err := loadConfig(freshCfgPath)
	if err != nil {
		t.Fatal(err)
	}
	freshPaths := freshCfg.flatGroup().databases(true)
	migrateDatabase(t, freshPaths.nominations, nsqlite.Migrations())
	migrateDatabase(t, freshPaths.messaging, msqlite.Migrations())
	origSyncBackup := syncBackupDir
	t.Cleanup(func() {
		syncBackupDir = origSyncBackup
	})
	var backupSynced []string
	syncBackupDir = func(dirPath string) error {
		backupSynced = append(backupSynced, dirPath)
		return origSyncBackup(dirPath)
	}
	if code, _, errs := gentalent(t, "--config", freshCfgPath, "backup", "--live", "--require-stopped", "--label", "first-sync"); code != 0 {
		t.Fatalf("first backup on fresh state dir: %d %q", code, errs)
	}
	wantStateDir := filepath.Dir(freshPaths.nominations)
	wantBackupsDir := filepath.Join(wantStateDir, "backups")
	if !slices.Contains(backupSynced, wantStateDir) || !slices.Contains(backupSynced, wantBackupsDir) {
		t.Fatalf("first backup must fsync both backups dir %s and parent dir %s, got %v", wantBackupsDir, wantStateDir, backupSynced)
	}
}
