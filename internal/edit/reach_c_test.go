package edit_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/edit"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/lint"
)

const (
	cWireRule = "API.md E34, CODEGEN.md §8a.12: "
	cNoteRule = "API.md L5, CODEGEN.md §8a.12: "
	cFieldTo  = "total"
	cKeptLine = "total: Int @json(\"count\")\n"
	cBareLine = "total: Int\n"
	cRowPath  = "a:Row.count"
	cRow      = "/// A.\npackage a\n\n/// A row.\nrecord Row {\n  /// How many.\n  count: Int\n}\n\n"
	cRows     = cRow + "/// The rows.\nlet rows: table Row = { x { count: 1 } }\n"
	cInList   = cRow + "/// Held.\nrecord Held {\n  /// Its rows.\n  rows: [Row]\n}\n\n" +
		"/// The held.\nlet held: table Held = { h { rows: [{ count: 1 }] } }\n"
	cInMap = cRow + "/// Held.\nrecord Held {\n  /// Its rows, by name.\n  by: {String: Row}\n}\n\n" +
		"/// The held.\nlet held: table Held = { h { by: { \"x\": { count: 1 } } } }\n"
	cInCase = "/// A.\npackage a\n\n/// A shape.\nvariant Shape {\n  /// A box.\n  box {\n    /// How many.\n    count: Int\n  }\n  /// A dot.\n  dot\n}\n\n" +
		"/// Held.\nrecord Held {\n  /// Its shape.\n  shape: Shape\n}\n\n/// The held.\nlet held: table Held = { h { shape: box { count: 1 } } }\n"
	cNoted = "/// A.\npackage a\n\n/// A row.\nrecord Row {\n  /// Its note.\n  note: String @json(\"_note\")\n}\n\n" +
		"/// The rows.\nlet rows: table Row = { x { note: \"n\" } }\n"
	cBinEmit = "\nemit bin { out: \"@out/bin\" }\n"
	cBinFile = "@out/bin/rows.cbin"
	cReader  = "@out/c/a.gen.c"
	cOutput  = "emit c of a"
)

// cReaches are the ways a value holds the field count of a record or a case: package a's source and the field's path.
var cReaches = []struct{ name, source, path string }{
	{"the value's record", cRows, cRowPath},
	{"a list in a record", cInList, cRowPath},
	{"a map in a record", cInMap, cRowPath},
	{"a variant's case", cInCase, "a:Shape.box.count"},
}

// cModes are an emit c's modes as its options write them; wire: its C holds a schema identifier (CODEGEN.md §8a.12 CBR-02).
var cModes = []struct {
	name, option string
	wire         bool
}{
	{"data", ", mode: data", true},
	{"baked", ", mode: baked", false},
	{"no mode", "", false},
	{"types", ", mode: types", false},
	{"embedded", ", mode: embedded", false},
}

// cEmitting is source with an emit c of the mode option writes.
func cEmitting(source, option string) string {
	return source + "\nemit c { out: \"@out/c\"" + option + " }\n"
}

// cProject is a project of package a's source.
func cProject(source string) mapFS {
	return mapFS{"law/project.canon": file(shellProject), "law/" + shellFile: file(source)}
}

// API.md E34, E37: a rename keeps the old wire name of a field that only an emit c in mode data reaches, in a value's
// record, a list, a map or a variant's case, and of no field an emit c of another mode reaches; its Undo gives the
// source back, byte for byte.
func TestRenameKeepsWireUnderEmitC(t *testing.T) {
	for _, r := range cReaches {
		for _, m := range cModes {
			t.Run(r.name+", "+m.name, func(t *testing.T) {
				source := cEmitting(r.source, m.option)
				fsys := cProject(source)
				after, undo := renamedC(t, fsys, edit.Operation{Kind: edit.OpRenameName, Path: r.path, Name: cFieldTo})
				want := cBareLine
				if m.wire {
					want = cKeptLine
				}
				if text := fileText(after, "law/"+shellFile); !strings.Contains(text, want) {
					t.Errorf("%swant the line %q:\n%s", cWireRule, want, text)
				}
				back, _ := renamedC(t, after, undo...)
				if text := fileText(back, "law/"+shellFile); text != source {
					t.Errorf("API.md E37: the Undo leaves\n%s\nwant\n%s", text, source)
				}
			})
		}
	}
}

