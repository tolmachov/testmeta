package testmeta

import (
	"go/scanner"
	"go/token"
	"os"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"
)

func analysisPass(t *testing.T, pattern string) *analysis.Pass {
	t.Helper()
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadSyntax | packages.NeedForTest, Tests: true}, pattern)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkgs {
		if p.IllTyped || len(p.Errors) > 0 {
			t.Fatal(p.Errors)
		}
		if p.ForTest != "" && p.ForTest == p.PkgPath {
			return &analysis.Pass{Fset: p.Fset, Files: p.Syntax, TypesInfo: p.TypesInfo, Pkg: p.Types,
				Report: func(d analysis.Diagnostic) { t.Errorf("unexpected diagnostic: %v", d) }}
		}
	}
	t.Fatal("missing test package")
	return nil
}

func TestAnalyzerDiagnostics(t *testing.T) {
	t.Attr("feature", "Static analysis")
	t.Attr("story", "Run the analyzer outside the CLI")
	t.Attr("severity", "critical")
	t.Attr("given", "Two tests share a callback with an invalid title.")
	t.Attr("when", "The analyzer visits both call sites.")
	t.Attr("then", "It reports the declaration once per pass.")
	t.Attr("layer", "integration")
	t.Attr("type", "functional")
	t.Attr("category", "edge")
	t.Attr("title", "Report a shared callback violation once per pass")
	pass := analysisPass(t, "./testdata/analysis")
	var got []analysis.Diagnostic
	pass.Report = func(d analysis.Diagnostic) { got = append(got, d) }
	pass.Analyzer = New(Policy{})
	if _, err := pass.Analyzer.Run(pass); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Category != "title" || got[0].Message != `non-descriptive scenario title "case1"` {
		t.Fatalf("expected one title violation from the shared callback, got %+v", got)
	}
}

func TestScenarioDiagnostics(t *testing.T) {
	t.Attr("feature", "Static analysis")
	t.Attr("story", "Locate violations on the original expressions")
	t.Attr("severity", "critical")
	t.Attr("given", "Source fixtures mark the expected diagnostics.")
	t.Attr("when", "The analyzer checks each package.")
	t.Attr("then", "Each violation points to the marked expression.")
	t.Attr("layer", "integration")
	t.Attr("type", "functional")
	t.Attr("category", "edge")
	t.Attr("title", "Check rules and source locations across nested scenarios")

	for _, tc := range []struct {
		pattern  string
		required []string
	}{
		{"./testdata/scenarios", []string{"feature", "title", "category"}},
		{"./testdata/classification", []string{"feature", "title", "category", "layer", "type"}},
		{"./cmd/testmeta/testdata/invalid", []string{"feature", "title", "category"}},
	} {
		pass := analysisPass(t, tc.pattern)
		want := expectedDiagnostics(t, pass)
		if len(want) == 0 {
			t.Fatalf("no expectations in %s", tc.pattern)
		}
		pass.Report = func(d analysis.Diagnostic) {
			k := expectation{d.Pos, d.Category}
			if want[k] == 0 {
				t.Errorf("%s: unexpected %s: %s", pass.Fset.Position(d.Pos), d.Category, d.Message)
				return
			}
			want[k]--
		}
		pass.Analyzer = New(Policy{Required: tc.required})
		if _, err := pass.Analyzer.Run(pass); err != nil {
			t.Fatal(err)
		}
		for k, n := range want {
			if n != 0 {
				t.Errorf("%s: missing %d x %s", pass.Fset.Position(k.pos), n, k.rule)
			}
		}
	}
}

type expectation struct {
	pos  token.Pos
	rule string
}

// A /*want ...*/ comment marks the next token. Multiple rules at the
// same token can include repeats, e.g. two missing required attributes.
func expectedDiagnostics(t *testing.T, pass *analysis.Pass) map[expectation]int {
	t.Helper()
	want := map[expectation]int{}
	for _, syntax := range pass.Files {
		file := pass.Fset.File(syntax.Pos())
		src, err := os.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}
		var scan scanner.Scanner
		scan.Init(file, src, nil, scanner.ScanComments)
		for {
			_, tok, lit := scan.Scan()
			if tok == token.EOF {
				break
			}
			rules, ok := strings.CutPrefix(lit, "/*want ")
			if tok != token.COMMENT || !ok {
				continue
			}
			pos, _, _ := scan.Scan()
			for _, rule := range strings.Fields(strings.TrimSuffix(rules, "*/")) {
				want[expectation{pos, rule}]++
			}
		}
	}
	return want
}
