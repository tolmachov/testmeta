package scenarios

import "testing"

func pair() (string, func(*testing.T)) { return "Positive: works", func(*testing.T) {} }
func attr() (string, string)           { return "tag", "money" }

func TestForward(t *testing.T) {
	/*want key*/ t.Attr(attr())
	/*want dynamic*/ t.Run(pair())
	/*want key placement*/ (*t).Attr(attr())
}

func TestNames(t *testing.T) {
	const feature = "Payments"
	type amount int
	(t.Attr("feature", feature))
	t.Attr("title",
		/*want title*/ "case1")
	t.Run( /*want value*/ "Positive: one\ntwo", func(*testing.T) {})
	t.Run("Positive: one\ntwo", func(t *testing.T) { t.Attr("title", "Pay by card") })
	t.Run("Positive: first", badTitle)
	t.Run("Negative: second", badTitle)
	t.Run("Positive: blank", func(t *testing.T) {
		t.Attr("title",
			/*want value*/ "   ")
	})
	t.Run( /*want dynamic*/ t.Name(), func(t *testing.T) {
		t.Attr("title", "Refund")
		t.Attr("category", "negative")
	})
	t.Run( /*want dynamic*/ t.Name(), func(t *testing.T) {
		t.Run("4.99", func(*testing.T) {})
		t.Run("Default amount", func(*testing.T) {})
		t.Run( /*want title*/ "case1", func(*testing.T) {})
	})
	t.Run("Positive: charged", func(t *testing.T) {
		t.Attr("severity", "normal")
		if t.Name() != "" {
			/*want placement*/ t.Attr("category",
				/*want category*/ "negative")
			/*want duplicate placement*/ t.Attr("severity", "minor")
		}
	})
	t.Run("Edge: recursion", recursive)
}

func recursive(t *testing.T) {
	/*want dynamic*/ t.Run("again", recursive)
}

func badTitle(t *testing.T) {
	t.Attr("title",
		/*want title*/ "case2")
}

func TestConditional(t *testing.T) {
	t.Attr("feature", "Users")
	t.Run( /*want required*/ "Check access", func(t *testing.T) {
		if t.Name() != "" {
			/*want placement*/ t.Attr("category", "positive")
			/*want duplicate placement*/ t.Attr("category", "negative")
		} else {
			/*want placement*/ t.Attr("category", "edge")
		}
	})
}

func TestParameters(t *testing.T) {
	t.Attr("feature", "Prices")
	switch {
	case t.Run("Boundary: prices", func(t *testing.T) {
		t.Run("4.99", func(*testing.T) {})
		t.Run("Default price", func(t *testing.T) {
			t.Attr("title",
				/*want title*/ "4.99")
		})
		t.Run( /*want title*/ "#1", func(*testing.T) {})
		t.Run( /*want title*/ "???1", func(*testing.T) {})
	}):
	}
}

func TestMultilineNames(t *testing.T) {
	t.Attr("feature", "Sales")
	t.Attr("category", "positive")
	t.Run( /*want value*/ "Positive\n: valid", func(*testing.T) {})
	t.Run( /*want value*/ "Positive:\r\nvalid", func(*testing.T) {})
	t.Run( /*want value*/ "valid\n", func(*testing.T) {})
}
