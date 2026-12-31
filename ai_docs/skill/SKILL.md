---
name: go-styl-stylus-compiler
description: >-
  go-styl is a pure-Go (zero-dependency, no Node.js, no cgo) compiler for the
  Stylus (.styl) CSS preprocessor. Use it to author .styl stylesheets and compile
  them to CSS from Go code or the CLI. This skill covers the Go API
  (Compile/CompileFile/CompileReader + Options), the styl CLI, and the full
  supported Stylus language: variables, unit arithmetic, nesting, mixins/functions,
  control flow, the built-in function library, interpolation, @extend/$placeholder,
  @import, at-rules (@media/@keyframes/@font-face), both the indentation and the
  CSS-like brace syntax, plus url()/calc()/!important. Reach for this whenever you
  need to write .styl, integrate the compiler, or debug its output/errors.
---

# go-styl — pure-Go Stylus compiler

`github.com/rohanthewiz/go-styl` parses Stylus source into an AST, evaluates it
(variables, arithmetic, built-ins, control flow — all at compile time with lexical
scoping), and renders CSS. Variables are **inlined**, matching Stylus semantics
(no `:root{--x}`/`var()` emission).

Pipeline: `.styl → parser (brace→indent normalize, line-tree + Pratt expr) → ast →
eval → css (node tree → render) → CSS`.

Runnable, feature-by-feature samples live in [`examples/`](../../examples/).

---

## 1. Using the compiler

### Go library

```go
import styl "github.com/rohanthewiz/go-styl"

css, err := styl.Compile(src, styl.Options{Pretty: true})
css, err := styl.CompileFile("styles.styl", styl.Options{Pretty: false})
css, err := styl.CompileReader(r, styl.Options{})        // r is an io.Reader
```

