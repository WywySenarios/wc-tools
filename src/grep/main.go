// Search workspace files with a Go regexp, skipping gitignored paths.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/WywySenarios/wc-tools/shared"
	"github.com/WywySenarios/wc-tools/shared/cli"
	"github.com/WywySenarios/wc-tools/shared/gitignore"
)

const (
	toolName      = "grep"
	defaultMax    = 100
	maxResultsCap = 1000
	maxLinePrint  = 4096
	binaryPeek    = 8 << 10
)

type input struct {
	Pattern    string `json:"pattern"`
	Path       string `json:"path"`
	Glob       string `json:"glob"`
	MaxResults *int   `json:"max_results"`
}

func main() {
	os.Exit(cli.Main(toolName, run))
}

type search struct {
	pattern    *regexp.Regexp
	glob       string
	maxResults int
	cwd        string
	stdout     io.Writer
	stderr     io.Writer
	matches    int
	truncated  bool
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, cwd string) int {
	var in input
	if err := shared.ReadArgs(args, stdin, &in); err != nil {
		return cli.Fail(stderr, toolName, cli.ExitUsage, err)
	}
	if in.Pattern == "" {
		return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("pattern is required"))
	}
	re, err := regexp.Compile(in.Pattern)
	if err != nil {
		return cli.Fail(stderr, toolName, cli.ExitUsage, fmt.Errorf("invalid pattern: %w", err))
	}
	if in.Glob != "" {
		if _, err := path.Match(in.Glob, ""); err != nil {
			return cli.Fail(stderr, toolName, cli.ExitUsage, fmt.Errorf("invalid glob: %w", err))
		}
	}
	maxResults := defaultMax
	if in.MaxResults != nil {
		if *in.MaxResults < 1 || *in.MaxResults > maxResultsCap {
			return cli.Fail(stderr, toolName, cli.ExitUsage, fmt.Errorf("max_results must be between 1 and %d", maxResultsCap))
		}
		maxResults = *in.MaxResults
	}

	target := in.Path
	if target == "" {
		target = "."
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(cwd, target)
	}

	s := &search{
		pattern:    re,
		glob:       in.Glob,
		maxResults: maxResults,
		cwd:        cwd,
		stdout:     stdout,
		stderr:     stderr,
	}

	info, err := os.Stat(target)
	if err != nil {
		return cli.Fail(stderr, toolName, cli.ExitFailure, err)
	}
	switch {
	case info.IsDir():
		s.walk(target, s.initialChain(target))
	case info.Mode().IsRegular():
		s.searchFile(target)
	default:
		return cli.Fail(stderr, toolName, cli.ExitFailure, fmt.Errorf("%s is not a regular file or directory", in.Path))
	}

	if s.truncated {
		fmt.Fprintf(stderr, "%s: truncated at %d matching lines\n", toolName, s.maxResults)
	}
	if s.matches > 0 {
		return 0
	}
	return cli.ExitFailure
}

// initialChain loads .git/info/exclude and the .gitignore files from cwd down to root, including root's own .gitignore.
func (s *search) initialChain(root string) []gitignore.RuleSet {
	chain := make([]gitignore.RuleSet, 0, 2)
	rel, err := filepath.Rel(s.cwd, root)
	underCwd := err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	if !underCwd {
		s.appendRuleSet(&chain, root, ".gitignore")
		return chain
	}

	s.appendRuleSet(&chain, s.cwd, filepath.Join(".git", "info", "exclude"))
	dirs := []string{s.cwd}
	if rel != "." {
		cur := s.cwd
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			cur = filepath.Join(cur, part)
			dirs = append(dirs, cur)
		}
	}
	for _, dir := range dirs {
		s.appendRuleSet(&chain, dir, ".gitignore")
	}
	return chain
}

func (s *search) appendRuleSet(chain *[]gitignore.RuleSet, dir, name string) {
	set, ok, err := gitignore.LoadRuleSet(dir, name)
	if err != nil {
		fmt.Fprintf(s.stderr, "%s: skipping %s: %v\n", toolName, filepath.Join(dir, name), err)
		return
	}
	if ok {
		*chain = append(*chain, set)
	}
}

func (s *search) walk(dir string, chain []gitignore.RuleSet) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(s.stderr, "%s: skipping %s: %v\n", toolName, dir, err)
		return
	}
	for _, entry := range entries {
		if s.truncated {
			return
		}
		name := entry.Name()
		if name == ".git" {
			continue
		}
		entryPath := filepath.Join(dir, name)
		info, err := entry.Info()
		if err != nil {
			fmt.Fprintf(s.stderr, "%s: skipping %s: %v\n", toolName, entryPath, err)
			continue
		}
		isDir := info.IsDir()
		if !isDir && !info.Mode().IsRegular() {
			continue
		}
		if gitignore.Ignored(chain, entryPath, isDir) {
			continue
		}
		if isDir {
			childChain := chain
			if set, ok, err := gitignore.LoadRuleSet(entryPath, ".gitignore"); err != nil {
				fmt.Fprintf(s.stderr, "%s: skipping %s: %v\n", toolName, filepath.Join(entryPath, ".gitignore"), err)
			} else if ok {
				childChain = append(append([]gitignore.RuleSet(nil), chain...), set)
			}
			s.walk(entryPath, childChain)
			continue
		}
		s.searchFile(entryPath)
	}
}

func (s *search) searchFile(filePath string) {
	rel, err := filepath.Rel(s.cwd, filePath)
	if err != nil {
		rel = filePath
	}
	rel = filepath.ToSlash(rel)
	if s.glob != "" {
		matched, err := path.Match(s.glob, path.Base(rel))
		if err != nil || !matched {
			return
		}
	}

	file, err := os.Open(filePath)
	if err != nil {
		fmt.Fprintf(s.stderr, "%s: skipping %s: %v\n", toolName, rel, err)
		return
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 64<<10)
	peek, _ := reader.Peek(binaryPeek)
	if bytes.IndexByte(peek, 0) >= 0 {
		return
	}

	for lineNo := 1; ; lineNo++ {
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")
			if s.pattern.MatchString(line) {
				if s.matches >= s.maxResults {
					s.truncated = true
					return
				}
				display := line
				if len(display) > maxLinePrint {
					display = display[:maxLinePrint]
				}
				fmt.Fprintf(s.stdout, "%s:%d:%s\n", rel, lineNo, display)
				s.matches++
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				fmt.Fprintf(s.stderr, "%s: skipping %s: %v\n", toolName, rel, readErr)
			}
			return
		}
	}
}
