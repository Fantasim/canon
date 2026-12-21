package ir

import (
	"strconv"
	"strings"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// Container is pfx_<V>, V of the Canon name (CN-03; DECISIONS 744 (3)).
func (pl *CNamePlan) Container(v *Value) string { return pl.name(UpperCamel(v.Name)) }

// Acquire is pfx_Get<V>, V renamed by @c(name:) (CN-03, CN-10, CS-10).
func (pl *CNamePlan) Acquire(v *Value) string {
	return pl.name(cruntime.CGet + cWord(v.C, UpperCamel(v.Name)))
}

// Stamped is name stamped, pfx_d_<name after the prefix>_L<h> (CN-03, CS-04).
func (pl *CNamePlan) Stamped(name, h string) string {
	return pl.name(cruntime.CDetail, strings.TrimPrefix(name, pl.e.CPrefix+underscore)+cStampMark+h)
}

// ArrayStem is the n-th array of owner, a Container or a FnName, which Stamped stamps (CN-03).
func (pl *CNamePlan) ArrayStem(owner string, n int) string {
	return owner + underscore + strconv.Itoa(n)
}

// Pool is the package's pool pfx_d_pool, unstamped (CN-03, CL-15).
func (pl *CNamePlan) Pool() string { return pl.name(cruntime.CDetail, cPool) }

// FnName is a package fn's function pfx_<Fn>, renamed by @c(name:) (CN-03, CN-10; CS-24, CS-25).
func (pl *CNamePlan) FnName(fn *ExportFn) string { return pl.name(fnWord(fn)) }

func fnWord(fn *ExportFn) string { return cWord(fn.C, UpperCamel(fn.Name)) }

// FnResult is the value <fn>Result a package fn's structured result is, nil for none (CL-19, CS-24, CS-25; DECISIONS 737 (5)).
func FnResult(fn *ExportFn) *Value {
	if !cStructuredKinds[refBare(&fn.Result).Kind] {
		return nil
	}
	out := &Value{Name: fn.Name + cruntime.CResult, Type: fn.Result, V: fn.Value}
	switch fn.Kind {
	case FnTranslated:
		return nil
	case FnLookup:
		out.Type, out.V = TypeRef{Kind: types.List, Elem: &fn.Result}, nil
		if fn.Table != nil {
			out.V = &value.List{Elems: fn.Table.Cells}
		}
	case FnPrecomputed: // its own result, as it is
	}
	return out
}

// RootPosition is a value's root position <V> (CN-04).
func (pl *CNamePlan) RootPosition(v *Value) string { return UpperCamel(v.Name) }

// FieldPosition is field f's position at p, <P>_<F> (CN-04).
func (pl *CNamePlan) FieldPosition(p string, f *Field) string { return p + underscore + fieldWord(f) }

// ElemPosition is <P>_Elem, a collection's collection elements (CN-04).
func (pl *CNamePlan) ElemPosition(p string) string { return p + underscore + cruntime.CElem }

// CasePosition is case c's position at p, <P>_<Case> (CN-04, CS-13).
func (pl *CNamePlan) CasePosition(p string, c *Case) string { return p + underscore + caseWord(c) }

// CellPosition is method fn's cells at p, <P>_<Fn>Cell (CN-04, CS-20).
func (pl *CNamePlan) CellPosition(p string, fn *ExportFn) string {
	return p + underscore + fnWord(fn) + cruntime.CCell
}

// SegmentPosition is recursive class c's segment in v, <V> or <V>_<C> (CN-04, CL-02).
func (pl *CNamePlan) SegmentPosition(v *Value, c Type) string {
	if rowClass(&v.Type) == c {
		return pl.RootPosition(v)
	}
	return pl.RootPosition(v) + underscore + segmentWord(c)
}

// Row is position p's row type pfx_<P>Row (CN-04, CS-06).
func (pl *CNamePlan) Row(p string) string { return pl.name(p + cruntime.CRow) }

// Accessor is word's accessor at p, pfx_<P>_<word> (CN-05).
func (pl *CNamePlan) Accessor(p, word string) string { return pl.name(p, word) }

// Getter is field f's getter at p, pfx_<P>_Get<F>, then suffix (Value, Branch, BranchAs(b)) (CN-05, CS-11, CS-13).
func (pl *CNamePlan) Getter(p string, f *Field, suffix string) string {
	return pl.name(p, cruntime.CGet+fieldWord(f)+suffix)
}

func caseWord(c *Case) string { return cWord(c.C, UpperCamel(c.Name)) }

func segmentWord(c Type) string {
	switch x := c.(type) {
	case *Record:
		return cWord(x.C, UpperCamel(x.Name))
	case *Variant:
		return cWord(x.C, UpperCamel(x.Name))
	}
	return UpperCamel(c.QName())
}

// rowClass is the class a value's rows are instances of, nil for none (CL-02).
func rowClass(t *TypeRef) Type {
	if (t.Kind == types.Table || t.Kind == types.List) && t.Elem != nil {
		t = t.Elem
	}
	return classOf(t)
}

func classOf(t *TypeRef) Type {
	if t.Kind == types.Record || t.Kind == types.Variant {
		return t.Named
	}
	return nil
}
