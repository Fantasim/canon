package golden

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/memo"
)

// The allocation bound's files and slacks (ADR-0028 §9.5; BINARY.md §7).
const (
	claimedRows     = 1<<24 - 1
	claimedAt       = 20
	none8xTail      = 1 << 21
	allocMode       = "alloc"
	refusalCopies   = 2
	refusalArgs     = 64
	allocAgain      = 2
	cppRefusalSlack = 256
	cppRefusalText  = 128
	allocFields     = 7
	cppBytesAt      = 2
	cppSAt          = 3
	cppTextAt       = 4
	heapMiB         = 1 << 20
	heapFloor       = 64 * heapMiB
	nodeOptions     = "NODE_OPTIONS=--max-old-space-size="
	gcOff           = "GOGC=off"
	allocSubjectPkg = "al"
)

// allocSource is the scratch package of the allocation bound's `none8x` (ADR-0028 §9.5, §10.2's `slots`): a record holding a list of optional records, each absent one a bit of a file.
const allocSource = `/// The allocation bound's shapes.
package al

/// A dot.
record Dot {
  /// A number.
  n: Int
}

/// Holds absent dots.
record Slots {
  /// Optional dots.
  slots: [Dot?]
}

/// A value.
let slots: Slots = { slots: [{ n: 1 }, none] }

emit bin { out: "@out/bin/al/" }
emit go { out: "@out/go/al", package: "al", mode: data }
emit cpp { out: "@out/cpp/al", namespace: "bv::al", mode: data }
emit ts { out: "@out/ts/al.ts", mode: data }
`

// allocBuilt is the scratch package built, once.
var allocBuilt memo.Memo[*binBuilt]

// allocProject is the scratch package of allocSource built for the readers' targets.
func allocProject(t *testing.T) *binBuilt {
	t.Helper()
	return allocBuilt.Get(t, "the allocation project", func() *binBuilt {
		return scratchBuilt(t, "alloc", map[string][]byte{allocSubjectPkg + "/" + allocSubjectPkg + canonExt: []byte(allocSource)})
	})
}

// none8x is the file of value bv whose one row is a list claiming 16,777,215 optional elements, all absent, in 2 MiB (BINARY.md §7): its chunk rebuilt, its checksums resealed.
func none8x(bv binValue) []byte {
	row := append([]byte{0xff, 0xff, 0xff, 0x07}, make([]byte, none8xTail)...)
	h := int(binary.LittleEndian.Uint32(bv.file[headAt:]))
	chunk := binary.LittleEndian.AppendUint32(nil, uint32(len(row)))
	chunk = append(chunk, row...)
	chunk = append(chunk, make([]byte, (alignTo-len(chunk)%alignTo)%alignTo)...)
	out := append(bytes.Clone(bv.file[:h]), chunk...)
	binary.LittleEndian.PutUint32(out[dirOf(out):], uint32(len(out)))
	return bindiff.Reseal(out)
}

// Offsets of a file's head (BINARY.md §5.2).
const (
	headAt   = 16
	schemaAt = 24
	fixedLen = 26
	alignTo  = 8
	kindAt   = 12
)

// dirOf is the offset of a file's directory: after the schema, aligned.
func dirOf(file []byte) int {
	n := fixedLen + int(binary.LittleEndian.Uint16(file[schemaAt:]))
	return (n + alignTo - 1) / alignTo * alignTo
}

// claim16M is the file of a table or keyed list whose head claims 16,777,215 rows, resealed; nil for a value file.
func claim16M(file []byte) []byte {
	if file[kindAt] == binwire.KindValue {
		return nil
	}
	out := bytes.Clone(file)
	binary.LittleEndian.PutUint32(out[claimedAt:], claimedRows)
	return bindiff.Reseal(out)
}

// allocFile is a file the alloc mode reads: its value and name and its bytes.
type allocFile struct {
	name  string
	value *ir.Value
	data  []byte
}

// allocFiles are, for x: a good file of each value it reads as the warm-up, then the good files, their hostile files in verdicts.txt (count16M among them) and claim16M of each; and, for the scratch package, none8x.
func (b *binBuilt) allocFiles(t *testing.T, x *binExe, recs []verdictRec) []allocFile {
	t.Helper()
	var out []allocFile
	for _, v := range x.values(t) {
		bv, ok := b.valueOf(x.p.Name, v.Name)
		if !ok {
			t.Fatalf("%s.%s has no file", x.p.Name, v.Name)
		}
		if len(out) == 0 {
			out = append(out, allocFile{"warm-up", v, bv.file})
		}
		out = append(out, allocFile{v.Name + ".good", v, bv.file})
		for _, r := range recs {
			if r.value == fmt.Sprintf(valueFmt, x.p.Name, v.Name) && strings.HasPrefix(r.path, hostileDir+"/") {
				out = append(out, allocFile{r.path, v, b.bytesOf(t, r, bv)})
			}
		}
		if c := claim16M(bv.file); c != nil {
			out = append(out, allocFile{v.Name + ".claim16M", v, c})
		}
		if x.p.Name == allocSubjectPkg {
			out = append(out, allocFile{v.Name + ".none8x", v, none8x(bv)})
		}
	}
	return out
}

