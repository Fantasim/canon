package binwire

import (
	"fmt"
	"math/bits"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// count is a collection's count: at most 16,777,215 and at most the bytes left in its row, times perByte (8 for a list of Bool or optional elements), else `count` (BINARY.md §6.3); nothing is allocated by it before.
func (d *decoder) count(perByte int) (int, int, error) {
	u, at, err := d.cur.uvarint()
	if err != nil {
		return 0, at, err
	}
	if (u > MaxCount || u > toUint64(int64(d.cur.left()*perByte))) && kept(vCount) {
		return 0, at, refuseAt(vCount, int64(at))
	}
	d.noteItem(at, lsCount, toInt64(u))
	return int(toInt64(u)), at, nil
}

// perByteOf is how many elements of t one byte can hold: 8 for Bool or optional elements, written as bits.
func perByteOf(t *ir.TypeRef) int {
	if t.Kind == types.Bool || t.Kind == types.Optional {
		return bitsPerByte
	}
	return 1
}

// list is a list or keyed list inside a value: its count, its elements, a keyed list's repeats after each whole element (`keyRepeat`), then its count refinement (BINARY.md §4.7, §6.3).
func (d *decoder) list(t *ir.TypeRef) (Node, error) {
	n, at, err := d.count(perByteOf(t.Elem))
	if err != nil {
		return Node{}, err
	}
	node := Node{form: formList, n: int64(n)}
	var keyed *keyedList
	if t.KeyedBy != nil {
		keyed = &keyedList{at: keyedIndex(t), keys: make([]keyOf, 0, n), starts: make([]int, 0, n)}
	}
	d.push(LevelElem)
	err = d.elems(t.Elem, n, &node, keyed)
	d.pop()
	if err == nil && keyed != nil {
		err = keyed.repeatBefore(nil)
	}
	if err != nil {
		return Node{}, err
	}
	return node, d.refineLength(t, at, int64(n), vElementCount)
}

// keyedList collects a keyed list's element keys, at the index of its key field, with each element's first byte.
type keyedList struct {
	at     int
	keys   []keyOf
	starts []int
}

func (k *keyedList) compare(a, b int) int { return compareKeys(k.keys[a], k.keys[b]) }

// elems reads n values of t as list elements into node, after any kids it holds (BINARY.md §4.7): a Bool bit set; for `T?` a presence bit set then each present value as a T; otherwise each value, one level down. Each value takes a byte, so no more are allocated than the bytes left (a lookup's cells are counted by no byte, §7). A keyed list's repeat among the elements read is judged before a later element's failure.
func (d *decoder) elems(t *ir.TypeRef, n int, node *Node, keyed *keyedList) error {
	if t.Kind == types.Bool {
		set, at, err := d.cur.bitSet(n)
		node.elem, node.s = elemBool, string(set)
		d.noteItem(at, lsBits, int64(n))
		if n > 0 {
			d.noteNoneArgs(t.NoneArgs, at)
		}
		return err
	}
	opt, inner := optionalOf(t)
	present := n
	var set []byte
	if opt {
		bits, at, err := d.cur.bitSet(n)
		if err != nil {
			return err
		}
		set, node.elem, node.s = bits, elemOpt, string(bits)
		present = popCount(set)
		d.noteItem(at, lsPresenceBits, int64(n))
	}
	node.kids = slices.Grow(node.kids, min(present, d.cur.left()))
	for i := range n {
		if opt && !bitAt(set, i) {
			continue
		}
		start := d.cur.pos
		v, err := d.child(inner, indexStep(i))
		if err == nil && keyed != nil {
			err = keyed.add(v, start)
		}
		if err != nil {
			return keyed.repeatBefore(err)
		}
		node.kids = append(node.kids, v)
	}
	return nil
}

// add records element v's key and its first byte.
func (k *keyedList) add(v Node, start int) error {
	key, ok := nodeKey(fieldOf(v, k.at))
	if !ok {
		return fmt.Errorf(fmtAt, ErrInternal, whyKeys)
	}
	k.keys, k.starts = append(k.keys, key), append(k.starts, start)
	return nil
}

// repeatBefore is the first repeat among the elements read before err, which comes first in decode order; err
// otherwise.
func (k *keyedList) repeatBefore(err error) error {
	if k == nil {
		return err
	}
	if i := firstRepeat(len(k.keys), k.compare); i >= 0 && kept(vKeyRepeat) {
		return refuseAt(vKeyRepeat, int64(k.starts[i]))
	}
	return err
}

// fieldOf is the non-input field at index at of a record node, none for another node.
func fieldOf(n Node, at int) Node {
	if n.form != formRecord || at < 0 || at >= len(n.kids) {
		return noneNode()
	}
	return n.kids[at]
}

// popCount is the number of set bits of b.
func popCount(b []byte) int {
	n := 0
	for _, x := range b {
		n += bits.OnesCount8(x)
	}
	return n
}

// firstRepeat is the lowest index of an item equal to an earlier one, −1 for none, in O(n log n) by a stable sort, never a hash (BINARY.md §7).
func firstRepeat(n int, compare func(a, b int) int) int {
	idx := identity(n)
	slices.SortStableFunc(idx, compare)
	first := noIndex
	for i := 1; i < n; i++ {
		if compare(idx[i-1], idx[i]) == 0 && (first < 0 || idx[i] < first) {
			first = idx[i]
		}
	}
	return first
}

// mapValue is a map or dependent map: its count, its keys in order (each read, then its refinement, then not a repeat, `keyRepeat`), its values as list elements, then its count refinement (BINARY.md §4.8, §6.3).
func (d *decoder) mapValue(t *ir.TypeRef) (Node, error) {
	n, at, err := d.count(1)
	if err != nil {
		return Node{}, err
	}
	node := Node{form: formMap, n: int64(n), kids: make([]Node, 0, n+n)}
	keys := &mapKeys{texts: make([]string, 0, n), starts: make([]int, 0, n)}
	d.push(LevelKey)
	for range n {
		start := d.cur.pos
		k, err := d.child(t.Key, keyStep())
		if err != nil {
			d.pop()
			return Node{}, keys.repeatBefore(err)
		}
		keys.add(k, start)
		node.kids = append(node.kids, k)
	}
	d.pop()
	if err := keys.repeatBefore(nil); err != nil {
		return Node{}, err
	}
	d.push(LevelValue)
	err = d.elems(t.Elem, n, &node, nil)
	d.pop()
	if err != nil {
		return Node{}, err
	}
	return node, d.refineLength(t, at, int64(n), vElementCount)
}

// nestedTable is a table inside a value: its count, its retired bits, its keys (each not a repeat, `keyRepeat`), then its records, all in entry order; it is never coded (BINARY.md §4.7).
func (d *decoder) nestedTable(t *ir.TypeRef) (Node, error) {
	n, _, err := d.count(1)
	if err != nil {
		return Node{}, err
	}
	retired, bitsAt, err := d.cur.bitSet(n)
	if err != nil {
		return Node{}, err
	}
	d.noteItem(bitsAt, lsRetired, int64(n))
	node := Node{form: formTable, n: int64(n), s: string(retired), kids: make([]Node, 0, n+n)}
	keys := &mapKeys{texts: make([]string, 0, n), starts: make([]int, 0, n)}
	d.push(LevelElem)
	defer d.pop()
	for i := range n {
		start := d.cur.pos
		k, err := d.tableKey(i)
		if err != nil {
			return Node{}, keys.repeatBefore(err)
		}
		keys.add(k, start)
		node.kids = append(node.kids, k)
	}
	if err := keys.repeatBefore(nil); err != nil {
		return Node{}, err
	}
	for i := range n {
		r, err := d.child(t.Elem, indexStep(i))
		if err != nil {
			return Node{}, err
		}
		node.kids = append(node.kids, r)
	}
	return node, nil
}

// tableKey is a nested table's key i, a String one level below the table (BINARY.md §7).
func (d *decoder) tableKey(i int) (Node, error) {
	err := d.down(indexStep(i), nil)
	defer d.up()
	if err != nil {
		return Node{}, err
	}
	s, at, err := d.cur.text()
	n := Node{form: formStr, s: s}
	d.noteNode(at, n)
	return n, err
}

// mapKeys are a map's keys as their dumps, which differ exactly when the keys do, with each key's first byte.
type mapKeys struct {
	texts  []string
	starts []int
}

func (k *mapKeys) add(n Node, start int) {
	k.texts, k.starts = append(k.texts, DumpNode(n)), append(k.starts, start)
}

func (k *mapKeys) compare(a, b int) int { return strings.Compare(k.texts[a], k.texts[b]) }

// repeatBefore is the first repeat among the keys read before err, else err.
func (k *mapKeys) repeatBefore(err error) error {
	if i := firstRepeat(len(k.texts), k.compare); i >= 0 && kept(vKeyRepeat) {
		return refuseAt(vKeyRepeat, int64(k.starts[i]))
	}
	return err
}
