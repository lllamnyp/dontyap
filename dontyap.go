// Package dontyap flags comments that overstay their welcome: blocks longer
// than a per-class line budget, and files whose comment-to-code ratio is too
// high.
package dontyap

import (
	"go/ast"
	"go/parser"
	"go/token"
)

// Class labels a comment block for per-class budgets. The MVP classifies
// everything as ClassDefault; future classifiers add classes such as license
// headers, godoc, and inline comments.
type Class string

const ClassDefault Class = "default"

// knownClasses gates config validation; registering a class here is step one
// of adding a classifier.
var knownClasses = map[Class]bool{ClassDefault: true, ClassHeader: true, ClassDocfile: true}

// FileInfo bundles what classifiers and rules may need about one source file.
type FileInfo struct {
	Fset *token.FileSet
	File *ast.File
	Src  []byte
}

// Block is one comment group plus its classification. Line numbers are
// physical (//line directives are ignored).
type Block struct {
	Group     *ast.CommentGroup
	Class     Class
	StartLine int
	EndLine   int
}

func (b Block) Lines() int { return b.EndLine - b.StartLine + 1 }

// Classifier assigns a class to a comment group, or returns "" to let the
// next classifier in the chain decide.
type Classifier func(fi FileInfo, g *ast.CommentGroup) Class

// Finding is one rule violation. Position/EndPosition are resolved for
// reporting; Pos/End feed go/analysis diagnostics.
type Finding struct {
	Pos         token.Pos
	End         token.Pos
	Position    token.Position
	EndPosition token.Position
	Rule        string
	Class       Class
	Message     string
}

// AnalyzeFile runs all rules over a file parsed with parser.ParseComments
// under fset. src must be the bytes the file was parsed from.
func AnalyzeFile(fset *token.FileSet, file *ast.File, src []byte, cfg Config) []Finding {
	return AnalyzeFileDiff(fset, file, src, cfg, nil)
}

// AnalyzeFileDiff analyzes one changed file: added holds the 1-based
// physical lines a change added or rewrote (nil means whole-file mode).
// Block findings are limited to touched blocks. The ratio judges a new or
// comment-only change by the whole file and a mixed change by its own
// added lines.
func AnalyzeFileDiff(fset *token.FileSet, file *ast.File, src []byte, cfg Config, added map[int]bool) []Finding {
	fi := FileInfo{Fset: fset, File: file, Src: src}
	tf := fset.File(file.Pos())
	nf := File{Name: tf.Name(), Code: codeLines(tf.Name(), src), FileStart: tf.Pos(0)}
	for _, b := range blocksOf(fi, classify) {
		nf.Blocks = append(nf.Blocks, CommentBlock{
			Class:       b.Class,
			StartLine:   b.StartLine,
			EndLine:     b.EndLine,
			Position:    fset.Position(b.Group.Pos()),
			EndPosition: fset.Position(b.Group.End()),
			Pos:         b.Group.Pos(),
			End:         b.Group.End(),
		})
	}
	return nf.Analyze(cfg, added)
}

// AnalyzeSource parses src and runs AnalyzeFile on it.
func AnalyzeSource(filename string, src []byte, cfg Config) ([]Finding, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	return AnalyzeFile(fset, file, src, cfg), nil
}

// blocksOf classifies every comment group in the file. A block is go/ast's
// comment group: adjacent comments with no blank line and no code token
// between them.
func blocksOf(fi FileInfo, classify Classifier) []Block {
	blocks := make([]Block, 0, len(fi.File.Comments))
	for _, g := range fi.File.Comments {
		blocks = append(blocks, Block{
			Group:     g,
			Class:     classify(fi, g),
			StartLine: fi.Fset.PositionFor(g.Pos(), false).Line,
			EndLine:   fi.Fset.PositionFor(g.End(), false).Line,
		})
	}
	return blocks
}
