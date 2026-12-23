package cppgen_test

import (
	"bytes"
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/types"
)

const parityModule = "example.com/parity"

// Labels of the records holding a data file's rows or value: the types-mode decoders the parity drivers read (CODEGEN.md §5.13).
const (
	shelfRows = "ShelfRows"
	itemRows  = "ItemRows"
	configDoc = "ConfigDoc"
	holderDoc = "HolderDoc"
)

// typesEmits are package p's C++ and Go emits in types mode (ADR-0028 §6: the JSON-token cases of loader parity move to types mode in both targets).
func typesEmits(p *ir.Package, last string) []*ir.Emit {
	return []*ir.Emit{
		{Target: ir.TargetCpp, Out: "out/cpp/", Dir: p.Dir + "/out/cpp", Mode: ir.ModeTypes, Namespace: "demo::" + last},
		{Target: ir.TargetGo, Out: "out/go/", Dir: p.Dir + "/out/go", GoImport: parityModule + "/" + last, Mode: ir.ModeTypes, GoPackage: last},
	}
}

// translatedOnly is fns less the stored ones, which types mode has no data for (E8014, CODEGEN.md §5.13).
func translatedOnly(fns []*ir.ExportFn) []*ir.ExportFn {
	var out []*ir.ExportFn
	for _, fn := range fns {
		if fn.Kind == ir.FnTranslated {
			out = append(out, fn)
		}
	}
	return out
}

// holding is a record named name of package pkg with one field, wire, of type t: a data file's rows or value, read by a types-mode decoder that ignores the file's $schema (CODEGEN.md §5.13).
func holding(pkg, name, wire string, t ir.TypeRef) *ir.Record {
	return &ir.Record{Pkg: pkg, Name: name, Fields: []*ir.Field{field(wire, wire, "", t)}}
}

// parityPackage is the constructs fixture in types mode in C++ and Go, its stored fns left out (E8014), with a record holding each data file's rows or value: ShelfRows (the shelves keyed by id), ItemRows (the items, a list) and ConfigDoc (the config).
func parityPackage() (*ir.Package, *ir.Emit) {
	p := constructs()
	p.Fns = nil
	byName := map[string]*ir.Record{}
	for _, ty := range p.Types {
		if r, ok := ty.(*ir.Record); ok {
			r.Methods = translatedOnly(r.Methods)
			byName[r.Name] = r
		}
	}
	shelf, item := ir.TypeRef{Kind: types.Record, Named: byName["Shelf"]}, ir.TypeRef{Kind: types.Record, Named: byName["Item"]}
	p.Types = append(p.Types,
		holding(shopPkg, shelfRows, "rows", ir.TypeRef{Kind: types.List, Elem: &shelf, KeyedBy: &ir.KeyField{Name: "id", WirePath: []string{"id"}}}),
		holding(shopPkg, itemRows, "rows", listOf(item)),
		holding(shopPkg, configDoc, "value", ir.TypeRef{Kind: types.Record, Named: byName["Config"]}))
	p.Emits = typesEmits(p, "shop")
	return p, p.Emits[1]
}

// nestParityPackage is nestPackage in types mode in C++ and Go, Holder's lookup left out (E8014), with HolderDoc holding the value (log-2026-09-24 A1: duplicate ids of every keyable() type, TYPES.md §9.1).
func nestParityPackage() (*ir.Package, *ir.Emit) {
	p := nestPackage()
	var holder *ir.Record
	for _, ty := range p.Types {
		if r, ok := ty.(*ir.Record); ok && r.Name == "Holder" {
			holder, r.Methods = r, nil
		}
	}
	p.Types = append(p.Types, holding(nestPkg, holderDoc, "value", ir.TypeRef{Kind: types.Record, Named: holder}))
	p.Emits = typesEmits(p, "nest")
	return p, p.Emits[1]
}

// parityUnit is one package's C++ sources and Go build input for TestLoaderParity.
type parityUnit struct {
	pkg     *ir.Package
	goEmit  *ir.Emit
	cppFile string
}

// log-2026-09-24 "Loader parity", A1 and A1 C++ Float32, CODEGEN.md §5.13, ADR-0028 §6: the Go and C++ types-mode decoders of demo.shop and demo.nest, reading the text (Go Decode<T>, C++ Parse), turn the same files, canon-written or edited by hand (some read by the C++ driver under a ',' locale), into byte-identical lines, and those are the vocabulary's. The data loaders' cases ($schema, $id, $retired, stored results, refs) went with the JSON data loader: binary parity is TestBinaryVerdicts'.
func TestLoaderParity(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated Go and C++")
	}
	shopP, shopGo := parityPackage()
	nestP, nestGo := nestParityPackage()
	units := []parityUnit{{shopP, shopGo, "shop.gen.cpp"}, {nestP, nestGo, "nest.gen.cpp"}}
	dir := t.TempDir()
	cases := append(append(append([]strictCase{}, strictCases()...), nestCases()...), float32Cases()...)
	if loc, err := buildCommaLocale(t); err != nil {
		t.Logf("no ',' locale can be built here, its cases are left out: %v", err)
		cases = withoutMode(cases, commaLocale)
	} else {
		t.Setenv("LOCPATH", loc)
	}
	args, wants := make([]string, len(cases)), make([]string, len(cases))
	for i, c := range cases {
		args[i], wants[i] = c.write(t, dir)
	}
	check := func(target, out string) {
		got := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(got) != len(cases) {
			t.Fatalf("%s: %d lines for %d cases:\n%s", target, len(got), len(cases), out)
		}
		for i, c := range cases {
			if got[i] != wants[i] {
				t.Errorf("%s: %s (%s):\n got %s\nwant %s", target, c.name, c.rule, got[i], wants[i])
			}
		}
	}
	check("go", runGo(t, units, "strict_main.go", args))
	sources := []string{"main.cpp"}
	for _, u := range units {
		writeFiles(t, dir, generate(t, u.pkg))
		sources = append(sources, u.cppFile)
	}
	copyFile(t, filepath.Join("testdata", "main", "strict_main.cpp"), filepath.Join(dir, "main.cpp"), same)
	for _, out := range buildAndRun(t, dir, sources, args...) {
		check("c++", out)
	}
}

// runGo builds every unit's Go loaders and the driver testdata/main/<driver> into one module and
// runs it with args.
func runGo(t *testing.T, units []parityUnit, driver string, args []string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(path string, content []byte) {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", []byte("module "+parityModule+"\n\ngo "+strings.TrimPrefix(version.Lang(runtime.Version()), "go")+"\n"))
	for _, u := range units {
		files, err := gogen.Generate(u.pkg, u.goEmit)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			write(u.goEmit.GoPackage+"/"+f.Path, f.Content)
		}
	}
	copyFile(t, filepath.Join("testdata", "main", driver), filepath.Join(dir, "main.go"), same)
	bin := filepath.Join(dir, exe("driver"))
	build := exec.Command("go", "build", "-trimpath", "-o", bin, ".")
	build.Dir = dir
	if out, err := cxx.Combined(build); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	var stdout, stderr bytes.Buffer
	run := exec.Command(bin, args...)
	run.Stdout, run.Stderr = &stdout, &stderr
	if err := run.Run(); err != nil {
		t.Fatalf("go driver: %v\n%s%s", err, stdout.String(), stderr.String())
	}
	return stdout.String()
}
