package verify_test

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/testkit/golden"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
	"golang.org/x/tools/txtar"
)

// The budgets case's files: the budgets it checks at, one per line, and what each gave.
const (
	budgetsFile = "budgets"
	budgetsOut  = "budgets.txt"
	budgetsHead = "budget %d\n"
)

// DECISIONS 654, EVALUATION.md §12.1: around a reused visit's charge, E4401 and the findings are a walk of every place's.
func TestChargedReuseBudgets(t *testing.T) {
	golden.Run(t, "testdata/dependent/reuse_budgets_*.txtar", func(t *testing.T, c golden.Case) []byte {
		t.Helper()
		src := sourceOnly(c.Archive)
		var out bytes.Buffer
		for _, line := range strings.Fields(archiveText(c.Archive, budgetsFile)) {
			b, err := strconv.Atoi(line)
			if err != nil {
				t.Fatal(err)
			}
			f, _ := withBudget(t, src, b)
			fmt.Fprintf(&out, budgetsHead, b)
			out.Write(rendered(t, f))
		}
		return out.Bytes()
	}, golden.Expected(budgetsOut))
}

// sourceOnly is a without its budgets list and their golden.
func sourceOnly(a *txtar.Archive) *txtar.Archive {
	b := &txtar.Archive{Comment: a.Comment}
	for _, f := range a.Files {
		if f.Name != budgetsFile && f.Name != budgetsOut {
			b.Files = append(b.Files, f)
		}
	}
	return b
}

// The sharing case's chain: its depth, its head and the lets of each level.
const (
	chargedDepth = 5
	chargedHead  = "/// C.\npackage c\n\n/// K.\nenum K { one, two }\n\n/// It.\nrecord It {\n  /// K.\n  k: K\n}\n\n" +
		"/// Items.\nlet items: table It = { i1 { k: one }, i2 { k: two } }\n\n" +
		"/// P.\ntype P(e: It) = match e.k { one => Int(0..50), two => String }\n\n" +
		"local let m0: {e0 in items: P(e0)} = { i1: 1, i2: \"x\" }\n"
	chargedLevel = "{e%d in items: %s}"
	chargedLet   = "local let m%d: %s = { i1: m%d, i2: m%d }\n"
	chargedFull  = "\n/// Full.\nlet full: %s = m%d\n"
)

// chargedChain is package c: m0 converted by P at its leaf, m_i = {i1: m_{i-1}, i2: m_{i-1}} to
// the depth, full holding the top.
func chargedChain() string {
	var src strings.Builder
	src.WriteString(chargedHead)
	typ := "{e0 in items: P(e0)}"
	for i := 1; i <= chargedDepth; i++ {
		typ = fmt.Sprintf(chargedLevel, i, typ)
		fmt.Fprintf(&src, chargedLet, i, typ, i-1, i-1)
	}
	fmt.Fprintf(&src, chargedFull, typ, chargedDepth)
	return src.String()
}

// mapVals is the distinct values of the maps of level, in order.
func mapVals(t *testing.T, level []value.Value) []value.Value {
	t.Helper()
	var out []value.Value
	for _, v := range level {
		m, ok := v.(*value.Map)
		if !ok {
			t.Fatalf("%T, want a map", v)
		}
		for _, x := range m.Vals {
			if !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
	}
	return out
}

// DECISIONS 654, EVALUATION.md §5: a converted chain of dependent maps holds at most two values per level, not 2^level.
func TestChargedReuseKeepsSharing(t *testing.T) {
	level := []value.Value{verifiedFull(t, chargedChain())}
	for depth := range chargedDepth {
		level = mapVals(t, level)
		if len(level) > sharedConvPaths {
			t.Fatalf("level %d: %d values, want at most %d", depth+1, len(level), sharedConvPaths)
		}
	}
}

// ownersSrc is package c: two boxes, each with its own things, a level-1 pick and picks, sharing
// inner under m, whose type is closed; full holds both.
const ownersSrc = `/// C.
package c

/// Thing.
record Thing {
  /// N.
  n: Int
}

/// Kd.
enum Kd { one, two }

/// It.
record It {
  /// K.
  k: Kd
}

/// Items.
let items: table It = { i1 { k: one }, i2 { k: two } }

/// K.
type K(e: It) = match e.k { one => String, two => Int }

/// Box.
record Box {
  /// Things.
  things: table Thing
  /// Pick.
  pick: ref Thing
  /// M.
  m: {e in items: {f in items: K(f)}}
  /// Picks.
  picks: {e in items: ref Thing} = {}
}

local let inner: {f in items: K(f)} = { i1: "x", i2: 2 }

/// Two.
record Two {
  /// A.
  a: Box
  /// B.
  b: Box
}

/// Full.
let full: Two = {
  a: { things: { a { n: 1 }, b { n: 2 } }, pick: a, m: { i1: inner, i2: inner }, picks: { i1: a, i2: b } }
  b: { things: { a { n: 3 }, c { n: 4 } }, pick: c, m: { i1: inner, i2: inner }, picks: { i1: a, i2: c } }
}
`

// refsIn is every ref v holds, refs not followed, depth first.
func refsIn(v value.Value) []*value.Ref {
	switch x := v.(type) {
	case *value.Ref:
		return []*value.Ref{x}
	case *value.Record:
		return refsOf(x.Fields)
	case *value.List:
		return refsOf(x.Elems)
	case *value.Map:
		return append(refsOf(x.Keys), refsOf(x.Vals)...)
	case *value.Table:
		var out []*value.Ref
		for _, e := range x.Entries {
			out = append(out, refsIn(e)...)
		}
		return out
	}
	return nil
}

func refsOf(vs []value.Value) []*value.Ref {
	var out []*value.Ref
	for _, v := range vs {
		out = append(out, refsIn(v)...)
	}
	return out
}

// DECISIONS 654, EVALUATION.md §5: a visit reused across two owners leaves every ref the Owner a walk of every place gives.
func TestChargedReuseOwners(t *testing.T) {
	full, ok := verifiedFull(t, ownersSrc).(*value.Record)
	if !ok {
		t.Fatal("full is no record")
	}
	for i, f := range full.Fields {
		box, _ := f.(*value.Record)
		refs := refsIn(box)
		if len(refs) == 0 {
			t.Fatalf("box %d holds no ref", i)
		}
		for _, r := range refs {
			want := box
			if r.T.Base().(*types.RefType).Target.Kind != types.CollField {
				want = nil // a key into items, a top-level table
			}
			if r.Owner != want {
				t.Errorf("box %d: ref %v owned by %p, want %p", i, r, r.Owner, want)
			}
		}
	}
}
