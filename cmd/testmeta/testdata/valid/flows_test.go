package valid

import tt "testing"

const area = "Payments"

type fixture struct{}

func (fixture) Attr(string, string)     {}
func (fixture) Run(string, func(*tt.T)) {}

func TestPayments(root *tt.T) {
	root.Parallel()
	root.Attr("feature", area)
	root.Attr("severity", "critical")
	root.Attr("given", "A customer submits a payment.")
	root.Attr("when", "The service validates the price and currency.")
	root.Attr("then", "Only a supported currency with an exact price can be credited.")
	root.Attr("layer", "integration")
	root.Attr("type", "functional")
	root.Attr("story", "Check prices")
	root.Attr("tag", "ledger")
	root.Attr("tag", "cards")
	root.Run("Boundary: accept exact prices", checkPrices)
	root.Run("Negative: reject invalid currency", refuses("BTC"))
	root.Run("Positive: accept deposits", func(*tt.T) { panic("analyzer executed a test") })
}

func TestSingle(t *tt.T) {
	t.Helper()
	t.Attr("feature", "Console")
	t.Attr("story", "Sign-in")
	t.Attr("severity", "normal")
	t.Attr("layer", "e2e")
	t.Attr("type", "security")
	t.Attr("title", "Access requires a session")
	t.Attr("category", "negative")
	var f fixture
	f.Attr("typo", "")
	f.Run("case1", func(*tt.T) {})
}

func Testable(t *tt.T)       {}
func BenchmarkTrial(b *tt.B) {}
