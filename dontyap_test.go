package dontyap

import (
	"go/parser"
	"go/token"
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

type span struct{ start, end int }

func TestBlocks(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []span
	}{
		{
			name: "consecutive line comments merge, blank line splits",
			src:  "package p\n\n// a\n// b\n\n// c\nvar x = 1\n",
			want: []span{{3, 4}, {6, 6}},
		},
		{
			name: "block comment is one group",
			src:  "package p\n\n/* one\ntwo\nthree */\nvar x = 1\n",
			want: []span{{3, 5}},
		},
		{
			name: "trailing comment does not merge with next line",
			src:  "package p\n\nvar x = 1 // d\n\n// e\nvar y = 2\n",
			want: []span{{3, 3}, {5, 5}},
		},
		{
			name: "trailing comment splits from directly following comment",
			src:  "package p\n\nvar x = 1 // d\n// e\nvar y = 2\n",
			want: []span{{3, 3}, {4, 4}},
		},
		{
			name: "comment at EOF",
			src:  "package p\n\nvar x = 1\n\n// tail\n// end",
			want: []span{{5, 6}},
		},
		{
			name: "header then blank then package",
			src:  "// Copyright\n// License\n\npackage p\n",
			want: []span{{1, 2}},
		},
		{
			name: "header attached to package clause",
			src:  "// Copyright\n// License\npackage p\n",
			want: []span{{1, 2}},
		},
		{
			name: "comments inside composite literal",
			src:  "package p\n\nvar m = map[string]int{\n\t// answer\n\t\"a\": 42, // trailing\n}\n",
			want: []span{{4, 4}, {5, 5}},
		},
		{
			name: "adjacent block comments on one line merge",
			src:  "package p\n\nvar s = /* a */ /* b */ 1\n",
			want: []span{{3, 3}},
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
			blocks := blocksOf(fi, defaultClassifier)
			var got []span
			for _, b := range blocks {
				got = append(got, span{b.StartLine, b.EndLine})
				if b.Class != ClassDefault {
					t.Errorf("block %v: class = %q, want %q", b, b.Class, ClassDefault)
				}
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
			name: "doc.go style file trips both rules",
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

func TestAnalyzeSourceParseError(t *testing.T) {
	if _, err := AnalyzeSource("bad.go", []byte("not go\n"), DefaultConfig()); err == nil {
		t.Fatal("want parse error, got nil")
	}
}

func TestCheckRatioNoCode(t *testing.T) {
	fi := parse(t, "package p\n\n// a\n")
	ws := []window{{pos: fi.File.Pos(), codeLines: 0, commentLines: 3}}
	got := checkRatio(fi, ws, cfgWith(0, 0.5))
	if len(got) != 1 || got[0].Rule != RuleRatio {
		t.Fatalf("got %+v, want one %s finding", got, RuleRatio)
	}
}
