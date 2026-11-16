package value

import (
	"hash/maphash"
	"maps"
	"math"
	"slices"
	"sync"
)

// keyIndex finds a map's keys by a hash of their value (DECISIONS 199): the positions of the
// keys of each hash for the first n keys of owner, below base.n in base (DECISIONS 552), and the
// sum of its first summed entries' hashes.
type keyIndex struct {
	owner   *Map
	n       int
	base    *frozenKeys
	buckets map[keyHash][]int
	summed  int
	sum     uint64
}

// frozenKeys is the part of a key index the copies of a map share, never written once made:
// the positions below n of the keys of each hash (DECISIONS 552).
type frozenKeys struct {
	n       int
	buckets map[keyHash][]int
}

// indexLocks guard the maps' key indexes, a map taking the lock its pointer hashes to: a
// value may be read from several goroutines.
var indexLocks [indexStripes]sync.Mutex

// stripeSeed and hashSeed seed the lock a map takes and the hashes of Hash; both only group
// values in memory, so no output depends on them.
var (
	stripeSeed = maphash.MakeSeed()
	hashSeed   = maphash.MakeSeed()
)

// keyKind is the kind of a key's hash; values of different kinds are never equal.
type keyKind uint8

// keyHash is a key's hash, equal for equal keys of every key type of TYPES.md §9.2.
type keyHash struct {
	kind  keyKind
	n     int64
	bits  uint64
	s     string
	p     any
	owner *Record
}

// Lookup is the position of key k in v, -1 when it is not a key: only the keys of k's hash
// are compared, with equal, in insertion order; false once equal aborted (DECISIONS 199).
func (v *Map) Lookup(k Value, equal func(a, b Value) (bool, bool)) (int, bool) {
	for _, i := range v.candidates(k) {
		eq, ok := equal(v.Keys[i], k)
		if !ok {
			return -1, false
		}
		if eq {
			return i, true
		}
	}
	return -1, true
}

// candidates are the positions of the keys of k's hash, the index first brought up to date.
func (v *Map) candidates(k Value) []int {
	lock := v.lock()
	lock.Lock()
	defer lock.Unlock()
	ix := v.index()
	ix.complete(v)
	h := hashKey(k)
	own, shared := ix.buckets[h], []int(nil)
	if ix.base != nil {
		shared = ix.base.buckets[h]
	}
	switch {
	case len(shared) == 0:
		return own
	case len(own) == 0:
		return shared
	}
	return append(slices.Clip(shared), own...)
}

// complete indexes v's keys not yet indexed, each appended to a new array, so that no array a
// copy shares is ever written; the caller holds v's lock.
func (ix *keyIndex) complete(v *Map) {
	for ; ix.n < len(v.Keys); ix.n++ {
		h := hashKey(v.Keys[ix.n])
		ix.buckets[h] = append(slices.Clip(ix.buckets[h]), ix.n)
	}
}

// Replaced is a copy of v with the value at position i set to x, or key k appended with x when
// i is -1; v is unchanged. The copy starts from v's key index (DECISIONS 552).
func (v *Map) Replaced(i int, k, x Value) *Map {
	out := v.copied(i)
	if i < 0 {
		out.Keys, out.Vals = append(out.Keys, k), append(out.Vals, x)
	} else {
		out.Vals[i] = x
	}
	return out
}

// copied is v copied under its lock with the index the copy starts from, before its slot i
// changes: v's own completed, sharing its frozen part, merged first past indexOverlayMax own
// hashes; none when v has none of its own.
func (v *Map) copied(i int) *Map {
	lock := v.lock()
	lock.Lock()
	defer lock.Unlock()
	out := &Map{T: v.T, Keys: append([]Value(nil), v.Keys...), Vals: append([]Value(nil), v.Vals...), P: v.P}
	ix := v.idx
	if !ix.ownedBy(v) {
		return out
	}
	ix.complete(v)
	if len(ix.buckets) > indexOverlayMax {
		ix.base, ix.buckets = ix.merged(), map[keyHash][]int{}
	}
	out.idx = &keyIndex{owner: out, n: ix.n, base: ix.base, buckets: maps.Clone(ix.buckets), summed: ix.summed, sum: ix.sum}
	if i >= 0 && i < ix.summed {
		out.idx.summed, out.idx.sum = 0, 0
	}
	return out
}

