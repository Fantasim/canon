package progen_test

import (
	"fmt"
	"strings"
)

// fkind is the kind of a formula value: CONFORMANCE.md §2.1's scalars.
type fkind uint8

const (
	fkInt fkind = iota
	fkFloat
	fkBool
	fkDur
	fkString
	fkEnum
	fkF32
)

// ftype is a declared type: its kind, its enum, and the sized type or range refinement an
// integer carries, which a storage point checks; a list parameter's is its element's, with the
// element count refinement cnt (clo..=chi); a Float32's range refinement is f32Ranges[f32r-1].
type ftype struct {
	kind     fkind
	enum     int
	sized    string
	ranged   bool
	lo, hi   int64
	list     bool
	cnt      bool
	clo, chi int64
	f32r     int
}

// base is the type an expression computes in: a refinement is checked only where it is stored.
func (t ftype) base() ftype { return ftype{kind: t.kind, enum: t.enum, list: t.list} }

// elem is a list type's element type, its refinement included.
func (t ftype) elem() ftype {
	return ftype{kind: t.kind, enum: t.enum, sized: t.sized, ranged: t.ranged, lo: t.lo, hi: t.hi}
}

// fvar is a name in scope, a parameter, a field read (`self.f`) or a let, and its type; tag is
// the construct a read of it is (a nested path, a precomputed method).
type fvar struct {
	name string
	ty   ftype
	tag  string
}

// fnode is one expression node. A node with a unit is a shrink unit: dropped, it renders as
// alt. format holds one %s per kid; a leaf's format is its text.
type fnode struct {
	unit      int
	tag       string   // the construct it is, counted by the coverage judge
	more      []string // the other constructs it holds (a template's parts and specs)
	dflt      *fnode   // a ??'s default
	callee    *ffn     // the fn a call calls
	ty        ftype
	format    string
	kids      []*fnode
	alt       *fnode
	decl      ftype  // a variable's declared type, its refinement included
	joinAt    int    // one plus the first kid a join types alike (refit), 0 for none
	logic     string // the operator of an and/or chain (prodLogic)
	anchored  bool   // TYPES.md §5.1: not context-dependent, so an operator beside it is typed
	unclamped bool   // a call that passes its arguments unclamped (ADR-0028 §9.9 row 100)
}

// text renders n, every dropped unit replaced by its alternative.
func (n *fnode) text(keep []bool) string {
	if n.unit >= 0 && !keep[n.unit] {
		return n.alt.text(keep)
	}
	if len(n.kids) == 0 {
		return n.format
	}
	args := make([]any, len(n.kids))
	for i, k := range n.kids {
		args[i] = k.text(keep)
	}
	return fmt.Sprintf(n.format, args...)
}

// fstmt is a body statement: a let or a var (bound), an assignment (target, op, expr), an early
// return (cond, expr), a guarded break or continue (cond, jump), a for (loop), a match (scrut,
// arms), or the final return (expr; other when an if/else, cond2 and expr2 when an else if).
type fstmt struct {
	unit        int
	tag         string
	bound       *fvar
	typed       bool
	isVar       bool
	target      string
	op          string
	jump        string
	loop        *floop
	scrut       string
	arms        []farm
	cond, cond2 *fnode
	expr, expr2 *fnode
	other       *fnode
}

// floop is a for: its binder, its header after `in`, its body.
type floop struct {
	binder, head string
	body         []fstmt
}

// farm is an arm of a match statement: its patterns as written, its block.
type farm struct {
	pats string
	body []fstmt
}

// ffn is an export fn: a package-level function, a method of the record, or a lookup (every
// parameter finite); callees index pkg.fns.
type ffn struct {
	name    string
	method  bool
	pre     bool // a precomputed method: no parameter, computed for each receiver at build time
	lookup  bool
	params  []fvar
	result  ftype
	body    []fstmt
	last    fstmt
	callees []int
	work    int  // an upper bound of CONFORMANCE.md §2.5's work, which a caller's loop multiplies
	looped  bool // a for over a ranged parameter, here or in a callee: its work trusts the range
}

type fenum struct {
	name    string
	ordered bool
	members []string
}

// fcall is one test call: a unit, the fn it calls, the receiver of a method, its arguments.
type fcall struct {
	unit int
	fn   int
	recv int
	args []string
}

// fpkg is one generated package: one case of the suite.
type fpkg struct {
	name      string
	num       int    // its case
	seed      uint64 // its case's seed
	enums     []fenum
	fields    []ffield
	sub       []fvar     // the fields of the nested record, when a field holds one
	pre       []*ffn     // the record's precomputed methods
	recvs     [][]string // each test receiver's field values, in field order ("" leaves one out)
	rows      []fvar     // the fields of the table's record
	items     []fvar     // the fields of the keyed list's record, its key first
	colls     []fcoll
	fns       []*ffn
	calls     []fcall
	units     int
	declUnits []int // a unit per enum, the record's and its receivers', then the collections', which shrinking may drop
	fnUnits   []int // a unit per fn, which shrinking may drop
}

