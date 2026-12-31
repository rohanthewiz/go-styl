// Package ast defines the abstract syntax tree produced by the parser.
//
// The tree has two layers: block-level statements (Stmt) that form the
// indentation structure, and expressions (Expr) that appear on the right-hand
// side of declarations, assignments, and call arguments.
package ast

import (
	"strings"

	"github.com/rohanthewiz/go-styl/internal/token"
)

// Stmt is a block-level statement node.
type Stmt interface{ stmtNode() }

// Expr is an expression node.
type Expr interface{ exprNode() }

// --- Statements ---

// Stylesheet is the root node: an ordered list of top-level statements.
type Stylesheet struct {
	Statements []Stmt
}

// RuleSet is a selector (or comma-separated group) with a nested body.
type RuleSet struct {
	Selectors []string // raw selector strings, e.g. ["a", "p"] or ["&:hover"]
	Body      []Stmt
	Line, Col int // 1-based source position of the selector line
}

// Declaration is a CSS property assignment, e.g. `color blue` or `width base * 2`.
//
// ValueLine and ValueCol locate the value expression's first character, so a
// source map can point the rendered value (not just the property) back at the
// expression that produced it. Expressions carry no positions of their own; the
// value's start is the one expression position the parser records. Zero means
// unknown (a declaration built by hand, such as a transparent mixin call's).
type Declaration struct {
	Property            string
	Value               Expr
	Important           bool // trailing !important
	Line, Col           int  // 1-based source position
	ValueLine, ValueCol int  // 1-based source position of the value
}

// Assignment binds a variable, e.g. `base = 10px` or `x ?= 1`. A compound one
// (`x += 1`) is parsed as what it means, `x = x + (1)`, so Op is never one of
// those operators.
type Assignment struct {
	Name      string
	Op        token.Kind // token.ASSIGN or token.ASSIGNQ
	Value     Expr
	Line, Col int // 1-based source position
}

// Param is a function/mixin parameter, optionally with a default value or
// marked as a rest parameter (which collects the remaining arguments as a list).
type Param struct {
	Name    string
	Default Expr // nil if no default
	Rest    bool
}

// FuncDef defines a function or mixin. The two share definition syntax; whether
// a callee behaves as a value-returning function or a declaration-emitting mixin
// is decided at the call site by how it is used.
type FuncDef struct {
	Name      string
	Params    []Param
	Body      []Stmt
	Line, Col int // 1-based source position
}

// ParamList is the parameters as the definition writes them, in parentheses
// and without their defaults: `(a, b, rest...)`.
func (f *FuncDef) ParamList() string {
	names := make([]string, len(f.Params))
	for i, p := range f.Params {
		names[i] = p.Name
		if p.Rest {
			names[i] += "..."
		}
	}
	return "(" + strings.Join(names, ", ") + ")"
}

// MixinCall invokes a function/mixin in statement position (emitting its body),
// e.g. `clearfix()` or `+button(blue)`.
type MixinCall struct {
	Name string
	Args []Expr
	// Names is parallel to Args, as in Call.
	Names []string
	// Block is the indented body passed to a block mixin call
	// (`+prefix-classes('ui-')` or a user `+m(args)` followed by nested
	// statements), nil otherwise. A user mixin runs it at its `{block}`.
	Block []Stmt
	// Bare marks a lone name (`clearfix`), written with neither a '+' nor
	// parentheses. In a function's body such a line may be its return value
	// instead: a variable, or a plain word (`auto`).
	Bare bool
	// EmptyBody marks a Bare name with only comments indented below it: a type
	// selector whose declarations are all commented out, unless a mixin has
	// that name.
	EmptyBody bool
	// CommaArgs marks a transparent call whose value was a comma list
	// (`box-shadow 0 0 red, 0 0 blue`). Its `arguments` and rest parameter
	// then print with commas; after `box-shadow(a, b)` they print with
	// spaces, as in Stylus.
	CommaArgs bool
	Line, Col int // 1-based source position
}

// CondBranch is one `if`/`else if` arm: a condition and the body to run if true
// (if false, when Negate is set, for `unless`).
type CondBranch struct {
	Cond   Expr
	Negate bool
	Body   []Stmt
}

// If is an if/else-if/else chain. Else is the final else body (nil if absent).
type If struct {
	Branches  []CondBranch
	Else      []Stmt
	Line, Col int // 1-based source position
}

// For is a `for val in expr` or `for val, index in expr` loop.
type For struct {
	Index     string // optional index/key variable name ("" if absent)
	Value     string // value variable name
	Iterable  Expr
	Body      []Stmt
	Line, Col int // 1-based source position
}

// MemberAssign stores into an object: `obj.key = v`, `obj[k] = v`, or a
// deeper path (`theme.colors.bg = #fff`). Target is the *Member or *Index
// expression naming the slot; everything left of the final step must
// evaluate to an object. Op is token.ASSIGN or token.ASSIGNQ (`?=` only
// stores when the key is absent).
type MemberAssign struct {
	Target    Expr
	Op        token.Kind
	Value     Expr
	Line, Col int // 1-based source position
}

