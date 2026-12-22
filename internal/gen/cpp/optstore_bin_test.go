package cppgen_test

import (
	"path/filepath"
	"testing"
)

// osDefaultsBinMain reads package o's binary data files from the directory argv[1] names through the data emit's readers and prints each failing check, then the count.
const osDefaultsBinMain = `#include "o/o.gen.h"
#include <cstdio>
#include <optional>
#include <string>

int main(int, char** argv) {
    int failures = 0;
    const auto check = [&](bool ok, const char* what) {
        if (!ok) {
            std::printf("FAIL %s\n", what);
            ++failures;
        }
    };
    const std::string dir = argv[1];
    std::string e;
    const auto items = os::o::Items::Load(dir + "/items.cbin", e);
    const os::o::Item* a = items ? items->Find("a") : nullptr;
    const os::o::Item* b = items ? items->Find("b") : nullptr;
    const os::o::Item* c = items ? items->Find("c") : nullptr;
    check(a != nullptr && b != nullptr && c != nullptr, "items read");
    if (a != nullptr && b != nullptr && c != nullptr) {
        check(a->GetX() == std::optional<int64_t>(5) && a->GetPrice() == std::optional<int32_t>(1), "a row's x takes its default, its price is 1");
        check(!b->GetX().has_value(), "x given none, its presence bit clear, is none");
        check(b->GetNote() == nullptr, "note given none, its presence bit clear, is none");
        check(a->GetNote() != nullptr && *a->GetNote() == "n", "a row's note takes its default");
        check(c->GetSpot() != nullptr && c->GetSpot()->GetTag() == nullptr, "a foreign record's tag given none is none");
        check(a->GetSpot() != nullptr && a->GetSpot()->GetTag() != nullptr && *a->GetSpot()->GetTag() == "t", "a foreign record's tag takes its default");
        check(!a->Later().has_value() && b->Later() == std::optional<int64_t>(7), "a stored result read none, then 7");
    }
    const auto holder = os::o::Holder::Load(dir + "/holder.cbin", e);
    check(holder != nullptr && holder->GetItem() != nullptr && !holder->GetItem()->GetX().has_value(), "x given none in a record value is none");
    const auto wnone = os::o::LoadWnone(dir + "/wnone.cbin", e);
    check(wnone != nullptr && wnone->GetWb() == nullptr && wnone->GetWk() == nullptr && wnone->GetWs() != nullptr, "W's defaults given none are none, the others present");
    const auto wdefault = os::o::LoadWdefault(dir + "/wdefault.cbin", e);
    check(wdefault != nullptr && wdefault->GetWb() != nullptr && wdefault->GetWb()->GetDx() == 5, "a W keeps the defaults it takes");
    std::printf("failures: %d\n", failures);
    return 0;
}
`

// CODEGEN.md §5.4 (zeros and defaults), §7.2, BINARY.md §4.5 (DECISIONS 623, ADR-0028 §6.4 adjudication R2; the binary reader's case of TestOptStoreDefaults): none for a defaulted optional stays none when read by a data emit's binary reader, its presence bit clear (b's x and note, c's spot's tag, the holder's item's x, wnone's wb and wk), and a value that takes its default holds it (a's x 5 and note "n", wdefault's wb), with every compiler. A reader that skipped an absent value, or set only the bit, fails the none checks.
func TestOptStoreDefaultsBinary(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	b := brBuild(t, osSrc, brData, func(_ string, s []byte) []byte { return s })
	dir, sources := stLayout(t, b.cpp, osDefaultsBinMain)
	for _, name := range []string{"items", "holder", "wnone", "wdefault"} {
		writeBytes(t, filepath.Join(dir, name+binExt), b.bins[name])
	}
	for _, out := range buildAndRun(t, dir, sources, dir) {
		if out != f32Failures {
			t.Errorf("driver output:\n%s", out)
		}
	}
}
