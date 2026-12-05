package check_test

import (
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/syntax"
)

// multiLets are two public lets, for emits whose values differ.
const multiLets = "/// One.\nlet one: Int = 1\n\n/// Two.\nlet two: Int = 2\n\n"

// CODEGEN.md §2.1: emits differing in an option other than out, each copy under its own root, are accepted.
func TestSeveralCodeEmits(t *testing.T) {
	for _, tc := range []struct{ name, emits string }{
		{"go baked and go data under two roots", "emit go { out: \"@sovcommon/a\" }\nemit go { out: \"@web/a\", mode: data }\n"},
		{"cpp defines beside cpp baked in the default namespace", "@cpp(defines: \"\")\nconst answer = 1\n\nemit cpp { out: \"@sovcommon/a\", mode: defines }\nemit cpp { out: \"@web/a\" }\n"},
		{"ts emits with different values", multiLets + "emit ts { out: \"@sovcommon/a.ts\", values: [one] }\nemit ts { out: \"@web/a.ts\", values: [two] }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := checkBuilt(t, "package "+builtPackage+"\n\n"+tc.emits)
			if len(b.codes) != 0 {
				t.Errorf("codes %v, want none:\n%s", b.codes, b.out)
			}
			if len(b.prog.Info.RefusedEmits) != 0 {
				t.Errorf("RefusedEmits %v, want none", b.prog.Info.RefusedEmits)
			}
		})
	}
}

// CODEGEN.md §2.1: an emit E8002 refuses, by any variant, is in Info.RefusedEmits; the one it is compared with is not.
func TestRefusedEmitsRecorded(t *testing.T) {
	for _, tc := range []struct {
		name, emits string
		refused     []int
	}{
		{"root", "emit go { out: \"@sovcommon/a\", package: \"a\" }\nemit go { out: \"@sovcommon/b\", package: \"b\" }\n", []int{1}},
		{"options", "emit go { out: \"@sovcommon/x\" }\nemit go { out: \"@web/x\" }\n", []int{1}},
		{"namespace", "emit cpp { out: \"@sovcommon/a\" }\nemit cpp { out: \"@web/a\", mode: data }\n", []int{1}},
		{"once", multiLets + "emit json { out: \"@sovcommon/a/\" }\nemit json { out: \"@web/a/\" }\nemit json { out: \"@services/a/\" }\n", []int{1, 2}},
		{"view", "emit view { out: \"@generated/a.view.json\" }\nemit view { out: \"@web/a.view.json\" }\n", []int{1}},
		{"a namespace check refuses is not compared", "emit cpp { out: \"@sovcommon/a\", namespace: \"std\" }\nemit cpp { out: \"@web/a\", namespace: \"std\", mode: data }\n", nil},
		{"a package from an out that does not resolve is not compared", "emit go { out: \"@nowhere/x\" }\nemit go { out: \"@elsewhere/x\" }\n", nil},
		{"a mode check refuses is not compared", "emit go { out: \"@sovcommon/x\", mode: zz }\nemit go { out: \"@web/x\", mode: zz }\n", nil},
		{"values that are no list are not compared", multiLets + "emit go { out: \"@sovcommon/x\", values: one }\nemit go { out: \"@web/x\", values: one }\n", nil},
		{"open that is no list is not compared", "emit go { out: \"@sovcommon/x\", mode: types, open: \"x\" }\nemit go { out: \"@web/x\", mode: types, open: \"x\" }\n", nil},
		{"the package from the first entry that resolves", "emit go { out: [\"@nowhere/x\", \"@sovcommon/x\"] }\nemit go { out: \"@web/x\" }\n", []int{1}},
		{"in order", "emit go { out: \"@sovcommon/a\", package: \"a\" }\nemit go { out: \"@sovcommon/b\", package: \"b\" }\nemit go { out: \"@web/c\", package: \"b\" }\n", []int{1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := checkBuilt(t, "package "+builtPackage+"\n\n"+tc.emits)
			var refused []int
			i := 0
			for _, d := range b.file.Decls {
				if e, ok := d.(*syntax.EmitDecl); ok {
					if b.prog.Info.RefusedEmits[e] {
						refused = append(refused, i)
					}
					i++
				}
			}
			if !slices.Equal(refused, tc.refused) {
				t.Errorf("refused emits %v, want %v:\n%s", refused, tc.refused, b.out)
			}
			if len(b.prog.Info.RefusedEmits) != len(tc.refused) {
				t.Errorf("RefusedEmits holds %d emits, want %d", len(b.prog.Info.RefusedEmits), len(tc.refused))
			}
		})
	}
}
