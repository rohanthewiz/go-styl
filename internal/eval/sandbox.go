package eval

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/rohanthewiz/go-styl/internal/value"
)

// ErrLimit is wrapped by every error a Sandbox limit produces, so callers can
// tell "this tenant's theme is too expensive or reached for something it may
// not" (errors.Is(err, ErrLimit)) apart from an ordinary compile error.
var ErrLimit = errors.New("sandbox limit exceeded")

// Sandbox holds the resolved (defaults already applied) limits for compiling
// untrusted source. A nil *Sandbox on Options means no sandbox: the
// evaluator behaves exactly as before, and none of the checks below run.
//
// Each limit is <= 0 for "unlimited"; the public styl.Sandbox maps its own
// zero values to defaults before building this, so here 0 really means off.
//
// Why these limits, and why here: the evaluator already caps call depth,
// selector fan-out and range length (eval.go), which stop the classic
// stack/fan-out bombs. What remains for untrusted input is
//
//   - reach:  @import touching files the tenant must not see (OS disk, or
//     FS paths outside an allowlist)
//   - time:   loops that are each bounded but multiply (nested 1..65536)
//   - memory: values that double per statement (s = s + s) and so blow up
//     in ~30 steps, long before a time budget would notice
//   - output: a sheet that is cheap to run but renders megabytes
//
// All checks are cooperative (no goroutine is killed): the step counter
// ticks once per executed statement, which every loop body, mixin and
// function body passes through, so a runaway compile always reaches a check.
type Sandbox struct {
	// Ctx, when non-nil, cancels the compile when done (request scope).
	Ctx context.Context
	// Deadline, when non-zero, is the wall-clock time the compile must
	// finish by.
	Deadline time.Time
	// AllowImport vets each resolved .styl import path (an fs.FS path) before
	// it is read; nil allows every file in Options.FS. Note that in a sandbox
	// Options.FS is the only filesystem: .styl imports without one fail.
	AllowImport func(path string) bool
	// MaxSteps bounds executed statements across the whole compile.
	MaxSteps int
	// MaxOutputBytes bounds the rendered CSS (and the selector text @extend
	// grafts, which is where a small sheet can multiply its output). What the
	// rules hold before they are rendered may be outputSlack times that.
	MaxOutputBytes int
	// MaxSourceBytes bounds the total source read by imports. The public
	// layer counts the top-level source against the same budget and passes
	// the remainder here.
	MaxSourceBytes int
	// MaxImports bounds the number of .styl files imported.
	MaxImports int
	// MaxValueBytes bounds the rendered size of any single computed value. All
	// values that a compile makes may take valueSlack times that.
	MaxValueBytes int
}

// The limits on one value and on the CSS don't bound the memory of a compile by
// themselves: it can keep any number of values, and the CSS only exists at the end.
// So two totals are kept along the way. By default they allow 256 MiB of values and
// 64 MiB of rules, which is far more than a sheet within the other limits needs.
const (
	// valueSlack is large because a value counts when it is made, also when it is
	// dropped right away.
	valueSlack = 1024
	// outputSlack is for what a rule holds and doesn't print: a $placeholder that
	// nothing extends, a duplicate, a rule that Prune drops.
	outputSlack = 16
)

// sandboxState is the evaluator's running tally against a Sandbox.
type sandboxState struct {
	steps       int
	sourceBytes int
	imports     int
	valueBytes  int // see made
	outputBytes int // see wrote
}

// clockEvery is how many steps pass between wall-clock/context checks.
// time.Now and ctx.Err are cheap but not free; statement execution is
// microseconds, so checking every 256 keeps overshoot of a deadline well
// under a millisecond while costing nothing measurable.
const clockEvery = 256

// limitErr builds an ErrLimit-wrapping error.
func limitErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrLimit, fmt.Sprintf(format, args...))
}

// LimitErr is limitErr for the public package, which checks the top-level
// source size before the evaluator runs.
func LimitErr(format string, args ...any) error { return limitErr(format, args...) }

// CancelErr wraps a context error so it matches both ErrLimit and the
// context sentinel (context.Canceled / context.DeadlineExceeded).
func CancelErr(err error) error {
	return fmt.Errorf("%w: compile cancelled: %w", ErrLimit, err)
}

// tick charges one executed statement and, periodically, checks the clock
// and context. It is a no-op outside a sandbox.
func (ev *evaluator) tick() error {
	sb := ev.opts.Sandbox
	if sb == nil {
		return nil
	}
	ev.sb.steps++
	if sb.MaxSteps > 0 && ev.sb.steps > sb.MaxSteps {
		return limitErr("more than %d statements executed", sb.MaxSteps)
	}
	if err := ev.roomFor(0); err != nil {
		return err
	}
	if ev.sb.steps%clockEvery == 0 {
		return ev.checkClock()
	}
	return nil
}

