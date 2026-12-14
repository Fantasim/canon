package gogen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// How a getter of a slot is read: the value as it stands or in a pair with its presence, an optional one in an if, a resolved ref's entries (CODEGEN.md §5.8).
var (
	//go:embed text/bin_driver_pair_format.txt
	binDriverPairFormat string
	//go:embed text/bin_driver_present_format.txt
	binDriverPresentFormat string
	//go:embed text/bin_driver_entry_format.txt
	binDriverEntryFormat string
	//go:embed text/bin_driver_entries_format.txt
	binDriverEntriesFormat string
	//go:embed text/bin_driver_nonnil_format.txt
	binDriverNonNilFormat string
	//go:embed text/bin_driver_equal_format.txt
	binDriverEqualFormat string
)

// slot dumps slot s of recv, called with args: its getter's value, `~` for an optional of no value, a ref by its key's getter whose entries must resolve (CODEGEN.md §5.8); a `bits` field is its mask's members.
func (d *driver) slot(recv string, s ir.GoSlot, args string, enc types.Enc) string {
	if s.Ref != nil {
		return d.refSlot(recv, s, args)
	}
	shape := func(x string) string { return d.shape(s.T, x) }
	if enc == types.EncBits {
		shape = func(x string) string { return d.bits(s.T, x) }
	}
	out, _ := d.cell(s.Optional, s.OK, d.call(recv, s.Getter, args), shape)
	return out
}

// cell reads call into a local and dumps it with shape: an optional one in a pair with its presence (pair) or nil for none, the name of the presence local the second result.
func (d *driver) cell(optional, pair bool, call string, shape func(string) string) (stmts, ok string) {
	x := d.tmp()
	switch {
	case !optional:
		return fmt.Sprintf(binDriverGetFormat, x, call) + shape(x), ""
	case pair:
		ok = d.tmp()
		return fmt.Sprintf(binDriverPairFormat, x, ok, call) + fmt.Sprintf(binDriverPresentFormat, ok, shape(x)), ok
	}
	return fmt.Sprintf(binDriverGetFormat, x, call) + fmt.Sprintf(binDriverPresentFormat, fmt.Sprintf(binDriverNonNilFormat, x), shape(x)), ""
}

// refSlot dumps a ref, or a list of refs, by its key getter, and when the entries are resolved (Main) requires every one to be there: a reader refuses a key that resolves to no entry.
func (d *driver) refSlot(recv string, s ir.GoSlot, args string) string {
	shape := func(x string) string { return d.shape(s.T, x) }
	out, ok := d.cell(s.Optional, s.Optional, d.call(recv, s.KeyGetter, args), shape)
	if !s.Main {
		return out
	}
	return out + d.entries(d.call(recv, s.Getter, args), s, ok)
}

// entries requires the entries a resolved ref's getter returns: present exactly when its key is (ok), and in a list each one.
func (d *driver) entries(call string, s ir.GoSlot, ok string) string {
	e := d.tmp()
	if !s.List {
		cond := fmt.Sprintf(binDriverNonNilFormat, e)
		if s.Optional {
			cond = fmt.Sprintf(binDriverEqualFormat, lparen+cond+rparen, ok)
		}
		return fmt.Sprintf(binDriverGetFormat, e, call) + fmt.Sprintf(binDriverEntryFormat, cond)
	}
	if !s.OK {
		return fmt.Sprintf(binDriverGetFormat, e, call) + fmt.Sprintf(binDriverEntriesFormat, e, d.tmp())
	}
	got := d.tmp()
	return fmt.Sprintf(binDriverPairFormat, e, got, call) + fmt.Sprintf(binDriverEntryFormat, fmt.Sprintf(binDriverEqualFormat, got, ok)) + fmt.Sprintf(binDriverEntriesFormat, e, d.tmp())
}

// lookup dumps a lookup: `F[`, each parameter's domain followed by `;`, then each cell followed by a space, then `]` (CONFORMANCE.md §9.2 `record`); the first parameter's loop is the outermost.
func (d *driver) lookup(fn *ir.ExportFn, f *ir.GoFinite) string {
	var heads strings.Builder
	var loops []func(string) string
	args := make([]string, len(fn.Params))
	for i, p := range fn.Params {
		args[i] = d.tmp()
		head, loop := d.domain(fn, i, p.Type, args[i])
		heads.WriteString(head)
		loops = append(loops, loop)
	}
	cell := d.slot("v", f.Result, strings.Join(args, listSep), types.EncPlain) + d.text(space)
	for _, loop := range slices.Backward(loops) {
		cell = loop(cell)
	}
	return fmt.Sprintf(binDriverLookupFormat, heads.String(), cell)
}
