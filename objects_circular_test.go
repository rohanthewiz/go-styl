package styl_test

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	styl "github.com/rohanthewiz/go-styl"
)

// An object can contain itself, directly, in a list or through others. Every walk
// through one has to end (N-083): a stack overflow can't be recovered from in Go,
// so it takes the host down with it. In Stylus these are errors ("Maximum call
// stack size exceeded").
func TestCircularObjects(t *testing.T) {
	// o and p contain themselves, a and b each other, and l is in a list of its own.
	const objects = `o = {}
o.self = o
p = {}
p.self = p
a = {n: 1}
b = {n: 1, a: a}
a.b = b
l = {}
l.items = 1 (2 l)
q = {}
q.self = {self: q}
`
	for _, c := range []struct{ name, stmts, expr, want string }{
		{"print", "", `'x' + o`, "'x{self: {...}}'"},
		{"print, each other", "", `'x' + a`, "'x{n: 1, b: {n: 1, a: {...}}}'"},
		{"print, in a list", "", `'x' + l`, "'x{items: 1 2 {...}}'"},
		{"print a list of them", "", `'x' + (o p)`, "'x{self: {...}} {self: {...}}'"},
		{"print, twice is no circle", "v = {n: 1}\nw = {c: v, d: v 2}\n", `'x' + w`, "'x{c: {n: 1}, d: {n: 1} 2}'"},
		{"join()", "", `join('-', 1 o)`, "'1-{self: {...}}'"},
		{"quote()", "", `quote(o)`, `"{self: {...}}"`},
		{"s()", "", `s('%s', o)`, "{self: {...}}"},
		{"interpolation", "", `'{o}'`, "'{self: {...}}'"},
		{"unknown function", "", `foo(o)`, "foo({self: {...}})"},

		{"equal to itself", "", `(o == o) (l == l)`, "true true"},
		{"equal to its like", "", `(o == p) (o != p)`, "true false"},
		{"equal, longer way round", "", `(o == q) (q == o)`, "true true"},
		{"not equal", "", `(a == b) (o == a) (a == o)`, "false false false"},
		{"not equal further down", "c = clone(b)\nc.a.n = 2\n", `(b == c) (c == b)`, "false false"},
		{"in, index()", "", `(o in (1 p)) (a in (1 b)) index(1 p, o)`, "true false 1"},

		{"clone()", "c = clone(a)\nc.b.a.n = 2\n", `a.n c.n c.b.n (c.b.a.b.n)`, "1 2 1 1"},
		{"clone() of a list", "c = clone(l 1)\nc[0].new = 3\n", `length(l) length(c[0]) length(c[0].items[1][1])`, "1 2 2"},

		{"merge()", "merge(o, p)\n", `(o == p) length(o)`, "true 1"},
		{"deep merge()", "p.n = 5\nmerge(o, p, true)\n", `o.self.self.n length(o)`, "5 2"},
		{"deep merge() with itself", "merge(a, a, true)\n", `a.b.a.n`, "1"},
		{"deep merge(), each other", "a.k = 2\nmerge(b, a, true)\n", `b.k b.b.n`, "2 1"},

		{"typeof(), length(), keys()", "", `typeof(o) length(o) keys(a)`, "'object' 1 'n' 'b'"},
		{"in a condition", "", `o ? yes : no`, "yes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, sb := range []*styl.Sandbox{nil, {}} {
				got, err := styl.Compile(objects+c.stmts+".z\n  k "+c.expr+"\n", styl.Options{Sandbox: sb})
				if want := ".z{k:" + c.want + "}"; err != nil || got != want {
					t.Errorf("sandbox %v:\ngot  %s, %v\nwant %s", sb != nil, got, err, want)
				}
			}
		})
	}

	for _, c := range []struct{ name, src, want string }{
		{"declaration", ".z\n  k o\n", "an object is not a CSS value"},
		{"slot", ".z\n  {o}\n", "nested more than"},
		{"error()", "error(o)\n", "{self: {...}}"},
		{"not an index", ".z\n  k (1 2)[o]\n", "must be a number"},
	} {
		if _, err := styl.Compile(objects+c.src, styl.Options{}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got error %v, want %q", c.name, err, c.want)
		}
	}
}

