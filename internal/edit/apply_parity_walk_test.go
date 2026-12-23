package edit_test

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/testkit/each"
	"github.com/fantasim/canonlang/internal/value"
)

var updateParity = flag.Bool("update-parity", false, "rewrite testdata/parity/mismatches.txt instead of comparing")

// parityGolden lists every operation of the parity walk on which Editable and Apply still differ.
var parityGolden = filepath.Join("testdata", "parity", "mismatches.txt")

// parityLaws are the layer settings the walk opens law with: none, each layer active or not as
// the edit layer, and stacked layers.
var parityLaws = []struct {
	layers    []string
	editLayer string
}{
	{nil, ""}, {[]string{"dev"}, ""}, {[]string{"dev"}, "dev"}, {nil, "dev"}, {nil, "lc"}, {nil, "ld"},
	{nil, "le"}, {nil, "lf"}, {nil, "stage"}, {[]string{"dev"}, "stage"}, {[]string{"dev"}, "lc"},
	{[]string{"la", "lb"}, "la"}, {[]string{"la", "lb"}, "lb"}, {nil, "work"},
	{[]string{"lc"}, "lc"}, {[]string{"ld"}, "ld"}, {[]string{"le"}, "le"}, {[]string{"lf"}, "lf"}, {[]string{"stage"}, "stage"},
	{nil, "lt"}, {[]string{"lt"}, "lt"},
}

// parityTally counts the walk's verdicts, those Apply hid behind ErrBadOp or ErrBadValue, its
// failures inside the compiler, and the Sets whose own value changes a key (keyed).
type parityTally struct{ verdicts, hidden, internal, keyed int }

// letValues are every value of the session's lets, by positional path.
func letValues(s session) []candidate {
	var out []candidate
	for _, pkg := range s.a.Program().Packages {
		for _, obj := range pkg.Decls {
			if obj.Kind() != check.ObjLet {
				continue
			}
			if v, ok := s.a.Force(eval.Root{Pkg: pkg.Path, Name: obj.Name()}); ok {
				out = collect(out, pkg.Path+":"+obj.Name(), v)
			}
		}
	}
	return out
}

// walkOps are parityOps on c, then every operation the fuzz draws on it with values that type
// and differ from c's (API.md M1): a Set that changes the value runs the Undo and line checks.
func walkOps(fz *fuzzProject, s session, c candidate, path string) []edit.Operation {
	ops := parityOps(path, ownLiteral(s, c.v))
	for _, k := range allOps {
		if k.kind == edit.OpUnretire {
			continue
		}
		if op, ok := k.draw(fz, c, sweepDraw(c.v)); ok {
			op.Path = path
			ops = append(ops, op)
		}
	}
	return ops
}

// walked is what the walk found: its mismatches, in order, and its counts; whole is false when -run left out a part of
// it, or one stopped before its end.
type walked struct {
	mismatches []string
	n          parityTally
	whole      bool
}

// joinWalks is the parts' mismatches, in order, and their counts summed.
func joinWalks(parts []walked) walked {
	out := walked{whole: true}
	for _, p := range parts {
		out.whole = out.whole && p.whole
		out.mismatches = append(out.mismatches, p.mismatches...)
		out.n.verdicts += p.n.verdicts
		out.n.hidden += p.n.hidden
		out.n.internal += p.n.internal
		out.n.keyed += p.n.keyed
	}
	return out
}

// mismatches are the operations of the walk on every value of s whose two verdicts differ,
// each as `<name>: <op> <path>: Editable <reason>, Apply <reason>`, with the walk's counts.
func mismatches(t *testing.T, name string, s session) walked {
	t.Helper()
	cands := letValues(s)
	fz := &fuzzProject{env: s.env, a: s.a, cands: cands, byPath: map[string]int{}, ops: 1, copies: benchCopies}
	for i, c := range cands {
		fz.byPath[c.path] = i
	}
	parts := make([]walked, len(cands))
	each.Row(t, cands, func(c candidate) string { return c.path }, func(t *testing.T, i int, c candidate) {
		parts[i] = mismatchesOn(t, name, s, fz, c)
	})
	return joinWalks(parts)
}

// mismatchesOn is mismatches for the one value c of s, fz's project.
func mismatchesOn(t *testing.T, name string, s session, fz *fuzzProject, c candidate) walked {
	t.Helper()
	out := walked{whole: true}
	p, _ := edit.Parse(c.path)
	r, err := edit.Resolve(s.snap, p)
	if err != nil {
		return out
	}
	for _, op := range walkOps(fz, s, c, r.Canonical) {
		v := verdictOf(t, s, r, op)
		out.n.count(v)
		if keyed := op.Kind == edit.OpSet && v.editable == edit.ReasonNone && v.apply == edit.ReasonKey; keyed {
			out.n.keyed++ // API.md E5: the Set's value changes the key; Editable takes no value
			continue
		}
		if v.editable != v.apply || v.internal || v.misnamed {
			out.mismatches = append(out.mismatches, fmt.Sprintf("%s: %s %s: Editable %s, Apply %s", name, parityOpNames[op.Kind], r.Canonical, parityReasons[v.editable], v.applyText()))
		}
	}
	return out
}

