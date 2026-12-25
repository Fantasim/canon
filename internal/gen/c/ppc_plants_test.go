package cgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/testkit/ppc"
)

// ppcHostPlant is a read of the runtime made in the host's byte order: its name, a text of canon_c_bin.c and what takes
// its place, and the flags of the table that holds the text.
type ppcHostPlant struct {
	name, from, to string
	flags          []string
}

// hostWord is the order word i of the index in the host's order, a pun of its four bytes.
func hostWord(i string) string {
	return fmt.Sprintf("((const union { uint8_t b[4]; uint32_t w; }){{k->b[k->order + 4u * %[1]s], k->b[k->order + 4u * %[1]s + 1u], k->b[k->order + 4u * %[1]s + 2u], k->b[k->order + 4u * %[1]s + 3u]}}).w", i)
}

// ADR-0031 §9.2 BE-RUN, the six plants: a wrong reader big-endian, a right one little-endian.
func ppcHostPlants() []ppcHostPlant {
	return []ppcHostPlant{
		{"the order word in order", "const uint32_t row = canon_bin_order_at(k, i);", "const uint32_t row = " + hostWord("i") + ";", nil},
		{"the order word in bound", "canon_bin_compare_key(k, canon_bin_order_at(k, mid), s, v)", "canon_bin_compare_key(k, " + hostWord("mid") + ", s, v)", nil},
		{"the order word in found", "    at = canon_bin_order_at(k, i);\n", "    at = " + hostWord("i") + ";\n", nil},
		{"the order word in every_member", "canon_bin_key_int(k, canon_bin_order_at(k, i)) == code", "canon_bin_key_int(k, " + hostWord("i") + ") == code", nil},
		{
			"the second le16 of fixed", "canon_bin_le16(b + CANON_BIN_AT_SCHEMA), h->dir",
			"((const union { uint8_t b[2]; uint16_t w; }){{b[CANON_BIN_AT_SCHEMA], b[CANON_BIN_AT_SCHEMA + 1u]}}).w, h->dir", nil,
		},
		{
			"the small checksum", "    for (; n > 0u; ++p, --n) {\n        c ^= *p;",
			"    for (; n >= 4u; p += 4, n -= 4u) {\n        int k;\n        c ^= ((const union { uint8_t b[4]; uint32_t w; }){{p[0], p[1], p[2], p[3]}}).w;\n" +
				"        for (k = 0; k < 8; ++k) c = canon_bin_crc_table[c & 0xFu] ^ (c >> 4);\n    }\n    for (; n > 0u; ++p, --n) {\n        c ^= *p;",
			[]string{ppc.SmallTable},
		},
	}
}

// ADR-0031 §5.4, §9.2 BE-RUN: each plant changes the PowerPC output and leaves the x86-64 output.
func TestCBinReadBigEndianPlants(t *testing.T) {
	t.Parallel()
	b := dataProject(t)
	files, sources := b.driverFiles(t, ppcHostile)
	bld := newPPCBuild(t, ppcHostile, files, sources)
	objects := bld.objects(t, bld.all(), []string{ppcLevel})
	host := dataDrivers(t)[1] // clang at -O2
	lines, wants := map[string]string{}, map[string]ran{}
	for _, name := range ppcHostile {
		lines[name] = linesText(b.corpus(t, name, ppcAsked(t, b, name)).reqs)
		wants[name] = ranOn(t, host.progs[name], lines[name])
	}
	for _, p := range ppcHostPlants() {
		t.Run(p.name, func(t *testing.T) {
			if !strings.Contains(cruntime.BinSource, p.from) {
				t.Fatalf("%s: canon_c_bin.c no longer holds %q", p.name, p.from)
			}
			wide := host
			wide.flags = slices.Concat(host.flags, p.flags)
			differs := false
			for _, name := range ppcHostile {
				at := name + "/" + binRuntime + "c"
				planted := bld.planted(t, at, p)
				got, _, err := ppcRan(bld.program(t, name, name+".planted", with(objects, at, planted)), lines[name])
				differs = differs || err != nil || got.out != wants[name].out // a wrong read may leave memory
				prog := wide.planted(t, b, name, plant{at, p.from, p.to})
				if got := ranOn(t, prog, lines[name]); got.out != wants[name].out || got.code != wants[name].code {
					t.Errorf("%s: the x86-64 reader of %s prints otherwise", p.name, name)
				}
			}
			if !differs {
				t.Errorf("%s: no PowerPC output differs", p.name)
			}
		})
	}
}

// planted compiles the runtime at, a copy of it with p planted, and gives the object.
func (b ppcBuild) planted(t *testing.T, at string, p ppcHostPlant) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{cHeader, binRuntime + "h", ppcRuntime} {
		src, err := os.ReadFile(filepath.Join(b.dir, filepath.Dir(at), name))
		if err != nil {
			t.Fatal(err)
		}
		if name == ppcRuntime {
			src = []byte(strings.Replace(string(src), p.from, p.to, 1))
		}
		writeInto(t, dir, map[string][]byte{name: src})
	}
	return b.tc.Compile(t, dir, ppcRuntime, slices.Concat([]string{ppcLevel}, p.flags)...)
}
