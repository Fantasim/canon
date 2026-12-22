package gogen_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

const (
	goFieldProject = "testdata/gofield/project.txtar"
	goFieldRows    = "json/hs.json"
	goFieldCbin    = "json/hs.cbin"
	goFieldAnswers = "answers/answers.canon"
	goFieldAnswer  = "answers:lines.%s_%s.text"
	goFieldRowFile = "row%d.json"
	goFieldRunner  = "run/%s/main.go"
	goFieldRunDir  = "./run/"
	goFieldPlain   = "fmt.Sprint(%s)"
	goFieldDur     = "rt.DurationText(rt.DurationToMs(%s))"
	goFieldF32     = "rt.Float32Text(%s)"
	goFieldMeta    = "$"
	goFieldPkg     = "@"
	goFieldDecode  = "func decode(path string) *ty.Holder {\n\th, err := ty.DecodeHolder(must(os.ReadFile(path)))\n\treturn must(h, err)\n}\n\n"
	goFieldHead    = "/// The evaluator's answers, one line per holder and per package (gofield_test.go).\npackage answers\n\nimport bk\nimport dt\nimport ty\n\n/// A printed line.\nrecord Line {\n  /// Its text.\n  text: String\n}\n\n/// The lines.\nlet lines: table Line = {\n"
	goFieldLine    = "  %s_%s { text: %q }\n"
	goFieldMain    = "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\n\t\"example.com/gen/lib\"\n\t\"example.com/gen/%[1]s\"\n\t\"example.com/gen/%[1]s/rt\"\n)\n\nvar (\n\t_ = os.Args\n\t_ = lib.ColorRed\n)\n\n%[3]sfunc must[T any](v T, err error) T {\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\treturn v\n}\n\nfunc main() {\n%[2]s"
)

// goFieldRead is a method a runner calls on each holder: its Canon name, its Go name, how Go writes its value as a Canon template does, whether it reads a stored method (no types emit holds one: E8014) and whether it calls the package lookup (baked only: E8013).
type goFieldRead struct {
	canon, goName, text string
	stored, baked       bool
}

// goFieldReads are the holders' translated methods, one per read form of a field of lib.Part (testdata/gofield).
var goFieldReads = []goFieldRead{
	{"fa", "Fa", goFieldPlain, false, false},
	{"fb", "Fb", goFieldPlain, false, false},
	{"fbp", "Fbp", goFieldPlain, false, false},
	{"fd", "Fd", goFieldDur, false, false},
	{"fod", "Fod", goFieldDur, false, false},
	{"fc", "Fc", goFieldPlain, false, false},
	{"foc", "Foc", goFieldPlain, false, false},
	{"fl", "Fl", goFieldPlain, false, false},
	{"fll", "Fll", goFieldPlain, false, false},
	{"ff", "Ff", goFieldF32, false, false},
	{"fz", "Fz", goFieldPlain, false, false},
	{"fw", "Fw", goFieldPlain, false, false},
	{"fow", "Fow", goFieldPlain, false, false},
	{"foz", "Foz", goFieldPlain, false, false},
	{"fopres", "Fopres", goFieldPlain, false, false},
	{"fsh", "Fsh", goFieldPlain, false, false},
	{"fis", "Fis", goFieldPlain, false, false},
	{"fbo", "Fbo", goFieldPlain, false, false},
	{"fs", "Fs", goFieldPlain, false, false},
	{"fcmp", "Fcmp", goFieldPlain, false, false},
	{"fletl", "Fletl", goFieldPlain, false, false},
	{"fop", "Fop", goFieldPlain, false, false},
	{"fopw", "Fopw", goFieldPlain, false, false},
	{"fpa", "Fpa", goFieldPlain, true, false},
	{"ftl", "Ftl", goFieldPlain, false, false},
	{"fwr", "Fwr", goFieldPlain, false, false},
	{"flk", "Flk", goFieldPlain, false, true},
}

// goFieldCall is a function or lookup call: its Canon text and its Go text, @ the package, and the modes that hold it.
type goFieldCall struct {
	canon, goText string
	stored, baked bool
}

// goFieldCalls are the package functions and lookups each package's third line prints.
var goFieldCalls = []goFieldCall{
	{"@.ha(@.hs.h1, 1)", "@.Ha(h1, 1)", false, false},
	{"@.ha(@.hs.h2, 2)", "@.Ha(h2, 2)", false, false},
	{"@.partSum(@.hs.h1.p, 1)", "@.PartSum(h1.P(), 1)", false, false},
	{"@.partSum(@.hs.h2.p, 2)", "@.PartSum(h2.P(), 2)", false, false},
	{"@.hs.h1.lk(green)", "h1.Lk(lib.ColorGreen)", true, false},
	{"@.hs.h2.lk(red)", "h2.Lk(lib.ColorRed)", true, false},
	{"@.hs.h1.pa()", "h1.Pa()", true, false},
	{"@.plk(green)", "@.Plk(lib.ColorGreen)", false, true},
}

// goFieldMode is one emit of the fixture: its package, how its runner gets the two holders and the functions that needs, and whether it is baked or holds stored methods.
type goFieldMode struct {
	pkg, holders, funcs string
	stored, baked       bool
}

// goFieldModes are the fixture's packages, one per mode, each with the statements that read its two holders.
var goFieldModes = []goFieldMode{
	{"bk", "\ths := bk.GetHs()\n\th1, h2 := hs.At(0), hs.At(1)\n", "", true, true},
	{"dt", "\ths := must(dt.LoadHs(os.Args[1]))\n\th1, h2 := hs.At(0), hs.At(1)\n", "", true, false},
	{"ty", "\th1, h2 := decode(os.Args[1]), decode(os.Args[2])\n", goFieldDecode, false, false},
}

