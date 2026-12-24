package testmeta

import (
	"slices"
	"strings"
	"testing"
)

func TestPolicy(t *testing.T) {
	t.Attr("feature", "Policy")
	t.Attr("story", "Validate configuration before loading packages")
	t.Attr("severity", "critical")
	t.Run("Positive: omitted lists retain defaults", func(t *testing.T) {
		p, err := ReadPolicy(strings.NewReader("recommended: []"))
		if err != nil || len(p.Recommended) != 0 || !slices.Equal(p.Required, DefaultPolicy().Required) {
			t.Fatalf("policy = %+v, err = %v", p, err)
		}
	})
	t.Run("Negative: invalid policies are rejected", func(t *testing.T) {
		for _, s := range []string{"", "unknown: true", "required: [severety]", "required: [feature, feature]", "required: [story]", "required: title", "{}\n---\n{}", "required: []\nrequired: [title]"} {
			if _, err := ReadPolicy(strings.NewReader(s)); err == nil {
				t.Errorf("accepted %q", s)
			}
		}
	})
}

func TestSplitName(t *testing.T) {
	t.Attr("feature", "Scenario names")
	t.Attr("story", "Infer categories")
	t.Attr("severity", "normal")
	t.Run("Boundary: strip a recognized prefix only once", func(t *testing.T) {
		for _, tc := range []struct{ in, cat, title string }{
			{" Edge:  Retry: card ", "edge", "Retry: card"},
			{"SDK: login", "", "SDK: login"},
			{"POSITIVE: Перевод выполнен", "positive", "Перевод выполнен"},
			{"Negative: ", "negative", ""},
		} {
			if cat, title := SplitName(tc.in); cat != tc.cat || title != tc.title {
				t.Errorf("%q: %q %q", tc.in, cat, title)
			}
		}
	})
}
