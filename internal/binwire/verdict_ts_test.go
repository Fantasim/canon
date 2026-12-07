package binwire_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/value"
)

// tsPackageFns: package functions' results and cells hold their fn's @ts(bigint), restored after a ref domain's keys, which take their target's form; an integer domain is no tsUnsafe position (BINARY.md §6.3; CODEGEN.md §4.1).
func tsPackageFns(t *testing.T, all map[string]sample) {
	t.Helper()
	f := mustSample(t, all, "pfns.carrier")
	row := int64(dirAt(f.file) + 8 + 4)
	pk := 3 + 2*len(svarint(past53))
	pd := len(svarint(past53)) + 1 + 2
	pnum := row + int64(len(svarint(past53))+pk+pd)
	judge{t}.expect("package fns past 2^53", f, f.file, binwire.Strict, accepted)
	judge{t}.expect("package fns past 2^53", f, f.file, binwire.TypeScript, tsUnsafeAt(f, pnum, "$pnum"))
	c := mustSample(t, all, "pcode.carrier")
	key := int64(dirAt(c.file)+8+4) + 2
	judge{t}.expect("a ref domain of number codes past 2^53", c, c.file, binwire.Strict, accepted)
	judge{t}.expect("a ref domain of number codes past 2^53", c, c.file, binwire.TypeScript, tsUnsafeAt(c, key, "$pc"))
}

// tsLists: a list file (kind 1) whose chunk is not held is wholeFile right after the head, before its first chunk, as a value file is; a keyed list's is notAttached (BINARY.md §6.4).
func tsLists(t *testing.T, all map[string]sample) {
	t.Helper()
	c := mustSample(t, all, "fix.capped")
	n, dir := len(c.file), dirAt(c.file)
	past := set32(dir, n+8)(slices.Clone(c.file))
	judge{t}.expect("a list's chunk past the length", c, past, binwire.Strict,
		verdictWant{"chunkEnd", int64(dir), diag.E8154.TextChunkEnd(labelOf(c), int64(dir), 0)})
	judge{t}.expect("a list's chunk past the length", c, past, binwire.TypeScript,
		verdictWant{"wholeFile", -1, diag.E8154.TextWholeFile(labelOf(c), int64(n+8), int64(n))})
	long := longList(t, c)
	end0, end1 := u32(long.file, dir), u32(long.file, dir+8)
	cut := stale(headSize(long.file)+9, 1)(slices.Clone(long.file[:end0]))
	judge{t}.expect("a list's first chunk flipped, the second not given", long, cut, binwire.Strict,
		verdictWant{"chunkEnd", int64(dir + 8), diag.E8154.TextChunkEnd(labelOf(long), int64(dir+8), 1)})
	judge{t}.expect("a list's first chunk flipped, the second not given", long, cut, binwire.TypeScript,
		verdictWant{"wholeFile", -1, diag.E8154.TextWholeFile(labelOf(long), int64(end1), int64(end0))})
	k := mustSample(t, all, "fix.swatches")
	kn, kh, kdir := len(k.file), headSize(k.file), dirAt(k.file)
	judge{t}.expect("a keyed list's chunk past the length", k, set32(kdir, kn+8)(slices.Clone(k.file)), binwire.TypeScript,
		verdictWant{"notAttached", -1, diag.E8154.TextNotAttached(labelOf(k), 0, int64(kh), int64(kn+8))})
}

// longList is fix.capped's list without its count refinement, 300 elements in two chunks.
func longList(t *testing.T, c sample) sample {
	t.Helper()
	v := *c.v
	v.Type.Range = nil
	l := *v.V.(*value.List)
	l.Elems = slices.Repeat(l.Elems[:1], 300)
	v.V = &l
	b, err := binwire.Encode(&binwire.Input{Pkg: c.p, Value: &v})
	if err != nil || chunkCount(b) != 2 {
		t.Fatalf("a list of 300: %d chunks, %v", chunkCount(b), err)
	}
	return sample{p: c.p, v: &v, file: b}
}
