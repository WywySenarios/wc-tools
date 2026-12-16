package formatters

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func writeScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write script %s: %v", path, err)
	}
}

func TestFormatterConfigFirstGlobWins(t *testing.T) {
	path := writeConfig(t, `timeout_seconds: 30
formatters:
  - name: first
    match:
      - "*.go"
      - "*.tmpl"
    command:
      - fmt-first
  - name: second
    match:
      - "*"
    command:
      - fmt-second
`)

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if cfg.TimeoutSeconds != 30 {
		t.Fatalf("TimeoutSeconds = %d, want 30", cfg.TimeoutSeconds)
	}

	for _, tc := range []struct {
		base string
		want string
	}{
		{"main.go", "first"},
		{"page.tmpl", "first"},
		{"notes.txt", "second"},
	} {
		rule, err := cfg.RuleFor(tc.base)
		if err != nil {
			t.Fatalf("RuleFor(%q) error = %v", tc.base, err)
		}
		if rule == nil {
			t.Fatalf("RuleFor(%q) = nil, want rule %q", tc.base, tc.want)
		}
		if rule.Name != tc.want {
			t.Errorf("RuleFor(%q).Name = %q, want %q", tc.base, rule.Name, tc.want)
		}
	}
}

func TestFormatterConfigEmptyFormattersReturnsNilRule(t *testing.T) {
	path := writeConfig(t, "timeout_seconds: 30\nformatters: []\n")

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	rule, err := cfg.RuleFor("main.go")
	if err != nil {
		t.Fatalf("RuleFor() error = %v", err)
	}
	if rule != nil {
		t.Fatalf("RuleFor() = %+v, want nil", rule)
	}
}

func TestFormatterConfigMalformedGlobReturnsError(t *testing.T) {
	path := writeConfig(t, `timeout_seconds: 30
formatters:
  - name: bad
    match:
      - "["
    command:
      - fmt-bad
`)

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	rule, err := cfg.RuleFor("main.go")
	if err == nil {
		t.Fatalf("RuleFor() = %+v, err = nil, want malformed-pattern error", rule)
	}
}

func TestFormatterConfigOmittingTimeoutDecodesZero(t *testing.T) {
	path := writeConfig(t, `formatters: []
`)

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if cfg.TimeoutSeconds != 0 {
		t.Fatalf("TimeoutSeconds = %d, want 0", cfg.TimeoutSeconds)
	}
}

func TestFormatterConfigMalformedYAMLReturnsError(t *testing.T) {
	path := writeConfig(t, "formatters: [\n")

	if _, err := LoadConfig(path); err == nil {
		t.Fatal("LoadConfig() error = nil, want non-nil for malformed YAML")
	}
}

func TestFormatterConfigPathUsesWCConfigDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WC_CONFIG_DIR", dir)

	got := ConfigPath()
	want := filepath.Join(dir, "formatters", "config.yaml")
	if got != want {
		t.Fatalf("ConfigPath() = %q, want %q", got, want)
	}
}

func TestFormatterFormatRunsStagedCommandInProjectRoot(t *testing.T) {
	binDir := t.TempDir()
	outDir := t.TempDir()
	argsFile := filepath.Join(outDir, "args")
	pwdFile := filepath.Join(outDir, "pwd")
	pathFile := filepath.Join(outDir, "path")

	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > '" + argsFile + "'\n" +
		"printf '%s\\n' \"$PWD\" > '" + pwdFile + "'\n" +
		"printf '%s\\n' \"$PATH\" > '" + pathFile + "'\n" +
		"exit 0\n"
	fakefmt := filepath.Join(binDir, "formatters", "bin", "fakefmt")
	writeScript(t, fakefmt, script)

	parentPath := "/usr/bin:/bin"
	t.Setenv("PATH", parentPath)
	if strings.Contains(parentPath, filepath.Join(binDir, "formatters", "bin")) {
		t.Fatal("test setup: parent PATH contains staged formatter bin dir")
	}

	projectRoot := t.TempDir()
	relPath := "ex-dir/ex-file.go"
	cfg := Config{
		TimeoutSeconds: 30,
		Formatters: []Rule{{
			Name:    "fake",
			Match:   []string{"*.go"},
			Command: []string{"fakefmt", "ex-arg"},
		}},
	}

	rule, err := cfg.Format(context.Background(), projectRoot, relPath, binDir)
	if err != nil {
		t.Fatalf("Format() error = %v", err)
	}
	if rule == nil || rule.Name != "fake" {
		t.Fatalf("Format() rule = %+v, want named rule %q", rule, "fake")
	}

	recordedArgs := readLines(t, argsFile)
	wantArgs := []string{"ex-arg", relPath}
	if len(recordedArgs) != len(wantArgs) {
		t.Fatalf("recorded args = %q, want %q", recordedArgs, wantArgs)
	}
	for i := range wantArgs {
		if recordedArgs[i] != wantArgs[i] {
			t.Errorf("recorded args[%d] = %q, want %q", i, recordedArgs[i], wantArgs[i])
		}
	}

	recordedPWD := strings.TrimSpace(readAll(t, pwdFile))
	if recordedPWD != projectRoot {
		t.Errorf("$PWD = %q, want %q", recordedPWD, projectRoot)
	}

	recordedPath := strings.TrimSpace(readAll(t, pathFile))
	firstPath := strings.Split(recordedPath, string(os.PathListSeparator))[0]
	wantBin := filepath.Join(binDir, "formatters", "bin")
	if firstPath != wantBin {
		t.Errorf("first PATH element = %q, want %q", firstPath, wantBin)
	}
}

