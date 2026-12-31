package eval

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	slashpath "path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// readAsset reads a file that a built-in names (`json('tokens.json')`), looked
// up like an @import: next to the sheet, then in the include paths. fn is the
// built-in, for error messages. found is false when there is no such file.
//
// Every built-in that opens a file must come through here, because this is
// where a sandbox is enforced. Its rules are @import's: no OS filesystem at
// all, only what Options.FS holds and AllowImport admits, with the read counted
// against the import and source budgets. The check for a missing FS comes
// before the lookup, whose OS branch would tell a sheet which files exist.
func (ev *evaluator) readAsset(fn, name string) (data []byte, path string, found bool, err error) {
	if ev.opts.Sandbox != nil && ev.opts.FS == nil {
		return nil, "", false, limitErr("%s(%q): files need Options.FS in a sandbox", fn, name)
	}
	files, err := resolveImport(ev.opts.FS, ev.callSite().dir, name, ev.opts.IncludePaths)
	if err != nil || len(files) == 0 {
		return nil, "", false, nil
	}
	path = files[0]
	if err := ev.checkImport(name, path); err != nil {
		return nil, "", false, err
	}
	data, err = ev.readFile(path)
	if err != nil {
		return nil, "", false, fmt.Errorf("%s(%q): %w", fn, name, err)
	}
	if err := ev.chargeSource(name, len(data)); err != nil {
		return nil, "", false, err
	}
	ev.deps = append(ev.deps, path)
	return data, path, true, nil
}

// --- image-size(), embedurl() ---

// biImageSize implements image-size(path, [ignoreErr]): the width and height of
// a GIF, PNG, JPEG, WebP or SVG file as `118px 104px`. With ignoreErr a missing
// or unreadable file gives `0 0`, which an `if` takes as false.
func biImageSize(ev *evaluator, _ *ast.Call, args []value.Value, _ *Scope) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("image-size() expects 1 or 2 arguments, got %d", len(args))
	}
	name, err := nameArg("image-size", args[0])
	if err != nil {
		return nil, err
	}
	pair := func(w, h int, unit string) value.Value {
		return &value.List{Items: []value.Value{
			&value.Number{Num: float64(w), Unit: unit}, &value.Number{Num: float64(h), Unit: unit}}}
	}
	data, path, found, err := ev.readAsset("image-size", name)
	if err != nil {
		return nil, err
	}
	w, h := 0, 0
	if found {
		w, h = imageSize(data, path)
	}
	if w > 0 && h > 0 {
		return pair(w, h, "px"), nil
	}
	if len(args) == 2 && value.Truthy(args[1]) {
		return pair(0, 0, ""), nil
	}
	if !found {
		return nil, fmt.Errorf("image-size(): failed to locate %q", name)
	}
	return nil, fmt.Errorf("image-size(%q): not a GIF, PNG, JPEG, WebP or SVG with a size", name)
}

// imageSize reads an image's dimensions from its header, 0 0 when it can't.
// Only the header is looked at (the image packages of the standard library
// would add decoders to every binary, the WASM playground's included).
func imageSize(b []byte, path string) (w, h int) {
	le, be := binary.LittleEndian, binary.BigEndian
	switch {
	case len(b) >= 10 && string(b[:3]) == "GIF":
		return int(le.Uint16(b[6:])), int(le.Uint16(b[8:]))
	case len(b) >= 24 && string(b[1:4]) == "PNG":
		return int(be.Uint32(b[16:])), int(be.Uint32(b[20:]))
	case len(b) >= 30 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		switch string(b[12:16]) {
		case "VP8 ":
			return int(le.Uint16(b[26:])) & 0x3fff, int(le.Uint16(b[28:])) & 0x3fff
		case "VP8L":
			bits := le.Uint32(b[21:])
			return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1
		case "VP8X":
			u24 := func(p []byte) int { return int(p[0]) | int(p[1])<<8 | int(p[2])<<16 }
			return u24(b[24:]) + 1, u24(b[27:]) + 1
		}
	case len(b) >= 4 && b[0] == 0xff && b[1] == 0xd8:
		// JPEG: segments of `FF marker length…` up to a start-of-frame one.
		for i := 2; i+9 < len(b) && b[i] == 0xff; {
			switch m := b[i+1]; {
			case m >= 0xc0 && m <= 0xcf && m != 0xc4 && m != 0xc8 && m != 0xcc:
				return int(be.Uint16(b[i+7:])), int(be.Uint16(b[i+5:]))
			case m == 0xff:
				i++ // padding
			default:
				i += 2 + int(be.Uint16(b[i+2:]))
			}
		}
	case strings.EqualFold(fileExt(path), ".svg"):
		tag := svgTag.Find(b)
		dim := func(re *regexp.Regexp) int {
			if m := re.FindSubmatch(tag); m != nil {
				f, _ := strconv.ParseFloat(string(m[1]), 64)
				return int(f)
			}
			return 0
		}
		w, h = dim(svgWidth), dim(svgHeight)
		if m := svgViewBox.FindSubmatch(tag); m != nil && (w == 0 || h == 0) {
			fw, _ := strconv.ParseFloat(string(m[1]), 64)
			fh, _ := strconv.ParseFloat(string(m[2]), 64)
			w, h = int(fw), int(fh)
		}
		return w, h
	}
	return 0, 0
}

