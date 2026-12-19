// Package glob compiles slash-separated glob patterns into anchored regexps.
package glob

import (
	"fmt"
	"regexp"
	"strings"
)

// Compile compiles pattern into an anchored regular expression matched against
// slash-separated relative paths. It supports *, ?, character classes,
// backslash escapes, and ** as a whole path segment matching zero or more
// segments. A malformed character class is an error.
func Compile(pattern string) (*regexp.Regexp, error) {
	return compile(pattern, true)
}

// CompileLenient is Compile, except a malformed character class is treated as
// a literal '['. Ignore-file rules use this to match git's permissive parsing.
func CompileLenient(pattern string) (*regexp.Regexp, error) {
	return compile(pattern, false)
}

func compile(pattern string, strict bool) (*regexp.Regexp, error) {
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
				if strict {
					return nil, fmt.Errorf("unterminated character class at %d", i)
				}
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
