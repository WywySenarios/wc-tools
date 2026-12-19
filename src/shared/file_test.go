package shared

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func assertNoSharedTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".wc-tools-") {
			t.Errorf("leftover temp file %q in %s", entry.Name(), dir)
		}
	}
}

func TestTempPathUsesRawAbsoluteTarget(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target string
		want   string
	}{
		{
			name:   "clean path",
			target: "/ex-dir/ex-file.txt",
			want:   "/ex-dir/ex-file.txt.wc-tools-3f6547603df4e710",
		},
		{
			name:   "dot segment",
			target: "/ex-dir/./ex-file.txt",
			want:   "/ex-dir/ex-file.txt.wc-tools-6ec678d0db17d66d",
		},
		{
			name:   "parent segment",
			target: "/ex-dir/../ex-dir/ex-file.txt",
			want:   "/ex-dir/ex-file.txt.wc-tools-2c9e97030b704c2e",
		},
		{
			name:   "different target",
			target: "/ex-dir/ex-other.txt",
			want:   "/ex-dir/ex-other.txt.wc-tools-67961f92317981b0",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tempPath(tc.target); got != tc.want {
				t.Errorf("tempPath(%q) = %q, want %q", tc.target, got, tc.want)
			}
		})
	}
}

func TestWriteFileAtomicRejectsRelativePath(t *testing.T) {
	err := WriteFileAtomic("ex-file.txt", []byte("ex-content"))
	const want = "path must be absolute: ex-file.txt"
	if err == nil || err.Error() != want {
		t.Fatalf("WriteFileAtomic() error = %v, want %q", err, want)
	}
}

func TestWriteFileAtomicAcceptsUncleanAbsolutePath(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "ex-dir"), 0o755); err != nil {
		t.Fatalf("mkdir ex-dir: %v", err)
	}
	target := dir + "/ex-dir/../././ex-file.txt"

	if err := WriteFileAtomic(target, []byte("ex-content")); err != nil {
		t.Fatalf("WriteFileAtomic() error = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "ex-file.txt"))
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if got := string(data); got != "ex-content" {
		t.Errorf("target content = %q, want %q", got, "ex-content")
	}
	assertNoSharedTempFiles(t, dir)
}

func TestWriteFileAtomicFailsOnTempCollision(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "ex-file.txt")
	tmp := tempPath(target)
	if err := os.WriteFile(tmp, []byte("ex-existing"), 0o644); err != nil {
		t.Fatalf("seed temp file: %v", err)
	}

	err := WriteFileAtomic(target, []byte("ex-new"))
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("WriteFileAtomic() error = %v, want os.ErrExist", err)
	}

	data, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatalf("read temp file: %v", err)
	}
	if got := string(data); got != "ex-existing" {
		t.Errorf("temp content = %q, want %q", got, "ex-existing")
	}
	if _, statErr := os.Stat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("stat target error = %v, want file to not exist", statErr)
	}
}
