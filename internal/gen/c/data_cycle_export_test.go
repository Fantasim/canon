package cgen

import (
	"fmt"

	cruntime "github.com/fantasim/canonlang/internal/gen/c/runtime"
	"github.com/fantasim/canonlang/internal/ir"
)

// slot is a member of a view: its type, and whether it is a canon_rec, a value of its own class's cycle (CS-17).
type slot struct {
	t   *ir.TypeRef
	rec bool
}

// recursive reports a class each of whose occurrences below the rows is read at its segment's position (CL-02, CN-04).
func (d *dataDriver) recursive(c ir.Type) bool { return d.cycles.Recursive(c) }

// segment is recursive class c's position in the value being read.
func (d *dataDriver) segment(c ir.Type) string {
	return d.g.pl.SegmentPosition(d.g.pl.RootPosition(d.v), &d.v.Type, c)
}

// cut reports field f of class held as a canon_rec.
func (d *dataDriver) cut(class any, f *ir.Field) bool {
	name := d.cases[class]
	if rec, ok := class.(*ir.Record); ok {
		name = rec.QName()
	}
	return d.g.cutClass(name, f)
}

// levelBytes is the size of one level of a recursive value of v as its open's checks keep it, the Lv its header states (CBR-08), 0 for a value that holds none.
func (d *dataDriver) levelBytes(v *ir.Value) int {
	of, err := newDataDriver(d.g.p, d.g.e)
	if err == nil {
		r := newReader(of.g)
		if err = r.value(v); err == nil {
			checked, _ := r.levelsOf((&dataValue{v: v}).rowType())
			return checked * binWordBytes
		}
	}
	d.g.err = err
	return 0
}

// StateType is the type StateBits names in its error.
const StateType = "states.Wide"

// StateBits are the bits a state gives the place it goes on from, and the bit its class starts at, for a cycle of so many classes, functions a class and places a function (DECISIONS 784 (3)).
func StateBits(classes, parts, places int) (place, class int, err error) {
	cy, r := &cycle{classes: make([]*stepClass, classes), parts: parts, backs: places}, &reader{g: &gen{}}
	cy.split(r, &ir.Record{Pkg: "states", Name: "Wide"})
	return cy.bits.part, cy.bits.class, r.g.err
}

// held prints the present member x: a canon_rec's value through its class's ReadRec, which reads it the same again (CS-17).
func (d *dataDriver) held(s slot, x string) string {
	if !s.rec {
		return d.member(s.t, x)
	}
	c, y := classOf(bare(s.t)), d.fresh("y")
	read := fmt.Sprintf("    %s(v, %s, &%s);\n", d.g.pl.Accessor(d.segment(c), cruntime.CReadRec), x, y)
	return fmt.Sprintf("    { %[1]s %[2]s; memset(&%[2]s, 0x5a, sizeof %[2]s);\n%[3]s    %[4]s(v, &%[2]s); }\n", d.viewName(c), y, read, d.show(c))
}

// absent checks the member x of an absent value, a canon_rec's of no place.
func (d *dataDriver) absent(s slot, x string) string {
	if !s.rec {
		return d.zero(s.t, x)
	}
	return fmt.Sprintf("    if (%[1]s.p_ != NULL || %[1]s.at_ != 0u) fail(\"!zero %[1]s\");\n", x)
}
