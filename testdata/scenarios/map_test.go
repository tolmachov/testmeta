package scenarios

import (
	"fmt"
	"testing"
)

func TestMapNames(t *testing.T) {
	t.Attr("feature", "Storage")
	cases := map[string]int{
		"Positive: loaded": 1,
		/*want required title*/ "case1": 2,
	}
	for name := range cases {
		t.Run(name, func(*testing.T) {})
	}
	for _, tc := range map[int]struct{ name string }{
		1: {name: "Edge: empty"},
		2: {name: /*want required title*/ "case2"},
	} {
		t.Run(tc.name, func(*testing.T) {})
	}
	for amount, unit := range map[int]string{123: "micros", 456: "cents"} {
		t.Run(fmt.Sprintf("Boundary: %d %s", amount, unit), func(*testing.T) {})
	}
	changed := map[string]int{"Edge: first": 1}
	changed[t.Name()] = 2
	for name := range changed {
		t.Run( /*want dynamic*/ name, func(*testing.T) {})
	}
	for name := range map[string]int{"Positive: first": 1} {
		name = t.Name()
		t.Run( /*want dynamic*/ name, func(*testing.T) {})
	}
}
