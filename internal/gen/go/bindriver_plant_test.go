package gogen_test

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// bdForm is a fault planted in the driver's text, and the project and package whose good files must show it: the text of the plant is a replacement of every from by to in the driver's file.
type bdForm struct {
	name, project, pkg, from, to string
}

// bdForms plant a fault per form of the dump (CONFORMANCE §9.2); a form with no text of its own in the driver is planted at the getter that holds it.
var bdForms = []bdForm{
	{"Bool", "diff", "all", "append(o.buf, 'T')", "append(o.buf, 'U')"},
	{"Float", "diff", "all", "o.hex(math.Float64bits(v), 16)", "o.hex(math.Float64bits(v)>>1, 16)"},
	{"Float32", "diff", "all", "o.hex(uint64(math.Float32bits(v)), 8)", "o.hex(uint64(math.Float32bits(v))>>1, 8)"},
	{"Float prefix", "diff", "all", "o.buf = append(o.buf, 'f')", "o.buf = append(o.buf, 'g')"},
	{"String", "diff", "all", "o.buf = append(o.buf, 's')", "o.buf = append(o.buf, 'x')"},
	{"String digits", "diff", "all", `const digits = "0123456789abcdef"`, `const digits = "0123456789ABCDEF"`},
	{"Duration", "diff", "all", "append(o.buf, 'm', 's')", "append(o.buf, 'm')"},
	{"Int", "diff", "all", "strconv.AppendInt(o.buf, int64(v), 10)", "strconv.AppendInt(o.buf, int64(v)+1, 10)"},
	{"UInt", "diff", "all", "strconv.AppendUint(o.buf, uint64(v), 10)", "strconv.AppendUint(o.buf, uint64(v)+1, 10)"},
	{"ordinal", "diff", "all", "o.buf = strconv.AppendInt(o.buf, int64(i), 10)", "o.buf = strconv.AppendInt(o.buf, int64(i)+1, 10)"},
	{"enum", "diff", "all", `o.t("#")`, `o.t("$")`},
	{"enum with codes", "diff", "all", "need(ok)\n\treturn i\n", "need(ok)\n\treturn i + 1\n"},
	{"string id", "diff", "all", "func idStr[T ~string](v T) string { return string(v) }", `func idStr[T ~string](v T) string { return string(v) + "x" }`},
	{"coded id", "diff", "all", "func idObj[T stringer](v T) string { return v.String() }", `func idObj[T stringer](v T) string { return v.String() + "x" }`},
	{"optional field", "diff", "all", `o.t("~")`, `o.t("-")`},
	{"optional element", "diff", "all", `o.t("?")`, `o.t("!")`},
	{"list", "diff", "all", `o.t("[")`, `o.t("(")`},
	{"list end", "diff", "all", `o.t("]")`, `o.t(")")`},
	{"map", "diff", "all", `o.t("M[")`, `o.t("N[")`},
	{"map entry", "diff", "all", `o.t("=")`, `o.t(":")`},
	{"nested table", "diff", "all", `o.t("T[")`, `o.t("U[")`},
	{"nested table retired", "diff", "all", `o.t("!")`, `o.t("?")`},
	{"nested table entry", "diff", "all", `o.t(":")`, `o.t(";")`},
	{"ref", "diff", "all", `o.t("@")`, `o.t("&")`},
	{"union literal", "diff", "all", `o.t("L")`, `o.t("M")`},
	{"union base", "diff", "all", `o.t("U")`, `o.t("V")`},
	{"optional Never field", "nv", "nv", `o.t("~")`, `o.t("-")`},
	{"lookup ref domain head", "diff", "toll", `o.t("s73696c766572,`, `o.t("s73696c766573,`},
	{"lookup ref domain order", "diff", "toll", `{"silver", "tin", "gold"}`, `{"tin", "silver", "gold"}`},
	{"bits", "diff", "all", `o.t("B")`, `o.t("C")`},
	{"bits member", "diff", "all", `o.t(",")`, `o.t(";")`},
	{"variant", "diff", "all", `o.t("<")`, `o.t("(")`},
	{"variant end", "diff", "all", `o.t(">")`, `o.t(")")`},
	{"variant case without field", "diff", "all", `o.t("{}")`, `o.t("[]")`},
	{"dependent", "diff", "all", `o.t("D")`, `o.t("E")`},
	{"record", "diff", "all", `o.t("{")`, `o.t("[")`},
	{"record end", "diff", "all", `o.t("}")`, `o.t(")")`},
	{"cell end", "diff", "all", `o.t(" ")`, `o.t("_")`},
	{"stored", "diff", "all", `o.t("|")`, `o.t("/")`},
	{"lookup", "diff", "all", `o.t("F[")`, `o.t("G[")`},
	{"lookup of a Bool domain", "diff", "all", `o.t("2;")`, `o.t("3;")`},
	{"lookup domain end", "diff", "all", `o.t(";")`, `o.t(",")`},
	{"keys", "diff", "all", `o.t("K:\n")`, `o.t("L:\n")`},
	{"retired rows", "diff", "all", `o.t("R:")`, `o.t("S:")`},
	{"retired mark", "diff", "all", `o.t("1")`, `o.t("0")`},
	{"row end", "diff", "all", `o.t("\n")`, `o.t("\n\n")`},
}

