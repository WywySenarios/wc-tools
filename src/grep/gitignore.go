package main

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// rule is one compiled line from a .gitignore or .git/info/exclude file.
type rule struct {
	re       *regexp.Regexp
	anchored bool
	dirOnly  bool
	negated  bool
}

// matches reports whether rel (slash-separated, relative to the rule's
// directory) is matched by r.
func (r rule) matches(rel string, isDir bool) bool {
	if r.dirOnly && !isDir {
		return false
	}
	target := rel
	if !r.anchored {
		target = path.Base(rel)
	}
	return r.re.MatchString(target)
}

// ruleSet is the set of rules from one ignore file, applied relative to dir.
type ruleSet struct {
	dir   string
	rules []rule
}

// loadRuleSet reads the ignore file named name inside dir. A missing file is
// reported as ok=false with no error.
func loadRuleSet(dir, name string) (ruleSet, bool, error) {
	filePath := filepath.Join(dir, name)
	file, err := os.Open(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return ruleSet{}, false, nil
		}
		return ruleSet{}, false, err
	}
	defer file.Close()

	set := ruleSet{dir: dir}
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
		return ruleSet{}, false, err
	}
	if len(set.rules) == 0 {
		return ruleSet{}, false, nil
	}
	return set, true, nil
}

func parseIgnoreLine(raw string) (rule, bool) {
	line := trimTrailingUnescapedSpaces(strings.TrimSuffix(raw, "\r"))
	if line == "" || strings.HasPrefix(line, "#") {
		return rule{}, false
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
		return rule{}, false
	}

	re, err := compileGlob(line)
	if err != nil {
		return rule{}, false
	}
	return rule{re: re, anchored: anchored, dirOnly: dirOnly, negated: negated}, true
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

// compileGlob translates a gitignore pattern to an anchored regexp. It
// supports *, ?, character classes, backslash escapes, and ** path segments.
func compileGlob(pattern string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(pattern); {
		switch c := pattern[i]; c {
		case '*':
			j := i
			for j < len(pattern) && pattern[j] == '*' {
				j++
			}
			segmentStart := i == 0 || pattern[i-1] == '/'
			if j-i >= 2 && segmentStart && (j == len(pattern) || pattern[j] == '/') {
				if j == len(pattern) {
					b.WriteString(".*")
					i = j
				} else {
					b.WriteString("(?:.*/)?")
					i = j + 1
				}
				continue
			}
			b.WriteString("[^/]*")
			i = j
		case '?':
			b.WriteString("[^/]")
			i++
		case '[':
			class, next := parseCharClass(pattern, i)
			if next < 0 {
				b.WriteString(`\[`)
				i++
				continue
			}
			b.WriteString(class)
			i = next
		case '\\':
			if i+1 < len(pattern) {
				b.WriteString(regexp.QuoteMeta(string(pattern[i+1])))
				i += 2
			} else {
				b.WriteString(`\\`)
				i++
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
			i++
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}

func parseCharClass(pattern string, start int) (string, int) {
	j := start + 1
	if j < len(pattern) && (pattern[j] == '!' || pattern[j] == '^') {
		j++
	}
	if j < len(pattern) && pattern[j] == ']' {
		j++
	}
	scan := j
	for scan < len(pattern) && pattern[scan] != ']' {
		scan++
	}
	if scan >= len(pattern) {
		return "", -1
	}
	class := pattern[start+1 : scan]
	if strings.HasPrefix(class, "!") {
		class = "^" + class[1:]
	}
	class = strings.ReplaceAll(class, `\`, `\\`)
	return "[" + class + "]", scan + 1
}

// ignored reports whether entryPath is ignored by any rule set in chain.
// Deeper rule sets and later lines take precedence.
func ignored(chain []ruleSet, entryPath string, isDir bool) bool {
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
