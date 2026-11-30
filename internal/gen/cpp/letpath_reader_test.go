package cppgen_test

import (
	"path/filepath"
	"strings"
	"testing"
)

const (
	// lprSrc is the let-path reader fixture: a baked package whose class holds let-path refs (a table field, a keyed list) beside plain ones, a data package holding that class, a table of it and the same refs in its own class, a types package holding the class, and a baked package holding a table of it.
	lprSrc  = "testdata/letpathreader/src"
	lprData = "json/rows.json"
	lprMain = `#include "app/app.gen.h"
#include "typ/typ.gen.h"
#include "bak/bak.gen.h"
#include <cstdio>
#include <fstream>
#include <sstream>
#include <string>
int main(int argc, char** argv) {
    if (argc != 2) return 2;
    std::ifstream in(argv[1]);
    std::stringstream ss;
    ss << in.rdbuf();
    const std::string good = ss.str();
    const char* cases[][3] = {
        {"valid", "", ""},
        {"p", "\"p\": \"p\"", "\"p\": \"zz\""},
        {"t", "\"t\": \"x\"", "\"t\": \"zz\""},
        {"k", "\"k\": \"c\"", "\"k\": \"zz\""},
        {"s", "\"s\": \"a\"", "\"s\": \"zz\""},
        {"c.p", "\"p\": \"q\"", "\"p\": \"zz\""},
        {"c.t", "\"t\": \"y\"", "\"t\": \"zz\""},
        {"c.k", "\"k\": \"d\"", "\"k\": \"zz\""},
        {"c.s", "\"s\": \"b\"", "\"s\": \"zz\""},
    };
    const std::string path = std::string(argv[0]) + ".rows.json";
    for (const auto& c : cases) {
        std::string data = good;
        if (*c[1]) {
            const auto at = data.find(c[1]);
            if (at == std::string::npos) return 3;
            data.replace(at, std::string(c[1]).size(), c[2]);
        }
        std::ofstream(path) << data;
        std::string err;
        if (lpr::app::Rows::Load(path, err)) {
            std::printf("%s ok\n", c[0]);
        } else {
            const std::string prefix = path + ": ";
            std::printf("%s %s\n", c[0], err.rfind(prefix, 0) == 0 ? err.substr(prefix.size()).c_str() : err.c_str());
        }
    }
    const std::string rows(argv[1]);
    std::string err;
    const auto cells = lpr::app::Cells::Load(rows.substr(0, rows.find_last_of('/') + 1) + "cells.json", err);
    if (!cells) return 4;
    const auto* row = cells->Find("c1");
    const auto* baked = lpr::bak::GetCells().Find("c1");
    if (row == nullptr || baked == nullptr) return 5;
    std::printf("cells %s %s %lld %s\n", row->GetTKey().c_str(), row->GetSKey().c_str(), static_cast<long long>(row->GetP().GetW()), row->GetKKey().c_str());
    std::printf("bak %s %s %lld %s\n", baked->GetTKey().c_str(), baked->GetSKey().c_str(), static_cast<long long>(baked->GetP().GetW()), baked->GetKKey().c_str());
    return 0;
}
`
	lprWant = "valid ok\n" +
		"p rows[0].p: unknown value zz\n" +
		"t ok\n" +
		"k ok\n" +
		"s ok\n" +
		"c.p rows[0].c.p: no entry zz\n" +
		"c.t ok\n" +
		"c.k rows[0].c.k: no entry zz\n" +
		"c.s ok\n" +
		"cells x a 5 c\n" +
		"bak y b 6 d\n"
)

// CODEGEN.md §5.8 (a ref through a let path is a key only wherever it is held: no loader resolves or checks it, in a class of its package or a reader of another package's class alike; the evaluator alone judges its key) and §2.8 Refs: a data and a types emit reading another package's class that holds let-path refs compile under -Werror with every compiler (the readers named `::lpr::lib::QId`, which lib never declares, and called `::lpr::lib::GetH().Find`, on a record); a JSON row loads with an unknown let-path key, own or in lib's class, while the plain-ref controls still refuse an unknown key with today's texts (`unknown value` in this package's class, `no entry` in lib's). Rows of lib's class, in a data table of app and a baked table of bak (written through lib's make hooks), keep the let-path refs key-only (their row plans named `::lpr::lib::QId` and a resolved member lib's hook never fills): both compile and read the keys back.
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
	dir, sources := stLayout(t, files, lprMain)
	for _, got := range buildAndRun(t, dir, sources, filepath.Join(dir, lprData)) {
		if got != lprWant {
			t.Errorf("loads:\n%s\nwant:\n%s", got, lprWant)
		}
	}
}
