package ir_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const (
	goRunOptional = "testdata/e2e/gorun/optional_elems.txtar"
	goRunUnions   = "testdata/e2e/gorun/ref_unions.txtar"
	goRunForeign  = "testdata/e2e/gorun/foreign_ref_union.txtar"
	goRunKeys     = "testdata/e2e/gorun/foreign_keys.txtar"
	goRunPairs    = "testdata/e2e/gorun/pairs_unions.txtar"
	goRunLeaves   = "testdata/e2e/gorun/unchecked_keys.txtar"
	goRunVet      = "vet"
	goRunTest     = "test"
	goRunAll      = "./..."
	goRunNoCache  = "-count=1"
	goRunBinary   = "go"
	goRunTrimmed  = "-trimpath" // no directory in a package's build key: what one test, or the run before, built or vetted of the same text is found in go's cache
)

// goTool is the go command `name -trimpath args`, run on a generated module.
func goTool(name string, args ...string) *exec.Cmd {
	return exec.Command(goRunBinary, append([]string{name, goRunTrimmed}, args...)...)
}

// goRunCheck builds the project of the archive at path with no finding (cppRunBuild: the project, else e2eFeatures, built in a temp dir), then vets and tests the Go module its gen directory holds, whose probe_test.go reads the generated code back, after each of prepare; it returns the project's directory.
func goRunCheck(t *testing.T, path string, prepare ...func(dir string)) string {
	t.Helper()
	if testing.Short() {
		t.Skip("compiles and runs generated code")
	}
	dir := cppRunBuild(t, path)
	for _, f := range prepare {
		f(dir)
	}
	gen := filepath.Join(dir, e2eGenRoot)
	if _, err := os.Stat(filepath.Join(gen, e2eGoModFile)); err != nil {
		writeGoMod(t, gen, e2eGoModule)
	}
	runIn(t, gen, goTool(goRunVet, goRunAll))
	runIn(t, gen, goTool(goRunTest, goRunNoCache, goRunAll))
	return dir
}

// goRunBinCheck is goRunCheck, then the archive's data readers against binwire.Verdict (goBinVariants), whose refusals must reach each of variants.
func goRunBinCheck(t *testing.T, path string, variants []string, also ...goBinHeld) {
	t.Helper()
	goRunBinMet(t, goRunCheck(t, path), variants, also...)
}

// goRunBinMet checks the data readers of the archive built in dir, whose refusals must reach each of variants.
func goRunBinMet(t *testing.T, dir string, variants []string, also ...goBinHeld) {
	t.Helper()
	met := goBinVariants(t, dir, also...)
	for _, v := range variants {
		if !met[v] {
			t.Errorf("no faulted file is %s", v)
		}
	}
}

// TestGoUncheckedKeysRun is CODEGEN.md §5.8 and DECISIONS 312, 385, 387 built and run: in an own class a go data reader looks a union over a ref, or an optional ref, up in its file's key column wherever a plain ref stands, under a map value and at a second list level too (BINARY.md §6.3).
func TestGoUncheckedKeysRun(t *testing.T) {
	t.Parallel()
	goRunBinCheck(t, goRunLeaves, []string{goBinNoEntry})
}

// TestGoPairsUnionsRun is DECISIONS 387 and CODEGEN.md §5.8, §5.14 built and run: a union over a ref in a pairs element record is checked by a go data reader like a plain ref there (BINARY.md §6.3).
func TestGoPairsUnionsRun(t *testing.T) {
	t.Parallel()
	goRunBinCheck(t, goRunPairs, []string{goBinNoEntry})
}

// TestGoForeignKeysRun is CODEGEN.md §2.8 (Refs) and DECISIONS 385 and 387 built and run: a types decoder of another package's class refuses a ref naming no entry of the owner's keyed list in every position, with the loader text `no entry <key>`; its binary data reader in every position too, a union's key included (`noEntry`, CODEGEN.md §5.9).
func TestGoForeignKeysRun(t *testing.T) {
	t.Parallel()
	goRunBinCheck(t, goRunKeys, []string{goBinNoEntry}, goBinHeld{value: "dt.offer", target: "lib.shelves", keys: map[string]bool{"a": true, "b": true}})
}

// TestGoForeignRefUnionRun is DECISIONS 387 and 323 (CODEGEN.md §2.8) built and run: another package's record holding a union over a ref into its baked table is read by a package's own reader, a data reader checking a key that is no literal against the owner's id enum (`unknownValue`, BINARY.md §6.3), a types decoder reading it unchecked.
func TestGoForeignRefUnionRun(t *testing.T) {
	t.Parallel()
	goRunBinCheck(t, goRunForeign, []string{goBinUnknown})
}

// TestGoRefUnionsRun is DECISIONS 387 (CODEGEN.md §4.1, §5.8, §5.13) built and run: a literal union over a ref is a Go string in baked, data and types mode; the data reader accepts a literal or checks the key as a plain ref's (`noEntry`, BINARY.md §6.3), the types decoder reads it unchecked.
func TestGoRefUnionsRun(t *testing.T) {
	t.Parallel()
	goRunBinCheck(t, goRunUnions, []string{goBinNoEntry})
}

// TestGoOptionalElementsRun is DECISIONS 385 (CODEGEN.md §4.2, WIRE.md §5.4) built and run: a go emit holds optional list elements and map values as rt.List[*T] and rt.Map[K, *V] in baked, data and types mode alike, none written and read as nil, a present scalar written through rt.Ptr.
func TestGoOptionalElementsRun(t *testing.T) {
	t.Parallel()
	goRunBinCheck(t, goRunOptional, nil)
}
