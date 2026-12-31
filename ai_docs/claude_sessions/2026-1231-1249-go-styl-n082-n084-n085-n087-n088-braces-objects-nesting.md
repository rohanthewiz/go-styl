# Session: escaped braces, variables in objects, nesting limits (N-082, N-084, N-085, N-087, N-088) (2026-12-31)

Session ID: `c07d7890-df97-4d06-a164-bb7c379be0df`

The second half of an unattended run over the Next list, after N-083 and N-086. Five
items, two of them found on the way. Open has N-080 left, which needs a decision from
the user, and N-089, a small one raised here.

| | before | now |
|---|---|---|
| `[a='\{x}']` with `x = foo` (N-082) | `[a='\foo']` | `[a='\{x}']` |
| `.a-\{x\}` (N-082) | error | `.a-\{x\}` |
| `{a: l} == {a: 1px}`, `l = 1px` exposed (N-085) | `false` | `true` |
| `+cache(l)` after `l` is assigned again (N-084) | the block for the old value | its own block |
| `c = 1 {z: 1}` (N-087) | prints `c = 1{z:1}` | a list of two |
| a megabyte of `(` (N-088) | ends the process | an error |
| 680 KB of CSS on one line (N-088) | 56 s | 0.3 s |

## How it works

- **Escaped braces.** `interpolateWith` in `internal/eval/m4.go` treats `\{` like the
  other escapes. The language server's `interpRE` does as well.
- **Variables in objects.** An object is shared, so it can't be replaced by a copy with
  the values. Instead it prints and compares with them (`internal/value/print.go`,
  `comparand` in `internal/value/equal.go`). Reading `o.a` is still live. For a CSS
  call that refers to variables, `CSSCall.Plain` writes the one with the values.
- **The key of `+cache()`** is `value.Key`, which has the reference and the value.
- **Objects as later items.** The brace scan runs before anything is parsed. It now
  follows the statement around the cursor (`statement` in
  `internal/parser/objects.go`). A block can't begin in an assignment, in a return or
  inside parentheses, so a `{` that stands apart there is an object.
- **Limits.** `internal/parser/limits.go` checks the nesting before anything else looks
  at the source: 256 levels, and 10,000 operators in one expression. Text that a sheet
  computes is checked where it is parsed.

## Decisions

- Outside quotes `\{` keeps its backslash, where Stylus drops it. That is how CSS
  writes a class with braces in its name, and `.a-{x}` is no selector.
- The limits apply to every compile, not just a sandboxed one. A stack overflow can't
  be recovered from, and no real sheet comes near them.
- After a property, `top 1 {z: 1}`, a `{` still opens a block.

## Changed for existing sheets

- An exposed variable that holds an object prints as `--obj: {cond: '(display: flex)'}`
  where it was `--obj: {cond: var(--cond)}`.
- The rest are the cases in the table, which were errors or wrong output.

## Checks

| | result |
|---|---|
| `.styl` sheets on this machine, plain and `styl migrate` | 578 of 578 identical |
| the same, all root variables exposed | 577 of 578; the other one is the `--obj` above |
| `styl fmt` on them | identical |
| upstream suite | 296/339, unchanged |
| random expressions with and without exposed variables | 400,000 more, same output |
| 59 odd shapes of 200 KB to 1 MB, default sandbox | all but two well under 1 s: one takes 1 s and 0.8 GB (N-089), one hits the 2 s timeout |
| benchmarks | about 3% slower, 1.3% more allocations, from the nesting check |

All tests, the race detector on the root package and `internal/`, `go vet`,
`staticcheck`, the WASM build, and 20s of `FuzzCompile`.

New tests: `nesting_test.go`, `TestEscapedBrace`, `TestExposedObject`,
`TestCacheKeyOfExposedVariable`, `TestObjectInList`, and in `difftest/corpus/`
`escaped-braces.styl` and `object-lists.styl`.

## Next

Closed: N-082, N-084, N-085, N-087, N-088. Declined: None. Raised: N-088, N-089.
Deferred: None. Promoted: None. Moved: None. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
