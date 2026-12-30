// Command testmeta checks Go test metadata in the selected packages.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/tolmachov/testmeta"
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

type outputMode struct {
	strict, audit, json bool
}

func run(args []string, out, stderr io.Writer) (int, error) {
	if len(args) > 0 && args[0] == "allure" {
		return runAllure(args[1:], os.Stdin, out, stderr)
	}
	flags := flag.NewFlagSet("testmeta", flag.ContinueOnError)
	flags.SetOutput(stderr)
	config := flags.String("config", "", "YAML policy file")
	var mode outputMode
	flags.BoolVar(&mode.audit, "audit", false, "report findings without failing; configuration and load errors still fail")
	flags.BoolVar(&mode.strict, "strict", false, "treat warnings as errors")
	flags.BoolVar(&mode.json, "json", false, "write a JSON array")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: testmeta [flags] [packages...] (default: .)")
		_, _ = fmt.Fprintln(stderr, "       testmeta allure [flags] [events.jsonl]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0, nil
		}
		return 2, nil // FlagSet has already printed the error and usage.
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
	results, err := analyze(patterns, testmeta.New(policy))
	if err != nil {
		return 2, err
	}
	return mode.write(out, results)
}

func (m outputMode) write(out io.Writer, results []finding) (int, error) {
	code := 0
	for i := range results {
		if !m.strict && testmeta.IsWarning(results[i].Rule) {
			results[i].Level = "warning"
		} else {
			results[i].Level = "error"
			if !m.audit {
				code = 1
			}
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
	if m.json {
		if err := json.NewEncoder(out).Encode(results); err != nil {
			return 2, err
		}
		return code, nil
	}
	for _, r := range results {
		if _, err := fmt.Fprintf(out, "%s:%d:%d: %s [%s] %s\n", r.File, r.Line, r.Column, r.Level, r.Rule, r.Message); err != nil {
			return 2, err
		}
	}
	return code, nil
}
