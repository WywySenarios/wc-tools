// Package cli provides the process entrypoint and error reporting shared by
// wc-tools commands.
package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/WywySenarios/wc-tools/shared/formatters"
)

// Exit codes shared by tools that edit or write files.
const (
	ExitFailure  = 1
	ExitUsage    = 2
	ExitTimedOut = 124
)

func Main(tool string, run func(args []string, stdin io.Reader, stdout, stderr io.Writer, cwd, binDir string) int) int {
	cwd, err := os.Getwd()
	if err != nil {
		return Fail(os.Stderr, tool, ExitFailure, err)
	}
	binDir := ""
	if exe, err := os.Executable(); err == nil {
		binDir = filepath.Dir(exe)
	}
	return run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, cwd, binDir)
}

// Fail reports a tool-prefixed error line to stderr and returns code.
func Fail(stderr io.Writer, tool string, code int, err error) int {
	fmt.Fprintf(stderr, "%s: %v\n", tool, err)
	return code
}

// ReportFormatFailure reports a formatter failure for the named tool and returns the matching exit code.
func ReportFormatFailure(stderr io.Writer, tool string, formatErr *formatters.FormatError) int {
	action := "failed"
	code := ExitFailure
	if formatErr.TimedOut {
		action = "timed out"
		code = ExitTimedOut
	}
	reason := strings.TrimSpace(formatErr.Stderr)
	if reason == "" {
		reason = formatErr.Err.Error()
	}
	fmt.Fprintf(stderr, "%s: formatter %s %s: %s\n", tool, formatErr.RuleName, action, reason)
	return code
}