// allocS is S of value v of x: n × S bounds what reading a file of n bytes allocates, S the constant the generated reader declares (CODEGEN.md §6, §8.3), as a driver or the source gives it.
var allocSPatterns = map[ir.Target]string{
	ir.TargetGo: `const %sAllocPerByte = ([0-9]+)`,
	ir.TargetTS: `export const %sAllocPerByte = ([0-9]+);`,
}

// perByte is S of value v for a Go or TypeScript reader, read from the generated source of b.
func (b *binBuilt) perByte(t *testing.T, x *binExe, v *ir.Value) int {
	t.Helper()
	name := v.Name
	if x.target == ir.TargetGo {
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	re := regexp.MustCompile(fmt.Sprintf(allocSPatterns[x.target], name))
	ext := goExtension
	if x.target == ir.TargetTS {
		ext = tsExt
	}
	for p, body := range b.out { //canon:unordered one declaration per package
		if strings.HasSuffix(p, ext) && strings.HasPrefix(p, x.e.Dir+"/") {
			if m := re.FindSubmatch(body); m != nil {
				n, _ := strconv.Atoi(string(m[1]))
				return n
			}
		}
	}
	t.Fatalf("%s: no %sAllocPerByte in the generated %v reader", x.p.Name, name, x.target)
	return 0
}

// rawAlloc runs x in alloc mode on reqs, the first the warm-up, with env added, and returns its output.
func (x *binExe) rawAlloc(t *testing.T, reqs []bindiff.Request, env ...string) (out, errs string) {
	t.Helper()
	var in, stdout, stderr strings.Builder
	for _, r := range reqs {
		in.WriteString(r.Value + " " + r.Path + "\n")
	}
	cmd := x.start(allocMode)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(in.String()), &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s alloc: %v\n%s", x.name, err, stderr.String())
	}
	return stdout.String(), stderr.String()
}

// pastBound is each file after the warm-up that allocated more than most(i) bytes; blocks are the driver's per-file results.
type allocBlock struct {
	ok    bool
	err   string
	bytes uint64
	s     int
	text  int
}

// allocBlocks are the results of x's alloc mode over files, each with its S: Go and TypeScript print blocks and take S from the generated source, C++ prints one line of fields per file with its S.
func (b *binBuilt) allocBlocks(t *testing.T, x *binExe, files []allocFile) []allocBlock {
	t.Helper()
	datas, values := make([][]byte, len(files)), make([]string, len(files))
	for i, f := range files {
		datas[i], values[i] = f.data, f.value.Name
	}
	reqs := requests(t, t.TempDir(), values, datas)
	var env []string
	if x.target == ir.TargetGo {
		env = []string{gcOff}
	}
	if x.target == ir.TargetTS {
		_, errs := x.rawAlloc(t, reqs[:1])
		env = []string{nodeOptions + strconv.Itoa(heapLimit(t, errs, b, x, files)/heapMiB+1)}
	}
	out, _ := x.rawAlloc(t, reqs, env...)
	if x.target == ir.TargetCpp {
		return cppBlocks(t, out, files)
	}
	blocks, err := bindiff.ParseAlloc(strings.NewReader(out))
	if err != nil || len(blocks) != len(files)-1 && len(blocks) != len(files) {
		t.Fatalf("%s: %d alloc blocks for %d files: %v", x.name, len(blocks), len(files), err)
	}
	res := make([]allocBlock, len(blocks))
	for i, blk := range blocks {
		res[i] = allocBlock{blk.OK, blk.Err, blk.Bytes, b.perByte(t, x, files[len(files)-len(blocks)+i].value), 0}
	}
	return res
}

// heapLimit is the backstop of a TypeScript run, max(64 MB, the warm-up's heap plus the largest n × S) (ADR-0028 §9.5): the heap printed on stderr after the warm-up.
func heapLimit(t *testing.T, errs string, b *binBuilt, x *binExe, files []allocFile) int {
	t.Helper()
	m := regexp.MustCompile(`(?m)^heap ([0-9]+)$`).FindStringSubmatch(errs)
	if m == nil {
		t.Fatalf("%s: no heap after the warm-up: %q", x.name, errs)
	}
	heap, _ := strconv.Atoi(m[1])
	most := 0
	for _, f := range files {
		most = max(most, len(f.data)*b.perByte(t, x, f.value))
	}
	return max(heapFloor, heap+most)
}

