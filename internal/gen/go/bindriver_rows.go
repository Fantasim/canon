package gogen

import (
	_ "embed"
	"fmt"
	"slices"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The names of a row in the run function of a container, and the address rule of DECISIONS 401.
var (
	//go:embed text/bin_driver_row.txt
	binDriverRow string
	//go:embed text/bin_driver_row_record.txt
	binDriverRowRecord string
	//go:embed text/bin_driver_row_id.txt
	binDriverRowID string
	//go:embed text/bin_driver_find_format.txt
	binDriverFindFormat string
	//go:embed text/bin_driver_coded_format.txt
	binDriverCodedFormat string
	//go:embed text/bin_driver_call_format.txt
	binDriverCallFormat string
	//go:embed text/bin_driver_str_format.txt
	binDriverStrFormat string
	//go:embed text/bin_driver_get_format.txt
	binDriverGetFormat string
)

// rows is the run function of a table or keyed list v: each row's dump, `K:` and each key's dump, for a table `R:` and the retired marks, then the address rule of every row (CONFORMANCE.md §9.2, DECISIONS 401).
func (d *driver) rows(v *ir.Value, name, open string) string {
	rec, ok := ir.GoRootClass(v).(*ir.Record)
	if !ok {
		d.g.failf(ErrMalformed, driverValueFormat, v.Name)
		return ""
	}
	row := binDriverRow
	if v.Type.Kind == types.Table && rec.Pkg != d.g.p.Name {
		row = binDriverRowRecord
	}
	dump := fmt.Sprintf(binDriverCallFormat, d.record(rec), row)
	if v.Type.Kind == types.Table {
		keys, check := d.tableKeys(v, rec)
		return fmt.Sprintf(binDriverRowsText, name, open, dump, keys, binDriverRetiredText, check)
	}
	keys, check := d.keyedKeys(v, rec)
	return fmt.Sprintf(binDriverRowsText, name, open, dump, keys, "", check)
}

// idFn is the driver's function that reads a table id as its key text: a string id is its own text, a coded id's String (CODEGEN.md §5.3).
func idFn(coded bool) string {
	if coded {
		return "idObj"
	}
	return "idStr"
}

// tableKeys are a table's key dump (an entry's key, a String) and its address rule: Find by the key, and for a coded table Get by the id and FindBy<code> by the code.
func (d *driver) tableKeys(v *ir.Value, rec *ir.Record) (keys, check string) {
	fn := idFn(v.Type.Coded != nil)
	keys = fmt.Sprintf(binDriverStrFormat, fn, binDriverRowID)
	check = fmt.Sprintf(binDriverFindFormat, fn+lparen+binDriverRowID+rparen)
	at, coded := ir.CodeField(v)
	if !coded {
		return keys, check
	}
	f := rec.Fields[at]
	return keys, check + fmt.Sprintf(binDriverCodedFormat, d.g.names.FindByName(f), d.call(binDriverRow, d.g.names.Slot(f).Getter, ""))
}

// keyedKeys are a keyed list's key dump (its key field as the record's getter gives it, a ref's key without its `@`) and its address rule: Find by the key.
func (d *driver) keyedKeys(v *ir.Value, rec *ir.Record) (keys, check string) {
	f := d.g.keyField(v.Type)
	hs, ok := hookSlotOf(d.g.names.RecordHook(rec).Slots, f)
	if !ok {
		d.g.failf(ErrMalformed, driverNoSlotFormat, v.Name, f.Name)
		return "", ""
	}
	getter := hs.Slot.Getter
	if hs.Slot.Ref != nil {
		getter = hs.Slot.KeyGetter
	}
	kv := d.tmp()
	get := fmt.Sprintf(binDriverGetFormat, kv, d.call(binDriverRow, getter, ""))
	return get + d.keyShape(f.Type, kv), get + fmt.Sprintf(binDriverFindFormat, kv)
}

// call is the call of method name of recv with args.
func (d *driver) call(recv, name, args string) string {
	return recv + dot + name + lparen + args + rparen
}

// hookSlotOf is the hook slot of item, a field or a stored fn.
func hookSlotOf(slots []ir.GoHookSlot, item any) (ir.GoHookSlot, bool) {
	i := slices.IndexFunc(slots, func(s ir.GoHookSlot) bool { return s.Field == item || s.Fn == item })
	if i < 0 {
		return ir.GoHookSlot{}, false
	}
	return slots[i], true
}
