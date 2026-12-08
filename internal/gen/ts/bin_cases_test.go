package tsgen_test

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	bingen "github.com/fantasim/canonlang/internal/gen/bin"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
)

// TestBinaryDataCases is CODEGEN.md §8.3 and BINARY.md §6 over every case of testdata/ts with a data-mode emit: its modules compiled, each value its data emit selects opened from the bytes gen/bin writes, then from each resealed mutant and each prefix of them, each refusal's text, or its acceptance, binwire.Verdict's in TypeScript mode, with TypeScript's held set: the tables of the packages whose ts emit is baked or embedded (BINARY.md §6.3, §6.4).
func TestBinaryDataCases(t *testing.T) {
	tc := tsc.Find(t)
	src := t.TempDir()
	cases := &binCases{}
	paths, err := filepath.Glob("testdata/ts/*.txtar")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range paths {
		loaded, err := golden.Load(f, golden.Expected(generatedTS))
		if err != nil {
			t.Fatal(err)
		}
		w := buildWorld(t, loaded[0].Archive.Files)
		dir := filepath.Join(src, filepath.Base(f))
		added := binWorldCases(t, w, cases, dir)
		if len(added) > 0 {
			cases.modules = append(cases.modules, writeOutputs(t, dir, w.generate(t))...)
		}
	}
	if len(cases.modules) == 0 {
		t.Fatal("no data-mode case")
	}
	binRun(t, tc, src, cases, binVectorsJS)
}

// binWorldCases adds the cases of every value a ts data emit of w selects, read from the file gen/bin writes for it, and its mutants; it is the values it added.
func binWorldCases(t *testing.T, w *world, cases *binCases, dir string) []string {
	t.Helper()
	var added []string
	for _, p := range w.pkgs {
		for _, e := range p.Emits {
			if e.Target == ir.TargetTS && e.Mode == ir.ModeData {
				added = append(added, binEmitCases(t, w, cases, dir, binEmitAt{p, e})...)
			}
		}
	}
	return added
}

// binEmitAt is a ts data emit and its package.
type binEmitAt struct {
	p *ir.Package
	e *ir.Emit
}

// binEmitCases adds the cases of the values at's emit selects, its module under dir.
func binEmitCases(t *testing.T, w *world, cases *binCases, dir string, at binEmitAt) []string {
	t.Helper()
	p, e := at.p, at.e
	held, files := binHeld(w, p.Name), binFiles(t, w, p)
	module := "./" + filepath.ToSlash(filepath.Join(filepath.Base(dir), path.Join(e.Dir, jsName(e.FileName))))
	var added []string
	for _, v := range p.Values {
		file, ok := files[v.Name]
		if !ok || len(e.Values) > 0 && !slices.Contains(e.Values, v.Name) {
			continue
		}
		base := binCase{Name: fmt.Sprintf("%s %s.%s", filepath.Base(dir), p.Name, v.Name), Module: module, Open: binOpenPrefix + ir.UpperCamel(ir.TSEffective(v.TS, v.Name))}
		cases.add(t, base, binRead{p: p, v: v, file: file, held: held})
		binMutants(t, cases, base, binRead{p: p, v: v, file: file, held: held})
		added = append(added, v.Name)
	}
	return added
}

// binFiles are the binary data files gen/bin writes for p's emit bin, by value.
func binFiles(t *testing.T, w *world, p *ir.Package) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, e := range p.Emits {
		if e.Target != ir.TargetBin {
			continue
		}
		files, err := bingen.Generate(ir.CopyOf(w.proj, p, e), e)
		if err != nil {
			t.Fatalf("%s: %v", p.Name, err)
		}
		for _, f := range files {
			out[f.Path[:len(f.Path)-len(types.BinaryDataExt)]] = f.Content
		}
	}
	return out
}

// binHeld is the held set of a TypeScript reader of package reader in w (BINARY.md §6.3): every table of another package whose ts emit is baked or embedded, its keys its entries' ids.
func binHeld(w *world, reader string) binwire.Held {
	held := binwire.Held{}
	baked := func(e *ir.Emit) bool {
		return e.Target == ir.TargetTS && (e.Mode == ir.ModeBaked || e.Mode == ir.ModeEmbedded)
	}
	for _, p := range w.pkgs {
		if p.Name == reader || !slices.ContainsFunc(p.Emits, baked) {
			continue
		}
		for _, v := range slices.DeleteFunc(slices.Clone(p.Values), func(v *ir.Value) bool { return v.Type.Kind != types.Table }) {
			held[p.Name+"."+v.Name] = binIDs(v.IDs)
		}
	}
	return held
}

// binIDs are a table's entry ids as a held set's keys.
func binIDs(ids []string) map[string]bool {
	keys := map[string]bool{}
	for _, id := range ids {
		keys[id] = true
	}
	return keys
}
