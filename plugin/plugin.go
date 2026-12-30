// Package plugin registers testmeta as a golangci-lint v2 module plugin.
package plugin

import (
	"fmt"

	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"

	"github.com/tolmachov/testmeta"
)

func init() {
	register.Plugin("testmeta", newPlugin)
}

type plugin struct{}

func newPlugin(settings any) (register.LinterPlugin, error) {
	if _, err := register.DecodeSettings[struct{}](settings); err != nil {
		return nil, fmt.Errorf("testmeta uses the default policy and takes no settings: %w", err)
	}
	return plugin{}, nil
}

func (plugin) GetLoadMode() string { return register.LoadModeTypesInfo }

func (plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	a := testmeta.New(testmeta.DefaultPolicy())
	run := a.Run
	a.Run = func(pass *analysis.Pass) (any, error) {
		// golangci-lint treats every diagnostic as a violation. Match the non-strict CLI.
		p := *pass
		p.Report = func(d analysis.Diagnostic) {
			if !testmeta.IsWarning(d.Category) {
				pass.Report(d)
			}
		}
		return run(&p)
	}
	return []*analysis.Analyzer{a}, nil
}