// Return yields a value from a function body.
type Return struct {
	Value     Expr
	Line, Col int // 1-based source position
}

// ExprStmt is a bare expression in statement position (e.g. `n * 2` as a
// function body's last line). Its value becomes the enclosing function's
// implicit return value; outside a function body it evaluates and is dropped.
type ExprStmt struct {
	X         Expr
	Line, Col int // 1-based source position
}

// Extend records an `@extend` (or `@extends`) request: the current rule's
// selectors should be grafted onto every rule matching one of Targets.
type Extend struct {
	Targets   []ExtendTarget // at least one
	Line, Col int            // 1-based source position
}

// ExtendTarget is one item of an @extend's list. Selector is a raw selector
// string, e.g. ".message" or a "$placeholder" name. Optional (`!optional`)
// means it is fine for no rule to match.
type ExtendTarget struct {
	Selector string
	Optional bool
}

// Import brings in another stylesheet. When Literal is true the import is left as
// a verbatim `@import` in the output (CSS imports, url(), absolute URLs);
// otherwise the referenced .styl file is parsed and inlined, sharing scope.
// Once marks `@require`: a file already required anywhere in the compile is
// skipped. Path may be a glob (`_styl/*`) that expands to several files.
type Import struct {
	// Path is the path without its quotes. For a Literal import it is the
	// whole argument as written, with any conditions: `"a.css" print`.
	Path string
	// Expr is the argument when it isn't a path but an expression that gives
	// one (`@import dir + '/two'`), nil otherwise. Path is its text.
	Expr      Expr
	Literal   bool // true => passthrough @import; false => inline a .styl file
	Once      bool // true for @require (import once per compile)
	Line, Col int  // 1-based source position
}

// AtRule is a block or leaf at-rule (@media, @keyframes, @font-face, @supports,
// @charset, …). Name is the keyword without '@' (e.g. "media"); Params is the raw
// text after it (e.g. "(min-width: 768px)"). Body is nil for leaf at-rules, which
// render as a verbatim passthrough line, and empty but not nil for `@foo {}`.
type AtRule struct {
	Name      string
	Params    string
	Body      []Stmt
	Line, Col int // 1-based source position
}

// CSSLiteral is `@css { … }`: CSS copied to the output as written.
type CSSLiteral struct {
	Text      string
	Line, Col int // 1-based source position
}

// BlockSlot is `{expr}` on a line of its own: the block X evaluates to runs at
// that spot, so its declarations and rules land there. In a mixin body
// `{block}` is the indented block the mixin was called with (`+m(args)`
// followed by an indented body); elsewhere X is a variable or parameter holding
// a BlockLit or an object.
type BlockSlot struct {
	X         Expr
	Line, Col int // 1-based source position
}

// Comment is a source comment kept as a statement. Only
// parser.ParseWithComments produces it (the migration carries comments into
// its CSS); Parse drops comments, so the compiler, formatter and language
// server never see one. Text is the body without its delimiters. A comment
// on the same line as code, or on its own line directly above it, precedes
// that code's statement; one that ends a block follows the block's last
// statement.
type Comment struct {
	Text      string
	Block     bool // `/* … */`; false for `// …`
	Line, Col int  // 1-based position of the opening delimiter
	EndLine   int  // 1-based line of the closing delimiter (Line for `//`)
	// Inline means the comment shares a line with code (`color red // x`)
	// and belongs to that statement.
	Inline bool
	// BlankAfter means a blank line follows the comment in the source (a
	// header set apart from the code below it).
	BlankAfter bool
}

// Pos returns a statement's 1-based source position, or (0, 0) if unrecorded.
func Pos(s Stmt) (line, col int) {
	switch n := s.(type) {
	case *RuleSet:
		return n.Line, n.Col
	case *Declaration:
		return n.Line, n.Col
	case *Assignment:
		return n.Line, n.Col
	case *MemberAssign:
		return n.Line, n.Col
	case *FuncDef:
		return n.Line, n.Col
	case *MixinCall:
		return n.Line, n.Col
	case *If:
		return n.Line, n.Col
	case *For:
		return n.Line, n.Col
	case *Return:
		return n.Line, n.Col
	case *ExprStmt:
		return n.Line, n.Col
	case *Extend:
		return n.Line, n.Col
	case *Import:
		return n.Line, n.Col
	case *AtRule:
		return n.Line, n.Col
	case *BlockSlot:
		return n.Line, n.Col
	case *CSSLiteral:
		return n.Line, n.Col
	case *Comment:
		return n.Line, n.Col
	}
	return 0, 0
}

func (*Stylesheet) stmtNode()   {}
func (*RuleSet) stmtNode()      {}
func (*Declaration) stmtNode()  {}
func (*Assignment) stmtNode()   {}
func (*MemberAssign) stmtNode() {}
func (*FuncDef) stmtNode()      {}
func (*MixinCall) stmtNode()    {}
func (*If) stmtNode()           {}
func (*For) stmtNode()          {}
func (*Return) stmtNode()       {}
func (*ExprStmt) stmtNode()     {}
func (*Extend) stmtNode()       {}
func (*Import) stmtNode()       {}
func (*AtRule) stmtNode()       {}
func (*BlockSlot) stmtNode()    {}
func (*CSSLiteral) stmtNode()   {}
func (*Comment) stmtNode()      {}

