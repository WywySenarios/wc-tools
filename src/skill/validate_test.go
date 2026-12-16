package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidationRejectsInvalidFrontmatter(t *testing.T) {
	badDir := "bad"
	cases := []struct {
		name    string
		dir     string
		content string
	}{
		{
			name:    "missing opening delimiter",
			dir:     badDir,
			content: "name: bad\ndescription: ok\n---\n",
		},
		{
			name:    "missing closing delimiter",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\n",
		},
		{
			name:    "malformed YAML",
			dir:     badDir,
			content: "---\nname: bad\ndescription: \"unterminated\n---\n",
		},
		{
			name:    "frontmatter not a mapping",
			dir:     badDir,
			content: "---\n- name\n- description\n---\n",
		},
		{
			name:    "missing name",
			dir:     badDir,
			content: "---\ndescription: ok\n---\n",
		},
		{
			name:    "empty name",
			dir:     badDir,
			content: "---\nname: \"\"\ndescription: ok\n---\n",
		},
		{
			name:    "uppercase name",
			dir:     "Bad",
			content: "---\nname: Bad\ndescription: ok\n---\n",
		},
		{
			name:    "underscore in name",
			dir:     "bad_name",
			content: "---\nname: bad_name\ndescription: ok\n---\n",
		},
		{
			name:    "leading hyphen in name",
			dir:     "-bad",
			content: "---\nname: \"-bad\"\ndescription: ok\n---\n",
		},
		{
			name:    "trailing hyphen in name",
			dir:     "bad-",
			content: "---\nname: \"bad-\"\ndescription: ok\n---\n",
		},
		{
			name:    "consecutive hyphens in name",
			dir:     "bad--name",
			content: "---\nname: \"bad--name\"\ndescription: ok\n---\n",
		},
		{
			name:    "name longer than 64 characters",
			dir:     strings.Repeat("a", 65),
			content: fmt.Sprintf("---\nname: %s\ndescription: ok\n---\n", strings.Repeat("a", 65)),
		},
		{
			name:    "name does not match directory",
			dir:     "actual",
			content: "---\nname: other\ndescription: ok\n---\n",
		},
		{
			name:    "missing description",
			dir:     badDir,
			content: "---\nname: bad\n---\n",
		},
		{
			name:    "empty description",
			dir:     badDir,
			content: "---\nname: bad\ndescription: \"\"\n---\n",
		},
		{
			name:    "numeric description",
			dir:     badDir,
			content: "---\nname: bad\ndescription: 42\n---\n",
		},
		{
			name:    "boolean description",
			dir:     badDir,
			content: "---\nname: bad\ndescription: true\n---\n",
		},
		{
			name:    "null description",
			dir:     badDir,
			content: "---\nname: bad\ndescription: null\n---\n",
		},
		{
			name:    "description longer than 1024 characters",
			dir:     badDir,
			content: fmt.Sprintf("---\nname: bad\ndescription: \"%s\"\n---\n", strings.Repeat("d", 1025)),
		},
		{
			name:    "unquoted numeric metadata value",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\nmetadata:\n  version: 1.0\n---\n",
		},
		{
			name:    "metadata not a mapping",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\nmetadata: hello\n---\n",
		},
		{
			name:    "metadata null",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\nmetadata: null\n---\n",
		},
		{
			name:    "metadata flow mapping with numeric value",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\nmetadata: {version: 1.0}\n---\n",
		},
		{
			name:    "duplicate top-level keys",
			dir:     badDir,
			content: "---\nname: bad\nname: bad\ndescription: ok\n---\n",
		},
		{
			name:    "duplicate metadata keys",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\nmetadata:\n  version: \"1\"\n  version: \"2\"\n---\n",
		},
		{
			name:    "numeric license",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\nlicense: 42\n---\n",
		},
		{
			name:    "null license",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\nlicense: null\n---\n",
		},
		{
			name:    "list allowed-tools",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\nallowed-tools: [bash]\n---\n",
		},
		{
			name:    "null allowed-tools",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\nallowed-tools: null\n---\n",
		},
		{
			name:    "empty compatibility",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\ncompatibility: \"\"\n---\n",
		},
		{
			name:    "numeric compatibility",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\ncompatibility: 5\n---\n",
		},
		{
			name:    "null compatibility",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\ncompatibility: null\n---\n",
		},
		{
			name:    "compatibility longer than 500 characters",
			dir:     badDir,
			content: fmt.Sprintf("---\nname: bad\ndescription: ok\ncompatibility: \"%s\"\n---\n", strings.Repeat("c", 501)),
		},
		{
			name:    "unknown top-level key",
			dir:     badDir,
			content: "---\nname: bad\ndescription: ok\nowner: me\n---\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := setupSkillRoot(t)
			writeSkill(t, root, tc.dir, tc.content)

			code, stdout, stderr := runSkill([]string{`{}`}, "")
			if code != 1 {
				t.Fatalf("exit code = %d, want 1; stderr = %q", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, tc.dir) {
				t.Errorf("stderr = %q, want diagnostic naming %q", stderr, tc.dir)
			}
		})
	}
}

