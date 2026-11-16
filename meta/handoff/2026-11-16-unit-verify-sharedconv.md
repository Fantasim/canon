# Unit VERIFY-SHAREDCONV: a converting visit of a shared value is made once

Added to the v0.4 run on 2026-11-16 (a hang on valid input; DECISIONS 577 reserved, amends 509). From an opus
recon; scratch kept in `/var/tmp/canon-v040/recon-depcopy/` (`gen.py <variant>[-emit][-leaf] <depth> <dir>`,
`run.sh`, `probe-fix.diff`: a prototype, not for landing).

## The defect

A shared chain (`w_0 = []`, `w_i = [w_{i-1}, w_{i-1}]`) stored where the declared type is a list or map holding
a type application (`[..[P(k)]]`, any nesting) costs 2^d in `canon check`, valid input, no finding, no emit
needed. `canon check`: d16 444 ms, d18 2.5 s, d20 9.7 s (1 GB peak). A plain typed store (`Int32`) is linear.

Two causes in `internal/verify`, acting together:

1. Verification retypes every list or map whose declared type holds an application into a new value at every
   place it meets it: `walk.go:186-213` `list` (`computedType` at `:208`, `moved` at `:212`), map case
   `:249-259`; `substitute` (`computed.go:9-33`) builds a new type at every level, so `ct != l.T` always;
   `moved` (`computed.go:109-116`) calls `StageB.Moved` (`internal/eval/stageb.go:203-215`), which copies
   (`carry`, `copyOf`) and records `rebuilt[to] = from`. The stored root becomes a real 2^d tree, and every later
   identity-deduping walk (wire 511, stage C 507, ir) then sees 2^d distinct nodes.
2. The shared-visit memo of DECISIONS 509 (`shared.go:39-43`) refuses any visit that converted or spent, and
   `spent` rises on a `branch` cache HIT (`dependent.go:56`), in `dependent` (`:36`) and `judge` (`:164`). So the
   walk is 2^d even with no copy (shown with leaf `[1]`).

Stage A does not copy here (`internal/eval/store.go:28`: `needsCheck` is false for a type application).

## The rule (DECISIONS 577, amends 509; EVALUATION.md §5 and §12.1 follow)

A visit of a list, map or pair that converted, or that judged or reused a type function without charging a step,
stands for a later visit of the same value at the same declared type, scope and environment, when it found
nothing, the evaluator's step counter did not move during it, and no invalid mark was set since. The later place
receives the first visit's result (the same converted value). Records are excluded: they have the instance memo.
509's "found something" list is unchanged, and so are step counts and where E4401 lands: a charge happens only on
a `branch` cache miss keyed by `(app, env)`, the env is in the key, so a reuse skips cache hits only.
§12.1's "a visit that spends a step is never skipped" stays true.

## Design (recon's option A)

- A second memo in `internal/verify/shared.go`, keyed `(v, declared t, the whole scope struct)` (`scope` is
  comparable), holding the result and the evaluator's invalid-mark count at that time. Same lifetime as
  `w.shared` (swapped by `apart`/`together`).
- Reuse only when: the first visit found nothing; the step counter did not move during it; no invalid mark since;
  the walk is not stopped; not a precomputed walk (`w.result == nil`).
- On a reuse whose result differs from `v`: void `w.rec` as `moved` does.
- Refactor needed: `voidRec` (`entrymemo.go:87`) bumps `effects` for bookkeeping and for real findings alike.
  Bookkeeping (must NOT count as found): `moved`, `dependent :37`, `appliedArgs :17`, `fields` params
  `walk.go:167`, `restamped :155`. Found (must count): `where` (`refine.go:101`), key-mark read (`keys.go:56`),
  mark read (`precomputed.go:69`). The prototype excluded every `voidRec`: too loose.
- `internal/eval/stageb.go`: two accessors, `Steps()` and `Marks()`. Nothing else in eval.
- Optional: memoise `substitute` per `(t, env)` (fewer allocations; fixes nothing alone).
- Rejected: a memo inside `StageB.Moved` (the walk stays 2^d); lazy retyping (changes ir and emit contracts);
  relaxing 509's spent rule without reusing the converted result (places still copy).

