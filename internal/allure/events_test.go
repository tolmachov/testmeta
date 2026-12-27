package allure

import (
	"slices"
	"strings"
	"testing"
)

func TestReportHierarchy(t *testing.T) {
	t.Parallel()
	t.Attr("feature", "Allure reports")
	t.Attr("story", "Group concurrent Go tests")
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Attr("severity", "critical")
	t.Attr("given", "Parallel packages reuse test names.")
	t.Attr("when", "The converter receives nested tests with slashes.")
	t.Attr("then", "Each leaf inherits only its own parent metadata and retains a stable identity.")
	t.Attr("category", "edge")
	t.Attr("title", "Interleaved packages and slash names preserve the correct ancestry")

	const events = `
{"Package":"a","Action":"start"}
{"Package":"a","Action":"run","Test":"TestPay"}
{"Package":"a","Action":"attr","Test":"TestPay","Key":"title","Value":"Not inherited"}
{"Package":"a","Action":"attr","Test":"TestPay","Key":"feature","Value":"Gems"}
{"Package":"a","Action":"attr","Test":"TestPay","Key":"layer","Value":"unit"}
{"Package":"a","Action":"attr","Test":"TestPay","Key":"tag","Value":"money"}
{"Package":"a","Action":"run","Test":"TestPay/Edge:_retries"}
{"Package":"a","Action":"pause","Test":"TestPay/Edge:_retries"}
{"Package":"b","Action":"start"}
{"Package":"b","Action":"run","Test":"TestPay"}
{"Package":"b","Action":"attr","Test":"TestPay","Key":"title","Value":"Top up"}
{"Package":"b","Action":"pass","Test":"TestPay"}
{"Package":"b","Action":"pass"}
{"Package":"a","Action":"cont","Test":"TestPay/Edge:_retries"}
{"Package":"a","Action":"run","Test":"TestPay/Edge:_retries/Negative:_HTTP_429/503"}
{"Package":"a","Action":"attr","Test":"TestPay/Edge:_retries/Negative:_HTTP_429/503","Key":"tag","Value":"retry"}
{"Package":"a","Action":"attr","Test":"TestPay/Edge:_retries/Negative:_HTTP_429/503","Key":"layer","Value":"integration"}
{"Package":"a","Action":"pass","Test":"TestPay/Edge:_retries/Negative:_HTTP_429/503","Elapsed":0.25,"Time":"2026-01-01T00:00:01Z"}
{"Package":"a","Action":"run","Test":"TestPay/Edge:_retries/again"}
{"Package":"a","Action":"attr","Test":"TestPay/Edge:_retries/again","Key":"title","Value":"Replay"}
{"Package":"a","Action":"pass","Test":"TestPay/Edge:_retries/again"}
{"Package":"a","Action":"pass","Test":"TestPay/Edge:_retries"}
{"Package":"a","Action":"pass","Test":"TestPay"}
{"Package":"a","Action":"pass"}
{"Package":"empty","Action":"start"}
{"Package":"empty","Action":"skip"}`
	got, err := Convert(strings.NewReader(events))
	if err != nil || len(got) != 3 {
		t.Fatalf("results %v, error %v", got, err)
	}
	other, first, next := got[0], got[1], got[2]
	if other.Name != "Top up" || slices.Contains(other.Labels, Label{"feature", "Gems"}) {
		t.Fatal(other)
	}
	if first.Name != "retries › HTTP 429/503" || first.Stop-first.Start != 250 || first.Status != "passed" {
		t.Fatal(first)
	}
	for _, label := range []Label{{"feature", "Gems"}, {"layer", "integration"}, {"category", "negative"}, {"tag", "money"}, {"tag", "retry"}} {
		if !slices.Contains(first.Labels, label) {
			t.Errorf("missing %v in %v", label, first.Labels)
		}
	}
	if next.Name != "retries › Replay" || !slices.Contains(next.Labels, Label{"category", "edge"}) ||
		!slices.Contains(next.Labels, Label{"layer", "unit"}) || slices.Contains(next.Labels, Label{"tag", "retry"}) {
		t.Fatal(next)
	}
	again, err := Convert(strings.NewReader(events))
	if err != nil || first.HistoryID == "" || first.HistoryID != again[1].HistoryID || first.UUID == again[1].UUID || first.HistoryID == next.HistoryID {
		t.Fatalf("unstable identities: %v, %v", got, err)
	}
}

