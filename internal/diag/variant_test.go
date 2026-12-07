package diag

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const refusalCode = Code("E8154")

// variantArgSamples is one sample per argument type E8154's variants use (ERRORS.md §1.3).
var variantArgSamples = map[ArgType]any{
	ArgTypeName: sampleName,
	ArgTypePath: samplePath,
	ArgTypeText: sampleText,
	ArgTypeInt:  sampleInt,
	ArgTypeUInt: sampleUInt,
	ArgTypeType: sampleType,
	ArgTypeKind: KindBinDirectory,
}

func refusalDef(t *testing.T) *Def {
	t.Helper()
	for i := range Registry {
		if Registry[i].Code == refusalCode {
			return &Registry[i]
		}
	}
	t.Fatal("E8154 is not in the registry")
	return nil
}

func variantMethod(name string) string {
	return strings.ToUpper(name[:1]) + name[1:]
}

func sampleArgs(t *testing.T, v Variant) []any {
	t.Helper()
	args := make([]any, 0, len(v.Args))
	for _, a := range v.Args {
		s, ok := variantArgSamples[a.Type]
		if !ok {
			t.Fatalf("no sample for argument type %s", a.Type)
		}
		args = append(args, s)
	}
	return args
}

// ERRORS.md §2.2: AtVariant's message equals Text<Variant>'s for every E8154 variant.
func TestAtVariantEveryVariant(t *testing.T) {
	def := refusalDef(t)
	for _, v := range def.Variants {
		t.Run(v.Name, func(t *testing.T) {
			args := sampleArgs(t, v)
			b, err := E8154.AtVariant(v.Name, args...)
			if err != nil {
				t.Fatal(err)
			}
			f := b.finding(nil, "")
			if f.Code != refusalCode || f.Span.File != 0 || f.Span.Start != 0 || f.Span.End != 0 {
				t.Errorf("finding %s at %v, want %s with no span", f.Code, f.Span, refusalCode)
			}
			in := make([]reflect.Value, 0, len(args))
			for _, a := range args {
				in = append(in, reflect.ValueOf(a))
			}
			out := reflect.ValueOf(E8154).MethodByName("Text" + variantMethod(v.Name)).Call(in)
			if got := out[0].String(); got != f.Message {
				t.Errorf("Text%s = %q, AtVariant message %q", variantMethod(v.Name), got, f.Message)
			}
			if f.Message == "" || strings.ContainsAny(f.Message, "{}") {
				t.Errorf("message %q is not fully rendered", f.Message)
			}
		})
	}
}

// ERRORS.md §2.2: an unknown name, a wrong count or a wrong Go type is an errVariant, no builder.
func TestAtVariantRefusals(t *testing.T) {
	cases := map[string]struct {
		variant string
		args    []any
	}{
		"unknown name":   {"nope", []any{samplePath}},
		"empty name":     {"", nil},
		"too few":        {"version", []any{samplePath}},
		"too many":       {"notData", []any{samplePath, sampleInt}},
		"wrong Go type":  {"version", []any{samplePath, "7"}},
		"wrong Go width": {"version", []any{samplePath, int(7)}},
		"nil argument":   {"version", []any{samplePath, nil}},
		"Kind as string": {"section", []any{samplePath, sampleInt, "directory"}},
	}
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		c := cases[name]
		t.Run(name, func(t *testing.T) {
			b, err := E8154.AtVariant(c.variant, c.args...)
			if !errors.Is(err, errVariant) || b != nil {
				t.Errorf("got %v, %v; want nil and an error wrapping errVariant", b, err)
			}
		})
	}
}

// ERRORS.md §2.2: every argument type has a Go type check, so AtVariant never calls a nil one.
func TestEveryArgTypeHasAFit(t *testing.T) {
	if len(argFits) != len(argTypeNames) {
		t.Fatalf("%d checks for %d argument types", len(argFits), len(argTypeNames))
	}
	for i, f := range argFits {
		if f == nil {
			t.Errorf("argument type %s has no check", ArgType(i))
		}
	}
}
