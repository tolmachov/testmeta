package main

import (
	"encoding/json"
	"io"
	"os"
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