All three return `(string, error)`. Compile errors are **positioned** —
`app.styl:7:3: undefined mixin "foo"` (file falls back to `<input>`), with
"did you mean" hints for misspelled mixins — and are wrapped with
[serr](https://github.com/rohanthewiz/serr), carrying `file`/`line`/`col` as
structured attributes (`serr`-aware loggers extract them automatically).

**Build / BuildFile** return a `Result{CSS, Map, Deps}` where `Deps` lists every
file the build read (the input plus inlined `@import`s) — the hook for cache
invalidation. Set `Options.SourceMap` to also populate `Result.Map`.

**`fs.FS` sources** — set `Options.FS` (e.g. an `embed.FS`) and
`CompileFile`/`BuildFile`/`@import` all resolve inside it; a leading `/` on an
import path means the FS root.

**Source maps** (Source Map v3) — `CompileMap`/`CompileFileMap` return the CSS plus
a JSON map (selectors, declarations, and at-rule headers map back to the `.styl`,
column-accurate, including compressed output). The original source is embedded
(`sourcesContent`), so the map is self-contained.

```go
css, mapJSON, err := styl.CompileMap(src, styl.Options{Filename: "app.styl", OutFile: "app.css"})
css, mapJSON, err := styl.CompileFileMap("app.styl", styl.Options{OutFile: "app.css"})
```

`Options`:

| Field | Type | Meaning |
| --- | --- | --- |
| `Pretty` | `bool` | Expanded, human-readable output. `false` ⇒ compressed/minified. |
| `MergeDuplicates` | `bool` | Fold rules with identical declaration bodies into one comma selector group. **Non-standard** extra compression; off by default. |
| `IncludePaths` | `[]string` | Extra directories searched for `@import`. |
| `BaseDir` | `string` | Directory relative `@import` paths resolve against. Defaults to `Filename`'s directory. |
| `Filename` | `string` | Source path; used in errors and to derive `BaseDir`. `CompileFile` sets it automatically. |
| `FS` | `fs.FS` | Filesystem sources/`@import` resolve through (e.g. `embed.FS`) instead of the OS. |
| `SourceMap` | `bool` | Ask `Build`/`BuildFile` to also produce a source map. |
| `Globals` | `map[string]any` | Go values seeded as root-scope variables before the sheet runs. Strings parse as Stylus value expressions (`"#0af"`, `"10px"`, `"1px solid red"`, `"darken(#0af, 10%)"`); ints/floats ⇒ unitless numbers; bool ⇒ bool; nil ⇒ null. Sheet `=` overrides a global; sheet `?=` is a default the global overrides. **go-styl extension.** |
| `CustomProperties` | `[]string` | Root-level variables to expose as CSS custom properties: output gains a leading `:root{--name: value}` block (list order, undefined names skipped) and *direct references* compile to `var(--name)`. Compile-time computations (arithmetic, built-ins, comparisons, `{interp}`, media queries) use the concrete value, also of a variable inside a list or CSS function (`sum(l 2px)`, `'x' + foo(l)`); built-ins that only hand a value on (`push`, `first`, `slice` of a list, `values`, `define`, …) keep it live; value lists, `14px/lh` shorthands, pass-through CSS functions, and mixin bodies keep `var(--name)`. A listed variable that is a copy of another refers to it (`link = accent` gives `--link: var(--accent)`). In a variable's own new value (`l = l 2px`) its old value is written out, since a custom property can't refer to itself. **go-styl extension.** |

**Runtime theming** — the two combine for per-tenant/per-user CSS: sheet
declares `primary ?= #06c`, Go passes
`Options{Globals: map[string]any{"primary": tenant.Color}, CustomProperties: []string{"primary"}}`;
output starts `:root{--primary:…}` and refs are `var(--primary)`, so the
browser can re-theme (dark mode) without recompiling.

**Typed constants (`styl gen`)** — `styl.Extract(src, opts)` /
`styl.ExtractFile(path, opts)` return a `Manifest{Classes, IDs, Keyframes,
Vars, Source}`: every class/ID/`@keyframes` name in the rendered CSS (sorted,
deduped; attribute strings and output-less rules excluded) plus root-scope
variables with final values (Globals and `@import` honored).
`Manifest.GoSource(pkg)` renders a gofmt'd Go constants file — classes bare
(`Card = "card"`), IDs/keyframes/vars suffixed `ID`/`Anim`/`Var`; names
title-case on non-alphanumerics (`card__title--big` → `CardTitleBig`);
colliding constants are an error naming both sources. **go-styl extension.**

**Scoped components** — `styl.Component(src, opts)` / `ComponentFile` return
`*Scoped{CSS, Names, Manifest}`: every class and `@keyframes` name (plus
`animation`/`animation-name` refs to local keyframes) renamed `name_<hash>`,
hash = 8 base32 chars of SHA-256(src) — independent of Options, so Globals
never change names. IDs/type/attribute selectors stay global; `:global(.x)`
opts out (wrapper removed; nested use needs `& :global(.x)`).
`Scoped.Class("card", "u-flex")` joins scoped names, passing unknowns through.
`Manifest.Scoped` (local→scoped) makes `GoSource` emit `Card = "card_<hash>"
// card`. CLI: `styl gen -scoped [-css out.css]`. **go-styl extension.**

### CLI (`cmd/styl`)

```shell
go run ./cmd/styl input.styl              # pretty CSS to stdout
go run ./cmd/styl -compress input.styl    # minified
go run ./cmd/styl -merge input.styl       # merge duplicate rule bodies
go run ./cmd/styl -o out.css input.styl   # write to a file
go run ./cmd/styl -o out.css -sourcemap input.styl  # also writes out.css.map
go run ./cmd/styl -D primary=#0af -cssvar primary input.styl  # theming (repeatable)
go run ./cmd/styl -I vendor -o build/css a.styl b.styl        # import dirs; several inputs
cat input.styl | go run ./cmd/styl -compress                  # stdin (or -)
go run ./cmd/styl gen -pkg css -o css_gen.go input.styl       # typed Go constants
go run ./cmd/styl gen -scoped -css out.css input.styl         # scoped component
go run ./cmd/styl migrate -o out.css input.styl               # Stylus → modern nested CSS
go run ./cmd/styl fmt -w input.styl                           # format in place (-l lists unformatted)
```

`-sourcemap` requires `-o`; it writes `<out>.map` and appends a
`/*# sourceMappingURL=… */` comment to the CSS. `-D name=value` defines a
global (value is a Stylus expression); `-cssvar name` exposes a variable as a
CSS custom property. `styl gen` emits a Go constants file instead of CSS
(flags: `-o`, `-pkg` default `css`, `-I`, `-D`) — wire it with
`//go:generate go run github.com/rohanthewiz/go-styl/cmd/styl gen -pkg css -o css_gen.go app.styl`.

`styl migrate` (library: `styl.Migrate`/`MigrateFile` →
`MigrateResult{CSS, Notes, Deps}`) converts a sheet to modern CSS for
leaving Stylus. Nesting stays native CSS nesting, and a bare `:hover`
becomes `&:hover`. Root variables become `:root` custom properties
(`var(--x)`), and arithmetic becomes `calc()` when the units allow it.
Mixins, loops, `if`, `@extend` and `.styl` imports are resolved in place.
Each such spot, and each value computed from a variable ("frozen"), gets
a `/* styl-migrate: … */` note. `&__elem` concatenation and rules under a
pseudo-element can't nest, so they are written out in full after the
enclosing block. Flags: `-o`, `-no-notes`, `-no-vars`, `-q`, `-D`.
**go-styl extension.**

`styl fmt` (library: `styl.Format`) is a whitespace-only formatter: two-space
indentation by depth, single spaces inside lines, one blank line at most,
comments kept. It refuses any result that doesn't parse to the same AST
(`styl.ErrFormatUnsafe`), and a file that doesn't parse gets its parse error.
`cmd/styl-lsp` is an LSP server over stdio. It gives diagnostics, completion,
hover with computed values, go-to-definition across imports, symbols, color
swatches and formatting. **go-styl extension.**

### Serving over HTTP

Two adapters compile `.styl` on request and cache (invalidated when the source
or any `@import` changes), with ETag/304 support and optional dev source maps
(`SourceMaps: true` serves `<name>.css.map` and appends `sourceMappingURL`).
Compile errors → `500` with the positioned message; unknown paths → `404`.

```go
// net/http:  GET /css/app.css  compiles  ./styles/app.styl
mux.Handle("/css/", http.StripPrefix("/css/",
    stylhttp.New(stylserve.Options{Dir: "./styles", SourceMaps: true})))

// rweb: adapter ships with rweb (github.com/rohanthewiz/rweb/middleware/stylus)
s.Get("/css/*path", stylus.Handler(stylserve.Options{Dir: "./styles"}))

// Embedded sources (imports resolve inside the FS)
//go:embed styles/*.styl
// var styles embed.FS
sub, _ := fs.Sub(styles, "styles")
s.Get("/css/*path", stylus.Handler(stylserve.Options{FS: sub}))
```

`stylserve.Options`: `Dir` **or** `FS` (source root), `IncludePaths`, `Pretty`
(default compressed), `MergeDuplicates`, `SourceMaps`, `Globals`,
`CustomProperties` (theming; fixed per engine so the cache stays valid — run
one engine per theme for per-tenant CSS).

### WASM playground (`playground/`)

The compiler builds for `js/wasm`; `playground/` is a browser playground with
a live two-pane editor, the bundled examples (imports resolve against the
embedded `examples.FS`), positioned errors, and source-map output.

```shell
./playground/build.sh        # playground/styl.wasm + wasm_exec.js
go run ./playground/serve    # http://localhost:8080
```

In the page, `goStyl.compile(src, {pretty, mergeDuplicates, sourcemap})`
returns `{css, map?, ms}` or `{error, file, line, col, msg, ms}`;
`goStyl.examples()` lists the bundled examples. Deployed to GitHub Pages by
`.github/workflows/pages.yml` on push to main.

---

## 2. Two syntaxes

go-styl accepts **both** the indentation syntax and the CSS-like brace/semicolon
syntax, and auto-detects which is in use (brace mode is triggered by a real
`{ … }` block — interpolation braces alone do not trigger it). A file may mix them:
inside braces the braces give the structure, outside them the indentation.

```stylus
// indentation
.btn
  color: white
  &:hover
    color: #eee
```

```stylus
// braces + semicolons (equivalent)
.btn {
  color: white;
  &:hover { color: #eee; }
}
```

The `:` after a property and trailing `;` are always optional in indentation mode.

---

## 3. Variables and assignment

A name may contain `$` (`$size = 10px`); `$size` and `size` are different
variables. As a selector, `$name` is a placeholder (section 10).

```stylus
base = 16px
font = "Helvetica Neue", Arial, sans-serif
base ?= 12px      // ?= assigns only if `base` is not already defined (no-op here)

body
  font-size base
  font-family font
```

`+= -= *= /= %=` combine and assign (`total += n`), also on object keys. Like `=`
they bind in the current scope, so inside a rule or function an outer variable
keeps its value.

`@name` in a value reads a **property**: the one set above in the same rule, or in
the nearest enclosing rule (its last one, even further down). It is null when there
is none, so `z-index 1 unless @z-index` sets a default.

```stylus
.box
  width 200px
  margin-left -(@width / 2)    // -100px
```

Lexical scoping: a ruleset/mixin/function body sees its enclosing scope and may
shadow names locally.

---

## 4. Arithmetic, units, lists

Unit-aware `+ - * ** / %` and comparisons (`== != < > <= >=`), `&&`, `||`, `!`.
`**` shares the multiplicative precedence level and associates left
(`2 * 3 ** 2` is 36).

```stylus
w = 10px
x = w * 2 + 4px      // 24px   (result unit comes from the left operand)
y = (100% / 3)        // 33.333…%
z = 2 ** 10           // 1024
```

**Ternary**: `cond ? a : b`. Each branch is a whole space list
(`margin wide ? 1px 2px : 0 auto`), so parenthesize it to continue the value:
`margin (wide ? 1px : 0) auto`.

**`/` in property values is literal CSS** (`font 14px/1.5` stays `14px/1.5`,
operands still evaluate) — parenthesize to divide: `margin (h / 2) w`.
Assignments, conditions, and call arguments always divide.

Related units convert (`1s + 500ms` is `1.5s`, `1cm > 5mm`); a percentage added to
or subtracted from another unit takes that part of it (`10px + 50%` is `15px`).
A string counts as the number it starts with (`5 + '3px'` is 8, `n + '%'` makes a
percentage). Strings and words compare alphabetically. As an `if` condition a list
is judged by its first item.

Colors do channel-wise arithmetic with colors and numbers; `%` changes the
lightness and `deg` the hue (`#369 + 10%`):

```stylus
color #111 + #222     // #333 (clamped at #fff)
color #333 + 10       // #3d3d3d (number applies to each channel)
```

**Whitespace-sensitive `-`/`+`** (important): a sign with a space before and none
after starts a **new list item**; a space on both sides (or none) is a binary op.

```stylus
margin 10px -5px      // a two-item list: "10px -5px"
width  10px - 5px     // subtraction:    "5px"
width  10px-5px       // subtraction:    "5px"
top    -5px           // negative value
```

Lists are space- or comma-separated; `()` is an empty one, and `l[1] = 5px` sets
an item:

```stylus
padding 1px 2px 3px 4px        // space list
transition color 0.2s, transform 0.3s   // comma list of space lists
```

---

## 5. Nesting and selectors

```stylus
nav
  a
    color #ddd
    &:hover        // & = parent: "nav a:hover"
      color white
    &.active       // "nav a.active"
      font-weight bold
  > .brand         // child combinator: "nav > .brand"
    font-size 20px

h1, h2, h3         // comma groups distribute over nesting
  small
    font-weight normal
```

Other levels can be named too: `../ .x` (one level up), `~/ .x` (the outermost),
`/ .x` (the root), `^[0]` (level 0, `^[-1]` from the inside) and `^[1..2]`.

`&` attaches directly; `:`-leading and `> + ~` combinators are handled. Selector
comma-splitting respects `()`, `[]`, and strings, so `a[href$="a,b"]` and
`:not(.x, .y)` stay intact.

---

## 6. Interpolation `{expr}`

Substitutes an evaluated value into **selectors, property names, strings, and
identifiers**.

```stylus
prefix = icon
side = left
weight = bold

.{prefix}-home          // selector  -> .icon-home
  margin-{side} 8px      // property  -> margin-left
  content "id-{prefix}"  // string    -> "id-icon"
  font Arial-{weight}    // ident     -> Arial-bold
  z-index {prefix}       // lone {expr} yields the value itself
```

A lone `{x}` yields `x`'s value; a mixed form like `a-{x}` yields a substituted
identifier. **In brace syntax, a stand-alone `{expr}` in value position is not
supported** — write the bare variable (`width x`, not `width {x}`). In a selector
it is: `{a} {b} {`.

---

## 7. Control flow

```stylus
if theme == dark
  background #111
else if theme == light
  background white
else
  background gray

unless theme == light    // negation of if
  border-color #333

for i in 1 2 3 4         // for val in list
  .col-{i}
    width (100% / 4) * i

for shade, idx in #eee #ccc #999   // for val, index in list
  .swatch-{idx}
    background shade

for n in 1..3            // ranges: 1..3 inclusive, 0...3 excludes the bound
  .w-{n}                 // (descending like 3..1 also works)
    width unit(n * 10, '%')
```

`if`, `unless` and `for` can also follow a one-line statement (a declaration,
assignment, call, `return`, `@import`, `@extend`). The last one is outermost:

```stylus
.a
  color red if dark
  margin 0 unless compact
  m(n) if n > 1 for n in 1..3
```

---

## 8. Functions and mixins

They share definition syntax; the **call site** decides behavior. A callee used in
a value position is a **function** (returns a value); used as a statement it is a
**mixin** (emits declarations/rules into the caller).

```stylus
double(n) = n * 2                 // single-line function

golden(n)                          // block function
  return n * 1.618

triple(n)                          // implicit return: the body's last
  n * 3                            // expression (or assignment) is the value

size(w, h = w)                     // mixin; `h` defaults to `w`
  width w
  height h

clearfix()                         // mixin emitting a nested rule
  &::after
    content ""
    clear both

stack(props...)                    // rest param collects remaining args as a list
  transition props

.box
  size(40px)                       // width:40px; height:40px
  font-size double(8px)            // 16px (function in a value)
  clearfix()                       // emits .box::after
  stack(color 0.2s, transform 0.3s)

.banner
  +size(100%, 200px)               // mixins may also be invoked with a leading +

.card
  size 40px 20px                   // transparent call: `name args` invokes a
                                   // mixin in scope (list items become args)
```

Parameters support defaults (`h = w`) and a single trailing rest param (`props...`).
A parameter without a default must get an argument, or compilation stops;
`h = null` makes it optional.
Every body also has `arguments`: all values passed, plus the defaults that filled
in. Both print with spaces after `m(1px, 2px)`, and with commas after
`m 1px, 2px` or when every argument has several parts (`stack(color 0.2s, …)`).
A body can also ask where it runs: `mixin` (`'root'`, `'block'`, or false in a
function called for its value), `called-from` (the callers, nearest first) and
`current-property` (the name and value of the property being computed).

Arguments can be passed by name, to built-ins too: `size(h: 2px, w: 1px)`,
`rgba(alpha: 0.5, #fff)`. A name that is no parameter is an error.

Functions are values: pass one by name (`apply(add, 1, 2)`), keep it in a variable
(`sum = add`), or write it in place, in braces or as an indented body:

```stylus
mul = @(a, b) { a * b }
half = @(n)
  n / 2
```

**Blocks**: `+m(args)` passes the indented body below it, which `m` emits with
`{block}` (`if block` tells whether there is one). A block can also be a value,
emitted with `{name}`:

```stylus
card = @block {
  padding: 1px
  em { top: 0 }
}
plain =                 // the same with an indented body
  margin 0

.a
  {card}
  {plain}
```

An object works in a slot too: `{o}` with
`o = {width: 1px, '&:hover': {color: red}}`.

Inside a mixin's body its own name is a plain property, so the classic
vendor-prefix pattern (`border-radius(n)` emitting `border-radius n`) works.

---

## 9. Built-in function library

Unknown functions pass through as literal CSS (`translateX(10px)`,
`format("woff2")`). CSS named colors (`blue`, `rebeccapurple`, …) are accepted
wherever a color is expected.

**Color**
| Signature | Notes |
| --- | --- |
| `rgb(r, g, b)` / `rgba(r, g, b, a)` | also `rgba(color, a)` to set alpha on a color |
| `hsl(h, s, l)` / `hsla(h, s, l, a)` | |
| `red(c)` `green(c)` `blue(c)` `alpha(c)` | channel getters; with a second argument, setters |
| `hue(c)` `saturation(c)` `lightness(c)` | HSL components, likewise |
| `adjust(c, 'hue', amt)` | change one HSL component |
| `lighten(c, amt%)` `darken(c, amt%)` | |
| `saturate(c, amt%)` `desaturate(c, amt%)` | |
| `mix(c1, c2)` / `mix(c1, c2, weight%)` | weight = amount of `c1` |
| `tint(c, amt%)` `shade(c, amt%)` | mix toward white / black |
| `complement(c)` `invert(c)` | |

**Math** — `abs ceil floor round sqrt sin cos tan` take one number;
`min(a, b, …)` `max(a, b, …)`; `pow(base, exp)`; `percentage(n)` (`0.25 → 25%`).
`min`, `max` and `clamp` stay in the CSS when the units can't be compared, sums
included: `min(100% - gutter, 500px)`, `clamp(1rem, 2vw + 1rem, 3rem)`. No
`unquote()` needed.
`ceil`, `floor` and `round` take an optional precision (`round(1.567, 2)`);
`operate('+', a, b)` applies an operator by name; `PI` is a constant.

**List** — `length(list)`; `push(list, v…)` (alias `append`);
`unshift(list, v…)` (alias `prepend`; one at a time, so `unshift(n, 2, 1)` puts 1
first); `pop(list)` `shift(list)`;
`index(list, v)`; `first(list)` `last(list)`; `join(sep, list)`. Given a
variable, `push`/`unshift`/`pop`/`shift` also rebind it (`push(l, 4)` alone
extends `l`, `push(o.k, 4)` the list in an object); `push` returns the new list, so `l = push(l, 4)` works too.
`slice(v, start[, end])` cuts a list or a string.

**Objects** — `o = { a: 1, 'b-c': 2px 3px }` (or one pair per line inside
`o = {` … `}`); read with `o.a` / `o[key]` (missing ⇒ null); assign with
`o.a = x` / `o[key] = x` / `o.a.b ?= x`; `'a' in o`; `for key, val in o`;
`length(o)` `keys(o)` (quoted strings) `values(o)` `clone(o)`;
`merge(dest, src…, [deep])` (alias `extend`, changes dest); `remove(o, key)`;
`contrast(fg, [bg])` ⇒ `{ratio, error, min, max}`;
`json(path, { hash: true })` ⇒ object, or `json(path)` ⇒ one variable per leaf
(`a-b-c`). Objects are shared by reference. An object can't be a property
value (read a key). An inline literal right after a property name
(`w {a: 1}.a`) reads as a block; write `w ({a: 1}).a`.

**Context** — `selector()` (current selector, `'&'` at root; args nest:
`selector('&:hover')`), `selectors()` (one string per nesting level),
`selector-exists('.a .b')` (rules compiled so far), `current-media()`,
`define(name, v, [global])`, `lookup(name)`, `add-property(name, v)` (into
the enclosing rule, also from a function used in a value), `warn(msg)`
(`Options.Warn`, else stderr), `+prefix-classes('ui-')` with an indented
block of rules, `+cache(key)` in a mixin (writes its block once per key, then
`@extend`s it). `use()` is unsupported (JS plugins).

**String** — `unquote(s)` `quote(s)`; `s(fmt, args…)` (sprintf-style);
`uppercase(s)` `lowercase(s)`; `substr(s, start[, len])`;
`replace(find, repl, s)`; `split(delim, s)` ⇒ a space list.
These and `slice` give what `s` was: of a string a string, of a bare word a word
(`type(substr(abc, 1))` ⇒ `'ident'`). A word made this way joins anything
(`substr(abc, 1) + 10px` ⇒ `bc10px`), is a color when it spells one
(`substr(xred, 1) == red`, not `== 'red'`), has `length()` 1, is false when empty,
and is no number until `convert(substr(x10px, 1))`.
Strings from `join` `split` `typeof` `unit(n)` print in single quotes
(`join('-', a b)` ⇒ `'a-b'`; `split('-', a-b)`, of a bare word, ⇒ `a b`). For
plain CSS use `unquote()`: `transition-property unquote(join(', ', props))`.
Comparisons and `{…}` interpolation ignore the quotes.
A string whose text has its own quote prints with the other one (`"it's" + "x"`
⇒ `"it'sx"`), or escaped when the text has both. A lone backslash at the end, from
cutting an escape, prints doubled (`substr('ab\2022', 0, 3)` ⇒ `'ab\\'`). Both
hold for `{…}` between quotes in a selector or an at-rule too: `[a='{s}']` with
`s = "it's"` ⇒ `[a="it's"]`.

**Files** — `image-size('a.png')` ⇒ `w h` in px (`image-size(p, true)` ⇒ `0 0` when
missing); `embedurl('a.svg'[, 'utf8'])` ⇒ a data URL, for files up to 30 KB.

**Type** — `typeof(v)` (alias `type`) →
`unit|rgba|hsla|string|ident|boolean|function|object|null`, of a list its first
item's (`c is a 'color'` tests for any color); `convert('10px')` ⇒ the value a
string spells;
`unit(n)` getter / `unit(n, u)` setter, or `(n)px`; `match(pattern, s[, flags])`
(regex) ⇒ the match and its groups as a list of strings, every match with the flag
`g`, or null;
`light(c)` `dark(c)`.

---

## 10. `@extend` and `$placeholder`

`@extend` grafts the current rule's selectors onto every rule matching the target.
A `$placeholder` rule is **only emitted when extended**.

```stylus
$card                 // never emitted on its own
  border 1px solid #ddd
  padding 16px

.message
  padding 12px

.note
  @extend $card       // -> .note gets the $card body
.warning
  @extend .message    // -> ".message, .warning { padding: 12px }"
.error
  @extends .message   // @extends is an accepted alias
.fatal
  @extend .error, .icon !optional   // several targets; !optional may be missing
```

Chains work (`.fatal` gets `.message`'s rules through `.error`), and rules nested
in the target follow (`@extend form` also extends `form button`). It reaches the
rules above the `@extend`, or the ones below if there are none above. A target no
rule has is an error unless marked `!optional`.

---

## 11. `@import`

```stylus
@import "reset.css"        // .css / url() / absolute URL -> passthrough, hoisted to top
@import "partials/theme"   // .styl -> inlined, sharing its variables and mixins
@import dir + "/theme"     // an expression (or a lone variable) gives the path
@import "partials/**/*"    // every .styl below partials, sorted by path
@import "a.css" layer(x)   // conditions on a .css import are kept
```

Inlined imports execute in the current scope (so their `=` vars and mixin defs
become available afterward). Resolution searches the importing file's directory,
those of the files that led to it, then `IncludePaths`, trying the path as given,
`+ ".styl"`, `…/index.styl`, `card/card.styl` and `node_modules/…`. Import cycles are
detected and reported.

---

## 12. At-rules

```stylus
@charset "utf-8"                 // leaf at-rules pass through verbatim

@media (min-width: bp * 2)       // values in the query are evaluated
  .container
    width 720px

.card                            // a nested @media bubbles the enclosing selector
  color black
  @media print
    color gray                   // -> @media print { .card { color: gray } }

@font-face                       // declaration block
  font-family "Inter"
  src url("/f.woff2") format("woff2")

@keyframes spin                  // frames emitted as-is (no & combining)
  from
    transform rotate(0deg)
  to
    transform rotate(360deg)
```

- `@media` / `@supports` wrap nested rules and **bubble** the enclosing selector
  when nested inside a rule.
- Expressions inside the parenthesised query are evaluated
  (`@media (min-width: bp * 2)`, `(lo <= width < hi)`), and a variable can hold a
  whole query (`mq = "screen and (min-width: 1px)"`, `@media mq`).
- An `@media` nested in another prints after it with both conditions joined
  (`@media screen and (color)`), or not at all when no medium matches both.
- `@keyframes` (and vendor-prefixed `@-webkit-keyframes`) emit frames literally.
- `@font-face`, `@page`, `@property`, `@counter-style` and unknown at-rules outside
  a selector hold declarations of their own, and nested at-rules (`@top-left` in
  `@page`). `@layer x {}` is kept though it is empty.
- An at-rule without a block stays in its rule (`@apply btn`).

---

## 13. `url()`, `calc()`, `!important`

```stylus
a
  background url(/img/bg.png) no-repeat   // url(...) captured literally (slashes ok)
  width calc(100% - 20px)                 // calc(...) operators preserved
  height calc(100% - {gutter})            // {interpolation} inside calc resolves
  color red !important                    // -> color: red !important;
```

Inside `url(...)` and `calc(...)` bare variables are **not** evaluated — use
`{interpolation}` to inject a Stylus value. In `min()`, `max()` and `clamp()` they
are: `min(100% - gutter, 500px)`.

---

## 14. Gotchas / limitations

- Source maps map at selector / declaration / at-rule granularity (not yet inside
  individual values).
- Variables inside `calc()` need `{interpolation}`.
- Brace syntax: a stand-alone `{expr}` value isn't supported — use the bare
  variable.
- `MergeDuplicates` is non-standard extra compression (off by default).
- Both syntaxes may be mixed in one file: inside braces the braces give the
  structure, outside them the indentation. One style per file reads better.
- Not supported: `use()` and the JavaScript-API settings (`include css`, `prefix`,
  `hoist atrules`), `p()`, `trace()`, vendor-prefixed copies of `@keyframes`.
- `/* … */` comments are kept in pretty output, `/*! … */` in compressed output
  too; `//` comments are never written.
- Compressed output strips the final `;`, leading zeros (`0.5 → .5`), and uses
  `#rgb` shorthand where possible.

---

## 15. Recipes

**Compress at build time:**
```go
css, err := styl.CompileFile("src/app.styl", styl.Options{Pretty: false})
if err != nil { log.Fatal(err) }
os.WriteFile("dist/app.css", []byte(css), 0o644)
```

**Compile a string with imports resolved against a directory:**
```go
css, err := styl.Compile(src, styl.Options{
    BaseDir:      "assets/styl",
    IncludePaths: []string{"node_modules"},
})
```

**Generate utility classes:**
```stylus
for i in 0 1 2 3 4
  .m-{i}
    margin i * 4px
```

When in doubt about a feature's exact output, write a minimal snippet to a
`.styl` file and run `go run ./cmd/styl -compress that.styl` (the CLI takes a file
path, not stdin), or compile one of the [`examples/`](../../examples/) files.
