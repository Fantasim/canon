package tsgen_test

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"
	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/testkit/specfence"
)

const (
	binaryHeading = "### 8.3 Binary data reader"
	binBodyOpen   = " {"
	binBodyEnd    = ";"
)

// binRuntimeFiles are the binary runtime text (CODEGEN.md §8.3).
var binRuntimeFiles = []string{"runtime/binary.ts.txt"}

// binAPI are the units of CODEGEN.md §8.3's fence.
var binAPI = []string{"CanonRange", "CanonFetchRange", "CanonData", "canonHeadSize", "canonFetchHead"}

// binRuntime is the binary runtime texts, joined.
func binRuntime(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, f := range binRuntimeFiles {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(data)
	}
	return b.String()
}

// CODEGEN.md §8.3: the exported binary API is normative text: the units CanonRange, CanonFetchRange, CanonData, canonHeadSize and canonFetchHead of the runtime equal the fence of §8.3, a function's doc and signature its declaration there.
func TestBinaryAPIIsTheSpecs(t *testing.T) {
	fence := specfence.Block(t, codegenSpec, binaryHeading, fenceLang)
	units := tsgen.BinaryUnits()
	var got []string
	for _, name := range binAPI {
		text, ok := units[name]
		if !ok {
			t.Fatalf("the runtime has no unit %s", name)
		}
		if lines := strings.Split(text, "\n"); strings.Contains(lines[1], "function ") {
			text = lines[0] + "\n" + strings.TrimSuffix(lines[1], binBodyOpen) + binBodyEnd
		}
		got = append(got, text)
	}
	if want := strings.TrimSuffix(fence, "\n"); strings.Join(got, "\n\n") != want {
		t.Errorf("the binary API differs from CODEGEN.md §8.3:\n--- want\n%s\n--- got\n%s", want, strings.Join(got, "\n\n"))
	}
}

// BINARY.md §6.6, ADR-0028 §8 D6 (A21): no typed array is laid over the file's bytes: the runtime builds none but the CRC table, and reads every multi-byte value by shifts or a little-endian DataView getter.
func TestNoTypedArrayOverFileBytes(t *testing.T) {
	text := binRuntime(t)
	for _, typed := range []string{"Uint32Array(", "Float64Array(", "Float32Array(", "BigInt64Array(", "BigUint64Array(", "Int16Array(", "Uint16Array("} {
		if strings.Contains(text, typed) {
			t.Errorf("the binary runtime builds a %s", strings.TrimSuffix(typed, "("))
		}
	}
	if n := strings.Count(text, "Int32Array("); n != 1 || !strings.Contains(text, "t = new Int32Array(2048)") {
		t.Errorf("the binary runtime builds %d Int32Array, want only the CRC table's", n)
	}
	getters := regexp.MustCompile(`\.get(?:Uint|Int|Float|BigInt|BigUint)\d+\(([^)]*)\)`)
	for _, m := range getters.FindAllStringSubmatch(text, -1) {
		if !strings.HasSuffix(m[1], ", true") {
			t.Errorf("%s reads without littleEndian true", m[0])
		}
	}
	if len(getters.FindAllString(text, -1)) == 0 {
		t.Error("no DataView getter: floats are read some other way")
	}
}

// ADR-0028 §8 D9 (D-GOBINAGREE's TypeScript twin): the runtime's literal limits are binwire's, and the head's first request is 65,536 bytes.
func TestTSBinRuntimeConstants(t *testing.T) {
	text := binRuntime(t)
	want := map[string]int{
		"binChunkRows": binwire.ChunkRows, "binMinHead": binwire.MinHeadBytes, "binMaxFile": binwire.MaxFileBytes,
		"binMaxCount": binwire.MaxCount, "binMaxDepth": binwire.MaxDepth, "binMaxSchema": binwire.MaxSchemaBytes,
		"binHeadProbe": 1 << 16,
	}
	for name, n := range want { //canon:unordered each limit checked alone
		m := regexp.MustCompile(`(?m)^const ` + name + ` = (\d+);$`).FindStringSubmatch(text)
		if m == nil || m[1] != strconv.Itoa(n) {
			t.Errorf("%s: %v, want %d", name, m, n)
		}
	}
}

// D-BINTEXTS, ERRORS.md §1.6: every refusal template a generated reader passes, over every case and example golden, is an E8154 template; the runtime's own are, and §8.3's section words are diag's.
func TestTSBinTemplatesAreE8154(t *testing.T) {
	t.Parallel()
	var templates []string
	for _, v := range diag.E8154.Def().Variants {
		templates = append(templates, v.Template)
	}
	literal := regexp.MustCompile(`"(\{file\}[^"]*)"`)
	seen := 0
	for _, f := range append(generatedFiles(t), exampleFiles(t)...) {
		for _, m := range literal.FindAllStringSubmatch(string(f.Content), -1) {
			seen++
			if !slices.Contains(templates, m[1]) {
				t.Errorf("%s: %q is no template of %s", f.Path, m[1], diag.E8154.Def().Code)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no generated reader passes a template")
	}
	text := binRuntime(t)
	for _, k := range []diag.Kind{diag.KindBinDirectory, diag.KindBinKeyColumn, diag.KindBinOrder, diag.KindBinRetired} {
		if !strings.Contains(text, `, "`+k.Word()+`")`) {
			t.Errorf("the runtime names no section %q", k.Word())
		}
	}
}
