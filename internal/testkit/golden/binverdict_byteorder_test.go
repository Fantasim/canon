package golden

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/cc"
)

// byteOrderRule is a construct a generated binary reader never holds, with a sample of it that the rule must match (the pin that the scan can fail) and, when the rule has an allowed form, a sample of that form it must not flag.
type byteOrderRule struct {
	what    string
	re      *regexp.Regexp
	sample  string
	allowed *regexp.Regexp
	fine    string
}

// flags reports the first match of r in text that r does not allow: allowed, when set, is anchored at the match's start.
func (r byteOrderRule) flags(text string) (string, bool) {
	for _, loc := range r.re.FindAllStringIndex(text, -1) {
		if r.allowed == nil || !r.allowed.MatchString(text[loc[0]:]) {
			return text[loc[0]:min(loc[1]+len(r.sample), len(text))], true
		}
	}
	return "", false
}

// byteOrderRules are the constructs the generated readers and helpers hold none of, by the extension of the file (BINARY.md §6.6): a host's byte order reaches a value only through a pointer cast, a native-endian helper, a typed array or a copy from the file's bytes; a float's bits are composed by shifts first, then copied from a local integer named u.
var byteOrderRules = map[string][]byteOrderRule{
	".go": {
		{what: "the unsafe package", re: regexp.MustCompile(`"unsafe"`), sample: `import "unsafe"`},
		{what: "binary.NativeEndian", re: regexp.MustCompile(`NativeEndian`), sample: `binary.NativeEndian.Uint32(b)`},
	},
	".h":   cppByteOrderRules,
	".cpp": cppByteOrderRules,
	".ts": {
		{what: "a typed array over file bytes", re: regexp.MustCompile(`new (?:Int16|Uint16|Uint32|Float32|Float64|BigInt64|BigUint64)Array\(`), sample: `new Float64Array(b.buffer)`},
		{what: "an Int32Array over a buffer", re: regexp.MustCompile(`new Int32Array\([^0-9]`), sample: `new Int32Array(b)`},
		{what: "a DataView read without the byte order", re: regexp.MustCompile(`\.(?:get|set)(?:Int16|Uint16|Int32|Uint32|Float32|Float64|BigInt64|BigUint64)\((?:[^,()]|\((?:[^()]|\([^()]*\))*\))*\)`), sample: `c.dv.getFloat64(at(p, 1))`},
		{what: "a typed array made from numbers", re: regexp.MustCompile(`(?:Int16|Uint16|Int32|Uint32|Float32|Float64|BigInt64|BigUint64)Array\.(?:from|of)\(`), sample: `Float64Array.from(b)`},
		{what: "a Uint8Array over the buffer of another typed array made inline (not one over a named Int32Array's buffer)", re: regexp.MustCompile(`new Uint8Array\(\s*new (?:Int16|Uint16|Int32|Uint32|Float32|Float64|BigInt64|BigUint64)Array\(`), sample: `new Uint8Array(new Int32Array(1).buffer)`},
	},
}

// cppByteOrderRules are byteOrderRules of C++ headers and sources.
var cppByteOrderRules = []byteOrderRule{
	{what: "a reinterpreting cast to a wider type", re: regexp.MustCompile(`reinterpret_cast<(?:const )?(?:std::)?(?:u?int\d+_t|float|double)`), sample: `*reinterpret_cast<const uint32_t*>(p)`},
	{what: "a C-style cast of bytes to a wider integer", re: regexp.MustCompile(`\*\s*\(\s*(?:const\s+)?(?:std::)?u?int(?:16|32|64)_t\s*\*\s*\)`), sample: `*(const uint32_t*)p`},
	{what: "a C-style cast of bytes to a wider integer in parentheses", re: regexp.MustCompile(`\(\s*\(\s*(?:const\s+)?(?:std::)?u?int(?:16|32|64)_t\s*\*\s*\)`), sample: `((const uint32_t*)p)[0]`},
	{what: "std::bit_cast", re: regexp.MustCompile(`bit_cast\s*<`), sample: `std::bit_cast<float>(p)`},
	{what: "memmove", re: regexp.MustCompile(`\bmemmove\(`), sample: `std::memmove(&v, p, sizeof v)`},
	{what: "a copy from other bytes than a local integer u", re: regexp.MustCompile(`\bmemcpy\(`), sample: `std::memcpy(&v, p, sizeof v)`,
		allowed: regexp.MustCompile(`^memcpy\(\s*&\w+\s*,\s*&u\s*,`), fine: `std::memcpy(&v, &u, sizeof v)`},
}

