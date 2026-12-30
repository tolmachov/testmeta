package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tolmachov/testmeta"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"
)

func lint(t *testing.T, want int, args ...string) []finding {
	t.Helper()
	var out bytes.Buffer
	code, err := run(append([]string{"-json"}, args...), &out, io.Discard)
	if err != nil || code != want {
		t.Fatalf("run %v: code %d, want %d, err %v, output %s", args, code, want, err, out.String())
	}
	var got []finding
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got == nil {
		t.Fatalf("expected JSON array: %s (%v)", out.String(), err)
	}
	return got
}

func at(t *testing.T, file, expr, level, rule, message string) finding {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	before, after, ok := strings.Cut(string(data), expr)
	if !ok || strings.Contains(after, expr) {
		t.Fatalf("expected one %q in %s", expr, file)
	}
	return finding{file, 1 + strings.Count(before, "\n"), len(before) - strings.LastIndexByte(before, '\n'), level, rule, message}
}

// Run the library directly, bypassing the CLI's package selection, graph
// traversal and output conversion. Only identical findings may collapse.
func checkFindings(t *testing.T, got []finding, policy testmeta.Policy, strict bool, patterns ...string) {
	t.Helper()
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadSyntax, Tests: true}, patterns...)
	if err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	var want []finding
	analyzer := testmeta.New(policy)
	for _, pkg := range pkgs {
		if pkg.IllTyped || len(pkg.Errors) > 0 {
			t.Fatalf("%s: %v", pkg.ID, pkg.Errors)
		}
		pass := &analysis.Pass{
			Analyzer: analyzer, Fset: pkg.Fset, Files: pkg.Syntax, Pkg: pkg.Types, TypesInfo: pkg.TypesInfo,
			Report: func(d analysis.Diagnostic) {
				pos := pkg.Fset.Position(d.Pos)
				path, err := filepath.Rel(cwd, pos.Filename)
				if err != nil {
					t.Fatal(err)
				}
				level := "error"
				if !strict && (d.Category == "recommended" || d.Category == "dynamic") {
					level = "warning"
				}
				want = append(want, finding{path, pos.Line, pos.Column, level, d.Category, d.Message})
			},
		}
		if _, err := analyzer.Run(pass); err != nil {
			t.Fatal(err)
		}
	}
	slices.SortFunc(want, func(a, b finding) int {
		return cmp.Or(
			cmp.Compare(a.File, b.File),
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Column, b.Column),
			cmp.Compare(a.Rule, b.Rule),
			cmp.Compare(a.Message, b.Message),
		)
	})
	want = slices.Compact(want)
	if !slices.Equal(got, want) {
		t.Errorf("JSON findings differ from analyzer: got %+v, want %+v", got, want)
	}
}

