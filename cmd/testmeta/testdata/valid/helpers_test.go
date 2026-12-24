package valid

import "testing"

func checkPrices(t *testing.T) {
	t.Attr("severity", "normal")
	for _, p := range []string{"4.99", "-1"} {
		t.Run(p, func(t *testing.T) { t.Parallel() })
	}
}

func refuses(currency string) func(*testing.T) {
	return func(child *testing.T) {
		child.Attr("issue", "PAY-1")
		child.Log(currency)
	}
}

type suite struct{}

func (suite) runTest(child *testing.T) {
	child.Attr("title", "Recover an interrupted payment")
	child.Attr("category", "edge")
	child.Attr("issue", "PAY-2")
}

func TestMethod(t *testing.T) {
	t.Attr("feature", "Recovery")
	t.Attr("severity", "normal")
	t.Attr("layer", "integration")
	t.Attr("type", "reliability")
	t.Attr("story", "Resume checkout")
	t.Run("case1", suite{}.runTest)
}
