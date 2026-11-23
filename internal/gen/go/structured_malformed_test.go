package gogen_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"

	gogen "github.com/fantasim/canonlang/internal/gen/go"
	"github.com/fantasim/canonlang/internal/ir"
	"github.com/fantasim/canonlang/internal/types"
	"github.com/fantasim/canonlang/internal/value"
)

// structMalformed are the structured-value shapes gen/go refuses (CODEGEN.md §5.10; DECISIONS 524-527): an optional that no optional node writes, a record literal of a type that is no record or with a field the record lacks, a loop over what is no list, a read of an optional local no let binds, and a package fn reading self.
func structMalformed(c *ctl) map[string]malformed {
	noneInt := lit(optT(intT), &value.None{})
	gadget := ir.TypeRef{Kind: types.Record, Named: c.gadget}
	return map[string]malformed{
		"an optional that is no optional node":  over(intT, num(1), &ir.Coalesce{T: intT, X: noneInt, Y: lit0(1)}, gogen.OptionalFormat, noneInt, malformedFn),
		"a record literal of a non-record type": over(intT, num(1), &ir.RecordLit{T: intT}, gogen.RecordFormat, gogen.KindText(types.Int), malformedFn),
		"a record literal with a field the record lacks": over(intT, num(1), &ir.RecordLit{T: gadget, Fields: []ir.RecordField{{Index: 7, X: lit0(1)}}},
			gogen.FieldIndexFormat, 7, gogen.QName(c.gadget), malformedFn),
		"a for over what is no list": over(intT, num(1), blk(&ir.ForList{Var: "x", List: lit0(1), Body: blk()}, ret(lit0(0))), gogen.ForOverFormat, malformedFn),
		"an optional local no let binds": over(intT, num(1), &ir.If{T: intT, Cond: &ir.IsNone{T: boolT, X: &ir.LocalRef{T: optT(intT), Name: "nowhere"}}, Then: lit0(1), Else: lit0(0)},
			gogen.NoOptionalFormat, "nowhere", malformedFn),
	}
}

// CODEGEN.md §5.10, DECISIONS 524-527: what the translator never writes of the structured values is ErrMalformed with the text its own guard writes, never silent code.
func TestStructuredMalformed(t *testing.T) {
	cases := structMalformed(newCtl())
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		c := newCtl()
		p := c.pkg()
		fn := ctlFn(t, p, malformedFn)
		m := structMalformed(c)[name]
		fn.Params, fn.Body = []*ir.Param{{Name: "x", Type: m.param}}, m.body
		fn.Vectors = []*ir.Vector{{Args: vals(m.arg), Want: num(0)}}
		want := fmt.Errorf("%w: "+m.format, append([]any{gogen.ErrMalformed}, m.args...)...)
		if _, err := gogen.Generate(p, p.Emits[0]); !errors.Is(err, gogen.ErrMalformed) || err.Error() != want.Error() {
			t.Errorf("%s: got %v, want %v", name, err, want)
		}
	}
}

// CODEGEN.md §5.10 (DECISIONS 524): a package fn has no self, so a read of it is malformed, named by its fn.
func TestStructuredPackageFnReadsNoSelf(t *testing.T) {
	c := newCtl()
	p := c.pkg()
	fn := ctlFn(t, p, "incr")
	fn.Params = []*ir.Param{{Name: "g", Type: ir.TypeRef{Kind: types.Record, Named: c.gadget}}}
	fn.Reads = []*ir.Read{{Name: "r", Path: []string{"shape"}, Type: c.shapeT}}
	fn.Body = lit0(1)
	fn.Vectors = []*ir.Vector{{Recv: vals(kind(0)), Args: []value.Value{nil}, Want: num(1)}}
	want := fmt.Errorf("%w: "+gogen.NoSelfFormat, gogen.ErrMalformed, "incr")
	if _, err := gogen.Generate(p, p.Emits[0]); !errors.Is(err, gogen.ErrMalformed) || err.Error() != want.Error() {
		t.Errorf("got %v, want %v", err, want)
	}
}
