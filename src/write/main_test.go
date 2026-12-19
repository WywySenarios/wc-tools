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

const emptyFormattersConfig = "timeout_seconds: 30\nformatters: []\n"

func writeFormattersConfig(t *testing.T, body string) {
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

func jsonPayload(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	return string(data)
}

func runWrite(args []string, cwd, binDir string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(""), &stdout, &stderr, cwd, binDir)
	return code, stdout.String(), stderr.String()
}

func writeExecutable(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write executable %s: %v", path, err)
	}
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if got := string(data); got != want {
		t.Errorf("%s content = %q, want %q", path, got, want)
	}
}

func assertFileMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %#o, want %#o", path, got, want)
	}
}

func assertNoFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stat %s error = %v, want file to not exist", path, err)
	}
}

func assertNoTempFiles(t *testing.T, dir string) {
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

func TestWriteCreatesNewFilePreservesModeAndRequiresParent(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	writeFormattersConfig(t, emptyFormattersConfig)
	cwd := t.TempDir()
	binDir := t.TempDir()
	exDir := filepath.Join(cwd, "ex")
	if err := os.MkdirAll(exDir, 0o755); err != nil {
		t.Fatalf("mkdir ex dir: %v", err)
	}

	code, stdout, stderr := runWrite([]string{jsonPayload(t, map[string]any{
		"file":    "ex/new.txt",
		"content": "ex-body\n",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	const newStdout = "wrote ex/new.txt (8 bytes)\n"
	if stdout != newStdout {
		t.Errorf("stdout = %q, want %q", stdout, newStdout)
	}
	assertFileContent(t, filepath.Join(exDir, "new.txt"), "ex-body\n")
	assertFileMode(t, filepath.Join(exDir, "new.txt"), 0o644)
	assertNoTempFiles(t, exDir)

	modePath := filepath.Join(exDir, "mode.txt")
	if err := os.WriteFile(modePath, []byte("seed"), 0o600); err != nil {
		t.Fatalf("seed mode.txt: %v", err)
	}
	code, stdout, stderr = runWrite([]string{jsonPayload(t, map[string]any{
		"file":    "ex/mode.txt",
		"content": "ex-mode\n",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("overwrite exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	const modeStdout = "wrote ex/mode.txt (8 bytes)\n"
	if stdout != modeStdout {
		t.Errorf("overwrite stdout = %q, want %q", stdout, modeStdout)
	}
	assertFileContent(t, modePath, "ex-mode\n")
	assertFileMode(t, modePath, 0o600)
	assertNoTempFiles(t, exDir)

	missingParent := filepath.Join(cwd, "ex-missing")
	missingTarget := filepath.Join(missingParent, "new.txt")
	code, stdout, stderr = runWrite([]string{jsonPayload(t, map[string]any{
		"file":    "ex-missing/new.txt",
		"content": "ex-body\n",
	})}, cwd, binDir)
	if code != 1 {
		t.Fatalf("missing parent exit = %d, want 1 (stderr = %q)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("missing parent stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "write: ") {
		t.Errorf("missing parent stderr = %q, want %q prefix", stderr, "write: ")
	}
	assertNoFile(t, missingTarget)
	assertNoFile(t, missingParent)
	assertNoTempFiles(t, exDir)
}

func TestWriteRunsMatchedFormatterAndReportsRuleName(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	writeFormattersConfig(t, `timeout_seconds: 30
formatters:
  - name: exfmt
    match:
      - "*.go"
    command:
      - exfmt
      - "-w"
`)
	cwd := t.TempDir()
	binDir := t.TempDir()
	exDir := filepath.Join(cwd, "ex-dir")
	if err := os.MkdirAll(exDir, 0o755); err != nil {
		t.Fatalf("mkdir ex-dir: %v", err)
	}

	argsFile := filepath.Join(t.TempDir(), "args")
	pwdFile := filepath.Join(t.TempDir(), "pwd")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > '" + argsFile + "'\n" +
		"printf '%s\\n' \"$PWD\" > '" + pwdFile + "'\n" +
		"printf '%s' 'ex-formatted' > \"$2\"\n"
	writeExecutable(t, filepath.Join(binDir, "formatters", "bin", "exfmt"), script)

	code, stdout, stderr := runWrite([]string{jsonPayload(t, map[string]any{
		"file":    "ex-dir/ex.go",
		"content": "ex-raw",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	const wantStdout = "wrote ex-dir/ex.go (6 bytes), formatted with exfmt\n"
	if stdout != wantStdout {
		t.Errorf("stdout = %q, want %q", stdout, wantStdout)
	}

	argsData, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read recorded args: %v", err)
	}
	gotArgs := strings.Split(strings.TrimSuffix(string(argsData), "\n"), "\n")
	wantArgs := []string{"-w", "ex-dir/ex.go"}
	if len(gotArgs) != len(wantArgs) {
		t.Fatalf("recorded args = %q, want %q", gotArgs, wantArgs)
	}
	for i := range wantArgs {
		if gotArgs[i] != wantArgs[i] {
			t.Errorf("recorded args[%d] = %q, want %q", i, gotArgs[i], wantArgs[i])
		}
	}

	pwdData, err := os.ReadFile(pwdFile)
	if err != nil {
		t.Fatalf("read recorded pwd: %v", err)
	}
	if gotPWD := strings.TrimSpace(string(pwdData)); gotPWD != cwd {
		t.Errorf("formatter $PWD = %q, want project root %q", gotPWD, cwd)
	}
	assertFileContent(t, filepath.Join(exDir, "ex.go"), "ex-formatted")

	if err := os.Remove(argsFile); err != nil {
		t.Fatalf("remove recorded args: %v", err)
	}
	if err := os.Remove(pwdFile); err != nil {
		t.Fatalf("remove recorded pwd: %v", err)
	}

	code, stdout, stderr = runWrite([]string{jsonPayload(t, map[string]any{
		"file":    "notes.txt",
		"content": "notes-raw",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("unmatched exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	const notesStdout = "wrote notes.txt (9 bytes)\n"
	if stdout != notesStdout {
		t.Errorf("unmatched stdout = %q, want %q", stdout, notesStdout)
	}
	if strings.Contains(stdout, "formatted with") {
		t.Errorf("unmatched stdout = %q, want no formatter suffix", stdout)
	}
	assertFileContent(t, filepath.Join(cwd, "notes.txt"), "notes-raw")
	assertNoFile(t, argsFile)
	assertNoFile(t, pwdFile)
}

func TestWriteFormatterFailurePreservesFileAndReportsStderr(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	writeFormattersConfig(t, `timeout_seconds: 30
formatters:
  - name: ex-rule
    match:
      - "*.go"
    command:
      - exfail
`)
	cwd := t.TempDir()
	binDir := t.TempDir()
	exDir := filepath.Join(cwd, "ex-dir")
	if err := os.MkdirAll(exDir, 0o755); err != nil {
		t.Fatalf("mkdir ex-dir: %v", err)
	}
	script := "#!/bin/sh\nprintf '%s\\n' 'ex-failure' >&2\nexit 2\n"
	writeExecutable(t, filepath.Join(binDir, "formatters", "bin", "exfail"), script)

	code, stdout, stderr := runWrite([]string{jsonPayload(t, map[string]any{
		"file":    "ex-dir/fail.go",
		"content": "ex-raw",
	})}, cwd, binDir)
	if code != 1 {
		t.Fatalf("exit = %d, want 1 (stderr = %q)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "write: formatter ex-rule failed: ex-failure") {
		t.Errorf("stderr = %q, want it to contain %q", stderr, "write: formatter ex-rule failed: ex-failure")
	}
	assertFileContent(t, filepath.Join(exDir, "fail.go"), "ex-raw")
}

func TestWriteFormatterTimeoutExits124AndPreservesFile(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	writeFormattersConfig(t, `timeout_seconds: 1
formatters:
  - name: ex-rule
    match:
      - "*.go"
    command:
      - exslow
`)
	cwd := t.TempDir()
	binDir := t.TempDir()
	exDir := filepath.Join(cwd, "ex-dir")
	if err := os.MkdirAll(exDir, 0o755); err != nil {
		t.Fatalf("mkdir ex-dir: %v", err)
	}
	writeExecutable(t, filepath.Join(binDir, "formatters", "bin", "exslow"), "#!/bin/sh\nsleep 30\n")

	code, stdout, stderr := runWrite([]string{jsonPayload(t, map[string]any{
		"file":    "ex-dir/slow.go",
		"content": "ex-raw",
	})}, cwd, binDir)
	if code != 124 {
		t.Fatalf("exit = %d, want 124 (stderr = %q)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "write: formatter ex-rule timed out") {
		t.Errorf("stderr = %q, want it to contain %q", stderr, "write: formatter ex-rule timed out")
	}
	assertFileContent(t, filepath.Join(exDir, "slow.go"), "ex-raw")
}

func TestWriteRejectsInvalidArgs(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	writeFormattersConfig(t, emptyFormattersConfig)
	cwd := t.TempDir()
	binDir := t.TempDir()
	exDir := filepath.Join(cwd, "ex")
	if err := os.MkdirAll(exDir, 0o755); err != nil {
		t.Fatalf("mkdir ex dir: %v", err)
	}

	for _, tc := range []struct {
		name string
		args []string
	}{
		{
			name: "missing content",
			args: []string{jsonPayload(t, map[string]any{"file": "ex/no-content.txt"})},
		},
		{
			name: "unknown field",
			args: []string{jsonPayload(t, map[string]any{
				"file":    "ex/unknown.txt",
				"content": "x",
				"extra":   true,
			})},
		},
		{
			name: "non-JSON text",
			args: []string{"not-json"},
		},
		{
			name: "empty file",
			args: []string{jsonPayload(t, map[string]any{"file": "", "content": "x"})},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runWrite(tc.args, cwd, binDir)
			if code != 2 {
				t.Fatalf("exit = %d, want 2 (stderr = %q)", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, "write: ") {
				t.Errorf("stderr = %q, want %q prefix", stderr, "write: ")
			}
		})
	}
	assertNoFile(t, filepath.Join(exDir, "no-content.txt"))
	assertNoFile(t, filepath.Join(exDir, "unknown.txt"))
	exEntries, err := os.ReadDir(exDir)
	if err != nil {
		t.Fatalf("read ex dir: %v", err)
	}
	if len(exEntries) != 0 {
		t.Errorf("ex dir entries = %v, want none after invalid args", exEntries)
	}
	cwdEntries, err := os.ReadDir(cwd)
	if err != nil {
		t.Fatalf("read cwd: %v", err)
	}
	for _, entry := range cwdEntries {
		if entry.Name() != "ex" {
			t.Errorf("cwd entry %q created by invalid args", entry.Name())
		}
	}
}

func TestWriteAcceptsEmptyContent(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	writeFormattersConfig(t, emptyFormattersConfig)
	cwd := t.TempDir()
	binDir := t.TempDir()
	exDir := filepath.Join(cwd, "ex")
	if err := os.MkdirAll(exDir, 0o755); err != nil {
		t.Fatalf("mkdir ex dir: %v", err)
	}

	code, stdout, stderr := runWrite([]string{jsonPayload(t, map[string]any{
		"file":    "ex/empty.txt",
		"content": "",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("empty content exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	const emptyStdout = "wrote ex/empty.txt (0 bytes)\n"
	if stdout != emptyStdout {
		t.Errorf("empty content stdout = %q, want %q", stdout, emptyStdout)
	}
	assertFileContent(t, filepath.Join(exDir, "empty.txt"), "")
}

func TestWriteAcceptsUncheckedPaths(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	writeFormattersConfig(t, emptyFormattersConfig)
	cwd := t.TempDir()
	binDir := t.TempDir()

	absDir := t.TempDir()
	absTarget := filepath.Join(absDir, "abs.txt")
	code, _, stderr := runWrite([]string{jsonPayload(t, map[string]any{
		"file":    absTarget,
		"content": "abs-raw",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("absolute path exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	assertFileContent(t, absTarget, "abs-raw")

	base := t.TempDir()
	nested := filepath.Join(base, "project", "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir nested cwd: %v", err)
	}
	code, _, stderr = runWrite([]string{jsonPayload(t, map[string]any{
		"file":    "../outside.txt",
		"content": "outside-raw",
	})}, nested, binDir)
	if code != 0 {
		t.Fatalf("parent-escaping path exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	assertFileContent(t, filepath.Join(base, "project", "outside.txt"), "outside-raw")
}

func TestWriteAcceptsUncleanAbsolutePath(t *testing.T) {
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	writeFormattersConfig(t, emptyFormattersConfig)
	cwd := t.TempDir()
	binDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, "ex-dir"), 0o755); err != nil {
		t.Fatalf("mkdir ex-dir: %v", err)
	}
	target := cwd + "/ex-dir/../././ex-file.txt"

	code, _, stderr := runWrite([]string{jsonPayload(t, map[string]any{
		"file":    target,
		"content": "ex-unclean",
	})}, cwd, binDir)
	if code != 0 {
		t.Fatalf("unclean absolute path exit = %d, want 0 (stderr = %q)", code, stderr)
	}
	assertFileContent(t, filepath.Join(cwd, "ex-file.txt"), "ex-unclean")
	assertNoTempFiles(t, cwd)
}
