// Package store keeps small JSON files: the settings, and the state of the
// evening that has to outlive a restart.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Load reads the file at path into v. A missing file is an error that
// errors.Is(err, fs.ErrNotExist) recognises, and leaves v as it was.
func Load(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Save writes v to path through a file beside it and a rename, so a crash
// leaves the old file or the new one, never half of one.
func Save(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
