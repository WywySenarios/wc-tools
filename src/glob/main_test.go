package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func globSeed(t *testing.T, root, rel, content string, mtime time.Time) string {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(full), err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("seed %s: %v", full, err)
	}
	if err := os.Chtimes(full, mtime, mtime); err != nil {
		t.Fatalf("chtimes %s: %v", full, err)
	}
	return full
}

func runGlobArgs(t *testing.T, cwd string, args []string, stdin string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(stdin), &stdout, &stderr, cwd)
	return code, stdout.String(), stderr.String()
}

func runGlob(t *testing.T, cwd string, payload map[string]any) (int, string, string) {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return runGlobArgs(t, cwd, []string{string(data)}, "")
}

func at(hour, minute int) time.Time {
	return time.Date(2026, 1, 1, hour, minute, 0, 0, time.UTC)
}

func TestGlobMatchesAndOrders(t *testing.T) {
	cwd := t.TempDir()
	globSeed(t, cwd, ".gitignore", "ignored.go\ndir/\n*.log\n!keep.log\n", at(0, 0))
	globSeed(t, cwd, "ignored.go", "x", at(12, 0))
	globSeed(t, cwd, "dir/x.go", "x", at(12, 0))
	globSeed(t, cwd, "drop.log", "x", at(12, 0))
	globSeed(t, cwd, "keep.log", "x", at(12, 0))
	globSeed(t, cwd, ".hidden/h.go", "x", at(10, 0))
	globSeed(t, cwd, "src/deep/nested.go", "x", at(9, 0))
	globSeed(t, cwd, "root.go", "x", at(8, 0))
	globSeed(t, cwd, "src/a.go", "x", at(7, 0))
	globSeed(t, cwd, "src/z.go", "x", at(7, 0))
	globSeed(t, cwd, "src/b.txt", "x", at(11, 0))
	globSeed(t, cwd, ".git/config.go", "x", at(13, 0))

	code, stdout, stderr := runGlob(t, cwd, map[string]any{"pattern": "**/*.go"})
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want := ".hidden/h.go\nsrc/deep/nested.go\nroot.go\nsrc/a.go\nsrc/z.go\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}

	code, stdout, stderr = runGlob(t, cwd, map[string]any{"pattern": "**/*.go", "path": "src"})
	if code != 0 {
		t.Fatalf("subdir exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want = "src/deep/nested.go\nsrc/a.go\nsrc/z.go\n"
	if stdout != want {
		t.Errorf("subdir stdout = %q, want %q", stdout, want)
	}

	code, stdout, stderr = runGlob(t, cwd, map[string]any{"pattern": "*.go", "path": "src"})
	if code != 0 {
		t.Fatalf("shallow exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want = "src/a.go\nsrc/z.go\n"
	if stdout != want {
		t.Errorf("shallow stdout = %q, want %q", stdout, want)
	}

	code, stdout, stderr = runGlob(t, cwd, map[string]any{"pattern": "**/*.log"})
	if code != 0 {
		t.Fatalf("negated log exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	if stdout != "keep.log\n" {
		t.Errorf("negated log stdout = %q, want %q", stdout, "keep.log\n")
	}

	code, stdout, stderr = runGlob(t, cwd, map[string]any{"pattern": "nested.go"})
	if code != 1 {
		t.Fatalf("no-match exit = %d, want 1 (stderr = %q)", code, stderr)
	}
	if stdout != "" || stderr != "" {
		t.Errorf("no-match output = (%q, %q), want empty", stdout, stderr)
	}
}

func TestGlobMaxResults(t *testing.T) {
	cwd := t.TempDir()
	globSeed(t, cwd, "a.go", "x", at(1, 0))
	globSeed(t, cwd, "b.go", "x", at(2, 0))
	globSeed(t, cwd, "c.go", "x", at(3, 0))

	code, stdout, stderr := runGlob(t, cwd, map[string]any{"pattern": "*.go", "max_results": 2})
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	if stdout != "c.go\nb.go\n" {
		t.Errorf("stdout = %q, want %q", stdout, "c.go\nb.go\n")
	}
	if stderr != "glob: truncated at 2 matching files\n" {
		t.Errorf("stderr = %q, want truncation note", stderr)
	}

	code, stdout, stderr = runGlob(t, cwd, map[string]any{"pattern": "*.go", "max_results": 3})
	if code != 0 {
		t.Fatalf("exact exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	if stdout != "c.go\nb.go\na.go\n" || stderr != "" {
		t.Errorf("exact output = (%q, %q), want all matches and empty stderr", stdout, stderr)
	}
}

func TestGlobRejectsInvalidArgs(t *testing.T) {
	cwd := t.TempDir()
	globSeed(t, cwd, "a.go", "x", at(1, 0))

	cases := []struct {
		name       string
		payload    map[string]any
		wantCode   int
		wantStderr string
	}{
		{
			name:       "missing pattern",
			payload:    map[string]any{},
			wantCode:   2,
			wantStderr: "glob: pattern is required",
		},
		{
			name:       "invalid pattern",
			payload:    map[string]any{"pattern": "["},
			wantCode:   2,
			wantStderr: "glob: invalid pattern:",
		},
		{
			name:       "max_results too low",
			payload:    map[string]any{"pattern": "*.go", "max_results": 0},
			wantCode:   2,
			wantStderr: "glob: max_results must be between 1 and 1000",
		},
		{
			name:       "max_results too high",
			payload:    map[string]any{"pattern": "*.go", "max_results": 1001},
			wantCode:   2,
			wantStderr: "glob: max_results must be between 1 and 1000",
		},
		{
			name:       "unknown field",
			payload:    map[string]any{"pattern": "*.go", "bogus": true},
			wantCode:   2,
			wantStderr: "glob: decode arguments:",
		},
		{
			name:       "missing path",
			payload:    map[string]any{"pattern": "*.go", "path": "absent"},
			wantCode:   1,
			wantStderr: "glob:",
		},
		{
			name:       "path is a file",
			payload:    map[string]any{"pattern": "*.go", "path": "a.go"},
			wantCode:   1,
			wantStderr: "glob: a.go is not a directory",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runGlob(t, cwd, tc.payload)
			if code != tc.wantCode {
				t.Fatalf("exit = %d, want %d (stderr = %q)", code, tc.wantCode, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want substring %q", stderr, tc.wantStderr)
			}
		})
	}

	t.Run("stdin json", func(t *testing.T) {
		code, stdout, stderr := runGlobArgs(t, cwd, []string{"--json"}, `{"pattern":"*.go"}`)
		if code != 0 {
			t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
		}
		if stdout != "a.go\n" {
			t.Errorf("stdout = %q, want %q", stdout, "a.go\n")
		}
	})
}
