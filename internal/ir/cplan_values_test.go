package ir_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/testkit/golden"
)

// cPlanDeck holds every value-level construct of the C plan: a table renamed in C whose record nests a record, a list, a list of lists, a variant, a dependent field, an optional field renamed in C, a recursive class met at an optional field, a keyword field, a stored result and a finite method; a list whose rows are a recursive class; a scalar value; a coded table; a lookup with a structured result, a precomputed scalar renamed in C and a precomputed record.
const cPlanDeck = `package game.deck

/// A suit.
enum Suit {
  /// Hearts.
  hearts
  /// Spades.
  spades
}

/// A size.
enum Size {
  /// Small.
  small
  /// Large.
  large
}

/// A fit.
type Fit(s: Size) = match s {
  small => Int
  large => String
}

/// A cost.
record Cost {
  /// Its gold.
  gold: Int
}

/// An effect.
variant Effect {
  /// Heals.
  heal {
    /// Hit points.
    hp: Int
  }
  /// Nothing.
  nothing
}

/// A foe: a dependent type with a define-ref arm.
type Foe(s: Size) = match s {
  small => ref monsters
  large => Int
}

/// The monsters.
local let monsters = load.defines("@features/game/deck/monsters.h")

/// A node, recursive through a list.
record Node {
  /// Its label.
  label: String
  /// Its children.
  kids: [Node] = []
}

/// A card.
record Card {
  /// Its suit.
  suit: Suit
  /// Its cost, nested.
  cost: Cost
  /// Its tags.
  tags: [String]
  /// Its grid, a list of lists.
  grid: [[Int]]
  /// Its effect.
  effect: Effect
  /// Its size.
  size: Size
  /// Its fit.
  fit: Fit(size)
  /// Its fits, a list of dependent values.
  fits: [Fit(size)]
  /// Its monster, a define ref.
  monster: ref monsters
  /// Its foe, a dependent value with a define-ref arm.
  foe: Foe(size)
  /// Gone, a Never? field.
  gone: Never?
  /// Its hand, a keyed list.
  hand: [Cost] keyed by gold
  /// Its rows, a table field.
  rows: table Cost
  /// Its bonus, renamed in C.
  bonus: Int? @c(name: "Extra")
  /// Its tree, a recursive class met at an optional field.
  tree: Node?
  /// A C keyword.
  new: Int
  /// A C keyword, optional.
  default: Int?
  /// Its gold if any, an optional stored result.
  export fn maybeGold(self) -> Int? { return none }
  /// An optional stored result of a C library name.
  export fn floor(self) -> Int? { return none }
  /// Its worth, stored.
  export fn worth(self) -> Int { return cost.gold * 2 }
  /// Its price for a suit, a finite method.
  export fn priceFor(self, s: Suit) -> Int {
    return match s {
      hearts => cost.gold
      spades => cost.gold + 1
    }
  }
}

/// The cards, renamed in C.
@c(name: "Deck")
let cards: table Card = {
  ace { suit: hearts, cost: { gold: 1 }, tags: ["a"], grid: [[1]], effect: heal { hp: 2 }, size: small, fit: 3, fits: [1], monster: "M", foe: "M", hand: [{ gold: 1 }], rows: { x { gold: 2 } }, bonus: 4, tree: { label: "r", kids: [{ label: "k" }] }, new: 1 }
}

/// Roots, whose rows are a recursive class.
let roots: [Node] = [{ label: "x" }]

/// Prices, a root map of records.
let prices: {Suit: Cost} = { hearts: { gold: 1 } }

/// A limit.
let limit: Int = 3

/// A seat, found by its code.
record Seat {
  /// Its code.
  code: UInt8 @stable
}

/// The seats, a coded table.
let seats: stable table Seat = {
  north { code: 4 }
}

/// A cost by suit: a lookup with a structured result.
export fn costOf(s: Suit) -> Cost {
  return match s {
    hearts => { gold: 1 }
    spades => { gold: 2 }
  }
}

/// A precomputed scalar, renamed in C.
@c(name: "Total")
export fn total() -> Int { return 3 }

/// A precomputed record, renamed in C.
@c(name: "Start")
export fn origin() -> Cost { return { gold: 0 } }

/// A precomputed optional recursive class.
export fn top() -> Node? { return { label: "t" } }

/// A lookup with a list result.
export fn tagsOf(s: Suit) -> [Int] {
  return match s {
    hearts => [1]
    spades => []
  }
}

emit c { out: "@features/deck/c", prefix: "gd" }
`

// cDeck is cPlanDeck's IR and its C plan.
type cDeck struct {
	p  *ir.Package
	pl *ir.CNamePlan
}

