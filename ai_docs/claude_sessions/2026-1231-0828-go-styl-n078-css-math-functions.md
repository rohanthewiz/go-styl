# Session: min(), max() and clamp() stay in the CSS (N-078) (2026-12-31)

Session ID: `5f14cce6-a9c1-460c-95be-83e983eefff2`

`min(100%, 500px)` gave `100%`, and `clamp(1rem, 2vw + 1rem, 3rem)` gave
`clamp(1rem, 3vw, 3rem)`, both without an error and both as in Stylus. Only the
browser can compare such units, so these calls are now printed.

| source | before | now |
|---|---|---|
| `min(100%, 500px)` | `100%` | as written |
| `clamp(1rem, 2vw + 1rem, 3rem)` | `clamp(1rem, 3vw, 3rem)` | as written |
| `min(100% - gutter * 2, 500px)` | `60%` | `min(100% - 40px, 500px)` |
| `max(16px, env(safe-area-inset-left))` | error | as written |
| `max(0, 1vw, 10px)` | `10px` | `max(0vw, 1vw, 10px)` |
| `min(1cm, 5mm)` | `1cm` | `5mm` |

## How it works

`internal/eval/cssmath.go` (new). `evalCall` finds out what is called before it
evaluates the arguments, and for these three uses `evalMathExpr`. That differs
from `evalExpr` only in the arithmetic written in the argument: a sum of units
that don't convert (`value.Convertible`), or with a CSS call in it, becomes a
`cssOp`, which holds text and its operator's strength. `clamp()` is always
printed; `keepMinMax` decides for the other two. If every unit converts, the
built-in computes as before.

`calcJoin` (parentheses in a printed operation) came out of `calcTerm` in
`migrate.go`, and both use it now.

## Decisions

- Variables are evaluated in the arguments, unlike in `calc()`: these were
  built-ins before CSS had them, and sheets pass variables to them.
- The CSS meaning of a percentage wins inside such a call:
  `min(500px - 10%, 300px)` is printed, though `500px - 10%` alone is 450px.
- A bare `0` gets the first unit found among the arguments, since CSS rejects the
  call otherwise. Any other bare number is left as it is; its unit would be a
  guess. Compressed output no longer shortens `0px` in there, which had made
  `clamp(0px, 5vw, 1rem)` invalid.
- A plain word is still an error in `min()` and `max()`, as it is most likely a
  misspelled variable.
- A printed call is text, so `min(100%, 500px) + 10px` is an error, as for
  `calc()`. It used to give `110%`. `calc({w} + 10px)` works.

## Found on the way

- `min()` and `max()` compared bare amounts even for units that convert
  (`min(1cm, 5mm)`).
- With exposed variables, a printed call could put `var()` in a media query, or
  make a property refer to itself (`w = max(w, 16px)`). `evaluator.inlined` says
  which variables to write out by value.
- `l = l 2px` with `l` exposed has the same fault, and had it before: N-079.
- `styl migrate` keeps more live: `clamp(1rem, w - 1rem, 10vw)` is no longer
  frozen.

## Checks

| | result |
|---|---|
| `.styl` sheets in the other local projects | 106 of 106 identical |
| own corpus | 40/52 (the new file is a listed, deliberate difference) |
| upstream suite | 296/339, unchanged |
| benchmarks | unchanged |

All tests, the race detector on the root package and `internal/`, `go vet`, the
local `staticcheck`, the WASM build, and 15 to 20s of each fuzzer. The local
project with the `unquote("min(…)")` workaround can drop it once it updates;
tried on a copy of its sheet.

## Next

Closed: N-078. Declined: None. Raised: N-079. Deferred: None.
Promoted: None. Moved: None. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
