# Session: words that built-ins make (N-074) (2026-12-31)

Session ID: `22828512-c97f-4f63-bad9-eedc5f5c7060`

`substr()` and `replace()` of a bare word now give a word, as in Stylus and as
`slice()` already did.

| source | before | now |
|---|---|---|
| `type(substr(abc, 1))` | `'string'` | `'ident'` |
| `split('-', replace('x', 'y', x-b))` | `'y' 'b'` | `y b` |
| `substr(abc, 1) + 10px` | `bc10px` | `bc10px` |
| `slice(abc, 1) + 10px`, `split('-', a-b)[0] + 10px` | error | `bc10px`, `a10px` |

## The catch

The item warned that `substr(abc, 1) + 10px` would become an error, since go-styl
doesn't join a word and a number. That rule is there to catch a misspelled
variable (`gpa + 10px`), and a word that a built-in made can't be one. So such a
word is marked, `value.Ident.Computed`, and joins anything. Stylus joins it to a
number as well, so nothing had to be given up and no decision was needed.

A comparison of about 145 expressions in both compilers showed more that the plain
switch would have broken:

- `uppercase()`, `lowercase()`, `selector()` and `json()` only took strings, and
  `convert()` returned a word as it was. They take words now, so
  `uppercase(substr(w, 0, 1)) + substr(w, 1)` still works. The first two refuse the
  text of a call: `uppercase(var(--x))` would name another property.
- An empty word was true, so `substr(name, 4) or x` would have printed nothing, and
  a function that calls itself with the rest of a word would never end. An empty
  computed word is false.
- `max(substr(x5px, 1), 3px)` and `(1 2)[substr(abc, 1)]` keep their results.

## Decisions

- An empty computed word is false; in Stylus it is true. A deliberate difference
  (README). It also changes `slice()` and `split()` words, which were true.
- A word that spells a color is one, as in Stylus and as `slice()` words were. With
  other text it still joins (`red` + `-dark`), where Stylus reports an error.
- A number, a color or a call given to `substr()` or `replace()` still gives
  unquoted text. Stylus rejects them, so there is nothing to match.
- `substr(abc, 1) - 10px` stays an error, as it was. Stylus gives `bc -10px`.

## Changes that can alter existing output

Only where `substr()` or `replace()` is given a bare word. All as in Stylus:

| source | before | now |
|---|---|---|
| `length(substr(abc, 1))` | `2` | `1` |
| `substr(xred, 1) == 'red'` | `true` | `false`; `== red` is true |
| `substr(xred, 1) + 5` | `red5` | `#ff0505` |
| `5 == substr(x5px, 1)` | `true` | `false` |
| `5 + substr(x10px, 1)` | `15` | error; use `convert()` |

## Checks

| | result |
|---|---|
| `.styl` sheets in the other local projects | 106 of 106 identical, but none of them call these functions |
| own corpus | 40/52 → 41/53 (one sheet added) |
| upstream suite | 296/339, unchanged |

7 of the 106 sheets don't compile on their own, before or after.

All tests, the race detector on the root package and `internal/`, `go vet`,
`staticcheck`, the WASM build, and 20s of `FuzzCompile`. Seven parts of the fix were
taken out one at a time in a copy, and the new tests fail each time.

README ("Deliberate differences") and `ai_docs/skill/SKILL.md` describe the rules.

## Next

Closed: N-074. Declined: None. Raised: None. Deferred: None.
Promoted: None. Moved: None. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
