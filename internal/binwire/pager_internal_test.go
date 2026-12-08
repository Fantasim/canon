package binwire

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// BINARY.md §5.4 (BIN-18, BIN-19): the pages hold the bytes written, in order, past page boundaries: a u32 written across a boundary, and a checksum from any offset, are those of the same bytes in one slice.
func TestPagerAcrossPages(t *testing.T) {
	var p pager
	var flat []byte
	for i := 0; p.n < 2*pageBytes+pageBytes/2; i++ {
		piece := bytes.Repeat([]byte{byte(i)}, 1+i%7919)
		put(&p, piece)
		flat = append(flat, piece...)
	}
	put(&p, "tail")
	flat = append(flat, "tail"...)
	for _, at := range []int{0, pageBytes - 2, pageBytes - 1, 2*pageBytes - 3, len(flat) - 4} {
		p.putU32(at, 0xA1B2C3D4)
		binary.LittleEndian.PutUint32(flat[at:], 0xA1B2C3D4)
		if got := p.crc(at); got != crc(flat[at:]) {
			t.Errorf("crc from %d: %x, want %x", at, got, crc(flat[at:]))
		}
	}
	if got := p.appendTo(nil); p.n != len(flat) || !bytes.Equal(got, flat) {
		t.Errorf("%d bytes paged, %d written, equal %v", p.n, len(flat), bytes.Equal(got, flat))
	}
}

// BINARY.md §5.4, §6 (BIN-18, BIN-24): a file of several pages, a list of chunks of long strings and a value of one row longer than a page, is the one the reference decoder reads back row by row.
func TestEncodeManyPages(t *testing.T) {
	str := ir.TypeRef{Kind: types.String}
	rows := make([]value.Value, ChunkRows*5+3)
	for i := range rows {
		rows[i] = &value.Str{V: strings.Repeat(string(rune('a'+i%26)), 1+i*7%2000)}
	}
	long := &value.Str{V: strings.Repeat("z", pageBytes+pageBytes/3)}
	for _, v := range []*ir.Value{
		{Name: "v", Schema: "fix.v@00000000", Type: listOf(str), V: list(rows...)},
		{Name: "w", Schema: "fix.w@00000000", Type: str, V: long},
	} {
		p := &ir.Package{Name: "fix"}
		file, err := Encode(&Input{Pkg: p, Value: v})
		if err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		doc, err := Decode(file, p, v, nil)
		if err != nil {
			t.Fatalf("%s: %d bytes: %v", v.Name, len(file), err)
		}
		set, _ := rowsOf(&v.Type, v.V)
		for i, r := range set.rows {
			if got, want := DumpNode(doc.Rows[i]), DumpValue(p, set.elem, r, nil); got != want {
				t.Errorf("%s row %d: %.40s, want %.40s", v.Name, i, got, want)
			}
		}
	}
}
