package ir_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	boolMatchSource  = "bm/bm.canon"
	boolMatchPkg     = "bm"
	boolMatchMarker  = 100 // an arm's value is x + 101, 202 or 303: an Int literal above this marks an arm
	boolMatchDeep    = 24
	boolMatchVisits  = 4 // Inspect visits per nesting level, at most (ADR-0028 §12.3)
	boolMatchBudget  = time.Second
	boolMatchShallow = 8
	boolMatchTall    = 16
	boolMatchGrowth  = 2.5
	boolMatchHead    = "/// Nested matches.\npackage bm\n\n"
	boolMatchEmits   = "\nemit go { out: \"@features/bm\", package: \"bm\", mode: baked }\nemit cpp { out: \"@features/bmc\", namespace: \"bm\", mode: baked }\nemit ts { out: \"@features/bm.ts\", mode: baked }\n"
	boolMatchConform = "conformance"
	boolMatchOwed    = "ARMONCE-GEN removes R2's exception (owed row 25)"
)

// boolMatchTwice are the fns whose one arm covering every value takes every branch of the test: an expression on a scrutinee no leaf holds, which the test reads, since C++ and TypeScript compile no bound name nothing reads (boolLowerExpr); unit ARMONCE-GEN (gen/cpp, gen/ts, ir.Unread reporting a Let's unread name) is to write them once.
var boolMatchTwice = []string{"eFault", "eOptAllFault"}

// boolMatchExts are the extensions of the files a go, cpp and ts build writes.
var boolMatchExts = []string{".go", ".cpp", ".h", ".ts"}

// boolShape writes a nest d deep of one Bool shape: a statement match on a Bool with one `_` arm per level, an expression match on a Bool with one `_` arm per level, or an expression match on an optional Bool whose `_` arm covers none and false (ADR-0028 §12.3's shape a).
type boolShape struct {
	name  string
	write func(d int) string
}

var boolShapes = []boolShape{
	{name: "boolStmt", write: boolStmtNest},
	{name: "boolExpr", write: boolExprNest},
	{name: "optExpr", write: optExprNest},
}

// boolStmtNest is `match b { _ => { y += 1 … } }` d deep.
func boolStmtNest(d int) string {
	var b strings.Builder
	b.WriteString("/// A nest.\nexport fn f(b: Bool, x: Int) -> Int {\n  var y = x\n")
	for range d {
		b.WriteString("  match b {\n  _ => {\n  y += 1\n")
	}
	b.WriteString(strings.Repeat("  }\n  }\n", d))
	b.WriteString("  return y\n}\n")
	return b.String()
}

// boolExprNest is `match b { _ => 1 + match b { … } }` d deep.
func boolExprNest(d int) string {
	var b strings.Builder
	b.WriteString("/// A nest.\nexport fn f(b: Bool, x: Int) -> Int {\n  return ")
	for range d {
		b.WriteString("match b {\n  _ => 1 + ")
	}
	b.WriteString("x\n" + strings.Repeat("  }\n", d) + "}\n")
	return b.String()
}

// optExprNest is `match b0 { true => x + 1, _ => match b1 { … } }` d deep, the innermost `_` arm x.
func optExprNest(d int) string {
	var b strings.Builder
	b.WriteString("/// A nest.\nexport fn f(x: Int")
	for i := range d {
		fmt.Fprintf(&b, ", b%d: Bool?", i)
	}
	b.WriteString(") -> Int {\n  return ")
	for i := range d {
		fmt.Fprintf(&b, "match b%d {\n  true => x + %d\n  _ => ", i, i+1)
	}
	b.WriteString("x\n" + strings.Repeat("  }\n", d) + "}\n")
	return b.String()
}

// TestBoolMatchArmOnce is CODEGEN.md §5.10 (DECISIONS 653): in every lowering of a `match` on a Bool or a Bool?, statement and expression (boolMatchTwice aside), each arm's Block or value is in the IR once: no node but a leaf is reached twice by a pointer walk, and no arm's marked value (x + 101, 202, 303) is written twice.
func TestBoolMatchArmOnce(t *testing.T) {
	cases, err := golden.Load(boolMatchProject)
	if err != nil || len(cases) != 1 {
		t.Fatalf("load %s: %v", boolMatchProject, err)
	}
	w := newWorld(t)
	for _, f := range cases[0].Archive.Files {
		if f.Name == boolMatchSource {
			w.add(t, f.Name, f.Data)
		}
	}
	pkgs := w.build(t, boolMatchPkg)
	fns := map[string]*ir.ExportFn{}
	for _, p := range pkgs {
		for _, fn := range exportFns(p) {
			fns[fn.Name] = fn
		}
	}
	for _, name := range boolMatchRun.fns {
		if slices.Contains(boolMatchTwice, name) {
			continue
		}
		t.Run(name, func(t *testing.T) {
			fn := fns[name]
			if fn == nil || fn.Body == nil {
				t.Fatalf("%s is not translated", name)
			}
			for _, msg := range armsTwice(fn.Body) {
				t.Error(msg)
			}
		})
	}
}

