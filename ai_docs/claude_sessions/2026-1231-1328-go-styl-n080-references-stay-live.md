# Session: references to an exposed variable stay live (N-080) (2026-12-31)

Session ID: `b61d23f5-0fe6-495b-8e2a-7c0d7d279f8b`

N-080 needed a decision, and the user made it: no change to the output. When a
variable in `Options.CustomProperties` is assigned again, what refers to it follows
the new value.

```stylus
l = #fff
m = 1px solid l     // --m: 1px solid var(--l), so black; white in Stylus
l = #000
```

## Options

| | `--m` | a rule above the second assignment | a theme that changes `--l` |
|---|---|---|---|
| keep live (chosen) | `1px solid var(--l)` | `var(--l)` | reaches both |
| write out in `:root` | `1px solid #fff` | `var(--l)` | reaches only the rule |
| write out everywhere | `1px solid #fff` | `#fff` | reaches neither |

The usual reason to assign a token twice is a default that is overridden further down,
and there the live reference is what a theme needs. Writing out everywhere would also
mean keeping declaration values until the end of the compile; they are text by then.

## Does a sheet depend on it?

Every `.styl` sheet in the local projects was compiled plain, and with all root variables
exposed. In the second output each `var()` was replaced by its value from `:root`, and
the two were compared.

| | other projects | this repo |
|---|---|---|
| same | 70 | 403 |
| differs | 0 | 6, all upstream test cases |
| no root variables | 29 | 47 |
| doesn't compile alone | 7 | 19 |

I didn't look into the 6. The only other project found that sets the option is cfgsync,
whose dark theme overrides the custom properties, and it assigns each token once.

## What changed

No product code, only comments, docs and a test.

- README: the rule with an example under "Runtime theming", and an entry under
  "Deliberate differences".
- `styl.go` and `internal/eval/customprops.go`: the rule and the reason in comments.
- `TestCustomPropertyAssignedAgain` in `customprops_test.go`: a reference in another
  property, through an unexposed variable, in a call and in a rule above; and that a
  computed value and a selector keep the old value.

All tests and `go vet` pass. The race detector, `staticcheck`, the WASM build and the
fuzzers weren't run.

## Found on the way

- N-090: with `accent = #00f` and `link = accent`, both exposed, `--link` is `#00f` and
  not `var(--accent)`, so a theme that changes `--accent` doesn't reach it. `wrapVar`
  takes the value out of the reference. Needs a decision, as it changes output.

## Next

Closed: None. Declined: N-080. Raised: N-090. Deferred: None. Promoted: None.
Moved: None. Updated: None. Full list: `ai_docs/todo/next-list.md`.
