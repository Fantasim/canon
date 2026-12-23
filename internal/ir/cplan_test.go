package ir_test

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// cPlanShop holds every type-level construct of the C plan: enums plain, retired, coded and renamed by @c(name:), a record with a refined and an optional renamed field, a variant with a renamed case, a dependent type, constants, a coded and a plain table.
const cPlanShop = `package game.shop

/// A colour.
enum Tone {
  /// Red.
  red
  /// New, a C++ keyword.
  new
  /// Old.
  retired old
}

/// An element.
enum Element @codes(UInt8) {
  /// Fire.
  FIRE = 1
  /// Water.
  WATER = 2
}

/// A tint, renamed in C.
enum Tint @c(name: "Hue") {
  /// Light.
  light @c(name: "Pale")
}

/// A size.
enum Size {
  /// Small.
  small
  /// Large.
  large
}

/// A price.
record Price {
  /// Its gold.
  gold: Int(0..=100)
  /// Its discount.
  discount: Float? @c(name: "Cut")
}

/// An effect.
variant Effect {
  /// Heals.
  heal {
    /// Hit points.
    hp: Int
  }
  /// Buffs.
  buff @c(name: "Boost") {
    /// Its length.
    length: Int?
  }
  /// Nothing.
  nothing
}

/// A fit.
type Fit(s: Size) = match s {
  small => Int
  large => String
}

/// The most.
const MAX_STACK = 99

/// The levels.
const LEVELS = [1, 2]

/// Renamed in C.
@c(name: "R")
const RENAMED = 1

/// An item.
record Item {
  /// Its code.
  code: UInt8 @stable
  /// Its name.
  name: String @stable @c(name: "Label")
}

/// The items.
@c(name: "Goods")
let items: stable table Item = {
  sword { code: 1, name: "Sword" }
  shield { code: 2, name: "Shield" }
}

/// A slot.
record Slot {
  /// Its rank.
  k: Int
}

/// The slots.
let slots: table Slot = {
  one { k: 1 }
}

emit c { out: "@features/shop/c", prefix: "gs" }
`

// cPlanRow is one name of the plan and the rule that fixes it.
type cPlanRow struct {
	rule, got, want string
}

