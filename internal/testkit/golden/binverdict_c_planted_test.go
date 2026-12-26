package golden

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// The plants of TestBinaryCReaderPlanted: each a wrong C reader or driver that the comparison of TestBinaryVerdicts must catch.
var cReaderPlants = []struct {
	what  string
	plant cPlant
	// traps marks a plant whose driver stops on a file; any other must give a verdict for each.
	traps bool
}{
	{"a check left out", cPlant{"canon_c_bin.c", "!whole || !canon_bin_utf8(c->p, (uint32_t)n)", "!whole"}, false},
	{"an offset off by one", cPlant{"binary.gen.c", "features_binary_d_refuse_number(c->err, at55, 10u,", "features_binary_d_refuse_number(c->err, at55 + 1u, 10u,"}, false},
	{"a held set missing a table", cPlant{"binary.gen.c", "return features_binary_ids_BadgeId_FromCode((uint16_t)code, &id);", "return features_binary_ids_BadgeId_FromCode((uint16_t)code, &id) || code >= 0;"}, true},
	{"a dump that skips a field", cPlant{"binary_driver.c", "put_i((long long)(w->small));", ";"}, false},
}

// trappedText is what a C driver that the reader trapped writes (internal/gen/c's driver).
const trappedText = "the reader trapped"

// caughtByStopping reports err the reader's trap, which catches a plant marked as trapping.
func caughtByStopping(traps bool, err error) bool {
	return traps && errors.Is(err, bindiff.ErrDriver) && strings.Contains(err.Error(), trappedText)
}

// ADR-0028 §9.6: a driver that stops catches only a plant marked as trapping; any other stop is the plant's failure.
func TestCaughtByStopping(t *testing.T) {
	stop := fmt.Errorf("a file: %w: %s", bindiff.ErrDriver, trappedText)
	exit := fmt.Errorf("a file: %w: exit status 1", bindiff.ErrDriver)
	for _, c := range []struct {
		traps, want bool
		err         error
	}{{true, true, stop}, {false, false, stop}, {true, false, nil}, {true, false, errors.New(trappedText)}, {true, false, exit}} {
		if got := caughtByStopping(c.traps, c.err); got != c.want {
			t.Errorf("traps %v, %v: %v", c.traps, c.err, got)
		}
	}
}

// cStalePlant is a C reader that takes a row's arm from a table baked into it, the specs of v1, and refuses a file whose tag says otherwise (ADR-0028 §9.3's Gap 3).
var cStalePlant = cPlant{"staledep.gen.c",
	"canon_bin_read_str(c, &x1)) return false;\n    }\n    {\n        uint32_t x2;\n        if (!canon_bin_read_ordinal(c, 2u, CANON_BIN_ARM, features_binary_staledep_d_text(31u), &x2)) return false;\n",
	"canon_bin_read_str(c, &x1)) return false;\n        uint32_t x2;\n        if (!canon_bin_read_ordinal(c, 2u, CANON_BIN_ARM, features_binary_staledep_d_text(31u), &x2)) return false;\n        if (x2 != (uint32_t)(x1.ptr[0] != 'x')) return canon_bin_fail(c->err, CANON_BIN_ARM_MISMATCH, 0u, NULL, NULL, 0u);\n"}

// DECISIONS 741, 718: on a host testkit/cc does not serve, the C drivers alone are left out: the other readers are built, listed and judged as on Linux. It fails when a build for darwin holds a C driver or asks for one.
func TestBinaryCHostLeftOut(t *testing.T) {
	t.Parallel()
	b := acceptance(t)
	for _, c := range []struct {
		goos string
		c    bool
	}{{"darwin", false}, {"windows", false}, {cHost, true}} {
		on := *b
		on.goos = c.goos
		want := slices.Clone(readerTargets)
		if !c.c {
			want = slices.DeleteFunc(want, func(target ir.Target) bool { return target == ir.TargetC })
		}
		if got := on.targets(); !slices.Equal(got, want) {
			t.Errorf("%s: targets %v, want %v", c.goos, got, want)
		}
		if !c.c && len(on.cExes(t)) != 0 {
			t.Errorf("%s: C drivers built", c.goos)
		}
	}
}

// ADR-0028 §9.6, ADR-0031 §5.2: each wrong C reader or driver is caught by TestBinaryVerdicts' comparison over the acceptance package's files; the stale one, which reads v1's files as binwire does, by TestBinaryStaleReader's alone.
func TestBinaryCReaderPlanted(t *testing.T) {
	t.Parallel()
	if !readsC(runtime.GOOS) {
		t.Skipf(cLeftOut, runtime.GOOS)
	}
	v1 := acceptance(t)
	recs := v1.recordsOf(t)
	for _, c := range cReaderPlants {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			x := v1.cPlanted(t, acceptancePkgs, c.plant)
			files := v1.corpus(t, x, recs)
			bad, _, err := x.differences(t, files)
			if caughtByStopping(c.traps, err) {
				t.Logf("the driver stops on a file of %d: %v", len(files), err)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(bad) == 0 {
				t.Errorf("no file of %d differs with %s", len(files), c.what)
			}
			t.Logf("%d of %d files differ", len(bad), len(files))
		})
	}
	t.Run("a stale reader that refuses", func(t *testing.T) {
		t.Parallel()
		v2 := staleBuilt(t)
		x := v1.cPlanted(t, staledepPkg, cStalePlant)
		var good []driven
		for _, v := range x.values(t) {
			bv, _ := v1.valueOf(x.p.Name, v.Name)
			good = append(good, judged(t, x, bv, v.Name, bv.file))
		}
		x.check(t, good)
		bad := x.staleDifferences(t, v1, v2)
		if len(bad) == 0 {
			t.Error("v2's files are read as binwire reads them")
		}
		t.Logf("%d values differ", len(bad))
	})
}
