package scenarios

import "testing"

func TestReceivers(t *testing.T) {
	(*t).Helper()
	(*testing.T).Attr(t, "feature", "Storage")
	(*t).Attr("story", "Restore")
	(*t).Run( /*want required title*/ "case1", func(*testing.T) {})
	(*testing.T).Run(t, "Edge: retry", func(child *testing.T) {
		(*child).Attr("layer",
			/*want value*/ "fast")
		(*testing.T).Attr(child, "severity",
			/*want value*/ "urgent")
		(*testing.T).Run(t, "case2", func(*testing.T) {})
	})
	/*want placement*/ (*t).Attr("tag", "late")
}

func checkLayer[T any](t *testing.T) {
	t.Attr("layer",
		/*want value*/ "fast")
}

func checkPair[A, B any](t *testing.T) {
	t.Run( /*want title*/ "case2", func(*testing.T) {})
}

func makeCheck[T any]() func(*testing.T) {
	return func(t *testing.T) {
		t.Attr("severity",
			/*want value*/ "urgent")
	}
}

func TestGenericCallbacks(t *testing.T) {
	t.Attr("feature", "Storage")
	t.Run("Edge: retry", checkLayer[int])
	t.Run("Positive: restore", checkPair[int, string])
	t.Run("Negative: expired", makeCheck[int]())
	t.Run("Edge: typed handle", typedCheck[*testing.T]())
	callbacks := []func(*testing.T){checkLayer[int]}
	/*want dynamic*/ t.Run("Positive: indexed", callbacks[0])
}

func typedCheck[T interface{ Attr(string, string) }]() func(T) {
	return func(t T) {
		t.Attr("layer",
			/*want value*/ "fast")
	}
}

func forwardedAttr(t *testing.T) (*testing.T, string, string) {
	return t, "bogus", "x"
}

func forwardedRun(t *testing.T) (*testing.T, string, func(*testing.T)) {
	return t, "case1", func(child *testing.T) { child.Attr("layer", "fast") }
}

func TestMethodTuple(t *testing.T) {
	/*want key*/ (*testing.T).Attr(forwardedAttr(t))
	/*want dynamic*/ (*testing.T).Run(forwardedRun(t))
	/*want key placement*/ (*testing.T).Attr(forwardedAttr(t))
}

type unrelated struct{}

func (unrelated) Run(string, func(*testing.T))        {}
func (unrelated) Attr(string, string)                 {}
func otherRun() (unrelated, string, func(*testing.T)) { return unrelated{}, "case1", nil }
func otherAttr() (unrelated, string, string)          { return unrelated{}, "layer", "fast" }

func TestUnrelatedTuple(t *testing.T) {
	t.Attr("feature", "Transfers")
	t.Attr("title", "Check unrelated methods")
	t.Attr("category", "positive")
	unrelated.Attr(otherAttr())
	unrelated.Run(otherRun())
}
