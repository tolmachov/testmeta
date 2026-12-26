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
	t.Attr("given", "A project supplies a YAML policy.")
	t.Attr("when", "The CLI reads its required and recommended keys.")
	t.Attr("then", "Valid lists override defaults and malformed or conflicting lists are rejected.")
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Run("Positive: omitted lists retain defaults", func(t *testing.T) {
		p, err := ReadPolicy(strings.NewReader("recommended: []"))
		if err != nil || len(p.Recommended) != 0 || !slices.Equal(p.Required, []string{"feature", "title", "category"}) {
			t.Fatalf("policy = %+v, err = %v", p, err)
		}
	})
	t.Run("Positive: omitted recommendations include layer and type", func(t *testing.T) {
		p, err := ReadPolicy(strings.NewReader("required: [category]"))
		if err != nil || !slices.Equal(p.Recommended, []string{"story", "severity", "layer", "type"}) {
			t.Fatalf("policy = %+v, err = %v", p, err)
		}
	})
	t.Run("Positive: projects can require type and layer", func(t *testing.T) {
		p, err := ReadPolicy(strings.NewReader("required: [category, layer, type]\nrecommended: []"))
		if err != nil || !slices.Equal(p.Required, []string{"category", "layer", "type"}) || len(p.Recommended) != 0 {
			t.Fatalf("policy = %+v, err = %v", p, err)
		}
	})
	t.Run("Negative: invalid policies are rejected", func(t *testing.T) {
		for _, s := range []string{
			"", "null", "~", "---", "null: []", "unknown: true", "required: [severety]",
			"required: [feature, feature]", "required: [story]", "required: title",
			"{}\n---\n{}", "required: []\nrequired: [title]", "required:",
			"recommended: ~", "required: null", "required: [null]", "recommended: [story,null]",
		} {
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
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Run("Boundary: strip a recognized prefix only once", func(t *testing.T) {
		for _, tc := range []struct{ in, cat, title string }{
			{" Edge:  Retry: card ", "edge", "Retry: card"},
			{"SDK: login", "", "SDK: login"},
			{"POSITIVE: Перевод выполнен", "positive", "Перевод выполнен"},
			{"Negative: ", "negative", ""},
			{"Boundary: maximum", "boundary", "maximum"},
			{"Integration: save", "", "Integration: save"},
			{"Stress: retry", "", "Stress: retry"},
			{"Security: expire", "", "Security: expire"},
		} {
			if cat, title := SplitName(tc.in); cat != tc.cat || title != tc.title {
				t.Errorf("%q: %q %q", tc.in, cat, title)
			}
		}
	})
}
