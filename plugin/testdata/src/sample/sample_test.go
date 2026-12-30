package sample

import "testing"

func TestMissingFeature(t *testing.T) { // want `missing required "feature"`
	t.Attr("title", "Refuse an expired session")
	t.Attr("category", "negative")
}

func TestWarningsOnly(t *testing.T) {
	t.Attr("feature", "Sessions")
	t.Run(t.Name(), func(t *testing.T) {})
}
