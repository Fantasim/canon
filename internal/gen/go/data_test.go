package gogen_test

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
)

const dataGoldens = "testdata/data"

// generateData runs the generator twice on each package, outputs keyed by module path (CODEGEN.md §2.7: equal both times).
func generateData(t *testing.T, pkgs ...*ir.Package) map[string][]byte {
	t.Helper()
	return generateDataWith(t, gogen.Generate, pkgs...)
}

// generateDataWith is generateData through gen.
func generateDataWith(t *testing.T, gen generator, pkgs ...*ir.Package) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, p := range pkgs {
		e := p.Emits[0]
		first, err := gen(p, e)
		if err != nil {
			t.Fatalf("%s: %v", p.Name, err)
		}
		again, err := gen(p, e)
		if err != nil {
			t.Fatalf("%s: %v", p.Name, err)
		}
		dir := strings.TrimPrefix(e.GoImport, dataModule+"/")
		for i, f := range first {
			if !bytes.Equal(f.Content, again[i].Content) {
				t.Errorf("%s: %s differs between two runs", p.Name, f.Path)
			}
			out[dir+"/"+f.Path] = f.Content
		}
	}
	return out
}

func shopFiles(t *testing.T) map[string][]byte {
	t.Helper()
	shop := newShop()
	return generateData(t, base(), shop)
}

// CODEGEN.md §5.9–§5.11, §6.1, §6.3: the pipeline's data-mode Go equals its golden.
func TestDataPipelineGolden(t *testing.T) {
	files := generateData(t, potionPipeline())
	checkGoldens(t, files, sortedPaths(files), filepath.Join(dataGoldens, "pipeline"))
}

// CODEGEN.md §4–§6, WIRE.md §5: every construct data mode reads equals its golden.
func TestDataShopGolden(t *testing.T) {
	files := shopFiles(t)
	checkGoldens(t, files, sortedPaths(files), filepath.Join(dataGoldens, "shop"))
}

// runData vets and tests with -race a module of the files, the smoke test and the data files (IMPLEMENTATION-PLAN.md §6 M2 items 3, 5).
func runData(t *testing.T, files map[string][]byte, pkgDir, smoke string, data map[string][]byte) {
	t.Helper()
	dir := writeModule(t, files, pkgDir, smoke, data)
	if out := run(t, dir, exec.Command("gofmt", "-s", "-l", ".")); len(out) > 0 {
		t.Errorf("gofmt -s would change:\n%s", out)
	}
	run(t, dir, exec.Command("go", "vet", "./..."))
	run(t, dir, exec.Command("go", "test", "-race", "-count=1", "./..."))
}

// writeModule writes the files, the smoke test (when given) and the data files into a temporary module and returns its directory.
func writeModule(t *testing.T, files map[string][]byte, pkgDir, smoke string, data map[string][]byte) string {
	t.Helper()
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	dir := t.TempDir()
	write := func(p string, content []byte) {
		path := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", []byte("module "+dataModule+"\n\ngo "+goVersion(t)+"\n"))
	for _, p := range sortedPaths(files) {
		write(p, files[p])
	}
	if smoke != "" {
		src, err := os.ReadFile(smoke)
		if err != nil {
			t.Fatal(err)
		}
		write(pkgDir+"/smoke_test.go", src)
	}
	for _, p := range sortedPaths(data) {
		write(pkgDir+"/testdata/"+p, data[p])
	}
	return dir
}

// goVersion is the installed Go's language version: generated Go targets the current Go only (decision 205).
func goVersion(t *testing.T) string {
	lang := version.Lang(runtime.Version())
	if lang == "" {
		out, err := exec.Command("go", "env", "GOVERSION").Output()
		if err != nil {
			t.Fatal(err)
		}
		lang = version.Lang(strings.TrimSpace(string(out)))
	}
	return strings.TrimPrefix(lang, "go")
}

// M2 items 3, 5, BINARY.md §5.3, §6.1 step 7: the example's potions.cbin loads, another fingerprint, its bytes rewritten and its head resealed, is refused naming both, a failed Reload keeps the snapshot (ADR-0028 §7: the test the switch moves).
func TestDataPipelineRuns(t *testing.T) {
	t.Parallel()
	potions, err := os.ReadFile(filepath.Join("..", "..", "..", "examples", "pipeline", "expected", "potions.cbin"))
	if err != nil {
		t.Fatal(err)
	}
	at := bytes.Index(potions, []byte(potionSchema))
	stale := sealed(potions, replaceAt(at, "pipeline.Potion@00000000"))
	data := map[string][]byte{"good/potions.cbin": potions, "stale/potions.cbin": stale}
	runData(t, generateData(t, potionPipeline()), "pipeline/out/go", "testdata/smoke/data_pipeline_test.go", data)
}

// CODEGEN.md §4–§6, BINARY.md §6: every construct reads, resolves and reports its failures: a Canon project, its stored results the evaluator's.
func TestDataShopRuns(t *testing.T) {
	t.Parallel()
	d := shopBuild(t)
	d.runBuilt(t, "go/shop", "testdata/smoke/data_shop_test.go", shopData(t, d))
}
