package cppgen_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	// frSrc is the fnresult fixture: lookups f* over 8,192 cells against translations g* over 8,193, sized parameters, and translated bodies calling split fns.
	frSrc    = "testdata/fnresult/src"
	frHeader = "p/p.gen.h"
	frMain   = "fnresult_main.cpp"
	frWant   = "fnresult_want.txt"
	frInt64  = "int64_t "
	frSep    = ", "
)

var frBuild stBuilt

// frFiles are the fixture's baked outputs, built once.
func frFiles(t *testing.T) map[string][]byte {
	t.Helper()
	frBuild.once.Do(func() { frBuild.files, frBuild.err = buildFixture(frSrc, lkBaked) })
	if frBuild.err != nil {
		t.Fatal(frBuild.err)
	}
	return frBuild.files
}

// frSignature is the first declaration or definition of the function name at the start of a header line: its return type with `inline` and `constexpr` stripped, and its parameters.
func frSignature(t *testing.T, header, name string) (result string, params []string) {
	t.Helper()
	re := regexp.MustCompile(`(?m)^(?:inline )?(?:constexpr )?(\S.*?) ` + regexp.QuoteMeta(name) + `\(([^)]*)\)(?: \{|;)$`)
	m := re.FindStringSubmatch(header)
	if m == nil {
		t.Fatalf("%s declares no %s", frHeader, name)
	}
	return m[1], strings.Split(m[2], frSep)
}

// CODEGEN.md §5.10, DECISIONS 644 (D-FNRESULT), 530 (D-INTLOOKUP): a package-level fn returns its result as a getter of its type does whatever its class: the lookup F over 8,192 cells and the translation G over 8,193 declare the same C++ return type, constexpr stripped (uint8_t, std::optional<int8_t>, std::chrono::milliseconds, int32_t, and with a sized parameter uint8_t), and every parameter of G is int64_t. Before D-FNRESULT, G returned int64_t, std::optional<int64_t> or the milliseconds' count.
func TestPublicResultIgnoresClass(t *testing.T) {
	header := string(frFiles(t)[frHeader])
	for _, c := range []struct{ f, g, want string }{
		{"FU8", "GU8", "uint8_t"}, {"FI8", "GI8", "std::optional<int8_t>"}, {"FDur", "GDur", "std::chrono::milliseconds"},
		{"FI32", "GI32", "int32_t"}, {"FPair", "GPair", "uint8_t"},
	} {
		fr, _ := frSignature(t, header, c.f)
		gr, gp := frSignature(t, header, c.g)
		if fr != c.want || gr != c.want {
			t.Errorf("%s returns %s and %s returns %s, want %s for both", c.f, fr, c.g, gr, c.want)
		}
		for i, p := range gp {
			if !strings.HasPrefix(p, frInt64) {
				t.Errorf("%s's parameter %d is %q, want int64_t (DECISIONS 530, 644)", c.g, i, p)
			}
		}
	}
}

// CODEGEN.md §5.10, DECISIONS 644 (D-FNRESULT): the public function of a split package-level fn without a structured parameter takes the pure parameter types and passes them unconverted, only its result converting: wide's UInt16 and Int8 and gPair's UInt8 are int64_t, checked on entry by the pure function. It fails when the public function takes getter types (uint16_t, int8_t), as a method's does.
func TestSplitFnTakesPureParams(t *testing.T) {
	header := string(frFiles(t)[frHeader])
	for _, want := range []string{
		"inline uint16_t Wide(int64_t x, int64_t y) {\n    return static_cast<uint16_t>(detail::wide(x, y));\n}",
		"inline uint8_t GPair(int64_t x, int64_t y) {\n    return static_cast<uint8_t>(detail::gPair(x, y));\n}",
		"inline std::chrono::milliseconds GDur(int64_t x) {\n    return std::chrono::milliseconds(detail::gDur(x));\n}",
	} {
		if !strings.Contains(header, want) {
			t.Errorf("%s lacks:\n%s", frHeader, want)
		}
	}
}

// CONFORMANCE.md §2.2, CODEGEN.md §5.10, DECISIONS 644 (D-FNRESULT): a translated body calling a split package fn calls its pure function, at the pure types (b adds 1 to a's widened integer, d 1 ms to c's milliseconds), and the pure function of a callee defined after its caller (c after d) is declared in detail first.
func TestSplitCalleeIsPure(t *testing.T) {
	header := string(frFiles(t)[frHeader])
	for _, want := range []string{
		"inline int64_t c(int64_t x);\n",
		"canon::AddInt(detail::a(x), 1)",
		"canon::AddInt(detail::c(x), 1)",
	} {
		if !strings.Contains(header, want) {
			t.Errorf("%s lacks:\n%s", frHeader, want)
		}
	}
	for _, public := range []string{"A(x)", "C(x)"} {
		if strings.Contains(header, "canon::AddInt("+public) {
			t.Errorf("%s: a translated body calls the public function %s", frHeader, public)
		}
	}
}

// CODEGEN.md §5.10, §9, CONFORMANCE.md §2.2, §2.3, §2.4, DECISIONS 644 (D-FNRESULT): the fixture compiles warning-free with g++ and clang++ (-std=c++17 -Wall -Wextra -Wpedantic -Werror), every public function's type equals its lookup twin's (static_assert), and under a handler that returns an in-domain call gives the narrowed value, an argument outside the domain E3204 or outside its sized type E3201 (G(8193), F(8192), wide(65536, 1)), a result outside its type E3201, and b and d compute on a's and c's pure results.
func TestPublicResultRuns(t *testing.T) {
	t.Parallel()
	dir, sources := stLayout(t, frFiles(t), "")
	copyFile(t, filepath.Join("testdata", "main", frMain), filepath.Join(dir, "main.cpp"), same)
	want, err := os.ReadFile(filepath.Join("testdata", "main", frWant))
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range buildAndRun(t, dir, sources) {
		if got != string(want) {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	}
}
