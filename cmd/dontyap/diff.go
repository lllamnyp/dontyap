package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// parseUnifiedDiff extracts the added-line sets of a unified diff, keyed by
// the new-side path with any a/ or b/ prefix stripped. Deleted files and
// pure-deletion hunks contribute nothing.
func parseUnifiedDiff(r io.Reader) (map[string]map[int]bool, error) {
	added := make(map[string]map[int]bool)
	var cur map[int]bool
	line := 0
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		t := sc.Text()
		switch {
		case strings.HasPrefix(t, "+++ "):
			cur, line = nil, 0
			if p := diffPath(t[4:]); p != "" {
				cur = added[p]
				if cur == nil {
					cur = make(map[int]bool)
					added[p] = cur
				}
			}
		case strings.HasPrefix(t, "--- "):
		case strings.HasPrefix(t, "@@ "):
			line = hunkNewStart(t)
		case strings.HasPrefix(t, "+"):
			if cur != nil && line > 0 {
				cur[line] = true
			}
			line++
		case strings.HasPrefix(t, " "):
			line++
		}
	}
	return added, sc.Err()
}

// diffPath cleans a +++ target: quoting undone, a trailing tab-separated
// annotation and the conventional b/ (or a/) prefix dropped; "" for
// /dev/null.
func diffPath(s string) string {
	if t, err := strconv.Unquote(s); err == nil && strings.HasPrefix(s, `"`) {
		s = t
	}
	s, _, _ = strings.Cut(s, "\t")
	if s == "/dev/null" {
		return ""
	}
	for _, pre := range []string{"b/", "a/"} {
		if strings.HasPrefix(s, pre) {
			return s[len(pre):]
		}
	}
	return s
}

// hunkNewStart pulls the new-side start line out of "@@ -l,s +l,s @@".
func hunkNewStart(s string) int {
	_, rest, ok := strings.Cut(s, "+")
	if !ok {
		return 0
	}
	num, _, _ := strings.Cut(rest, " ")
	num, _, _ = strings.Cut(num, ",")
	n, err := strconv.Atoi(num)
	if err != nil {
		return 0
	}
	return n
}

// loadDiff produces added-line sets keyed by absolute path, either from
// git diff against a base revision or from a unified diff in a file
// ("-" for stdin).
func loadDiff(base, path string, stdin io.Reader) (map[string]map[int]bool, error) {
	var (
		r    io.Reader
		root string
	)
	if base != "" {
		cmd := exec.Command("git", "diff", "-U0", "--no-color", "--no-ext-diff",
			"--src-prefix=a/", "--dst-prefix=b/", base)
		out, err := cmd.Output()
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
				return nil, fmt.Errorf("git diff %s: %s", base, strings.TrimSpace(string(ee.Stderr)))
			}
			return nil, fmt.Errorf("git diff %s: %v", base, err)
		}
		r = strings.NewReader(string(out))
	} else if path == "-" {
		r = stdin
	} else {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	}
	if out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output(); err == nil {
		root = strings.TrimSpace(string(out))
	}
	rel, err := parseUnifiedDiff(r)
	if err != nil {
		return nil, err
	}
	abs := make(map[string]map[int]bool, len(rel))
	for p, ls := range rel {
		abs[resolveDiffPath(root, p)] = ls
	}
	return abs, nil
}

// resolveDiffPath anchors a diff-relative path: at the repo root when that
// file exists, else at the working directory.
func resolveDiffPath(root, p string) string {
	if root != "" {
		if rp := filepath.Join(root, p); statExists(rp) {
			return rp
		}
	}
	ap, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return ap
}

func statExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// filesFromDiff lists the diff's surviving .go files, relative to the
// working directory where possible, in stable order.
func filesFromDiff(diffLines map[string]map[int]bool) []string {
	cwd, _ := os.Getwd()
	var files []string
	for p, ls := range diffLines {
		if len(ls) == 0 || !strings.HasSuffix(p, ".go") || !statExists(p) {
			continue
		}
		if cwd != "" {
			if rel, err := filepath.Rel(cwd, p); err == nil {
				p = rel
			}
		}
		files = append(files, p)
	}
	sort.Strings(files)
	return files
}

// changedOnly keeps the files the diff added lines to.
func changedOnly(files []string, diffLines map[string]map[int]bool) []string {
	var kept []string
	for _, f := range files {
		if len(addedFor(diffLines, f)) > 0 {
			kept = append(kept, f)
		}
	}
	return kept
}

func addedFor(diffLines map[string]map[int]bool, name string) map[int]bool {
	ap, err := filepath.Abs(name)
	if err != nil {
		return nil
	}
	return diffLines[filepath.Clean(ap)]
}
