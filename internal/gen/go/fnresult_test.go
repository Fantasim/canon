package gogen_test

import (
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	gotypes "go/types"
	"strings"
	"testing"
)

const (
	fnResultSrc = "testdata/fnresult/src"
	fnResultMod = "example.com/fnresult"
	fnResultGen = "go/p/p.gen.go"
	fnParamsSrc = "testdata/fnparams/src"
	fnParamsMod = "example.com/fnparams"
)

// fnResultDecls parses the fixture's generated Go and returns its package-level functions by name.
func fnResultDecls(t *testing.T, files map[string][]byte) map[string]*ast.FuncDecl {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), fnResultGen, files[fnResultGen], 0)
	if err != nil {
		t.Fatal(err)
	}
	decls := map[string]*ast.FuncDecl{}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil {
			decls[fd.Name.Name] = fd
		}
	}
	return decls
}

// fieldTypes are a field list's types, one per name, as Go writes them.
func fieldTypes(l *ast.FieldList) []string {
	var out []string
	if l == nil {
		return out
	}
	for _, f := range l.List {
		n := max(len(f.Names), 1)
		for range n {
			out = append(out, gotypes.ExprString(f.Type))
		}
	}
	return out
}

// CODEGEN.md §5.10, DECISIONS 644 (D-FNRESULT): a package-level fn returns its result as a getter of its type does whatever its class: the lookup F over 8,192 cells and the translation G over 8,193 return the same Go types (UInt8, Int8?, Duration, Int32, and a sized parameter's family), and the public function of G takes the pure types, every parameter int64.
func TestPublicResultIgnoresClass(t *testing.T) {
	decls := fnResultDecls(t, projectFiles(t, fnResultSrc))
	for _, c := range []struct{ f, g, want string }{
		{"FU8", "GU8", "uint8"}, {"FI8", "GI8", "int8,bool"}, {"FDur", "GDur", "time.Duration"},
		{"FI32", "GI32", "int32"}, {"FPair", "GPair", "uint8"},
	} {
		f, g := decls[c.f], decls[c.g]
		if f == nil || g == nil {
			t.Errorf("p.gen.go lacks %s or %s", c.f, c.g)
			continue
		}
		fr, gr := strings.Join(fieldTypes(f.Type.Results), ","), strings.Join(fieldTypes(g.Type.Results), ",")
		if fr != c.want || gr != c.want {
			t.Errorf("%s returns %s and %s returns %s, want %s for both", c.f, fr, c.g, gr, c.want)
		}
		for i, typ := range fieldTypes(g.Type.Params) {
			if typ != "int64" {
				t.Errorf("%s's parameter %d is %s, want int64 (DECISIONS 530, 644)", c.g, i, typ)
			}
		}
	}
	// A Duration parameter is its milliseconds and an optional UInt8 its int64 value beside its presence, in a file no time otherwise imports (CONFORMANCE.md §2.3).
	params := fnResultDecls(t, projectFiles(t, fnParamsSrc))
	for _, c := range []struct{ name, want string }{{"H", "int64"}, {"K", "int64,int64,bool"}} {
		if fn := params[c.name]; fn == nil {
			t.Errorf("fnparams lacks %s", c.name)
		} else if got := strings.Join(fieldTypes(fn.Type.Params), ","); got != c.want {
			t.Errorf("%s takes %s, want %s (DECISIONS 644)", c.name, got, c.want)
		}
	}
}