func TestValidationRejectsSkillMDDirectory(t *testing.T) {
	root := setupSkillRoot(t)
	if err := os.MkdirAll(filepath.Join(root, "bad", "SKILL.md"), 0o755); err != nil {
		t.Fatalf("mkdir SKILL.md directory: %v", err)
	}

	code, stdout, stderr := runSkill([]string{`{}`}, "")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr = %q", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "bad") {
		t.Errorf("stderr = %q, want diagnostic naming %q", stderr, "bad")
	}
}

func TestValidationAcceptsBoundarySkills(t *testing.T) {
	t.Run("digit-containing 64-character name", func(t *testing.T) {
		root := setupSkillRoot(t)
		name := strings.Repeat("a", 62) + "01"
		if len(name) != 64 {
			t.Fatalf("test setup: name length = %d, want 64", len(name))
		}
		writeSkill(t, root, name, skillDoc(name, "Boundary name"))

		assertListOutput(t, []string{`{}`}, fmt.Sprintf("- %s: Boundary name\n", name))
	})

	t.Run("1024-character description", func(t *testing.T) {
		root := setupSkillRoot(t)
		desc := strings.Repeat("d", 1024)
		writeSkill(t, root, "boundary", skillDoc("boundary", desc))

		assertListOutput(t, []string{`{}`}, fmt.Sprintf("- boundary: %s\n", desc))
	})

	t.Run("500-character compatibility and all optional fields", func(t *testing.T) {
		root := setupSkillRoot(t)
		compat := strings.Repeat("c", 500)
		content := fmt.Sprintf("---\nname: boundary\ndescription: Boundary skill\nlicense: MIT\ncompatibility: \"%s\"\nmetadata:\n  version: \"1.0\"\n  author: \"me\"\nallowed-tools: \"bash read\"\n---\n", compat)
		writeSkill(t, root, "boundary", content)

		assertListOutput(t, []string{`{}`}, "- boundary: Boundary skill\n")
	})
}

func TestValidationAnyInvalidSkillFailsWholeInvocation(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "alpha", skillDoc("alpha", "Alpha skill"))
	writeSkill(t, root, "broken", "---\nname: broken\n---\n")

	for _, arg := range []string{`{}`, `{"name":"list"}`} {
		code, stdout, stderr := runSkill([]string{arg}, "")
		if code != 1 {
			t.Fatalf("run(%s) exit code = %d, want 1; stderr = %q", arg, code, stderr)
		}
		if stdout != "" {
			t.Errorf("run(%s) stdout = %q, want empty", arg, stdout)
		}
		if !strings.Contains(stderr, "broken") {
			t.Errorf("run(%s) stderr = %q, want diagnostic naming %q", arg, stderr, "broken")
		}
	}
}

func TestValidationBrokenSymlinkAtRootFailsClosed(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "alpha", skillDoc("alpha", "Alpha skill"))
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), filepath.Join(root, "broken")); err != nil {
		t.Fatalf("symlink broken: %v", err)
	}

	code, stdout, stderr := runSkill([]string{`{}`}, "")
	if code == 0 {
		t.Fatalf("exit code = 0, want nonzero")
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "broken") {
		t.Errorf("stderr = %q, want diagnostic naming %q", stderr, "broken")
	}
}
