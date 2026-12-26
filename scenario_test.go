package testmeta

import (
	"fmt"
	"go/token"
	"slices"
	"testing"
)

func TestScenarioScopes(t *testing.T) {
	t.Attr("feature", "Scenario metadata")
	t.Attr("story", "Isolate declarations while inheriting metadata")
	t.Attr("severity", "critical")
	t.Attr("given", "Branches and children share an outer scenario.")
	t.Attr("when", "Each scope adds its own attributes.")
	t.Attr("then", "Only enclosing declarations propagate and the title remains local.")
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Attr("category", "edge")
	t.Attr("title", "Branches share enclosing declarations without exporting their own")

	var got []string
	report := func(pos token.Pos, rule, format string, args ...any) {
		got = append(got, fmt.Sprintf("%d %s %s", pos, rule, fmt.Sprintf(format, args...)))
	}
	set := func(s scope, pos token.Pos, key, text string) {
		s.attribute(pos, value{key, pos, true}, func() value { return value{text, pos, true} })
	}
	policy := Policy{Required: []string{"title", "category", "feature"}}
	root := newScenario(1, report)
	set(root, 2, "feature", "Prices")
	set(root, 3, "title", "Discounts")
	left := root.branch()
	set(left, 4, "category", "edge")
	set(left.branch(), 5, "category", "positive")
	set(root.branch(), 6, "category", "negative")
	set(left, 7, "feature", "Other")
	left.subtest(value{"4.99", 8, true}).finish(policy)
	child := root.subtest(value{"Edge: valid", 9, true})
	set(child, 10, "feature", "Overrides parent")
	child.finish(policy)
	root.subtest(value{"", 11, true}).finish(policy)
	root.attribute(12, value{"missing", 12, true}, func() value {
		t.Fatal("evaluated a value for a rejected key")
		return value{}
	})
	root.finish(policy)
	want := []string{
		`5 duplicate duplicate attribute "category"`,
		`7 duplicate duplicate attribute "feature"`,
		`8 required missing required "category"`,
		`11 required missing required "title"`,
		`11 required missing required "category"`,
		`12 key unknown attribute "missing"`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestClassificationValues(t *testing.T) {
	t.Attr("feature", "Scenario metadata")
	t.Attr("story", "Keep classification dimensions independent")
	t.Attr("severity", "critical")
	t.Attr("given", "Each reporting dimension has a distinct vocabulary.")
	t.Attr("when", "A value from one dimension is used in another.")
	t.Attr("then", "The analyzer reports the misplaced value.")
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Attr("category", "negative")
	t.Attr("title", "Reject values that belong to another attribute")

	domains := map[string][]string{
		"category": {"positive", "negative", "boundary", "edge"},
		"layer":    {"unit", "integration", "e2e"},
		"type":     {"functional", "performance", "security", "reliability"},
		"severity": {"blocker", "critical", "normal", "minor", "trivial"},
	}
	for key := range domains {
		for owner, values := range domains {
			for _, text := range values {
				var got []string
				s := newScenario(1, func(_ token.Pos, rule, _ string, _ ...any) { got = append(got, rule) })
				s.attribute(1, value{key, 1, true}, func() value { return value{text, 2, true} })
				var want []string
				if key != owner {
					want = []string{"value"}
				}
				if !slices.Equal(got, want) {
					t.Errorf("%s = %q: got %v, want %v", key, text, got, want)
				}
			}
		}
	}
}