// typeText is t as Canon writes it.
func (p *fpkg) typeText(t ftype) string {
	switch {
	case t.list && t.cnt:
		return fmt.Sprintf("[%s](%d..=%d)", p.typeText(t.elem()), t.clo, t.chi)
	case t.list:
		return "[" + p.typeText(t.elem()) + "]"
	case t.kind == fkEnum:
		return p.enums[t.enum].name
	case t.f32r > 0:
		return fkindNames[fkF32] + f32Ranges[t.f32r-1].text()
	case t.sized != "":
		return t.sized
	case t.ranged:
		return fmt.Sprintf("Int(%d..=%d)", t.lo, t.hi)
	}
	return fkindNames[t.kind]
}

// fkindNames are the Canon names of the kinds but enums.
var fkindNames = map[fkind]string{fkInt: "Int", fkFloat: "Float", fkBool: "Bool", fkDur: "Duration", fkString: "String", fkF32: "Float32"}

// source renders the package, keeping the fns only lists (all when nil) and the units keep
// marks.
func (p *fpkg) source(only map[int]bool, keep []bool) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "/// Generated by TestFormulas.\npackage %s\n", p.name)
	for k, e := range p.enums {
		if !keep[p.declUnits[k]] {
			continue
		}
		ord := ""
		if e.ordered {
			ord = " ordered"
		}
		fmt.Fprintf(&b, "\n/// %s.\nenum %s%s { %s }\n", e.name, e.name, ord, strings.Join(e.members, ", "))
	}
	if len(p.fields) > 0 && keep[p.declUnits[len(p.enums)]] {
		p.writeRecord(&b, only, keep)
	}
	if keep[p.declUnits[len(p.enums)+1]] {
		p.writeColls(&b)
	}
	for i, f := range p.fns {
		if !f.method && p.written(i, only, keep) {
			p.writeFn(&b, f, "", keep)
		}
	}
	p.writeTest(&b, only, keep)
	fmt.Fprintf(&b, emitGo, p.name)
	if !p.readsPre(only, keep) {
		fmt.Fprintf(&b, emitCpp, p.name)
	}
	fmt.Fprintf(&b, emitTS, p.name)
	return []byte(b.String())
}

func (p *fpkg) writeFn(b *strings.Builder, f *ffn, in string, keep []bool) {
	params := make([]string, 0, len(f.params)+1)
	if f.method || f.pre {
		params = append(params, "self")
	}
	for _, v := range f.params {
		params = append(params, v.name+": "+p.typeText(v.ty))
	}
	fmt.Fprintf(b, "\n%s/// %s.\n%sexport fn %s(%s) -> %s {\n", in, f.name, in, f.name, strings.Join(params, ", "), p.typeText(f.result))
	b.WriteString(p.blockText(f.body, in+"  ", keep))
	b.WriteString(p.stmtText(f.last, in+"  ", keep))
	b.WriteString(in + "}\n")
}

// writeTest writes the test block: the receivers, then each kept call of a written fn as an
// `expect … passes`, whose call becomes a test vector.
func (p *fpkg) writeTest(b *strings.Builder, only map[int]bool, keep []bool) {
	b.WriteString("\ntest \"calls\" {\n")
	for i, r := range p.recvs {
		if !keep[p.declUnits[len(p.enums)]] {
			break
		}
		var parts []string
		for k, f := range p.fields {
			if r[k] != "" {
				parts = append(parts, f.name+": "+r[k])
			}
		}
		fmt.Fprintf(b, "  let %s%d: %s = { %s }\n", formulaRecv, i, formulaRecord, strings.Join(parts, ", "))
	}
	for _, c := range p.calls {
		if !keep[c.unit] || !p.written(c.fn, only, keep) {
			continue
		}
		f := p.fns[c.fn]
		callee := f.name
		if f.method {
			callee = fmt.Sprintf("%s%d.%s", formulaRecv, c.recv, f.name)
		}
		fmt.Fprintf(b, "  expect %s(%s) passes\n", callee, strings.Join(c.args, ", "))
	}
	b.WriteString("}\n")
}

// written tells fn i written: only names it (or is nil) and shrinking kept it.
func (p *fpkg) written(i int, only map[int]bool, keep []bool) bool {
	return (only == nil || only[i]) && keep[p.fnUnits[i]]
}

// all is a keep mask that keeps every unit of p.
func (p *fpkg) all() []bool {
	keep := make([]bool, p.units)
	for i := range keep {
		keep[i] = true
	}
	return keep
}