func TestReportFailures(t *testing.T) {
	t.Parallel()
	t.Attr("feature", "Allure reports")
	t.Attr("story", "Distinguish failed assertions from interrupted runs")
	t.Attr("layer", "unit")
	t.Attr("type", "reliability")
	t.Attr("severity", "critical")
	t.Attr("given", "A run includes failed assertions, a panic, a build error and a skip.")
	t.Attr("when", "The converter receives the terminal events.")
	t.Attr("then", "Each problem retains its cause without duplicating failed groups.")
	t.Attr("category", "negative")
	t.Attr("title", "Failures and skips keep their diagnostics without counting failed parents twice")

	got, err := Convert(strings.NewReader(`
{"Action":"build-output","ImportPath":"lib","Output":"bad import"}
{"Action":"build-fail","ImportPath":"lib"}
{"Action":"start","Package":"b"}
{"Action":"fail","Package":"b","FailedBuild":"lib"}
{"Action":"start","Package":"p"}
{"Action":"run","Package":"p","Test":"TestP"}
{"Action":"run","Package":"p","Test":"TestP/skip"}
{"Action":"output","Package":"p","Test":"TestP/skip","Output":"no database\n"}
{"Action":"skip","Package":"p","Test":"TestP/skip"}
{"Action":"run","Package":"p","Test":"TestP/fail"}
{"Action":"output","Package":"p","Test":"TestP/fail","OutputType":"frame","Output":"=== RUN"}
{"Action":"output","Package":"p","Test":"TestP/fail","OutputType":"error","Output":"wrong price\n"}
{"Action":"fail","Package":"p","Test":"TestP/fail"}
{"Action":"fail","Package":"p","Test":"TestP"}
{"Action":"fail","Package":"p"}
{"Action":"start","Package":"q"}
{"Action":"run","Package":"q","Test":"TestQ"}
{"Action":"run","Package":"q","Test":"TestQ/crash"}
{"Action":"fail","Package":"q","Test":"TestQ/crash"}
{"Action":"output","Package":"q","Test":"TestQ","Output":"panic: out of bounds\nstack\n"}
{"Action":"fail","Package":"q","Test":"TestQ"}
{"Action":"fail","Package":"q"}`))
	if err != nil || len(got) != 4 {
		t.Fatalf("results %v, error %v", got, err)
	}
	for i, want := range [][2]string{{"broken", "bad import"}, {"skipped", "no database"}, {"failed", "wrong price"}, {"broken", "panic: out of bounds"}} {
		if got[i].Status != want[0] || got[i].Details == nil || got[i].Details.Message != want[1] {
			t.Fatalf("result %d: %+v", i, got[i])
		}
	}
	if !strings.Contains(got[3].Details.Trace, "stack") || got[3].FullName != "q.TestQ/crash" {
		t.Fatal(got[3])
	}
}

func TestIncompleteStream(t *testing.T) {
	t.Parallel()
	t.Attr("feature", "Allure reports")
	t.Attr("story", "Reject incomplete input")
	t.Attr("layer", "unit")
	t.Attr("type", "reliability")
	t.Attr("severity", "critical")
	t.Attr("given", "The event stream is invalid or stops early.")
	t.Attr("when", "The converter reaches an invalid event or the end of input.")
	t.Attr("then", "It returns an error instead of reporting a successful run.")
	t.Attr("category", "negative")
	t.Attr("title", "Invalid or truncated streams never produce a green report")

	for _, in := range []string{"", "{", "{}", `{"Action":"pass","Package":"p"}`,
		`{"Action":"start","Package":"p"}{"Action":"run","Package":"p","Test":"TestA"}{"Action":"pass","Package":"p","Test":"TestA"}`,
		`{"Action":"start","Package":"p"}{"Action":"run","Package":"p","Test":"TestA"}{"Action":"pass","Package":"p"}`} {
		if _, err := Convert(strings.NewReader(in)); err == nil {
			t.Errorf("accepted %q", in)
		}
	}
}

