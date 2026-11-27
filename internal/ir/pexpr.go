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

// ReadRef reads ExportFn.Reads[Index], a path of self or of a structured parameter (DECISIONS 524 (D-STRUCTPARAM), 525 (D-OPTPARAM)): T is the read's Type, made optional for an Optional read, an optional value (a Coalesce's X included); under a Coalesce's Convert it is the read's Type, the present value.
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

// Convert is X at the other float width T (TYPES.md §6.2; DECISIONS 534): to Float32 rounding, E3202 on overflow, to Float exact; neither is optional: as a Coalesce's X, X is an Optional read's ReadRef of the read's Type and T the element type at the result's width; any other optional x changing width converts its present value, If(IsNone(x), y, Convert(Unwrap(x))) for `x ?? y` and If(IsNone(x), None, Wrap(Convert(Unwrap(x)))) elsewhere.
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

// Let binds Name to Value, evaluated once, first, in Body: a translated body binds so an operand that is no leaf (a parameter, local or read) and that it tests then reads, an optional changing float width or an optional Bool scrutinee (CONFORMANCE.md §2.3, §2.5; DECISIONS 525 (D-OPTPARAM)); Name (opt1, opt2, …) is no other name of the fn. It may stand wherever an expression does.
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

// TemplatePart is literal text followed by an interpolated String, integer, enum, Float of either width (X's Bits, its static type) or Duration, or nil; Spec is X's format spec, nil without one (CONFORMANCE.md §2.2; DECISIONS 539 (D-FPTEXT)).
type TemplatePart struct {
	Text string
	X    PExpr
	Spec *FormatSpec
}

// FormatSpec is an interpolation's `:spec` on an integer or a float, as written (STDLIB.md §9.5): Hex for `x` or `X` (Upper, which implies Hex), Width 0 without a width, Decimals NoDecimals without `.N`.
type FormatSpec struct {
	Plus, Comma, Zero, Hex, Upper bool
	Width, Decimals               int
}

// Coalesce is `x ?? y`, Y evaluated only when the optional X is none (DECISIONS 525 (D-OPTPARAM)); X's type is optional, its present value of T's type but for refinements, except a read changing float width, a Convert of its ReadRef (any other left changing width is an If, Convert); X is never a NoneLit or a value the checker types present (TypeScript refuses both, TS2871, TS2869): those fold to Y and to X.
type Coalesce struct {
	T    TypeRef
	X, Y PExpr
}

func (n *Coalesce) Type() TypeRef { return n.T }

// IsCase is `x is c` on a variant-typed read of self or of a structured parameter, its case kind: Case indexes the variant's cases.
type IsCase struct {
	T    TypeRef
	X    PExpr
	Case int
}

func (n *IsCase) Type() TypeRef { return n.T }

// Match is `match X { … }` on an enum, an optional enum, or a variant read's case kind: the arm naming X's index, else the Default one, else E8304 (CONFORMANCE.md §2.5); on an optional X presence is tested first, a none X running the arm naming -1 (check.NoneIndex), else the Default one (DECISIONS 520 (D-CTLMATCH), 525 (D-OPTPARAM)).
type Match struct {
	T    TypeRef
	X    PExpr
	Arms []*MatchArm
}

func (n *Match) Type() TypeRef { return n.T }

// MatchArm is an arm: the member or case indexes it names in pattern order (-1 for `none`, check.NoneIndex), or Default (`_`, naming none); X in a Match, Body in a MatchStmt.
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

// NoneLit is `none`, of the optional type T its place gives it (DECISIONS 525 (D-OPTPARAM)).
type NoneLit struct {
	T TypeRef
}

func (n *NoneLit) Type() TypeRef { return n.T }

// Wrap is the present optional T holding X, a value of T's element type (the checker's ConvWrap).
type Wrap struct {
	T TypeRef
	X PExpr
}

func (n *Wrap) Type() TypeRef { return n.T }

// Unwrap is the value of the optional X where the checker narrowed it present (TYPES.md §6.6): a case field read under `is` or a `match` arm included (DECISIONS 520 (D-CTLMATCH), 524 (D-STRUCTPARAM)); X is an optional node or an Optional read's ReadRef.
type Unwrap struct {
	T TypeRef
	X PExpr
}

func (n *Unwrap) Type() TypeRef { return n.T }

// IsNone is `x == none` on the optional X, a Bool; `x != none` is its `not`. An optional record path compared with none is a Presence read instead.
type IsNone struct {
	T TypeRef
	X PExpr
}

func (n *IsNone) Type() TypeRef { return n.T }

// RecordLit builds the buildable record T (CONFORMANCE.md §2.6; DECISIONS 527 (D-RECRESULT)): Fields in the order written, each computed then stored at its field's type (sized type, Duration range, range refinement; an optional field only when present), the others taking their constant default or none, then T's make hook. A Copy is a record path copied field by field: every field, in declaration order, its leaves reads, an optional sub-record an If on its presence, and nothing checked.
type RecordLit struct {
	T      TypeRef
	Fields []RecordField
	Copy   bool
}

func (n *RecordLit) Type() TypeRef { return n.T }

// RecordField is one field of a RecordLit: Index in the record's declaration order, and its value X at the field's type (Wrap for an optional field given a value).
type RecordField struct {
	Index int
	X     PExpr
}

// Index is `X[I]` on a list parameter or read, of its element type T: element I, or I + len when I < 0, else E4002 (STDLIB.md §4.1; DECISIONS 526 (D-LISTPARAM)).
type Index struct {
	T    TypeRef
	X, I PExpr
}

func (n *Index) Type() TypeRef { return n.T }

// Len is `X.len()` on a list parameter or read, an Int (DECISIONS 526 (D-LISTPARAM)).
type Len struct {
	T TypeRef
	X PExpr
}

func (n *Len) Type() TypeRef { return n.T }

// KeyForm is how a translated body reads a value by key (DECISIONS 531 (D-KEYREAD)): KeyIndex `c[k]`, KeyGet `c.get(k)` or `c.find(k)`, KeyHas a key test.
type KeyForm uint8

// KeyRead reads Value, a public top-level let of the package typed a table, a keyed list or a map with String, integer or enum keys, at Key, a String, integer or enum value at its own type, never converted to the key type (an integer is never narrowed: a key outside the key type matches no element), then each field of Path from the element, in order (CONFORMANCE.md §2.2; DECISIONS 531 (D-KEYREAD)). KeyIndex is `c[k]` then `.f` steps through fields neither optional, refs nor collections, of the scalar T, E4002 when no element has Key; KeyGet is `c.get(k)` or `c.find(k)` then `?.f` and `.f` steps, of the optional T, none when no element has Key or an optional step is none: it stands only as the X of the Coalesce its `??` closes, or as the Value of the Let that binds such an X changing float width (If(IsNone(x), y, Convert(Unwrap(x)))); KeyHas is `c.hasKey(k)`, `c.contains(k)` or `k in c`, a Bool, Path empty. Each distinct Value, Path and Form is one private helper of a baked emit, KeyHelperName.
type KeyRead struct {
	T     TypeRef
	Value *Value
	Form  KeyForm
	Key   PExpr
	Path  []*Field
}

func (n *KeyRead) Type() TypeRef { return n.T }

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
