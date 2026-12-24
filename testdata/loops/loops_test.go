package loops

import "testing"

func TestLoops(t *testing.T) {
	names := []string{"first", "second", "third"}
	for _, row := range names {
		t.Log(row)
		t.Run("Positive: check result", checkResult)
	}
	for _, row := range names {
		t.Run("Edge: "+row, func(t *testing.T) { t.Attr("title", "case1") })
	}
	for _, row := range names {
		row := row
		t.Run("Negative: retry", func(t *testing.T) {
			t.Attr("layer", row)
		})
	}
	for _, row := range names {
		t.Run("Edge: unknown key", func(t *testing.T) {
			t.Attr("typo", row)
		})
	}
	for _, a := range []string{"A", "B"} {
		for _, b := range []string{"C", "D"} {
			for _, c := range []string{"E", "F"} {
				t.Run("Positive: "+a+b+c, checkNested)
			}
		}
	}
}

func checkResult(t *testing.T) {
	t.Attr("category", "negative")
}

func checkNested(t *testing.T) {
	t.Attr("layer", "unit")
	t.Attr("layer", "integration")
}
