package gogen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

const (
	codedProject   = "testdata/codedids/project.txtar"
	codedGolden    = "testdata/codedids/golden"
	codedBakedFile = "bk/bk.gen.go"
	codedRun       = "run"
	codedCheck     = "check"
	codedNeg       = "neg"
	codedLibFile   = "check.go"
	codedStyles    = "json/styles.json"
	codedHolders   = "json/holders.json"
	codedBadDir    = "bad"
	codedRunBaked  = "./run/bk"
	codedRunData   = "./run/dt"
	codedRunTypes  = "./run/ty"
	codedOK        = "ok\n"
	codedKnownPick = `{"tier": "silver"}`
	codedOtherPick = `{"tier": "bronze"}`
	codedKnownUse  = `{"style": "staff"}`
	codedOtherUse  = `{"style": "nope"}`
	codedKnownWant = "text: tier=gold tier=silver style=patron style=staff\ntx: staff true\nty: silver 2 true\nop: silver true 2 true\n"
	codedOtherWant = "text: tier=gold tier=silver style=patron style=staff\ntx: Use: $.style: unknown value nope\nty: Pick: $.tier: unknown value bronze\nop: bronze false 0 false\n"
	codedBadKey    = `"style": "nope"`
	codedGoodKey   = `"style": "staff"`
	codedBadWant   = "unknown value nope"
	codedGoodID    = `"$id": "staff"`
	codedBadID     = `"$id": "nope"`
	codedBadIDWant = "styles.json: rows[1].$id: unknown value nope"
	codedGoodCode  = `"code": 2`
	codedBadCode   = `"code": 77`
	codedCodeWant  = "styles.json: rows[1].code: code 77 of staff is not its code 2"
)

// codedBuild writes the codedids project under a temporary directory and builds its Go and JSON.
func codedBuild(t *testing.T) string {
	t.Helper()
	archive, err := txtar.ParseFile(codedProject)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range archive.Files {
		files[f.Name] = f.Data
	}
	_, gen := letPathBuildFiles(t, files)
	return gen
}

// CODEGEN.md §5.2, §5.3; DECISIONS 619, 620: the baked package's Go, a coded id per strategy, an empty one and two @codes enums, equals the golden.
func TestCodedIDsGolden(t *testing.T) {
	gen := codedBuild(t)
	data, err := os.ReadFile(filepath.Join(gen, filepath.FromSlash(codedBakedFile)))
	if err != nil {
		t.Fatal(err)
	}
	checkGoldens(t, map[string][]byte{codedBakedFile: data}, []string{codedBakedFile}, codedGolden)
}

// codedGenModule writes go.mod into the generated tree and returns it, its packages gofmt-clean and vet-clean.
func codedGenModule(t *testing.T) string {
	t.Helper()
	gen := codedBuild(t)
	letPathWrite(t, filepath.Join(gen, letPathGoMod), []byte(letPathModule+goVersion(t)+letPathModEnd))
	if out := run(t, gen, exec.Command("gofmt", "-s", "-l", ".")); len(out) > 0 {
		t.Errorf("gofmt -s would change:\n%s", out)
	}
	run(t, gen, exec.Command("go", "vet", "./..."))
	return gen
}

// codedModule adds the shared checks and the runners to the generated module, and returns it vetted.
func codedModule(t *testing.T) string {
	t.Helper()
	gen := codedGenModule(t)
	letPathWrite(t, filepath.Join(gen, codedCheck, codedLibFile), []byte(codedCheckLib))
	for dir, src := range map[string]string{codedRunBaked: codedBakedRunner, codedRunData: codedDataRunner, codedRunTypes: codedTypesRunner} { //canon:unordered each runner written alone
		letPathWrite(t, filepath.Join(gen, filepath.FromSlash(dir), letPathMain), []byte(src))
	}
	if out := run(t, gen, exec.Command("gofmt", "-s", "-l", ".")); len(out) > 0 {
		t.Errorf("gofmt -s would change:\n%s", out)
	}
	run(t, gen, exec.Command("go", "vet", "./..."))
	return gen
}

