package check_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/source"
	"github.com/fantasim/canonlang/internal/syntax"
)

// The pieces of package a: a const past binary32, records whose Float32 defaults read it, and a
// value of each record.
const (
	mergedPkg    = "package a\n"
	mergedBig    = "\nlocal const BIG = 1e39\n"
	mergedR      = "\nlocal record R {\n  b: Float32 = BIG\n}\n"
	mergedS      = "\nlocal record S {\n  c: Float32 = BIG\n}\n"
	mergedRTwice = "\nlocal record R {\n  b: Float32 = BIG\n  c: Float32 = BIG\n}\n"
	mergedSWide  = "\nlocal record S {\n  c: Float = BIG\n}\n"
	mergedValR   = "\nlocal let r: R = R {}\n"
	mergedValS   = "\nlocal let s: S = S {}\n"
	mergedFileX  = "a/x.canon"
	mergedFileY  = "a/y.canon"
	mergedTypeR  = "R"
	mergedTypeS  = "S"
	mergedLets   = "\nlocal let cap: Int = 5\n\nlocal let twice: Int = cap * 2\n\nlocal let x: Float32(..=BIG) = 1.0\n\nlocal let y: [Float32(..=BIG)] = [1.0]\n"
)

// mergedCase is a package's files, the records a failed default breaks, and those it leaves.
type mergedCase struct {
	name             string
	files            [][2]string
	broken, unbroken []string
}

// mergedCases put the two records in both declaration orders and both file orders, with one
// record holding two such fields and a control whose second record reads the const as a Float.
var mergedCases = []mergedCase{
	{"R declared first", [][2]string{{mergedFileX, mergedPkg + mergedBig + mergedR + mergedS + mergedValR + mergedValS}},
		[]string{mergedTypeR, mergedTypeS}, nil},
	{"S declared first", [][2]string{{mergedFileX, mergedPkg + mergedBig + mergedS + mergedR + mergedValR + mergedValS}},
		[]string{mergedTypeR, mergedTypeS}, nil},
	{"R's file first", [][2]string{{mergedFileX, mergedPkg + mergedBig + mergedR + mergedValR}, {mergedFileY, mergedPkg + mergedS + mergedValS}},
		[]string{mergedTypeR, mergedTypeS}, nil},
	{"S's file first", [][2]string{{mergedFileX, mergedPkg + mergedS + mergedValS}, {mergedFileY, mergedPkg + mergedBig + mergedR + mergedValR}},
		[]string{mergedTypeR, mergedTypeS}, nil},
	{"one record, two fields", [][2]string{{mergedFileX, mergedPkg + mergedBig + mergedRTwice + mergedValR}},
		[]string{mergedTypeR}, nil},
	{"control: S reads the const as a Float", [][2]string{{mergedFileX, mergedPkg + mergedBig + mergedR + mergedSWide + mergedValR + mergedValS}},
		[]string{mergedTypeR}, []string{mergedTypeS}},
	{"control: S first, reading the const as a Float", [][2]string{{mergedFileX, mergedPkg + mergedBig + mergedSWide + mergedR + mergedValR + mergedValS}},
		[]string{mergedTypeR}, []string{mergedTypeS}},
}

// TYPES.md §7.3, §7.4, DECISIONS 150, 412, 454: every default failing on one constant past binary32 breaks its record, in any order; the one E3202 is reported once.
func TestSharedFailedFoldBreaksEveryRecord(t *testing.T) {
	for _, tc := range mergedCases {
		t.Run(tc.name, func(t *testing.T) {
			prog, _, out := checkFilesEval(t, tc.files)
			if got := renderedErrorCodes(out); !slices.Equal(got, []diag.Code{diag.E3202.Def().Code}) {
				t.Errorf("errors %v, want exactly [%s]:\n%s", got, diag.E3202.Def().Code, out)
			}
			for _, name := range tc.broken {
				if !brokenNamed(prog, name) {
					t.Errorf("%s is not broken by its failed default", name)
				}
			}
			for _, name := range tc.unbroken {
				if brokenNamed(prog, name) {
					t.Errorf("%s is broken, though its default folds", name)
				}
			}
		})
	}
}