// cPlanRows are the names PlanCNames gives cPlanShop's constructs, each against the CODEGEN.md rule that spells it.
func cPlanRows(p *ir.Package, pl *ir.CNamePlan) []cPlanRow {
	tone, element, tint := cType[*ir.Enum](p, "Tone"), cType[*ir.Enum](p, "Element"), cType[*ir.Enum](p, "Tint")
	price, effect, fit := cType[*ir.Record](p, "Price"), cType[*ir.Variant](p, "Effect"), cType[*ir.Dependent](p, "Fit")
	item, slot := cType[*ir.Record](p, "Item"), cType[*ir.Record](p, "Slot")
	heal, buff := effect.Cases[0], effect.Cases[1]
	gold, discount := price.Fields[0], price.Fields[1]
	bounds := ir.FieldBounds(gold)
	return []cPlanRow{
		{"CN-01: the prefix", pl.Prefix(), "gs"},
		{"CN-08, DECISIONS 743: the include guard, with a prefix not the default", pl.Guard(), "CANON_C_GEN_game_shop_gs_H"},
		{"CN-02: enum", pl.EnumName(tone), "gs_Tone"},
		{"CN-02: member verbatim", pl.Enumerator(tone, tone.Members[0]), "gs_Tone_red"},
		{"CN-02: member escaped as C++'s", pl.Enumerator(tone, tone.Members[1]), "gs_Tone_new_"},
		{"CN-02: count", pl.EnumCount(tone), "gs_kToneCount"},
		{"CS-08: live count", pl.EnumLiveCount(tone), "gs_kToneLiveCount"},
		{"CN-02: helper ToName", pl.Helper(pl.EnumName(tone), cruntime.CToName), "gs_Tone_ToName"},
		{"CN-02: helper LiveMember", pl.Helper(pl.EnumName(tone), cruntime.CLiveMember), "gs_Tone_LiveMember"},
		{"CN-02: helper FromCode", pl.Helper(pl.EnumName(element), cruntime.CFromCode), "gs_Element_FromCode"},
		{"CS-08: code index", pl.EnumOrdinalOfCode(element), "gs_d_ElementOrdinalOfCode"},
		{"CN-10: @c(name:) on an enum", pl.EnumName(tint), "gs_Hue"},
		{"CN-10: @c(name:) on a member", pl.Enumerator(tint, tint.Members[0]), "gs_Hue_Pale"},
		{"CN-10: a count on a renamed enum", pl.EnumCount(tint), "gs_kHueCount"},
		{"CN-02: view", pl.ViewName(price), "gs_PriceView"},
		{"CN-02, CN-10: optional reader of a renamed field", pl.ViewGetter(price, discount), "gs_PriceView_GetCut"},
		{"CN-02: bound constant Min", pl.BoundName(price, gold, bounds[0]), "gs_Price_kGoldMin"},
		{"CN-02: bound constant Max", pl.BoundName(price, gold, bounds[1]), "gs_Price_kGoldMax"},
		{"CN-02: variant view", pl.ViewName(effect), "gs_EffectView"},
		{"CN-02: kind enum", pl.KindName(effect), "gs_EffectKind"},
		{"CN-02: kind member", pl.KindMember(effect, heal), "gs_EffectKind_heal"},
		{"CN-10: kind member of a renamed case", pl.KindMember(effect, buff), "gs_EffectKind_Boost"},
		{"CN-02: case view", pl.ViewName(heal), "gs_EffectHealView"},
		{"CN-10: case view of a renamed case, as C++'s class", pl.ViewName(buff), "gs_BoostView"},
		{"CN-02: optional reader of a case view", pl.ViewGetter(buff, buff.Fields[0]), "gs_BoostView_GetLength"},
		{"CN-02: dependent view", pl.ViewName(fit), "gs_FitView"},
		{"CN-02: branch enum", pl.BranchName(fit), "gs_FitBranch"},
		{"CN-02: branch member", pl.BranchMember(fit, fit.Branches[0]), "gs_FitBranch_small"},
		{"CN-02: id", pl.IDName(item), "gs_ItemId"},
		{"CN-02: id member", pl.IDMember(item, "sword"), "gs_ItemId_sword"},
		{"CS-09: id count", pl.IDCount(slot), "gs_kSlotIdCount"},
		{"CS-09: coded id's code index", pl.IDOrdinalOfCode(item), "gs_d_ItemIdOrdinalOfCode"},
		{"CN-02: constant", pl.ConstName(p.Consts[0]), "gs_MAX_STACK"},
		{"CS-08: list constant Len", pl.Helper(pl.ConstName(p.Consts[1]), cruntime.CLen), "gs_LEVELS_Len"},
		{"CN-10: @c(name:) on a constant", pl.ConstName(p.Consts[2]), "gs_R"},
		{"CN-10: @c(name:) on a field renames its view getter", pl.ViewGetter(item, item.Fields[1]), "gs_ItemView_GetLabel"},
		{"CN-05, DECISIONS 744 (3): FindBy<F> and V from the Canon names, whatever the field's and the value's @c(name:)", pl.FindByName(p.Values[0], item.Fields[1]), "gs_Items_FindByName"},
	}
}

// cType is p's type named name, of type T.
func cType[T ir.Type](p *ir.Package, name string) T {
	var zero T
	for _, t := range p.Types {
		if x, ok := t.(T); ok && strings.HasSuffix(x.QName(), "."+name) {
			return x
		}
	}
	return zero
}

