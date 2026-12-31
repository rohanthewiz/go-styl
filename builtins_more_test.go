package styl_test

import (
	"encoding/binary"
	"strings"
	"testing"
	"testing/fstest"

	styl "github.com/rohanthewiz/go-styl"
)

// TestMoreBuiltins covers the built-ins and argument forms added for N-065.
// Every row was checked against Stylus 0.64, which prints the string results of
// type(), unit() and join() in quotes.
func TestMoreBuiltins(t *testing.T) {
	for expr, want := range map[string]string{
		"slice(1 2 3 4, 1, 3)":  "2 3",
		"slice(1 2 3 4, -2)":    "3 4",
		"slice('lorem', 1, -1)": "'ore'",
		"slice(lorem, 1)":       "orem",
		"slice(1 2, 5) == ()":   "true",

		"ceil(0.47, 1)":                ".5",
		"floor(1.678px, 2)":            "1.67px",
		"round(1.567, 2)":              "1.57",
		"round(-0.5)":                  "0",
		"round(precision: 1, n: 2.25)": "2.3",
		"math(-1.5px, 'abs')":          "1.5px",
		"PI":                           "3.141592653589793",
		"sin(360deg)":                  "0",

		"operate('+', 1px, 2)":                   "3px",
		"operate('/', 10px, 4)":                  "2.5px",
		"operate('==', a, 'a')":                  "true",
		"convert('10px')":                        "10px",
		"convert('1 2 3')[1]":                    "2",
		"list-separator(convert('1, 2')) == ','": "true",
		"convert('-4.5em') + 10em":               "5.5em",

		// Setters.
		"red(#fc0, 0)":                   "#0c0",
		"red(#fc0, 20%)":                 "#3c0",
		"green(#fc0, 0)":                 "red",
		"blue(#fc0, 51)":                 "#fc3",
		"alpha(#fff, 50%)":               "rgba(255,255,255,.5)",
		"hue(#369, 90deg)":               "#693",
		"saturation(#369, 50%)":          "#369",
		"lightness(#369, 50%)":           "#407fbf",
		"adjust(#333, 'lightness', 10%)": "#474747",

		// Forms.
		"rgb(#369)":             "#369",
		"rgb(20%, 30%, 100%)":   "#334dff",
		"rgba(#369)":            "#369",
		"rgba(1, 2, 3, .25825)": "rgba(1,2,3,.258)",
		"hsl(#369)":             "#369",
		"hsl(48, 100, 50)":      "#fc0",
		"hsla(#369, .5)":        "rgba(51,102,153,.5)",

		// Exact channels, and translucent colors weighted by their alpha.
		"lighten(#2c2c2c, 50%)":        "#969696",
		"saturate(#c50, 40)":           "#f54e00",
		"mix(rgba(red, .5), blue)":     "rgba(63,0,191,.75)",
		"mix(25% red, blue)":           "#3f00bf",
		"mix(red, blue 25%)":           "#bf003f",
		"tint(rgba(#336633, .5), 50%)": "rgba(204,216,204,.75)",
		"blend(transparent, blue)":     "#00f",

		// type()
		"type(#fff)":             "'rgba'",
		"type(red)":              "'rgba'",
		"type(hsl(1, 2%, 3%))":   "'hsla'",
		"type(5px)":              "'unit'",
		"type(1px solid)":        "'unit'",
		"type(())":               "'null'",
		"type({a: 1})":           "'object'",
		"type(solid) is 'ident'": "true",
		"type(#fff) is 'rgba'":   "true",
		"#fff is a 'color'":      "true",
	} {
		got, err := styl.Compile(".a\n  p "+expr+"\n", styl.Options{})
		want = strings.ReplaceAll(want, "red", "#f00")
		if w := ".a{p:" + want + "}"; err != nil || got != w {
			t.Errorf("%s: got %s, %v; want %s", expr, got, err, w)
		}
	}

	// remove() works in place.
	got, err := styl.Compile("o = {a: 1, b: 2, c: 3}\nremove(o, 'b')\nremove(o, 'zz')\n.a\n  p keys(o)\n", styl.Options{})
	if err != nil || got != ".a{p:'a' 'c'}" {
		t.Errorf("remove: %s, %v", got, err)
	}
}

