package gogen_test

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// The perks file of testdata/bindata/diff: the second row's lookup nil1 over badges (coded, 3), voids (no entry) and ranks (3).
const (
	perksPkg      = "use"
	perksValue    = "perks"
	badgeCode     = 2
	manyKeys      = 9000
	nil1Domains   = "\x03\x02\x05\x07\x00\x03\x04high"
	noVoid        = "\x00"
	oneVoid       = "\x01\x01x"
	badgesWritten = "\x03\x02\x05\x07"
)

// spliceRows is file, of one chunk, with the del bytes at at replaced by ins: each row end after it, the chunk's end and the checksums rewritten.
func spliceRows(file []byte, at, del int, ins []byte) []byte {
	l := layoutOf(file)
	rows := int(binary.LittleEndian.Uint32(file[rowCountAt:]))
	body := l.h + rows*u32Width
	last := body + int(binary.LittleEndian.Uint32(file[body-u32Width:]))
	out := append(append(append([]byte(nil), file[:at]...), ins...), file[at+del:last]...)
	for i := range rows {
		end := l.h + i*u32Width
		if x := int(binary.LittleEndian.Uint32(file[end:])); body+x > at {
			binary.LittleEndian.PutUint32(out[end:], uint32(x+len(ins)-del))
		}
	}
	for len(out)%byteAlign != 0 {
		out = append(out, 0)
	}
	binary.LittleEndian.PutUint32(out[l.dir:], uint32(len(out)))
	return bindiff.Reseal(out)
}

// BINARY.md §6.3 "A lookup" (CPP-BINREAD round 4's critical finding): a lookup's cells are bounded by the product of its domains' counts, 0 as soon as one is 0 whatever the others are: 9,000 badges beside no void are no `cells`, the badges' keys are judged then (`domainOrder`); beside one void they are `cells`, before any domain is judged. binwire.Verdict's texts, byte for byte.
func TestBinLookupZeroDomain(t *testing.T) {
	t.Parallel()
	d := buildDataDir(t, diffSrc)
	bv := d.value(t, perksPkg, perksValue)
	x := newDifferential(t, d, perksPkg)
	at := strings.LastIndex(string(bv.file), nil1Domains)
	if at < 0 {
		t.Fatal("nil1's domains are not in the perks file")
	}
	many := append(binary.AppendUvarint(nil, manyKeys), strings.Repeat(string(rune(badgeCode)), manyKeys)...)
	var files []diffFile
	for _, c := range []struct{ voids, variant string }{{noVoid, "domainOrder"}, {oneVoid, "cells"}} {
		file := spliceRows(bv.file, at, len(badgesWritten)+len(noVoid), append(append([]byte(nil), many...), c.voids...))
		if _, variant := dataVerdict(t, bv, perksValue, file, x.held); variant != c.variant {
			t.Errorf("binwire says %s, the case wants %s", variant, c.variant)
		}
		files = append(files, diffFile{perksValue, c.variant, file})
	}
	if n := x.compare(t, files); n != 0 {
		t.Errorf("%d of the files were accepted", n)
	}
}

// BINARY.md §4.12, CODEGEN.md §5.10: a lookup's cells over another package's table stand in its keys' order, a coded one's in its codes', and its getter answers by id, so the reader puts each cell at its entry's place; lib's tables are not written in either order, and every cell of cost is its own, so a cell left where the file has it is another id's.
func TestBinLookupCellOrder(t *testing.T) {
	t.Parallel()
	d := buildDataDir(t, diffSrc)
	bv := d.value(t, perksPkg, perksValue)
	dump, err := binwire.Verdict(bv.p, bv.v, bv.file, binwire.Reader{})
	if err != nil {
		t.Fatal(err)
	}
	for _, cells := range []string{"F[s68696768,s6c6f77,s6d6964,;12 10 11 ]", "F[s73696c766572,s74696e,s676f6c64,;s53696c766572 ~ s476f6c64 ]"} {
		if !strings.Contains(dump, cells) {
			t.Errorf("the perks file holds no lookup %s: its two orders agree\n%s", cells, dump)
		}
	}
	if n := newDifferential(t, d, perksPkg).compare(t, []diffFile{{perksValue, "as built", bv.file}}); n != 1 {
		t.Error("the file was not accepted")
	}
}
