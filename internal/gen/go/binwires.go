package gogen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// binUnsetKey reports a ref of type t that a reader of class may leave holding no member until its row is judged: a key held as another package's closed id that the reader looks up in a key column, the file's own or a snapshot value's (binFind). Such a key is parsed and its failure kept for no refusal: a key of that column no member has leaves its slot holding the id's first member until the row the key names, whose own key is no member either, is refused (`unknownValue`, BINARY.md §6.3; DECISIONS 689's order changes in BIN-HELDCHAIN). Every comparison made before, with the other keys of its map or keyed list (`keyRepeat`), with its head's key (`keyField`) and with a literal union's literals (`literal`), is made on the wire text just read, never on the slot: its read hands the text over (binWireFields, binKeyChild, binKeyValue).
func (g *gen) binUnsetKey(t ir.TypeRef, class any) bool {
	if t.Kind != types.Ref || t.Ref == nil {
		return false
	}
	leaf := ir.RefLeaf(t)
	if leaf.Coded != nil || !g.idRef(leaf) {
		return false
	}
	check, _ := g.names.RefCheck(t.Ref, class)
	return check != ir.GoRefUnchecked
}

// binWireFields are the fields of rec, a record of this package, that key a keyed list a value or class of the emit holds and that its reader may leave holding no member, in declaration order: its reader writes the wire text of field i of them to wires[i] when its caller gives wires.
func (g *gen) binWireFields(rec *ir.Record) []*ir.Field {
	if g.wires == nil {
		g.wires = g.keyedWireFields()
	}
	return g.wires[rec]
}

// binWireIndex is f's place in binWireFields of rec, -1 for none.
func (g *gen) binWireIndex(rec *ir.Record, f *ir.Field) int {
	if rec == nil {
		return -1
	}
	return slices.Index(g.binWireFields(rec), f)
}

// binTakesWires reports a class whose reader, and each part of it, takes wires.
func (g *gen) binTakesWires(class any) bool {
	rec, ok := class.(*ir.Record)
	return ok && rec.Pkg == g.p.Name && len(g.binWireFields(rec)) > 0
}

// keyedWireFields finds binWireFields of every record of this package: the key fields binUnsetKey holds of the keyed lists the emitted values are and the package's classes hold, through elements, map keys and values, optionals and dependent arms; another package's class holds no record of this one.
func (g *gen) keyedWireFields() map[*ir.Record][]*ir.Field {
	keys := map[*ir.Field]bool{}
	note := func(t ir.TypeRef) {
		if t.Kind != types.List || t.KeyedBy == nil || t.Elem == nil {
			return
		}
		rec, ok := g.sub(t.Elem).Named.(*ir.Record)
		if kf := g.keyField(t); ok && rec.Pkg == g.p.Name && g.binUnsetKey(kf.Type, rec) {
			keys[kf] = true
		}
	}
	held := binHeldTypes(g.p.Types)
	for _, v := range g.emitted {
		held = append(held, v.Type)
	}
	seen := map[*ir.Dependent]bool{}
	for _, t := range held {
		binEachType(t, seen, note)
	}
	out := map[*ir.Record][]*ir.Field{}
	for _, t := range g.p.Types {
		if rec, ok := t.(*ir.Record); ok {
			out[rec] = slices.DeleteFunc(slices.Clone(rec.Fields), func(f *ir.Field) bool { return !keys[f] })
		}
	}
	return out
}

// binHeldTypes are the types the classes of ts hold: each record's and case's fields and stored or lookup results.
func binHeldTypes(ts []ir.Type) []ir.TypeRef {
	var out []ir.TypeRef
	for _, t := range ts {
		switch x := t.(type) {
		case *ir.Record:
			out = binBodyTypes(out, x.Fields, x.Methods)
		case *ir.Variant:
			for _, c := range x.Cases {
				out = binBodyTypes(out, c.Fields, c.Methods)
			}
		}
	}
	return out
}

// binBodyTypes is out with the types of fields and the results of the fns a reader reads.
func binBodyTypes(out []ir.TypeRef, fields []*ir.Field, fns []*ir.ExportFn) []ir.TypeRef {
	for _, f := range fields {
		out = append(out, f.Type)
	}
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated {
			out = append(out, fn.Result)
		}
	}
	return out
}

