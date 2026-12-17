package tsgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/testkit/tsc"
	"github.com/fantasim/canonlang/internal/types"
)

const (
	binVectorsDir   = "../../binwire/testdata/vectors"
	binVectorsJS    = "binvectors.test.js"
	binMutateStride = 37
	binMutateHead   = 640
	binOpenPrefix   = "open"
	// binVectorsSelected are V1-V6, V8 and V9, and the two values beside the ten, vec.probe and coded.awards.
	binVectorsSelected = 10
)

// binMasks are the bit flips each mutated byte gets.
var binMasks = []byte{0x01, 0x80, 0xff}

// binUnselectable are the vector values a TypeScript data-mode emit cannot select, read by binwire alone (ADR-0028 §9.8): flow.statuses carries package functions (E8013), coded.rewards is a plain list (E8015).
var binUnselectable = []string{"flow.statuses", "coded.rewards"}

// TestBinaryVectors is BINARY.md §11 and CODEGEN.md §8.3 (D-TSBINREAD, D-TSBINROWS): the vector package of internal/binwire/testdata/vectors, read in place, generates a data-mode and a baked TypeScript module per package; binvectors.test.js opens each vector a data emit can select (V1-V6, V8, V9; V7 is E8013, V10 E8015), every row equal to the baked copy's, then every resealed mutant and every prefix of it, each refusal's text, or its acceptance, binwire.Verdict's in TypeScript mode (BINARY.md §6.4).
func TestBinaryVectors(t *testing.T) {
	tc := tsc.Find(t)
	src := t.TempDir()
	cases := &binCases{}
	selected := 0
	for _, p := range binAnalyze(t, binVectorsDir) {
		values := binSelectable(p)
		if len(values) == 0 {
			continue
		}
		var names []string
		for _, v := range values {
			names = append(names, v.Name)
		}
		data := binModule(t, src, p, binEmit{ir.ModeData, binDataMod, names})
		baked := binModule(t, src, p, binEmit{ir.ModeBaked, binBakedMod, names})
		cases.modules = append(cases.modules, data, baked)
		for _, v := range values {
			file, err := os.ReadFile(filepath.Join(binVectorsDir, p.Name+"."+v.Name+types.BinaryDataExt))
			if err != nil {
				t.Fatal(err)
			}
			base := binCase{Name: p.Name + "." + v.Name, Module: "./" + jsName(data), Open: binOpenPrefix + ir.UpperCamel(v.Name)}
			whole := base
			if !binHoldsBits(v.Type) {
				whole.Baked, whole.Value = "./"+jsName(baked), v.Name
			}
			cases.add(t, whole, binRead{p: p, v: v, file: file})
			binMutants(t, cases, base, binRead{p: p, v: v, file: file})
			selected++
		}
	}
	if selected != binVectorsSelected {
		t.Fatalf("%d vectors selected, want %d, with %v read by binwire alone", selected, binVectorsSelected, binUnselectable)
	}
	binRun(t, tc, src, cases, binVectorsJS)
}

// jsName is a compiled module's file name.
func jsName(ts string) string { return filepath.Base(ts[:len(ts)-len(binTSExt)]) + binJSExt }

// binMutants adds the mutants of r's file, read with its held set: each byte of its head and its first chunk bytes, then every binMutateStride-th, flipped by each mask and resealed; and every prefix, a multiple of 8 bytes long, short of the whole file (BINARY.md §6.4).
func binMutants(t *testing.T, cases *binCases, base binCase, r binRead) {
	t.Helper()
	file := r.file
	for at := 0; at < len(file); at++ {
		if at >= binMutateHead && at%binMutateStride != 0 {
			continue
		}
		for _, m := range binMasks {
			mut := slices.Clone(file)
			mut[at] ^= m
			bindiff.Reseal(mut)
			c := base
			c.Name = fmt.Sprintf("%s@%d^%#x", base.Name, at, m)
			cases.add(t, c, binRead{p: r.p, v: r.v, file: mut, held: r.held})
		}
	}
	for n := 0; n < len(file); n += binAlign {
		c := base
		c.Name = fmt.Sprintf("%s[:%d]", base.Name, n)
		cases.add(t, c, binRead{p: r.p, v: r.v, file: file[:n], held: r.held})
	}
}

// binHoldsBits reports a record value with a @json(bits) field, whose members a reader lists in code order where its baked copy keeps the source's (BINARY.md §2, §4.2): no baked copy to compare with.
func binHoldsBits(t ir.TypeRef) bool {
	rec, ok := t.Named.(*ir.Record)
	return ok && slices.ContainsFunc(rec.Fields, func(f *ir.Field) bool { return f.Enc == types.EncBits })
}
