# Session: README, CLI, CI and v0.3.0 (N-067, N-068, N-069) (2026-12-30)

Session ID: `21669245-2293-41e6-9048-e7eb50c83cc8`

Last batch of the `/work-next-list` run over N-053 to N-069. All 17 items are
closed, and N-071, raised on the way, too.

| | before the run | after |
|---|---|---|
| upstream suite | 132/339 | 231/339 |
| own corpus | 26/37 | 39/50 |
| coverage of `cmd/styl` | 1.4% | 89.6% |
| `blocks-100` benchmark | 1.41 ms | 1.69 ms |

## N-067: README

Migrate section, limitations, extensions and roadmap checked against the code.
The skill doc and the tutorial said a file can't mix the two syntaxes; it can.

## N-068: CLI

- stdin (`-` or piped), `-I`, `-version`, several inputs.
- `run(args, stdio) int` in `cmd/styl/main.go`: no command calls `os.Exit`, so
  the tests run them in-process. `t.Chdir` is avoided because `go.mod` says Go
  1.23, which is what CI uses.

## N-069: release and CI

- `race` and `staticcheck` are jobs of their own in `ci.yml`.
- `internal/version` replaces the language server's version constant.
- Tag `v0.3.0` on the commit that adds this doc, once CI passed on it. No GitHub
  release page; earlier versions have none either.

The final fuzz run found that `styl fmt` needed two runs to settle when a block
comment's last line opens a block. Fixed, with the input saved.

## Performance

Compiling is about 19% slower than at the start, from the per-rule bookkeeping
of `@extend` and `@name`. The profile has no hot spot. The README's figure for
that sheet (1.7 ms) still holds.

## Changes that can alter existing output

For sheets written for go-styl rather than for Stylus:

- A rest parameter prints with spaces after `m(1px, 2px)`.
- An `@extend` target that no rule has is an error, and rules below the
  `@extend` are only reached when none above match.
- `10px + 50%` is `15px`, related units convert, `#369 + 10%` changes lightness.
- `type()` of a color is `rgba` or `hsla`, and of a list its first item's type.
- `/* … */` comments appear in expanded output.
- Nested `@media` rules are joined and printed after the outer one.

## Next

Closed: N-067, N-068, N-069. Declined: None. Raised: None. Deferred: None.
Promoted: None. Moved: None. Updated: N-070 (whether to add the error is the
user's call). Full list: `ai_docs/todo/next-list.md`.
