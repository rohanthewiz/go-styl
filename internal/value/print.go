package value

// Printing the values that contain others: lists, slash lists and objects.
//
// An object is shared by reference and can change after it was stored, so the
// values below one form a graph and not a tree. Two shapes need care:
//
//	o.self = o              a circle: printing it would never end
//
//	o = {a: o, b: o}        no circle, but the text doubles with every step:
//	(30 times)              30 small objects are gigabytes of text
//
// Neither can be an error, as CSS() can't return one, and it is what error
// messages use too. So an object prints `{...}` for what is left out, as Python
// does. That is no loss: the text of an object is not CSS, and only shows up when
// a sheet joins one to a string.

// An exposed variable prints as var(--name), which only means something in CSS. So
// inside an object it prints its value, however deep it is in there:
//
//	l 2px             var(--l) 2px
//	{a: l 2px}        {a: 1px 2px}
//	{a: foo(l)}       {a: foo(1px)}

// maxObjectText is about how many bytes the objects in one value may print. It is
// far above what anyone would print on purpose. A Sandbox has its own, lower
// limit for a value, with an error.
const maxObjectText = 1 << 20

// printer collects the text of one value. All of it goes into one buffer, so a
// deeply nested value takes linear time, where joining the finished text of each
// level would copy the innermost one once per level.
type printer struct {
	out    []byte
	pretty bool
	key    bool // see Key

	// open holds the objects being printed: the one at hand and those around it.
	// An object that is met again inside itself is in there. One that merely
	// occurs twice isn't, and prints twice.
	open map[*Hash]bool
	// objStart is where the outermost open object begins in out, and objText the
	// size of those before it.
	objStart, objText int
}

// printValue is CSS() for a value that contains others.
func printValue(v Value, pretty bool) string {
	// Most values are short, and then the buffer never leaves the stack.
	var buf [64]byte
	p := printer{out: buf[:0], pretty: pretty}
	p.write(v)
	return string(p.out)
}

// Key is text that two values share only when they print alike now and still do
// after an exposed variable in them is assigned again. It has both the reference
// and the value, with \x00 between them, which no source has:
//
//	1px               1px
//	l, exposed        var(--l) 1px
//	the same, later   var(--l) 2px
func Key(v Value) string {
	p := printer{pretty: true, key: true}
	p.write(v)
	return string(p.out)
}

func (p *printer) write(v Value) {
	if p.key {
		switch t := v.(type) {
		case *Var:
			p.out = append(append(p.out, t.CSS(true)...), 0)
			p.write(t.Inner)
			return
		case *Ident:
			if t.Call != nil {
				p.out = append(append(p.out, t.Name...), 0)
				p.out = append(p.out, t.Call.Plain().Name...)
				return
			}
		}
	}
	switch t := v.(type) {
	case *List:
		sep := " "
		if t.Comma {
			sep = ","
			if p.pretty {
				sep = ", "
			}
		}
		for i, it := range t.Items {
			if i > 0 {
				p.out = append(p.out, sep...)
			}
			p.write(it)
		}
	case *SlashList:
		p.write(t.L)
		p.out = append(p.out, '/')
		p.write(t.R)
	case *Hash:
		p.object(t)
	case *Var:
		if len(p.open) > 0 {
			p.write(t.Inner)
		} else {
			p.out = append(p.out, t.CSS(p.pretty)...)
		}
	case *Ident:
		if t.Call != nil && len(p.open) > 0 {
			t = t.Call.Plain()
		}
		p.out = append(p.out, t.Name...)
	default:
		p.out = append(p.out, v.CSS(p.pretty)...)
	}
}

// object prints h as `{key: value, …}`.
func (p *printer) object(h *Hash) {
	if p.open[h] {
		p.out = append(p.out, "{...}"...)
		return
	}
	if p.open == nil {
		p.open = map[*Hash]bool{}
	}
	outermost := len(p.open) == 0
	if outermost {
		p.objStart = len(p.out)
	}
	p.open[h] = true

	p.out = append(p.out, '{')
	for i, k := range h.keys {
		if i > 0 {
			p.out = append(p.out, ", "...)
		}
		if p.objText+len(p.out)-p.objStart > maxObjectText {
			p.out = append(p.out, "..."...)
			break
		}
		p.out = append(p.out, k...)
		p.out = append(p.out, ": "...)
		p.write(h.vals[k])
	}
	p.out = append(p.out, '}')

	delete(p.open, h)
	if outermost {
		p.objText += len(p.out) - p.objStart
	}
}
