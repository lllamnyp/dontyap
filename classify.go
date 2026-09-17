package dontyap

import (
	"go/ast"
	"regexp"
)

const (
	ClassHeader  Class = "header"
	ClassDocfile Class = "docfile"
)

// classifiers run in order; the first non-empty class wins, ClassDefault is
// the fallback.
var classifiers = []Classifier{classifyHeader, classifyDocfile}

func classify(fi FileInfo, g *ast.CommentGroup) Class {
	for _, c := range classifiers {
		if cl := c(fi, g); cl != "" {
			return cl
		}
	}
	return ClassDefault
}

var headerText = regexp.MustCompile(`(?i)(\bcopyright\b|\blicen[cs]|\ball rights reserved\b)`)

// IsLicenseText reports whether comment text reads like a license header,
// for frontends classifying their own headers.
func IsLicenseText(text string) bool { return headerText.MatchString(text) }

// classifyHeader marks the file's first comment group as a license header
// when it sits above the package clause and reads like one.
func classifyHeader(fi FileInfo, g *ast.CommentGroup) Class {
	if len(fi.File.Comments) == 0 || g != fi.File.Comments[0] {
		return ""
	}
	if g.Pos() >= fi.File.Package || !headerText.MatchString(g.Text()) {
		return ""
	}
	return ClassHeader
}

// classifyDocfile marks every block in a declaration-free file: when the only
// code is the package clause, the file is documentation by design.
func classifyDocfile(fi FileInfo, _ *ast.CommentGroup) Class {
	if len(fi.File.Decls) == 0 {
		return ClassDocfile
	}
	return ""
}
