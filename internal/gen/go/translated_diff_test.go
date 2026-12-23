package gogen_test

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/cxx"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

const (
	diffDriver  = "testdata/textdiff/main.go.txt"
	diffRandoms = 6000
	diffSeed    = 40
	diffMaxDec  = 20
	diffMaxWid  = 30
)

// diffCase is one template part: a kind (f, g, i, d), its value as its driver text, its spec, and the evaluator's text.
type diffCase struct {
	kind, val string
	spec      ir.FormatSpec
	want      string
}

// line is the driver's input for the case.
func (c diffCase) line() string {
	s := c.spec
	return fmt.Sprintf("%s %s %t %t %t %d %d %t %t", c.kind, c.val, s.Plus, s.Comma, s.Zero, s.Width, s.Decimals, s.Hex, s.Upper)
}

func floatCase(kind string, x float64, s ir.FormatSpec) diffCase {
	v := &value.Float{V: x, T: types.FloatType}
	if kind == "g" {
		v.T = types.Float32Type
	}
	return diffCase{kind: kind, val: strconv.FormatUint(math.Float64bits(x), 16), spec: s, want: evalText(v, &s)}
}

func intCase(kind string, n int64, s ir.FormatSpec) diffCase {
	want := types.DurationText(n)
	if kind == "i" {
		want = evalText(num(n), &s)
	}
	return diffCase{kind: kind, val: strconv.FormatInt(n, 10), spec: s, want: want}
}

// randSpec is a spec of STDLIB.md §9.5: every flag, a width up to diffMaxWid and decimals up to diffMaxDec (-1: none).
func randSpec(r *rand.Rand, hex bool) ir.FormatSpec {
	s := ir.FormatSpec{Plus: r.IntN(2) == 0, Comma: r.IntN(2) == 0, Decimals: r.IntN(diffMaxDec+2) - 1}
	if r.IntN(2) == 0 {
		s.Width = r.IntN(diffMaxWid)
		s.Zero = r.IntN(2) == 0
	}
	if hex && r.IntN(3) == 0 {
		s.Hex, s.Upper = true, r.IntN(2) == 0
	}
	return s
}

// finiteBits is a random finite float64 (or, narrow, one that is a float32) from r.
func finiteBits(r *rand.Rand, narrow bool) float64 {
	for {
		var x float64
		switch r.IntN(4) {
		case 0:
			x = math.Float64frombits(r.Uint64())
		case 1:
			x = float64(r.IntN(2000000)-1000000) / float64(int64(1)<<r.IntN(30))
		case 2:
			x = float64(r.IntN(100000)-50000) / 1000
		default:
			x = float64(r.Int64N(1<<53)) * math.Pow(2, float64(r.IntN(120)-60))
		}
		if narrow {
			x = float64(float32(x))
		}
		if !math.IsNaN(x) && !math.IsInf(x, 0) {
			return x
		}
	}
}

// diffCorpus is the edge values under every spec of the fixture, then random values under random specs.
func diffCorpus() []diffCase {
	var cs []diffCase
	for _, s := range floatSpecs {
		sp := ir.FormatSpec{Decimals: ir.NoDecimals}
		if s != nil {
			sp = *s
		}
		for _, x := range floatEdges {
			cs = append(cs, floatCase("f", x, sp))
		}
		for _, x := range f32Edges {
			cs = append(cs, floatCase("g", float64(float32(x)), sp))
		}
	}
	for _, n := range []int64{math.MinInt64, math.MaxInt64, math.MinInt64 + 1} {
		cs = append(cs, intCase("d", n, ir.FormatSpec{Decimals: ir.NoDecimals}), intCase("i", n, ir.FormatSpec{Decimals: ir.NoDecimals, Hex: true, Upper: true}))
	}
	for n := range diffMaxDec + 1 { // exact ties: odd multiples of 2^-(n+1)
		for _, k := range []float64{1, 3, -1, -7, 1001} {
			cs = append(cs, floatCase("f", math.Ldexp(k, -(n+1)), ir.FormatSpec{Decimals: n}))
		}
	}
	r := rand.New(rand.NewPCG(diffSeed, diffSeed))
	for range diffRandoms {
		cs = append(cs, floatCase("f", finiteBits(r, false), randSpec(r, false)), floatCase("g", finiteBits(r, true), randSpec(r, false)))
		cs = append(cs, intCase("i", int64(r.Uint64()>>uint(r.IntN(64)))*int64(1-2*r.IntN(2)), randSpec(r, true)))
		cs = append(cs, intCase("d", int64(r.Uint64()>>uint(r.IntN(64)))*int64(1-2*r.IntN(2)), ir.FormatSpec{Decimals: ir.NoDecimals}))
	}
	return cs
}

// CONFORMANCE.md §3 (template), STDLIB.md §9.2, §9.3, §9.5, ADR-0027 §10.1: the rt text helpers write the evaluator's bytes for edge and random values under every spec. The driver widens a float itself: the generator's own dispatch and widening (a Float32 typed or literal part, a Float32 behind `??`) run in generated code, in the calc conformance (showFloat32, lit32, orTenth).
func TestRTTextDifferential(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles the runtime")
	}
	driver, err := os.ReadFile(diffDriver)
	if err != nil {
		t.Fatal(err)
	}
	rtText, err := os.ReadFile(runtimeText)
	if err != nil {
		t.Fatal(err)
	}
	dir := writeTree(t, map[string][]byte{
		"go.mod":   []byte("module example.com/textdiff\n\ngo " + goVersion(t) + "\n"),
		"main.go":  driver,
		"rt/rt.go": rtText,
	})
	cs := diffCorpus()
	lines := make([]string, len(cs))
	for i, c := range cs {
		lines[i] = c.line()
	}
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOFLAGS=-mod=mod -trimpath", "GOPROXY=off", "GOWORK=off")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	out, err := cxx.Combined(cmd)
	if err != nil {
		t.Fatalf("go run: %v\n%s", err, out)
	}
	got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(got) != len(cs) {
		t.Fatalf("%d lines for %d cases:\n%.2000s", len(got), len(cs), out)
	}
	t.Logf("%d cases", len(cs))
	bad := 0
	for i, c := range cs {
		if got[i] != c.want && bad < 20 {
			bad++
			t.Errorf("%s: rt %q, evaluator %q", lines[i], got[i], c.want)
		}
	}
}
