package eval

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/css"
	"github.com/rohanthewiz/go-styl/internal/diag"
	"github.com/rohanthewiz/go-styl/internal/parser"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// interpolate resolves `{expr}` interpolation in a raw string (selector, property
// name, or string literal), substituting each group's evaluated CSS form. Strings
// without a `{` are returned unchanged. Nested braces are balanced; an unbalanced
// `{` is left verbatim.
func (ev *evaluator) interpolate(s string, scope *Scope) (string, error) {
	if !strings.Contains(s, "{") {
		return s, nil
	}
	return ev.interpolateWith(s, func(src string) (string, error) { return ev.evalString(src, scope) })
}

// interpolateName is interpolate for a property's name. A list gives its first
// item, as in Stylus, since a name can't hold blanks:
//
//	for side in (top 1px) (left 2px)
//	  {side}: side[1]
func (ev *evaluator) interpolateName(s string, scope *Scope) (string, error) {
	if !strings.Contains(s, "{") {
		return s, nil
	}
	return ev.interpolateWith(s, func(src string) (string, error) {
		v, err := ev.evalSource(src, scope)
		if err != nil {
			return "", err
		}
		return ev.interpText(value.First(v)), nil
	})
}

// interpolateWith replaces each `{…}` group in s with what eval makes of it.
//
// s is raw CSS text that can have quoted strings in it, and a value put into
// one can hold the quote around it or end in half of an escape. So a string is
// collected on its own and quoted again when it closes. For s = `[a='{d}']`:
//
//	d          result
//	x          [a='x']
//	it's       [a="it's"]
//	it's "x"   [a='it\'s "x"']
//
// Only the quotes in s itself open and close strings, not those in a value, so
// `[a={d}]` with d = "'x'" is `[a='x']`. A string without a group comes out as
// it was written, since QuoteText only changes text that needs it.
func (ev *evaluator) interpolateWith(s string, eval func(src string) (string, error)) (string, error) {
	runes := []rune(s)
	var out, str strings.Builder // the result, and the text of the open string
	cur := &out                  // where text goes: &str inside a string
	var quote rune               // the open string's quote, 0 outside one
	literal := false             // set after an unmatched `{`: no more groups
	size := 0                    // of the text put in, for the sandbox
	for i := 0; i < len(runes); i++ {
		switch c := runes[i]; {
		case c == '\\' && i+1 < len(runes):
			// An escaped quote neither opens nor closes a string, and an escaped
			// `{` opens no group, as in interpolateString. The backslash stays: in
			// CSS `.a-\{x\}` is how a class with braces in its name is written.
			// (Stylus drops it outside a string, and prints a broken selector.)
			cur.WriteRune(c)
			i++
			cur.WriteRune(runes[i])
		case quote == 0 && (c == '"' || c == '\''):
			quote, cur = c, &str
			str.Reset()
		case quote != 0 && c == quote:
			out.WriteString(value.QuoteText(str.String(), quote))
			quote, cur = 0, &out
		case c == '{' && !literal:
			end := matchBrace(runes, i)
			if end < 0 {
				// Unterminated: this and any later `{` is a plain character. The
				// scan goes on, since the open string still has to be closed.
				literal = true
				cur.WriteRune(c)
				continue
			}
			text, err := eval(string(runes[i+1 : end]))
			if err != nil {
				return "", err
			}
			size += len(text)
			if err := ev.checkText(size); err != nil {
				return "", err
			}
			cur.WriteString(text)
			i = end
		default:
			cur.WriteRune(c)
		}
	}
	if quote != 0 {
		// The string never closes, so it may be no string at all. Leave it.
		out.WriteRune(quote)
		out.WriteString(str.String())
	}
	return out.String(), ev.made(out.Len())
}

// interpolateString resolves `{expr}` inside a quoted string literal, a
// go-styl extension (Stylus keeps string contents literal). To keep the
// extension from changing strings that were never meant to be templates, a
// group is substituted only when it parses as an expression that references
// a variable in scope:
//
//	p = col
//	"x-{p}"     → "x-col"     (p is a variable)
//	"{nope}"    → "{nope}"    (no variable: literal, as in Stylus)
//	"{1 + 2}"   → "{1 + 2}"   (no variable: literal)
//	"\{p}"      → "\{p}"      (escaped: literal, as in Stylus)
//
// Anything left literal is copied byte for byte, backslash included, so the
// output matches Stylus's.
func (ev *evaluator) interpolateString(s string, scope *Scope) (string, error) {
	if !strings.Contains(s, "{") {
		return s, nil
	}
	runes := []rune(s)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		if c == '\\' && i+1 < len(runes) {
			// An escape (N-026 keeps these verbatim): copy it and the rune
			// after it, so `\{` never opens a group.
			b.WriteRune(c)
			b.WriteRune(runes[i+1])
			i++
			continue
		}
		if c != '{' {
			b.WriteRune(c)
			continue
		}
		end := matchBrace(runes, i)
		if end < 0 {
			b.WriteString(string(runes[i:])) // unterminated: keep literally
			break
		}
		src := strings.TrimSpace(string(runes[i+1 : end]))
		e, err := parser.ParseExpr(src, 0)
		if err != nil || !refsVariable(e, scope) {
			b.WriteString(string(runes[i : end+1]))
			i = end
			continue
		}
		out, err := ev.evalString(src, scope)
		if err != nil {
			return "", err
		}
		b.WriteString(out)
		if err := ev.checkText(b.Len()); err != nil {
			return "", err
		}
		i = end
	}
	return b.String(), ev.made(b.Len())
}

