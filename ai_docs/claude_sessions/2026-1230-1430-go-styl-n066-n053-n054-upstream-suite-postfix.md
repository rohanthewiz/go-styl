# Session: upstream suite, postfix conditions, arguments (N-066, N-053, N-054) (2026-12-30)

Session ID: `21669245-2293-41e6-9048-e7eb50c83cc8`

First batch of a `/work-next-list` run over the whole Open section (N-053 to
N-069). N-066 went first so the other fixes could be measured.

| | upstream suite | own corpus |
|---|---|---|
| before | 132/339 | 26/37 |
| N-053 | 138 | 27/38 |
| N-054 | 144 | 28/39 |

## N-066: the upstream suite in `difftest/`

- `difftest/fetch_upstream.sh` downloads the Stylus 0.64.0 source, checks it
  against a pinned checksum and unpacks `test/cases` and `test/images` into
  `difftest/upstream/` (git-ignored). The checksum covers the uncompressed
  tar, because GitHub doesn't promise stable gzip bytes.
- `TestUpstreamSuite` compiles 339 cases with both compilers, using the
  include paths of upstream's runner. Names containing `include`, `prefix.`,
  `hoist.` or `resolver` need JavaScript-only settings and are skipped.
- `upstream_known_diffs.txt` is its ratchet. Notes starting with `diff` or
  `go-error` are regenerated on each `UPDATE_KNOWN_DIFFS=1` run; any other
  note is kept.
- CI fetches the suite and runs both tests.

The first push had an absolute path from this machine in one generated note.
The next commit made the notes repo-relative. The old line is still in the
history (822aa2b); it was not rewritten.

## N-053: postfix `if` / `unless` / `for`

- `internal/parser/postfix.go`: `splitPostfix` cuts the modifiers off a
  childless line's text before `parseLine` classifies it, and `parsePostfix`
  wraps the statement in ordinary `If` and `For` nodes, the last modifier
  outermost. Nothing changed in migrate or the language server.
- Not a modifier: a word inside a string or brackets, `for` without `in`, and
  `if(` straight after the property (CSS's `if()`).
- On `f(x) = x if x > 1` the modifier goes into the body, where the parameters
  exist.
- `styl fmt` respells the statement inside (`postfixBody` in `respell.go`).
- `true`, `false` or `null` alone on a line is a value, and a lone word at the
  end of a function called for its value is its result (`MixinCall.Bare`,
  `execCtx.pure`). Both used to be "undefined mixin" errors.

## N-054: `arguments` and rest parameters

- `bindParams` binds `arguments` in every mixin and function: the values
  passed, then the defaults that filled in.
- `arguments` and a rest parameter print with spaces after `m(a, b)` and with
  commas after `m a, b` (`MixinCall.CommaArgs`), as in Stylus.
- Decision: when every argument has several parts
  (`shadow(0 1px red, 0 0 blue)`), the commas stay (`argList` in `eval.go`).
  Stylus prints `0 1px red 0 0 blue`, which no property accepts, and the
  tutorial and `examples/03` teach that form. In the README under Deliberate
  differences.
- `builtin.SpreadsLists`: the color and channel built-ins take a list as that
  many arguments, for `rgba(arguments)`.
- An empty list is false.

## Checks

`go vet`, `staticcheck`, the WASM build and all tests pass. `FuzzCompile` and
`FuzzFormat` ran 20s each per item without a failure.

## Next

Closed: N-066, N-053, N-054. Declined: None. Raised: N-070, N-071.
Deferred: None. Promoted: None. Moved: None. Updated: None (the Open intro now
points at `TestUpstreamSuite`). Full list: `ai_docs/todo/next-list.md`.
