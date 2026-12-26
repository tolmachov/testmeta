package scenarios

import "testing"

func TestRefundDescription(t *testing.T) {
	t.Attr("feature", "Refunds")
	t.Attr("given", "A charge has been paid")
	t.Run("Positive: refund once", func(t *testing.T) {
		t.Attr("when", "The refund is requested")
		t.Attr("then", "The customer gets their money back")
	})
	t.Run( /*want scenario*/ "Edge: refund twice", func(t *testing.T) {
		t.Attr("when", "The refund is requested twice")
	})
	t.Run("Negative: invalid description", func(t *testing.T) {
		t.Attr("when",
			/*want value*/ " ")
		t.Attr("then", "There is no refund")
		/*want duplicate*/ t.Attr("then", "Another expectation")
	})
}

func TestSeverityDescription(t *testing.T) {
	t.Attr("feature", "Payments")
	t.Attr("severity", "critical")
	t.Run( /*want scenario*/ "Negative: missing description", func(*testing.T) {})
	t.Run("Positive: optional description", func(t *testing.T) {
		t.Attr("severity", "normal")
	})
	t.Run("Positive: shared context", func(t *testing.T) {
		t.Attr("given", "A payment is due")
		t.Attr("when", "The bank confirms payment")
		t.Run("Positive: payment recorded", func(t *testing.T) {
			t.Attr("then", "The balance increases once")
		})
		t.Run( /*want scenario*/ "Negative: missing outcome", func(*testing.T) {})
	})
}

func TestSeverityOverride(t *testing.T) {
	t.Attr("feature", "Payments")
	t.Attr("severity", "normal")
	t.Run( /*want scenario*/ "Edge: concurrent confirmations", func(t *testing.T) {
		t.Attr("severity", "blocker")
	})
	t.Run("Positive: view receipt", func(*testing.T) {})
}