func TestAnalysis(t *testing.T) {
	t.Attr("feature", "Static analysis")
	t.Attr("story", "Check package tests without executing them")
	t.Attr("severity", "critical")
	t.Attr("given", "A package may contain internal and external tests.")
	t.Attr("when", "The CLI analyzes the selected packages.")
	t.Attr("then", "Findings identify the affected source without running test code.")
	t.Attr("layer", "integration")
	t.Attr("type", "functional")
	t.Run("Positive: inherited attributes and literal table rows pass strict validation", func(t *testing.T) {
		got := lint(t, 0, "-strict", "./testdata/valid")
		if len(got) != 0 {
			t.Fatalf("unexpected diagnostics: %+v", got)
		}
	})
	t.Run("Negative: violations include internal and external test packages", func(t *testing.T) {
		const pattern = "./testdata/invalid"
		got := lint(t, 1, pattern)
		checkFindings(t, got, testmeta.DefaultPolicy(), false, pattern)
		cases := filepath.Join("testdata", "invalid", "cases_test.go")
		typo := at(t, cases, `"severety"`, "error", "key", `unknown attribute "severety"; did you mean "severity"?`)
		if !slices.Contains(got, typo) {
			t.Errorf("missing %+v in %+v", typo, got)
		}
		file := filepath.Join("testdata", "invalid", "external_test.go")
		var external, want []finding
		for _, f := range got {
			if f.File == file {
				external = append(external, f)
			}
		}
		for _, key := range []string{"layer", "severity", "story", "type"} {
			want = append(want, at(t, file, "TestStandalone", "warning", "recommended", fmt.Sprintf("missing recommended %q", key)))
		}
		for _, key := range []string{"category", "feature", "title"} {
			want = append(want, at(t, file, "TestStandalone", "error", "required", fmt.Sprintf("missing required %q", key)))
		}
		if !slices.Equal(external, want) {
			t.Errorf("external diagnostics: got %+v, want %+v", external, want)
		}
	})
	t.Run("Edge: strict output retains errors and promotes warnings across packages", func(t *testing.T) {
		patterns := []string{"./testdata/invalid/...", "./testdata/computed/..."}
		got := lint(t, 1, append([]string{"-strict"}, patterns...)...)
		checkFindings(t, got, testmeta.DefaultPolicy(), true, patterns...)
	})
	t.Run("Positive: external tests see test-only exports without changing other packages", func(t *testing.T) {
		const pattern = "./testdata/variants/..."
		got := lint(t, 0, "-audit", pattern)
		checkFindings(t, got, testmeta.DefaultPolicy(), false, pattern)
		if len(got) == 0 {
			t.Fatal("expected diagnostics from the external test")
		}
	})
	t.Run("Positive: a package without tests returns an empty array", func(t *testing.T) {
		if got := lint(t, 0, "./testdata/notests"); len(got) != 0 {
			t.Fatalf("unexpected findings: %+v", got)
		}
	})
	t.Run("Edge: dynamic callbacks and names warn by default and fail under strict policy", func(t *testing.T) {
		got := lint(t, 0, "./testdata/computed")
		checkFindings(t, got, testmeta.DefaultPolicy(), false, "./testdata/computed")
		file := filepath.Join("testdata", "computed", "dynamic_test.go")
		want := []finding{
			at(t, file, `t.Name()`, "warning", "dynamic", "subtest name is computed; verify title and category at runtime"),
			at(t, file, `t.Name()`, "warning", "recommended", `missing recommended "layer"`),
			at(t, file, `t.Name()`, "warning", "recommended", `missing recommended "story"`),
			at(t, file, `t.Name()`, "warning", "recommended", `missing recommended "type"`),
			at(t, file, `child.Name()`, "warning", "dynamic", `verify computed value of "severity" at runtime`),
			at(t, file, `t.Run("Positive:`, "warning", "dynamic", "cannot resolve subtest callback; verify metadata at runtime"),
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
		for i := range want {
			want[i].Level = "error"
		}
		if strict := lint(t, 1, "-strict", "./testdata/computed"); !slices.Equal(strict, want) {
			t.Fatalf("strict: %+v, want %+v", strict, want)
		}
	})
}

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestDriver(t *testing.T) {
	t.Attr("feature", "CLI")
	t.Attr("story", "Enforce policy in CI")
	t.Attr("severity", "critical")
	t.Attr("given", "The caller chooses flags and input packages.")
	t.Attr("when", "The CLI loads the policy and analyzes the selection.")
	t.Attr("then", "The exit status distinguishes findings from invalid requests and tool errors.")
	t.Attr("layer", "integration")
	t.Attr("type", "functional")
	t.Run("Positive: audit reports violations without failing", func(t *testing.T) {
		const pattern = "./testdata/invalid"
		got := lint(t, 0, "-audit", pattern)
		checkFindings(t, got, testmeta.DefaultPolicy(), false, pattern)
		var out, want bytes.Buffer
		for _, f := range got {
			fmt.Fprintf(&want, "%s:%d:%d: %s [%s] %s\n", f.File, f.Line, f.Column, f.Level, f.Rule, f.Message)
		}
		code, err := run([]string{"-audit", pattern}, &out, io.Discard)
		if err != nil || code != 0 || out.String() != want.String() {
			t.Fatalf("audit: %d %v, got %q, want %q", code, err, out.String(), want.String())
		}
	})
	t.Run("Negative: audit still fails on configuration and package errors", func(t *testing.T) {
		for _, args := range [][]string{{"-audit", "-config", "missing.yml"}, {"-audit", "./testdata/missing"}, {"-audit", "./testdata/missing/..."}} {
			code, err := run(args, io.Discard, io.Discard)
			if code != 2 || err == nil {
				t.Errorf("%v: got %d %v", args, code, err)
			}
		}
	})
	t.Run("Negative: a broken import fails even when only external tests compile", func(t *testing.T) {
		for _, mode := range []string{"-audit", "-strict"} {
			code, err := run([]string{mode, "./testdata/externalonly"}, io.Discard, io.Discard)
			if code != 2 || err == nil || !strings.Contains(err.Error(), "missing") {
				t.Fatalf("%s: %d %v", mode, code, err)
			}
		}
	})
	t.Run("Negative: the flag parser reports errors once", func(t *testing.T) {
		var stderr bytes.Buffer
		code, err := run([]string{"-badflag"}, io.Discard, &stderr)
		if code != 2 || err != nil || strings.Count(stderr.String(), "-badflag") != 1 || !strings.Contains(stderr.String(), "Usage:") {
			t.Fatalf("flags: %d %v %s", code, err, stderr.String())
		}
		stderr.Reset()
		code, err = run([]string{"-help"}, io.Discard, &stderr)
		if code != 0 || err != nil || !strings.Contains(stderr.String(), "Usage:") {
			t.Fatalf("help: %d %v %s", code, err, stderr.String())
		}
	})
	t.Run("Negative: output failure takes priority over audit mode", func(t *testing.T) {
		for _, args := range [][]string{{"-audit", "./testdata/invalid"}, {"-audit", "-json", "./testdata/invalid"}} {
			code, err := run(args, failedWriter{}, io.Discard)
			if code != 2 || err != io.ErrClosedPipe {
				t.Fatalf("%v: %d %v", args, code, err)
			}
		}
	})
	t.Run("Positive: required keys can be changed without recompiling", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "testmeta.yml")
		if err := os.WriteFile(path, []byte("required: [issue]\nrecommended: []\n"), 0600); err != nil {
			t.Fatal(err)
		}
		got := lint(t, 1, "-config", path, "./testdata/valid")
		if len(got) != 6 {
			t.Fatalf("expected six leaves without issue: %+v", got)
		}
		checkFindings(t, got, testmeta.Policy{Required: []string{"issue"}}, false, "./testdata/valid")
	})
}

