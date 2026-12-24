// Command testmeta checks Go test metadata in the selected packages.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tolmachov/testmeta"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/packages"
)

func main() {
	code, err := run(os.Args[1:], os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testmeta:", err)
		os.Exit(2)
	}
	os.Exit(code)
}

type finding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Level   string `json:"level"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

func run(args []string, out, stderr io.Writer) (int, error) {
	flags := flag.NewFlagSet("testmeta", flag.ContinueOnError)
	flags.SetOutput(stderr)
	config := flags.String("config", "", "YAML policy file")
	audit := flags.Bool("audit", false, "report findings without failing; configuration and load errors still fail")
	strict := flags.Bool("strict", false, "treat warnings as errors")
	asJSON := flags.Bool("json", false, "write a JSON array")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: testmeta [flags] [packages...] (default: .)")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0, nil
		}
		return 2, err
	}
	policy := testmeta.DefaultPolicy()
	if *config != "" {
		data, err := os.ReadFile(*config)
		if err != nil {
			return 2, err
		}
		policy, err = testmeta.ReadPolicy(bytes.NewReader(data))
		if err != nil {
			return 2, err
		}
	}
	patterns := flags.Args()
	if len(patterns) == 0 {
		patterns = []string{"."}
	}
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.LoadSyntax | packages.NeedForTest, Tests: true,
	}, patterns...)
	if err != nil {
		return 2, err
	}
	if len(pkgs) == 0 {
		return 2, fmt.Errorf("no packages matched %s", strings.Join(patterns, " "))
	}
	var tests []*packages.Package
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			return 2, p.Errors[0]
		}
		if p.ForTest != "" && (p.PkgPath == p.ForTest || p.PkgPath == p.ForTest+"_test") {
			tests = append(tests, p)
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return 2, err
	}
	graph, err := checker.Analyze([]*analysis.Analyzer{testmeta.New(policy)}, tests, nil)
	if err != nil {
		return 2, err
	}
	results := []finding{}
	code := 0
	for _, root := range graph.Roots {
		if root.Err != nil {
			return 2, root.Err
		}
		for _, d := range root.Diagnostics {
			pos := root.Package.Fset.Position(d.Pos)
			path, err := filepath.Rel(cwd, pos.Filename)
			if err != nil {
				path = pos.Filename
			}
			level := "error"
			if !*strict && testmeta.IsWarning(d.Category) {
				level = "warning"
			} else if !*audit {
				code = 1
			}
			results = append(results, finding{path, pos.Line, pos.Column, level, d.Category, d.Message})
		}
	}
	slices.SortFunc(results, func(a, b finding) int {
		if a.File != b.File {
			return strings.Compare(a.File, b.File)
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		if a.Column != b.Column {
			return a.Column - b.Column
		}
		if a.Rule != b.Rule {
			return strings.Compare(a.Rule, b.Rule)
		}
		return strings.Compare(a.Message, b.Message)
	})
	results = slices.Compact(results)
	if *asJSON {
		return code, json.NewEncoder(out).Encode(results)
	}
	for _, r := range results {
		if _, err := fmt.Fprintf(out, "%s:%d:%d: %s [%s] %s\n", r.File, r.Line, r.Column, r.Level, r.Rule, r.Message); err != nil {
			return 2, err
		}
	}
	return code, nil
}
