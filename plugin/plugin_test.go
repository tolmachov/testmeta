package plugin

import (
	"testing"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestModulePlugin(t *testing.T) {
	t.Attr("feature", "golangci-lint integration")
	t.Attr("story", "Apply the default test metadata policy")
	t.Attr("layer", "integration")
	t.Attr("type", "functional")
	t.Attr("severity", "normal")
	t.Attr("category", "positive")
	t.Attr("title", "Report violations but not CLI warnings through the registered plugin")
	factory, err := register.GetPlugin("testmeta")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := factory(map[string]any{"unknown": true}); err == nil {
		t.Fatal("unknown settings were ignored")
	}
	p, err := factory(nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.GetLoadMode() != register.LoadModeTypesInfo {
		t.Fatal("testmeta needs type information")
	}
	analyzers, err := p.BuildAnalyzers()
	if err != nil || len(analyzers) != 1 || analyzers[0].Name != "testmeta" {
		t.Fatalf("unexpected analyzers: %v, %v", analyzers, err)
	}
	analysistest.Run(t, analysistest.TestData(), analyzers[0], "sample")
}
