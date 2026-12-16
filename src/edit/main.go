// Edit a file in place within the project workspace.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/WywySenarios/wc-tools/shared"
	"github.com/WywySenarios/wc-tools/shared/cli"
	"github.com/WywySenarios/wc-tools/shared/formatters"
)

const toolName = "edit"

type input struct {
	File       string  `json:"file"`
	OldString  string  `json:"oldString"`
	NewString  *string `json:"newString"`
	ReplaceAll bool    `json:"replaceAll"`
}

func main() {
	os.Exit(cli.Main(toolName, run))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, cwd, binDir string) int {
	var in input
	if err := shared.ReadArgs(args, stdin, &in); err != nil {
		return cli.Fail(stderr, toolName, cli.ExitUsage, err)
	}

	if in.File == "" {
		return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("file is required"))
	}
	if in.OldString == "" {
		return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("oldString must not be empty"))
	}
	if in.NewString == nil {
		return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("newString is required"))
	}
	newString := *in.NewString
	if in.OldString == newString {
		return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("oldString and newString must differ"))
	}

	target := in.File
	if !filepath.IsAbs(target) {
		target = filepath.Join(cwd, target)
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return cli.Fail(stderr, toolName, cli.ExitFailure, err)
	}
	content := string(data)

	matches := strings.Count(content, in.OldString)
	if matches == 0 {
		return cli.Fail(stderr, toolName, cli.ExitUsage, fmt.Errorf("oldString not found in %s", in.File))
	}
	if matches > 1 && !in.ReplaceAll {
		return cli.Fail(stderr, toolName, cli.ExitUsage, fmt.Errorf("oldString matches %d times in %s; set replaceAll=true to replace all occurrences", matches, in.File))
	}

	var updated string
	if in.ReplaceAll {
		updated = strings.ReplaceAll(content, in.OldString, newString)
	} else {
		updated = strings.Replace(content, in.OldString, newString, 1)
	}

	if err := shared.WriteFileAtomic(target, []byte(updated)); err != nil {
		return cli.Fail(stderr, toolName, cli.ExitFailure, err)
	}

	cfg, err := formatters.LoadConfig(formatters.ConfigPath())
	if err != nil {
		return cli.Fail(stderr, toolName, cli.ExitFailure, err)
	}

	rule, err := cfg.Format(context.Background(), cwd, in.File, binDir)
	if err != nil {
		var formatErr *formatters.FormatError
		if errors.As(err, &formatErr) {
			return cli.ReportFormatFailure(stderr, toolName, formatErr)
		}
		return cli.Fail(stderr, toolName, cli.ExitFailure, err)
	}

	summary := fmt.Sprintf("edited %s (%d %s)", in.File, matches, replacementNoun(matches))
	if rule != nil {
		summary += fmt.Sprintf(", formatted with %s", rule.Name)
	}
	fmt.Fprintln(stdout, summary)
	return 0
}

func replacementNoun(matches int) string {
	if matches == 1 {
		return "replacement"
	}
	return "replacements"
}
