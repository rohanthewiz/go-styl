# Session: quotes on strings built-ins return (N-073) (2026-12-30)

Session ID: `a0caffc3-cb00-4d4e-8317-dc4ab9b51491`

The strings that `join()`, `type()`/`typeof()`, `unit(n)` and `split()` return
now print in single quotes, as in Stylus.

| sheet | before | now |
|---|---|---|
| `join('-', a b)` | `a-b` | `'a-b'` |
| `type(1px)`, `unit(5px)` | `unit`, `px` | `'unit'`, `'px'` |
| `unit(5)` | nothing | `''` |
| `split(',', 'a,b')` | `a, b` | `'a' 'b'` |
| `split('-', a-b)` (a bare word) | `a, b` | `a b` |

## The decision

N-073 was left to the user, because the quotes change sheets that print one of
these results. As for N-070, a prototype in a scratch copy measured it first,
and the user chose to match Stylus. The finished change was measured the same
way:

| | result |
|---|---|
| `.styl` sheets in the other local projects | 106, identical; none of them call these functions |
| playground tutorial snippets | 39 extracted; one differs: `content typeof(12px)` is `'unit'` |
| own corpus | 39/50 → 40/51 (one sheet added) |
| upstream suite | 231/339 → 237/339, nothing lost |

7 of the 106 sheets don't compile on their own, before or after, so they show
nothing about this change.

## What changed

- `quoted` in `internal/builtin/string.go` makes the result strings. It replaces
  `pathStr`, which did the same for the path functions only.
- `split()` returns a space list. Its parts are words when it splits a bare
  word, and strings otherwise, including for `unquote()` and `s()` results.
- `s()` and `unquote()` are literals in Stylus and stay without quotes.
- README, `ai_docs/skill/SKILL.md`, the tutorial's `join` line and
  `examples/05-builtins.styl` say how to get plain CSS: `unquote(join(…))`.
- `returned_strings_test.go`, `difftest/corpus/returned-strings.styl`.

Joining an empty list gives an empty string without quotes, so it prints
nothing, as before and as in Stylus. Stylus's value there is null. With null,
`'z' + join('-', ())` would be `'znull'` and `join('-', ()) + 'z'` an error, so
go-styl keeps the string.

The upstream cases `bifs.join` and `bifs.type` still differ, for other reasons:
how a joined `hsl()` color is written (`hsla(0,0%,0%,1)` against `#000`), and
`type(type)`, which is `'function'` in Stylus.

## Changes that can alter existing output

A sheet that prints one of these results as CSS, such as
`transition-property join(', ', a b)`, now gets a quoted string, with no error.
`unquote(join(…))` restores it, and works in older versions too. This is not in
`v0.3.0`.

## Checks

`go vet`, `staticcheck`, the WASM build, all tests, the race detector on the
root package and `internal/`, and 20s of `FuzzCompile`.

## Next

Closed: N-073. Declined: None. Raised: N-074, N-075. Deferred: None.
Promoted: None. Moved: None. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
