package diag

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/source"
)

// renderText renders a variant's template with its arguments, no file set and no finding.
func renderText(def *Def, variant int, args ...any) string {
	v := def.Variants[variant]
	return renderer{}.template(v.Template, v.Args, args)
}

// variantIndex is the position of def's variant named name, -1 for none.
func variantIndex(def *Def, name string) int {
	return slices.IndexFunc(def.Variants, func(v Variant) bool { return v.Name == name })
}

// atVariant builds the finding of the variant of def named name, with no span (ERRORS.md §2.2).
func atVariant(def *Def, name string, args []any) (*Builder, error) {
	i := variantIndex(def, name)
	if i < 0 {
		return nil, fmt.Errorf("%w: %s has no variant %q", errVariant, def.Code, name)
	}
	v := def.Variants[i]
	if len(args) != len(v.Args) {
		return nil, fmt.Errorf("%w: %s %s takes %d arguments, got %d", errVariant, def.Code, name, len(v.Args), len(args))
	}
	for j, a := range v.Args {
		if !argFits[a.Type](args[j]) {
			return nil, fmt.Errorf("%w: %s %s argument %s has no Go value of type %s", errVariant, def.Code, name, a.Name, a.Type)
		}
	}
	return newBuilder(def, i, source.Span{}, args...), nil
}

// argFits tells whether a value has the Go type of an argument type (ERRORS.md §1.3).
var argFits = [...]func(any) bool{
	ArgTypeName:    holds[string],
	ArgTypeNames:   holds[[]string],
	ArgTypeChain:   holds[[]string],
	ArgTypeType:    holds[TypeArg],
	ArgTypeTypes:   holds[[]TypeArg],
	ArgTypeValue:   holds[ValueArg],
	ArgTypeExpr:    holds[source.Span],
	ArgTypeInt:     holds[int64],
	ArgTypeUInt:    holds[uint64],
	ArgTypeRune:    holds[rune],
	ArgTypePath:    holds[string],
	ArgTypeLoc:     holds[source.Span],
	ArgTypePointer: holds[string],
	ArgTypeKind:    holds[Kind],
	ArgTypeText:    holds[string],
	ArgTypeMessage: holds[Message],
}

func holds[T any](a any) bool {
	_, ok := a.(T)
	return ok
}

// RangeFailPrefix is the fixed run between {site}: and {bound} in E8154's variant named variant, "" for none: the prefix every target's decoder writes before a refinement's range (CODEGEN.md §5.15, ADR-0028 §9.2 Decision 2).
func RangeFailPrefix(variant string) string {
	def := E8154.Def()
	i := variantIndex(def, variant)
	if i < 0 {
		return ""
	}
	_, rest, hasSite := strings.Cut(def.Variants[i].Template, failSiteMark)
	run, _, hasBound := strings.Cut(rest, failBoundMark)
	if !hasSite || !hasBound {
		return ""
	}
	return run
}
