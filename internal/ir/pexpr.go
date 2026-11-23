package ir

import "github.com/fantasim/canonlang/internal/value"

// PExpr is a node of a translated body, an expression of the portable subset or a Block, typed (CONFORMANCE.md §2.2, §2.5).
type PExpr interface {
	Type() TypeRef
}

// Op is an operator of the portable subset.
type Op uint8

// Builtin is a built-in function of the portable subset.
type Builtin uint8

// Lit is a literal of an allowed type; an enum member is a *value.Member.
type Lit struct {
	T TypeRef
	V value.Value
}

func (n *Lit) Type() TypeRef { return n.T }

// ParamRef reads the declared parameter Index.
type ParamRef struct {
	T     TypeRef
	Index int
}

func (n *ParamRef) Type() TypeRef { return n.T }

// ReadRef reads the path of self ExportFn.Reads[Index].
type ReadRef struct {
	T     TypeRef
	Index int
}

func (n *ReadRef) Type() TypeRef { return n.T }

// LocalRef reads the name a Let bound.
type LocalRef struct {
	T    TypeRef
	Name string
}

func (n *LocalRef) Type() TypeRef { return n.T }

// Unary is `-x` or `not x`.
type Unary struct {
	T  TypeRef
	Op Op
	X  PExpr
}

func (n *Unary) Type() TypeRef { return n.T }

// Binary is `x op y`; `and` and `or` short-circuit.
type Binary struct {
	T    TypeRef
	Op   Op
	X, Y PExpr
}

func (n *Binary) Type() TypeRef { return n.T }

// Call calls a built-in function.
type Call struct {
	T    TypeRef
	Fn   Builtin
	Args []PExpr
}

func (n *Call) Type() TypeRef { return n.T }

// CallFn calls a package-level export fn of the package: a translated one or a lookup function;
// a precomputed method of self is a Read instead.
type CallFn struct {
	T    TypeRef
	Fn   *ExportFn
	Args []PExpr
}

func (n *CallFn) Type() TypeRef { return n.T }

// Convert is X at the other float width T (TYPES.md §6.2; DECISIONS 534): to Float32 rounding, E3202 on overflow, to Float exact; neither is optional: under a Coalesce, X is the optional read's ReadRef and T the element type at the result's width.
type Convert struct {
	T TypeRef
	X PExpr
}

func (n *Convert) Type() TypeRef { return n.T }

// If evaluates Then or Else as Cond says.
type If struct {
	T                TypeRef
	Cond, Then, Else PExpr
}

func (n *If) Type() TypeRef { return n.T }

// Let binds Name to Value in Body.
type Let struct {
	T           TypeRef
	Name        string
	Value, Body PExpr
}

func (n *Let) Type() TypeRef { return n.T }

// Template is a string template; each part is its text, then an optional interpolation.
type Template struct {
	T     TypeRef
	Parts []TemplatePart
}

func (n *Template) Type() TypeRef { return n.T }

// TemplatePart is literal text followed by an interpolated String, integer or enum, or nil.
type TemplatePart struct {
	Text string
	X    PExpr
}

// Coalesce is `x ?? y` on an optional read of self.
type Coalesce struct {
	T    TypeRef
	X, Y PExpr
}

func (n *Coalesce) Type() TypeRef { return n.T }

// IsCase is `x is c` on a variant-typed read of self: Case indexes the variant's cases.
type IsCase struct {
	T    TypeRef
	X    PExpr
	Case int
}

func (n *IsCase) Type() TypeRef { return n.T }

// Match is `match X { … }` on an enum or a variant read's case kind: the arm naming X's index, else the Default one, else E8304 (CONFORMANCE.md §2.5).
type Match struct {
	T    TypeRef
	X    PExpr
	Arms []*MatchArm
}

func (n *Match) Type() TypeRef { return n.T }

// MatchArm is an arm: the member or case indexes it names in pattern order, or Default (`_`, naming none); X in a Match, Body in a MatchStmt.
type MatchArm struct {
	Members []int
	Default bool
	X       PExpr
	Body    *Block
}

// HasDefault reports a Default arm; a match without one signals E8304 on a value no arm names (CODEGEN.md §5.10).
func HasDefault(arms []*MatchArm) bool {
	for _, a := range arms {
		if a.Default {
			return true
		}
	}
	return false
}

// Block is statements run in order in a scope of their own, each local bound for the rest of it, a branch that does not end
// (Terminates) falling through; every path of a fn's Body returns. It keeps the IR linear.
type Block struct {
	T     TypeRef
	Stmts []Stmt
}

func (n *Block) Type() TypeRef { return n.T }

// Stmt is a statement of a Block: Let, Var, Assign, If, Match, ForRange, ForList, Break, Continue or Return.
type Stmt interface {
	stmtNode()
}

// LetStmt binds Name to Value, already at its width (a Convert); Check is a written type whose store checks Value's range and size (EVALUATION.md §4.3).
type LetStmt struct {
	Name  string
	Value PExpr
	Check *TypeRef
}

func (*LetStmt) stmtNode() {}

// VarStmt binds the var Name of type T (written, else its initializer's, refined) to Value, converted as LetStmt's (TYPES.md §12.7).
type VarStmt struct {
	Name  string
	T     TypeRef
	Value PExpr
	Check *TypeRef
}

func (*VarStmt) stmtNode() {}

// AssignStmt stores Value, already at its width (a Convert), into Name, checked at the var's type T; `x op= e` is Binary(op, x, e) (EVALUATION.md §4.1).
type AssignStmt struct {
	Name  string
	T     TypeRef
	Value PExpr
}

func (*AssignStmt) stmtNode() {}

// IfStmt runs Then when Cond holds, else Else (nil: nothing); each is a Block of its own.
type IfStmt struct {
	Cond       PExpr
	Then, Else *Block
}

func (*IfStmt) stmtNode() {}

// MatchStmt runs the Body of the arm X's index selects, as Match does.
type MatchStmt struct {
	X    PExpr
	Arms []*MatchArm
}

func (*MatchStmt) stmtNode() {}

// ForRange runs Body for Var ("" none) from Lo up to Hi, included when Inclusive, each evaluated once (CONFORMANCE.md §2.5).
type ForRange struct {
	Var       string
	Lo, Hi    PExpr
	Inclusive bool
	Body      *Block
}

func (*ForRange) stmtNode() {}

// ForList runs Body once per element of List, evaluated once, binding Var ("" none).
type ForList struct {
	Var  string
	List PExpr
	Body *Block
}

func (*ForList) stmtNode() {}

// BreakStmt ends the innermost loop.
type BreakStmt struct{}

func (*BreakStmt) stmtNode() {}

// ContinueStmt starts the innermost loop's next iteration.
type ContinueStmt struct{}

func (*ContinueStmt) stmtNode() {}

// ReturnStmt returns X from the fn.
type ReturnStmt struct {
	X PExpr
}

func (*ReturnStmt) stmtNode() {}
