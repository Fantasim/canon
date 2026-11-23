package cppgen_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// rangeLine is a driver line for a call whose first error is a range check, its message not shown.
const rangeLine = "%s got=0 errors=1 code=%s\n\n"

// nomemberMain calls translated fns with enum values no member holds, under a handler that records the error and returns (DECISIONS 19).
const nomemberMain = `#include "control.gen.h"
#include <cstdio>
#include <string>
namespace {
int g_errors = 0;
std::string g_code, g_message;
void Record(std::string_view code, std::string_view message) {
    ++g_errors;
    g_code = code;
    g_message = message;
}
void Report(const char* what, long long got, bool show = true) {
    std::printf("%s got=%lld errors=%d code=%s\n%s\n", what, got, g_errors, g_code.c_str(), show ? g_message.c_str() : "");
    g_errors = 0;
    g_code.clear();
    g_message.clear();
}
}  // namespace
int main() {
    using namespace demo::control;
    const Tone bad = static_cast<Tone>(9);
    canon::SetEvalErrorHandler(&Record);
    Report("graded", Graded(bad, 4));
    Report("early", Early(bad, 3));
    Report("pair-outer", Pair(bad, Tone::soft, 1));
    Report("pair-inner", Pair(Tone::loud, bad, 1));
    Report("next", static_cast<long long>(Next(bad)));
    Report("nested", NestedExpr(bad, 0));
    Report("bonus", detail::Chest_bonus(static_cast<LootKind>(7), 1));
    Report("nest", Nest(bad, 2));
    Report("fall", Fall(Tone::soft, bad, 3));
    Report("stamps", Stamps(0), false);
    Report("after", AfterStore(0), false);
    return 0;
}
`

// CODEGEN.md §5.10 (DECISIONS 520, 19): a match without `_` signals E8304 on a non-member and carries on after the handler returns.
func TestMatchNoMemberSignalsE8304(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, generate(t, controlPackage()))
	if err := os.WriteFile(filepath.Join(dir, "main.cpp"), []byte(nomemberMain), 0o644); err != nil {
		t.Fatal(err)
	}
	report := func(what string, got, errs int, typ, fn string) string {
		code, message := ir.NoMemberFailure(typ, controlPkg+"."+fn)
		if errs == 0 {
			code, message = "", ""
		}
		return fmt.Sprintf("%s got=%d errors=%d code=%s\n%s\n", what, got, errs, code, message)
	}
	const tone, kindLoot = "demo.control.Tone", "Kind(demo.control.Loot)"
	want := strings.Join([]string{
		report("graded", 0, 1, tone, "graded"),
		report("early", -1, 3, tone, "early"),
		report("pair-outer", 0, 1, tone, "pair"),
		report("pair-inner", 0, 1, tone, "pair"),
		report("next", 0, 0, tone, "next"),
		report("nested", 3, 0, tone, "nestedExpr"),
		report("bonus", 1, 1, kindLoot, "Chest.bonus"),
		report("nest", 2002, 2, tone, "nest"),
		report("fall", 0, 3, tone, "fall"),
		fmt.Sprintf(rangeLine, "stamps", codeRange),
		fmt.Sprintf(rangeLine, "after", codeRange),
	}, "")
	for _, out := range buildAndRunModes(t, dir, []string{"control.gen.cpp", "main.cpp"}, optModes()) {
		if textOut(out) != want {
			t.Errorf("driver output:\n%s\nwant\n%s", out, want)
		}
	}
}