// checkClock reports a passed deadline or a cancelled context.
func (ev *evaluator) checkClock() error {
	sb := ev.opts.Sandbox
	if sb == nil {
		return nil
	}
	if !sb.Deadline.IsZero() && time.Now().After(sb.Deadline) {
		return limitErr("compile timed out")
	}
	if sb.Ctx != nil {
		if err := sb.Ctx.Err(); err != nil {
			return CancelErr(err)
		}
	}
	return nil
}

// checkImport vets one resolved import before it is read: the allowlist and
// the import count. The source-size charge happens after the read
// (chargeSource), when the length is known.
func (ev *evaluator) checkImport(imp, resolved string) error {
	sb := ev.opts.Sandbox
	if sb == nil {
		return nil
	}
	if sb.AllowImport != nil && !sb.AllowImport(resolved) {
		return limitErr("@import %q: %q is not allowed", imp, resolved)
	}
	ev.sb.imports++
	if sb.MaxImports > 0 && ev.sb.imports > sb.MaxImports {
		return limitErr("more than %d imports", sb.MaxImports)
	}
	return nil
}

// chargeSource counts n bytes of imported source against the budget.
func (ev *evaluator) chargeSource(imp string, n int) error {
	sb := ev.opts.Sandbox
	if sb == nil {
		return nil
	}
	ev.sb.sourceBytes += n
	if sb.MaxSourceBytes > 0 && ev.sb.sourceBytes > sb.MaxSourceBytes {
		return limitErr("@import %q: total source exceeds %d bytes", imp, sb.MaxSourceBytes)
	}
	return nil
}

// checkOutput caps rendered CSS size.
func (ev *evaluator) checkOutput(css string) error {
	sb := ev.opts.Sandbox
	if sb == nil || sb.MaxOutputBytes <= 0 {
		return nil
	}
	if len(css) > sb.MaxOutputBytes {
		return limitErr("output exceeds %d bytes", sb.MaxOutputBytes)
	}
	return nil
}

// wrote counts n bytes of text that a rule, an at-rule or a comment holds until
// the CSS is rendered. The next tick reports when it is too much. That is soon
// enough, since each statement writes a limited amount.
func (ev *evaluator) wrote(n int) { ev.sb.outputBytes += n }

// roomFor reports an error when n more bytes of rules would be too much. It is
// called before the text is made where one statement can multiply it, as nested
// selectors do.
func (ev *evaluator) roomFor(n int) error {
	sb := ev.opts.Sandbox
	if sb == nil || sb.MaxOutputBytes <= 0 || ev.sb.outputBytes+n <= outputSlack*sb.MaxOutputBytes {
		return nil
	}
	return limitErr("output exceeds %d bytes", sb.MaxOutputBytes)
}

// made counts n bytes of a new value.
func (ev *evaluator) made(n int) error {
	sb := ev.opts.Sandbox
	if sb == nil || sb.MaxValueBytes <= 0 {
		return nil
	}
	if ev.sb.valueBytes += n; ev.sb.valueBytes > valueSlack*sb.MaxValueBytes {
		return limitErr("all values together exceed %d bytes", valueSlack*sb.MaxValueBytes)
	}
	return nil
}

// madeSize is the memory that making v took. The items of a list were there before.
func madeSize(v value.Value) int {
	switch x := v.(type) {
	case *value.Str:
		return len(x.Val)
	case *value.Ident:
		return len(x.Name)
	case *cssOp:
		return len(x.text)
	case *value.List:
		return 16 * len(x.Items) // an interface each
	}
	return 0
}

// checkMade is checkValue for a value that was just made, and counts it.
func (ev *evaluator) checkMade(v value.Value, err error) (value.Value, error) {
	if v, err = ev.checkValue(v, err); err != nil {
		return nil, err
	}
	return v, ev.made(madeSize(v))
}

// checkBuiltin is checkMade for what the built-in name returned. The items of a
// list are new as well, unless the built-in only hands them on.
func (ev *evaluator) checkBuiltin(name string, v value.Value, err error) (value.Value, error) {
	if err != nil {
		return nil, err
	}
	n := madeSize(v)
	if l, ok := v.(*value.List); ok && !handsOnValues[name] {
		for _, it := range l.Items {
			n += 32 + madeSize(it)
		}
	}
	return v, ev.made(n)
}

// checkText reports an error when text of n bytes is too long for a value.
func (ev *evaluator) checkText(n int) error {
	sb := ev.opts.Sandbox
	if sb == nil || sb.MaxValueBytes <= 0 || n <= sb.MaxValueBytes {
		return nil
	}
	return limitErr("value exceeds %d bytes", sb.MaxValueBytes)
}

