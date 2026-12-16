// Write a file atomically within the project workspace.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/WywySenarios/wc-tools/shared"
	"github.com/WywySenarios/wc-tools/shared/cli"
	"github.com/WywySenarios/wc-tools/shared/formatters"
)

const toolName = "write"

type input struct {
	File    string  `json:"file"`
	Content *string `json:"content"`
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
	if in.Content == nil {
		return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("content is required"))
	}

	target := in.File
	if !filepath.IsAbs(target) {
		target = filepath.Join(cwd, target)
	}

	if err := shared.WriteFileAtomic(target, []byte(*in.Content)); err != nil {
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

	summary := fmt.Sprintf("wrote %s (%d bytes)", in.File, len(*in.Content))
	if rule != nil {
		summary += fmt.Sprintf(", formatted with %s", rule.Name)
	}
	fmt.Fprintln(stdout, summary)
	return 0
}
