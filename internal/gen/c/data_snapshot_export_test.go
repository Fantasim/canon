package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
)

// The data driver's texts of a snapshot (TestCBinSnapshotHostile): one @reload value's container left empty or read whole, the open with the scratch it needs, the snapshot of a request.
var (
	//go:embed testdata/drivers/data_reloaded.c.txt
	dataReloadedText string
	//go:embed testdata/drivers/data_snapshot_scratch.c.txt
	dataSnapshotScratchText string
	//go:embed testdata/drivers/data_snapshot.c.txt
	dataSnapshotText string
)

// togetherFormat declares the snapshot whose values are being printed.
const togetherFormat = "static const %s *together;\n"

// reloaded are the functions of @reload value v: what its container is after a refusal, else its rows, keys and retired marks.
func (d *dataDriver) reloaded(v *ir.Value) string {
	left, body := d.reading(v)
	return fmt.Sprintf(dataReloadedText, v.Name, d.typ, strings.ReplaceAll(left, "c.", "v->"), body)
}

// snapshot is the function opening the files of every @reload value of the emit together, and its call; "" for an emit of none.
func (d *dataDriver) snapshot() (text, call string) {
	values, pl := d.g.pl.SnapshotValues(), d.g.pl
	if len(values) == 0 {
		return "", ""
	}
	var names, in, left, shown, empty strings.Builder
	bound, scratch := 0, false
	for i, v := range values {
		held := fmt.Sprintf("%s(&s)", pl.SnapshotGetter(v))
		fmt.Fprintf(&names, "%q, ", v.Name+types.BinaryDataExt)
		fmt.Fprintf(&in, "    in.%s = given[%d];\n    in.%s = lens[%[2]d];\n", pl.SnapshotMember(v), i, pl.SnapshotLen(v))
		fmt.Fprintf(&left, "        left_%s(%s);\n", v.Name, held)
		fmt.Fprintf(&shown, "        shown_%s(%s, given[%d]);\n", v.Name, held, i)
		fmt.Fprintf(&empty, "        if (%s(s)->b_ != NULL) fail(\"!left\");\n", pl.SnapshotGetter(v))
		bound, scratch = max(bound, d.levelBytes(v)*binwire.MaxDepth), scratch || pl.TakesScratch(v)
	}
	open := pl.Helper(pl.Snapshot(), cruntime.COpen) + "(&s, &in, &err)"
	if scratch {
		open = "opened_snapshot(&s, &in, longest, &err)"
		text = fmt.Sprintf(dataSnapshotScratchText, d.g.e.CPrefix, bound, empty.String())
	} else {
		in.WriteString("    (void)longest;\n")
	}
	text += fmt.Sprintf(dataSnapshotText, d.g.e.CPrefix, names.String(), len(values), in.String(), open, left.String(), shown.String())
	return text, "    if (strcmp(value, \"snapshot\") == 0) { read_snapshot(bytes, len); return true; }\n"
}

// across checks that a ref x of a value of the snapshot into one of it is found by the target's Find, or Get for a coded id (CODEGEN.md §8a.12 CBS-07, CBR-14); "" for any other type and value.
func (d *dataDriver) across(t *ir.TypeRef, x string) string {
	ref, unless := t, ""
	if t.Kind == types.LitUnion && t.Elem.Kind == types.Ref {
		ref = t.Elem
		for _, l := range t.Literals {
			unless += fmt.Sprintf("!same_text(%s, canon_str_of(%q)) && ", x, l)
		}
	}
	if !d.v.Reload || ref.Kind != types.Ref || ref.Ref.Pkg != d.g.p.Name {
		return ""
	}
	pl := d.g.pl
	i := slices.IndexFunc(pl.SnapshotValues(), func(v *ir.Value) bool { return v.Name == ref.Ref.Value })
	if i < 0 {
		return ""
	}
	v := pl.SnapshotValues()[i]
	root, held := pl.RootPosition(v), fmt.Sprintf("%s(together)", pl.SnapshotGetter(v))
	if v.Type.Coded != nil {
		return fmt.Sprintf("    (void)%s(%s, %s);\n", pl.Accessor(root, cruntime.CGet), held, x)
	}
	return fmt.Sprintf("    { %s r; if (%s!%s(%s, %s, &r)) fail(\"!Find across\"); }\n", pl.Row(root), unless, pl.Accessor(root, cruntime.CFind), held, x)
}
