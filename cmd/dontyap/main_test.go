package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cleanSrc = `package p

// ok
func F() {}
`

// yappySrc violates only max-block-lines: an 11-line block against enough
// code to keep the ratio under the default 0.5.
var yappySrc = "package p\n\n" +
	strings.Repeat("// yap\n", 11) +
	"func F() int {\n" + strings.Repeat("\t_ = 0\n", 20) + "\treturn 0\n}\n"

func write(t *testing.T, dir, name, src string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestCleanFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "clean.go", cleanSrc)
	code, out, _ := runCLI(t, dir)
	if code != 0 || out != "" {
		t.Fatalf("code = %d, out = %q; want 0, empty", code, out)
	}
}

func TestFindingsTextAndExitCode(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "yappy.go", yappySrc)
	code, out, _ := runCLI(t, dir)
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	if !strings.Contains(out, "yappy.go:3:1:") || !strings.Contains(out, "[max-block-lines]") {
		t.Fatalf("out = %q", out)
	}
}

func TestJSONFormat(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "yappy.go", yappySrc)
	code, out, _ := runCLI(t, "-format", "json", dir)
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	var findings []map[string]any
	if err := json.Unmarshal([]byte(out), &findings); err != nil {
		t.Fatalf("invalid json %q: %v", out, err)
	}
	if len(findings) != 1 || findings[0]["rule"] != "max-block-lines" || findings[0]["line"] != float64(3) {
		t.Fatalf("findings = %+v", findings)
	}
}

func TestJSONEmptyIsArray(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "clean.go", cleanSrc)
	_, out, _ := runCLI(t, "-format", "json", dir)
	if strings.TrimSpace(out) != "[]" {
		t.Fatalf("out = %q, want []", out)
	}
}

func TestParseErrorExitCode(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "bad.go", "not go\n")
	code, _, errb := runCLI(t, dir)
	if code != 2 || errb == "" {
		t.Fatalf("code = %d, stderr = %q; want 2 and error output", code, errb)
	}
}

func TestMissingPathExitCode(t *testing.T) {
	code, _, _ := runCLI(t, "/nonexistent-dontyap-test")
	if code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
}

func TestNoArgsUsage(t *testing.T) {
	code, _, errb := runCLI(t)
	if code != 2 || !strings.Contains(errb, "usage:") {
		t.Fatalf("code = %d, stderr = %q", code, errb)
	}
}

func TestSkipsTestdataAndVendor(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "clean.go", cleanSrc)
	write(t, dir, "testdata/yappy.go", yappySrc)
	write(t, dir, "vendor/yappy.go", yappySrc)
	write(t, dir, ".hidden/yappy.go", yappySrc)
	code, _, _ := runCLI(t, dir)
	if code != 0 {
		t.Fatalf("code = %d, want 0 (skipped dirs linted?)", code)
	}
	// Naming a skipped dir explicitly lints it.
	code, _, _ = runCLI(t, filepath.Join(dir, "testdata"))
	if code != 1 {
		t.Fatalf("explicit testdata: code = %d, want 1", code)
	}
}

func TestDotDotDotAlias(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "sub/yappy.go", yappySrc)
	code, _, _ := runCLI(t, dir+"/...")
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
}

func TestFlagOverrides(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "yappy.go", yappySrc)
	code, _, _ := runCLI(t, "-max-block-lines", "0", dir)
	if code != 0 {
		t.Fatalf("disabled block rule: code = %d, want 0", code)
	}
	write(t, dir, "clean.go", cleanSrc)
	code, out, _ := runCLI(t, "-max-block-lines", "0", "-max-ratio", "0.01", filepath.Join(dir, "clean.go"))
	if code != 1 || !strings.Contains(out, "[max-ratio]") {
		t.Fatalf("code = %d, out = %q; want ratio finding", code, out)
	}
}

func TestConfigFileAndAutoDiscovery(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "four.go", "package p\n\n// a\n// b\n// c\n// d\nfunc F() int {\n\t_ = 0\n\t_ = 0\n\t_ = 0\n\t_ = 0\n\treturn 0\n}\n")
	cfgPath := write(t, dir, "cfg.json", `{"classes": {"default": {"maxBlockLines": 3}}, "ratio": {"max": 0}}`)

	code, out, _ := runCLI(t, "-config", cfgPath, dir)
	if code != 1 || !strings.Contains(out, "comment block is 4 lines, max 3") {
		t.Fatalf("code = %d, out = %q", code, out)
	}

	write(t, dir, ".dontyap.json", `{"classes": {"default": {"maxBlockLines": 3}}, "ratio": {"max": 0}}`)
	t.Chdir(dir)
	code, _, _ = runCLI(t, ".")
	if code != 1 {
		t.Fatalf("auto-discovered config: code = %d, want 1", code)
	}
}

func TestBadConfigExitCode(t *testing.T) {
	dir := t.TempDir()
	cfgPath := write(t, dir, "cfg.json", `{"maxYap": 1}`)
	code, _, errb := runCLI(t, "-config", cfgPath, dir)
	if code != 2 || !strings.Contains(errb, "unknown field") {
		t.Fatalf("code = %d, stderr = %q", code, errb)
	}
}
