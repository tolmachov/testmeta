package main

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllureCommand(t *testing.T) {
	t.Parallel()
	t.Attr("feature", "Allure reports")
	t.Attr("story", "Export Go test results")
	t.Attr("layer", "integration")
	t.Attr("type", "functional")
	t.Attr("severity", "critical")
	t.Attr("given", "The input contains a failed test.")
	t.Attr("when", "The CLI exports results and is asked to reuse the output directory.")
	t.Attr("then", "It reports the failure and refuses to mix runs.")
	t.Attr("category", "negative")
	t.Attr("title", "A failing run writes readable results and preserves the failing exit code")

	dir := t.TempDir()
	const stream = `{"Action":"start","Package":"p"}
{"Action":"run","Package":"p","Test":"TestPrice"}
{"Action":"fail","Package":"p","Test":"TestPrice"}
{"Action":"fail","Package":"p"}`
	run := func() (int, error) {
		return runAllure([]string{"-o", dir}, strings.NewReader(stream), io.Discard, io.Discard)
	}
	if code, err := run(); code != 1 || err != nil {
		t.Fatalf("code %d, error %v", code, err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*-result.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("files %v, error %v", files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var r struct{ UUID, Status, FullName string }
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	if r.Status != "failed" || r.FullName != "p.TestPrice" || r.UUID+"-result.json" != filepath.Base(files[0]) {
		t.Fatal(r)
	}
	if code, err := run(); code != 2 || err == nil {
		t.Fatal("reused a nonempty directory")
	}
}

func TestAllureHistoryOptions(t *testing.T) {
	t.Parallel()
	t.Attr("feature", "Allure reports")
	t.Attr("story", "Keep report history")
	t.Attr("layer", "unit")
	t.Attr("type", "functional")
	t.Attr("severity", "normal")
	t.Attr("given", "The history options omit the HTML target or history path, or set an invalid limit.")
	t.Attr("when", "The user starts the converter.")
	t.Attr("then", "The command rejects the options before reading any input.")
	t.Attr("category", "negative")
	t.Attr("title", "Incomplete history options are rejected before conversion")
	for _, args := range [][]string{
		{"-history", "history.jsonl"},
		{"-history-base-url", "https://example.org/"},
		{"-history-limit", "3"},
		{"-html", "index.html", "-history", "history.jsonl", "-history-limit", "1"},
	} {
		if code, err := runAllure(args, nil, io.Discard, io.Discard); code != 2 || err == nil {
			t.Fatalf("%v returned %d, %v", args, code, err)
		}
	}
}

func TestAllureHistory(t *testing.T) {
	t.Attr("feature", "Allure reports")
	t.Attr("story", "Keep report history")
	t.Attr("layer", "integration")
	t.Attr("type", "functional")
	t.Attr("severity", "critical")
	t.Attr("given", "Two runs execute the same test with different report URLs.")
	t.Attr("when", "Allure renders both reports and the second output path is reused.")
	t.Attr("then", "History records both URLs once and ignores the rejected write.")
	t.Attr("category", "positive")
	t.Attr("title", "Published runs keep distinct URLs in a shared Allure history")
	if _, err := exec.LookPath("allure"); err != nil {
		t.Skip("Allure 3 CLI is required for native history")
	}
	t.Chdir(t.TempDir())
	const stream = `{"Action":"start","Package":"p"}
{"Action":"run","Package":"p","Test":"TestPrice"}
{"Action":"pass","Package":"p","Test":"TestPrice"}
{"Action":"pass","Package":"p"}`
	renderRun := func(name string) (int, error) {
		return runAllure([]string{"-html", filepath.Join(name, "index.html"), "-history", "history.jsonl", "-history-limit", "2", "-history-base-url", "https://example.org/" + name + "/"}, strings.NewReader(stream), io.Discard, os.Stderr)
	}
	for _, name := range []string{"first", "second"} {
		if code, err := renderRun(name); code != 0 || err != nil {
			t.Fatalf("%s: %d, %v", name, code, err)
		}
	}
	if code, err := renderRun("second"); code != 2 || err == nil {
		t.Fatal("reused a report path")
	}
	data, err := os.ReadFile("history.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(rows) != 2 {
		t.Fatalf("history has %d launches", len(rows))
	}
	for i, name := range []string{"first", "second"} {
		var row struct {
			URL         string
			TestResults map[string]json.RawMessage
		}
		if err := json.Unmarshal([]byte(rows[i]), &row); err != nil {
			t.Fatal(err)
		}
		if row.URL != "https://example.org/"+name+"/index.html" || len(row.TestResults) != 1 {
			t.Fatalf("unexpected launch %d: %s (%d tests)", i, row.URL, len(row.TestResults))
		}
	}
}
