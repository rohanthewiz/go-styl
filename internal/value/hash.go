package value

import "slices"

// Hash is a Stylus object: an insertion-ordered map from string keys to values,
// written `{key: value, 'other-key': 1px 2px}`.
//
// Unlike every other value, a Hash is mutable and shared by reference, as in
// Stylus: after `b = a`, both names hold the same *Hash, so `b.x = 1` (and
// merge(b, …)) is visible through a as well. clone() makes an independent
// copy. Keys keep their first-insertion order, which is the order keys(),
// values() and `for k, v in obj` report — Stylus iterates its JS object the
// same way.
type Hash struct {
	keys []string
	vals map[string]Value
}

// NewHash returns an empty object.
func NewHash() *Hash { return &Hash{vals: map[string]Value{}} }

// Get returns the value stored under key.
func (h *Hash) Get(key string) (Value, bool) {
	v, ok := h.vals[key]
	return v, ok
}

// Has reports whether key is present.
func (h *Hash) Has(key string) bool {
	_, ok := h.vals[key]
	return ok
}

// Set stores v under key. A new key is appended to the iteration order; an
// existing key keeps its position.
func (h *Hash) Set(key string, v Value) {
	if _, ok := h.vals[key]; !ok {
		h.keys = append(h.keys, key)
	}
	h.vals[key] = v
}

// Delete removes key, if it is there.
func (h *Hash) Delete(key string) {
	if _, ok := h.vals[key]; !ok {
		return
	}
	delete(h.vals, key)
	// A new slice: a loop over the object may hold the old one.
	h.keys = slices.DeleteFunc(slices.Clone(h.keys), func(k string) bool { return k == key })
}

// Keys returns the keys in insertion order. The slice is shared; callers must
// not modify it.
func (h *Hash) Keys() []string { return h.keys }

// Len is the number of keys.
func (h *Hash) Len() int { return len(h.keys) }

// Clone copies v so that the copy shares no object with it, however deep: what is
// then assigned to one doesn't show in the other. A value without objects is
// returned as it is, since nothing else can change.
//
// An object that occurs twice becomes two objects, as in Stylus. One that contains
// itself can't be copied like that without end (it is an error in Stylus), so its
// copy contains itself in the same place:
//
//	o ──► {self: o}        copy ──► {self: copy}
//
// Because of the first rule a few objects can stand for a great many copies. A
// Sandbox checks their size before it gets here (evaluator.checkText).
func Clone(v Value) Value { return cloneIn(v, map[*Hash]*Hash{}) }

// cloneIn is Clone inside the objects that open has, with their copies.
func cloneIn(v Value, open map[*Hash]*Hash) Value {
	switch t := v.(type) {
	case *Hash:
		if around, ok := open[t]; ok {
			return around
		}
		out := &Hash{keys: slices.Clone(t.keys), vals: make(map[string]Value, len(t.vals))}
		open[t] = out
		for k, item := range t.vals {
			out.vals[k] = cloneIn(item, open)
		}
		delete(open, t)
		return out
	case *List:
		// Lists never change in place, so one is only copied for an object in it.
		var items []Value
		for i, it := range t.Items {
			c := cloneIn(it, open)
			if c != it && items == nil {
				items = slices.Clone(t.Items)
			}
			if items != nil {
				items[i] = c
			}
		}
		if items != nil {
			return &List{Items: items, Comma: t.Comma}
		}
	case *Var:
		// An exposed variable that holds an object. The copy is no longer what
		// var(--name) stands for, so it is the value alone.
		if c := cloneIn(t.Inner, open); c != t.Inner {
			return c
		}
	}
	return v
}

func (h *Hash) TypeName() string { return "object" }
func (h *Hash) String() string   { return h.CSS(true) }

// CSS renders the object as `{key: value, …}`. An object is not a CSS value,
// so this form only reaches output through string concatenation or
// interpolation; the evaluator rejects an object as a declaration value. See
// print.go for an object that contains itself.
func (h *Hash) CSS(pretty bool) string { return printValue(h, pretty) }

// KeyString converts a value used as an object key (`obj[k]`, `'k' in obj`,
// define-style names) to the key text: a string's contents, an ident's name,
// or any other value's CSS form (so obj[1] and obj['1'] are the same key, as
// with JS object keys in Stylus).
func KeyString(v Value) string {
	switch x := Deref(v).(type) {
	case *Str:
		return x.Val
	case *Ident:
		return x.Name
	default:
		return x.CSS(true)
	}
}
