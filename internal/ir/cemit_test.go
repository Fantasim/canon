package ir_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/ir"
)

// cShop is a package C builds in baked mode: an enum, a table and a record holding a ref into it, a keyed list, a constant, a precomputed fn and an enum lookup.
const cShop = "package game.shop\n\n/// A colour.\nenum Tone { red, blue }\n\n/// An item.\nrecord Item {\n  /// Its price.\n  price: Int\n  /// Its colour.\n  tone: Tone\n}\n\n" +
	"/// The items.\nlet items: table Item = {\n  sword { price: 3, tone: red }\n}\n\n/// A slot.\nrecord Slot {\n  /// Its key.\n  k: Int\n  /// What it holds.\n  item: ref items\n}\n\n" +
	"/// The slots.\nlet slots: [Slot] keyed by k = [{ k: 1, item: sword }]\n\n/// The most slots.\nconst MAX_SLOTS = 8\n\n/// The answer.\nexport fn answer() -> Int { return 42 }\n\n" +
	"/// The weight of a tone.\nexport fn weight(t: Tone) -> Int {\n  return match t {\n    red => 1\n    blue => 2\n  }\n}\n\nemit c { out: \"@features/shop/c\" }\n"

// cZoo is a package C builds in types mode, with a stable header and a prefix of its own: types, an enum and a constant.
const cZoo = "package zoo\n\nimport game.shop { Tone }\n\n/// An animal.\nrecord Animal {\n  /// Its name.\n  name: String\n  /// Its colour.\n  tone: Tone\n}\n\n/// A size.\nenum Size { small, large }\n\n/// The most animals.\nconst MAX_ANIMALS = 4\n\n" +
	"emit c { out: \"@features/zoo/c\", mode: types, header: stable, prefix: \"zoo_t\" }\n"

// CODEGEN.md §8a.1 CS-02, §8a.9, DECISIONS 721: a baked and a types c emit of what C builds give no finding: check reports for emit c what build would, and here nothing.
func TestCEmitAccepted(t *testing.T) {
	w := newWorld(t)
	w.add(t, "game/shop/shop.canon", []byte(cShop))
	w.add(t, "zoo/zoo.canon", []byte(cZoo))
	pkgs := w.build(t)
	if out := w.findings(t); reFindingCode.MatchString(out) {
		t.Fatalf("findings, want none:\n%s", out)
	}
	for _, name := range []string{"game.shop", "zoo"} {
		if !slices.ContainsFunc(pkgs, func(p *ir.Package) bool { return p.Name == name && len(p.Emits) > 0 }) {
			t.Errorf("%s was not built with its emit", name)
		}
	}
}

// cOptionRow is an emit c and the options stage E reads from it.
type cOptionRow struct {
	name, emit string
	mode       ir.Mode
	prefix     string
	header     ir.CHeader
}

// cOptionRows are CODEGEN.md §3.3 CN-01 (the default prefix, DECISIONS 734) and §8a.3 CS-05 (the header, inline by default).
var cOptionRows = []cOptionRow{
	{name: "CN-01: the default prefix is the package path with . → _", emit: "emit c { out: \"@features/g/c\" }", mode: ir.ModeBaked, prefix: "game_core", header: ir.CHeaderInline},
	{name: "CN-01: a written prefix", emit: "emit c { out: \"@features/g/c\", prefix: \"gc\", mode: types }", mode: ir.ModeTypes, prefix: "gc", header: ir.CHeaderInline},
	{name: "CS-05: header stable", emit: "emit c { out: \"@features/g/c\", header: stable }", mode: ir.ModeBaked, prefix: "game_core", header: ir.CHeaderStable},
	{name: "CS-05: header inline", emit: "emit c { out: \"@features/g/c\", header: inline }", mode: ir.ModeBaked, prefix: "game_core", header: ir.CHeaderInline},
	{name: "CS-05: a header check refuses reads inline", emit: "emit c { out: \"@features/g/c\", header: wide }", mode: ir.ModeBaked, prefix: "game_core", header: ir.CHeaderInline},
}

// CODEGEN.md §3.3 CN-01, §8a.3 CS-05, IMPLEMENTATION-PLAN.md §4.5: Emit.CPrefix and Emit.CHeader hold a c emit's prefix and header, defaulted; the go emit beside it has neither.
func TestCEmitOptions(t *testing.T) {
	for _, row := range cOptionRows {
		t.Run(row.name, func(t *testing.T) {
			w := newWorld(t)
			w.add(t, "game/core/core.canon", []byte("package game.core\n\n/// A colour.\nenum Tone { red, blue }\n\n"+row.emit+"\nemit go { out: \"@features/g/go\", package: \"core\" }\n"))
			pkgs := w.build(t)
			i := slices.IndexFunc(pkgs, func(p *ir.Package) bool { return p.Name == "game.core" })
			if i < 0 {
				t.Fatal("game.core was not built")
			}
			for _, e := range pkgs[i].Emits {
				got := cOptionRow{name: row.name, emit: row.emit, mode: e.Mode, prefix: e.CPrefix, header: e.CHeader}
				want := row
				if e.Target != ir.TargetC {
					want = cOptionRow{name: row.name, emit: row.emit, mode: ir.ModeBaked}
				}
				if got != want {
					t.Errorf("%v emit: %+v, want %+v", e.Target, got, want)
				}
			}
			if out := w.findings(t); strings.Contains(row.name, "refuses") != strings.Contains(out, string(diag.E8009.Def().Code)) {
				t.Errorf("findings:\n%s", out)
			}
		})
	}
}
