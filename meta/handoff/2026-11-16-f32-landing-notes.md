# F32 landing notes (kept for the six-unit landing)

F32-CHECK + F32-EVAL passed review on round 10 (2026-11-16 07:16): the pair is done. Parked as two commits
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

## F32-IR built (2026-11-16): the contract for F32-GO, F32-CPP, F32-TS

Branch `f32-ir` (`.claude/worktrees/f32-ir`) = `main` + IR-LOOPS + the F32 pair + F32-IR. In review. From the
builder's report; the reviewer may correct it.

- New IR: `ir.Convert{T TypeRef; X PExpr}` (a change of float width only) and `ir.BuiltinFloat32` (argument an
  Int or a binary64 Float, never a Float32). Both additive to IMPLEMENTATION-PLAN §4.5.
- The width is `TypeRef.Bits` (32 or 64) on every float node (`Lit`, `ParamRef`, `ReadRef`, `LocalRef`, `Unary`,
  `Binary`, `Call`, `CallFn`, `If`, `Match`, `Coalesce`, `Convert`) and on `Param.Type`, `Read.Type`,
  `ExportFn.Result`, `VarStmt.T`, `AssignStmt.T`, `LetStmt.Check`.
- Invariants a generator relies on:
  1. A `Binary`'s X, Y and T share one width; 32 means one binary32 operation. A comparison's X and Y share a
     width. Unary minus keeps its operand's width. `abs`/`min`/`max`/`clamp`: T and every argument at one width.
  2. Width changes happen only in `Convert`. To 32: round to nearest even, E3202 on overflow; the helper returns a
     binary32 value. To 64: exact. Under a `Coalesce`, X is the read's `ReadRef` and T the element type at the new width, neither optional; it converts the present value only.
  3. Stores never change width: every let/var/assign value, return value and `CallFn` argument is already at its
     destination's width (a compound assignment rounds once, in the IR). A Float32 store check or result exit
     checks the range only. Today's gen/go exit check writes `float64(rt.ToFloat32(v))`: that call must go.
  4. `BuiltinFloat32` of an Int: a native cast; of a Float: the rounding helper, E4104. `Float32(x)` of a Float32
     or of a literal is the operand; `Float(x)` of a Float32 is a widening `Convert`.
  5. `floor`, `ceil`, `round`, `Int` receive a widened (Float) argument.
  6. `Lit.T.Bits` 32: `V` is the binary32 value; a -0.0 is kept.
  7. `RangeText` of a Float32 level prints binary32 digits; `BoundConst.Limit.F` and `Param.Range` hold binary32
     values, written with binary64 digits (CODEGEN §5.15).
  8. `sqrt` and `pow` stay E9001 in translated functions (IR-MATH's).
- What the generators do with the new IR before their units: pure binary32 arithmetic with Float32 literals,
  a Float32 field read, comparisons and a refined Float32 parameter generate the same code as before (still
  binary64, so still different from the evaluator); any `Convert`, `BuiltinFloat32` or mixed `??` is a loud
  "malformed IR" (exit 2). No silent change.
- gen/ts tests red on this branch, owed by F32-TS: `TestGenerated` `range_bounds`, `range_types`, `translated`;
  `TestCasesConformance` (`narrow`); `TestTSBoundConstants`; `TestTSRangeChecksRun` (`f32-tenth`). gen/go and
  gen/cpp are green.
- Interim: until F32-GO, gen/go writes `ToFloat32` at a Float32 result's exit and imports rt by itself, so the
  plan's rt mark can be missing in a fn whose only rt use is that exit (no golden has it).
- `internal/edit/lit.go:85` needs no change: it names the edit API's own constructor (`edit.Float`, which covers
  both widths), not Canon source.
- ADR §8's Tests line "a typed Float32 `let` is still E9001" contradicts §8.6 ("a rounding `Convert` with
  E3202"); §8.6 was built (typed lets exist since 521/575).

## Corrections from the F32-IR review (2026-11-16), binding for F32-GO, F32-CPP, F32-TS

- Invariant 2, the coalesce: a `Convert` under a `Coalesce` has X = the optional read's `ReadRef` and T = the
  element type at the result's width, never optional (round 2 of F32-IR makes it so; optionality stays on
  `Read.Optional`).
- Invariant 4: "`Float32(x)` of a literal is the operand" holds for a float literal or float-literal arithmetic
  only. `Float32(3)` is `BuiltinFloat32` of an Int `Lit`.
- "The same code as before" is true against the F32 pair only. Against 0.3: Float32 literals carry their binary32
  value (Go and TS `0.10000000149011612`, C++ `0.1f`), bound constants change (535), and packages that still
  build emit code failing its own conformance vectors (`x*y+0.1`, comparisons, abs/min/max/clamp). The six units
  land in one gate; nothing in between is releasable.
- F32-CPP: `signals.go` `signals` and `children`, and `fns.go` `refersTo`, must learn `Convert`: a rounding one
  signals E3202 and its X is walked (`callsPackageFn`, parameter reads). A `Coalesce` now signals through X too.
- F32-TS: four of the red tests are expectation updates (bound constants, literal values, `range_cases_test.go:47`
  `f32-tenth`); only `narrow` needs the `canonFround` helper (E4104, not E3202, for `f + f` at -FLT_MAX).
- E3202 vs E4104 is specified (R8): `Float32(f)` out of range is E4104; a rounding `Convert` at a store, return,
  branch or argument is E3202.
- Open, unverified: TYPES §6.2 row 1 "refinements of E are checked" at a non-storage conversion; the IR checks
  the range at the store, return or callee entry only. At most the first finding could differ. For F32-CONFORM.
- ADR §8 Tests line 3329 is stale (a typed Float32 let is a rounding Convert since 521/575).
- CLEANUP: `isFloat32`/`widthOf` exist in check, eval and ir.

F32-IR passed review on round 2 (2026-11-16): two commits on `f32-ir` (`32ef0c93`, `f666f0d4`). IR-SIG builds on it.

F32-CONFORM (2026-11-16): no production change needed in `internal/conform`; tests only, one commit on branch
`f32-conform` (base `f32-on-main`). Owed after F32-IR is in the same tree (CNF-STRUCT's brief): vectors for E3202
(a rounding conversion) and for `Float32(x)` E4104, unreachable on that base. The refinement point is settled for
the evaluator: it checks a refinement at a branch result, a call argument and a `??` operand (E3204 in all three);
whether generated code can report a different first finding is to be re-probed with F32-GO/CPP/TS in the tree.
