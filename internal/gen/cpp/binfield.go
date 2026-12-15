package cppgen

import (
	_ "embed"
	"fmt"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The text of each value read of a data reader (ADR-0028 §6.6): a cursor `c`, a value's locals suffixed with its nesting.
var (
	//go:embed text/bin/child_open.txt
	binChildOpenText string
	//go:embed text/bin/child_close.txt
	binChildCloseText string
	//go:embed text/bin/leaf_open.txt
	binLeafOpenText string
	//go:embed text/bin/at.txt
	binAtText string
	//go:embed text/bin/bool.txt
	binBoolText string
	//go:embed text/bin/int.txt
	binIntText string
	//go:embed text/bin/uint.txt
	binUintText string
	//go:embed text/bin/float.txt
	binFloatText string
	//go:embed text/bin/string.txt
	binStringText string
	//go:embed text/bin/duration.txt
	binDurationText string
	//go:embed text/bin/enum.txt
	binEnumText string
	//go:embed text/bin/class.txt
	binClassText string
	//go:embed text/bin/optional.txt
	binOptionalText string
	//go:embed text/bin/refine.txt
	binRefineText string
)

// binAt is one value a data reader reads (BINARY.md §6.3): its indentation, its type, the C++ lvalue of its storage it fills, its static site and its nesting, which names its locals.
type binAt struct {
	depth  int
	t      ir.TypeRef
	dst    string
	site   binSite
	n      int
	define string // the int64_t lvalue a ref into a load.defines table stores its define's value in (CODEGEN.md §5.8)
	kept   int    // 1 + the site of a ref, or of each ref of a list, its resolver sets: the row its lookup finds is kept there for it, 0 for none (ADR-0028 §6.8)
}

// in is a value of type t into dst one nesting below a, at a's site, indented once more.
func (a binAt) in(t ir.TypeRef, dst string) binAt {
	return binAt{depth: a.depth + 1, t: t, dst: dst, site: a.site, n: a.n + 1, kept: a.kept}
}

// binForm writes the read of a value of one kind into its storage (BINARY.md §4).
type binForm func(*gen, binAt)

// binReads dispatches a value written as its own bytes on its type's kind (DECISIONS 26); nil has no binary form in a data emit. binLeaves are the kinds whose read enters no level (binLeaf).
var (
	binReads  [types.Error + 1]binForm
	binLeaves [types.Error + 1]bool
)

func init() {
	binReads[types.Bool], binReads[types.Int], binReads[types.Float] = (*gen).binBool, (*gen).binInt, (*gen).binFloat
	binReads[types.String], binReads[types.Duration], binReads[types.Enum] = (*gen).binString, (*gen).binDuration, (*gen).binEnum
	binReads[types.Record], binReads[types.Variant], binReads[types.Case] = (*gen).binNamed, (*gen).binNamed, (*gen).binNamed
	binReads[types.Optional], binReads[types.List], binReads[types.Table] = (*gen).binOptional, (*gen).binList, (*gen).binNestedTable
	binReads[types.Map], binReads[types.DepMap], binReads[types.Ref] = (*gen).binMap, (*gen).binMap, (*gen).binRef
	binReads[types.LitUnion], binReads[types.TypeApp] = (*gen).binUnion, (*gen).binDependent
	for _, k := range []types.Kind{types.Bool, types.Int, types.Float, types.String, types.Duration, types.Enum, types.Ref, types.LitUnion} {
		binLeaves[k] = true
	}
}

// binValue reads a value written outside a bit area (BINARY.md §4, §6.3): one whose type an argument reading none makes Never is noted at its first byte, judged with its record.
func (g *gen) binValue(a binAt) {
	g.binNoteNone(a, a.t.NoneArgs, binOffsetExpr, "")
	if int(a.t.Kind) >= len(binReads) || binReads[a.t.Kind] == nil {
		g.refuseKind(a.t.Kind, g.at)
		return
	}
	binReads[a.t.Kind](g, a)
}

// binChild reads a value one level below the current one (BINARY.md §7): Enter judges its level before its first item, EnterLeaveLeaf for a value that enters no level below its own, the same judgement at the same byte; a value with no byte of its own is not judged.
func (g *gen) binChild(a binAt) {
	if ir.ZeroSize(&a.t) {
		g.binValue(a)
		return
	}
	inner := a
	inner.depth++
	if binLeaf(a.t) {
		g.c.textAt(a.depth, binLeafOpenText)
		g.binValue(inner)
		g.c.linef(a.depth, closeBrace)
		return
	}
	g.c.textAt(a.depth, binChildOpenText)
	g.binValue(inner)
	g.c.textAt(a.depth, binChildCloseText)
}

// binLeaf reports a value whose read enters no level below its own: a scalar, an enum, a ref's key, a literal union's selector and base, or an optional of one (BINARY.md §4.3, §7).
func binLeaf(t ir.TypeRef) bool {
	if t.Kind == types.Optional {
		return t.Elem != nil && binLeaf(*t.Elem)
	}
	return int(t.Kind) < len(binLeaves) && binLeaves[t.Kind]
}

// binAtLocal declares at<n>, the offset of the value's first byte, when its refinement or a later check names it.
func (g *gen) binAtLocal(a binAt) string {
	g.c.textf(a.depth, binAtText, a.n)
	return fmt.Sprintf(binAtFormat, a.n)
}

// binRefined reports a value whose refinement a reader checks after it (CODEGEN.md §5.15).
func (g *gen) binRefined(t ir.TypeRef) bool {
	return ir.RangeFailure(&t) != "" && g.rangeCond(t, outVar) != ""
}

// binRefine fails variant (`value`, `byteLength`, `elementCount`) at at with the site and the bound when measured, of type t, is outside t's refinement (CODEGEN.md §5.15, BINARY.md §6.3).
func (g *gen) binRefine(a binAt, t ir.TypeRef, measured, at, variant string) {
	cond := g.rangeCond(t, measured)
	if ir.RangeFailure(&t) == "" || cond == "" {
		return
	}
	g.c.textf(a.depth, binRefineText, cond, at, g.siteTemplate(variant), quote(a.site.text()), quote(ir.RangeText(&t)))
}

// binScalar reads a scalar with its form's text, then checks its refinement.
func (g *gen) binScalar(a binAt, variant string, write func(at string)) {
	at := ""
	if g.binRefined(a.t) {
		at = g.binAtLocal(a)
	}
	write(at)
	if at != "" {
		g.binRefine(a, a.t, a.dst, at, variant)
	}
}

// binBool is one byte, 00 or 01 (BINARY.md §4.1).
func (g *gen) binBool(a binAt) { g.c.textf(a.depth, binBoolText, a.dst) }

// binInt is a svarint for a signed type, else a uvarint, within the type (`intRange`), then its refinement.
func (g *gen) binInt(a binAt) {
	g.binScalar(a, binVariantValue, func(string) {
		lo, hi, _ := basicOf(a.t).Limits()
		typ := quote(basicOf(a.t).String())
		if a.t.Signed {
			g.c.textf(a.depth, binIntText, a.n, intLit(lo), intLit(hi), typ, a.dst, intType(a.t))
			return
		}
		g.c.textf(a.depth, binUintText, a.n, intLit(hi), typ, a.dst, intType(a.t))
	})
}

// binFloat is 8 bytes, or 4 for a Float32, finite and not negative zero, then its refinement.
func (g *gen) binFloat(a binAt) {
	g.binScalar(a, binVariantValue, func(string) {
		read := binF64
		if a.t.Bits == float32Bits {
			read = binF32
		}
		g.c.textf(a.depth, binFloatText, read, a.dst)
	})
}

// binString is a String or an asset: its length, its UTF-8, then its byte length within its refinement.
func (g *gen) binString(a binAt) {
	g.binScalar(a, binVariantByteLength, func(string) { g.c.textf(a.depth, binStringText, a.dst) })
}

// binDuration is the svarint of its milliseconds, at most ±9,223,372,036,854 (`intRange`), then its refinement.
func (g *gen) binDuration(a binAt) {
	g.binScalar(a, binVariantValue, func(string) {
		g.c.textf(a.depth, binDurationText, a.n, quote(types.DurationType.String()), a.dst)
	})
}

// binEnum is a member's ordinal, below the member count (`member`), its member through k<E>Members (BINARY.md §4.2).
func (g *gen) binEnum(a binAt) {
	e, ok := a.t.Named.(*ir.Enum)
	if !ok || g.open(e) {
		g.malformed(kindText(a.t.Kind), g.at) // an opened enum is a types-mode emit's (DECISIONS 339)
		return
	}
	g.c.textf(a.depth, binEnumText, a.n, len(e.Members), binTextMember, quote(canonType(a.t)), a.dst, g.enumHelpers(e).Members)
}

// binNamed is a record, a variant or a case value: its class's reader, this package's own or its reader of another package's class (ADR-0028 §6.6).
func (g *gen) binNamed(a binAt) {
	key := any(a.t.Named)
	if a.t.Kind == types.Case && a.t.Case != nil {
		key = a.t.Case
	}
	g.c.textf(a.depth, binClassText, g.binReaderOf(key), a.dst)
}

// binOptional is one byte, 00 for none, or 01 then the value, which adds no level (BINARY.md §4.3): `T?` outside a record's bit area and a bit set.
func (g *gen) binOptional(a binAt) {
	if a.t.Elem == nil {
		g.malformed(noElem, g.at)
		return
	}
	inner := *a.t.Elem
	g.c.textf(a.depth, binOptionalText, a.n, a.dst, g.blankExpr(g.storage(inner), inner.Named))
	g.binValue(a.in(inner, fmt.Sprintf(derefFormat, a.dst)))
	g.c.linef(a.depth, closeBrace)
}

// binReaderOf is the reader of class key: this package's Read<T>, or its reader of another package's class.
func (g *gen) binReaderOf(key any) string {
	if g.binForeign(key) {
		return g.pl.ReaderName(key)
	}
	return g.pl.ReadName(key)
}
