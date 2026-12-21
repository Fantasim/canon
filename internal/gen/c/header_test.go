package cgen_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// headerOf is the header a fixture package's emit c writes.
func headerOf(t *testing.T, name string) string {
	t.Helper()
	p := fixturePackage(t, name)
	return fileOf(t, generate(t, subject{p, cEmit(p)}), ".gen.h")
}

// wantLines holds every line of want in text, each in order after the one before.
func wantLines(t *testing.T, text string, want ...string) {
	t.Helper()
	at := 0
	for _, w := range want {
		i := strings.Index(text[at:], w+"\n")
		if i < 0 {
			t.Errorf("no line %q after offset %d in:\n%s", w, at, text)
			return
		}
		at += i + len(w)
	}
}

// CODEGEN.md §8a.4 CS-08: an enum is a typedef'd C enum with C++'s values (positions, or codes under @codes), its count, and its live count when a member is retired; a code outside int32_t, or no member (log-2026-12-21), gives a typedef of the code type (uint8_t for positions) and one INT64_C macro per member; docs go on the type and on the member (§2.6).
func TestEnums(t *testing.T) {
	h := headerOf(t, "enums")
	wantLines(t, h,
		"/// How rare an item is.", "typedef enum enums_Rarity {", "    /// The usual.", "    enums_Rarity_common = 0,",
		"    enums_Rarity_fine = 1,", "    enums_Rarity_rare = 2", "} enums_Rarity;", "enum { enums_kRarityCount = 3 };",
		"typedef enum enums_Status {", "    enums_Status_legacy = 1,", "} enums_Status;", "enum { enums_kStatusCount = 3 };",
		"enum { enums_kStatusLiveCount = 2 };",
		"    enums_Element_WIND = 4", "enum { enums_kElementCount = 3 };",
		"typedef int64_t enums_Wide;", "#define enums_Wide_low INT64_C(-9223372036854775807)",
		"#define enums_Wide_under INT64_C(-3000000000)", "#define enums_Wide_top INT64_C(9223372036854775807)",
		"enum { enums_kWideCount = 5 };",
		"typedef uint32_t enums_Flags32;", "#define enums_Flags32_large INT64_C(4000000000)",
		"/// An enum of no member: a typedef of the narrowest position type.", "typedef uint8_t enums_Nothing;", "enum { enums_kNothingCount = 0 };",
		"typedef uint16_t enums_Spare;", "enum { enums_kSpareCount = 0 };",
	)
	if strings.Contains(h, "enums_kElementLiveCount") {
		t.Error("an enum without a retired member has a live count")
	}
}

// CODEGEN.md §8a.4 CS-08, §5.5, §5.6, DECISIONS 744 (4): a variant's kind enum and a dependent type's branch enum hold their cases and branches at their ordinals, with no count; a fieldless case's doc goes on its member, a case with fields' on its view (§2.6).
func TestKindAndBranchEnums(t *testing.T) {
	h := headerOf(t, "enums")
	wantLines(t, h,
		"typedef enum enums_EffectKind {", "    enums_EffectKind_heal = 0,", "    enums_EffectKind_buff = 1,",
		"    /// Does nothing.", "    enums_EffectKind_nothing = 2", "} enums_EffectKind;",
		"typedef enum enums_TargetBranch {", "    enums_TargetBranch_common = 0,", "    enums_TargetBranch_fine = 1,",
		"    enums_TargetBranch_rare = 2", "} enums_TargetBranch;",
	)
	wantLines(t, h, "/// Restores hit points.", "typedef struct enums_EffectHealView {")
	for _, absent := range []string{"enums_kEffectKindCount", "    /// Restores hit points.", "enums_kTargetBranchCount"} {
		if strings.Contains(h, absent) {
			t.Errorf("the header holds %q", absent)
		}
	}
}

// CODEGEN.md §8a.4 CS-09, §2.5 T15c: in types mode a coded table's id is the enum of its codes, retired keys included, with its count and T15c's text; a code outside int32_t, or no entry (log-2026-12-21), takes the typedef form; a table that is not coded has no id at all (its id is a canon_str key).
func TestTypesModeIDs(t *testing.T) {
	h := headerOf(t, "ids")
	wantLines(t, h,
		"/// The key of an entry of badges. The value is the entry's code, which stays when entry files move; its position is ids_BadgeId_ToPosition(id).",
		"typedef enum ids_BadgeId {", "    ids_BadgeId_founder = 1,", "    ids_BadgeId_pioneer = 3,",
		"    ids_BadgeId_champion = 7", "} ids_BadgeId;", "enum { ids_kBadgeIdCount = 4 };",
		"typedef int64_t ids_AccountId;", "#define ids_AccountId_root INT64_C(5000000000)", "#define ids_AccountId_guest INT64_C(-1)",
		"enum { ids_kAccountIdCount = 2 };",
		"typedef uint8_t ids_SlotId;", "enum { ids_kSlotIdCount = 0 };",
	)
	if strings.Contains(h, "ZoneId") {
		t.Error("a table that is not coded has an id enum in types mode")
	}
}

