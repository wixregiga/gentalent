package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	msqlite "gentalent/internal/messaging/infra/sqlite"
	"gentalent/internal/messaging/infra/worker"
	"gentalent/internal/shared/sqlitedb"
)

const backupEntryAbsent = "absent"

var (
	backupLabel         = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	copyBackupFile      = copyDatabase
	publishBackupFile   = publishNoOverwrite
	renameRestoreFile   = os.Rename
	undoRestoreFile     = os.Rename
	syncBackupDir       = syncDir
	syncRestoreDir      = syncDir
	removeRestoreMarker = os.Remove
)

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	syncErr := d.Sync()
	closeErr := d.Close()
	return errors.Join(syncErr, closeErr)
}

func publishNoOverwrite(src, dst string) error {
	if err := os.Link(src, dst); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

func backup(ctx context.Context, call invocation, args []string) error {
	flags := newFlags(call, "backup")
	live := flags.Bool("live", false, "back up the real ballot")
	requireStopped := flags.Bool("require-stopped", false, "refuse to back up while the bot holds a database")
	label := flags.String("label", "", "end of each backup's file name, such as before-abc1234")
	groupFlag := flags.String("group", "", "only this configured group")
	if _, err := parseFlags(flags, args); err != nil {
		return err
	}
	if !backupLabel.MatchString(*label) {
		return usageError{fmt.Errorf("--label must be letters, digits, '.', '_' or '-', starting with a letter or digit; got %q", *label)}
	}
	cfg, err := loadConfig(call.config)
	if err != nil {
		return err
	}
	groups, _, err := cfg.selectResolvedGroups(*groupFlag)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	stamp := fmt.Sprintf("%s.%09d", now.Format("20060102-150405"), now.Nanosecond())
	for _, g := range groups {
		if err := backupGroup(ctx, g, *live, *requireStopped, stamp, *label, call.out); err != nil {
			return prefixGroupError(g.Name, err)
		}
	}
	return nil
}

type stagedBackup struct {
	key         string
	source      string
	staged      string
	destination string
}

func pathDigest(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	sum := sha256.Sum256([]byte(filepath.Clean(abs)))
	return fmt.Sprintf("%x", sum)
}

func dbStem(path string) string {
	base := filepath.Base(path)
	if trimmed, ok := strings.CutSuffix(base, ".sqlite3"); ok && !strings.Contains(trimmed, "~") {
		return trimmed
	}
	return strings.ReplaceAll(base, "~", "~~") + "~file"
}

func backupStems(paths databasePaths) [2]string {
	nomStem := dbStem(paths.nominations)
	msgStem := dbStem(paths.messaging)
	if filepath.Dir(paths.nominations) == filepath.Dir(paths.messaging) && nomStem == msgStem {
		return [2]string{nomStem + "-nominations", msgStem + "-messaging"}
	}
	return [2]string{nomStem, msgStem}
}

func checkpointManifestPath(nominationsPath, nomStem, stamp, label string) string {
	return filepath.Join(filepath.Dir(nominationsPath), "backups", fmt.Sprintf("%s-checkpoint-%s-%s.txt", nomStem, stamp, label))
}

func chooseBackupStamp(paths databasePaths, stems [2]string, baseStamp, label string) (string, error) {
	for suffix := 0; suffix < 1000; suffix++ {
		candidate := baseStamp
		if suffix > 0 {
			candidate = fmt.Sprintf("%s.%03d", baseStamp, suffix)
		}
		probes := []string{
			filepath.Join(filepath.Dir(paths.nominations), "backups", fmt.Sprintf("%s-%s-%s.sqlite3", stems[0], candidate, label)),
			filepath.Join(filepath.Dir(paths.messaging), "backups", fmt.Sprintf("%s-%s-%s.sqlite3", stems[1], candidate, label)),
			checkpointManifestPath(paths.nominations, stems[0], candidate, label),
		}
		taken := false
		for _, probe := range probes {
			if _, err := os.Stat(probe); err == nil {
				taken = true
				break
			} else if !errors.Is(err, fs.ErrNotExist) {
				return "", err
			}
		}
		if !taken {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("too many backups with timestamp %s and label %s", baseStamp, label)
}

func writeCheckpointManifest(manifestPath string, entriesByKey map[string]string) error {
	dir := filepath.Dir(manifestPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".checkpoint-")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	for _, key := range []string{"nominations_file", "messaging_file", "nominations_path_sha256", "messaging_path_sha256"} {
		if val := entriesByKey[key]; val != "" {
			if _, err := fmt.Fprintf(tmp, "%s=%s\n", key, val); err != nil {
				_ = tmp.Close()
				return err
			}
		}
	}
	for _, key := range []string{"nominations", "messaging"} {
		val := entriesByKey[key]
		if val == "" {
			val = backupEntryAbsent
		}
		if _, err := fmt.Fprintf(tmp, "%s=%s\n", key, val); err != nil {
			_ = tmp.Close()
			return err
		}
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return err
	}
	if err := publishNoOverwrite(tmpPath, manifestPath); err != nil {
		return err
	}
	cleanup = false
	if err := syncBackupDir(dir); err != nil {
		return err
	}
	return syncBackupDir(filepath.Dir(dir))
}

func backupGroup(ctx context.Context, g groupConfig, live, requireStopped bool, stamp, label string, out io.Writer) error {
	paths := g.databases(live)
	stems := backupStems(paths)
	dbPaths := []string{paths.nominations, paths.messaging}
	dbKeys := []string{"nominations", "messaging"}

	var held []*os.File
	releaseHeld := func() {
		for _, f := range slices.Backward(held) {
			_ = f.Close()
		}
		held = nil
	}
	defer func() {
		releaseHeld()
	}()

	consistent := true
	for _, path := range dbPaths {
		lock, err := worker.LockDatabase(path)
		if err != nil {
			consistent = false
			if requireStopped {
				return fmt.Errorf("backup %s: %w", filepath.Base(path), err)
			}
			break
		}
		held = append(held, lock)
		wlock, err := worker.LockDatabaseExclusive(path)
		if err != nil {
			consistent = false
			if requireStopped {
				return fmt.Errorf("backup %s: %w", filepath.Base(path), err)
			}
			break
		}
		held = append(held, wlock)
	}
	if !consistent {
		releaseHeld()
		for _, path := range dbPaths {
			wlock, err := worker.LockDatabaseWriter(path)
			if err != nil {
				return fmt.Errorf("backup %s: %w", filepath.Base(path), err)
			}
			held = append(held, wlock)
		}
	}

	if err := checkNoPendingRestore(paths.nominations); err != nil {
		return err
	}
	chosenStamp, err := chooseBackupStamp(paths, stems, stamp, label)
	if err != nil {
		return err
	}

	stagedList := make([]stagedBackup, 0, len(dbPaths))
	manifestEntries := map[string]string{
		"nominations_file":        filepath.Base(paths.nominations),
		"messaging_file":          filepath.Base(paths.messaging),
		"nominations_path_sha256": pathDigest(paths.nominations),
		"messaging_path_sha256":   pathDigest(paths.messaging),
		"nominations":             backupEntryAbsent,
		"messaging":               backupEntryAbsent,
	}
	for i, path := range dbPaths {
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		destination := filepath.Join(filepath.Dir(path), "backups", fmt.Sprintf("%s-%s-%s.sqlite3", stems[i], chosenStamp, label))
		backupDir := filepath.Dir(destination)
		if err := os.MkdirAll(backupDir, 0o700); err != nil {
			return err
		}
		stageDir, err := os.MkdirTemp(backupDir, ".backup-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stageDir)
		staged := filepath.Join(stageDir, filepath.Base(destination))
		if err := copyBackupFile(ctx, path, staged); err != nil {
			return err
		}
		manifestEntries[dbKeys[i]] = filepath.Base(destination)
		stagedList = append(stagedList, stagedBackup{
			key:         dbKeys[i],
			source:      path,
			staged:      staged,
			destination: destination,
		})
	}
	if len(stagedList) == 0 && !consistent {
		return nil
	}
	if !consistent {
		if err := checkNoPendingRestore(paths.nominations); err != nil {
			return err
		}
	}

	var published []string
	syncedDirs := map[string]struct{}{}
	for _, item := range stagedList {
		if err := publishBackupFile(item.staged, item.destination); err != nil {
			for _, donePath := range published {
				_ = os.Remove(donePath)
			}
			return err
		}
		published = append(published, item.destination)
		backupDir := filepath.Dir(item.destination)
		syncedDirs[backupDir] = struct{}{}
		syncedDirs[filepath.Dir(backupDir)] = struct{}{}
	}
	for _, dir := range slices.Sorted(maps.Keys(syncedDirs)) {
		if err := syncBackupDir(dir); err != nil {
			for _, donePath := range published {
				_ = os.Remove(donePath)
			}
			return err
		}
	}
	if consistent {
		manifestPath := checkpointManifestPath(paths.nominations, stems[0], chosenStamp, label)
		if err := writeCheckpointManifest(manifestPath, manifestEntries); err != nil {
			for _, donePath := range published {
				_ = os.Remove(donePath)
			}
			return err
		}
	}
	for _, item := range stagedList {
		fmt.Fprintf(out, "Backed up %s to %s\n", filepath.Base(item.source), item.destination)
	}
	return nil
}

func restore(ctx context.Context, call invocation, args []string) error {
	flags := newFlags(call, "restore")
	live := flags.Bool("live", false, "restore the real ballot")
	ifNewerSchema := flags.Bool("if-newer-schema", false, "restore only a database whose schema is newer than its backup's")
	allowReplay := flags.Bool("allow-replay", false, "restore even if messaging attempted replies after the backup")
	label := flags.String("label", "", "the label the backups were taken with, such as before-abc1234")
	groupFlag := flags.String("group", "", "only this configured group")
	if _, err := parseFlags(flags, args); err != nil {
		return err
	}
	if !backupLabel.MatchString(*label) {
		return usageError{fmt.Errorf("--label must be letters, digits, '.', '_' or '-', starting with a letter or digit; got %q", *label)}
	}
	cfg, err := loadConfig(call.config)
	if err != nil {
		return err
	}
	groups, _, err := cfg.selectResolvedGroups(*groupFlag)
	if err != nil {
		return err
	}
	var failed error
	for _, g := range groups {
		reports, err := restoreGroup(ctx, g.databases(*live), *label, *ifNewerSchema, *allowReplay)
		if err != nil {
			failed = errors.Join(failed, prefixGroupError(g.Name, err))
			continue
		}
		for _, report := range reports {
			fmt.Fprintln(call.out, report)
		}
	}
	return failed
}

type restoreTarget struct {
	path       string
	backup     string
	removeLive bool
	liveExists bool
	liveVer    int
	backupVer  int
}

type restoreMovedPair struct {
	live  string
	saved string
}

type stagedRestore struct {
	target  restoreTarget
	scratch string
	staged  string
	placed  bool
	moved   []restoreMovedPair
}

func restoreMarkerPath(nominationsPath string) string {
	return filepath.Join(filepath.Dir(nominationsPath), "."+dbStem(nominationsPath)+".restore-pending")
}

func readRestoreMarker(path string) (bool, string, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	return true, strings.TrimSpace(string(raw)), nil
}

func checkNoPendingRestore(nominationsPath string) error {
	exists, label, err := readRestoreMarker(restoreMarkerPath(nominationsPath))
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	if label == "" {
		return fmt.Errorf("a previous restore did not finish; repair or finish restoring before opening or backing up databases")
	}
	return fmt.Errorf("a previous restore of backup labelled %q did not finish; finish restoring (--label %s) before opening or backing up databases", label, label)
}

func writeRestoreMarker(path, label string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".restore-marker-")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := io.WriteString(tmp, label+"\n"); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	if err := syncBackupDir(dir); err != nil {
		return err
	}
	return syncBackupDir(filepath.Dir(dir))
}

func restoreGroup(ctx context.Context, paths databasePaths, label string, ifNewerSchema, allowReplay bool) ([]string, error) {
	dbPaths := []string{paths.nominations, paths.messaging}
	for _, path := range dbPaths {
		lock, err := worker.LockDatabase(path)
		if err != nil {
			return nil, fmt.Errorf("restore %s: %w", filepath.Base(path), err)
		}
		defer lock.Close()
		wlock, err := worker.LockDatabaseExclusive(path)
		if err != nil {
			return nil, fmt.Errorf("restore %s: %w", filepath.Base(path), err)
		}
		defer wlock.Close()
	}

	markerPath := restoreMarkerPath(paths.nominations)
	pendingRestore, pendingLabel, markerErr := readRestoreMarker(markerPath)
	if markerErr != nil {
		return nil, markerErr
	}
	if pendingRestore {
		if pendingLabel == "" {
			return nil, fmt.Errorf("restore marker %s has no recorded label", markerPath)
		}
		if pendingLabel != label {
			return nil, fmt.Errorf("pending restore requires label %q, got %q", pendingLabel, label)
		}
	}

	var liveExists [2]bool
	for i, path := range dbPaths {
		_, statErr := os.Stat(path)
		liveExists[i] = statErr == nil
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			return nil, statErr
		}
	}
	pairedBackups, err := latestConsistentCheckpoint(paths, liveExists, label)
	if err != nil {
		return nil, err
	}

	targets := make([]restoreTarget, len(dbPaths))
	anyNewer := false
	for i, path := range dbPaths {
		backup := pairedBackups[i]
		removeLive := backup == backupEntryAbsent
		if backup == "" && liveExists[i] {
			return nil, fmt.Errorf("restore %s: no backup labelled %s beside it, so it was left as it is", filepath.Base(path), label)
		}
		target := restoreTarget{path: path, backup: backup, removeLive: removeLive, liveExists: liveExists[i]}
		if ifNewerSchema && liveExists[i] && backup != "" {
			target.liveVer, err = schemaVersion(ctx, path)
			if err != nil {
				return nil, err
			}
			if removeLive {
				anyNewer = true
			} else {
				target.backupVer, err = schemaVersion(ctx, backup)
				if err != nil {
					return nil, err
				}
				if target.liveVer > target.backupVer {
					anyNewer = true
				}
			}
		}
		targets[i] = target
	}

	reports := make([]string, 0, len(targets))
	if ifNewerSchema && !anyNewer && !pendingRestore {
		for _, target := range targets {
			if (target.backup == "" || target.removeLive) && !target.liveExists {
				reports = append(reports, fmt.Sprintf("Skipped %s: no database and no backup labelled %s", filepath.Base(target.path), label))
				continue
			}
			reports = append(reports, fmt.Sprintf("Skipped %s: schema %d is not newer than the backup's %d", filepath.Base(target.path), target.liveVer, target.backupVer))
		}
		return reports, nil
	}

	if !allowReplay && targets[1].liveExists && targets[1].backup != "" {
		newAttempted, err := countRewoundAttemptedReplies(ctx, targets[1].path, targets[1].backup)
		if err != nil {
			return nil, err
		}
		if newAttempted > 0 {
			return nil, fmt.Errorf("refusing to restore messaging.sqlite3: %d outbox reply/replies attempted since the backup could be replayed; rerun with --allow-replay to restore anyway", newAttempted)
		}
	}

	var scratches []string
	keepScratch := false
	defer func() {
		if !keepScratch {
			for _, scratch := range scratches {
				_ = os.RemoveAll(scratch)
			}
		}
	}()

	stagedList := make([]*stagedRestore, 0, len(targets))
	for _, target := range targets {
		if target.backup == "" {
			continue
		}
		if target.removeLive && !target.liveExists {
			hasSidecar, err := hasAnyFile(target.path+"-wal", target.path+"-shm")
			if err != nil {
				return nil, fmt.Errorf("restore %s: %w", filepath.Base(target.path), err)
			}
			if !hasSidecar {
				continue
			}
		}
		scratch, err := os.MkdirTemp(filepath.Dir(target.path), ".restore-")
		if err != nil {
			return nil, fmt.Errorf("restore %s: %w", filepath.Base(target.path), err)
		}
		scratches = append(scratches, scratch)
		if target.removeLive {
			stagedList = append(stagedList, &stagedRestore{target: target, scratch: scratch})
			continue
		}
		staged := filepath.Join(scratch, filepath.Base(target.path))
		if err := copyDatabase(ctx, target.backup, staged); err != nil {
			return nil, fmt.Errorf("stage %s: %w", filepath.Base(target.path), err)
		}
		if _, err := schemaVersion(ctx, staged); err != nil {
			return nil, fmt.Errorf("validate staged %s: %w", filepath.Base(target.path), err)
		}
		stagedList = append(stagedList, &stagedRestore{target: target, scratch: scratch, staged: staged})
	}

	if len(stagedList) > 0 {
		if err := writeRestoreMarker(markerPath, label); err != nil {
			return nil, fmt.Errorf("record pending restore: %w", err)
		}
	}

	undoMoved := func(limit int) error {
		var undoErr error
		for j := limit; j >= 0; j-- {
			item := stagedList[j]
			hasMovedLive := false
			for _, pair := range item.moved {
				if pair.live == item.target.path {
					hasMovedLive = true
					break
				}
			}
			for _, pair := range item.moved {
				if err := undoRestoreFile(pair.saved, pair.live); err != nil {
					undoErr = errors.Join(undoErr, err)
					if pair.live == item.target.path {
						break
					}
				}
			}
			if item.placed && !hasMovedLive {
				if err := os.Remove(item.target.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
					undoErr = errors.Join(undoErr, err)
				}
			}
		}
		return undoErr
	}

	liveDirs := map[string]struct{}{}
	failAndUndo := func(i int, opErr error) error {
		undoErr := undoMoved(i)
		if undoErr != nil {
			keepScratch = true
			return errors.Join(fmt.Errorf("%w (displaced files preserved in %s)", opErr, strings.Join(scratches, ", ")), undoErr)
		}
		for dir := range liveDirs {
			if syncErr := syncRestoreDir(dir); syncErr != nil {
				keepScratch = true
				return fmt.Errorf("%w: sync undone directory %s (displaced files preserved in %s): %w", opErr, dir, strings.Join(scratches, ", "), syncErr)
			}
		}
		if !pendingRestore {
			if rmErr := removeRestoreMarker(markerPath); rmErr == nil {
				if syncErr := syncRestoreDir(filepath.Dir(markerPath)); syncErr != nil {
					keepScratch = true
					return fmt.Errorf("%w: sync marker directory (displaced files preserved in %s): %w", opErr, strings.Join(scratches, ", "), syncErr)
				}
			} else if !errors.Is(rmErr, fs.ErrNotExist) {
				keepScratch = true
				return fmt.Errorf("%w: clear pending restore marker (displaced files preserved in %s): %w", opErr, strings.Join(scratches, ", "), rmErr)
			}
		}
		return opErr
	}

	for i, item := range stagedList {
		liveDirs[filepath.Dir(item.target.path)] = struct{}{}
		for _, livePath := range []string{item.target.path, item.target.path + "-wal", item.target.path + "-shm"} {
			if _, err := os.Stat(livePath); errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				return nil, failAndUndo(i, fmt.Errorf("restore %s: %w", filepath.Base(item.target.path), err))
			}
			savedPath := filepath.Join(item.scratch, "prev-"+filepath.Base(livePath))
			if err := os.Rename(livePath, savedPath); err != nil {
				return nil, failAndUndo(i, fmt.Errorf("restore %s: %w", filepath.Base(item.target.path), err))
			}
			item.moved = append(item.moved, restoreMovedPair{live: livePath, saved: savedPath})
		}
		if item.staged != "" {
			if err := renameRestoreFile(item.staged, item.target.path); err != nil {
				return nil, failAndUndo(i, fmt.Errorf("restore %s: %w", filepath.Base(item.target.path), err))
			}
			item.placed = true
		}
	}

	preservedNote := func() string {
		if len(scratches) == 0 {
			return ""
		}
		return fmt.Sprintf(" (displaced files preserved in %s)", strings.Join(scratches, ", "))
	}

	if pendingRestore {
		for _, target := range targets {
			dir := filepath.Dir(target.path)
			if _, err := os.Stat(dir); err == nil {
				liveDirs[dir] = struct{}{}
			} else if !errors.Is(err, fs.ErrNotExist) {
				keepScratch = len(scratches) > 0
				return nil, fmt.Errorf("stat directory %s%s: %w", dir, preservedNote(), err)
			}
		}
	}

	for _, dir := range slices.Sorted(maps.Keys(liveDirs)) {
		if err := syncRestoreDir(dir); err != nil {
			keepScratch = true
			return nil, fmt.Errorf("sync restored directory %s%s: %w", dir, preservedNote(), err)
		}
	}

	if len(stagedList) > 0 || pendingRestore {
		if err := removeRestoreMarker(markerPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			keepScratch = true
			return nil, fmt.Errorf("clear pending restore marker%s: %w", preservedNote(), err)
		}
		if err := syncRestoreDir(filepath.Dir(markerPath)); err != nil {
			keepScratch = true
			return nil, fmt.Errorf("sync pending restore marker directory%s: %w", preservedNote(), err)
		}
	}

	for _, target := range targets {
		if target.removeLive {
			if !target.liveExists {
				reports = append(reports, fmt.Sprintf("Skipped %s: did not exist in checkpoint %s", filepath.Base(target.path), label))
			} else {
				reports = append(reports, fmt.Sprintf("Removed %s (did not exist in checkpoint %s)", filepath.Base(target.path), label))
			}
			continue
		}
		if target.backup == "" {
			reports = append(reports, fmt.Sprintf("Skipped %s: no database and no backup labelled %s", filepath.Base(target.path), label))
			continue
		}
		reports = append(reports, fmt.Sprintf("Restored %s from %s", filepath.Base(target.path), target.backup))
	}
	return reports, nil
}

func latestConsistentCheckpoint(paths databasePaths, liveExists [2]bool, label string) ([2]string, error) {
	stems := backupStems(paths)
	nomByStamp, err := backupsByStamp(paths.nominations, stems[0], label)
	if err != nil {
		return [2]string{}, err
	}
	msgByStamp, err := backupsByStamp(paths.messaging, stems[1], label)
	if err != nil {
		return [2]string{}, err
	}
	manifestsByStamp, err := checkpointManifestsByStamp(paths.nominations, stems[0], label)
	if err != nil {
		return [2]string{}, err
	}
	needNom := liveExists[0] || len(nomByStamp) > 0
	needMsg := liveExists[1] || len(msgByStamp) > 0
	if !needNom && !needMsg && len(manifestsByStamp) == 0 {
		return [2]string{}, nil
	}

	nomDir := filepath.Join(filepath.Dir(paths.nominations), "backups")
	msgDir := filepath.Join(filepath.Dir(paths.messaging), "backups")
	wantNomDigest := pathDigest(paths.nominations)
	wantMsgDigest := pathDigest(paths.messaging)
	resolveEntry := func(entry, dir, expectedName string) (string, bool) {
		if entry == backupEntryAbsent {
			return backupEntryAbsent, true
		}
		if entry != expectedName {
			return "", false
		}
		return safeBackupEntry(dir, entry)
	}

	stamps := slices.Sorted(maps.Keys(manifestsByStamp))
	slices.Reverse(stamps)
	for _, stamp := range stamps {
		entries, err := readCheckpointManifest(manifestsByStamp[stamp])
		if err != nil {
			return [2]string{}, err
		}
		if entries["nominations_file"] != filepath.Base(paths.nominations) ||
			entries["messaging_file"] != filepath.Base(paths.messaging) ||
			entries["nominations_path_sha256"] != wantNomDigest ||
			entries["messaging_path_sha256"] != wantMsgDigest {
			continue
		}
		expectedNom := fmt.Sprintf("%s-%s-%s.sqlite3", stems[0], stamp, label)
		expectedMsg := fmt.Sprintf("%s-%s-%s.sqlite3", stems[1], stamp, label)
		nomPath, nomOK := resolveEntry(entries["nominations"], nomDir, expectedNom)
		msgPath, msgOK := resolveEntry(entries["messaging"], msgDir, expectedMsg)
		if !nomOK || !msgOK {
			continue
		}
		if needNom && nomPath == "" {
			continue
		}
		if needMsg && msgPath == "" {
			continue
		}
		return [2]string{nomPath, msgPath}, nil
	}

	if len(nomByStamp) == 0 && len(msgByStamp) == 0 && len(manifestsByStamp) == 0 {
		return [2]string{}, fmt.Errorf("restore: no backup labelled %s beside the databases, so they were left as they are", label)
	}
	return [2]string{}, fmt.Errorf("restore: no consistent stopped checkpoint labelled %s beside the databases", label)
}

func hasAnyFile(paths ...string) (bool, error) {
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return true, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
	}
	return false, nil
}

