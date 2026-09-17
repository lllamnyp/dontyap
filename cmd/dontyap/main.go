// Command dontyap lints Go comments for length and volume.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/lllamnyp/dontyap"
	"github.com/lllamnyp/dontyap/yamlscan"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("dontyap", flag.ContinueOnError)
	fl.SetOutput(stderr)
	var (
		configPath = fl.String("config", "", "config file (default: .dontyap.json if present)")
		format     = fl.String("format", "text", "output format: text or json")
		maxBlock   = fl.Int("max-block-lines", -1, "max comment-block lines for the default class, 0 disables")
		maxRatio   = fl.Float64("max-ratio", -1, "max comment-to-code ratio, 0 disables")
		includeGen = fl.Bool("include-generated", false, "lint generated files too")
		diffBase   = fl.String("diff", "", "judge only the changes since this git revision (or range)")
		diffFile   = fl.String("diff-file", "", "judge only the changes in this unified diff, - for stdin")
	)
	fl.Usage = func() {
		fmt.Fprintln(stderr, "usage: dontyap [flags] <file|dir|dir/...>...")
		fl.PrintDefaults()
	}
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *diffBase != "" && *diffFile != "" {
		fmt.Fprintln(stderr, "dontyap: -diff and -diff-file are mutually exclusive")
		return 2
	}
	diffMode := *diffBase != "" || *diffFile != ""
	if fl.NArg() == 0 && !diffMode {
		fl.Usage()
		return 2
	}
	if *format != "text" && *format != "json" {
		fmt.Fprintf(stderr, "dontyap: unknown format %q\n", *format)
		return 2
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "dontyap: %v\n", err)
		return 2
	}
	if *maxBlock >= 0 {
		cc := cfg.Classes[dontyap.ClassDefault]
		cc.MaxBlockLines = new(*maxBlock)
		cfg.Classes[dontyap.ClassDefault] = cc
	}
	if *maxRatio >= 0 {
		cfg.Ratio.Max = new(*maxRatio)
	}

	var diffLines map[string]map[int]bool
	if diffMode {
		diffLines, err = loadDiff(*diffBase, *diffFile, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "dontyap: %v\n", err)
			return 2
		}
	}
	var files []string
	if fl.NArg() > 0 {
		files, err = collectFiles(fl.Args())
		if err != nil {
			fmt.Fprintf(stderr, "dontyap: %v\n", err)
			return 2
		}
	} else {
		files = filesFromDiff(diffLines)
	}
	if diffMode {
		files = changedOnly(files, diffLines)
	}
	gitGen := map[string]bool{}
	if !*includeGen {
		gitGen = generatedByGitattributes(files)
	}

	fset := token.NewFileSet()
	var findings []dontyap.Finding
	failed := false
	for _, name := range files {
		if gitGen[name] {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			fmt.Fprintf(stderr, "dontyap: %v\n", err)
			failed = true
			continue
		}
		var added map[int]bool
		if diffMode {
			added = addedFor(diffLines, name)
		}
		if isYAML(name) {
			if !*includeGen && yamlscan.IsGenerated(src) {
				continue
			}
			findings = append(findings, yamlscan.Analyze(name, src, cfg, added)...)
			continue
		}
		f, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			fmt.Fprintf(stderr, "dontyap: %v\n", err)
			failed = true
			continue
		}
		if !*includeGen && ast.IsGenerated(f) {
			continue
		}
		findings = append(findings, dontyap.AnalyzeFileDiff(fset, f, src, cfg, added)...)
	}

	if *format == "json" {
		printJSON(stdout, findings)
	} else {
		printText(stdout, findings)
	}
	switch {
	case failed:
		return 2
	case len(findings) > 0:
		return 1
	}
	return 0
}

func loadConfig(path string) (dontyap.Config, error) {
	if path != "" {
		return dontyap.LoadConfig(path)
	}
	cfg, err := dontyap.LoadConfig(".dontyap.json")
	if errors.Is(err, fs.ErrNotExist) {
		return dontyap.DefaultConfig(), nil
	}
	return cfg, err
}

// collectFiles expands args into .go files. Directories are walked
// recursively; dir/... is accepted as an alias. Explicitly named files are
// taken as-is.
func collectFiles(args []string) ([]string, error) {
	var files []string
	for _, arg := range args {
		if arg == "..." {
			arg = "."
		} else {
			arg = strings.TrimSuffix(arg, "/...")
		}
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			files = append(files, arg)
			continue
		}
		root := arg
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != root && skipDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if lintable(path) {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// generatedByGitattributes asks git which files carry linguist-generated.
// Without git, outside a repository, or on any error, nothing is skipped.
func generatedByGitattributes(files []string) map[string]bool {
	if len(files) == 0 {
		return nil
	}
	cmd := exec.Command("git", "check-attr", "-z", "linguist-generated", "--stdin")
	cmd.Stdin = strings.NewReader(strings.Join(files, "\x00") + "\x00")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	gen := make(map[string]bool)
	fields := strings.Split(string(out), "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		if v := fields[i+2]; v == "set" || v == "true" {
			gen[fields[i]] = true
		}
	}
	return gen
}

func isYAML(path string) bool {
	return strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml")
}

func lintable(path string) bool {
	return strings.HasSuffix(path, ".go") || isYAML(path)
}

// skipDir mirrors go tool conventions: vendor, testdata, and dot or
// underscore directories are invisible.
func skipDir(name string) bool {
	return name == "vendor" || name == "testdata" ||
		strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

func printText(w io.Writer, findings []dontyap.Finding) {
	for _, f := range findings {
		fmt.Fprintf(w, "%s: %s [%s]\n", f.Position, f.Message, f.Rule)
	}
}

type jsonFinding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Col     int    `json:"col"`
	EndLine int    `json:"endLine,omitempty"`
	EndCol  int    `json:"endCol,omitempty"`
	Rule    string `json:"rule"`
	Class   string `json:"class,omitempty"`
	Message string `json:"message"`
}

func printJSON(w io.Writer, findings []dontyap.Finding) {
	out := make([]jsonFinding, 0, len(findings))
	for _, f := range findings {
		out = append(out, jsonFinding{
			File:    f.Position.Filename,
			Line:    f.Position.Line,
			Col:     f.Position.Column,
			EndLine: f.EndPosition.Line,
			EndCol:  f.EndPosition.Column,
			Rule:    f.Rule,
			Class:   string(f.Class),
			Message: f.Message,
		})
	}
	enc := json.NewEncoder(w)
	enc.Encode(out)
}
