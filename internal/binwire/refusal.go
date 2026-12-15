package binwire

import (
	"sync/atomic"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
)

// RefusalError is a reader's refusal of a binary data file (BINARY.md §6, E8154): the variant of the step that failed, the byte its text names (−1 for a text naming none) and the template's arguments after `file`, in ERRORS.md order.
type RefusalError struct {
	Variant string
	Offset  int64
	Args    []any
	label   string
}

// Text renders the refusal with file as its label (BINARY.md §6.5), through diag's E8154 renderers.
func (e *RefusalError) Text(file string) string {
	if f, ok := variantTexts[e.Variant]; ok {
		return f(file, e.Args)
	}
	return e.Variant
}

// Error is the text of an Open from bytes: the label `<value>.cbin` (BINARY.md §6.5).
func (e *RefusalError) Error() string { return e.Text(e.label + types.BinaryDataExt) }

// typeText is a `Type` argument (ERRORS.md §1.3): its canonical type text.
type typeText string

func (t typeText) String() string { return string(t) }

// textFn renders one variant's template from a refusal's arguments.
type textFn func(file string, args []any) string

func text0(f func(string) string) textFn { return func(file string, _ []any) string { return f(file) } }

func text1[A any](f func(string, A) string) textFn {
	return func(file string, a []any) string { return f(file, argAt[A](a, 0)) }
}

func text2[A, B any](f func(string, A, B) string) textFn {
	return func(file string, a []any) string { return f(file, argAt[A](a, 0), argAt[B](a, 1)) }
}

func text3[A, B, C any](f func(string, A, B, C) string) textFn {
	return func(file string, a []any) string {
		return f(file, argAt[A](a, 0), argAt[B](a, 1), argAt[C](a, thirdArg))
	}
}

// argAt is argument i as a T, T's zero when it is missing or of another type.
func argAt[T any](a []any, i int) T {
	var zero T
	if i < len(a) {
		if x, ok := a[i].(T); ok {
			return x
		}
	}
	return zero
}

// variantTexts are the renderers of the variants Decode and Verdict report, keyed by variant name (ERRORS.md E8154).
var variantTexts = map[string]textFn{
	vNotData: text0(diag.E8154.TextNotData), vVersion: text1(diag.E8154.TextVersion),
	vLength: text1(diag.E8154.TextLength), vHeadSize: text1(diag.E8154.TextHeadSize),
	vHeadChecksum: text1(diag.E8154.TextHeadChecksum), vSchemaLength: text1(diag.E8154.TextSchemaLength),
	vSchemaForm: text0(diag.E8154.TextSchemaForm), vSchema: text2(diag.E8154.TextSchema),
	vKind: text2(diag.E8154.TextKind), vFlags: text2(diag.E8154.TextFlags),
	vReserved: text1(diag.E8154.TextReserved), vRowCount: text1(diag.E8154.TextRowCount),
	vPadding: text1(diag.E8154.TextPadding), vSection: text2(diag.E8154.TextSection),
	vChunkEnd: text2(diag.E8154.TextChunkEnd), vTrailing: text1(diag.E8154.TextTrailing),
	vKeyEnd: text2(diag.E8154.TextKeyEnd), vKeyText: text2(diag.E8154.TextKeyText),
	vKeyRange: text2(diag.E8154.TextKeyRange), vKeyCode: text3(diag.E8154.TextKeyCode),
	vOrder: text1(diag.E8154.TextOrder), vKeyTwice: text3(diag.E8154.TextKeyTwice),
	vKeySort: text1(diag.E8154.TextKeySort), vNoRow: text1(diag.E8154.TextNoRow),
	vBitSet: text1(diag.E8154.TextBitSet), vHeadEnd: text1(diag.E8154.TextHeadEnd),
	vChunkChecksum: text2(diag.E8154.TextChunkChecksum), vRowEnd: text2(diag.E8154.TextRowEnd),
	vChunkLength: text2(diag.E8154.TextChunkLength), vTruncated: text1(diag.E8154.TextTruncated),
	vVarintLong: text1(diag.E8154.TextVarintLong), vVarintPadded: text1(diag.E8154.TextVarintPadded),
	vIntRange: text2(diag.E8154.TextIntRange), vBoolByte: text2(diag.E8154.TextBoolByte),
	vFloat: text1(diag.E8154.TextFloat), vUTF8: text1(diag.E8154.TextUtf8),
	vAbsentBit: text1(diag.E8154.TextAbsentBit), vMember: text3(diag.E8154.TextMember),
	vCase: text3(diag.E8154.TextCase), vSelector: text3(diag.E8154.TextSelector),
	vArm: text3(diag.E8154.TextArm), vLiteral: text2(diag.E8154.TextLiteral),
	vBitsMask: text1(diag.E8154.TextBitsMask), vCount: text1(diag.E8154.TextCount),
	vCells: text1(diag.E8154.TextCells), vKeyRepeat: text1(diag.E8154.TextKeyRepeat),
	vDepth: text1(diag.E8154.TextDepth), vRowLength: text2(diag.E8154.TextRowLength),
	vKeyField: text2(diag.E8154.TextKeyField), vCodeField: text2(diag.E8154.TextCodeField),
	vArmMismatch: text3(diag.E8154.TextArmMismatch), vNoneArg: text2(diag.E8154.TextNoneArg),
	vUnknownValue: text3(diag.E8154.TextUnknownValue),
	vNoEntry:      text3(diag.E8154.TextNoEntry), vDomain: text2(diag.E8154.TextDomain),
	vDomainOrder: text2(diag.E8154.TextDomainOrder), vValue: text3(diag.E8154.TextValue),
	vByteLength: text3(diag.E8154.TextByteLength), vElementCount: text3(diag.E8154.TextElementCount),
	vTsUnsafe: text2(diag.E8154.TextTsUnsafe), vNotAttached: text3(diag.E8154.TextNotAttached),
	vHeadShort: text2(diag.E8154.TextHeadShort), vWholeFile: text2(diag.E8154.TextWholeFile),
	vNeverPresent: text1(diag.E8154.TextNeverPresent),
}

// removedCheck is the variant whose checks a test removed (RemoveCheck; ADR-0028 §9.6 Decision 4, TestPlantedCheck), nil for none.
var removedCheck atomic.Pointer[string]

// kept reports variant's checks in force, all but those a test removed: each refusing guard consults it once its own condition holds, never on the path that accepts.
func kept(variant string) bool {
	r := removedCheck.Load()
	return r == nil || *r != variant
}

// refuse is the refusal of variant at offset with its arguments after `file`.
func refuse(variant string, offset int64, args ...any) *RefusalError {
	return &RefusalError{Variant: variant, Offset: offset, Args: args}
}

// refuseAt is the refusal of a variant whose text names its byte: the offset is also its first argument.
func refuseAt(variant string, offset int64, args ...any) *RefusalError {
	return refuse(variant, offset, append([]any{offset}, args...)...)
}
