# Louis's questions for v0.4 (ADR-0027)

Written with [ADR-0027](../decisions/0027-v04-formulas.md), 2026-11-08. Nothing here blocks the run: each item has a
default, and the run builds the default until you answer. Technical calls are the orchestrator's (DECISIONS 207); these
are the ones that touch consumers, the project's rules or the language's direction.

## Four calls flagged in ADR-0027 §0 (default: as written)

1. **The language version moves to `canon: "0.2"`, and compiler 0.4 reads only 0.2** (ADR §21).
   - Why: v0.4 makes `Float32` arithmetic binary32 per operation, so existing `Float32` expressions can mean something
     else (no Sovereign value changes today; six C++ bound constants move). DECISIONS 422 says the version moves when
     existing source changes meaning, and SPEC §3.1 forbids reinterpreting older code.
   - Cost: every consumer edits one line of its `project.canon` at the upgrade (Resource's `Config/project.canon:3`;
     config-studio's test project through a handoff); 113 view models regenerate with `"language": "0.2"`.
   - The only other consistent choice: keep accepting "0.1" and refuse just the sources whose meaning changed, which needs
     a meaning-change detector in the checker (not designed). A "0.1 mode" is ruled out: every rule a version changes
     would exist twice, in the checker, the evaluator and three generators; and accepting "0.1" as an alias without a mode
     would reinterpret older code (SPEC §3.1) and spell one meaning twice (DECISIONS 319).
2. **The lookup limit is 8,192 cells, read from the signature alone** (ADR §6).
   - `services.admin.verdictOf` (14 `Bool`s) becomes a translated function: about 780 KB less Go and 292 KB less TS,
     same signatures.
   - `telemetry.monitoring.columns.column` (65,375 cells, 98% empty) is refused until Resource rewrites it as a
     map-valued function (or uses the existing `columnsOf(t)`); monitoring's three Go uses follow. The reply carries the
     rewrite, and the release's dry run patches it.
   - Keeping today's 65,536 would leave `verdictOf` a 1 MB table.
3. **libFuzzer counts as a toolchain feature, not a third-party dependency** (ADR §15.2). CLAUDE.md asks you before a new
   dependency. `make fuzz-reader` uses clang's built-in libFuzzer (like the sanitizers already in use), is optional and
   skipped where clang lacks it, and only drives a test. If you say no, the target is dropped; the reader change keeps
   its other proofs.
4. **Go takes a record parameter of a translated function as a pointer (`*R`)**, not by value as ADR-0025's outline
   said (ADR §5.2): passing Resource's widest record by value copies 1,024 bytes (11 times the cost), and every Go
   accessor already hands out `*R`.

## Philosophy questions (default: today's rule)

5. **Should an edit be able to write a case value at a dependent position on a non-first variant branch?** Today it never
   can: DECISIONS 378 prints case names unqualified ("the same text in every file"), and a bare case there is `E2102`
   (DECISIONS 480 kept 378). Lifting it means allowing a qualified case spelling in edits, a change to 378's "one form".
   Default: keep 378 (ADR §20 row 64).
6. **Should Canon cap the size of a value, to bound the verification of adversarial invalid values?** A value shared
   through 16+ levels of path-doubling, and invalid, still verifies in exponential time (depth 20: out of memory at
   3 GB). Nothing real does this; the exact fixes replay findings across visits, which v0.3 declined as risky. DECISIONS
   195 makes such a limit your call. Default: no cap (ADR §17.4).

## For your information (no answer needed)

- DECISIONS 366: an edit never adds an import, so an `@files` entry holding another package's typed record can be
  neither added nor removed by an edit (ADR §20 row 67). Kept.
- DECISIONS 470 (your NameKeys call of 2026-11-05) carried the orchestrator's parenthetical "v0.4 widens Collection".
  ADR §18.5 decides it out with the evidence: those lists have no identity to name, and widening the frozen
  `types.Collection` would reach eval, the language server and edit for a shape Resource does not use.
- A bundler check of generated TS (esbuild or Rollup in Canon's tests) would need a new dev dependency, so it stays
  unverified unless you want it (ADR §20 row 39).