// binEachType calls visit on t and on every type a value of t holds in its own reader: elements, keys, and each arm of a dependent type once.
func binEachType(t ir.TypeRef, seen map[*ir.Dependent]bool, visit func(ir.TypeRef)) {
	visit(t)
	if t.Elem != nil {
		binEachType(*t.Elem, seen, visit)
	}
	if t.Key != nil && t.Kind != types.Ref {
		binEachType(*t.Key, seen, visit)
	}
	d, ok := t.Named.(*ir.Dependent)
	if !ok || t.Kind != types.TypeApp || seen[d] {
		return
	}
	seen[d] = true
	for _, br := range d.Branches {
		binEachType(br.Type, seen, visit)
	}
}

// binKeyChild reads a value of t one level below, as binChild does, with its key's wire text when binUnsetKey holds it, "" otherwise.
func (g *gen) binKeyChild(sb *strings.Builder, t ir.TypeRef, at binAt) (x, text string) {
	if !g.binUnsetKey(t, at.class) {
		return g.binChild(sb, t, at), ""
	}
	fmt.Fprintf(sb, binPushFormat, g.lc.R)
	x, text = g.binKeyValue(sb, t, at)
	fmt.Fprintf(sb, binPopFormat, g.lc.R)
	return x, text
}

// binKeyValue reads a value of t, as binValue does, with its key's wire text when binUnsetKey holds it, "" otherwise.
func (g *gen) binKeyValue(sb *strings.Builder, t ir.TypeRef, at binAt) (x, text string) {
	if !g.binUnsetKey(t, at.class) {
		return g.binValue(sb, t, at), ""
	}
	g.binNoneArgs(sb, t.NoneArgs, at, "")
	k := g.binRefRead(sb, t, at, false)
	if k.text == "" {
		g.failf(ErrMalformed, binNoWireFormat, g.at)
	}
	return k.stored, k.text
}

// binKeepWire hands the wire text of a key field binWireFields holds to the reader's caller, when it gives wires.
func (g *gen) binKeepWire(sb *strings.Builder, s *slot, k binKey, at binAt) {
	rec, _ := at.class.(*ir.Record)
	i := g.binWireIndex(rec, s.src)
	if i < 0 {
		return
	}
	if k.text == "" {
		g.failf(ErrMalformed, binNoWireFormat, g.at)
		return
	}
	wires := g.local(localWires)
	fmt.Fprintf(sb, ifOpenFormat, wires+binDiffers+nilLit)
	fmt.Fprintf(sb, cellStoreFormat, wires+lbracket+strconv.Itoa(i)+rbracket, k.text)
	sb.WriteString(closeBrace)
}

// binWiresLocal declares, for the reader of rec's values, the wire texts their reader fills, "" when it takes none.
func (g *gen) binWiresLocal(sb *strings.Builder, rec *ir.Record) string {
	if !g.binTakesWires(rec) {
		return ""
	}
	w := g.temp(tempKey)
	fmt.Fprintf(sb, binMakeFormat, w, goString, strconv.Itoa(len(g.binWireFields(rec))))
	return w
}

// binWiresParam is the parameter of a reader of class, and of each part of it, receiving wires: nil, or the texts it fills; "" for a reader taking none.
func (g *gen) binWiresParam(class any) string {
	if !g.binTakesWires(class) {
		return ""
	}
	return g.local(localWires) + space + lbracket + rbracket + goString
}

// binTexts are the wire texts of a keyed list's keys: the local listing them, "" when its key field is none of binWireFields, and that field's place there.
type binTexts struct {
	list string
	at   int
}

// binWireTexts declares the list of the wire texts of up to n keys of a keyed list of rec keyed by kf, when kf is one of rec's binWireFields.
func (g *gen) binWireTexts(sb *strings.Builder, rec *ir.Record, kf *ir.Field, n string) binTexts {
	i := g.binWireIndex(rec, kf)
	if i < 0 {
		return binTexts{}
	}
	list := g.temp(tempKey)
	fmt.Fprintf(sb, binMakeCapFormat, list, goString, n)
	return binTexts{list: list, at: i}
}
