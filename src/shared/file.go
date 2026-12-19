package shared

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// WriteFileAtomic writes content to an absolute path via a target-derived temp file in the same
// directory and an atomic rename. The path is not cleaned before hashing, so any absolute form is
// accepted. The existing file's permissions are preserved. New files are created with 0644.
// Parent directories are not created.
func WriteFileAtomic(path string, content []byte) (err error) {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("path must be absolute: %s", path)
	}

	mode := os.FileMode(0o644)
	info, statErr := os.Stat(path)
	if statErr == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}

	tmp := tempPath(path)
	file, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()

	if _, err = file.Write(content); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func tempPath(path string) string {
	sum := sha256.Sum256([]byte(path))
	suffix := hex.EncodeToString(sum[:8])
	name := filepath.Base(path) + ".wc-tools-" + suffix
	return filepath.Join(filepath.Dir(path), name)
}
