package cppgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	// fpSrc is the fnparams fixture: split package fns, one parameter of each type the pure function takes as the public one does not, and an optional sized result.
	fpSrc    = "testdata/fnparams/src"
	fpMain   = "fnparams_main.cpp"
	fpWant   = "fnparams_want.txt"
	fpHeader = "p/p.gen.h"
)

var fpBuild stBuilt

// fpFiles are the fixture's baked outputs, built once.
func fpFiles(t *testing.T) map[string][]byte {
	t.Helper()
	fpBuild.once.Do(func() { fpBuild.files, fpBuild.err = buildFixture(fpSrc, lkBaked) })
	if fpBuild.err != nil {
		t.Fatal(fpBuild.err)
	}
	return fpBuild.files
}

// CODEGEN.md §5.10, CONFORMANCE.md §2.3, DECISIONS 644 (D-FNRESULT): the public function of a split package fn takes its parameters as the pure function does (a Duration its milliseconds as int64_t, an optional std::optional<int64_t>, a String std::string_view, a Float32 float, an enum its type with a second parameter, a list a const std::vector<int64_t>&), passes them unconverted, and converts only its result: an optional sized result through std::optional's converting constructor. It fails when the public function takes getter types or converts a parameter.
func TestSplitFnParamTypes(t *testing.T) {
	header := string(fpFiles(t)[fpHeader])
	for _, want := range []string{
		"inline uint8_t PDur(int64_t w) {\n    return static_cast<uint8_t>(detail::pDur(w));\n}",
		"inline uint8_t POpt(int64_t x, std::optional<int64_t> y) {\n    return static_cast<uint8_t>(detail::pOpt(x, y));\n}",
		"inline uint8_t PStr(std::string_view t) {\n    return static_cast<uint8_t>(detail::pStr(t));\n}",
		"inline uint8_t PF32(float x) {\n    return static_cast<uint8_t>(detail::pF32(x));\n}",
		"inline uint8_t PList(const std::vector<int64_t>& xs) {\n    return static_cast<uint8_t>(detail::pList(xs));\n}",
		"inline std::optional<int8_t> PRes(int64_t x) {\n    return std::optional<int8_t>(detail::pRes(x));\n}",
		"inline uint8_t PHue(Hue c, int64_t n) {\n    return static_cast<uint8_t>(detail::pHue(c, n));\n}",
	} {
		if !strings.Contains(header, want) {
			t.Errorf("%s lacks:\n%s", fpHeader, want)
		}
	}
}

// CODEGEN.md §5.10, §9, CONFORMANCE.md §2.3, DECISIONS 644 (D-FNRESULT): the fixture compiles warning-free with g++ and clang++ (-std=c++17 -Wall -Wextra -Wpedantic -Werror) and its public functions, called with each parameter type, give the narrowed value, E3201 for an argument or a result outside its sized type, and an optional sized result its value or none. The MSVC /W4 C4244 of the optional conversion is not checked here.
func TestSplitFnParamsRun(t *testing.T) {
	t.Parallel()
	dir, sources := stLayout(t, fpFiles(t), "")
	copyFile(t, filepath.Join("testdata", "main", fpMain), filepath.Join(dir, "main.cpp"), same)
	want, err := os.ReadFile(filepath.Join("testdata", "main", fpWant))
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range buildAndRun(t, dir, sources) {
		if got != string(want) {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	}
}
