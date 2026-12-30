package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestOperands covers arithmetic and comparison between values of different
// units and types. Each row is a property value; all match Stylus 0.64 unless
// marked "differs".
func TestOperands(t *testing.T) {
	cases := []struct{ expr, want string }{
		// Related units convert to the left side's.
		{"1s + 500ms", "1.5s"},
		{"10mm + 1cm", "20mm"},
		{"1in - 1cm", ".606299212598425in"},
		{"1000Hz + 1kHz", "2000Hz"},
		{"2cm * 5mm", "1cm"},
		{"1cm % 3mm", ".1cm"},
		{"2em + 1px", "3em"},
		{"5 + 1px", "6px"},

		// A percentage of the left side.
		{"10px + 50%", "15px"},
		{"10px - 10%", "9px"},
		{"10 + 50%", "15%"},
		{"50% + 10px", "60%"},
		{"50% + 10%", "60%"},
		{"10px * 50%", "500px"},

		// Strings and words.
		{"5 + '3px'", "8"},
		{"2 * '3'", "6"},
		{"5 + '%'", "5%"},
		{"foo + 'bar'", "foobar"},
		{"foo + bar", "foobar"},

		// Colors.
		{"red + 5", "#ff0505"},
		{"blue + red", "#f0f"},
		{"5 - #111", "#0c0c0c"},
		{"#369 + 10%", "#3b75b0"},
		{"#369 - 10%", "#2e5c8a"},
		{"#369 + 30deg", "#339"},
		{"#369 + 10", "#3d70a3"},

		// Comparison.
		{"1cm > 5mm", "true"},
		{"1s < 500ms", "false"},
		{"1px > 0", "true"},
		{"(0.1 + 0.2) <= 0.3", "true"}, // differs: false in Stylus, though == is true
		{"'b' > 'a'", "true"},
		{"b >= 'b'", "true"},
		{"5 > '3'", "true"},
		{"'10' > 5", "true"},
		{"'a' < 1", "false"},
		{"#333 > #222", "true"},
		{"null > 1", "false"},
		{"(3 9) > 2", "true"},
	}
	for _, c := range cases {
		got, err := styl.Compile(".a\n  p "+c.expr+"\n", styl.Options{})
		if want := ".a{p:" + c.want + "}"; err != nil || got != want {
			t.Errorf("%s: got %s, %v; want %s", c.expr, got, err, want)
		}
	}

	for expr, want := range map[string]string{
		"gpa + 10px": `cannot apply "+" to ident and unit`, // differs: gpa10px in Stylus
		"5 + 'x'":    `cannot apply "+" to unit and string`,
		"5 > foo":    "cannot compare unit and ident",
		"(1 2) + 3":  `cannot apply "+" to list and unit`, // differs: 4 in Stylus
	} {
		if _, err := styl.Compile(".a\n  p "+expr+"\n", styl.Options{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", expr, err, want)
		}
	}
}

// TestListCondition: `if`, `unless` and the left side of `and` judge a list by
// its first item. Everywhere else a list that isn't empty is true. All of it
// is Stylus's behavior.
func TestListCondition(t *testing.T) {
	src := `f = false
t = true
l = f 1
.a
  if f 1
    a 1
  else
    b 1
  if t f
    c 1
  unless f 1
    d 1
  unless l
    e 1
  g 1 if l
  h 1 unless l
  i !l
  j l ? 1 : 2
  k (l and 3)
  m (l or 3)
`
	const want = ".a{b:1;c:1;d:1;e:1;h:1;i:false;j:1;k:false;m:false 1}"
	got, err := styl.Compile(src, styl.Options{})
	if err != nil || got != want {
		t.Errorf("got  %s, %v\nwant %s", got, err, want)
	}
	res, err := styl.Migrate(src, styl.Options{}, styl.MigrateOptions{NoNotes: true})
	if err != nil || strings.Contains(res.CSS, "a: 1;") || !strings.Contains(res.CSS, "d: 1;") {
		t.Errorf("migrate: %v\n%s", err, res.CSS)
	}
}