// The text that makes a golden a binary reader or its helper, and the helpers a runtime keeps by name (BINARY.md §6.6): the `.cbin` of a generated reader's labels, Go's rt/bin.go, C++'s canon_runtime_bin.h, and the TypeScript runtime that a data module holds, which names its failures with canonBinFail.
const (
	binaryMark   = ".cbin"
	tsRuntime    = "canonBinFail"
	goHelperDir  = "rt"
	goHelperFile = "bin.go"
	cppHelper    = "canon_runtime_bin.h"
	// cDataMark marks a data golden's C directory; its canon_c.h is both modes' runtime, not a reader, and is left out.
	cDataMark  = "canon_c_bin.c"
	cBinHeader = "canon_c_bin.h"
	// cGeneratedMark is in the name of a generated C file, which reads no file byte itself (ADR-0031 §5.4).
	cGeneratedMark = ".gen."
)

// The helpers the goldens hold, pinned: a golden added or removed changes them, and the scan must still reach each helper.
const (
	goHelpersPinned  = 10
	cppHelpersPinned = 12
	tsHelpersPinned  = 8
	// cDataDirsPinned and cDataFilesPinned are the data goldens' C directories and the .c and .h files judged in them.
	cDataDirsPinned  = 2
	cDataFilesPinned = 8
)

// helperKind names the runtime helper of the file at p with body, "" for a file that is none: by name for Go and C++ (every canon_runtime_json.h is left out), by the binary runtime's own text for TypeScript.
func helperKind(p, body string) string {
	ext, base := filepath.Ext(p), filepath.Base(p)
	switch {
	case ext == ".go" && base == goHelperFile && filepath.Base(filepath.Dir(p)) == goHelperDir:
		return ".go"
	case ext == ".h" && base == cppHelper:
		return ".h"
	case ext == ".ts" && strings.Contains(body, tsRuntime):
		return ".ts"
	}
	return ""
}

// cDataFile reports that p is a .c or .h file of a data golden, which cc.ByteOrderPatterns judge (ADR-0031 §5.4).
func cDataFile(p string) bool {
	ext, base := filepath.Ext(p), filepath.Base(p)
	if (ext != ".c" && ext != ".h") || base == cRuntimeFile {
		return false
	}
	_, err := os.Stat(filepath.Join(filepath.Dir(p), cDataMark))
	return err == nil
}

// generatedReads are the reads of file bytes in body, read from p, where p is a generated file (ADR-0031 §5.4), and whether it is one.
func generatedReads(t *testing.T, p, body string) (reads []string, generated bool) {
	t.Helper()
	if !strings.Contains(filepath.Base(p), cGeneratedMark) {
		return nil, false
	}
	return cc.ByteReads(string(readFile(t, filepath.Join(filepath.Dir(p), cBinHeader))), body), true
}

// ADR-0031 §5.4: a read of a file's byte put into a data golden's generated reader is found.
func TestNoHostByteOrderPlantedRead(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(examplesDir, filepath.FromSlash(useOut), "c", "binary", "*.gen.c"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no generated C file to plant in: %v", err)
	}
	text := string(readFile(t, paths[0]))
	if reads, generated := generatedReads(t, paths[0], text); !generated || len(reads) != 0 {
		t.Fatalf("%s: generated %v, reads %v", paths[0], generated, reads)
	}
	planted := text + "static uint32_t planted(const uint8_t *q) {\n    return q[0];\n}\n"
	if reads, _ := generatedReads(t, paths[0], planted); len(reads) == 0 {
		t.Error("the planted read passes the scan")
	}
}

// scanByteOrder fails t for each rule body, read from p, breaks.
func scanByteOrder(t *testing.T, p, body string, rules []byteOrderRule) {
	t.Helper()
	for _, r := range rules {
		if at, bad := r.flags(body); bad {
			t.Errorf("%s holds %s: %q", p, r.what, strings.TrimSpace(at))
		}
	}
}

