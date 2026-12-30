# Session: ternary, property lookup, operands (N-058, N-059, N-060) (2026-12-30)

Session ID: `21669245-2293-41e6-9048-e7eb50c83cc8`

Third batch of the `/work-next-list` run. The upstream suite went from 162 to
180 of 339, the own corpus from 31/42 to 34/45.

## N-058: ternary and compound assignment

- `parseTernary` sits between the space list and the operators. Each branch is
  a space list, as in Stylus.
- `x += 1` is parsed as `x = x + (1)` (`expandAssign`), so no later stage knows
  the operator. `styl fmt` reads it from the text.
- A function's result: the value of a last assignment, null for a last
  condition with no branch taken. `line.inFunc` marks function bodies, where
  `a + b` is an expression instead of a property.

## N-059: `@name`

- `internal/eval/propref.go`. `execCtx.props` has the values a rule declared
  and a link to the enclosing rule's; `execCtx.run` is how far each block has
  got, for the declarations further down an enclosing rule.

## N-060: operands

- `value.Arith` converts units; `value.Compare` orders everything; `arith` and
  `colorArith` in `eval.go` pick the operand types.
- `value.TruthyFirst` is for `if`, `unless` and the left of `and`.

## Performance

`BenchmarkCompileSynthetic/blocks-100` is about 13% slower than at the start of
the run (1.41 ms to 1.59 ms), from the work each rule now does for `@extend` and
`@name`.

## Checks

Each item: `go vet`, `staticcheck`, WASM build, all tests, and 20s of each
fuzzer.

## Next

Closed: N-058, N-059, N-060. Declined: None. Raised: None. Deferred: None.
Promoted: None. Moved: None. Updated: None.
Full list: `ai_docs/todo/next-list.md`.
