package gogen_test

// The programs the codedids test compiles against the generated module (CODEGEN.md §5.2, §5.3, §5.9; DECISIONS 619, 620): each checks itself and prints "ok" last, or one line per failure.
const (
	codedCheckLib = `package check

import (
	"fmt"
	"iter"
	"slices"
)

// Ident is what every coded id has.
type Ident interface {
	comparable
	String() string
	Position() int
	Retired() bool
	MarshalText() ([]byte, error)
}

// Code is a code's Go type.
type Code interface {
	~uint8 | ~uint16 | ~uint64 | ~int64
}

// Failed counts the failures printed.
var Failed int

// Fail prints one failure.
func Fail(format string, args ...any) {
	Failed++
	fmt.Printf(format+"\n", args...)
}

// Table is one coded table's expectation: its keys, codes and retired keys in entry order, the codes tried (Tries, else Lo to Hi).
type Table struct {
	Name    string
	Keys    []string
	Codes   []int64
	Retired []string
	Lo, Hi  int64
	Tries   []int64
}

// tried are the codes t tries.
func (t Table) tried() []int64 {
	if t.Tries != nil {
		return t.Tries
	}
	var out []int64
	for c := t.Lo; c <= t.Hi; c++ {
		out = append(out, c)
	}
	return out
}

// Check proves a coded id against t: its members, the zero value, Code and MarshalText of each, FromCode of every code tried, and FindBy of the code equal to Get of FromCode.
func Check[I Ident, C Code, R comparable](t Table, count int, members, live iter.Seq[I], fromCode func(C) (I, bool), code func(I) C, get func(I) R, findBy func(C) (R, bool)) {
	got := slices.Collect(members)
	if len(got) != len(t.Keys) || count != len(t.Keys) {
		Fail("%s: %d members, count %d, want %d", t.Name, len(got), count, len(t.Keys))
		return
	}
	var zero I
	if len(got) > 0 && zero != got[0] {
		Fail("%s: the zero value is not the first entry", t.Name)
	}
	if _, err := zero.MarshalText(); len(got) == 0 && err == nil {
		Fail("%s: the zero value of an empty id is a member", t.Name)
	}
	var wantLive []I
	for i, m := range got {
		text, err := m.MarshalText()
		retired := slices.Contains(t.Retired, t.Keys[i])
		if m.String() != t.Keys[i] || string(text) != t.Keys[i] || err != nil || m.Position() != i || int64(code(m)) != t.Codes[i] || m.Retired() != retired {
			Fail("%s: member %d is %s %q %v %d code %d retired %v", t.Name, i, m, text, err, m.Position(), code(m), m.Retired())
		}
		if !retired {
			wantLive = append(wantLive, m)
		}
	}
	if !slices.Equal(slices.Collect(live), wantLive) {
		Fail("%s: live members %v, want %v", t.Name, slices.Collect(live), wantLive)
	}
	for _, c := range t.tried() {
		id, ok := fromCode(C(c))
		at := slices.Index(t.Codes, c)
		if ok != (at >= 0) || ok && id != got[at] {
			Fail("%s: FromCode(%d) = %v %v", t.Name, c, id, ok)
		}
		row, found := findBy(C(c))
		if found != ok || ok && row != get(id) {
			Fail("%s: FindByCode(%d) found %v, FromCode %v", t.Name, c, found, ok)
		}
	}
}
`
	codedBakedRunner = `package main

import (
	"fmt"
	"math"

	"example.com/gen/bk"
	"example.com/gen/check"
)

func main() {
	tones, styles, ranks, voids := bk.GetTones(), bk.GetStyles(), bk.GetRanks(), bk.GetVoids()
	check.Check(check.Table{Name: "tones", Keys: []string{"low", "mid", "high"}, Codes: []int64{3, 4, 5}, Lo: 0, Hi: 6},
		bk.ToneIDCount, bk.ToneIDMembers(), bk.ToneIDLiveMembers(), bk.ToneIDFromCode, bk.ToneID.Code, tones.Get, tones.FindByCode)
	check.Check(check.Table{Name: "styles", Keys: []string{"patron", "staff", "ghost", "guard"}, Codes: []int64{7, 2, -1, 5}, Retired: []string{"ghost"}, Lo: -2, Hi: 8},
		bk.StyleIDCount, bk.StyleIDMembers(), bk.StyleIDLiveMembers(), bk.StyleIDFromCode, bk.StyleID.Code, styles.Get, styles.FindByCode)
	check.Check(check.Table{Name: "ranks", Keys: []string{"first", "last", "mid"}, Codes: []int64{1, 1000, 40}, Lo: 0, Hi: 1001},
		bk.RankIDCount, bk.RankIDMembers(), bk.RankIDLiveMembers(), bk.RankIDFromCode, bk.RankID.Code, ranks.Get, ranks.FindByCode)
	check.Check(check.Table{Name: "voids", Lo: 0, Hi: 2},
		bk.VoidIDCount, bk.VoidIDMembers(), bk.VoidIDLiveMembers(), bk.VoidIDFromCode, bk.VoidID.Code, voids.Get, voids.FindByCode)
	lows, highs, wides := bk.GetLows(), bk.GetHighs(), bk.GetWides()
	check.Check(check.Table{Name: "lows", Keys: []string{"a", "b"}, Codes: []int64{math.MinInt64, math.MinInt64 + 1},
		Tries: []int64{math.MinInt64, math.MinInt64 + 1, math.MinInt64 + 2, -1, 0, 1, math.MaxInt64}},
		bk.LowIDCount, bk.LowIDMembers(), bk.LowIDLiveMembers(), bk.LowIDFromCode, bk.LowID.Code, lows.Get, lows.FindByCode)
	check.Check(check.Table{Name: "highs", Keys: []string{"a", "b"}, Codes: []int64{math.MaxInt64 - 1, math.MaxInt64},
		Tries: []int64{0, 1, math.MaxInt64 - 2, math.MaxInt64 - 1, math.MaxInt64}},
		bk.HighIDCount, bk.HighIDMembers(), bk.HighIDLiveMembers(), bk.HighIDFromCode, bk.HighID.Code, highs.Get, highs.FindByCode)
	if _, ok := bk.HighIDFromCode(math.MaxUint64); ok {
		check.Fail("highs: FromCode(MaxUint64) found an entry")
	}
	check.Check(check.Table{Name: "wides", Keys: []string{"min", "max"}, Codes: []int64{math.MinInt64, math.MaxInt64},
		Tries: []int64{math.MinInt64, math.MinInt64 + 1, -1, 0, 1, math.MaxInt64 - 1, math.MaxInt64}},
		bk.WideIDCount, bk.WideIDMembers(), bk.WideIDLiveMembers(), bk.WideIDFromCode, bk.WideID.Code, wides.Get, wides.FindByCode)
	if a, b := bk.StyleText(1), bk.StyleText(0); a != "style=patron" || b != "style=guard" {
		check.Fail("StyleText = %q %q, want the keys", a, b)
	}
	if g := styles.Get(bk.StyleIDGhost); g.Label() != "g" || !g.Retired() {
		check.Fail("styles: Get(ghost) = %q retired %v", g.Label(), g.Retired())
	}
	if h, ok := bk.GetHolders().Find("h1"); !ok || h.StyleID() != bk.StyleIDGuard || h.Style().Code() != 5 || h.RanksIDs().At(0) != bk.RankIDMid {
		check.Fail("holders: h1 %v", ok)
	}
	for c := 0; c <= 10; c++ {
		e, ok := bk.ElementFromCode(uint8(c))
		if ok != (c == 1 || c == 9) || ok && (e.Code() != uint8(c) || e.String() == "") {
			check.Fail("Element: FromCode(%d) = %v %v", c, e, ok)
		}
		s, ok := bk.ShuffledFromCode(uint8(c))
		if ok != (c >= 1 && c <= 3) || ok && s.Code() != uint8(c) {
			check.Fail("Shuffled: FromCode(%d) = %v %v", c, s, ok)
		}
	}
	if bk.ElementWater.String() != "WATER" || bk.Element(5).String() != "Element(5)" || bk.Element(5).Retired() {
		check.Fail("Element: String %q %q", bk.ElementWater.String(), bk.Element(5).String())
	}
	if bk.ShuffledA.String() != "A" || bk.ShuffledB.String() != "B" || bk.Shuffled(9).String() != "Shuffled(9)" {
		check.Fail("Shuffled: String %q %q", bk.ShuffledA.String(), bk.ShuffledB.String())
	}
	if p, ok := bk.ParseShuffled("C"); !ok || p != bk.ShuffledC {
		check.Fail("Shuffled: Parse(C) = %v %v", p, ok)
	}
	if check.Failed == 0 {
		fmt.Println("ok")
	}
}
`
	codedDataRunner = `package main

import (
	"fmt"
	"os"

	"example.com/gen/check"
	"example.com/gen/dt"
)

func main() {
	holders, err := dt.LoadHolders(os.Args[2])
	if err != nil {
		fmt.Println(err)
		return
	}
	styles, err := dt.LoadStyles(os.Args[1])
	if err != nil {
		fmt.Println(err)
		return
	}
	check.Check(check.Table{Name: "styles", Keys: []string{"patron", "staff"}, Codes: []int64{7, 2}, Lo: 0, Hi: 8},
		dt.StyleIDCount, dt.StyleIDMembers(), dt.StyleIDLiveMembers(), dt.StyleIDFromCode, dt.StyleID.Code,
		func(id dt.StyleID) *dt.Style { r, _ := styles.Find(id.String()); return r },
		styles.FindByCode)
	if a, b := dt.StyleText(1), dt.StyleText(0); a != "style=patron" || b != "style=staff" {
		check.Fail("StyleText = %q %q, want the keys", a, b)
	}
	if s, ok := styles.Find("staff"); !ok || s.ID() != dt.StyleIDStaff || s.Code() != 2 {
		check.Fail("styles: Find(staff) %v", ok)
	}
	h1, ok1 := holders.Find("h1")
	h2, ok2 := holders.Find("h2")
	o1, has1 := h1.OtherID()
	_, has2 := h2.OtherID()
	if !ok1 || !ok2 || h1.StyleID() != dt.StyleIDStaff || o1 != dt.StyleIDPatron || !has1 || has2 || h2.StyleID() != dt.StyleIDPatron {
		check.Fail("holders: %v %v %v %v", ok1, ok2, h1.StyleID(), o1)
	}
	if check.Failed == 0 {
		fmt.Println("ok")
	}
}
`
	codedTypesRunner = `package main

import (
	"fmt"
	"os"

	"example.com/gen/dt"
	"example.com/gen/op"
	"example.com/gen/tx"
	"example.com/gen/ty"
)

func main() {
	fmt.Println("text:", ty.TierText(1), ty.TierText(0), tx.StyleText(1), tx.StyleText(0))
	if u, err := tx.DecodeUse([]byte(os.Args[2])); err != nil {
		fmt.Println("tx:", err)
	} else {
		fmt.Println("tx:", u.StyleID(), u.StyleID() == dt.StyleIDStaff)
	}
	if p, err := ty.DecodePick([]byte(os.Args[1])); err != nil {
		fmt.Println("ty:", err)
	} else {
		fmt.Println("ty:", p.TierID(), p.TierID().Code(), p.TierID() == ty.TierIDSilver)
	}
	p, err := op.DecodePick([]byte(os.Args[1]))
	if err != nil {
		fmt.Println("op:", err)
		return
	}
	code, ok := p.TierID().Code()
	fmt.Println("op:", p.TierID(), p.TierID().Known(), code, ok)
}
`
	codedNegGet = `package main

import "example.com/gen/bk"

func main() { _ = bk.GetStyles().Get(5) }
`
	codedNegConv = `package main

import "example.com/gen/bk"

func main() { _ = bk.StyleID(5) }
`
	codedNegLit = `package main

import "example.com/gen/bk"

func main() {
	n := uint8(1)
	_ = bk.StyleID{n}
}
`
	codedNegData = `package main

import "example.com/gen/dt"

func main() { _ = dt.StyleID("patron") }
`
	codedNegTypes = `package main

import "example.com/gen/ty"

func main() { _ = ty.TierID("gold") }
`
)
