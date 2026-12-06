package ir_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// fpText is the canon-fp text of c, failing the test when it has none.
func fpText(t *testing.T, c fpCase) string {
	t.Helper()
	text, err := ir.Fingerprint(&c.root, c.fns)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// fpLines is a canon-fp v2 text of lines, each ended by LF.
func fpLines(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// FINGERPRINT.md §4.2, §4.5 (DECISIONS 621): an id block lists its members by code ascending, retired included, whatever the entry order; the code type is its head.
func TestFingerprintIDBlockByCode(t *testing.T) {
	c := vectorBadges()
	c.root.Coded.Keys = []string{"champion", "pioneer", "founder", "veteran"}
	c.root.Coded.Codes = []int64{7, 3, 1, 2}
	c.root.Coded.Retired = []bool{false, true, false, false}
	want := fpLines("canon-fp v2", "root table(@0,@1)", "type @0 record params=0",
		`  field ["code"] UInt16 opt=0 none=- unit=- enc=-`, `  field ["label"] String opt=0 none=- unit=- enc=-`,
		`  field ["fame"] Int opt=0 none=- unit=- enc=-`, "type @1 id codes=UInt16",
		`  member "founder" code=1`, `  member "veteran" code=2`, `  member "pioneer" code=3`, `  member "champion" code=7`)
	if got := fpText(t, c); got != want {
		t.Errorf("Fingerprint:\n%s\nwant:\n%s", got, want)
	}
	if got := c.root.Coded.Keys; !slices.Equal(got, []string{"champion", "pioneer", "founder", "veteran"}) {
		t.Errorf("Fingerprint reordered the IDSet: %v", got)
	}
}

// FINGERPRINT.md §5 (DECISIONS 621): moving entries to other files and reordering them (both change only the entry order) or retiring one keep the hash; adding an entry or changing the code type changes it.
func TestFingerprintCodedChanges(t *testing.T) {
	hash := func(c fpCase) string {
		id, err := ir.Schema(c.pkg, c.value, &c.root, c.fns)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	want := hash(vectorBadges())
	edits := []struct {
		name    string
		edit    func(s *ir.IDSet)
		changes bool
	}{
		{"move pioneer to another file, last", func(s *ir.IDSet) {
			s.Keys, s.Codes, s.Retired = []string{"founder", "veteran", "champion", "pioneer"}, []int64{1, 2, 7, 3}, []bool{false, false, false, true}
		}, false},
		{"reverse the entries", func(s *ir.IDSet) {
			slices.Reverse(s.Keys)
			slices.Reverse(s.Codes)
			slices.Reverse(s.Retired)
		}, false},
		{"retire veteran", func(s *ir.IDSet) { s.Retired[1] = true }, false},
		{"add an entry", func(s *ir.IDSet) {
			s.Keys, s.Codes, s.Retired = append(s.Keys, "legend"), append(s.Codes, 9), append(s.Retired, false)
		}, true},
		{"UInt16 → UInt32", func(s *ir.IDSet) { s.Bits = 32 }, true},
		{"UInt16 → Int16", func(s *ir.IDSet) { s.Signed = true }, true},
	}
	for _, e := range edits {
		c := vectorBadges()
		e.edit(c.root.Coded)
		if got := hash(c); (got != want) != e.changes {
			t.Errorf("%s: %s, base %s", e.name, got, want)
		}
	}
}

// FINGERPRINT.md §4.3 (DECISIONS 621): a coded table's id is numbered at its first meeting in the pre-order walk; `table(T,@N)` walks T first, so a ref inside T numbers the id there, before the types T meets after it.
func TestFingerprintIDAtFirstRef(t *testing.T) {
	set := badgesSet()
	tone := enumOf("a", "Tone", "warm")
	badge := &ir.Record{Pkg: "a", Name: "Badge", Fields: []*ir.Field{fld(codedRef(set), "next"), fld(named(tone), "tone")}}
	elem := named(badge)
	c := fpCase{"a", "badges", ir.TypeRef{Kind: types.Table, Elem: &elem, Coded: set}, nil}
	want := fpLines("canon-fp v2", "root table(@0,@1)", "type @0 record params=0",
		`  field ["next"] ref(@1) opt=0 none=- unit=- enc=-`, `  field ["tone"] @2 opt=0 none=- unit=- enc=-`,
		"type @1 id codes=UInt16", `  member "founder" code=1`, `  member "veteran" code=2`, `  member "pioneer" code=3`,
		`  member "champion" code=7`, "type @2 enum wire=string codes=-", `  member "warm" code=-`)
	if got := fpText(t, c); got != want {
		t.Errorf("Fingerprint:\n%s\nwant:\n%s", got, want)
	}
}

// FINGERPRINT.md §4.4, §4.5 (DECISIONS 621): a `$` function's and a package function's domain that is a ref into a coded table is ref(@N), and so is a dependent map's domain; a table met again by another IDSet pointer of the same let shares its block.
func TestFingerprintCodedDomains(t *testing.T) {
	tiers := &ir.IDSet{Table: "a.tiers", Bits: 8, Keys: []string{"gold"}, Codes: []int64{9}, Retired: []bool{false}}
	again := &ir.IDSet{Table: "a.tiers", Bits: 8, Keys: []string{"gold"}, Codes: []int64{9}, Retired: []bool{false}}
	key, value := codedRef(again), integer()
	pick := &ir.Record{Pkg: "a", Name: "Pick", Fields: []*ir.Field{
		fld(ir.TypeRef{Kind: types.DepMap, Key: &key, Elem: &value}, "weights"),
	}, Methods: []*ir.ExportFn{{Name: "likes", Kind: ir.FnLookup, Params: []*ir.Param{{Name: "t", Type: codedRef(tiers)}}, Result: boolean()}}}
	rank := &ir.ExportFn{Name: "rank", Kind: ir.FnLookup, Params: []*ir.Param{{Name: "t", Type: codedRef(tiers)}}, Result: integer()}
	c := fpCase{"a", "picks", listOf(named(pick)), []*ir.ExportFn{rank}}
	want := fpLines("canon-fp v2", "root list(@0)", `fn "rank" map(ref(@1),Int)`, "type @0 record params=0",
		`  field ["weights"] map(ref(@1),Int) opt=0 none=- unit=- enc=-`, `  fn "$likes" map(ref(@1),Bool)`,
		"type @1 id codes=UInt8", `  member "gold" code=9`)
	if got := fpText(t, c); got != want {
		t.Errorf("Fingerprint:\n%s\nwant:\n%s", got, want)
	}
}

// FINGERPRINT.md §4.4 (DECISIONS 621, adjudication A18): a local coded table has no id, so it is table(T) and a ref into it ref(String); an empty coded table is table(T,@N) with an id head and no member line.
func TestFingerprintLocalAndEmptyCoded(t *testing.T) {
	local := vectorBadges()
	local.root.Coded = nil
	if got := fpText(t, local); !strings.HasPrefix(got, "canon-fp v2\nroot table(@0)\n") || strings.Contains(got, " id codes=") {
		t.Errorf("a local coded table:\n%s", got)
	}
	refs := fpCase{"a", "rewards", listOf(named(&ir.Record{Pkg: "a", Name: "R", Fields: []*ir.Field{fld(refString(), "badge")}})), nil}
	if got := fpText(t, refs); !strings.Contains(got, `field ["badge"] ref(String) `) {
		t.Errorf("a ref into a local coded table:\n%s", got)
	}
	empty := vectorBadges()
	empty.root.Coded = &ir.IDSet{Table: "features.ids.badges", Bits: 16}
	got := fpText(t, empty)
	if !strings.HasPrefix(got, "canon-fp v2\nroot table(@0,@1)\n") || !strings.HasSuffix(got, "\ntype @1 id codes=UInt16\n") {
		t.Errorf("an empty coded table:\n%s", got)
	}
}

// FINGERPRINT.md §4 (DECISIONS 621): an id whose code type has no integer name, or whose keys and codes differ in number, has no canon-fp form.
func TestFingerprintBadIDSet(t *testing.T) {
	bad := []*ir.IDSet{
		{Table: "a.t", Bits: 12, Keys: []string{"x"}, Codes: []int64{1}, Retired: []bool{false}},
		{Table: "a.t", Bits: 8, Keys: []string{"x", "y"}, Codes: []int64{1}, Retired: []bool{false}},
	}
	for i, set := range bad {
		c := vectorBadges()
		c.root.Coded = set
		if _, err := ir.Fingerprint(&c.root, nil); err == nil {
			t.Errorf("IDSet %d: no error", i)
		}
	}
}

// FINGERPRINT.md §4.3-§4.5 (DECISIONS 621, adjudication A18), through stage E: a value's refs into a public coded table, a list element and a dependent map's domain included, print one id block of its codes ascending (its entries are 9, 5, 3); a ref into a local coded table prints ref(String); another package's ref into the table prints the same block.
func TestFingerprintCodedStage(t *testing.T) {
	pkgs := codedWorld(t)
	id := []string{"type @1 id codes=UInt8", `  member "silver" code=3`, `  member "bronze" code=5`, `  member "gold" code=9`}
	cases := []struct {
		pkg, value string
		want       string
	}{
		{"a", "tiers", fpLines(append([]string{"canon-fp v2", "root table(@0,@1)", "type @0 record params=0",
			`  field ["code"] UInt8 opt=0 none=- unit=- enc=-`, `  field ["label"] String opt=0 none=- unit=- enc=-`}, id...)...)},
		{"a", "pick", fpLines(append([]string{"canon-fp v2", "root @0", "type @0 record params=0",
			`  field ["tier"] ref(@1) opt=0 none=- unit=- enc=-`, `  field ["weights"] map(ref(@1),Int) opt=0 none=- unit=- enc=-`,
			`  field ["order"] list(ref(@1)) opt=0 none=- unit=- enc=-`, `  field ["rung"] ref(String) opt=0 none=- unit=- enc=-`}, id...)...)},
		{"b", "choice", fpLines(append([]string{"canon-fp v2", "root @0", "type @0 record params=0",
			`  field ["tier"] ref(@1) opt=0 none=- unit=- enc=-`}, id...)...)},
	}
	all := []*ir.Package{pkgs["a"], pkgs["b"]}
	for _, c := range cases {
		v := valueOf(all, c.pkg, c.value)
		if v == nil {
			t.Errorf("no value %s.%s", c.pkg, c.value)
			continue
		}
		if got, err := ir.Fingerprint(&v.Type, nil); err != nil || string(got) != c.want {
			t.Errorf("%s.%s: %v\n%s\nwant:\n%s", c.pkg, c.value, err, got, c.want)
		}
	}
}