// CODEGEN.md §3.3 CN-01, CN-02, §3.5 CN-08, CN-10, §8a.4 CS-08, CS-09, §8a.6 CS-20, CS-21 (DECISIONS 722): the C plan names every type-level construct of a package with its prefix, the C++ plan's name flattened, @c(name:) renaming the word it flattens; the package's names meet no problem; in baked mode and in types mode alike.
func TestCNamePlan(t *testing.T) {
	w := newWorld(t)
	w.add(t, "game/shop/shop.canon", []byte(cPlanShop))
	pkgs := w.build(t)
	if out := w.findings(t); reFindingCode.MatchString(out) {
		t.Fatalf("findings, want none:\n%s", out)
	}
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "game.shop" })
	if i < 0 {
		t.Fatal("game.shop was not built")
	}
	p := pkgs[i]
	for _, mode := range []ir.Mode{ir.ModeBaked, ir.ModeTypes} {
		e := *p.Emits[0]
		e.Mode = mode
		pl := ir.PlanCNames(p, &e)
		if got := pl.Problems(); len(got) > 0 {
			t.Errorf("mode %v: problems %+v, want none", mode, got)
		}
		for _, row := range cPlanRows(p, pl) {
			if row.got != row.want {
				t.Errorf("mode %v: %s: %q, want %q", mode, row.rule, row.got, row.want)
			}
		}
	}
}

// CODEGEN.md §3.3 CN-02, CN-05, CN-11, §3.5 CN-08, §5.11, §8a.12 CBR-01 (DECISIONS 678, 722, 769, 772, 781 (2)): the words gen/c writes C names from, exported by cruntime, are the spec's spellings; a word renamed here and not in the spec fails.
func TestCWords(t *testing.T) {
	got := []string{
		cruntime.CToName, cruntime.CToWire, cruntime.CFromWire, cruntime.CIsRetired, cruntime.CMember, cruntime.CLiveMember, cruntime.CFromCode, cruntime.CToPosition,
		cruntime.CView, cruntime.CKind, cruntime.CBranch, cruntime.CID,
		cruntime.CLen, cruntime.CAt, cruntime.CReadAt, cruntime.CGet, cruntime.CGetID, cruntime.CFind, cruntime.CFindBy, cruntime.CKey, cruntime.CRetired, cruntime.CRead,
		cruntime.CReadRec, cruntime.CBegin, cruntime.CNext, cruntime.CKeyAt, cruntime.CValueAt, cruntime.CReadValueAt, cruntime.CAtValue, cruntime.CGetKind, cruntime.CAs,
		cruntime.CValue, cruntime.CRow, cruntime.CElem, cruntime.CCell, cruntime.CResult,
		cruntime.CParamEval, cruntime.CParamView, cruntime.CParamRow, cruntime.CParamCells, cruntime.CStampMark, cruntime.CPool,
		cruntime.CMemberAs, cruntime.CMemberKind, cruntime.CMemberBranch, cruntime.CMemberHas,
		cruntime.CParamWire, cruntime.CParamOut, cruntime.CParamCode, cruntime.CParamPos, cruntime.CParamIndex, cruntime.CLocalProbe, cruntime.CLocalAt,
		cruntime.COpen, cruntime.CScratchSize, cruntime.CSnapshot, cruntime.CSnapshotBytes, cruntime.CMemberLen, cruntime.CDefines,
		cruntime.CParamBytes, cruntime.CParamLen, cruntime.CParamScratch, cruntime.CParamScratchBytes, cruntime.CParamNeed, cruntime.CParamErr, cruntime.CParamSnapshot, cruntime.CParamFiles,
	}
	got = append(got, cruntime.ContainerMembers()...)
	want := strings.Fields("ToName ToWire FromWire IsRetired Member LiveMember FromCode ToPosition View Kind Branch Id " +
		"Len At ReadAt Get GetId Find FindBy Key Retired Read ReadRec Begin Next KeyAt ValueAt ReadValueAt AtValue GetKind As " +
		"Value Row Elem Cell Result ev v row cells _L pool as kind branch has_ wire out code p i probe at " +
		"Open ScratchSize Snapshot SnapshotBytes _len Defines bytes len scratch scratch_bytes need err s in b_ head_ rows_ dir_ keys_ key_ends_ key_bytes_ order_ retired_")
	if !slices.Equal(got, want) {
		t.Errorf("C words %v, want %v", got, want)
	}
}

