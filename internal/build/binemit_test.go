package build_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
)

const (
	binSource       = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit bin { out: \"@out/\" }\n"
	binBesideSource = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\nemit json { out: \"@out/\" }\nemit bin { out: \"@out/\" }\n"
	binTwoSource    = "/// A.\npackage a\n\n/// V.\nlet v: Int = 1\n\n/// W.\nlet w: Int = 2\n\nemit bin { out: \"@out/\" }\n"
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

// ADR-0028 §4 BUILD-BINOWN, DECISIONS 355: `canon.outputs` never lists a `.cbin`, and a package writing only binary files gets none.
func TestBinNeverListed(t *testing.T) {
	res := buildTree(t, mapFS{"p/project.canon": file(outProject), "p/a/a.canon": file(binBesideSource)}, build.BuildOptions{})
	cbins := 0
	for _, o := range res.Outputs {
		if strings.HasSuffix(o.Path, "canon.outputs") {
			t.Errorf("a listing %s for a package writing a .cbin", o.Path)
		}
		if strings.HasSuffix(o.Path, ".cbin") {
			cbins++
		}
	}
	if cbins != 1 {
		t.Errorf("%d .cbin outputs, want 1", cbins)
	}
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
