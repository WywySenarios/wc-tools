package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupSkillRoot(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	root := filepath.Join(home, "wc", "skills")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir root: %v", err)
	}
	return root
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func writeSkill(t *testing.T, root, dir, content string) {
	t.Helper()
	mustWriteFile(t, filepath.Join(root, dir, "SKILL.md"), content)
}

func skillDoc(name, description string) string {
	return fmt.Sprintf("---\nname: %s\ndescription: %q\n---\n", name, description)
}

func runSkill(args []string, stdin string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(stdin), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func assertListOutput(t *testing.T, args []string, want string) {
	t.Helper()
	code, stdout, stderr := runSkill(args, "")
	if code != 0 {
		t.Fatalf("run(%q) exit code = %d, want 0; stderr = %q", args, code, stderr)
	}
	if stdout != want {
		t.Errorf("run(%q) stdout = %q, want %q", args, stdout, want)
	}
	if stderr != "" {
		t.Errorf("run(%q) stderr = %q, want empty", args, stderr)
	}
}

func TestListModePrintsValidSkillsSorted(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "beta", skillDoc("beta", "Beta skill"))
	writeSkill(t, root, "alpha", skillDoc("alpha", "Alpha skill"))

	want := "- alpha: Alpha skill\n- beta: Beta skill\n"
	for _, arg := range []string{`{"name":"list"}`, `{}`, `{"name":""}`} {
		assertListOutput(t, []string{arg}, want)
	}
}

func TestListModeCollapsesDescriptionWhitespace(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "alpha", "---\nname: alpha\ndescription: \"first\\n\\tsecond   line\"\n---\n")

	assertListOutput(t, []string{`{"name":"list"}`}, "- alpha: first second line\n")
}

func TestMissingRootListsNoSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)

	code, stdout, stderr := runSkill([]string{`{}`}, "")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr = %q", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestNonDirectoryRootFailsClosed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	root := filepath.Join(home, "wc", "skills")
	mustWriteFile(t, root, "not a directory")

	code, stdout, stderr := runSkill([]string{`{}`}, "")
	if code == 0 {
		t.Fatalf("exit code = 0, want nonzero")
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "skills") {
		t.Errorf("stderr = %q, want diagnostic about the skills root", stderr)
	}
}

func TestDiscoveryFollowsSymlinksAndIgnoresNonSkills(t *testing.T) {
	root := setupSkillRoot(t)

	external := t.TempDir()
	realGamma := filepath.Join(external, "gamma-target")
	writeSkill(t, external, "gamma-target", skillDoc("gamma", "Gamma skill"))
	if err := os.Symlink(realGamma, filepath.Join(root, "gamma")); err != nil {
		t.Fatalf("symlink gamma: %v", err)
	}

	writeSkill(t, root, "delta", skillDoc("placeholder", "placeholder"))
	if err := os.Remove(filepath.Join(root, "delta", "SKILL.md")); err != nil {
		t.Fatalf("remove placeholder SKILL.md: %v", err)
	}
	deltaTarget := filepath.Join(external, "delta-skill.md")
	mustWriteFile(t, deltaTarget, skillDoc("delta", "Delta skill"))
	if err := os.Symlink(deltaTarget, filepath.Join(root, "delta", "SKILL.md")); err != nil {
		t.Fatalf("symlink delta SKILL.md: %v", err)
	}
	mustWriteFile(t, filepath.Join(root, "delta", "notes.txt"), "unrelated")
	mustWriteFile(t, filepath.Join(root, "README.md"), "unrelated")
	if err := os.MkdirAll(filepath.Join(root, "empty-dir"), 0o755); err != nil {
		t.Fatalf("mkdir empty-dir: %v", err)
	}

	assertListOutput(
		t,
		[]string{`{"name":"list"}`},
		"- delta: Delta skill\n- gamma: Gamma skill\n",
	)
}

func TestArgumentParsingFollowsSharedJSONContract(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "alpha", skillDoc("alpha", "Alpha skill"))

	t.Run("json flag reads stdin", func(t *testing.T) {
		code, stdout, stderr := runSkill([]string{"--json"}, `{"name":"list"}`)
		if code != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", code, stderr)
		}
		if stdout != "- alpha: Alpha skill\n" {
			t.Errorf("stdout = %q, want %q", stdout, "- alpha: Alpha skill\n")
		}
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
	})

	invalid := []struct {
		name string
		args []string
	}{
		{name: "no arguments", args: nil},
		{name: "non-object JSON", args: []string{`[]`}},
		{name: "unknown field", args: []string{`{"bogus":1}`}},
		{name: "trailing data", args: []string{`{"name":"list"} {"name":"list"}`}},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runSkill(tc.args, "")
			if code != 2 {
				t.Fatalf("exit code = %d, want 2; stderr = %q", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if stderr == "" {
				t.Error("stderr is empty, want diagnostic")
			}
		})
	}
}
