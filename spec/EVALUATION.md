# Canon evaluation

Normative companion to [SPEC.md](../SPEC.md) §8, §10, §11, §18 and §19. Version: **0.1 (draft)**.

This document says what the evaluator computes, in which order, what it costs, and which
findings it produces. Two implementations that follow it produce the same values, the same
findings and the same budget verdict. It applies the accepted answers of AUDIT EVL-*, CHK-* and
LAY-* (the non-codegen part of LAY-04) and DECISIONS 17.

Related documents:

| Document | Relied on for |
|---|---|
| [TYPES.md](TYPES.md) | static rules, storage points (§6.2), refinements (§7.4), refs (§10), dependent types (§11) |
| [STDLIB.md](STDLIB.md) | built-in functions and their step costs and errors |
| [WIRE.md](WIRE.md) | decoding loaded files (`E7xxx`, `E3203`, `E3315`–`E3318`) and the JSON pointer format |
| [LOCK.md](LOCK.md) | stable ids (`E6xxx`), layers and the lock |
| [CODEGEN.md](CODEGEN.md), [CONFORMANCE.md](CONFORMANCE.md) | which export fn results are emitted, the domain order of lookup tables, conformance vectors, runtime reading of inputs |
| [API.md](API.md) | value paths (API-02), the finding JSON shape, `Evaluate` for views |

---

## 1. Phases of a build

This replaces SPEC §11.2.

