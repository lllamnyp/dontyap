# dontyap

Don't Yap! — a linter that keeps Go and YAML comments terse. Comments that
ramble, restate the code, or bury the one useful sentence in a paragraph are
defects; dontyap makes two of them mechanically detectable:

- **max-block-lines** — a comment block longer than its line budget.
- **max-ratio** — a file whose comment-to-code line ratio is too high.

## Install

```
go install github.com/lllamnyp/dontyap/cmd/dontyap@latest
```

Prebuilt linux and macOS binaries (amd64, arm64) are on the
[releases page](https://github.com/lllamnyp/dontyap/releases).

## Usage

```
dontyap ./...
dontyap -format json pkg file.go
```

Directories are walked recursively for `.go`, `.yaml`, and `.yml` files;
`dir/...` works too. `vendor`, `testdata`, and dot or underscore directories
are skipped, as the go tool does; explicitly named paths are always walked.

Generated files are skipped: those with the standard
`// Code generated ... DO NOT EDIT.` marker (`#` for YAML), and — when
running inside a git repository — those with the `linguist-generated`
attribute in `.gitattributes`. `-include-generated` lints them anyway.

Exit codes: 0 clean, 1 findings, 2 error (bad flags or config, unreadable or
unparsable file).

### Flags

| flag | default | meaning |
|---|---|---|
| `-config` | `.dontyap.json` if present | config file |
| `-format` | `text` | `text` (`file:line:col: message [rule]`) or `json` |
| `-max-block-lines` | 10 | budget for the default class, 0 disables |
| `-max-ratio` | 0.5 | ratio limit, 0 disables |
| `-include-generated` | off | lint generated files too |
| `-diff` | off | judge only the changes since a git revision or range |
| `-diff-file` | off | judge only the changes in a unified diff, `-` for stdin |

Flags override the config file.

## Config

```json
{
  "classes": {
    "default": { "maxBlockLines": 8 },
    "header": { "excludeFromRatio": false },
    "docfile": { "maxBlockLines": 40 }
  },
  "ratio": { "max": 0.4, "window": "file" }
}
```

Omitted keys keep their defaults; an explicit `maxBlockLines: 0` means
unlimited. Every comment block is **classified** before it is judged, and
budgets are per class:

| class | matches | maxBlockLines | excludeFromRatio |
|---|---|---|---|
| `header` | the file's first comment group, above the package clause, with copyright or license wording | 0 (unlimited) | true |
| `docfile` | every block in a file whose only code is the package clause (`doc.go` and friends) | 0 (unlimited) | true |
| `default` | everything else | 10 | false |

Classes with `excludeFromRatio` keep their comment lines out of the ratio
numerator. The roadmap adds godoc and inline comments as further classes —
each is a classifier plus a config key, not a rewrite.

## What is measured

**A block** is go/ast's comment group: adjacent comments with no blank line
and no code token between them. A blank line or any code splits blocks
(a trailing comment is its own block); indentation does not. This matches
how godoc decides what a doc comment is. Block length is physical lines
spanned.

**The ratio** is comment lines over code lines, computed per file. A comment
line bears part of a comment block; a code line bears at least one
non-comment token (a multi-line raw string is code on every line it spans); a
line with code and a trailing comment counts as both; blank lines are
neither. The window is a config key because per-declaration windows are on
the roadmap.

**YAML** follows the same rules through a tokenizer, not a parser: grouping
and line accounting are as above, a `#` inside a quoted or block scalar is
content, `---` separators are code, and malformed YAML (a helm template,
say) degrades to a best-effort scan instead of an error. License headers and
comment-only files land in the same `header` and `docfile` classes; classes
for the YAML-specific shapes — `values.yaml` documentation, templates,
marker comments — are still open questions.

## Diff mode

`-diff <rev>` (or `-diff-file`) judges only what a change did, so dontyap
can gate new yapping in a codebase whose history would never pass. Comment
blocks are reported only when the change touched them. The ratio dispatches
per file:

- **New or fully rewritten files** are judged as whole files.
- **Comment-only changes** slide as long as the whole file stays compliant.
- **Changes adding both code and comments** are judged on their own added
  lines: +5 comment lines on +50 code lines passes even in a yappy file,
  +50 on +3 is flagged even in a clean one.

Without path arguments, diff mode lints every changed `.go` file. One
`ratio.max` governs both the file and the change judgment. Diff mode is a
CLI concern: the go/analysis adapter stays whole-file, since drivers like
golangci-lint layer their own new-code filtering on top.

## Recipes

Judge the uncommitted work, everything since a branch point, or exactly one
commit:

```
dontyap -diff HEAD
dontyap -diff origin/main
dontyap -diff 'HEAD~1..HEAD'
```

Judge what you are about to commit:

```
git diff --cached -U0 | dontyap -diff-file -
```

Gate CI: `dontyap ./...` (or `-diff "$BASE_SHA"` for change-only gating)
exits 1 on findings, and the text output is the `file:line:col:` convention
CI annotators understand. `-format json` feeds anything richer.

To lint changed files *in full* rather than judging the change, feed the
file list instead:

```
git diff --name-only --diff-filter=d HEAD~1 -- '*.go' | xargs -r dontyap
```

## go/analysis

`analyzer.New(cfg)` and the flag-driven `analyzer.Analyzer` wrap the engine
as a `*analysis.Analyzer` for vet-style drivers and golangci-lint custom
plugins. The root package is pure stdlib; only the adapter imports x/tools.

## Roadmap

More classes: godoc (bigger budget), inline comments (smallest budget),
directives like `//go:generate` (exempt); YAML-specific classes (helm
`values.yaml` docs, template comments); `//dontyap:ignore` suppression;
per-declaration ratio windows.
