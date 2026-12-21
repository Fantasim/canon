package clayout

import "slices"

// Op is one read step of a getter (CL-14).
type Op uint8

// At is where a read step reads.
type At uint8

// Step is one read step: its operation, the array it reads, and where.
type Step struct {
	Op Op
	Of ArrayKind
	At At
}

// Read is the steps the getter of a (form, coding, element) is written from.
type Read struct {
	Form   Form
	Coding Coding
	Elem   Elem
	Steps  []Step
}

// Reads is the step table (CL-14), the one table gen/c renders getters from.
func Reads() []Read { return slices.Clone(reads) }

// Steps are the steps of (form, coding, element), false for a triple the chooser never returns.
func Steps(f Form, c Coding, e Elem) ([]Step, bool) {
	i := slices.IndexFunc(reads, func(r Read) bool { return r.Form == f && r.Coding == c && r.Elem == e })
	if i < 0 {
		return nil, false
	}
	return reads[i].Steps, true
}
