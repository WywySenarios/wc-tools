package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const editEmptyFormattersConfig = "timeout_seconds: 30\nformatters: []\n"

func editFormattersConfig(t *testing.T, body string) {
	t.Helper()
	configDir := t.TempDir()
	path := filepath.Join(configDir, "formatters", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir formatter config dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write formatter config: %v", err)
	}
	t.Setenv("WC_CONFIG_DIR", configDir)
}

func editJSONPayload(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return string(data)
}

func runEdit(args []string, cwd, binDir string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(""), &stdout, &stderr, cwd, binDir)
	return code, stdout.String(), stderr.String()
}

func editSeedFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("seed %s: %v", path, err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatalf("chmod %s: %v", path, err)
	}
}

func editAssertContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if got := string(data); got != want {
		t.Errorf("%s content = %q, want %q", path, got, want)
	}
}

func editAssertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %#o, want %#o", path, got, want)
	}
}

func editAssertNoFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stat %s error = %v, want file to not exist", path, err)
	}
}

func editAssertNoTempFiles(t *testing.T, dir string) {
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

func editWriteExecutable(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write executable %s: %v", path, err)
	}
}

func TestEditSingleReplacementPreservesModeAndCount(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	editFormattersConfig(t, editEmptyFormattersConfig)
	cwd := t.TempDir()
	binDir := t.TempDir()
	target := filepath.Join(cwd, "ex", "edit.txt")
	editSeedFile(t, target, "alpha beta gamma\n", 0o600)

	code, stdout, stderr := runEdit([]string{editJSONPayload(t, map[string]any{
		"file":      "ex/edit.txt",
		"oldString": "beta",
		"newString": "BETA",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	const wantStdout = "edited ex/edit.txt (1 replacement)\n"
	if stdout != wantStdout {
		t.Errorf("stdout = %q, want %q", stdout, wantStdout)
	}
	editAssertContent(t, target, "alpha BETA gamma\n")
	editAssertMode(t, target, 0o600)

	editSeedFile(t, target, "top\nmiddle one\nmiddle two\nbottom\n", 0o600)
	code, stdout, stderr = runEdit([]string{editJSONPayload(t, map[string]any{
		"file":      "ex/edit.txt",
		"oldString": "middle one\nmiddle two",
		"newString": "middle",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("multi-line exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	if stdout != wantStdout {
		t.Errorf("multi-line stdout = %q, want %q", stdout, wantStdout)
	}
	editAssertContent(t, target, "top\nmiddle\nbottom\n")
	editAssertMode(t, target, 0o600)

	code, stdout, stderr = runEdit([]string{editJSONPayload(t, map[string]any{
		"file":      "ex/edit.txt",
		"oldString": "middle\n",
		"newString": "",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("empty replacement exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	if stdout != wantStdout {
		t.Errorf("empty replacement stdout = %q, want %q", stdout, wantStdout)
	}
	editAssertContent(t, target, "top\nbottom\n")
	editAssertMode(t, target, 0o600)
}

func TestEditReplaceAllReportsOccurrenceCount(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	editFormattersConfig(t, editEmptyFormattersConfig)
	cwd := t.TempDir()
	binDir := t.TempDir()
	target := filepath.Join(cwd, "ex", "all.txt")
	editSeedFile(t, target, "red red red\n", 0o600)

	code, stdout, stderr := runEdit([]string{editJSONPayload(t, map[string]any{
		"file":       "ex/all.txt",
		"oldString":  "red",
		"newString":  "blue",
		"replaceAll": true,
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	const wantStdout = "edited ex/all.txt (3 replacements)\n"
	if stdout != wantStdout {
		t.Errorf("stdout = %q, want %q", stdout, wantStdout)
	}
	editAssertContent(t, target, "blue blue blue\n")

	code, stdout, stderr = runEdit([]string{editJSONPayload(t, map[string]any{
		"file":       "ex/all.txt",
		"oldString":  "blue blue",
		"newString":  "green",
		"replaceAll": true,
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("single-match replaceAll exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	const wantSingleStdout = "edited ex/all.txt (1 replacement)\n"
	if stdout != wantSingleStdout {
		t.Errorf("single-match replaceAll stdout = %q, want %q", stdout, wantSingleStdout)
	}
	editAssertContent(t, target, "green blue\n")
}

func TestEditRejectsInvalidAndMissingTargets(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	editFormattersConfig(t, editEmptyFormattersConfig)
	cwd := t.TempDir()
	binDir := t.TempDir()
	checkPath := filepath.Join(cwd, "ex", "check.txt")
	editSeedFile(t, checkPath, "zzz body\n", 0o640)

	for _, tc := range []struct {
		name       string
		payload    map[string]any
		wantStderr string
	}{
		{
			name: "empty oldString",
			payload: map[string]any{
				"file":      "ex/check.txt",
				"oldString": "",
				"newString": "x",
			},
			wantStderr: "edit: oldString must not be empty\n",
		},
		{
			name: "equal strings",
			payload: map[string]any{
				"file":      "ex/check.txt",
				"oldString": "zzz",
				"newString": "zzz",
			},
			wantStderr: "edit: oldString and newString must differ\n",
		},
		{
			name: "not found",
			payload: map[string]any{
				"file":      "ex/check.txt",
				"oldString": "absent",
				"newString": "x",
			},
			wantStderr: "edit: oldString not found in ex/check.txt\n",
		},
		{
			name: "multiple matches without replaceAll",
			payload: map[string]any{
				"file":      "ex/check.txt",
				"oldString": "z",
				"newString": "x",
			},
			wantStderr: "edit: oldString matches 3 times in ex/check.txt; set replaceAll=true to replace all occurrences\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runEdit([]string{editJSONPayload(t, tc.payload)}, cwd, binDir)
			if code != 2 {
				t.Fatalf("exit = %d, want 2 (stderr = %q)", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if stderr != tc.wantStderr {
				t.Errorf("stderr = %q, want %q", stderr, tc.wantStderr)
			}
			editAssertContent(t, checkPath, "zzz body\n")
			editAssertMode(t, checkPath, 0o640)
		})
	}

	missingPath := filepath.Join(cwd, "ex", "missing.txt")
	code, stdout, stderr := runEdit([]string{editJSONPayload(t, map[string]any{
		"file":      "ex/missing.txt",
		"oldString": "a",
		"newString": "b",
	})}, cwd, binDir)
	if code != 1 {
		t.Fatalf("missing file exit = %d, want 1 (stderr = %q)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("missing file stdout = %q, want empty", stdout)
	}
	if !strings.HasPrefix(stderr, "edit: ") {
		t.Errorf("missing file stderr = %q, want %q prefix", stderr, "edit: ")
	}
	editAssertNoFile(t, missingPath)

	for _, tc := range []struct {
		name string
		args []string
	}{
		{
			name: "invalid JSON",
			args: []string{"not-json"},
		},
		{
			name: "unknown field",
			args: []string{editJSONPayload(t, map[string]any{
				"file":      "ex/check.txt",
				"oldString": "zzz",
				"newString": "x",
				"extra":     true,
			})},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runEdit(tc.args, cwd, binDir)
			if code != 2 {
				t.Fatalf("exit = %d, want 2 (stderr = %q)", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.HasPrefix(stderr, "edit: ") {
				t.Errorf("stderr = %q, want %q prefix", stderr, "edit: ")
			}
		})
	}
	editAssertContent(t, checkPath, "zzz body\n")
	editAssertMode(t, checkPath, 0o640)
}

func TestEditRejectsMissingNewString(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	editFormattersConfig(t, editEmptyFormattersConfig)
	cwd := t.TempDir()
	binDir := t.TempDir()
	target := filepath.Join(cwd, "ex", "missing-new-string.txt")
	editSeedFile(t, target, "zzz body\n", 0o640)

	code, stdout, stderr := runEdit([]string{editJSONPayload(t, map[string]any{
		"file":      "ex/missing-new-string.txt",
		"oldString": "zzz",
	})}, cwd, binDir)
	if code != 2 {
		t.Fatalf("exit = %d, want 2 (stderr = %q)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if stderr != "edit: newString is required\n" {
		t.Errorf("stderr = %q, want %q", stderr, "edit: newString is required\n")
	}
	editAssertContent(t, target, "zzz body\n")
	editAssertMode(t, target, 0o640)
}

func TestEditRunsMatchedFormatter(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	editFormattersConfig(t, `timeout_seconds: 30
formatters:
  - name: exfmt
    match:
      - "*.txt"
    command:
      - exfmt
`)
	cwd := t.TempDir()
	binDir := t.TempDir()
	target := filepath.Join(cwd, "ex", "edit.txt")
	editSeedFile(t, target, "alpha beta gamma\n", 0o600)

	argsFile := filepath.Join(t.TempDir(), "args")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > '" + argsFile + "'\n" +
		"printf '%s' 'ex-formatted' > \"$1\"\n"
	editWriteExecutable(t, filepath.Join(binDir, "formatters", "bin", "exfmt"), script)

	code, stdout, stderr := runEdit([]string{editJSONPayload(t, map[string]any{
		"file":      "ex/edit.txt",
		"oldString": "beta",
		"newString": "BETA",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	const wantStdout = "edited ex/edit.txt (1 replacement), formatted with exfmt\n"
	if stdout != wantStdout {
		t.Errorf("stdout = %q, want %q", stdout, wantStdout)
	}

	argsData, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read recorded args: %v", err)
	}
	gotArgs := strings.Split(strings.TrimSuffix(string(argsData), "\n"), "\n")
	if len(gotArgs) == 0 || gotArgs[len(gotArgs)-1] != "ex/edit.txt" {
		t.Errorf("recorded args = %q, want last arg %q", gotArgs, "ex/edit.txt")
	}
	editAssertContent(t, target, "ex-formatted")
}

func TestEditFormatterFailurePreservesEditedFile(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	editFormattersConfig(t, `timeout_seconds: 30
formatters:
  - name: exfmt
    match:
      - "*.txt"
    command:
      - exfail
`)
	cwd := t.TempDir()
	binDir := t.TempDir()
	target := filepath.Join(cwd, "ex", "edit.txt")
	editSeedFile(t, target, "alpha beta gamma\n", 0o600)
	script := "#!/bin/sh\nprintf '%s\\n' 'ex-failure' >&2\nexit 2\n"
	editWriteExecutable(t, filepath.Join(binDir, "formatters", "bin", "exfail"), script)

	code, stdout, stderr := runEdit([]string{editJSONPayload(t, map[string]any{
		"file":      "ex/edit.txt",
		"oldString": "beta",
		"newString": "BETA",
	})}, cwd, binDir)
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (stderr = %q)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "edit: formatter exfmt failed: ex-failure") {
		t.Errorf("stderr = %q, want it to contain %q", stderr, "edit: formatter exfmt failed: ex-failure")
	}
	editAssertContent(t, target, "alpha BETA gamma\n")
}

func TestEditFormatterTimeoutPreservesEditedFile(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	editFormattersConfig(t, `timeout_seconds: 1
formatters:
  - name: exfmt
    match:
      - "*.txt"
    command:
      - exslow
`)
	cwd := t.TempDir()
	binDir := t.TempDir()
	target := filepath.Join(cwd, "ex", "edit.txt")
	editSeedFile(t, target, "alpha beta gamma\n", 0o600)
	editWriteExecutable(t, filepath.Join(binDir, "formatters", "bin", "exslow"), "#!/bin/sh\nsleep 30\n")

	code, stdout, stderr := runEdit([]string{editJSONPayload(t, map[string]any{
		"file":      "ex/edit.txt",
		"oldString": "beta",
		"newString": "BETA",
	})}, cwd, binDir)
	if code != 124 {
		t.Fatalf("exit = %d, want 124 (stderr = %q)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "edit: formatter exfmt timed out") {
		t.Errorf("stderr = %q, want it to contain %q", stderr, "edit: formatter exfmt timed out")
	}
	editAssertContent(t, target, "alpha BETA gamma\n")
}

func TestEditAcceptsUncleanAbsolutePath(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	editFormattersConfig(t, editEmptyFormattersConfig)
	cwd := t.TempDir()
	binDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, "ex-dir"), 0o755); err != nil {
		t.Fatalf("mkdir ex-dir: %v", err)
	}
	target := filepath.Join(cwd, "ex-file.txt")
	editSeedFile(t, target, "alpha beta\n", 0o600)
	uncleanTarget := cwd + "/ex-dir/../././ex-file.txt"

	code, _, stderr := runEdit([]string{editJSONPayload(t, map[string]any{
		"file":      uncleanTarget,
		"oldString": "beta",
		"newString": "BETA",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("unclean absolute path exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	editAssertContent(t, target, "alpha BETA\n")
	editAssertMode(t, target, 0o600)
	editAssertNoTempFiles(t, cwd)
}