Nothing relies on the copies being distinct: lists, maps and pairs carry no identity (510, 512 are records);
`rebuilt`/history (468) reach the copy from one `from`; the key index (552) is dropped by verification's map
copies already; `internal/edit` and `internal/ir` pointer maps are seen-sets.

## Tests

1. Scale: `api/shared_dependent_scale_test.go`, modelled on `api/shared_emit_scale_test.go` (IR-SHAREDWALK):
   depths 12, 19, 26, fastest of 3, growth at most 16x; variants applied (empty leaves), direct with leaf `[1]`,
   branch. Check only, no emit. Fails first (d19 about 5 s).
2. Equivalence, in `internal/verify/testdata/dependent/`: a `charges_shared_chain` threshold golden generated on
   UNCHANGED code that must not move; a findings case where a shared converted chain holds an invalid leaf
   (E3802): same findings and paths before and after.
3. Sharing: after verification `full.l.p[0]` and `full.l.p[1]` are the same pointer (fast, no timing; fails first).
4. The dependent-map case `{k in c: T(k)}` (the recon did not reproduce it; same `mapping` path, fresh env per key).
5. Existing guards that must stay green: `TestSharedValue*`, `TestSharedAcrossRecords`,
   `TestDependentStepsAreCharged`, `TestComputedTypesChargeNothing`, `TestSharedInstancesVerifyOnce`,
   `TestProducedSurvivesVerificationCopies`; examples goldens and `internal/build` testdata must not move.

## Shape

`internal/verify` (shared.go, entrymemo.go, verify.go, the `voidRec` call sites), `internal/eval/stageb.go` (two
accessors, granted), the new api scale test (granted). S, 80-120 production lines. Opus. No overlap with
F32-EVAL's files. Must not touch `internal/ir`: `written` (`rules_gen_dependent.go:85`) is exponential by itself
on empty leaves (`slices.ContainsFunc(x.Elems, written)` stops early only at a written element); that is
IR-SHAREDWALK's.

## After the first review (2026-11-16)

Accepted: two values per level (the first path down charges a step and keeps its own copies); 577 does not promise
one copy per value. Round 2 adds: a test pinning the `Marks()` condition (`chain_marks`), and the map half of the
defect: the key-mark read in `uniqueWire` stays "found" for 509 but does not stop a visit being kept under 577.

Text proposed by the reviewer for DECISIONS 577 (to check against the round-2 code before writing it):

> A list, map or pair whose visit converted it, or judged a dependent value, read a type argument or reused a type
> function without the evaluator's step counter moving, stands for a later visit of the same value at the same
> declared type and the same scope (table entry, retired entry, `past` slot, field, holder, env and dependent
> site), when that visit found nothing, the walk was not stopped, it was no precomputed result's walk, and no value
> has been marked invalid since it ended. The later place receives the first visit's result, the same converted
> value, at no step; it counts as having read the env, so a visit around it is never one that spent nothing (509).
> Finding nothing is 509's list, except that reading a key's invalid mark for `E3317` does not count, since marks
> are only added and a key marked since is skipped. A charge happens only on a type-function cache miss keyed by
> its application and env, and the env is in the key, so a reuse skips cache hits only: step counts and where
> `E4401` lands do not change, and §12.1's "a visit that spends a step is never skipped" holds. Records are left to
> the instance memo (EVALUATION.md §4.2). A written flag can only be cleared where a value fits its branch
> unconverted, which in one scope is every place. The memo lives as 509's. Known limits: the first path down, which
> charges, keeps its own copies, so a shared chain holds two values per level; a chain of dependent maps binds a
> fresh env per visit, so it stays exponential and charges per place.

Owed after this unit (both older than v0.4):
- Nested dependent maps sharing one chain (`m_i: {e in items: ...} = {i1: m_{i-1}, i2: m_{i-1}}`) are exponential
  (d12 100 ms, d14 330 ms, d16 1.4 s): `env.bind` makes a new env per visit, so every place misses the cache and
  charges. Its own unit; a rule change on charging.
- A copy made before its source was marked invalid does not carry the mark (EVALUATION §7.3, §5): a check reading
  `full.f[1]` reports E4102 while one reading `full.f[3]`, the same source, is tainted.
- The api end-to-end cost target for `internal/ir`'s `written` walk is added once this unit and IR-SHAREDWALK have
  both landed.
