package ir_test

import (
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/ir"
)

// codedPlanSrc is a coded table whose codes 1 and 40 are searched, a stable table without a code, and an @codes enum whose codes 1 and 9 are direct, in data mode in every code target.
const codedPlanSrc = `package a

/// An element.
enum Element @codes(UInt8) { FIRE = 1, WATER = 9 }

/// A tier.
record Tier {
  /// Its code.
  code: UInt8 @stable
}

/// A colour: a String code is no code.
record Colour {
  /// Its name.
  name: String @stable
}

/// The tiers.
let tiers: stable table Tier = {
  gold { code: 1 }
  silver { code: 40 }
}

/// The colours.
let colours: stable table Colour = {
  red { name: "r" }
}

emit go { out: "@features/a/go", package: "a", mode: data }
emit cpp { out: "@features/a/cpp", namespace: "a", mode: data }
emit ts { out: "@features/a/a.ts", mode: data }
emit json { out: "out/" }
emit bin { out: "out/" }
`

// codedNames is, per scope, the names a plan must hold (true) or must not (false).
type codedNames map[string]map[string]bool

// TestCodedIDNames proves CODEGEN.md §5.2, §5.3 and §7.9 (DECISIONS 619, 620; ADR-0028 §5 Code "ir"): in data mode a coded table's id has its members and code names in every target's plan, the tables of its CodeIndexOf strategy only, an @codes enum gains its direct table, <E>OrdinalOfCode, ToPosition and <e>FromCode, and a stable table without a code keeps its string id.
func TestCodedIDNames(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(codedPlanSrc))
	w.add(t, "a.tiers.json", []byte(`{ "gold": { "code": 1 }, "silver": { "code": 40 } }`))
	w.add(t, "a.colours.json", []byte(`{ "red": { "name": "r" } }`))
	p := w.build(t)[0]
	wants := map[ir.Target]codedNames{
		ir.TargetGo: {
			"package": {"TierIDGold": true, "TierIDSilver": true, "ParseTierID": true, "TierIDMembers": true, "TierIDLiveMembers": true, "TierIDFromCode": true, "TierIDCount": true,
				"enumNames_TierID": true, "enumByWire_TierID": true, "enumCodeOf_TierID": true, "enumCodes_TierID": true, "enumByCode_TierID": true, "enumCodeSlots_TierID": false,
				"enumCodeSlots_Element": true, "ColourIDCount": false, "ParseColourID": false, "ColourIDFromCode": false},
			"TierID": {"Code": true, "Position": true, "String": true, "Retired": true},
		},
		ir.TargetCpp: {
			"a":      {"TierId": true, "TierIdFromWire": true, "TierIdFromCode": true, "kTierIdMembers": true, "kTierIdLiveMembers": true, "ToPosition": true, "ToWire": true, "IsRetired": true, "ColourId": false, "ColourIdFromCode": false},
			"TierId": {"gold": true, "silver": true},
			"detail": {"TierIdOrdinal": true, "TierIdOrdinalOfCode": true, "kTierIdCodes": true, "kTierIdCodeOrdinals": true, "kTierIdCodeSlots": false, "ElementOrdinalOfCode": true, "kElementCodeSlots": true},
		},
		ir.TargetTS: {
			"module": {"TierId": true, "TierIdMembers": true, "TierIdLiveMembers": true, "TierIdCodes": true, "tierIdFromCode": true, "elementFromCode": true, "ColourId": true, "ColourIdCodes": false, "colourIdFromCode": false},
		},
	}
	for _, e := range p.Emits {
		checkPlanNames(t, e, planScopes(p, e), wants[e.Target])
	}
	if got := ir.TSFromCodeName("TierId"); got != "tierIdFromCode" {
		t.Errorf("TSFromCodeName = %q", got)
	}
}

// checkPlanNames reports each name of want the plan's scopes got hold or lack against want.
func checkPlanNames(t *testing.T, e *ir.Emit, got map[string]map[string]bool, want codedNames) {
	t.Helper()
	for scope, names := range want { //canon:unordered each scope checked alone
		for name, held := range names { //canon:unordered each name checked alone
			if got[scope][name] != held {
				t.Errorf("%d %s: %s held %v, want %v", e.Target, scope, name, got[scope][name], held)
			}
		}
	}
}

// planScopes are the names e's plan declares, per scope; ts has one, the module.
func planScopes(p *ir.Package, e *ir.Emit) map[string]map[string]bool {
	switch e.Target {
	case ir.TargetGo:
		return ir.GoScopeNames(ir.PlanGoNames(p, e))
	case ir.TargetCpp:
		return ir.CppScopeNames(ir.PlanCppNames(p, e))
	}
	return map[string]map[string]bool{"module": ir.TSModuleNames(p, e)}
}

// codedOpenSrc is a coded table opened by a types emit of every code target.
const codedOpenSrc = `package a

/// A tier.
record Tier {
  /// Its code.
  code: UInt8 @stable
}

/// The tiers.
let tiers: stable table Tier = {
  gold { code: 1 }
  silver { code: 2 }
}

emit go { out: "@features/a/go", package: "a", mode: types, open: [tiers] }
emit cpp { out: "@features/a/cpp", namespace: "a", mode: types, open: [tiers] }
emit ts { out: "@features/a/a.ts", mode: types, open: [tiers] }
`

// TestCodedOpenIDNames proves CODEGEN.md §5.3's opened coded id (DECISIONS 362, 619; ADR-0028 §5.4): open: [<let>] gives the id the opened @codes enum's names, named as the id, with <Id>FromCode, and none of the closed id's own (Count, Position); in TypeScript the names §5.3 lists, <Id>Known, is<Id>Known, <Id>Codes and <id>FromCode, and no <id>Name: an id's keys are its names.
func TestCodedOpenIDNames(t *testing.T) {
	w := newWorld(t)
	w.add(t, "a/a.canon", []byte(codedOpenSrc))
	w.add(t, "a.tiers.json", []byte(`{ "gold": { "code": 1 }, "silver": { "code": 2 } }`))
	p := w.build(t)[0]
	wants := map[ir.Target]codedNames{
		ir.TargetGo: {
			"package": {"TierIDGold": true, "ParseTierID": true, "TierIDFromCode": true, "TierIDMembers": true, "enumKeys_TierID": true, "enumNumbers_TierID": true, "enumMembers_TierID": true, "TierIDCount": false, "enumCodeOf_TierID": false},
			"TierID":  {"Known": true, "Code": true, "Wire": true, "Position": false, "position": false},
		},
		ir.TargetCpp: {
			"a":      {"TierId": true, "TierIdFromWire": true, "TierIdFromCode": true, "kTierIdMembers": true, "IsKnown": true, "ToCode": true, "ToPosition": false},
			"TierId": {"gold": true, "TierId": true, "wire_": true},
			"detail": {"kTierIdWires": true, "kTierIdCodes": true, "kTierIdCodeAt": true, "TierIdOrdinalOfCode": false},
		},
		ir.TargetTS: {
			"module": {"TierId": true, "TierIdKnown": true, "isTierIdKnown": true, "tierIdName": false, "TierIdNames": false, "TierIdCodes": true, "tierIdFromCode": true},
		},
	}
	for _, e := range p.Emits {
		checkPlanNames(t, e, planScopes(p, e), wants[e.Target])
		if !ir.OpenID(e, p.Values[0]) {
			t.Errorf("%d: OpenID(tiers) = false, want true", e.Target)
		}
	}
	if got := w.findings(t); !strings.HasPrefix(got, noFindings) {
		t.Errorf("findings:\n%s", got)
	}
}
