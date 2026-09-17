package dontyap

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func parse(t *testing.T, src string) FileInfo {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "test.go", []byte(src), parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return FileInfo{Fset: fset, File: f, Src: []byte(src)}
}

type span struct {
	start, end int
	class      Class
}

func TestBlocks(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []span
	}{
		{
			name: "consecutive line comments merge, blank line splits",
			src:  "package p\n\n// a\n// b\n\n// c\nvar x = 1\n",
			want: []span{{3, 4, ClassDefault}, {6, 6, ClassDefault}},
		},
		{
			name: "block comment is one group",
			src:  "package p\n\n/* one\ntwo\nthree */\nvar x = 1\n",
			want: []span{{3, 5, ClassDefault}},
		},
		{
			name: "trailing comment does not merge with next line",
			src:  "package p\n\nvar x = 1 // d\n\n// e\nvar y = 2\n",
			want: []span{{3, 3, ClassDefault}, {5, 5, ClassDefault}},
		},
		{
			name: "trailing comment splits from directly following comment",
			src:  "package p\n\nvar x = 1 // d\n// e\nvar y = 2\n",
			want: []span{{3, 3, ClassDefault}, {4, 4, ClassDefault}},
		},
		{
			name: "comment at EOF",
			src:  "package p\n\nvar x = 1\n\n// tail\n// end",
			want: []span{{5, 6, ClassDefault}},
		},
		{
			name: "detached header is header class",
			src:  "// Copyright\n// License\n\npackage p\n\nvar x = 1\n",
			want: []span{{1, 2, ClassHeader}},
		},
		{
			name: "header attached to package clause is header class",
			src:  "// Copyright\n// License\npackage p\n\nvar x = 1\n",
			want: []span{{1, 2, ClassHeader}},
		},
		{
			name: "package doc without license words is default class",
			src:  "// Package p does things.\npackage p\n\nvar x = 1\n",
			want: []span{{1, 1, ClassDefault}},
		},
		{
			name: "license words below package clause are not a header",
			src:  "package p\n\n// mentions Copyright in passing\nvar x = 1\n",
			want: []span{{3, 3, ClassDefault}},
		},
		{
			name: "declaration-free file is docfile class, header first",
			src:  "// Copyright\n\n// Package p is all prose.\n// More prose.\npackage p\n",
			want: []span{{1, 1, ClassHeader}, {3, 4, ClassDocfile}},
		},
		{
			name: "comments inside composite literal",
			src:  "package p\n\nvar m = map[string]int{\n\t// answer\n\t\"a\": 42, // trailing\n}\n",
			want: []span{{4, 4, ClassDefault}, {5, 5, ClassDefault}},
		},
		{
			name: "adjacent block comments on one line merge",
			src:  "package p\n\nvar s = /* a */ /* b */ 1\n",
			want: []span{{3, 3, ClassDefault}},
		},
		{
			name: "no comments",
			src:  "package p\n\nvar x = 1\n",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fi := parse(t, tt.src)
			blocks := blocksOf(fi, classify)
			var got []span
			for _, b := range blocks {
				got = append(got, span{b.StartLine, b.EndLine, b.Class})
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("block %d: got %v, want %v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestCodeLines(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want map[int]bool
	}{
		{
			name: "raw string spans lines, comments and blanks excluded",
			src:  "package p\n\nvar s = `raw\nstring\nend`\nvar y = 1 // trail\n",
			want: map[int]bool{1: true, 3: true, 4: true, 5: true, 6: true},
		},
		{
			name: "comment-only lines are not code",
			src:  "package p\n// c\nvar x = 1\n",
			want: map[int]bool{1: true, 3: true},
		},
		{
			name: "block comment lines are not code",
			src:  "package p\n\n/* a\nb */\nvar x = 1\n",
			want: map[int]bool{1: true, 5: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := codeLines("test.go", []byte(tt.src))
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for l := range tt.want {
				if !got[l] {
					t.Errorf("line %d: not marked as code; got %v", l, got)
				}
			}
		})
	}
}

// cfgWith builds a config with explicit budgets; 0 disables a rule.
func cfgWith(maxBlock int, maxRatio float64) Config {
	return Config{
		Classes: map[Class]ClassConfig{ClassDefault: {MaxBlockLines: new(maxBlock)}},
		Ratio:   RatioConfig{Max: new(maxRatio), Window: "file"},
	}
}

type wantFinding struct {
	rule string
	line int
}

func TestAnalyze(t *testing.T) {
	tests := []struct {
		name string
		src  string
		cfg  Config
		want []wantFinding
	}{
		{
			name: "block over budget",
			src:  "package p\n\n// a\n// b\n// c\nvar x = 1\n",
			cfg:  cfgWith(2, 0),
			want: []wantFinding{{RuleBlockLines, 3}},
		},
		{
			name: "block at budget passes",
			src:  "package p\n\n// a\n// b\nvar x = 1\n",
			cfg:  cfgWith(2, 0),
			want: nil,
		},
		{
			name: "multiline block comment over budget",
			src:  "package p\n\n/* a\nb\nc\nd */\nvar x = 1\n",
			cfg:  cfgWith(3, 0),
			want: []wantFinding{{RuleBlockLines, 3}},
		},
		{
			name: "blank line splits blocks under budget",
			src:  "package p\n\n// a\n// b\n\n// c\n// d\nvar x = 1\n",
			cfg:  cfgWith(3, 0),
			want: nil,
		},
		{
			name: "comment at EOF over budget",
			src:  "package p\n\nvar x = 1\n\n// a\n// b",
			cfg:  cfgWith(1, 0),
			want: []wantFinding{{RuleBlockLines, 5}},
		},
		{
			name: "ratio over max",
			src:  "package p\n\n// a\n// b\n// c\nvar x = 1\n",
			cfg:  cfgWith(0, 0.5),
			want: []wantFinding{{RuleRatio, 1}},
		},
		{
			name: "ratio at max passes",
			src:  "package p\nvar x = 1\n// a\n// b\nvar y = 1\nvar z = 1\n",
			cfg:  cfgWith(0, 0.5),
			want: nil,
		},
		{
			name: "unconfigured class falls back to default budgets",
			src:  "// Prose about the package.\n// More prose.\n// Even more prose.\npackage p\n",
			cfg:  cfgWith(2, 0.5),
			want: []wantFinding{{RuleBlockLines, 1}, {RuleRatio, 1}},
		},
		{
			name: "mixed line counts as code and comment",
			src:  "package p\nvar x = 1 // a\n",
			cfg:  cfgWith(0, 0.4),
			want: []wantFinding{{RuleRatio, 1}},
		},
		{
			name: "both rules disabled",
			src:  "// a\n// b\n// c\npackage p\n",
			cfg:  cfgWith(0, 0),
			want: nil,
		},
		{
			name: "no comments no findings",
			src:  "package p\n\nvar x = 1\n",
			cfg:  cfgWith(1, 0.1),
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fi := parse(t, tt.src)
			got := AnalyzeFile(fi.Fset, fi.File, fi.Src, tt.cfg)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d findings %+v, want %d %+v", len(got), got, len(tt.want), tt.want)
			}
			for i, w := range tt.want {
				if got[i].Rule != w.rule || got[i].Position.Line != w.line {
					t.Errorf("finding %d: got %s at line %d (%s), want %s at line %d",
						i, got[i].Rule, got[i].Position.Line, got[i].Message, w.rule, w.line)
				}
			}
		})
	}
}

