package classification

import "testing"

func TestClassification(t *testing.T) {
	t.Attr("feature", "Transfers")
	t.Attr("story", "Retry a transfer")
	t.Attr("severity", "critical")
	t.Attr("given", "A transfer has an existing payment record.")
	t.Attr("when", "The client retries the transfer.")
	t.Attr("then", "The transfer cannot debit the account twice.")
	t.Attr("layer", "integration")
	t.Attr("type", "functional")
	t.Attr("tag", "regression")
	t.Attr("tag", "money")
	t.Run("Boundary: maximum amount", func(t *testing.T) {
		t.Attr("layer", "e2e")
		t.Attr("type", "security")
		/*want duplicate*/ t.Attr("type", "functional")
	})
	t.Run( /*want required*/ "Stress: simultaneous retries", func(*testing.T) {})
	t.Run( /*want required*/ "Integration: retry", func(*testing.T) {})
	t.Run("Reject expired credentials", func(t *testing.T) {
		t.Attr("category",
			/*want value*/ "integration")
		t.Attr("type",
			/*want value*/ "negative")
	})
	t.Run("Concurrent retries", func(t *testing.T) {
		t.Attr("category",
			/*want value*/ "stress")
		t.Attr("type", "performance")
		t.Attr("tag", "stress")
		t.Attr("tag", "concurrency")
	})
	t.Run("Edge: retry after recovery", func(t *testing.T) {
		t.Attr("type",
			/*want dynamic*/ t.Name())
	})
}
