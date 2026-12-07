package binwire

import (
	"errors"
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// Held names the tables whose closed ids a reader holds, by `<package>.<let>`, each with its entry keys as the wire text a ref to it carries in JSON (BINARY.md §6.3, WIRE.md §5.9): a table not named is not looked up, nil names none, a table named with no key refuses every key.
type Held map[string]map[string]bool

// Decode is the checked reference decoder of a binary data file of value v (BINARY.md §6): every step in §6's total order, the first failure a *RefusalError (E8154); fns are the package's stored functions when v is its `$fns` carrier, else nil; a non-coded ref into a table held names is `unknownValue` when held lacks its key.
func Decode(file []byte, v *ir.Value, fns []*ir.ExportFn, held Held) (*Doc, error) {
	return decode(reading{file: file, n: int64(len(file)), v: v, fns: fns, held: held})
}

// reading is what one decode reads: the file and the length it claims (a test claims a length no slice is made of), the value, its carried fns, the held tables, and the listing that records each item when it is not nil.
type reading struct {
	file []byte
	n    int64
	v    *ir.Value
	fns  []*ir.ExportFn
	held Held
	list *listing
}

// decode is Decode of what r reads.
func decode(r reading) (*Doc, error) {
	if r.v == nil {
		return nil, fmt.Errorf(fmtAt, ErrInternal, whyValue)
	}
	d := &decoder{file: r.file, n: r.n, v: r.v, fns: storedFns(r.fns), held: r.held, listed: r.list, plans: plans{}}
	d.home = homeOf(r.v)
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
	lastTag int
	lastKey int
	level   int
	site    site
	path    []step
	plans   plans
}

// site is where the current value stands, statically (BINARY.md §6.5): its owner, its field and the levels below it.
type site struct {
	owner, field string
	levels       []Level
}

func (s site) text() string { return SiteOf(s.owner, s.field, s.levels) }

// read is BINARY.md §6.4's whole read: the head, then every chunk in ascending order.
func (d *decoder) read() error {
	if err := d.readHead(); err != nil {
		return err
	}
	return d.readChunks()
}

// homeOf is the package v's sites are written in (BINARY.md §6.5): a table's or keyed list's own, from an entry's identity, else the package its identifier names (FINGERPRINT.md §2.2).
func homeOf(v *ir.Value) string {
	if pkg, ok := entryPkg(v); ok {
		return pkg
	}
	name := schemaName(v.Schema)
	if root := rootNamed(&v.Type); root != "" {
		return trimLast(name, root)
	}
	return trimLast(name, v.Name)
}

// rootNamed is the name of the named type v's identifier is named by (FINGERPRINT.md §2.2 rules 1-3), "" for none.
func rootNamed(t *ir.TypeRef) string {
	if _, base := optionalOf(t); base.Kind == types.List || base.Kind == types.Table {
		t = base.Elem
	}
	if _, base := optionalOf(t); base != nil {
		t = base
	}
	switch n := t.Named.(type) {
	case *ir.Record:
		return n.Name
	case *ir.Variant:
		return n.Name
	case *ir.Enum:
		return n.Name
	}
	return ""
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
	if d.level > MaxDepth && (t == nil || !ir.ZeroSize(t)) {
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
