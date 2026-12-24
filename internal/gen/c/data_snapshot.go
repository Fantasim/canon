package cgen

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/fantasim/canonlang/internal/binwire"
	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

// The snapshot of a data emit's @reload values (CODEGEN.md §5.9 R7, §5.11, §8a.12 CBR-14): the static functions of each value's file, then the structs, the open and the scratch size of them together.
var (
	//go:embed text/bin/file_head.txt
	binFileHeadText string
	//go:embed text/bin/file_rows.txt
	binFileRowsText string
	//go:embed text/bin/file_held.txt
	binFileHeldText string
	//go:embed text/bin/snapshot.txt
	binSnapshotText string
	//go:embed text/bin/snapshot_check.txt
	binSnapshotCheckText string
	//go:embed text/bin/snapshot_open.txt
	binSnapshotOpenText string
	//go:embed text/bin/snapshot_size.txt
	binSnapshotSizeText string
	//go:embed text/bin/snapshot_get.txt
	binSnapshotGetText string
	//go:embed text/bin/snapshot_doc.txt
	binSnapshotDocText string
	//go:embed text/bin/snapshot_scratch_doc.txt
	binSnapshotScratchDocText string
	//go:embed text/bin/snapshot_size_doc.txt
	binSnapshotSizeDocText string
)

// columns are the key columns the refs of a row are looked up in as they are read (CBR-02, CBR-14): its own file's, or, when heads says so, those of the files a snapshot opens, whose checked heads its checks are passed; nil for a row that holds no such ref.
type columns struct {
	values []*ir.Value // whose column each is, by its place among the heads
	heads  bool
}

// name tells the columns of two functions apart, "" for none.
func (c *columns) name() string {
	switch {
	case c == nil:
		return ""
	case c.heads:
		return binHeadsDeclare // no value has that name
	}
	return c.values[0].Name
}

// parameter is what a function looking refs up in c is passed.
func (c *columns) parameter() parameter {
	if c.heads {
		return binHeadsParameter
	}
	return binKeysParameter
}

// columnOf is the column of c a ref of type t is looked up in, "" for none: a coded table's head holds a row of every member (`noRow`), so a held code finds one.
func (r *reader) columnOf(c *columns, t *ir.TypeRef) string {
	if c == nil || t.Ref == nil || t.Ref.Pkg != r.g.p.Name {
		return ""
	}
	i := slices.IndexFunc(c.values, func(v *ir.Value) bool { return v.Name == t.Ref.Value })
	switch {
	case i < 0 || !ir.IsContainer(c.values[i]) || c.values[i].Type.Coded != nil:
		return ""
	case c.heads:
		return fmt.Sprintf(cruntime.BinHeadsKeysFormat, i)
	}
	return binKeysVar
}

// refsInto is the test of a ref looked up in a column of c.
func (r *reader) refsInto(c *columns) func(*ir.TypeRef) bool {
	return func(t *ir.TypeRef) bool { return r.columnOf(c, t) != "" }
}

// snapshotFile is an @reload value as its snapshot opens it: its block, and its static functions, which read its file's head, check its rows, leave its container empty and fill it.
type snapshotFile struct {
	*dataValue
	headFn, rowsFn, emptyFn, keepFn string
}

// openTogether writes the static functions the snapshot opens @reload value d with, in place of an open of its own (R7).
func (d *dataValue) openTogether() {
	r, f := d.r, &snapshotFile{dataValue: d}
	static := func(stem string) string { return r.name(stem + underscore + d.root) }
	head := d.head("")
	f.headFn = static("head")
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binFileHeadText, f.headFn, d.v.Name, head))
	rows := d.chunks(r.together)
	d.checked, d.passed = r.levelsOf(d.rowType())
	d.stack = r.stackOf(d)
	scratch, bytes := "", ""
	if d.scratch {
		scratch = binScratchDeclare + argSep
	}
	if d.field != nil {
		bytes = "    const uint8_t *const bytes = h->k.b;\n"
	}
	f.rowsFn = static("rows")
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binFileRowsText, f.rowsFn, d.v.Name, scratch, slices.Index(r.together.values, d.v), bytes, binOpenLocalsText, rows))
	empty, kept := d.filled(cruntime.BinHeadBytes)
	f.emptyFn, f.keepFn = static("leave_empty"), static("keep")
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binFileHeldText, d.v.Name, f.emptyFn, d.typ, empty, f.keepFn, kept))
	r.files = append(r.files, f)
}

