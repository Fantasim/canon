package build_test

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
)

const (
	binSource       = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit bin { out: \"@out/\" }\n"
	binBesideSource = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit json { out: \"@out/\" }\nemit bin { out: \"@out/\" }\n"
	binTwoSource    = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\n/// W.\nlet w: Int = 2\n\nemit bin { out: \"@out/\" }\n"
	binTextSource   = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\n/// N.\n@text(\"n.txt\")\nexport fn n() -> String { return \"x\" }\n\nemit bin { out: \"@out/\" }\nemit text { out: \"@out/\" }\n"
	binBigPad       = 15 << 20
	binDataExt      = ".cbin"
	binStrayPath    = "p/out/w.cbin"
)

// ADR-0028 §4 BUILD-BINOWN, BINARY.md §9, DECISIONS 355: `emit bin` writes one `<value>.cbin` per value, alone or beside an emit json writing into the same directory, each file carrying its package's marker.
func TestEmitBinWritesCbin(t *testing.T) {
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"emit bin alone", binSource, []string{"@out/v.cbin"}},
		{"beside emit json", binBesideSource, []string{"@out/v.cbin", "@out/v.json"}},
	} {
		res := buildTree(t, mapFS{"p/project.canon": file(outProject), "p/a/a.canon": file(c.src)}, build.BuildOptions{})
		if res.Summary.Errors != 0 {
			t.Errorf("%s: %d errors: %v", c.name, res.Summary.Errors, codes(res.List))
		}
		var paths []string
		for _, o := range res.Outputs {
			paths = append(paths, o.Path)
			if !strings.HasSuffix(o.Path, ".cbin") {
				continue
			}
			if schema, ok := binwire.Marker(o.Content); !ok || !strings.HasPrefix(schema, "a.v@") {
				t.Errorf("%s: %s: marker %q, %v", c.name, o.Path, schema, ok)
			}
			if o.SHA256 == "" {
				t.Errorf("%s: %s has no SHA256", c.name, o.Path)
			}
		}
		if !slices.Equal(paths, c.want) {
			t.Errorf("%s: outputs %v, want %v", c.name, paths, c.want)
		}
	}
}

// ADR-0028 §4 BUILD-BINOWN, CODEGEN.md §2.9, DECISIONS 355: `canon.outputs` never lists a `.cbin`: a package with `emit text` and `emit bin` in one directory gets its list, naming the text file alone; a package with no `emit text` gets none.
func TestBinNeverListed(t *testing.T) {
	for _, c := range []struct {
		name, src string
		listed    bool
	}{
		{"bin alone", binSource, false},
		{"text and bin", binTextSource, true},
	} {
		res := buildTree(t, mapFS{"p/project.canon": file(outProject), "p/a/a.canon": file(c.src)}, build.BuildOptions{})
		cbins, lists := countBinOutputs(t, c.name, res.Outputs)
		if cbins != 1 || (lists == 1) != c.listed || lists > 1 {
			t.Errorf("%s: %d .cbin outputs and %d lists, listed %v", c.name, cbins, lists, c.listed)
		}
	}
}

// countBinOutputs is how many .cbin files and canon.outputs lists outputs hold; a list naming a .cbin or missing the text file is reported.
func countBinOutputs(t *testing.T, name string, outputs []build.Output) (cbins, lists int) {
	t.Helper()
	for _, o := range outputs {
		if strings.HasSuffix(o.Path, binDataExt) {
			cbins++
		}
		if !strings.HasSuffix(o.Path, "canon.outputs") {
			continue
		}
		lists++
		if strings.Contains(string(o.Content), binDataExt) || !strings.Contains(string(o.Content), "@out/n.txt") {
			t.Errorf("%s: the list %q", name, o.Content)
		}
	}
	return cbins, lists
}