// cppBlocks reads the C++ driver's alloc lines, `<path> <size> <bytes> <S> <refusal text length> <news in Open> <news in the walk>`, one per file after the warm-up.
func cppBlocks(t *testing.T, out string, files []allocFile) []allocBlock {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != len(files)-1 {
		t.Fatalf("%d C++ alloc lines for %d files", len(lines), len(files))
	}
	res := make([]allocBlock, len(lines))
	for i, line := range lines {
		f := strings.Fields(line)
		if len(f) != allocFields {
			t.Fatalf("C++ alloc line %q has %d fields, want %d", line, len(f), allocFields)
		}
		nums := make([]int, len(f))
		for j := 1; j < len(f); j++ {
			nums[j], _ = strconv.Atoi(f[j])
		}
		res[i] = allocBlock{ok: nums[cppTextAt] == 0, bytes: uint64(nums[cppBytesAt]), s: nums[cppSAt], text: nums[cppTextAt]}
	}
	return res
}

// boundOf is the most a reader may allocate on file of n bytes: n × S, and a refusal's rendering (BINARY.md §7).
func boundOf(x *binExe, blk allocBlock, n int) uint64 {
	most := uint64(n * blk.s)
	switch {
	case blk.ok:
	case x.target == ir.TargetGo:
		most += refusalCopies*uint64(len(blk.err)) + refusalArgs
	case x.target == ir.TargetCpp:
		most += uint64(blk.text) + cppRefusalSlack
	}
	return most
}

// allocWithin runs every reader of target of b in alloc mode and fails t for each file that allocates more than its bound; it counts the files read. A file past its bound is read again after the warm-up in a process of its own, allocAgain times at most: the language's runtime allocates now and then beside a reader (Go's, 5 KB once in a gate at load 47), a reader's own excess is there each time.
func (b *binBuilt) allocWithin(t *testing.T, target ir.Target) int {
	t.Helper()
	var recs []verdictRec
	if b.dir != "" {
		recs = b.recordsOf(t)
	}
	checked := 0
	for _, x := range b.readers(t) {
		if x.target != target || x.sanitized {
			continue
		}
		files := b.allocFiles(t, x, recs)
		blocks := b.allocBlocks(t, x, files)
		skip := len(files) - len(blocks)
		for i, blk := range blocks {
			f := files[skip+i]
			most := boundOf(x, blk, len(f.data))
			for again := 0; blk.bytes > most && again < allocAgain; again++ {
				alone := b.allocBlocks(t, x, []allocFile{files[0], f})
				blk = alone[len(alone)-1]
			}
			if blk.bytes > most {
				t.Errorf("%s %s %s: %d bytes allocated, past n × S plus a refusal's rendering = %d", x.name, x.p.Name, f.name, blk.bytes, most)
			}
			checked++
		}
	}
	return checked
}

// allocBound runs every reader of target over the acceptance package, the vectors and the scratch package in alloc mode: after a warm-up open of a valid file in the same process, each file's reading allocates at most n × S bytes.
func allocBound(t *testing.T, target ir.Target) {
	t.Helper()
	t.Parallel()
	checked := 0
	for _, b := range []*binBuilt{acceptance(t), vectors(t), allocProject(t)} {
		checked += b.allocWithin(t, target)
	}
	if checked == 0 {
		t.Fatalf("no file was read in alloc mode for %v", target)
	}
	t.Logf("%d files within n × S", checked)
}

// BINARY.md §7, ADR-0028 §9.5 (BIN-25; D-BINRESOURCE, adjudication C1, R7), the Go driver run with GOGC=off: the bound is the reader's allocation, not the collector's, and a collection that a 134 MB allocation starts allocates its own worker structures, which MemStats.TotalAlloc counts as the reader's (72 KB of 128 allocations measured on none8x): after a warm-up open of a valid file in the same process, each file of the acceptance package's and the vectors' hostile sets, the good files, claim16M (a head claiming 16,777,215 rows) and none8x (16,777,215 absent optional elements in 2 MiB) read through the Go driver's alloc mode allocates at most n × S bytes, S the generated reader's constant, plus a refusal's rendering.
func TestBinAllocBoundGo(t *testing.T) { allocBound(t, ir.TargetGo) }

// The same bound for the C++ driver: operator new's bytes, S the sizeof expression the driver evaluates (kV AllocPerByte), plus the refusal's text and its std::string growth.
func TestBinAllocBoundCpp(t *testing.T) { allocBound(t, ir.TargetCpp) }

// The same bound for the TypeScript driver, a PROXY for CODEGEN §8.3's bound and not the bound (owed 125, ADR-0028 §9.5 as amended 2026-12-13, RULING A): the driver counts, in alloc mode, 8 bytes per slot of an Array built by length and every ArrayBuffer and typed array's bytes, in Open and in the read, refused files included; an array grown by push or written as a literal is not counted, temporaries built by length (seen marks, lookup cells) are counted though §8.3 bounds what stays after a collection, and row objects, Maps and strings are not counted. The heap flag, max(64 MB, the warm-up's heap plus n × S), is a backstop that proves nothing: node 24 lets one large array past it.
func TestBinAllocBoundTS(t *testing.T) { allocBound(t, ir.TargetTS) }