// snapshot is the block of a data emit's snapshot being written, as a value's is, over the files it opens.
type snapshot struct {
	*dataValue
	files            []*snapshotFile
	checkFn, emptyFn string // its static functions
	beside           string // the values' own blocks, which its stamp hashes too
}

// snapshot writes the snapshot of the emit's @reload values, once each has its block (CBR-14): its containers, the bytes it takes, its open, the scratch size it has when one of them takes a scratch, and a getter of each; nothing for an emit of none.
func (r *reader) snapshot() {
	if len(r.files) == 0 {
		return
	}
	s := &snapshot{files: r.files, dataValue: &dataValue{r: r, root: cruntime.CSnapshot, typ: r.g.pl.Snapshot()}}
	var reached []string
	for _, f := range s.files {
		s.scratch = s.scratch || f.scratch
		s.checked = max(s.checked, f.checked)
		s.beside += f.text
		reached = append(reached, f.reached)
	}
	s.reached = strings.Join(reached, space)
	s.structs()
	s.checks()
	s.opens()
	for _, f := range s.files {
		s.getter(f)
	}
	externs, reads := r.g.stampReads(s.reached)
	s.h.write(externs)
	s.h.write(strings.ReplaceAll(s.inl.String(), cruntime.BinReadsMark, reads))
	s.seal(s.beside)
}

// member is file f's container in the snapshot.
func (f *snapshotFile) member() string { return f.v.Name + underscore }

// structs writes the snapshot and the struct of its files' bytes, their members in the values' order (§5.11).
func (s *snapshot) structs() {
	var held, bytes writer
	for _, f := range s.files {
		held.line(1, memberFormat, f.typ, f.member())
		bytes.line(1, "const uint8_t *%s;", s.r.g.pl.SnapshotMember(f.v))
		bytes.line(1, memberFormat, sizeType, s.r.g.pl.SnapshotLen(f.v))
	}
	s.h.write(fmt.Sprintf(binSnapshotText, s.typ, held.String(), s.r.g.pl.SnapshotBytes(), bytes.String()))
}

// checks writes the function checking the files in R7's order, a trap for a NULL one with a length before the first is read (DECISIONS 786), every head, then every file's rows, a refusal naming its value, and the one emptying the containers, whose stores no compiler makes a call (CBR-13).
func (s *snapshot) checks() {
	r, pl := s.r, s.r.g.pl
	refuse := r.name("refuse_file")
	var given, heads, rows, empty writer
	for i, f := range s.files {
		v, scratch := f.v, ""
		if f.scratch {
			scratch = binScratchVar + argSep
		}
		given.line(1, binUnlostFormat, fmt.Sprintf(binNoFileFormat, pl.SnapshotMember(v), pl.SnapshotLen(v)))
		heads.line(1, "if (!%s(&heads[%d], in->%s, in->%s, err)) return %s(err, %[2]du);", f.headFn, i, pl.SnapshotMember(v), pl.SnapshotLen(v), refuse)
		rows.line(1, "if (!%s(heads, %serr)) return %s(err, %du);", f.rowsFn, scratch, refuse, i)
		empty.line(1, "%s(&s->%s);", f.emptyFn, f.member())
	}
	declared := ""
	if s.scratch {
		declared = binScratchDeclare + argSep
	}
	s.checkFn, s.emptyFn = r.name("check_files"), r.name("leave_files_empty")
	r.fns.blank()
	r.fns.write(fmt.Sprintf(binSnapshotCheckText, refuse, s.checkFn, pl.SnapshotBytes(), declared, given.String()+heads.String()+rows.String(), r.use(binStemPlain), s.emptyFn, s.typ, empty.String()))
}

