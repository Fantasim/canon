package cppgen_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
	"github.com/fantasim/canonlang/internal/testkit/bindiff"
)

// keyFormsSrc is every form of a ref's key (BINARY.md §4.9, §5.5): package lib, baked, whose table items and coded table tiers key its lists and those of package kd, in data mode. Each keyed list of kd is keyed by one form and refs itself (`next`), so its key is read as a key field, as a self ref, in its head's column and by Find: byItem, an id of another package; byPerk, a chain of refs ending in one; byUp, a chain through a list of kd; byTier, a coded id of another package; byKind, a coded id of kd; byKindUp, a chain ending in one; byMood, an enum; byGrade, an enum with codes written as codes in JSON; byNum, an integer; byName, a String. holder holds another package's class (lib.Vault), whose hook resolves its refs, and every collection keyed by an id.
var keyFormsSrc = map[string]string{
	"lib/lib.canon": `/// Items, tiers and perks, baked.
package lib

/// An item.
record Item {
  /// Its rank.
  rank: Int
}

/// The items.
let items: table Item = {
  sword { rank: 1 }
  shield { rank: 2 }
  axe { rank: 3 }
}

/// A tier.
record Tier {
  /// Its code.
  code: Int16 @stable
}

/// The tiers.
let tiers: stable table Tier = {
  low { code: 300 }
  high { code: -2 }
  mid { code: 7 }
}

/// A perk of an item.
record Perk {
  /// Its item.
  item: ref items
  /// Its weight.
  w: Int
}

/// Perks, none for axe.
let perks: [Perk] keyed by item = [{ item: shield, w: 2 }, { item: sword, w: 1 }]

/// A grant of a tier.
record Grant {
  /// Its tier.
  tier: ref tiers
}

/// Grants, none for mid.
let grants: [Grant] keyed by tier = [{ tier: low }, { tier: high }]

/// A vault, whose refs lib's hook resolves.
record Vault {
  /// An item.
  item: ref items
  /// A perk: a chain ending in an item.
  perk: ref perks
  /// A grant: a chain ending in a coded id.
  grant: ref grants
  /// Perks.
  many: [ref perks]
  /// Its own perks.
  rows: [Perk] keyed by item
  /// Perks by perk.
  by: {ref perks: ref items}
}

emit cpp { out: "@out/cpp/lib", namespace: "kf::lib", mode: baked }
`,
	"kd/kd.canon": `/// A list keyed by each form of key, in data mode.
package kd

import lib

/// A kind.
record Kind {
  /// Its code.
  code: UInt8 @stable
}

/// The kinds.
let kinds: stable table Kind = {
  b { code: 9 }
  a { code: 4 }
  c { code: 200 }
}

/// A mood.
enum Mood { calm, angry, sad }

/// A grade.
enum Grade @codes(Int8) @json(codes) { C = -3, A = 5, B = 1 }

/// Keyed by another package's id.
record ItemRow {
  /// Its key.
  key: ref lib.items
  /// Another.
  next: (ref byItem)?
}
/// Keyed by another package's id.
let byItem: [ItemRow] keyed by key = [{ key: sword, next: shield }, { key: shield }]

/// Keyed by a chain ending in another package's id.
record PerkRow {
  /// Its key.
  key: ref lib.perks
  /// Another.
  next: (ref byPerk)?
}
/// Keyed by a chain ending in another package's id.
let byPerk: [PerkRow] keyed by key = [{ key: sword, next: shield }, { key: shield }]

/// Keyed by a chain through a list of this package.
record UpRow {
  /// Its key.
  key: ref byItem
  /// Another.
  next: (ref byUp)?
}
/// Keyed by a chain through a list of this package.
let byUp: [UpRow] keyed by key = [{ key: sword, next: shield }, { key: shield }]

/// Keyed by another package's coded id.
record TierRow {
  /// Its key.
  key: ref lib.tiers
  /// Another.
  next: (ref byTier)?
}
/// Keyed by another package's coded id, no mid.
let byTier: [TierRow] keyed by key = [{ key: low, next: high }, { key: high }]

/// Keyed by a coded id.
record KindRow {
  /// Its key.
  key: ref kinds
  /// Another.
  next: (ref byKind)?
}
/// Keyed by a coded id, no c.
let byKind: [KindRow] keyed by key = [{ key: b, next: a }, { key: a }]

/// Keyed by a chain ending in a coded id.
record KindUpRow {
  /// Its key.
  key: ref byKind
  /// Another.
  next: (ref byKindUp)?
}
/// Keyed by a chain ending in a coded id.
let byKindUp: [KindUpRow] keyed by key = [{ key: b, next: a }, { key: a }]

/// Keyed by an enum.
record MoodRow {
  /// Its key.
  key: Mood
  /// Another.
  next: (ref byMood)?
}
/// Keyed by an enum, no sad.
let byMood: [MoodRow] keyed by key = [{ key: angry, next: calm }, { key: calm }]

/// Keyed by an enum written as its code.
record GradeRow {
  /// Its key.
  key: Grade
  /// Another.
  next: (ref byGrade)?
}
/// Keyed by an enum written as its code, no B.
let byGrade: [GradeRow] keyed by key = [{ key: A, next: C }, { key: C }]

/// Keyed by an integer.
record NumRow {
  /// Its key.
  key: Int16
  /// Another.
  next: (ref byNum)?
}
/// Keyed by an integer.
let byNum: [NumRow] keyed by key = [{ key: 40, next: -7 }, { key: -7 }]

/// Keyed by a String.
record NameRow {
  /// Its key.
  key: String
  /// Another.
  next: (ref byName)?
}
/// Keyed by a String.
let byName: [NameRow] keyed by key = [{ key: "x", next: "a" }, { key: "a" }]

/// Collections keyed by an id, and a class of lib.
record Holder {
  /// A vault.
  vault: lib.Vault
  /// An item.
  item: ref lib.items
  /// A chain ending in an item, its list in no head the reader holds.
  perk: ref lib.perks
  /// A chain through a list of this package.
  up: ref byItem
  /// A union over a chain.
  u: ref byItem | "none"
  /// Rows by item.
  rows: [ItemRow] keyed by key
  /// Rows by kind.
  kinds: [KindRow] keyed by key
  /// Counts by item.
  counts: {ref lib.items: Int}
  /// Counts by perk.
  perks: {ref lib.perks: Int}
  /// Counts by kind.
  codes: {ref byKind: Int}
}
/// The holder.
let holder: Holder = {
  vault: { item: axe, perk: sword, grant: low, many: [shield, sword], rows: [{ item: axe, w: 3 }, { item: sword, w: 4 }], by: { sword: axe, shield: axe } }
  item: axe, perk: shield, up: sword, u: shield
  rows: [{ key: sword }, { key: axe }], kinds: [{ key: a }, { key: b }]
  counts: { axe: 1, sword: 2 }, perks: { sword: 1, shield: 2 }, codes: { b: 1, a: 2 }
}

/// What a row of a slot holds.
enum Pay { plain, pick }

/// A payload: a number, or an item.
type Payload(k: Pay) = match k { plain => Int, pick => ref lib.items }

/// A row of a slot.
record PayRow {
  /// Its kind.
  k: Pay
  /// Its payload.
  v: Payload(k)
}

/// A ref to an item at every position.
record Slot {
  /// An item.
  item: ref lib.items
  /// An optional one.
  maybe: (ref lib.items)?
  /// Items.
  many: [ref lib.items]
  /// Rows of items.
  rows: [[ref lib.items]]
  /// Items by name.
  byName: {String: ref lib.items}
  /// Counts by item.
  counts: {ref lib.items: Int}
  /// Items that may be missing.
  optional: [(ref lib.items)?]
  /// A fallback.
  fallback: ref lib.items = "shield"
  /// An item or a word.
  u: ref lib.items | "x"
  /// An item or a word, if any.
  ou: (ref lib.items | "x")?
  /// Items or words.
  ul: [ref lib.items | "x"]
  /// Entries by item.
  entries: [ItemRow] keyed by key
  /// Payloads.
  vs: [PayRow]
  /// The item it names.
  export fn best(self) -> ref lib.items { return self.item }
}
/// The slot.
let slot: Slot = {
  item: sword, maybe: shield, many: [sword], rows: [[sword], []], byName: { "a": shield }, counts: { sword: 2 }
  optional: [none, shield], u: "sword", ou: "x", ul: ["x", "shield"], entries: [{ key: sword }, { key: shield }]
  vs: [{ k: plain, v: 1 }, { k: pick, v: "shield" }]
}

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/kd", namespace: "kf::kd", mode: data }
`,
	"hd/hd.canon": `/// Another data package's class, read as its owner holds it.
package hd

import kd

/// A wrapper of a slot.
record Wrap {
  /// Its slot.
  slot: kd.Slot
}
/// The wrapper.
let wrap: Wrap = {
  slot: {
    item: sword, many: [], rows: [], byName: {}, counts: {}, optional: [], u: "x", ul: [], entries: [], vs: []
  }
}

emit json { out: "@out/data/" }
emit bin { out: "@out/data/" }
emit cpp { out: "@out/cpp/hd", namespace: "kf::hd", mode: data }
`,
}

