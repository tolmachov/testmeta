package valid_test

import "testing"

func TestCases(t *testing.T) {
	t.Attr("feature", "Storage")
	t.Attr("severity", "normal")
	t.Attr("story", "Recover updates")
	cases := []struct{ name, layer string }{
		{name: "Positive: " + "reads the saved version", layer: "unit"},
		{"Edge: recovers after restart", "integration"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { t.Attr("layer", tc.layer) })
	}
}
