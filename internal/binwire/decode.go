package binwire

import (
	"errors"
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
)

// Held names the tables whose closed ids a reader holds, and the load.defines tables whose values it holds, by `<package>.<let>`, each with its entry keys as the wire text a ref to it carries in JSON (BINARY.md §6.3, WIRE.md §5.9): a ref whose chain ends at a table named, or into one, is looked up there (DECISIONS 689), the file's own value never; a table not named is not looked up, nil names none, a table named with no key refuses every key. A ref into a load.defines table is looked up only where a Go or C++ loader reads the define's value: a field's own, a list field's elements, a dependent arm's (CODEGEN.md §5.8, §5.6).
type Held map[string]map[string]bool

// Decode is the checked reference decoder of a binary data file of value v of package p (BINARY.md §6): every step in §6's total order, the first failure a *RefusalError (E8154); the package functions are p's when v is p.FnsValue; a ref whose chain ends at a table held names, or into one, is `unknownValue` when held lacks its key.
func Decode(file []byte, p *ir.Package, v *ir.Value, held Held) (*Doc, error) {
	return decode(reading{file: file, n: int64(len(file)), p: p, v: v, held: held})
}

// reading is what one decode reads: the file and the length it claims (a test claims a length no slice is made of), the package and its value, the held tables, the collections of other files its refs are looked up in (Reader.Across; nil for Decode), the listing that records each item when it is not nil, and whether it reads in Verdict's TypeScript mode.
type reading struct {
	file   []byte
	n      int64
	p      *ir.Package
	v      *ir.Value
	held   Held
	across Held
	list   *listing
	ts     bool
}

// decode is Decode of what r reads.
func decode(r reading) (*Doc, error) {
	if r.p == nil || r.v == nil {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyValue)
	}
	var fns []*ir.ExportFn
	if r.v.Name == r.p.FnsValue {
		fns = storedFns(r.p.Fns)
	}
	d := &decoder{file: r.file, n: r.n, v: r.v, fns: fns, held: r.held, across: r.across, home: r.p.Name, listed: r.list, plans: plans{}, ts: r.ts}
	d.doc = &Doc{v: r.v, fns: d.fns}
	err := d.read()
	var refusal *RefusalError
	if errors.As(err, &refusal) {
		refusal.label = r.v.Name
	}
	if err != nil {
		return nil, err
	}
	return d.doc, nil
}

// decoder reads one file: the head's facts once read, the row being read (cur, level, site, path) and the Doc it
// fills.
type decoder struct {
	file    []byte
	n       int64
	v       *ir.Value
	fns     []*ir.ExportFn
	held    Held
	across  Held
	home    string
	listed  *listing
	doc     *Doc
	kind    byte
	h, r    int
	ends    []int
	crcs    []int64
	col     keyColumn
	order   []int
	cur     cursor
	keyAt   int
	deps    []depRead
	binds   [][]*ir.Source
	lastKey int
	level   int
	site    site
	path    []step
	plans   plans
	ts      bool
	define  bool // the value read is one a define value getter reads: its refs into a load.defines table are looked up (CODEGEN.md §5.8)
}

// site is where the current value stands, statically (BINARY.md §6.5): its owner, its field and the levels below it; big when TypeScript holds its integers as bigints (CODEGEN.md §4.1: its field's or fn's @ts(bigint), a ref's key's).
type site struct {
	owner, field string
	levels       []Level
	big          bool
}

func (s site) text() string { return SiteOf(s.owner, s.field, s.levels) }

// read is BINARY.md §6.4's whole read: the head, then every chunk in ascending order.
func (d *decoder) read() error {
	if err := d.readHead(); err != nil {
		return err
	}
	return d.readChunks()
}

// child reads a value of t one level below the current one (BINARY.md §7) at the path step s.
func (d *decoder) child(t *ir.TypeRef, s step) (Node, error) {
	err := d.down(s, t)
	defer d.up()
	if err != nil {
		return Node{}, err
	}
	return d.value(t)
}

// down enters a value of t one level below the current one at step s: at level 513 it is `depth` before its first
// item, unless it has no byte of its own (a nil t always has one). up leaves it.
func (d *decoder) down(s step, t *ir.TypeRef) error {
	d.level++
	d.path = append(d.path, s)
	if d.level > MaxDepth && (t == nil || !ir.ZeroSize(t)) && kept(vDepth) {
		return refuseAt(vDepth, int64(d.cur.pos))
	}
	return nil
}

func (d *decoder) up() {
	d.level--
	d.path = d.path[:len(d.path)-1]
}

// push adds a level to the current site; pop removes it.
func (d *decoder) push(l Level) { d.site.levels = append(d.site.levels, l) }

func (d *decoder) pop() { d.site.levels = d.site.levels[:len(d.site.levels)-1] }

// enter makes owner.field the current site, no level below it, and is the outer site, which leave restores.
func (d *decoder) enter(owner, field string) site {
	outer := d.site
	d.site = site{owner: owner, field: field, levels: outer.levels[len(outer.levels):]}
	return outer
}

func (d *decoder) leave(outer site) { d.site = outer }

// ownerName is a record's or variant's name in a site: bare in the value's package, else qualified (BINARY.md §6.5).
func (d *decoder) ownerName(pkg, name string) string {
	if pkg == d.home || pkg == "" {
		return name
	}
	return pkg + siteDot + name
}