// CODEGEN.md §5.2, §5.3, §5.8, §5.9; DECISIONS 619, 620 (ADR-0028 §5 Tests gen/go): FromCode of every code from below the smallest to past the largest under the offset, direct and search strategies, Code and MarshalText of every member, the zero value the first entry (no member for an empty id), FindByCode equal to Get of FromCode, the retired entry found and left out of the live members; the @codes enums under CodeIndexOf's strategy; in data mode the same id, refs read as ids, the conformance file's ref result as a key, FindByCode through FromCode and a row whose $id or code disagrees with the id refused; a ref into a coded table in a translated template written by its key in baked, data and types mode; the offset and search strategies at the ends of Int and UInt64; a types decoder refusing an unknown key of a closed id with `unknown value <key>`, its own or another package's, an opened one keeping it with Known false.
func TestCodedIDsRun(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	gen := codedModule(t)
	if got := run(t, gen, exec.Command("go", "run", codedRunBaked)); string(got) != codedOK {
		t.Errorf("baked prints\n%s", got)
	}
	styles, holders := filepath.Join(gen, filepath.FromSlash(codedStyles)), filepath.Join(gen, filepath.FromSlash(codedHolders))
	if got := run(t, gen, exec.Command("go", "run", codedRunData, styles, holders)); string(got) != codedOK {
		t.Errorf("data prints\n%s", got)
	}
	run(t, gen, exec.Command("go", "test", "./dt/"))
	for _, c := range []struct{ in, use, want string }{{codedKnownPick, codedKnownUse, codedKnownWant}, {codedOtherPick, codedOtherUse, codedOtherWant}} {
		if got := run(t, gen, exec.Command("go", "run", codedRunTypes, c.in, c.use)); string(got) != c.want {
			t.Errorf("types %s prints\n%s\nwant\n%s", c.in, got, c.want)
		}
	}
	raw, err := os.ReadFile(holders)
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(gen, codedBadDir, filepath.Base(holders))
	letPathWrite(t, bad, []byte(strings.Replace(string(raw), codedGoodKey, codedBadKey, 1)))
	if got := run(t, gen, exec.Command("go", "run", codedRunData, styles, bad)); !strings.Contains(string(got), codedBadWant) {
		t.Errorf("data with an unknown key prints\n%s\nwant %q", got, codedBadWant)
	}
	codedRefusals(t, gen, styles, holders)
}

// codedRefusals proves the interim data loader refuses a styles file whose row $id the closed coded id lacks, and one whose row code differs from its id's code (CODEGEN.md §5.3, DECISIONS 619).
func codedRefusals(t *testing.T, gen, styles, holders string) {
	t.Helper()
	raw, err := os.ReadFile(styles)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ good, bad, want string }{{codedGoodID, codedBadID, codedBadIDWant}, {codedGoodCode, codedBadCode, codedCodeWant}} {
		bad := filepath.Join(gen, codedBadDir, filepath.Base(styles))
		letPathWrite(t, bad, []byte(strings.Replace(string(raw), c.good, c.bad, 1)))
		if got := run(t, gen, exec.Command("go", "run", codedRunData, bad, holders)); !strings.Contains(string(got), c.want) {
			t.Errorf("data with %s prints\n%s\nwant %q", c.bad, got, c.want)
		}
	}
}

// CODEGEN.md §5.3; DECISIONS 619 (ADR-0028 §5 Tests gen/go): no integer and no string converts to a coded id from another package, in baked, data or types mode, and Get takes an id, never a number: go vet of each file fails.
func TestCodedIDsDoNotCompile(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	gen := codedGenModule(t)
	for name, src := range map[string]string{"get": codedNegGet, "conv": codedNegConv, "lit": codedNegLit, "data": codedNegData, "types": codedNegTypes} { //canon:unordered each case vetted alone
		letPathWrite(t, filepath.Join(gen, codedNeg, name, letPathMain), []byte(src))
		cmd := exec.Command("go", "vet", "./"+codedNeg+"/"+name)
		cmd.Dir = gen
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off")
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("%s: go vet passed, want a compile error:\n%s", name, src)
		} else if !strings.Contains(string(out), letPathMain) {
			t.Errorf("%s: go vet failed elsewhere:\n%s", name, out)
		}
	}
}
