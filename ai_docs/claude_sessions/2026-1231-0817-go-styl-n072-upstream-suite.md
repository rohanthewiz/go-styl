# Session: the rest of the upstream suite (N-072) (2026-12-31)

Session ID: `e4d1ba72-0ee9-4ef4-9b80-04b1d5cdee25`

The upstream Stylus suite went from 237 to 296 of 339. Each of the 43 cases left
has a note in `difftest/upstream_known_diffs.txt` that says why, so the score can
be read. Nearly all are deliberate.

About 14 of the 59 come from the comparison: `normalize` now also erases blanks
after commas and colons, blanks in comments, the quotes of `url()`, and every
color name rather than a hand-kept list.

## What changed

**At-rules** (`internal/eval/m5.go`, `internal/css/rule.go`). An at-rule can hold
declarations of its own, next to nested at-rules and rules: `@property`,
`@counter-style`, `@page` with margin boxes, and unknown at-rules outside a
selector. All of these were errors. Declarations alone make a `css.Rule` with the
header as its selector, as `@font-face` always did; in a mix they are a `Bare`
rule at the start of the `css.AtRule`. The merge and prune passes know such a rule
from a selector. An at-rule without a block (`@apply btn`) stays in its rule
instead of moving out of it. `@layer x {}` is kept when empty.

**Imports** (`internal/eval/resolve.go`, new). A path can be an expression, `**`
matches any depth, `card/card.styl` and `node_modules` packages are found, and a
nested import is also looked up beside the sheets that led to it. Conditions on a
CSS import are kept (`@import "a.css" layer(x)` was an error).

**Parser.** `{a} {b} {` in brace syntax (`isLoneInterp`), one-line `f(n){ n > 1 }`,
stacked selectors with a class in them, `div&` and `50%`, `(n)px`, `U+4??`,
`#e`, `height o.h = 5px`. A selector over nothing but comments is found in brace
syntax too: `markEmptyBodies` looks at the source as written, since the rewrites
before it drop the comments.

**Evaluator.** Interpolated selector lists split at their commas, `+cache()`,
`vendors`, `push(o.k, x)`, `match()` flags, `selector()` in a block that is kept and
run later, variables in `@supports`, functions in `@media`, `color + hsl()`.

## Changes for existing sheets

All follow Stylus: `match()` returns the matches or null, not a boolean;
`unshift(n, 2, 1)` puts 1 first; `:=` only assigns when the variable is unset;
`@import 'a.css'` keeps its quotes; `arguments` of `m(1 2 3)` is that list;
`called-from` outside a mixin is null, not a word.

## Decisions

- `auto - foo` stays an error, like `gpa + 10px`: the word is most likely a
  misspelled variable.
- A mixin that only declares properties is an error where a value is needed.
  Stylus prints `width: ;`.
- Lists stay values, `current-media()` stays as written, `&` at the root prints,
  and `@keyframes` get no prefixed copies (N-034).

## Bugs the checks found

- The `@keyframes` cases were about to be noted as "prefixed copies only".
  Comparing them block by block showed two real bugs: stacked `0%` / `50%` lines
  lost all but the last, and `@keyframes {'foo' + i}` lost its header.
- `FuzzCompile` found that `10**100..10**100` never ended, since adding 1 to such a
  number changes nothing. It was there before, and would hang a server that
  compiles sheets it doesn't trust. The input is kept in `testdata/fuzz`.
- The benchmark was 20% slower. Half was the vendor prefix check for `calc()`,
  made for every token; it is about 4% now. On macOS the CPU profile blamed
  `runtime.madvise`, which was wrong: user time on one core
  (`GOMAXPROCS=1`, `/usr/bin/time -p`) was the measure that worked.

## Checks

| | result |
|---|---|
| `.styl` sheets in the other local projects | 106: 99 identical, 7 fail with the same error before and after |
| `styl fmt` on the upstream cases | the CSS stays the same, but for blanks in two selectors, as before |
| own corpus | 40/51, unchanged |
| upstream suite | 296/339 |

All tests, the race detector on the root package and `internal/`, `go vet`,
`staticcheck` (the local one; CI pins 2025.1.1), the WASM build, and 15 to 40s of
each fuzzer.

## Next

Closed: N-072. Declined: None. Raised: N-078. Deferred: None.
Promoted: None. Moved: None. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