func (d cDeck) value(name string) *ir.Value {
	return d.p.Values[slices.IndexFunc(d.p.Values, func(v *ir.Value) bool { return v.Name == name })]
}

func (d cDeck) fn(name string) *ir.ExportFn {
	return d.p.Fns[slices.IndexFunc(d.p.Fns, func(f *ir.ExportFn) bool { return f.Name == name })]
}

// cValueRows are the value-level names PlanCNames gives cPlanDeck, each against the CODEGEN.md rule that spells it.
func cValueRows(d cDeck) []cPlanRow {
	pl, cards := d.pl, d.value("cards")
	card, node := cType[*ir.Record](d.p, "Card"), cType[*ir.Record](d.p, "Node")
	f := func(name string) *ir.Field {
		return card.Fields[slices.IndexFunc(card.Fields, func(f *ir.Field) bool { return f.Name == name })]
	}
	effect, fit := cType[*ir.Variant](d.p, "Effect"), cType[*ir.Dependent](d.p, "Fit")
	cost := cType[*ir.Record](d.p, "Cost")
	nodeSeg := pl.SegmentPosition(pl.RootPosition(cards), &cards.Type, node)
	top, tagsOf := d.fn("top"), d.fn("tagsOf")
	foe := cType[*ir.Dependent](d.p, "Foe")
	return []cPlanRow{
		{"CN-03, DECISIONS 744 (3): container from the Canon name", pl.Container(cards), "gd_Cards"},
		{"CN-03, CN-10: acquisition renamed by @c(name:)", pl.Acquire(cards), "gd_GetDeck"},
		{"CN-03: stamp object", pl.Stamped(pl.Container(cards), "0123456789abcdef"), "gd_d_Cards_L0123456789abcdef"},
		{"CN-03: array", pl.Stamped(pl.ArrayStem(pl.Container(cards), 3), "0123456789abcdef"), "gd_d_Cards_3_L0123456789abcdef"},
		{"CN-03, CL-15, DECISIONS 747 (2): the pool, one per package", pl.Pool(), "gd_d_game_deck_pool"},
		{"CN-03, CS-10: a scalar value's accessor", pl.Acquire(d.value("limit")), "gd_GetLimit"},
		{"CN-04, CS-06: root row type", pl.Row(pl.RootPosition(cards)), "gd_CardsRow"},
		{"CN-05, CS-10: Len", pl.Accessor(pl.RootPosition(cards), cruntime.CLen), "gd_Cards_Len"},
		{"CN-05, CS-10: Get by id", pl.Accessor(pl.RootPosition(cards), cruntime.CGet), "gd_Cards_Get"},
		{"CN-05, CS-10: GetId", pl.Accessor(pl.RootPosition(cards), cruntime.CGetID), "gd_Cards_GetId"},
		{"CN-05, CS-10: Read", pl.Accessor(pl.RootPosition(cards), cruntime.CRead), "gd_Cards_Read"},
		{"CN-05, CS-11: field getter", pl.Getter("Cards", f("suit"), ""), "gd_Cards_GetSuit"},
		{"CN-05, CN-10: getter of a field renamed by @c(name:)", pl.Getter("Cards", f("bonus"), ""), "gd_Cards_GetExtra"},
		{"CN-04, CS-12: nested record position's row type", pl.Row(pl.FieldPosition("Cards", f("cost"))), "gd_Cards_CostRow"},
		{"CN-04, CS-12: nested record's field getter", pl.Getter(pl.FieldPosition("Cards", f("cost")), cost.Fields[0], ""), "gd_Cards_Cost_GetGold"},
		{"CN-04, CS-14: a list field's Len", pl.Accessor(pl.FieldPosition("Cards", f("tags")), cruntime.CLen), "gd_Cards_Tags_Len"},
		{"CN-04, CS-14: a list of lists' elements", pl.Accessor(pl.ElemPosition(pl.FieldPosition("Cards", f("grid"))), cruntime.CLen), "gd_Cards_Grid_Elem_Len"},
		{"CN-05, CS-13: GetKind", pl.Accessor(pl.FieldPosition("Cards", f("effect")), cruntime.CGetKind), "gd_Cards_Effect_GetKind"},
		{"CN-05, CS-13: As<Case>", pl.CaseAs(pl.FieldPosition("Cards", f("effect")), effect.Cases[0]), "gd_Cards_Effect_AsHeal"},
		{"CN-04, CS-06: a case's row type", pl.Row(pl.CasePosition(pl.FieldPosition("Cards", f("effect")), effect.Cases[0])), "gd_Cards_Effect_HealRow"},
		{"CN-05, CS-13: Get<F>Branch", pl.Getter("Cards", f("fit"), cruntime.CBranch), "gd_Cards_GetFitBranch"},
		{"CN-05, CS-13: Get<F>As<Branch>", pl.Getter("Cards", f("fit"), ir.BranchAs(fit.Branches[0])), "gd_Cards_GetFitAsSmall"},
		{"CN-04, CL-02: a recursive class's segment below the root", nodeSeg, "Cards_Node"},
		{"CN-04, CS-17: its row type", pl.Row(nodeSeg), "gd_Cards_NodeRow"},
		{"CN-05, CS-17: ReadRec", pl.Accessor(nodeSeg, cruntime.CReadRec), "gd_Cards_Node_ReadRec"},
		{"CN-04, CS-14: a recursive collection's ReadAt", pl.Accessor(pl.FieldPosition(nodeSeg, node.Fields[1]), cruntime.CReadAt), "gd_Cards_Node_Kids_ReadAt"},
		{"CN-04, CL-02: the segment of a value whose rows are the class's", pl.SegmentPosition("Roots", &d.value("roots").Type, node), "Roots"},
		{"CN-04, CL-02: an optional recursive result's segment is its root", pl.SegmentPosition(pl.ResultPosition(top), &ir.FnResult(top).Type, node), "TopResult"},
		{"CN-03, DECISIONS 747 (1): a renamed fn's result container", pl.ResultContainer(d.fn("origin")), "gd_StartResult"},
		{"CS-24, DECISIONS 747 (1): a renamed fn's result acquisition", pl.ResultAcquire(d.fn("origin")), "gd_GetStartResult"},
		{"CS-25, DECISIONS 747 (4): a list lookup's handle at <Fn>Result", pl.Accessor(pl.ResultPosition(tagsOf), cruntime.CLen), "gd_TagsOfResult_Len"},
		{"CS-20, DECISIONS 747 (3): a define-ref arm's value member", pl.ViewBranchValueMember(foe.Branches[0]), "smallValue"},
		{"CS-21, DECISIONS 747 (7): an optional stored result's member", pl.ViewResultMember(card.Methods[0]), "maybeGold_"},
		{"CS-21, DECISIONS 747 (7): its reader", pl.ViewResultGetter(card, card.Methods[0]), "gd_CardView_GetMaybeGold"},
		{"CS-21, DECISIONS 767: an optional member's underscore is its escape", pl.ViewMember(f("default")), "default_"},
		{"CS-21, DECISIONS 767: an optional stored result's too", pl.ViewResultMember(card.Methods[1]), "floor_"},
		{"CN-05, CS-11: stored result", pl.Stored("Cards", card.Methods[2]), "gd_Cards_Worth"},
		{"CN-04, CS-20: a finite method's cells", pl.CellPosition("Cards", card.Methods[3]), "Cards_PriceForCell"},
		{"CN-05, CS-20, CS-23: a finite method's cell reader", pl.CellFn("Cards", card.Methods[3]), "gd_Cards_PriceForCell"},
		{"CN-03, CS-25: a lookup", pl.FnName(d.fn("costOf")), "gd_CostOf"},
		{"CN-03, CL-19: a structured result's value", pl.ResultContainer(d.fn("costOf")), "gd_CostOfResult"},
		{"CN-04, CS-25: a lookup's result row", pl.Row(pl.ResultPosition(d.fn("costOf"))), "gd_CostOfResultRow"},
		{"CN-03, CN-10, CS-24: a precomputed scalar renamed by @c(name:)", pl.FnName(d.fn("total")), "gd_Total"},
		{"CN-03, CS-24: a precomputed record's acquisition", pl.ResultAcquire(d.fn("top")), "gd_GetTopResult"},
		{"CS-20, DECISIONS 742: a member escaped as CN-06 escapes a parameter", pl.ViewMember(f("new")), "new_"},
		{"CS-21, CN-10: an optional member renamed by @c(name:)", pl.ViewMember(f("bonus")), "Extra_"},
		{"CS-20: a stored result's member", pl.ViewResultMember(card.Methods[2]), "worth"},
		{"CS-20: a case's union member", pl.ViewCaseMember(effect.Cases[0]), "heal"},
		{"CS-20: a branch's union member", pl.ViewBranchMember(fit.Branches[0]), "small"},
		{"CS-20: a define ref's value member", pl.ViewValueMember(f("monster")), "monsterValue"},
		{"CN-05, CS-14: At<Branch>", pl.AtBranch("Cards_Fits", fit.Branches[1]), "gd_Cards_Fits_AtLarge"},
		{"CN-04, CL-03: a stored result's position, as a field's", pl.StoredPosition("Cards", card.Methods[2]), "Cards_Worth"},
		{"CN-06: a C library name", ir.CParamName("errno"), "errno_"},
		{"CN-06: a canon prefix", ir.CParamName("canonical"), "canonical_"},
		{"CN-06: a plain name", ir.CParamName("gold"), "gold"},
	}
}

