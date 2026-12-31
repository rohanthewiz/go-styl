# Next List — go-styl

The living work list for go-styl. Sessions edit this file in place and commit
it with their session doc, so items are not copied forward from doc to doc. A
session doc's `## Next` section records only what changed:
`Closed: … Raised: …`.

Seeded 2026-09-27 (`2026-0927-1300-go-styl-mixed-syntax-and-cema-compat`) from the 14 earlier session docs
in `ai_docs/claude_sessions/` (2026-0624-1641 … 2026-0706-1929) and from that
session's attempt to compile cema's stylesheets with go-styl.

## Conventions

- IDs are permanent and never reused.
- `raised` is the session-doc stem the item first appeared in. An item raised
  in another repo's session is written `<repo>:<stem>`.
- Age is computed, never stored: the number of session docs
  (`ai_docs/claude_sessions/`) newer than the `raised` doc. A `<repo>:` item
  counts as age 0 until the first go-styl doc after its date.
- Value is the payoff of doing it, not the effort:
  - **high**: something is being worked around today, or a second
    independent consumer has arrived.
  - **medium**: it blocks one named thing, or it is a visible defect nobody
    has to route around yet.
  - **low**: a gap nobody has bumped into, or contingent on something that
    does not exist yet.
- **Open** is what we intend to pick up next. **Roadmap** is wanted, but
  later. **Non-goals** is what we are likely never to do.
- Nothing leaves Open or Roadmap without a line in another section.
- Open and Roadmap stay in ID order.

**Next ID:** N-092

## Open

The upstream suite (`TestUpstreamSuite` in `difftest/`) is at 296 of 339. The
others have a note with the reason in `difftest/upstream_known_diffs.txt`.

- **N-091** · raised `2026-1231-1336-go-styl-n090-exposed-copies-live` · value medium
  A built-in that only hands a value on drops the reference when an exposed variable
  is the whole argument: `define('m', l, true)`, `push(k, l)`, `add-property('z', l)`,
  `clone(l)` and `operate('||', false, l)` give the value and not `var(--l)`, and so
  does `m = l || 2px`. In a list or a call it stays live (`push(k, foo(l))`). The
  README (Runtime theming) says these built-ins keep a value live. `evalCall`
  dereferences each argument, as the built-ins switch on its type.

## Roadmap

Wanted, but deferred on purpose.

None.

## Non-goals

- **N-031** · declined `2026-0701-2034-m11-wasm-playground-deploy` — CLI
  watch mode (`-w`). External watchers, middleware recompile-on-request and
  `Result.Deps` cover it.
- **N-034** · declined `2026-0701-1917-go-styl-difftest-and-stylus-parity` —
  Stylus-style vendor-prefixed `@keyframes` copies (`@-moz-`, `@-webkit-`,
  `@-o-`). "Probably skip — obsolete"; kept as a known diff for
  `examples/08-at-rules.styl`.
- **N-035** · declined `2026-0927-1637-go-styl-bare-pseudo-decision` —
  Stylus's descendant reading of a bare nested pseudo-class (`.x` over `:hover` → `.x :hover`). go-styl attaches it
  (`.x:hover`), a convenience the README and the playground tutorial
  already document. That's almost always what the author meant, and
  switching would silently change sheets written from the tutorial.
  Recorded under README "Deliberate differences"; pinned by
  `difftest/corpus/bare-pseudo.styl`. `& :hover` gives the descendant form.

- **N-042** · declined `2026-0927-1838-go-styl-recovered-n040-n010-n011-n009`
  — `use()`. It loads a JavaScript plugin; go-styl reports a clear error
  and points at `Options.Globals` for passing Go values in.

- **N-080** · declined `2026-1231-1328-go-styl-n080-references-stay-live` — writing out
  references to the old value of an exposed variable that is assigned again.
  With `l = #fff`, `m = 1px solid l`, `l = #000`, `--m` stays
  `1px solid var(--l)`, so black, where Stylus gives white. Written out, a theme
  that changes `--l` would no longer reach `m`, and for `:root` alone the rules
  above the second assignment would differ from it. Of the sheets in the other
  local projects, all 70 that can be compared render the same either way.
  Recorded under README "Deliberate differences"; pinned by
  `TestCustomPropertyAssignedAgain`.

## Closed

Closures before this file was seeded (M1–M15, M6a correctness fixes, etc.)
are recorded in the session docs.

- **N-090** · raised `2026-1231-1328-go-styl-n080-references-stay-live` · closed 2026-12-31, `2026-1231-1336-go-styl-n090-exposed-copies-live`
  An exposed variable that is a plain copy of another refers to it: with
  `link = accent`, `--link` is `var(--accent)`. Copying back (`m = l`, `l = m`)
  changes nothing, and after a swap both have the right value, now also in lists.
  - `copied` and `settleProps` in `internal/eval/customprops.go`;
    `TestCustomPropertyCopy` and `TestCustomPropertyFromItself` in
    `customprops_test.go`.

- **N-089** · raised `2026-1231-1249-go-styl-n082-n084-n085-n087-n088-braces-objects-nesting` · closed 2026-12-31, `2026-1231-1307-go-styl-n089-deep-braces-memory`
  A sheet in braces takes the same memory however deep its blocks nest: a megabyte
  of statements in 250 blocks allocates 323 MB, as in one block, and it was 1.7 GB.
  The depth is handed over next to the text and not written as blanks. Also,
  positions after an interpolation over two lines are right in a sheet with braces;
  they were some lines too far down.
  - `outLine` in `internal/parser/braces.go`, `buildTree` in
    `internal/parser/parser.go`; `TestDeepBlocksMemory` and
    `TestPositionAfterStatementOverLines` in `nesting_test.go`.

- **N-088** · raised and closed 2026-12-31, `2026-1231-1249-go-styl-n082-n084-n085-n087-n088-braces-objects-nesting`
  Source can't overflow the stack or stall the parser. A 1 MB sheet of `((((…` was
  enough to end the process, sandbox or not. Now more than 256 levels of nesting,
  or 10,000 operators in one expression, is an error. The time to read a sheet
  grows with its size: 680 KB of CSS on one line took 56 s and takes 0.3 s,
  and a selector group or list over many lines isn't copied for each line.
  - `internal/parser/limits.go` (new), `statement` in `internal/parser/objects.go`,
    `buildTree` in `internal/parser/parser.go`; `nesting_test.go`.

- **N-087** · raised `2026-1231-1229-go-styl-n083-n086-circular-objects-sandbox-memory` · closed 2026-12-31, `2026-1231-1249-go-styl-n082-n084-n085-n087-n088-braces-objects-nesting`
  An object literal can be any item of a value: `c = 1 {z: 1}`, `(1 {z: 1})`,
  `{a: 1} {b: 2}`, `'x' + {z: 1}`, also over several lines and in a function's
  arguments. After a property (`top 1 {z: 1}`) a `{` still opens a block.
  - `isLaterObject` in `internal/parser/objects.go`; `TestObjectInList` in
    `objects_test.go`, `difftest/corpus/object-lists.styl`.

- **N-084** · raised `2026-1231-1209-go-styl-n081-exposed-variables-inside-values` · closed 2026-12-31, `2026-1231-1249-go-styl-n082-n084-n085-n087-n088-braces-objects-nesting`
  The key of `+cache(l)` has the value of an exposed variable as well as the
  reference, so a block made for its old value isn't used again.
  - `Key` in `internal/value/print.go`; `TestCacheKeyOfExposedVariable` in
    `concrete_test.go`.

- **N-085** · raised `2026-1231-1209-go-styl-n081-exposed-variables-inside-values` · closed 2026-12-31, `2026-1231-1249-go-styl-n082-n084-n085-n087-n088-braces-objects-nesting`
  An object prints and compares with the values of the exposed variables in it:
  with `l = 1px`, `{a: l}` equals `{a: 1px}` and prints `{a: 1px}`. It is still the
  same object, and `o.a` is still `var(--l)`. `clone()` and a deep `merge()` also
  see an object that is itself an exposed variable.
  - `internal/value/print.go`, `comparand` in `internal/value/equal.go`,
    `CSSCall.Plain`, `cssCall` in `internal/eval/customprops.go`;
    `TestExposedObject` in `concrete_test.go`.

