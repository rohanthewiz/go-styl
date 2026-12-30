package eval

import (
	"fmt"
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
