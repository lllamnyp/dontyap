package dontyap

import (
	"fmt"
	"go/token"
)

const (
	RuleBlockLines = "max-block-lines"
	RuleRatio      = "max-ratio"
)

func checkBlockLines(blocks []CommentBlock, cfg Config, added map[int]bool) []Finding {
	var findings []Finding
	for _, b := range blocks {
		max := cfg.maxBlockLines(b.Class)
		if max <= 0 || b.lines() <= max {
			continue
		}
		if added != nil && !b.touches(added) {
			continue
		}
		findings = append(findings, Finding{
			Pos:         b.Pos,
			End:         b.End,
			Position:    b.Position,
			EndPosition: b.EndPosition,
			Rule:        RuleBlockLines,
			Class:       b.Class,
			Message:     fmt.Sprintf("comment block is %d lines, max %d", b.lines(), max),
		})
	}
	return findings
}

// window is the span a ratio is computed over. Comment lines are tallied per
// class so config can exempt classes from the numerator.
type window struct {
	pos       token.Pos
	position  token.Position
	scope     string // "file" or "change"
	codeLines int
	byClass   map[Class]int
}

// ratioWindows picks the span the ratio judges. Whole-file analysis, new or
// fully rewritten files, and comment-only changes get one file window: the
// file itself must stay compliant. A change adding both code and comments is
// judged on its added lines alone.
func ratioWindows(f File, added map[int]bool) []window {
	file := window{
		pos:       f.FileStart,
		position:  token.Position{Filename: f.Name, Line: 1, Column: 1},
		scope:     "file",
		codeLines: len(f.Code),
		byClass:   commentLinesByClass(f.Blocks, nil),
	}
	if added == nil {
		return []window{file}
	}
	addedCode := 0
	for l := range f.Code {
		if added[l] {
			addedCode++
		}
	}
	addedByClass := commentLinesByClass(f.Blocks, added)
	if addedCode == 0 && len(addedByClass) == 0 {
		return nil
	}
	if addedCode == 0 || addedCode == len(f.Code) {
		return []window{file}
	}
	return []window{{
		position:  firstAddedCommentPosition(f, added),
		scope:     "change",
		codeLines: addedCode,
		byClass:   addedByClass,
	}}
}

// commentLinesByClass tallies distinct comment lines per class, restricted
// to the given line set when it is non-nil.
func commentLinesByClass(blocks []CommentBlock, only map[int]bool) map[Class]int {
	seen := make(map[int]bool)
	byClass := make(map[Class]int)
	for _, b := range blocks {
		for l := b.StartLine; l <= b.EndLine; l++ {
			if (only == nil || only[l]) && !seen[l] {
				seen[l] = true
				byClass[b.Class]++
			}
		}
	}
	return byClass
}

func firstAddedCommentPosition(f File, added map[int]bool) token.Position {
	for _, b := range f.Blocks {
		for l := b.StartLine; l <= b.EndLine; l++ {
			if added[l] {
				return token.Position{Filename: f.Name, Line: l, Column: 1}
			}
		}
	}
	return token.Position{Filename: f.Name, Line: 1, Column: 1}
}

func checkRatio(ws []window, cfg Config) []Finding {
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
		fd := Finding{
			Pos:      w.pos,
			Position: w.position,
			Rule:     RuleRatio,
		}
		if w.codeLines == 0 {
			fd.Message = fmt.Sprintf("file is all comments (%d comment lines, 0 code lines)", counted)
			findings = append(findings, fd)
			continue
		}
		ratio := float64(counted) / float64(w.codeLines)
		if ratio <= max {
			continue
		}
		if w.scope == "change" {
			fd.Message = fmt.Sprintf("comment-to-code ratio of the change %.2f exceeds max %.2f (%d added comment lines, %d added code lines)",
				ratio, max, counted, w.codeLines)
		} else {
			fd.Message = fmt.Sprintf("comment-to-code ratio %.2f exceeds max %.2f (%d comment lines, %d code lines)",
				ratio, max, counted, w.codeLines)
		}
		findings = append(findings, fd)
	}
	return findings
}