// keyFormsFound are the driver's checks of an accepted value: a list must Find each of its keys at its row, its next among them.
const keyFormsFound = `template <class R>
auto Key(const R& row, int) -> decltype(row.GetKeyKey()) { return row.GetKeyKey(); }
template <class R>
auto Key(const R& row, long) -> decltype(row.GetKey()) { return row.GetKey(); }
template <class V>
bool Found(const V& v) {
    for (const auto& row : v.All()) {
        if (v.Find(Key(row, 0)) != &row) return false;
        const auto next = row.GetNextKey();
        if (next && v.Find(*next) == nullptr) return false;
    }
    return true;
}
bool Found(const kf::kd::Holder& h) {
    return h.GetVault().GetPerk().GetW() > 0 && static_cast<int>(h.GetVault().GetGrant().GetTierKey()) != 0;
}
bool Found(const kf::kd::Slot& s) { return s.GetItemKey() == s.BestKey() || s.GetManyKeys().empty(); }
bool Found(const kf::hd::Wrap& w) { return Found(w.GetSlot()); }
`

// keyForms are kd's lists, one per form of key.
var keyForms = []string{"byItem", "byPerk", "byUp", "byTier", "byKind", "byKindUp", "byMood", "byGrade", "byNum", "byName"}

// keyFormFiles are the files each list is read from besides the hostile set of its good one, `<what> <value>`: a next naming no row of the list, unknown keys included, two in one file.
var keyFormFiles = []struct{ what, value, text string }{
	{"own id, no entry", "byItem", `[{"key": "sword", "next": "axe"}, {"key": "shield"}]`},
	{"own id, unknown ref", "byItem", `[{"key": "sword", "next": "zz"}, {"key": "shield"}]`},
	{"own id, unknown key", "byItem", `[{"key": "sword"}, {"key": "zz"}]`},
	{"own id, unknown key a ref named first", "byItem", `[{"key": "sword", "next": "zz"}, {"key": "shield", "next": "axe"}, {"key": "zz"}]`},
	{"chain, no entry", "byPerk", `[{"key": "sword", "next": "axe"}, {"key": "shield"}]`},
	{"chain, unknown ref", "byPerk", `[{"key": "sword", "next": "zz"}]`},
	{"own chain, no entry", "byUp", `[{"key": "sword", "next": "axe"}]`},
	{"foreign code, no entry", "byTier", `[{"key": "low", "next": "mid"}]`},
	{"own code, no entry", "byKind", `[{"key": "a", "next": "c"}]`},
	{"code chain, no entry", "byKindUp", `[{"key": "a", "next": "c"}]`},
	{"enum, no entry", "byMood", `[{"key": "calm", "next": "sad"}]`},
	{"coded enum, no entry", "byGrade", `[{"key": "A", "next": "B"}]`},
	{"integer, no entry", "byNum", `[{"key": 40, "next": 41}]`},
	{"string, no entry", "byName", `[{"key": "x", "next": "y"}]`},
}

