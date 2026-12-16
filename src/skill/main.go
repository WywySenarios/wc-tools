package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/WywySenarios/wc-tools/shared"
)

type input struct {
	Name string `json:"name"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var in input
	if err := shared.ReadArgs(args, stdin, &in); err != nil {
		return fail(stderr, 2, err)
	}

	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" || !filepath.IsAbs(configHome) {
		return fail(stderr, 1, errors.New("XDG_CONFIG_HOME must be set to an absolute path"))
	}
	root := filepath.Join(configHome, "wc", "skills")
	skills, err := loadSkills(root)
	if err != nil {
		return fail(stderr, 1, err)
	}

	if in.loadsSkill() {
		s, ok := findSkill(skills, in.Name)
		if !ok {
			return fail(stderr, 1, fmt.Errorf("skill %q not found", in.Name))
		}
		if body := strings.TrimSpace(s.Body); body != "" {
			if _, err := fmt.Fprintln(stdout, body); err != nil {
				return fail(stderr, 1, err)
			}
		}
		return 0
	}

	if _, err := stdout.Write(buildList(skills)); err != nil {
		return fail(stderr, 1, err)
	}
	return 0
}

func (in input) loadsSkill() bool {
	return in.Name != "" && in.Name != "list"
}

func fail(stderr io.Writer, code int, err error) int {
	fmt.Fprintf(stderr, "skill: %v\n", err)
	return code
}

func loadSkills(root string) ([]skill, error) {
	skills, err := discover(root)
	if err != nil {
		return nil, err
	}
	for i := range skills {
		if err := validateSkill(&skills[i]); err != nil {
			return nil, err
		}
	}
	return skills, nil
}

func findSkill(skills []skill, name string) (skill, bool) {
	for _, s := range skills {
		if s.Name == name {
			return s, true
		}
	}
	return skill{}, false
}

func discover(root string) ([]skill, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read skills root %s: %w", root, err)
	}

	var skills []skill
	for _, entry := range entries {
		s, ok, err := readSkill(root, entry.Name())
		if err != nil {
			return nil, err
		}
		if ok {
			skills = append(skills, s)
		}
	}
	return skills, nil
}

func readSkill(root, name string) (skill, bool, error) {
	dir := filepath.Join(root, name)
	info, err := os.Stat(dir)
	if err != nil {
		return skill{}, false, fmt.Errorf("skill %s: %w", name, err)
	}
	if !info.IsDir() {
		return skill{}, false, nil
	}
	skillMD := filepath.Join(dir, "SKILL.md")
	if _, err := os.Stat(skillMD); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return skill{}, false, nil
		}
		return skill{}, false, fmt.Errorf("skill %s: %w", name, err)
	}
	data, err := os.ReadFile(skillMD)
	if err != nil {
		return skill{}, false, fmt.Errorf("skill %s: %w", name, err)
	}
	doc, body, err := parseSkillFile(data)
	if err != nil {
		return skill{}, false, fmt.Errorf("skill %s: %w", name, err)
	}
	return skill{Dir: name, Body: body, Node: doc}, true, nil
}

func buildList(skills []skill) []byte {
	sorted := make([]skill, len(skills))
	copy(sorted, skills)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Name < sorted[j].Name
	})
	var b strings.Builder
	for _, s := range sorted {
		desc := strings.Join(strings.Fields(s.Description), " ")
		fmt.Fprintf(&b, "- %s: %s\n", s.Name, desc)
	}
	return []byte(b.String())
}
