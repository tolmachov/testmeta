package testmeta

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type attributeRule struct {
	choices    []string
	repeatable bool
}

var narrativeKeys = []string{"given", "when", "then"}

var attributes = map[string]attributeRule{
	"epic":      {},
	"feature":   {},
	"story":     {},
	"title":     {},
	"given":     {},
	"when":      {},
	"then":      {},
	"category":  {choices: []string{"positive", "negative", "boundary", "edge"}},
	"layer":     {choices: []string{"unit", "integration", "e2e"}},
	"type":      {choices: []string{"functional", "performance", "security", "reliability"}},
	"severity":  {choices: []string{"blocker", "critical", "normal", "minor", "trivial"}},
	"tag":       {repeatable: true},
	"invariant": {},
	"issue":     {},
}

func validText(text string) bool {
	return strings.TrimSpace(text) != "" && !strings.ContainsAny(text, "\r\n")
}

// SplitName recognizes a category only at the start of a subtest name.
func SplitName(name string) (category, title string) {
	prefix, rest, ok := strings.Cut(name, ":")
	if key := strings.ToLower(trimName(prefix)); ok && slices.Contains(attributes["category"].choices, key) {
		return key, trimName(rest)
	}
	return "", trimName(name)
}

// Leave line breaks visible to title validation.
func trimName(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r != '\r' && r != '\n' && unicode.IsSpace(r) })
}

func placeholder(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimRight(s, "0123456789 _-#")
	return s == "" || s == "case" || s == "test" || s == "scenario" ||
		strings.IndexFunc(s, unicode.IsLetter) == -1
}

func numeric(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

func suggestion(key string) string {
	var best string
	for k := range attributes {
		if len(k) != len(key) {
			continue
		}
		diff := 0
		for i := range len(k) {
			if k[i] != key[i] {
				diff++
			}
		}
		if diff == 1 && (best == "" || k < best) {
			best = k
		}
	}
	if best != "" {
		return fmt.Sprintf("; did you mean %q?", best)
	}
	return ""
}
