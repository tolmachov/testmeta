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
		if err := render(tmp, *dir, *html, *name, stderr); err != nil {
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

func render(tmp, dir, html, name string, stderr io.Writer) error {
	results, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	config := filepath.Join(tmp, "allurerc.json")
	const options = `{"plugins":{"awesome":{"options":{"singleFile":true,"groupBy":["layer","feature","story","category"]}}}}`
	if err := os.WriteFile(config, []byte(options), 0600); err != nil {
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