func TestFormatterFormatNonZeroExitReportsStderrWithoutTimeout(t *testing.T) {
	binDir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' 'ex-failure' >&2\nexit 2\n"
	writeScript(t, filepath.Join(binDir, "formatters", "bin", "fakefail"), script)
	t.Setenv("PATH", "/usr/bin:/bin")

	cfg := Config{
		TimeoutSeconds: 30,
		Formatters: []Rule{{
			Name:    "failing-rule",
			Match:   []string{"*.go"},
			Command: []string{"fakefail"},
		}},
	}

	_, err := cfg.Format(context.Background(), t.TempDir(), "file.go", binDir)
	if err == nil {
		t.Fatal("Format() error = nil, want non-zero exit error")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Format() error = %v, want non-timeout error", err)
	}
	if !strings.Contains(err.Error(), "ex-failure") {
		t.Errorf("Format() error = %q, want stderr %q in message", err.Error(), "ex-failure")
	}
	if !strings.Contains(err.Error(), "failing-rule") {
		t.Errorf("Format() error = %q, want rule name %q in message", err.Error(), "failing-rule")
	}
}

func TestFormatterFormatTimeoutReportsTimeoutAndKillsChild(t *testing.T) {
	binDir := t.TempDir()
	pidFile := filepath.Join(t.TempDir(), "pid")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$$\" > '" + pidFile + "'\n" +
		"sleep 30\n"
	writeScript(t, filepath.Join(binDir, "formatters", "bin", "fakeslow"), script)
	t.Setenv("PATH", "/usr/bin:/bin")

	cfg := Config{
		TimeoutSeconds: 1,
		Formatters: []Rule{{
			Name:    "slow-rule",
			Match:   []string{"*.go"},
			Command: []string{"fakeslow"},
		}},
	}

	start := time.Now()
	_, err := cfg.Format(context.Background(), t.TempDir(), "file.go", binDir)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("Format() error = nil, want timeout error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Format() error = %v, want timeout (context.DeadlineExceeded)", err)
	}
	if elapsed > 5*time.Second {
		t.Errorf("Format() took %v, want bounded timeout margin (< 5s)", elapsed)
	}
	if !strings.Contains(err.Error(), "slow-rule") {
		t.Errorf("Format() error = %q, want rule name %q in message", err.Error(), "slow-rule")
	}

	pidText := strings.TrimSpace(readAll(t, pidFile))
	pid, convErr := strconv.Atoi(pidText)
	if convErr != nil || pid <= 0 {
		t.Fatalf("pid file contents = %q, want positive pid: %v", pidText, convErr)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		killErr := syscall.Kill(pid, 0)
		if errors.Is(killErr, syscall.ESRCH) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("child pid %d is still alive after timeout (kill error: %v)", pid, killErr)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestFormatterFormatMissingExecutableReturnsNonTimeoutError(t *testing.T) {
	binDir := t.TempDir()
	t.Setenv("PATH", "/usr/bin:/bin")

	cfg := Config{
		TimeoutSeconds: 30,
		Formatters: []Rule{{
			Name:    "missing-rule",
			Match:   []string{"*.go"},
			Command: []string{"definitely-not-installed-formatter"},
		}},
	}

	_, err := cfg.Format(context.Background(), t.TempDir(), "file.go", binDir)
	if err == nil {
		t.Fatal("Format() error = nil, want missing executable error")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Format() error = %v, want non-timeout error", err)
	}
}

func readAll(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	content := readAll(t, path)
	content = strings.TrimSuffix(content, "\n")
	if content == "" {
		return nil
	}
	return strings.Split(content, "\n")
}
