package ir

import (
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"github.com/fantasim/canonlang/internal/wire"
)

// dataClass names a record, or a case of a variant, as both the IR and the values know it.
type dataClass struct {
	qname, kase string
}

// dataReceiver is one receiver of one method: an Instance is found by the receiver's pointer.
type dataReceiver struct {
	fn   *ExportFn
	recv *value.Record
}

// dataIndex holds the stored methods of every record and case the data can reach, and their per-receiver results; err is the first failure, the index's or a later Methods call's.
type dataIndex struct {
	methods   map[dataClass][]*ExportFn
	instances map[dataReceiver]*Instance
	seen      map[Type]bool
	err       error
}

// DataMethods is the `$` keys of p's data files (WIRE.md §5.11, decision 128): the wire.Methods of every record and case p's types, values and fns reach, imported ones included, by receiver pointer; and the first failure, the index's or that of a call of the Methods, a *StoredError, nil while there is none. The Methods and the failure func share one index and are not safe for concurrent use: one encoding calls them at a time.
func DataMethods(p *Package) (wire.Methods, func() error) {
	x := &dataIndex{methods: map[dataClass][]*ExportFn{}, instances: map[dataReceiver]*Instance{}, seen: map[Type]bool{}}
	for _, t := range p.Types {
		x.named(t)
	}
	for _, v := range p.Values {
		x.walk(&v.Type)
	}
	for _, fn := range p.Fns {
		x.walkFn(fn)
	}
	return x.dollars, func() error { return x.err }
}

func (x *dataIndex) walk(t *TypeRef) {
	if t == nil {
		return
	}
	x.named(t.Named)
	x.walk(t.Elem)
	x.walk(t.Key)
}

func (x *dataIndex) walkFn(fn *ExportFn) {
	for _, p := range fn.Params {
		x.walk(&p.Type)
	}
	x.walk(&fn.Result)
}

func (x *dataIndex) walkFields(fields []*Field) {
	for _, f := range fields {
		x.walk(&f.Type)
	}
}

// named indexes a type once: a record's or each case's methods, then what its fields reach.
func (x *dataIndex) named(n Type) {
	if n == nil || x.seen[n] {
		return
	}
	x.seen[n] = true
	switch t := n.(type) {
	case *Record:
		x.register(dataClass{qname: t.QName()}, t.Methods)
		x.walkFields(t.Fields)
	case *Variant:
		for _, c := range t.Cases {
			x.register(dataClass{qname: t.QName(), kase: c.Name}, c.Methods)
			x.walkFields(c.Fields)
		}
	case *Dependent:
		for _, b := range t.Branches {
			x.walk(&b.Type)
		}
	}
}

// register indexes the stored methods, never the translated (WIRE.md §5.11), and their instances.
func (x *dataIndex) register(k dataClass, methods []*ExportFn) {
	for _, m := range methods {
		if m.Kind == FnTranslated {
			continue
		}
		x.methods[k] = append(x.methods[k], m)
		x.walkFn(m)
		for _, in := range m.Instances {
			key := dataReceiver{fn: m, recv: in.Recv}
			if in.Recv == nil || x.instances[key] != nil {
				x.fail(&StoredError{Fn: m.Name})
				continue
			}
			x.instances[key] = in
		}
	}
}

// dollars is the wire.Methods of the data: r's `$` keys, by receiver pointer (decision 128).
func (x *dataIndex) dollars(r *value.Record) []wire.Fn {
	methods := x.methods[dataClassOf(r.T)]
	out := make([]wire.Fn, 0, len(methods))
	for _, m := range methods {
		in := x.instances[dataReceiver{fn: m, recv: r}]
		if in == nil {
			x.fail(&StoredError{Fn: m.Name})
			return nil
		}
		fn, err := storedFn(m, in.Result, in.Table)
		if err != nil {
			x.fail(err)
			return nil
		}
		out = append(out, fn)
	}
	return out
}

func (x *dataIndex) fail(err error) {
	if x.err == nil {
		x.err = err
	}
}

// dataClassOf is the declaration a record value's type names; wire refuses any other shape.
func dataClassOf(t types.Type) dataClass {
	if t == nil {
		return dataClass{}
	}
	switch d := t.Base().(type) {
	case *types.RecordType:
		return dataClass{qname: d.Pkg + qnameSep + d.Name}
	case *types.AppliedRecord:
		return dataClassOf(d.Rec)
	case *types.CaseType:
		return dataClass{qname: d.Variant.Pkg + qnameSep + d.Variant.Name, kase: d.Name}
	default:
		return dataClass{}
	}
}

// PackageFns is the `$fns` of a data file (WIRE.md §5.11, §8.6): every package fn of fns but the translated, in order; a *StoredError for one without its result or table.
func PackageFns(fns []*ExportFn) ([]wire.Fn, error) {
	var out []wire.Fn
	for _, fn := range fns {
		if fn.Kind == FnTranslated {
			continue
		}
		w, err := storedFn(fn, fn.Value, fn.Table)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, nil
}

// storedFn is a fn's data: a precomputed result, or a lookup's dense table over its domains.
func storedFn(fn *ExportFn, result value.Value, table *LookupTable) (wire.Fn, error) {
	switch {
	case fn.Kind == FnPrecomputed && result != nil:
		return wire.Fn{Name: fn.Name, Result: result}, nil
	case fn.Kind == FnLookup && table != nil && len(table.Domains) > 0:
		return wire.Fn{Name: fn.Name, Domains: table.Domains, Cells: table.Cells}, nil
	default:
		return wire.Fn{}, &StoredError{Fn: fn.Name}
	}
}
