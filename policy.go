// Package testmeta checks Go test metadata without executing tests.
package testmeta

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// Policy controls presence checks on leaf tests. Invalid attributes always fail.
type Policy struct {
	Required    []string `yaml:"required"`
	Recommended []string `yaml:"recommended"`
}

func DefaultPolicy() Policy {
	return Policy{
		Required:    []string{"feature", "title", "category"},
		Recommended: []string{"story", "severity"},
	}
}

var keys = []string{"epic", "feature", "story", "title", "layer", "category",
	"severity", "tag", "invariant", "issue"}

var choices = map[string][]string{
	"layer":    {"unit", "integration", "e2e"},
	"category": {"positive", "negative", "edge", "boundary", "stress", "integration"},
	"severity": {"blocker", "critical", "normal", "minor", "trivial"},
}

func ReadPolicy(r io.Reader) (Policy, error) {
	p := DefaultPolicy()
	d := yaml.NewDecoder(r)
	d.KnownFields(true)
	if err := d.Decode(&p); err != nil {
		return Policy{}, fmt.Errorf("read policy: %w", err)
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return Policy{}, errors.New("expected one YAML document")
	}
	return p, p.Validate()
}

func (p Policy) Validate() error {
	seen := map[string]bool{}
	for _, k := range slices.Concat(p.Required, p.Recommended) {
		if !slices.Contains(keys, k) {
			return fmt.Errorf("unknown policy attribute %q", k)
		}
		if seen[k] {
			return fmt.Errorf("repeated policy attribute %q", k)
		}
		seen[k] = true
	}
	return nil
}

// SplitName recognizes a category only at the start of a subtest name.
func SplitName(name string) (category, title string) {
	prefix, rest, ok := strings.Cut(name, ":")
	if key := strings.ToLower(strings.TrimSpace(prefix)); ok && slices.Contains(choices["category"], key) {
		return key, strings.TrimSpace(rest)
	}
	return "", strings.TrimSpace(name)
}

func placeholder(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimRight(s, "0123456789 _-#")
	return s == "" || s == "case" || s == "test" || s == "scenario" ||
		strings.IndexFunc(s, unicode.IsLetter) == -1
}

func numeric(s string) bool {
	return strings.IndexFunc(s, unicode.IsDigit) >= 0 && strings.IndexFunc(s, unicode.IsLetter) < 0
}
