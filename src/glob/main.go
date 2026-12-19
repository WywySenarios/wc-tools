// Print workspace files matching a glob pattern, newest first, skipping gitignored paths.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/WywySenarios/wc-tools/shared"
	"github.com/WywySenarios/wc-tools/shared/cli"
	"github.com/WywySenarios/wc-tools/shared/gitignore"
	"github.com/WywySenarios/wc-tools/shared/glob"
)

const (
	toolName      = "glob"
	defaultMax    = 100
	maxResultsCap = 1000
)

type input struct {
	Pattern    string `json:"pattern"`
	Path       string `json:"path"`
	MaxResults *int   `json:"max_results"`
}

func main() {
	os.Exit(cli.Main(toolName, run))
}

type candidate struct {
	rel     string
	modTime time.Time
}

type search struct {
	pattern    *regexp.Regexp
	maxResults int
	root       string
	cwd        string
	stdout     io.Writer
	stderr     io.Writer
	matches    []candidate
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, cwd string) int {
	var in input
	if err := shared.ReadArgs(args, stdin, &in); err != nil {
		return cli.Fail(stderr, toolName, cli.ExitUsage, err)
	}
	if in.Pattern == "" {
		return cli.Fail(stderr, toolName, cli.ExitUsage, errors.New("pattern is required"))
	}
	re, err := glob.Compile(in.Pattern)
	if err != nil {
		return cli.Fail(stderr, toolName, cli.ExitUsage, fmt.Errorf("invalid pattern: %w", err))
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

	info, err := os.Stat(target)
	if err != nil {
		return cli.Fail(stderr, toolName, cli.ExitFailure, err)
	}
	if !info.IsDir() {
		return cli.Fail(stderr, toolName, cli.ExitFailure, fmt.Errorf("%s is not a directory", in.Path))
	}

	s := &search{
		pattern:    re,
		maxResults: maxResults,
		root:       target,
		cwd:        cwd,
		stdout:     stdout,
		stderr:     stderr,
	}
	s.walk(target, s.initialChain(target))

	sort.Slice(s.matches, func(i, j int) bool {
		if !s.matches[i].modTime.Equal(s.matches[j].modTime) {
			return s.matches[i].modTime.After(s.matches[j].modTime)
		}
		return s.matches[i].rel < s.matches[j].rel
	})
	truncated := len(s.matches) > s.maxResults
	if truncated {
		s.matches = s.matches[:s.maxResults]
	}
	for _, m := range s.matches {
		fmt.Fprintln(s.stdout, m.rel)
	}
	if truncated {
		fmt.Fprintf(s.stderr, "%s: truncated at %d matching files\n", toolName, s.maxResults)
	}
	if len(s.matches) > 0 {
		return 0
	}
	return cli.ExitFailure
}

// initialChain loads .git/info/exclude and the .gitignore files from cwd down to
// root, including root's own .gitignore.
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
		s.offer(entryPath, info.ModTime())
	}
}

func (s *search) offer(filePath string, modTime time.Time) {
	relRoot, err := filepath.Rel(s.root, filePath)
	if err != nil {
		return
	}
	if !s.pattern.MatchString(filepath.ToSlash(relRoot)) {
		return
	}
	rel, err := filepath.Rel(s.cwd, filePath)
	if err != nil {
		rel = filePath
	}
	s.matches = append(s.matches, candidate{rel: filepath.ToSlash(rel), modTime: modTime})
}