// TYPES.md §1, §7.4, DECISIONS 150, 209, 412: a build reports the one E3202 and a W4001 for each record a failed default broke, in every order.
func TestSharedFailedFoldSkipsEveryValue(t *testing.T) {
	for _, tc := range mergedCases {
		t.Run(tc.name, func(t *testing.T) {
			list := buildFiles(t, tc.files).List
			if got := errorCodes(list); !slices.Equal(got, []diag.Code{diag.E3202.Def().Code}) {
				t.Errorf("a build reports %v, want exactly [%s]", got, diag.E3202.Def().Code)
			}
			var skipped []string
			for _, f := range list {
				for _, name := range append(slices.Clone(tc.broken), tc.unbroken...) {
					if f.Code == diag.W4001.Def().Code && strings.Contains(f.Message, " "+builtPackage+"."+name+" ") {
						skipped = append(skipped, name)
					}
				}
			}
			if slices.Sort(skipped); !slices.Equal(skipped, tc.broken) {
				t.Errorf("%s names %v, want %v: %v", diag.W4001.Def().Code, skipped, tc.broken, codesOf(list))
			}
		})
	}
}

// mergedConsts are constants past binary32 inside a list, a map and a spread record: BIG is at 3:19, L's element at 5:18, M's value at 7:23, BASE's field at 13:27.
const mergedConsts = "\nlocal const L = [1e39]\n\nlocal const M = {\"k\": 1e39}\n\nlocal record T {\n  k: Float = 1.0\n}\n\n" +
	"local const BASE = T { k: 1e39 }\n\nlocal const COPY = T { ...BASE }\n\nlocal record U {\n  k: Float32 = 1.0\n}\n"

// TYPES.md §7.3, §7.4, DECISIONS 150, 412, 535: every form a fold stores past binary32 at a Float32, nested in a literal or a bound included, is E3202 at the value's location and breaks each record reading it, with no value taking it.
func TestSharedFailedFoldForms(t *testing.T) {
	for _, tc := range []struct{ field, at string }{
		{"[Float32] = L", "5:18"},
		{"[Float32] = [BIG]", "3:19"},
		{"[[Float32]] = [[1.0], [BIG]]", "3:19"},
		{"{String: Float32} = M", "7:23"},
		{"{String: Float32} = {\"k\": BIG}", "3:19"},
		{"Float32 = L[0]", "5:18"},
		{"Float32? = BIG", "3:19"},
		{"Float32(..=1.0) = BIG", "3:19"},
		{"[Float32(..=1.0)] = [BIG]", "3:19"},
		{"Float32(..=BIG) = 1.0", "3:19"},
		{"Float32 = COPY.k", "13:27"},
		{"Float32 = (U { k: BIG }).k", "3:19"},
		{"[Float32] = [(U { k: BIG }).k]", "3:19"},
		{"Float32(..=(U { k: BIG }).k) = 1.0", "3:19"},
	} {
		r := "\nlocal record R {\n  b: " + tc.field + "\n}\n"
		s := "\nlocal record S {\n  c: " + tc.field + "\n}\n"
		for _, order := range []struct {
			text    string
			records []string
		}{{r + s, []string{mergedTypeR, mergedTypeS}}, {s + r, []string{mergedTypeR, mergedTypeS}}, {r, []string{mergedTypeR}}} {
			t.Run(tc.field, func(t *testing.T) {
				prog, _, out := checkFilesEval(t, [][2]string{{mergedFileX, mergedPkg + mergedBig + mergedConsts + order.text}})
				if got := renderedErrorCodes(out); !slices.Equal(got, []diag.Code{diag.E3202.Def().Code}) {
					t.Errorf("errors %v, want exactly [%s]:\n%s", got, diag.E3202.Def().Code, out)
				}
				if !strings.Contains(out, "]  "+mergedFileX+":"+tc.at+"\n") {
					t.Errorf("%s is not at %s:\n%s", diag.E3202.Def().Code, tc.at, out)
				}
				for _, name := range order.records {
					if !brokenNamed(prog, name) {
						t.Errorf("%s is not broken by its failed fold", name)
					}
				}
			})
		}
	}
}

