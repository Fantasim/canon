package gogen

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binLevels finds, over a value's type, how many levels a value of it can span (BINARY.md §7), itself included: an upper bound, every step down a type counted as a level, the steps that add none too (a variant's case, an optional's value, a literal union's base), and a ref read as its key alone, never as its target (BINARY.md §4.9). A class or dependent type met again on its own path, or a kind it does not know, spans binUnbounded.
type binLevels struct {
	on   map[any]bool // the classes and dependent types on the path being walked
	done map[any]int  // the levels below each one walked
}

// binLevelWalks dispatches the walk of a value's type by kind (DECISIONS 26); a kind absent here spans binUnbounded.
var binLevelWalks map[types.Kind]func(*binLevels, ir.TypeRef) int

func init() {
	leaf := func(*binLevels, ir.TypeRef) int { return 1 }
	binLevelWalks = map[types.Kind]func(*binLevels, ir.TypeRef) int{
		types.Bool: leaf, types.Int: leaf, types.Float: leaf, types.String: leaf, types.Duration: leaf, types.Enum: leaf, types.Never: leaf,
		types.Ref: (*binLevels).ref, types.Optional: (*binLevels).elem, types.List: (*binLevels).elem, types.LitUnion: (*binLevels).elem,
		types.Map: (*binLevels).pair, types.DepMap: (*binLevels).pair, types.Table: (*binLevels).nested,
		types.Record: (*binLevels).record, types.Case: (*binLevels).caseType, types.Variant: (*binLevels).variant, types.TypeApp: (*binLevels).dependent,
	}
}

// binUnbounded is one level past the deepest a reader admits: what a value spans whose data can nest without bound.
func binUnbounded() int { return binwire.MaxDepth + 1 }

// binBelow is one level more than n, at most binUnbounded.
func binBelow(n int) int { return min(n+1, binUnbounded()) }

// typ is the levels a value of t spans.
func (w *binLevels) typ(t *ir.TypeRef) int {
	if t == nil {
		return binUnbounded()
	}
	f, ok := binLevelWalks[t.Kind]
	if !ok {
		return binUnbounded()
	}
	return f(w, *t)
}

// ref is a ref and its key: its chain's leaf key, a String when it has none.
func (w *binLevels) ref(t ir.TypeRef) int {
	if leaf := ir.RefLeaf(t); leaf.Key != nil {
		return binBelow(w.typ(leaf.Key))
	}
	return binBelow(1)
}

// elem is a value holding values of its element type: an optional, a list or keyed list, a literal union.
func (w *binLevels) elem(t ir.TypeRef) int { return binBelow(w.typ(t.Elem)) }

// pair is a value holding keys and values: a map, a dependent map.
func (w *binLevels) pair(t ir.TypeRef) int { return binBelow(max(w.typ(t.Key), w.typ(t.Elem))) }

// nested is a nested table: its String keys, then its records (BINARY.md §4.7).
func (w *binLevels) nested(t ir.TypeRef) int { return binBelow(max(1, w.typ(t.Elem))) }

// record is a record value and what its class holds.
func (w *binLevels) record(t ir.TypeRef) int {
	rec, ok := t.Named.(*ir.Record)
	if !ok {
		return binUnbounded()
	}
	return binBelow(w.class(rec, rec.Fields, rec.Methods))
}

// caseType is a value of a case type and what its case holds.
func (w *binLevels) caseType(t ir.TypeRef) int {
	if t.Case == nil {
		return binUnbounded()
	}
	return binBelow(w.class(t.Case, t.Case.Fields, t.Case.Methods))
}

// variant is a variant value and each of its cases.
func (w *binLevels) variant(t ir.TypeRef) int {
	v, ok := t.Named.(*ir.Variant)
	if !ok {
		return binUnbounded()
	}
	n := 0
	for _, c := range v.Cases {
		n = max(n, binBelow(w.class(c, c.Fields, c.Methods)))
	}
	return binBelow(n)
}

// dependent is a dependent value and each of its arms' values.
func (w *binLevels) dependent(t ir.TypeRef) int {
	d, ok := t.Named.(*ir.Dependent)
	if !ok {
		return binUnbounded()
	}
	return binBelow(w.once(d, func() int {
		n := 0
		for _, br := range d.Branches {
			n = max(n, w.typ(&br.Type))
		}
		return n
	}))
}

// class is the levels below a record or case: each field's value, and each stored export fn a level above its parameters and its result (a lookup's domain keys and cells); an input field and a translated fn have no byte in the file (WIRE.md §5.11), as ir's walks of held classes skip them.
func (w *binLevels) class(key any, fields []*ir.Field, fns []*ir.ExportFn) int {
	return w.once(key, func() int {
		n := 0
		for _, f := range fields {
			if f.Input == nil {
				n = max(n, w.typ(&f.Type))
			}
		}
		for _, fn := range fns {
			if fn.Kind == ir.FnTranslated {
				continue
			}
			m := w.typ(&fn.Result)
			for _, p := range fn.Params {
				m = max(m, w.typ(&p.Type))
			}
			n = max(n, binBelow(m))
		}
		return n
	})
}

// once is what walk finds below key, walked once: binUnbounded when key is met again on its own path.
func (w *binLevels) once(key any, walk func() int) int {
	if w.on[key] {
		return binUnbounded()
	}
	if n, ok := w.done[key]; ok {
		return n
	}
	w.on[key] = true
	n := walk()
	delete(w.on, key)
	w.done[key] = n
	return n
}

// binNests reports a value the emit reads whose data can nest past level 512 (BINARY.md §7): a row is level 1 and spans at most binLevels' bound. Only then does a reader enter each level with Push; in any other reader no value reaches level 513, so no value can be refused for its depth. It is walked once.
func (g *gen) binNests() bool {
	if g.walked {
		return g.nests
	}
	g.walked = true
	w := &binLevels{on: map[any]bool{}, done: map[any]int{}}
	for _, v := range g.names.Emitted() {
		rec, ok := ir.GoRootClass(v).(*ir.Record)
		if !ok || binBelow(w.class(rec, rec.Fields, rec.Methods)) > binwire.MaxDepth {
			g.nests = true
		}
	}
	return g.nests
}

// binPush enters a value one level down when the emit's data can nest past level 512 (binNests).
func (g *gen) binPush(sb *strings.Builder) { sb.WriteString(g.binPushText()) }

// binPop leaves the value binPush entered.
func (g *gen) binPop(sb *strings.Builder) { sb.WriteString(g.binPopText()) }

// binPushText is the statement entering a value one level down, "" when the emit's data cannot nest past level 512.
func (g *gen) binPushText() string {
	if !g.binNests() {
		return ""
	}
	return fmt.Sprintf(binPushFormat, g.lc.R)
}

// binPopText is the statement leaving the value binPushText entered, "" when it enters none.
func (g *gen) binPopText() string {
	if !g.binNests() {
		return ""
	}
	return fmt.Sprintf(binPopFormat, g.lc.R)
}
