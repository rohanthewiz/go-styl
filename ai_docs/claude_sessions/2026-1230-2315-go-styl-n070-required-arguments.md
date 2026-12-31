# Session: a missing required argument is an error (N-070) (2026-12-30)

Session ID: `6103e869-ad2a-40af-9e3f-05381fa4d72b`

`m(a, b)` called as `m(1)` now stops with `argument "b" required for m(a, b)`,
as in Stylus. Before, `b` was null, and a declaration using it printed without
a value (`y: ;`).

## The decision

N-070 was left to the user because an error could break sheets written for
go-styl. A prototype in a scratch copy measured that first, and the user chose
the error. The finished change was measured the same way:

| | result |
|---|---|
| `.styl` sheets in the other local projects | 106, output and errors identical |
| playground tutorial snippets | 66, identical |
| own corpus / upstream suite | 39/50 and 231/339, as before |

7 of the 106 sheets don't compile on their own, before or after, so they show
nothing about this change.

## What changed

- `bindParams` in `internal/eval/eval.go` takes the definition instead of its
  parameters, to name it in the error. Migrate calls it too, so it gets the
  same error.
- `ast.FuncDef.ParamList()` writes `(a, b, rest...)`. The language server's
  outline had that loop inline and uses it now.
- Unknown argument names are checked before binding. Otherwise
  `pad(tpo: 1px)` would report that `top` is required and hide the typo.
- `m(a: 1, a: 2)` says `argument "a" passed twice`. It said there was no
  parameter named `a`.
- README, `ai_docs/skill/SKILL.md`, and `TestRequiredArguments` in
  `arguments_test.go`.

Still allowed, as in Stylus: passing null, a `b = null` default, an empty list,
and an empty rest parameter.

The wording differs from Stylus in two places, on purpose: a rest parameter
shows its dots (`m(a, r...)`), and an anonymous function shows as `@(a, b)`
rather than `anonymous(a, b)`.

## Changes that can alter existing output

A sheet that left out an argument and relied on the null no longer compiles.
Writing `b = null` in the definition restores it. This is not in `v0.3.0`.

## Next

Closed: N-070. Declined: None. Raised: None. Deferred: None. Promoted: None.
Moved: None. Updated: None. Full list: `ai_docs/todo/next-list.md`.
