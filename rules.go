package dontyap

import (
	"fmt"
	"go/token"
)

const (
	RuleBlockLines = "max-block-lines"
	RuleRatio      = "max-ratio"
)

func checkBlockLines(fi FileInfo, blocks []Block, cfg Config) []Finding {
	var findings []Finding
	for _, b := range blocks {
		max := cfg.maxBlockLines(b.Class)
		if max <= 0 || b.Lines() <= max {
			continue
		}
		findings = append(findings, Finding{
			Pos:         b.Group.Pos(),
			End:         b.Group.End(),
			Position:    fi.Fset.Position(b.Group.Pos()),
			EndPosition: fi.Fset.Position(b.Group.End()),
			Rule:        RuleBlockLines,
			Class:       b.Class,
			Message:     fmt.Sprintf("comment block is %d lines, max %d", b.Lines(), max),
		})
	}
	return findings
}

// window is the span a ratio is computed over. Comment lines are tallied per
// class so config can exempt classes from the numerator.
type window struct {
	pos       token.Pos
	codeLines int
	byClass   map[Class]int
}

// fileWindows implements the MVP windowing policy: one window per file.
// Per-declaration windows are a future alternative behind the same seam.
func fileWindows(fi FileInfo, blocks []Block) []window {
	tf := fi.Fset.File(fi.File.Pos())
	seen := make(map[int]bool)
	byClass := make(map[Class]int)
	for _, b := range blocks {
		for l := b.StartLine; l <= b.EndLine; l++ {
			if !seen[l] {
				seen[l] = true
				byClass[b.Class]++
			}
		}
	}
	return []window{{
		pos:       tf.Pos(0),
		codeLines: len(codeLines(tf.Name(), fi.Src)),
		byClass:   byClass,
	}}
}

func checkRatio(fi FileInfo, ws []window, cfg Config) []Finding {
	max := cfg.ratioMax()
	if max <= 0 {
		return nil
	}
	var findings []Finding
	for _, w := range ws {
		counted := 0
		for cl, n := range w.byClass {
			if !cfg.excludeFromRatio(cl) {
				counted += n
			}
		}
		if counted == 0 {
			continue
		}
		f := Finding{
			Pos:      w.pos,
			Position: fi.Fset.Position(w.pos),
			Rule:     RuleRatio,
		}
		if w.codeLines == 0 {
			f.Message = fmt.Sprintf("file is all comments (%d comment lines, 0 code lines)", counted)
			findings = append(findings, f)
			continue
		}
		ratio := float64(counted) / float64(w.codeLines)
		if ratio > max {
			f.Message = fmt.Sprintf("comment-to-code ratio %.2f exceeds max %.2f (%d comment lines, %d code lines)",
				ratio, max, counted, w.codeLines)
			findings = append(findings, f)
		}
	}
	return findings
}
