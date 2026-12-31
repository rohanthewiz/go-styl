# Session: a custom property never refers to itself (N-079) (2026-12-31)

Session ID: `bf0bfc8a-8bb9-45dc-9b9c-162ca7ca9226`

With `Options.CustomProperties`, a variable assigned from itself gave a custom
property that refers to itself, which the browser treats as invalid. The item
named the first two rows; the others had the same fault. `l` and `m` are exposed,
`t` is not.

| source | before | now |
|---|---|---|
| `l = 1px`, `l = l 2px` | `--l: var(--l) 2px` | `--l: 1px 2px` |
| `l = 1px`, `l = foo(l, 2px)` | `--l: foo(var(--l), 2px)` | `--l: foo(1px, 2px)` |
| `l = 1px`, `t = l 2px`, `l = t` | `--l: var(--l) 2px` | `--l: 1px 2px` |
| `l = 1px`, `m = l 2px`, `l = m 3px` | `--l` and `--m` refer to each other | `--m: 1px 2px`, `--l: var(--m) 3px` |

## How it works

All in `internal/eval/customprops.go`, except the lookup.

- **Direct:** while `l` is assigned, `evaluator.inlined` holds its name, and
  looking up `l` gives the old value. Before, only `mathText` checked that.
- **Indirect:** `settleProps` runs after the sheet. It looks for circles among the
  `:root` values and writes out the stale references in them. Each assignment
  makes a new `value.Var`, so a reference is stale when its `Var` isn't the final
  one of that name. Final ones alone can't form a circle, since a value only
  refers to what was there before it.
- **Calls are text:** `foo(var(--l))` was only a string by then. `value.Ident` now
  has a `Call` with the arguments and a function that writes the text again, set
  only when an exposed variable is in there. `cssOp` keeps its operands for the
  same reason.
- **Sandbox:** `t = foo(l, l)`, `l = t` in a loop doubles the value each time while
  its text stays short. `valueSize` now counts the arguments of such a call;
  without that, the new sandbox test hangs.

## Decisions

- Only references that are part of a circle are written out. Writing out every
  stale one would be simpler and closer to Stylus, but it changes valid output
  that themes may rely on. Raised as N-080 for a decision.
- Objects are not looked into: they aren't CSS values.

## Found on the way

- N-080: after a reassignment, what was made from the old value follows the new.
- N-081: built-ins get the exposed variables inside a list unresolved.

## Checks

| | result |
|---|---|
| `.styl` sheets in the other local projects | 106 of 106 identical |
| the same and this repo's, root variables exposed | 140 of 140 identical |
| upstream suite | 296/339, unchanged |
| benchmarks | allocations unchanged; times too noisy to compare |

All tests, the race detector on the root package and `internal/`, `go vet`,
`staticcheck`, the WASM build, and 15 to 20s of each fuzzer.
`customprops_test.go` (new) has the cases above, 3,000 random sheets checked for
circles, and the sandbox limit. Each part of the fix was taken out in a copy to
see the tests fail. The first attempt at that proved nothing: it used `timeout`,
which macOS doesn't have, and the error was filtered out.

## Next

Closed: N-079. Declined: None. Raised: N-080, N-081. Deferred: None.
Promoted: None. Moved: None. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
