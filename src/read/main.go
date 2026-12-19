// Read a file within the project workspace, optionally paged by line and byte limits.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/WywySenarios/wc-tools/shared"
	"github.com/WywySenarios/wc-tools/shared/cli"
)

const toolName = "read"

type input struct {
	File     string `json:"file"`
	Offset   *int   `json:"offset"`
	MaxLines *int   `json:"max_lines"`
	MaxBytes *int   `json:"max_bytes"`
}

func main() {
	os.Exit(cli.Main(toolName, run))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, cwd, _ string) int {
	var in input
	if err := shared.ReadArgs(args, stdin, &in); err != nil {
		return cli.Fail(stderr, toolName, cli.ExitUsage, err)
	}

	if in.File == "" {
		return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("file is required"))
	}

	offset := 1
	if in.Offset != nil {
		if *in.Offset < 1 {
			return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("offset must be at least 1"))
		}
		offset = *in.Offset
	}
	if in.MaxLines != nil && *in.MaxLines < 1 {
		return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("max_lines must be at least 1"))
	}
	if in.MaxBytes != nil && *in.MaxBytes < 1 {
		return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("max_bytes must be at least 1"))
	}

	target := in.File
	if !filepath.IsAbs(target) {
		target = filepath.Join(cwd, target)
	}

	if err := readPaged(target, stdout, offset, in.MaxLines, in.MaxBytes); err != nil {
		return cli.Fail(stderr, toolName, cli.ExitFailure, err)
	}
	return 0
}

// readPaged copies lines [offset, offset+maxLines) from path to out, then caps
// the total output at maxBytes bytes. Nil limits are unbounded.
func readPaged(path string, out io.Writer, offset int, maxLines, maxBytes *int) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	for line := 1; line < offset; line++ {
		if _, err := reader.ReadBytes('\n'); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("read %s: %w", path, err)
		}
	}

	remaining := -1
	if maxBytes != nil {
		remaining = *maxBytes
	}

	for lines := 0; maxLines == nil || lines < *maxLines; lines++ {
		chunk, readErr := reader.ReadBytes('\n')
		if len(chunk) > 0 {
			if maxBytes != nil {
				if remaining <= 0 {
					break
				}
				if len(chunk) > remaining {
					chunk = chunk[:remaining]
				}
			}
			if _, err := out.Write(chunk); err != nil {
				return fmt.Errorf("write output: %w", err)
			}
			if maxBytes != nil {
				remaining -= len(chunk)
				if remaining == 0 {
					break
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return fmt.Errorf("read %s: %w", path, readErr)
		}
	}
	return nil
}
