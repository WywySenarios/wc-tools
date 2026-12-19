package gitignore

import "testing"

func ignoreSet(t *testing.T, dir string, lines ...string) RuleSet {
	t.Helper()
	rules := make([]Rule, 0, len(lines))
	for _, line := range lines {
		r, ok := parseIgnoreLine(line)
		if !ok {
			t.Fatalf("parseIgnoreLine(%q) not ok", line)
		}
		rules = append(rules, r)
	}
	return RuleSet{dir: dir, rules: rules}
}

func TestIgnoreRules(t *testing.T) {
	const repo = "/repo"
	cases := []struct {
		name  string
		chain []RuleSet
		path  string
		isDir bool
		want  bool
	}{
		{
			name:  "unanchored basename",
			chain: []RuleSet{ignoreSet(t, repo, "foo")},
			path:  "/repo/a/b/foo",
			want:  true,
		},
		{
			name:  "anchored root matches root",
			chain: []RuleSet{ignoreSet(t, repo, "/foo")},
			path:  "/repo/foo",
			want:  true,
		},
		{
			name:  "anchored root skips nested",
			chain: []RuleSet{ignoreSet(t, repo, "/foo")},
			path:  "/repo/a/foo",
			want:  false,
		},
		{
			name:  "directory-only matches dir",
			chain: []RuleSet{ignoreSet(t, repo, "build/")},
			path:  "/repo/build",
			isDir: true,
			want:  true,
		},
		{
			name:  "directory-only skips file",
			chain: []RuleSet{ignoreSet(t, repo, "build/")},
			path:  "/repo/build",
			want:  false,
		},
		{
			name:  "doublestar prefix matches nested",
			chain: []RuleSet{ignoreSet(t, repo, "**/deep.txt")},
			path:  "/repo/a/b/deep.txt",
			want:  true,
		},
		{
			name:  "doublestar prefix matches root",
			chain: []RuleSet{ignoreSet(t, repo, "**/deep.txt")},
			path:  "/repo/deep.txt",
			want:  true,
		},
		{
			name:  "doublestar middle matches",
			chain: []RuleSet{ignoreSet(t, repo, "a/**/b")},
			path:  "/repo/a/x/y/b",
			want:  true,
		},
		{
			name:  "doublestar middle matches zero dirs",
			chain: []RuleSet{ignoreSet(t, repo, "a/**/b")},
			path:  "/repo/a/b",
			want:  true,
		},
		{
			name:  "later negation wins",
			chain: []RuleSet{ignoreSet(t, repo, "*.log", "!keep.log")},
			path:  "/repo/dir/keep.log",
			want:  false,
		},
		{
			name:  "earlier ignore still applies",
			chain: []RuleSet{ignoreSet(t, repo, "*.log", "!keep.log")},
			path:  "/repo/dir/drop.log",
			want:  true,
		},
		{
			name: "deeper file overrides parent",
			chain: []RuleSet{
				ignoreSet(t, repo, "*.log"),
				ignoreSet(t, repo+"/sub", "!keep.log"),
			},
			path: "/repo/sub/keep.log",
			want: false,
		},
		{
			name:  "escaped hash matches literal",
			chain: []RuleSet{ignoreSet(t, repo, `\#file`)},
			path:  "/repo/#file",
			want:  true,
		},
		{
			name:  "escaped bang matches literal",
			chain: []RuleSet{ignoreSet(t, repo, `\!file`)},
			path:  "/repo/!file",
			want:  true,
		},
		{
			name:  "escaped trailing space retained",
			chain: []RuleSet{ignoreSet(t, repo, `foo\ `)},
			path:  "/repo/foo ",
			want:  true,
		},
		{
			name:  "trailing spaces trimmed",
			chain: []RuleSet{ignoreSet(t, repo, "foo   ")},
			path:  "/repo/foo",
			want:  true,
		},
		{
			name:  "question and class",
			chain: []RuleSet{ignoreSet(t, repo, "f[oa]?.txt")},
			path:  "/repo/foX.txt",
			want:  true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Ignored(tc.chain, tc.path, tc.isDir); got != tc.want {
				t.Errorf("Ignored(%q, %v) = %v, want %v", tc.path, tc.isDir, got, tc.want)
			}
		})
	}
}
