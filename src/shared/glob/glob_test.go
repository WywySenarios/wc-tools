package glob

import "testing"

func TestCompileMatching(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"**/*.go", "a.go", true},
		{"**/*.go", "src/a.go", true},
		{"**/*.go", "a/b/c.go", true},
		{"**/*.go", "a/b/c.txt", false},
		{"src/**/*.go", "src/a.go", true},
		{"src/**/*.go", "src/x/y/a.go", true},
		{"src/**/*.go", "other/a.go", false},
		{"*.go", "a.go", true},
		{"*.go", "dir/a.go", false},
		{"*.go", "a.go.bak", false},
		{"a/**/b", "a/b", true},
		{"a/**/b", "a/x/y/b", true},
		{"a/**/b", "a/xb", false},
		{"f?o.txt", "foo.txt", true},
		{"f?o.txt", "fooo.txt", false},
		{"f[oa]?.txt", "foX.txt", true},
		{"f[!oa]?.txt", "foX.txt", false},
		{`literal\*.txt`, "literal*.txt", true},
		{`literal\*.txt`, "literalx.txt", false},
	}
	for _, tc := range cases {
		re, err := Compile(tc.pattern)
		if err != nil {
			t.Fatalf("Compile(%q): %v", tc.pattern, err)
		}
		if got := re.MatchString(tc.path); got != tc.want {
			t.Errorf("Compile(%q).MatchString(%q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}

func TestCompileInvalidClass(t *testing.T) {
	if _, err := Compile("src/[unclosed"); err == nil {
		t.Fatal("Compile accepted unterminated character class")
	}
	re, err := CompileLenient("src/[unclosed")
	if err != nil {
		t.Fatalf("CompileLenient: %v", err)
	}
	if !re.MatchString("src/[unclosed") {
		t.Error("CompileLenient did not treat '[' as a literal")
	}
}
