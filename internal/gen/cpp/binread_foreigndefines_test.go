package cppgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// foreignDefines is fd.own, baked, whose record Hit refs its load.defines table monsters, and fd.rd, in data mode, whose value hit is a Hit: fd.rd's reader of Hit looks each key up in a table no class of fd.rd refs (ir.EmitDefines, not ir.OwnDefines; CODEGEN.md §5.8).
func foreignDefines() (owner, reader *ir.Package) {
	ownerEmit := &ir.Emit{Target: ir.TargetCpp, Out: "out/", Dir: "fd/own/out", Mode: ir.ModeBaked, Namespace: "fd::own"}
	mon := ir.TypeRef{Kind: types.Ref, Key: &tString, Ref: &ir.RefTarget{Coll: types.CollDefines, Pkg: "fd.own", Value: "monsters", Local: true}}
	hit := &ir.Record{Pkg: "fd.own", Name: "Hit", Fields: []*ir.Field{field("monster", "monster", "", mon)}}
	table := &ir.DefineTable{Pkg: "fd.own", Value: "monsters", Names: []string{"MI_A", "MI_B"}, Values: []int64{7, 9}}
	owner = &ir.Package{Name: "fd.own", Dir: "fd/own", Types: []ir.Type{hit}, Emits: []*ir.Emit{ownerEmit}, Defines: []*ir.DefineTable{table}}
	reader = &ir.Package{
		Name: "fd.rd", Dir: "fd/rd", Defines: []*ir.DefineTable{table},
		Values:  []*ir.Value{{Name: "hit", Schema: "fd.own.Hit@00000001", Type: ir.TypeRef{Kind: types.Record, Named: hit}}},
		Emits:   []*ir.Emit{{Target: ir.TargetCpp, Out: "out/", Dir: "fd/rd/out", Mode: ir.ModeData, Namespace: "fd::rd"}},
		Imports: []*ir.PackageRef{{Name: "fd.own", Dir: "fd/own", Emits: []*ir.Emit{ownerEmit}}},
	}
	return owner, reader
}

// foreignDefinesDriver loads each argument as fd.rd's hit and prints its define's value, or the reader's error.
const foreignDefinesDriver = `#include "fd/rd/out/rd.gen.h"
#include <cstdio>
#include <string>
int main(int argc, char** argv) {
    for (int i = 1; i < argc; ++i) {
        std::string error;
        auto hit = fd::rd::LoadHit(argv[i], error);
        if (hit == nullptr) {
            std::printf("error %s\n", error.c_str());
        } else {
            std::printf("%s=%lld\n", hit->GetMonsterKey().c_str(), static_cast<long long>(hit->GetMonsterValue()));
        }
    }
    return 0;
}
`

// CODEGEN.md §5.8, §5.9, BINARY.md §6.3: a data reader of another package's class whose field refs that package's define table writes the table (ir.EmitDefines) and looks each key up as it reads it: a known key gives its value, an unknown one `unknownValue`, binwire.Verdict's text with the table held.
func TestBinReadForeignDefines(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var sources []string
	owner, reader := foreignDefines()
	for _, p := range []*ir.Package{owner, reader} {
		e := cppEmit(p)
		out := filepath.Join(dir, filepath.FromSlash(e.Dir))
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFiles(t, out, generate(t, p))
		segs := strings.Split(p.Name, ".")
		sources = append(sources, e.Dir+"/"+segs[len(segs)-1]+".gen.cpp")
	}
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(foreignDefinesDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	v := reader.Values[0]
	good, bad := filepath.Join(dir, "good"+binExt), filepath.Join(dir, "bad"+binExt)
	writeBytes(t, good, bvFile(t, reader, v, `{"monster": "MI_B"}`))
	badFile := bvFile(t, reader, v, `{"monster": "MI_Z"}`)
	writeBytes(t, bad, badFile)
	held := binwire.Held{"fd.own.monsters": {"MI_A": true, "MI_B": true}}
	want := "MI_B=9\nerror " + bvVerdict(t, reader, v, badFile, binwire.Reader{Label: bad, Held: held}) + "\n"
	for _, out := range buildAndRun(t, dir, append(sources, "main.cpp"), good, bad) {
		if out != want {
			t.Errorf("got:\n%s\nwant:\n%s", out, want)
		}
	}
}

// foreignDefinesTypes is foreignDefines with fd.rd in types mode, its record Book holding a Hit and no value: fd.rd's types reader of Hit looks each key up in fd.own's table too (ruling 5 of CPP-BINREAD round 3).
func foreignDefinesTypes() (owner, reader *ir.Package) {
	owner, reader = foreignDefines()
	hit := ir.TypeRef{Kind: types.Record, Named: owner.Types[0]}
	reader.Values = nil
	reader.Types = []ir.Type{&ir.Record{Pkg: "fd.rd", Name: "Book", Fields: []*ir.Field{field("hit", "hit", "", hit)}}}
	reader.Emits[0].Mode = ir.ModeTypes
	return owner, reader
}

// foreignDefinesTypesDriver parses each argument, a Book's JSON text, with fd.rd's types decoder and prints its hit's define value, or the decoder's error.
const foreignDefinesTypesDriver = `#include "fd/rd/out/rd.gen.h"
#include <cstdio>
#include <string>
int main(int argc, char** argv) {
    for (int i = 1; i < argc; ++i) {
        std::string error;
        const auto book = fd::rd::Book::Parse(argv[i], error);
        if (!book) {
            std::printf("error %s\n", error.c_str());
        } else {
            std::printf("%s=%lld\n", book->GetHit().GetMonsterKey().c_str(), static_cast<long long>(book->GetHit().GetMonsterValue()));
        }
    }
    return 0;
}
`

// CODEGEN.md §5.8, §5.13, §2.8: a types-mode reader of another package's class whose field refs that package's define table writes the table (ir.EmitDefines, as a data emit does) and looks each key up: a known key gives its value, an unknown one the decoder's define text at its path.
func TestTypesForeignDefines(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	dir := t.TempDir()
	var sources []string
	owner, reader := foreignDefinesTypes()
	for _, p := range []*ir.Package{owner, reader} {
		e := cppEmit(p)
		out := filepath.Join(dir, filepath.FromSlash(e.Dir))
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFiles(t, out, generate(t, p))
		segs := strings.Split(p.Name, ".")
		sources = append(sources, e.Dir+"/"+segs[len(segs)-1]+".gen.cpp")
	}
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(foreignDefinesTypesDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "MI_B=9\nerror Book: $.hit.monster: define MI_Z is not in this program's Monsters table\n"
	for _, out := range buildAndRun(t, dir, append(sources, "main.cpp"), `{"hit": {"monster": "MI_B"}}`, `{"hit": {"monster": "MI_Z"}}`) {
		if out != want {
			t.Errorf("got:\n%s\nwant:\n%s", out, want)
		}
	}
}