| # | Phase | Output |
|---|---|---|
| 1 | Parse every file of the selected packages and of their imports (GRAMMAR.md) | syntax trees |
| 2 | Resolve and type-check, in one bidirectional pass (TYPES.md §1). Every layer file of the loaded packages is checked, active or not (§9.1). Then the static view and translation checks (VIEWMODEL.md §16, I18N.md §12) | static findings, broken declarations |
| 3 | **Stage A, evaluate**: force the values of §2.1, applying active layers to each one right after its base evaluation (§9.3) | values, evaluation findings |
| 4 | **Stage B, verify** every evaluated value (§5), then the view checks that need evaluated values (`E1610` for a `unit` against studio's `units`, VIEWMODEL.md §12.9) | verification findings |
| 5 | **Stage C, instance checks** (§8.1) | check findings |
| 6 | **Stage D, package checks** (§8.5) | check findings |
| 7 | **Stage E, precompute** export fn results (§2.3), then **validate every emit** of the selected packages: build its IR and check every emit rule (CODEGEN.md §12, WIRE.md §8), writing nothing; then compute the conformance vectors of every translated function (CONFORMANCE.md §6) | values for codegen, conformance vectors, findings |
| 8 | Emit (not in this document): code, data and `canon.lock` only if there is no error finding; `emit view` even with errors (VIEWMODEL.md J4, API.md B1) | files |

- `canon check` runs phases 1–7. `canon build` runs 1–8. So `check` and `build` report the same
  findings (CLI.md §3.3), except `E8001`, which needs the output files and is reported in phase 8
  only (`E8152` is found by both, DECISIONS 355). `canon test` runs 1–2, then the
  tests (§10).
- `canon check` and `canon build` both compute the conformance vectors in phase 7, so both report
  `E9008` and `E9009`. Computing them runs the tests of a package with a translated function, only
  to collect the calls the vectors need (CONFORMANCE.md §6.1). Each package's tests run as
  `canon test <pkg>` runs them (§10), package subjects (§10.5) not built: values forced afresh, never reusing stage A's, on per-package
  counters of `project.budget` steps (§12.2), in declaration order. So the calls collected, hence
  the vectors, are what `canon test` sees, unless a counter, which also paid phase 2's constant
  folding (§12.2), runs out first; none
  of the tests' findings is reported, and the calls made before any stop are kept. No other part of
  `check` or `build` runs tests.
- A **broken** declaration (TYPES.md §1) is never evaluated. A value, check or test that is
  broken produces no evaluation finding. Other values are evaluated normally.
- A broken record or variant (DECISIONS 209) silences every value typed by it, so the silence is
  reported: one `W4001` per broken record or variant, at its declaration, counting the top-level
  values of the selected packages whose type reaches it (directly, or as an element, entry, case,
  field or dependent branch, never through a `ref`); a value is counted under each such type it
  reaches. Why the type is broken is not traced: the warning names the type, and its message says
  to fix the errors in it or in the types it names. A broken type no counted value reaches reports
  nothing; values silenced only because they read a broken value are not counted. When the type's
  package is not selected, the warning belongs to the first selected package (package order)
  holding a counted value (DECISIONS 331).
- A value forced for the first time after stage B has started (for example by a package check)
  is verified immediately after its evaluation.
- **Names.** These phase numbers and stage names are the reference: every other document says
  "phase 2", "stage B (verify)", "stage E (precompute)" and so on, never another numbering. SPEC §11
  points here.

---

## 2. What is evaluated

### 2.1 The forced set (EVL-01)

`canon check` and `canon build` force, in this order:

1. for each **selected** package, in package order (TYPES.md §3.1): every top-level `const`
   and every top-level `let`, public and `local`, in the order (file path bytes, source
   position);
2. whatever these values read, lazily, including values of imported packages, and the tables of every package a
   selected package with a C emit imports, transitively, which its C type blocks and refs read (DECISIONS 752 (5));
3. every constant a phase-2 fold read, directly or through other constants, that 1 and 2 did not
   force, in fold order, charged again on its package's counter (§12.2), so stage B verifies it whatever
   the selection (DECISIONS 264, 271).

Values of imported packages that nothing reads are not evaluated; phase 8 evaluates, on demand,
the values a view model reads that phases 3–7 did not (their counts, VIEWMODEL.md C3/J12), and
reports no finding from them; it spends no budget, its stage-B verification of them included
(VIEWMODEL.md J5), so it runs after `E4401` too (§12.2 governs
budgeted runs), and an internal error or an unsupported load met there still fails the build
(DECISIONS 195, 196) — except an unsupported load met while reading a value only to fill a type
function's `drivers` (VIEWMODEL.md §12.3), which contributes no entries, whatever the selection. `canon test` forces only what
the tests read (§10).

### 2.2 Order of evaluation inside an expression

Evaluation is eager and strictly left to right as written:

- operands left to right; `and`, `or`, `??`, `if` and `match` evaluate only what their result
  needs; `?.` skips the rest of its chain on `none` (TYPES.md §6.5);
- call arguments in the order written, then the function body;
- a record or case literal evaluates its spread, then its written fields in the order written,
  then the defaults of the remaining fields in declaration order; one exception: before a
  field whose type reads earlier fields (TYPES.md §11.1) is evaluated, each field it reads that
  has no value yet gets one — a written one by its item (this exception applying to it in
  turn), a defaulted one by its default once every field declared before it has its value —
  then this order resumes (evaluation is pure, so only step charging and which of two errors
  surfaces first can tell);
- list, map and table literals evaluate their items in order;
- a comprehension runs its clauses as nested loops, left to right;
- `for` iterates over a snapshot of its collection taken when the loop starts (values are
  immutable, §4.1): lists in order, tables in entry order (SPEC §4.3), maps in insertion order,
  ranges in ascending order.

### 2.3 Precomputed export fns (stage E)

For each selected package that has at least one `emit` other than `view` or a cpp `defines` emit
(which writes no value, CODEGEN.md §2.2), every `export fn`
without runtime inputs is evaluated as CODEGEN.md requires:

- a method without parameters: once per receiver instance, for every instance of its record or
  case reachable from the package's public values (§8.1 traversal order), and, transitively, from
  the stored results already computed (each result after the receiver that produced it;
  DECISIONS 284: a result type reaching its receiver's own declaration is E8019, never computed);
- a lookup (SPEC §9.4): once per cell of its domain, in the domain order of CODEGEN.md §5.10 (for each receiver, as above);
- a function without parameters: once.

A method of an imported type is also precomputed on the receivers this package holds, because
their encoded `$` keys need it (WIRE.md §5.11). Every receiver and every cell is evaluated, and
each failure is reported: nothing stops at the first. An evaluation error there is a finding at
the failing expression. Its outermost stack frame names
the fn and its inputs: `while computing canTransition(open, taken)`. Each stored result is then
verified (§5) and instance-checked (§8.1) like an `expect` subject (§10.2), its findings at the
value with no value path (a temporary, §13) and always under the same frame, added when the
value's own stack lacks it (a stored field or a default passed along) and shown as the
outermost frame even past the cap, the count of hidden frames staying exact; the verification is
charged to the precomputation's root (§12.2); an invalid or poisoned result is a missing cell or receiver, which
blocks the emit (§7.1; DECISIONS 324). `canon check` runs stage E too, so `check` and `build`
report the same findings.

Translated functions (runtime inputs) are evaluated only to compute conformance vectors
(CONFORMANCE.md). Those evaluations never consume the project budget, and an evaluation error
there is an expected outcome of the vector, not a finding. Each vector has its own step cap;
exceeding it is `E9009` (CONFORMANCE.md §6.5).

---

## 3. Forcing, cycles and call depth

### 3.1 Lazy forcing

A top-level value is evaluated the first time it is read, then cached for the rest of the
invocation. Reading a value **forces** it: its initializer is evaluated, then the active layers
are applied (§9.3). A ref is a key, so holding a ref does not force its target collection;
**dereferencing** it does.

### 3.2 Cycles (EVL-06)

Forcing a value that is already being forced is `E4301`. The finding is at the expression that
closed the cycle and lists the cycle with a location per step:

```
error[E4301]  resource/x/x.canon:12:20
  cycle between values: statuses -> firstStatus -> statuses
```

Every value on the cycle is poisoned (§7.2). Cycles are detected at value granularity: a table
entry that reads another entry of the same table while the table is being built is a cycle.
Refs between entries are not (they are keys). Cycles between constants are detected the same
way, at type-checking time. A cycle that passes through a record's field default, which no
initializer's uses show, is reported by `check`, with the same message and a chain of consts, at
the use that closes it from the first const in DECISIONS 187's order (DECISIONS 172).

### 3.3 Call depth

A user function, method or lambda call that would make the call stack deeper than **10,000**
frames is `E4402` at the call. The frames counted are every live user frame of the invocation,
across nested roots (a value forced inside a call, a check run, a `where` re-run, a
precomputation), so chained forcing is bounded too; the finding's `(n more frames)` line
(API.md F13) counts the same frames. The limit keeps deep recursion deterministic and away from
the host stack: every walk over a value (equality, text form, set hashing, binding refs) and
every graph built-in runs iteratively or on an explicit stack, charged per node it visits.

### 3.4 Refs resolved per instance

A `ref T` resolved at level 1 (TYPES.md §10.2) is **bound** when the enclosing record instance is
built: when an instance of a record `R` that has the candidate collection field `F` is
completed, every level-1 ref of that target contained in its field values (including `F`
itself) and not yet bound is bound to that instance's `F`, to the owner of the entry `F` holds at
its key, so a spread copy's ref names its source's entry (DECISIONS 498). A record decoded from a file is
completed when its decoding ends, so the defaults the decoder filled in bind too (DECISIONS 497).
Dereferencing an unbound level-1 ref
is `E3505`. Verifying one (§5) that is still unbound when its top-level value is complete is
`E3505` too.

---

## 4. Values

### 4.1 Value semantics (EVL-04)

- Every value is immutable. Evaluation order never changes a result.
- `var` bindings are **rebound**, never mutated in place: `xs += [x]` means `xs = xs + [x]`.
  After `var xs = [1]; let ys = xs; xs[0] = 2`, `ys` is still `[1]`.
- Element assignment is allowed through a `var` root at any depth (`m[k][0] = v`). The
  evaluator copies what it changes (copy-on-write); the effect is that of rebuilding the root. A `var` read by a function call is shared with that call, so its next element assignment copies it whole: growing such a var by one element per step, around a call that reads it, takes time quadratic in its length. Copies cost no steps (§12.1); only time.
  `xs[i] = v` requires an existing index (negative counts from the end), else `E4002`.
  In a keyed list or table, the assigned element keeps the key of the slot it fills: an entry
  whose key is another, or a record whose key field is another, is `E4004`, a hard error (§7.1), as
  an amend line is `E1913`; the way out is to give the element the slot's key, a key field written
  or `{ ...e, k: … }` (DECISIONS 499, 512).
  `m[k] = v` replaces an existing key in place or appends a new key at the end. An element
  assignment never passes on the identity of the element it replaces: an entry assigned keeps its
  own, another record assigned into a keyed list takes one by its key, and one assigned into a
  table takes the slot's key, not retired, each in a collection of its own, and a plain list's slot
  holds the record as it is (TYPES.md §6.3; DECISIONS 510, 512).
- Lambdas capture the values of their free names when they are created.

### 4.2 Identity

Elements of tables and keyed lists carry an identity (collection instance and key) as defined
in TYPES.md §6.3. The evaluator keeps it through bindings, calls, returns and every stdlib
function that returns elements (`filter`, `active`, `first`…). A spread or a literal creates a
value without identity. A record that becomes an element of a keyed list through a list literal
or a conversion (§4.3) is keyed by its key field. An entry whose key is that key keeps its own
identity, as an assigned entry does (§4.1); an entry whose key is another is `E4004`, a hard
error at the element (§7.1), since it would answer to two keys, and the way out is a copy,
`{ ...e }`, which has no identity; any other record takes an identity by its key field, in the
let's collection for a let's literal, else in a collection of the list's own. A let or a record
field holding the list then re-adopts its entries (TYPES.md §6.3; DECISIONS 315, 510, 512, 557).
Deciding whether an entry belongs to a let path's collection (TYPES.md §10.3) reads the let like
a dereference: inside the let's own evaluation it is `E4301`, and a fold, which reads no let,
never decides it (DECISIONS 210, 315).

Every record or case value is also an **instance**: each evaluation of a literal, each default,
each object decoded from a file creates a new instance. Copies share the instance: a default or
initializer that yields an existing value (an earlier field, a let, a parameter, or any value
reached inside one) is a copy, through binding, layers and step 3 of §9.3 (DECISIONS 79, 478, 504). A line that amends at or below a copy of an entry held anywhere but the table or keyed list it belongs to (a let, a field, a map value, a plain list's element, an optional) makes it a record of its own, without identity: it equals the entry only when their fields are equal, it is no member of the entry's collection, and the entry is unchanged. An element amended inside the table or keyed list a let or a collection field holds keeps its identity; one amended inside a keyed list no let or field owns keeps its key in a collection of its own (§9.3; DECISIONS 486, 510). Checks run
once per instance (§8.1).

### 4.3 Conversions at storage points

At each storage point (TYPES.md §6.2) the value is converted to the declared type. The
conversion walks the value against the type and, wherever the type carries them:

1. applies the conversions of TYPES.md §6.2 (dereference, entry to ref, wrapping in `?`,
   `Float32` rounding and `Float` widening);
2. checks implicit ranges (`E3201`), finiteness (`E3202`), range and length refinements
   (`E3204`), patterns (`E3205`), `where` predicates (`E3206`), asset refinements (§5), entry to
   ref membership (`E3503`), retired members (`E3506`) and keyed-list uniqueness (`E3102`).

These findings are **soft** (§7.1): they are reported at the value's own location (§13), with a
related location at the declared type, and the offending value is marked **invalid**. The
conversion costs no step, except the nodes of `where` predicates (§12).

At a call of a user function, method or function value, each argument is evaluated, then
converted to its parameter's float width (step 1's `Float32` rounding, `E3202` on overflow, and
`Float` widening), the floats inside it included (list elements, map keys and values, a present
optional), before the next argument is evaluated and before the call's step and depth check
(§3.3, §12). The callee's entry then runs every other conversion and check of the storage point,
parameter by parameter (DECISIONS 311, 587).

A value converted several times to the same refined type is checked each time, except that
within one conversion a list, map or pair met again at the same declared type is not walked again
when its earlier visit reported nothing, ran no `where` and spent no step, and no value has been
marked since (DECISIONS 513). Identical
findings are reported once (§14).

### 4.4 Equality

Value equality (`==`, `contains`, `unique`, map keys, graph nodes) is defined once, in
TYPES.md §7.5. The evaluator implements exactly that table.

### 4.5 Freezing

With value semantics no program can observe or cause mutation of a shared value. `E4201` is kept
as an internal safety net: an implementation that detects a write to a value that has left its
call reports `E4201` and treats it as a compiler bug (exit code 3, CLI §2.5).

---

## 5. Verification (stage B)

Each evaluated top-level value that is not poisoned (constants only a fold read included, §2.1;
DECISIONS 264) is verified once, after its evaluation and layers, in the order its
evaluation completed. Verification walks the value (not through refs) and checks the table below.
Within one verified value, each entry of a top-level table or list apart, a record, list, map or
pair met again at the same declared type is not verified again if its first visit converted
nothing and spent nothing (§12.1), and either found nothing, or ran in the same table entry,
retired entry, `past` slot and record instances; a visit in a `past` slot that found nothing does
not stand for a visit outside one. Its findings are then reported only at its first place in walk
order, with that place's path and related locations (DECISIONS 509).
A list, map or pair whose visit did convert it or spend (§12.1), with no step counter moving, also
stands for a later visit of the same value at the same declared type and in its whole scope (table
entry, retired entry, `past` slot, field, holder, environment, dependent site and whether the value
is that site's own), when that visit found nothing and was not stopped, outside a precomputed
result's or a kept literal's walk, and no value has been marked invalid since it ended: the later
place receives the first visit's result, the same converted value, at no step. It counts as having read the environment, so a visit around it is never one that spent nothing (DECISIONS 509). Reading a key's
invalid mark for `E3317` is not finding something here. Records are left to §4.2's instance memo, except a record whose own bound arguments bind every parameter its fields read: its fields walk (not a precomputed result's, not a kept literal's) stands for a later visit at the same declared type, entry and retired entry when it found nothing (target lookups apart), skipped no part for a finding visit, converted nothing, stopped nowhere, read no key mark, left no ref unbound, moved no step counter and saw no value marked invalid since it ended, its arguments still judged at every place (DECISIONS 687). A shared applied record whose walk reads a key mark, runs a `where` or an asset check, or finds something is walked at each place, as before. The memo does not watch written flags (TYPES.md §11.4): a written value moves only into slots of its own application.
The first path down a shared value, which charges its type functions, keeps its own copies, so a
shared chain holds two values per level (DECISIONS 577).
A declared type is **closed** when its structure holds only basic types, enums and `Never`; aliases, refinements, optionals and literal unions of these; unkeyed lists, maps and pairs of these; dependent maps of these, whose binder it binds; and type applications that sit under such a binder or inside a type function's result, whose arguments name only such binders or that function's own parameters (never a field), and whose function is not recursive and has closed branches; anything else (a record, case, variant, table, ref, function type, dependent union, `_`) is not closed. A visit at a closed type evaluates every application in an environment it binds itself, so it reads nothing of the environment it starts in. A list, map or pair visit at a closed type that charged type-function steps and moved no other step, found nothing (looking a ref's target up is not finding something here; a part it skipped because a visit that found something stands for it is a finding) and was not stopped, outside a precomputed result's or a kept literal's walk, stands for a later visit of the same value at the same declared type in the same scope but its environment, when no value has been marked invalid since it ended: the later place receives the first visit's result, the same converted value, its steps are charged at once when they stay below the budget left, and the dependent map entries it judged are judged again (TYPES.md §11.5); otherwise the visit is made (§12.1). A chain of dependent maps sharing one value (`m_i = {a: m_{i-1}, b: m_{i-1}}`) is so walked once per level and still charged per place (DECISIONS 654).

| Check | Code | Located at |
|---|---|---|
| every ref key exists in its target collection (forcing the target) | `E3501` | the ref value |
| no ref to a retired entry, outside a retired entry and a `past ref` slot (TYPES §8.4) | `E3502` | the ref value |
| no retired member or case, outside a retired entry and a `past` slot (TYPES §8.1, §8.4) | `E3506` | the value |
| level-1 refs are bound | `E3505` | the ref value |
| table keys and keyed-list keys are unique | `E3101`, `E3102` | the second occurrence; the message names the first |
| dependent types: each dependent value fits the type computed from its arguments; symbolic identifiers resolve | `E3802`, `E3801`, `E3501` | the value |
| assets exist, with an allowed extension and a clean path | `E3701`–`E3703` | the value |
| stable ids, `@codes`, `@stable` values | `E6xxx`, `E3102` | per LOCK.md |
| every value has a wire form for its field (WIRE §5.1, §5.3, §5.4; DECISIONS 283) | `E8102` | the value without one (a list or map element at its own path; a part held at several places of one field, at its first, DECISIONS 511); a repeated bits member at its second occurrence |

A map literal typed against a kept dependent map (TYPES.md §11.5) is also judged, each value against `T` applied to its key, whether or not it is stored: after every value of the pass is verified, each of its values that no verification judged at that key and type is judged once, charged to the value whose evaluation built it; its findings carry the value's path within the literal, with no root, as precomputed results do (§2.3) (DECISIONS 408).

A record or case literal with a dependent field (TYPES.md §11.4) is judged the same way, stored or not: one that no verification walked, at the type of a slot holding it, is verified once as a value, charged to the value whose evaluation built it, its findings carrying the path within the literal, with no root (DECISIONS 446).

Verification findings are soft. The offending sub-value is marked invalid. Type functions
evaluated here cost steps (§12); an evaluation error inside one is a hard error charged to the
value being verified.

`expect` subjects (§10.2) and precomputed results (§2.3, DECISIONS 324) are verified the same way.

---

## 6. Numbers and durations

### 6.1 Integers

- `+`, `-`, `*` and unary `-` that leave the 64-bit signed range are `E4101` (never a wrap).
- `/` truncates toward zero; `%` has the sign of the left operand (`-7 % 2 == -1`). A zero
  divisor is `E4102`. `MIN / -1` is `E4101`; `MIN % -1` is `0`.
- `a..=b` with `b` the largest `Int` is `E4101`, and iterating `a..` is `E4101` at the step that
  would pass the largest `Int`, located at the loop's iterable expression (DECISIONS 560).
- The bit functions (STDLIB.md §2.5) act on the two's-complement pattern and never overflow; a shift count outside 0..63 is `E4109`.

### 6.2 Floats (EVL-08)

- `Float` operations follow IEEE 754 binary64 and `Float32` operations IEEE 754 binary32, rounding to nearest, ties to even, once per operation (TYPES.md §7.3). `-0.0 == 0.0`.
- Any operation whose result is NaN or ±infinity at its width (`x / 0.0`, `0.0 / 0.0`, overflow of `*`, a binary32 result that rounds beyond ±3.4028234663852886e38, `sqrt(-1.0)`, `pow` overflow, `Float32(x)` of a `Float` beyond binary32) is `E4104` at that expression.
- `Float(i)` is exact when `|i| ≤ 2^53`, else rounded to nearest-even; `Float32(i)` is exact when `|i| ≤ 2^24`, else rounded to nearest-even, once (never through binary64).
- `Int(f)` truncates toward zero; a result outside the `Int` range is `E4103`. `floor`, `ceil` and `round` likewise (STDLIB.md).
- A `Float` converted to a `Float32` (stored into one, or at any position that expects one, TYPES.md §6.2) is rounded to nearest-even binary32; a result that overflows binary32 is `E3202`.
- `pow(x, y)` with an `Int` `y` follows STDLIB.md §2.2's steps.

### 6.3 Durations (EVL-10)

- A `Duration` is a signed 64-bit count of milliseconds in expressions. Negative durations are
  allowed; storage refinements decide whether they are valid in data. A stored `Duration` is
  limited to ±9,223,372,036,854 ms (TYPES.md §7.2): beyond it, the storage point reports `E3201`,
  as for a sized integer.
- `Duration ± Duration` and `Duration * Int` / `Int * Duration` (they commute): overflow is
  `E4101`.
- `Duration / Int` truncates toward zero at the millisecond (`7ms / 2 == 3ms`); a zero divisor
  is `E4102`.
- `Duration / Duration` is `Float(a) / Float(b)` of the millisecond counts; a zero divisor is
  `E4102`.
- A duration literal that exceeds the range is a static `E3201`.

---

## 7. Errors, poisoning and invalid values

### 7.1 Hard and soft findings

| Kind | Codes | Effect |
|---|---|---|
| **hard** | every `E4xxx` raised at evaluation (including those of STDLIB.md), `E3501` and `E3505` raised by a dereference, load and decode errors (`E7xxx` and the decode codes of WIRE.md), `E1905`, `E1913` | aborts the current root (below) |
| **soft** | `E3101`, `E3102`, `E3201`, `E3202`, `E3204`–`E3206`, `E3322`, `E3501`–`E3503`, `E3505`, `E3506` found by conversion or verification, `E37xx`, `E38xx`, `E6xxx` | marks the offending value invalid; evaluation continues |
| check | `E5xxx`, `W5xxx` | none on evaluation |

A **root** is the unit of evaluation work: a top-level value, one run of one check on one
instance, one package-level check, one test, one precomputation. A hard error found while
evaluating a root is a finding at the failing expression, with the Canon call stack (§13), and
aborts that root:

| Root | After a hard error |
|---|---|
| top-level value | poisoned |
| check run | aborted; the findings it already produced with `fail`/`warn` are discarded |
| test | fails (§10.4) |
| precomputation | that cell or receiver is missing; the error blocks emission |

For a load, the decoder reports every decode error of the files it reads before the value is
poisoned (WIRE.md), so one bad item file does not hide the others.

### 7.2 Poisoning (EVL-05)

- A poisoned value is never verified, amended further or traversed for checks.
- Reading a poisoned value aborts the reader silently: the reader is poisoned (a value) or
  skipped (a check, a precomputation) **without a new finding**. A test that reads one fails,
  naming it.
- A value on a cycle, a value whose initializer raised a hard error, and a value whose
  amendment failed (§9.3) are poisoned.

### 7.3 Invalid values and taint

A value marked invalid by a soft finding stays readable. To keep checks from reporting
consequences of an error already reported:

- An instance check (§8.1) is **not run** on an instance whose subtree contains an invalid
  value. The subtree follows fields, elements, keys and values, never refs. Each value is judged
  the first time stage C's traversal reaches it, and that answer is kept: a mark a later check run
  sets reaches only values not yet asked about (DECISIONS 266).
- Every other root is **tainted** as soon as it reads an invalid value (a name, field, element,
  entry or dereference whose result is marked invalid). A hard error raised in a tainted root is
  **not reported**: the root is aborted silently, as if poisoned.
- A tainted root that completes normally reports its findings normally.

Example: an `Area` whose `group` is an unknown key gets `E3501`. Its own checks are skipped. The
package check that walks `areas.active()` and dereferences `a.group` is tainted, and aborts
silently at the dereference instead of reporting a second error.

---

## 8. Checks

### 8.1 Instance checks (EVL-02)

Record and case checks (`check`/`warn` inside a record or case body) run once per **instance**
(§4.2) reachable from:

- the evaluated, non-poisoned top-level values of the **selected** packages, after
  verification;
- each `expect` subject (§10.2), with findings captured by the test.

Reachability follows record fields, case fields, list and keyed-list elements, map keys and
values, and table entries. It never follows refs (the target is reached from its own
collection). Instances created and dropped inside functions (temporaries) are not checked; their
refinements are (§4.3).

A check runs once per instance unless it observes identity: its body, or a function it passes
`self` to, uses `self` other than as the receiver of a field selection (bare `self` in `==`, `!=`,
as an argument or in a list), or reads `.id` or `.retired` (TYPES.md §6.3, §7.5, §9.3). Such a
check runs once per (instance, identity), since one instance held as several entries can give it
different verdicts; equal findings merge (§14). The test is syntactic, made once per check body.

Traversal order (stage C): top-level values in forced-set order (§2.1), each walked depth-first
pre-order: fields in declaration order, elements in order, map entries in insertion order (key,
then value). An instance reached a second time is skipped. Likewise a list, map, table or pair reached a second time is not walked again, unless some record has been given an identity in place since it was last walked (§4.1). A shared value's checks and findings therefore belong to its first place in walk order (DECISIONS 507). On each instance, its checks run in
declaration order: for a case value, the variant-level checks (TYPES.md §12.1), then the case's
checks.

Inside an instance check, the fields are in scope and `self` is the instance (an entry when it is
one).

### 8.2 Package checks

Package-level `check`/`warn` (§8.5) run once, in stage D, for each selected package, in package
order, then file path order, then source order.

### 8.3 Codes and locations (CHK-01, CHK-02)

| Form | Finding | Located at |
|---|---|---|
| `check C else "m"` in a record or case, `C` false | `E5001` error | the instance: see below |
| `warn C else "m"` in a record or case | `W5001` warning | the instance |
| `check C at f else "m"`, `warn C at f else "m"` in a record or case | `E5001` / `W5001` | the value of the field `f` of the instance: the location of that value (§13), and a `path` ending in `.f` (VIEWMODEL.md G19) |
| `check C else "m"` at package level | `E5001` | the `check` keyword of the declaration |
| `warn C else "m"` at package level | `W5001` | the `warn` keyword |
| `fail(at, "m")` in a `check { }` block | `E5002` error | the provenance of `at` (§13) |
| `warn(at, "m")` in a `check { }` block | `W5002` warning | the provenance of `at` |

An instance is located at: the first token of its literal (the type name of `Name { … }`, the
case name of `c { … }`, else `{`); for a table or keyed-list entry, in a literal or an `entry`
declaration, its key token; for a JSON object, its `{`; for a default-filled instance, the
default expression (its `via`, the literal or object that omitted the field, is shown by
`canon explain`). Every check finding has one related location, at the check declaration, with
the note `check <name>`, or `check` for an unnamed check (API.md F4, F12).

A **named** check (`check name: …`) puts `name` in the finding's `check` field. Block checks
inherit nothing: `fail`/`warn` findings of a named block check carry its name too.

Check names are unique within a record or case (a variant-level check shares every case's names),
and within a package for package checks (`E5003`); a clash is reported at the later of the two in source, once
per case it clashes in.

`fail` and `warn` are allowed only lexically inside `check { }` blocks (`E1105`, GRAMMAR.md).
`at` may be any value, including `none` (located where that `none` was written or defaulted).

### 8.4 Conditions and messages

- A one-line check's condition is evaluated; if it is `false`, the message template is
  evaluated (with the flow facts of TYPES.md §6.6) and the finding is produced.
- A hard error in the condition aborts the check run (§7.1): the error is reported, no `E5001`.
- A hard error in the message template: the finding is still produced, with the template's
  source text uninterpolated as its message, and the error is reported too.
- With `--lang`, the message comes from the translation key of I18N.md (`Type.check.name`,
  `check.name`), evaluated in the same scope. Tests (§10.3) match the **source-language**
  message.

### 8.5 Scope of package checks

A package check sees the package's declarations and imports (TYPES.md §3.3). It runs even if
some values it could read are poisoned or invalid; reading one aborts it silently (§7.2) or
taints it (§7.3).

---

## 9. Layers (LAY-01 to LAY-03)

### 9.1 Finding and checking layers

- A layer file is a file whose first tokens, after comments, are `package p`, a line break and
  `layer name` (GRAMMAR.md §5.2 decides the kind of a file). `--layer x` activates every `layer
  x` file of the loaded packages. A name that no loaded package declares is `E1901` (exit code
  2). Two files of one package declaring the same layer name is `E1906`.
- Layers stack in the order given on the command line (or `Options.Layers`).
- **Every** layer file of the loaded packages is resolved and type-checked in phase 2, whether
  active or not, so renaming a field breaks a stale layer at once.
- `canon check`, `canon build`, `canon test` and a watch also evaluate each layer not active,
  singly, stacked last on the active ones: a finding new under it names it, and an error under it
  blocks build outputs (DECISIONS 469, 472).
- A layer never adds or changes types; it only has `amend` blocks.

### 9.2 Amend blocks and paths

```
amend config {
  paths.resourceRoot: "/home/louis/Desktop/Sovereign/Resource"
  server.port: 9000
}
```

- `amend v` names a top-level `let` of the layer's own package, public or `local`. A name of
  another package is `E1909`; a `const`, function or type is `E1902`; an unknown name `E2102`.
- A path is `amendPath` of GRAMMAR.md §5.7, `( WORD | "[" expr "]" | "[" "#" INT "]" ) { "." WORD | "[" expr "]" | "[" "#" INT "]" }`
  (`[` and `#` are two tokens), relative to
  `v`. A path that starts with `[` names a key, element or position of `v` itself, so a layer amends an entry of any top-level keyed list, list, table or map (DECISIONS 563). A `let` holding a scalar has no path: hold the value in a record let's field to amend it. Segments are resolved against the static type:

| Segment | On | Means |
|---|---|---|
| `.f` | record | field `f` |
| `.f` | variant | field `f` of the current case (checked when applied) |
| `.k` or `[k]` | table, keyed list with a `String` key (or a `ref` key whose chain's leaf key is a `String` or a table id, DECISIONS 456) | entry with key `k` |
| `[k]` | keyed list | entry with key `k` (API-02) |
| `[k]` | map, dependent map | entry with key `k` (identifiers resolved against the key type: `ref c` for `{x in c: T(x)}`, whose value there is that map's value at `k`, TYPES.md §11.5) |
| `[i]` | list | element `i` (negative from the end) |
| `[#n]` | list, keyed list, table, map, dependent map | the element or entry at position `n` (0-based, insertion or entry order), as in API paths (API.md §6.2) |

A table key a segment names must be a Canon word, as every table key is (TYPES.md §3.6; WIRE.md §5.7's `E7114` for JSON): a `[k]` on a table whose key is no word is `E1905` `tableKey` at the segment, statically when the key is a literal or a constant, else when applied (DECISIONS 564).

  A segment that fits none of these statically is `E1905`. A path through an input field is
  `E3313`. `[#n]` on a table, keyed list or map warns `W1912`: name the entry by key.
- The value after `:` is checked against the static type at the path (TYPES.md §5.1).
- Within one layer (all its files), the same path twice, or a path that is a prefix of another,
  is `E1908`.

### 9.3 Application (LAY-02)

For a value `v`, its amendments are those of every active layer, in layer order, then in source
order within the layer's file. They are applied **after `v`'s base evaluation and before anyone
else reads `v`**:

1. Evaluate the base value. If it is poisoned, stop.
2. For each amendment in order: evaluate the right-hand side in the package's scope (reading `v`
   itself is `E4301`), convert it at the storage point of the path (§4.3), and replace the
   sub-value at the path.
   - Every intermediate segment must exist at application time: a missing key, an out-of-range
     index, `none` on the way, or a variant whose current case lacks the field is `E1905` (hard: `v`
     is poisoned). The right-hand side is still evaluated, in no field scope (WIRE.md §6.1,
     DECISIONS 272) and in no instance: where the type it is stored at takes an argument that only an
     instance would give (TYPES.md §11.1), its evaluation stops there with no finding of its own, and
     the `E1905` is what is reported (DECISIONS 799).
   - The **last** segment may name a new map key or a new table key: the entry is added at the
     end (a new table entry gets its identity). Adding to a `stable table` is `E6004`
     (LOCK.md). A keyed list or list never grows.
3. **Derived defaults follow**: when an amendment replaces field `f` of an instance, a later field
   of that instance whose value came from its default (not written in the source or file, not
   amended, not supplied by a spread or a copy) is re-evaluated, in declaration order, when one of
   its inputs changed. Its inputs are the fields its default names (bare or `self.f`) and the
   fields its type's arguments name; one has changed when it is `f` or a field this step
   re-evaluated before it. Every other such field keeps its value, its entries' identity and its
   provenance (DECISIONS 501). A field a spread or a copy supplied counts as written (DECISIONS
   492): a spread copy keeps the value, and the entries, its source's default gave, even when that
   default reads a field the line amends (DECISIONS 486). An applied-record field written in the
   source keeps the arguments it was built with (TYPES.md §11.1): amending the argument it depends
   on leaves it applied to the old one, which verification reports as `E3802`; a defaulted one is
   re-derived and takes the new argument.
4. The amended value then goes through verification and every check, like any value.
5. **Keys stay.** Once every amendment of `v` is applied, each element of a keyed list that a line
   rebuilt, by key or by position, holds in its key field the key it had, whether that field was
   written, computed or re-derived by step 3. Otherwise it is `E1913`, hard (`v` is poisoned), at
   the last line that changed it. The order of the lines and layers does not matter. The checker
   reports a line that states both keys as literals, or as names it resolves to a key, member or
   entry of the key's own collection or enum, alone and whether or not the key exists. To change a
   key, rename the element. To amend a field the key defaults from, state the key in the same
   line, or amend the key field too (DECISIONS 499).

Amended sub-values carry layer provenance (§13), which `canon explain` shows. Layers never write
`canon.lock` (LOCK.md).

### 9.4 Outputs (LAY-03)

A build with `--layer` writes the same output paths as a build without. Alternating the two
rewrites the outputs each time. This is by design; the CI build runs without layers.

---

## 10. Tests

### 10.1 Running tests

- `canon test` runs the test blocks of the selected packages whose name matches `--run` (RE2
  search, default: all), in package order, then file path order, then source order.
- Test names are unique within a package (`E5005`).
- Tests are type-checked in every `canon check`, but run only by `canon test`, and silently when
  conformance vectors are computed (§1).
- Top-level values are forced on demand, verified (§5), and shared by all tests of the
  invocation. Instance checks and package checks do not run on them in `canon test`, except in the world of a package
  subject (§10.5).
- The body is a block. Its statements run in order; `expect` is allowed only in test blocks
  (`E1130`, GRAMMAR.md). Tests spend their package's budget (DECISIONS 328): the tests of a package
  start on the counter phase 2's constant folding left to that package, and a value of another
  package they force is charged to that package (§12.2).

### 10.2 Building a subject

`expect v passes`, `fails …` and `warns …` **build** `v`:

1. evaluate `v`;
2. verify it as a value (§5), forcing target collections as needed;
3. run the instance checks of every instance reachable from `v` (§8.1), including instances
   that also belong to top-level values.

Every finding produced by these three steps is **captured** by the `expect`, not reported. So
are soft findings produced while evaluating `v` (refinements at storage points inside
functions). Package checks never run for a
value subject; `expect package` runs them (§10.5). Static errors are compile errors, never
"expected" (CHK-05).

A subject that reads a poisoned top-level value makes the `expect` fail, naming that value. Every
read counts: while it is evaluated, verified, checked, and while its kept literals that nothing
stores are judged; an `expect c` condition's reads count the same (DECISIONS 426).

### 10.3 `expect` forms

| Form | Passes when |
|---|---|
| `expect c` | `c ⇐ Bool` evaluates to `true` and no error finding is produced while evaluating it. If `c` is a comparison, a failure reports both operand values, except when an operand is not a finite float at its width: then neither, the overflow's finding showing where it was produced (DECISIONS 679) |
| `expect v passes` | building `v` captures no **error** finding (warnings are allowed) |
| `expect v fails "text"` | at least one captured error finding's message contains `text` (byte substring, case-sensitive, source-language message) |
| `expect v fails name` | at least one captured error finding has `check` = `name` |
| `expect v fails E3204` | at least one captured error finding has that code |
| `expect v warns …` | the same, over captured **warnings** |
| `expect package [{ … }] passes` / `fails …` / `warns …` | the same, over the findings of building the package (§10.5) |

- An identifier after `fails`/`warns` matching `^[EW][0-9]{4}$` is a code. Any other names a check: for a value subject, a named check on a type reachable from `v`'s static type (through fields, elements, map keys and values, variant cases and their own checks, and a dependent field's branches); for a package subject (§10.5), a named package check of the test's package or a named check reachable so from one of its top-level values. Otherwise `E5004`, whose message says when the name is a package check, which only `expect package` runs. `E5004` is static: `canon check` and `canon test` report it (log-2026-10-06).
- Matching takes any captured code: the dynamic `E3xxx`, `E4xxx` and `E5xxx`/`W5xxx` findings (CHK-05) and, for a package subject, a world load's `E7110` (§10.5).

### 10.4 Failures

- A failing `expect` does not stop the test; later statements still run.
- A hard error outside an `expect` subject (in a `let`, a loop, a call) fails the test and
  stops it.
- `E4401` stops the test wherever it is met, in an `expect` subject or condition too: the package's evaluation stops
  (§12.2).
- An error finding produced outside every `expect` subject and condition (a refinement at a storage point in a `let` or a call, a kept literal a statement builds, §5) fails the test without stopping it; a warning there neither fails nor shows. A test passes when every `expect` passed and no error occurred outside them (DECISIONS 448).
- A test that finds its package's budget already spent (`E4401`, §12.2) does not run and fails;
  CLI §3.5 prints its `FAIL` line alone.
- The output format is CLI §3.5: for `fails`/`warns`, the captured findings are listed.
- A hard error met while the kept literals a test's statements built are judged, after its last
  statement, fails the test as an error outside every `expect` does: it stops nothing, since
  nothing is left to run, but for `E4401`, which stops the test as anywhere else.

### 10.5 Package subjects
```
expect package passes
expect package { levels: levels + [levels[1]] } fails uniqueIndex
```
`expect package` builds the test's own package; with `{ name: value, … }`, each `name` holds `value` while it is built. §10.3's forms judge what the build captures.
1. **Substitutions.** `name` is a top-level `let` of the test's package, public or `local` (anything else, a test local included, is `E5006`, an unknown name `E2102`). `value` is checked against the let's type; a static error is a compile error (CHK-05). The values are evaluated in the test, left to right, before the build: they read the test's values (with the active layers), the substituted lets included, and its locals. A hard error or a poisoned read there is the `expect`'s, as for a value subject (§10.2), and nothing is built.
2. **The world.** The package is built in a world of its own, as stages A to D build a selected package (§1, §2.1, §5, §8): every top-level `const` and `let`, in forced-set order. A substituted let takes its value, converted at the let's storage point in the world (§4.3), with no initializer, `entry` declaration or layer; every other let is evaluated from its initializer, entries and active layers, so values derived from a substituted one follow. A broken declaration is not evaluated (TYPES.md §1). Values of other packages are the test's, forced there if needed: none can read this package (TYPES.md §3.1). Conversions, verification and taint (§7.3) are the world's own; the test's verdict on a part of a value is not reused. An entry keeps its identity (TYPES.md §6.3): one of a record field's collection still belongs to the test's instance.
3. **Checks.** Stage B verifies every value of the world, stage C runs the instance checks reachable from them (§8.1), stage D the package's package checks (§8.2). Stage E, emit validation, conformance vectors, the lock comparison and view checks do not run, and the world gives no `W4001`.
4. **Capture.** The world captures what judges or poisons one of its values: stage B's verification, stages C and D, hard errors, the decode findings of its own loads (`E7110`) and kept literals, each with the value path a build gives it (§13). A hard error that taint silences (§7.3) leaves nothing captured, as for a value subject. A finding no substitution can change is the run's and is never captured: a declaration's (`E3102` for a repeated `@codes` code, `E5003`–`E5005`, `W1003`), a refused stable amendment's (`E6004`, LOCK.md §6.1), and a file read's warning that no value carries (`W7101`). `canon test` reports those errors itself, so no test passes over one; a refused amendment poisons its table in the test and in every world, and is judged when a test forces that table (§10.1). Reading a poisoned value of another package makes the `expect` fail, naming it (§10.2). `E4401` in the world stops the test (§10.4) and is not captured.
5. **Cost.** The values are charged to the test, the world as a build is (§12.2), all on the package's counter: each package subject costs what stages A to D of the package cost.
6. **After.** The world is discarded; the test's values do not change. A world records no call for conformance vectors, and computing them builds no package subject (§1).

---

## 11. Runtime inputs (LAY-04, TYP-17)

How generated loaders read inputs is CODEGEN.md. This section defines what an input is.

### 11.1 Declaration

```
apiKey: input String(1..)? from env "RESOURCESTUDIO_GEMINI_KEY"
```

- The type of an input field is `Bool`, an integer type, `Float`, `Float32`, `String`,
  `Duration` or an enum, possibly through an alias, possibly optional, with only these
  refinements: ranges, lengths, and patterns in the portable subset of §11.3 (`E1910`
  otherwise; a `where` is `E1910` because it cannot run at runtime).
- `from env "NAME"` is required on an input and forbidden on any other field (`E1131`,
  GRAMMAR.md). `NAME` matches `^[A-Za-z_][A-Za-z0-9_]*$` (`E1911`).
- An input field has no default (`E1907`). `input T?` means "`none` when unset".
- **Placement** (`E1903`): a record with an input field must be reachable from exactly one
  public top-level `let` of its package, through record fields only (optionals allowed), and
  must not appear anywhere in the package as, or inside, a list, keyed list, map, table,
  variant case or dependent type. One environment variable then maps to one field of one value. A
  variant case may not declare an input field itself either (`E1903`).

### 11.2 Build-time semantics

- Inputs have no value at build time. They are absent from Canon values, literals (`E3312`),
  loaded data (`E3312`), emitted JSON, the text form and `canon explain` (which prints `input
  from env NAME`).
- No expression may read an input (`E3313`): checks, functions, views and other values
  included.

### 11.3 Runtime semantics

When the generated loader reads inputs (CODEGEN.md defines where), for each input field:

1. Read the environment variable. Unset, or set to the empty string, means **absent**:
   `input T?` becomes `none`; a required input fails the load with a message naming the
   variable.
2. Parse the text as the Canon literal of the type:

| Type | Accepted text |
|---|---|
| `Bool` | `true` or `false` |
| integer types | `-?[0-9]+`, decimal only, no separators |
| `Float`, `Float32` | `-?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?`; the result must be finite |
| `Duration` | a Canon duration literal (`90s`, `1h30m`), optionally prefixed by `-` |
| `String` | the value byte for byte (no trimming, quotes or escapes); it must be valid UTF-8 |
| enum | a member's wire value, exactly; retired members are refused |

3. Check the field's **own** refinements: the implicit range of a sized type, ranges, lengths
   in bytes, patterns (search semantics). Nothing else runs at runtime: no `where`, no check.

**Portable pattern subset** (`E1904` for anything else), accepted identically by RE2 and
ECMAScript: literal characters and escaped metacharacters, `.`, bracket classes with ranges and
negation, `\d \D \w \W \s \S`, anchors `^` and `$`, groups `( )` and `(?: )`, alternation `|`,
quantifiers `* + ? {n} {n,} {n,m}` and their lazy forms. Not allowed: inline flags (`(?i)`),
named groups, `\p{…}`, `\A`, `\z`, `\b`, `\B`, POSIX classes (`[[:alpha:]]`), backreferences and
lookaround.

---

## 12. Step budget (EVL-03)

### 12.1 What costs a step

The following cost exactly one step each time they are evaluated or executed:

| Unit | Details |
|---|---|
| expression node | literal, name, `.f`, `?.f`, `[i]`, call, unary operator, binary operator (including `and`/`or`/`??`), `!`, `is`, `in`, range, `if` expression, `match` expression, lambda creation, list literal, brace literal (record, case, map, table), typed literal, string template (its parts are separate nodes), comprehension. Parentheses and spreads are not nodes |
| statement | every executed statement, including each `fail`, `warn` and `expect` |
| iteration | each entry into the body of `for` or `while`, and each iteration of a comprehension `for` clause |
| invocation | each entry into the body of a user function, method or lambda (in addition to the call node) |
| built-in | the cost listed in STDLIB.md, in addition to the call node and to the lambdas it invokes |
| type function | each evaluation of a type application in verification (§5), plus its argument and scrutinee paths as nodes: once per record for a type written at a field (an application inside its container type included), whatever its container holds, once per element for one a computed type nests, so a nested empty container costs nothing (DECISIONS 265) |
| enum lookup by name | each evaluation of `E.named(s)` (TYPES.md §4.3): 1 for the application, plus its argument nodes, whatever the enum's size (DECISIONS 372) |
| type function in value position | each evaluation of `F(a…).members` or `F(a…).typeName` (TYPES.md §4.3): 1 for the application, plus its argument nodes, plus 1 + the length of the scrutinee path (nothing for a plain body, which has none; charged even when a `none` argument makes it compute `Never`, DECISIONS 307), plus one step per member listed (`.typeName` lists none) (DECISIONS 306) |

A shorthand lambda (`.f`, `.m(args)`, `.compared()[k]`) is one lambda-creation node; each
invocation costs one step plus its body's nodes: one for the implicit parameter and one per
postfix step and argument node (`.f` costs 1 + 2). A `where` predicate costs its nodes each time it runs. Default
expressions cost their nodes when evaluated.

**Work proportional to a value** is charged as it is done, so every step buys a bounded amount of
time and memory and `E4401` is the only way evaluation runs long:

- **Equality.** Every equality the evaluator runs (`==`, `!=`, `in`, `contains`, `indexOf`,
  `unique`, map and set lookups) costs one step per pair of values compared, scalar pairs
  included, in addition to the listed cost of the node or built-in: `x in xs` over n elements
  costs n. A map finds a key through a hash index, never a scan, so `m[k]` is charged only for the
  pairs its genuine hash matches compare. A let-path ref against an entry is one pair whether or
  not the keys match; reading the let to decide membership costs nothing more (DECISIONS 315).
- **Producing a string or a list.** `+` on lists and strings costs one step per element or byte
  of its result; every built-in that produces a string (interpolation, `join`, `replace`,
  `lower`, `upper`, `trim`, `String`, format specs) costs one step per byte of its result,
  charged before building it, and `split` one step per part and per byte of its parts, in
  addition to its listed cost (STDLIB.md §1.3).

**Free:** reading and decoding files, conversions and refinement checks other than `where`,
verification other than type functions, the traversal of instance checks, layer path
resolution, the `@stable` comparisons made while applying an amendment, formatting findings, and
skipping a value already verified (§5); a visit that spends a step is never skipped without its steps: a converting visit is reused only if it moved no step counter (DECISIONS 577), or, at a closed type (§5), by charging at once the steps its first visit charged when they stay below the budget left, else it is made, so step counts and where `E4401` lands never change (DECISIONS 654).
Every run of a `where` predicate that verification (stage B) makes is free, whether or not a conversion ran it on that value first: a re-run the conversion already paid, and the first run on a value an amendment or a re-derived default replaced (§9.3), whose enclosing refinements no conversion judged whole. A kept literal (§5) that such a run builds is judged free with it. Each run is capped at the budget; past it that run alone stops, its value is poisoned, no `E4401` is reported and evaluation continues.

### 12.2 Budget

- The budget is `project.budget` (default 10⁸) **per package** (DECISIONS 328) for one `canon
  check`, `canon build` or `canon test` invocation, or for one API re-check: each package has its
  own counter. Every budgeted stage (evaluation, verification, checks, precomputation, tests)
  spends from the counter of the package of the root being run: a top-level value or constant
  (its package), an instance check (the package of the value it checks, not of the check's
  declaration, so importers never spend a package's budget), a package check or a test (its
  package), a stage-E precomputed fn (its package). A call, a default or a member check run inside
  a root is charged to that root. Cached results (CLI §2.7) are reused only for an identical build manifest, so
  they reproduce the same verdict.
- One counter per package and invocation (DECISIONS 104, 328): phase 2's constant folding spends
  from the counter of the constant's package first, then stages A–E; `canon test`'s tests start on
  the counter phase 2 left to their package. A constant folded in phase 2 and forced again in stage
  A is evaluated, and charged, twice (TYPES.md §15). An API re-check that reuses earlier folds
  re-spends their steps, so `E4401` lands where a cold run puts it. Not on these counters: the
  tests run to compute conformance vectors (one budget per package, §1); view-model rendering and
  phase 8's verification, which spend nothing (§2.1); the method a `@files` template names, run
  by an edit or `canon lint` (API.md N2), which spends nothing, each run stopping alone, with no
  `E4401`, at a count the size of the budget; and the re-run that explains a poisoned value
  (API.md R6), which starts from fresh counters, replays phase 2's folds and discards its
  findings, so its causes are those of a cold run.
- Steps are **charged** to the root being evaluated (§7.1). Forcing a top-level value from inside
  another root charges the forced value, not the forcer. All runs of one instance-check
  declaration are charged to that declaration.
- Spending the last step of a package's counter is `E4401`, among the findings of that package
  (whatever package's code was running), at the expression being evaluated,
  with its stack and the package's heaviest root (on a tie, the first charged), so a package whose
  run costs n steps needs a budget of at least n + 1. Its path is the value being evaluated
  (API.md F1):

```
error[E4401]  balance/parity/sweep_plan.canon:265:15
  plan: evaluation budget of 100000000 steps exhausted
  heaviest: plan (98412330 steps)
```

- After `E4401`, that package's evaluation stops: no further root of it runs, a value of it read
  from another package is poisoned (with no further finding), and the build fails. Other packages
  run on their own counters. Findings already produced are kept. `E4401` is reported once per
  package and invocation; a phase-2 constant fold that fails because its package's budget is
  spent, or because it reads a constant of a package whose budget is spent, is still `E3015`,
  variant `budget` (DECISIONS 150: an owner never breaks without a finding; 263).
  Stage E still runs after `E4401`, but a fold there that fails on a spent counter adds no
  finding: `E4401` has already failed the build. Because the order of evaluation
  (§2) is fixed, two implementations stop at the same expression.

---

## 13. Provenance (EVL-07)

Every value carries a **provenance**:

| Field | Meaning |
|---|---|
| `origin` | `literal`, `json`, `csv`, `defines`, `text`, `default`, `spread`, `computed` or `layer` (API.md `OriginKind`) |
| `file` | project-relative path, or `@root/…` for a file under a declared root |
| `line`, `col`, `endLine`, `endCol` | 1-based; columns count UTF-8 bytes |
| `pointer` | RFC 6901 JSON pointer for `json`; `/<row>/<column>` for a `csv` cell (1-based, the header counted as row 1; `/<row>` for a whole record) |
| `layer` | the layer name (`layer` only) |
| `stack` | up to the 16 innermost user-function frames `{fn, file, line, col}`, innermost first, plus a count of omitted frames |
| `via` | a second provenance (below; API.md `Origin.Via`) |

Rules:

- A literal in Canon source: the span of the literal. A table or keyed-list entry, in a literal
  or declared with `entry t.k { … }`: from its key token to the end of its body; a `retired`
  modifier, the annotations before the key and the `entry t.` head lie outside it (a table
  literal's annotations, written after the key, lie inside; DECISIONS 554). A map key: the
  key token.
- A value read from a file: the first byte of the value (`{` for an object), with its pointer;
  a JSON object key: the first byte of the key string. CSV: the cell. `load.defines`: the `NAME`
  of the `#define`. `load.text`: line 1, column 1.
- A default-filled field: `default`, the default expression in the record declaration, with
  `via` at the literal or object that omitted the field.
- A spread-copied field: `spread`, at the spread (`...e`), with `via` the original provenance of
  the copied value. Findings about the value are located at that original provenance. The new
  instance has the spread literal's provenance.
- A value computed by an operator, call or literal inside a function: that expression, plus the
  call stack at that moment.
- A value that is only passed along (bound, returned, stored, converted, dereferenced) keeps its
  provenance. Conversions never change it.
- An amended sub-value: the right-hand side in the layer file, with `layer` set. So is every value
  computed while it runs, in a called function, a lambda, a default or a `where`, each keeping its own
  span and stack; a default re-derived after it (§9.3 step 3) is `default` at its default
  expression, with `via` the literal or object that omitted the field, as without the layer, and
  takes the layer of the last amendment that changed a field it or its type's arguments read; one no
  amendment changed keeps its provenance (DECISIONS 464, 501). A dependent field's default,
  layer value or spread copy has the same shape; a bare case it names is filled via the case token
  where it was written, under that place's layer (DECISIONS 505).

The **value path** of a finding (SPEC §21.1) is the path from its top-level value to the located
value, in the syntax of CLI §2.6 and API-02 (keyed lists and tables by key). A finding about a
part of a test subject (§10.2) has the path from the subject, with no root name or leading dot
(`inner[1]`, `[0].n`), and none at the subject itself (DECISIONS 425). It is omitted when the value
is not reachable from a top-level value or a subject (a temporary).

### 13.1 Entry positions

An **entry position** is the `Int` that `enumerate()` pairs with an element, or that `indexOf`
returns, when that element is an entry: a table entry, a keyed-list element or a `ref`
(STDLIB.md §4.1, §4.2). Its provenance carries a **position mark** (DECISIONS 379). A position in
a plain list, an enum's `.index`, a `Range` counter (`0..t.len()` included), `len()`, and a
position in a list derived from a table by `map` carry none.

The mark is carried by `+`, `-`, `*`, `/`, `%`, unary `-`, string `+`, a template with a marked
part (format specs included), `Int(x)`, `Float(x)`, `Float32(x)`, `String(x)`, `join` over a
marked element, spreads and layer amends; a value passed along keeps it. Nothing else carries it: a `Bool`,
`at(i)`, `len`. `positional(x)` (STDLIB.md §2.4) returns `x` without it.

A marked value written to an output (CODEGEN.md §2.10) warns `W8031`. The mark belongs to the
provenance, not the value: equality, hashing, the text form, `explain`, the API and outputs ignore
it. It is the second line, after opaque generated ids (SPEC §4.3); its blind spots are the
unmarked positions above.

---

## 14. Findings

- A finding has: severity, code, location (from the provenance), value path, message, related
  locations, `check` (the check name, if any), `stack` and `layer` (API.md §4 gives the JSON shape,
  DIAG-02, and the text form, F9–F15). A related location is what the value was checked against
  (its declared type, a check, an annotation); a second occurrence (a duplicate key) is named in
  the message.
- **Order** (EVL-09): findings without a file first (sorted by code, then message), then by
  file path bytes, line, column, code and message.
- **Duplicates**: findings with the same severity, code, file, line, column and message are
  reported once. The one kept, with its related locations and stack, is the first in the total
  order of IMPLEMENTATION-PLAN.md §4.4 (every field compared after the order above), so that
  scheduling never chooses it (NFR-05, DECISIONS 105). Duplicates are judged on the source-language
  message, as F7's truncation is, so the finding set does not depend on `Options.Lang` (DECISIONS 281).
  Inside one verified value, a value verified once (§5), or a part one field's value holds at
  several places (DECISIONS 511), reports only at its first place; the
  choice above applies among the places that do report (DECISIONS 509).
- Findings produced inside `expect` subjects are captured by the test, never printed as
  findings.
- Errors block emission (SPEC §10.3); warnings do not.

---

## Diagnostics

Messages (templates and typed arguments) are defined only in [ERRORS.md](ERRORS.md), the single
source of diagnostics (DECISIONS 27); this table says when each code fires.

| Code | Severity | Trigger |
|---|---|---|
| E1901 | error | `--layer` name without a file (exit code 2) |
| E1902 | error | target is a `const`, function or type |
| E1903 | error | §11.1 placement |
| E1904 | error | input refinement pattern (§11.3) |
| E1905 | error | static when the path does not fit the type; hard at application |
| E1906 | error | §9.1 |
| E1907 | error | §11.1 |
| E1908 | error | §9.2 |
| E1909 | error | §9.2 |
| E1910 | error | §11.1 |
| E1911 | error | §11.1 |
| W1912 | warning | an amend path that selects a table, keyed-list or map entry by position (§9.2) |
| E1913 | error | static when one line states both keys; hard once per let, after its amendments (§9.3 step 5) |
| E4001 | error | postfix `!` on `none` (hard) |
| E4002 | error | missing key or index (hard) |
| E4003 | error | `.id` or `.retired` of a record that is not an entry (hard) |
| E4101 | error | §6.1, §6.3 (hard) |
| E4102 | error | §6.1, §6.3 (hard) |
| E4103 | error | `Int(f)`, `floor`, `ceil`, `round` (hard) |
| E4104 | error | NaN or infinity produced (hard) |
| E4201 | error | compiler bug (exit code 3) |
| E4301 | error | §3.2 (hard) |
| E4401 | error | §12.2 |
| E4402 | error | §3.3 (hard) |
| W4001 | warning | §1: values not evaluated because their type is broken |
| E5001 | error | a one-line `check` is false |
| W5001 | warning | a one-line `warn` is false |
| E5002 | error | `fail(at, message)` |
| W5002 | warning | `warn(at, message)` in a block |
| E5003 | error | §8.3 |
| E5004 | error | `expect … fails name` (§10.3, §10.5) |
| E5005 | error | §10.1 |
| E5006 | error | a package subject's target (§10.5) |

Codes defined elsewhere and used here: `E1105`, `E1130`, `E1131` (GRAMMAR.md); `E2102`, `E3xxx` (TYPES.md,
except `E3203` and `E3315`–`E3318`, WIRE.md); `E4105`–`E4109`, `E45xx` (STDLIB.md); `E6004` and
`E6xxx` (LOCK.md); `E7xxx` (WIRE.md). The single catalogue is [ERRORS.md](ERRORS.md).