// --- Expressions ---

// NumberLit is a numeric literal with an optional unit, e.g. "10px" or "1.5".
type NumberLit struct{ Text string }

// ColorLit is a hex color literal including the leading '#'.
type ColorLit struct{ Text string }

// StringLit is a quoted string literal (quotes stripped).
type StringLit struct {
	Value string
	Quote rune
}

// Ident is a bare word: either a variable reference or a CSS keyword (blue, solid).
type Ident struct{ Name string }

// PropRef is a property lookup, `@width`: the value of a property declared in
// this rule or an enclosing one. Name has no '@'.
type PropRef struct{ Name string }

// Unary is a one-operand operation: -x, !cond, or the postfix `x is defined`
// (Op is token.DEFINED and X must be a name).
type Unary struct {
	Op token.Kind
	X  Expr
}

// Binary is an infix operation, e.g. a * b or a == b. Word operators have no
// node of their own: `is` parses to the same Op as `==`, `and` as `&&`, and
// so on (see the parser's wordOp).
type Binary struct {
	Op   token.Kind
	L, R Expr
	// Literal marks a `/` at paren depth 0 in a property value. As in
	// reference Stylus, the operands evaluate but the division is not
	// performed: the value renders as "L/R" (think font: 14px/1.5).
	// Parenthesize to divide: (x / 2).
	Literal bool
	// InText marks an `in` test inside a property value or call arguments.
	// If its right operand is a bare word (an identifier that is not a
	// variable), the expression is kept as the text `L in R` rather than
	// tested, since CSS uses `in` as a keyword there:
	// linear-gradient(to right in oklch, red, blue).
	InText bool
}

// Ternary is `Cond ? Then : Else`. Only the branch chosen is evaluated.
type Ternary struct {
	Cond, Then, Else Expr
}

// Call is a function/mixin invocation, e.g. rgba(0, 0, 0, 0.5). Names is
// parallel to Args: the parameter an argument is passed to by name
// (`pad(top: 1px)`), or "" for one passed by position. It is nil when all are.
type Call struct {
	Name  string
	Args  []Expr
	Names []string
}

// List is a space- or comma-separated sequence of expressions,
// e.g. `1px solid black` (space) or `a, b` (comma).
type List struct {
	Items []Expr
	Comma bool // true for comma-separated, false for space-separated
}

// Index is a subscript, e.g. list[1] or list[0 1]. The index evaluates to
// a number (0-based, negative from the end) or a list of numbers (or a
// range), which selects several items.
type Index struct {
	X     Expr
	Index Expr
}

// Member reads an object key by name: obj.key (the key is the literal name,
// never a variable).
type Member struct {
	X    Expr
	Name string
}

// AssignExpr is an assignment inside an expression, `padding pad = 5px`: it
// binds the variable and is the value assigned.
type AssignExpr struct{ *Assignment }

// MemberAssignExpr is the same for an object's key or a list's item,
// `height size.h = 5px`.
type MemberAssignExpr struct{ *MemberAssign }

// FuncLit is an anonymous function, `@(a, b) { … }`. Evaluating it captures the
// scope it is written in, as a definition does.
type FuncLit struct{ Def *FuncDef }

// BlockLit is a block of statements as a value, `@block { … }` or the indented
// body of `name =`. It runs where `{name}` is written.
type BlockLit struct {
	Body      []Stmt
	Line, Col int // 1-based source position
}

// Const is an evaluated value standing in for an expression. The evaluator
// makes them when it builds statements from an object; the parser never does.
type Const struct{ Value any }

// ObjectPair is one `key: value` entry of an object literal. Key is the
// literal key text: a bare name as written, or a quoted key's contents.
type ObjectPair struct {
	Key   string
	Value Expr
}

// Object is an object literal, `{a: 1, 'b-c': 2px 3px}`. Evaluating it
// builds a fresh value.Hash each time.
type Object struct {
	Pairs []ObjectPair
}

func (*NumberLit) exprNode()        {}
func (*ColorLit) exprNode()         {}
func (*StringLit) exprNode()        {}
func (*Ident) exprNode()            {}
func (*PropRef) exprNode()          {}
func (*Unary) exprNode()            {}
func (*Binary) exprNode()           {}
func (*Ternary) exprNode()          {}
func (*Call) exprNode()             {}
func (*List) exprNode()             {}
func (*Index) exprNode()            {}
func (*Member) exprNode()           {}
func (*Object) exprNode()           {}
func (*AssignExpr) exprNode()       {}
func (*MemberAssignExpr) exprNode() {}
func (*FuncLit) exprNode()          {}
func (*BlockLit) exprNode()         {}
func (*Const) exprNode()            {}
