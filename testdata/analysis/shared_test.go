package analysis

import "testing"

func TestShared(t *testing.T) {
	t.Run("Positive: approved", shared)
	t.Run("Negative: declined", shared)
}

func shared(t *testing.T) {
	t.Attr("title", "case1")
}
