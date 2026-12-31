package builtin

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/rohanthewiz/go-styl/internal/value"
)

func init() {
	register("typeof(value)", typeOf)
	register("type(value)", typeOf)
	register("unit(unit, type?)", unit)
	register("match(pattern, val, flags?)", match)
	register("light(color)", light)
	register("dark(color)", dark)
	register("opposite-position(positions)", oppositePosition)
	register("error(msg)", errorFn)
}

// typeOf returns the type's name as a string: type(5px) is 'unit'.
func typeOf(args []value.Value) (value.Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("typeof() expects 1 argument, got 0")
	}
	// A list, or several arguments, has the type of its first item.
	name := "null"
	switch v := value.First(args[0]).(type) {
	case *value.Color:
		if name = "rgba"; v.HSL {
			name = "hsla"
		}
	case *value.Ident:
		name = v.TypeName()
		if _, isColor := value.LookupNamedColor(v.Name); isColor && v.Ref == nil {
			name = "rgba"
		}
	default:
		name = v.TypeName()
	}
	return quoted(name), nil
}

// unit(n) returns n's unit as a string, an empty one when it has none;
// unit(n, u) returns n with unit u.
func unit(args []value.Value) (value.Value, error) {
	if len(args) == 1 {
		n, err := argNum("unit", args, 0)
		if err != nil {
			return nil, err
		}
		return quoted(n.Unit), nil
	}
	if err := wantArgs("unit", args, 2); err != nil {
		return nil, err
	}
	n, err := argNum("unit", args, 0)
	if err != nil {
		return nil, err
	}
	var u string
	switch x := args[1].(type) {
	case *value.Str:
		u = x.Val
	case *value.Ident:
		u = x.Name
	default:
		return nil, fmt.Errorf("unit() second argument must be a string, got %s", args[1].TypeName())
	}
	return &value.Number{Num: n.Num, Unit: u}, nil
}

// match(pattern, str, flags?) matches str against a regular expression. As in
// Stylus (and JavaScript) the result is a list: the text matched, then that of
// each group, null for one that took no part. With the flag g it is every match
// instead, without the groups. It is null when nothing matches, so the call works
// as a condition. The other flags are i and m.
//
//	match('^(\w+)=(.*)', 'a=1')        'a=1' 'a' '1'
//	match('a', 'banana', 'g')          'a' 'a' 'a'
func match(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("match() expects 2 or 3 arguments, got %d", len(args))
	}
	pat := strVal(args[0])
	subject := strVal(args[1])
	flags, all := "", false
	if len(args) == 3 {
		for _, f := range strVal(args[2]) {
			switch f {
			case 'g':
				all = true
			case 'i', 'm':
				flags += string(f)
			default:
				return nil, fmt.Errorf("match(): unknown flag %q (there are g, i and m)", f)
			}
		}
	}
	if flags != "" {
		flags = "(?" + flags + ")"
	}
	re, err := regexp.Compile(flags + pat)
	if err != nil {
		return nil, fmt.Errorf("match(): invalid pattern %q: %w", pat, err)
	}

	out := &value.List{}
	if all {
		for _, m := range re.FindAllString(subject, -1) {
			out.Items = append(out.Items, quoted(m))
		}
	} else if at := re.FindStringSubmatchIndex(subject); at != nil {
		for i := 0; i < len(at); i += 2 {
			if at[i] < 0 {
				out.Items = append(out.Items, value.Null{})
				continue
			}
			out.Items = append(out.Items, quoted(subject[at[i]:at[i+1]]))
		}
	}
	if len(out.Items) == 0 {
		return value.Null{}, nil
	}
	return out, nil
}

func light(args []value.Value) (value.Value, error) {
	c, err := getColorArg("light", args)
	if err != nil {
		return nil, err
	}
	_, _, l := c.HSLParts()
	return &value.Bool{Val: l >= 50}, nil
}

func dark(args []value.Value) (value.Value, error) {
	c, err := getColorArg("dark", args)
	if err != nil {
		return nil, err
	}
	_, _, l := c.HSLParts()
	return &value.Bool{Val: l < 50}, nil
}

// oppositePosition flips each position keyword:
// opposite-position(top left) is `bottom right`.
func oppositePosition(args []value.Value) (value.Value, error) {
	var in []value.Value
	for _, a := range args {
		in = append(in, asItems(a)...)
	}
	opposite := map[string]string{
		"top": "bottom", "bottom": "top", "left": "right", "right": "left", "center": "center",
	}
	out := make([]value.Value, len(in))
	for i, v := range in {
		o, ok := opposite[strVal(v)]
		if !ok {
			return nil, fmt.Errorf("opposite-position(): invalid position %s", v.CSS(true))
		}
		out[i] = &value.Ident{Name: o}
	}
	if len(out) == 1 {
		return out[0], nil
	}
	return &value.List{Items: out}, nil
}

// errorFn implements error(msg): compilation stops with msg, positioned at
// the calling line. Mixins use it to validate arguments.
func errorFn(args []value.Value) (value.Value, error) {
	if err := wantArgs("error", args, 1); err != nil {
		return nil, err
	}
	return nil, errors.New(strVal(args[0]))
}