func safeBackupEntry(dir, name string) (string, bool) {
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return "", false
	}
	path := filepath.Join(dir, name)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return path, true
}

func checkpointManifestsByStamp(nominationsPath, nomStem, label string) (map[string]string, error) {
	folder := filepath.Join(filepath.Dir(nominationsPath), "backups")
	entries, err := os.ReadDir(folder)
	found := map[string]string{}
	if errors.Is(err, fs.ErrNotExist) {
		return found, nil
	} else if err != nil {
		return nil, err
	}
	named := regexp.MustCompile(`^` + regexp.QuoteMeta(nomStem) +
		`-checkpoint-([0-9]{8}-[0-9]{6}(?:\.[0-9]+)*)-` + regexp.QuoteMeta(label) + `\.txt$`)
	for _, entry := range entries {
		match := named.FindStringSubmatch(entry.Name())
		if match == nil || !entry.Type().IsRegular() {
			continue
		}
		found[match[1]] = filepath.Join(folder, entry.Name())
	}
	return found, nil
}

func readCheckpointManifest(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	entries := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		entries[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return entries, nil
}

func backupsByStamp(path, stem, label string) (map[string]string, error) {
	folder := filepath.Join(filepath.Dir(path), "backups")
	entries, err := os.ReadDir(folder)
	found := map[string]string{}
	if errors.Is(err, fs.ErrNotExist) {
		return found, nil
	} else if err != nil {
		return nil, err
	}
	named := regexp.MustCompile(`^` + regexp.QuoteMeta(stem) +
		`-([0-9]{8}-[0-9]{6}(?:\.[0-9]+)*)-` + regexp.QuoteMeta(label) + `\.sqlite3$`)
	for _, entry := range entries {
		match := named.FindStringSubmatch(entry.Name())
		if match == nil || !entry.Type().IsRegular() {
			continue
		}
		found[match[1]] = filepath.Join(folder, entry.Name())
	}
	return found, nil
}

func countRewoundAttemptedReplies(ctx context.Context, livePath, backupPath string) (int, error) {
	liveKeys, err := attemptedOutboxKeys(ctx, livePath)
	if err != nil {
		return 0, err
	}
	var backupKeys map[string]struct{}
	if backupPath == backupEntryAbsent {
		backupKeys = map[string]struct{}{}
	} else {
		backupKeys, err = attemptedOutboxKeys(ctx, backupPath)
		if err != nil {
			return 0, err
		}
	}
	rewound := 0
	for key := range liveKeys {
		if _, known := backupKeys[key]; !known {
			rewound++
		}
	}
	return rewound, nil
}

func attemptedOutboxKeys(ctx context.Context, path string) (map[string]struct{}, error) {
	db, err := sqlitedb.Open(ctx, path, sqlitedb.ReadOnly)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	version, err := sqlitedb.Version(ctx, db)
	if err != nil {
		return nil, err
	}
	if version == 0 {
		return map[string]struct{}{}, nil
	}
	return msqlite.New(db).AttemptedOutboxKeys(ctx)
}

func schemaVersion(ctx context.Context, path string) (int, error) {
	db, err := sqlitedb.Open(ctx, path, sqlitedb.ReadOnly)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	version, err := sqlitedb.Version(ctx, db)
	if err != nil {
		return 0, fmt.Errorf("read the schema version of %s: %w", path, err)
	}
	return version, nil
}

func copyDatabase(ctx context.Context, source, destination string) error {
	db, err := sqlitedb.Open(ctx, source, sqlitedb.ReadOnly)
	if err != nil {
		return err
	}
	defer db.Close()
	return sqlitedb.Backup(ctx, db, destination)
}
