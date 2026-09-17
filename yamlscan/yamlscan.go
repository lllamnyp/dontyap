// Package yamlscan reduces YAML comments to dontyap's neutral blocks. It
// tokenizes rather than parses, so a # inside a quoted or block scalar is
// content, and malformed YAML degrades to a best-effort scan instead of an
// error.
package yamlscan

import (
	gotoken "go/token"
	"regexp"
	"strings"

	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/token"

	"github.com/lllamnyp/dontyap"
)

// Analyze scans src and runs the shared rules; added has the semantics of
// dontyap.AnalyzeFileDiff.
func Analyze(filename string, src []byte, cfg dontyap.Config, added map[int]bool) []dontyap.Finding {
	return Scan(filename, src).Analyze(cfg, added)
}

type comment struct {
	line, col int
	text      string
}

// Scan extracts classified comment blocks and code lines. Grouping mirrors
// the Go frontend: a blank line or any code splits blocks, and a trailing
// comment is its own block.
func Scan(filename string, src []byte) dontyap.File {
	f := dontyap.File{Name: filename, Code: make(map[int]bool)}
	var comments []comment
	for _, t := range lexer.Tokenize(string(src)) {
		if t.Position == nil {
			continue
		}
		if t.Type == token.CommentType {
			comments = append(comments, comment{t.Position.Line, t.Position.Column, t.Value})
			continue
		}
		for l, n := t.Position.Line, originSpan(t.Origin); n > 0; n-- {
			f.Code[l] = true
			l++
		}
	}
	firstCode := 0
	for l := range f.Code {
		if firstCode == 0 || l < firstCode {
			firstCode = l
		}
	}
	for _, blk := range group(comments, f.Code) {
		f.Blocks = append(f.Blocks, classify(filename, blk, len(f.Blocks) == 0, firstCode))
	}
	return f
}

// originSpan counts the physical lines of a token from its raw origin:
// leading newlines belong to preceding lines, and a folded scalar's origin
// keeps the newlines its value folds away.
func originSpan(origin string) int {
	s := strings.TrimLeft(origin, "\n")
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return max(n, 1)
}

// group merges comments on consecutive lines; a line bearing code never
// merges in either direction.
func group(comments []comment, code map[int]bool) [][]comment {
	var blocks [][]comment
	for _, c := range comments {
		if n := len(blocks); n > 0 {
			last := blocks[n-1][len(blocks[n-1])-1]
			if c.line == last.line+1 && !code[c.line] && !code[last.line] {
				blocks[n-1] = append(blocks[n-1], c)
				continue
			}
		}
		blocks = append(blocks, []comment{c})
	}
	return blocks
}

func classify(filename string, blk []comment, first bool, firstCode int) dontyap.CommentBlock {
	start, end := blk[0], blk[len(blk)-1]
	b := dontyap.CommentBlock{
		Class:       dontyap.ClassDefault,
		StartLine:   start.line,
		EndLine:     end.line,
		Position:    gotoken.Position{Filename: filename, Line: start.line, Column: start.col},
		EndPosition: gotoken.Position{Filename: filename, Line: end.line, Column: end.col + 1 + len(end.text)},
	}
	var texts []string
	for _, c := range blk {
		texts = append(texts, c.text)
	}
	switch {
	case first && (firstCode == 0 || b.EndLine < firstCode) && dontyap.IsLicenseText(strings.Join(texts, "\n")):
		b.Class = dontyap.ClassHeader
	case firstCode == 0:
		b.Class = dontyap.ClassDocfile
	}
	return b
}

var generatedRe = regexp.MustCompile(`^# Code generated .* DO NOT EDIT\.$`)

// IsGenerated mirrors ast.IsGenerated for YAML: a marker line before the
// first non-comment, non-blank text.
func IsGenerated(src []byte) bool {
	for _, line := range strings.Split(string(src), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(trimmed, "#") {
			return false
		}
		if generatedRe.MatchString(trimmed) {
			return true
		}
	}
	return false
}
