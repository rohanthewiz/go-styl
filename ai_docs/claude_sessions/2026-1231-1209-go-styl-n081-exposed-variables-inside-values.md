# Session: exposed variables inside a value (N-081) (2026-12-31)

Session ID: `ba1f669d-5dc0-4f0e-aae1-5aad81d6f3cd`

With `Options.CustomProperties`, whatever computes from a value now uses the
compile-time value of an exposed variable, also when it is inside a list or a CSS
call. Before, only an argument that was the variable itself was resolved. With
`l = 1px` exposed:

| source | before | now |
|---|---|---|
| `sum(l 2px)`, `min(l 2px)` | error | `3px`, `1px` |
| `join(', ', 1px (l 2px))` | `'1px, var(--l) 2px'` | `'1px, 1px 2px'` |
| `'x' + foo(l)` | `'xfoo(var(--l))'` | `'xfoo(1px)'` |
| `foo(l) == foo(1px)` | `false` | `true` |
| `.a-{l 2px}` | `.a-var(--l) 2px` | `.a-1px 2px` |

The item only named built-ins. Operators, interpolation, media queries, `url()`,
object keys and the values from `Extract()` had the same fault.

## How it works

In `internal/eval/customprops.go`:

- **`concrete`** resolves every reference in a value, where `value.Deref` only
  unwraps the value itself. It replaces `Deref` wherever a value is computed from or
  becomes text. A value without references is returned as it is, not copied.
- **`handsOn`** names the built-ins that only pass a value on: `push`, `append`,
  `unshift`, `prepend`, `pop`, `shift`, `first`, `last`, `keys`, `values`, `clone`,
  `define`, `add-property`, `operate`, and for what isn't a number `remove-unit`,
  `percent-to-decimal` and `convert`. Their items stay live. `slice()` is in there
  for a list only, since of anything else it cuts the text.
- A new built-in that isn't in the list gives the right output, but not a live one.
- `allProps`, the marker for "in a query or interpolation", is gone. It only
  worked for `min()`, `max()` and `clamp()`, and `concrete` covers those.

## Decisions

- **Text is never live.** `unquote(foo(l))` and `s('%s', foo(l))` used to give
  valid CSS with `var(--l)` in it, and now give the value. The README already said
  so, and `unquote(l)` did it. There is also a harder reason: a reference in text
  can't be written out later, so `t = unquote(foo(l))`, `l = t` gave
  `--l: foo(var(--l))`, a gap in N-079. No local sheet is affected.
- **Objects are not looked into.** They are shared by reference, so a resolved copy
  would lose later assignments. Raised as N-085.

## Found on the way

- `min()` and `max()` of an empty list panicked. The random test found it; it was
  there before. Fixed, `TestMinMaxOfEmptyList`.
- N-083: printing an object that contains itself kills the process, `Sandbox` or
  not.
- N-084: `+cache()` with an exposed variable reuses a block made for its old value.
- `push(l, x)` and the like assign to `l`, so what refers to `l` follows. That is
  N-080, and the random test keeps away from it.

## Checks

| | result |
|---|---|
| `.styl` sheets in the other local projects | 106 of 106 identical |
| `.styl` files in this repo | 475 of 475 identical |
| upstream suite | 296/339, unchanged |
| benchmarks | allocations unchanged; times within 1.1% |

The sheets were compared in three modes: plain, all root variables exposed, and
`styl migrate`. 28 of them don't compile, before or after.

All tests, the race detector on the root package and `internal/`, `go vet`,
`staticcheck`, the WASM build, and 20s of `FuzzCompile`.

`concrete_test.go` (new) has a table of cases and `TestExposedVariableRandom`:
20,000 random expressions, each compiled with and without exposed variables. With
every `var(--x)` replaced by the value of `x`, the two outputs have to be the same.
Eight more seeds with 200,000 each passed as a one-off. The new tests fail on the
old code, and taking out any one of 29 parts of the fix makes one fail.

## Next

Closed: N-081. Declined: None. Raised: N-083, N-084, N-085. Deferred: None.
Promoted: None. Moved: None. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