// Objects are equal when they have the same keys, in any order, with equal values,
// and clone() copies the objects in a list too. Both as in Stylus.
func TestObjectEqualityAndClone(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"order of keys", "a = {x: 1, y: 'q'}\nb = {y: \"q\", x: 1}\n.a\n  eq (a == b)\n  ne (a != b)\n", ".a{eq:true;ne:false}"},
		{"values compare like ==", "a = {x: 1, y: #fff}\nb = {x: 1px, y: white}\n.a\n  eq (a == b)\n", ".a{eq:true}"},
		{"nested", "a = {x: {y: 1 2}}\nb = {x: {y: 1 2}}\nc = {x: {y: 1 3}}\n.a\n  eq (a == b)\n  ne (a == c)\n", ".a{eq:true;ne:false}"},
		{"other key", "a = {x: null}\nb = {y: null}\n.a\n  eq (a == b)\n", ".a{eq:false}"},
		{"more keys", "a = {x: 1}\nb = {x: 1, y: 1}\n.a\n  eq (a == b) (b == a)\n", ".a{eq:false false}"},
		{"other type", "a = {x: 1}\n.a\n  eq (a == 1) (1 == a) (a == null)\n", ".a{eq:false false false}"},

		{"clone in a list", "c = {k: 1 {z: 1}}\nd = clone(c)\nd.k[1].z = 5\n.a\n  k c.k[1].z d.k[1].z\n", ".a{k:1 5}"},
		{"clone a list", "p = {z: 1}\nc = 1 p\nd = clone(c)\nd[1].z = 5\n.a\n  k c[1].z d[1].z\n", ".a{k:1 5}"},
		{"shared object is copied twice", "p = {z: 1}\nd = clone({a: p, b: p})\nd.a.z = 5\n.a\n  k p.z d.a.z d.b.z\n", ".a{k:1 5 1}"},
	} {
		if got, err := styl.Compile(c.src, styl.Options{}); err != nil || got != c.want {
			t.Errorf("%s:\ngot  %s, %v\nwant %s", c.name, got, err, c.want)
		}
	}
}

// Objects are shared, so a few of them can stand for any amount of text or work. A
// sandbox has to notice before the text exists.
func TestSandboxSharedObjects(t *testing.T) {
	const (
		// 2^40 values, in 40 objects.
		double = "o = {a: 1}\nfor i in 1..40\n  o = {a: o, b: o}\n"
		// The list is made while the object in it is small.
		late = "o = {}\nl = o o\nfor i in 1..15\n  l = l l\ns = 'x'\nfor i in 1..17\n  s = s + s\no.a = s\n"
		// Ten levels for each statement.
		deep = "o = {}\nfor i in 1..60000\n  o = {a:{a:{a:{a:{a:{a:{a:{a:{a:{a: o}}}}}}}}}}\n"
		// Circles that meet in a different pair each time, and only end after
		// 3000 * 2999 of them.
		circles = "circle(n)\n  first = {}\n  o = first\n  for i in 2..n\n    next = {}\n    o.next = next\n    o = next\n  o.next = first\n  return first\n" +
			"a = circle(3000)\nb = circle(2999)\n"
	)
	const tooBig = "value exceeds"
	for _, c := range []struct{ name, src, wantErr string }{
		{"concatenation", double + "x = 'x' + o\n", tooBig},
		{"format operator", double + "x = '%s' % o\n", tooBig},
		{"unknown function", double + "x = foo(o)\n", tooBig},
		{"clone()", double + "x = clone(o)\n", tooBig},
		{"join()", double + "x = join(' ', 1 o)\n", tooBig},
		{"==", double + "p = {a: 1}\nfor i in 1..40\n  p = {b: p, a: p}\nif o != p\n  error('not equal')\n", ""},
		{"deep merge()", double + "p = {a: 1}\nfor i in 1..40\n  p = {b: p, a: p}\nmerge(o, p, true)\n", ""},
		{"passing it on", double + "x = push(1 2, o)\nif length(o) != 2 || !(o is a 'object') || typeof(o) != 'object' || !('a' in o)\n  error('wrong')\n", ""},
		{"slot", double + ".a\n  {o}\n", "statements executed"},

		{"list, concatenation", late + "x = 'x' + l\n", tooBig},
		{"list, join()", late + "x = join(' ', l)\n", tooBig},
		{"list, format operator", late + "x = '%s' % l\n", tooBig},
		{"list, arguments", late + "x = rgba(l)\n", tooBig},
		{"list, in", late + "x = 1 in l\n", tooBig},

		{"deep, concatenation", deep + "x = 'x' + o\n", tooBig},
		{"deep, ==", deep + "x = o\n" + deep + "if x != o\n  error('not equal')\n", ""},
		{"deep, clone()", deep + "x = clone(o)\n", tooBig},
		{"deep, deep merge()", deep + "x = o\n" + deep + "merge(o, x, true)\n", ""},

		{"circles, ==", circles + "if a != b\n  error('not equal')\n", ""},
		{"circles, deep merge()", circles + "merge(a, b, true)\n", "merge() can't merge"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			// No clock: the test is about the other limits.
			_, err := styl.Compile(c.src, styl.Options{Sandbox: &styl.Sandbox{Timeout: -1}})
			took := time.Since(start)
			runtime.ReadMemStats(&after)

			switch {
			case c.wantErr == "" && err != nil:
				t.Errorf("got error %v", err)
			case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
				t.Errorf("got error %v, want %q", err, c.wantErr)
			case c.wantErr == tooBig && !errors.Is(err, styl.ErrLimit):
				t.Errorf("not an ErrLimit: %v", err)
			}
			// Far above what they take, far below what they took.
			if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 1000 || took > 20*time.Second {
				t.Errorf("allocated %d MB in %v", mb, took)
			}
		})
	}

	// Without a sandbox the text is cut.
	got, err := styl.Compile(double+".a\n  k length('x' + o)\n", styl.Options{})
	var n int
	if _, scanErr := fmt.Sscanf(got, ".a{k:%d}", &n); err != nil || scanErr != nil || n < 1<<20 || n > 1<<21 {
		t.Errorf("without a sandbox: got %q, %v", got, err)
	}
}
