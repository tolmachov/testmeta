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
