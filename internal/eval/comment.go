package eval

import (
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/css"
)

// Comments in the output. As in Stylus, expanded CSS keeps every `/* … */` and
// compressed CSS only `/*! … */`, whose `!` is dropped; `//` comments are never
// written. The parser decides which statement a comment goes with (see
// ast.Comment), and hands one over only when it can matter
// (parser.ParseForOutput).

// evalComment writes a comment where it stands: into the rule being filled, or
// between the rules when it introduces a nested one.
//
//	.a                          .a {
//	  /* why */                   /* why */
//	  color red /* x */           color: red; /* x */
//	  /* the link */            }
//	  a                         /* the link */
//	    top 0                   .a a {
//
// A comment on the line of a variable, a definition or a selector explains
// that code, which isn't in the output, so it is left out unless it is marked
// with `!`.
func (ev *evaluator) evalComment(c *ast.Comment, ctx *execCtx) {
	important := strings.HasPrefix(c.Text, "!")
	if !c.Block || ctx.pure || !(ev.opts.Pretty || important) {
		return
	}
	next := nextStmt(ctx.run)
	inBlock := ctx.rule != nil
	switch next.(type) {
	case *ast.RuleSet, *ast.AtRule:
		if c.Inline && !important {
			return // on the header's line
		}
		inBlock = false
	case *ast.Assignment, *ast.MemberAssign, *ast.FuncDef:
		if c.Inline && !important {
			return
		}
	}

	out := &css.Comment{Text: cssComment(c), Gap: c.BlankAfter, License: important}
	if important {
		out.Text = "/*" + strings.TrimPrefix(out.Text, "/*!")
	}
	ev.wrote(len(out.Text))
	if inBlock {
		_, out.Trailing = next.(*ast.Declaration)
		out.Trailing = out.Trailing && c.Inline && !strings.Contains(out.Text, "\n")
		ctx.rule.Statements = append(ctx.rule.Statements, &css.Statement{Comment: out})
		return
	}
	*ctx.sink = append(*ctx.sink, out)
}

// nextStmt returns the first statement after a run of comments, nil at the end
// of the block.
func nextStmt(run *blockRun) ast.Stmt {
	if run == nil {
		return nil
	}
	for _, s := range run.stmts[run.next:] {
		if _, ok := s.(*ast.Comment); !ok {
			return s
		}
	}
	return nil
}
