package shared

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// WriteFileAtomic writes content to path via a unique temp file in the same directory and an atomic rename.
// The existing file's permissions are preserved. New files are created with 0644.
// Parent directories are not created.
func WriteFileAtomic(path string, content []byte) (err error) {
	mode := os.FileMode(0o644)
	info, statErr := os.Stat(path)
	if statErr == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}

	dir := filepath.Dir(path)
	tmp, file, err := createTemp(dir, mode)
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

func createTemp(dir string, mode os.FileMode) (string, *os.File, error) {
	for i := 0; i < 100; i++ {
		var buf [8]byte
		if _, err := rand.Read(buf[:]); err != nil {
			return "", nil, err
		}
		name := filepath.Join(dir, ".wc-tools-"+hex.EncodeToString(buf[:]))
		file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err == nil {
			return name, file, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", nil, err
		}
	}
	return "", nil, fmt.Errorf("create temp file in %s: too many collisions", dir)
}
