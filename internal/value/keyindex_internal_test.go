package value

import (
	"hash/maphash"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/types"
)

func ixMap() *Map { return &Map{T: &types.MapType{Key: types.StringType, Value: types.IntType}} }

func ixInt(n int) *Int { return &Int{V: int64(n), T: types.IntType} }

// ixKey is key n: a string, an int, or (one in eight) a list, every list sharing one hash, so
// buckets of several positions meet across the shared and the own part of an index.
func ixKey(n int) Value {
	switch {
	case n%8 == 7:
		return &List{T: &types.ListType{Elem: types.IntType}, Elems: []Value{ixInt(n)}}
	case n%2 == 0:
		return &Str{V: strconv.Itoa(n), T: types.StringType}
	}
	return ixInt(n)
}

// ixEqual is Lookup's equal: value equality, never aborting.
func ixEqual(a, b Value) (bool, bool) { return Equal(a, b), true }

// keysToIndex is how many keys v's next lookup hashes: all of them without an index of v's own.
func keysToIndex(v *Map) int {
	if !v.idx.ownedBy(v) {
		return len(v.Keys)
	}
	return len(v.Keys) - v.idx.n
}

// DECISIONS 552 (D-MAPINDEX), DECISIONS 199: each copy hashes only its new key (the cost: 1,000
// hashes, 500,500 with a fresh index per copy), shares its predecessor's frozen index since the
// last merge, and holds at most indexOverlayMax hashes of its own.
func TestReplacedCarriesIndex(t *testing.T) {
	steps := 1000
	m, prev, hashed, merges := ixMap(), (*Map)(nil), 0, 0
	var last *frozenKeys
	for n := range steps {
		prev, m = m, m.Replaced(-1, ixKey(n), ixInt(n))
		hashed += keysToIndex(m)
		if m.idx != nil && len(m.idx.buckets) > indexOverlayMax {
			t.Fatalf("copy %d: %d own hashes, at most %d", n, len(m.idx.buckets), indexOverlayMax)
		}
		if i, ok := m.Lookup(ixKey(n), ixEqual); !ok || i != n {
			t.Fatalf("copy %d: Lookup of its new key = %d, %t", n, i, ok)
		}
		if prev.idx != nil && m.idx.base != prev.idx.base {
			t.Fatalf("copy %d: its frozen index is not its predecessor's", n)
		}
		if m.idx.base != last {
			last, merges = m.idx.base, merges+1
		}
	}
	if hashed != steps {
		t.Errorf("the copies hashed %d keys, want %d (one per copy)", hashed, steps)
	}
	if m.idx.base == nil || merges == 0 {
		t.Errorf("last index: base %v, %d merges", m.idx.base != nil, merges)
	}
	if i, ok := m.Lookup(ixKey(0), ixEqual); !ok || i != 0 {
		t.Errorf("Lookup of the first key on the last copy = %d, %t", i, ok)
	}
}

// ixRound is one round of the differential test: a pool of maps, each step copying a map
// (appending or replacing), updating one in place (even one already copied), or reading it.
type ixRound struct {
	rng  *rand.Rand
	pool []*Map
}

// newRound starts a pool with one map of up to 150 keys, its index built half the time.
func newRound(round int) *ixRound {
	r := &ixRound{rng: rand.New(rand.NewPCG(uint64(round), 552)), pool: []*Map{ixMap()}}
	for range r.rng.IntN(150) {
		r.pool[0].Set(-1, ixKey(r.rng.IntN(600)), ixInt(0))
	}
	if r.rng.IntN(2) == 0 {
		r.pool[0].candidates(ixKey(0))
	}
	return r
}

// pick is a map of the pool, the newest one most of the time so that copy chains grow long.
func (r *ixRound) pick() *Map {
	if r.rng.IntN(4) > 0 {
		return r.pool[len(r.pool)-1]
	}
	return r.pool[r.rng.IntN(len(r.pool))]
}

func (r *ixRound) step() {
	m, k, x := r.pick(), ixKey(r.rng.IntN(600)), ixInt(r.rng.IntN(1000))
	i := -1
	if len(m.Keys) > 0 && r.rng.IntN(2) == 0 {
		i = r.rng.IntN(len(m.Keys))
	}
	switch r.rng.IntN(5) {
	case 0, 1:
		r.pool = append(r.pool, m.Replaced(i, k, x))
	case 2:
		m.Set(i, k, x)
	case 3:
		m.candidates(k)
	default:
		m.entrySum()
	}
}

