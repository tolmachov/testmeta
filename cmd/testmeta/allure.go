package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/tolmachov/testmeta/internal/allure"
)

func runAllure(args []string, in io.Reader, out, stderr io.Writer) (int, error) {
	f := flag.NewFlagSet("testmeta allure", flag.ContinueOnError)
	f.SetOutput(stderr)
	dir := f.String("o", "", "new or empty results directory (default allure-results unless -html is set)")
	html := f.String("html", "", "write standalone HTML using Allure 3 on PATH")
	name := f.String("name", "Go tests", "HTML report name")
	history := f.String("history", "", "Allure 3 history JSONL to read and update with -html")
	limit := f.Int("history-limit", 5, "maximum runs to retain with -history")
	base := f.String("history-base-url", "", "published report directory URL for future History links")
	f.Usage = func() {
		fmt.Fprintln(stderr, "Usage: testmeta allure [flags] [events.jsonl] (default: stdin)")
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0, nil
		}
		return 2, nil
	}
	var limitSet bool
	f.Visit(func(f *flag.Flag) {
		if f.Name == "history-limit" {
			limitSet = true
		}
	})
	switch {
	case *history != "" && *html == "":
		return 2, fmt.Errorf("-history requires -html")
	case *history == "" && (*base != "" || limitSet):
		return 2, fmt.Errorf("-history-base-url and -history-limit require -history")
	case *limit < 2:
		return 2, fmt.Errorf("-history-limit must be at least 2")
	}
	if f.NArg() > 1 {
		f.Usage()
		return 2, nil
	}
	if f.NArg() == 1 && f.Arg(0) != "-" {
		file, err := os.Open(f.Arg(0))
		if err != nil {
			return 2, err
		}
		defer file.Close()
		in = file
	}
	results, err := allure.Convert(in)
	if err != nil {
		return 2, err
	}

	var tmp string
	if *html != "" {
		tmp, err = os.MkdirTemp("", "testmeta-allure-*")
		if err != nil {
			return 2, err
		}
		defer os.RemoveAll(tmp)
		if *dir == "" {
			*dir = filepath.Join(tmp, "results")
		}
	} else if *dir == "" {
		*dir = "allure-results"
	}
	if err := writeResults(*dir, results); err != nil {
		return 2, err
	}
	if *html != "" {
		if err := render(tmp, *dir, *html, *name, *history, *base, *limit, stderr); err != nil {
			return 2, err
		}
	}
	count := map[string]int{}
	for _, r := range results {
		count[r.Status]++
	}
	fmt.Fprintf(out, "%d results: %d passed, %d failed, %d broken, %d skipped\n",
		len(results), count["passed"], count["failed"], count["broken"], count["skipped"])
	if count["failed"]+count["broken"] > 0 {
		return 1, nil
	}
	return 0, nil
}

func writeResults(dir string, results []*allure.Result) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(files) != 0 {
		return fmt.Errorf("results directory %q is not empty", dir)
	}
	for _, r := range results {
		data, err := json.Marshal(r)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, r.UUID+"-result.json"), data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func render(tmp, dir, html, name, history, base string, limit int, stderr io.Writer) error {
	// Allure writes history during generation. Reject reused HTML paths before it
	// can record a launch that won't have a report.
	if _, err := os.Lstat(html); err == nil {
		return fmt.Errorf("HTML report %q already exists", html)
	} else if !os.IsNotExist(err) {
		return err
	}
	results, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	config := filepath.Join(tmp, "allurerc.json")
	options := map[string]any{
		"plugins": json.RawMessage(`{"awesome":{"options":{"singleFile":true,"groupBy":["layer","feature","story","category"]}}}`),
	}
	if history != "" {
		// Allure runs in a disposable directory, but history belongs to its caller.
		path, err := filepath.Abs(history)
		if err != nil {
			return err
		}
		target, err := filepath.Abs(html)
		if err != nil {
			return err
		}
		if target == path {
			return fmt.Errorf("HTML and history must use different files")
		}
		options["historyPath"] = path
		options["historyLimit"] = limit
		if base != "" {
			options["historyBaseUrl"] = base
		}
	}
	cfg, err := json.Marshal(options)
	if err != nil {
		return err
	}
	if err := os.WriteFile(config, cfg, 0600); err != nil {
		return err
	}
	cmd := exec.Command("allure", "generate", "-c", config, "-o", "report", "--report-name", name, results)
	cmd.Dir = tmp
	cmd.Stdout, cmd.Stderr = stderr, stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("generate HTML with Allure 3: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(tmp, "report", "index.html"))
	if err != nil {
		return err
	}
	// The single-file template in Allure 3 embeds a remote analytics
	// script even for local runs. Keep the standalone report offline.
	analytics := regexp.MustCompile(`<script[^>]* src="https://www\.googletagmanager\.com/gtag/js[^"]*"[^>]*></script>`)
	data = analytics.ReplaceAll(data, nil)
	if err := os.MkdirAll(filepath.Dir(html), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(html, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