- **N-082** · raised `2026-1231-1154-go-styl-n077-quoted-interpolation` · closed 2026-12-31, `2026-1231-1249-go-styl-n082-n084-n085-n087-n088-braces-objects-nesting`
  `\{x}` is text and no interpolation in selectors, at-rules, `calc()` and `url()`
  as well, and stays as written. Outside quotes that is a deliberate difference:
  Stylus drops the backslash and prints `.a-{x}`, which is no valid selector.
  Before, `.a-\{x\}` was an error. The language server knows it too.
  - `interpolateWith` in `internal/eval/m4.go`, `interpRE` in
    `internal/lsp/refs.go`; `TestEscapedBrace` in `string_quotes_test.go`,
    `difftest/corpus/escaped-braces.styl`.

- **N-086** · raised and closed 2026-12-31, `2026-1231-1229-go-styl-n083-n086-circular-objects-sandbox-memory`
  A `Sandbox` bounds the memory of a compile. All values together may take 1024
  times `MaxValueBytes`, and all rules 16 times `MaxOutputBytes`; both are counted
  as they are made. Where one step can multiply text (arguments, interpolation,
  nested selectors), it is measured first. Of 59 hostile sheets the worst took
  16 GB; now it is 1.3 GB allocated in all and 0.5 GB in use. Also without a
  sandbox: `replace()` puts in at most 64 MB, and `base-convert()` pads to at most
  1024 digits (a width of 2e9 never came back).
  - `made`, `wrote`, `roomFor` and `checkOperands` in `internal/eval/sandbox.go`;
    `TestSandboxMemory` in `sandbox_test.go`.

- **N-083** · raised `2026-1231-1209-go-styl-n081-exposed-variables-inside-values` · closed 2026-12-31, `2026-1231-1229-go-styl-n083-n086-circular-objects-sandbox-memory`
  An object that contains itself no longer ends the process: it prints
  `{self: {...}}`, and `==`, `clone()` and a deep `merge()` come to an end. A
  sandbox also notices when a few shared objects stand for gigabytes of text
  (`o = {a: o, b: o}`), before making it. Changed for existing sheets, as in
  Stylus: `==` ignores the order of keys and compares values like `==` does
  elsewhere, and `clone()` copies objects inside a list.
  - `internal/value/print.go` (new), `Clone` in `internal/value/hash.go`,
    `objectPairs` in `internal/value/equal.go`, `mergeInto` in
    `internal/builtin/list.go`, `checkObjects` in `internal/eval/sandbox.go`;
    `objects_circular_test.go`, `difftest/corpus/objects.styl`.

- **N-081** · raised `2026-1231-0839-go-styl-n079-self-referring-properties` · closed 2026-12-31, `2026-1231-1209-go-styl-n081-exposed-variables-inside-values`
  What computes from a value uses the compile-time value of an exposed variable
  inside a list or a CSS call as well: built-ins, operators, interpolation, queries,
  `url()`, object keys and `Extract()`. Built-ins that only hand a value on, such as
  `push()`, keep it live. Changed for existing sheets: `unquote(foo(l))` and
  `s('%s', foo(l))` give the value, not `var(--l)`.
  - `concrete` and `handsOn` in `internal/eval/customprops.go`; `concrete_test.go`.

- **N-077** · raised `2026-1230-2348-go-styl-n076-lone-trailing-backslash` · closed 2026-12-31, `2026-1231-1154-go-styl-n077-quoted-interpolation`
  A value put between quotes in a selector is quoted again, so `[a='{s}']` with
  `s = "it's"` is `[a="it's"]`. At-rules, `calc()` and `url()` had the same defect
  and are fixed too.
  - `interpolateWith` in `internal/eval/m4.go`; `string_quotes_test.go`.

- **N-074** · raised `2026-1230-2328-go-styl-n073-returned-string-quotes` · closed 2026-12-31, `2026-1231-1137-go-styl-n074-computed-words`
  `substr()` and `replace()` of a bare word give a word, as in Stylus. A word that
  a built-in made is marked, so `substr(abc, 1) + 10px` still gives `bc10px` while a
  misspelled `gpa + 10px` stays an error; that goes for `slice()` and `split()`
  too. An empty one is false, a deliberate difference (README). Changed for
  existing sheets, all as in Stylus: such a word has `length()` 1, is a color when
  it spells one, and isn't read as a number without `convert()`.
  - `Ident.Computed` in `internal/value/value.go`, `sameKind` in
    `internal/builtin/string.go`, `arith` in `internal/eval/eval.go`;
    `computed_words_test.go`, `difftest/corpus/computed-words.styl`.

- **N-079** · raised `2026-1231-0828-go-styl-n078-css-math-functions` · closed 2026-12-31, `2026-1231-0839-go-styl-n079-self-referring-properties`
  A custom property never refers to itself. The old value is written out in the
  variable's own new one, and, through `t = l 2px`, `l = t` or two variables that
  refer to each other, wherever a reference closes a circle.
  - `settleProps` in `internal/eval/customprops.go`, `value.CSSCall`,
    `valueSize` in `internal/eval/sandbox.go`; `customprops_test.go`.

- **N-078** · raised `2026-1231-0817-go-styl-n072-upstream-suite` · closed 2026-12-31, `2026-1231-0828-go-styl-n078-css-math-functions`
  `min()`, `max()` and `clamp()` stay in the CSS when their units don't convert
  into each other, and so does a sum in their arguments. `var()`, `env()` and
  `calc()` can be arguments, and a `0` gets a unit. Units that do convert are now
  converted (`min(1cm, 5mm)` is `5mm`). A deliberate difference (README).
  - `internal/eval/cssmath.go`, `minMax` in `internal/builtin/math.go`;
    `cssmath_test.go`, `difftest/corpus/css-math.styl`.

- **N-072** · raised `2026-1230-1459-go-styl-n061-n062-n063-kwargs-blocks-syntax` · closed 2026-12-31, `2026-1231-0817-go-styl-n072-upstream-suite`
  The rest of the upstream suite: 237 → 296 of 339, about 14 of them by erasing
  more formatting in the comparison. Each of the other 43 has a note. Changed for
  existing sheets, all as in Stylus: `match()` returns the matches or null,
  `unshift()` adds one value at a time, `:=` is `?=`, a literal `@import` keeps
  its quotes, `arguments` of a call with one list is that list.
  - `evalAtBody` in `internal/eval/m5.go`, `internal/eval/resolve.go` (imports),
    `isLoneInterp` in `internal/parser/braces.go`, `evalCache` in
    `internal/eval/context.go`; `at_rules_test.go`, `import_paths_test.go`,
    `casts_test.go`, `builtins_upstream_test.go`, `selector_lists_test.go`,
    `brace_interp_test.go`.

- **N-076** · raised `2026-1230-2333-go-styl-n075-string-own-quote` · closed 2026-12-30, `2026-1230-2348-go-styl-n076-lone-trailing-backslash`
  A string cut in the middle of an escape prints with its lone last backslash
  doubled (`substr('ab\2022', 0, 3)` is `'ab\\'`), so it no longer escapes the
  closing quote. Stylus prints broken CSS, so this is a deliberate difference
  (README). Only the printed form changes, not the text.
  - `QuoteText` in `internal/value/value.go`; `string_quotes_test.go`.

- **N-075** · raised `2026-1230-2328-go-styl-n073-returned-string-quotes` · closed 2026-12-30, `2026-1230-2333-go-styl-n075-string-own-quote`
  A string that contains its own quote prints with the other one
  (`"it's" + "x"` is `"it'sx"`), or escaped when the text has both. Stylus
  prints broken CSS, so this is a deliberate difference (README). `url()` with
  a variable and `embedurl()` had the same defect and are fixed too. Only the
  printed form changes, not the text.
  - `QuoteText` in `internal/value/value.go`; `string_quotes_test.go`.