// evalString parses and evaluates a single expression from raw source, returning
// its CSS form. It is the bridge used to resolve interpolation contents.
func (ev *evaluator) evalString(src string, scope *Scope) (string, error) {
	v, err := ev.evalSource(src, scope)
	if err != nil {
		return "", err
	}
	return ev.interpText(v), nil
}

// evalSource parses and evaluates an expression from raw source.
func (ev *evaluator) evalSource(src string, scope *Scope) (value.Value, error) {
	e, err := parser.ParseExpr(strings.TrimSpace(src), 0)
	if err != nil {
		return nil, err
	}
	return ev.evalExpr(e, scope)
}

// interpText is what a value contributes to the text it is interpolated into.
func (ev *evaluator) interpText(v value.Value) string {
	// Interpolation asks for the value's text; a var(--name) reference would
	// be invalid in selectors and media queries, so custom properties resolve to
	// their compile-time value.
	v = ev.concrete(v)
	// A string contributes its raw text, without quotes, as in Stylus's
	// interpolate(): with s = "x", `.a-{s}` is `.a-x`, not `.a-"x"`.
	// (Stylus also drops units and keeps only a list's first item there;
	// go-styl keeps both, since its @media/calc interpolation needs units.)
	if s, ok := v.(*value.Str); ok {
		return s.Val
	}
	return v.CSS(ev.opts.Pretty)
}

