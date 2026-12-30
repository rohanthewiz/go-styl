package parser

import (
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/token"
)

// Postfix control flow: a one-line statement followed by its condition or
// loop.
//
//	color red if dark              if dark
//	                          →      color red
//	m(i) for i in 1..3             for i in 1..3
//	                          →      m(i)
//	width i if i > 1 for i in l    for i in l
//	                          →      if i > 1
//	                                   width i
//
// It is parsed into the same If and For nodes the block forms use, so the
// evaluator, the migration and the language server need nothing new.
//
// The modifiers are cut off the line's text before the statement is
// classified, not handled in the expression parser: they apply to the whole
// statement (a property, an assignment, a call, an @import), and the rest of
// the parser then sees the statement as if it stood alone. The statement is a
// prefix of the line, so its columns don't move.

// postfixMod is one trailing `if cond`, `unless cond` or `for v in list`.
type postfixMod struct {
	word string // "if", "unless" or "for"
	text string // what follows the word
}

// postfixAtRules are the leaf at-rules that can take a modifier. The others
// are copied to the CSS as written, whatever words they contain. (Stylus
// rejects one after @extend, so allowing it there changes no working sheet.)
var postfixAtRules = []string{"@import", "@require", "@charset", "@namespace", "@extend", "@extends"}

// splitPostfix cuts trailing modifiers off a childless line's text and returns
// the statement in front of them and the modifiers in source order. mods is
// nil when there are none (the common case, which costs a substring search).
//
// A word counts only outside strings and brackets, with a statement before it
// and something after it. `for` also needs its `in`. Two forms stay values:
//
//	prop: if(…)     nothing precedes the word, so it is CSS's if() function
//	prop if(…)      the same without the colon
func splitPostfix(text string) (head string, mods []postfixMod) {
	if !strings.Contains(text, " if") && !strings.Contains(text, " unless") && !strings.Contains(text, " for") {
		return text, nil
	}
	if text[0] == '@' {
		allowed := false
		for _, name := range postfixAtRules {
			allowed = allowed || wordPrefix(text, name)
		}
		if !allowed {
			return text, nil
		}
	}

	// Find the modifier words first, then cut the text between them.
	type hit struct{ start, end int }
	var hits []hit
	depth := 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '"', '\'':
			// Skip the string; an escaped quote doesn't end it.
			for i++; i < len(text) && text[i] != c; i++ {
				if text[i] == '\\' {
					i++
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ' ', '\t':
			if depth != 0 {
				continue
			}
			end := postfixWordAt(text, i+1)
			if end < 0 {
				continue
			}
			before := strings.TrimSpace(text[:i])
			if len(hits) == 0 {
				if before == "" || strings.HasSuffix(before, ":") {
					continue
				}
				if text[end] == '(' && isPlainWord(before) {
					continue
				}
			}
			hits = append(hits, hit{i + 1, end})
			i = end - 1
		}
	}
	if len(hits) == 0 {
		return text, nil
	}
	for k, h := range hits {
		stop := len(text)
		if k+1 < len(hits) {
			stop = hits[k+1].start
		}
		mods = append(mods, postfixMod{word: text[h.start:h.end], text: strings.TrimSpace(text[h.end:stop])})
	}
	return strings.TrimRight(text[:hits[0].start], " \t"), mods
}

// postfixWordAt returns the end of the modifier word starting at text[i], or
// -1. The word must be followed by its condition: a blank and more text, or an
// opening parenthesis.
func postfixWordAt(text string, i int) int {
	for _, word := range []string{"if", "unless", "for"} {
		if !strings.HasPrefix(text[i:], word) {
			continue
		}
		end := i + len(word)
		rest := strings.TrimSpace(text[min(end, len(text)):])
		if rest == "" || (text[end] != ' ' && text[end] != '\t' && (word == "for" || text[end] != '(')) {
			continue
		}
		if word == "for" && !strings.Contains(rest, " in ") {
			continue
		}
		return end
	}
	return -1
}

// isPlainWord reports whether s is a single name (a property or mixin).
func isPlainWord(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isIdentByte(s[i]) {
			return false
		}
	}
	return s != ""
}

// parsePostfix parses a line that carries modifiers. head and mods come from
// splitPostfix. Each modifier wraps everything to its left, so the last one is
// outermost, as in Stylus.
//
// One exception: on a single-line function (`f(x) = x if x > 1`) the modifiers
// belong to the body. The condition is about the parameters, which don't exist
// where the function is defined.
func parsePostfix(ln *line, head string, mods []postfixMod) (ast.Stmt, error) {
	bare := *ln
	bare.text = head
	stmt, err := parseLine(&bare)
	if err != nil {
		return nil, err
	}
	def, isDef := stmt.(*ast.FuncDef)
	body := []ast.Stmt{stmt}
	if isDef {
		body = def.Body
	}
	for _, m := range mods {
		if m.word == "for" {
			f, err := forHeader(m.text, ln)
			if err != nil {
				return nil, err
			}
			f.Body = body
			body = []ast.Stmt{f}
			continue
		}
		cond, err := condExpr(m.text, ln.srcLine)
		if err != nil {
			return nil, err
		}
		if m.word == "unless" {
			cond = &ast.Unary{Op: token.NOT, X: cond}
		}
		body = []ast.Stmt{&ast.If{
			Branches: []ast.CondBranch{{Cond: cond, Body: body}},
			Line:     ln.srcLine, Col: ln.srcCol,
		}}
	}
	if isDef {
		def.Body = body
		return def, nil
	}
	return body[0], nil
}
