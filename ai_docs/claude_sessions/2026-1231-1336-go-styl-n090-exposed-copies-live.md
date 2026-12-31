# Session: exposed copies are live (N-090) (2026-12-31)

Session ID: `0ef68cab-bbb2-4926-b3f9-da0880fd7ab2`

The user decided N-090: a variable in `Options.CustomProperties` that is a plain copy
of another one refers to it.

```stylus
accent = #00f
link = accent     // --link: var(--accent), and was #00f
```

A theme that changes `--accent` now reaches `--link`. It works the same through a
variable that isn't exposed, a function, an item of a list, a loop variable and
`Options.Globals`. As with any other reference (N-080), a later assignment of `accent`
changes `--link` as well. What computes still has the compile-time value.

## How it works

All in `internal/eval/customprops.go`. `wrapVar` took the value out of the reference;
now it keeps the reference, so a `Var` can hold another `Var`. `value.Deref` already
followed such a chain. Two things had to come with it:

- **Copying back and forth.** After `m = l`, `l = m` would make `l` refer to itself.
  `copied` gives it the value behind its own name instead, so `--l` keeps its value and
  `--m` is `var(--l)`. No name is in a chain twice, so a chain is never longer than the
  number of exposed variables, also after 60,000 rounds of a loop.
- **Swaps.** After `t = l`, `l = m`, `m = t`, each refers to an old value of the other.
  `settleProps` wrote out the first and left the second to follow it, so both would have
  had one value. It now finds all properties that are in a circle before it writes them
  out. That also fixed the swap in lists (`t = l 0`, `l = m 0`, `m = t`), which was
  wrong before.

## Checks

- New tests: `TestCustomPropertyCopy`, and cases for copies, swaps and a rotation in
  `TestCustomPropertyFromItself` and `TestCustomPropertyAssignedAgain`.
  `TestCustomPropertiesNeverCircular` makes plain copies too. With each part of the
  change undone, some of them fail.
- Every `.styl` sheet in this repo was compiled with all root variables exposed, and
  the values from `:root` were put back in. No sheet that equalled the plain output
  before differs from it now, or the other way round. That says little about copies, as
  only one sheet has any. 26 sheets differ from the plain output with the old code and
  the new; the script read `:root` only roughly, and I didn't look into them.
- All tests and `go vet` pass, and the race detector on the tests of exposed variables.
  `staticcheck`, the WASM build and the fuzzers weren't run, and the other local
  projects weren't compiled.

README (Runtime theming), the comment on the option in `styl.go` and `SKILL.md` have
the new rule.

## Found on the way

- N-091: a built-in that is given an exposed variable as a whole argument drops the
  reference, and so does `||`. The README says that `define()`, `push()` and
  `add-property()` keep it.

## Next

Closed: N-090. Declined: None. Raised: N-091. Deferred: None. Promoted: None.
Moved: None. Updated: None. Full list: `ai_docs/todo/next-list.md`.