// fnResultRuns drives the fixture's public functions: an in-domain call returns the narrowed value at the getter type, an argument outside the domain or the sized type is refused on entry, and a translated body calling a split fn calls its pure function (CODEGEN.md §5.10; CONFORMANCE.md §2.2, §2.3; DECISIONS 644).
const fnResultRuns = `package p

import (
	"testing"
	"time"

	"MOD/go/p/rt"
)

func caught(f func()) (code string) {
	defer func() {
		if r := recover(); r != nil {
			code = r.(*rt.EvalError).Code
		}
	}()
	f()
	return ""
}

func TestPublicResults(t *testing.T) {
	var u8 uint8 = GU8(300)
	var d time.Duration = GDur(3)
	var i32 int32 = GI32(8000)
	var pair uint8 = GPair(32, 255)
	if u8 != 44 || d != 3*time.Millisecond || i32 != 8000 || pair != 31 || FU8(300) != u8 || FDur(3) != d {
		t.Errorf("GU8 %d, GDur %v, GI32 %d, GPair %d", u8, d, i32, pair)
	}
	if v, ok := GI8(5); v != 5 || !ok {
		t.Errorf("GI8(5) = %d, %v", v, ok)
	}
	if _, ok := GI8(200); ok {
		t.Error("GI8(200) is present")
	}
}

func TestSplitCallee(t *testing.T) {
	var a uint8 = A(300)
	var c time.Duration = C(2)
	if a != 44 || B(300) != 45 || B(5) != 6 || c != 2*time.Millisecond || D(5) != 6*time.Millisecond {
		t.Errorf("A %d, B %d, C %v, D %v", a, B(300), c, D(5))
	}
}

func TestPublicEntryChecks(t *testing.T) {
	for name, c := range map[string]struct {
		f    func()
		code string
	}{
		"G past its domain":        {func() { GU8(8193) }, "CODE_RANGE"},
		"G below its domain":       {func() { GDur(-1) }, "CODE_RANGE"},
		"F past its domain":        {func() { FU8(8192) }, "CODE_RANGE"},
		"a sized parameter":        {func() { GPair(0, 256) }, "CODE_WIDTH"},
		"a callee's result":        {func() { B(-1) }, "CODE_WIDTH"},
		"a Duration past its range": {func() { D(9223372036854) }, "CODE_WIDTH"},
	} {
		if got := caught(c.f); got != c.code {
			t.Errorf("%s: %q, want %q", name, got, c.code)
		}
	}
}
`

// CODEGEN.md §5.10, CONFORMANCE.md §1, §2.2, §2.3, §7.2, DECISIONS 644 (D-FNRESULT): the generated module is gofmt- and vet-clean, its conformance vectors pass against the pure functions, and its public functions return the narrowed value at the getter type, refuse an argument outside the domain (E3204) or the sized type (E3201), and a translated body calling a split fn computes on its pure function's milliseconds and widened integer.
func TestPublicResultRuns(t *testing.T) {
	t.Parallel()
	files := projectFiles(t, fnResultSrc)
	files["go.mod"] = []byte("module " + fnResultMod + "\n\ngo " + goVersion(t) + "\n")
	text := strings.NewReplacer("MOD", fnResultMod, "CODE_RANGE", string(eRange), "CODE_WIDTH", string(eWidth)).Replace(fnResultRuns)
	src, err := format.Source([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	files["go/p/runs_test.go"] = src
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// fnParamsRuns drives the split fns of fnparams at their pure parameter types (CONFORMANCE.md §2.3; DECISIONS 644).
const fnParamsRuns = `package p

import (
	"testing"

	"MOD/go/p/rt"
)

func TestPureParameters(t *testing.T) {
	var h, k uint8 = H(2000), K(0, 5, true)
	if h != 2 || H(1000) != 1 || k != 5 || K(0, 0, false) != 3 {
		t.Errorf("H %d, K %d", h, k)
	}
	code := func() (code string) {
		defer func() {
			if r := recover(); r != nil {
				code = r.(*rt.EvalError).Code
			}
		}()
		K(0, 256, true)
		return ""
	}()
	if code != "CODE_WIDTH" {
		t.Errorf("K(0, 256, true): %q, want %q", code, "CODE_WIDTH")
	}
}
`

// CODEGEN.md §5.10, CONFORMANCE.md §2.3, §7.2, DECISIONS 644 (D-FNRESULT): a split fn with a Duration or optional sized parameter, in a file that uses no time otherwise, is gofmt- and vet-clean (no unused import), its vectors pass, and its public function takes the milliseconds and the int64 value as they are.
func TestPublicPureParamsRun(t *testing.T) {
	t.Parallel()
	files := projectFiles(t, fnParamsSrc)
	files["go.mod"] = []byte("module " + fnParamsMod + "\n\ngo " + goVersion(t) + "\n")
	text := strings.NewReplacer("MOD", fnParamsMod, "CODE_WIDTH", string(eWidth)).Replace(fnParamsRuns)
	src, err := format.Source([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	files["go/p/runs_test.go"] = src
	if out, err := goTest(t, files); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
