package ir

import (
	"fmt"
	"strings"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/types"
)

// InputReason is why LoadInputs refuses one variable: one failure line `<ENV>: <reason>`, the same bytes in every target (CODEGEN.md §5.12; log-2026-09-24 "W2 runtime inputs", "W2 gen/cpp inputs review").
type InputReason uint8

// InputReasonText is r's reason for an input field of type t: the Kind of `not a valid <Kind>` (a Float32 reads Float), the Canon enum of `not a member of <Enum>`; "" for a type no input has.
func InputReasonText(r InputReason, t TypeRef) string {
	switch r {
	case InputNotValid:
		if kind, ok := inputKinds[t.Kind]; ok {
			return fmt.Sprintf(inputReasons[r], kind)
		}
		return ""
	case InputNotMember:
		if e, ok := t.Named.(*Enum); ok && t.Kind == types.Enum {
			return fmt.Sprintf(inputReasons[r], e.Name)
		}
		return ""
	case InputNotSet, InputOutsideRange, InputNoMatch:
		return inputReasons[r]
	}
	return ""
}

// InputLine is one failure line of LoadInputs, `<ENV>: <reason>` (CODEGEN.md §5.12, §6.3 rt.InputError).
func InputLine(env, reason string) string { return env + inputLineSep + reason }

// InputGetterFailure is E8302's code and message for field, rendered once so gen/go and gen/cpp signal the same bytes (CODEGEN.md §5.12; ERRORS.md §1.6).
func InputGetterFailure(field string) (code, message string) {
	return failure(diag.E8302.Def(), field)
}

// NoMemberFailure is E8304's code and message for a translated match of fn without `_` meeting a value of typ no arm names (typ the enum's qualified name, or Kind(<variant>)), rendered once so every target signals the same bytes (CODEGEN.md §5.10; ERRORS.md §1.6).
func NoMemberFailure(typ, fn string) (code, message string) {
	return failure(diag.E8304.Def(), typ, fn)
}

// NoMemberTypeName is E8304's typ for a match over t: an enum's qualified name, or Kind(<qualified name>) for any other type, the case kind of a variant read (CODEGEN.md §5.10; ERRORS.md §1.6).
func NoMemberTypeName(t TypeRef) string {
	name := ""
	if t.Named != nil {
		name = t.Named.QName()
	}
	if t.Kind != types.Enum {
		return fmt.Sprintf(noMemberKindFormat, name)
	}
	return name
}

// failure is a runtime code and its one template with each argument, in order, in place of its placeholder; a missing one leaves its `{name}` in the text, which TestE8302Message and TestE8304Message would show.
func failure(def *diag.Def, args ...string) (code, message string) {
	v := def.Variants[0]
	pairs := make([]string, 0, len(v.Args)+len(args))
	for i, a := range v.Args {
		if i < len(args) {
			pairs = append(pairs, fmt.Sprintf(inputFieldPlaceholder, a.Name), args[i])
		}
	}
	return string(def.Code), strings.NewReplacer(pairs...).Replace(v.Template)
}
