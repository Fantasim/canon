package tsgen_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"slices"
	"testing"

	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
)

const (
	binFixturesDir = "../../binwire/testdata/fixtures"
	binFixPkg      = "fix"
	binFixTree     = "tree"
	binFixFlags    = "noneflags"
	binVersion     = 1
	// binDeepLevels is one past BINARY.md §7's 512 levels: the deepest Node is entered at level 513.
	binDeepLevels = 513
)

// TestBinaryFixtures is CODEGEN.md §8.3 and BINARY.md §6.3 over binwire's fixtures, analyzed on a copy (binAnalyze) (recursive records, in-record dependent values in fields, lists and maps, type functions whose argument reads none): each value a data emit can select is opened from the bytes gen/bin writes (no baked copy: its tables kouts and kins share a record, which E8005 refuses in baked mode), then each resealed mutant and prefix, each verdict binwire.Verdict's in TypeScript mode (noneArg, armMismatch, depth); a Node nested 513 levels deep is depth; and a [Bool] whose argument reads none is noneArg at its bit set (BINARY.md §6.3).
func TestBinaryFixtures(t *testing.T) {
	t.Parallel()
	tc := tsc.Find(t)
	src := t.TempDir()
	cases := &binCases{}
	pkgs := binAnalyze(t, binFixturesDir)
	p := pkgs[slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == binFixPkg })]
	var names []string
	for _, v := range binSelectable(p) {
		names = append(names, v.Name)
	}
	data := binModule(t, src, p, binEmit{ir.ModeData, binDataMod, names})
	cases.modules = []string{data}
	files := map[string][]byte{}
	for _, e := range p.Emits {
		if e.Target != ir.TargetBin {
			continue
		}
		written, err := bingen.Generate(p, e)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range written {
			files[f.Path[:len(f.Path)-len(types.BinaryDataExt)]] = f.Content
		}
	}
	for _, v := range binSelectable(p) {
		base := binCase{Name: p.Name + "." + v.Name, Module: "./" + jsName(data), Open: binOpenPrefix + ir.UpperCamel(v.Name)}
		cases.add(t, base, binRead{p: p, v: v, file: files[v.Name]})
		binMutants(t, cases, base, binRead{p: p, v: v, file: files[v.Name]})
	}
	tree := binValueOf(p, binFixTree)
	deep := append(bytes.Repeat([]byte{1}, binDeepLevels-1), 0)
	binPin(t, "513 levels", binRead{p: p, v: tree, file: binValueFile(tree.Schema, deep)}, "depth")
	cases.add(t, binCase{Name: "513 levels", Module: "./" + jsName(data), Open: binOpenPrefix + ir.UpperCamel(binFixTree)}, binRead{p: p, v: tree, file: binValueFile(tree.Schema, deep)})
	flags := binValueOf(p, binFixFlags)
	none := binValueFile(flags.Schema, []byte{0, 1, 1})
	binPin(t, "a [Bool] whose argument reads none", binRead{p: p, v: flags, file: none}, "noneArg")
	cases.add(t, binCase{Name: "a [Bool] whose argument reads none", Module: "./" + jsName(data), Open: binOpenPrefix + ir.UpperCamel(binFixFlags)}, binRead{p: p, v: flags, file: none})
	binRun(t, tc, src, cases, binVectorsJS)
}

// binValueFile is a value file (kind 0, BINARY.md §5) of one row, whatever its bytes, with its schema and checksums.
func binValueFile(schema string, row []byte) []byte {
	pad := func(b []byte) []byte { return append(b, make([]byte, (binAlign-len(b)%binAlign)%binAlign)...) }
	head := binary.LittleEndian.AppendUint64(nil, 0x0a1a0a0d424e4389)
	head = binary.LittleEndian.AppendUint32(head, binVersion)
	head = binary.LittleEndian.AppendUint32(head, 0)
	head = binary.LittleEndian.AppendUint64(head, 0)
	head = binary.LittleEndian.AppendUint16(head, uint16(len(schema)))
	head = pad(append(head, schema...))
	dir := len(head)
	head = append(head, make([]byte, binDirEntry+binTail)...)
	chunk := pad(append(binary.LittleEndian.AppendUint32(nil, uint32(len(row))), row...))
	crc := crc32.MakeTable(crc32.Castagnoli)
	binary.LittleEndian.PutUint32(head[binHeadAt:], uint32(len(head)))
	binary.LittleEndian.PutUint32(head[binRowsAt:], 1)
	binary.LittleEndian.PutUint32(head[dir:], uint32(len(head)+len(chunk)))
	binary.LittleEndian.PutUint32(head[dir+binU32:], crc32.Checksum(chunk, crc))
	binary.LittleEndian.PutUint32(head[len(head)-binTail:], crc32.Checksum(head[:len(head)-binTail], crc))
	return append(head, chunk...)
}