// CODEGEN.md §3.3 CN-03 to CN-06, CN-10, CN-11, §8a.2 CL-02, CL-19, §8a.5, §8a.6, §8a.7 (DECISIONS 722, 737 (5), 742, 744 (3)): the C plan names every value-level construct of a baked emit, values, positions and their row types, recursive segments, accessors, the view's members and functions, and finds no problem in them.
func TestCNamePlanValues(t *testing.T) {
	d := buildDeck(t)
	if got := d.pl.Problems(); len(got) > 0 {
		t.Errorf("problems %+v, want none", got)
	}
	for _, row := range cValueRows(d) {
		if row.got != row.want {
			t.Errorf("%s: %q, want %q", row.rule, row.got, row.want)
		}
	}
}

// buildDeck builds cPlanDeck with no finding and plans its c emit.
func buildDeck(t *testing.T) cDeck {
	t.Helper()
	w := newWorld(t)
	w.add(t, "game/deck/deck.canon", []byte(cPlanDeck))
	pkgs := w.build(t)
	if out := w.findings(t); reFindingCode.MatchString(out) {
		t.Fatalf("findings, want none:\n%s", out)
	}
	i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "game.deck" })
	if i < 0 {
		t.Fatal("game.deck was not built")
	}
	for _, v := range pkgs[i].Values {
		if v.Name == "seats" { // the world evaluates no value, so stage E's id set is given here (DECISIONS 619)
			v.Type.Coded = &ir.IDSet{Table: "game.deck.seats", Keys: []string{"north"}, Codes: []int64{4}, Retired: []bool{false}, Bits: 8}
		}
	}
	return cDeck{pkgs[i], ir.PlanCNames(pkgs[i], pkgs[i].Emits[0])}
}

