package testmeta

import (
	"go/token"
	"maps"
	"slices"
	"strings"
)

type reporter func(token.Pos, string, string, ...any)

type scenario struct {
	pos         token.Pos
	report      reporter
	meta        map[string]value
	prefix      string
	allowNumber bool
	group       bool
}

type scope struct {
	*scenario
	declared    map[string]bool
	conditional bool
}

func newScenario(pos token.Pos, report reporter) scope {
	return scope{
		scenario: &scenario{pos: pos, report: report, meta: map[string]value{}},
		declared: map[string]bool{},
	}
}

// A branch sees enclosing declarations but cannot supply metadata to
// its siblings or satisfy a requirement for the entire scenario.
func (s scope) branch() scope {
	s.declared = maps.Clone(s.declared)
	s.conditional = true
	return s
}

func (s *scenario) unresolved(pos token.Pos, message string) {
	s.group = true
	s.report(pos, "dynamic", "%s", message)
}

func (s *scenario) subtest(name value) scope {
	s.group = true
	child := newScenario(name.pos, s.report)
	maps.Copy(child.meta, s.meta)
	delete(child.meta, "title")
	parent, ok := s.meta["title"]
	child.allowNumber = ok && (!parent.known || !placeholder(parent.text))
	if !name.known {
		s.report(name.pos, "dynamic", "subtest name is computed; verify title and category at runtime")
		// Unknown differs from absent: either field may be supplied at runtime.
		child.meta["title"], child.meta["category"] = name, name
		return child
	}
	prefix, title := SplitName(name.text)
	child.prefix = prefix
	if prefix != "" {
		child.meta["category"] = value{prefix, name.pos, true}
	}
	if title != "" {
		child.meta["title"] = value{title, name.pos, true}
	}
	return child
}

func (s scope) finish(policy Policy) {
	if !s.declared["title"] {
		s.checkTitle(s.meta["title"], s.allowNumber)
	}
	if s.group {
		return
	}
	// Groups may supply a shared precondition or action. Only a leaf
	// needs a complete description, after inheritance and overrides.
	var missing []string
	for _, key := range narrativeKeys {
		if _, ok := s.meta[key]; !ok {
			missing = append(missing, key)
		}
	}
	severity := s.meta["severity"]
	required := severity.known && (severity.text == "critical" || severity.text == "blocker")
	if len(missing) > 0 && (required || len(missing) < len(narrativeKeys)) {
		s.report(s.pos, "scenario", "incomplete Given/When/Then: missing %s", strings.Join(missing, ", "))
	}
	for _, key := range policy.Required {
		if _, ok := s.meta[key]; !ok {
			s.report(s.pos, "required", "missing required %q", key)
		}
	}
	for _, key := range policy.Recommended {
		if _, ok := s.meta[key]; !ok {
			s.report(s.pos, "recommended", "missing recommended %q", key)
		}
	}
}

func (s *scenario) checkTitle(title value, allowNumber bool) {
	if !title.known {
		return
	}
	switch {
	case !validText(title.text):
		s.report(title.pos, "value", "%q must be nonempty and single-line", "title")
	case placeholder(title.text) && (!allowNumber || !numeric(title.text)):
		s.report(title.pos, "title", "non-descriptive scenario title %q", title.text)
	}
}

func (s scope) computedKey(pos token.Pos) {
	s.report(pos, "key", "attribute key must be statically known")
}

func (s scope) attribute(pos token.Pos, key value, readValue func() value) {
	if !key.known {
		s.computedKey(key.pos)
		return
	}
	k := key.text
	rule, ok := attributes[k]
	if !ok {
		s.report(key.pos, "key", "unknown attribute %q%s", k, suggestion(k))
		return
	}
	if s.declared[k] && !rule.repeatable {
		s.report(pos, "duplicate", "duplicate attribute %q", k)
	}
	s.declared[k] = true
	v := readValue()
	if !s.conditional {
		s.meta[k] = v
	}
	switch {
	case !v.known:
		s.report(v.pos, "dynamic", "verify computed value of %q at runtime", k)
	case k == "title":
		s.checkTitle(v, false)
	case !validText(v.text):
		s.report(v.pos, "value", "%q must be nonempty and single-line", k)
	case rule.choices != nil && !slices.Contains(rule.choices, v.text):
		s.report(v.pos, "value", "invalid %s %q; want one of %s", k, v.text, strings.Join(rule.choices, ", "))
	case k == "category" && s.prefix != "" && v.text != s.prefix:
		s.report(v.pos, "category", "category %q conflicts with name prefix %q", v.text, s.prefix)
	}
}