// TYPES.md §7.4, DECISIONS 214, 215, 320: a default holding a lexer error, in a list or a map literal, is not folded: the lexer's finding alone, no internal error.
func TestLexedDefaultIsNotFolded(t *testing.T) {
	for _, field := range []string{
		"[Int(1..)] = [99999999999999999999_, ZERO]",
		"[Int(1..)] = [0xFFFFFFFFFFFFFFFFFFFFF_, ZERO]",
		"{String: Int} = {\"k\": 99999999999999999999_}",
	} {
		t.Run(field, func(t *testing.T) {
			list := buildFiles(t, [][2]string{{mergedFileX, litHead + "\nlocal record R {\n  b: " + field + "\n}\n"}}).List
			if got := errorCodes(list); !slices.Equal(got, []diag.Code{diag.E1110.Def().Code}) {
				t.Errorf("a build reports %v, want exactly [%s]", got, diag.E1110.Def().Code)
			}
		})
	}
}

// TYPES.md §5.3, §7.2, §7.4: a list literal default whose literal element is E3201 or E3202 is not folded, the evaluator cannot read that element: the literal's finding alone.
func TestOverflowingLiteralStopsFold(t *testing.T) {
	for _, tc := range []struct {
		field string
		want  diag.Code
	}{
		{"[Int(1..)] = [99999999999999999999, ZERO]", diag.E3201.Def().Code},
		{"[UInt8] = [300, N]", diag.E3201.Def().Code},
		{"[Float32] = [1e39, BIG]", diag.E3202.Def().Code},
	} {
		t.Run(tc.field, func(t *testing.T) {
			src := litHead + "\nconst N = 400\n\nconst BIG = 1e39\n\nlocal record R {\n  b: " + tc.field + "\n}\n"
			if got := errorCodes(buildFiles(t, [][2]string{{mergedFileX, src}}).List); !slices.Equal(got, []diag.Code{tc.want}) {
				t.Errorf("a build reports %v, want exactly [%s]", got, tc.want)
			}
		})
	}
}

// DECISIONS 263, TYPES.md §7.4, §15: a list literal default holding literals only (a Bool, `none`, an enum member) is not folded, so it spends no budget; one holding a constant is, and a map literal is for its count, which the literal check does not judge.
func TestLiteralContainerIsNotFolded(t *testing.T) {
	for _, tc := range []struct {
		field string
		folds int
	}{
		{"[Bool] = [true]", 0},
		{"[Int?] = [none]", 0},
		{"[Color] = [Color.red, green]", 0},
		{"{Color: Int} = { red: 1 }", 1},
		{"[Int] = [ZERO]", 1},
	} {
		t.Run(tc.field, func(t *testing.T) {
			set := &source.FileSet{}
			src, err := set.Add(mergedFileX, "/"+mergedFileX, []byte(litHead+"\nlocal record R {\n  b: "+tc.field+"\n}\n"))
			if err != nil {
				t.Fatal(err)
			}
			f := syntax.Parse(src, syntax.FileSource, diag.NewBag(set, ""))
			bags := check.Bags{}
			fold := &countingFolder{inner: eval.NewFolder(bags, eval.Options{})}
			check.Check(context.Background(), exampleProject(), []*syntax.File{f}, bags, fold)
			if fold.calls != tc.folds {
				t.Errorf("%d folds, want %d", fold.calls, tc.folds)
			}
		})
	}
}

// litHead declares the constants the container literal defaults read.
const litHead = "package a\n\nconst ZERO = 0\n\nconst ONE = 1\n\nconst E = \"\"\n\nlocal enum Color { red, green }\n"