func TestScenarioDescription(t *testing.T) {
	t.Parallel()
	t.Attr("feature", "Allure reports")
	t.Attr("story", "Describe business scenarios")
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Attr("severity", "normal")
	t.Attr("category", "positive")
	t.Attr("title", "Describe the scenario once and keep grouping labels unique")
	t.Attr("given", "Two payments share a precondition")
	t.Attr("when", "A subtest supplies its action and expected outcome")
	t.Attr("then", "Allure displays the complete scenario in the description")

	got, err := Convert(strings.NewReader(`
{"Package":"p","Action":"start"}
{"Package":"p","Action":"run","Test":"TestPay"}
{"Package":"p","Action":"attr","Test":"TestPay","Key":"feature","Value":"Gems"}
{"Package":"p","Action":"attr","Test":"TestPay","Key":"story","Value":"Credit gems"}
{"Package":"p","Action":"attr","Test":"TestPay","Key":"layer","Value":"unit"}
{"Package":"p","Action":"attr","Test":"TestPay","Key":"given","Value":"A paid charge"}
{"Package":"p","Action":"run","Test":"TestPay/Edge:_retry"}
{"Package":"p","Action":"attr","Test":"TestPay/Edge:_retry","Key":"then","Value":"No second credit"}
{"Package":"p","Action":"attr","Test":"TestPay/Edge:_retry","Key":"when","Value":"Telegram retries"}
{"Package":"p","Action":"pass","Test":"TestPay/Edge:_retry"}
{"Package":"p","Action":"pass","Test":"TestPay"}
{"Package":"p","Action":"pass"}`))
	if err != nil || len(got) != 1 {
		t.Fatalf("results %v, error %v", got, err)
	}
	r := got[0]
	if r.Description != "**Given** A paid charge\n\n**When** Telegram retries\n\n**Then** No second credit" {
		t.Fatalf("description %q", r.Description)
	}
	want := []Label{{"language", "go"}, {"framework", "testing"}, {"package", "p"}, {"category", "edge"}, {"feature", "Gems"}, {"layer", "unit"}, {"story", "Credit gems"}}
	if !slices.Equal(r.Labels, want) {
		t.Fatalf("labels %v, want %v", r.Labels, want)
	}
}

func TestParallelSlashSiblings(t *testing.T) {
	t.Parallel()
	t.Attr("feature", "Allure reports")
	t.Attr("story", "Group concurrent Go tests")
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Attr("severity", "critical")
	t.Attr("category", "edge")
	t.Attr("title", "A paused route test stays separate from a longer route")
	t.Attr("given", "Two parallel siblings have names that share a path prefix.")
	t.Attr("when", "The longer route starts while the shorter route is paused.")
	t.Attr("then", "Both results keep their own titles and inherit only their parent’s metadata.")

	got, err := Convert(strings.NewReader(`
{"Package":"p","Action":"start"}
{"Package":"p","Action":"run","Test":"TestRoutes"}
{"Package":"p","Action":"attr","Test":"TestRoutes","Key":"feature","Value":"Routes"}
{"Package":"p","Action":"run","Test":"TestRoutes/GET"}
{"Package":"p","Action":"attr","Test":"TestRoutes/GET","Key":"feature","Value":"Index"}
{"Package":"p","Action":"pause","Test":"TestRoutes/GET"}
{"Package":"p","Action":"run","Test":"TestRoutes/GET/sources"}
{"Package":"p","Action":"pause","Test":"TestRoutes/GET/sources"}
{"Package":"p","Action":"cont","Test":"TestRoutes/GET/sources"}
{"Package":"p","Action":"pass","Test":"TestRoutes/GET/sources"}
{"Package":"p","Action":"cont","Test":"TestRoutes/GET"}
{"Package":"p","Action":"pass","Test":"TestRoutes/GET"}
{"Package":"p","Action":"pass","Test":"TestRoutes"}
{"Package":"p","Action":"pass"}`))
	if err != nil || len(got) != 2 {
		t.Fatalf("results %v, error %v", got, err)
	}
	if got[0].Name != "GET/sources" || !slices.Contains(got[0].Labels, Label{"feature", "Routes"}) {
		t.Fatal(got[0])
	}
	if got[1].Name != "GET" || !slices.Contains(got[1].Labels, Label{"feature", "Index"}) {
		t.Fatal(got[1])
	}
}
