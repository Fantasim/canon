package cgen

import "github.com/fantasim/canonlang/internal/ir"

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
