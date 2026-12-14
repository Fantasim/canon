package cppgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// readerNSFiles are the Ws rdtypes parses, and what the reader says of each: the branch of H's param follows the shape of the library's item that ev names (count for sword, place for shield, none for ghost).
var readerNSFiles = []struct{ name, text, want string }{
	{"count.json", `{"h": {"ev": "sword", "param": 7}}`, "ev=sword param=count 7"},
	{"place.json", `{"h": {"ev": "shield", "param": "home"}}`, "ev=shield param=place home"},
	{"absent.json", `{"h": {"ev": "sword"}}`, "ev=sword param=none"},
	{"unknown.json", `{"h": {"ev": "axe", "param": 1}}`, "error W: $.h.param: no branch for this value"},
	{"never.json", `{"h": {"ev": "ghost", "param": 1}}`, "error W: $.h.param: no branch for this value"},
	{"wrong.json", `{"h": {"ev": "sword", "param": "x"}}`, "error W: $.h.param: expected an integer"},
	{"wrongplace.json", `{"h": {"ev": "shield", "param": 1}}`, "error W: $.h.param: expected a string"},
}

// CODEGEN.md §2.8, §5.6, §5.9, DECISIONS 350, 456, 457 (ADR-0028 §6.13): a data and a types reader of another package's class, whose dependent type is decided through a ref into a table of a third package whose ids are strings, compile and read: the data reader reads h.cbin, written by binwire, its arm by the tag (B5); the types reader's branch table and switch name the third package's discriminant enum, which neither the owner's class nor the readers' headers hold, so the reader's .gen.cpp includes that package's header (DECISIONS 457).
func TestReaderNamesTheLibrarysDiscriminant(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := newReaderNS()
	var sources []string
	for _, p := range []*ir.Package{f.lib, f.own, f.data, f.typed} {
		e := cppEmit(p)
		out := filepath.Join(dir, filepath.FromSlash(e.Dir))
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFiles(t, out, generate(t, p))
		sources = append(sources, e.Dir+"/"+p.Name[strings.LastIndex(p.Name, ".")+1:]+".gen.cpp")
	}
	copyFile(t, filepath.Join("testdata", "main", "readerns_main.cpp"), filepath.Join(dir, "main.cpp"), same)
	writeBytes(t, filepath.Join(dir, "h"+binExt), rnsFile(t, f))
	args, want := []string{dir}, "h.cbin: ev=sword param=count 3\n"
	for _, c := range readerNSFiles {
		if err := os.WriteFile(filepath.Join(dir, c.name), []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, c.name)
		want += c.name + ": " + c.want + "\n"
	}
	for _, got := range buildAndRun(t, dir, append(sources, "main.cpp"), args...) {
		if got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	}
}

// rnsFile is rddata's h.cbin, written by binwire: ev names sword, whose shape count makes param's arm count (the encoder follows the ref through the package's entries, BINARY.md §4.11).
func rnsFile(t *testing.T, f *readerNS) []byte {
	t.Helper()
	b := newBV(t)
	item := f.lib.Types[1].(*ir.Record)
	sword, ok := b.of(ir.TypeRef{Kind: types.Record, Named: item}, `{"shape": "count"}`).(*value.Record)
	if !ok {
		t.Fatal("no sword")
	}
	p := *f.data
	p.Entry = func(r *value.Ref) *value.Record {
		if r.Key.S == "sword" {
			return sword
		}
		return nil
	}
	return b.file(&p, p.Values[0], `{"ev": "sword", "param": {"$arm": "count", "v": 3}}`)
}

// CODEGEN.md §2.7, §2.8, DECISIONS 457: the .gen.cpp of a types reader includes, in the group of its runtime and after it, the header of every imported package it names that its .gen.h does not include; its .gen.h does not. A data reader reads the arm by its tag (BINARY.md §4.11, B5), names no discriminant enum and includes the binary runtime alone.
func TestReaderIncludesTheLibrarysHeaderInItsSource(t *testing.T) {
	t.Parallel()
	header, source := generatedTexts(t, readerNSTypes())
	const group = "#include \"canon_runtime_json.h\"\n#include \"../lib/rdlib.gen.h\"\n\nnamespace"
	if !strings.Contains(source, group) || strings.Contains(header, "rdlib.gen.h") {
		head, _, _ := strings.Cut(source, "namespace")
		t.Errorf("types: the source should include the library right after the runtime and the header not:\n%s", head)
	}
	header, source = generatedTexts(t, readerNSData())
	if !strings.Contains(source, "#include \"canon_runtime_bin.h\"\n\nnamespace") || strings.Contains(header+source, "rdlib.gen.h") {
		head, _, _ := strings.Cut(source, "namespace")
		t.Errorf("data: the source should include the binary runtime alone:\n%s", head)
	}
}
