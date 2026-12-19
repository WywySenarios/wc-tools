package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func grepSeed(t *testing.T, root, rel, content string) string {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(full), err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("seed %s: %v", full, err)
	}
	return full
}

func runGrepArgs(t *testing.T, cwd string, args []string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(""), &stdout, &stderr, cwd, "")
	return code, stdout.String(), stderr.String()
}

func runGrep(t *testing.T, cwd string, payload map[string]any) (int, string, string) {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return runGrepArgs(t, cwd, []string{string(data)})
}

func TestGrepFindsMatchingLines(t *testing.T) {
	cwd := t.TempDir()
	grepSeed(t, cwd, "src/a.go", "package main\n\nneedle here\n")
	grepSeed(t, cwd, "src/b.txt", "nothing\nneedle twice needle\n")
	grepSeed(t, cwd, ".hidden/tracked.txt", "needle hidden\n")
	grepSeed(t, cwd, ".git/config", "needle git\n")
	grepSeed(t, cwd, "image.bin", "needle\x00binary\n")
	grepSeed(t, cwd, "root.go", "no match\n")

	code, stdout, stderr := runGrep(t, cwd, map[string]any{"pattern": "needle"})
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want := ".hidden/tracked.txt:1:needle hidden\n" +
		"src/a.go:3:needle here\n" +
		"src/b.txt:2:needle twice needle\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}

	code, stdout, stderr = runGrep(t, cwd, map[string]any{"pattern": "absent"})
	if code != 1 {
		t.Fatalf("no-match exit = %d, want 1 (stderr = %q)", code, stderr)
	}
	if stdout != "" || stderr != "" {
		t.Errorf("no-match output = (%q, %q), want empty", stdout, stderr)
	}

	code, stdout, stderr = runGrep(t, cwd, map[string]any{"pattern": "needle", "path": "src"})
	if code != 0 {
		t.Fatalf("subdir exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want = "src/a.go:3:needle here\nsrc/b.txt:2:needle twice needle\n"
	if stdout != want {
		t.Errorf("subdir stdout = %q, want %q", stdout, want)
	}

	code, stdout, stderr = runGrep(t, cwd, map[string]any{"pattern": "needle", "path": "src/b.txt"})
	if code != 0 {
		t.Fatalf("file exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want = "src/b.txt:2:needle twice needle\n"
	if stdout != want {
		t.Errorf("file stdout = %q, want %q", stdout, want)
	}
}

func TestGrepRejectsInvalidArgs(t *testing.T) {
	cwd := t.TempDir()
	cases := []struct {
		name       string
		payload    map[string]any
		wantStderr string
		wantPrefix bool
	}{
		{
			name:       "missing pattern",
			payload:    map[string]any{},
			wantStderr: "grep: pattern is required\n",
		},
		{
			name:       "invalid regexp",
			payload:    map[string]any{"pattern": "("},
			wantStderr: "grep: invalid pattern:",
			wantPrefix: true,
		},
		{
			name:       "invalid glob",
			payload:    map[string]any{"pattern": "x", "glob": "["},
			wantStderr: "grep: invalid glob:",
			wantPrefix: true,
		},
		{
			name:       "zero max_results",
			payload:    map[string]any{"pattern": "x", "max_results": 0},
			wantStderr: "grep: max_results must be between 1 and 1000\n",
		},
		{
			name:       "too large max_results",
			payload:    map[string]any{"pattern": "x", "max_results": 1001},
			wantStderr: "grep: max_results must be between 1 and 1000\n",
		},
		{
			name:       "unknown field",
			payload:    map[string]any{"pattern": "x", "extra": true},
			wantStderr: "grep: ",
			wantPrefix: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runGrep(t, cwd, tc.payload)
			if code != 2 {
				t.Fatalf("exit = %d, want 2 (stderr = %q)", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if tc.wantPrefix {
				if !strings.HasPrefix(stderr, tc.wantStderr) {
					t.Errorf("stderr = %q, want prefix %q", stderr, tc.wantStderr)
				}
			} else if stderr != tc.wantStderr {
				t.Errorf("stderr = %q, want %q", stderr, tc.wantStderr)
			}
		})
	}

	for _, args := range [][]string{{"not-json"}, {}} {
		code, stdout, stderr := runGrepArgs(t, cwd, args)
		if code != 2 {
			t.Fatalf("args %v exit = %d, want 2 (stderr = %q)", args, code, stderr)
		}
		if stdout != "" {
			t.Errorf("args %v stdout = %q, want empty", args, stdout)
		}
		if !strings.HasPrefix(stderr, "grep: ") {
			t.Errorf("args %v stderr = %q, want %q prefix", args, stderr, "grep: ")
		}
	}

	code, stdout, stderr := runGrep(t, cwd, map[string]any{"pattern": "x", "path": "missing"})
	if code != 1 {
		t.Fatalf("missing path exit = %d, want 1 (stderr = %q)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("missing path stdout = %q, want empty", stdout)
	}
	if !strings.HasPrefix(stderr, "grep: ") {
		t.Errorf("missing path stderr = %q, want %q prefix", stderr, "grep: ")
	}
}

func seedGitignoreFixture(t *testing.T) string {
	t.Helper()
	cwd := t.TempDir()
	grepSeed(t, cwd, ".gitignore", strings.Join([]string{
		"# comment",
		"",
		"ignored.txt",
		"*.log",
		"!keep.log",
		"/build-root/",
		"/anchored.txt",
		"ignored-dir/",
		"!ignored-dir/keep.txt",
		"**/deep-skip.txt",
		"",
	}, "\n"))
	grepSeed(t, cwd, ".git/info/exclude", "excluded.txt\n")
	grepSeed(t, cwd, ".git/config", "needle git\n")
	grepSeed(t, cwd, "ignored.txt", "needle ignored\n")
	grepSeed(t, cwd, "keep.log", "needle keep log\n")
	grepSeed(t, cwd, "drop.log", "needle drop log\n")
	grepSeed(t, cwd, "build-root/out.txt", "needle build\n")
	grepSeed(t, cwd, "anchored.txt", "needle anchored\n")
	grepSeed(t, cwd, "ignored-dir/keep.txt", "needle ignored dir\n")
	grepSeed(t, cwd, "excluded.txt", "needle excluded\n")
	grepSeed(t, cwd, "image.bin", "needle\x00\n")
	grepSeed(t, cwd, "visible.txt", "needle visible\n")
	grepSeed(t, cwd, "sub/.gitignore", "local-ignored.txt\n!override.log\n")
	grepSeed(t, cwd, "sub/anchored.txt", "needle sub anchored\n")
	grepSeed(t, cwd, "sub/kept.txt", "needle kept\n")
	grepSeed(t, cwd, "sub/local-ignored.txt", "needle local ignored\n")
	grepSeed(t, cwd, "sub/override.log", "needle override\n")
	grepSeed(t, cwd, "sub/deep-skip.txt", "needle deep\n")
	return cwd
}

func TestGrepHonorsGitignore(t *testing.T) {
	cwd := seedGitignoreFixture(t)

	code, stdout, stderr := runGrep(t, cwd, map[string]any{"pattern": "needle"})
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want := "keep.log:1:needle keep log\n" +
		"sub/anchored.txt:1:needle sub anchored\n" +
		"sub/kept.txt:1:needle kept\n" +
		"sub/override.log:1:needle override\n" +
		"visible.txt:1:needle visible\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}

	code, stdout, stderr = runGrep(t, cwd, map[string]any{"pattern": "needle", "path": "sub"})
	if code != 0 {
		t.Fatalf("subdir exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want = "sub/anchored.txt:1:needle sub anchored\n" +
		"sub/kept.txt:1:needle kept\n" +
		"sub/override.log:1:needle override\n"
	if stdout != want {
		t.Errorf("subdir stdout = %q, want %q", stdout, want)
	}
}

func TestGrepGlobAndMaxResults(t *testing.T) {
	cwd := t.TempDir()
	grepSeed(t, cwd, "a.go", "needle 1\nneedle 2\n")
	grepSeed(t, cwd, "b.go", "needle 3\n")
	grepSeed(t, cwd, "c.txt", "needle 4\n")

	code, stdout, stderr := runGrep(t, cwd, map[string]any{"pattern": "needle", "glob": "*.go"})
	if code != 0 {
		t.Fatalf("glob exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want := "a.go:1:needle 1\na.go:2:needle 2\nb.go:1:needle 3\n"
	if stdout != want {
		t.Errorf("glob stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("glob stderr = %q, want empty", stderr)
	}

	code, stdout, stderr = runGrep(t, cwd, map[string]any{"pattern": "needle", "glob": "*.go", "max_results": 2})
	if code != 0 {
		t.Fatalf("truncated exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want = "a.go:1:needle 1\na.go:2:needle 2\n"
	if stdout != want {
		t.Errorf("truncated stdout = %q, want %q", stdout, want)
	}
	const wantStderr = "grep: truncated at 2 matching lines\n"
	if stderr != wantStderr {
		t.Errorf("truncated stderr = %q, want %q", stderr, wantStderr)
	}

	code, stdout, stderr = runGrep(t, cwd, map[string]any{"pattern": "needle", "glob": "*.txt", "max_results": 2})
	if code != 0 {
		t.Fatalf("under-limit exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want = "c.txt:1:needle 4\n"
	if stdout != want {
		t.Errorf("under-limit stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("under-limit stderr = %q, want empty", stderr)
	}
}

func TestGrepHandlesLongLines(t *testing.T) {
	cwd := t.TempDir()
	line := strings.Repeat("a", 70000) + "needle\n"
	grepSeed(t, cwd, "long.txt", line)

	code, stdout, stderr := runGrep(t, cwd, map[string]any{"pattern": "needle"})
	if code != 0 {
		t.Fatalf("long line exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	want := "long.txt:1:" + strings.Repeat("a", maxLinePrint) + "\n"
	if stdout != want {
		t.Errorf("long line stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("long line stderr = %q, want empty", stderr)
	}
}
