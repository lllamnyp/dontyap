package dontyap

import (
	"go/scanner"
	"go/token"
	"strings"
)

// codeLines returns the set of physical lines bearing at least one
// non-comment token. src is re-tokenized with go/scanner (comments skipped)
// so a multi-line raw string counts on every line it spans; auto-inserted
// semicolons don't count.
func codeLines(filename string, src []byte) map[int]bool {
	fset := token.NewFileSet()
	tf := fset.AddFile(filename, -1, len(src))
	var s scanner.Scanner
	s.Init(tf, src, nil, 0)
	lines := make(map[int]bool)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue
		}
		start := tf.PositionFor(pos, false).Line
		for i := 0; i <= strings.Count(lit, "\n"); i++ {
			lines[start+i] = true
		}
	}
	return lines
}
