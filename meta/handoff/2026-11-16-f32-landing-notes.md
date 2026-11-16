# F32 landing notes (kept for the six-unit landing)

F32-CHECK + F32-EVAL passed review on round 10 (2026-11-16 07:20): the pair is done. Parked as two commits
(`f435da94` and the round-10 commit on top) on branch `worktree-agent-a59277249d77d9f3a` (worktree `.claude/worktrees/agent-a59277249d77d9f3a`,
base `f78feb22`). It lands in one gate with F32-IR, F32-GO, F32-CPP, F32-TS (generated code must change with the
checker and evaluator). `TestKindNamesFollowThePlan` is red there until the IMPLEMENTATION-PLAN §4.7 comment below
is written.

## Spec and DECISIONS text to write at the landing (the orchestrator's; reviewed against the code)

**DECISIONS 572 (amends STDLIB §1.1, TYPES §12.2).** A `Num`, `NumD` or `Flt` type parameter is bound to the join
of its arguments, typed as follows. Literals, and `if`, `match` or `??` arguments whose every result is a literal,
are left out of the join. Every other argument that is not an `if`, `match` or `??` is synthesized first. Then each
`if`, `match` or `??` argument is checked, left to right, against the join so far, so its context-typed results
(`none`, `[]`, enum members, ref-key strings, record literals) take that join; in it, each non-literal float result
keeps its own width, and each numeric-literal result (a literal, negated or parenthesised, or arithmetic of literals
only) takes the join of its non-literal float sibling results (§6.4). Its type, the join of its results, joins the
binding; with no join so far it is synthesized. Every argument is then checked against the binding. When an
argument's type fails the parameter's constraint, the binding is the first argument's as before v0.4, so the finding
lands on the argument at fault. Consequence accepted: `min(1.0 / 3.0, 2.0)` binds `Float` (0.3 gave E3008).

**The operand rule (TYPES §12.2 / STDLIB §1.1).** An operand that is a list literal, or a brace literal beside a
map, is checked against the other operand's type, so its keys and its context-typed parts (`none`, `[]`, enum
members, ref-key strings, record literals) take it. A float position is the path of list-element and map-value steps
from the operand, through `if`, `match` and `??` results at any depth; all values at one path share it. At each
float position a non-literal keeps its own width, and a numeric literal (negated, parenthesised, or arithmetic of
literals only) takes the join of the non-literal floats at that position, or the other operand's width when there is
none. Its static checks (E3202, refinements) apply at that width. The operand's type is built from those widths
(§6.4), so an operator never rounds an operand's own value. A brace literal beside a map means one checked against a
map type; record literals stay outside this rule; a map key's checks run at the type it was checked against.

Reason for both (the run's ruling, 2026-11-16): an operand's own value must not depend on the other side unless the
operand gives no width of its own (compositionality; what synthesizing the operand alone gives, TYPES §6.4, R3(c)).

**DECISIONS 573.** A function type's float widths are compared (TYPES §6.2 Func row; E3002): `fn(Float) -> Float32`
is not `fn(Float) -> Float`, through one `?` on either side. Way out: a lambda. It refuses programs 0.3 accepted;
goes in the changes guide and the reply.

**Also at the landing:** EVALUATION §13.1's list gains `Float32(x)` (it carries a position mark, DECISIONS 534);
IMPLEMENTATION-PLAN §4.7's `ConvKind` comment (ADR-0027 lines 3241-3248).

## Carried into the other F32 units' briefs

- F32-IR: `internal/ir/tables.go:62` has a `convFloat` builtin row and no `Float32` one (`BuiltinFloat32`); a compound
  assignment's Binary is typed from both operands; fix `ir.RangeText`'s width. Not read: `internal/edit/lit.go:85`
  writes `Float(...)` for a literal (check whether a Float32 literal needs `Float32(...)`).
- CPP-CONTROL: never write a compound assignment as `op=`.
- New findings a Float32 literal now gets inside comparison operands (E3202 past 3.4e38) are required by 534.
- Owed, low: the checker has no internal-error channel; the settle pass's `orError` is reachable only by a bug and
  would then hide a comparison silently.

## State after round 10

- Reviewer's last sweep, 1,543 calls of `min`/`clamp` over 13 argument kinds against 0.3's checker: 0 newly
  refused; 23 newly accepted, all literal arithmetic (ruled); 16 differ only in a width named in a message; 55
  refused in both where 0.3 said E3008 and v0.4 gives a precise finding; about 70 refused in both and blamed in
  572's order (ruled: argument order does not matter for valid programs, so a refused program's finding follows
  the rule's order: e.g. `min(1.0, d)` with a Duration now reports at `1.0`). Two values change by 534:
  `min(r.a, 1.0 / 3.0)` binds Float32 (0.33333334). All for the changes guide and the reply.
- Branch `f32-on-main` (`.claude/worktrees/f32-on-main`) = `main` + the round-9 state; EVAL-POW builds on it. The
  round-10 commit (internal/check only) is cherry-picked there once EVAL-POW reports.