func (n *parityTally) count(v verdict) {
	n.verdicts++
	if v.hidden {
		n.hidden++
	}
	if v.internal {
		n.internal++
	}
}

// ownLiteral is v as an operation's value, or none when no Source states it.
func ownLiteral(s session, v value.Value) edit.Lit {
	if lit, err := edit.SourceOf(context.Background(), s.env, s.snap, v); err == nil {
		return lit
	}
	return edit.None{}
}

// parityWalk is one session of the walk, and the name its mismatches carry.
type parityWalk struct {
	name      string
	fsys      mapFS
	layers    []string
	editLayer string
	pkgs      []string
}

// lawWalks are the walk's sessions on law, keptLine, mapLines and keyedLine, in parityGolden's order.
func lawWalks() []parityWalk {
	var out []parityWalk
	add := func(tree string, fsys mapFS, layers []string, editLayer string, pkgs ...string) {
		out = append(out, parityWalk{fmt.Sprintf("%s layers=%s edit=%s", tree, strings.Join(layers, ","), editLayer), fsys, layers, editLayer, pkgs})
	}
	for _, c := range parityLaws {
		add("law", law, c.layers, c.editLayer, "a", "b", "u")
	}
	for _, layers := range [][]string{{"dev"}, nil} {
		add("keptLine", keptLine, layers, "dev", "p")
	}
	for _, c := range []struct {
		layers    []string
		editLayer string
	}{{[]string{"dev"}, "dev"}, {[]string{"lx", "dev"}, "dev"}, {nil, "dev"}, {nil, "di"}} {
		add("mapLines", mapLines, c.layers, c.editLayer, "p")
	}
	for _, c := range []struct {
		layers    []string
		editLayer string
	}{{[]string{"dev"}, "dev"}, {nil, "dev"}, {[]string{"lz"}, "lz"}, {nil, "nf"}} {
		add("keyedLine", keyedLine, c.layers, c.editLayer, "k")
	}
	return out
}

// goldenWalks are the walk's sessions on the edit goldens.
func goldenWalks(t *testing.T) []parityWalk {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "edits", "*.txtar"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no edit goldens: %v", err)
	}
	out := make([]parityWalk, len(paths))
	for i, p := range paths {
		ar, err := txtar.ParseFile(p)
		if err != nil {
			t.Fatal(err)
		}
		c := readCase(t, ar)
		out[i] = parityWalk{strings.TrimSuffix(filepath.Base(p), ".txtar"), c.fsys, c.layers, c.editLayer, c.pkgs}
	}
	return out
}

// API.md W5, E21 (log-2026-11-01 wave G): where Editable gives a reason, Apply refuses the
// operation alone with it, refuses no editable one as not editable, and never fails inside the
// compiler, on every value of law, keptLine, mapLines, keyedLine and the goldens; parityGolden holds the rest.
func TestEditableApplyParity(t *testing.T) {
	t.Parallel()
	walks := append(lawWalks(), goldenWalks(t)...)
	parts := make([]walked, len(walks))
	each.Row(t, walks, func(w parityWalk) string { return w.name }, func(t *testing.T, i int, w parityWalk) {
		parts[i] = mismatches(t, w.name, open(t, w.fsys, w.layers, w.editLayer, w.pkgs...))
	})
	all := joinWalks(parts)
	n := all.n
	t.Logf("%d verdicts, %d hidden behind ErrBadOp or ErrBadValue, %d Sets changing a key (E5), %d inside the compiler", n.verdicts, n.hidden, n.keyed, n.internal)
	if n.internal > 0 {
		t.Errorf("%d operations fail inside the compiler", n.internal)
	}
	if !all.whole {
		t.Fatalf("a part of the walk did not run to its end: %s holds the whole walk, and is neither compared nor written", parityGolden)
	}
	compareParity(t, []byte(strings.Join(all.mismatches, "\n")+"\n"), n)
}

// A walk -run cuts to one of its rows is refused, so -update-parity never writes a part of parityGolden (IMPLEMENTATION-PLAN.md §7).
func TestPartialParityWalkRefused(t *testing.T) {
	t.Parallel()
	for _, cut := range []string{"/^refuse_files_remove$", "/^refuse_files_remove$/^rows$/^p:items.nojob$"} {
		out, err := exec.Command(os.Args[0], "-test.run=^TestEditableApplyParity$/^rows$"+cut).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "neither compared nor written") {
			t.Errorf("the walk cut to %s ended %v:\n%s", cut, err, out)
		}
	}
}

// compareParity compares the walk's mismatches with parityGolden, or writes them there.
func compareParity(t *testing.T, data []byte, n parityTally) {
	if *updateParity {
		if err := os.WriteFile(parityGolden, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if want, _ := os.ReadFile(parityGolden); !bytes.Equal(data, want) {
		t.Errorf("%d verdicts; the mismatches differ from %s (run with -update-parity and read the diff):\n%s", n.verdicts, parityGolden, data)
	}
}