// TYPES.md §7.4, DECISIONS 412: a list or map literal default holding a constant, nested or not, is folded whole: each element no literal is judged as a folded default, at the default, a literal element once by the literal check at its own span; each such record breaks, in both orders.
func TestFoldedContainerDefault(t *testing.T) {
	for _, tc := range []struct {
		field string
		n     int // the refinement findings of one record
	}{
		{"[Int(1..)] = [ZERO]", 1},
		{"{String: Int(1..)} = {\"k\": ZERO}", 1},
		{"[[Int(1..)]] = [[1], [ZERO]]", 1},
		{"[Int(1..)] = [0, ZERO]", 2},
		{"{String: Int(1..)} = {\"j\": 0, \"k\": ZERO}", 2},
		{"[String(1..)] = [E]", 1},
		{"{String(1..): Int} = {(E): 1}", 1},
		{"[Int(1..)](2..) = [ZERO]", 2},
		{"[Int(1..)] = [ONE, 2]", 0},
		{"{Color: Int(1..)} = { red: ZERO }", 1},
		{"{Color: Int(1..)} = { (Color.red): ZERO }", 1},
		{"{Color: Int(1..)} = { red: 0, green: ZERO }", 2},
	} {
		r := "\nlocal record R {\n  b: " + tc.field + "\n}\n"
		s := "\nlocal record S {\n  c: " + tc.field + "\n}\n"
		for _, src := range []string{litHead + r + s, litHead + s + r} {
			t.Run(tc.field, func(t *testing.T) {
				prog, _, out := checkFilesEval(t, [][2]string{{mergedFileX, src}})
				want := slices.Repeat([]diag.Code{diag.E3204.Def().Code}, 2*tc.n)
				if got := renderedErrorCodes(out); !slices.Equal(got, want) {
					t.Errorf("errors %v, want %v:\n%s", got, want, out)
				}
				for _, rec := range [][2]string{{mergedTypeR, "  b: "}, {mergedTypeS, "  c: "}} {
					if brokenNamed(prog, rec[0]) != (tc.n > 0) {
						t.Errorf("%s broken %v, want %v", rec[0], !(tc.n > 0), tc.n > 0)
					}
					if at := defaultAt(src, rec[1]); tc.n > 0 && !strings.Contains(out, "]  "+mergedFileX+":"+at+"\n") {
						t.Errorf("no finding of %s at its default, %s:\n%s", rec[0], at, out)
					}
				}
			})
		}
	}
}

// defaultAt is the line:col of the default of the field line starting with field in src.
func defaultAt(src, field string) string {
	start := strings.Index(src, "\n"+field) + 1
	line := strings.Count(src[:start], "\n") + 1
	col := strings.Index(src[start:], " = ") + len(" = ") + 1
	return strconv.Itoa(line) + ":" + strconv.Itoa(col)
}

// TYPES.md §1, §7.4, DECISIONS 150: a default reading a const whose fold failed with a finding breaks its record with that error as the one finding, whether a bound or another default folded it first.
func TestFailedConstBreaksEveryReader(t *testing.T) {
	const head = "package a\n\nconst MAXI = 9223372036854775807\n\nconst BAD = MAXI + 1\n"
	q := "\nlocal record Q {\n  q: Int(0..BAD) = 1\n}\n"
	r := "\nlocal record R {\n  a: Int = BAD\n}\n"
	s := "\nlocal record S {\n  b: Int = BAD\n}\n"
	for _, tc := range []struct {
		name, text string
		records    []string
	}{
		{"a bound first", head + q + r, []string{"Q", mergedTypeR}},
		{"two defaults", head + r + s, []string{mergedTypeR, mergedTypeS}},
		{"two defaults, swapped", head + s + r, []string{mergedTypeR, mergedTypeS}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, _, out := checkFilesEval(t, [][2]string{{mergedFileX, tc.text}})
			if got := renderedErrorCodes(out); !slices.Equal(got, []diag.Code{diag.E4101.Def().Code}) {
				t.Errorf("errors %v, want exactly [%s]:\n%s", got, diag.E4101.Def().Code, out)
			}
			for _, name := range tc.records {
				if !brokenNamed(prog, name) {
					t.Errorf("%s is not broken by the failed const it reads", name)
				}
			}
		})
	}
}

// mergedImport is package b's const past binary32, at b/b.canon:3:13, and package a's records reading it.
var mergedImport = [][2]string{
	{"b/b.canon", "package b\n\nconst BIG = 1e39\n"},
	{mergedFileX, "package a\n\nimport b\n\nlocal record R {\n  x: [Float32] = [b.BIG]\n}\n\nlocal record S {\n  y: Float32 = b.BIG\n}\n"},
}

