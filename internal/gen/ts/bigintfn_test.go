package tsgen_test

import (
	"errors"
	"fmt"
	"testing"

	"golang.org/x/tools/txtar"

	tsgen "github.com/fantasim/canonlang/internal/gen/ts"
	"github.com/fantasim/canonlang/internal/ir"
)

// bigintFnSrc holds a stored method and a translated package fn, each annotated where its slot says.
const bigintFnSrc = `/// Bigint fns.
package a

/// A wallet.
record Wallet {
  /// Its balance.
  balance: Int

  /// Doubled.
  %s
  export fn twice(self) -> Int { return balance * 2 }
}

/// Adds one.
%s
export fn inc(x: Int) -> Int { return x + 1 }

test "w" {
  let w: Wallet = { balance: 1 }
  expect inc(w.balance) == 2
}

emit ts { out: "@features/a/a.ts" }
`

// DECISIONS 540 (D-TSBIGFN), 320: until its bigint form is written, a ts emit of a package holding an export fn with @ts(bigint), a package fn or a method, translated or stored, stops with an unsupported error and writes nothing; the same package without the annotation builds.
func TestBigintFnStops(t *testing.T) {
	const big = "@ts(bigint)"
	cases := []bigintCase{
		{"translated package fn", "", big, true},
		{"stored method", big, "", true},
		{"plain", "", "", false},
	}
	for _, c := range cases {
		src := fmt.Sprintf(bigintFnSrc, c.method, c.fn)
		w := buildWorld(t, []txtar.File{{Name: "a/a.canon", Data: []byte(src)}})
		if all, n := w.findings(t); n > 0 {
			t.Fatalf("%s: %v", c.name, all)
		}
		for _, p := range w.pkgs {
			for _, e := range p.Emits {
				checkStop(t, c, w, p, e)
			}
		}
	}
}

// bigintCase annotates the method, the package fn or neither; stops is the generator's expected refusal.
type bigintCase struct {
	name, method, fn string
	stops            bool
}

// checkStop generates e of p and requires the unsupported stop with no file when c stops, else no error.
func checkStop(t *testing.T, c bigintCase, w *world, p *ir.Package, e *ir.Emit) {
	t.Helper()
	files, err := tsgen.Generate(ir.CopyOf(w.proj, p, e), e)
	switch {
	case c.stops && (!errors.Is(err, tsgen.ErrUnsupported) || files != nil):
		t.Errorf("%s: %d files, error %v, want none and the unsupported stop", c.name, len(files), err)
	case !c.stops && err != nil:
		t.Errorf("%s: %v", c.name, err)
	}
}
