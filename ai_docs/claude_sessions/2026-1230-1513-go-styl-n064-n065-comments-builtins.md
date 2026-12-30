# Session: comments, built-ins, introspection, a sandbox fix (N-064, N-065, N-071) (2026-12-30)

Session ID: `21669245-2293-41e6-9048-e7eb50c83cc8`

Fifth batch of the `/work-next-list` run. The upstream suite went from 209 to
231 of 339, the own corpus from 37/48 to 39/50.

## Security: json() in a sandbox (a437921)

With `Options.Sandbox` set and no `Options.FS`, `json('/any/file.json')` read
the file from the host's disk and defined its keys as variables, so an untrusted
sheet could print them. `AllowImport` and the budgets didn't cover it either.
Found while adding `image-size()`, which would have had the same hole.
Every built-in that opens a file now goes through `readAsset`
(`internal/eval/files.go`). No tagged release has the sandbox; anyone building
from `main` between N-004 and a437921 with untrusted sheets should update.

## N-064: comments

- `parser.ParseForOutput` keeps comments only when the source has one that
  counts, so other sheets don't pay for the second scan.
- `css.Comment` is a node between rules and a `Statement` inside one.
- A selector with only comments under it is an empty rule (`line.emptyBody`).
  It used to join the next rule's selector list, silently.

## N-065: built-ins

- The HSL conversion follows Stylus's order of operations, since a channel at
  x.5 rounds by the last bit of the float.
- `value.Color.HSL` marks colors made by `hsl()`, only for `type()`.
- Decision left open as N-073: Stylus prints the results of `type()`, `unit()`
  and `join()` in quotes, go-styl doesn't.

## N-071: introspection

- Raised in the first batch, done here because `ev.calling` (N-061) made it
  small.

## Checks

Each commit: `go vet`, `staticcheck`, WASM build, all tests, and 20 to 25s of
each fuzzer.

## Next

Closed: N-064, N-065, N-071. Declined: None. Raised: N-073. Deferred: None.
Promoted: None. Moved: None. Updated: None.
Full list: `ai_docs/todo/next-list.md`.