// bdFormPatterns are forms whose text holds a local of the driver: from is a regular expression.
var bdFormPatterns = []bdForm{
	{"union over a ref keyed by an enum", "uk", "uk", `(?s)(ParseEv\(.*?)o\.idx\((x\d+)\.Position\(\)\)`, "${1}o.idx(${2}.Position() + 1)"},
}

// ADR-0028 §9.6 Decision 4's planted faults for the driver, as the other drivers' tests do: a fault in the dump of any one form makes the comparison with binwire.Verdict fail on a good file of the package that holds the form.
func TestBinDriverPlanted(t *testing.T) {
	t.Parallel()
	plants := map[string]bdPlant{}
	for _, f := range bdForms {
		plants[f.name] = bdReplace(bdDriverFile(f.pkg), f.from, f.to)
	}
	for _, f := range bdFormPatterns {
		plants[f.name] = bdPlant{bdDriverFile(f.pkg), bdRegexp(f.from, f.to)}
	}
	for _, f := range append(slices.Clone(bdForms), bdFormPatterns...) {
		t.Run(strings.ReplaceAll(f.name, " ", "_"), func(t *testing.T) {
			t.Parallel()
			pr := bdProjectNamed(t, f.project)
			b := bdBuild(t, pr)
			exe := bdPlanted(t, b, f.pkg, plants[f.name])
			x := bdDifferential(t, b, f.pkg)
			x.cmd = bdCmd(exe)
			if x.diffs(t, bdGood(t, b, f.pkg)) == 0 {
				t.Errorf("the planted fault %q is seen in no good file of %s", f.name, f.pkg)
			}
		})
	}
}

// bdProjectNamed is the project called name.
func bdProjectNamed(t *testing.T, name string) bdProject {
	t.Helper()
	for _, pr := range bdProjects {
		if pr.name == name {
			return pr
		}
	}
	t.Fatalf("no project %s", name)
	return bdProject{}
}

// diffs is how many of files the driver of x gives another verdict than binwire's: compare, which reports each difference as a failure, counted instead.
func (d *differential) diffs(t *testing.T, files []diffFile) int {
	t.Helper()
	dir := t.TempDir()
	reqs, want := make([]bindiff.Request, len(files)), make([]bindiff.Result, len(files))
	for i, f := range files {
		path := fmt.Sprintf("%s/%06d%s", dir, i, dataExt)
		if err := os.WriteFile(path, f.file, dataFilePerm); err != nil {
			t.Fatal(err)
		}
		r, _ := d.expected(t, f)
		r.Path = path
		reqs[i], want[i] = bindiff.Request{Value: f.value, Path: path}, r
	}
	got, err := bindiff.Run(d.cmd(), reqs)
	if err != nil {
		return len(files)
	}
	diffs, err := bindiff.Compare(got, want)
	if err != nil {
		return len(files)
	}
	return len(diffs)
}

