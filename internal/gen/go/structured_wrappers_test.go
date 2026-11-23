package gogen_test

import (
	"go/format"
	"strings"
)

// wrapperTests drives the public functions and methods of the structured fixture on records built through their make hooks: the pure functions are what the conformance file runs, the wrappers read the structured parameters through getters and are what this file runs (CODEGEN.md §5.10; DECISIONS 524-527).
const wrapperTests = `package a

import (
	"math"
	"testing"

	"MOD/go/a/rt"
	"MOD/go/b"
	brt "MOD/go/b/rt"
)

func caught(f func()) (code string) {
	defer func() {
		if r := recover(); r != nil {
			code = r.(*rt.EvalError).Code
		}
	}()
	f()
	return ""
}

func fixtures() (i, j Item, box, dot Shape) {
	s, t := Make_Stats(1, 1.5), Make_Stats(7, 0.5)
	return Make_Item(&s, &t, 3, rt.MakeList([]int8{1, 2}), 6), Make_Item(&t, nil, 4, rt.List[int8]{}, 8), Make_Shape_Box(3), Make_Shape_Dot()
}

func TestWrapperReads(t *testing.T) {
	i, j, box, dot := fixtures()
	spot := b.Make_Spot(2, "", false)
	pack := b.Make_Pack(brt.MakeList([]int8{4, 5}))
	s := Make_Stats(1, 1.5)
	h := Make_Holder(2)
	for name, got := range map[string][2]int64{
		"power i":        {Power(&i, 1), 16},
		"power j":        {Power(&j, 1), 23},
		"far":            {Far(&spot, &i, 1), 6},
		"packed":         {Packed(&pack, 1), 7},
		"side box":       {Side(&box, 1), 4},
		"side dot":       {Side(&dot, 1), 1},
		"shaped box":     {Shaped(&box, 1), 3},
		"shaped dot":     {Shaped(&dot, 1), 1},
		"present some":   {Present(&s, 1), 2},
		"present none":   {Present(nil, 1), 1},
		"sizes":          {Sizes(rt.MakeList([]int64{1, 2}), &i, 1), 7},
		"sizes from end": {Sizes(rt.MakeList([]int64{5}), &j, 0), 6},
		"summed":         {Summed(&i, 1), 4},
		"holder sum":     {h.Sum(&i, 1), 6},
		"up to":          {UpTo(rt.MakeList([]int64{1, 2, 3}), 1), 7},
		"passed":         {Passed(rt.MakeList([]int64{4}), 1), 5},
	} {
		if got[0] != got[1] {
			t.Errorf("%s = %d, want %d", name, got[0], got[1])
		}
	}
}

func TestWrapperResults(t *testing.T) {
	i, j, _, _ := fixtures()
	built := Built(3, 1.5)
	if built.Label() != "x" || built.Stats().Atk() != 3 || built.Stats().Speed() != 3 || built.Bonus() != nil {
		t.Errorf("built = %+v", built)
	}
	if _, ok := built.Level(); ok {
		t.Error("built has a level")
	}
	picked := Picked(&i, 1)
	if l, ok := picked.Level(); l != 1 || !ok || picked.Stats().Atk() != 1 || picked.Bonus() != nil {
		t.Errorf("picked 1 = %+v", picked)
	}
	if p := Picked(&i, 0); p.Bonus() == nil || p.Bonus().Atk() != 7 || p.Stats().Atk() != 0 {
		t.Errorf("picked 0 = %+v", p)
	}
	if m := Maybe(&i, 0); m == nil || m.Atk() != 7 {
		t.Errorf("maybe 0 = %v", m)
	}
	if m := Maybe(&i, 1); m == nil || m.Atk() != 1 || m.Speed() != 0.5 {
		t.Errorf("maybe 1 = %v", m)
	}
	if Maybe(&i, 2) != nil || Maybe(&j, 0) != nil {
		t.Error("maybe returns a record where none is expected")
	}
	if s := Spot(3); s.X() != 3 {
		t.Errorf("spot = %+v", s)
	}
	if v := i.Shown(2); v.Bonus() == nil || v.Bonus().Atk() != 7 || v.Stats().Atk() != 1 {
		t.Errorf("shown = %+v", v)
	}
	if v := j.Shown(2); v.Bonus() != nil || v.Stats().Atk() != 7 {
		t.Errorf("shown j = %+v", v)
	}
}

func TestWrapperPresence(t *testing.T) {
	core, s := Make_Core(3), Make_Stats(1, 1.5)
	mid, noCore := Make_Mid(&core), Make_Mid(nil)
	o, q, w := Make_Out(&mid), Make_Out(nil), Make_Out(&noCore)
	withExtra, without, empty := Make_Crate_Box(&s), Make_Crate_Box(nil), Make_Crate_Empty()
	box, dot := Make_Shape_Box(8), Make_Shape_Dot()
	r1, r2 := MakeCase_Reward_Item(&s, &box), MakeCase_Reward_Item(nil, &dot)
	for name, got := range map[string][2]int64{
		"has":                {Has(&o, 9), 1},
		"has, no mid":        {Has(&q, 9), 9},
		"has, no core":       {Has(&w, 9), 9},
		"method":             {o.HasCore(9), 1},
		"method, no mid":     {q.HasCore(9), 9},
		"method, no core":    {w.HasCore(9), 9},
		"boxed":              {Boxed(&withExtra, 5), 6},
		"boxed, no extra":    {Boxed(&without, 5), 5},
		"boxed, other case":  {Boxed(&empty, 5), 5},
		"case method":        {r1.HasBonus(9), 1},
		"case method, none":  {r2.HasBonus(9), 9},
		"case variant field": {r1.SideOr(9), 8},
		"case variant, dot":  {r2.SideOr(9), 9},
		"call presence":      {Unsigned(0), 0},
		"call presence, set": {Unsigned(3), 1},
		"match presence":     {ToneKind(0), 1},
		"match presence, set": {ToneKind(1), 2},
	} {
		if got[0] != got[1] {
			t.Errorf("%s = %d, want %d", name, got[0], got[1])
		}
	}
	if CoreOf(&q) != nil || CoreOf(&w) != nil || CoreOf(&o) == nil || CoreOf(&o).X() != 3 {
		t.Error("a copy through an optional step")
	}
	if ToneSet(0) || !ToneSet(1) {
		t.Error("a presence returned")
	}
}

func TestWrapperOptionals(t *testing.T) {
	bag := Make_Bag(1, true, 0, false, rt.MakeList([]int8{5, 6}))
	none := Make_Bag(0, false, 0.25, true, rt.List[int8]{})
	if bag.BonusOr(2) != 1 || none.BonusOr(2) != 2 || bag.RatioOr(2) != 2 || none.RatioOr(2) != 0.25 {
		t.Error("an optional read of self")
	}
	if bag.CountAt(1) != 6 || bag.CountAt(-1) != 6 || bag.CountAt(-2) != 5 {
		t.Error("a list read of self")
	}
	if v, ok := bag.Small(5); v != 5 || !ok {
		t.Errorf("small 5 = %d %v", v, ok)
	}
	if _, ok := bag.Small(0); ok {
		t.Error("small 0 is present")
	}
	if v, ok := Pick(5, true, 0); v != 5 || !ok {
		t.Errorf("pick 5 = %d %v", v, ok)
	}
	if v, ok := Pick(0, false, -1); v != 0 || ok {
		t.Errorf("pick none = %d %v", v, ok)
	}
	if v, ok := Half(3); v != 1.5 || !ok {
		t.Errorf("half 3 = %v %v", v, ok)
	}
	if Narrowed(3, true, 1) != 7 || Narrowed(0, false, 1) != 1 {
		t.Error("narrowed")
	}
}

func TestWrapperErrors(t *testing.T) {
	i, _, _, _ := fixtures()
	bag := Make_Bag(1, true, 0, false, rt.MakeList([]int8{5, 6}))
	for name, c := range map[string]struct {
		f    func()
		code string
	}{
		"a UInt64 past Int": {func() { BigCount(rt.MakeList([]uint64{1 << 63})) }, "CODE_WIDTH"},
		"a UInt64 range":    {func() { Fives(rt.MakeList([]uint64{1 << 63})) }, "CODE_WIDTH"},
		"an element range":  {func() { Fives(rt.MakeList([]uint64{9})) }, "CODE_RANGE"},
		"index past the end":    {func() { bag.CountAt(2) }, "CODE_INDEX"},
		"index before the start": {func() { bag.CountAt(-3) }, "CODE_INDEX"},
		"index of an empty list": {func() { Sizes(rt.List[int64]{}, &i, 1) }, "CODE_INDEX"},
		"too many elements":     {func() { Sizes(rt.MakeList(make([]int64, 10)), &i, 1) }, "CODE_RANGE"},
		"a Float32 element":     {func() { Total(rt.MakeList([]float32{float32(math.Inf(1))}), 1) }, "CODE_FINITE"},
	} {
		if got := caught(c.f); got != c.code {
			t.Errorf("%s: %q, want %q", name, got, c.code)
		}
	}
}
`

// wrapperFile is the wrapper tests of a module whose Go packages sit under module.
func wrapperFile(module string) []byte {
	text := strings.NewReplacer("MOD", module, "CODE_INDEX", string(eIndex), "CODE_RANGE", string(eRange), "CODE_FINITE", string(eFloat), "CODE_WIDTH", string(eWidth)).Replace(wrapperTests)
	src, err := format.Source([]byte(text))
	if err != nil {
		panic(err)
	}
	return src
}
