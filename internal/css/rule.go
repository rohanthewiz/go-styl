// Package css is the output backend of the compiler. It holds the resolved CSS
// rule tree (selectors already flattened by the evaluator) and renders it to a
// CSS string, optionally merging duplicate rule bodies for extra compression.
package css

import "strings"

// Node is anything that can render itself into the output stream. hasOutput
// reports whether it would emit anything (used to skip empty rules/at-rules and to
// place blank-line separators).
type Node interface {
	Render(p *Printer)
	hasOutput() bool
}

// Statement is a single resolved CSS declaration, e.g. {Property:"color", Value:"#000"}.
//
// Pos maps the property and ValuePos the value: a source map gets a segment at
// each, so a tool asking about a position inside the rendered value lands on the
// value expression (`base * 2`), not on the property name. ValuePos is zero for
// statements with no source expression (add-property(), custom properties).
//
// A comment inside a rule is a Statement with only Comment set, so it keeps its
// place among the declarations. So does an at-rule without a block
// (`@apply btn`), with only Raw and Pos set.
type Statement struct {
	Comment   *Comment
	Raw       string
	Property  string
	Value     string
	Important bool
	Pos       Pos
	ValuePos  Pos
}

// Rule is a resolved CSS rule: a fully-qualified selector plus its declarations.
// Duplicates holds other rules that share an identical declaration body; they are
// rendered as a comma-separated selector group (see dedupe.go).
//
// Selectors carries the rule's selectors as a slice (the same data as Selector,
// pre-join) so @extend can match against individual selectors. Placeholder marks
// a `$name` rule whose own selector is never emitted — only the Extenders grafted
// onto it via @extend. Extenders are selectors added by @extend.
//
// A rule also stands for the declarations written directly in an at-rule:
//
//	@page { margin: 1cm }              a rule with the selector "@page"
//	@page { margin: 1cm; @footnote … } an AtRule, whose first node is a Bare
//	                                   rule with the declarations
//
// Bare rules print without a selector or braces, and only occur in an AtRule.
type Rule struct {
	Selector    string
	Selectors   []string
	Statements  []*Statement
	Duplicates  []*Rule
	Placeholder bool
	Bare        bool
	Extenders   []string
	Pos         Pos
}

// Comment is a comment kept from the source, between rules or in one.
type Comment struct {
	Text string // delimiters included
	// Gap means a blank line set it apart from the rule that follows;
	// otherwise it is printed right above that rule.
	Gap bool
	// Trailing means it stood on the line of the next declaration, and is
	// printed at the end of that line.
	Trailing bool
	// License marks a `/*! … */`, which every kind of output keeps.
	License bool
}

func (c *Comment) hasOutput() bool { return true }

// Render writes the comment on its own line.
func (c *Comment) Render(p *Printer) {
	p.tabs(p.depth)
	p.comment(c.Text, p.depth)
	p.write("\n") // in compressed output too, as in Stylus
}

// RawNode is a verbatim line emitted as-is, used for passthrough at-rules such as
// `@import "foo.css";`.
type RawNode struct {
	Text string
}

func (r *RawNode) hasOutput() bool { return strings.TrimSpace(r.Text) != "" }

// Render writes the raw text followed by a newline in pretty mode.
func (r *RawNode) Render(p *Printer) {
	p.write(r.Text)
	if p.pretty {
		p.write("\n")
	}
}

// renderSelectors returns the comma-joined selector group for a rule, accounting
// for placeholders (own selector suppressed) and @extend additions. It returns ""
// when nothing should render (an unextended placeholder).
func (rule *Rule) renderSelectors(pretty bool) string {
	sels := make([]string, 0, 1+len(rule.Duplicates)+len(rule.Extenders))
	if !rule.Placeholder {
		sels = append(sels, rule.Selector)
	}
	for _, dup := range rule.Duplicates {
		sels = append(sels, dup.Selector)
	}
	sels = append(sels, rule.Extenders...)
	if len(sels) == 0 {
		return ""
	}
	sep := ","
	if pretty {
		sep = ", "
	}
	return strings.Join(sels, sep)
}

// AtRule is a block at-rule such as @media, @supports, or @keyframes whose body is
// a set of nested nodes (e.g. "@media (min-width: 900px) { ... }").
type AtRule struct {
	Header string // e.g. "@media all and (min-width: 900px)"
	Nodes  []Node // nested rules (and possibly nested at-rules)
	Pos    Pos
	// KeepEmpty prints the at-rule even when its body has no output
	// (`@layer base {}` sets the order of the layers).
	KeepEmpty bool
}

