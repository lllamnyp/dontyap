package analyzer_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/lllamnyp/dontyap"
	"github.com/lllamnyp/dontyap/analyzer"
)

// The fixture's want directives are comments too and count toward both rules;
// budgets are tightened so the fixture trips them deterministically.
func TestAnalyzer(t *testing.T) {
	cfg := dontyap.DefaultConfig()
	cfg.Classes[dontyap.ClassDefault] = dontyap.ClassConfig{MaxBlockLines: new(2)}
	cfg.Ratio.Max = new(2.0)
	analysistest.Run(t, analysistest.TestData(), analyzer.New(cfg), "a")
}
