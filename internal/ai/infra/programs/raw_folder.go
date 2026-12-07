package programs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func emptyRawFolder(raw string) error {
	if info, err := os.Lstat(raw); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("the raw folder %s is a symbolic link", raw)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("checking the raw folder: %w", err)
	}
	if err := os.MkdirAll(raw, 0o755); err != nil {
		return fmt.Errorf("creating the raw folder: %w", err)
	}
	if err := directFolder(raw); err != nil {
		return fmt.Errorf("the raw folder %s: %w", raw, err)
	}
	entries, err := os.ReadDir(raw)
	if err != nil {
		return fmt.Errorf("reading the raw folder: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(raw, entry.Name())); err != nil {
			return fmt.Errorf("clearing the raw folder: %w", err)
		}
	}
	return nil
}

func directFolder(folder string) error {
	info, err := os.Lstat(folder)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("is not a folder of its own")
	}
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(folder))
	if err != nil {
		return err
	}
	if filepath.Dir(resolved) != parent {
		return errors.New("resolves outside its parent folder")
	}
	return nil
}

func writeSchema(folder string, j job) (string, error) {
	path := filepath.Join(folder, j.schemaFile)
	if err := os.WriteFile(path, []byte(j.schema), 0o644); err != nil {
		return "", fmt.Errorf("writing %s: %w", j.schemaFile, err)
	}
	return path, nil
}
