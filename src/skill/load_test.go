package main

import (
	"strings"
	"testing"
)

func TestLoadModePrintsTrimmedBodyOnly(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "alpha", "---\nname: alpha\ndescription: Secret description\n---\n\n   \n  Keep this text.  \n\n  ")

	code, stdout, stderr := runSkill([]string{`{"name":"alpha"}`}, "")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr = %q", code, stderr)
	}
	if stdout != "Keep this text.\n" {
		t.Errorf("stdout = %q, want %q", stdout, "Keep this text.\n")
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	for _, forbidden := range []string{"name:", "description:", "Secret description", "alpha"} {
		if strings.Contains(stdout, forbidden) {
			t.Errorf("stdout = %q, must not contain %q", stdout, forbidden)
		}
	}
}

func TestLoadModeWhitespaceOnlyBodyPrintsNothing(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "alpha", "---\nname: alpha\ndescription: Alpha skill\n---\n   \n\t\n  ")

	code, stdout, stderr := runSkill([]string{`{"name":"alpha"}`}, "")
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

func TestLoadModePreservesInternalBodyFormatting(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "alpha", "---\nname: alpha\ndescription: Alpha skill\n---\n\nline one\n\n  indented line\n")

	code, stdout, stderr := runSkill([]string{`{"name":"alpha"}`}, "")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr = %q", code, stderr)
	}
	want := "line one\n\n  indented line\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestLoadModeUnknownNamesFailClosed(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "alpha", skillDoc("alpha", "Alpha skill"))

	for _, name := range []string{"absent", "Alpha", "../alpha", "alpha/SKILL.md"} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runSkill([]string{`{"name":"` + name + `"}`}, "")
			if code != 1 {
				t.Fatalf("exit code = %d, want 1; stderr = %q", code, stderr)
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

func TestLoadModeInvalidSkillAnywhereBlocksLoadingValidSkill(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "alpha", skillDoc("alpha", "Alpha skill"))
	writeSkill(t, root, "broken", "---\nname: broken\n---\n")

	code, stdout, stderr := runSkill([]string{`{"name":"alpha"}`}, "")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr = %q", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "broken") {
		t.Errorf("stderr = %q, want diagnostic naming %q", stderr, "broken")
	}
}

func TestLoadModeListIsReservedAndTriggersListMode(t *testing.T) {
	root := setupSkillRoot(t)
	writeSkill(t, root, "list", "---\nname: list\ndescription: List skill body must not print\n---\n\nList skill body must not print.\n")
	writeSkill(t, root, "alpha", skillDoc("alpha", "Alpha skill"))

	code, stdout, stderr := runSkill([]string{`{"name":"list"}`}, "")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr = %q", code, stderr)
	}
	want := "- alpha: Alpha skill\n- list: List skill body must not print\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}
