package main

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/sync/errgroup"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"
)

// Ask Go for the compiled graph, not the typed syntax of the entire module.
// Keep only the findings once a package has been checked.
func analyze(patterns []string, a *analysis.Analyzer) ([]finding, error) {
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.LoadImports | packages.NeedDeps | packages.NeedExportFile |
			packages.NeedTypesSizes | packages.NeedForTest | packages.NeedModule,
		Tests: true,
	}, patterns...)
	if err != nil {
		return nil, err
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no packages matched %s", strings.Join(patterns, " "))
	}
	for p := range packages.Postorder(pkgs) {
		if len(p.Errors) != 0 {
			return nil, p.Errors[0]
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	var tests []*packages.Package
	for _, p := range pkgs {
		if p.ForTest != "" && (p.PkgPath == p.ForTest || p.PkgPath == p.ForTest+"_test") {
			tests = append(tests, p)
		}
	}

	// A compiler importer caches by path. A package built for an external
	// test can have the same path as the ordinary package but extra exports.
	// Share only ordinary imports, fully loaded before concurrent reads.
	fset := token.NewFileSet()
	shared := make(imports)
	for _, p := range tests {
		if !hasVariant(p) {
			for path, dep := range p.Imports {
				shared[path] = dep
			}
		}
	}
	loader := importer.ForCompiler(fset, "gc", shared.open)
	for path, dep := range shared {
		dep.Types, err = loader.Import(path)
		if err != nil {
			return nil, err
		}
	}

	var group errgroup.Group
	group.SetLimit(min(4, runtime.GOMAXPROCS(0)))
	rows := make([][]finding, len(tests))
	for i, p := range tests {
		group.Go(func() error {
			fs, imp := fset, types.Importer(shared)
			if hasVariant(p) {
				fs = token.NewFileSet()
				imp = importer.ForCompiler(fs, "gc", imports(p.Imports).open)
			}
			return checkPackage(p, fs, imp, a, func(d analysis.Diagnostic) {
				pos := fs.Position(d.Pos)
				path, err := filepath.Rel(cwd, pos.Filename)
				if err != nil {
					path = pos.Filename
				}
				rows[i] = append(rows[i], finding{File: path, Line: pos.Line, Column: pos.Column, Rule: d.Category, Message: d.Message})
			})
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	results := []finding{}
	for _, row := range rows {
		results = append(results, row...)
	}
	return results, nil
}

func hasVariant(p *packages.Package) bool {
	for _, dep := range p.Imports {
		if dep.ForTest != "" {
			return true
		}
	}
	return false
}

type imports map[string]*packages.Package

func (deps imports) open(path string) (io.ReadCloser, error) {
	if dep := deps[path]; dep != nil {
		return os.Open(dep.ExportFile)
	}
	return nil, fmt.Errorf("missing export for %q", path)
}

func (deps imports) Import(path string) (*types.Package, error) {
	if dep := deps[path]; dep != nil && dep.Types != nil {
		return dep.Types, nil
	}
	return nil, fmt.Errorf("missing import %q", path)
}

func checkPackage(p *packages.Package, fs *token.FileSet, imp types.Importer, a *analysis.Analyzer, report func(analysis.Diagnostic)) error {
	var files []*ast.File
	for _, path := range p.CompiledGoFiles {
		f, err := parser.ParseFile(fs, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files = append(files, f)
	}
	info := &types.Info{
		Types: make(map[ast.Expr]types.TypeAndValue), Defs: make(map[*ast.Ident]types.Object),
		Uses: make(map[*ast.Ident]types.Object), Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	config := types.Config{Importer: imp, Sizes: p.TypesSizes}
	if p.Module != nil && p.Module.GoVersion != "" {
		config.GoVersion = "go" + p.Module.GoVersion
	}
	pkg, err := config.Check(p.PkgPath, fs, files, info)
	if err != nil {
		return err
	}
	_, err = a.Run(&analysis.Pass{Analyzer: a, Fset: fs, Files: files, Pkg: pkg, TypesInfo: info, Report: report})
	return err
}