// ADR-0031 §5.4: a wrong 32-bit read put into a data golden's runtime header is found.
func TestNoHostByteOrderPlanted(t *testing.T) {
	name := filepath.Join(examplesDir, filepath.FromSlash(useOut), "c", "binary", cBinHeader)
	if !cDataFile(name) {
		t.Fatalf("%s is not scanned as a data golden", name)
	}
	planted := cc.PlantWideRead(string(readFile(t, name)))
	if len(planted) == 0 {
		t.Fatalf("%s holds no shared read to plant in", name)
	}
	for i, text := range planted {
		if len(cc.ByteOrderFaults(name, text)) == 0 {
			t.Errorf("wide read %d passes the scan", i)
		}
	}
}

// BINARY.md §6.6 (ADR-0028 A8, A21): the generated readers and helpers of every golden contain no `unsafe`, `binary.NativeEndian`, reinterpreting cast, copy from the file's bytes or typed array over them: a text scan of every golden that reads a `.cbin`, and of every binary runtime helper by name (Go rt/bin.go, C++ canon_runtime_bin.h, the TypeScript runtime of a data module), whose count is pinned. Go reads through shifts, C++ through shifts and a bit copy of a local integer, TypeScript through a Uint8Array and DataView reads that name the little-endian order. Each rule is pinned to match a sample of its construct and not to flag its allowed form, so it cannot pass by matching nothing.
func TestNoHostByteOrder(t *testing.T) {
	for _, rules := range slices.Collect(maps.Values(byteOrderRules)) {
		for _, r := range rules {
			if _, ok := r.flags(r.sample); !ok {
				t.Errorf("the rule for %s does not flag its own sample %q", r.what, r.sample)
			}
			if _, ok := r.flags(r.fine); r.fine != "" && ok {
				t.Errorf("the rule for %s flags its allowed form %q", r.what, r.fine)
			}
		}
	}
	root, err := filepath.Abs(examplesDir)
	if err != nil {
		t.Fatal(err)
	}
	scanned, helpers := 0, map[string]int{}
	cDirs, cFiles, cGenerated := map[string]bool{}, 0, 0
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == fixturesDir {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.Contains(filepath.ToSlash(p), "/"+expectedDir+"/") {
			return nil
		}
		if cDataFile(p) {
			body, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			cDirs[filepath.Dir(p)], cFiles = true, cFiles+1
			for _, f := range cc.ByteOrderFaults(p, string(body)) {
				t.Errorf("%s holds %s", p, f)
			}
			reads, generated := generatedReads(t, p, string(body))
			if generated {
				cGenerated++
			}
			for _, f := range reads {
				t.Errorf("%s reads file bytes: %s", p, f)
			}
			return nil
		}
		rules := byteOrderRules[filepath.Ext(p)]
		if rules == nil {
			return nil
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		kind := helperKind(p, string(body))
		if kind == "" && !strings.Contains(string(body), binaryMark) {
			return nil
		}
		if kind != "" {
			helpers[kind]++
		}
		scanned++
		scanByteOrder(t, p, string(body), rules)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if helpers[".go"] != goHelpersPinned || helpers[".h"] != cppHelpersPinned || helpers[".ts"] != tsHelpersPinned {
		t.Errorf("helpers scanned: %d Go, %d C++, %d TypeScript; pinned %d, %d, %d", helpers[".go"], helpers[".h"], helpers[".ts"], goHelpersPinned, cppHelpersPinned, tsHelpersPinned)
	}
	if len(cDirs) != cDataDirsPinned || cFiles != cDataFilesPinned {
		t.Errorf("C data goldens scanned: %d directories, %d files; pinned %d, %d", len(cDirs), cFiles, cDataDirsPinned, cDataFilesPinned)
	}
	if cGenerated == 0 {
		t.Error("no generated C file of a data golden was scanned for reads of file bytes")
	}
	t.Logf("%d goldens scanned, and %d C files of data goldens, %d of them generated", scanned, cFiles, cGenerated)
}
