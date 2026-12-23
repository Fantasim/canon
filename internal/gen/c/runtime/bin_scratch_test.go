package cruntime

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fantasim/canonlang/internal/diag"
)

// The scratch's units (CODEGEN.md §8a.12 CBR-08) and the shape of the random collections.
const (
	judgeCase    = "judge" + tab
	treeCase     = "tree" + tab
	keysLabel    = "keys.cbin"
	treeLabel    = "tree.cbin"
	strKeys      = "strs"
	intKeys      = "ints"
	positionSize = 4
	treeLevel    = 16 // bin_main.c's LEVEL, in bytes
	manyKeys     = 40
	judgeRounds  = 400
	treeRounds   = 600
	treeDeep     = 5
	treeWide     = 4
	needFmt      = "need %d: %s"
	okText       = "ok"
	heapedKeys   = 5000
	highBits     = 32 // keys that differ only above their low word
)

// scratchModel is CBR-08's stack as the rule states it: the bytes held, the most ever held, what Open was given, and whether the pass is ScratchSize's, which looks for no repeat.
type scratchModel struct {
	held, peak, size int
	measure          bool
}

// charge holds n bytes more, or is `scratch`.
func (s *scratchModel) charge(n int) refused {
	if s.held+n > s.size {
		got, need := int64(s.size), int64(s.held+n)
		return func(file string, at int64) string { return diag.E8154.TextScratch(file, at, got, need) }
	}
	s.held += n
	s.peak = max(s.peak, s.held)
	return nil
}

// refKeys reads n keys of b from at (all of b for n < 0) as CBR-08 and BINARY.md §6.3 say: each key's own checks, then its charge; a key that repeats an earlier one is refused in place of what failed after it, but not of the scratch. It gives where the keys end.
func (s *scratchModel) refKeys(b []byte, at, n int, strs bool, label string) (int, string) {
	mark := s.held
	seen := map[string]bool{}
	repeat := ""
	defer func() { s.held = mark }()
	for ; n > 0 || (n < 0 && at < len(b)); n-- {
		end, bad := refKey(b[at:], strs)
		if bad != nil {
			return at, firstText(repeat, bad.line(label, at))
		}
		if bad := s.charge(positionSize); bad != nil {
			return at, bad.line(label, at)
		}
		if key := string(b[at : at+end]); seen[key] && repeat == "" && !s.measure {
			repeat = refused(diag.E8154.TextKeyRepeat).line(label, at)
		} else {
			seen[key] = true
		}
		at += end
	}
	return at, repeat
}

// firstText is a, or b when a is empty.
func firstText(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// refKey is a String or an integer key at the start of b: the bytes it takes, or its refusal.
func refKey(b []byte, str bool) (int, refused) {
	n, at, bad := refUvarint(b)
	if bad != nil || !str {
		return at, bad
	}
	if n > uint64(len(b)-at) {
		return 0, truncated
	}
	if !utf8.Valid(b[at : at+int(n)]) {
		return 0, badUTF8
	}
	return at + int(n), nil
}

// judged is the case of the keys of b judged in size bytes of scratch.
func judged(b []byte, size int, strs bool) binCase {
	kind := intKeys
	if strs {
		kind = strKeys
	}
	s := scratchModel{size: size}
	_, want := s.refKeys(b, 0, -1, strs, keysLabel)
	if want == "" {
		want = fmt.Sprintf("%s %d", okText, s.peak)
	}
	return binCase{judgeCase + kind + tab + strconv.Itoa(size) + tab + hex.EncodeToString(b), want}
}

// CODEGEN.md §8a.12 CBR-08, BINARY.md §6.3 (BIN-24; DECISIONS 773): keys heapsorted in the scratch, ties by position, give the first repeat in the file's order, whatever the order and the number of the keys and before a later key's own failure; a position is charged once its key is read and a scratch too small is refused at that key, before a repeat already read.
func TestCBinJudge(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(seedHi, seedLo))
	var cases []binCase
	for range judgeRounds {
		strs := rng.IntN(2) == 0
		n, distinct := rng.IntN(manyKeys), 1+rng.IntN(2*manyKeys*manyKeys)
		var b []byte
		for range n {
			b = appendKey(b, uint64(rng.IntN(distinct)), strs)
		}
		if rng.IntN(3) == 0 {
			b = append(b, varintMore)
		}
		for _, size := range []int{positionSize * n, positionSize * rng.IntN(n+1), positionSize*n + rng.IntN(positionSize)} {
			cases = append(cases, judged(b, size, strs))
		}
	}
	for _, order := range []func(i int) uint64{
		func(i int) uint64 { return uint64(i) }, func(i int) uint64 { return uint64(heapedKeys - i) },
		func(i int) uint64 { return uint64(i*7919) % heapedKeys }, func(i int) uint64 { return uint64(i % (heapedKeys - 1)) }, func(int) uint64 { return 1 },
		func(i int) uint64 { return uint64(heapedKeys-i) << highBits },
	} {
		for _, strs := range []bool{false, true} {
			var b []byte
			for i := range heapedKeys {
				b = appendKey(b, order(i), strs)
			}
			cases = append(cases, judged(b, positionSize*heapedKeys, strs))
		}
	}
	runBinCases(t, cases)
}