// BINARY.md §4.9, §5.5, §6.3, CODEGEN.md §5.3, §5.8, §5.9 (CPP-BINREAD round 5): a key is read, held, looked up, compared with its head and found in every form it has, a closed id of another package alone and down chains, a coded id, an enum, an integer, a String; every directed hostile file of each list and the files above give binwire.Verdict's verdict, byte for byte, unknown refs (`noEntry`, `unknownValue`) and repeated keys (`keyRepeat`) among them.
func TestBinReadKeyForms(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("compiles and runs generated C++")
	}
	k := newKeyForms(t)
	for _, name := range keyForms {
		k.add(name+": good", name, k.b.bins[name], nil)
		k.hostile(name, "noEntry")
	}
	for _, f := range keyFormFiles {
		k.notation(f.what, f.value, f.text)
	}
	k.hostile("holder", "keyRepeat", "unknownValue")
	if k.owner == 0 {
		t.Error("no file names a key its owner's list lacks")
	}
	k.run(brSanitize)
}

// keyFormsHeld are the lists a chain ending in an id of lib's items goes through: a reader holds such a key as the closed id of the chain's leaf (BINARY.md §4.9, CODEGEN.md §2.8), binwire's held set naming the list of the outer ref alone.
var keyFormsHeld = []string{"lib.perks", "kd.byItem"}