// checkValue passes (v, err) through, failing when a sandboxed compile has
// produced a value whose rendered size exceeds MaxValueBytes. It is applied
// to the expression forms that can grow a value — binary ops (concat,
// sprintf), list literals (`l = l l`) and calls (join, push, merge, user
// functions) — which covers every way to double a value per statement.
func (ev *evaluator) checkValue(v value.Value, err error) (value.Value, error) {
	if err != nil || v == nil {
		return v, err
	}
	sb := ev.opts.Sandbox
	if sb == nil || sb.MaxValueBytes <= 0 {
		return v, nil
	}
	if (&sizer{}).size(v, sb.MaxValueBytes) > sb.MaxValueBytes {
		return nil, limitErr("value exceeds %d bytes", sb.MaxValueBytes)
	}
	return v, nil
}

// checkOperands checks the operands of an operation before it runs. The check of
// the result comes too late when each of them is within the limits:
//
//	foo(s, s, s, …)       3000 times a long s, all in one text
//	o = {a: o, b: o}      30 times: 30 small objects, but 2^30 values to print
//	l = o o o             l is small until o.a = 'a long text' comes after it
//
// text says that the operation prints or copies the operands, an object as often
// as it occurs. Together they must then fit in MaxValueBytes. An operation that
// only passes them on, or looks at each object once, may get them at any size:
// sharing one palette among hundreds of components takes no memory. That can still
// take a while, so the clock is checked when there is an object.
func (ev *evaluator) checkOperands(text bool, vals ...value.Value) error {
	sb := ev.opts.Sandbox
	if sb == nil {
		return nil
	}
	if text && sb.MaxValueBytes > 0 {
		total := 0
		for _, v := range vals {
			total += (&sizer{text: true}).size(v, sb.MaxValueBytes-total)
			if total > sb.MaxValueBytes {
				return limitErr("value exceeds %d bytes", sb.MaxValueBytes)
			}
		}
	}
	if slices.ContainsFunc(vals, holdsObject) {
		return ev.checkClock()
	}
	return nil
}

// holdsObject reports whether v is an object or a list with one in it.
func holdsObject(v value.Value) bool {
	switch x := v.(type) {
	case *value.Hash:
		return true
	case *value.Var:
		return holdsObject(x.Inner)
	case *value.SlashList:
		return holdsObject(x.L) || holdsObject(x.R)
	case *value.List:
		return slices.ContainsFunc(x.Items, holdsObject)
	}
	return false
}

// sizer estimates the size of values.
type sizer struct {
	// text counts an object as often as it occurs, which is what printing or
	// copying it takes. Otherwise it counts once, which is what it takes in memory.
	text bool
	// seen holds the objects that count nothing when they are met again: all so
	// far, or for text just the ones that the walk is in.
	seen map[*value.Hash]bool
}

// size estimates v's rendered size in bytes, stopping as soon as the
// running total passes limit.
//
// The early exit matters for more than speed: lists share items by
// reference, so `l = l l` repeated k times builds a DAG of k nodes whose
// logical (rendered) size is 2^k. The walk counts logical size — that is
// what rendering would materialize — and the cap keeps the walk itself
// bounded by ~limit visits.
//
// Objects are the one mutable, reference-shared value and can contain
// themselves (`o.self = o`). Such an object counts nothing where it is met inside
// itself, as it prints `{...}` there.
func (s *sizer) size(v value.Value, limit int) int {
	if limit < 0 {
		// Too much already. Without this the walk would go all the way down in
		// deeply nested objects before it adds anything up, and run out of stack.
		return 0
	}
	switch x := v.(type) {
	case *value.Str:
		return len(x.Val) + 2
	case *value.Ident:
		if x.Call == nil {
			return len(x.Name)
		}
		// Its text can be written again with the variables' values (see
		// mapVars), so those count, as they do for a Var in a list.
		total := len(x.Name)
		for _, a := range x.Call.Args {
			if total > limit {
				break
			}
			total += s.size(a, limit-total)
		}
		return total
	case *cssOp:
		n := s.size(x.l, limit)
		if n > limit {
			return n
		}
		return n + s.size(x.r, limit-n)
	case *value.Var:
		return s.size(x.Inner, limit)
	case *value.SlashList:
		n := s.size(x.L, limit)
		if n > limit {
			return n
		}
		return n + 1 + s.size(x.R, limit-n)
	case *value.List:
		total := 0
		for _, it := range x.Items {
			total += s.size(it, limit-total) + 1
			if total > limit {
				return total
			}
		}
		return total
	case *value.Hash:
		if s.seen[x] {
			return 0
		}
		if s.seen == nil {
			s.seen = map[*value.Hash]bool{}
		}
		s.seen[x] = true
		if s.text {
			defer delete(s.seen, x)
		}
		total := 2
		for _, k := range x.Keys() {
			item, _ := x.Get(k)
			total += len(k) + 2
			total += s.size(item, limit-total)
			if total > limit {
				return total
			}
		}
		return total
	default:
		// Numbers, colors, bools, null: small and fixed-size.
		return 16
	}
}