// mustParseConfig overlays JSON on the defaults for class-behavior tests.
func mustParseConfig(t *testing.T, s string) Config {
	t.Helper()
	cfg, err := ParseConfig([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestAnalyzeClasses(t *testing.T) {
	header := "// Copyright 2026 The Yap Authors.\n// Licensed under the Apache License, Version 2.0.\n" +
		strings.Repeat("// more legal text\n", 10)
	tests := []struct {
		name string
		src  string
		cfg  Config
		want []wantFinding
	}{
		{
			name: "license header exempt under defaults",
			src:  header + "\npackage p\n\nvar x = 1\n",
			cfg:  DefaultConfig(),
			want: nil,
		},
		{
			name: "docfile exempt under defaults",
			src:  strings.Repeat("// prose\n", 30) + "package p\n",
			cfg:  DefaultConfig(),
			want: nil,
		},
		{
			name: "docfile budget re-enabled by config",
			src:  strings.Repeat("// prose\n", 5) + "package p\n",
			cfg:  mustParseConfig(t, `{"classes": {"docfile": {"maxBlockLines": 3}}}`),
			want: []wantFinding{{RuleBlockLines, 1}},
		},
		{
			name: "header counted in ratio when exclusion turned off",
			src:  header + "\npackage p\n\nvar x = 1\n",
			cfg:  mustParseConfig(t, `{"classes": {"header": {"excludeFromRatio": false}}}`),
			want: []wantFinding{{RuleRatio, 1}},
		},
		{
			name: "default comments still counted around an exempt header",
			src:  header + "\npackage p\n\n// a\n// b\n// c\nvar x = 1\n",
			cfg:  DefaultConfig(),
			want: []wantFinding{{RuleRatio, 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fi := parse(t, tt.src)
			got := AnalyzeFile(fi.Fset, fi.File, fi.Src, tt.cfg)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d findings %+v, want %d %+v", len(got), got, len(tt.want), tt.want)
			}
			for i, w := range tt.want {
				if got[i].Rule != w.rule || got[i].Position.Line != w.line {
					t.Errorf("finding %d: got %s at line %d (%s), want %s at line %d",
						i, got[i].Rule, got[i].Position.Line, got[i].Message, w.rule, w.line)
				}
			}
		})
	}
}

// lines builds an added-line set.
func lines(ls ...int) map[int]bool {
	m := make(map[int]bool)
	for _, l := range ls {
		m[l] = true
	}
	return m
}

func TestAnalyzeDiff(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		cfg     Config
		added   map[int]bool
		want    []wantFinding
		message string
	}{
		{
			name:  "untouched over-budget block is filtered",
			src:   "package p\n\n// a\n// b\n// c\nvar x = 1\n",
			cfg:   cfgWith(2, 0),
			added: lines(6),
			want:  nil,
		},
		{
			name:  "touched over-budget block is reported",
			src:   "package p\n\n// a\n// b\n// c\nvar x = 1\n",
			cfg:   cfgWith(2, 0),
			added: lines(4),
			want:  []wantFinding{{RuleBlockLines, 3}},
		},
		{
			name:    "new file is judged as a whole",
			src:     "package p\n\n// a\n// b\n// c\nvar x = 1\n",
			cfg:     cfgWith(0, 0.5),
			added:   lines(1, 2, 3, 4, 5, 6),
			want:    []wantFinding{{RuleRatio, 1}},
			message: "comment-to-code ratio 1.50",
		},
		{
			name:  "comment-only change slides while the file is compliant",
			src:   "package p\nvar a = 1\nvar b = 1\nvar c = 1\n// new note\nvar d = 1\n",
			cfg:   cfgWith(0, 0.5),
			added: lines(5),
			want:  nil,
		},
		{
			name:    "comment-only change flagged when the file is over",
			src:     "package p\n// old\n// old\nvar x = 1\n// new\n// new\n",
			cfg:     cfgWith(0, 0.5),
			added:   lines(5, 6),
			want:    []wantFinding{{RuleRatio, 1}},
			message: "comment-to-code ratio 2.00",
		},
		{
			name:  "mixed change with a good ratio passes despite the file",
			src:   "// old\n// old\n// old\n// old\npackage p\nvar a = 1\n// doc\nvar b = 1\nvar c = 1\nvar d = 1\nvar e = 1\n",
			cfg:   cfgWith(0, 0.5),
			added: lines(7, 8, 9, 10, 11),
			want:  nil,
		},
		{
			name:    "mixed change with a bad ratio is flagged on its own",
			src:     "package p\nvar a = 1\nvar b = 1\n// y1\n// y2\n// y3\n// y4\nvar c = 1\n",
			cfg:     cfgWith(0, 0.5),
			added:   lines(4, 5, 6, 7, 8),
			want:    []wantFinding{{RuleRatio, 4}},
			message: "ratio of the change 4.00",
		},
		{
			name:  "added header stays out of the change ratio",
			src:   "// Copyright Yap Authors.\n// Licensed under Apache.\n\npackage p\nvar x = 1\nvar y = 1\n",
			cfg:   DefaultConfig(),
			added: lines(1, 2, 3, 6),
			want:  nil,
		},
		{
			name:  "pure deletion yields nothing",
			src:   "package p\n\n// a\n// b\n// c\nvar x = 1\n",
			cfg:   cfgWith(2, 0.1),
			added: lines(),
			want:  nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fi := parse(t, tt.src)
			got := AnalyzeFileDiff(fi.Fset, fi.File, fi.Src, tt.cfg, tt.added)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d findings %+v, want %d %+v", len(got), got, len(tt.want), tt.want)
			}
			for i, w := range tt.want {
				if got[i].Rule != w.rule || got[i].Position.Line != w.line {
					t.Errorf("finding %d: got %s at line %d (%s), want %s at line %d",
						i, got[i].Rule, got[i].Position.Line, got[i].Message, w.rule, w.line)
				}
			}
			if tt.message != "" && (len(got) == 0 || !strings.Contains(got[0].Message, tt.message)) {
				t.Errorf("message = %q, want containing %q", got[0].Message, tt.message)
			}
		})
	}
}

func TestAnalyzeSourceParseError(t *testing.T) {
	if _, err := AnalyzeSource("bad.go", []byte("not go\n"), DefaultConfig()); err == nil {
		t.Fatal("want parse error, got nil")
	}
}

func TestCheckRatioNoCode(t *testing.T) {
	ws := []window{{position: token.Position{Filename: "test.go", Line: 1, Column: 1}, codeLines: 0, byClass: map[Class]int{ClassDefault: 3}}}
	got := checkRatio(ws, cfgWith(0, 0.5))
	if len(got) != 1 || got[0].Rule != RuleRatio {
		t.Fatalf("got %+v, want one %s finding", got, RuleRatio)
	}
}
