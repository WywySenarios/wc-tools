package formatters

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	TimeoutSeconds int    `yaml:"timeout_seconds"`
	Formatters     []Rule `yaml:"formatters"`
}

type Rule struct {
	Name    string   `yaml:"name"`
	Match   []string `yaml:"match"`
	Command []string `yaml:"command"`
}

// FormatError describes a formatter invocation that failed. TimedOut
// distinguishes an exceeded deadline from a non-zero exit or start failure.
type FormatError struct {
	RuleName string
	Stderr   string
	TimedOut bool
	Err      error
}

func (e *FormatError) Error() string {
	action := "failed"
	if e.TimedOut {
		action = "timed out"
	}
	reason := fmt.Sprintf("formatter %q %s: %v", e.RuleName, action, e.Err)
	if stderr := strings.TrimSpace(e.Stderr); stderr != "" {
		reason += ": " + stderr
	}
	return reason
}

func (e *FormatError) Unwrap() error {
	return e.Err
}

func ConfigPath() string {
	return filepath.Join(os.Getenv("WC_CONFIG_DIR"), "formatters", "config.yaml")
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) RuleFor(base string) (*Rule, error) {
	for i := range c.Formatters {
		rule := &c.Formatters[i]
		for _, glob := range rule.Match {
			matched, err := path.Match(glob, base)
			if err != nil {
				return nil, err
			}
			if matched {
				return rule, nil
			}
		}
	}
	return nil, nil
}

func (c *Config) Format(ctx context.Context, cwd, relPath, binDir string) (*Rule, error) {
	rule, err := c.RuleFor(filepath.Base(relPath))
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return nil, nil
	}

	stagedBinDir := filepath.Join(binDir, "formatters", "bin")
	resolved := resolveCommand(rule.Command[0], stagedBinDir)

	runCtx, cancel := context.WithTimeout(ctx, time.Duration(c.TimeoutSeconds)*time.Second)
	defer cancel()

	args := append(append([]string{}, rule.Command[1:]...), relPath)
	cmd := exec.CommandContext(runCtx, resolved, args...)
	cmd.Dir = cwd
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = io.Discard
	cmd.Env = envWithPathPrefix(stagedBinDir)
	cmd.WaitDelay = time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}

	runErr := cmd.Run()
	if runErr == nil {
		return rule, nil
	}
	timedOut := errors.Is(runCtx.Err(), context.DeadlineExceeded)
	if timedOut {
		runErr = context.DeadlineExceeded
	}
	return nil, &FormatError{
		RuleName: rule.Name,
		Stderr:   stderr.String(),
		TimedOut: timedOut,
		Err:      runErr,
	}
}

func resolveCommand(command, stagedBinDir string) string {
	if strings.Contains(command, "/") {
		return command
	}
	return filepath.Join(stagedBinDir, command)
}

func envWithPathPrefix(stagedBinDir string) []string {
	env := os.Environ()
	const prefix = "PATH="
	for i, entry := range env {
		if value, ok := strings.CutPrefix(entry, prefix); ok {
			env[i] = prefix + stagedBinDir + string(os.PathListSeparator) + value
			return env
		}
	}
	return append(env, prefix+stagedBinDir)
}
