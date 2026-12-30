# Session: compatibility review and word operators (N-052) (2026-12-30)

Session ID: `4d3a6de0-ce1f-4f4f-8614-1e6ea9c19ac5`

Asked what could be improved in go-styl, with an empty next list. The
answer was Stylus compatibility: common syntax either fails or compiles to
the wrong CSS without an error. The findings are logged as N-053 to N-069.
The worst one, word operators, was fixed here as N-052.

## The review

go-styl was run over the test suite that ships with Stylus 0.64
(`test/cases`, 356 `.styl` files, not included in the npm package). The
in-repo difftest said 25/36 with every gap deliberate, but its corpus was
written alongside the compiler and never touches most of these features.

| | before | after N-052 |
|---|---|---|
| match | 128 | 132 |
| compile error | 133 | 131 |
| different CSS | 78 | 76 |

That is out of 339 applicable cases. Another 17 cosmetic matches (`url()`
quoting, vendor `@keyframes`, comments) bring 132 to 149. The gain is small
because most failing files use several missing features at once.

The harness was a throwaway, not in the repo. To rebuild it for N-066:

- Get the 0.64.0 source tarball from GitHub; the installed npm `stylus`
  works as the reference compiler.
- Compile both sides compressed, with `test/images` and
  `test/cases/import.basic` as include paths, as upstream's `test/run.js`
  does, and compare with `difftest`'s `normalize`.
- Skip names containing `include`, `prefix.`, `hoist.` or `resolver`. They
  need JS-only settings.

Healthy: no fuzz crashes, race-clean, staticcheck-clean, no performance
problem.

## Word operators (N-052)

`is`, `isnt`, `is not`, `and`, `or`, `not`, `is a` and `is defined` were not
recognized. `x is 6` parsed as a three-item list, which is always true, so
the `if` body always ran, in `styl migrate` too.

- `internal/parser/wordops.go`: `wordOpAt` maps one to three IDENTs in infix
  position to an existing operator (`is` → `EQ`, `and` → `AND`, …). New ast
  ops are `token.ISA` (Binary) and `token.DEFINED` (Unary). The lexer still
  emits plain IDENTs, so `.is`, `{is: 1}` and `obj.or` keep working. This
  replaced `curInfixBP`, which only knew `in`.
- `not` is handled in `parseBinary`: a leading `not` negates the whole
  expression, as in Stylus; after an operator it negates that operand.
- `not(x)` glued stays CSS text in a property value or call arguments (as
  `in` does), and is a negation elsewhere.
- `exprStatement`: a line such as `n is 5`, `not v` or `type(v) == 'unit'` is
  an expression (a function's implicit return), not a property. A cheap token
  scan runs first, so ordinary declarations aren't parsed twice.
- `internal/eval/wordops.go`: `isDefined` (variables, functions, built-ins,
  color keywords; anything but a plain name is an error) and `isA`.
- `styl-lsp` completes the new keywords.

### Fixes it depended on

- **`==` compared printed CSS.** `type(x) == 'unit'`, `"a" == 'a'`,
  `foo == 'foo'`, `5px == 5` and `white == #fff` were all false. The initial
  review missed this; it showed up when checking what `is` should mean.
  `value.Equal` (`internal/value/equal.go`) now compares values the way
  Stylus coerces them, and `in` and `index()` use it too.
- **`and`/`or`/`&&`/`||`** skip the right side when the left decides, and
  return an operand. Without the skip, `x is defined and x > 5` was an error
  for an undefined `x`.
- **`value.Truthy`**: a zero with a unit (`0px`, `0%`) is true.

These can change the output of existing sheets that use `==`, `&&`, `||` or
`in`.

### Deliberate differences (README)

- `and` binds tighter than `or`. Stylus's grouping depends on how operands
  are written: `f and t or t` is `f and (t or t)` with variables, but
  `0 and 1 or 1` is `(0 and 1) or 1`.
- `is not defined` and `is not a` negate the test. Stylus reads `!=` against
  the word, which is always true.
- `a and not b` and `x not in list` work; Stylus rejects them.
- Not reproduced, noted in `Equal`'s comment: `true == 1` and `5 == (5 6)`.

## Tests

- `word_ops_test.go`: branch table, values and implicit returns, positioned
  errors, migrate.
- `internal/value/equal_test.go`: equality table.
- `difftest/corpus/word-operators.styl` matches the reference; the difftest
  score is 26/37.
- Two seeds added to `FuzzCompile`. `FuzzCompile` and `FuzzFormat` ran 20s
  each without a failure.
- `go test -race ./...`, `go vet`, `staticcheck` and the WASM build pass.
  Benchmarks against the previous commit show no change in time or
  allocations.

## Suggested order

N-066 (official suite in `difftest/`) first, so later fixes show in the
score, then N-053 (postfix `if`/`for`), the most harmful silent gap left.

## Next

Closed: N-052 (logged and closed this session). Declined: None.
Raised: N-052, N-053, N-054, N-055, N-056, N-057, N-058, N-059, N-060,
N-061, N-062, N-063, N-064, N-065, N-066, N-067, N-068, N-069.
Deferred: None. Promoted: None. Moved: None. Updated: None.
Full list: `ai_docs/todo/next-list.md`.
