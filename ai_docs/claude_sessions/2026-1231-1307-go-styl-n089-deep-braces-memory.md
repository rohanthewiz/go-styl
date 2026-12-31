# Session: memory for deep blocks in braces (N-089) (2026-12-31)

Session ID: `52c0d5a5-22dc-4d57-a095-0eafb542a4df`

One item. Open has only N-080 left, which needs a decision from the user.

A megabyte of `b: c; ` in 250 open braces, and the same statements in one block:

| | before | now | in one block, now |
|---|---|---|---|
| allocated in all | 1665 MB | 323 MB | 321 MB |
| taken from the system | 843 MB | 140 MB | 177 MB |
| time, single runs | 3.4 s | 0.9 s | 0.5 s |

## How it works

`bracesToIndent` in `internal/parser/braces.go` turns braces into lines for the
indentation parser. It wrote each line with its full indentation, 500 blanks here, and
`stripComments` and the split into lines copied that again.

Now the text has no indentation. The table that had the source position of each line
has its depth as well (`outLine`), and `buildTree` takes the indentation from there,
two columns a level as before. Comments are placed by comparing their indentation in
the source with that number, so it has to stay the same.

## A bug this fixed

The table had one entry for each statement, but a statement can have a newline in it:
an interpolation with a line break in parentheses, or a string that isn't closed on its
line. Every entry after it was then off, and so were the positions of errors and in
source maps.

```stylus
.a-{(1,
  2)} { top: 0 }
.b { left: 1 }
.c { width: error('no') }   // was reported at 7:3, and is at 4:6
```

With the depth in the same table this would have changed the nesting too, so there is
now an entry for every line of the text. A line that no statement begins on has the
zero entry and keeps the indentation it has in the source.

## Checks

| | result |
|---|---|
| `.styl` sheets on this machine: plain, compressed, with a source map | 691 of 691 identical, 29 of them the same error |
| old and new tree of 2.2 million random sources, 1.3 million with braces | text and nesting always the same; positions differ only after a newline in a statement |
| upstream suite | 296/339, unchanged |
| benchmarks | same allocations; the sheet in braces is perhaps 3% slower, but the timings are noisy |

All tests, the race detector on the root package and `internal/`, `go vet`,
`staticcheck`, the WASM build, and 20s of `FuzzCompile`. `styl migrate` and `styl fmt`
weren't compared over all sheets this time, only by their own tests.

New tests, which fail on the old code: `TestDeepBlocksMemory` and
`TestPositionAfterStatementOverLines` in `nesting_test.go`.

## Next

Closed: N-089. Declined: None. Raised: None. Deferred: None. Promoted: None.
Moved: None. Updated: None. Full list: `ai_docs/todo/next-list.md`.
