package check_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

const (
	rotEnum    = "local enum Ko { a, b }"
	rotMatchF  = "local type F(k: Ko) = match k {\n  a => Box(k)?\n  b => Int\n}"
	rotHead    = "package a\n\n"
	rotFile    = "a/a.canon"
	rotSep     = "\n\n"
	rotFinding = "error["
	rotImport  = "import "
)

// rotCase is a program as declarations, the findings every order of them must give.
type rotCase struct {
	name  string
	decls []string
	want  []string
}

// rotKey is a finding's code and the first word of its message: its subject, wherever it is.
func rotKey(d *diag.Def, subject string) string { return string(d.Code) + " " + subject }

// TYPES.md §11.4, §1, §13.1 (log-2026-12-07, owed 94): the E3401 verdict and its recovery do not depend on declaration order.
func TestOptionalVerdictOrderFree(t *testing.T) {
	e3401 := diag.E3401.Def()
	for _, tc := range []rotCase{
		{"late Q", []string{rotEnum, rotMatchF, "local record Box(p: Ko) {\n  w: Q(p)?\n}", "local type Q(k: Ko) = F(k)?"},
			[]string{rotKey(e3401, "a.F(k)?")}},
		{"late no-match G", []string{rotEnum, "local type G(k: Ko) = Box(k)?", "local record Box(p: Ko) {\n  w: G(p)?\n  v: QG(p)?\n}", "local type QG(k: Ko) = G(k)?"},
			[]string{rotKey(e3401, "a.G(k)?"), rotKey(e3401, "a.G(p)?")}},
		{"F(p)??", []string{rotEnum, rotMatchF, "local record Box(p: Ko) {\n  w: F(p)??\n}"},
			[]string{rotKey(e3401, "a.F(p)?")}},
	} {
		for _, order := range permutations(len(tc.decls)) {
			got := rotFindings(t, [][2]string{{rotFile, rotHead + strings.Join(pick(tc.decls, order), rotSep) + "\n"}})
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s, order %v: got %v, want %v", tc.name, order, got, tc.want)
			}
		}
	}
}

// TYPES.md §11.4, §13.1: an optional position over a type function broken by E3021 is not judged, whatever the arm order.
func TestOptionalVerdictBrokenFunction(t *testing.T) {
	arms := []string{"  a => Int?", "  b => Box(k)", "  c => F(k)"}
	want := []string{rotKey(diag.E3021.Def(), "type")}
	for _, armOrder := range permutations(len(arms)) {
		f := "local type F(k: Ko) = match k {\n" + strings.Join(pick(arms, armOrder), "\n") + "\n}"
		decls := []string{"local enum Ko { a, b, c }", f, "local record Box(p: Ko) {\n  w: F(p)?\n}"}
		for _, order := range permutations(len(decls)) {
			got := rotFindings(t, [][2]string{{rotFile, rotHead + strings.Join(pick(decls, order), rotSep) + "\n"}})
			if !slices.Equal(got, want) {
				t.Errorf("arms %v, order %v: got %v, want %v", armOrder, order, got, want)
			}
		}
	}
}

// TYPES.md §2, §11.4: the E3401 cases of this unit give the same findings rotated and reversed.
func TestOptionalCasesOrderFree(t *testing.T) {
	for _, name := range []string{"E3401_6", "E3401_7", "E3401_8", "E3401_9", "E3401_10", "E3302_3"} {
		ar, err := txtar.ParseFile(filepath.Join("testdata", "findings", name+".txtar"))
		if err != nil {
			t.Fatal(err)
		}
		var files [][2]string
		var decls []string
		for _, f := range ar.Files {
			switch {
			case f.Name == rotFile:
				decls = strings.Split(strings.TrimSpace(strings.TrimPrefix(string(f.Data), rotHead)), rotSep)
			case filepath.Ext(f.Name) == canonExt:
				files = append(files, [2]string{f.Name, string(f.Data)})
			}
		}
		head := rotHead
		for len(decls) > 0 && strings.HasPrefix(decls[0], rotImport) { // imports stay first (GRAMMAR.md)
			head, decls = head+decls[0]+rotSep, decls[1:]
		}
		base := rotFindings(t, append(slices.Clone(files), [2]string{rotFile, string(ar.Files[0].Data)}))
		for _, order := range rotations(len(decls)) {
			text := head + strings.Join(pick(decls, order), rotSep) + "\n"
			if got := rotFindings(t, append(slices.Clone(files), [2]string{rotFile, text})); !slices.Equal(got, base) {
				t.Errorf("%s, order %v: got %v, want %v", name, order, got, base)
			}
		}
	}
}

// rotFindings checks files and gives each finding's code and subject, sorted.
func rotFindings(t *testing.T, files [][2]string) []string {
	t.Helper()
	fs := &source.FileSet{}
	parse := diag.NewBag(fs, "")
	bags := check.Bags{}
	var parsed []*syntax.File
	for _, f := range files {
		src, err := fs.Add(f[0], "/"+f[0], []byte(f[1]))
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, parseAsBuilt(fs, src, parse, bags))
	}
	check.Check(t.Context(), exampleProject(), parsed, bags, literalFolder{})
	lines := strings.Split(render(t, fs, parse, bags), "\n")
	var out []string
	for i, l := range lines {
		if strings.HasPrefix(l, rotFinding) && i+1 < len(lines) {
			code := l[len(rotFinding):strings.Index(l, "]")]
			out = append(out, code+" "+strings.Fields(lines[i+1])[0])
		}
	}
	slices.Sort(out)
	return out
}

// pick is xs in the order of idx.
func pick(xs []string, idx []int) []string {
	out := make([]string, len(idx))
	for i, k := range idx {
		out[i] = xs[k]
	}
	return out
}

// permutations are every order of 0..n-1.
func permutations(n int) [][]int {
	if n == 0 {
		return [][]int{{}}
	}
	var out [][]int
	for _, p := range permutations(n - 1) {
		for at := 0; at <= len(p); at++ {
			out = append(out, slices.Insert(slices.Clone(p), at, n-1))
		}
	}
	return out
}

// rotations are each rotation of 0..n-1, forward and reversed.
func rotations(n int) [][]int {
	var out [][]int
	for s := range n {
		fwd, back := make([]int, n), make([]int, n)
		for i := range n {
			fwd[i] = (s + i) % n
			back[i] = (s + n - i) % n
		}
		out = append(out, fwd, back)
	}
	return out
}
