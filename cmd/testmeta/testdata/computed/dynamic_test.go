package computed

import "testing"

func TestDynamic(t *testing.T) {
	t.Attr("feature", "Users")
	t.Run(t.Name(), func(child *testing.T) {
		child.Attr("severity", child.Name())
	})
	t.Run("Positive: selects a user", selectTest())
}

func selectTest() func(*testing.T) {
	f := func(t *testing.T) {}
	return f
}
