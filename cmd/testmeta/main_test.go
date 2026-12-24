package main

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"testing"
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

func TestAnalysis(t *testing.T) {
	t.Attr("feature", "Static analysis")
	t.Attr("story", "Check package tests without executing them")
	t.Attr("severity", "critical")
	t.Run("Positive: inherited attributes and literal table rows pass strict validation", func(t *testing.T) {
		got := lint(t, 0, "-strict", "./testdata/valid")
		if len(got) != 0 {
			t.Fatalf("unexpected diagnostics: %+v", got)
		}
	})
	t.Run("Negative: violations include external packages and point to the offending rows", func(t *testing.T) {
		got := lint(t, 1, "./testdata/invalid")
		counts := map[string]int{}
		byLine := map[int][]string{}
		for _, f := range got {
			counts[f.Rule]++
			if filepath.Base(f.File) == "cases_test.go" {
				byLine[f.Line] = append(byLine[f.Line], f.Rule)
			}
			if (f.Level == "warning") != (f.Rule == "recommended") || f.Column < 1 {
				t.Errorf("bad diagnostic %+v", f)
			}
		}
		want := map[string]int{"key": 1, "value": 6, "duplicate": 1, "placement": 1, "required": 8, "title": 2, "category": 1, "recommended": 2}
		if !maps.Equal(counts, want) {
			t.Errorf("got %v, want %v: %+v", counts, want, got)
		}
		for line, rule := range map[int]string{22: "category", 24: "required", 25: "required", 35: "value"} {
			if len(byLine[line]) != 1 || byLine[line][0] != rule {
				t.Errorf("line %d: %v, want %s", line, byLine[line], rule)
			}
		}
		if len(byLine[34]) != 3 || len(byLine[33]) != 0 {
			t.Errorf("unexpected table diagnostics: %v", byLine)
		}
	})
	t.Run("Edge: dynamic callbacks and names warn by default and fail under strict policy", func(t *testing.T) {
		got := lint(t, 0, "./testdata/computed")
		if len(got) != 4 {
			t.Fatalf("got %+v", got)
		}
		for _, f := range got {
			if f.Level != "warning" {
				t.Errorf("unexpected severity: %+v", f)
			}
		}
		strict := lint(t, 1, "-strict", "./testdata/computed")
		for _, f := range strict {
			if f.Level != "error" {
				t.Errorf("unexpected strict severity: %+v", f)
			}
		}
	})
}

func TestDriver(t *testing.T) {
	t.Attr("feature", "CLI")
	t.Attr("story", "Enforce policy in CI")
	t.Attr("severity", "critical")
	t.Run("Integration: audit reports violations without failing", func(t *testing.T) {
		var out bytes.Buffer
		code, err := run([]string{"-audit", "./testdata/invalid"}, &out, io.Discard)
		if err != nil || code != 0 || out.Len() == 0 {
			t.Fatalf("audit: %d %v, %d bytes", code, err, out.Len())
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
	t.Run("Positive: required keys can be changed without recompiling", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "testmeta.yml")
		if err := os.WriteFile(path, []byte("required: [issue]\nrecommended: []\n"), 0600); err != nil {
			t.Fatal(err)
		}
		got := lint(t, 1, "-config", path, "./testdata/valid")
		if len(got) != 6 {
			t.Fatalf("expected six leaves without issue: %+v", got)
		}
		for _, f := range got {
			if f.Rule != "required" {
				t.Errorf("unexpected rule: %+v", f)
			}
		}
	})
}