// merged is ix's frozen part and its own buckets as one new frozen part; a bucket's positions
// stay increasing, every own position being past the frozen ones.
func (ix *keyIndex) merged() *frozenKeys {
	out := &frozenKeys{n: ix.n, buckets: map[keyHash][]int{}}
	if ix.base != nil {
		out.buckets = maps.Clone(ix.base.buckets)
	}
	for h, ps := range ix.buckets {
		out.buckets[h] = append(slices.Clip(out.buckets[h]), ps...)
	}
	return out
}

// entrySum is the order-free sum of the map's entry hashes, each its key's hash and a capped
// hash of its value, computed once per entry and kept with the key index (DECISIONS 199).
func (v *Map) entrySum() uint64 {
	lock := v.lock()
	lock.Lock()
	defer lock.Unlock()
	ix := v.index()
	for ; ix.summed < len(v.Keys); ix.summed++ {
		var h maphash.Hash
		h.SetSeed(hashSeed)
		maphash.WriteComparable(&h, hashKey(v.Keys[ix.summed]))
		writeCapped(&h, v.Vals[ix.summed], false)
		ix.sum += h.Sum64()
	}
	return ix.sum
}

// Set makes x the value at position i, or appends key k with x when i is -1; only the map's sole
// holder may call it. The key index follows; the entry sum is computed again when next read.
func (v *Map) Set(i int, k, x Value) {
	lock := v.lock()
	lock.Lock()
	defer lock.Unlock()
	if i < 0 {
		v.Keys, v.Vals = append(v.Keys, k), append(v.Vals, x)
		return
	}
	v.Vals[i] = x
	if v.idx != nil {
		v.idx.summed, v.idx.sum = 0, 0
	}
}

// lock is the lock guarding v's index.
func (v *Map) lock() *sync.Mutex {
	return &indexLocks[maphash.Comparable(stripeSeed, v)%indexStripes]
}

// index is v's key index, a new one when it has none, or holds a copied map's or more keys
// than v has; the caller holds v's lock.
func (v *Map) index() *keyIndex {
	if !v.idx.ownedBy(v) {
		v.idx = &keyIndex{owner: v, buckets: map[keyHash][]int{}}
	}
	return v.idx
}

// ownedBy reports that ix is v's own index, for no more keys than v has.
func (ix *keyIndex) ownedBy(v *Map) bool {
	return ix != nil && ix.owner == v && ix.n <= len(v.Keys) && ix.summed <= len(v.Keys)
}

// hashKey is the hash of a key: its identity for a ref or an entry, else its scalar value.
func hashKey(v Value) keyHash {
	if id := identity(v); id != nil {
		kind := keyIdent
		if id.Key.IsInt {
			kind = keyIdentInt
		}
		return keyHash{kind: kind, n: id.Key.I, s: id.Key.S, p: id.Coll, owner: id.Owner}
	}
	switch x := v.(type) {
	case *Int:
		return keyHash{kind: keyInt, n: x.V}
	case *Str:
		return keyHash{kind: keyStr, s: x.V}
	case *Member:
		return keyHash{kind: keyMember, n: int64(x.Index), p: x.Enum}
	case *CaseKind:
		return keyHash{kind: keyCase, n: int64(x.Index), p: x.T.Variant}
	case *Symbol:
		return keyHash{kind: keySymbol, s: x.Name}
	case *Dur:
		return keyHash{kind: keyDur, n: x.Ms}
	case *Bool:
		if x.V {
			return keyHash{kind: keyBool, n: 1}
		}
		return keyHash{kind: keyBool}
	case *Float:
		f := x.V
		if f == 0 {
			f = 0
		}
		return keyHash{kind: keyFloat, bits: math.Float64bits(f)}
	}
	return keyHash{kind: keyOther}
}