// ADR-0028 §4 BUILD-BINOWN, CODEGEN.md §2.4, DECISIONS 356: a marked `.cbin` no emit writes is a stray, W8030 in a plain build and E8029 under --check, read through FS.ReadFile and never deleted.
func TestStrayCbinNeverDeleted(t *testing.T) {
	fsys := mapFS{"p/project.canon": file(outProject), "p/a/a.canon": file(binTwoSource)}
	buildTree(t, fsys, build.BuildOptions{})
	if fsys[binStrayPath] == nil {
		t.Fatal("the first build wrote no w.cbin")
	}
	want := string(fsys[binStrayPath].Data)
	fsys["p/a/a.canon"] = file(binSource)
	for _, c := range []struct {
		check bool
		want  diag.Code
	}{{false, diag.W8030.Def().Code}, {true, diag.E8029.Def().Code}, {false, diag.W8030.Def().Code}} {
		res := buildTree(t, fsys, build.BuildOptions{Check: c.check})
		if got := codes(res.List); !slices.Equal(got, []diag.Code{c.want}) || fsys[binStrayPath] == nil || string(fsys[binStrayPath].Data) != want {
			t.Errorf("DECISIONS 356: --check %v: %v", c.check, got)
		}
	}
}

// ADR-0028 §4 BUILD-BINOWN, CODEGEN.md §2.4: an unmarked `.cbin` is no generated file: E8001, nothing overwritten; a marked one is canon's to overwrite.
func TestCbinOwnership(t *testing.T) {
	fsys := mapFS{"p/project.canon": file(outProject), "p/a/a.canon": file(binSource), "p/out/v.cbin": file("CBIN?hand written")}
	res := buildTree(t, fsys, build.BuildOptions{})
	if got := codes(res.List); !slices.Equal(got, []diag.Code{diag.E8001.Def().Code}) || string(fsys["p/out/v.cbin"].Data) != "CBIN?hand written" {
		t.Errorf("an unmarked .cbin: %v", got)
	}
	fsys = mapFS{"p/project.canon": file(outProject), "p/a/a.canon": file(binSource)}
	buildTree(t, fsys, build.BuildOptions{})
	fsys["p/a/a.canon"] = file(strings.Replace(binSource, "= 1", "= 2", 1))
	res = buildTree(t, fsys, build.BuildOptions{})
	if res.Summary.Errors != 0 || len(res.Outputs) != 1 || res.Outputs[0].Status != build.StatusWritten {
		t.Errorf("a marked .cbin changed: %+v %v", res.Outputs, codes(res.List))
	}
	// a 15 MB file with canon's marker is still owned: the identifier is read from its first bytes whatever its size
	big := append(slices.Clone(res.Outputs[0].Content), make([]byte, binBigPad)...)
	fsys["p/out/v.cbin"] = &fstest.MapFile{Data: big}
	fsys["p/a/a.canon"] = file(binSource)
	res = buildTree(t, fsys, build.BuildOptions{})
	if res.Summary.Errors != 0 || len(res.Outputs) != 1 || res.Outputs[0].Status != build.StatusWritten {
		t.Errorf("a 15 MB marked .cbin: %+v %v", res.Outputs, codes(res.List))
	}
}

// ADR-0028 §4 BUILD-BINOWN, DECISIONS 343: a bin copy under a consumer root is not written by a plain build, only by --only-root.
func TestBinConsumerRoot(t *testing.T) {
	proj := "project acme {\n  canon: \"0.2\"\n  roots {\n    out: \"out\"\n    admin: \"../admin\"\n  }\n  consumer_roots: [admin]\n}\n"
	src := strings.Replace(binSource, "\"@out/\"", "[\"@out/\", \"@admin/bin/\"]", 1)
	fsys := mapFS{"p/project.canon": file(proj), "p/a/a.canon": file(src)}
	plain := buildTree(t, fsys, build.BuildOptions{})
	if len(plain.Outputs) != 1 || plain.Outputs[0].Path != "@out/v.cbin" {
		t.Errorf("a plain build: %+v", plain.Outputs)
	}
	only := buildTree(t, fsys, build.BuildOptions{OnlyRoot: "admin"})
	if len(only.Outputs) != 1 || only.Outputs[0].Path != "@admin/bin/v.cbin" {
		t.Errorf("--only-root admin: %+v", only.Outputs)
	}
}
