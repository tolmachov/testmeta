package invalid

import "testing"

func TestBasics(t *testing.T) {
	t.Attr( /*want key*/ "severety", "high")
	t.Attr("severity",
		/*want value*/ "high")
	t.Attr("layer",
		/*want value*/ "fast")
	t.Attr("type", "functional")
	t.Attr("story",
		/*want value*/ "  ")
	/*want duplicate*/ t.Attr("story", "valid")
	t.Attr("tag",
		/*want value*/ "two\nlines")
	t.Log("start")
	/*want placement*/ t.Attr("epic", "Accounting")
	t.Run( /*want required required title*/ "case1", func(*testing.T) {})
}

func TestIsolation(t *testing.T) {
	t.Attr("feature", "Payment")
	t.Attr("severity", "normal")
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Attr("story", "Refund")
	t.Run("Positive: credited", func(t *testing.T) {
		t.Attr("category",
			/*want category*/ "negative")
	})
	t.Run( /*want required*/ "Reject missing funds", func(*testing.T) {})
	t.Run( /*want required*/ "Negative: ", func(*testing.T) {})
}

func TestTable(t *testing.T) {
	t.Attr("feature", "Payment")
	t.Attr("severity", "normal")
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Attr("story", "Refund")
	for _, row := range []struct{ Name, Severity string }{
		{"Positive: credit refund", "normal"},
		{ /*want required title*/ "case2",
			/*want value*/ "urgent"},
		/*want value*/ {Name: "Edge: handle duplicate"},
	} {
		t.Run(row.Name, func(t *testing.T) { t.Attr("severity", row.Severity) })
	}
}
