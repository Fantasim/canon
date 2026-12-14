package shop_test

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"strings"
	"testing"
	"time"

	"example.com/data/bincases"
	base "example.com/data/go/base"
	shop "example.com/data/go/shop"
)

func reload(t *testing.T) *shop.ShopSnapshot {
	t.Helper()
	if err := shop.Store.Reload("testdata/good"); err != nil {
		t.Fatal(err)
	}
	return shop.Store.Current()
}

// Fields of every form: sized numbers, units, markers, paths, variants, a baked import's enum
// and table id.
func TestItemFields(t *testing.T) {
	items := reload(t).Items()
	sword, ok := items.Find("sword")
	if !ok || sword.ID() != "sword" || sword.Retired() || sword.Code() != 300 || sword.Price() != 12.5 || sword.Weight() != 3.25 {
		t.Fatalf("sword: %+v", sword)
	}
	if !sword.Tradable() || sword.Tone() != shop.ToneSeries1 || sword.Element() != shop.ElementWater || sword.Delay() != 2*time.Second {
		t.Errorf("sword tradable, tone, element, delay: %+v", sword)
	}
	if note, has := sword.Note(); !has || note != "" {
		t.Error("the empty string is a present note")
	}
	if _, has := sword.Bonus(); has {
		t.Error("an absent optional is none")
	}
	if o := sword.Origin(); o == nil || o.X() != -3 || o.Y() != 4 || sword.Path().Len() != 2 || sword.Path().At(1).Y() != 4 {
		t.Error("origin or path")
	}
	if fmt.Sprint(sword.Tags().Clone()) != "[sharp metal]" || sword.LegacyMax() != 9 || sword.Odd() != "weird" {
		t.Error("tags, legacyMax or odd")
	}
	if item, is := sword.Reward().AsItem(); !is || item.ItemID() != "II_GEM" || item.Count() != 5 || sword.Role() != base.RoleAdmin || sword.RankID() != base.RankIDHigh {
		t.Error("reward, role or rank")
	}
	shelf, has := sword.ShelfID()
	anvil := items.At(1)
	note, hasNote := anvil.Note()
	bonus, hasBonus := anvil.Bonus()
	if !has || shelf != "fore" || anvil.Retired() || note != "heavy" || !hasNote || bonus != -2 || !hasBonus || anvil.Origin() != nil {
		t.Error("shelf, note, bonus")
	}
	if gold, is := anvil.Reward().AsGold(); !is || gold.Amount() != 9000000000 || items.At(2).Reward().Kind() != shop.RewardKindNothing {
		t.Error("gold or nothing")
	}
	if old, _ := items.Find("old"); !old.Retired() {
		t.Error("old is retired")
	}
}

// Stored fns: getters, `$` tables in domain order, refs resolved inside the snapshot.
func TestStoredFns(t *testing.T) {
	items := reload(t).Items()
	sword, _ := items.Find("sword")
	anvil, _ := items.Find("anvil")
	nick, hasNick := sword.Nick()
	if sword.Heavy() || nick != "blade" || !hasNick || sword.Best() != anvil || sword.BestID() != "anvil" || !anvil.Heavy() {
		t.Error("heavy, nick or best")
	}
	related, has := sword.Related()
	if !has || related.Len() != 2 || related.At(0).Label() != "Air" || related.At(1) != anvil {
		t.Error("related")
	}
	if _, has := anvil.Related(); has || sword.Score(shop.ToneInfo, true) != 311 || anvil.Score(shop.ToneLegacy, false) != 37 {
		t.Error("related none or score")
	}
	fire, hasFire := sword.LabelIn(shop.ElementFire)
	_, hasWater := sword.LabelIn(shop.ElementWater)
	front, hasFront := sword.ShelfForID(shop.ToneWarning)
	_, hasInfo := sword.ShelfForID(shop.ToneInfo)
	if fire != "fire" || !hasFire || hasWater || front != "fore" || !hasFront || hasInfo {
		t.Error("labelIn or shelfFor")
	}
	air, _ := items.Find("air")
	if pair := sword.PairFor(shop.ToneWarning); pair != air || sword.PairFor(shop.ToneInfo) != nil || air.PairFor(shop.ToneInfo) != sword {
		t.Error("pairFor")
	}
	if kin := sword.Kin(true); kin.Len() != 2 || kin.At(1) != anvil || sword.Kin(false).Len() != 0 || anvil.Kin(false).At(0) != sword {
		t.Error("kin")
	}
}

