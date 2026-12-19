// Package gitignore evaluates .gitignore and .git/info/exclude rules for a
// directory chain.
package gitignore

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/WywySenarios/wc-tools/shared/glob"
)

// Rule is one compiled line from a .gitignore or .git/info/exclude file.
type Rule struct {
	re       *regexp.Regexp
	anchored bool
	dirOnly  bool
	negated  bool
}

// matches reports whether rel (slash-separated, relative to the rule's
// directory) is matched by r.
func (r Rule) matches(rel string, isDir bool) bool {
	if r.dirOnly && !isDir {
		return false
	}
	target := rel
	if !r.anchored {
		target = path.Base(rel)
	}
	return r.re.MatchString(target)
}

// RuleSet is the set of rules from one ignore file, applied relative to its
// directory.
type RuleSet struct {
	dir   string
	rules []Rule
}

// LoadRuleSet reads the ignore file named name inside dir. A missing file is
// reported as ok=false with no error.
func LoadRuleSet(dir, name string) (RuleSet, bool, error) {
	filePath := filepath.Join(dir, name)
	file, err := os.Open(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return RuleSet{}, false, nil
		}
		return RuleSet{}, false, err
	}
	defer file.Close()

	set := RuleSet{dir: dir}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 4096), 1<<20)
	for scanner.Scan() {
		r, ok := parseIgnoreLine(scanner.Text())
		if !ok {
			continue
		}
		set.rules = append(set.rules, r)
	}
	if err := scanner.Err(); err != nil {
		return RuleSet{}, false, err
	}
	if len(set.rules) == 0 {
		return RuleSet{}, false, nil
	}
	return set, true, nil
}

func parseIgnoreLine(raw string) (Rule, bool) {
	line := trimTrailingUnescapedSpaces(strings.TrimSuffix(raw, "\r"))
	if line == "" || strings.HasPrefix(line, "#") {
		return Rule{}, false
	}

	negated := false
	if strings.HasPrefix(line, "!") {
		negated = true
		line = line[1:]
	}

	dirOnly := strings.HasSuffix(line, "/")
	if dirOnly {
		line = strings.TrimSuffix(line, "/")
	}

	anchored := false
	if strings.HasPrefix(line, "/") {
		anchored = true
		line = line[1:]
	} else if strings.Contains(line, "/") {
		anchored = true
	}

	if line == "" {
		return Rule{}, false
	}

	re, err := glob.CompileLenient(line)
	if err != nil {
		return Rule{}, false
	}
	return Rule{re: re, anchored: anchored, dirOnly: dirOnly, negated: negated}, true
}

// trimTrailingUnescapedSpaces implements gitignore's rule that unescaped
// trailing spaces are ignored while backslash-escaped spaces are retained.
func trimTrailingUnescapedSpaces(line string) string {
	end := len(line)
	for end > 0 && line[end-1] == ' ' {
		backslashes := 0
		for i := end - 2; i >= 0 && line[i] == '\\'; i-- {
			backslashes++
		}
		if backslashes%2 == 1 {
			break
		}
		end--
	}
	return line[:end]
}

// Ignored reports whether entryPath is ignored by any rule set in chain.
// Deeper rule sets and later lines take precedence.
func Ignored(chain []RuleSet, entryPath string, isDir bool) bool {
	for i := len(chain) - 1; i >= 0; i-- {
		set := chain[i]
		rel, err := filepath.Rel(set.dir, entryPath)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		rel = filepath.ToSlash(rel)
		for j := len(set.rules) - 1; j >= 0; j-- {
			r := set.rules[j]
			if r.matches(rel, isDir) {
				return !r.negated
			}
		}
	}
	return false
}
