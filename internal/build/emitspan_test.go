package build_test

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/build"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/source"
)

const (
	spanProject = "project acme {\n  canon: \"0.2\"\n  roots {\n    srv: \"srv\"\n    web: \"web\"\n  }\n" +
		"  go_module {\n    srv: \"example.com/srv\"\n    web: \"example.com/web\"\n  }\n}\n"
	spanItems = "/// Items.\npackage items\n\n/// An item.\nrecord Item {\n  /// Level.\n  level: Int(1..=120)\n}\n\n" +
		"/// Items.\nlet items: table Item = {\n  a { level: 3 }\n}\n\n" +
		"emit go { out: \"@srv/items\", mode: baked }\nemit go { out: \"@web/items\", mode: types }\n"
)

// CODEGEN.md §2.4: a second emit's E8001 points at its own out entry, not the first emit's.
func TestEmitSpanPerDecl(t *testing.T) {
	fsys := mapFS{"p/project.canon": file(spanProject), "p/items/items.canon": file(spanItems),
		"p/web/items/items.gen.go": file("package items\n")}
	res := buildTree(t, fsys, build.BuildOptions{})
	if got := codes(res.List); !slices.Equal(got, []diag.Code{diag.E8001.Def().Code}) {
		t.Fatalf("codes %v, want %s alone", got, diag.E8001.Def().Code)
	}
	if at := source.Pos(strings.Index(spanItems, "\"@web/items\"")); res.List[0].Span.Start != at {
		t.Errorf("%s at offset %d, want the second emit's out at %d", res.List[0].Code, res.List[0].Span.Start, at)
	}
}

// CLI.md §3.4: an output's SHA256 hashes its bytes, written, unchanged, would-write and under --only-root.
func TestOutputSHA256(t *testing.T) {
	fsys := consumerTree()
	for _, c := range []struct {
		name   string
		fsys   mapFS
		opt    build.BuildOptions
		status build.Status
		prefix string
	}{
		{"written", fsys, build.BuildOptions{}, build.StatusWritten, ""},
		{"unchanged", fsys, build.BuildOptions{}, build.StatusUnchanged, ""},
		{"check", consumerTree(), build.BuildOptions{Check: true}, build.StatusStale, ""},
		{"only-root", fsys, build.BuildOptions{OnlyRoot: "admin"}, build.StatusWritten, "@admin/"},
	} {
		res := buildTree(t, c.fsys, c.opt)
		if len(res.Outputs) == 0 {
			t.Fatalf("%s: no output", c.name)
		}
		for _, o := range res.Outputs {
			sum := sha256.Sum256(o.Content)
			if o.SHA256 != hex.EncodeToString(sum[:]) || o.Status != c.status || !strings.HasPrefix(o.Path, c.prefix) {
				t.Errorf("%s: %s status %v SHA256 %q", c.name, o.Path, o.Status, o.SHA256)
			}
		}
	}
}

// CODEGEN.md §2.9, D-OUTSHA: a canon.outputs line carries its file's SHA256, hashed once.
func TestListingSumIsOutputSHA256(t *testing.T) {
	fsys := consumerTree()
	res := buildTree(t, fsys, build.BuildOptions{})
	list := string(fsys["p/a/canon.outputs"].Data)
	found := false
	for _, o := range res.Outputs {
		if o.Path != "@out/notes/note.txt" {
			continue
		}
		found = true
		if !strings.Contains(list, o.SHA256+"  "+o.Path) {
			t.Errorf("canon.outputs lacks %s %s:\n%s", o.SHA256, o.Path, list)
		}
	}
	if !found {
		t.Fatal("no output @out/notes/note.txt")
	}
}

// CLI.md §3.4: a removal has no hash.
func TestOutputSHA256Removal(t *testing.T) {
	fsys := consumerTree()
	buildTree(t, fsys, build.BuildOptions{})
	fsys["p/a/a.canon"] = file(strings.Replace(consumerSource, "\n/// The note.\n@text(\"note.txt\")\nexport fn note() -> String { return \"hi\" }\n\nemit json { out: [\"@out/\", \"@admin/json/\"] }\n\nemit text { out: \"@out/notes\" }\n", "\nemit json { out: [\"@out/\", \"@admin/json/\"] }\n", 1))
	res := buildTree(t, fsys, build.BuildOptions{})
	removed := 0
	for _, o := range res.Outputs {
		if o.Content == nil && o.SHA256 != "" {
			t.Errorf("%s: removal carries %q", o.Path, o.SHA256)
		}
		if o.Content == nil {
			removed++
		}
	}
	if removed == 0 {
		t.Fatalf("no removal among %d outputs", len(res.Outputs))
	}
}
