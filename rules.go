package dontyap

import (
	"fmt"
	"go/token"
)

const (
	RuleBlockLines = "max-block-lines"
	RuleRatio      = "max-ratio"
)

// touches reports whether any of the block's lines is in the set.
func (b Block) touches(lines map[int]bool) bool {
	for l := b.StartLine; l <= b.EndLine; l++ {
		if lines[l] {
			return true
		}
	}
	return false
}

func checkBlockLines(fi FileInfo, blocks []Block, cfg Config, added map[int]bool) []Finding {
	var findings []Finding
	for _, b := range blocks {
		max := cfg.maxBlockLines(b.Class)
		if max <= 0 || b.Lines() <= max {
			continue
		}
		if added != nil && !b.touches(added) {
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
	scope     string // "file" or "change"
	codeLines int
	byClass   map[Class]int
}

// ratioWindows picks the span the ratio judges. Whole-file analysis, new or
// fully rewritten files, and comment-only changes get one file window: the
// file itself must stay compliant. A change adding both code and comments is
// judged on its added lines alone.
func ratioWindows(fi FileInfo, blocks []Block, added map[int]bool) []window {
	tf := fi.Fset.File(fi.File.Pos())
	code := codeLines(tf.Name(), fi.Src)
	file := window{
		pos:       tf.Pos(0),
		scope:     "file",
		codeLines: len(code),
		byClass:   commentLinesByClass(blocks, nil),
	}
	if added == nil {
		return []window{file}
	}
	addedCode := 0
	for l := range code {
		if added[l] {
			addedCode++
		}
	}
	addedByClass := commentLinesByClass(blocks, added)
	if addedCode == 0 && len(addedByClass) == 0 {
		return nil
	}
	if addedCode == 0 || addedCode == len(code) {
		return []window{file}
	}
	return []window{{
		pos:       firstAddedCommentPos(tf, blocks, added),
		scope:     "change",
		codeLines: addedCode,
		byClass:   addedByClass,
	}}
}

// commentLinesByClass tallies distinct comment lines per class, restricted
// to the given line set when it is non-nil.
func commentLinesByClass(blocks []Block, only map[int]bool) map[Class]int {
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

func firstAddedCommentPos(tf *token.File, blocks []Block, added map[int]bool) token.Pos {
	for _, b := range blocks {
		for l := b.StartLine; l <= b.EndLine; l++ {
			if added[l] && l <= tf.LineCount() {
				return tf.LineStart(l)
			}
		}
	}
	return tf.Pos(0)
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
		if ratio <= max {
			continue
		}
		if w.scope == "change" {
			f.Message = fmt.Sprintf("comment-to-code ratio of the change %.2f exceeds max %.2f (%d added comment lines, %d added code lines)",
				ratio, max, counted, w.codeLines)
		} else {
			f.Message = fmt.Sprintf("comment-to-code ratio %.2f exceeds max %.2f (%d comment lines, %d code lines)",
				ratio, max, counted, w.codeLines)
		}
		findings = append(findings, f)
	}
	return findings
}
