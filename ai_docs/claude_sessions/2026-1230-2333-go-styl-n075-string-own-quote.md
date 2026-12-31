# Session: strings that contain their own quote (N-075) (2026-12-30)

Session ID: `da16d283-e2b2-4883-b036-6bfe82444de0`

A computed string whose text contains the quote it would print with now prints
as valid CSS. Stylus prints broken CSS for these, so this is a deliberate
difference.

| sheet | before | now |
|---|---|---|
| `"it's" + "x"` | `'it'sx'` | `"it'sx"` |
| `split(',', "it's,x")` | `'it's' 'x'` | `"it's" 'x'` |
| `selector()` in `.b[type='x']` | `'.b[type='x']'` | `".b[type='x']"` |
| `"x {d} y"`, `d` is `say "hi"` | `"x say "hi" y"` | `'x say "hi" y'` |
| `url(p)`, `p` is `a"b.png` | `url("a"b.png")` | `url('a"b.png')` |
| text with both quotes | `'it's "x"'` | `'it\'s "x"'` |

## What changed

- `QuoteText(text, quote)` in `internal/value/value.go`. It keeps the string's
  quote when the text has no unescaped one, takes the other quote when only
  that is free, and escapes when the text has both. A backslash and the
  character after it are a pair, as in the lexer, so `it\'s` stays as written.
- `Str.CSS` calls it, which covers every built-in, `+`, and `{…}` inside a
  string.
- `url()` with a variable (`evalURL`) and `embedurl()` add quotes of their own
  and had the same defect, so they call it too. The item didn't mention them.
- `string_quotes_test.go`, `TestQuoteText`; README "Deliberate differences" and
  `ai_docs/skill/SKILL.md`.

## Why at the point of printing

The value keeps its plain text. Escaping where strings are built would put a
backslash into the text, which `length()`, comparisons, `unquote()` and `{…}`
in a selector would then see.

The other quote is tried before escaping because it leaves the text as written.

## Checks

| | result |
|---|---|
| `.styl` sheets in the other local projects | 106, identical; 7 don't compile on their own, before or after |
| own corpus | 40/51, unchanged |
| upstream suite | 237/339, unchanged |

All tests, the race detector on the root package and `internal/`, `go vet`,
`staticcheck` (the local 2026.2.2; CI pins 2025.1.1), the WASM build, and 20s of
`FuzzCompile`.

## Found, not fixed

A string cut in the middle of an escape ends in a lone backslash, which escapes
the closing quote: `substr('ab\2022', 0, 3)` prints `'ab\'`, and
`split('2', 'a\2022')` starts with `'a\'`. This was so before, and changing the
quote doesn't help. Raised as N-076.

## Next

Closed: N-075. Declined: None. Raised: N-076. Deferred: None.
Promoted: None. Moved: None. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
