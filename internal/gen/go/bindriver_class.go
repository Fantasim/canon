package gogen

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The dump function of each class (CONFORMANCE.md §9.2).
var (
	//go:embed text/bin_driver_record.txt
	binDriverRecordText string
	//go:embed text/bin_driver_variant.txt
	binDriverVariantText string
	//go:embed text/bin_driver_variant_case_format.txt
	binDriverVariantCaseFormat string
	//go:embed text/bin_driver_variant_empty_format.txt
	binDriverVariantEmptyFormat string
	//go:embed text/bin_driver_dependent.txt
	binDriverDependentText string
	//go:embed text/bin_driver_branch_format.txt
	binDriverBranchFormat string
	//go:embed text/bin_driver_text_format.txt
	binDriverTextFormat string
)

// class is the name of the dump function of the class key, written once whatever number of fields hold it: its type typ, the text of its function, the package holder whose class it is, and the statements body writes.
func (d *driver) class(key any, text, typ, holder string, body func() string) string {
	if n, ok := d.named[key]; ok {
		return n
	}
	n := fmt.Sprintf("dump_%d", len(d.named))
	d.named[key] = n
	prev := d.holder
	d.holder = holder
	stmts := body()
	d.holder = prev
	fmt.Fprintf(&d.classes, text, n, pointer+typ, stmts)
	return n
}

// record is the dump function of record rec.
func (d *driver) record(rec *ir.Record) string {
	typ := d.q(rec.Pkg, d.g.names.TypeName(rec))
	slots := d.g.names.RecordHook(rec).Slots
	return d.class(rec, binDriverRecordText, typ, rec.Pkg, func() string { return d.fields(rec.Fields, rec.Methods, slots) })
}

// caseClass is the dump function of the fields of case c of v.
func (d *driver) caseClass(v *ir.Variant, c *ir.Case) string {
	typ := d.q(v.Pkg, d.g.names.CaseName(v, c))
	slots := d.g.names.CaseHook(v, c).Slots
	return d.class(c, binDriverRecordText, typ, v.Pkg, func() string { return d.fields(c.Fields, c.Methods, slots) })
}

// fields is the dump of each field the file writes, then each stored result (CONFORMANCE.md §9.2 `record, case fields`).
func (d *driver) fields(fields []*ir.Field, fns []*ir.ExportFn, slots []ir.GoHookSlot) string {
	var b strings.Builder
	for _, f := range fields {
		b.WriteString(d.field(f, slots))
	}
	lead := d.text(driverStoredText)
	for _, fn := range fns {
		if fn.Kind != ir.FnTranslated {
			b.WriteString(lead + d.stored(fn, slots) + d.text(space))
			lead = ""
		}
	}
	return b.String()
}

// text is the statement writing the text s.
func (d *driver) text(s string) string { return fmt.Sprintf(binDriverTextFormat, strconv.Quote(s)) }

// field dumps field f of a record: nothing for an input; `~` for an optional of no value; its getter's value, a `bits` field in code order.
func (d *driver) field(f *ir.Field, slots []ir.GoHookSlot) string {
	defer d.g.enter(d.g.at + dot + f.Name)()
	if f.Input != nil {
		return ""
	}
	if f.Optional && f.Type.Kind == types.Never {
		return d.text(driverNoneText) + d.text(space)
	}
	hs, ok := hookSlotOf(slots, f)
	if !ok {
		d.g.failf(ErrMalformed, driverNoSlotFormat, d.g.at, f.Name)
		return ""
	}
	return d.slot("v", hs.Slot, "", f.Enc) + d.text(space)
}

// stored dumps a stored result: its getter's value, or a lookup over each parameter's domain.
func (d *driver) stored(fn *ir.ExportFn, slots []ir.GoHookSlot) string {
	hs, ok := hookSlotOf(slots, fn)
	if !ok {
		d.g.failf(ErrMalformed, driverNoSlotFormat, d.g.at, fn.Name)
		return ""
	}
	if hs.Finite == nil {
		return d.slot("v", hs.Slot, "", types.EncPlain)
	}
	return d.lookup(fn, hs.Finite)
}

// variant is the dump function of a variant: `<`, its case's ordinal, `>` and the case's fields; a case with no fields is `{}`.
func (d *driver) variant(v *ir.Variant) string {
	typ := d.q(v.Pkg, d.g.names.TypeName(v))
	return d.class(v, binDriverVariantText, typ, v.Pkg, func() string {
		var b strings.Builder
		for i, c := range v.Cases {
			if len(c.Fields) == 0 {
				fmt.Fprintf(&b, binDriverVariantEmptyFormat, i)
				continue
			}
			fmt.Fprintf(&b, binDriverVariantCaseFormat, i, d.g.names.AsName(c), d.caseClass(v, c))
		}
		return b.String()
	})
}

// dependent is the dump function of a dependent type: `D`, the branch's index among those that are not Never, and the branch's value (CONFORMANCE.md §9.2 `dependent value`).
func (d *driver) dependent(dep *ir.Dependent) string {
	typ := d.q(dep.Pkg, d.g.names.TypeName(dep))
	names := d.g.names.Dependent(dep)
	return d.class(dep, binDriverDependentText, typ, dep.Pkg, func() string {
		var b strings.Builder
		for i, br := range dep.Branches {
			x := d.tmp()
			fmt.Fprintf(&b, binDriverBranchFormat, i, x, names.Branches[i].As, d.shape(br.Type, x))
		}
		return b.String()
	})
}
