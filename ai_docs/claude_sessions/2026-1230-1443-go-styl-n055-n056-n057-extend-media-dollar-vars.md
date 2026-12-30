# Session: @extend, @media, $name (N-055, N-056, N-057) (2026-12-30)

Session ID: `21669245-2293-41e6-9048-e7eb50c83cc8`

Second batch of the `/work-next-list` run. The upstream suite went from 144 to
162 of 339, the own corpus from 28/39 to 31/42.

## N-055: `@extend`

- `internal/eval/extend.go` replaces `applyExtends`' single pass. While the
  sheet runs, each rule becomes an `extNode` nested as in the source, with its
  own selectors as written (`selfs`) and compiled (`sels`). Each target is an
  `extReq`.
- `resolve` hands the extending selectors to the targets. A rule that gains
  some passes them to the targets of its own `@extend`s and, combined with
  their selectors, to those of the rules nested in it. `path` stops a request
  from being followed twice, which ends cycles.
- `writeRules` recompiles the selectors of the rules reached. Migrate skips
  that for rules it nests and uses it for the ones it hoisted.
- Only rules above the `@extend` count, as in Stylus. If there are none, the
  ones below do; Stylus fails there.
- A target with no rule is now an error, or a note in migrate. `!optional`
  allows it.
- A selector with a placeholder anywhere in it is hidden.

## N-056: `@media`

- `internal/eval/media.go`: `atParams` evaluates whole queries held in
  variables, feature values and range bounds. A feature's name is never taken
  for a variable; `(width: 5px)` used to break when `width` was one.
- `mediaPlace` (in `execCtx`) carries the enclosing condition and where a
  nested `@media` prints: after the outer one, or at the end of the enclosing
  ruleset.
- `mergeQuery` follows Stylus's rules except where they lose a combination that
  can match. Those join correctly or stay nested.

## N-057: `$name`

- `$` is an identifier character in the lexer. The parser needed no change
  beyond stacked placeholder lines, because a `$name` line with a body was
  already a rule.
- `-$x` lexes as a minus and a name.

## Checks

Each item: `go vet`, `staticcheck`, WASM build, all tests, and 20s of each
fuzzer. `TestExtendTangle` has 60 rules that all extend each other.

## Next

Closed: N-055, N-056, N-057. Declined: None. Raised: None. Deferred: None.
Promoted: None. Moved: None. Updated: None.
Full list: `ai_docs/todo/next-list.md`.
