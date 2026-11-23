# IR-BODY: IMPLEMENTATION-PLAN §4.5 additions (to paste at landing)

Proposed by the IR-BODY round-2 builder (2026-11-23), with G-l as amended (log-2026-11-23). Check against the code
and the reviewer's verdict before pasting.

```
// Translated bodies (DECISIONS 520, 524-527, 534, 590; §4 review rule):
// NoneLit{T}: `none` at the optional type T its place gives; never untyped.
// Wrap{T, X}: the present optional T holding X, of T's element type; X may be a Convert (a width conversion, rounding with E3202 there).
// Unwrap{T, X}: the value of the optional X where present (narrowed, under an IsNone's else, a case field under `is`/a match arm); T is X's element type.
// IsNone{T Bool, X}: X is none; `x != none` is Unary(OpNot, IsNone(x)); an optional record path compared with none is a Read with Presence instead.
//   `x == none` on a value never none folds to a Lit when x is a ParamRef, LocalRef or ReadRef (and reads nothing), else is E9001.
// RecordLit{T, Fields []RecordField{Index, X}, Copy}: fields in written order, each checked when written; Copy: every field in declaration order, leaves are reads, nothing checked.
// Index{T, X, I}: xs[i] on a list parameter or read (E4002); Len{T Int, X}: xs.len().
// Let{T, Name, Value, Body}: Value evaluated once, first; may stand wherever an expression does. The translator binds so an operand that is no
//   ParamRef/LocalRef/ReadRef and that the lowering tests then reads (an optional changing float width, an optional-Bool match scrutinee);
//   Name is opt<N>, no other name of the fn. The statement form is a LetStmt the enclosing Block holds just before the statement.
// Coalesce{T, X, Y}: Y evaluated only when X is none; X's type is optional (a ReadRef's T included), its present value of T's type up to
//   refinements, except an Optional read changing float width: Convert{T elem at the result's width, X: ReadRef of the read's own Type}.
//   X is never a NoneLit or a value never none (those fold to Y, to X; the dropped part reads nothing).
// Any other optional x changing float width: If(IsNone(x), y, Convert(Unwrap(x))) for `x ?? y` (the Convert wrapped when T is optional),
//   and If(IsNone(x), NoneLit, Wrap(Convert(Unwrap(x)))) where returned, bound or passed; x a leaf or a Let's LocalRef. A Convert is never optional.
// ReadRef.T: the read's Type, made optional for an Optional read, wherever it stands (but under a Coalesce's Convert, above).
// Match on an optional enum: Match.X optional and evaluated once; presence tested first; an arm's Members hold -1 (check.NoneIndex) for `none`.
// Match on an optional Bool: If(IsNone(x), noneArm, If(Unwrap(x), trueArm, falseArm)) (IfStmt likewise), x a leaf or bound; an arm covering several values is shared.
```