// A @reload record resolves into the snapshot through a variant, a tree and a case.
func TestConfig(t *testing.T) {
	snap := reload(t)
	c, sword := snap.Config(), snap.Items().At(0)
	scale, hasScale := c.Scale()
	if c.Motd() != "Welcome" || c.Spawn().Y() != -20 || c.Flags().Len() != 2 || scale != 1.5 || !hasScale || c.Featured() != sword {
		t.Error("motd, spawn, flags, scale or featured")
	}
	if key, is := c.Event().AsItem(); !is || key.ItemID() != "II_KEY" || c.Picks().At(1) != sword || c.PicksIDs().At(0) != "air" {
		t.Error("event or picks")
	}
	alts, has := c.Alts()
	tree := c.Tree()
	if !has || alts.At(0).ID() != "anvil" || tree.Hot().ID() != "air" || tree.Next().Hot() != nil || tree.Kids().At(0).Hot() != sword {
		t.Error("alts or tree")
	}
	star, is := tree.Badge().AsStar()
	if !is || star.Of().ID() != "anvil" || tree.Kids().At(0).Badge().Kind() != shop.BadgeKindPlain {
		t.Error("badges")
	}
}

// A value that is not @reload reads alone; its refs into itself resolve, others stay keys.
func TestShelves(t *testing.T) {
	shelves, err := shop.LoadShelves("testdata/good/shelves.cbin")
	if err != nil {
		t.Fatal(err)
	}
	front, _ := shelves.Find("fore")
	back, _ := shelves.Find("back")
	bonuses := front.Bonuses()
	if front.Slots() != -1 || front.Next() != back || back.Next() != nil || front.Delete() != 7 || front.I() != 30 || bonuses.Len() != 2 {
		t.Fatalf("front: %+v", front)
	}
	if bonuses.At(1).Stat() != shop.ToneInfo || bonuses.At(1).Amount() != 5 || fmt.Sprint(front.ItemsIDs().Clone()) != "[sword anvil]" {
		t.Error("bonuses or items")
	}
	if fmt.Sprint(front.Flags().Clone()) != "[a c]" || front.Waits().At(1) != 2*time.Second || back.Bonuses().Len() != 0 {
		t.Error("flags or waits")
	}
	link := front.Links().At(0)
	if !front.Lit() || back.Lit() || front.Depth() != 3 || front.Links().Len() != 1 || link.To() != back || link.ToID() != "back" || link.Note() != 7 {
		t.Error("lit, depth or links")
	}
	home, err := shop.LoadHome("testdata/good/home.cbin")
	if err != nil || home.X() != 5 || home.Y() != -6 {
		t.Errorf("home: %v", err)
	}
}

// Each failure names its file and byte, as binwire's verdict does; a failed Reload keeps the snapshot.
func TestFailures(t *testing.T) {
	snap := reload(t)
	bincases.Run(t, "testdata/cases.json", map[string]func(string) error{
		"shelves":  func(path string) error { _, err := shop.LoadShelves(path); return err },
		"snapshot": shop.Store.Reload,
	})
	if shop.Store.Current() != snap {
		t.Error("a failed Reload replaced the snapshot")
	}
	// A ref across values is resolved by the snapshot, which no verdict of one file says.
	err := shop.Store.Reload("testdata/badconfig")
	if err == nil || !strings.Contains(err.Error(), "testdata/badconfig/config.cbin: ") || !strings.Contains(err.Error(), "Config.featured: no entry swore") {
		t.Errorf("a featured item naming no entry: %v", err)
	}
	if err := shop.Store.Reload("testdata/nowhere"); err == nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing directory: %v, want a not-exist error", err)
	}
	if shop.Store.Current() != snap {
		t.Error("a failed Reload replaced the snapshot")
	}
}

// A Float rounds to its sign: -0.0 reads as a negative zero's bits, a zero Float32 as +0 (BINARY.md §4.1).
func TestNegativeZero(t *testing.T) {
	items := reload(t).Items()
	air, ok := items.Find("air")
	if !ok || air.Price() != 0 || math.Signbit(float64(air.Weight())) {
		t.Errorf("air: %v %v", air.Price(), air.Weight())
	}
}

// Float32 rounds once, from the exact decimal to the nearest float32 (the evaluator's, written in
// the file): 1.00000017881393421514957253748434595763683319091796875 is 0x1.000002p+00 directly,
// while decimal->float64->float32 would give 0x1.000004p+00.
func TestFloat32SingleRounding(t *testing.T) {
	precise, ok := reload(t).Items().Find("precise")
	want := float32(1.00000017881393421514957253748434595763683319091796875)
	if !ok || precise.Weight() != want {
		t.Errorf("weight: %v, want %v", precise.Weight(), want)
	}
}