// bruteIndex is, by a plain walk of v's keys, the increasing positions of each hash.
func bruteIndex(v *Map) map[keyHash][]int {
	out := map[keyHash][]int{}
	for p, key := range v.Keys {
		out[hashKey(key)] = append(out[hashKey(key)], p)
	}
	return out
}

// bruteCandidates is, without the key index, the increasing positions of v's keys of k's hash.
func bruteCandidates(v *Map, k Value) []int { return bruteIndex(v)[hashKey(k)] }

// bruteSum is, without any index, the sum of v's entry hashes.
func bruteSum(v *Map) uint64 {
	var sum uint64
	for p, key := range v.Keys {
		var h maphash.Hash
		h.SetSeed(hashSeed)
		maphash.WriteComparable(&h, hashKey(key))
		writeCapped(&h, v.Vals[p], false)
		sum += h.Sum64()
	}
	return sum
}

// ixSame reports that v's candidates, over its keys and the probes, and its entry sum are a
// fresh index's and the brute-force ones, failing t at the first difference.
func ixSame(t *testing.T, v *Map, probes []Value) bool {
	t.Helper()
	fresh := &Map{T: v.T, Keys: slices.Clone(v.Keys), Vals: slices.Clone(v.Vals)}
	plain := bruteIndex(v)
	for _, k := range append(slices.Clone(v.Keys), probes...) {
		got, want, brute := v.candidates(k), fresh.candidates(k), plain[hashKey(k)]
		if !slices.Equal(got, brute) || !slices.Equal(want, brute) {
			t.Errorf("candidates(%s) = %v, a fresh index gives %v, brute force %v", k.CanonText(), got, want, brute)
			return false
		}
	}
	if got, want, brute := v.entrySum(), fresh.entrySum(), bruteSum(v); got != brute || want != brute {
		t.Errorf("entrySum = %x, a fresh index gives %x, brute force %x", got, want, brute)
		return false
	}
	return true
}

// DECISIONS 552 (D-MAPINDEX), DECISIONS 199: over random copies, branches, in-place updates and
// reads, every map's candidates and entry sum are a fresh index's. The equivalence test: it
// passes before and after; TestReplacedCarriesIndex is the cost assertion that fails first.
func TestReplacedMatchesFreshIndex(t *testing.T) {
	// EVALUATION §12.1: the same candidates make the same equality calls, so the same charges.
	rounds, steps, carried := 200, 400, 0
	probes := []Value{ixKey(7), ixKey(8), ixKey(9), ixKey(601), ixKey(602), ixKey(603)}
	for round := range rounds {
		r := newRound(round)
		for range steps {
			r.step()
			if m := r.pick(); r.rng.IntN(16) == 0 && !ixSame(t, m, probes) {
				t.Fatalf("round %d: a map differs from a fresh index", round)
			}
		}
		for _, m := range r.pool {
			if m.idx != nil && m.idx.base != nil {
				carried++
			}
			if !ixSame(t, m, probes) {
				t.Fatalf("round %d: a map differs from a fresh index at the end", round)
			}
		}
	}
	if carried == 0 {
		t.Error("no map shared a frozen index: the test reaches no merge")
	}
}

// ixBranch is m copied once per key, with a lookup after each copy.
func ixBranch(m *Map, keys ...Value) *Map {
	for j, k := range keys {
		m = m.Replaced(-1, k, ixInt(j))
		m.candidates(k)
	}
	return m
}

// ixRun is the keys of from, from+step, ... below to.
func ixRun(from, to, step int) []Value {
	var out []Value
	for n := from; n < to; n += step {
		out = append(out, ixKey(n))
	}
	return out
}

// DECISIONS 552 (D-MAPINDEX): two copy chains from one map, each merging into a new frozen
// index one list key (every list shares a hash) and more than indexOverlayMax others, never
// write the frozen index they share, whatever room its list bucket's array has left.
func TestReplacedBranchesMerge(t *testing.T) {
	strs := ixRun(1000, 1000+4*indexOverlayMax, 2)
	for size := indexOverlayMax; size < 2*indexOverlayMax; size++ {
		m := ixBranch(ixMap(), ixRun(0, size, 1)...)
		left := ixBranch(m, append([]Value{ixKey(1007)}, strs...)...)
		right := ixBranch(m, append([]Value{ixKey(2000), ixKey(2007)}, strs...)...)
		for _, end := range []*Map{m, left, right} {
			if !ixSame(t, end, []Value{ixKey(7)}) {
				t.Fatalf("size %d: a map differs from a fresh index", size)
			}
		}
	}
}

