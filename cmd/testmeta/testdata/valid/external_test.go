package valid_test

import "testing"

func TestCases(t *testing.T) {
	t.Attr("feature", "Storage")
	t.Attr("severity", "normal")
	t.Attr("story", "Recover updates")
	cases := []struct{ name, layer, kind string }{
		{name: "Positive: " + "reads the saved version", layer: "unit", kind: "functional"},
		{"Edge: recovers after restart", "integration", "reliability"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Attr("layer", tc.layer)
			t.Attr("type", tc.kind)
		})
	}
}