// keyFormsLists are lib's lists with their keys, which lib's hook resolves a ref of a Vault into.
var keyFormsLists = binwire.Held{"lib.perks": {"shield": true, "sword": true}, "lib.grants": {"low": true, "high": true}}

// The texts of the refusal the Go and C++ readers give (BINARY.md §6; DECISIONS 688): a ref of a class of another package into its owner's list is `noEntry` where a reader holding that list's keys says `unknownValue`.
const (
	keyFormsOwner    = ": lib.Vault."
	keyFormsUnknown  = ": unknown value "
	keyFormsNoEntry  = ": no entry "
	keyFormsHeldTail = " or regenerate the reader"
)

// keyFormsRun is the fixture built, the files its driver reads and binwire.Verdict's verdict on each.
type keyFormsRun struct {
	t     *testing.T
	b     *brProject
	files []brFile
	want  []bindiff.Result
	names []string
	owner int // the verdicts the Go and C++ readers give
}

// newKeyForms builds the fixture.
func newKeyForms(t *testing.T) *keyFormsRun {
	return &keyFormsRun{t: t, b: brSources(t, keyFormsSrc)}
}

// verdict is binwire.Verdict's verdict on file as value, its reader holding lib's items, down a chain too, and extra; or, for a ref of a Vault whose key the id holds and its owner's list lacks, the `noEntry` the Go and C++ readers give.
func (k *keyFormsRun) verdict(value string, file []byte, extra binwire.Held) bindiff.Result {
	k.t.Helper()
	p, v := k.b.value(k.t, k.pkgOf(value), value)
	held := maps.Clone(brHeld(k.b.pkgs, p, extra))
	for _, list := range keyFormsHeld {
		held[list] = held["lib.items"]
	}
	want := brWant(k.t, p, v, file, held)
	maps.Copy(held, keyFormsLists)
	owner := brWant(k.t, p, v, file, held)
	if owner.Err == want.Err || !strings.Contains(owner.Err, keyFormsOwner) || !strings.Contains(owner.Err, keyFormsUnknown) {
		return want
	}
	k.owner++
	owner.Err = strings.TrimSuffix(strings.Replace(owner.Err, keyFormsUnknown, keyFormsNoEntry, 1), keyFormsHeldTail)
	return owner
}

// pkgOf is the package of the fixture value is emitted by.
func (k *keyFormsRun) pkgOf(value string) string {
	if value == "wrap" {
		return "hd"
	}
	return "kd"
}

// add adds file, read as value, and its verdict.
func (k *keyFormsRun) add(name, value string, file []byte, extra binwire.Held) {
	k.t.Helper()
	k.files, k.names = append(k.files, brFile{value, file}), append(k.names, name)
	k.want = append(k.want, k.verdict(value, file, extra))
}

// notation adds the file of value written in the notation as text (bvNode).
func (k *keyFormsRun) notation(what, value, text string) {
	k.t.Helper()
	p, v := k.b.value(k.t, k.pkgOf(value), value)
	k.add(value+": "+what, value, bvFile(k.t, p, v, text), nil)
}

// hostile adds the strict directed hostile set of value's good file, which must hold a file of each of variants.
func (k *keyFormsRun) hostile(value string, variants ...string) {
	k.t.Helper()
	p, v := k.b.value(k.t, k.pkgOf(value), value)
	cases, err := bindiff.Hostile(k.b.bins[value], p, v, nil)
	if err != nil {
		k.t.Fatal(err)
	}
	for _, c := range cases {
		if c.Mode == binwire.Strict {
			k.add(value+": "+c.Name, value, c.File, c.Held)
		}
	}
	for _, name := range variants {
		if !slices.ContainsFunc(cases, func(c bindiff.Case) bool { return c.Want == name }) {
			k.t.Errorf("the hostile set of %s holds no %s file", value, name)
		}
	}
}

// run reads every file with the generated readers, each source with mode's flags, and compares their verdicts.
func (k *keyFormsRun) run(mode []string) {
	k.t.Helper()
	classes := []brClass{{"holder", "kf::kd::Holder"}, {"slot", "kf::kd::Slot"}, {"wrap", "kf::hd::Wrap"}}
	for _, name := range keyForms {
		classes = append(classes, brClass{name, "kf::kd::" + strings.ToUpper(name[:1]) + name[1:]})
	}
	driver := brShowDriver([]string{"hd/hd.gen.h", "kd/kd.gen.h"}, keyFormsFound, classes)
	brCompare(k.t, brRun(k.t, k.b, driver, mode, k.files), k.want, k.names)
}