func TestOutputMode(t *testing.T) {
	t.Attr("feature", "CLI")
	t.Attr("story", "Combine diagnostics from multiple packages")
	t.Attr("severity", "critical")
	t.Attr("given", "Several packages report diagnostics at the same location.")
	t.Attr("when", "The driver formats their combined findings.")
	t.Attr("then", "Each distinct diagnostic appears once.")
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Attr("category", "edge")
	t.Attr("title", "Preserve distinct messages and collapse identical findings in every mode")
	a := finding{File: "a.go", Line: 1, Column: 2, Rule: "dynamic", Message: "first"}
	b := a
	b.Message = "second"
	c := a
	c.Column = 10
	d := a
	d.File = "b.go"
	d.Column = 1
	for _, tc := range []struct {
		strict, audit bool
		level         string
		code          int
	}{
		{false, false, "warning", 0},
		{false, true, "warning", 0},
		{true, false, "error", 1},
		{true, true, "error", 0},
	} {
		for _, asJSON := range []bool{false, true} {
			var out bytes.Buffer
			mode := outputMode{strict: tc.strict, audit: tc.audit, json: asJSON}
			code, err := mode.write(&out, []finding{d, c, b, a, b})
			if err != nil || code != tc.code {
				t.Fatalf("mode %+v: code %d, want %d, err %v", mode, code, tc.code, err)
			}
			if asJSON {
				var got []finding
				want := []finding{a, b, c, d}
				for i := range want {
					want[i].Level = tc.level
				}
				if err := json.Unmarshal(out.Bytes(), &got); err != nil || !slices.Equal(got, want) {
					t.Errorf("mode %+v: got %q, want %+v", mode, out.String(), want)
				}
			} else {
				want := fmt.Sprintf("a.go:1:2: %[1]s [dynamic] first\na.go:1:2: %[1]s [dynamic] second\n"+
					"a.go:1:10: %[1]s [dynamic] first\nb.go:1:1: %[1]s [dynamic] first\n", tc.level)
				if out.String() != want {
					t.Errorf("mode %+v: got %q, want %q", mode, out.String(), want)
				}
			}
		}
	}
}
