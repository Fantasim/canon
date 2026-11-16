package check_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
)

const (
	cNameText    = "its first segment"
	reservedText = "are reserved"
)

// DECISIONS 519, 576, CODEGEN.md §2.1: a written namespace is E8009 cName when its first segment is a global name of a C library header or its macros, upper case too; a nested segment is free; a reserved segment stays reservedNamespace, whichever comes first.
func TestWrittenNamespaceCName(t *testing.T) {
	code := diag.E8009.Def().Code
	for _, tc := range []struct{ namespace, text string }{
		{"fma", cNameText},
		{"fma::gen", cNameText},
		{"sqrt::a::b", cNameText},
		{"uint8_t", cNameText},
		{"NULL", cNameText},
		{"EOF", cNameText},
		{"time", cNameText},
		{"isalpha", cNameText},
		{"errno", cNameText},
		{"tm", cNameText},
		{"assert", cNameText},
		{"nullptr_t", cNameText},
		{"FP_FAST_FMAF", cNameText},
		{"std::fma", reservedText},
		{"fma::std", reservedText},
		{"canon::sqrt", reservedText},
		{"fmath", ""},
		{"byte", ""},
		{"random", ""},
		{"sov::fma", ""},
		{"sov::fma::gen", ""},
	} {
		b := checkBuilt(t, "package a\n\nemit cpp { out: \"@source/a\", namespace: \""+tc.namespace+"\" }\n")
		var want []diag.Code
		if tc.text != "" {
			want = []diag.Code{code}
		}
		if !slices.Equal(b.codes, want) || !strings.Contains(b.out, tc.text) {
			t.Errorf("namespace %q: codes %v, want %v with %q:\n%s", tc.namespace, b.codes, want, tc.text, b.out)
		}
		if tc.text == reservedText && strings.Contains(b.out, cNameText) {
			t.Errorf("namespace %q: cName reported instead of reservedNamespace:\n%s", tc.namespace, b.out)
		}
	}
}
