package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestCommentsInOutput: expanded CSS keeps block comments where they stood,
// compressed CSS only `/*! … */`. `//` comments are never written.
func TestCommentsInOutput(t *testing.T) {
	src := `/*! License */
/* header */

// not this one
size = 1px /* nor this: about a variable */
/* the card */
.a /* nor this: on a selector line */
  /* why */
  color red /* trailing */
  /* two
     lines */
  width size
  /* the link */
  em
    top 0
  /* end */
m()
  /* in a mixin */
  left 0
f()
  /* never: a function called for its value */
  2
.b
  m()
  w f()
/* only comments */
.c
  /* nothing */
@media print
  /* in media */
  .d
    top 0
if false
  /* not taken */
  .e
    top 0
`
	const want = `/* License */
/* header */

/* the card */
.a {
	/* why */
	color: red; /* trailing */
	/* two
	   lines */
	width: 1px;
	/* end */
}

/* the link */
.a em {
	top: 0;
}

.b {
	/* in a mixin */
	left: 0;
	w: 2;
}

/* only comments */
/* nothing */
@media print {
	/* in media */
	.d {
		top: 0;
	}
}`
	got, err := styl.Compile(src, styl.Options{Pretty: true})
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("expanded:\n%s\nwant:\n%s", got, want)
	}

	got, err = styl.Compile(src, styl.Options{})
	const min = "/* License */\n.a{color:red;width:1px}.a em{top:0}.b{left:0;w:2}@media print{.d{top:0}}"
	if err != nil || got != min {
		t.Errorf("compressed: %v\n%s\nwant:\n%s", err, got, min)
	}

	// A license inside a rule doesn't upset the semicolons.
	got, _ = styl.Compile(".a\n  x 1\n  /*! k */\n  y 2\n  /*! l */\n", styl.Options{})
	if want := ".a{x:1;/* k */y:2/* l */}"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// TestCommentsElsewhere: the passes that work on the output leave comments
// where they make sense.
func TestCommentsElsewhere(t *testing.T) {
	src := "/*! License */\n/* a */\n.a\n  /* in a */\n  x 1\n/* b */\n.b\n  /* in b */\n  x 1\n"
	got, err := styl.Prune(src, styl.Used{Classes: []string{"b"}}, styl.Options{Pretty: true})
	if want := "/* License */\n.b {\n\tx: 1;\n}"; err != nil || got != want {
		t.Errorf("prune: %v\n%s\nwant:\n%s", err, got, want)
	}

	got, err = styl.Compile(src, styl.Options{Pretty: true, MergeDuplicates: true})
	if err != nil || !strings.Contains(got, ".a, .b {\n\t/* in a */\n\tx: 1;\n}") {
		t.Errorf("merge: %v\n%s", err, got)
	}
}

// TestCommentedOutBody: a selector with nothing but comments under it is an
// empty rule. It used to join the next rule's selectors.
func TestCommentedOutBody(t *testing.T) {
	runCompileCases(t, []compileCase{
		{"line comment", ".a\n  // color red\n.b\n  x 1\n", ".b{x:1}"},
		{"block comment", ".a\n  /* color red\n  top 0 */\n.b\n  x 1\n", ".b{x:1}"},
		{"nested", ".a\n  &:hover\n    // y 2\n  x 1\n", ".a{x:1}"},
		{"at the end", ".b\n  x 1\n.a\n  // y 2\n", ".b{x:1}"},
		{"an at-rule", "@media print\n  // x 1\n.b\n  x 1\n", ".b{x:1}"},
		{"stacked selectors still group", ".a\n// note\n.b\n  x 1\n", ".a,.b{x:1}"},
		{"a deeper comment under a declaration", ".a\n  x 1\n      // note\n  y 2\n", ".a{x:1;y:2}"},
	})
}
