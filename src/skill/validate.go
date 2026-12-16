package main

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

type skill struct {
	Dir         string
	Name        string
	Description string
	Body        string
	Node        *yaml.Node
}

var allowedFields = map[string]bool{
	"name":          true,
	"description":   true,
	"license":       true,
	"compatibility": true,
	"metadata":      true,
	"allowed-tools": true,
}

// parseSkillFile extracts the YAML frontmatter node and body from a SKILL.md file.
func parseSkillFile(data []byte) (*yaml.Node, string, error) {
	lines := strings.Split(string(data), "\n")
	if lines[0] != "---" {
		return nil, "", errors.New("missing opening frontmatter delimiter")
	}
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx < 0 {
		return nil, "", errors.New("missing closing frontmatter delimiter")
	}
	raw := strings.Join(lines[1:closeIdx], "\n")
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, "", fmt.Errorf("parse frontmatter: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, "", errors.New("frontmatter is empty")
	}
	body := strings.Join(lines[closeIdx+1:], "\n")
	return &doc, body, nil
}

func validateSkill(s *skill) error {
	m := s.Node.Content[0]
	if m.Kind != yaml.MappingNode {
		return fmt.Errorf("skill %s: frontmatter must be a mapping", s.Dir)
	}

	values := map[string]*yaml.Node{}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		key := k.Value
		if !allowedFields[key] {
			return fmt.Errorf("skill %s: unknown field %q", s.Dir, key)
		}
		if _, dup := values[key]; dup {
			return fmt.Errorf("skill %s: duplicate field %q", s.Dir, key)
		}
		values[key] = v
	}

	nameNode, ok := values["name"]
	if !ok {
		return fmt.Errorf("skill %s: missing name", s.Dir)
	}
	name, err := requireString(s.Dir, "name", nameNode)
	if err != nil {
		return err
	}
	if err := validateName(name, s.Dir); err != nil {
		return err
	}

	descNode, ok := values["description"]
	if !ok {
		return fmt.Errorf("skill %s: missing description", s.Dir)
	}
	desc, err := requireString(s.Dir, "description", descNode)
	if err != nil {
		return err
	}
	if err := checkLength(s.Dir, "description", desc, 1024); err != nil {
		return err
	}

	if err := checkOptionalString(values, s.Dir, "license"); err != nil {
		return err
	}
	if v, ok := values["compatibility"]; ok {
		compat, err := requireString(s.Dir, "compatibility", v)
		if err != nil {
			return err
		}
		if err := checkLength(s.Dir, "compatibility", compat, 500); err != nil {
			return err
		}
	}
	if err := checkOptionalString(values, s.Dir, "allowed-tools"); err != nil {
		return err
	}
	if v, ok := values["metadata"]; ok {
		if err := validateMetadata(s.Dir, v); err != nil {
			return err
		}
	}

	s.Name = name
	s.Description = desc
	return nil
}

func isStringScalar(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Tag == "!!str"
}

func requireString(dir, field string, n *yaml.Node) (string, error) {
	if !isStringScalar(n) {
		return "", fmt.Errorf("skill %s: %s must be a string", dir, field)
	}
	return n.Value, nil
}

func checkOptionalString(values map[string]*yaml.Node, dir, field string) error {
	v, ok := values[field]
	if !ok {
		return nil
	}
	_, err := requireString(dir, field, v)
	return err
}

func checkLength(dir, field, value string, max int) error {
	if n := utf8.RuneCountInString(value); n < 1 || n > max {
		return fmt.Errorf("skill %s: %s must be 1-%d characters", dir, field, max)
	}
	return nil
}

func validateName(name, dir string) error {
	if name != dir {
		return fmt.Errorf("skill %s: name %q does not match directory", dir, name)
	}
	if err := checkLength(dir, "name", name, 64); err != nil {
		return err
	}
	if strings.HasPrefix(name, "-") || strings.HasSuffix(name, "-") || strings.Contains(name, "--") {
		return fmt.Errorf("skill %s: name has invalid hyphens", dir)
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '-' {
			return fmt.Errorf("skill %s: name contains invalid character %q", dir, r)
		}
	}
	return nil
}

func validateMetadata(dir string, n *yaml.Node) error {
	if n.Kind != yaml.MappingNode || n.Tag != "!!map" {
		return fmt.Errorf("skill %s: metadata must be a mapping", dir)
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !isStringScalar(k) {
			return fmt.Errorf("skill %s: metadata keys must be strings", dir)
		}
		if seen[k.Value] {
			return fmt.Errorf("skill %s: duplicate metadata key %q", dir, k.Value)
		}
		seen[k.Value] = true
		if !isStringScalar(v) {
			return fmt.Errorf("skill %s: metadata value for %q must be a string", dir, k.Value)
		}
	}
	return nil
}
