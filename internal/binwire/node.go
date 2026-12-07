package binwire

import "github.com/fantasim/canonlang/internal/ir"

// Doc is a decoded binary data file, as Node trees: its kind, rows, keys, package functions and retired bits (BINARY.md §5).
type Doc struct {
	Kind    int
	Rows    []Node
	Keys    []Node
	Fns     []Node
	Retired []bool
	v       *ir.Value
	fns     []*ir.ExportFn
}

// Node is one decoded value, as the verdict dump of ADR-0028 §9.2 (CONFORMANCE §9.2) reads it: its form and what that form holds.
type Node struct {
	form nodeForm
	elem elemForm
	n    int64
	s    string
	kids []Node
}

// nodeForm is what a Node holds (the rows of ADR-0028 §9.2 (CONFORMANCE §9.2)).
type nodeForm uint8

// elemForm is how a list's, a map's or a lookup's elements are held (BINARY.md §4.7).
type elemForm uint8

func some(v Node) Node { return Node{form: formSome, kids: []Node{v}} }

func scalar(f nodeForm, n int64) Node { return Node{form: f, n: n} }

func boolNode(b bool) Node {
	if b {
		return scalar(formBool, 1)
	}
	return scalar(formBool, 0)
}

func noneNode() Node { return Node{form: formNone} }