// ixList is list key n; every list shares one hash.
func ixList(n int) Value {
	return &List{T: &types.ListType{Elem: types.IntType}, Elems: []Value{ixInt(n)}}
}

// ixSharing is two copies of one map of 70 strings and some list keys, sharing the frozen index
// the first copy merged: one appends a list key, the other a string, then a list key.
func ixSharing(lists int) (*Map, *Map) {
	m := ixMap()
	for j := range 70 {
		m.Set(-1, ixKey(2*j), ixInt(j))
	}
	for j := range lists {
		m.Set(-1, ixList(j), ixInt(j))
	}
	m.candidates(ixList(0))
	one := m.Replaced(-1, ixList(100), ixInt(0))
	two := m.Replaced(-1, ixKey(1000), ixInt(0)).Replaced(-1, ixList(200), ixInt(0))
	return one, two
}

// DECISIONS 552 (D-MAPINDEX): the positions a copy's lookup returned stay its own while another
// copy sharing its frozen index looks up the same hash: no lookup writes a shared bucket's array.
func TestReplacedCopiesKeepTheirCandidates(t *testing.T) {
	roomy := 0
	for lists := 1; lists <= 16; lists++ {
		one, two := ixSharing(lists)
		if b := one.idx.base.buckets[hashKey(ixList(0))]; cap(b) > len(b) {
			roomy++
		}
		held := one.candidates(ixList(0))
		two.candidates(ixList(0))
		if want := bruteCandidates(one, ixList(0)); !slices.Equal(held, want) {
			t.Errorf("%d lists: the first copy's candidates became %v, want %v", lists, held, want)
		}
		if !ixSame(t, one, nil) || !ixSame(t, two, nil) {
			t.Errorf("%d lists: a copy differs from a fresh index", lists)
		}
	}
	if roomy == 0 {
		t.Error("no frozen bucket had room left: the test reaches no shared write")
	}
}

// DECISIONS 552 (D-MAPINDEX): two copies sharing a frozen index look up the same hash from two
// goroutines, 1,000 times each, and always find their own positions.
func TestReplacedCopiesConcurrentLookups(t *testing.T) {
	for _, lists := range []int{5, 9, 13} {
		one, two := ixSharing(lists)
		var wg sync.WaitGroup
		for _, c := range []*Map{one, two} {
			want := bruteCandidates(c, ixList(0))
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 1000 {
					if got := c.candidates(ixList(0)); !slices.Equal(got, want) {
						t.Errorf("%d lists: candidates = %v, want %v", lists, got, want)
						return
					}
				}
			}()
		}
		wg.Wait()
	}
}

// DECISIONS 552 (D-MAPINDEX): copies made while other goroutines look keys up in their sources,
// and merge a source's index into a frozen one, find every key where a fresh index does.
func TestReplacedConcurrentReaders(t *testing.T) {
	sources, keys, readers := 16, 100, 4
	var srcs []*Map
	for s := range sources {
		m := ixMap()
		for n := range keys {
			m.Set(-1, ixKey(s*keys+n), ixInt(n))
		}
		m.candidates(ixKey(0))
		srcs = append(srcs, m)
	}
	copies := make([]*Map, sources)
	var wg sync.WaitGroup
	for g := range readers + 1 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for s, m := range srcs {
				if g == readers {
					copies[s] = m.Replaced(-1, ixKey(-1), ixInt(0)).Replaced(-1, ixKey(-2), ixInt(0))
					continue
				}
				for n := range keys {
					if i, _ := m.Lookup(ixKey(s*keys+n), ixEqual); i != n {
						t.Errorf("source %d: Lookup of key %d = %d", s, n, i)
					}
				}
				_ = m.entrySum()
			}
		}()
	}
	wg.Wait()
	for s, c := range copies {
		if i, _ := c.Lookup(ixKey(s*keys), ixEqual); i != 0 || !ixSame(t, c, []Value{ixKey(-1), ixKey(-2)}) {
			t.Errorf("copy %d: Lookup of its first key = %d", s, i)
		}
	}
}