// bdAddr is a fault planted in an address check starting at row 1, and the project, package and value whose good file it is read on.
type bdAddr struct {
	name, project, pkg, value, row string
	plant                          func(text string) string
	file                           string // the module's file the plant changes, the driver's when empty
}

// bdAddrs plant a lookup that gives the wrong row from row 1: a table's Find, a keyed list's Find, a coded table's Get and its FindBy<code>.
var bdAddrs = []bdAddr{
	{"table", "diff", "all", "rows", "1", bdRegexp(`c\.Find\(idStr\(row\.ID\(\)\)\); !ok \|\| got != row`, "c.Find(idStr(row.ID())); !ok || got != c.At(0)"), ""},
	{"keyed", "diff", "all", "nums", "1", bdRegexp(`c\.Find\((x\d+)\); !ok \|\| got != row`, "c.Find($1); !ok || got != c.At(0)"), ""},
	{"coded Get", "diff", "all", "medals", "1", bdRegexp(`c\.Get\(row\.ID\(\)\) != row`, "c.Get(row.ID()) != c.At(0)"), ""},
	{"All of a table", "diff", "all", "rows", "1", bdRegexp(`got != c\.At\(at\)`, "got != c.At(0)"), ""},
	{"All of a keyed list", "diff", "all", "nums", "1", bdRegexp(`got != c\.At\(at\)`, "got != c.At(0)"), ""},
	{"All short of the rows", "diff", "all", "nums", "2", bdRegexp(`at != c\.Len\(\)`, "at == c.Len()"), ""},
	{"coded FindByCode", "diff", "all", "medals", "1", bdRegexp(`c\.FindByCode\(row\.Code\(\)\); !ok \|\| got != row`, "c.FindByCode(row.Code()); !ok || got != c.At(0)"), ""},
	{"All of a reader yielding a wrong row", "diff", "all", "nums", "1", func(text string) string {
		return strings.Replace(text, "func (self *Nums) All() iter.Seq[*Num] {\n\treturn func(yield func(*Num) bool) {\n\t\tfor i := range self.rows {\n\t\t\tif !yield(&self.rows[i]) {", "func (self *Nums) All() iter.Seq[*Num] {\n\treturn func(yield func(*Num) bool) {\n\t\tfor i := range self.rows {\n\t\t\tif !yield(&self.rows[i-i]) {", 1)
	}, "go/all/all.gen.go"},
	{"All of a reader yielding too few rows", "diff", "all", "nums", "1", func(text string) string {
		return strings.Replace(text, "func (self *Nums) All() iter.Seq[*Num] {\n\treturn func(yield func(*Num) bool) {\n\t\tfor i := range self.rows {", "func (self *Nums) All() iter.Seq[*Num] {\n\treturn func(yield func(*Num) bool) {\n\t\tfor i := range self.rows[:1] {", 1)
	}, "go/all/all.gen.go"},
}

// bdRegexp is a plant of each match of re by to.
func bdRegexp(re, to string) func(string) string {
	r := regexp.MustCompile(re)
	return func(text string) string { return r.ReplaceAllString(text, to) }
}

// DECISIONS 401, ADR-0028 §9.6 Decision 1: the address rule is checked on every row and prints `ERR addr <row>`: a fault of a lookup that starts at row 1 is found at row 1, for a table's Find, a keyed list's Find, a coded table's Get and FindBy<code>.
func TestBinDriverAddress(t *testing.T) {
	t.Parallel()
	for _, a := range bdAddrs {
		t.Run(strings.ReplaceAll(a.name, " ", "_"), func(t *testing.T) {
			t.Parallel()
			b := bdBuild(t, bdProjectNamed(t, a.project))
			file := a.file
			if file == "" {
				file = bdDriverFile(a.pkg)
			}
			exe := bdPlanted(t, b, a.pkg, bdPlant{file, a.plant})
			in, paths := bdInput(t, []diffFile{bdFileOf(t, b, a.pkg, a.value)})
			want := "== " + paths[0] + "\nERR addr " + a.row + "\n"
			if o := bdExec(t, exe, in); o.out != want || o.status != 0 {
				t.Errorf("%s: %+v, want %q", a.value, o, want)
			}
		})
	}
}
