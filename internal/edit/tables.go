package edit

import (
	"context"

	"github.com/fantasim/canonlang/internal/check"
	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/syntax"
)

// form is the shape of a Lit that typing dispatches on; formOther is a scalar.
type form uint8

// regionKind is what a write may put in a region of the file before it (API.md M6).
type regionKind uint8

// refusals are the errors Apply returns as they are; any other is an internal failure.
var refusals = [...]error{
	ErrBadPath, ErrNoPath, ErrAmbiguousPath, ErrNoValue, ErrNotAnalyzed, ErrForeign, ErrBadValue, ErrBadOp,
	ErrNoHost, ErrNotEditable, ErrKeyExists, ErrStableKey, ErrPathCollision, ErrNoProject, ErrInternal, ErrUnwritable,
	ErrNameClash, ErrUnparsed, context.Canceled, context.DeadlineExceeded,
}

// Keywords an edit writes, as the lexer spells them (GRAMMAR.md).
var (
	retiredWord = syntax.KwRetired.String()
	noneWord    = syntax.KwNone.String()
	packageWord = syntax.KwPackage.String()
	entryWord   = syntax.KwEntry.String()
	layerWord   = syntax.KwLayer.String()
	amendWord   = syntax.KwAmend.String()
)

// fitCodes are the findings at a field, or for E14 inside its value, that say the value does
// not fit its type: mismatches, refinements, `where`, assets, decoding (log-2026-09-29 M4 U4b-r3).
var fitCodes = map[diag.Code]bool{
	diag.E3802.Def().Code: true, diag.E3801.Def().Code: true, diag.E3002.Def().Code: true, diag.E3201.Def().Code: true,
	diag.E3202.Def().Code: true, diag.E3311.Def().Code: true, diag.E3403.Def().Code: true, diag.E3301.Def().Code: true,
	diag.E3302.Def().Code: true, diag.E3315.Def().Code: true, diag.E3204.Def().Code: true, diag.E3205.Def().Code: true,
	diag.E3206.Def().Code: true, diag.E3701.Def().Code: true, diag.E3702.Def().Code: true, diag.E3703.Def().Code: true,
	diag.E3706.Def().Code: true,
	diag.E7110.Def().Code: true, diag.E7111.Def().Code: true, diag.E7112.Def().Code: true,
}

// jsonMembers are the members of an operation's JSON form (API.md §8.8), in writing order.
var jsonMembers = [...]jsonMember{
	iOp: {"op", mOp, readOp}, iPath: {opPathName, mPath, readPath}, iIndex: {"index", mIndex, readIndex},
	iKey: {opKeyName, mKey, readKey}, iKeySource: {"keySource", mKey, readKeySource}, iCase: {opCaseName, mCase, readCase},
	iValue: {"value", mValue, readValue}, iSource: {"source", mValue, readSource}, iName: {opNameName, mName, readName},
}

// recheckCodes are the wire findings about a value, not its static shape: the re-check reports
// them (API.md V2, V3; log-2026-09-29 M4 U4a).
var recheckCodes = map[diag.Code]bool{
	diag.E3302.Def().Code: true, diag.E3201.Def().Code: true, diag.E3202.Def().Code: true, diag.E3102.Def().Code: true,
	diag.E3317.Def().Code: true,
}

// kindWords are I18N.md K4's kind words of fields and methods; dataTargets the emits that write data, codeTargets the
// modes in which a code emit depends on field wire names (API.md E34, L5), c in types mode having no decoder;
// shellTargets the emits whose selection holds consts (SHELL.md SH-04).
var (
	kindWords    = map[check.ObjKind]string{check.ObjField: syntax.WordField, check.ObjMethod: syntax.WordMethod}
	dataTargets  = map[string]bool{check.TargetJSON: true, check.TargetBin: true, check.TargetBash: true, check.TargetEnv: true}
	shellTargets = map[string]bool{check.TargetBash: true, check.TargetEnv: true}
	dataModes    = map[string]bool{check.ModeEmbedded: true, check.ModeData: true, check.ModeTypes: true}
	codeTargets  = map[string]map[string]bool{
		check.TargetGo: dataModes, check.TargetCpp: dataModes, check.TargetTS: dataModes, check.TargetC: {check.ModeData: true},
	}
)