// TYPES.md §7.3, §7.4, DECISIONS 412, 454: an imported const past binary32 read by two defaults is one E3202, at the const in b, in the bag of a, the package folding it, and breaks both records; a build reports it once.
func TestSharedFailedFoldImported(t *testing.T) {
	prog, bags, out := checkFilesEval(t, mergedImport)
	if got := renderedErrorCodes(out); !slices.Equal(got, []diag.Code{diag.E3202.Def().Code}) {
		t.Errorf("errors %v, want exactly [%s]:\n%s", got, diag.E3202.Def().Code, out)
	}
	if !strings.Contains(out, "]  b/b.canon:3:13\n") {
		t.Errorf("%s is not at the const in b:\n%s", diag.E3202.Def().Code, out)
	}
	if a, b := bags[builtPackage].ErrorCount(), bags["b"].ErrorCount(); a != 1 || b != 0 {
		t.Errorf("errors in a's bag %d, in b's %d, want 1 and 0", a, b)
	}
	for _, name := range []string{mergedTypeR, mergedTypeS} {
		if !brokenNamed(prog, name) {
			t.Errorf("%s is not broken by its failed fold", name)
		}
	}
	if got := errorCodes(buildFiles(t, mergedImport).List); !slices.Equal(got, []diag.Code{diag.E3202.Def().Code}) {
		t.Errorf("a build reports %v, want exactly [%s]", got, diag.E3202.Def().Code)
	}
}

// mergedData is the values of the two records, and lets an edit checks again.
const mergedData = "a/data.canon"

// mergedWorlds put the shared const's records in two files, in both file orders, their values in a
// third file an edit checks again.
var mergedWorlds = []struct {
	name string
	srcs map[string]string
}{
	{"R's file first", map[string]string{mergedFileX: mergedPkg + mergedBig + mergedR, mergedFileY: mergedPkg + mergedS, mergedData: mergedPkg + mergedValR + mergedValS + mergedLets}},
	{"S's file first", map[string]string{mergedFileX: mergedPkg + mergedS, mergedFileY: mergedPkg + mergedBig + mergedR, mergedData: mergedPkg + mergedValR + mergedValS + mergedLets}},
}

// TYPES.md §7.4, DECISIONS 150, 412, IMPLEMENTATION-PLAN §7.6 NFR-02: a session breaks both records, and each Recheck equals a cold Check.
func TestRecheckSharedFailedFold(t *testing.T) {
	for _, tc := range mergedWorlds {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, tc.srcs)
			prog, s, _ := w.session()
			for _, rec := range []string{mergedTypeR, mergedTypeS, "x", "y"} {
				if !brokenNamed(prog, rec) {
					t.Fatalf("the session's Check leaves %s unbroken", rec)
				}
			}
			s = w.step(s, step{mergedData, "= 5", "= 6", true})
			s = w.step(s, step{mergedData, "S {}", "S { c: 1.0 }", true})
			s = w.step(s, step{mergedData, "R {}", "R { b: 1.0 }", true})
			w.step(s, step{mergedData, "cap * 2", "cap * 3", true})
		})
	}
}

// checkFilesEval checks files, given as path and text, with the evaluator as the Folder.
func checkFilesEval(t *testing.T, files [][2]string) (*check.Program, check.Bags, string) {
	t.Helper()
	set := &source.FileSet{}
	parse := diag.NewBag(set, "")
	var parsed []*syntax.File
	for _, f := range files {
		src, err := set.Add(f[0], "/"+f[0], []byte(f[1]))
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, syntax.Parse(src, syntax.FileSource, parse))
	}
	bags := check.Bags{}
	prog := check.Check(context.Background(), exampleProject(), parsed, bags, eval.NewFolder(bags, eval.Options{}))
	return prog, bags, render(t, set, parse, bags)
}

// buildFiles checks package a, its files given as path and text, as a build does.
func buildFiles(t *testing.T, files [][2]string) *build.Result {
	t.Helper()
	fsys := shopFS{shopDir + "/" + projectFile: {Data: []byte(shopProject)}}
	for _, f := range files {
		fsys[shopDir+"/"+f[0]] = &fstest.MapFile{Data: []byte(f[1])}
	}
	p, err := build.Open(fsys, "/"+shopDir, build.Options{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Check(context.Background(), []string{builtPackage})
	if err != nil {
		t.Fatal(err)
	}
	return res
}
