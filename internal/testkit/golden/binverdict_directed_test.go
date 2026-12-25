package golden

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// The source of the refined keyed list, its limit and rows, and as cappedPast writes them.
const (
	cappedSource = "features/binary/big.canon"
	cappedLet    = "let capped: [Cap](..=4) keyed by k = ["
	cappedWider  = "let capped: [Cap](..=5) keyed by k = [{ k: 4, v: \"four\" }, { k: 5, v: \"five\" }, "
)

var cappedBuilt memo.Memo[[]byte]

// cappedPast is a file of `capped` with five rows under a refinement of four, which no change of bytes within one length gives: the file of the acceptance package with its limit raised to five and two rows added, whose schema, holding no refinement, is the same.
func cappedPast(t *testing.T) []byte {
	t.Helper()
	return cappedBuilt.Get(t, "the wider capped list", func() []byte {
		o := openExamplesCopy(t, widenCapped)
		b := buildBinary(t, o.p, o.copy, []string{acceptancePkgs})
		bv, ok := b.valueOf(acceptancePkgs, "capped")
		if !ok {
			t.Fatal("no file of capped")
		}
		return bv.file
	})
}

// widenCapped raises capped's limit in the examples' copy at proj and adds two rows to it.
func widenCapped(t *testing.T, proj string) {
	t.Helper()
	name := filepath.Join(proj, filepath.FromSlash(cappedSource))
	src, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), cappedLet) {
		t.Fatalf("%s no longer declares %q", cappedSource, cappedLet)
	}
	if err := os.WriteFile(name, []byte(strings.Replace(string(src), cappedLet, cappedWider, 1)), filePerm); err != nil {
		t.Fatal(err)
	}
}

// The lines of a binwire.Listing item, `<offset>  <bytes>  <path>: <what>`, and the names of the files of this test's own.
const (
	listSep    = "  "
	listFields = 3
	listPath   = 2
	ownFmt     = "own.%s"
)

// ownFile is a directed file no file of bindiff.Hostile gives: the good file of a value with the first bytes of the nth item at a listing path (from 0) changed, from and to of one length, its checksums resealed; variant is the E8154 variant binwire refuses it with first, "" for an accepted one.
type ownFile struct {
	name, value, item string
	nth               int
	from, to, variant string
	made              func(*testing.T) []byte // the file, for one no change of the good file gives
}

// ownFiles are, by project, the acceptance package's: one file for each check of its generated C that no file of bindiff.Hostile reaches (each past the items Hostile changes in a row), a 4-byte UTF-8 character, which no golden holds, and the values at the edge of a check, one step past it or the last it takes.
var ownFiles = map[string][]ownFile{
	acceptancePkgs: {
		{name: "mapRepeat", value: "items", item: "items[0].byRarity{key}", nth: 1, from: "\x02", to: "\x00", variant: "keyRepeat"},
		{name: "armBelow", value: "items", item: "items[0].param", nth: 1, from: "\x18", to: "\x01", variant: "value"},
		{name: "armEmpty", value: "items", item: "items[1].param", nth: 1, from: "\x04", to: "\x00", variant: "byteLength"},
		{name: "ownRefMissing", value: "items", item: "items[0].next", from: "\x06shield", to: "\x06shielx", variant: "noEntry"},
		{name: "fourByteText", value: "levels", item: "levels[0].name", from: "\x06befo", to: "\x06\U0001F3AE"},
		{name: "surrogate", value: "levels", item: "levels[0].name", from: "\x06befo", to: "\x06\xed\xbf\xbfo", variant: "utf8"},
		{name: "overlongFour", value: "levels", item: "levels[0].name", from: "\x06befo", to: "\x06\xf0\x8f\xbf\xbf", variant: "utf8"},
		{name: "pastUnicode", value: "levels", item: "levels[0].name", from: "\x06befo", to: "\x06\xf4\x90\x80\x80", variant: "utf8"},
		{name: "leastNegative", value: "scalars", item: "scalars.floats[3]", from: "\x00\x00\x00\x00\x00\x00\x00\x00", to: "\x01\x00\x00\x00\x00\x00\x00\x80"},
		{name: "onePastUpper", value: "big", item: "big[0].small", from: "\x00", to: "\x0e", variant: "value"},
		{name: "rowsPastRefinement", value: "capped", variant: "elementCount", made: cappedPast},
	},
}

// hostileKey names a value of a built project; hostileSets holds, per value, the memo of its bindiff.Hostile cases.
type hostileKey struct {
	b     *binBuilt
	value string
}

var hostileSets sync.Map

// hostileOf are bindiff.Hostile's cases of bv, made once per test binary.
func (b *binBuilt) hostileOf(t *testing.T, bv binValue) []bindiff.Case {
	t.Helper()
	key := fmt.Sprintf(valueFmt, bv.p.Name, bv.v.Name)
	v, _ := hostileSets.LoadOrStore(hostileKey{b, key}, &memo.Memo[[]bindiff.Case]{})
	return v.(*memo.Memo[[]bindiff.Case]).Get(t, key, func() []bindiff.Case {
		cases, err := bindiff.Hostile(bv.file, bv.p, bv.v, nil)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		return cases
	})
}

// unlisted are the files of bv that verdicts.txt (recs) does not list, each judged by binwire.Verdict alone: the rest of bindiff.Hostile's set, which verdicts.txt holds one of per variant, and this test's own files.
func (b *binBuilt) unlisted(t *testing.T, x *binExe, bv binValue, recs []verdictRec) []driven {
	t.Helper()
	var out []driven
	for _, c := range b.hostileOf(t, bv) {
		p := fmt.Sprintf(hostileFmt, hostileDir, bv.p.Name, bv.v.Name, c.Name)
		if !slices.ContainsFunc(recs, func(r verdictRec) bool { return r.path == p }) {
			out = append(out, judged(t, x, bv, p, c.File))
		}
	}
	for _, o := range ownFiles[b.name] {
		if o.value != bv.v.Name {
			continue
		}
		file := o.build(t, bv)
		if got := variantOf(bv, file, x.held, binwire.Strict); got != o.variant {
			t.Fatalf("%s: binwire refuses it with %q, want %q", o.name, got, o.variant)
		}
		out = append(out, judged(t, x, bv, fmt.Sprintf(ownFmt, o.name), file))
	}
	return out
}

// build is o's file from bv's good one.
func (o ownFile) build(t *testing.T, bv binValue) []byte {
	t.Helper()
	if o.made != nil {
		return o.made(t)
	}
	at := itemOffset(t, bv, o.item, o.nth)
	if len(o.from) != len(o.to) || !bytes.HasPrefix(bv.file[at:], []byte(o.from)) {
		t.Fatalf("%s: %s is not the bytes %q to change to %q", o.name, o.item, o.from, o.to)
	}
	file := slices.Clone(bv.file)
	copy(file[at:], o.to)
	return bindiff.Reseal(file)
}

// itemOffset is the offset in bv's good file of the nth item binwire.Listing gives at path.
func itemOffset(t *testing.T, bv binValue, path string, nth int) int {
	t.Helper()
	listing, err := binwire.Listing(bv.file, bv.p, bv.v)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(listing)) {
		f := strings.SplitN(line, listSep, listFields)
		if len(f) != listFields || !strings.HasPrefix(f[listPath], path+": ") {
			continue
		}
		if nth > 0 {
			nth--
			continue
		}
		at, err := strconv.ParseInt(f[0], 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		return int(at)
	}
	t.Fatalf("%s.%s: no item %s in the listing", bv.p.Name, bv.v.Name, path)
	return 0
}
