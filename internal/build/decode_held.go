package build

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/value"
)

// held is the non-coded tables the refs of v's type, and of p's functions' types when v carries them, can name, with their entry keys' wire text, load.defines tables included with their define names, which binwire looks up only where a define value getter reads them (BINARY.md §6.3, CODEGEN.md §5.8, ADR-0028 adjudications R23, R30); only those are evaluated. A ref target no analysed package declares is an internal error, and so is a failure of an evaluation set aside.
func (d *decoding) held(ctx context.Context, p *ir.Package, v *ir.Value) (binwire.Held, error) {
	w := &refWalk{seen: map[ir.Type]bool{}, targets: map[string]*ir.RefTarget{}}
	w.ref(&v.Type)
	if v.Name == p.FnsValue {
		w.fns(p.Fns)
	}
	names := slices.Sorted(maps.Keys(w.targets))
	held := binwire.Held{}
	for _, name := range names {
		keys, err := d.tableKeys(ctx, w.targets[name])
		if err != nil {
			return nil, err
		}
		if keys != nil {
			held[name] = keys
		}
	}
	if err := d.a.ViewErr(); err != nil {
		return nil, err
	}
	return held, nil
}

// tableKeys is the entry keys of the let t names when it is a table, nil for another let.
func (d *decoding) tableKeys(ctx context.Context, t *ir.RefTarget) (map[string]bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !d.declares(t) {
		return nil, internal(fmt.Errorf(fmtHeldTarget, t.Pkg, t.Value))
	}
	val, ok := d.a.Loaded(ctx, eval.Root{Pkg: t.Pkg, Name: t.Value})
	table, isTable := val.(*value.Table)
	if !ok || !isTable {
		return nil, nil
	}
	keys := make(map[string]bool, len(table.Entries))
	for _, e := range table.Entries {
		keys[e.Ident.Key.Text()] = true
	}
	return keys, nil
}

// declares reports a let of an analysed package that t names.
func (d *decoding) declares(t *ir.RefTarget) bool {
	for _, cp := range d.a.Program().Packages {
		if cp.Path != t.Pkg {
			continue
		}
		for _, o := range cp.Decls {
			if o.Kind() == check.ObjLet && o.Name() == t.Value {
				return true
			}
		}
	}
	return false
}

// refWalk collects the ref targets binwire looks up in its held set: a ref to a let, not through a path, of no coded table, a load.defines table's included.
type refWalk struct {
	seen    map[ir.Type]bool
	targets map[string]*ir.RefTarget
}

// ref visits t and what it holds.
func (w *refWalk) ref(t *ir.TypeRef) {
	if t == nil {
		return
	}
	if r := t.Ref; r != nil && r.Value != "" && len(r.Path) == 0 && t.Coded == nil {
		w.targets[r.Pkg+qnameSep+r.Value] = r
	}
	w.ref(t.Elem)
	w.ref(t.Key)
	if t.Case != nil {
		w.fields(t.Case.Fields)
		w.fns(t.Case.Methods)
	}
	if t.Named != nil && !w.seen[t.Named] {
		w.seen[t.Named] = true
		w.named(t.Named)
	}
}

// named visits the types a named type holds.
func (w *refWalk) named(t ir.Type) {
	switch n := t.(type) {
	case *ir.Record:
		w.fields(n.Fields)
		w.fns(n.Methods)
	case *ir.Variant:
		for _, c := range n.Cases {
			w.fields(c.Fields)
			w.fns(c.Methods)
		}
	case *ir.Dependent:
		w.ref(n.Disc)
		for _, b := range n.Branches {
			w.ref(&b.Type)
		}
	case *ir.Enum:
		w.ref(n.Codes)
	}
}

// fields visits each field's type.
func (w *refWalk) fields(fields []*ir.Field) {
	for _, f := range fields {
		w.ref(&f.Type)
	}
}

// fns visits each function's parameter and result types.
func (w *refWalk) fns(fns []*ir.ExportFn) {
	for _, f := range fns {
		for _, p := range f.Params {
			w.ref(&p.Type)
		}
		w.ref(&f.Result)
	}
}