// matchBrace returns the index of the '}' matching the '{' at open, or -1 if the
// group is unterminated.
func matchBrace(runes []rune, open int) int {
	depth := 0
	for i := open; i < len(runes); i++ {
		switch runes[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// wholeInterp reports whether name is exactly a single `{expr}` group spanning the
// whole string, returning the inner expression text.
func wholeInterp(name string) (string, bool) {
	runes := []rune(name)
	if len(runes) < 2 || runes[0] != '{' {
		return "", false
	}
	if matchBrace(runes, 0) == len(runes)-1 {
		return string(runes[1 : len(runes)-1]), true
	}
	return "", false
}

// evalImport handles `@import` and `@require`. A literal import is emitted
// verbatim; otherwise the referenced .styl file(s) are resolved, parsed, and
// executed inline in the current scope (so their variables and mixins are
// shared). A glob path expands to every matching file, imported in sorted
// order.
//
// @require (s.Once) follows Stylus: each resolved file is imported at most
// once per compile, and the check is made per file, so `@require '_styl/*'`
// after `@require '_styl/_vars'` skips just _vars. Only @require consults and
// records the set; a plain @import always re-imports, matching Stylus's
// requireHistory.
func (ev *evaluator) evalImport(s *ast.Import, ctx *execCtx) error {
	s, err := ev.importPath(s, ctx.scope)
	if err != nil {
		return err
	}
	if s.Literal {
		if s.Once && !ev.firstLiteral(s.Path, ctx.dir) {
			return nil
		}
		ev.wrote(len(s.Path))
		*ctx.sink = append(*ctx.sink, &css.RawNode{Text: importStmt(s.Path)})
		return nil
	}

	// A sandbox has no OS filesystem: .styl imports resolve only through
	// the host-provided Options.FS. Refuse before resolveImport, whose OS
	// branch would Stat/Glob the real disk and so leak file existence.
	if ev.opts.Sandbox != nil && ev.opts.FS == nil {
		return limitErr("@import %q: imports need Options.FS in a sandbox", s.Path)
	}
	files, err := resolveImport(ev.opts.FS, ctx.dir, s.Path, ev.searchPaths())
	if err != nil {
		return err
	}
	for _, abs := range files {
		if s.Once {
			if ev.required[abs] {
				continue
			}
			ev.required[abs] = true
		}
		if err := ev.checkImport(s.Path, abs); err != nil {
			return err
		}
		if err := ev.importFile(s.Path, abs, ctx); err != nil {
			return err
		}
	}
	return nil
}

// importPath evaluates the path of an @import that is written as an expression
// (`@import dir + '/two'`). What it comes to is read like a path in quotes.
func (ev *evaluator) importPath(s *ast.Import, scope *Scope) (*ast.Import, error) {
	if s.Expr == nil {
		return s, nil
	}
	out := *s
	call, isCall := s.Expr.(*ast.Call)
	if isCall {
		_, isCall = ev.callee(call.Name, scope)
	}
	// With no variable or function in it, `mixins/card` is a path, not a
	// division.
	if isCall || refsVariable(s.Expr, scope) || strings.ContainsAny(s.Path, `"'`) {
		v, err := ev.evalExpr(s.Expr, scope)
		if err != nil {
			return nil, err
		}
		switch t := value.Deref(value.First(v)).(type) {
		case *value.Str:
			out.Path = t.Val
		case *value.Ident:
			out.Path = t.Name
		default:
			return nil, fmt.Errorf("@import needs a path, got %s %s", v.TypeName(), v.CSS(true))
		}
	}
	out.Expr, out.Literal = nil, parser.IsLiteralImport(out.Path)
	if out.Literal && !strings.HasPrefix(strings.ToLower(out.Path), "url(") {
		out.Path = value.QuoteText(out.Path, '"')
	}
	return &out, nil
}

// firstLiteral reports whether this is the first @require of a CSS file. arg is
// the import's argument as written. Files are told apart by path, as seen from
// the directory of the sheet that names them.
func (ev *evaluator) firstLiteral(arg, dir string) bool {
	name := arg
	if end := strings.LastIndexAny(arg, `"'`); end > 0 && arg[0] == arg[end] {
		name = arg[1:end] + arg[end+1:]
		if !strings.Contains(name, "//") {
			if ev.opts.FS == nil {
				if abs, err := filepath.Abs(dir); err == nil {
					dir = abs // the entry sheet's may be relative
				}
			}
			name = path.Join(filepath.ToSlash(dir), name)
		}
	}
	// The NUL prefix keeps these keys apart from resolved file paths in the
	// same set.
	key := "\x00literal:" + name
	if ev.required[key] {
		return false
	}
	ev.required[key] = true
	return true
}

// searchPaths lists where an @import is looked for when the directory of its
// own file doesn't have it: as in Stylus, beside each of the files that led
// there, and then in the include paths. So a partial can name another one by
// its path from the entry sheet.
func (ev *evaluator) searchPaths() []string {
	if len(ev.importers) == 0 {
		return ev.opts.IncludePaths
	}
	paths := slices.Clone(ev.importers)
	slices.Reverse(paths)
	return append(paths, ev.opts.IncludePaths...)
}

// enterImport notes that a file in dir is importing another one, until the
// function it returns is called.
func (ev *evaluator) enterImport(dir string) (leave func()) {
	ev.importers = append(ev.importers, dir)
	return func() { ev.importers = ev.importers[:len(ev.importers)-1] }
}

// importFile parses one resolved import (abs) and executes it inline in ctx's
// scope. imp is the path as written, for error messages.
func (ev *evaluator) importFile(imp, abs string, ctx *execCtx) error {
	if ev.importing[abs] {
		return fmt.Errorf("import cycle detected at %q", abs)
	}
	ev.deps = append(ev.deps, abs)

	data, err := ev.readFile(abs)
	if err != nil {
		return fmt.Errorf("@import %q: %w", imp, err)
	}
	if err := ev.chargeSource(imp, len(data)); err != nil {
		return err
	}
	ev.noteSource(abs, data)
	sheet, err := parser.ParseForOutput(string(data), ev.opts.Pretty)
	if err != nil {
		return diag.SetFile(err, abs)
	}

	ev.importing[abs] = true
	defer delete(ev.importing, abs)
	defer ev.enterImport(ctx.dir)()

	importCtx := *ctx
	importCtx.dir = dirOf(ev.opts.FS, abs)
	importCtx.file = abs
	return ev.execBlock(sheet.Statements, &importCtx)
}

// importStmt renders a passthrough @import line. arg is what the source has
// after the keyword: `"a.css"`, `url(a.css) screen`.
func importStmt(arg string) string { return "@import " + arg + ";" }

// readFile reads a resolved import, from the configured fs.FS when set,
// otherwise from the OS filesystem.
func (ev *evaluator) readFile(name string) ([]byte, error) {
	if ev.opts.FS != nil {
		return fs.ReadFile(ev.opts.FS, name)
	}
	return os.ReadFile(name)
}

// dirOf returns the directory of a resolved import path, slash-separated in
// fs.FS mode and OS-separated otherwise.
func dirOf(fsys fs.FS, p string) string {
	if fsys != nil {
		return path.Dir(p)
	}
	return filepath.Dir(p)
}