// cDeclaredFile is the names cPlanDeck's plan declares, one "scope name" a line, sorted; canon_c.h's identifiers left out of the program's scope, where the plan holds them fixed.
const cDeclaredFile = "testdata/cplan/deck.names"

// CODEGEN.md §3.3 CN-03 to CN-05, §8a.5, §8a.6 (DECISIONS 746, 747): the name set cValueWalk and the views declare for cPlanDeck, every scope, equals testdata/cplan/deck.names, which -update rewrites and whose diff is read; a Never? field has no getter and no member (747 (5)).
func TestCNamePlanDeclared(t *testing.T) {
	d := buildDeck(t)
	runtime := map[string]bool{}
	for _, name := range cruntime.Identifiers() {
		runtime[name] = true
	}
	var lines []string
	for scope, names := range ir.CScopeNames(d.pl) { //canon:unordered sorted below
		for name := range names { //canon:unordered sorted below
			if scope != d.pl.Prefix() || !runtime[name] {
				lines = append(lines, scope+" "+name)
			}
		}
	}
	slices.Sort(lines)
	got := strings.Join(lines, "\n") + "\n"
	if strings.Contains(got, "GetGone") || strings.Contains(got, "CardView gone") {
		t.Errorf("a Never? field has a getter or a member:\n%s", got)
	}
	if golden.Updating() {
		if err := os.WriteFile(cDeclaredFile, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(cDeclaredFile)
	if err != nil || string(want) != got {
		t.Errorf("declared names differ from %s (rerun with -update and read the diff): %v\n%s", cDeclaredFile, err, got)
	}
}

// CODEGEN.md §8a.2 CL-02: ClassDeps draws the class graph, ClassCycles its components; a recursive class lies on a cycle, a field of one holding a class of its own component is a cut.
func TestClassCycles(t *testing.T) {
	w := newWorld(t)
	w.add(t, "game/deck/deck.canon", []byte(cPlanDeck))
	pkgs := w.build(t)
	p := pkgs[slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "game.deck" })]
	card, node, effect := cType[*ir.Record](p, "Card"), cType[*ir.Record](p, "Node"), cType[*ir.Variant](p, "Effect")
	g := ir.NewClassCycles()
	if !g.Recursive(node) || g.Recursive(card) || g.Recursive(effect) {
		t.Errorf("recursive: Node %v, Card %v, Effect %v; want true, false, false", g.Recursive(node), g.Recursive(card), g.Recursive(effect))
	}
	if got := ir.ClassDeps(effect); !slices.Equal(got, ir.CasesWithFields(effect)) || len(got) != 1 || got[0] != any(effect.Cases[0]) {
		t.Errorf("Effect's deps %v, want its case with fields", got)
	}
	if !g.SameCycle(node, node) || g.SameCycle(card, node) {
		t.Error("Node's cut kids is its own component's; Card is on none of Node's")
	}
}
