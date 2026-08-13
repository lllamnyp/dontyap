// Package analyzer adapts dontyap to the go/analysis framework, for vet-style
// drivers and golangci-lint custom plugins.
package analyzer

import (
	"go/ast"
	"os"

	"golang.org/x/tools/go/analysis"

	"github.com/lllamnyp/dontyap"
)

const doc = "flag comment blocks over a line budget and files with a high comment-to-code ratio"

// New returns an analyzer that runs with cfg.
func New(cfg dontyap.Config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "dontyap",
		Doc:  doc,
		Run: func(pass *analysis.Pass) (any, error) {
			return run(pass, cfg)
		},
	}
}

// Analyzer runs with defaults, adjustable via -max-block-lines / -max-ratio.
var Analyzer = newDefault()

func newDefault() *analysis.Analyzer {
	a := &analysis.Analyzer{Name: "dontyap", Doc: doc}
	maxBlock := a.Flags.Int("max-block-lines", 10, "max comment-block lines for the default class, 0 disables")
	maxRatio := a.Flags.Float64("max-ratio", 0.5, "max comment-to-code ratio, 0 disables")
	a.Run = func(pass *analysis.Pass) (any, error) {
		cfg := dontyap.DefaultConfig()
		cfg.Classes[dontyap.ClassDefault] = dontyap.ClassConfig{MaxBlockLines: new(*maxBlock)}
		cfg.Ratio.Max = new(*maxRatio)
		return run(pass, cfg)
	}
	return a
}

func run(pass *analysis.Pass, cfg dontyap.Config) (any, error) {
	for _, file := range pass.Files {
		tf := pass.Fset.File(file.Pos())
		if tf == nil || ast.IsGenerated(file) {
			continue
		}
		src, err := readFile(pass, tf.Name())
		if err != nil {
			return nil, err
		}
		for _, f := range dontyap.AnalyzeFile(pass.Fset, file, src, cfg) {
			pass.Report(analysis.Diagnostic{Pos: f.Pos, End: f.End, Category: f.Rule, Message: f.Message})
		}
	}
	return nil, nil
}

func readFile(pass *analysis.Pass, name string) ([]byte, error) {
	if pass.ReadFile != nil {
		return pass.ReadFile(name)
	}
	return os.ReadFile(name)
}
