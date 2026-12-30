// Package token defines the lexical tokens produced by the lexer.
package token

// Kind enumerates the lexical token categories.
type Kind int

const (
	ILLEGAL Kind = iota
	EOF

	// Structural (indentation-based blocks)
	NEWLINE // end of a logical line
	INDENT  // increase in indentation (start of a block)
	DEDENT  // decrease in indentation (end of a block)

	// Literals & names
	IDENT  // identifiers, property names, bare keywords, units-bearing words
	NUMBER // numeric literal, with optional trailing unit captured in Text (e.g. "10px")
	STRING // quoted string literal, quotes stripped, Quote records the original quote rune
	COLOR  // hex color literal including '#', e.g. "#fff" or "#aabbcc"
	AT     // property lookup including '@', e.g. "@width"
	CODE   // code literal, verbatim: `@(a, b) { … }` or `@block { … }`

	// Operators
	ASSIGN   // =
	ASSIGNQ  // ?=  (define if not already defined)
	OPASSIGN // += -= *= /= %=  (Text says which)
	PLUS     // +
	MINUS    // -
	STAR     // *
	POW      // **
	SLASH    // /
	PERCENT  // %
	EQ       // ==
	NEQ      // !=
	LT       // <
	GT       // >
	LE       // <=
	GE       // >=
	AND      // &&
	OR       // ||
	NOT      // !
	QUESTION // ?  (ternary: cond ? a : b)

	// Punctuation
	LPAREN   // (
	RPAREN   // )
	LBRACKET // [
	RBRACKET // ]
	COMMA    // ,
	COLON    // :
	SEMI     // ;
	AMP      // &  (parent-selector reference)
	DOTDOT   // .. (inclusive range)
	ELLIPSIS // ... (rest parameter, or exclusive range in expressions)
	DOT      // .  member access on an object (obj.key)
	LBRACE   // {  opens an object literal (interpolation braces fold into IDENT)
	RBRACE   // }  closes an object literal
	IN       // in (membership test); lexed as IDENT "in", used as an ast.Binary op
	ISA      // `is a` (type test); lexed as IDENTs, used as an ast.Binary op
	DEFINED  // `is defined`; lexed as IDENTs, used as an ast.Unary op

	COMMENT // /* ... */ block comment, preserved in output
)

// Token is a single lexical token with source position.
type Token struct {
	Kind        Kind
	Text        string // literal text (numbers keep their unit; strings drop quotes)
	Quote       rune   // original quote rune for STRING tokens ('"' or '\''), else 0
	Line        int    // 1-based source line
	Col         int    // 1-based source column
	SpaceBefore bool   // whitespace immediately preceded this token
}

var kindNames = map[Kind]string{
	ILLEGAL: "ILLEGAL", EOF: "EOF", NEWLINE: "NEWLINE", INDENT: "INDENT", DEDENT: "DEDENT",
	IDENT: "IDENT", NUMBER: "NUMBER", STRING: "STRING", COLOR: "COLOR", AT: "AT",
	ASSIGN: "ASSIGN", ASSIGNQ: "ASSIGNQ", OPASSIGN: "OPASSIGN", QUESTION: "QUESTION", PLUS: "PLUS", MINUS: "MINUS", STAR: "STAR",
	POW: "POW", SLASH: "SLASH", PERCENT: "PERCENT", EQ: "EQ", NEQ: "NEQ", LT: "LT", GT: "GT",
	LE: "LE", GE: "GE", AND: "AND", OR: "OR", NOT: "NOT",
	LPAREN: "LPAREN", RPAREN: "RPAREN", LBRACKET: "LBRACKET", RBRACKET: "RBRACKET",
	COMMA: "COMMA", COLON: "COLON", SEMI: "SEMI", AMP: "AMP",
	DOTDOT: "DOTDOT", ELLIPSIS: "ELLIPSIS", COMMENT: "COMMENT",
	DOT: "DOT", LBRACE: "LBRACE", RBRACE: "RBRACE", IN: "IN",
	ISA: "ISA", DEFINED: "DEFINED",
}

// String returns the token kind's name (handy in tests and errors).
func (k Kind) String() string {
	if s, ok := kindNames[k]; ok {
		return s
	}
	return "Kind(?)"
}
