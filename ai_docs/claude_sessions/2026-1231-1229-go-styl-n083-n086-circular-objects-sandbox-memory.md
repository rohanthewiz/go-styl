# Session: circular objects, and the memory of a sandboxed compile (N-083, N-086) (2026-12-31)

Session ID: `c07d7890-df97-4d06-a164-bb7c379be0df`

An unattended run over the Next list. This doc covers its first two items. Both are
about a theme that takes down the program compiling it.

| sheet | before | now |
|---|---|---|
| `o.self = o`, then `'x' + o` | stack overflow, ends the process | `'x{self: {...}}'` |
| the same with `==`, `clone()`, deep `merge()` | the same | they come to an end |
| `o = {a: o, b: o}` 40 times, then `'x' + o` in a sandbox | gigabytes | `ErrLimit` |
| a 128 KB string in 20,000 declarations, in a sandbox | 16 GB | `ErrLimit` at 69 MB |
| `replace('x', s, s)` with such a string | 16 GB in one step | `ErrLimit` at once |
| `base-convert(1, 2, 2000000000)` | never came back | an error |

## Objects (N-083)

- **Printing** (`internal/value/print.go`, new) collects the text of a value in one
  buffer. An object inside itself prints `{...}`, as in Python. After about 1 MB of
  object text the rest is `{...}` as well. Deep nesting takes linear time now; it
  was quadratic, and 720,000 levels ran for minutes.
- **`==`** compares objects key by key, not by their printed text. A pair of objects
  is put aside and compared after the rest, so it takes no stack. Objects that have
  to be equal form groups, and a pair within one group isn't compared again. That
  keeps two circles of n and m objects at n+m comparisons.
- **`clone()`** copies the objects in a list too. A circle becomes a circle.
- **Deep `merge()`** merges each pair once. Two circles can still meet in n*m pairs,
  which is an error past a limit.

`==` and `clone()` changed for existing sheets, both as in Stylus: `{x: 1, y: 2}`
equals `{y: 2, x: 1px}`, and a clone shares nothing with the original.

## Sandbox (N-086, raised and closed here)

The limits looked at one value, or at the finished CSS. What came in between was
free. In `internal/eval/sandbox.go`:

- **`made`** counts every new value, up to 1024 times `MaxValueBytes`.
- **`wrote`** counts what rules hold, up to 16 times `MaxOutputBytes`. The next
  statement reports it.
- **`checkOperands`** and **`roomFor`** measure before one step multiplies text:
  arguments, `+`, `%`, nested selectors, a class prefix.
- `size` had no guard on the way down, so deeply nested objects could overflow the
  stack in the check itself.

## Decisions

- **No new option.** The two totals follow from the existing limits. The factors
  are generous, because values count when they are made, also when they are dropped
  right away. A loop of more than about 5,800 `push()` calls on one list now fails
  in a sandbox for that reason.
- **Sharing is free.** Hundreds of components can hold the same palette object. Only
  an operation that prints or copies them counts it each time (`takesObjects` in
  `internal/eval/customprops.go` names the built-ins that don't).
- **`url()`** with a value that is too large stays as written, as it does for any
  other error in it.

## Found on the way

- N-087: `c = 1 {z: 1}` isn't read as a list. It prints `c = 1{z:1}` into the CSS.
- Stylus prints what a `merge()` on a line of its own returns. go-styl doesn't, and
  `difftest/corpus/objects.styl` assigns the result to get around it.

## Checks

| | result |
|---|---|
| `.styl` sheets on this machine, plain, exposed and `styl migrate` | 578 of 578 identical |
| the same sheets in the default sandbox | 535 identical, 43 fail with and without it |
| 59 hostile sheets in the default sandbox | at most 1.3 GB allocated and 0.5 GB in use, from 16 GB |
| upstream suite | 296/339, unchanged |
| benchmarks | times within noise, about 0.3% more allocations |

All tests, the race detector on the root package and `internal/`, `go vet`,
`staticcheck`, the WASM build, and 20s of `FuzzCompile` after each item.

New tests: `objects_circular_test.go`, `TestSandboxMemory` in `sandbox_test.go`, and
`difftest/corpus/objects.styl`.

## Next

Closed: N-083, N-086. Declined: None. Raised: N-086, N-087. Deferred: None.
Promoted: None. Moved: None. Updated: N-085. Full list:
`ai_docs/todo/next-list.md`.