// Stylesheet is the top-level ordered collection of output nodes.
type Stylesheet struct {
	Nodes []Node
}

// Render renders the whole stylesheet, trimming a trailing blank line in pretty mode.
func (s *Stylesheet) Render(pretty bool) string {
	return RenderSheet(s.Nodes, pretty, nil)
}

// hasOutput reports whether the rule emits anything (it is skipped when it has no
// declarations or is an unextended placeholder).
func (rule *Rule) hasOutput() bool {
	return rule.hasDeclarations() && (rule.Bare || rule.renderSelectors(false) != "")
}

func (rule *Rule) hasDeclarations() bool { return declares(rule.Statements) }

// declares reports whether any of the statements is a declaration rather than a
// comment.
func declares(stmts []*Statement) bool {
	for _, st := range stmts {
		if st.Comment == nil {
			return true
		}
	}
	return false
}

// Render renders a single CSS rule at the printer's current depth.
func (rule *Rule) Render(p *Printer) {
	if !rule.hasOutput() {
		return
	}
	if rule.Bare {
		if rule.renderStatements(p, p.depth) {
			p.write(";") // the at-rule's nested rules follow
		}
		return
	}

	p.tabs(p.depth)
	p.mark(rule.Pos)
	p.write(rule.renderSelectors(p.pretty))
	if p.pretty {
		p.write(" ")
	}
	p.write("{")
	if p.pretty {
		p.write("\n")
	}
	rule.renderStatements(p, p.depth+1)
	p.tabs(p.depth)
	p.write("}")
	if p.pretty {
		p.write("\n")
	}
}

// renderStatements renders the rule's declarations and comments, indented by
// depth in pretty mode. open reports whether the last declaration still needs a
// semicolon if anything follows it, which only happens in compressed mode.
func (rule *Rule) renderStatements(p *Printer, depth int) (open bool) {
	var trailing []string // pretty: comments for the end of the next line
	for i, st := range rule.Statements {
		if c := st.Comment; c != nil {
			if p.pretty && c.Trailing {
				trailing = append(trailing, c.Text)
				continue
			}
			if open && declares(rule.Statements[i:]) {
				p.write(";") // ends the declaration above, not the comment
				open = false
			}
			p.tabs(depth)
			p.comment(c.Text, depth)
			if p.pretty {
				p.write("\n")
			}
			continue
		}
		if open {
			p.write(";")
		}
		p.tabs(depth)
		p.mark(st.Pos)
		if st.Raw != "" {
			p.write(st.Raw)
		} else {
			st.render(p)
		}
		if p.pretty {
			p.write(";")
			for _, c := range trailing {
				p.write(" " + c)
			}
			trailing = trailing[:0]
			p.write("\n")
		} else {
			// Written before the next declaration, so the last one has none.
			open = true
		}
	}

	for _, c := range trailing { // the line it was on printed nothing
		p.tabs(depth)
		p.write(c + "\n")
	}
	return open
}

// render writes a declaration, without its semicolon.
func (st *Statement) render(p *Printer) {
	p.write(st.Property)
	p.write(":")
	if p.pretty {
		p.write(" ")
	}
	// The value segment runs to the next segment, so a trailing
	// `!important` and `;` share it.
	p.mark(st.ValuePos)
	p.write(st.Value)
	if st.Important {
		if p.pretty {
			p.write(" !important")
		} else {
			p.write("!important")
		}
	}
}

// hasOutput reports whether any nested node would render output. Comments alone
// don't make an at-rule worth printing.
func (a *AtRule) hasOutput() bool {
	return a.KeepEmpty || a.bodyHasOutput()
}

func (a *AtRule) bodyHasOutput() bool {
	for _, n := range a.Nodes {
		if _, isComment := n.(*Comment); !isComment && n.hasOutput() {
			return true
		}
	}
	return false
}

// Render renders a block at-rule and its nested nodes (indented one level deeper).
// An at-rule whose body produces no output is skipped entirely.
func (a *AtRule) Render(p *Printer) {
	if !a.hasOutput() {
		return
	}

	p.tabs(p.depth)
	p.mark(a.Pos)
	p.write(a.Header)
	if p.pretty {
		p.write(" ")
	}
	if !a.bodyHasOutput() {
		p.write("{}")
		if p.pretty {
			p.write("\n")
		}
		return
	}
	p.write("{")
	if p.pretty {
		p.write("\n")
	}

	p.depth++
	renderNodes(p, a.Nodes)
	p.depth--

	p.tabs(p.depth)
	p.write("}")
	if p.pretty {
		p.write("\n")
	}
}
