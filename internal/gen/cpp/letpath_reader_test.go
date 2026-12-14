package cppgen_test

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/diag"

	"github.com/fantasim/canonlang/internal/testkit/bindiff"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	// lprSrc is the let-path reader fixture: a baked package whose class holds let-path refs (a table field, a keyed list) beside plain ones, a data package holding that class, a table of it and the same refs in its own class, a types package holding the class, and a baked package holding a table of it.
	lprSrc  = "testdata/letpathreader/src"
	lprMain = `#include "app/app.gen.h"
#include "typ/typ.gen.h"
#include "bak/bak.gen.h"
#include <cstdio>
#include <string>
int main(int argc, char** argv) {
    if (argc < 3) return 2;
    const std::string dir(argv[1]);
    for (int i = 2; i < argc; ++i) {
        std::string err;
        if (lpr::app::Rows::Load(dir + "/" + argv[i] + ".cbin", err)) {
            std::printf("%s ok\n", argv[i]);
        } else {
            std::printf("%s %s\n", argv[i], err.c_str());
        }
    }
    std::string err;
    const auto cells = lpr::app::Cells::Load(dir + "/json/cells.cbin", err);
    if (!cells) return 4;
    const auto* row = cells->Find("c1");
    const auto* baked = lpr::bak::GetCells().Find("c1");
    if (row == nullptr || baked == nullptr) return 5;
    std::printf("cells %s %s %lld %s\n", row->GetTKey().c_str(), row->GetSKey().c_str(), static_cast<long long>(row->GetP().GetW()), row->GetKKey().c_str());
    std::printf("bak %s %s %lld %s\n", baked->GetTKey().c_str(), baked->GetSKey().c_str(), static_cast<long long>(baked->GetP().GetW()), baked->GetKKey().c_str());
    return 0;
}
`
	lprTail = "cells x a 5 c\n" + "bak y b 6 d\n"
)

// lprOwnerKeyed is the case rekeying lib's class's ref into lib's keyed list, which the reader of lib's class refuses `noEntry` as it reads it, at lprOwnerSite; lprZZ is the key zz as a file writes it (BINARY.md §4.4).
var (
	lprOwnerKeyed, lprOwnerSite = "c.k", "lib.Cell.k"
	lprZZ                       = []byte("\x02zz")
)

// lprCases are the paths, in row r of app's rows, whose ref key a case makes "zz"; "valid" changes none.
var lprCases = []string{"valid", "p", "t", "k", "s", "c.p", "c.t", "c.k", "c.s"}

// bvRekey is v, a table, with the ref at path in its first entry holding key: the records on the way copied, nothing else shared but what is unchanged.
func bvRekey(t *testing.T, v value.Value, path []string, key string) value.Value {
	t.Helper()
	tbl, ok := v.(*value.Table)
	if !ok || len(tbl.Entries) == 0 {
		t.Fatal("no table to rekey")
	}
	cp := *tbl
	cp.Entries = slices.Clone(tbl.Entries)
	r, ok := bvRekeyIn(cp.Entries[0], path, key).(*value.Record)
	if !ok {
		t.Fatal("no record to rekey")
	}
	cp.Entries[0] = r
	return &cp
}

// bvRekeyIn is record or ref v with the ref at path holding key.
func bvRekeyIn(v value.Value, path []string, key string) value.Value {
	if len(path) == 0 {
		r, ok := v.(*value.Ref)
		if !ok {
			return v
		}
		cp := *r
		cp.Key = value.Key{S: key}
		return &cp
	}
	r, ok := v.(*value.Record)
	if !ok {
		return v
	}
	rt, _ := r.T.Base().(*types.RecordType)
	if rt == nil {
		return v
	}
	cp := *r
	cp.Fields = slices.Clone(r.Fields)
	for i, f := range rt.Fields {
		if f.Name == path[0] {
			cp.Fields[i] = bvRekeyIn(r.Fields[i], path[1:], key)
		}
	}
	return &cp
}

// CODEGEN.md §5.8 (a ref through a let path is a key only wherever it is held: no reader resolves or checks it, in a class of its package or a reader of another package's class alike; the evaluator alone judges its key) and §2.8 Refs: a data and a types emit reading another package's class that holds let-path refs compile under -Werror with every compiler (the readers named `::lpr::lib::QId`, which lib never declares, and called `::lpr::lib::GetH().Find`, on a record); a binary row (binwire's, BINARY.md §6.3) reads with an unknown let-path key, own or in lib's class, while an unknown key into lib's keyed list in lib's class, which lib's hook resolves, is refused `noEntry` as it is read (CODEGEN.md §5.9, beyond binwire.Verdict, which holds no keyed list), and a plain ref into lib's baked table, own or in lib's class, refuses an unknown key `unknownValue`, binwire.Verdict's text with the reader's held set. Rows of lib's class, in a data table of app and a baked table of bak (written through lib's make hooks), keep the let-path refs key-only (their row plans named `::lpr::lib::QId` and a resolved member lib's hook never fills): both compile and read the keys back.
func TestLetPathReaderKeyOnly(t *testing.T) {
	t.Parallel()
	files, err := buildFixture(lprSrc, lkBaked)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"app/app.gen.h", "app/app.gen.cpp", "typ/typ.gen.h", "typ/typ.gen.cpp", "bak/bak.gen.h", "bak/bak.gen.cpp"} {
		if src := string(files[p]); strings.Contains(src, "QId") || strings.Contains(src, "GetH()") {
			t.Errorf("%s reads a let-path ref through an id enum or lib's holder", p)
		}
	}
	b := brBuild(t, lprSrc, lkBaked, func(_ string, s []byte) []byte { return s })
	app, rows := b.value(t, "app", "rows")
	held := bindiff.HeldOf(b.pkgs, app, cppEmit(app))
	dir, sources := stLayout(t, files, lprMain)
	var want strings.Builder
	args := []string{dir}
	for _, c := range lprCases {
		v := *rows
		if c != "valid" {
			v.V = bvRekey(t, rows.V, strings.Split(c, "."), "zz")
		}
		path := filepath.Join(dir, c+binExt)
		file := bvEncode(t, app, &v)
		writeBytes(t, path, file)
		args = append(args, c)
		got := "ok"
		if r := bvVerdict(t, app, &v, file, binwire.Reader{Label: path, Held: held}); r != "" {
			got = r
		}
		if c == lprOwnerKeyed { // beyond binwire.Verdict, which holds no keyed list (CODEGEN.md §5.9)
			got = diag.E8154.TextNoEntry(path, int64(bytes.Index(file, lprZZ)), lprOwnerSite, "zz")
		}
		want.WriteString(c + " " + got + "\n")
	}
	want.WriteString(lprTail)
	for _, got := range buildAndRun(t, dir, sources, args...) {
		if got != want.String() {
			t.Errorf("loads:\n%s\nwant:\n%s", got, want.String())
		}
	}
}