- **N-073** · raised `2026-1230-1513-go-styl-n064-n065-comments-builtins` · closed 2026-12-30, `2026-1230-2328-go-styl-n073-returned-string-quotes`
  `join()`, `type()`, `unit(n)` and `split()` return strings that print in
  single quotes, as in Stylus, and `split()` gives a space list (bare words when
  it splits a bare word). The user's decision, made after a prototype: the 106
  sheets in the other projects under `~/projs` compile to the same output.
  Comparisons, `{…}` interpolation, `s()` and `unquote()` are as before. A sheet
  that prints a `join()` as CSS now needs `unquote(join(…))`. Joining an empty
  list still prints nothing.
  - `quoted` in `internal/builtin/string.go`; `returned_strings_test.go`,
    `difftest/corpus/returned-strings.styl`. Upstream suite 231 → 237.

- **N-070** · raised `2026-1230-1430-go-styl-n066-n053-n054-upstream-suite-postfix` · closed 2026-12-30, `2026-1230-2315-go-styl-n070-required-arguments`
  A missing required argument is an error, as in Stylus: `argument "b" required
  for m(a, b)`. The user's decision, made after trying it: the 106 sheets in
  the other projects under `~/projs`, the tutorial's snippets and both difftest
  scores are unchanged (7 of the sheets don't compile on their own either way).
  Before, it was null, which printed `y: ;`. Passing null and `b = null` still
  work. A misspelled argument name is still reported as that, and a name passed
  twice now says so.
  - `TestRequiredArguments` in `arguments_test.go`.

- **N-069** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1523-go-styl-n067-n068-n069-readme-cli-release`
  CI runs `go test -race` and `staticcheck` (pinned to 2025.1.1, the newest that
  runs on go.mod's Go 1.23) as jobs of their own, beside the tests. Tagged
  `v0.3.0`. `styl -version` and `styl-lsp -version` report the version the go
  command records in the binary (`internal/version`), so tagging needs no edit.

- **N-068** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1523-go-styl-n067-n068-n069-readme-cli-release`
  `styl` reads stdin (`-`, or anything piped in), takes `-I <dir>` (also in `gen`
  and `migrate`) and `-version`, and compiles several inputs: into the directory
  `-o` names, or to stdout in order. A sheet that fails is reported, the rest
  still compile, and the exit status is 1. Two inputs that would write the same
  file are an error.
  - Each command is a function of its arguments and streams that returns the exit
    status (`run` in `cmd/styl/main.go`), so the tests run them in-process.
    Coverage of `cmd/styl`: 1.4% → 89.6%.

- **N-067** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1523-go-styl-n067-n068-n069-readme-cli-release`
  README checked against the code. The migrate section describes comments,
  `-split` and the one `@extend` case left for hand editing. Limitations opens
  with what is not supported, since N-053 to N-065 are done: `use()` and the
  JavaScript-only settings, `cache()`, `p()`, `trace()`, `vendors`, and missing
  arguments. The extensions list and roadmap are current. The skill doc and the
  tutorial no longer say a file can't mix the two syntaxes.

- **N-071** · raised `2026-1230-1430-go-styl-n066-n053-n054-upstream-suite-postfix` · closed 2026-12-30, `2026-1230-1513-go-styl-n064-n065-comments-builtins`
  `mixin`, `called-from` and `current-property` (`internal/eval/introspect.go`),
  looked up when a body uses one instead of being bound on every call.
  `current-property` is the property at the time of the call, with the call
  itself masked as `__CALL__`. `!important` is a value as an argument.
  `introspect_test.go`. Upstream suite 226 → 231.

- **N-065** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1513-go-styl-n064-n065-comments-builtins`
  Added `slice`, `remove`, `image-size` (GIF, PNG, JPEG, WebP, SVG),
  `embedurl`, `operate`, `math`, `adjust` and the constant `PI`; setter forms
  for the color components; a precision for `ceil`, `floor` and `round`;
  one-argument `rgb()`/`hsl()` forms; percentages as channels; weights inside
  `mix()`. `convert()` evaluates any expression. `type()` says `rgba` or `hsla`
  for a color and gives a list its first item's type.
  - Colors are exact: the HSL math follows Stylus's order of operations
    (`lighten(#2c2c2c, 50%)` was off by one), `mix()` and `tint()` weigh by
    alpha, saturation isn't capped at 100% on the way, alpha has 3 decimals.
  - Security, committed separately (a437921): `json()` read the host's disk in
    a sandbox with no `FS`. Every built-in that opens a file now goes through
    `readAsset` (`internal/eval/files.go`), which applies `@import`'s rules.
  - `builtins_more_test.go`, `difftest/corpus/builtins-more.styl`. Upstream
    suite 212 → 226. Raised N-073 (quotes on returned strings).

- **N-064** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1513-go-styl-n064-n065-comments-builtins`
  Comments reach the CSS (`internal/eval/comment.go`, `css.Comment`):
  `/* … */` in expanded output, `/*! … */` in compressed too, `//` never. One on
  a declaration's line is printed at the end of that line. One on the line of a
  variable, definition or selector is dropped, since that code isn't in the
  output. Comments are only parsed when the source has one that counts
  (`parser.ParseForOutput`). Prune drops all but license headers.
  - Found on the way: a selector with nothing but comments under it joined
    the next rule (`.d` over a commented-out body, then `.e`, gave `.d, .e`);
    it is an empty rule now. `@media x` with no body printed `@media x;`.
  - `comments_test.go`, `difftest/corpus/comments.styl`. Upstream suite
    209 → 212.

- **N-063** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1459-go-styl-n061-n062-n063-kwargs-blocks-syntax`
  All of the listed gaps, checked against the reference:
  - `*zoom 1`; `\` escapes in values (`\,` `\(`), with `\9` kept on its value;
    `()`; `l[1] = 9`, also for ranges, past the end, and a list in an object
    (`assignTo` in `internal/eval/objects.go`); a UTF-8 BOM.
  - Joined lines (`continues` in `parser.go`): a trailing `\`, `(` or `prop:`,
    and a line starting with `,` or `)`. `styl fmt` keeps their offsets.
  - `@css { … }` is copied to the output; inside a selector it is an error.
  - `../`, `~/`, `/`, `^[n]` and `^[a..b]` (`internal/eval/selref.go`), also in
    `selector()`. A rule that uses one isn't reached through an `@extend` of a
    rule around it.
  - Also fixed, not on the list: `.a{color:red}` with no space before the
    brace was an error, and so were empty blocks (`.a {}`); an assignment
    inside a value (`padding pad = 5px`) works.
  - `syntax_test.go`, `difftest/corpus/small-syntax.styl`. Upstream suite
    188 → 209. The rest of the suite is N-072.

- **N-062** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1459-go-styl-n061-n062-n063-kwargs-blocks-syntax`
  Block values: `foo = @block { … }`, `foo = @block` or `foo =` over an indented
  body, passed as arguments, returned, or kept in an object, and written out
  with `{foo}` (`blockSlot` in `internal/eval/call.go`). The body runs with the
  scope it was written in and emits where the slot is, like a passed block.
  `{foo}` also takes an object, whose keys become properties, selectors and
  at-rules. `block` is a value inside a mixin (`b = block`, `if block`), and in
  `display block` still the CSS word.
  - Deliberate difference (README): `if block` is false in a mixin called
    without one. Stylus always takes the branch.
  - `code_test.go`, `difftest/corpus/block-values.styl`.

- **N-061** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1459-go-styl-n061-n062-n063-kwargs-blocks-syntax`
  Arguments by name and functions as values (`internal/eval/call.go`).
  `pad(bottom: 1px, 2px)` works for mixins, functions and built-ins; a
  built-in's come from its signature (`placeNamed`), whose parameter names now
  follow Stylus's. A function's name evaluates to a word that carries the
  closure (`value.Ident.Ref`), so it can be passed, stored and called, and
  still prints as the word. `@(a, b) { … }` is a code literal
  (`internal/parser/code.go`), in braces or indented below an assignment.
  - Found on the way: a function whose last line called another function
    returned nothing. `join()` takes several values.
  - Deliberate difference (README): a name that is no parameter is an error.
  - `code_test.go`, `difftest/corpus/function-values.styl`. Upstream suite with
    N-062: 180 → 188.

- **N-060** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1450-go-styl-n058-n059-n060-operators-lookup-units`
  Operands follow Stylus's coercions (`arith` in `eval.go`, `value.Arith`,
  `value.Compare`). Related units convert, a percentage added to another unit
  takes that part of it (`10px + 50%` is `15px`), a string counts as the number
  it starts with, a color takes `%` as lightness and `deg` as hue, and strings,
  words and colors compare as text.
  - `if` and `unless` judge a list by its first item, and so does the left of
    `and`; `!`, `or` and `?` call any non-empty list true. `unless` is now
    `CondBranch.Negate` rather than a NOT around the condition, since the two
    differ for lists.
  - Deliberate differences (README): a word plus a number is an error
    (`gpa10px` in Stylus), and a range keeps its unit.
  - `operands_test.go`, `difftest/corpus/operands.styl`. Upstream suite
    176 → 180.

- **N-059** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1450-go-styl-n058-n059-n060-operators-lookup-units`
  `@width` in a value (`ast.PropRef`, `internal/eval/propref.go`). Each rule
  keeps the values it has declared; the lookup takes the last one above in the
  same rule, then the enclosing rules outward. An enclosing rule counts as a
  whole, as in Stylus, so a declaration it hasn't reached yet is evaluated
  early (`laterProp`). Mixins, functions and `{block}` bodies read the
  properties of the rule they run in. Missing is null.
  - Migrate keeps the value live (`height: var(--pad)`, `calc(var(--pad) / 2)`)
    or notes it as frozen.
  - Deliberate differences (README): the value comes without `!important`.
    `@width * 2` as a function's last line is its result; Stylus prints it
    as an at-rule.
  - `propref_test.go`, `difftest/corpus/property-lookup.styl`. Upstream suite
    173 → 176.

- **N-058** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1450-go-styl-n058-n059-n060-operators-lookup-units`
  `cond ? a : b` (`ast.Ternary`, `parseTernary`): each branch is a space list,
  as in Stylus, and only the chosen one runs. `+=` `-=` `*=` `/=` `%=` are
  parsed as `x = x + (…)`, for variables and object keys, so the evaluator
  needed nothing; `:=` is `=`. `atObjectLiteral` tells a ternary's `:` from
  an object's by the `?` before it.
  - Found on the way: a function ending in an assignment returns the value
    assigned, one ending in a condition with no branch taken returns null
    whatever came before, and `a + b` in a function's body is its result
    rather than a property `a`.
  - Deliberate differences (README): a trailing `!important` covers both
    branches. `x-=1` is `x -= 1`.
  - `ternary_test.go`, `difftest/corpus/ternary-assign.styl`. Upstream suite
    162 → 173.

- **N-057** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1443-go-styl-n055-n056-n057-extend-media-dollar-vars`
  `$` is an identifier character in the lexer, so `$name` works for
  variables, parameters, functions, mixins, loop variables and object keys,
  and as a selector it is still a placeholder (stacked ones too:
  `$a` over `$b`). `$size` and `size` are different names.
  - `-$size` negates (deliberate difference, README): Stylus reads one name
    and prints it, and no CSS identifier has a `$`.
  - A variable exposed with `CustomProperties` drops the `$`: `$brand` is
    `--brand`, as migrate already did.
  - `dollar_test.go`, `internal/lsp` `TestDollarNames`,
    `difftest/corpus/dollar-names.styl`. Upstream suite 156 → 162.

- **N-056** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1443-go-styl-n055-n056-n057-extend-media-dollar-vars`
  `internal/eval/media.go`. A variable can hold a whole query (`@media mq`,
  `obj.small`, also in a list or in front of `and`), and a feature's value or a
  range's bound is an expression (`(min-width: bp * 2)`), so arithmetic no
  longer needs `{…}`. A feature's name is no longer replaced by a variable of
  the same name.
  - A nested `@media` prints after the outer one with both conditions joined,
    lists multiplied out, at the end of the enclosing rule, as in Stylus. A
    pair no medium matches is dropped.
  - Deliberate difference (README): Stylus also drops pairs that can match
    (`screen` in `all`, `(color)` in `not print`) and loses an `@supports` in
    between. go-styl joins those correctly or leaves them nested.
  - Migrate keeps `@media` nested; the round-trip test joins it to compare.
  - `media_test.go`, `difftest/corpus/media-nested.styl`. Upstream suite
    153 → 156.

- **N-055** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1443-go-styl-n055-n056-n057-extend-media-dollar-vars`
  `@extend` resolves on the tree of rules as nested in the source
  (`internal/eval/extend.go`), once the sheet has run. Chains, lists of
  targets, rules nested in the target, an `@extend` nested in the target and
  `!optional` all work; a target no rule has is an error. `styl migrate` uses
  the same resolution, so rules it had to hoist follow too; a missing target
  is still a note there.
  - As in Stylus, it reaches the rules above it. A target defined only below
    still works (an error in Stylus; README).
  - A placeholder is hidden wherever it stands (`.a $in` used to be printed),
    and one defined twice is extended in both places.
  - Cycles end: no request is followed twice on one path. A sandbox charges
    every selector gained to its output budget.
  - `extend_test.go`, `difftest/corpus/extend-chains.styl`. Upstream suite
    144 → 153.

- **N-054** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1430-go-styl-n066-n053-n054-upstream-suite-postfix`
  `arguments` is bound in every mixin and function (`bindParams`): the values
  passed, then the default of each parameter that got none. It and a rest
  parameter print with spaces after `m(a, b)` and with commas after the
  transparent `m a, b`, as in Stylus (`MixinCall.CommaArgs`).
  - `rgba(arguments)`: the color and channel built-ins take a list as that
    many arguments (`builtin.SpreadsLists`).
  - An empty list is false, so `if rest` works.
  - Deliberate difference, in the README: when every argument has several
    parts (`shadow(0 1px red, 0 0 blue)`) the commas stay. Stylus prints
    broken CSS there, and the tutorial and `examples/03` use that form.
  - `arguments_test.go`, `difftest/corpus/arguments.styl`. Upstream suite
    138 → 144. Raised N-070 and N-071.

- **N-053** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1430-go-styl-n066-n053-n054-upstream-suite-postfix`
  Postfix `if` / `unless` / `for` on any one-line statement: declarations,
  assignments, calls, `return`, implicit returns, `@import`, `@charset`,
  `@extend`. `internal/parser/postfix.go` cuts the modifiers off the line
  before it is classified and wraps the statement in ordinary `If`/`For`
  nodes (the last modifier outermost), so migrate and the language server
  needed nothing. On a one-line function they apply to the body. `styl fmt`
  respells the statement inside. `if(` straight after a property stays a
  value, for CSS's `if()`.
  - Found on the way: `true`, `false` or `null` alone on a line, and a plain
    word as the last line of a function called for its value, were
    "undefined mixin" errors. They are the return value now.
  - `difftest/corpus/postfix.styl` matches stylus 0.64; `postfix_test.go`
    covers the differences. Upstream suite 132 → 138.

- **N-066** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-1430-go-styl-n066-n053-n054-upstream-suite-postfix`
  The test suite of the stylus repo runs in `difftest/`.
  `fetch_upstream.sh` downloads the 0.64.0 source, checks it against a pinned
  checksum and unpacks the cases into `difftest/upstream/` (git-ignored).
  `TestUpstreamSuite` compiles the 339 applicable cases with both compilers
  under the include paths upstream's runner uses, and holds the result against
  its own ratchet file, `upstream_known_diffs.txt` (generated notes are
  refreshed, hand-written ones kept). CI fetches and runs it. Starting score:
  132/339, the number N-052's throwaway harness gave.

- **N-052** · raised `2026-1230-0223-go-styl-word-operators` · closed 2026-12-30, `2026-1230-0223-go-styl-word-operators`
  Word operators: `is`, `isnt`, `is not`, `and`, `or`, `not`, `is a`,
  `is defined` (plus `not in`, `is not a`, `is not defined`). They used to
  parse as a space list, which is always true, so `if x is 6` always ran its
  body, in `styl migrate` too.
  - `internal/parser/wordops.go` maps words to the existing operators by
    position; the lexer still emits plain IDENTs, so `.is`, `{is: 1}` and
    `obj.or` are unaffected. `n is 5` alone on a line is an expression
    (implicit return), not a property.
  - `and`/`or` (and `&&`/`||`) skip the right side when the left decides and
    return an operand, not a boolean.
  - `value.Equal` replaces comparing printed CSS in `==`, `in` and `index()`,
    which had made `type(x) == 'unit'`, `"a" == 'a'` and `white == #fff`
    false. A zero with a unit (`0px`) is now true, as in Stylus.
  - Deliberate differences are in the README: `and` binds tighter than `or`,
    and `is not defined` / `is not a` negate the test.
  - `difftest/corpus/word-operators.styl` matches stylus 0.64;
    `word_ops_test.go` covers the differences.

- **N-051** · raised `2026-1001-0030-go-styl-n050-map-relative-sources` · closed 2026-10-01, `2026-1001-0034-go-styl-n051-cli-output-dirs`
  The CLI creates missing output directories. `writeOutput`
  (`cmd/styl/main.go`) runs `MkdirAll` on the parent and then writes. It
  is used by `-o` (CSS and `-sourcemap`'s `.map`), `gen -o`/`-css`,
  `migrate -o` and `migrate -split`. `fmt -w` only rewrites existing
  files, so it stays as it was.

- **N-050** · raised `2026-0930-0127-go-styl-n049-multi-file-source-maps` · closed 2026-10-01, `2026-1001-0030-go-styl-n050-map-relative-sources`
  Source names relative to the map file. `Options.MapFile` (in `Filename`'s
  terms) makes every `sources` name, the entry's included, relative to the
  map's directory (`eval.mapRelName`, both sides in key form first); empty
  keeps the old naming. The CLI passes `<out>.map` (`-o out/app.css
  styles/app.styl` → `../styles/app.styl`); stylserve passes
  `<Dir>/<cssPath>.map`, so served maps read `app.styl` instead of an
  absolute server path.

- **N-049** · raised `2026-0929-2350-go-styl-n003-value-source-maps` · closed 2026-09-30, `2026-0930-0127-go-styl-n049-multi-file-source-maps`
  `css.Pos.File` carries the evaluator's file key (entry `Filename`, or an
  import's resolved path; mixin bodies keep their defining file). An import
  joins `sources` (with its `sourcesContent`) when a segment first points
  into it, so variables-only partials stay out, and an unknown key gets no
  segment. Import names read in the entry path's terms
  (`eval.sourceName`): `testdata/imports/main.styl` → `testdata/imports/_vars.styl`,
  absolute for an absolute entry, fs paths under `Options.FS`.

- **N-003** · raised `2026-0624-1853-go-styl-m6a-m6b` · closed 2026-09-29, `2026-0929-2350-go-styl-n003-value-source-maps`
  Each declaration value gets its own segment, pointing at the value
  expression's first character (`ast.Declaration.ValueLine/ValueCol` →
  `css.Statement.ValuePos`); a variable maps to its use site, not its
  definition. Positions are now true source positions in every layout:
  `line.srcLine/srcCol` counts characters (a tab is one column, not
  `tabWidth`), and `bracesToIndent` returns a per-output-line position
  table (scanner `at` hook), so brace files, one-line blocks (which used to
  drift onto later lines) and a comment before a statement all map and
  report errors exactly. Multi-file maps → N-049.

- **N-048** · raised `2026-0927-2107-go-styl-n045-n046-n047-lsp-fmt` · closed 2026-09-27, `2026-0927-2203-go-styl-n048-builtin-signatures`
  `register("darken(color, amount)", f)`: each built-in registers under its
  signature, so none can lack one; context built-ins keep theirs in
  `ctxBuiltinSigs`. `eval.BuiltinSignatures` feeds signature help (built-in
  fallback, multiple forms for rgba), hover and completion detail.

- **N-047** · raised `2026-0927-1931-n005-lsp-and-fmt` · closed 2026-09-27, `2026-0927-2107-go-styl-n045-n046-n047-lsp-fmt`
  `styl fmt` statement spelling (`internal/parser/respell.go`), one rule
  per statement kind, located from the parse. Declarations: `prop: value`
  spacing, always a colon in braces, and in indentation syntax the file's
  majority form (a tie keeps each). ` = ` / ` ?= ` in assignments and
  parameter defaults, `, ` in values (not selectors, strings or `url()`).
  Per-line AST guard (`applyGuarded`). Mixed-syntax lines outside braces
  are re-indented by `bracesToIndent`'s depth rule. `FuzzFormat` checks
  idempotency; three stray `\r`/`\f` cases fixed.
- **N-046** · raised `2026-0927-1931-n005-lsp-and-fmt` · closed 2026-09-27, `2026-0927-2107-go-styl-n045-n046-n047-lsp-fmt`
  LSP references and rename (every open document taken as a compile root,
  so partials sharing the root scope are covered; use sites from AST names
  mapped onto source lines; property names count as transparent mixin
  calls), prepareRename, signature help for user mixins/functions, CSS
  property-name completion, and `styl-lint` diagnostics: duplicate
  properties (fallback idiom allowed), unused local variables and
  functions, unused root mixins in entry sheets. Root variables are never
  flagged. Built-in signatures → N-048.
- **N-045** · raised `2026-0927-1931-n005-lsp-and-fmt` · closed 2026-09-27, `2026-0927-2107-go-styl-n045-n046-n047-lsp-fmt`
  The LSP compiles through `overlayFS`: open buffers laid over the root
  DirFS. It records each compile's reads as deps, and a change re-analyzes
  the open documents that read the file. Closing an unsaved buffer reverts
  them to disk. Limit: glob imports list directories from disk only.

- **N-044** · raised `2026-0927-1838-go-styl-recovered-n040-n010-n011-n009` · closed 2026-09-27, `2026-0927-2036-go-styl-n044-migrate-split`
  `styl migrate -split -o dir` / `MigrateOptions.Split`: each root-level
  `.styl` import gets its own output root and becomes `@import "x.css"`
  (moved to the file top, noted if it passes a rule); files emitting no CSS
  vanish (decided after @extend, noted); :root goes to `tokens.css`
  (`-tokens`), imported first by the entry. Nested and repeated imports are
  still inlined, noted. `MigrateResult.Files`; split round-trip test over
  the corpus plus an fstest project.

- **N-043** · raised `2026-0927-1838-go-styl-recovered-n040-n010-n011-n009` · closed 2026-09-27, `2026-0927-2024-go-styl-n043-migrate-comments`
  `styl migrate` keeps source comments. `parser.ParseWithComments` adds
  `ast.Comment` statements (Parse is unchanged, so compile/fmt/LSP never see
  them); comments attach to real lines as lead/trail, never as tree lines.
  Migrate writes them in place (`//` as `/* */`), moves a root variable's
  doc comments into `:root`, drops a mixin/function's doc comment with a
  `comment` note, writes loop-body comments once. `-no-comments` /
  `MigrateOptions.NoComments` opt out. Invariant test + `FuzzParseWithComments`:
  minus comments the tree equals Parse's, and every comment appears once.

- **N-041** · raised `2026-0927-1838-go-styl-recovered-n040-n010-n011-n009` · closed 2026-09-27, `2026-0927-2007-go-styl-n041-block-mixins`
  User block mixins. `+m(args)` with an indented body passes the body to a
  user mixin, which runs it at `{block}` (`ast.BlockSlot`, matched as
  whole-line text; the brace normalizer copies `{block}` verbatim). The
  body keeps its call-site scope, file and import dir but emits into the
  slot's rule, selectors, @media and class prefix (`passedBlock`, carried
  on every nested `execCtx`); a `{block}` inside the body refers to the
  enclosing mixin's block. A user mixin shadows `+prefix-classes`.
  `styl migrate` expands it the same way. Corpus file
  `difftest/corpus/block-mixins.styl` matches stylus 0.64. Deliberate
  difference: `{block}` outside any mixin is an error (Stylus drops it); in
  a mixin called without a block it is empty, as in Stylus.

- **N-005** · raised `2026-0701-1623-go-styl-m7-m8` · closed 2026-09-27, `2026-0927-1931-n005-lsp-and-fmt`
  Stylus LSP (killer feature #4) and `styl fmt`.
  - `internal/parser/format.go`: `Format` rewrites whitespace only and
    never prints the AST, which has no comments (N-043). Indentation comes
    from the line-tree rule, or from `scanStructural` brace events in brace
    syntax. Comments move with their code, and continuation lines keep
    their offsets.
  - Every result must re-parse to an equal AST, ignoring Line/Col and
    whitespace in raw selectors/params. Otherwise fmt falls back to a
    whitespace-only pass, then to `ErrFormatUnsafe`.
  - Tests: corpus (examples, testdata, difftest) round-trip plus
    idempotency, golden cases, and `FuzzFormat`.
  - `styl fmt [-w] [-l]`, `styl.Format`.
  - `internal/lsp` + `cmd/styl-lsp`: a hand-rolled JSON-RPC layer (no new
    deps) with full sync. Each change runs parse + `ExtractManifest` in a
    Sandbox (1s, 2M steps) over a root DirFS. Features: diagnostics
    (import errors on the `@import` line, limits as warnings), completion,
    hover with computed values, scope-aware definition across imports,
    symbols, hex color swatches and picker, formatting. The last good
    parse serves broken text.
  - `eval.BuiltinNames` / `eval.ResolveImport` for tooling.
  - Tests: `internal/lsp/server_test.go` drives the server over pipes.
  - Follow-ups: N-045, N-046, N-047.

- **N-011** · raised `2026-0703-0846-m13-runtime-theming` · closed 2026-09-27, `2026-0927-1838-go-styl-recovered-n040-n010-n011-n009`
  Safe multi-tenant theme compilation (killer feature #6): `Options.Sandbox`
  (`sandbox.go`, `internal/eval/sandbox.go`). No OS filesystem (imports and
  `*File` read only `Options.FS`), `AllowImport`, `Timeout`/`Context`,
  `MaxSteps` (ticked per executed statement), `MaxValueBytes` (checked on
  binary-op, list-literal and call results — ranges exempt), and
  `MaxSourceBytes`/`MaxImports`/`MaxOutputBytes` (output includes @extend
  grafts). Errors wrap `styl.ErrLimit`; warn() without a hook is dropped.
  Every entry point honors it, including Migrate's own statement walk.
- **N-010** · raised `2026-0703-0846-m13-runtime-theming` · closed 2026-09-27, `2026-0927-1838-go-styl-recovered-n040-n010-n011-n009`
  `styl migrate`: Stylus → modern CSS (killer feature #5).
  `internal/eval/migrate.go` reuses the evaluator's scopes, expressions and
  built-ins, and swaps in its own statement walk. That walk builds a nested
  output tree instead of flat rules.
  - Nesting is native CSS nesting (a bare `:hover` becomes `&:hover`).
  - A root variable's first binding becomes a `:root` custom property.
    Only the properties the output reads are emitted.
  - Arithmetic becomes `calc()` when the units allow it, in `:root` too.
  - Mixins, loops, `if`, `@extend` (folded into the target's selector
    list) and `.styl` imports are resolved in place, each with a
    `/* styl-migrate: … */` note. Frozen values (computed from a variable)
    get one as well.
  - `&__elem` concatenation, rules under a pseudo-element, and
    `@keyframes`/`@font-face` inside a rule are hoisted after the
    enclosing block, inside the same at-rules.
  - `TestMigrateRoundTrip` flattens the migrated CSS for every example,
    fixture and difftest sheet and checks it against `Compile`. Migrate
    was added to `FuzzCompile`.
  - Follow-ups: comments (N-043), file-for-file output (N-044).

- **N-009** · raised `2026-0703-0846-m13-runtime-theming` · closed 2026-09-27, `2026-0927-1838-go-styl-recovered-n040-n010-n011-n009`
  Scoped component styles. `styl.Component`/`ComponentFile` return
  `*Scoped{CSS, Names, Manifest}`. `css.Scope` renames, in place, class
  tokens in selectors (own, `@extend` grafts, merged duplicates),
  `@keyframes` names, and `animation`/`animation-name` references to local
  keyframes, as `name_<8 base32 chars of SHA-256(src)>`. The hash ignores
  Options, so Globals never move the names. IDs, type and attribute
  selectors stay global, and `:global(...)` opts out. `Manifest.Scoped`
  makes `GoSource` emit scoped values (`Card = "card_…" // card`), and `styl
  gen -scoped [-css out.css]` wires it up. Tests in `component_test.go`.

- **N-040** · raised `2026-0927-1712-go-styl-more-builtins` · closed 2026-09-27, `2026-0927-1838-go-styl-recovered-n040-n010-n011-n009`
  Objects (hashes) and the context built-ins. `value.Hash` is an ordered,
  by-reference object: literals (`{a: 1}`, multi-line `x = {` folded onto
  one line by `joinObjectLiterals`), `obj.key` / `obj[k]` reads, member
  assignment (`obj.a.b = x`, `?=`), `in`, `for k, v in obj`, and
  object-aware `length`/`keys`/`values`/`clone`, plus `merge`/`extend`
  (deep with a trailing `true`), `contrast` (returns an object) and
  `json()` (both modes, a build dep). Context built-ins in
  `internal/eval/context.go`: `selector()`, `selectors()`,
  `selector-exists()`, `current-media()`, `define()`, `lookup()`,
  `add-property()`, `warn()` (`Options.Warn`), `+prefix-classes(p)`.
  `push`/`append`/`unshift`/`prepend`/`pop`/`shift` rebind the list
  variable they're given. `use()` → N-042; user block mixins → N-041 (closed).
  Deliberate differences: `current-media()` omits 0.64's stray parentheses;
  `selector-exists()` only sees rules compiled before it; an object as a
  property value is an error; `in` whose right side is a bare word stays CSS
  text in property values and call args (`to right in oklch`).

- **N-013** · raised `2026-0703-0959-playground-globals-exposure` · closed 2026-09-27, `2026-0927-1715-go-styl-live-reload`
  Dev-mode live reload. `stylserve.Options.LiveReload` makes `stylhttp`
  serve `_live.js` (it finds the page's stylesheets under its own prefix and
  opens an EventSource per sheet) and `_live?css=<name>.css`, an SSE stream
  that polls the engine every 500ms. A change event swaps in fresh CSS
  without a reload; compile errors go to the console and the last good CSS
  stays. No fs watcher dependency. Tests in `stylhttp/live_test.go`;
  browser-verified.

- **N-004** · raised `2026-0624-1853-go-styl-m6a-m6b` · closed 2026-09-27, `2026-0927-1712-go-styl-more-builtins`
  More built-ins, taken from a diff of Stylus's function list against the
  registry: `asin/acos/atan`, `radians-to-degrees`/`degrees-to-radians`,
  `sum`, `avg`, `odd`, `even`, `remove-unit`, `percent-to-decimal`,
  `base-convert`, `fade-in/out`, `grayscale`, `luminosity`, `blend`,
  `transparentify`, `component`, `pop`, `shift`, `range`, `list-separator`,
  `keys`/`values` (pairs), `clone`, `basename`/`dirname`/`extname`/
  `pathjoin`, `convert`, `opposite-position`, `error`. Parity fixes:
  `sin/cos/tan` take `deg` and round to 9 places; `saturate()`/`invert()`/
  `grayscale()` pass through as CSS filter functions; a builtin called as a
  statement runs (a function ending in `round(n)`, `error()` guards). 45
  cases in `builtins_stylus_test.go` match stylus 0.64. The rest is N-040.

- **N-012** · raised `2026-0703-0846-m13-runtime-theming` · closed 2026-09-27, `2026-0927-1706-go-styl-per-request-globals`
  Per-request globals. `stylserve.Engine.AssetWith(path, globals)` layers
  extra globals over `Options.Globals` and caches each variant by path plus
  a type-aware, order-independent fingerprint. Variants are capped by
  `Options.MaxVariants` (default 256; base builds are never evicted) and
  invalidated by source changes. `stylhttp.NewWithGlobals(opts,
  func(*http.Request) map[string]any, vary...)` sends Vary, or
  `Cache-Control: private` when no vary list is given.

- **N-014** · raised `2026-0706-1146-m15-critical-css-and-rweb-middleware` · closed 2026-09-27, `2026-0927-1704-go-styl-playground-prune-pane`
  Playground "prune to HTML (critical CSS)" box under the CSS output. With
  pasted HTML, the output shows `styl.Prune`'s result, with the size saving
  and the tag/class/id counts found. It works through a new `pruneHTML`
  compile option in the WASM API (result gains `pruned`, `used`). The HTML
  is saved locally and included in share links. Browser-verified.

- **N-015** · raised `2026-0706-1146-m15-critical-css-and-rweb-middleware` · closed 2026-09-27, `2026-0927-1702-go-styl-nethttp-critical`
  `stylhttp.Critical(stylcrit.Options) func(http.Handler) http.Handler`, the
  net/http twin of rweb's `middleware/critical`. A buffering writer decides
  at WriteHeader: non-2xx, non-HTML or Content-Encoding responses pass
  through unbuffered (Flush forwarded, so streams keep streaming). HTML is
  buffered, type-sniffed if unset, inlined via `stylcrit.Engine.Inline`, and
  loses its stale Content-Length and ETag. Compile errors give a positioned
  500. Tests in `stylhttp/critical_test.go`.

- **N-019** · raised `2026-0706-1250-playground-highlighting-tutorial` · closed 2026-09-27, `2026-0927-1700-go-styl-tutorial-go-highlighting`
  Go snippets in tutorial prose are highlighted. `stylHi.go(src)`
  (`playground/highlight.js`) is a single-pass tokenizer (comments, the three
  string kinds including multi-line raw strings, numbers, keywords,
  predeclared types/consts, calls, exported selectors) reusing the existing
  token classes. Text round-trips losslessly. Browser-verified.

- **N-039** · raised `2026-0927-1658-go-styl-playground-error-marks` · closed 2026-09-27, `2026-0927-1659-go-styl-eof-error-message`
  An expression that ends early now reports `unexpected end of expression`
  (a `token.EOF` case in `parseOperand`) instead of `unexpected ""`. Test in
  `TestM7ErrorPositions`.

- **N-016** · raised `2026-0706-1250-playground-highlighting-tutorial` · closed 2026-09-27, `2026-0927-1658-go-styl-playground-error-marks`
  Compile errors marked in the editor. The overlay editor has no gutter, so
  `stylHi.errorMark(ta)` draws a tinted band with a left-edge bar on the
  error line, kept aligned on scroll. Clicking the error message jumps the
  caret to line:col. Works in both the playground and the tutorial editor;
  only errors in the editor's own source (`playground.styl`) are marked.
  Browser-verified.

- **N-017** · raised `2026-0706-1250-playground-highlighting-tutorial` · closed 2026-09-27, `2026-0927-1655-go-styl-playground-share-links`
  Shareable playground URLs. A **share** button encodes the source, globals
  and options as `#z/<base64url(deflate-raw JSON)>` (`#u/` uncompressed
  fallback), puts it in the address bar and copies it. Opening a link loads
  it without overwriting the visitor's saved draft until they edit; the
  first edit drops the stale hash. Browser-verified.

- **N-018** · raised `2026-0706-1250-playground-highlighting-tutorial` · closed 2026-09-27, `2026-0927-1653-go-styl-tutorial-deep-links`
  Tutorial deep links. `#tut/<lesson-id>` opens the tutorial at that lesson,
  at load (`gsTutorial.init({lesson})`) or via `hashchange`. While the
  tutorial tab shows, the address bar tracks the open lesson
  (`replaceState`). The play tab clears a tutorial hash, an unknown id snaps
  back to the open lesson, and `#tutorial` still works. Browser-verified.

- **N-007** · raised `2026-0701-1917-go-styl-difftest-and-stylus-parity` · closed 2026-09-27, `2026-0927-1650-go-styl-extensions-decision`
  Decision: keep the go-styl extensions ungated. They're listed in a new
  README "Extensions" section, and each is pinned in `known_diffs.txt`. The
  strings extension was narrowed: `interpolateString` substitutes a `{…}`
  group only when it references a defined variable, and `\{` escapes. So
  `"{nope}"`, `"{1 + 2}"` and `"\{p}"` stay literal, as in Stylus
  (`TestStringInterpolationScope`). README Status list updated for this
  session's additions.

- **N-021** · raised `2026-0706-1417-element-playground-live-deploy-verified` · closed 2026-09-27, `2026-0927-1648-go-styl-tutorial-element-link`
  The tutorial's "Where to next" lesson links to element's tutorial
  (https://rohanthewiz.github.io/element/#tutorial), mirroring element's
  link to go-styl.

- **N-020** · raised `2026-0706-1417-element-playground-live-deploy-verified` · closed 2026-09-27, `2026-0927-1648-go-styl-playground-boot-tab`
  Playground boot calls `switchTab` unconditionally
  (`switchTab(tab === 'tutorial' ? 'tutorial' : 'play')`), so
  `body[data-tab]` is set from the first paint on either tab.

- **N-006** · raised `2026-0701-1917-go-styl-difftest-and-stylus-parity` · closed 2026-09-27, `2026-0927-1647-go-styl-cema-shaped-corpus`
  Difftest corpus grown with `difftest/corpus/cema-shaped.styl` (plus
  partials in `difftest/corpus/imports/site/`, which aren't compiled
  directly). It is an indented-syntax site sheet using `@require` with a
  glob, semicolons, mixins with defaults, multi-line selector groups,
  trailing `&`, `"\2022"`, the `%` operator, list indexing, `url()`
  variables and string `+`. It matches stylus 0.64: score 24/35. (The
  corpus also gained `undefined-mixin.styl` and `bare-pseudo.styl` as
  pinned deliberate differences this session.)

- **N-038** · raised `2026-0927-1645-go-styl-url-variables` · closed 2026-09-27, `2026-0927-1646-go-styl-interp-strings`
  Interpolating a quoted string now gives its raw text (`evalString` in
  `internal/eval/m4.go`), as in Stylus: `.a-{s}` → `.a-x`, and
  `url({base}x.png)` → `url(/img/x.png)`. Units and whole lists are still
  kept (Stylus drops units and uses only a list's first item), because
  go-styl's `@media` and `calc()` interpolation needs them. Tests in
  `interp_string_test.go`.

- **N-001** · raised `2026-0624-1853-go-styl-m6a-m6b` · closed 2026-09-27, `2026-0927-1645-go-styl-url-variables`
  Variables inside `url()`. `evalURL` (`internal/eval/eval.go`) evaluates a
  raw `url(...)` token when its contents parse as an expression that
  references a defined variable, and prints Stylus-style `url("…")`
  (strings unquoted, list items run together). Anything else stays verbatim,
  avoiding quoting churn on every existing `url()`. Tests in
  `url_vars_test.go` match stylus 0.64 semantically.

- **N-008** · raised `2026-0701-1917-go-styl-difftest-and-stylus-parity` · closed 2026-09-27, `2026-0927-1643-go-styl-list-indexing`
  List indexing. New `ast.Index`, parsed as a postfix on any operand when
  `[` is glued to it (`r[1]`, `(1 2 3)[1]`, `r[0][1]`). `evalIndex`: 0-based,
  negative from the end, past either end → null, a scalar is a one-item
  list, and a list or range index (`r[0 1]`, `r[0..1]`) returns several items.
  Tests in `index_test.go` match stylus 0.64. Hash/object members and
  subscript assignment (`r[1] = x`) are not supported (go-styl has no hashes).

- **N-037** · raised `2026-0927-1625-go-styl-semicolons` · closed 2026-09-27, `2026-0927-1640-go-styl-brace-parens-semicolon`
  `;` inside parentheses in brace syntax. `scanStructural` tracks `( )`
  depth per line and emits a `;` inside parens as text, so
  `.a { background: url(data:image/png;base64,…) }` works. The depth resets
  at newlines and block braces, so an unbalanced `(` can't swallow later
  statements. Tests in `TestSemicolonInParensBraceSyntax`.

- **N-036** · raised `2026-0927-1525-go-styl-string-escapes` · closed 2026-09-27, `2026-0927-1639-go-styl-string-ops`
  String operations. `length()` of a single string counts its characters
  (runes). A string on the left of `+` concatenates: the right side's text
  (strings unquoted, lists space-joined, `null` as "null") goes into a new
  `'…'` string, or an unquoted one when the left side is unquoted (Stylus's
  Literal: `s("%s", 1) + "px"` → `1px`). Tests in `string_ops_test.go` match
  stylus 0.64.

- **N-022** · raised `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat` · closed 2026-09-27, `2026-0927-1636-go-styl-cema-parity`
  go-styl side of compiling cema without stylus. With cema's source quirks
  patched in a scratch copy, all 7 sheets (`master.styl` + six
  `theme_masters`) match stylus 0.64 in rule order, selector order and every
  declaration. The one exception is `opacity: .00000001` vs Stylus's `1e-8`
  (the same number). The last go-styl fix: nested selector groups now
  combine child-major, as in Stylus. What's left is cema-side (five source
  fixes, three of which change cema's CSS, plus switching the build), listed
  in the session doc. Tooling in `ai_docs/tools/cema-parity/`.

- **N-030** · raised `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat` · closed 2026-09-27, `2026-0927-1631-go-styl-undefined-mixin-doc`
  Undefined mixin calls stay an error, now documented as deliberate: a
  README "Deliberate differences" subsection (with the other lenient
  choices from N-026…N-029), and `difftest/corpus/undefined-mixin.styl`
  pinned in `known_diffs.txt`.

- **N-029** · raised `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat` · closed 2026-09-27, `2026-0927-1630-go-styl-number-formatting`
  Number formatting. `formatNum` (`internal/value/value.go`) rounds to 15
  decimal places and then prints the shortest form, like Stylus's
  `parseFloat(n.toFixed(15))`, so `1rem * 1.8` prints `1.8rem`. Unlike
  Stylus, compressed numbers between -1 and 1 are rounded too. A value that
  rounds to zero drops its unit when compressed. Tests in `TestNumberCSS`.

- **N-028** · raised `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat` · closed 2026-09-27, `2026-0927-1628-go-styl-sprintf-operator`
  Stylus's sprintf operator. `evalBinary` sends a string `%` to the `s()`
  builtin, spreading a list on the right into one argument per item.
  `s()` gained `%d` (a number's bare value). Tests in `sprintf_test.go` match
  stylus 0.64. Two small differences remain: `type()` of the result is
  `string` (Stylus: `literal`), and a placeholder with no argument leaves
  its surrounding space.

- **N-027** · raised `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat` · closed 2026-09-27, `2026-0927-1625-go-styl-semicolons`
  Semicolons in the indentation syntax. `expandSemicolons`
  (`internal/parser/semis.go`) runs at the top of `parseBlock` and splits
  each line on top-level `;` (not inside strings, parens, brackets or
  interpolation) into sibling lines. Empty pieces are dropped, and the
  line's indented body goes to the last piece, as in Stylus. Each piece gets
  its own error column. Running after comma continuation means a multi-line
  value's closing `;` is handled too. Tests in `semicolon_test.go` match
  stylus 0.64. cema's 28 `;`-bearing sheets no longer fail on semicolons.

- **N-002** · raised `2026-0624-1853-go-styl-m6a-m6b` · closed 2026-09-27, `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat`
  Mixed indentation + brace syntax in one file. `bracesToIndent` now takes a
  statement's depth from the source indentation outside braces and from the
  braces inside them; a closed braced header takes no indentation children.
  Tests in `mixed_syntax_test.go`, expected values checked against stylus 0.64.
  Difftest unchanged at 23/32. cema's flattened sheets compile with
  `_material_form.styl`'s braces intact, identical to the hand-stripped run.

- **N-023** · raised `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat` · closed 2026-09-27, `2026-0927-1348-go-styl-require-and-glob-imports`
  `@require` and glob import paths. The parser reads `@require` as an
  `ast.Import` with `Once` set. `resolveImport`/`resolveImportFS` expand a glob
  (`.styl` appended, as in Stylus) into its matches in sorted order, taken from
  the first base that has any. The evaluator skips each resolved file already
  in its `required` set. Only `@require` reads and writes that set, as in
  Stylus's requireHistory. Tests in `require_test.go` match stylus 0.64. The one
  known difference: a literal `.css` require passes through, while Stylus
  fails if the `.css` file doesn't exist.

- **N-026** · raised `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat` · closed 2026-09-27, `2026-0927-1525-go-styl-string-escapes`
  Backslash escapes in strings. The lexer's `scanString` keeps each `\` and
  the rune after it verbatim, so a string's value is its raw source text as
  in Stylus (`"\2022"`, `"\f101"`, `unquote("\2022")` → `\2022`). An
  escaped quote stays inside the string (`'it\'s'`), where Stylus fails to
  parse. Tests in `string_escape_test.go` and `TestLexStringEscapes` match
  stylus 0.64.

- **N-025** · raised `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat` · closed 2026-09-27, `2026-0927-1423-go-styl-trailing-parent-ref`
  A parent reference anywhere in a selector. `combine` (`internal/eval/selector.go`)
  replaces every `&` in the child with the parent and prepends nothing
  (`.checkbox &` → `.checkbox .x .a`, `& + &`, `:not(&)`). At the top level
  `&` resolves to nothing (`& .a` → `.a`). As in Stylus, the substitution is
  textual, even inside attribute strings. Tests in `parent_ref_test.go` match
  stylus 0.64. One known difference: a top-level selector that is only `&`
  still prints `&{…}`, where Stylus drops the rule.

- **N-024** · raised `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat` · closed 2026-09-27, `2026-0927-1357-go-styl-multiline-selectors`
  Multi-line selector groups. `buildTree` appends the next non-blank line to
  a line that ends in a trailing comma, whatever that line's indentation (this
  covers both syntaxes and multi-line value lists). `groupSelectorLines`
  (`internal/parser/selgroup.go`) merges a run of selector-shaped leaf lines
  into the ruleset line that ends the run, using line-level cues from Stylus's
  `looksLikeSelector` (sigils, combinators, bare idents, `ident` + class/id/attr/
  `::`/a known pseudo). A run with a declaration-shaped line is not merged.
  Following Stylus, a bare ident over a selector block is a type selector,
  not a mixin call. Tests in `multiline_selector_test.go` match stylus 0.64.

- **N-032** · raised `2026-0624-1757-go-styl-m4-m5` · closed 2026-09-27, `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat`
  Unquoted `url(/path.ext)` tripping the value lexer. Verified fixed:
  `background url(/img/a.png)` compiles verbatim (M6a literal `url()`).
- **N-033** · raised `2026-0701-1623-go-styl-m7-m8` · closed 2026-09-27, `2026-0927-1300-go-styl-mixed-syntax-and-cema-compat`
  Nested module for stylrweb. Overtaken: the middleware moved into rweb as
  `middleware/stylus` in that doc's addendum, and go-styl is serr-only again.