// CODEGEN.md §8a.4 CS-09, §2.5 T15: in a baked emit a public table's id is the enum of its entry positions, with its count and T15's C text.
func TestBakedIDs(t *testing.T) {
	p := fixturePackage(t, "ids")
	e := *cEmit(p)
	e.Mode = ir.ModeBaked
	h := fileOf(t, generate(t, subject{p, &e}), ".gen.h")
	wantLines(t, h,
		"typedef enum ids_BadgeId {", "    ids_BadgeId_founder = 1,",
		"/// The key of an entry of zones. Store or send ids_ZoneId_ToWire(id): the value is a position, not an id, and changes when entry files move.",
		"typedef enum ids_ZoneId {", "    ids_ZoneId_north = 0,", "    ids_ZoneId_south = 1", "} ids_ZoneId;", "enum { ids_kZoneIdCount = 2 };",
	)
}

// CODEGEN.md §5.15 T19, §8a.4 CS-08: a bound constant is a macro pfx_<T>_k<F>Min, Max or End with T19's text: an Int or a length INT64_C, a Float a binary64 hex float, a Duration its milliseconds.
func TestBoundConstants(t *testing.T) {
	h := headerOf(t, "enums")
	wantLines(t, h,
		"/// Lower bound of hp, from its refinement 0..=999.", "#define enums_EffectHeal_kHpMin INT64_C(0)",
		"#define enums_EffectHeal_kHpMax INT64_C(999)",
		"/// Upper bound of gold, from its refinement 0..=1000000.", "#define enums_Price_kGoldMax INT64_C(1000000)",
		"#define enums_Price_kDiscountMin 0x0p+0", "#define enums_Price_kDiscountEnd 0x1p+0",
		"#define enums_Price_kCooldownMin INT64_C(1000)", "#define enums_Price_kCooldownMax INT64_C(3600000)",
	)
}

// CODEGEN.md §2.7 (C): a header declares constants, then enums (declared, kind, branch), then ids, then the types' bound constants; §2.6 (C, CN-07): a doc with a line ending in a backslash is a block comment whose delimiters are split, and ??/ is written ?\?/ in both forms.
func TestOrderAndDocs(t *testing.T) {
	h := headerOf(t, "enums")
	order := []string{"typedef enum enums_Rarity", "typedef enum enums_EffectKind", "typedef enum enums_TargetBranch", "#define enums_Price_kGoldMin"}
	at := 0
	for _, w := range order {
		i := strings.Index(h, w)
		if i < at {
			t.Errorf("%q is out of order", w)
		}
		at = i
	}
	wantLines(t, headerOf(t, "consts"),
		"/**", " * A doc line ending in a backslash \\", " * so the comment is a block, holding *\\/ and /\\* and ?\\?/ safely.", " */",
		"#define consts_SPLICED INT64_C(1)", "/// A doc holding */ on a plain line and ?\\?/ too.",
	)
}

// CODEGEN.md §8a.6 CS-20, CS-21, §8a.3 CS-04 rule 1, log-2026-12-21 (an empty record has no view): each record, variant and dependent type has its view with its type stamp object; members of the getters' C types ordered by alignment (8, 4, 2, 1, declaration order within), an optional member <f>_ with its presence bit in has_ read by View_Get<F>; a variant's union of its case views beside its kind; a dependent type's union of its branches beside its branch.
func TestViews(t *testing.T) {
	h := headerOf(t, "enums")
	wantLines(t, h,
		"typedef struct enums_EffectHealView {", "    int64_t hp;", "} enums_EffectHealView;",
		"typedef struct enums_EffectBuffView {", "    int64_t length;", "    enums_Element element;", "} enums_EffectBuffView;",
		"typedef struct enums_EffectView {", "    union {", "        enums_EffectHealView heal;", "        enums_EffectBuffView buff;", "    } as;",
		"    enums_EffectKind kind;", "} enums_EffectView;",
		"typedef struct enums_TargetView {", "        int64_t common;", "        canon_str fine;", "        bool rare;", "    enums_TargetBranch branch;",
		"typedef struct enums_PriceView {", "    int64_t gold;", "    double discount_;", "    canon_str label;", "    canon_list tags;",
		"    int64_t cooldown;", "    uint8_t has_[1];", "} enums_PriceView;",
		"static inline bool enums_PriceView_GetDiscount(const enums_PriceView *view, double *out) {",
		"    return (view->has_[0] & 1u) != 0u;",
	)
	wantLines(t, h, "/// A record holding an empty one: no member for it.", "typedef struct enums_HolderView {", "    /// A count.", "    int64_t n;", "} enums_HolderView;")
	if strings.Contains(h, "enums_EmptyView") {
		t.Error("an empty record has a view (log-2026-12-21)")
	}
	for _, stamp := range []string{"enums_d_EffectView_L", "enums_d_TargetView_L", "enums_d_PriceView_L"} {
		if !strings.Contains(h, "extern const unsigned char "+stamp) {
			t.Errorf("no type stamp object %s…", stamp)
		}
	}
	for _, s := range subjects(t) {
		if s.p.Name == "resource.vocab" { // DECISIONS 747 (3): a define arm's value beside its key
			wantLines(t, fileOf(t, generate(t, s), ".gen.h"), "typedef struct resource_vocab_ParamView {", "        canon_str monster;", "    } as;",
				"    int64_t monsterValue;", "    resource_vocab_ParamBranch branch;")
		}
		if s.p.Name == "features.ids" {
			wantLines(t, fileOf(t, generate(t, s), ".gen.h"), "typedef struct features_ids_RewardView {", "    int64_t count;", "    features_ids_BadgeId badge;")
		}
	}
}
