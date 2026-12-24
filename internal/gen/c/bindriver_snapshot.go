package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The open of a snapshot (CODEGEN.md §8a.12 CBR-14), and a ref looked up in another of its values.
var (
	//go:embed text/bindriver/run_snapshot.txt
	bdRunSnapshotText string
	//go:embed text/bindriver/run_snapshot_scratch.txt
	bdRunSnapshotScratchText string
	//go:embed text/bindriver/snapshot_bytes.txt
	bdSnapshotBytesText string
	//go:embed text/bindriver/snapshot_read.txt
	bdSnapshotReadText string
	//go:embed text/bindriver/across_id.txt
	bdAcrossIDText string
	//go:embed text/bindriver/across_key.txt
	bdAcrossKeyText string
	//go:embed text/bindriver/across_wire.txt
	bdAcrossWireText string
)

// snapshot is the function opening the files of every @reload value of the emit together and reading the one a request names, the declaration of the snapshot being read, and the calls of a request for each; "" each for an emit of none.
func (d *binDriver) snapshot() (run, together, calls string) {
	pl := d.g.pl
	values := pl.SnapshotValues()
	if len(values) == 0 {
		return "", "", ""
	}
	var names, labels, in, reads, called strings.Builder
	for i, v := range values {
		names.WriteString(quoted(v.Name) + argSep)
		labels.WriteString(quoted(v.Name+types.BinaryDataExt) + argSep)
		fmt.Fprintf(&in, bdSnapshotBytesText, pl.SnapshotMember(v), pl.SnapshotLen(v), i)
		fmt.Fprintf(&reads, bdSnapshotReadText, i, v.Name, pl.SnapshotGetter(v))
		fmt.Fprintf(&called, bdCallText, quoted(v.Name), bdSnapshotRun, bdValueRest)
	}
	open := pl.Helper(pl.Snapshot(), cruntime.COpen)
	call := open + bdSnapshotArgs
	if slices.ContainsFunc(values, pl.TakesScratch) {
		run, call = fmt.Sprintf(bdRunSnapshotScratchText, pl.Snapshot(), pl.SnapshotBytes(), pl.Helper(pl.Snapshot(), cruntime.CScratchSize), open), bdSnapshotOpen+bdSnapshotArgs
	}
	run += fmt.Sprintf(bdRunSnapshotText, names.String(), labels.String(), len(values), pl.Snapshot(), pl.SnapshotBytes(), in.String(), call, reads.String())
	return run, fmt.Sprintf(bdTogetherFormat, pl.Snapshot()), called.String()
}

// across checks that a ref x of a value of the snapshot into one of it is found by the target's Find, or Get for a coded id (CODEGEN.md §8a.12 CBS-07, CBR-14), one beside literals, whose member is the key's wire text, by Find where it is none of them; "" for any other type and value, a ref through a `let` path included, which is looked up nowhere (CODEGEN.md §5.8).
func (d *binDriver) across(t *ir.TypeRef, x string) string {
	ref, unless := t, ""
	if t.Kind == types.LitUnion && t.Elem != nil && t.Elem.Kind == types.Ref {
		ref = t.Elem
		for _, l := range t.Literals {
			unless += fmt.Sprintf(bdUnlessFormat, x, quoted(l))
		}
	}
	if !d.v.Reload || ref.Kind != types.Ref || ref.Ref.Pkg != d.g.p.Name || len(ref.Ref.Path) > 0 {
		return ""
	}
	pl := d.g.pl
	values := pl.SnapshotValues()
	i := slices.IndexFunc(values, func(v *ir.Value) bool { return v.Name == ref.Ref.Value })
	if i < 0 {
		return ""
	}
	root, held := pl.RootPosition(values[i]), fmt.Sprintf(callFormat, pl.SnapshotGetter(values[i]), bdTogether)
	if ref == t && values[i].Type.Coded != nil {
		return fmt.Sprintf(bdAcrossIDText, pl.Accessor(root, cruntime.CGet), held, x)
	}
	row, find := pl.Row(root), pl.Accessor(root, cruntime.CFind)
	if keyed := &values[i].Type; ref != t && keyed.KeyedBy != nil {
		if typ := d.leafType(&keyField(keyed).Type); typ != strType {
			return fmt.Sprintf(bdAcrossWireText, row, unless, typ, pl.Helper(typ, cruntime.CFromWire), find, x, held)
		}
	}
	return fmt.Sprintf(bdAcrossKeyText, row, unless, find, held, x)
}