// renamedC is fsys after ops, with the operations that undo them.
func renamedC(t *testing.T, fsys mapFS, ops ...edit.Operation) (mapFS, []edit.Operation) {
	t.Helper()
	s := open(t, fsys, nil, "", "a")
	plan, err := edit.Apply(context.Background(), s.env, s.snap, edit.Request{Ops: ops})
	if err != nil {
		t.Fatal(err)
	}
	return written(fsys, plan), plan.Undo
}

// API.md L5: canon lint's W0004 names an emit c in mode data as the output that writes a field whose wire name starts
// with _, and reports nothing for an emit c of another mode.
func TestNoteUnderEmitC(t *testing.T) {
	for _, m := range cModes {
		t.Run(m.name, func(t *testing.T) {
			s := open(t, cProject(cEmitting(cNoted, m.option)), nil, "", "a")
			res, err := lint.Run(context.Background(), s.a, s.snap)
			if err != nil {
				t.Fatal(err)
			}
			var noted []string
			for _, f := range res.Findings {
				if f.Code == diag.W0004.Def().Code && strings.Contains(f.Message, cOutput) {
					noted = append(noted, f.Message)
				}
			}
			want := 0
			if m.wire {
				want = 1
			}
			if len(noted) != want || len(res.Findings) != want {
				t.Errorf("%sfindings %+v, want %d naming %s", cNoteRule, res.Findings, want, cOutput)
			}
		})
	}
}

// API.md E34, WIRE.md §8.6: a rename leaves the .cbin built and the schema identifier the C reader accepts as they were.
func TestRenameKeepsCDataFile(t *testing.T) {
	source := cEmitting(cRows, cModes[0].option)
	bin, schema := cBuilt(t, source+cBinEmit)
	for _, c := range []struct{ name, source, rest string }{ // the second row fails only when neither emit counts
		{"before its emit bin", source, cBinEmit},
		{"beside its emit bin", source + cBinEmit, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			after, _ := renamedC(t, cProject(c.source), edit.Operation{Kind: edit.OpRenameName, Path: cRowPath, Name: cFieldTo})
			gotBin, gotSchema := cBuilt(t, fileText(after, "law/"+shellFile)+c.rest)
			if !bytes.Equal(gotBin, bin) {
				t.Errorf("%sthe .cbin changed:\n%q\n%q", cWireRule, bin, gotBin)
			}
			if gotSchema != schema {
				t.Errorf("%sthe C reader accepts %s, accepted %s", cWireRule, gotSchema, schema)
			}
		})
	}
}

// schemaRE is the schema identifier a value's C reader compares with its file's (CODEGEN.md §8a.12 CBR-02).
var schemaRE = regexp.MustCompile("static const char schema\\[\\] = (\"[^\"]+\");")

// cBuilt builds a project of package a's source on disk and reads back its .cbin and its C reader's schema identifier.
func cBuilt(t *testing.T, source string) (bin []byte, schema string) {
	t.Helper()
	dir := t.TempDir()
	plantOS(t, dir, map[string]string{"project.canon": shellProject, shellFile: source})
	p, err := build.Open(build.OS(), filepath.ToSlash(dir), build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Build(context.Background(), build.BuildOptions{Targets: []ir.Target{ir.TargetC, ir.TargetBin}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Errors != 0 {
		t.Fatalf("%sbuild: %+v", cWireRule, res.List)
	}
	files := map[string][]byte{}
	for _, o := range res.Outputs {
		if files[o.Path], err = os.ReadFile(o.Abs); err != nil {
			t.Fatal(err)
		}
	}
	id := schemaRE.FindSubmatch(files[cReader])
	if len(files[cBinFile]) == 0 || id == nil {
		t.Fatalf("%sno %s, or no schema in %s: %+v", cWireRule, cBinFile, cReader, res.Outputs)
	}
	return files[cBinFile], string(id[1])
}
