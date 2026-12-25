package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	canon "github.com/fantasim/canonlang/api"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/testkit/cc"
)

const (
	binaryTopic   = "binary"
	binaryFile    = "guide/binarydata/items.canon"
	binaryData    = "guide/binarydata/out/data/items.cbin"
	binaryJSON    = "guide/binarydata/out/data/items.json"
	binaryText    = "@text(\"items.json\")\nexport fn itemsFile() -> table Item { return items }\n"
	binaryListLet = "\nlet names: [String] = [\"a\"]\n"
	binaryFn      = "\n/// Cheap.\nexport fn cheap() -> Int { return 3 }\n"
	binaryCaller  = "\n/// Counts.\nexport fn count() -> Int { return itemsFile().len() }\n"
	binaryWeb     = "@guide_bin_web/items.ts"
	binaryValues  = ", values: [items]"
	binaryEmitBin = "emit bin { out: \"out/data/\"" + binaryValues + " }\n"
	binaryCpp     = "emit cpp { out: \"out/cpp/\", mode: data" + binaryValues + " }\n"
	binaryEmitC   = "emit c { out: \"out/c/\", mode: data" + binaryValues + " }\n"
	binaryCDir    = "guide/binarydata/out/c"
	binaryCGen    = "binarydata.gen.c"
	binaryCSource = "load.c"
)

// binaryMistake is a row of `canon guide binary` section 7 (or section 4) applied to the example: edit gives the
// broken source, code and message the finding the guide names.
type binaryMistake struct {
	name    string
	code    diag.Code
	message string
	edit    func(string) string
}

var binaryMistakes = []binaryMistake{
	{"called", diag.E8021.Def().Code, "is a file, not a function", func(s string) string { return s + binaryCaller }},
	{"list let", diag.E8015.Def().Code, "data and embedded modes emit tables", func(s string) string {
		return strings.ReplaceAll(s+binaryListLet, binaryValues, ", values: [items, names]")
	}},
	{"no values", diag.E8015.Def().Code, "data and embedded modes emit tables", func(s string) string {
		return strings.ReplaceAll(s+binaryListLet, binaryValues, "")
	}},
	{"package fn", diag.E8013.Def().Code, "data files cannot hold package functions", func(s string) string { return s + binaryFn }},
	{"no emit bin", diag.E8153.Def().Code, "not written by emit bin", func(s string) string { return strings.Replace(s, binaryEmitBin, "", 1) }},
	{"same root", diag.E8002.Def().Code, "share the root", func(s string) string {
		return strings.Replace(s, binaryWeb, "out/ts/web.ts", 1)
	}},
	{"same options", diag.E8002.Def().Code, "with the same options", func(s string) string {
		return strings.Replace(s, "emit ts { out: \""+binaryWeb+"\", mode: data"+binaryValues+" }", "emit ts { out: \""+binaryWeb+"\" }", 1)
	}},
	{"same namespace", diag.E8002.Def().Code, "in namespace guide::binarydata", func(s string) string {
		return strings.Replace(s, binaryCpp, binaryCpp+"emit cpp { out: \"@guide_bin_go/cpp\" }\n", 1)
	}},
}

// CLI.md §3.20: `canon decode` prints the JSON `emit json` writes, byte for byte.
func TestGuideBinaryDecodeIsTheJSON(t *testing.T) {
	files := guideProjects(t)[binaryTopic]
	if files == nil {
		t.Fatalf("no project for topic %q", binaryTopic)
	}
	dir := writeFiles(t, files)
	buildGuideProject(t, dir)
	want, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(binaryJSON)))
	if err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	env := Env{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errs, Dir: dir}
	if code := Main(context.Background(), []string{cmdDecode, binaryData}, env); code != exitOK {
		t.Fatalf("decode: exit %d\n%s%s", code, out.String(), errs.String())
	}
	if !bytes.Equal(out.Bytes(), want) {
		t.Errorf("canon decode prints\n%s\nemit json wrote\n%s", out.Bytes(), want)
	}
}

// CODEGEN.md §2.1, §2.2, §2.9, WIRE.md §8.6: each mistake of the guide is the finding it names.
func TestGuideBinaryMistakes(t *testing.T) {
	files := guideProjects(t)[binaryTopic]
	if files == nil || !strings.Contains(files[binaryFile], binaryText) {
		t.Fatalf("topic %q holds no %s with its @text fn", binaryTopic, binaryFile)
	}
	for _, m := range binaryMistakes {
		t.Run(m.name, func(t *testing.T) {
			broken := map[string]string{}
			for name, body := range files {
				broken[name] = body
			}
			broken[binaryFile] = m.edit(files[binaryFile])
			if broken[binaryFile] == files[binaryFile] {
				t.Fatal("the edit changed nothing")
			}
			res := checkGuideSource(t, writeFiles(t, broken))
			if !slices.ContainsFunc(res, func(f canon.Finding) bool {
				return f.Code == string(m.code) && strings.Contains(f.Message, m.message)
			}) {
				t.Errorf("want %s %q, got %d findings: %+v", string(m.code), m.message, len(res), res)
			}
		})
	}
}

// checkGuideSource is the findings of `canon check` on dir.
func checkGuideSource(t *testing.T, dir string) []canon.Finding {
	t.Helper()
	p, err := canon.Open(dir, canon.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	res, err := p.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return res.Findings
}

// CODEGEN.md §8a.12 CBR-01: the C sample of `canon guide binary` compiles against the C of the topic's project.
func TestGuideBinaryCCompiles(t *testing.T) {
	var samples []string
	for _, f := range fencesOf(binaryTopic, guideTexts(t)[binaryTopic]) {
		if f.lang == "c" && strings.HasPrefix(f.body, "#include <stdio.h>") {
			samples = append(samples, f.body)
		}
	}
	files := guideProjects(t)[binaryTopic]
	if len(samples) != 1 || files == nil {
		t.Fatalf("%d C fences, project %v", len(samples), files != nil)
	}
	project := writeFiles(t, files)
	source := filepath.Join(project, filepath.FromSlash(binaryFile))
	if err := os.WriteFile(source, []byte(files[binaryFile]+binaryEmitC), 0o600); err != nil {
		t.Fatal(err)
	}
	buildGuideProject(t, project)
	gen := filepath.Join(project, filepath.FromSlash(binaryCDir))
	dir := writeFiles(t, map[string]string{binaryCSource: samples[0] + "\nint main(void) { return print_dagger(NULL, 0u) ? 1 : 0; }\n"})
	for _, row := range cc.StandardRows(t) {
		bin := filepath.Join(t.TempDir(), "load")
		compileGuideC(t, row, slices.Concat(row.Flags, []string{"-I", gen, "-o", bin, filepath.Join(dir, binaryCSource),
			filepath.Join(gen, binaryCGen), filepath.Join(gen, cDataBin)}))
	}
}