var (
	svgTag     = regexp.MustCompile(`(?s)<svg\b[^>]*>`)
	svgWidth   = regexp.MustCompile(`\swidth\s*=\s*["']\s*([0-9.]+)(?:px)?\s*["']`)
	svgHeight  = regexp.MustCompile(`\sheight\s*=\s*["']\s*([0-9.]+)(?:px)?\s*["']`)
	svgViewBox = regexp.MustCompile(`\sviewBox\s*=\s*["']\s*[-0-9.]+[\s,]+[-0-9.]+[\s,]+([0-9.]+)[\s,]+([0-9.]+)`)
)

// fileExt is a path's extension with its dot, for OS and fs paths alike.
func fileExt(p string) string { return slashpath.Ext(filepath.ToSlash(p)) }

// embedMimes are the files embedurl() embeds, by extension.
var embedMimes = map[string]string{
	".gif": "image/gif", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".svg": "image/svg+xml", ".webp": "image/webp",
	".ttf": "application/x-font-ttf", ".eot": "application/vnd.ms-fontobject",
	".woff": "application/font-woff", ".woff2": "application/font-woff2",
}

// embedLimit is the largest file embedurl() embeds, as in Stylus. A bigger one
// costs more in the stylesheet than it saves in a request.
const embedLimit = 30000

// biEmbedURL implements embedurl(path, [encoding]): url("data:…") with the
// file's contents, in base64 or, with encoding 'utf8', as escaped text (smaller
// for SVG). A URL that is absolute, too big, of another type or not found stays
// a plain url(…), as in Stylus. A `#fragment` is kept.
func biEmbedURL(ev *evaluator, _ *ast.Call, args []value.Value, _ *Scope) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("embedurl() expects 1 or 2 arguments, got %d", len(args))
	}
	href := urlText(args[0])
	plain := &value.Ident{Name: "url(" + value.QuoteText(href, '"') + ")"}
	name, hash, _ := strings.Cut(href, "#")
	if hash != "" {
		hash = "#" + hash
	}
	name, _, _ = strings.Cut(name, "?")
	mime, ok := embedMimes[strings.ToLower(fileExt(name))]
	if !ok || strings.Contains(name, "//") {
		return plain, nil
	}
	data, _, found, err := ev.readAsset("embedurl", name)
	if err != nil {
		return nil, err
	}
	if !found || len(data) > embedLimit {
		return plain, nil
	}
	body := "base64," + base64.StdEncoding.EncodeToString(data) + hash
	if len(args) == 2 {
		enc, err := nameArg("embedurl", args[1])
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(enc, "utf8") {
			body = "charset=utf-8," + escapeDataURL(string(data))
		}
	}
	return &value.Ident{Name: "url(" + value.QuoteText("data:"+mime+";"+body, '"') + ")"}, nil
}

// escapeDataURL squeezes blanks and percent-encodes what can't stand in a
// quoted data URL.
func escapeDataURL(s string) string {
	var b strings.Builder
	for _, c := range strings.Join(strings.Fields(s), " ") {
		if strings.ContainsRune("{}|\\^~[]`\"<>#%", c) {
			fmt.Fprintf(&b, "%%%X", c)
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}
