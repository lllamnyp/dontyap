package main

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseUnifiedDiff(t *testing.T) {
	tests := []struct {
		name string
		diff string
		want map[string]map[int]bool
	}{
		{
			name: "u0 modification",
			diff: "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -4,0 +5,2 @@\n+// one\n+// two\n",
			want: map[string]map[int]bool{"x.go": {5: true, 6: true}},
		},
		{
			name: "new file with omitted count",
			diff: "--- /dev/null\n+++ b/y.go\n@@ -0,0 +1 @@\n+package p\n",
			want: map[string]map[int]bool{"y.go": {1: true}},
		},
		{
			name: "deleted file contributes nothing",
			diff: "--- a/z.go\n+++ /dev/null\n@@ -1,3 +0,0 @@\n-package p\n-\n-var x = 1\n",
			want: map[string]map[int]bool{},
		},
		{
			name: "context lines advance the counter",
			diff: "--- a/x.go\n+++ b/x.go\n@@ -1,3 +1,4 @@\n package p\n \n+// new\n var x = 1\n",
			want: map[string]map[int]bool{"x.go": {3: true}},
		},
		{
			name: "pure deletion hunk leaves an empty set",
			diff: "--- a/x.go\n+++ b/x.go\n@@ -3,1 +2,0 @@\n-// gone\n",
			want: map[string]map[int]bool{"x.go": {}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseUnifiedDiff(strings.NewReader(tt.diff))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// initRepo commits cleanSrc as base.go and yappySrc as old.go, so old.go's
// pre-existing findings must stay silent in diff mode.
func initRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "config", "user.email", "t@t")
	gitIn(t, dir, "config", "user.name", "t")
	write(t, dir, "base.go", cleanSrc)
	write(t, dir, "old.go", yappySrc)
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func TestDiffModeAgainstRevision(t *testing.T) {
	dir := initRepo(t)
	write(t, dir, "base.go", cleanSrc+"\n"+strings.Repeat("// yap\n", 11))
	t.Chdir(dir)

	code, out, _ := runCLI(t, "-diff", "HEAD", ".")
	if code != 1 {
		t.Fatalf("code = %d, out = %q; want 1", code, out)
	}
	if !strings.Contains(out, "base.go") || strings.Contains(out, "old.go") {
		t.Fatalf("out = %q; want only the changed file flagged", out)
	}

	code, out, _ = runCLI(t, "-diff", "HEAD")
	if code != 1 || !strings.Contains(out, "base.go") {
		t.Fatalf("no-args diff mode: code = %d, out = %q", code, out)
	}
}

func TestDiffModeCleanChange(t *testing.T) {
	dir := initRepo(t)
	write(t, dir, "base.go", strings.Replace(cleanSrc, "// ok", "// still ok", 1))
	t.Chdir(dir)
	code, out, _ := runCLI(t, "-diff", "HEAD", ".")
	if code != 0 {
		t.Fatalf("code = %d, out = %q; want 0", code, out)
	}
}

func TestDiffFileFromStdin(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mod.go", "package p\n\n// a\n// b\n// c\nfunc F() {}\n")
	t.Chdir(dir)
	diff := "--- a/mod.go\n+++ b/mod.go\n@@ -2,0 +3,3 @@\n+// a\n+// b\n+// c\n"
	code, out, _ := runCLIStdin(t, strings.NewReader(diff), "-max-block-lines", "2", "-max-ratio", "0", "-diff-file", "-", ".")
	if code != 1 || !strings.Contains(out, "mod.go:3:1:") {
		t.Fatalf("code = %d, out = %q; want block finding at mod.go:3:1", code, out)
	}
}

func TestDiffFlagsMutuallyExclusive(t *testing.T) {
	code, _, errb := runCLI(t, "-diff", "HEAD", "-diff-file", "x.diff", ".")
	if code != 2 || !strings.Contains(errb, "mutually exclusive") {
		t.Fatalf("code = %d, stderr = %q", code, errb)
	}
}

func TestDiffModeBadRevision(t *testing.T) {
	dir := initRepo(t)
	t.Chdir(dir)
	code, _, errb := runCLI(t, "-diff", "no-such-rev", ".")
	if code != 2 || !strings.Contains(errb, "git diff") {
		t.Fatalf("code = %d, stderr = %q", code, errb)
	}
}

func TestResolveDiffPathFallsBackToCwd(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "w.go", cleanSrc)
	t.Chdir(dir)
	abs, _ := filepath.Abs("w.go")
	if got := resolveDiffPath("", "w.go"); got != abs {
		t.Errorf("got %q, want %q", got, abs)
	}
}
