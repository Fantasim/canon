package clayout

import (
	"fmt"
	"io"
	"strings"
)

// Record is v's layout record (CL-22): every array in emission order, its segments' columns and their
// collections' Find, its id block, its lookups; each array's name, form, coding, width, base, count,
// dictionary length and the array it shares. It is never written into an output.
func (v *Value) Record() string {
	var b strings.Builder
	for _, s := range v.Segments {
		for _, c := range s.Columns {
			writeColumn(&b, c)
		}
		writeLookup(&b, s.Find)
	}
	if v.IDs != nil {
		v.IDs.record(&b)
	}
	for _, l := range v.Lookups {
		writeLookup(&b, l)
	}
	return b.String()
}

// Record is the id block's record, for a coded table whose value is not baked.
func (ids *IDs) Record() string {
	var b strings.Builder
	ids.record(&b)
	return b.String()
}

func (ids *IDs) record(w io.Writer) {
	writeColumn(w, ids.Keys)
	if ids.value == nil {
		writeColumn(w, ids.Retired)
	}
	if ids.Codes != nil {
		writeColumn(w, ids.Codes)
	}
	writeLookup(w, ids.Find)
	writeLookup(w, ids.OfCode)
}

// Record is an enum's or a variant kind's record: its tables and its lookups.
func (e *Enum) Record() string {
	var b strings.Builder
	for _, c := range []*Column{e.Names, e.Wires, e.Retired, e.Codes} {
		if c != nil {
			writeColumn(&b, c)
		}
	}
	writeLookup(&b, e.FromWire)
	writeLookup(&b, e.OfCode)
	return b.String()
}

// Signed reports a column whose codes are two's-complement values, ordered as signed (CL-04, CL-21).
func (c *Column) Signed() bool { return c.signed }

// String is the form's name in the record.
func (f Form) String() string { return formNames[f] }

// String is the coding's name in the record.
func (c Coding) String() string { return codingNames[c] }

func writeColumn(w io.Writer, c *Column) {
	for _, a := range c.Arrays {
		writeArray(w, a, c.Form, c.Coding, c.Dict)
	}
}

// writeLookup writes a lookup's index array with the lookup's base, and a line with no array for a direct,
// offset or search form that has none (CL-22).
func writeLookup(w io.Writer, l *Lookup) {
	if l == nil || l.Index == nil && !basedLookups[l.Form] {
		return
	}
	a := Array{Name: l.name}
	if l.Index != nil {
		a = *l.Index
	}
	a.Base = l.Base
	writeArray(w, &a, l.Form, CodingFOR, 0)
}

func writeArray(w io.Writer, a *Array, f Form, c Coding, dict int) {
	shares := a.Shares
	if shares == "" {
		shares = noShare
	}
	_, _ = fmt.Fprintf(w, fmtRecord, a.Name, f, c, a.Width, a.Base, a.Count, dict, shares)
}