// goFieldLines are a mode's three lines, each a list of name=value, as Canon template parts and as Go operands of fmt.Println.
func goFieldLines(m goFieldMode) (canon, goArgs [3][]string) {
	for i, h := range []string{"h1", "h2"} {
		for _, r := range goFieldReads {
			if (r.stored && !m.stored) || (r.baked && !m.baked) {
				continue
			}
			call := fmt.Sprintf("(%d)", i+1)
			canon[i] = append(canon[i], fmt.Sprintf("%s={%s.hs.%s.%s%s}", r.canon, m.pkg, h, r.canon, call))
			goArgs[i] = append(goArgs[i], fmt.Sprintf("%q+", r.canon+"=")+fmt.Sprintf(r.text, h+"."+r.goName+call))
		}
	}
	for _, c := range goFieldCalls {
		if (c.stored && !m.stored) || (c.baked && !m.baked) {
			continue
		}
		canon[2] = append(canon[2], "{"+strings.ReplaceAll(c.canon, goFieldPkg, m.pkg)+"}")
		goArgs[2] = append(goArgs[2], fmt.Sprintf(goFieldPlain, strings.ReplaceAll(c.goText, goFieldPkg, m.pkg)))
	}
	return canon, goArgs
}

// goFieldFiles are the fixture's packages, the answers package computing every line with the evaluator, and each mode's runner printing the same lines from the generated Go.
func goFieldFiles(t *testing.T) (files map[string][]byte, runners map[string][]byte) {
	t.Helper()
	archive, err := txtar.ParseFile(goFieldProject)
	if err != nil {
		t.Fatal(err)
	}
	files, runners = map[string][]byte{}, map[string][]byte{}
	for _, f := range archive.Files {
		files[f.Name] = f.Data
	}
	var answers strings.Builder
	answers.WriteString(goFieldHead)
	for _, m := range goFieldModes {
		canon, goArgs := goFieldLines(m)
		var body strings.Builder
		body.WriteString(m.holders)
		for i := range canon {
			fmt.Fprintf(&answers, goFieldLine, m.pkg, goFieldLineNames[i], strings.Join(canon[i], " "))
			fmt.Fprintf(&body, "\tfmt.Println(%s)\n", strings.Join(goArgs[i], ", "))
		}
		runners[fmt.Sprintf(goFieldRunner, m.pkg)] = []byte(fmt.Sprintf(goFieldMain, m.pkg, body.String()+"}\n", m.funcs))
	}
	answers.WriteString("}\n")
	files[goFieldAnswers] = []byte(answers.String())
	return files, runners
}

// goFieldLineNames name a mode's lines: each holder's methods, then the functions and lookups.
var goFieldLineNames = [3]string{"h1", "h2", "fns"}

// goFieldTypesRows writes each row of dt's JSON data file without its $ keys, the JSON a types decoder of the same record reads, and returns their paths.
func goFieldTypesRows(t *testing.T, gen string) []string {
	t.Helper()
	var file struct{ Rows []map[string]json.RawMessage }
	data, err := os.ReadFile(filepath.Join(gen, goFieldRows))
	if err == nil {
		err = json.Unmarshal(data, &file)
	}
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for i, row := range file.Rows {
		for k := range row { //canon:unordered each key deleted alone
			if strings.HasPrefix(k, goFieldMeta) {
				delete(row, k)
			}
		}
		out, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(gen, fmt.Sprintf(goFieldRowFile, i))
		letPathWrite(t, path, out)
		paths = append(paths, path)
	}
	return paths
}

// CODEGEN.md §5.4, §5.10; DECISIONS 4, 323 (owed 110(c)): a translated method or function reading a field of another package's record, two packages deep included, reads it through that record's getters, in every read form (plain, optional with its presence and narrowing, Duration, enum, list, Float32, variant match and test, comparison, inside loops and lets), in baked, data and types emits: each module vets, its conformance tests pass, and every method, function and lookup prints the evaluator's value.
func TestForeignFieldReadsRun(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles generated code")
	}
	files, runners := goFieldFiles(t)
	p, gen := letPathBuildFiles(t, files)
	letPathWrite(t, filepath.Join(gen, letPathGoMod), []byte(letPathModule+goVersion(t)+letPathModEnd))
	for _, name := range sortedPaths(runners) {
		letPathWrite(t, filepath.Join(gen, filepath.FromSlash(name)), runners[name])
	}
	run(t, gen, exec.Command("go", "vet", "./..."))
	run(t, gen, exec.Command("go", "test", "-count=1", "./..."))
	args := map[string][]string{"dt": {filepath.Join(gen, goFieldCbin)}, "ty": goFieldTypesRows(t, gen)}
	for _, m := range goFieldModes {
		got := strings.Split(strings.TrimSuffix(string(run(t, gen, exec.Command("go", append([]string{"run", goFieldRunDir + m.pkg}, args[m.pkg]...)...))), "\n"), "\n")
		if len(got) != len(goFieldLineNames) {
			t.Fatalf("%s prints %d lines, want %d:\n%s", m.pkg, len(got), len(goFieldLineNames), strings.Join(got, "\n"))
		}
		for i := range got {
			v, err := p.Value(context.Background(), fmt.Sprintf(goFieldAnswer, m.pkg, goFieldLineNames[i]))
			if err != nil {
				t.Fatal(err)
			}
			if got[i] != v.String() {
				t.Errorf("%s %s prints\n%s\nthe evaluator says\n%s", m.pkg, goFieldLineNames[i], got[i], v.String())
			}
		}
	}
}