// opens writes the snapshot's open and, where a value takes a scratch, its scratch size: one scratch, given back after every row, serves the files in turn (CBR-08).
func (s *snapshot) opens() {
	r, pl := s.r, s.r.g.pl
	var kept writer
	for i, f := range s.files {
		kept.line(1, "%s(&s->%s, &heads[%d]);", f.keepFn, f.member(), i)
	}
	stack := s.stack()
	w := word{
		doc: fmt.Sprintf(binSnapshotDocText, stack), ret: boolType, name: pl.Accessor(s.root, cruntime.COpen),
		params: fmt.Sprintf(cruntime.BinSnapshotParams, s.typ, pl.SnapshotBytes()), args: cruntime.BinSnapshotArgs,
	}
	if !s.scratch {
		w.body = fmt.Sprintf(binSnapshotOpenText, len(s.files), "", s.emptyFn, "", s.checkFn, "", kept.String())
		s.add(w, cruntime.BinReadsMark)
		return
	}
	u := r.scratchOf(s.checked, heldVar)
	size := pl.Accessor(s.root, cruntime.CScratchSize)
	w.doc += fmt.Sprintf(binSnapshotScratchDocText, size, u.bound)
	w.params, w.args = fmt.Sprintf(cruntime.BinSnapshotScratchParams, s.typ, pl.SnapshotBytes()), cruntime.BinSnapshotScratchArgs
	opened := fmt.Sprintf("    canon_bin_scratch_open(&%s, scratch, scratch_bytes);\n", u.own)
	w.body = fmt.Sprintf(binSnapshotOpenText, len(s.files), indent+u.held, s.emptyFn, opened, s.checkFn, addressMark+u.own+argSep, kept.String())
	s.add(w, cruntime.BinReadsMark)
	s.add(word{
		doc: fmt.Sprintf(binSnapshotSizeDocText, w.name, stack+u.bytes), ret: boolType, name: size,
		params: fmt.Sprintf(cruntime.BinSnapshotSizeParams, pl.SnapshotBytes()), args: cruntime.BinSnapshotSizeArgs,
		body: fmt.Sprintf(binSnapshotSizeText, len(s.files), u.measured, u.own, s.checkFn),
	}, "")
}

// stack is the most stack the snapshot's open takes, as stackOf is a value's (CBR-07): one file's at a time, with a head kept for each and two functions more between them.
func (s *snapshot) stack() int {
	most := 0
	for _, f := range s.files {
		most = max(most, f.stack)
	}
	return most + cruntime.BinStackFiles + cruntime.BinStackHead*len(s.files)
}

// getter writes the accessor of file f's container, out of line as every one that is no plain read of a container's own members (CBR-01).
func (s *snapshot) getter(f *snapshotFile) {
	name := s.r.g.pl.SnapshotGetter(f.v)
	stamped := s.r.g.pl.Stamped(name, zeroStamp)
	s.bases = append(s.bases, name)
	s.inl.write(fmt.Sprintf(binSnapshotGetText, f.typ, stamped, s.typ, f.v.Name, name))
	s.r.defs.blank()
	s.r.defs.line(0, "const %s *%s(const %s *s) {", f.typ, stamped, s.typ)
	s.r.defs.line(1, "return &s->%s;", f.member())
	s.r.defs.line(0, blockClose)
}

// scratchUse is how an open holds its caller's scratch, and a scratch size measures one: the local declared for each, the scratch in it, what the open's doc says of its levels, and the stack the measured ones take.
type scratchUse struct {
	held, measured, own, bound string
	bytes                      int
}

// scratchOf is the scratch of an open whose recursive values take checked words a level, 0 for none, its local named plain when it holds no level (CBR-08).
func (r *reader) scratchOf(checked int, plain string) scratchUse {
	if checked == 0 {
		decl := fmt.Sprintf("canon_bin_scratch %s;\n", plain)
		return scratchUse{held: decl, measured: decl, own: plain}
	}
	m := r.use(binStemLevels)
	return scratchUse{
		held: m + " m;\n    m.end = NULL;\n", measured: m + " m;\n    m.end = words;\n", own: "m.s",
		bound: fmt.Sprintf(" and %d for each of the %d levels a value may have", checked*binWordBytes, binwire.MaxDepth),
		bytes: binwire.MaxDepth * checked * binWordBytes,
	}
}
