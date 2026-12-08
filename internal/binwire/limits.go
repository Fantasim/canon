package binwire

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// Limits checks v, a value of package p, against the limits of BINARY.md §5.3 and §7 that need no bytes, without encoding it: its schema identifier, each count and the nesting, in the order Encode meets them, refs resolved through p.Entry, stored results read from the IR's instances, and the package functions when v is p.FnsValue; the first limit passed is a *LimitError (E8155 `schema`, `count`, `depth`), a value Encode refuses otherwise is that error. A node met again at the same type, with the same arguments, is walked again only when its walk is short or its depth could cross (shared.go). File size needs the bytes: Encode reports it.
func Limits(p *ir.Package, v *ir.Value) error {
	_, err := limitsWalk(p, v)
	return err
}

// limitsWalk is Limits, and the number of values its walk met.
func limitsWalk(p *ir.Package, v *ir.Value) (int, error) {
	if p == nil || v == nil {
		return 0, fmt.Errorf(fmtAt, ErrInternal, whyInput)
	}
	if err := checkSchema(v); err != nil {
		return 0, err
	}
	var fns []*ir.ExportFn
	if v.Name == p.FnsValue {
		fns = storedFns(p.Fns)
	}
	ws, err := ir.PackageFns(fns)
	if err != nil {
		return 0, fmt.Errorf(fmtWrap, ErrInternal, err)
	}
	e := newEncoder(v.Name, p, instanceResults())
	e.dry, e.shared = true, newShared()
	_, err = e.file(v, fns, ws)
	return e.steps, err
}

// checkSchema is LimitSchema for an identifier past MaxSchemaBytes, ErrInternal for one that is no marker (§5.3).
func checkSchema(v *ir.Value) error {
	if n := len(v.Schema); n > MaxSchemaBytes {
		return &LimitError{What: LimitSchema, N: int64(n), Max: MaxSchemaBytes, Path: v.Name}
	}
	if !wire.SchemaPattern.MatchString(v.Schema) {
		return fmt.Errorf(fmtAt, ErrInternal, whySchema)
	}
	return nil
}

// checkCount is LimitCount for a count past MaxCount (BINARY.md §7).
func (e *encoder) checkCount(n int) error {
	if n < 0 || n > MaxCount {
		return &LimitError{What: LimitCount, N: int64(n), Max: MaxCount, Path: e.pathText()}
	}
	return nil
}

// depth is LimitDepth for a value entered past MaxDepth (BINARY.md §7).
func (e *encoder) depth() error {
	if e.level > MaxDepth {
		return &LimitError{What: LimitDepth, N: int64(e.level), Max: MaxDepth, Path: e.pathText()}
	}
	return nil
}

// judgeDepth is depth for a value of t, which a zero-size type escapes: it has no byte of its own (BINARY.md §6.3).
func (e *encoder) judgeDepth(t *ir.TypeRef) error {
	if e.level <= MaxDepth || e.zeroSize(t) {
		return nil
	}
	return e.depth()
}

// checkFile is LimitFile for a file past MaxFileBytes (BINARY.md §7).
func checkFile(name string, n int) error {
	if n > MaxFileBytes {
		return &LimitError{What: LimitFile, N: int64(n), Max: MaxFileBytes, Path: name}
	}
	return nil
}

// instanceResults reads a record's stored results from its class's fns' instances: Limits has no wire.Methods.
func instanceResults() results {
	idx := map[*ir.ExportFn]map[*value.Record]*ir.Instance{}
	return func(r *value.Record, fns []*ir.ExportFn) ([]wire.Fn, error) {
		out := make([]wire.Fn, len(fns))
		for i, fn := range fns {
			out[i] = instanceOf(idx, fn, r)
		}
		return out, nil
	}
}

// instanceOf is fn's stored result for receiver r, its instances indexed by receiver once in idx.
func instanceOf(idx map[*ir.ExportFn]map[*value.Record]*ir.Instance, fn *ir.ExportFn, r *value.Record) wire.Fn {
	byRecv, ok := idx[fn]
	if !ok {
		byRecv = make(map[*value.Record]*ir.Instance, len(fn.Instances))
		for _, in := range fn.Instances {
			byRecv[in.Recv] = in
		}
		idx[fn] = byRecv
	}
	w := wire.Fn{Name: fn.Name}
	if in := byRecv[r]; in != nil {
		w.Result = in.Result
		if in.Table != nil {
			w.Domains, w.Cells = in.Table.Domains, in.Table.Cells
		}
	}
	return w
}

// step is one step of a limit's path: a field or a function (name), an element (index), a map's key or value.
type step struct {
	name  string
	index int
}

func fieldStep(name string) step { return step{name: siteDot + name, index: noIndex} }

func fnStep(name string) step { return step{name: siteDot + stepFn + name, index: noIndex} }

func indexStep(i int) step { return step{index: i} }

func keyStep() step { return step{name: levelTexts[LevelKey], index: noIndex} }

func valueStep() step { return step{name: levelTexts[LevelValue], index: noIndex} }

// pathText is the value's path: its name, then its steps.
func (e *encoder) pathText() string { return pathText(e.name, e.path) }

// pathText is name, then the steps: `.field`, `.$fn`, `[i]`, `{key}`, `{value}`.
func pathText(name string, path []step) string {
	var b strings.Builder
	b.WriteString(name)
	for _, s := range path {
		if s.index >= 0 {
			b.WriteString(stepOpen + strconv.Itoa(s.index) + stepClose)
			continue
		}
		b.WriteString(s.name)
	}
	return b.String()
}
