package dontyap

import (
	"go/token"
	"sort"
)

// CommentBlock is a language-neutral comment block: the unit every frontend
// reduces its comments to before the shared rules run.
type CommentBlock struct {
	Class       Class
	StartLine   int
	EndLine     int
	Position    token.Position
	EndPosition token.Position
	Pos         token.Pos // optional, for go/analysis frontends
	End         token.Pos
}

func (b CommentBlock) lines() int { return b.EndLine - b.StartLine + 1 }

// touches reports whether any of the block's lines is in the set.
func (b CommentBlock) touches(lines map[int]bool) bool {
	for l := b.StartLine; l <= b.EndLine; l++ {
		if lines[l] {
			return true
		}
	}
	return false
}

// File is a language-neutral view of one source file: classified comment
// blocks plus the set of lines bearing code.
type File struct {
	Name      string
	Blocks    []CommentBlock
	Code      map[int]bool
	FileStart token.Pos // optional anchor for whole-file findings
}

// Analyze runs the rules. added holds the 1-based lines a change added or
// rewrote (nil means whole-file mode), with the semantics of AnalyzeFileDiff.
func (f File) Analyze(cfg Config, added map[int]bool) []Finding {
	findings := checkBlockLines(f.Blocks, cfg, added)
	findings = append(findings, checkRatio(ratioWindows(f, added), cfg)...)
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i].Position, findings[j].Position
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
	return findings
}
