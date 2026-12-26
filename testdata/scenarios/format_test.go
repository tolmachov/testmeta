package scenarios

import (
	format "fmt"
	"net/http"
	"testing"
)

type language string

func (language) String() string { return "Positive: hidden" }

type number int

func (number) Format(format.State, rune) {}

func responseRows() []struct{ name string } {
	return []struct{ name string }{{"delay"}, {"timeout"}}
}

func TestFormattedRows(t *testing.T) {
	t.Attr("feature", "Payments")
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		for _, row := range responseRows() {
			t.Run(format.Sprintf("Boundary: HTTP_%d/%s", status, row.name), func(*testing.T) {})
		}
	}
	for _, seconds := range []int64{-1, 0, 2147483648} {
		t.Run(format.Sprintf("Boundary: %d seconds", seconds), func(*testing.T) {})
	}
	for _, paid := range []bool{false, true} {
		t.Run(format.Sprintf("Edge: paid first %t", paid), func(*testing.T) {})
	}
	for _, tc := range []struct{ raw language }{{"ru"}, { /*want title*/ "case1"}} {
		t.Run("Boundary: "+string(tc.raw), func(*testing.T) {})
		t.Run( /*want dynamic*/ format.Sprintf("Edge: %s", tc.raw), func(*testing.T) {})
	}
	for _, tc := range []struct {
		prefix, name string
		id           int
	}{
		{"Positive", "done", 1},
		{"Positive", "case",
			/*want title*/ 2},
	} {
		t.Run(format.Sprintf("%s: %s%d", tc.prefix, tc.name, tc.id), func(*testing.T) {})
	}
	for _, n := range []int{0,
		/*want dynamic*/ len(t.Name())} {
		t.Run(format.Sprintf("Edge: retries %d", n), func(*testing.T) {})
	}
	t.Run(format.Sprintf("Positive: 100%% paid"), func(*testing.T) {})
	t.Run( /*want title*/ format.Sprintf("Positive: case%d", 5), func(*testing.T) {})
	t.Run( /*want dynamic*/ format.Sprintf("Edge: %d", number(5)), func(*testing.T) {})
	t.Run( /*want dynamic*/ format.Sprintf("Edge: %03d", 5), func(*testing.T) {})
	t.Run( /*want dynamic*/ format.Sprintf(t.Name(), 5), func(*testing.T) {})
	t.Run(format.Sprintf("Edge: %s",
		/*want dynamic*/ t.Name()), func(*testing.T) {})
	t.Run( /*want dynamic*/ string([]byte("Edge: runtime")), func(*testing.T) {})
}

type localFormatter struct{}

func (localFormatter) Sprintf(string, ...any) string { return "case1" }

func TestCustomFormat(t *testing.T) {
	t.Attr("feature", "Payments")
	fmt := localFormatter{}
	t.Run( /*want dynamic*/ fmt.Sprintf("Positive: %d orders", 2), func(*testing.T) {})
}
