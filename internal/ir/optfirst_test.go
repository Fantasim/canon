package ir_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

const (
	optFirstPkg  = "a"
	optFirstFile = optFirstPkg + "/a.canon"
	optFirstHead = "package a\n\n/// One.\nlet one: Int = 1\n\n/// Two.\nlet two: Int = 2\n\n"
)

// optFirstRow is an emit of a built package that gives an option twice, and the emit that stage E reads from it.
type optFirstRow struct {
	name, emit string
	want       ir.Emit
}

// optFirstRows are DECISIONS 584 and D-OPTTWICEEACH: readOptions keeps the first occurrence of mode, values, namespace and package, as check does (E8009 `optionTwice` reports each repeat). Reading the last turns each row red.
var optFirstRows = []optFirstRow{
	{"mode", "emit cpp { out: \"@features/a\", namespace: \"a\", mode: types, mode: baked }", ir.Emit{Target: ir.TargetCpp, Mode: ir.ModeTypes, Namespace: "a"}},
	{"namespace", "emit cpp { out: \"@features/a\", namespace: \"first\", namespace: \"second\" }", ir.Emit{Target: ir.TargetCpp, Mode: ir.ModeBaked, Namespace: "first"}},
	{"package", "emit go { out: \"@features/a\", package: \"first\", package: \"second\" }", ir.Emit{Target: ir.TargetGo, Mode: ir.ModeBaked, GoPackage: "first"}},
	{"values", "emit json { out: \"out/\", values: [one], values: [two] }", ir.Emit{Target: ir.TargetJSON, Values: []string{"one"}}},
}

// TestReadOptionsKeepFirst is DECISIONS 584 / D-OPTTWICEEACH: a built package's repeated option reads as its first occurrence.
func TestReadOptionsKeepFirst(t *testing.T) {
	for _, r := range optFirstRows {
		t.Run(r.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, optFirstFile, []byte(optFirstHead+r.emit+"\n"))
			pkgs := w.build(t, optFirstPkg)
			if len(pkgs) != 1 || len(pkgs[0].Emits) != 1 {
				t.Fatalf("emits: %+v", pkgs)
			}
			got := pkgs[0].Emits[0]
			if got.Mode != r.want.Mode || got.Namespace != r.want.Namespace || got.GoPackage != r.want.GoPackage || !slices.Equal(got.Values, r.want.Values) {
				t.Errorf("read %+v, want %+v", got, r.want)
			}
		})
	}
}

// TestUnselectedOptionFirst is DECISIONS 584 / D-OPTTWICEEACH for declaredMode: the cpp copy an unselected package declares has the mode of the first `mode:` written (its repeat is check's E8009, in the golden); reading the last gives x the types-mode foreignDefine finding.
func TestUnselectedOptionFirst(t *testing.T) {
	golden.Run(t, "testdata/optfirst/*.txtar", func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		w := newWorld(t)
		var selected []string
		for _, f := range c.Archive.Files {
			switch f.Name {
			case findingsFile:
			case selectedFile:
				selected = strings.Fields(string(f.Data))
			default:
				w.add(t, f.Name, f.Data)
			}
		}
		w.build(t, selected...)
		return []byte(w.findings(t))
	}, golden.Expected(findingsFile))
}