// Minimal image headers: the size fields and nothing after them.
func testImages() fstest.MapFS {
	be16 := func(n int) []byte { return binary.BigEndian.AppendUint16(nil, uint16(n)) }
	le16 := func(n int) []byte { return binary.LittleEndian.AppendUint16(nil, uint16(n)) }
	cat := func(parts ...[]byte) *fstest.MapFile {
		var b []byte
		for _, p := range parts {
			b = append(b, p...)
		}
		return &fstest.MapFile{Data: append(b, make([]byte, 16)...)}
	}
	return fstest.MapFS{
		"img/a.gif": cat([]byte("GIF89a"), le16(118), le16(104)),
		"img/a.png": cat([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), be16(0), be16(510), be16(0), be16(640)),
		// An APP0 segment, then a progressive start-of-frame.
		"img/a.jpg":   cat([]byte("\xff\xd8\xff\xe0"), be16(4), []byte{1, 2}, []byte("\xff\xc2"), be16(17), []byte{8}, be16(480), be16(640)),
		"img/a.webp":  cat([]byte("RIFF\x00\x00\x00\x00WEBPVP8 \x00\x00\x00\x00\x00\x00\x00\x9d\x01\x2a"), le16(33), le16(44)),
		"img/a.svg":   {Data: []byte("<?xml version='1.0'?>\n<svg xmlns='x' width='90px' height=\"45\"><g/></svg>")},
		"img/v.svg":   {Data: []byte("<svg viewBox='0 0 24 12'>\n  <path d='M0 0#'/></svg>")},
		"img/big.png": {Data: make([]byte, 40000)},
		"img/no.txt":  {Data: []byte("hello")},
	}
}

func TestImageSize(t *testing.T) {
	opts := styl.Options{FS: testImages(), BaseDir: "img"}
	for expr, want := range map[string]string{
		"image-size('a.gif')":        "118px 104px",
		"image-size('a.png')":        "510px 640px",
		"image-size('a.jpg')[0]":     "640px",
		"image-size('a.webp')":       "33px 44px",
		"image-size('a.svg')":        "90px 45px",
		"image-size('v.svg')":        "24px 12px",
		"image-size('zz.png', true)": "0 0",
		"image-size('no.txt', true)": "0 0",
	} {
		got, err := styl.Compile(".a\n  p "+expr+"\n", opts)
		if w := ".a{p:" + want + "}"; err != nil || got != w {
			t.Errorf("%s: got %s, %v; want %s", expr, got, err, w)
		}
	}
	for expr, want := range map[string]string{
		"image-size('zz.png')": `failed to locate "zz.png"`,
		"image-size('no.txt')": "not a GIF, PNG, JPEG, WebP or SVG",
	} {
		if _, err := styl.Compile(".a\n  p "+expr+"\n", opts); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", expr, err)
		}
	}

	// The file is a dependency of the sheet, like an import.
	res, err := styl.Build(".a\n  p image-size('a.gif')\n", opts)
	if err != nil || len(res.Deps) != 1 || res.Deps[0] != "img/a.gif" {
		t.Errorf("deps: %v, %v", res.Deps, err)
	}
}

func TestEmbedURL(t *testing.T) {
	opts := styl.Options{FS: testImages(), BaseDir: "img"}
	for expr, want := range map[string]string{
		"embedurl('v.svg')":             `url("data:image/svg+xml;base64,PHN2ZyB2aWV3Qm94PScwIDAgMjQgMTInPgogIDxwYXRoIGQ9J00wIDAjJy8+PC9zdmc+")`,
		"embedurl('v.svg#x')":           `url("data:image/svg+xml;base64,PHN2ZyB2aWV3Qm94PScwIDAgMjQgMTInPgogIDxwYXRoIGQ9J00wIDAjJy8+PC9zdmc+#x")`,
		"embedurl('v.svg', 'utf8')":     `url("data:image/svg+xml;charset=utf-8,%3Csvg viewBox='0 0 24 12'%3E %3Cpath d='M0 0%23'/%3E%3C/svg%3E")`,
		"embedurl('big.png')":           `url("big.png")`,
		"embedurl('zz.png')":            `url("zz.png")`,
		"embedurl('no.txt')":            `url("no.txt")`,
		"embedurl('https://x.y/a.png')": `url("https://x.y/a.png")`,
	} {
		got, err := styl.Compile(".a\n  p "+expr+"\n", opts)
		if w := ".a{p:" + want + "}"; err != nil || got != w {
			t.Errorf("%s: got %s, %v; want %s", expr, got, err, w)
		}
	}
	// Refused in a sandbox with no FS, like every file read.
	for _, call := range []string{"embedurl('/etc/a.png')", "image-size('/etc/a.png', true)"} {
		if _, err := styl.Compile(".a\n  p "+call+"\n", styl.Options{Sandbox: &styl.Sandbox{}}); err == nil || !strings.Contains(err.Error(), "need Options.FS") {
			t.Errorf("%s in a sandbox: %v", call, err)
		}
	}
}
