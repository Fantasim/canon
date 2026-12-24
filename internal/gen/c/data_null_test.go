package cgen_test

import (
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// CODEGEN.md §8a.12 CBR-01, CBR-14, DECISIONS 786: Open, ScratchSize and the snapshot's two functions trap on a NULL file with a length, 1 byte, 39, a file's own or one past 2^30, whichever file of a snapshot it is, and before the fault of a file before it is met; one of no byte is refused `notData`, its value named.
func TestCBinNullFile(t *testing.T) {
	t.Parallel()
	b := snapsProject(t)
	good, pl := b.opening(t, snapsName), ir.PlanCNames(b.pkg(t, snapsName), cEmit(b.pkg(t, snapsName)))
	var files, sizes, null strings.Builder
	for i, v := range good.values {
		fmt.Fprintf(&files, "static const uint8_t good_%d[] = {%s};\n", i, strings.Trim(strings.ReplaceAll(fmt.Sprint(good.files[i]), " ", ", "), "[]"))
		fmt.Fprintf(&sizes, "sizeof good_%d, ", i)
		fmt.Fprintf(&null, "    case %d: in.%s = NULL; in.%s = len; break;\n", i, pl.SnapshotMember(v), pl.SnapshotLen(v))
	}
	made := maps.Clone(b.c)
	made["trap.h"] = []byte("void data_trap(void) __attribute__((noreturn));\n")
	made["main.c"] = []byte(driver(t, "data_null.c", files.String(), len(good.files), sizes.String(), given(t, good.p, "good_%d", "sizeof good_%d"), null.String(), fmt.Sprint(len(b.bins["solo.rests"]))))
	sources := []string{"main.c", "snaps/snaps.gen.c", "solo/solo.gen.c", "snaps/" + binRuntime + "c", "realm/realm.gen.c"}
	prog := cProgram{t.TempDir(), slices.Concat(sanitized, []string{"-include", "trap.h", "-DCANON_C_TRAP()=data_trap()"}), made, sources}.linked(t)
	out, err := exec.Command(prog).CombinedOutput()
	opens := 2*len(good.files) + 2*(len(good.files)-1) + 3 // of a snapshot's files, of the later ones past a fault, and of a value by itself
	if want := fmt.Sprintf("%d trapped, %d refused\n", 4*opens, opens); err != nil || string(out) != want {
		t.Errorf("%v\n%s\nwant %s", err, out, want)
	}
}
