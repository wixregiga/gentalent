package worker

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

func LockDatabase(path string) (*os.File, error) {
	return lock(path+".lock", "another GenTalent operation is using this database")
}

func LockDatabaseWriter(path string) (*os.File, error) {
	return lockMode(path+".writers.lock", syscall.LOCK_SH|syscall.LOCK_NB, "a GenTalent backup or restore is modifying this database")
}

func LockDatabaseReader(path string) (*os.File, error) {
	return lockExistingReadOnly(path+".writers.lock", syscall.LOCK_SH|syscall.LOCK_NB, "a GenTalent backup or restore is modifying this database")
}

func LockDatabaseExclusive(path string) (*os.File, error) {
	return lockMode(path+".writers.lock", syscall.LOCK_EX|syscall.LOCK_NB, "another GenTalent writer is modifying this database")
}

func LockLiveGroup(binding string) (*os.File, error) {
	sum, err := hex.DecodeString(binding)
	if err != nil || len(sum) != 32 {
		return nil, fmt.Errorf("invalid group binding")
	}
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		state = filepath.Join(home, ".local", "state")
	}
	path := filepath.Join(state, "gentalent", "live-"+binding[:16]+".lock")
	return lock(path, "a live GenTalent bot is already running for this group on this machine")
}

func DryRunDatabase(path string) string {
	return filepath.Join(filepath.Dir(path), "dryrun-"+filepath.Base(path))
}

func lock(path, busy string) (*os.File, error) {
	return lockMode(path, syscall.LOCK_EX|syscall.LOCK_NB, busy)
}

func lockMode(path string, how int, busy string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create lock directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("open worker lock: %w", err)
	}
	if err := syscall.Flock(int(file.Fd()), how); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New(busy)
		}
		return nil, fmt.Errorf("take worker lock: %w", err)
	}
	return file, nil
}

func lockExistingReadOnly(path string, how int, busy string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open worker lock: %w", err)
	}
	if err := syscall.Flock(int(file.Fd()), how); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New(busy)
		}
		return nil, fmt.Errorf("take worker lock: %w", err)
	}
	return file, nil
}
