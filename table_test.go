package testmeta

import (
	"go/token"
	"maps"
	"testing"
)

func TestTableExpansion(t *testing.T) {
	t.Attr("feature", "Table analysis")
	t.Attr("story", "Skip repeated checks independent of row data")
	t.Attr("severity", "critical")
	t.Attr("given", "A range table contains several rows.")
	t.Attr("when", "The analyzer determines which expressions depend on the row.")
	t.Attr("then", "Only uses that affect scenario metadata require another visit.")
	t.Attr("layer", "integration")
	t.Attr("type", "performance")
	t.Attr("category", "edge")
	t.Attr("tag", "stress")
	t.Attr("title", "Only names and accepted attributes trigger repeated visits")

	pass := analysisPass(t, "./testdata/loops")
	// Each loop emits a distinct rule from inside its callback. Count
	// before deduplication so extra visits cannot hide behind identical output.
	got := map[string]int{}
	newChecker(pass, Policy{}, func(_ token.Pos, rule, _ string, _ ...any) { got[rule]++ }).check()
	want := map[string]int{
		"category":  1, // The row only appears in a log.
		"title":     3, // The name uses the row.
		"value":     3, // A recognized attribute reads the row.
		"key":       1, // A rejected key skips its value.
		"duplicate": 8, // Three nested tables with two rows each.
	}
	if !maps.Equal(got, want) {
		t.Fatalf("callback diagnostics before deduplication: got %v, want %v", got, want)
	}
}
