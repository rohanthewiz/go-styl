# Session: a string that ends in a lone backslash (N-076) (2026-12-30)

Session ID: `e4d1ba72-0ee9-4ef4-9b80-04b1d5cdee25`

A string cut in the middle of an escape now prints as valid CSS. Its last
backslash used to escape the closing quote. Stylus has the same defect, so this
is a deliberate difference.

| sheet | before, and in Stylus | now |
|---|---|---|
| `substr('ab\2022', 0, 3)` | `'ab\'` | `'ab\\'` |
| `split('2', 'a\2022')` | `'a\' '0' '' ''` | `'a\\' '0' '' ''` |

## What changed

- `QuoteText` in `internal/value/value.go` doubles the last backslash when the
  run of them at the end of the text is odd. Backslashes pair up from the left,
  so an even run is whole escapes and stays: `'ab\\'` prints as written.
- It runs before the choice of quote, since neither quote helps here. `url()`
  with a variable and `embedurl()` call `QuoteText` too, so they are covered.
- `TestStringCutInsideAnEscape` in `string_quotes_test.go`, more rows in
  `TestQuoteText`; README "Deliberate differences" and `ai_docs/skill/SKILL.md`.

## Why doubled, and why only in print

Doubling keeps the character: the text has a backslash there and `length()`
counts it. Dropping it would print a different string.

The value's text is unchanged, as in N-075, so `s + '2022'` completes the escape
again and gives `'ab\2022'`.

## Checks

| | result |
|---|---|
| `.styl` sheets in the other local projects | 106: 99 identical, 7 fail with the same error before and after |
| own corpus | 40/51, unchanged |
| upstream suite | 237/339, unchanged |

All tests, the race detector on the root package and `internal/`, `go vet`,
`staticcheck` (the local one; CI pins 2025.1.1), the WASM build, and 20s of
`FuzzCompile`.

When comparing with Stylus, don't use `p` as a property name: `p()` is a
Stylus built-in that inspects its arguments, so the line prints nothing to the
CSS or throws.

## Found, not fixed

`{…}` inside a quoted attribute selector puts the text between the author's
quotes as is. `.c[type='{d}']` with `d = "it's"` gives `.c[type='it's']`, and
a cut string gives `[type='ab\']`. Stylus doesn't interpolate there. Raised as
N-077.

## Next

Closed: N-076. Declined: None. Raised: N-077. Deferred: None.
Promoted: None. Moved: None. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
