package genmapdata_test

import (
	"slices"
	"testing"

	"example.com/data/bincases"
	p "example.com/data/go/genmapdata"
)

// BINARY.md §4.8, CODEGEN.md §5.9, DECISIONS 312: a map is read in file order, each key by its type.
func TestMapFieldGood(t *testing.T) {
	boards, err := p.LoadBoards("testdata/good/boards.cbin")
	if err != nil {
		t.Fatal(err)
	}
	b := boards.At(0)
	var power []p.Element
	for k := range b.Power().All() {
		power = append(power, k)
	}
	if !slices.Equal(power, []p.Element{p.ElementWater, p.ElementFire}) {
		t.Errorf("power keys %v, want file order water, fire", power)
	}
	if n, ok := b.Power().Get(p.ElementFire); !ok || n != 5 {
		t.Errorf("fire = %d, %v", n, ok)
	}
	var names []string
	for k := range b.Names().All() {
		names = append(names, k)
	}
	if !slices.Equal(names, []string{"z", "a"}) {
		t.Errorf("names keys %v", names)
	}
	var levels []int64
	for k := range b.Levels().All() {
		levels = append(levels, k)
	}
	if !slices.Equal(levels, []int64{10, -3, 2}) {
		t.Errorf("levels keys %v, want file order 10, -3, 2", levels)
	}
	if s, ok := b.Levels().Get(-3); !ok || s != "minus" {
		t.Errorf("levels[-3] = %q, %v", s, ok)
	}
	if g, ok := b.Groups().Get("b"); !ok || g.Len() != 2 {
		t.Errorf("groups[b] = %v, %v", g, ok)
	}
	if extra, ok := b.Extra(); !ok || extra.Len() != 1 {
		t.Errorf("extra = %v, %v", extra, ok)
	}
}

// CODEGEN.md §5.8: a ref in a record a map holds is read as its board's key: the getter gives the key, the reader checks the board exists.
func TestMapFieldRefsKeys(t *testing.T) {
	boards, err := p.LoadBoards("testdata/good/boards.cbin")
	if err != nil {
		t.Fatal(err)
	}
	slots := boards.At(0).Slots()
	y, ok := slots.Get("y")
	if !ok || y.HomeID() != "b2" {
		t.Errorf("slot y home = %v, %v, want b2", y.HomeID(), ok)
	}
	if x, _ := slots.Get("x"); x.HomeID() != "b1" {
		t.Errorf("slot x home = %v, want b1", x.HomeID())
	}
}

// An empty map has no entry; an absent optional map is none.
func TestMapFieldEmpty(t *testing.T) {
	boards, err := p.LoadLone("testdata/good/lone.cbin")
	if err != nil {
		t.Fatal(err)
	}
	b := boards.At(0)
	if b.Power().Len() != 0 || b.Levels().Len() != 0 {
		t.Error("maps are not empty")
	}
	if _, ok := b.Extra(); ok {
		t.Error("extra is present")
	}
}

// BINARY.md §4.8, §6.3: a key past its enum's members, a repeated key, a selector no union has and a ref naming no entry, in a key, a record a map holds or a stored fn's map, fail the load as binwire's verdicts say.
func TestMapFieldBad(t *testing.T) {
	bincases.Run(t, "testdata/cases.json", map[string]func(string) error{
		"boards": func(path string) error { _, err := p.LoadBoards(path); return err },
	})
}

// BINARY.md §4.8: the keys of every kind read in file order, an enum with @codes by its member, a literal union by its selector, a ref by its key, nested maps and a stored fn's map too.
func TestMapFieldKinds(t *testing.T) {
	boards, err := p.LoadBoards("testdata/good/boards.cbin")
	if err != nil {
		t.Fatal(err)
	}
	b := boards.At(0)
	var ranks []p.Rank
	for k := range b.Ranks().All() {
		ranks = append(ranks, k)
	}
	if !slices.Equal(ranks, []p.Rank{p.RankHigh, p.RankLow}) {
		t.Errorf("ranks keys %v, want file order high, low", ranks)
	}
	var tones []string
	for k := range b.Tones().All() {
		tones = append(tones, k)
	}
	if !slices.Equal(tones, []string{"series1", "all", "plain"}) {
		t.Errorf("tones keys %v", tones)
	}
	if m, ok := b.Moods().Get("b"); !ok || m != "series1" {
		t.Errorf("moods[b] = %q, %v", m, ok)
	}
	if n, ok := b.Small().Get(-5); !ok || n != "m" {
		t.Errorf("small[-5] = %q, %v", n, ok)
	}
	if n, ok := b.ByBoard().Get("b1"); !ok || n != 2 {
		t.Errorf("byBoard[b1] = %d, %v", n, ok)
	}
	if n, ok := b.ByNode().Get(-2); !ok || n != "x" {
		t.Errorf("byNode[-2] = %q, %v", n, ok)
	}
	if inner, ok := b.Deep().Get("q"); !ok || inner.Len() != 2 {
		t.Errorf("deep[q] = %v, %v", inner, ok)
	}
	if n, ok := b.Totals().Get("a"); !ok || n != 2 || b.Totals().Len() != 2 {
		t.Errorf("totals[a] = %d, %v", n, ok)
	}
	if n, ok := b.ByBoardTotals().Get("b1"); !ok || n != 8 {
		t.Errorf("byBoardTotals[b1] = %d, %v", n, ok)
	}
	if n := b.PerTone(p.ToneSeries1); n.Len() != 2 {
		t.Errorf("perTone(series-1) = %v", n)
	}
	if s, ok := b.ByLit().Get("all"); !ok || s.HomeID() != "b2" {
		t.Errorf("byLit[all] = %v, %v", s, ok)
	}
	if s, ok := b.RankSlots().Get(p.RankHigh); !ok || s.HomeID() != "b1" {
		t.Errorf("rankSlots[high] = %v, %v", s, ok)
	}
}