// armsTwice describes each node but a leaf that a pointer walk of body reaches again, and each marked arm value written again, in walk order.
func armsTwice(body ir.PExpr) []string {
	seen, marks := map[ir.PExpr]bool{}, map[int64]bool{}
	var out []string
	ir.Inspect(body, func(n ir.PExpr) bool {
		switch x := n.(type) {
		case *ir.ParamRef, *ir.LocalRef, *ir.ReadRef, *ir.NoneLit:
		case *ir.Lit:
			if v, isInt := x.V.(*value.Int); isInt && v.V > boolMatchMarker && marks[v.V] {
				out = append(out, fmt.Sprintf("arm value x + %d written twice", v.V))
			} else if isInt {
				marks[v.V] = true
			}
		default:
			if seen[n] {
				out = append(out, fmt.Sprintf("%T reached twice:\n%s", n, pexprText(n, "")))
			}
			seen[n] = true
		}
		return true
	})
	return out
}

// TestBoolMatchCost is CODEGEN.md §5.10 (DECISIONS 653), "generated text grows linearly with the nesting of matches": a Bool nest 24 deep, statement and expression, translates in under a second and an Inspect of its body visits at most 4 nodes per level (2^24 before each arm was written once; the walk stops past the bound).
func TestBoolMatchCost(t *testing.T) {
	for _, s := range boolShapes[:2] {
		t.Run(s.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, boolMatchSource, []byte(boolMatchHead+s.write(boolMatchDeep)+boolMatchEmits))
			w.check(t)
			start := time.Now()
			pkgs := w.build(t, boolMatchPkg)
			if took := time.Since(start); took > boolMatchBudget {
				t.Errorf("translation took %s, over %s", took, boolMatchBudget)
			}
			bound, visits := boolMatchVisits*boolMatchDeep, 0
			for _, p := range pkgs {
				for _, fn := range exportFns(p) {
					ir.Inspect(fn.Body, func(ir.PExpr) bool { visits++; return visits <= bound })
				}
			}
			if visits == 0 || visits > bound {
				t.Errorf("Inspect visited %d nodes (stopped past %d), want 1..%d", visits, bound, bound)
			}
		})
	}
}

// TestBoolMatchLinear is CODEGEN.md §5.10 (DECISIONS 653), "generated text grows linearly with the nesting of matches": for each shape, the Go, C++ and TypeScript a build writes (conformance files aside) at depth 16 is at most 2.5 times its size at depth 8 (about 256 times before each arm was written once).
func TestBoolMatchLinear(t *testing.T) {
	for _, s := range boolShapes {
		t.Run(s.name, func(t *testing.T) { growsLinearly(t, s) })
	}
}

// TestBoolMatchLinearNonLeaf is TestBoolMatchLinear on a Bool expression nest whose scrutinees no leaf holds, `match x > 0 { _ => 1 + match x > 1 { … } }`, whose one arm still takes both branches of its test.
func TestBoolMatchLinearNonLeaf(t *testing.T) {
	t.Skip(boolMatchOwed)
	growsLinearly(t, boolShape{name: "nonLeafExpr", write: nonLeafExprNest})
}

// growsLinearly checks that the files a build of s writes at depth 16 are at most 2.5 times their size at depth 8, per extension.
func growsLinearly(t *testing.T, s boolShape) {
	t.Helper()
	small, tall := generatedSizes(t, s.write(boolMatchShallow)), generatedSizes(t, s.write(boolMatchTall))
	for _, ext := range boolMatchExts {
		if small[ext] == 0 || float64(tall[ext]) > boolMatchGrowth*float64(small[ext]) {
			t.Errorf("%s: %d bytes at depth %d, %d at depth %d", ext, small[ext], boolMatchShallow, tall[ext], boolMatchTall)
		}
	}
}

// nonLeafExprNest is `match x > 0 { _ => 1 + match x > 1 { … } }` d deep.
func nonLeafExprNest(d int) string {
	var b strings.Builder
	b.WriteString("/// A nest.\nexport fn f(x: Int) -> Int {\n  return ")
	for i := range d {
		fmt.Fprintf(&b, "match x > %d {\n  _ => 1 + ", i)
	}
	b.WriteString("x\n" + strings.Repeat("  }\n", d) + "}\n")
	return b.String()
}

// generatedSizes builds a project of the one fn src for go, cpp and ts and returns the bytes written per file extension, conformance files aside.
func generatedSizes(t *testing.T, src string) map[string]int64 {
	t.Helper()
	dir := t.TempDir()
	files := [][2]string{{e2eProjFile, e2eFeatures}, {boolMatchSource, boolMatchHead + src + boolMatchEmits}}
	for _, f := range files {
		name, data := f[0], f[1]
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), e2eDirMode); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), e2eFileMode); err != nil {
			t.Fatal(err)
		}
	}
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Build(context.Background(), build.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Errors > 0 {
		t.Fatalf("build findings:\n%s", renderFindings(t, res.Findings))
	}
	sizes := map[string]int64{}
	err = filepath.WalkDir(filepath.Join(dir, e2eGenRoot), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(d.Name(), boolMatchConform) {
			return err
		}
		info, err := d.Info()
		sizes[filepath.Ext(path)] += info.Size()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return sizes
}