// cIdentOracle is CODEGEN.md §3.5 CN-08's test of a C name, written apart from ir from gen/c/runtime's sets: an identifier, no C23 or C++20 keyword, not beginning with _ and an upper-case letter, holding no __, not beginning with C17 §7.31's library shapes, no name of the C library list.
var cIdentOracle = struct {
	ident, reserved *regexp.Regexp
	words           map[string]bool
}{regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`), regexp.MustCompile(`^(_[A-Z]|E[0-9A-Z]|(is|to|str|mem|wcs)[a-z])|__`), cOracleWords()}

func cOracleWords() map[string]bool {
	out := map[string]bool{}
	for _, list := range [][]string{cruntime.C23Keywords(), cruntime.Cpp20Keywords(), cruntime.CLibrary()} {
		for _, w := range list {
			out[w] = true
		}
	}
	return out
}

func cIdentOK(name string) bool {
	return cIdentOracle.ident.MatchString(name) && !cIdentOracle.reserved.MatchString(name) && !cIdentOracle.words[name]
}

// CODEGEN.md §8a.11 FuzzCIdent, §3.3 CN-02, §3.5 CN-08 (DECISIONS 722): whatever Canon names an enum, its two members and a constant carry, the C plan derives for each a C identifier that is no keyword, reserved name or C library name, or reports the declaration or the type its name is built on (E8011); two members whose escaped names meet (escaping appends _, so new and new_ both give new_) are a collision the plan reports (E8005), so the names it accepts are distinct; it never crashes.
func FuzzCIdent(f *testing.F) {
	for _, seed := range [][3]string{{"Tone", "red", "blue"}, {"E_", "new", "new_"}, {"x", "restrict", "int"}, {"_A", "a__b", "B"}, {"", "1", ""}} {
		f.Add(seed[0], seed[1], seed[2])
	}
	f.Fuzz(func(t *testing.T, typ, a, b string) {
		en := &ir.Enum{Pkg: "a", Name: typ, Members: []*ir.EnumMember{{Name: a}, {Name: b, Index: 1}}}
		c := &ir.Const{Name: b, Type: ir.TypeRef{Kind: types.Int}}
		pl := ir.PlanCNames(&ir.Package{Name: "a", Types: []ir.Type{en}, Consts: []*ir.Const{c}}, &ir.Emit{Target: ir.TargetC, Mode: ir.ModeBaked, CPrefix: "a"})
		problems := pl.Problems()
		reported := func(items ...any) bool {
			return slices.ContainsFunc(problems, func(pr ir.GoNameProblem) bool { return slices.Contains(items, pr.Item) })
		}
		judged := []struct {
			name  string
			items []any
		}{
			{pl.EnumName(en), []any{en}}, {pl.EnumCount(en), []any{en}}, {pl.Helper(pl.EnumName(en), cruntime.CToName), []any{en}},
			{pl.Enumerator(en, en.Members[0]), []any{en.Members[0], en}}, {pl.Enumerator(en, en.Members[1]), []any{en.Members[1], en}},
			{pl.ConstName(c), []any{c}},
		}
		for _, j := range judged {
			if !cIdentOK(j.name) && !reported(j.items...) {
				t.Errorf("%q is no C name and no problem names its declaration: %+v", j.name, problems)
			}
		}
		if a != b && pl.Enumerator(en, en.Members[0]) == pl.Enumerator(en, en.Members[1]) && !reported(en.Members[1], en.Members[0], en) {
			t.Errorf("members %q and %q meet in %q unreported: %+v", a, b, pl.Enumerator(en, en.Members[0]), problems)
		}
	})
}

// cRefusedModeNames is a c emit whose mode word check refuses (E8009), with a pair of enums meeting in every mode and two tables of one record meeting only in baked mode.
const cRefusedModeNames = "package a\n\n/// An enum.\nenum A {\n  /// A member.\n  B_C\n}\n\n/// Another enum.\nenum A_B {\n  /// A member.\n  C\n}\n\n" +
	"/// A tier.\nrecord Tier {\n  /// Its rank.\n  rank: Int\n}\n\n/// The first tiers.\nlet first: table Tier = {\n  one { rank: 1 }\n}\n\n" +
	"/// The second tiers.\nlet second: table Tier = {\n  two { rank: 2 }\n}\n\nemit c { out: \"@features/a/c\", mode: fast }\n"

// CODEGEN.md §3.5 (the C row of a refused mode), DECISIONS 213, 429: under a mode check refuses, a c emit's names are judged by what its baked and types plans share: the enums meeting in a_A_B_C meet in both (E8005), the two tables of one record meet in a_TierId only in baked mode, types declaring no id for a table without a code, so no idType is reported.
func TestCNamesUnderRefusedMode(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(cRefusedModeNames))
	w.build(t)
	out := w.findings(t)
	got := cCodesOf(out)
	if want := []diag.Code{diag.E8005.Def().Code, diag.E8009.Def().Code}; !slices.Equal(got, want) || !strings.Contains(out, "a_A_B_C") {
		t.Errorf("codes %v, want %v with a_A_B_C:\n%s", got, want, out)
	}
	if strings.Contains(out, "a_TierId") {
		t.Errorf("an id only baked mode declares is judged under a refused mode:\n%s", out)
	}
}

// cCodesOf are the codes of findings out, each once, sorted.
func cCodesOf(out string) []diag.Code {
	var got []diag.Code
	for _, m := range reFindingCode.FindAllStringSubmatch(out, -1) {
		if c := diag.Code(m[1]); !slices.Contains(got, c) {
			got = append(got, c)
		}
	}
	slices.Sort(got)
	return got
}

// cLevelDefine is package %s with an @cpp(defines:) enum whose member level is an identifier of canon_c_bin.h, and a c emit of options %s.
const cLevelDefine = "package %s\n\n/// Words the defines keep.\nenum Word @cpp(defines: \"\") {\n  /// A level.\n  level\n}\n\nemit c { out: \"@features/%[1]s/c\"%[2]s }\n"

// cHeaderEnum is package %s with an enum whose member under prefix CANON is spelled as canon_c_bin.h's CANON_BIN_OK, and a c emit of options %s.
const cHeaderEnum = "package %s\n\n/// A result.\nenum BIN {\n  /// Fine.\n  OK\n}\n\nemit c { out: \"@features/%[1]s/c\"%[2]s }\n"

// CODEGEN.md §3.5 (the C row of a refused mode), DECISIONS 779 (2), (5): data is one of the modes a refused mode's names are judged by, and another package's data emit counts in each: the define level, which two packages write (E8005 `define`) under baked and types alone, is no name every plan of a declares, a data plan holding it for canon_c_bin.h; and CANON_BIN_OK meets that header's in every mode beside a data emit, in data mode alone without one.
func TestCNamesUnderRefusedModeHoldData(t *testing.T) {
	refused, meet := diag.E8009.Def().Code, diag.E8005.Def().Code
	level, header := fmt.Sprintf(cLevelDefine, "b", ""), func(mode string) string { return fmt.Sprintf(cHeaderEnum, "b", mode) }
	for _, row := range []struct {
		name, a, b string
		want       []diag.Code
	}{
		{"a define a data plan refuses", fmt.Sprintf(cLevelDefine, "a", ", mode: fast"), level, []diag.Code{refused}},
		{"the define in baked mode", fmt.Sprintf(cLevelDefine, "a", ""), level, []diag.Code{meet}},
		{"a header name beside a data emit", fmt.Sprintf(cHeaderEnum, "a", ", mode: fast, prefix: \"CANON\""), header(", mode: data"), []diag.Code{meet, refused}},
		{"a header name with none", fmt.Sprintf(cHeaderEnum, "a", ", mode: fast, prefix: \"CANON\""), header(""), []diag.Code{refused}},
	} {
		t.Run(row.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "a/a.canon", []byte(row.a))
			w.add(t, "b/b.canon", []byte(row.b))
			w.build(t)
			if out := w.findings(t); !slices.Equal(cCodesOf(out), row.want) {
				t.Errorf("codes %v, want %v:\n%s", cCodesOf(out), row.want, out)
			}
		})
	}
}

// cTwoEmits is package a with two emits c, its default prefix a and the prefix q, which one program may link together (CODEGEN.md §8a.1 CS-03), and an @cpp(defines:) enum both emits write the same defines header for.
const cTwoEmits = "package a\n\n/// A colour.\nenum Tone @cpp(defines: \"D_\") {\n  /// Red.\n  red\n}\n\n" +
	"emit c { out: \"@features/a/c\" }\nemit c { out: \"@binary_web/a/c\", prefix: \"q\" }\n"

// CODEGEN.md §3.5 CN-08, §8a.1 CS-03 (DECISIONS 743): an emit's include guard carries its prefix when it is not the default, so two emits c of one package give CANON_C_GEN_a_H and CANON_C_GEN_a_q_H, which meet nowhere, and both emits' defines header writes D_red, the same bytes, not judged against itself: no finding; one guard for both would skip the second header in a translation unit including both.
func TestCGuardsOfTwoEmits(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(cTwoEmits))
	pkgs := w.build(t)
	if out := w.findings(t); reFindingCode.MatchString(out) {
		t.Fatalf("findings, want none:\n%s", out)
	}
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "a" })
	if i < 0 {
		t.Fatal("a was not built")
	}
	var got []string
	for _, e := range pkgs[i].Emits {
		got = append(got, ir.PlanCNames(pkgs[i], e).Guard())
	}
	if want := []string{"CANON_C_GEN_a_H", "CANON_C_GEN_a_q_H"}; !slices.Equal(got, want) {
		t.Errorf("guards %v, want %v", got, want)
	}
}

// cAskedHost is the world, recording each value stage E asks for.
type cAskedHost struct {
	*world
	asked []string
}

func (h *cAskedHost) Value(ctx context.Context, pkg, name string) (value.Value, bool) {
	h.asked = append(h.asked, pkg+"."+name)
	return h.world.Value(ctx, pkg, name)
}

// cUnselectedTable is package c, which a run selecting a alone leaves out: a coded table, whose id the C scope would hold, and an emit c (cut off for the case without one).
const cUnselectedTable = "package c\n\n/// A kind.\nrecord Kind {\n  /// Its code.\n  code: UInt8 @stable\n}\n\n" +
	"/// The kinds.\nlet loaded: stable table Kind = {\n  one { code: 1 }\n}\n\nemit c { out: \"@features/c/c\" }\n"

// CODEGEN.md §3.5 CN-08, DECISIONS 744 (1): a build whose selection has no emit c plans nothing for C, so it asks no value of a package it did not select (a load there may be unsupported, EVALUATION.md §2.1); with one, an unselected package's ids come from its written entries (E8005_cPrefix_5).
func TestCNamesAskNoValueWithoutCEmit(t *testing.T) {
	withoutEmit, _, _ := strings.Cut(cUnselectedTable, "emit c")
	for _, c := range []string{cUnselectedTable, withoutEmit} {
		w := newWorld(t)
		w.add(t, "a/a.canon", []byte("package a\n\n/// A colour.\nenum Tone {\n  /// Red.\n  red\n}\n"))
		w.add(t, "c/c.canon", []byte(c))
		w.check(t)
		h := &cAskedHost{world: w}
		ir.Build(context.Background(), ir.Input{Program: w.prog, Project: w.proj, Bags: w.bags, Host: h, Fold: folder{}, Selected: []string{"a"}})
		if slices.ContainsFunc(h.asked, func(k string) bool { return strings.HasPrefix(k, "c.") }) {
			t.Errorf("c with an emit c %v: values asked of the unselected package: %v", c == cUnselectedTable, h.asked)
		}
	}
}
