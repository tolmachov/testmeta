package invalid

import "testing"

func TestBasics(t *testing.T) {
	t.Attr("severety", "high")
	t.Attr("severity", "high")
	t.Attr("layer", "fast")
	t.Attr("story", "  ")
	t.Attr("story", "valid")
	t.Attr("tag", "two\nlines")
	t.Log("start")
	t.Attr("epic", "Accounting")
	t.Run("case1", func(*testing.T) {})
}

func TestIsolation(t *testing.T) {
	t.Attr("feature", "Payment")
	t.Attr("severity", "normal")
	t.Attr("story", "Refund")
	t.Run("Positive: credited", func(t *testing.T) {
		t.Attr("category", "negative")
	})
	t.Run("Reject missing funds", func(*testing.T) {})
	t.Run("Negative: ", func(*testing.T) {})
}

func TestTable(t *testing.T) {
	t.Attr("feature", "Payment")
	t.Attr("severity", "normal")
	t.Attr("story", "Refund")
	for _, row := range []struct{ Name, Severity string }{
		{"Positive: credit refund", "normal"},
		{"case2", "urgent"},
		{Name: "Edge: handle duplicate"},
	} {
		t.Run(row.Name, func(t *testing.T) { t.Attr("severity", row.Severity) })
	}
}