// appendKey appends a key of value v: an integer's varint, or a String of its decimal text.
func appendKey(b []byte, v uint64, str bool) []byte {
	if !str {
		return binary.AppendUvarint(b, v)
	}
	text := strconv.FormatUint(v, 10)
	return append(binary.AppendUvarint(b, uint64(len(text))), text...)
}

// refTree reads a tree at level depth from at, as bin_main.c's read_tree does over one stack: the level's bound, the level's charge, its count, its keys, their repeats, then each value. It gives where the tree ends.
func (s *scratchModel) refTree(b []byte, at, depth int) (int, string) {
	mark := s.held
	defer func() { s.held = mark }()
	if depth > levels {
		return at, tooDeep.line(treeLabel, at)
	}
	if bad := s.charge(treeLevel); bad != nil {
		return at, bad.line(treeLabel, at)
	}
	n, size, bad := refUvarint(b[at:])
	if bad == nil && n > uint64(len(b)-at-size) {
		bad = badCount
	}
	if bad != nil {
		return at, bad.line(treeLabel, at)
	}
	at, text := s.refKeys(b, at+size, int(n), true, treeLabel)
	for range n {
		if text != "" {
			return at, text
		}
		at, text = s.refTree(b, at, depth+1)
	}
	return at, text
}

// treeOf is the case of the tree b read in size bytes of scratch, -1 for what it needs; the need is ScratchSize's, within CBR-08's bound.
func treeOf(t *testing.T, b []byte, size int) binCase {
	t.Helper()
	measured := scratchModel{size: mostCount, measure: true}
	_, _ = measured.refTree(b, 0, 1)
	if size < 0 {
		size = measured.peak
	}
	if bound := positionSize*len(b) + levels*treeLevel; measured.peak > bound {
		t.Errorf("a tree of %d bytes needs %d, past CBR-08's %d", len(b), measured.peak, bound)
	}
	s := scratchModel{size: size}
	at, want := s.refTree(b, 0, 1)
	switch {
	case want == "" && at < len(b):
		want = refusalLine(int64(at), diag.E8154.TextRowLength(treeLabel, int64(at), 0))
	case want == "":
		want = okText
	}
	return binCase{treeCase + strconv.Itoa(size) + tab + hex.EncodeToString(b), fmt.Sprintf(needFmt, measured.peak, want)}
}

// randomTree appends a tree of up to deep more levels, its keys sometimes repeated.
func randomTree(rng *rand.Rand, b []byte, deep int) []byte {
	n := 0
	if deep > 0 {
		n = rng.IntN(treeWide)
	}
	b = binary.AppendUvarint(b, uint64(n))
	for range n {
		b = appendKey(b, uint64(rng.IntN(treeWide*treeWide)), true)
	}
	for range n {
		b = randomTree(rng, b, deep-1)
	}
	return b
}

// CODEGEN.md §8a.12 CBR-07, CBR-08 (DECISIONS 773, 774): a recursive value's levels and its keys share the one stack: a level is charged when it is entered, after `depth`, and given back when it is left, positions once their repeats are judged; what ScratchSize gives is the peak, which gives the verdict of record; less is refused where it runs out; a file cut or changed anywhere keeps within the bound.
func TestCBinScratchLevels(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(seedLo, seedLo))
	var cases []binCase
	for range treeRounds {
		b := randomTree(rng, nil, treeDeep)
		cases = append(cases, treeOf(t, b, -1), treeOf(t, b, positionSize*rng.IntN(len(b)+treeLevel)))
		cases = append(cases, treeOf(t, b[:rng.IntN(len(b))], -1))
		b[rng.IntN(len(b))] = byte(rng.IntN(byteValues))
		cases = append(cases, treeOf(t, b, -1))
	}
	for _, deep := range []int{levels - 1, levels, levels + 1} {
		b := []byte(strings.Repeat("\x01\x00", deep-1) + "\x00")
		cases = append(cases, treeOf(t, b, -1), treeOf(t, b, positionSize))
	}
	runBinCases(t, cases)
}
