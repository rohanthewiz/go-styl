# Session: values between quotes in a selector (N-077) (2026-12-31)

Session ID: `a78161b5-d23a-46ab-9045-5f48386fbf53`

`{…}` inside a quoted attribute selector now always gives one valid CSS string.
The value used to go between the author's quotes as is. With `s = "it's"`,
`d = 'say "hi"'` and `c = substr('ab\2022', 0, 3)`:

| source | before | now |
|---|---|---|
| `.c[a='{s}']` | `[a='it's']` | `[a="it's"]` |
| `.c[a='{s} {d}']` | `[a='it's say "hi"']` | `[a='it\'s say "hi"']` |
| `.c[a='{c}']` | `[a='ab\']` | `[a='ab\\']` |

The item only named selectors. `@supports`, `@media`, other at-rules,
`calc('{s}')` and `url('{s}.png')` had the same defect, since all of them go
through `interpolateWith`. The one fix there covers them.

## What changed

- `interpolateWith` in `internal/eval/m4.go` follows the quotes in the source
  text. It collects each string on its own and passes it to `value.QuoteText`
  when it closes, so the rules are those of N-075 and N-076.
- `TestInterpolatedIntoQuotedCSS` in `string_quotes_test.go`; README and
  `ai_docs/skill/SKILL.md`.

## Details

- Only quotes in the source open and close strings, not those in a value:
  `[a={q}]` with `q = '"it"'` is still `[a="it"]`.
- An escaped quote outside a string (`.it\'s-{x}`) doesn't open one.
- A string that never closes is left as it was, with its groups filled in.
- After an unmatched `{` the rest has no groups, as before. The first draft of
  the fix lost that rule, which showed on reading the diff. The new test has a
  case for it.
- `@extend` compares selectors as text, so `@extend .c[a='{s}']` finds a rule
  written `.c[a="it's"]`, but not one written `.c[a='it\'s']`.

## Checks

| | result |
|---|---|
| old and new `interpolateWith`, 3 million random inputs, values without quotes or backslashes | identical |
| `.styl` sheets in the other local projects | 106 of 106 identical; 7 of them don't compile, before or after |
| own corpus | 41/53, unchanged |
| upstream suite | 296/339, unchanged |

All tests, the race detector on the root package and `internal/`, `go vet`,
`staticcheck`, the WASM build, and 20s of `FuzzCompile`. 14 of the 20 new cases
fail on the old code; the other six pin what must not change. The random
comparison was a one-off and isn't in the repo.

## Found, not fixed

`[a='\{x}']` substitutes `x`, though the same escape works in a string in a
property value. It was like that before. Raised as N-082.

## Next

Closed: N-077. Declined: None. Raised: N-082. Deferred: None.
Promoted: None. Moved: None. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
