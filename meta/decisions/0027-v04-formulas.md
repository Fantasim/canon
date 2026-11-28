# ADR-0027 — v0.4, formulas: every decision, and how the run builds it

Date: 2026-11-08. **Status: accepted** (Louis, 2026-11-08: "Let's start the full documentation for the plan of the
v0.4.0. Don't be scared of adding all the details of the new version because it will run by a less intense effort
model than you", then, on the orchestrator's outline of the scope and of performance, "Ok go write the full complete
ADR"). Scope: Louis's v0.4 of 2026-10-31 ([roadmap](../handoff/2026-10-31-canon-roadmap-v02-v04.md) §5, Q2: formulas
before binary data), as outlined in [ADR-0025](0025-v04-formulas-outline.md), which this ADR supersedes; the items
v0.3's reply leaves owed ([reply](../handoff/2026-11-07-canon-reply-v030.md) "What stays owed (v0.4)"); the items
[ADR-0026](0026-v03-lean-generated-code.md) §19 assigns to v0.4; and every owed line of the v0.3 run, ruled one by one.

**Performance (Louis's go of 2026-11-08 on the orchestrator's outline).** v0.4 is not a speed release. It fixes the
speed debts v0.3 recorded (a slower `canon test`, shared values still walked once per path when invalid or under a
`where` leaf, `x in m` over a map's candidates, the C++ reader's key-order bookkeeping), each proven equivalent. The
on-disk cache (Louis's Q3), parallel stages and partial re-check stay parked: v0.3's scale bench is linear (about
6 s and 2 GB per 15,000 entries), Resource's whole check is 34 s, and v0.4 already changes the checker, the
evaluator and all three generators.

Designs are the orchestrator's (technical calls are its own, DECISIONS 207). They come from eleven read-only research
passes (opus) over `main` at `cbcd0eee` (v0.3.0's code plus documentation commits) and over Sovereign's real project,
built for this ADR with the released canon 0.3.0 into `/var/tmp/canon-040-measure/` (Resource `3469dd0e`, Source
`e25e99d5`: 146 packages, 0 findings, 66 s and 2.36 GB peak). Most passes built prototypes in scratch copies under
`/var/tmp/canon-040-plan/<pass>/` and compiled or ran them. Their findings are quoted under the pass's own name: P1
control (§4), P2 structured inputs (§5), P3 lookups (§6), P4 math, bits and `bigint` (§7, §9, §11), P5 `Float32` and the
language version (§8, §21), P6 the floating-point contract and templates (§3, §10), P7 conformance and acceptance (§12,
§13), P8 ADR-0026 §19's items (§14-§16), P9a the owed diagnostics (§18), P9b the owed edits and the sweep (§19, §20),
P10 the owed speed items (§17). Where two passes disagreed, the section states the ruling. Three independent reviews
(spec-reviewer, opus), each owning a third, checked the assembled text. §26 (added 2026-11-15, before the run) adds two
of Sovereign's generator asks, built by two more passes, P11 and P12, and checked by a fourth review.

This ADR amends DECISIONS 200, 206, 273, 275, 279, 289, 323, 356, 365, 399, 400, 412, 413, 414, 422, 429, 440, 442,
443, 446, 449, 450, 452, 466, 470, 474, 481, 484, 488, 496, 502, 506, 508, 512, 514, 515 and 516, TYP-11 and CNF-03, and supersedes ADR-0025.

The successor is v0.5, binary data (direction only: [plan.md](../plan.md) "After v0.4").

## 0. How to run this ADR

The run is executed by an orchestrator working at high effort, below the effort that wrote this ADR. This section is
its rulebook. Read it twice, then §22.1, and keep both open.

- **The ADR is decision-complete.** The run builds what this ADR says and never redesigns.
  - Each *Decision* binds.
  - Every "Spec text" block is final wording, applied verbatim by the spec sync (§22.2, S1), except the blocks a
    test compares byte for byte with code, which land with the unit that changes that code (§22.2 lists them).
  - Every "ERRORS.md" block is applied verbatim by S2, or by the orchestrator in the commit of the unit §22.2
    names for it.
  - A builder that proposes another design is thanked. Its proposal is logged as owed in `meta/state.md`, and it
    builds what is written here.
- **DECISIONS numbers.** 517-570 are the next free numbers on `cbcd0eee`, where 516 is the last (569 and 570 are
  §26's, added 2026-11-15).
  - If one is taken when the run starts, shift every number of this ADR by the same offset and log it.
  - Inside the ADR, `D-<tag>` in a quoted block means "the number §1's table gives that tag". The spec sync writes
    the number, never the tag.
  - A decision the run itself makes (a new bug's ruling, a gap) takes the next free number after this ADR's last,
    as v0.3's 453-516 did.
- **File:line references** are from `cbcd0eee` (v0.3.0's code plus documentation commits). They locate; they do not
  bind. A reference that no longer matches means the code moved: find the construct by name.
- **Measured numbers** come from the measurement tree (§2). Release steps re-measure on the day's trees; a number
  that moved since is not a bug, but a number this ADR uses to decide something (§2) is re-checked by the unit that
  builds on it, and a reversal stops that unit.
- **Readings.** Several research passes ran no probe on a claim. A "Today" claim marked `[reading]` is a reading of
  the code; `[probe]` was run.
  - **The failing-test-first rule settles every reading.** Each unit writes its tests first and shows that they fail
    on unchanged production files. Copy the files aside and back; never `git stash`.
  - A test that does not fail means the reading was wrong. **The unit stops and reports**, and the orchestrator
    decides under the fallback below.
  - **Except pins.** A test this ADR calls a pin passes on unchanged files by design; its section says how to prove
    it can fail.
  - **Except equivalence tests.** The speed items (§17) change how work is done, not what it gives. Their tests are
    "same result, less work": findings, outputs and messages identical before and after, on the same inputs. Such a
    test passes before and after by design; what fails first is the cost assertion beside it (a step count, a visit
    count, an allocation bound), and the section names it.
- **Fallback, for a small question this ADR does not answer.** A real design question is a gap; see the next rule.
  Otherwise, in order:
  1. A spec document that answers it wins (DOCTRINE §2).
  2. Otherwise take the reading that refuses more, writes less and keeps today's behaviour for everything this ADR
     does not name (strictest option, DECISIONS 25). For a translated function, "keeps today's behaviour" means the
     evaluator's result is the reference, and every target computes it bit for bit or the construct stays refused.
  3. Log the question, the readings and the choice in `meta/decisions/log-<date>.md`.
  4. Never widen the scope.
- **Before ruling on anything, grep DECISIONS.md for the construct, the run's own newest items included** (517 and
  up), and read the governing spec table, not only its prose. The orchestrator that wrote v0.3 contradicted a
  DECISIONS item nine times in one run (log-2026-11-06); each cost a builder a round. A ruling that invents a new
  behaviour goes into the brief with the clause "grep <documents> first; if one forbids it, STOP".
- **A real gap** is two readings that change behaviour, neither stricter. It stops that unit only. The orchestrator
  decides it, logs both passages and the choice, and the rest of the run goes on.
- **A new bug found during the run** (v0.3 met about sixty, DECISIONS 453-516). The bar is Louis's of 2026-11-06:
  - A bug a user meets as a wrong verdict, generated code that does not compile or computes a wrong value, **a
    translated function whose result differs from the evaluator's in any target** (bits, error code or `-0.0`
    included), a refused promised edit, a decoder that accepts what the spec refuses (or the reverse), a
    cross-target difference in a decoder's verdict or bytes, a hang or a compiler crash, is fixed in v0.4: a
    read-only recon locates it, then a new unit fixes it, failing test first, in the package's queue. Its ruling
    takes the next DECISIONS number when it changes the spec.
  - Anything else (a duplicated finding the total order merges, a shape no valid program has, memory growth, a
    message's wording, a span's column) is logged as owed in `meta/state.md`.
  - Either way, no unit fixes a bug outside its section on its own initiative: it reports, and the orchestrator
    decides.
- **Philosophy questions only go to Louis**, in a file under `meta/handoff/`. The run continues on everything the
  question does not block.
- **Four calls are flagged for Louis.** None blocks the run; each default is the design as written. The status file
  states them until he answers; an answer that changes one stops only the units it names.
  1. **The language version moves to `canon: "0.2"`, and compiler 0.4 reads only 0.2** (§21): v0.4 changes the meaning
     of existing `Float32` source, and SPEC §3.1 forbids reinterpreting older code, so every consumer edits one line of
     its `project.canon` (config-studio's test project through a handoff).
  2. **The lookup limit is 8,192 cells, read from the signature** (§6): `verdictOf` becomes translated (about 1 MB less
     generated code), and Resource's 65,375-cell `column` function is refused until rewritten (the reply carries the
     rewrite; the release's dry run patches it). Keeping 65,536 would leave `verdictOf` a 1 MB table.
  3. **libFuzzer is read as a toolchain feature, not a third-party dependency** (§15.2): `make fuzz-reader` is a release
     step, optional and skipped where clang lacks it, with an IMPLEMENTATION-PLAN §11 row.
  4. **Go takes a record parameter as `*R`**, an explicit amendment of ADR-0025's "by value in Go" (§5.2): eleven times
     cheaper for Resource's widest record, and the form every Go accessor already returns.
- **Philosophy questions** go in `meta/handoff/2026-11-08-louis-questions-v040.md` (written with this ADR), never
  blocking: an edit can never write a case value at a dependent position on a non-first branch (DECISIONS 378, 480;
  §20 row 64); a cap on a value's size to bound the verification of adversarial invalid values (DECISIONS 195; §17.4);
  and, as information, DECISIONS 366's limit on `@files` entries holding another package's record (§20 row 67), 470's
  parenthetical decided out (§18.5), and a bundler check needing a dev dependency (§20 row 39).
- **What a high-effort orchestrator still gets wrong** (v0.1.6 to v0.3):
  - accepting "it passed" without the log, or landing on a log whose last line looks fine but holds `exit=2`
    (v0.2, EN-TS; v0.3, `a7deb68e` landed after a red gate because the commit was not conditional on the exit line);
  - chaining the next cherry-pick after a failed guard with `;` (v0.2, OUT-PATH);
  - letting two builders touch one package, or two units touch one `internal/ir` file;
  - regenerating goldens without reading the diff;
  - forgetting the memory cap in a VERIFY line, or fuzzing at the default parallelism (v0.2: 19 of 28 fuzz targets
    OOM-killed);
  - telling Louis units run without checking `ListAgents`, or missing a finished builder whose handback was refused
    (v0.3, GEN-CPP-PARTS: done at 03:14, noticed at 10:24) — on every interim notice, run `ListAgents` and read the
    agent's task output file;
  - **starting a long job without a wake-up** (v0.3: the final run was started with a shell `&`, finished at 01:02,
    and nothing happened until 04:48). Every long command runs with `run_in_background: true` (or under Monitor),
    and while anything runs a heartbeat (CronCreate, at most every 45 minutes) is in place;
  - ruling against a DECISIONS item, an old one or one the run wrote hours earlier (v0.3: nine times);
  - redesigning when a test is inconvenient;
  - running a long gate for the first time at release (v0.2: progen-nightly found 15 classes and 2 crashers on the
    release day; v0.3: the first dry run found `canon test` at 305 s on Resource, two days before the tag) — §22.2's
    S4 runs the long gates and a Resource dry run in the middle of the run;
  - a builder adding a spec-rule citation to a txtar outside a harness directory, which turns
    `TestEveryAPIRuleHasATest` red (v0.3, RENAMEDEEP): such headers cite DECISIONS items only;
  - a builder reporting without running the audit (v0.3, WRITELOCK's landing refused by `err-compare`).

  §22.1 lists the rule against each.

## 1. Context and scope

- **Scope.** ADR-0025's ten items (Louis, 2026-10-31: formulas before binary data), each designed here from the code of
  `cbcd0eee` and measured on Sovereign's real project; the item ADR-0026 §19 gave v0.4 (TypeScript's per-file
  `CanonEvalError`) and the ones it left open (the reader's key orders, E34's `@text` reach, ungenerated annotations,
  E8005's default, foreign readers); every item v0.3's reply leaves owed; and every owed line of the v0.3 run, ruled one
  by one (§20), under the standing rule that every known bug is fixed as found.
- **What the research changed.**
  - **Item 9 found two existing gaps** (§3): generated Go fuses products into sums on arm64 and on amd64 v3, and GCC
    fuses one under its C++ defaults on FMA targets. The contract becomes one that holds by construction.
  - **More existing bugs** were found while planning, each fixed here under §0's bar:
    - translated recursion overflows Node's stack before the evaluator's limit, so its TypeScript conformance test fails
      (§4);
    - an unread `let` breaks generated C++ and TypeScript's warning promise (§4);
    - build-time `pow` gives different bits on different CPUs (§7);
    - three `Float32` defects (a stored value printed with binary32 digits, a translated call skipping a rounding,
      double-rounded literals) (§8);
    - a TypeScript literal past 2^53 silently rounded (§11);
    - a C++ conformance table that stops compiling past about 56,600 vectors (§12);
    - a C++ namespace segment named like a C library global (§3.6);
    - an open range wrapping past the largest `Int` (§18.6);
    - and, in the edit and owed sweeps, a layered edit that leaves `canon check` failing, dead Undos, unrepairable JSON
      tables, a missing `W4001`, a `ref` the checker refuses while inferring it, and amend paths that cannot reach a
      top-level keyed list's entry (§19, §20).
  - **Item 3's rule** is size-only and read from the signature, at 8,192 cells, so a function's class never moves when a
    body changes (§6). It refuses one Resource function (flagged, §0).
  - **Item 5** moves the language version to 0.2: it changes the meaning of existing source (§21, flagged).
  - **Performance stays debt, never a theme** (Louis's go of 2026-11-08): §17 proves three speed fixes equivalent, one of
    which removes about 72% of `canon check`'s CPU on Resource; the cache, parallel stages and partial re-check stay
    parked.
- **Release:** `v0.4.0`, language `canon: "0.2"` (§21, 568).
- **Robustness before speed (Louis, 2026-10-14) holds.** Every speed item is proven equivalent (identical findings,
  outputs, messages and step counts).
- **v0.4 is larger than v0.3's plan:** about a hundred units, because each construct reaches the checker, the evaluator,
  the IR and three generators; the debt units run beside the formulas' critical path (§22.6).

| # | Item | § | DECISIONS | Units (§22) |
|---|---|---|---|---|
| 1 | The floating-point contract by construction; Go's and GCC's fusion fixed; the evaluator host-independent; C library names in C++ namespaces | 3 | 517 (D-FPCONTRACT), 518 (D-FPEVAL), 519 (D-CPPCNAMES) | GO-FMA, EVAL-FMA, CPP-RT-FORMULAS, TESTKIT-CXX, FMA-SCAN, CPP-CNAMES |
| 2 | Control: `match`, `var`, bounded `for`, `break`/`continue`; `while` and recursion refused | 4 | 520 (D-CTLMATCH), 521 (D-CTLVAR), 522 (D-CTLFOR), 523 (D-CTLREC) | IR-CONTROL, IR-LOOPS, GO-CONTROL, CPP-CONTROL, TS-CONTROL, CONFORM-REFUSED, EX-CONTROL |
| 3 | Structured inputs and results: records, optionals, lists of scalars, variants; record results | 5 | 524 (D-STRUCTPARAM), 525 (D-OPTPARAM), 526 (D-LISTPARAM), 527 (D-RECRESULT), 528 (D-STRUCTVEC) | IR-SIG, IR-BODY, EVAL-STRUCT, CNF-STRUCT, GO-STRUCT, CPP-STRUCT, TS-STRUCT, EX-STRUCT, PROGEN-OPS |
| 4 | One rule for lookup versus translation; integer-parameter lookups; tables read by key | 6 | 529 (D-ONE-RULE), 530 (D-INTLOOKUP), 531 (D-KEYREAD) | LK-TYPES, LK-CHECK, LK-WIRE, LK-EVAL, LK-IR-CLASS, LK-IR-KEY, LK-CONFORM, LK-GO, LK-CPP, LK-TS, LK-EX |
| 5 | `sqrt` and `pow` with an `Int` exponent in translated code; build-time `pow` deterministic | 7 | 532 (D-POWINT), 533 (D-REALPOW) | EVAL-POW, CHECK-MATH, IR-MATH, GO-MATH, CPP-MATH, TS-MATH |
| 6 | `Float32` arithmetic is binary32 per operation | 8 | 534 (D-F32ARITH), 535 (D-F32BOUND), 536 (D-F32FIX) | F32-CHECK, F32-EVAL, F32-IR, F32-GO, F32-CPP, F32-TS, F32-CONFORM |
| 7 | Bit-operation builtins | 9 | 537 (D-BITS), 538 (D-BITS-TS) | EVAL-BITS, CHECK-MATH, IR-MATH, the `*-MATH` units, TS-BOUNDS32, EX-MATH |
| 8 | Floats, `Float32` and Durations in translated templates, every format spec | 10 | 539 (D-FPTEXT) | IR-TEMPLATES, GO-TEMPLATES, CPP-TEMPLATES, TS-TEMPLATES |
| 9 | `@ts(bigint)` fns; TypeScript-unsafe literals refused | 11 | 540 (D-TSBIGFN), 541 (D-TSLIT) | SYN-TSBIGFN, EVAL-TSBIG, IR-MATH, TS-BIG |
| 10 | Conformance: caps, the C++ table, operation edges and fusion vectors, three-target runs, the formula fuzzer | 12 | 542 (D-VECCAP), 543 (D-CPPCONFTABLE), 544 (D-OPEDGES), 545 (D-CONFRUN), 546 (D-FUZZFORMULAS) | CNF-CAP, CPP-CONF-TABLE, GOLDEN-CONF-RUN, FUZZ-CORE, CNF-EDGES, FUZZ-V04 |
| 11 | The acceptance package and the guide recipe | 13 | none | EX-FORMULAS, EX-GUIDE, BENCH-CONF |
| 12 | `CanonEvalError` across files | 14 | 547 (D-TSBRAND) | TS-BRAND |
| 13 | Reader key orders by node; the reader's libFuzzer target | 15 | 548 (D-ORDERNODE) | FUZZ-READER, READER-NODES |
| 14 | ADR-0026 §19's small items | 16 | 549 (D-E34TEXT), 550 (D-UNGENANN), 551 (D-PLANDEFAULT) | E34-TEXT, LINT-TEXTFIX, UNGEN-ANN, HINT-DEFAULT |
| 15 | The owed speed items | 17 | 552 (D-MAPINDEX), 553 (D-TESTRELEASE) | VALUE-MAPINDEX, TEST-RELEASE, IR-SHAREDWALK |
| 16 | The owed diagnostics and evaluator items | 18 | 554 (D-ENTRYSPAN), 555 (D-SOMECASE), 556 (D-LAYERCAUSE), 557 (D-LITKEY), 558 (D-COLLOUT), 559 (D-PARTSOUT), 560 (D-OPENRANGE) | EVAL-ENTRYSPAN, CHECK-SOMECASE, API-LAYERCAUSE, EVAL-LITKEY, CHK-COLLOUT, EVAL-OPENRANGE |
| 17 | The owed edit and layer items | 19 | 561 (D-RECHECKPLAIN), 562 (D-JSONREPAIR2) | RECHECK-PLAIN, EDIT-REFSBASE, EDIT-JSONREPAIR2, EDIT-DIRUNDO |
| 18 | Every owed line of the v0.3 run | 20 | 563 (D-AMENDHEAD), 564 (D-AMENDTABLEKEY), 565 (D-EMITOPTTWICE), 566 (D-DEFINEFAMILIES), 567 (D-REFAPPLIED) | SYN-AMENDHEAD, CHECK-REFAPPLIED, VERIFY-ASCOPYMARK, CHECK-FOLDBAG, CHECK-EMITOPTTWICE, CHECK-AMENDTABLEKEY, EDIT-QUOTEBUILTINS, PROJECT-QUOTEDKEY, IR-DEFINEFAMILIES, IR-REACHEDHINT; S1's wording; TIDY |
| 19 | The language version 0.2 | 21 | 568 (D-LANG02) | LANG-02 |
| 20 | The run and the release | 22, 23 | none | S0-S4, GUIDE, TIDY, CLEANUP, orchestrator |
| 21 | A C++ emit that writes only its defines header (Sovereign's ask 1) | 26.1 | 569 (D-CPPDEFINESONLY) | CHECK-DEFINESMODE, IR-CPPDEFINESONLY, CPP-DEFINESMODE, CNF-DEFINESMODE, BUILD-DEFINESMODE, EX-DEFINESONLY |
| 22 | A computed `@files` segment: a method of the entry (Sovereign's ask 4) | 26.2 | 570 (D-FILESMETHOD) | FILES-CHECK, FILES-EVAL, FILES-EDIT |

**Amended items** (S1 marks each "[amended by N]" or writes the in-place note its section gives): 200 and 206
(D-FUZZFORMULAS); 279 and 414 (D-TSBIGFN; 414 also by every new `E9001` variant, §4's note); 275 and 440 (D-E34TEXT);
289 (D-ONE-RULE); 365 (D-CTLMATCH, D-STRUCTPARAM); 399, 400 and 412 (D-F32BOUND); 422 and 452 (D-LANG02); 442
(D-PLANDEFAULT); 443 (D-UNGENANN); 446 (§20's S-5 citation); 449 (§20's S-7, D-TESTRELEASE); 450 and 484 (D-AMENDHEAD);
470 (D-COLLOUT); 481 (D-REFAPPLIED); 488 and 496 (§20's notes); 502 (D-PARTSOUT); 506 (D-RECHECKPLAIN, §19.2's note); 508
(D-JSONREPAIR2); 512 (D-LITKEY); 514 (D-LAYERCAUSE); 515 (D-TESTRELEASE); 516 (D-SOMECASE); 273, 466 and 474 (D-FILESMETHOD); 323,
356, 413, 429 and 442 (D-CPPDEFINESONLY, besides 442's D-PLANDEFAULT; it follows 403); TYP-11 (D-F32ARITH); CNF-03
(D-FPCONTRACT); TYP-11 and CNF-03 are requirement ids: their citing sentences change with the spec texts, and S1 writes no mark. D-ORDERNODE extends 431; D-TSBRAND follows 434. ADR-0025 is superseded; its item 2's "by value in Go"
is amended by D-STRUCTPARAM, its item 3's "(refined Int ranges count)" narrowed to package functions by D-ONE-RULE.

**Not in v0.4** (ADR-0025 §4, unchanged): real-exponent `pow`, exp, log and trig in translated code; `while`; binary data
(v0.5); runtime values in schema packages (v0.6).

## 2. What was measured first

Every number is from the measurement tree (`/var/tmp/canon-040-measure/`, the released canon 0.3.0 on Resource `3469dd0e`
and Source `e25e99d5`) or the planning probes, at load 6-37 (other passes ran beside): read the CPU and byte figures,
not the wall times.

| Measurement | Result | What it decided |
|---|---|---|
| The tree's build | 146 packages, 0 findings, 66 s, 2.36 GB peak | the base of every comparison |
| Sovereign's export fns | 318: 177 lookups, 126 precomputed, 15 translated; `verdictOf` 16,384 cells (781 KB of Go, 292 KB of TS); `column` 65,375 cells (98.2% nil, 724 KB of Go); 106 C++ constexpr lookups, all ≤ 1,000 cells | the lookup limit 8,192, read from the signature (§6) |
| Lookup bodies portable today | 9 of 177; about 60 refused only for `match` or a same-package key read | the class never depends on the body (§6) |
| Generated Go at `GOAMD64=v3` | its conformance fails (`refinedLit(x=0.4) = 0.7400000000000001`); fused on arm64, ppc64le, s390x, riscv64, loong64 | `float64(a * b)` in every product helper (§3) |
| GCC 15 at `-O2 -march=native` | a range-refined product fused on the main path | a `volatile` product, guards and a canary (§3) |
| Canon's own binary | 0 fused instructions in 13,872 functions (linux/arm64), 12,623 (darwin/arm64) | defence in depth and a release scan (§3.4) |
| Build-time fractional `pow` | 15,568 of 200,000 results differ between FMA and non-FMA runs of one amd64 binary | Canon's own `pow` in `math/big` (§7) |
| Translated recursion | Node overflows near 7,500 frames (the evaluator allows 10,000); a valid recursive fn's TS conformance fails; its build took 452 s for 9,017 vectors | recursion refused (§4) |
| `Float32` per operation on Sovereign | 0 output bytes changed (arithmetic, literals, tags); 3 C++ files with Option R's bounds; the legacy rarity line is binary32 per operation (binary64 differs on 1,855,309 of 33,000,000 inputs) | binary32 semantics and Option R (§8) |
| `Float32` defects | 3 (wire digits, call rounding, double-rounded literals); one makes a generated Go conformance test fail | fixed with §8 |
| TS literals past 2^53 | silently wrong results; the generated test cannot tell | `E8101` `literal` (§11) |
| Template text | the evaluator exact (0 mismatches over 1.18 M `.N` texts and 130,797 canonical ones); prototyped helpers 0 mismatches in three targets | every spec admitted, `E9005` retired (§10) |
| Captured vectors at scale | 5,000 calls give 110,020 vectors (4 MB per target; clang cannot compile the C++ past about 56,600 rows); 5,756 with the caps | the caps and the C++ table shape (§12) |
| A float legacy against binary64 | 130 of 5,000 captured vectors differ (`upgradedPrice(45, 9)`: 252 against 251) | the acceptance package and its guide recipe (§13) |
| `canon test` on Resource | 3.34-3.58 GB peak, 238-290 user-s; the test run's 1.0 GB live during the warning pass | release first (§17.2) |
| `x in m` over a copied map | 33,806 index rebuilds, 123 million keys hashed; `check` 170.5 → 48.5 user-s and `build` 140.9 → 57.0 with the index carried, outputs byte-identical | the carried key index (§17.1) |
| Stage E on shared values | six walks exponential on valid nested sharing (json emit, depth 26: 1.65 s, doubling) | each walk meets a container once (§17.3) |
| Exponential verification of invalid shared values | depth 20: out of memory at 3 GB; nothing in Sovereign | decided out (§17.4) |
| The TS brand | +312 bytes per file; repeated helper bytes 1.95% → 2.41% of the TS | the brand, no runtime module (§14) |
| Reader key orders by node | `ParseTextFile` with orders 1.35-1.58× faster; 0 differences over 406,418 inputs × 24 settings | orders by node (§15) |
| A layered edit's re-check | an accepted edit leaves plain `canon check` failing (`E4002` in the base) | the plain worlds re-checked (§19.1) |
| The language version | Resource: one line; 113 view models regenerate; 1,181 files in this repository (§21) | language 0.2, LANG-02 last (§21) |

## 3. The floating-point contract holds by construction; two existing gaps fixed first (DECISIONS D-FPCONTRACT, D-FPEVAL; amends CNF-03)

ADR-0025 item 9 asked to verify today's `Float` translation against CONFORMANCE §5 **first**, because it might hold an
existing gap. It does: two. This section comes first because every later float item stands on it. Probes ran with
Go 1.25.7, GCC 15.2.0, Clang 21.1.8 (libc++ 21.1.8) and Node 24.18 on Louis's AMD Ryzen AI 9 HX 370 (which has FMA), in
`/var/tmp/canon-040-plan/P6/` (`final/canon_runtime.h` is the assembled, tested runtime; `fma/formulas/formulas.canon`
the fusion fixture; `canary/`, `guards/`, `prag/`, `fc/` the compiler probes). §12's research confirmed the Go gap
independently (`/var/tmp/canon-040-plan/P7/gofma/`).

1. **Today's generated Go is not exact: it fuses products into sums.** CONFORMANCE §5's "Go and JavaScript already comply" (`spec/CONFORMANCE.md:225`) is false for Go.
   - Every rt helper is a one-liner `CheckFloat(a op b)`. Go's FMA rewrite rules have no single-use guard, so after inlining the NaN/Inf check on the product does not stop fusion.
   - Fused on: arm64, ppc64le, s390x, riscv64, loong64, and amd64 with `GOAMD64=v3` [probe].
   - The generated conformance test fails natively at `GOAMD64=v3`: `refinedLit(x=0.4) = 0.7400000000000001, canon says 0.74`, and `refinedLevel(level=149) = 15.600000000000001, canon says 15.6` [probe].
   - **Fix:** `MulFloat` returns `CheckFloat(float64(a * b))`. The Go spec forbids fusing an explicitly converted product. Measured: 0 fused instructions on every architecture, and all conformance passes [probe].
2. **Today's generated C++ is not exact under GCC's defaults on FMA targets.**
   - GCC fuses across statements in C++ by default (even with `-std=c++17 -pedantic`).
   - Today it only fuses where it can prove the product's check redundant. That happens on the main path for a range-refined operand: `refinedLit(x=0.4) = 0.7400000000000001` under `g++ -O2 -march=native` [probe].
   - Clang 21 never fused the helpers, even at `-ffp-contract=fast`, but that rests on optimizer heuristics [probe].
   - MSVC 2019 (inside CODEGEN §9's floor of 19.20) contracts under `/fp:precise` [reading, Microsoft docs].
   - Pragmas cannot fix this (§3.2).
   - **Fix by construction:**
     - a `volatile` product;
     - Clang's `#pragma float_control(precise, on)` around the helpers;
     - `#error` on every relaxation a compiler announces;
     - a run-time canary called by every C++ conformance run.
   - All of it was verified together in one assembled header (§3.2).
3. **Today's conformance vectors cannot detect fusion.**
   - In simulation, §6.2's candidates expose fusion in 0 vectors for each of 6 formula shapes [probe].
   - In the real Go run at v3, 12 of 13 functions pass while fused.
   - So prevention must be by construction; vectors are not the defence.
4. **Evaluator (coordinator's question).** Canon's own code has **0 fused instructions** on linux/arm64 (13,872 functions) and on darwin/arm64 (12,623 functions), whole binary [probe].
   - The eval, check and conform packages also show 0 for amd64 v3 (12,319 functions) [probe].
   - The reason is structural: one IEEE operation per call on boxed values.
   - The only host-dependent path is `math.Pow`, through `math.Log`/`Exp`. This is P4's (D-REALPOW), and my `log` probe corroborates it.
   - Recommended: a defence-in-depth `float64(a * b)`, a determinism rule, and a release-gate scan (§3.4).

### 3.1 Go fuses products into sums today

#### Facts
- [reading] **The helpers.**
  - `internal/gen/go/runtime/rt.go.txt:240-250` defines `CheckFloat` (NaN/Inf → E4104), then `AddFloat`/`SubFloat`/`MulFloat`/`DivFloat(a, b) { return CheckFloat(a op b) }`.
  - gen/go writes each Canon operation as one rt call (`internal/gen/go/pure_expr.go` `binary` → `opHelper`), for example `rt.AddFloat(rt.MulFloat(a, b), c)`.
- [reading] **The fusion rules (Go 1.25.7)** match a multiply feeding an add or subtract with **no single-use condition**:
  - `ARM64.rules:1821-1832`;
  - `PPC64.rules:993-994`;
  - `S390X.rules:1260-1261`;
  - `RISCV64.rules:821-823`;
  - `LOONG64.rules:764-775`;
  - `AMD64.rules:1543`, only when `GOAMD64 >= 3`.
  - `useFMA` (`ssa/func.go:834`) is true unless the debug hash is set.
- [reading] **The Go spec** (`go_spec.html:5046-5070`): "An implementation may combine multiple floating-point operations into a single fused operation, possibly across statements … An explicit floating-point type conversion rounds to the precision of the target type, preventing fusion that would discard that rounding." `t = x*y; r = t + z` may fuse; `r = float64(x*y) + z` may not.
- [reading] **How the compiler implements it.**
  - `typecheck/expr.go:365-372` keeps a same-type float conversion as OCONV ("Floating point casts imply rounding and so the conversion must be kept").
  - `ssagen/ssa.go:2628` maps it to `OpRound64F`.
  - That lowers to the zero-width `LoweredRound64F` (`AMD64.rules:173`, `ARM64.rules:256-257`, and the same for PPC64, S390X, RISCV64, LOONG64). No fusion rule matches through it.
- [probe] **Fixture.** A scratch package of translated product-into-sum formulas, generated by canon 0.3.0 (`/var/tmp/canon-040-plan/P6/fma/formulas/formulas.canon`):
  - `mulAdd`, `mulSub`, `subMul`, `det`, `lerp`, `scaled`, `refined` (Float ranges), `viaLet`;
  - `bonus` (`Float(level)*0.05+1.0`), `area`, `refinedLit`, `refinedLevel` (`Int(1..=150)`), `ratio` (`a/b*k+0.5` on Durations).
- [probe] **`-gcflags=-S`, 8-formula set:**

  | Target | Fused | Instructions |
  |---|---|---|
  | arm64 | 8/8 | FMADDD, FMSUBD, FNMSUBD |
  | ppc64le | 7/8 | FMADD, FMSUB |
  | s390x | 7/8 | FMADD, FMSUB |
  | riscv64 | 8/8 | FMADDD, FMSUBD, FNMSUBD |
  | amd64 GOAMD64=v3 | 5/8 | VFMADD231SD; amd64 has no subtract rule |
  | amd64 v1 | 0 | — |

  loong64, on the 13-formula set: 13 fused instructions across 10+ functions.
- [probe] **Behaviour, natively at GOAMD64=v3:**
  - The generated conformance test **fails**: `refinedLit(x=0.4) = 0.7400000000000001 [], canon says 0.74 []` and `refinedLevel(level=149) = 15.600000000000001 [], canon says 15.6 []` (and 150).
  - Before the 0.4 test call was added, 12 of 13 functions passed while fused.
  - At v1, everything passes.
- [probe] **The fix**, `func MulFloat(a, b float64) float64 { return CheckFloat(float64(a * b)) }`:
  - 0 fused instructions on arm64, ppc64le, s390x, riscv64 and amd64 v3 (8 formulas), and on arm64, loong64 and amd64 v3 (13 formulas);
  - the conformance test passes at v3.
- [probe] **Sovereign today:** the measurement tree's generated code holds no `rt.*Float` arithmetic call (0 occurrences), so the gap is latent.

#### Problem
The NaN/Inf check does not stop fusion: the rules match `FADDD c (FMULD a b)` whatever other uses the product has. Every Go consumer on Apple silicon, an arm64 server or a v3 build computes different bits from the evaluator.

#### Decision
- Every rt helper that multiplies rounds its product with an explicit conversion before any other use: `CheckFloat(float64(a * b))`.
- Item 5's `F32` helpers (§8.4) round theirs the same way, `float64(float64(a) * float64(b))`, before `Float32Of` narrows it.
- Only products need it, because every FMA instruction needs a visible multiply.
- Rejected:
  - a conversion in Add/Sub/Div: nothing to fuse there;
  - `//go:noinline` on `MulFloat`: a call per product, and it blocks fusion only by implementation detail, not by spec;
  - a build flag: Go has none, and the consumer chooses GOARCH and GOAMD64.

#### Code
- `internal/gen/go/runtime/rt.go.txt:249`: one line plus a one-line comment:
  `// The conversion rounds the product, so the compiler cannot fuse it into a later sum (CONFORMANCE.md §5).`
- 47 `rt.go` golden copies regenerate.

#### Tests (unit GO-FMA)
- `TestTranslatedFloatNeverFuses` (internal/gen/go):
  - generate the fixture above;
  - build a temp module with a `main` calling each function, for linux/arm64 and linux/amd64 GOAMD64=v3;
  - run `go tool objdump -s '<fixture pkg>|/rt\.'` (cache-proof, unlike `-S`);
  - fail on `FMADD[DS]|FMSUB[DS]|FNMADD[DS]|FNMSUB[DS]|VFMADD|VFMSUB|VFNMADD|VFNMSUB`.
  - Fails today (8 functions on arm64). Cites CONFORMANCE §5, CNF-03.
- The same fixture's conformance run with `GOAMD64=v3`, skipped when the CPU lacks v3. Fails today on `refinedLit(0.4)` and `refinedLevel(149)`.

---


### 3.2 C++: fusion under GCC defaults, and self-protection that holds whatever the flags

#### Facts
- [reading] **The helpers.** `internal/gen/cpp/runtime/canon_runtime.h.txt:150-161`: `CheckFloat` uses `!std::isfinite`, and `AddFloat`/`MulFloat`… are `CheckFloat(a op b)`. CODEGEN §7.4 holds the header verbatim (`spec/CODEGEN.md:2327`, 2337; DECISIONS 415, pinned by `TestHeaderIsTheSpecs`).
- [probe] **Fused instructions (`vfmadd`/`vfmsub`/`vfnmadd`/`vfnmsub`) in the pure functions:**

  | Compiler and flags | Result |
  |---|---|
  | g++ -O2, default x86-64 | none |
  | g++ -O2 / -O3 `-march=x86-64-v3` (also `-std=c++17 -pedantic`; GCC's ISO→off rule is C-only) | MulAdd, MulSub, SubMul, Det, Lerp, ViaLet fused, all after a handler returned 0.0 (exact product, harmless); **RefinedLit fused on the main path** (`vfmadd132sd`) |
  | g++ `-ffp-contract=off` / `=on` | none |
  | clang++ -O2 / -O3, default or `-march=x86-64-v3`, also `-ffp-contract=fast` | none |
  | `-Ofast`, either compiler | everything fused (finite-math deletes the checks) |

  The RefinedLit fusion happens because GCC's float range analysis proves `x*1.1` finite after `CheckFloatArg` and `CheckFloatRange`, deletes the check, and fuses.
- [probe] **Behaviour.** With a test call `refinedLit(0.4)`, the C++ conformance test fails under `g++ -O2|-O3 -march=native`: `formulas: refinedLit(x=0.40000000000000002) = 0.7400000000000001 [], canon says 0.73999999999999999 []`.
- [probe] **FMA-sensitive inputs are common:** 46 of 150 levels differ for `Float(level)*0.1+0.7`, and 323 of the integers 1..1000 differ for `x*1.1+0.3`.
- [reading] **MSVC** (learn.microsoft.com /fp, fp_contract and predefined-macros pages):
  - VS 2019 and earlier: "Floating-point contractions may be generated under /fp:precise".
  - VS 2022 17.0 changed the default to `fp_contract(off)`; `/fp:contract` is new in VS 2022; `/fp:fast` enables it.
  - `_M_FP_CONTRACT` (VS 2022+) is defined for `/fp:contract` or `/fp:fast`; `_M_FP_FAST` for `/fp:fast`.
  - `_M_IX86_FP` is 0, 1 or 2 for `/arch:IA32`, SSE and SSE2+ (the default).
- [probe] **Pragmas.**
  - GCC 15 ignores `#pragma STDC FP_CONTRACT OFF` and `#pragma clang fp contract(off)`. It warns `-Wunknown-pragmas` for each, which breaks CODEGEN §9's warning-free rule, and still fuses.
  - Clang 21 honours both by default and under `-ffp-contract=fast-honor-pragmas`, **but not under `-ffp-contract=fast`** (a raw `a*b+c` still fused twice), as documented.
  - `#pragma GCC optimize("fp-contract=off")` stops fusion but **blocks inlining** of every function in its region into callers outside it (`consumer` tail-called `formula`). Clang ignores it with a warning, and GCC documents the optimize attribute as not for production.
- [probe] **Predefined macros.**
  - GCC: `-ffast-math`/`-Ofast` define `__FAST_MATH__`, `__FINITE_MATH_ONLY__ 1`, `__ASSOCIATIVE_MATH__`, `__RECIPROCAL_MATH__`, `__NO_SIGNED_ZEROS__` and `__NO_TRAPPING_MATH__`.
  - GCC: `-funsafe-math-optimizations` defines `__ASSOCIATIVE_MATH__`, `__RECIPROCAL_MATH__` and `__NO_SIGNED_ZEROS__` (no `__FAST_MATH__`). `-freciprocal-math` defines `__RECIPROCAL_MATH__`; `-fno-signed-zeros` defines `__NO_SIGNED_ZEROS__`; `-ffinite-math-only` defines `__FINITE_MATH_ONLY__ 1`.
  - GCC: `-m32` or `-mfpmath=387` give `__FLT_EVAL_METHOD__ 2`. `-ffp-contract=*` defines nothing.
  - Clang: only `__FAST_MATH__` and `__FINITE_MATH_ONLY__`. Its piecemeal flags define nothing.
  - **No compiler exposes its contraction mode.**
- [probe] **Clang's `#pragma float_control(precise, on, push)` … `pop`** around the helper definitions keeps them IEEE **after inlining** into code built with `-freciprocal-math`, `-fno-signed-zeros`, `-fassociative-math` or `-funsafe-math-optimizations`: `divsd` stays, `x+0.0` stays, nothing is reassociated. It is warning-free at `-Wpedantic -Werror` inside namespaces. GCC warns on it, so it needs `#if defined(__clang__)`.
- [probe] **`volatile` product.** 0 fused instructions in all 24 builds tried (GCC and Clang × `-O2`/`-O3` × default, v3 or native × contraction on, off or fast, plus `-Ofast`). Conformance passes at the fusing flags, with no warnings at `-Wall -Wextra -Wpedantic -Werror`.
- [probe] **The assembled final header** (`/var/tmp/canon-040-plan/P6/final/canon_runtime.h`, 555 lines, up from 403) passes the fixture's conformance, canary included, with 0 failures under:
  - g++ `-O2`; `-O2`/`-O3 -march=native`; `-std=c++20 -O2 -march=x86-64-v3`;
  - clang++ `-O2 -march=native -ffp-contract=fast`; with `-stdlib=libc++`.
- [probe] **The canary on that header:**
  - reports FTZ/DAZ set through MXCSR ("subnormal numbers are flushed to zero");
  - reports `fesetround(FE_UPWARD)` ("rounding is not to nearest, ties to even");
  - with today's header under GCC FMA builds, reports "a product is fused into a sum";
  - **with clang++ `-funsafe-math-optimizations`**, which defines no macro and passes the guards, the program starts with FTZ/DAZ set: the canary reported it, and 14 subnormal vectors failed. A run-time check is the only thing that catches this.
- [probe] **The guards** compile at every normal flag set, including `-march=x86-64-v3` and `-ffp-contract=fast`.
  - GCC stops on `-ffast-math`, `-Ofast`, `-ffinite-math-only`, `-funsafe-math-optimizations`, `-fassociative-math…`, `-freciprocal-math`, `-fno-signed-zeros` and `-mfpmath=387`.
  - Clang stops on `-ffast-math`, `-Ofast` and `-ffinite-math-only`.
  - `-fno-math-errno` and `-frounding-math` compile.
- [reading] **Sovereign's flags.**
  - Linux preset: clang++ Release (CMake's `-O3 -DNDEBUG`), C++20, `-Wall -Wextra -Wno-unused-parameter -Wno-unknown-pragmas -Werror`, `-g -fno-omit-frame-pointer`, with no `-march`, fast-math or `-ffp-contract` (`Source/CMakePresets.json:54-69`; `Source/cmake/SovereignLinux.cmake:205,216,247,277`).
  - MSVC: Release flags `/Zi` only (so `/Od`); Neuz `/O2 /Ob2`; no `/fp`, no `/arch` (`Source/CMakeLists.txt:166-172,360,476`).
  - win-cross: clang-cl (`CMakePresets.json:37-53`).
  - realdata-compile: `clang++ -O3 -g -std=c++20 -Wall -Wextra -Werror -c`, compile only (`tools/realdata-compile.sh:7,75`).
  - **Source neither compiles nor calls any `*_conformance.gen.cpp` / `Run<P>Conformance`** (grep: only the generated files).
- [reading] **Canon's own C++ tests** compile at `-std=c++17 … -ffp-contract=off -O1` (`internal/testkit/cxx/constants.go:55`), so they never exercise fusion.

#### Problem
- The helper shape protects only heuristically: Clang's one-use and per-block limits, and GCC only while the product's check survives.
- Detection cannot cover contraction (no macro exists), and pragmas fail under Clang's `-ffp-contract=fast` and in GCC.
- MSVC 2019 contracts under the documented `/fp:precise`.
- Run-time FTZ/DAZ and rounding modes are invisible at compile time.

#### Decision (one design, holds whatever the flags)
1. **`volatile` product.** `MulFloat`, and every future product helper (item 5's `MulF32`, item 4's `PowFloat`, §9.5), stores its product in a `volatile` local before any other use.
2. **`#pragma float_control(precise, on, push)`** under `#if defined(__clang__)`, at the start of the `rt_v1_<stamp>` namespace body, with `pop` at its end. This neutralises Clang's unannounced relaxations (clang-cl included).
3. **`#error` guards** after the includes:
   - `__FAST_MATH__`;
   - `__FINITE_MATH_ONLY__` when nonzero;
   - `__ASSOCIATIVE_MATH__`, `__RECIPROCAL_MATH__`, `__NO_SIGNED_ZEROS__`;
   - `_M_FP_FAST`;
   - `FLT_EVAL_METHOD` outside {0, 1};
   - `_M_IX86_FP < 2`.

   1 is allowed because for `+ − × ÷ √`, evaluating float in double then rounding at the helper's return is innocuous (53 ≥ 2·24+2), and double operations stay double.
4. **`canon::FloatEnvironmentFault()`**, a run-time canary.
   - It checks rounding first, then subnormals, then fusion (the order avoids a misleading message under upward rounding).
   - Every C++ `Run<P>Conformance` calls it after installing the capture handler. A fault is one failure, printed `<package>: float environment: <fault>`.
5. **Contraction flags become free.** `-ffp-contract` and `/fp:contract` are no longer requirements; CONFORMANCE §5 lists what is forbidden, and what is refused or detected.

Rejected:
- STDC pragma: GCC ignores it and warns.
- `#pragma clang fp contract(off)`: overridden by `-ffp-contract=fast`.
- `#pragma GCC optimize`: blocks inlining, documented as not for production, ignored by Clang.
- Per-architecture inline-asm register barriers: no MSVC x64 inline asm, and one constraint per architecture.
- `__builtin_assoc_barrier` / `__arithmetic_fence`: contraction not documented, or x86-only.
- `noinline` products: a call per product.
- Keeping "build with `-ffp-contract=off`": undetectable; GCC's C++ default violates it; Sovereign does not pass it.

#### Code (exact runtime text; verified assembled; lands with CODEGEN §7.4 byte for byte)
**Includes:** add `#include <cfloat>` and `#include <charconv>` between `<atomic>` and `<cmath>`.

**After `#include <vector>`:**
```cpp
// Float exactness (CONFORMANCE.md §5): a build option that relaxes IEEE arithmetic changes results.
#if defined(__FAST_MATH__) || (defined(__FINITE_MATH_ONLY__) && __FINITE_MATH_ONLY__) || \
    defined(__ASSOCIATIVE_MATH__) || defined(__RECIPROCAL_MATH__) || defined(__NO_SIGNED_ZEROS__) || \
    defined(_M_FP_FAST)
#error "canon: generated code needs IEEE floating point (CONFORMANCE.md, Float exactness): build it without -ffast-math, -Ofast, -funsafe-math-optimizations, -ffinite-math-only, -fassociative-math, -freciprocal-math, -fno-signed-zeros or /fp:fast"
#endif
#if (defined(FLT_EVAL_METHOD) && (FLT_EVAL_METHOD < 0 || FLT_EVAL_METHOD > 1)) || (defined(_M_IX86_FP) && _M_IX86_FP < 2)
#error "canon: generated code needs double arithmetic without excess precision (CONFORMANCE.md, Float exactness): on 32-bit x86, build with -msse2 -mfpmath=sse or /arch:SSE2"
#endif
```
The `#error` strings stay ASCII to avoid MSVC C4819 on non-UTF-8 code pages.

**First lines inside `inline namespace rt_v1_@CANON_STAMP@ {`:**
```cpp
#if defined(__clang__)
#pragma float_control(precise, on, push)  // CONFORMANCE.md §5: no unannounced relaxation reaches these helpers
#endif
```
**Last lines before its closing brace:**
```cpp
#if defined(__clang__)
#pragma float_control(pop)
#endif
```

**`MulFloat` (replaces line 160):**
```cpp
/// The product is stored before any other use, so no compiler or flag can fuse it into a sum (CONFORMANCE.md §5).
inline double MulFloat(double a, double b) {
    volatile double product = a * b;
    return CheckFloat(product);
}
```

**After `CheckFloatArg`:**
```cpp
/// The first way the floating-point environment of this program breaks Canon's exactness (CONFORMANCE.md §5), or
/// nullptr. Every C++ conformance run calls it first.
inline const char* FloatEnvironmentFault() {
    volatile double one = 1.0, halfUlp = 0x1p-53, threeQuarterUlp = 0x1.8p-53, smallest = 0x1p-1074, x = 0.4;
    if (one + halfUlp != 1.0 || one + threeQuarterUlp != 0x1.0000000000001p0) return "rounding is not to nearest, ties to even";
    if (smallest * 2.0 == 0.0) return "subnormal numbers are flushed to zero";
    // A parameter's entry checks, then a product into a sum: the shape a compiler most readily fuses.
    if (AddFloat(MulFloat(CheckFloatRange(CheckFloatArg(x), 0.0, 100.0), 1.1), 0.3) != 0.74) return "a product is fused into a sum";
    return nullptr;
}
```
The template-text section follows in §10.

**Generator** (`internal/gen/cpp/conformance.go`, `Run<P>Conformance`), right after `SetEvalErrorHandler(&Capture)`:
```cpp
    if (const char* fault = canon::FloatEnvironmentFault()) {
        std::fprintf(stderr, "<package>: float environment: %s\n", fault);
        ++failures;
    }
```

**Stamp** (DECISIONS 436): one runtime unit, CPP-RT-FORMULAS, lands every formula edit of `canon_runtime.h`, both the floating-point ones and the text helpers, so the 54 `canon_runtime.h` golden copies move once for all of them; READER-NODES (§15) moves them a second time, since DECISIONS 436 hashes both header texts into the stamp. No `.gen.h`/`.gen.cpp` changes from this item. The 6 C++ conformance goldens gain the canary block.

#### Tests (units CPP-RT-FORMULAS and CPP-TEMPLATES)
- **Guard compile tests** (cppruntime): each flag set above, compiled `-fsyntax-only` against the header, gives the `#error` text; the defaults compile. Fails today (no guards).
- **Asm scan** (cpp): compile the fixture's pure functions to `-S` with `g++ -O2 -march=x86-64-v3` and `clang++ -O2 -march=x86-64-v3 -ffp-contract=fast`, and fail on `vfmadd|vfmsub|vfnmadd|vfnmsub`. Deterministic; needs no FMA CPU. Fails today (RefinedLit, Lerp…).
- **Canary negatives** (x86 only): a driver sets MXCSR `|= 0x8040`, or `fesetround(FE_UPWARD)`, then calls the canary and expects the two messages. On the unfixed `MulFloat`, a `g++ -O2 -march=x86-64-v3` build expects "a product is fused into a sum". That fails today because the function does not exist.
- **Conformance matrix** (cpp): the fixture with `refinedLit(0.4)` built at the exactness flags and run when `/proc/cpuinfo` has fma and avx2. Fails today.

---


### 3.3 TypeScript never fuses; conformance vectors are not the defence

#### Facts
- [reading] ECMA-262 rounds each Number operation (Number::add, ::multiply: roundTiesToEven). An engine may not fuse.
- [probe] node v24.18.0 with TurboFan-optimised `a*b+c` and `canonF(canonF(a*b)+c)` gives 0 for the witness a=1+2⁻²⁷, b=1−2⁻²⁷, c=−1. Fused would be −2⁻⁵⁴. A 10⁷-iteration loop sum is also 0.
- [reading] Conformance runs: Go through `go test` in the generated package; C++ through the consumer's suite (`Run<P>Conformance`, CONFORMANCE §7.1); TS through `node --test`.
- [reading] Sovereign:
  - Source runs none of the C++ ones.
  - monitoring has `test:canon` (node `--test` on `*.conformance.test.ts`).
  - admin, website, trello and wiki web run only `vitest run`, so the node:test files are probably not run.
- [probe] Simulation of §6.2/§6.3 Float candidates plus one test call, counting FMA-sensitive vectors (`/var/tmp/canon-040-plan/P6/vecsim/main.go`):

  | Shape | Today | + {0.1, 1/3} | + {0.1, 1/3, 0.7, 1.1, 1+2⁻⁵², 1−2⁻⁵³} |
  |---|---|---|---|
  | a·b+c | 0/122 | 1/170 | 12/290 |
  | a·b−c·d | 0/242 | 5/338 | 43/578 |
  | x·1.1+0.3 | 0/12 | 1/14 | 1/18 |
  | lerp | 0/221 | 2/313 | 36/545 |
  | a·a+b·b | 0/122 | 2/170 | 6/290 |
  | x·k+y (self constants) | 0/12 | 0/14 | 0/18 |

#### Decision
- Vectors are **not** the fusion defence. Add no FMA-specific candidates. P7 owns the candidate set; the measurement shows extra inexact candidates give no guarantee and multiply the vector count.
- The defence is:
  - Q1/Q2's construction;
  - the formula-independent C++ canary, which proves the barrier and the environment at the consumer's flags;
  - Canon's own asm scans.
- Rejected: a per-formula FMA witness search (it needs an evaluator "fused mode", and which product a compiler fuses is ambiguous); fixed inexact candidates (measured as unreliable).


**This ADR's ruling beside it:** §12's fusion vectors (§6.3.1 of CONFORMANCE) stay, as a cheap extra detector: for each
`x*y+z`, `z+x*y`, `x*y-z` or `z-x*y` whose `x`, `y` and `z` are declared parameters, a fusion vector returns `0`
when products are rounded and `2^-60` (binary64) or `2^-26` (binary32) under contraction (§12's probe, on g++, clang++
and Go v3). They are not the defence; the construction above is.

### 3.4 The evaluator's own floats do not depend on the host (D-FPEVAL)

#### Facts
- [probe] **Whole binary.** `cmd/canon` cross-built as `make dist` builds it (`CGO_ENABLED=0 -trimpath`):
  - linux/arm64: **0 fused instructions in 13,872 canonlang functions**;
  - darwin/arm64: **0 in 12,623**.
  - `make dist` targets: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64 (`Makefile:304`), all at the default GOAMD64=v1.
- [probe] **Package scan.** `-gcflags=-S` over `./internal/eval/... ./internal/check/... ./internal/conform/...` with all internal dependencies, for darwin/arm64 and linux/amd64 GOAMD64=v3: **0 fused instructions in 12,319 functions**. `std.floatArith` keeps separate `FMULD`/`FADDD` and `MULSD`/`ADDSD`.
- [probe] **The binary's only fused instructions are in Go's standard library and runtime**:
  - `math.log` (10, pure Go on arm64), `math.archExp` (asm), `math.pow` (1), `math.log2`;
  - `math/rand`, the GC pacer;
  - `go/constant.floatVal.String`: linked only through `go/types`, which canon uses solely for `Universe.Lookup` (`internal/gen/go/translated.go:108`), so it is off every output path.
- [reading] **Why the evaluator cannot fuse today.**
  - Each Canon operation is one call of `std.Arith` → `floatArith` (`internal/eval/std/arith.go:15-27`, `94-103`): one IEEE operation per switch case, on boxed `value.Float` operands.
  - `floatResult` (`:106-112`) boxes the result into a new `*value.Float` before any other operation reads it, so no multiply feeds an add inside one Go function's SSA.
  - TS mode (`tsmode.go:105-107`) multiplies int64.
  - Float32 storage is a conversion (`store.go:109`).
  - Candidate generation (`conform/candidates.go:140,167`) converts and uses Nextafter, with no products.
  - This holds by the interpreter's shape only.
- [probe, corroborates D-REALPOW] **`math.Pow` is not host-independent.** `internal/eval/std/math.go:154` calls `math.Pow`, which uses `Exp(y·Log(x))` for fractional exponents.
  - Go's pure-Go `log` (what arm64, ppc64le and riscv64 run) differs from amd64's assembly `math.Log` on 996 of 1,999,018 random inputs (1,018 when fused, as on arm64).
  - `exp(y·log x)` then differed in 19 of 200,000 cases (x∈[1,1001], y∈[0,1)).
  - Resource's only `pow` (`Config/ui/wndStyle.canon:27`, `pow(16.0, Float(digits))`) has an integral exponent, which takes `math.Pow`'s exact multiply path: no Sovereign impact today.

#### Problem
No fusion today, but nothing *forbids* it. A future builtin (a lerp), a constant folder evaluating `a*b+c` in one function, or item 5's Float32 arithmetic written as one expression would make build outputs and conformance expectations differ between a Mac (arm64) and Linux (amd64). That is a DOCTRINE §5 determinism bug, and no test would see it: CI runs amd64 v1, and there is no arm64 runner and no qemu.

#### Decision
- **Defence in depth** (unit EVAL-FMA): `floatArith`'s `OpMul` returns `float64(a * b)`, with the comment "an explicit conversion forbids fusing the product into a later sum (CONFORMANCE.md §5)". Item 5's Float32 path uses `float32(a * b)`.
- **Rule:**
  - DOCTRINE §5's first sentence gains "the host's CPU" ("No output depends on map order, …, the environment, the host's CPU or the checkout path"). DOCTRINE is at its 80-line cap, so reflow within it.
  - `.claude/rules/go.md` §4 (69 lines) gains: "- A Canon `Float` never depends on the host: Go that computes one writes `float64(a * b)` (`float32` for `Float32`) for every product, since the Go spec lets arm64 and amd64 v3 fuse an unconverted one (CONFORMANCE.md §5), and calls no `math` function whose bits differ by CPU (STDLIB §2.2's own algorithms, D-REALPOW)."
- **Test:** a release-gate scan, `tools/fma-scan.sh` and `make fma-scan`, run at the release (§23 step 2).
  - It cross-builds `cmd/canon` for linux/arm64, darwin/arm64 and linux/amd64 GOAMD64=v3, runs `go tool objdump`, and fails on `FMADD[DS]|FMSUB[DS]|FNMADD[DS]|FNMSUB[DS]|VFMADD|VFMSUB|VFNMADD|VFNMSUB` in any `github.com/fantasim/canonlang` symbol.
  - Measured cost: about 3–4 min per target cold, about 15 s for objdump. That is too heavy for `make check`, which runs `go test ./...` without `-short`.
  - A pinned-bits corpus under qemu is not possible here (no qemu, no arm64 CI).
  - Required in-suite pin (EVAL-FMA): `internal/eval/std` `TestFloatArithNeverFuses`, gated on `CANON_FMA_SCAN=1` and run by `make fma-scan`. It runs `go test -c` for linux/arm64 and scans with objdump, and passes before and after by design. To prove it can fail, add a temporary `func mulAdd(a, b, c float64) float64 { return a*b + c }` held in a package variable.
- **DECISIONS D-FPEVAL:** "**The evaluator's Float results do not depend on the host (DOCTRINE §5; CONFORMANCE.md §1).** Go code that computes a Canon `Float` or `Float32` result rounds every product with an explicit `float64(…)`/`float32(…)` conversion before any other use, and calls no `math` function whose result differs by architecture or CPU (D-REALPOW). A release gate cross-builds `cmd/canon` for linux/arm64, darwin/arm64 and amd64 v3 and fails on any fused multiply-add in Canon's own code. Reason: v0.4 research P6: none fuses today (0 of 13,872 functions on linux/arm64, 0 of 12,623 on darwin/arm64), by the interpreter's shape alone."


The evaluator's one host-dependent path, `math.Pow`, is §7's D-REALPOW (this research corroborates it: Go's pure-Go
`log`, which arm64 runs, differs from amd64's assembly `math.Log` on 996 of 1,999,018 inputs).

### 3.5 Two more contract items, ruled

- **Float division by zero.** `DivFloat` divides and then checks the result, so `x / 0.0` is `E4104` in every target.
  In C++ the division itself is undefined behaviour by the standard ([expr.mul]/4), even though IEEE platforms give an
  infinity. `canon::DivFloat` and Go's `rt.DivFloat` test `b == 0.0` first and signal `E4104` before dividing: the same
  observable result, with no undefined behaviour (and §8's `DivF32` does the same). Rides with GO-FMA and CPP-RT-FORMULAS.
- **Decimal float literals in C++.** The standard leaves the rounding of a decimal literal to the implementation
  ([lex.fcon]); GCC, Clang and MSVC round correctly, and every literal reaches the conformance vectors. Decided: keep
  decimal literals (hexadecimal ones would be exact but unreadable to the humans who read generated code, DECISIONS 274);
  CONFORMANCE §5's sentence "All three compilers read decimal literals correctly rounded" stays, and the canary's
  constants are hexadecimal.

### 3.6 A C++ namespace segment named like a C library global (CPP-CNAMES, D-CPPCNAMES)

- [probe] A package whose C++ namespace has a segment named like a global of the C standard library (`fma::gen`) gives
  generated C++ that does not compile ("redefinition of 'fma' as different kind of symbol"), and canon accepts it.
- That is generated code that does not compile, a bug under §0's bar: fixed in v0.4.
- **Ruling:** only the outermost segment of a C++ namespace can clash with a C global (a nested namespace's region is its
  parent). An `emit cpp` namespace, written or defaulted from the package path, whose first segment is a name the C
  library headers generated C++ includes declare at global scope is `E8009` `cName`; a nested segment is free. The check
  joins the namespace checks `internal/check` already makes (`emit.go:118-130,181-198`, `E8009` `namespace` and
  `reservedNamespace`, owned by CODEGEN §2.1), with the names as a table in `internal/check/tables.go`.
- > D-CPPCNAMES. **The outermost segment of a C++ namespace never names a global of the C library (CODEGEN.md §2.1; ERRORS.md E8009).** An `emit cpp` namespace, written or defaulted from the package path, whose first segment is a name the C library headers generated C++ includes declare at global scope (CODEGEN.md §2.1's list: the C++17 synopses of `<cmath>`, `<cstdlib>`, `<cstring>`, `<cstdio>`, `<cstdint>`, `<cstddef>`, `<clocale>`) is `E8009` `cName`; a nested segment is free. Reason: v0.4 research P6: `fma.gen` gave `namespace fma::gen`, which does not compile after `<cmath>` declares `::fma`, and canon accepted it.
- **ERRORS.md (applied by S2):** `| E8009 | cName | value:Text, segment:Name | `invalid namespace "{value}" for emit cpp: its first segment {segment} is a global name of the C library, which generated C++ includes; give the emit another namespace, or rename the package` |`
- Test: `internal/check/testdata/findings/E8009_52.txtar`: `fma.gen` is refused (`E8009` `cName`; it fails first, no
  finding today); `fmath.gen` and `sov::fma` are accepted (a pin). Sovereign: the unit scans the measurement tree's C++
  namespaces (expected 0).

### Spec text (S1 applies it, except the blocks a test compares with code)

**CONFORMANCE §5** (`:216-229`): the second bullet is replaced by these three bullets; the first and third bullets stay;
§8's two `Float32` bullets replace the fourth (§8's Spec text). §7's and §12's CONFORMANCE §5 sentences are the last two
sub-bullets of the first bullet below. The third bullet below names `canon::FloatEnvironmentFault` and lands with
CPP-RT-FORMULAS (§22.2); S1 applies the first two.
> - **One rounding per operation.** Every Canon operation is one IEEE 754 operation, in binary64 for `Float` and in binary32 for `Float32` (the `Float32` bullet below), rounded to nearest, ties to even: no fused multiply-add, no extended precision, no reassociation. The runtimes guarantee it by construction, whatever the consumer's contraction setting (`-ffp-contract`, `/fp:contract`, `GOARCH`, `GOAMD64`):
>   - Go: each helper that multiplies rounds its product with an explicit conversion, `CheckFloat(float64(a * b))`. The Go specification lets an implementation fuse an unconverted product into a later sum, which Go does on arm64, loong64, ppc64le, riscv64, s390x and on amd64 with `GOAMD64=v3`; the conversion forbids it.
>   - C++: each helper that multiplies stores its product in a `volatile` local before any other use, so no compiler, flag or pragma can fuse it (GCC fuses across statements by default in C++ on targets with FMA; MSVC before Visual Studio 2022 contracts under `/fp:precise`). Under Clang the helpers are compiled under `#pragma float_control(precise, on)`, so `-fassociative-math`, `-freciprocal-math` and `-fno-signed-zeros` do not reach them.
>   - TypeScript: ECMAScript rounds every Number operation; no engine fuses.
>   - `pow`'s steps are multiplications and one division, never a sum, so no contraction applies; `sqrt` is one operation.
>   - §6.3.1's fusion vectors make a build that contracts a product into a sum, or keeps a product wider than its type, fail its conformance test.
> - **What a C++ build keeps.** IEEE arithmetic, rounding to nearest at run time, and subnormal numbers. `canon_runtime.h` stops the compile with `#error` when the compiler announces a relaxation: `__FAST_MATH__` (`-ffast-math`, `-Ofast`), `__FINITE_MATH_ONLY__` (`-ffinite-math-only`), `__ASSOCIATIVE_MATH__`, `__RECIPROCAL_MATH__`, `__NO_SIGNED_ZEROS__` (GCC's `-funsafe-math-optimizations` and its parts), `_M_FP_FAST` (MSVC `/fp:fast`), and excess precision (`FLT_EVAL_METHOD` other than 0 or 1; MSVC `_M_IX86_FP` below 2: a 32-bit x86 build uses `-msse2 -mfpmath=sse` or `/arch:SSE2`).
> - **What no macro announces is checked at run time.** Linking with `-ffast-math` or `-funsafe-math-optimizations` makes some toolchains flush subnormal numbers for the whole program, and a program can change the rounding mode. `canon::FloatEnvironmentFault()` detects both, and a product fused into a sum, and every C++ conformance run calls it first (§7.2). A conformance test proves only the program it runs in: link the production program with the same floating-point options.

**CONFORMANCE §7.2** (lands with CPP-RT-FORMULAS, §22.2): after the C++ handler bullet (`:388-389`), add:
> - C++ first calls `canon::FloatEnvironmentFault()`, after installing its handler; a fault counts as one failure, printed `<package>: float environment: <fault>` (§5).

**CODEGEN §6.3** (`spec/CODEGEN.md:2068`): after "the checked arithmetic, conversions and range and width checks of CONFORMANCE.md §3" insert:
> , each product rounded by an explicit `float64` conversion (CONFORMANCE.md §5); the template text of STDLIB.md §9 (`FloatText`, `Float32Text`, `FixedText`, `IntText`, `HexText`, `FormatSpec`, `DurationText`)

**CODEGEN §7.4 prose** (`:2169`): after "the checked arithmetic of CONFORMANCE.md §3," insert:
> the float-exactness guards and environment check of CONFORMANCE.md §5, the template text of STDLIB.md §9,

The prose and the listing land verbatim with CPP-RT-FORMULAS.
**CODEGEN §9** (`:3175-3190`), C++ row floor:
> C++17 on GCC ≥ 9, Clang ≥ 10, MSVC 19.20 (VS 2019); a translated template that writes a `Float` or `Float32` also needs floating-point `std::to_chars` (libstdc++ ≥ 11, libc++ ≥ 14, MSVC ≥ 19.24), which `canon_runtime.h` checks with a `static_assert` naming the way out

and the flags sentence becomes:
> Float exactness needs no contraction flag; the options that break it, and what `canon_runtime.h` refuses or checks, are in CONFORMANCE.md §5.

**IMPLEMENTATION-PLAN §7.8** (`:1171`): "C++ is built with `-ffp-contract=off` (CNF-03)." becomes:
> C++ is built at each compiler's default contraction; the Float translations are also compiled at `-O2 -march=x86-64-v3` with GCC and Clang (`-ffp-contract=fast` for Clang), scanned for fused multiply-adds, and run where the CPU has FMA (CNF-03, CONFORMANCE.md §5).

- **CODEGEN §2.1** (`spec/CODEGEN.md:88-91`, D-CPPCNAMES): after the clause "a `namespace` with a segment `canon`, `std` or
  `nlohmann` (reserved: the runtime's and the libraries' namespaces)" insert:
  > , a `namespace` whose first segment is a global name of the C library headers generated C++ includes (`E8009` `cName`: a name the C++17 synopses of `<cmath>`, `<cstdlib>`, `<cstring>`, `<cstdio>`, `<cstdint>`, `<cstddef>` and `<clocale>` declare at global scope; the list follows this paragraph, compared with `internal/check/tables.go` by a test; a nested segment is free)

  The insertion and its list land with CPP-CNAMES (§22.2), since a test compares the list with the code's table.
- **DOCTRINE §5**, first sentence (D-FPEVAL): "No output depends on map order, …, the environment, the host's CPU or the
  checkout path" (reflowed within the 80-line cap). **`.claude/rules/go.md` §4** gains: "- A Canon `Float` never
  depends on the host: Go that computes one writes `float64(a * b)` (`float32` for `Float32`) for every product, since
  the Go spec lets arm64 and amd64 v3 fuse an unconverted one (CONFORMANCE.md §5), and calls no `math` function whose
  bits differ by CPU (STDLIB.md §2.2's own algorithms, D-REALPOW)." Both are orchestrator edits in S1.

### DECISIONS text

- **D-FPCONTRACT. Float exactness holds by construction, whatever the consumer's contraction flags (CONFORMANCE.md §5; CODEGEN.md §6.3, §7.4, §9; IMPLEMENTATION-PLAN §7.8; amends CNF-03's flag requirement).**
  - Every runtime helper that multiplies rounds its product before any other use: Go `CheckFloat(float64(a * b))`, C++ a `volatile` local. TypeScript needs nothing.
  - Under Clang, `canon_runtime.h` compiles its helpers under `#pragma float_control(precise, on)`.
  - It stops the compile with `#error` on every relaxation a compiler announces: `__FAST_MATH__`, `__FINITE_MATH_ONLY__`, `__ASSOCIATIVE_MATH__`, `__RECIPROCAL_MATH__`, `__NO_SIGNED_ZEROS__`, `_M_FP_FAST`, `FLT_EVAL_METHOD` other than 0 or 1, `_M_IX86_FP` < 2.
  - `canon::FloatEnvironmentFault()`, called first by every C++ conformance run, detects a rounding mode other than to-nearest, flushed subnormals and a fused product.
  - `-ffp-contract` and `/fp:contract` are free.
  - Reason, from v0.4 research P6:
    - generated Go fused `a * b + c` on arm64, loong64, ppc64le, riscv64, s390x and amd64 v3 through the helpers (`refinedLevel(149) = 15.600000000000001`, canon says 15.6);
    - GCC 15 at `-O2 -march=x86-64-v3` fused a range-refined product on the main path (`refinedLit(0.4) = 0.7400000000000001`);
    - pragmas cannot hold: Clang's `-ffp-contract=fast` overrides them, GCC ignores the STDC one, and `#pragma GCC optimize` blocks inlining;
    - no compiler announces its contraction mode;
    - Clang's `-funsafe-math-optimizations` links a flush-to-zero start-up that only a run-time check sees.
- **D-FPEVAL:** "**The evaluator's Float results do not depend on the host (DOCTRINE §5; CONFORMANCE.md §1).** Go code that computes a Canon `Float` or `Float32` result rounds every product with an explicit `float64(…)`/`float32(…)` conversion before any other use, and calls no `math` function whose result differs by architecture or CPU (D-REALPOW). A release gate cross-builds `cmd/canon` for linux/arm64, darwin/arm64 and amd64 v3 and fails on any fused multiply-add in Canon's own code. Reason: v0.4 research P6: none fuses today (0 of 13,872 functions on linux/arm64, 0 of 12,623 on darwin/arm64), by the interpreter's shape alone."

- **D-CPPCNAMES:** the text in §3.6.

S1 writes D-FPCONTRACT as DECISIONS.md writes its items (`NNN. **…**`, five-space hanging indent), its bullets joined into
prose.

### Units

| Unit | Packages and files (exclusive) | Tier | Size | After |
|---|---|---|---|---|
| GO-FMA | `internal/gen/go` (`rt.go.txt`'s `MulFloat` and `DivFloat`, an objdump scan test, a `GOAMD64=v3` conformance fixture; 47 `rt.go` goldens) | sonnet (mechanical; the asm test cannot be fooled) | S | S2; **first in the gen/go queue: a bug fix** |
| EVAL-FMA | `internal/eval/std` (`floatArith`'s `OpMul`; the required pin `TestFloatArithNeverFuses`, gated on `CANON_FMA_SCAN=1`) | sonnet | XS | S2 (before EVAL-POW, same package) |
| CPP-RT-FORMULAS | `internal/gen/cpp/runtime` (`canon_runtime.h.txt`): this section's guards, pragma, `volatile` `MulFloat`, zero-guarded `DivFloat`, canary, `<cfloat>`/`<charconv>`; §10's text helpers; §5's `canon::At`; §6's `KeyNotFound`, `RangeFault`, `WidthFault`; §7's `SqrtFloat`/`PowFloat`; §8's `Float32Of`, `AddF32`…`DivF32`, `CheckF32Arg` (8.4); §9's bit helpers; the CODEGEN §7.4 listing and prose, and CONFORMANCE §5's and §7.2's canary sentences, in the same commit; the guard, asm, canary and text-differential tests (g++, and clang++ with `-stdlib=libc++` where present); 54 runtime goldens | opus (frozen verbatim runtime, stamp, generated-C++ performance) | M-L | S2 |
| TESTKIT-CXX | `internal/testkit/cxx` (`Flags` drops `-ffp-contract=off`; an exactness flag set `-O2 -march=x86-64-v3`, Clang also `-ffp-contract=fast`; an FMA-CPU probe) | sonnet | S | before CPP-TEMPLATES and §12's GOLDEN-CONF-RUN |
| FMA-SCAN | `tools/fma-scan.sh`, the Makefile's `fma-scan` target (it also runs EVAL-FMA's pin with `CANON_FMA_SCAN=1`) | sonnet | S | EVAL-FMA |
| CPP-CNAMES | `internal/check` (`emit.go`, `tables.go`: the `cName` check and its table of names; findings `E8009_52`: `fma.gen` refused, `fmath.gen` and `sov::fma` accepted); CODEGEN §2.1's list in the same commit | sonnet | XS | F32-CHECK (the `internal/check` queue) |

**One C++ runtime unit.** Every edit of `canon_runtime.h` moves its content stamp (DECISIONS 436), so all of v0.4's
formula helpers land in CPP-RT-FORMULAS at once and the 54 golden copies move once for them. Its texts are this
section's (above), §5's `canon::At`, §6's `KeyNotFound`/`RangeFault`/`WidthFault`, §7's and §9's (§9.5, verbatim from the
research), §8's (8.4) and §10's (verbatim). The reader's change (§15, READER-NODES) is in `canon_runtime_json.h` and lands
after it in the same package queue; since DECISIONS 436 hashes both headers into the stamp, it moves the copies a second
time.

### Tests

- The objdump/asm scans (Go: GO-FMA; C++: CPP-RT-FORMULAS and CPP-TEMPLATES).
- The GOAMD64=v3 and `-march=native` conformance runs (skipped without the CPU).
- The guard and canary tests (CPP-RT-FORMULAS).
- Differential tests of each target's helpers against `types.FloatText` / `std.Format` over a seeded corpus: 10–50 k values plus the edge list (±0, subnormals, power-of-2 and power-of-10 neighbours, 1e21 and 1e−7, exact ties for every N) in GO-TEMPLATES, CPP-TEMPLATES and TS-TEMPLATES. Every new template kind and spec gets an IR translate txtar and a golden.
- Rule ids: CONFORMANCE §2.2, §3, §5 (CNF-03), §7.2; STDLIB §9.1–§9.3, §9.5.
- GO-FMA's failing test first: the `GOAMD64=v3` run of `fma/formulas/formulas.canon`'s Go conformance (it fails today:
  `refinedLit(x=0.4) = 0.7400000000000001, canon says 0.74`; skipped on a CPU without v3), and the objdump scan of the
  generated module for `arm64`, `ppc64le`, `s390x`, `riscv64`, `loong64` and `amd64 v3` (fused instructions today).
- CPP-RT-FORMULAS: the guard tests compile a probe with each refused flag and expect the `#error`; the canary test runs
  `FloatEnvironmentFault()` under `-ffp-contract=fast -march=x86-64-v3` (returns null with the `volatile` product, and
  "a product is fused into a sum" with a plain product in a scratch copy, which proves it can fail).

### Sovereign impact

- No translated Float arithmetic or template today, so the fusion gaps are latent and generated behaviour does not change.
- On upgrade, regenerate every C++ output at once: the new stamp gives `#error` on mixed copies.
- `#error` fires only for fast-math, unsafe-math and x87 builds; Source uses none.
- Float templates in C++ need libstdc++ ≥ 11, libc++ ≥ 14 or MSVC ≥ 19.24. Ubuntu clang with libstdc++ and VS 2022/clang-cl satisfy this [reading; MSVC unverified].
- Handoffs:
  - wire `Run<P>Conformance` into Source's `sov_tests`, now including the float-environment check;
  - run the node:test conformance files in admin, website, trello and wiki.

## 4. Control: `match`, `var`, bounded `for`; no recursion (DECISIONS D-CTLMATCH, D-CTLVAR, D-CTLFOR, D-CTLREC; amends 365, 414)

ADR-0025 item 1. Probes ran with canon 0.3.0, g++ 15.2, clang++ 21.1, Go 1.25.7, Node 24.18 and the repository's tsc 5.0.4
and 7.0.2, in `/var/tmp/canon-040-plan/P1/`. Every lowering below was written by hand into real generated output, then
compiled and run.

| Construct | Decision |
|---|---|
| `match` | Admitted. It becomes a `switch` in each target. The `_` arm is the `default`. A match without `_` ends with a `default` that signals a new runtime code, `E8304`. A match on a `Bool` becomes an `if`. Binding patterns (`c(x)`) and optional scrutinees are refused. |
| `var`, assignment, typed `let`/`var` | Admitted. Each store applies the existing exit-check helpers. |
| `for` | Admitted over a range written in the header. A static work cap of **1,000,000** applies, counting nested loops and called translated functions; past it is the new code `E9010`. |
| `break`, `continue` | Admitted. A `break` inside a match arm needs a labelled `break` in Go and TS, and a `goto` in C++. |
| `while` | Stays refused: `E9001`, new variant `while`, which names `for`. |
| Recursion | **Refused:** `E9001`, new variant `recursion`. The probe showed it is broken in v0.3 (see Q6). |

The design also fixes two bugs found on the way:
- Generated C++ and TS fail their own warning contract for an unread `let`.
- `conform` computes vectors for functions that `ir` already refused.

**This ADR's rulings on top of the research** (the research ran beside §5's and could not see it):
- **A `match` on an optional is admitted**, because §5 makes optional values first-class (D-OPTPARAM). It tests presence
  first and runs the arm covering `none` (or `_`) when the value is absent: Go `if !xOk { … } else { switch x { … } }`,
  C++ `if (!x) { … } else { switch (*x) { … } }`, TypeScript `if (x === null) { … } else { switch (x) { … } }`.
- **A variant scrutinee may be a read of a structured parameter** (§5.6), not only of `self`: the pure function receives
  the case kind either way.
- **A case field read under a narrowing the checker records** (`is`, or a `match` arm, as TYPES §6.6 and §12.6 give it)
  is an unwrap of that read (§5.6): the IR follows `check.Info`'s types and adds no rule of its own.
- **E9001's existing row becomes the variant `construct`** (`diag.E9001.AtConstruct`), the name §7 also uses; §5 and §6
  add their variants beside it.

### 4.1 Today's pipeline for a translated body

**Facts [reading].**

- **The IR carries a lowered, typed body; generators never walk the AST.** The body is `ExportFn.Body PExpr` (`internal/ir/fn.go:25`).
  - Expression nodes are in `internal/ir/pexpr.go:17-132`: `Lit`, `ParamRef`, `ReadRef`, `LocalRef`, `Unary`, `Binary`, `Call`, `CallFn`, `If`, `Let`, `Template`, `Coalesce`, `IsCase`.
  - Statements are `Block{T, Stmts}` with `LetStmt{Name, Value}`, `IfStmt{Cond, Then, Else}` and `ReturnStmt{X}` (`:137-170`). These were added under the §4 review rule (`meta/decisions/log-2026-09-24.md:332`).
  - The IMPLEMENTATION-PLAN §4.5 comment (`spec/IMPLEMENTATION-PLAN.md:543`) still lists the M0 node names, so it is already stale.
- **Translation entry point.**
  - `ir.validate` (`internal/ir/rules_emit.go:27-53`) calls `translateFns` (`internal/ir/translate.go:31-51`) when the unit has a code emit.
  - The pass `scan` (`:63-85`) translates every expression and refuses everything but `let`, `if` and `return`. The default branch at `:80-82` refuses the statement and then scans its children inside `within`, so only one `E9001` is reported per outermost construct (DECISIONS 194).
  - `block` (`:165-183`) builds the IR and drops statements after a returning `if` (`returns`/`blockReturns`, `:186-202`).
  - `typedLet` (`:121-133`) refuses any `let` with a written type that checks its value (`storeChecks`, `:136-152`).
- **Every `E9001` site** goes through `refuse` (`translate.go:220-226`, which calls `diag.E9001.At` at `:225`) or `refuseScan` (`translate_expr.go:274-283`). The sites:

| File | Lines | What is refused |
|---|---|---|
| `translate.go` | `:81` | other statements |
| `translate.go` | `:131` | typed `let` |
| `translate_expr.go` | `:38` | expression kinds with no `exprTable` handler, `:16-26` |
| `translate_expr.go` | `:60`, `:62` | conversions |
| `translate_expr.go` | `:132` | symbolic keys |
| `translate_expr.go` | `:153`, `:174`, `:186` | consts, functions, unknown names |
| `translate_expr.go` | `:210` | entries |
| `translate_expr.go` | `:228` | other selectors |
| `translate_ops.go` | `:32`, `:50`, `:105`, `:120`, `:125` | operators, `??`, `is` |
| `translate_ops.go` | `:190`, `:199` | format specs, untemplated kinds |
| `translate_read.go` | `:97`, `:219`, `:222` | non-record paths, reads in the wrong context |
| `translate_read.go` | `:262` | read names that clash with locals |
| `translate_call.go` | `:45`, `:54`, `:93` | other calls |

  - Other codes from the same pass: `E9005` (`translate_ops.go:192`, `:196`); `E9006` (`translate_read.go:234`, `translate_sig.go:25`); `E9007` (`translate_sig.go:30`, `:51`); `E9004` (`:47`).
  - From other rules: `E9003`/`E9002` (`rules_decl.go:59-64`) and `E8019` `OpenEnumFn` (`rules_gen_openfn.go:6-24`, params and reads only).
- **Each generator has its own statement and expression walker:**

| Target | Statements | Expressions | Checks | Notes |
|---|---|---|---|---|
| Go | `internal/gen/go/pure.go`: `stmts :70-86`, `block :90-103`, `ifStmt`/`chain :106-140` | `pure_expr.go:27-57`; `operands` binds earlier operands that can fail into locals, `:179-195` | entry/exit `translated.go:244-271` | `let :161-170` uses the plan's `GoPure.Locals`; scopes write `_ = x` for unread lets (`:55-66`) |
| C++ | `internal/gen/cpp/translate.go`: `stmts :50-78`, `block :82-95` | `expr :162-193`; `operands` binds to const locals when ≥ 2 operands can signal, `:132-149` (CONFORMANCE §2.3) | `fns.go:153-188` | lets are `const T x = v` (`:41-47`); lazy branches are lambdas via `sub` (`:152-159`) |
| TS | `internal/gen/ts/tr.go`: `stmts :28-44`, `stmtList :47-61` | expression-only, native `?:`/`??`, `:101-130` | `translated.go:223-320` | lets are `const`, names via `bind` (`names.go:146-151`) |

- **IR walkers that must learn every new node:**
  - `ir/goplan_pureuse.go:101-147` (`pexprChildren`/`blockExprs`: Go imports, foreign literals)
  - `ir/goplan_translated.go:159-184` (`letNames`/`blockLets`: Go plan locals)
  - `gen/cpp/signals.go:11-34`, `:54-115` (`signals`, `anyNode`, `children`, `blockChildren`)
  - `gen/cpp/fns.go:121-149` (`collectLocals`)
  - plus the three emitters above.
- **Evaluator semantics to mirror:**
  - `internal/eval/stmts.go:17-176` (statement table; `execFor :94`, `execWhile :117`, `execMatch :154`)
  - `control.go:33-93` (`evalMatch`, `arm`, `matchIndex`)
  - `assign.go:20-82` (compound ops read the old value before evaluating `e`, then store)
  - `ops.go:242-256` (`evalRange`: `a..=b` with `b == MaxInt64` is `E4101`)
  - `lists.go:287-345` (`each`: one step per iteration; range iterator)
  - `call.go:192-204` (`E4402` at `maxDepth = 10_000`, `constants.go:7`)

**Decision.** Keep the "IR carries a lowered body" design. Add the new nodes (Q2–Q5) and one exported walker in `ir`, which replaces the four duplicated walkers.

### 4.2 `match` (D-CTLMATCH)

**Facts.**
- **Typing [reading].** TYPES §12.6 allows scrutinees of type enum, variant, `Bool`, `Kind(V)`, or an optional of these; anything else is `E3604`.
  - Patterns are members or cases, `c(x)`, `true`/`false`, `none` and `_`. There are no other literal patterns, so `match` on `Int`/`String` is out of the language.
  - Exhaustiveness counts retired members, and is enforced by `E3601`, `E3602` and `W3601`.
  - `check.Info.Matches[node]` holds a `MatchInfo{Covers [][]int, Exhaustive, Unreachable}` (`internal/check/info.go:109-114`). Covers is per arm, in pattern order, with `_` expanded to the remaining members (`check/match.go:58-83`, `wildcard :170-189`).
  - A statement arm `=> expr` is checked as an expression statement (`check/stmts_more.go:29`).
- **Today all of it is `E9001`** (fixtures `E9001_7`, `translate/refusals.txtar:29`) [reading].
- **Variant reads [reading].** A variant read is admitted only left of `is` (`translate_read.go:218`, ctxIs). The pure function receives the case kind (`pureType`: Go `translated.go:202`, C++ `fns.go:25`, TS `translated.go:82`).
- **Opened enums [reading].** `E8019` `OpenEnumFn` refuses a fn whose params or reads hold an opened enum (DECISIONS 365, `rules_gen_openfn.go`). DECISIONS 365's last sentence says a `match` over an opened enum "needs the same refusal".
- **Generated enum shapes [reading]:**
  - Go: a closed enum without `@codes` is an opaque `struct{position uint8}` with `var` members, so no outside code can make a non-member. An `@codes` enum is an integer type with `const` members, so `Grade(9)` converts.
  - C++: every enum is an `enum class`, so `static_cast` makes non-members.
  - TS: wire-string unions, so an untyped caller can pass any string (CODEGEN §5.2; DECISIONS 402).
- **[probe]** A hand-lowered `switch` (below) builds warning-free and returns the evaluator's values in all targets:
  - g++/clang++ at -O0 and -O2 with `-Wall -Wextra -Wpedantic -Werror -Wimplicit-fallthrough -Wswitch`
  - `go vet` and `go test`
  - tsc 5.0.4 and 7.0.2 with `--strict --noUnusedLocals --noFallthroughCasesInSwitch --noImplicitReturns`, run under node

  The `E8304` default fired for `Grade(9)` (Go), `static_cast<Grade>(9)` and `static_cast<Tone>(7)` (C++), and `"nine" as Grade` (TS).
- **[probe]** clang++ 21 warns `-Wswitch-bool` on `switch` over a `bool`; g++ 15 does not.

**Problem.** Go has no exhaustiveness check. Every target needs a terminating `default` (Go "missing return", C++ `-Wreturn-type`). A non-member *can* reach a pure function through a caller-side cast. And expanding `_` into explicit labels would write 7,000–12,000 labels for a match over ItemId or TextId (DECISIONS 435's principle).

**Decision.**

1. **Admitted scrutinees:**
   - any portable expression of a closed or opened enum type;
   - a variant-typed path of `self`, read through a new context accepted like ctxIs (the pure function gets the kind; case labels are kind members, DECISIONS 438);
   - a `Bool`.

   Refused, each `E9001` variant `construct`:
   - an optional scrutinee (P2 lifts this if it admits optionals; the lowering is spelled out under Real gaps);
   - a binding pattern other than `c(_)`, reported at the pattern;
   - an expression arm in a statement match, reported at the arm's expression, as `ExprStmt` is today.

   `Kind(V)` is unreachable, because `.kind` stays refused.
2. **IR arms.** Each arm is `MatchArm{Members []int, Default bool, X PExpr, Body *Block}`:
   - `Members` comes from `MatchInfo.Covers[i]`, in pattern order.
   - An arm containing `_` is `Default` (its explicit members are subsumed).
   - An arm covering nothing (`W3601`) is dropped from the IR but still scanned for refusals.
   - Exhaustiveness is an invariant. If the union of arms misses a member, the fn is broken; an error was already reported.
3. **Lowering:** every target writes a `switch`. The labels are the arm's members in order; the `_` arm is `default`.
4. **A match without `_`** gets a `default` that signals the new runtime code **`E8304`**.
   - Go: `panic(&rt.EvalError{Code: "E8304", Message: "…"})`.
   - C++: `canon::OnEvalError("E8304", "…")`, then `return {};` when the `switch` is outside every loop and each arm ends the function, else `break;`. In the expression lambda it is always `return {};`, which matches DECISIONS 19's "the helper returns 0 and the function carries on".
   - TS: `canonFail("E8304", "…");` (a `never` function, so tsc accepts it as terminating; probed).

   **Why it is unreachable for valid input:**
   - every member has an explicit `case`;
   - every enum value a translated function holds is a member (parameters and reads are typed Canon values, vectors list members only per CONFORMANCE §6.2, and literals, lookups and translated calls yield members).

   Only a value made outside Canon reaches it: a C++ cast, a Go conversion of an `@codes` integer, or an untyped TS caller. A match **with** `_` sends such a value to the `_` arm. That matches Swift `default` and Java/Kotlin semantics, and keeps generated size proportional to the source. **The evaluator needs nothing**: it never holds a non-member, and `E8304` is never a vector expectation.
5. **`match` on `Bool`** becomes `If`/`IfStmt` in `ir` (Then is the arm covering `true`, Else the arm covering `false`; one arm covering both is shared by both branches). This avoids clang's `-Wswitch-bool`.
6. **DECISIONS 365:** no new refusal. 365's own rule already refuses every path by which a decoder-made member could reach a match (parameters, reads). Refusing `match` where `==` chains are accepted would be a ban without a reason (DECISIONS 305). Record this as an explicit amendment note on 365.

Rejected alternatives:
- Fold the last arm into `default`: silent on caller bugs, the exact hazard of DECISIONS 365.
- Expand `_` into explicit labels: size explosion on wide enums.
- `__builtin_unreachable`: undefined behaviour.
- `std::abort`: cannot be intercepted, against DECISIONS 19.
- A membership check on every enum parameter at entry: changes every existing fn for no valid input.

**Code: generated shapes.** These are load-bearing.

```go
switch t {                        // statement form; the scrutinee's preceding statements come first
case ToneSoft:
	…
case ToneLoud, ToneMid:
	…
default:                          // the `_` arm, or:
	panic(&rt.EvalError{Code: "E8304", Message: "<rendered E8304>"})
}
// expression form: var tmpN T; switch … { case A: tmpN = <arm>; … }  then tmpN
```

```cpp
switch (t) {
case Tone::soft: {
    …
    break;                         // only if the arm can complete normally (ir.Terminates)
}
case Tone::loud:
case Tone::mid: {
    …
    break;
}
default: {                         // `_` arm, or:
    canon::OnEvalError("E8304", "<rendered>");
    return {};                     // or break; (rule 4 above)
}
}
// expression: [&]() -> T { switch (x) { case E::a: return <a>; … default: canon::OnEvalError(…); return {}; } }()
```

```ts
switch (t) {
  case "soft": {
    …
    break;
  }
  case "loud":
  case "mid": {
    …
    break;
  }
  default: {
    canonFail("E8304", "<rendered>");
  }
}
// expression: (($1m: Tone): number => { switch ($1m) { case "soft": return 1; case "loud": case "mid": return 2; default: return canonFail(…); } })(t)
```

TS temporaries are `$<N><role>` (`$1m`, `$1lo`, `$1hi`, `$1i`): a `$` followed by a digit is neither a Canon name (no
Canon name contains `$`) nor a pure function's `$<name>` (§5.2), which is `$` followed by an identifier. An IIFE parameter
named `s` would shadow Canon locals used by the arms.

Supporting code:
- An `ir.NoMemberFailure(typ, fn string) (code, message string)` helper, modelled on `ir.InputGetterFailure` (`internal/ir/inputs.go:37-45`).
- Go imports: a Match without Default marks `rt`, and the scrutinee's type gets a `pkgRef` (another package's enum names its labels).
- TS marks the `canonFail` unit used.

### 4.3 `var` and assignment (D-CTLVAR)

**Facts.**
- **Grammar [reading]:** `varStmt = "var" IDENT [":" type] "=" expr`, so an initializer is mandatory and there is no definite-assignment question. `assignOp = "=" | "+=" | "-=" | "*=" | "/="`; there is no `%=` (GRAMMAR §5.10).
  - Targets are `name { "[" expr "]" }`. A field target is `E3307`; anything else is `E3017` (DECISIONS 428).
  - Locals are block-scoped. Redeclaring in the same block, or a parameter in the top block, is `E2107`; shadowing an outer scope is allowed (TYPES §3.4).
- **Rebinding [reading].** EVALUATION §4.1: vars are rebound, never mutated in place. `x op= e` reads the old value before `e` (`eval/assign.go:66-82`), then stores with conversion to the var's type.
- **[probe]** (`canon test` 0.3.0):
  - With `n: Int(0..=10)`, `var x = n; x = x + 100` gives `E3204 105 is outside 0..=10`.
  - With `n: Int8`, `var x = n; x += 100` gives `E3201 200 does not fit Int8`.

  So **an untyped `var` keeps its initializer's type, refinement and sized type included, and every assignment is a checked storage point.** The initializer itself is not converted (`execLocal`, `stmts.go:56-76`, stores only with a written type).
- **Typed `let` [reading].** Typed `let` is refused today (`typedLet`, fixture `E9001_6`). Narrowing is not a `check.Conversion` kind (`check/constants.go:40-47`), so the store is the only check.
- **[probe] Existing bug.** For `let a = n * 2; return n`, canon 0.3.0 writes:
  - Go: `_ = a` (correct).
  - C++: `const int64_t a = …;`, which is `error: unused variable 'a' [-Werror=unused-variable]` on g++ and clang++ at `-Wall`.
  - TS: `const a = …`, which is `error TS6133` under `--noUnusedLocals`.

  Both break CODEGEN §9 ("warning-free with -Wall -Wextra -Wpedantic") and §8.2's `noUnusedLocals` promise. `static_cast<void>(x);` and `void x;` clear `-Wunused-variable`, `-Wunused-but-set-variable` and TS6133 (g++, clang++, tsc 5.0 and 7.0; probed).

**Decision.**
- **Admitted forms:**
  - `var x = e` and `var x: T = e`;
  - `x = e`;
  - `x += e`, `-=`, `*=`, `/=`, lowered in `ir` to `AssignStmt{Value: Binary(op, LocalRef x, e)}`. That keeps the evaluator's order (`x` read first, then `e`, then the op) and reuses every checked helper. A String `+=` is refused because `+` on String is not portable; the way out is a template.
  - typed `let` and typed `var` whose type's refinements are checkable (range on Int/Float/Duration, sized ints, Float32, Duration) — a widening, needed for consistency with typed `var`.
- **Store rule:** a written type converts the initializer, and **every assignment converts to the var's type, declared or synthesized.** The generators reuse the exit-check code, refactored to `storeChecks(t TypeRef, v)` (width `E3201`, Float32 rounding `E3202`, range `E3204`).
- **Refused, `E9001` variant `construct`:**
  - a local whose type carries `where`, a regex, a length or an asset (`uncheckable`/`isAsset`, `translate_sig.go:183-212`), reported at the declaration;
  - element assignment `x[i] = e` (P2's territory).
- **Admitted kinds:** what a `let` can hold today (scalars and `ref` results). No composite value exists in P1.
- **What P1 needs from P2:** nothing. If P2 admits record or list locals, P2 owns copy-on-write: Go slices alias, TS arrays and objects alias, C++ copies on assignment. P2 must also guarantee that a `for x in xs` snapshot is never changed by a write to `xs`.
- **Shadowing:** each target's block scoping mirrors Canon's. Go, C++ and TS all forbid redeclaring a parameter in the top block, as Canon does (`E2107`). Go case clauses are implicit blocks; C++ and TS case bodies get braces.
- **Unread locals (fixes the bug):** after a `let`/`var` that no `LocalRef` reads in its scope, write Go `_ = x` (existing), C++ `static_cast<void>(x);`, TS `void x;`. A shared `ir.Unread(body)` decides; Go may keep its scope mechanism.

**Generated shapes:**
- Go: `x := v`, or `var x int64 = 0` for untyped literals (existing `decl`); `x = <storeChecks>`.
- C++: `T x = v;`, `std::string x(v);` for String; assignment `x = <storeChecks>` with `std::string(...)` when the value is a view. Typed `let` stays `const`.
- TS: `let x = v;`, `x = …;`. Typed `let` stays `const x = <checks>`.

### 4.4 `for` (D-CTLFOR)

**Facts [reading].**
- Grammar: `forStmt = "for" binder ["," binder] "in" headerExpr block`, and `rangeOp = ".." | "..="`. There is no `..<` and no step. `a..` is open; `..b` as a value is `E3025` (TYPES §13.3).
- `for x in r` over a `Range` binds `Int` (`check/lists.go:188-190`).
- Evaluator: bounds are evaluated `lo` then `hi`; `..=` with `hi == MaxInt64` is `E4101` before any iteration (`ops.go:242-256`).
- Iteration is ascending while `n < End`. `a ≥ b` gives no iteration, and descending ranges are simply empty (`lists.go:337-345`). Each body entry costs one step (EVALUATION §12.1).
- **[probe]** `break` inside a match arm inside a `for` leaves the loop and `continue` continues it (score2 in `probe-eval`; `canon test` passes).

**Decisions.**

**(a) Range forms.** Admitted: `for i in a..b` and `for i in a..=b` written in the header, with a single binder (`_` binds none).
- Refused `E9001` `construct`: two binders, and an iterable that is not a header range (a `let` holding a range is already refused at the range).
- An open range has an unbounded count, so it is `E9010`.

Lowering, with lo evaluated before hi and hi as a snapshot:

| Target | Lowering |
|---|---|
| Go | `lo1 := <a>` (omitted when `a` is a literal or a name); `hi1 := <b>` (omitted when `b` is a literal and the range is exclusive); `..=` uses `hi1 := rt.AddInt(<b>, 1)`; then `for i := lo1; i < hi1; i++ {` |
| C++ | `const int64_t lo1 = …; const int64_t hi1 = …;` (`canon::AddInt(b, 1)` for `..=`); `for (int64_t i = lo1; i < hi1; ++i) {` |
| TS | `const $1lo = …; const $1hi = …;`, then `for (let i = $1lo; i < $1hi; i++) {` |

For `..=`, TS uses `b + 1` natively, **not** `canonAdd`. The evaluator's TS mode checks no range end, `b` is already a safe integer, and `b+1 ≤ 2^53` is exact; `canonAdd` would add an `E8303` the evaluator never reports. `i < hi1` with `hi1 ≤ INT64_MAX` never overflows `i++`.

**(b) List parameter (P2's choice).** IR `ForList{Var, List PExpr, Body}`.
- Go `for x := range xs.All()` (`rt.List[T]` has only `All()` to range over), C++ `for (const auto& x : xs)` (per P2's list type), TS `for (const x of xs)`.
- The list is evaluated once and iterated as a snapshot.
- The work cap counts a list loop as factor 1 (cost proportional to the input).

**(c) Static work cap: yes, 1,000,000.**
- **Count:** `max(0, hi−lo)` (`+1` for `..=`), from static intervals:
  - a literal is its value;
  - a param, read, var, or export-fn call result spans its type (a sized range intersected with its range refinement; `Int` spans int64);
  - a `let` spans its value, within its written type;
  - a loop variable spans its range;
  - unary `-`, `+`, `-`, `*`, `min`, `max`, `clamp` use interval arithmetic;
  - `if`, `match` and `??` span the union of their branches;
  - anything else spans its type; an overflow spans int64.
- **Work:** `work(for) = count × (1 + work(body))`. A body is the sum of its statements (the max over `if`/`match` branches). A call to a translated fn adds that fn's total work, memoized over the call DAG, which is acyclic once recursion is refused. Lookups and precomputed reads cost 0.
- **The check:** every `for` not enclosed by another `for` has work ≤ 1,000,000, else **`E9010`** at its head.
- **Why this number:** each body entry costs at least one evaluator step, and a vector may spend 1,000,000 steps (CONFORMANCE §6.5, `conform/constants.go:14`). So a larger worst case can never be checked by a vector. An unrefined `Int` bound simply exceeds the cap; there is no separate "unrefined" rule.
- **Known limit:** correlated bounds (`n..n+5`) overestimate. The message names the way out (literal bounds: `for k in 0..6 { let i = n + k … }`).

**(d) `while`.** Stays `E9001`, new variant `while`; the text is under Diagnostics.

### 4.5 `break` and `continue` (D-CTLFOR)

**Decision.** Admit both, unlabelled (Canon has no labels; `E1134` outside loops). They are bit-exact control flow, the evaluator has them, and `for i in 0..MAX { if i >= n { break } }` is the natural way out for a computed bound.

Lowering:
- `continue` is the target's own in all three targets (a `switch` does not capture it).
- `break` is the target's own unless a `switch` lies between it and its loop. Then it is Go `break loop<N>`, TS `break loop<N>` (label on the loop), or C++ `goto loop<N>;` with `loop<N>:;` immediately after the loop.
- A loop is labelled only when such a jump targets it: Go rejects unused labels, and C++ warns with `-Wunused-label`. `<N>` counts the function's labelled loops from 1. Labels never clash with variables in any of the three languages.
- An `ir.BreaksInMatch(body)` helper decides the labelling.
- Statements after `break`/`continue` are dropped, like those after `return`. `ir.Terminates` extends `blockReturns`.

**[probe]** `goto` out of a switch in a loop compiles warning-free (g++/clang++ `-Werror`); labelled `break` passes `go vet` and tsc 5.0/7.0.

Rejected: refusing `break` because of the switch-capture trap. That is not a language reason, and the conformance vectors catch the trap if the example makes it observable (see Tests).

### 4.6 Recursion: refused (D-CTLREC)

**Facts [probe]** (`probe-rec`: `countDown(n) = 1 + countDown(n-1)`, plus mutual `isEven`/`isOdd`; canon 0.3.0 builds all three targets):

| Runtime | Result |
|---|---|
| **Evaluator** | `E4402` once live frames would pass 10,000 (`eval/call.go:192-204`). In a vector this is the depth limit, so `E9009` (`conform/expect.go:68-80`). |
| **Go** | 10,000,000 frames succeed (840 MB RSS, 0.85 s). 20,000,000 and 100,000,000 die: `runtime: goroutine stack exceeds 1000000000-byte limit / fatal error: stack overflow`, exit 2, about 1.05 GB RSS, **not recoverable** by `recover`. Mutual recursion fails the same way at 30,000,000 (no tail calls). |
| **C++** (8 MB stack) | SIGSEGV (exit 139), never `OnEvalError`. countDown max OK / first failing depth: g++ -O0 259,960 / 261,718; clang++ -O0 the same; clang++ -O2 521,875 / 525,390; g++ -O2 1,042,296 / 1,048,339. Mutual tail recursion at -O2 becomes a loop on both compilers (100,000,000 OK); at -O0 it crashes by 1,000,000. Worker threads with smaller stacks (macOS secondary 512 KB, Windows 1 MB) fall lower still. |
| **TS** (Node 24.18 default stack) | `RangeError: Maximum call stack size exceeded`, which is not a `CanonEvalError`, so `canonCatch` rethrows. countDown overflows at about 7,505–7,525 frames (type-stripped and tsc-compiled alike); isEven at about 8,945–8,960. **Both are below the evaluator's 10,000.** |

**An existing v0.3 bug, demonstrated [probe]** (`probe-rec2`, a test with `expect countDown(9000) == 9000`):
- `canon build` exits 0. It took **452 s** at 97 MB RSS and wrote **9,017 vectors**: the recursion's inner calls are all "test calls of F", and each costs O(depth), so the cost is quadratic. The TS conformance file is 193 KB.
- Go `go test` passes; C++ `RunRecConformance` returns 0.
- **TS `node --test` fails** with `countDown conformance: RangeError` on the first vector (depth 9,001).

So a valid program produces a failing generated test.

**Decision: refuse recursion.**
- **Mirroring 10,000 frames is impossible:** Node overflows near 7,500 frames before any counter fires, browser stacks vary, and stack size is a host setting.
- **Exact mirroring is also blocked:** the evaluator runs lookup bodies during vectors while generated code reads tables, so frame counts differ.
- **The cost is real:** a counter means a hidden parameter or a thread_local in every call.
- **A static depth proof** would need a termination measure; rejected as too large a mechanism.

Rule: `E9001`, new variant `recursion`, at every call expression whose callee is in the caller's strongly connected component of the translated→translated call graph.
- Self and mutual recursion are covered. A method can never be in a cycle: methods call only package fns (`callFn` requires `site.recv == nil`), and another translated method of self is already `E9001`.
- Lookups and precomputed reads are not edges.
- Every fn in the cycle gets `Body = nil`.
- **`conform` skips functions without a Body** (refused) in `collector.add` (`conform/decls.go:64-78`). Today it evaluates vectors even for refused fns, because `newSite` (`:123-142`) never looks at `Body` [reading]. Skipping avoids the quadratic vector run and `E9009` noise.
- **`E9009` depth stays:** it is still reachable through a lookup or precomputed method that nests deeply inside a vector.
- After this change, a translated call chain is at most the package's number of translated fns deep.

**Sovereign:** none of its 15 translated fns recurses [probe scan], so the impact is nil.

### 4.7 Conformance vectors

**Facts [reading].**
- Enum candidates are every member, in declaration order, retired ones included (CONFORMANCE §6.2). The full product covers every arm of a match over an enum *parameter* when it has ≤ 256 vectors; pairwise coverage otherwise still puts each member in at least one vector.
- A match over an enum read from `self` sees only the test receivers (§6.1). If-chains have the same limit today.
- `E9009`: each vector has its own 1,000,000-step budget and the 10,000-frame limit.

**Decisions.**
- No change to vector selection.
- A loop's worst case is usually reached by the refinement-bound candidates (`b−1, b, b+1`).
- A fn under the static cap can still exceed 1,000,000 steps at its worst-case vector (about 6 steps per simple iteration). That stays `E9009` steps, as today; `E9010` catches the cases that certainly cannot fit.
- The guide tells authors to pass an enum as a parameter (every member becomes a candidate) or to add a test call per member when a method matches on a field.
- `E8304` never appears in vectors; each generator's unit tests cover it.

### 4.8 Evaluation order, error signalling, scoping

**Decisions.**
- Range bounds are evaluated lo, then hi, then `AddInt` (`E4101`), each in its own statement. That orders them in C++ too.
- The match scrutinee is evaluated once:
  - Go: the `switch` tag;
  - C++: the `switch` condition, or inside the lambda;
  - TS: the IIFE argument.

  Its preceding statements come first.
- In C++, `signals(Match) = true`, because the default can signal. CONFORMANCE §2.3's const-local binding therefore orders a match expression against other operands. Go's `operands` already hoists earlier operands that can fail.
- Inside loop bodies and case blocks, the existing per-statement operand rules apply unchanged. After a C++ handler returns, loops "carry on" with the helper's fallback value (DECISIONS 19).
- **Scoping:**
  - every C++ and TS case body is braced (C++ "jump to case label crosses initialization"; TS `const` clashes across clauses);
  - Go case clauses are implicit blocks;
  - loop variables are fresh per iteration and never assigned (`E3017`);
  - C++ loop variables are non-const, lets const, vars non-const.
- No `break`, `continue` or `return` can appear inside the existing C++ `sub()` lambdas or match-expression lambdas, because expression arms have no statements.

### Spec text (S1 applies it verbatim; a block a test compares with code moves to the unit that changes that code, §22.2)

**CONFORMANCE §2.2, line 66.** Replace the Statements bullet with:

> - **Statements:** `let` and `var`, with or without a written type; assignment to a `var` (`x = e`, `x += e`, `x -= e`, `x *= e`, `x /= e`; `x op= e` is `x = x op e`, `x` read first, EVALUATION.md §4.1); `if` / `else if` / `else`; `match` and `for` (§2.5); `break`, `continue`; `return`. Every path returns. A written type and every assignment convert the value to the local's type as a storage point does (EVALUATION.md §4.3): its sized type or `Duration` range (`E3201`), its `Float32` rounding (`E3202`), its range refinement (`E3204`). A `var` without a written type has its initializer's type, refinement included (TYPES.md §12.7): after `var x = n` with `n: Int(0..=10)`, `x = x + 100` is `E3204`. A local whose type carries a refinement no translation checks (`where`, a regex, a length, an asset) is `E9001`.

**CONFORMANCE §2.2, lines 67-68**, the Expressions bullet becomes (one text for §4 and §5):

> - **Expressions:** literals of the allowed types (a duration literal is its millisecond count); `if … else …` expressions; `and`, `or`, `not`; `none`; `??` on any optional value; `== none` and `!= none`; an optional local; `match` expressions (§2.5).

**CONFORMANCE §2.2, lines 81-82** (Calls): replace "a translated one (its pure function is called)" with:

> a translated one that does not lead back to the caller (its pure function is called; recursion, direct or through other translated functions, is `E9001`, §2.5)

**CONFORMANCE §2.2, lines 86-91**, the paragraph "Everything else is `E9001`…" becomes (one text for §4-§10; §5's,
§6's, §7's, §9's and §10's changes to it are in it):

> Everything else is `E9001`, naming the construct: `while`, a `for` over anything but a range written in its header or a list parameter or read, element assignment (`x[i] = e`), an expression statement (a `match` arm's included), a pattern binding a name (`c(x)`), recursion, lambdas, comprehensions, collection literals, indexing other than a list's `xs[i]` and the key reads above, every collection method but a list's `len()` (a list's others: `list`), every string and graph method, a record, variant or ref value used other than through its fields, returned or copied (`record`), `x!`, `String(x)`, `pow` with a `Float` exponent, ordering on `String`, calls to non-exported functions, `load`, `fail`, `warn`, `E.members`, `F(a).members` and `F(a).typeName` (TYPES.md §4.3, DECISIONS 306). These are exactly the constructs whose behaviour differs across targets or needs a runtime library.

**CONFORMANCE: new §2.5**, inserted after §2.4 (before line 148's `---`):

> ### 2.5 Control flow
>
> Generated code has neither a step budget nor a call-depth limit (EVALUATION.md §3.3, §12), so a translated function ends by construction and in bounded time: its loops are bounded `for`s, it never recurses, and it has no `while`.
>
> - **`match`** on an enum, a `Bool`, an optional of these, or a variant-typed read of `self` or of a structured parameter (§2.3; the pure function receives the case kind, as for `is`; DECISIONS 438). A pattern binding a name (`c(x)`; `c(_)` binds none) is `E9001`. A `match` on an optional tests presence first: when the value is absent the arm covering `none`, or `_`, runs; otherwise the value is matched as below. Exhaustiveness is TYPES.md §12.6's. Each target writes a `switch` (CODEGEN.md §5.10): one `case` label per member or case an arm names, in the arm's order, and the `_` arm as `default`. A `match` without `_` ends with a `default` that signals `E8304`: every member has its `case`, and every enum value a translated function holds is a member (parameters and reads take members only; literals, lookups and translated calls return members), so only a value made outside Canon (a C++ cast, a Go conversion of an `@codes` integer, an untyped TypeScript caller) reaches it, never a vector. A `match` on a `Bool` is written as an `if`. An arm that covers nothing (`W3601`) is not written.
> - **`for`** over a range written in its header: `for i in a..b` runs its body for `i` = `a`, `a + 1`, …, `b − 1`; `for i in a..=b` up to `b`, and is `E4101` before its first iteration when `b` is the largest `Int` (TYPES.md §13.3). `a` and `b` are evaluated once, `a` first; when `a ≥ b` (`a > b` for `..=`) the body never runs. `i` is an `Int`, a fresh binding per iteration; `_` binds none. `for x in xs` over a list parameter or read runs its body once per element, in order, over the list as it was on entry.
> - **Bounded work.** A `for`'s count is `max(0, hi − lo)` (`hi − lo + 1` for `..=`), where `lo` is the least value `a` can take and `hi` the largest value `b` can take: an integer literal is its value; a parameter, a read of `self`, a `var` and a call of an export fn span their type (a sized type's range intersected with its range refinement; `Int`'s is int64's); a `let` spans its value, within its written type; a loop variable spans its range; unary `-`, `+`, `-`, `*`, `min`, `max` and `clamp` combine their operands' spans; `if`, `match` and `??` span all their branches; anything else spans its type, and an overflow spans int64. A `for` does its count times one plus its body's work, a body the sum of its statements' (the larger of an `if`'s or a `match`'s branches), and a call of a translated function that function's whole work; a `for` over a list counts one (its length is the input's); `xs.len()` spans its element-count refinement, else 0 to int64's largest. A `for` that no other `for` encloses may do at most **1,000,000**: a conformance vector spends at least one step per iteration (EVALUATION.md §12.1) and at most 1,000,000 (§6.5), so a larger worst case could never be checked. More is `E9010`, at the `for`.
> - **`break`** ends the innermost `for`, and **`continue`** starts its next iteration, from inside a `match` arm too.
> - **Recursion** between translated functions is `E9001`, at every call that leads back to its caller (lookups and precomputed reads of `self` are data, not calls): a deep translated call overflows the target's stack, Node.js's near 7,500 frames, before the evaluator's 10,000. Write the repetition as a `for`, or compute it at build time.
> - **`while`** is `E9001`; its message names `for` as the way out.

**CONFORMANCE §6.5, line 315.** Replace the sentence with:

> A vector that exhausts either (a loop nest whose iterations spend more than the cap, §2.5, or a lookup or precomputed method whose evaluation nests past the depth limit) is not an expected outcome: it is `E9009` at the function, and `canon check` and `canon build` fail, because the translation's result on it is unchecked. A function refused by another code of §8 has no vectors.

**CONFORMANCE §8.**
- E9001's trigger becomes "anything outside §2.2 and §2.5".
- Add the row `| E9010 | error | a for that can do more than 1,000,000 units of work (§2.5) |`.
- The runtime-codes paragraph adds "`E8304` (CODEGEN.md §5.10)".

**SPEC §9.1, line 1140.**

> - Recursion is allowed; the step budget bounds it. A translated function (§9.4) never recurses.

**SPEC §9.4, lines 1188 and 1194-1197.**
- First bullet: "- `let`, `var` and assignment, `if` / `else`, `match` (on enums, `Bool`, optionals of these, and variant reads of `self` and of structured parameters), `for` over a range bounded by literals or refined values, `break`, `continue`, `return`;"
- Last bullet: "- calls to other exported functions of the same package, never leading back to the caller."
- The closing paragraph becomes:

> Anything else (`while`, recursion, collections, string functions, non-exported calls) is `E9001`, naming the construct and the way out: compute it at build time in an `export fn` over finite parameters, or keep it out of translated functions; `while` and recursion name `for`. A `for` that can do more than 1,000,000 iterations, counting the loops it nests and the translated functions it calls, is `E9010` (CONFORMANCE.md §2.5).

**TYPES §12.1, line 1172.**

> - Recursion, including mutual recursion, is allowed (the budget bounds it), except between translated functions (CONFORMANCE.md §2.5).

**CODEGEN §5.10.** Add after the paragraph ending "results with `rt.DurationFromMs`." (about line 1707):

> **Statements** (CONFORMANCE.md §2.2, §2.5). A `let` is a local (Go `x := v`, C++ `const T x = v;`, TypeScript `const x = v;`), a `var` a mutable one (Go `x := v`, C++ `T x = v;`, TypeScript `let x = v;`); a Go numeric literal initializer is typed (`var x int64 = 0`) and a C++ `String` local owns its bytes. A written type and every assignment wrap the value in the type's checks, as a result's exit does (CONFORMANCE.md §2.3). A local nothing reads is marked read after its declaration: Go `_ = x`, C++ `static_cast<void>(x);`, TypeScript `void x;`. A `for` over `a..b` evaluates `a` into a local unless it is a literal or a name, then `b` unless it is a literal of `..` (`a..=b`: `rt.AddInt(b, 1)`, `canon::AddInt(b, 1)`, TypeScript `b + 1`, since the evaluator's TS mode checks no range end), and loops `for i := lo; i < hi; i++`, `for (int64_t i = lo; i < hi; ++i)`, `for (let i = lo; i < hi; i++)`. A `for` over a list is Go `for x := range xs.All()`, C++ `for (const auto& x : xs)`, TypeScript `for (const x of xs)`, a sized element widened as a read is. `continue` and `break` are the target's, except a `break` with a `switch` between it and its loop: Go and TypeScript `break loop<N>` with the label on the loop, C++ `goto loop<N>;` to `loop<N>:;` right after it; only a loop such a jump targets is labelled, `<N>` counting from 1 in the function. A `match` is a `switch` on the enum value, or on the case kind a variant read is passed as: one `case` label per member or case an arm names (Go `case A, B:`), each C++ and TypeScript case body in braces and closed by `break;` when it can complete normally, the `_` arm as `default`. Without `_`, the `default` signals `E8304` with ERRORS.md's message: Go `panic(&rt.EvalError{Code: "E8304", Message: "…"})`; C++ `canon::OnEvalError("E8304", "…");`, then `return {};` when the `switch` is outside every loop and each arm ends the function, else `break;`; TypeScript `canonFail("E8304", "…");`. A `match` expression is the same `switch`: Go assigns a fresh local in each arm, C++ returns each arm from `[&]() -> T { switch … }()`, TypeScript from `(($<N>m: X): T => { switch ($<N>m) { … } })(x)`. A `match` on a `Bool` is an `if`. A `match` on an optional first tests presence (Go `if !xOk`, C++ `if (!x)`, TypeScript `if (x === null)`), runs the arm covering `none` or `_` when absent, and otherwise switches on the value (C++ `*x`). TypeScript temporaries are `$<N><role>` (`$1m`, `$1lo`, `$1hi`): a `$` followed by a digit, which neither a Canon name nor a pure function's `$<name>` holds.

**CODEGEN §12.**
- Add `| E8304 | runtime | a translated match without `_` met a value no Canon program holds (§5.10) |`.
- "Codes `E9001`–`E9009`" becomes "`E9001`–`E9010`".

**IMPLEMENTATION-PLAN §4.5, line 543.** The `PExpr` comment, after `//`, becomes (one text for §4-§10):

> Lit, ParamRef, ReadRef, LocalRef, Unary, Binary, Call, CallFn, If, Let, Template, Coalesce, IsCase, Match, NoneLit, Wrap, Unwrap, IsNone, RecordLit, Index, Len, KeyRead, Convert, Block; statements LetStmt, VarStmt, AssignStmt, IfStmt, MatchStmt, ForRange, ForList, BreakStmt, ContinueStmt, ReturnStmt (D-CTLMATCH, D-CTLVAR, D-CTLFOR, D-CTLREC, D-STRUCTPARAM, D-KEYREAD, D-F32ARITH; §4 review rule)

**Guide `internal/cli/guide/emit.md:138-143`** (no golden covers it). The subset sentence lists `var` and assignment (a `var` keeps its initializer's refinement), `match`, `for` over a bounded range (at most 1,000,000 iterations, `E9010`), `break`, `continue`, and calls that are never recursive. `while` and recursion are refused: write a `for`.

### DECISIONS text

> D-CTLMATCH. **`match` in translated functions (CONFORMANCE.md §2.2, §2.5; CODEGEN.md §5.10, §12; ERRORS.md E8304, E9001; amends 365's last sentence).** A translated function may `match` on an enum (closed or opened), a `Bool`, an optional of these, or a variant-typed read of `self` or of a structured parameter (the pure function receives the case kind). Each target writes a `switch`, with one `case` label per member or case an arm names, in the arm's order, and the `_` arm as `default`; a `match` on a `Bool` is an `if`; a `match` on an optional tests presence first; an arm that covers nothing (`W3601`) is not written. A `match` without `_` ends with a `default` that signals the run-time code `E8304`: only a value made outside Canon (a C++ cast, a Go conversion of an `@codes` integer, an untyped TypeScript caller) reaches it, never a conformance vector, and the evaluator needs nothing. A pattern binding a name (`c(x)`) and an expression arm of a statement `match` are `E9001` `construct`. DECISIONS 365's last sentence holds without a new refusal: its own rule already keeps a decoder-made member out of every path into a translated function. Reason: the evaluator has `match` and every target has an exact `switch`; expanding `_` into labels would write thousands of labels for a wide id enum, and folding the last arm into `default` would silently accept a caller's cast.

> D-CTLVAR. **`var`, assignment and typed locals in translated functions (CONFORMANCE.md §2.2; CODEGEN.md §5.10, §9).** A translated function may declare `var x = e` and `var x: T = e`, assign `x = e` and `x op= e` (`+=`, `-=`, `*=`, `/=`; `x op= e` is `x = x op e`, `x` read first), and write a type on a `let`. A written type, and every assignment, convert the value to the local's type as a storage point does (`E3201`, `E3202`, `E3204`); a `var` without a written type has its initializer's type, refinement included. A local whose type carries a refinement no translation checks (`where`, a regex, a length, an asset), a `String` `+=` and an element assignment are `E9001`. A local nothing reads is marked read (Go `_ = x`, C++ `static_cast<void>(x);`, TypeScript `void x;`), which also fixes generated C++ and TypeScript failing `-Wunused-variable` and `noUnusedLocals` on an unread `let` (CODEGEN.md §9, §8.2). Reason: the evaluator rebinds a `var` with a checked store at every assignment; the targets reproduce it with the exit-check helpers.

> D-CTLFOR. **Bounded `for`, `break` and `continue` in translated functions; `while` stays out (CONFORMANCE.md §2.2, §2.5, §6.5, §8; CODEGEN.md §5.10; ERRORS.md E9001, E9010).** A translated function may loop `for i in a..b` and `for i in a..=b` over a range written in the header (`a` and `b` evaluated once, `a` first; `..=` up to the largest `Int` is `E4101` before the first iteration) and over a list parameter (D-LISTPARAM). Its work is bounded statically: a `for` does its count (from the static spans of its bounds: literals, types, range refinements, interval arithmetic) times one plus its body's work, a call of a translated function adds that function's work, and a `for` no other `for` encloses may do at most 1,000,000, else `E9010`. `break` and `continue` are admitted; a `break` with a `switch` between it and its loop is a labelled `break` (Go, TypeScript) or a `goto` (C++). `while` stays `E9001`, its variant `while` naming `for`. Reason: generated code has no step budget, so a loop must end by construction and in bounded time; a conformance vector spends at least one step per iteration and at most 1,000,000, so a larger worst case could never be checked.

> D-CTLREC. **Translated functions never recurse (CONFORMANCE.md §2.2, §2.5; SPEC.md §9.1; TYPES.md §12.1; ERRORS.md E9001).** A call between translated functions that leads back to its caller, directly or through other translated functions (lookups and precomputed reads are data, not calls), is `E9001` `recursion` at each such call; every function of the cycle has no body, and `conform` computes no vectors for a function another code refused. Reason: v0.3 allowed it, and it was broken: Node.js overflows near 7,500 frames, before the evaluator's 10,000-frame limit, so a valid recursive function with a test reaching depth 9,000 built in 452 s, wrote 9,017 vectors and gave a TypeScript conformance test that fails; Go dies with an unrecoverable stack overflow and C++ with `SIGSEGV`; no target can mirror the frame limit, since a stack's size is a host setting.

DECISIONS 414 takes an in-place note: "(Amended by ADR-0027: `E9001` has the variants `construct`, `while`, `recursion`
(D-CTLFOR, D-CTLREC), `list`, `record`, `default` (D-LISTPARAM, D-RECRESULT), `value` (D-KEYREAD) and `realExponent`
(D-POWINT), each naming its way out.)"

### ERRORS.md (applied by S2)

| Code | Variant | Args | Template |
|---|---|---|---|
| E9001 | `construct` (was `-`; the constructor `E9001.At` becomes `AtConstruct`, one call site at `ir/translate.go:225`) | construct:Expr, fn:Name | unchanged (DECISIONS 414's text) |
| E9001 | `while` | construct:Expr, fn:Name | `{construct} is not allowed in translated function {fn}: generated code has no step budget, so its loops must end by construction; write it as a for over a range whose bounds are integer literals or refined values, or compute it at build time in an export fn over finite parameters` |
| E9001 | `recursion` | construct:Expr, fn:Name | `{construct} makes translated function {fn} recursive: generated code has no call-depth limit; write the repetition as a for over a bounded range, or compute it at build time in an export fn over finite parameters` |
| **E9010** (error, ir, CONFORMANCE §2.5) | - | construct:Expr, limit:Int, fn:Name | `{construct} can run its body more than {limit} times in translated function {fn}, counting the loops it nests and the translated functions it calls; bound it by integer literals or refined values, or compute it at build time in an export fn over finite parameters` |
| **E8304** (runtime, gen, CODEGEN §5.10) | - | typ:Name, fn:Name | `the match of translated function {fn} met a {typ} value that is no member: only a cast or a conversion outside Canon makes one` |

- `typ` is the enum's qualified name, or `Kind(<variant>)`.
- Codes rows: `| E9010 | error | ir | CONFORMANCE.md §2.5 | a translated `for` that can do more than 1,000,000 units of work |` and `| E8304 | runtime | gen | CODEGEN.md §5.10 | a translated `match` without `_` met a value no Canon program holds |`.
- ERRORS.md §1.6 (line 262): "`E8301` and `E8302` are rendered from their templates by the generated accessors" becomes "`E8301`, `E8302` and `E8304` are rendered from their templates by the generated code".
- `E9009`: superseded by §12's block (its `steps` and `depth` rows, which CONFORM-REFUSED's commit writes, §22.2); trigger text per §6.5.
- `E8019` `OpenEnumFn`: unchanged.
- All messages have ≤ 4 args, one range per package.

`E9010` (an `ir` error, owned by CONFORMANCE §2.5) and `E8304` (a run-time code of the generated code, owned by CODEGEN
§5.10) are free on `cbcd0eee`; these numbers are final.

### Tests (failing first; each cites CONFORMANCE §2.2 or §2.5, or the rule named)

**Failing-first tests.** Each cites CONFORMANCE §2.2/§2.5 or the relevant rule.

- **IR1:**
  - New `translate/control.txtar`, a body dump with var/compound/typed let/match statement and expression/variant match/Bool→if/unread var. It fails first (today `body none` plus `E9001`).
  - `findings/E9001_20` (while variant): fails first on the message.
  - `E9001_21` (binder `item(r)`, reported at the pattern): fails first.
  - `E9001_22` (expression arm, reported at the call): fails first.
  - `E9001_23` (`var xs = [n]`, then `xs[0] = 1`): the spans change.
  - `E9001_24` stays unused: an optional scrutinee is admitted (this ADR's ruling above).
  - Rewritten: `E9001_1` (while plus admitted var), `E9001_7` (binder plus format spec), `E9001_6` (typed let with a regex: a pin; the Int32 case is admitted now).
  - `TestBound`, `TestTerminates`, `TestBreaksInMatch`, `TestUnread`: fail first (no functions yet).
  - Regenerated: `translate/refusals.txtar` (`named`'s `match t` is no longer E9001; its E9005 stays).
  - The `pexprText`/`blockText` dumper (`ir/translate_test.go:85-159`) learns the new nodes.
- **IR2:**
  - `translate/loops.txtar` (literal, refined, `..=`, `_`, nested, break/continue in an arm).
  - `E9001_25` (self recursion) and `E9001_26` (mutual recursion, two findings).
  - `E9010_1` (`for i in 0..n`, `n: Int`).
  - `E9010_2` (literal 1001×1001 nest, plus a call to a 600k-work fn inside `for i in 0..2`).
  - `TestLoopWork` (table: literal, refined, UInt8=255, min/max/clamp, if-join, let, loop var, overflow→int64, `..`/`..=`/empty).
  - All fail first.
- **CONFORM:**
  - `TestRefusedFnsHaveNoVectors` (CONFORM-REFUSED, wave A): a function refused before and after v0.4, a `while` over its parameter: `E9001` only, `Vectors` nil. Fails first; today its vectors are evaluated and add `E9009`.
  - `findings/E9009_2` rewritten (IR-LOOPS, once `for` translates): a loop nest under the cap but over 1M steps, e.g. `for i in 0..1000 { for j in 0..999 { total += i * j } }`. Fails first on today's code (today it adds `E9001`s).
  - `findings/E9009_1` rewritten: depth via a lookup `L(b: Bool)` whose body nests exactly to the stage-E limit, then exceeds by the caller's frame. **A pin**; prove it can fail with nesting n−1.
  - `build/testdata/conform/E9009_1.txtar` becomes the recursion `E9001` case, "check and build alike", renamed `recursion_refused.txtar` (IR-LOOPS).
- **GO / CPP / TS:**
  - Run-checked control lowering:
    - Go: `go vet` plus `go test -race` of the generated module;
    - C++: g++ and clang++ at -O0/-O2 with `-Wall -Wextra -Wpedantic -Werror`, then `Run<P>Conformance()==0`;
    - TS: tsc 5.0 and current with `--strict --noUnusedLocals`, then `node --test`.

    Each fails first (today `ErrMalformed`, "statement %T").
  - A non-member default test per target. Fails first.
  - Unread let/var compile tests: C++ and TS fail first (`-Wunused-variable`, TS6133); Go is a pin.
- **Pins in every generator:** the existing translated goldens (`examples/pipeline`, `examples/features/ts`) stay **byte-identical**. Equivalence is the acceptance.

**The example (fix its content so a wrong lowering changes a vector).** Every fn keeps an unrefined `Int` parameter, so it stays translated under item 3.
- `score(t: Tone, n: Int(0..=20), x: Int)`: a statement match in `for i in 0..n` with `soft => { if i == 3 { continue } total += i }`, `loud => { if i == 5 { break } total += i * 2 }`, `mid => { total -= 1 }`; then `let bonus = match t { soft => 1, _ => 2 }` and `let sign = match x > 0 { true => 1, false => -1 }`.
  - The right `break` gives `score(loud, 20, 1) = 22`; a switch-only break gives 372.
- `graded(g: Grade @codes, k: Int(0..=10), x: Int)`: a terminating match, and a `for i in 1..=k { for j in 0..i {…} }` nest.
- `narrowed(n: Int(0..=10), d: Int)`: `var x = n; x = x + d`; vectors expect `E3204`.
- `typed(n: Int)`: `let small: Int8 = n + 1` (with `expect typed(127) fails E3201`), plus an unread var.
- `Chest.bonus(self, x: Int)`: a match on a variant field of self, and `for i in 0..level` with `level: Int(1..=20)`. Test receivers cover every case.

**Goldens that move.**
- `internal/ir/testdata/findings/E9001_1`, `_6`, `_7`, plus new `E9001_20`–`26` and `E9010_1`–`2`
- `internal/ir/testdata/translate/refusals.txtar`, plus new `control`/`loops`
- `internal/conform/testdata/findings/E9009_1`, `_2`
- `internal/build/testdata/conform/E9009_1` (renamed `recursion_refused.txtar`)
- `internal/diag/testdata/messages.txtar`
- the goplan dumps if they print locals
- new `examples/features/control/expected/**`
- No existing example golden.
- **The optional and structured-parameter scrutinees (this ADR's rulings)** need §5's optionals and structured
  parameters, so they are built by IR-BODY (`translate/optionals.txtar`: a `match` on a `Bool?` parameter with a `none`
  arm, on a `Tone?` with `_`, and on a variant read of a structured parameter; `translate_match.go` granted), by GO-,
  CPP- and TS-STRUCT (the presence test before the `switch`), and by EX-STRUCT (`none` vectors). IR-CONTROL and
  EX-CONTROL keep enum, `Bool` and `self`-variant scrutinees. `E9001_24` is not written.

### Units

| Unit | Packages | Tier and reason | Size | After |
|---|---|---|---|---|
| S2 | `spec/ERRORS.md` rows, `internal/diag` regen, `ir/translate.go:225` → `AtConstruct` | orchestrator: registry text plus a 1-line fixup | XS | S1 |
| IR-CONTROL | `internal/ir`: every new node (`pexpr.go`), `walk.go` (`Inspect`, `Bound`, `Terminates`, `BreaksInMatch`, `Unread`), a statement dispatch table (DECISIONS 26), `translate_stmt.go` (var, assign, typed let), `translate_match.go`, the `while` refusal, `NoMemberFailure`, Go plan locals (`letNames`→`Bound`), Go import marks; granted `internal/testkit/progen/ops_emit_test.go` (the `E9001` operator's site, `var total = n`, becomes a construct v0.4 keeps refused: a `while`), `internal/testkit/golden/testdata/membership/refused.txtar` (its `match` becomes a `while`, so `TestMembershipIsNeverTranslated` keeps a refused body), and new `internal/gen/go/testdata/findings/E8304_1.txtar` and `internal/gen/go/nomember_internal_test.go`, which renders it through `ir.NoMemberFailure` as `TestE8302Message` (`internal/gen/go/inputs_internal_test.go:14`) does | opus: frozen-IR additions, store-check semantics tests can miss | L (~550 prod lines) | S2 |
| IR-LOOPS | `internal/ir`: `for`/`break`/`continue` translation, `translate_loops.go` (intervals, work, `E9010`), `translate_recursion.go` (SCC, `E9001` recursion, `Body=nil`); granted `internal/testkit/progen/ops_emit_test.go` (an `E9010` operator; the `E9009` operator, a recursive `zzDeep` today, becomes a loop nest under the work cap whose vector passes 1,000,000 steps), `internal/conform/testdata/findings/E9009_2.txtar` (rewritten as that loop nest) and `internal/build/testdata/conform/E9009_1.txtar` (renamed `recursion_refused.txtar`, the recursion `E9001` case) | opus: interval arithmetic and graph semantics | M (~450) | IR-CONTROL |
| GO-CONTROL | `internal/gen/go` (`pure.go`, `pure_expr.go`, `translated.go` `storeChecks`) | sonnet: run-checked by vectors and goldens | M | IR-LOOPS, GO-FMA |
| CPP-CONTROL | `internal/gen/cpp` (`translate.go` split into `translate_stmt.go`; `signals.go` and `fns.go` walkers onto `ir`; `storeChecks`; unread markers) | sonnet with an opus review: goto, braces, `-W` flags | M | IR-LOOPS, CPP-CONF-TABLE |
| TS-CONTROL | `internal/gen/ts` (`tr.go` split into `tr_stmt.go`, `$<N>` temps, labels, IIFE, `void x;`, `canonFail` unit) | sonnet | M | IR-LOOPS, TS-BRAND |
| CONFORM-REFUSED | `internal/conform` (skip `Body == nil`; `expect.go:72,75` pass the vector's inputs to `E9009`; `findings/E9009_1.txtar`); the orchestrator writes §12's `E9009` rows into ERRORS.md and runs diaggen in its commit. It lands first in the run (wave A), so no refused function's vectors are ever evaluated while the new refusals land | sonnet | S | S2, CNF-CAP |
| EX-CONTROL | `examples/features/control` (source plus goldens) | sonnet | S | GO-CONTROL, CPP-CONTROL, TS-CONTROL, GOLDEN-CONF-RUN |

- At most two units run heavy tests at once.
- The spec sync (S1) is orchestrator work.
- IR-CONTROL and IR-LOOPS run before §5's IR-SIG and IR-BODY and §6's LK-IR-KEY (one translator, one builder at a time;
  §22.2's `internal/ir` queue; §5's list loop reuses `ForRange`'s machinery).
- The guide lines (`emit.md`) go to GUIDE (§22.4). §22.2's units table is the one S3 reads.

### Forecast: what a builder will most likely get wrong

1. **A plain `break` inside a Go/C++/TS `switch`** only leaves the switch. It is silently wrong unless the example makes it observable (the `i == 5` design above).
2. **Forgetting one walker** among the four duplicates. Mitigation: the single `ir` walker, used by everyone.
3. **TS or C++ case bodies without braces**, or a missing trailing `break;` (fallthrough).
4. **The C++ default:** `return {}` versus `break`, and `-Wreturn-type`.
5. **Go: no `default` on a terminating match** gives "missing return".
6. **Not snapshotting `hi`** (TS re-evaluates `i < expr` on every iteration), or evaluating hi before lo.
7. **Using `canonAdd` for TS `..=`**, which adds a spurious `E8303`.
8. **Missing assignment store checks on untyped vars** (surprising semantics; the narrowed and sized probes pin them).
9. **Overflow in the interval and work arithmetic**: it must saturate (`math/bits` or `big`).
10. **Recursion edges.** Count translated→translated only; set every SCC member's `Body = nil`; make `conform` skip them.
11. **A dead `_` arm emitted as `default`.** It would change non-member semantics; drop it.
12. **A `Bool` match emitted as a `switch`** (clang `-Wswitch-bool`).
13. **Unused labels**: a Go error, a C++ warning.
14. **IIFE or temp names shadowing Canon locals**: use `$`.
15. **MSVC is unverified.** A match with only `_` gives a `switch` with only `default:` (C4065 at /W4).

### Gaps the research left, with this ADR's answers

1. **Translated recursion fails TS conformance in v0.3** (Q6). Fixed by refusing recursion.
2. **Unread `let` breaks C++ `-Wall -Werror` and TS `noUnusedLocals`** today. Fixed in CPP-CONTROL and TS-CONTROL with markers, as a bug.
3. **`conform` computes vectors for refused functions.** Skip `Body == nil` (CONFORM-REFUSED).
4. **Evaluator, out of P1's scope:** open-range iteration `a..` wraps silently past INT64_MAX (`eval/lists.go:337-345`: `n++` with no overflow check), producing wrong values until `E4401`. Recommend `E4101` when the next value passes INT64_MAX, as its own v0.4 eval bug unit.
5. **Test vectors are uncapped** (9,017 from one recursive test call; 452 s). Recursion's refusal removes that source; loops in tests remain author-driven. Note it for item 10's scale probe.
6. **Arms of a match over an enum read from self** are covered only by test receivers (as if-chains are today). Document it in the guide; no vector change.
7. **Optional scrutinee (P2):** if P2 admits optional values, lift the refusal with:
   - Go: `if !xOk { <none arm> } else { switch x {…} }`;
   - C++: `if (!x) {…} else switch (*x)`;
   - TS: `if (x === null) {…} else switch (x)`.


Answers: 1-3 are fixed in this section (D-CTLREC, D-CTLVAR, CONFORM-REFUSED); 4 is a wrong value, so §18 adds the unit
EVAL-OPENRANGE (`E4101` when an open range's next value passes the largest `Int`); 5 goes to §12's vector cap; 6 goes to
the guide; 7 is this section's ruling above.

### Frozen contracts

- IMPLEMENTATION-PLAN §4.5 Emit IR, additively:
  - PExpr gains `Match` (and the `MatchArm` type);
  - Stmt gains `VarStmt`, `AssignStmt`, `MatchStmt`, `ForRange`, `BreakStmt`, `ContinueStmt`, and `ForList` (D-LISTPARAM);
  - `LetStmt` gains `Check *TypeRef`;
  - the stale comment is refreshed.
- §4.4 diag registry (generated): `E9001` variants (constructor `At` becomes `AtConstruct`/`AtWhile`/`AtRecursion`), `E9010`, `E8304`.
- Read only: `check.Info` (Matches, Uses, Defs, Types, Conv), the syntax nodes.
- Unchanged: `eval.Host`, `api/canon.go`.

### Sovereign impact (for the reply)

- 551 export fns in 185 files. 15 are translated: ReviewLimits ×5, promoAutomationNumber, promoAutomationCountIsOne, rankPeriodId, encode/decode ×6, levelDownDelta. Their conformance files number 11 across Go, C++ and TS.
- None uses the new constructs, none recurses, none has an unread `let`. **Generated output is unchanged.**
- 49 export fns use control flow (34 match, 15 for, 12 var, 1 while). All are lookups or precomputed, run in the evaluator, and are unaffected.
- Opportunities only:
  - `rankPeriodId`'s `if kind == …` chain could become `match kind`;
  - L-0148's phase-2 formulas, not yet written, will use `match`.
- No consumer migration. The reply mentions the new runtime code `E8304`, which C++ handlers can see only after a cast.
- New refusals for existing programs: recursion between translated functions (`E9001` `recursion`; 0 in Sovereign), and
  `E9010` (0).

## 5. Structured inputs and results (DECISIONS D-STRUCTPARAM, D-OPTPARAM, D-LISTPARAM, D-RECRESULT, D-STRUCTVEC; retires E9003; extends 365)

ADR-0025 item 2. Probes ran in `/var/tmp/canon-040-plan/P2/` (packages `shop`, `holder` and `refuse`, built with canon
0.3.0; their Go, C++ and TS outputs compiled and run; a Go copy-cost benchmark against admin's generated `items`).

**The design in one paragraph.** Structured values cross the pure-function boundary as their leaves. A record, optional
record or variant parameter is *structured*: the public function takes it whole (Go `*R`, C++ `const R&`, TS `R`), and
the pure function receives only the paths the body reads of it, exactly as it receives `self`'s paths today (CONFORMANCE
§2.3); its values come only from the package's test calls, as receivers' do. Optional scalars and lists of scalars are
passed as values and get generated candidates. Record results are built inside the pure function, each field checked
when written, then built through the make hooks. So a conformance file never constructs an input record, and the
evaluator's projection machinery, the read naming and the TS entry checks are reused unchanged in shape.

| # | Decision |
|---|---|
| D1 | Record, optional-record and variant parameters are structured: flattened into read paths with a root. `ir.Read` gains `Param` and `Presence`. |
| D2 | A Go record parameter is `*R`, not `R`. **This explicitly amends ADR-0025 item 2, which says "by value in Go".** Evidence is in Q2. |
| D3 | Optional parameters are admitted and **E9003 is retired**. Optionals become first-class in bodies: `none`, wrapping, `??`, `== none`, narrowing, optional `let`, optional results and optional arguments. Postfix `x!` stays E9001. |
| D4 | Lists of scalars are admitted as parameters and as reads. Operations: `xs.len()`, `xs[i]` (E4002, negative indices count from the end), and `for` (owned by P1). Elements and element count are checked on entry. Every other list method is E9001 (new `list` variant). |
| D5 | Maps are refused: new E9006 `map` variant, with its way out. |
| D6 | Variant parameters are admitted. They become a kind read plus case-field reads, through whatever P1 admits for a variant field of `self`. `V?` is refused. |
| D7 | Record results are built through the hooks. Only "buildable" records are admitted (§5.7 below). A record-typed path may be copied into the result. New E9004 variants and a new E9007 `field` variant. |
| D8 | `ref T` parameters are admitted exactly where P3 admits reading a same-package table by key. They are flattened like a record, with no entry check (Q8). |
| D9 | Conformance: structured inputs are tuples from test calls; new candidate rows for `T?` and `[T]`; results compared field by field; new E9008 `param` variant. |
| D10 | DECISIONS 365 is extended: an opened enum is judged on what the body reads of a structured parameter, not on the parameter's whole type. |


D8 of the research (admitting `ref T` parameters) is not adopted: §6.4 keeps `ref` parameters out of translated code.

### 5.1 Today: self reads, public signatures, record types, how records are built

**How `self` reads become parameters [reading].**
- `translate_read.go:61-87` (`selfPath`) accepts chains of `.f`/`?.f` rooted at `self` or a bare field. `:91-119` (`fieldRead`) requires every step but the last to be a record; an optional step sets `Read.Optional`.
- `:212-229` (`use`) admits an optional read only left of `??`, a variant read only left of `is` (the pure function receives the case kind), and a scalar otherwise. A ref read is E9006 `read` (`:232-235`).
- `:250-267` (`nameReads`) sorts reads by field declaration order, depth first, precomputed methods after fields. The name is the path joined with `_`. `self_` is prefixed when the name equals a declared parameter's. Any other collision is refused with E9001.
- IR: `fn.go:53-58` `Read{Name, Path, Type, Optional}`; `pexpr.go:33-39` `ReadRef`. Spec: CONFORMANCE §2.3 l.97-104.
- In TS mode the evaluator reads every maximal `self` path once on entry and checks it against the safe range (E8303): `eval/tsmode.go:22-49`, `:113-131`. Go and C++ do not check reads.

**Public signatures today [reading + probe].**
- **Go** (`gen/go/translated.go:150-163`, `reads.go:19-68`): `func (self *Item) HealFor(missing int64) int64`.
  - The wrapper reads storage directly, e.g. `self.heal`.
  - An optional path becomes nil-checked locals passed as `(bonus_value, bonus_valueOk)`.
  - Arguments widen through `toPure` (`translated.go:212-225`).
- **C++**: the inline member `int64_t HealFor(int64_t missing) const` calls `detail::Item_healFor(heal_, [&]{…bonus_…}(), missing)`.
  - Pure functions sit in `detail` *before* the classes (CODEGEN §2.7 step 4, l.398) [probe `out/cpp/shop/shop.gen.h:61`].
- **TS**: a free function `export function itemHealFor(self: Item, missing: number): number { return $itemHealFor(self.heal, self.bonus?.value ?? null, missing); }` (`gen/ts/translated.go:119-169`) [probe].
- A package-level fn is public and pure at once (CODEGEN §5.10 l.1704).

**Generated record types per target [reading + probe].** The type has the same shape in every mode.
- Go: a struct with unexported fields and pointer-receiver getters. Nested records are stored as `*R`, an optional scalar as `x` plus `x_ok`, a list as `rt.List[T]` [probe `shop.gen.go`].
- C++: a class with private `f_` members. Nested records are held by value; an optional record is `std::optional<R>` (or `unique_ptr` when recursive, §7.2). Getters are inline; a record field returns `const R&`, an optional record returns `const R*`. Friends: `detail::<P>Access`, `detail::<P>Make`, and in JSON modes `detail::Decode`.
- TS: a `readonly` interface; a table-row record has `id?` and `retired?` (§5.4).
- Modes differ only in how values are built, and `types` mode has no precomputed getters (E8014).

**Every way generated code builds a record today [reading + probe].**
- **Go**
  - `baked`: composite literals `T{…}` for its own records (`records.go:177-206`).
  - Records of other packages go through `<pkg>.Make_<T>(…)` with nested addresses `&[]T{…}[0]` [probe `holder.gen.go:40`].
  - `data`/`types`: `decode<T>(…, out *T)` fills its own records; `decode_<gopkg>_<T>` readers build foreign records through hooks.
  - The hooks `Make_<T>`, `MakeEntry_<T>` and `Make_<Element>Row` are exported in every mode. The `data`-mode pipeline golden has `Make_Potion`.
  - `T{}` (the zero value) is also possible.
- **C++**
  - `baked`: `detail::<P>Access::Build` (a friend).
  - JSON modes: `detail::Decode` (a friend), plus `T::Decode`/`Parse` in `types` mode.
  - Foreign records: `detail::Read_<path>_<T>`, which calls `detail::<P>Make::<T>(…)`. The hooks exist in every mode.
  - A public default constructor.
  - A `types`-mode default holding a record is a function-local `static const` (DECISIONS 386).
- **TS**
  - `baked`: frozen object literals (`canonFreeze`, `$r`).
  - Decoders build object literals.
  - No hook exists (§5.14): any literal that satisfies the interface is a value.

**Can a translated fn of package P build a record of P?** Not today. The result is E9004 and the literal is E9001, because `exprTable` (`translate_expr.go:17-25`) has no handler for `BraceLit`/`TypedLit` [probe `refuse.canon`: `mk` gives E9004 plus E9001]. The mechanism already exists and the spec anticipates this use: CODEGEN §2.8 l.549-551 says "A translated function body (§5.10) of Q that writes a record literal of P builds it the same way, through P's hook."

**And a record of an imported package?** Same mechanism. Verified:
- Go: `shop.Make_Item(40, &b, &st, shoprt.MakeList([]int64{1}), …)` from another package [probe `out/go/use/use_test.go`, `go test` ok].
- C++: `detail::ShopMake::Item(…)` from another translation unit, under `g++ -std=c++17 -O2 -Wall -Wextra -Werror -ffp-contract=off` [probe `out/cpp/use.cpp`, runs "ok", conformance 0 failures].
- TS: an object literal under tsc 5.0.4 strict [probe `out/ts/use.ts`, node ok].

**Two facts that bind the design [probe].**
1. A Go hook takes the stored export-fn results as parameters: `Make_Item(…, isHeavy bool)`. So a record whose type has precomputed or finite-parameter methods cannot be built at run time.
2. In Go a by-value result cannot chain pointer getters: `shop.Make_Bonus(1, "").Value()` fails vet with "cannot call pointer method Value on shop.Bonus".


### 5.2 Record parameters (D-STRUCTPARAM)

**Facts.**
- Today a record parameter is E9006 `param`, and `b.value` in its body is E9001 [probe `refuse.canon`: `rp` and `fp`].
- Copy cost, measured with Go 1.25 on a Ryzen AI 9 HX 370 against admin's generated `items` package [probe]:

| Passing `items.Item` (Resource's widest record, 167 storage fields) | Cost per call |
|---|---|
| By value (`sizeof(items.Item)` = **1024 bytes**) | 14.56 ns |
| By pointer | 1.27 ns |
| Flattened to two read values | 0.99 ns |

- C++ `const Item&` makes no copy [probe compile]. A TS object is passed by reference [probe].
- Consumer code already takes `*items.Item`: 12 functions in monitoring's `gamecat/catalogue.go:310` and `itemcard.go:364-573` [scan of the Sovereign tree, read-only].

**Problem.** Should the pure function take the record whole or its read paths? And how should Go pass a record?

**Decision D1 — flatten.** A record, optional-record or variant parameter is structured.
- The pure function receives one parameter per distinct path the body reads of it. These come after `self`'s reads and before the non-structured parameters. Within one parameter they follow field declaration order, depth first, precomputed methods after fields.
- A read is named `<param>_<path joined with _>`. A read of the parameter itself is named `<param>`: that is a variant's kind, or the presence of an optional record (D3).
- A `self` read whose name equals a declared parameter's name **or a structured read's name** takes the `self_` prefix. Any remaining collision stays E9001 (existing behaviour).
- Reads follow `self`'s rules (§2.2 below):
  - A path goes through record fields, optional records (the read is then optional), and cases (the read is optional; see Q6).
  - It ends on a scalar, a list of scalars (Q4) or a variant.
  - A precomputed method of the parameter's record is read like a field.
  - A ref, map, list of records or `@ts(bigint)` field is E9006 `read`.
- Reads are not checked in Go or C++, as for `self`: a record comes from a decoder that checks its refinements (DECISIONS 399), or from a test.
- In TS, each integer or Float read is checked on entry (E8303 / E4104) before any declared parameter. All such checks give E8303, so the order among reads does not matter.
- **Nested records** are paths through record steps, e.g. `p_stats_atk`.
- **Optional fields** work as today: `p.bonus?.value ?? 0` reads `p_bonus_value` as an optional.
- **Several record parameters** work: each has its own prefix.

**Records of another package: admitted.**
- The public function reads them through their public getters (Go and C++) or properties (TS). These exist in every mode.
- A precomputed getter exists whenever the owner builds: E8014 refuses it in the owner's own `types` emit.
- The owner's emit for the target is already required (E8004, CODEGEN §2.8, "every package an emit's types reach").

**Public signatures** (rule: CODEGEN §5.10):
- Go `p *R` (D2); C++ `const R& p`; TS `p: R`.
- A method, or a package fn with a structured parameter, gets a public function separate from the pure one.
  - Pure names for package fns: Go `goLowerFirst(Public)`, escaped by the plan (`select` becomes `select_`); C++ `detail::<fn>`; TS `$<name>`.
  - The public function reads the paths through getters for its own and other packages' records alike. This is new code beside the storage-based reading of `self`.

**D2 — Go `*R`, an explicit amendment of ADR-0025's "by value in Go".** Reasons:
1. The 1024-byte copy costs 11× a pointer [probe].
2. Every Go accessor hands out `*R` (CODEGEN §4.2 l.977: a record getter returns `*R`; lookups return results "like field getters"). By-value forces `*p` at every call site.
3. Immutability is already guaranteed by DECISIONS 4 (private fields, no setters), so a pointer loses no safety.
4. A nil pointer is API misuse and panics in the wrapper, exactly as calling a generated method on a nil receiver does today.

If Louis keeps by-value, only the public parameter type changes: the pure function does not see it.

**Alternatives rejected.**
- *Pass whole and read through getters in the pure body:* conformance files would have to build records in each target. That means hooks with every field, stored results for every unread method, no hook for records with resolved refs in `data`/`types` emits (DECISIONS 363), and deep TS objects.
- *Go by value:* the measured 11× cost and an un-idiomatic API.

**Code.**
- `internal/ir`: `fn.go` (`Read.Param int` where −1 is self, `Read.Presence bool`); `translate_read.go` (`selfRead`/`selfPath`/`fieldRead` generalised to a root; ordering key prefixed by root+1; naming). About 180 lines.
- `gen/go`: new `params.go` (public reads through getters, optional/case/nil steps), about 180 lines.
- `gen/cpp`: new `params.go` (getters: `GetX()`, `const R*` lambdas, `AsCase()`), about 180 lines.
- `gen/ts`: `readExpr` generalised to the root `p`, about 60 lines.

**Diagnostics.** E9006 `param` text updated; E9006 `read` text updated (Q11).

**Tests.**
- Failing first: `internal/ir/testdata/translate/structured_params.txtar`. It shows `p_x` naming, `self_` on a clash with a structured read, the order (self, then params, then scalars), a foreign record, nested and optional paths, and a precomputed method of the parameter.
- Rule ids: CONFORMANCE §2.1, §2.3.
- `gen/*` conformance runs (Go `go test`, C++ compile+run, TS `node --test`) on `examples/features/structured`.

---

### 5.3 Optional parameters `x: T?` (D-OPTPARAM)

**Facts.**
- E9003 is raised for any optional parameter (`rules_decl.go:59-66`; ERRORS l.1460, l.1472).
- An optional type is infinite (`types/composite.go:124-130`), so such a fn is never a lookup.
- `??` works only on an optional read of `self` (`translate_ops.go:95-113`).
- The conversion `T` to `T?` (`check.ConvWrap`, `check/constants.go:40`) is refused by `convert` (`translate_expr.go:49-70`).
- Narrowing by `x != none` is language-level (TYPES §6.6, DECISIONS 17).

**Decision D3.**
- **Admitted parameters:** `T?` for a scalar `T` (the scalars of CONFORMANCE §2.1), and `R?` (structured, 5.2).
- **Representation:**
  - Pure and public scalar optional: Go `x T, xOk bool`; C++ `std::optional<T>` (`String`: `std::optional<std::string_view>`); TS `T | null`.
  - Public `R?`: Go `*R` (nil means none), C++ `const R*`, TS `R | null`.
- **Optional values are first-class in bodies:**
  - Sources: `none`, an implicit wrap (`ConvWrap`, its inner conversion `IntLitToFloat` or nothing), optional parameters, optional reads, optional `let`s, and calls that return optionals.
  - Sinks: left of `??`; `x == none` / `x != none`; narrowed use; an optional field of a returned record; an optional result; an optional argument.
  - In Go an optional expression is a pair `(v, ok)`: `none` is `(zero, false)`, wrapping is `(e, true)`, an optional `let` is two locals.
- **`??`:** `x ?? y` evaluates `y` only when `x` is none.
- **Narrowing:** a use the checker typed `T` under a fact on `x` becomes `Unwrap`: Go `x`, C++ `*x`, TS `x!`. `x == none` becomes Go `!xOk`, C++ `!x.has_value()`, TS `x === null`.
- **Presence of an optional record path** (`p != none`, `self.bonus == none`): a *presence read* (`Presence: true`), typed Bool. It is named like any read: `p`, `bonus`.
- **Entry:** an optional parameter is checked only when present (representability, width, range). This matches the evaluator, whose `walk` returns `none` unchecked (`eval/store.go:57`).
- **Candidates** (§6.2): `none` ∪ the candidates of `T`.
- **E9003 is retired.** It has no trigger left. Retired numbers are never reused (ERRORS l.27). Whether `Bool?` or `E?` count as finite lookup domains is P3's call; E9003 stays retired either way.
- `x!` stays E9001 (`construct`): it would need a fourth error code and helper, and `??` or narrowing cover it.

**Rejected:** a Go `*T` for optional scalars (allocates and breaks the getter form `(T, bool)` of CODEGEN §4.3); keeping `??` restricted to `self` (an arbitrary asymmetry).

**Code.**
- `internal/ir`: new `translate_opt.go` (about 150 lines: `NoneLit`, `Wrap`, `Unwrap`, `IsNone`, `??` generalised, optional `let`s, narrowing detection by comparing `info.Types` with the declared type); `pexpr.go` (+4 nodes); `rules_decl.go` (−8).
- `gen/*`: optional expressions, about 120 lines each.
- `eval`: none.

**Diagnostics.** E9003 rows removed and added to the retired numbers, in IR-SIG's commit (§22.2), when its check goes.

**Tests.**
- `translate/optionals.txtar`.
- Conformance vectors with `none` in all three targets.
- `E9003_1.txtar` deleted (its program becomes a positive case).
- `internal/ir/text_forms_test.go:116-131` must expect E9004 (the `Range` result) instead of E9003.

---

### 5.4 List parameters `[T]` (D-LISTPARAM)

**Facts.**
- E9006 today [probe `lp`].
- Getters: Go `rt.List[T]` (`rt.go`: `List`, `MakeList` "for generated code", `At` panics like a slice); C++ `const std::vector<T>&`; TS `ReadonlyArray<T>` (CODEGEN §4.2).
- STDLIB §4.1: `xs[i]` gives element `i`, negative counts from the end, and fails with E4002 unless `-len ≤ i < len`. The message is `index {index} out of range for length {n}` (ERRORS l.1100).
- The evaluator converts a list element by element, in order (width, then range), then the length refinement (`eval/store.go:63-78`, `walk.go:70-80`; DECISIONS 399's order).

**Decision D4.**
- **Admitted:** `[T]` with `T` a scalar (Bool, any integer, Float, Float32, String, Duration, enum). This covers parameters, and reads through `self` or a structured parameter with no optional step.
- **Types** (public = pure, no copy): Go `rt.List[T]`, C++ `const std::vector<T>&`, TS `ReadonlyArray<T>`.
  - `T` is the getter element type, sized widths kept. A read widens it: `int64(xs.At(i))`, `rt.DurationToMs`, `static_cast<int64_t>`, `.count()`.
  - `rt.MakeList` becomes documented API (a runtime wraps its slice without copying), changing CODEGEN §6.3. Alternative: `[]T` in public and a split everywhere; rejected for two forms.
- **Operations**, the minimal portable set:
  - `xs.len()` returns Int: Go `int64(xs.Len())`, C++ `static_cast<int64_t>(xs.size())`, TS `xs.length`. No error.
  - `xs[i]` with `i: Int`: element `i < 0 ? i + n : i` if `-n ≤ i < n`, else **E4002** in every target, TS included. Helpers: Go `rt.Index(xs, i)`, C++ `canon::At(xs, i)` (on a returning handler, a `const T&` to a function-local `static const T{}`, generalising DECISIONS 19's fallback), TS `canonAt(xs, i)`. Runtime text (ERRORS §1.6): `no element at that index or key`, the one `E4002` pair every `E4002` helper uses (§6's key reads too).
  - `for x in xs`: P1's.
  - Everything else (`isEmpty`, `first`, `last`, `get`, `contains`/`in`, `indexOf`, `sum`, `min`, `max`, slices, `+`, lambda methods, comprehensions) is **E9001 `list`**, whose way out is a `for` loop. Each has a one-loop equivalent in the subset, so admitting it adds three helpers and spec rows but no expressiveness; a loop also states `sum`'s addition order explicitly.
- **Entry checks** for a list parameter, in this order:
  1. Representability: in TS each integer element is safe (E8303); in every target each Float element is finite (E4104).
  2. For each element in order: its sized type (E3201), written only where the element type does not already guarantee it (TS), then its range refinement (E3204).
  3. The element count refinement (E3204, through `CheckIntRange` on the length).
- `where`/regex/`String` length on elements stays E9007 `param`.
- **Refused:** `[T]?`, lists of records, variants, lists, optionals or refs (E9006 `list`); maps (Q5). Way out for lists of records: one list per field the body reads, indexed together (`counts[i]` gives E4002 if a list is shorter).
- **Candidates:** Q9.

**Code.**
- `ir`: new `translate_list.go` (about 100 lines: `Len`, `Index`, list-method refusal); a list read in `fieldRead`.
- `eval` TS: `unsafeInt` made recursive for lists in `storeArgs` and `tsRead` (about 20 lines).
- Runtime helpers: Go `rt.Index` (+12), C++ `canon::At` (+15), TS `canonAt` (+8, reserved name).
- `gen/*`: list types, entry loops, list literals in tests.

**Tests.**
- `translate/lists.txtar`.
- Vectors: `xs[-1]`, `xs[len]`, index on `[]` (E4002 everywhere), an element out of range (E3204), a count over its bound (E3204), TS `2^60` elements (E8303).
- `refusals.txtar` changes: `Bag.first` (`self.items[0] + n`) now translates. Replace it with `self.items.first()` (E9001 `list`) to keep decision 194's intent.

---

### 5.5 Map parameters: refused (D-LISTPARAM)

**Facts.**
- Canon maps keep insertion order (TYPES §9.2). The generated forms keep source order (`rt.Map`, `canon::FlatMap::FromEntries`, a TS `Map`).
- But `rt.MakeMap` and `FlatMap::FromEntries` are "for generated code" [probe `canon_runtime.h:301-315`].
- A runtime building one from its own hash map gets an arbitrary order. A body iterating it, for example summing Floats, would round differently from run to run and from target to target.

**Decision D5.** Refuse with **E9006 `map`**. Way out: pass the values the body looks up as parameters, or the keys and the values as two lists, which lists of scalars allow. Reasons: no use case in the roadmap or L-0148; `for` plus two lists covers it; admitting maps would bless two "for generated code" constructors.

---

### 5.6 Variant parameters: the kind and the case fields (D-STRUCTPARAM)

**Facts.**
- `is` works today on a variant-typed path of `self`, and the pure function receives the kind (`translate_ops.go:116-132`).
- A path *through* a case is refused (`fieldRead` finds no fields).
- Variant getters (§5.5): Go `Kind()`, `AsX() (*Case, bool)`; C++ `GetKind()`, `const Case* AsX()`; TS the wire-name `kind` discriminant.

**Decision D6.**
- A variant parameter `v: V` is structured.
- Its kind read is `v` (empty path), as today's `self` variant read.
- Its case-field reads are paths with a case step: `v`, then the case, then the field, named `v_item_count`. Such a read is **optional, present iff the case holds**, so it reuses optional reads.
  - Go: `if c, ok := v.AsItem(); ok { … }`.
  - C++: `if (const auto* c = v.AsItem())`.
  - TS: `v.kind === "item" ? v.count : null`.
  - Under narrowing (`is`, or a P1 `match` binding) a use is `Unwrap`.
- Public: Go `v *V`, C++ `const V& v`, TS `v: V`.
- P1 owns `match`, so the case-step read form must be **one rule shared with P1** for variant fields of `self` too.
- `V?` is refused (E9006 `param`); way out: add a case meaning "none".
- Variant *results* are refused (E9004 `type`); way out: return a record or an enum.

---

The case-step read is one rule with §4's `match` and `is` on a variant field of `self`: the unit that builds §4's
variant `match` (IR-CONTROL) and this section's IR-BODY share `internal/ir`'s read code, so they run one after the other
(§22.2).

### 5.7 Record results (D-RECRESULT)

**Facts.**
- The evaluator builds a record literal in the order its fields are written. For each field it evaluates the expression, then stores (checks) it against the field type, before moving on (`eval/records.go:37-60`, `:117-139`). Then come the defaults for unwritten fields, which are constants.
- At `return`, storing a record checks nothing: `walk` does not descend into records (`store.go:56-81`).
- Instance checks never run on function results (EVALUATION §8.1: "Instances created and dropped inside functions (temporaries) are not checked"). So conformance holds without them.
- Hooks check nothing (CODEGEN §5.15 l.1994).

**Decision D7.**

*What can be returned* (new CONFORMANCE §2.6, "Records a translated function builds"). A record type `R` of any package can be built when:
- every field is a scalar, an optional scalar, a buildable record, or an optional one;
- no field reaches `R` again;
- every field refinement is a range or sized type;
- no field is a runtime input;
- `R` has no stored export fn (precomputed or finite-parameter; the hook would need its results [probe]);
- `R` declares no `check` (`warn`s are allowed).

Refusals:
- a field of another type: E9004 `field`;
- a stored export fn: E9004 `stored`;
- a check: E9004 `check` ("a record built at run time is never checked");
- an input field: E9004 `input`;
- a pattern, `where` or String length on a field: **E9007 `field`**.

Admitted results: the existing scalars and `ref T`; `T?` of those; a buildable `R`; `R?`.

*How records are built in a body:*
- A record literal (typed or untyped) may appear only as a returned value: directly, as a branch of an `if` expression that is returned, or nested as a field of such a literal.
- A record-typed path of `self` or of a structured parameter may stand in those same places; it is **copied field by field**. Its leaves become reads, an optional sub-record becomes `If(presence, Wrap(RecordLit), None)`, and a copy writes no checks (the evaluator checks none).
- Refused with E9001 `record`: a record bound by `let`, passed as an argument, compared, spread (`{...p}`), or field-selected from a literal.
- A literal that omits a field whose default is computed: **E9001 `default`** ("write {field} in the literal").

*Generated code:*
- Each written field is computed in written order and checked immediately, before the next is computed:
  - sized type or Duration range: E3201, `CheckIntWidth`;
  - Float32 rounding: E3202, `ToFloat32`;
  - range: E3204;
  - for an optional field, only when it is present.
- Then the hook is called with the arguments in declaration order: written temps, constant defaults (each target's existing value writer), or none.
  - **Go:** `r := Make_R(…)` or `pkg.Make_R(…)`, nested `*R` as `&tN`, optional scalars as pairs, `return &r`. The result is **`*R`**: it chains getters and is consistent with getters and lookups; one heap allocation per call.
  - **C++:** `detail::<P>Make::R(…)` returns `R` by value; `std::optional<R>` for `R?`. Temps are bound as `const` locals first (CONFORMANCE §2.3 C++ rule).
  - **TS:** `canonFreeze<R>({…})`, consistent with DECISIONS 4's frozen values.
- No exit check is needed for a record result: its fields were checked as they were written.

*Modes:* every mode. Hooks are written in every Go/C++ mode (DECISIONS 323) and TS uses object literals. A hook missing from `NoHook` cannot be hit, because buildable records hold no refs.

*C++ placement* (CODEGEN §2.7):
- A pure fn with a record result, and a translated method whose signature names a record, variant or ref, need complete classes and `<P>Make`.
- So they are declared in step (4) or in their class, and **defined `inline` in step (5) after the hook definitions and value accessors**.
- Pure functions with only scalars stay where they are, so existing goldens are unchanged.

*Rows:* a record built by a hook keeps a zero id (CODEGEN §5.14 Rows). This is documented, not refused; plain values of row records already behave this way.

**Code.**
- `ir`: new `translate_record.go` (about 200 lines); buildable-record walk in `translate_sig.go` (about 120 lines).
- `gen/go`: new `pure_record.go` (about 150 lines).
- `gen/cpp`: `record.go` (about 150 lines) plus placement (about 100 lines).
- `gen/ts`: about 100 lines.

**Tests.**
- A vector in which the second written field is computed only after the first field's check fails, so the first code wins in all three targets.
- A Float32 field overflow (E3202); defaults; a foreign record result; a copy of `p.stats`; an optional sub-record copy.
- Txtar findings: `E9004_3..6`, `E9007_3`, `E9001_28` (record), `E9001_29` (default).

---

### 5.8 `ref T` parameters: refused

§6.4 decides it: a translated function takes no `ref` (`E9006` `ref`); it takes the entry's record as a structured
parameter (5.2) or a key read by key (§6.3). Go and C++ keys always name an entry and TypeScript trusts its typed keys,
so nothing here would have needed an entry check; the refusal is about one form per meaning, not safety.

### 5.9 Conformance for structured inputs (D-STRUCTVEC)

**Facts.**
- `conform/vectors.go:38-65` raises E9008 only for methods; `:68-81` `supported()` covers scalars and enums.
- Receivers are projections of `c.Recv` (`project.go:236-293`).
- Test-call arguments are recorded as `value.Value`, records included (`eval/testcalls.go:72-79`).
- `keyOf` has no list case (`keys.go:12-35`).

**Decision D9.**
- **§6.1 becomes "Structured inputs".** Each test call of F gives one tuple: the receiver (methods) and each structured argument, each projected on the paths the body reads of it.
  - Distinct tuples are kept in first-seen order.
  - The full test values are kept for evaluation. The projections (`Vector.Recv` = values of every `Read`, in `Reads` order) go into the files.
  - `Vector.Args[i]` is nil for a structured parameter.
  - A precomputed method of a structured parameter's record is computed like `self`'s (`selfFn` generalised to that type's methods; failure skips the call as conform N1 does).
- **E9008:** a method, or a function with a structured parameter, that no test calls is E9008 (`receiver` for a method; else `param`). No `none` tuple is synthesised: structured values are exactly the test values. Authors add a test with `none`.
- **§6.2:** "values of r read by the body" means all values read from the tuple, elements of read lists included. New rows:
  - `T?` (scalar): `none` ∪ candidates(`T`).
  - `[T]`: §12's consolidated row (D-LISTPARAM).
  - Structured parameters have no candidates.
  - Sorting: `none` first; lists by length, then element by element. Lists are deduplicated by elements (floats by bits).
- **§6.3:** unchanged algorithm, over the non-structured parameters' lists, per tuple. If there are none, the tuple alone is the vector.
- **§6.4:** "(projected structured inputs, arguments)".
- **How inputs appear in test files:** no record is ever constructed.
  - Reads are scalar columns, as today. Optional reads: Go `(v, ok)`, C++ `std::optional`, TS `| null`.
  - Lists: Go `rt.MakeList([]T{…})`, C++ a `std::vector<T>` the loop builds from its pool (D-CPPCONFTABLE), TS `[…]`. Messages print `[e1, e2]`.
  - Results: one want column per scalar field of the record (depth first, declaration order; an optional sub-record as presence then fields), read from `got` through getters or properties and compared one by one (floats bitwise, CNF-03).
  - Failure message: `<T>.<fn>(<name>=<value>, …).<field> = <got>, canon says <want>`.
  - An optional result is a presence column plus a value column.
- **Caps:** D-VECCAP's (≤ 256 product per tuple, else pairwise; at most 4,096 generated vectors, all tuples together).
  - **Known scale issue, already present today:** with many distinct test receivers or tuples (the legacy-vector recipe, item 10), vectors ≈ tuples × candidates. The same is true for receivers now. A uniform cap belongs to the item-10 pass.

**Code.** `conform`: about 350 lines (`vectors.go` tuples, `project.go` roots/presence/case steps, `candidates.go` `T?`/`[T]`, `keys.go` lists, `decls.go` selfFns per record type). Tests about 300 lines.


### 5.10 The projection use case: `export fn view(i: Item) -> ItemView`

**Feasible under D1+D7.**
- `i`'s used fields become reads.
- `ItemView` is built through its hook; nested sub-records can be copied (`stats: i.stats`).
- A test call is required (E9008 `param`). Its vectors are the test items' projections times the scalar parameters' candidates.

**Limits.**
1. `ItemView` may hold only scalars, optional scalars and buildable or optional sub-records. No lists (so not L-0148's tooltip line lists), maps, refs or variants. Its fields cannot carry pattern, `where` or String-length refinements. The record must declare no `check` and have no stored export fn.
2. The input's readable paths stop at lists of records, maps, and refs (refs only per P3).
3. One read per used field: a 50-field copy means a 50-parameter pure function. That is fine in all three targets, and source-sized, so CODEGEN §2.11's cut does not apply (add it to "Not cut").
4. **For configuration records the projection already works today as a precomputed method** (`export fn view(self) -> ItemView`: no runtime input, full language, any field types). A translated projection is needed only when a runtime input enters.
5. The roadmap's *audience projections of runtime state* (L3/L3b) need runtime-value records (v0.6 schema packages). D1 and D7 apply to them unchanged.


### Spec text (S1 applies it verbatim; line numbers at `cbcd0eee`)

**CONFORMANCE.md §2.1, table at l.46-51**, replaced by:

| | Allowed | Otherwise |
|---|---|---|
| parameters | scalars (`Bool`, every integer type, `Float`, `Float32`, `String`, `Duration`, enums); `T?` and `[T]` of a scalar `T`; a record, `R?` or a variant (*structured*, read as `self` is, §2.3) | `E9006`: a map (`map`); `[T]?` or a list of anything else (`list`); a `ref` (`ref`); `V?`, assets, keyed lists, tables, dependent types (`param`) |
| return type | scalars and `ref T` (as its key), a record of §2.6, and optionals of these | `E9004` |
| refinements | ranges on numbers and durations; sized integers; `Float32`; a list parameter's element count; the same on a returned record's fields | `E9007` (`where`, regex, `String` length) |

**l.53** (way out), replaced by: "`E9006` names its way out for each kind (ERRORS.md). A structured parameter of another package is read through its public getters."

**l.55-57**, replaced by: "A translated method, and a translated function with a structured parameter, must be called by at least one `test` of its package: the calls give the conformance test its receivers and structured values (`E9008`, §6.1)."

**§2.2, l.67-84:**
- Expressions: §4's text of the bullet holds this section's `none`, `??` on any optional value, `== none`, `!= none` and the optional local.
- Reads: "paths of `self` and of each structured parameter through record fields, optional records and cases, ending on a scalar, a list of scalars or a variant; a precomputed method read like a field; an optional record path compared with `none` is read as its presence".
- New bullet, Lists: "`xs.len()` and `xs[i]` (§3) on a list parameter or read; `for x in xs` (§2.5)".
- New bullet, Records: "a record literal or a record path of `self` or of a structured parameter, as the returned value or a field of one (§2.6)".
- Calls: "arguments of the allowed scalar, optional and list types; never a record, variant or ref value".

**l.86-91** (E9001 list): §4's text of the paragraph holds this section's `record`, `list` and `x!`.

**§2.3, l.97-117:**
- Parameter order: "one per distinct path the body reads, of `self` (field declaration order, depth first; `self_` prefixed when the name equals a declared parameter's or a structured read's), then of each structured parameter in parameter order (`<param>_<path>`; the parameter itself `<param>`), then the other declared parameters."
- Types: add "`[T]` is `rt.List[T]` / `const std::vector<T>&` / `ReadonlyArray<T>`, `T` the getter element type; `T?` is `(x T, xOk bool)` / `std::optional<T>` / `T | null`; a presence read is `bool`/`bool`/`boolean`; a read through an optional step or a case is optional."
- **On entry** (one text for §5 and §8), step 1 becomes:
  > 1. representability: in TypeScript, every integer parameter, integer read (of `self` or of a structured parameter) and integer element of a list parameter must be a safe integer (`E8303`, §4); in every target a `Float` or `Float32` parameter or list element must be finite (`E4104`);

  In step 2, after "…the order in which EVALUATION.md §4.3 checks a stored value." insert "A list parameter is checked element by element, each element's sized type then its range refinement, then the list's element count refinement (`E3204`); an optional parameter is checked only when present." and "Values read from `self` are not checked" becomes "Values read from `self` or from a structured parameter are not checked". After step 2's list, before "The order is per parameter", add: "Reads come first, then the declared parameters, in order."

**New §2.6**, inserted after §2.5 (before line 148's `---`):

> ### 2.6 Records a translated function builds
>
> A record type `R`, of this package or another, is **buildable** when every field is a scalar of §2.1, an optional scalar, or a buildable record or an optional one, and no field reaches `R` again; any other field type is `E9004` `field`. A field refined other than by a range or a sized type is `E9007` `field`; a runtime input field is `E9004` `input`; a stored export fn (precomputed or over finite parameters) is `E9004` `stored`, since the make hook takes its results; a `check` is `E9004` `check`, since a record built at run time is never checked (a `warn` is allowed).
>
> A translated function returns a buildable record, or an optional one, written as a record literal (typed or not) or copied from a record path of `self` or of a structured parameter, only as the returned value, a branch of a returned `if` expression, or a field of such a literal. A copy is field by field: its leaves are reads, an optional sub-record is its presence then its fields, and it checks nothing. A record bound by `let`, passed, compared, spread or selected from a literal is `E9001` `record`; a literal omitting a field whose default is computed is `E9001` `default`.
>
> The written fields are computed in the order written, each checked when written as a storage point (EVALUATION.md §4.3): sized type or `Duration` range (`E3201`), `Float32` rounding (`E3202`), range refinement (`E3204`); an optional field only when present. The record is then built through its make hook (CODEGEN.md §5.14) in declaration order, an unwritten field taking its constant default: Go `*R`, C++ `R` by value (`std::optional<R>` for `R?`), TypeScript a frozen object. No exit check follows (EVALUATION.md §8.1). A record a hook builds keeps a zero id (CODEGEN.md §5.14).

**§3 table, after l.175, add rows** (the `xs[i]` row lands with GO-STRUCT, which adds `rt.Index`, §22.2):

> | `xs[i]` (a list) | element `i`, or `i + len` when `i < 0` (STDLIB.md §4.1) | `E4002` unless `-len ≤ i < len` | `rt.Index` | `canon::At` | `canonAt` |
> | `xs.len()` | the element count | none | `int64(xs.Len())` | `static_cast<int64_t>(xs.size())` | `xs.length` |
> | a field of a returned record (§2.6) | checked as a parameter is | `E3201`, `E3202`, `E3204` | `rt.CheckIntWidth`, `rt.ToFloat32`, `rt.CheckIntRange` `CheckFloatRange` | `canon::CheckIntWidth`, `canon::ToFloat32`, `canon::CheckIntRange` `CheckFloatRange` | `canonCheckWidth`, `canonF32`, `canonCheckRange` |
> | a list's element count | | `E3204` | `rt.CheckIntRange` on the length | `canon::CheckIntRange` on the length | `canonCheckRange` on the length |

**§4, l.196:** "every integer parameter, read and list element is checked on entry".

**§6.1-§6.4, §7.2 (l.378-392):** §12's consolidated text (it holds D-STRUCTVEC's tuples and comparisons, D-LISTPARAM's
list row and D-KEYREAD's key candidates).

**§8, l.471:** delete the E9003 row. E9004's trigger: "§2.1, §2.6". E9007's: "`where`, regex or length on a parameter, a result or a returned record's field". E9008's: "§6.1 (a method, or a function with a structured parameter)".

**CODEGEN.md:**
- **§5.10, l.1662-1663:** delete "; an optional parameter is `E9003`".
- **§5.10, l.1704:** "A package-level translated fn is public and pure at once" becomes "A package-level translated fn without a structured parameter is public and pure at once".
- **After l.1707**, add the signature table:

| Canon | Go | C++ | TS |
|---|---|---|---|
| record parameter `R` | `p *R` | `const R& p` | `p: R` |
| `R?` parameter | `p *R` (nil) | `const R* p` | `p: R \| null` |
| variant parameter `V` | `v *V` | `const V& v` | `v: V` |
| `T?` parameter (scalar) | `x T, xOk bool` | `std::optional<T>` | `T \| null` |
| `[T]` parameter | `rt.List[T]` | `const std::vector<T>&` | `ReadonlyArray<T>` |
| `T?` result | `(T, bool)` | `std::optional<T>` | `T \| null` |
| record result `R` | `*R` | `R` | `R`, frozen |
| `R?` result | `*R` | `std::optional<R>` | `R \| null` |

- Then the text: "A method, or a function with a structured parameter, has a public function apart from its pure one (Go pure `goLowerFirst(name)`, C++ `detail::<fn>`, TS `$<name>`)."
- **§2.7, l.398 and l.404:** step (4) keeps scalar-only pure functions and declares the others. Step (5), after the hook definitions, defines the declared pure functions and the translated methods whose signature names a record, variant or ref.
- **§6.3:** `rt.Index` (lands with GO-STRUCT); `rt.MakeList` documented as public.
- **§7.4:** `canon::At` (in CPP-RT-FORMULAS' listing). **§8.2:** `canonAt` (lands with TS-STRUCT).
- **§2.11 "Not cut":** translated bodies (they follow the source).

**SPEC §9.4**, the paragraph "A **translated** function takes only…" (l.1180-1184) becomes:
> A **translated** function takes `Bool`, integer, `Float`, `Float32`, `String`, `Duration` and enum parameters, optionals and lists of these, and records, optional records and variants, read through their fields as `self` is (a map, a list of anything else, `V?` or a `ref` is `E9006`); it returns one of these scalars, a `ref`, a record it builds of them, or an optional of these (`E9004`); refinements of its parameters and result are ranges and sized types (`E9007`). A translated method, and a translated function with a structured parameter, must be called by a `test` of its package (`E9008`).

The sentence "optional parameters are `E9003`" (l.1177-1178) leaves with §6's SPEC §9.4 block, which rewrites that paragraph.

**ERRORS.md** (§E9xxx l.1452-1481, §1.6 l.257-284, retired list l.27): see the diagnostics list below.

---

### DECISIONS text

> D-STRUCTPARAM. **A translated function takes records, optional records and variants as structured parameters, read as their leaves (CONFORMANCE.md §2.1, §2.3; CODEGEN.md §5.10; extends 365; amends ADR-0025 item 2's "by value in Go").** A parameter whose type is a record, an optional record or a variant is structured: the public function takes it whole (Go `*R`, C++ `const R&`, TypeScript `R`; for `R?`, Go `*R` with nil for none, C++ `const R*`, TypeScript `R | null`), and the pure function receives one parameter per distinct path the body reads of it, after `self`'s reads, in parameter order, then field declaration order, depth first, named `<param>_<path>`; the parameter itself, `<param>`, is a variant's kind or an optional record's presence. A path goes through record fields, optional records and cases (a read through an optional step or a case is optional) and ends on a scalar, a list of scalars or a variant; a precomputed method of the parameter's record is read like a field; a record of another package is read through its public getters. Reads are not checked in Go or C++ (the value was decoded and checked, 399); in TypeScript each integer or Float read is checked on entry (`E8303`, `E4104`). A record, variant or ref value is used only through its fields (`E9001` `record`). A `V?` parameter and a variant result are refused (`E9006`, `E9004`). DECISIONS 365 applies to the reads: an opened enum is judged on what the body reads of a structured parameter, not on the parameter's whole type. Reason: a conformance file never has to construct an input record (a hook needs every stored result, and data and types emits have no hook for records holding resolved refs); a Go record passed by value copies 1,024 bytes for Resource's widest record (14.6 ns against 1.3 ns by pointer), and every Go accessor already hands out `*R`.

> D-OPTPARAM. **Optional parameters and optional values in translated bodies; `E9003` is retired (CONFORMANCE.md §2.1-§2.3; CODEGEN.md §5.10; ERRORS.md).** A translated function takes `T?` for a scalar `T` (Go `x T, xOk bool`, C++ `std::optional<T>`, TypeScript `T | null`) and returns `T?` (Go `(T, bool)`). In its body an optional value comes from `none`, an implicit wrap, an optional parameter, read, `let` or call result; it is used left of `??` (whose right side is evaluated only when the left is none), compared with `none`, used narrowed (TYPES.md §6.6), or passed or returned as an optional. An optional parameter is checked on entry only when present. Its candidates are `none` and the candidates of `T`. `x!` stays `E9001`. `E9003` has no trigger left: it is retired and never reused. Reason: optionals were refused only as parameters, an asymmetry with the optional reads of `self` that already translate.

> D-LISTPARAM. **Lists of scalars as parameters and reads; maps refused (CONFORMANCE.md §2.1-§2.3, §3, §6.2; CODEGEN.md §5.10, §6.3, §7.4, §8.2; STDLIB.md §4.1).** A translated function takes `[T]` for a scalar `T` (Go `rt.List[T]`, `rt.MakeList` becoming public API; C++ `const std::vector<T>&`; TypeScript `ReadonlyArray<T>`) and reads lists of scalars through `self` and through structured parameters with no optional step. A list is used through `xs.len()`, `xs[i]` (STDLIB.md §4.1: a negative index counts from the end; `E4002` unless `-len ≤ i < len`, in every target) and `for` (§4); any other list method is `E9001` `list`, whose way out is a `for` loop. On entry each element is checked (TypeScript `E8303`; a Float is finite, `E4104`; its sized type and range, `E3201`, `E3204`), then the element count's refinement (`E3204`). A list of records, variants, lists, optionals or refs, and `[T]?`, are `E9006` `list` (way out: one list per field the body reads); a map is `E9006` `map` (way out: pass the values it looks up as parameters, or the keys and the values as two lists). Its candidates are CONFORMANCE.md §6.2's list row (ADR-0027 §12.3). Reason: every other list method has a one-loop equivalent in the subset, which also states, for example, a sum's addition order; a map a run time builds has an arbitrary iteration order.

> D-RECRESULT. **A translated function returns records it builds (CONFORMANCE.md §2.1, new §2.6; CODEGEN.md §2.7, §5.10; ERRORS.md E9001, E9004, E9007).** A record type is buildable when every field is a scalar, an optional scalar, or a buildable record or an optional one; no field reaches the type again; every field refinement is a range or a sized type; no field is a runtime input; and the type has no stored export fn (its hook would need the results) and declares no `check`. A translated function returns a buildable record, or an optional one, written as a record literal or copied from a record path of `self` or of a structured parameter, as the returned value, a branch of a returned `if` or a field of such a literal; a literal that omits a field whose default is computed is `E9001` `default`. Each written field is computed in the order written and checked at once (`E3201`, `E3202`, `E3204`; an optional field only when present); then the record is built through its make hook: Go `*R`, C++ `R` (`std::optional<R>` for `R?`), TypeScript a frozen object. Instance checks never run on a function's result (EVALUATION.md §8.1). Refusals: `E9004` `field`, `stored`, `check`, `input`; `E9007` `field`; `E9001` `record` for a record bound by `let`, passed, compared, spread or selected from a literal. A record a hook builds keeps a zero id. Reason: a formula returning a record (a tooltip's numbers, a projection for one audience) is one function instead of one per field; CODEGEN.md §2.8 already builds records of another package through their hooks.

> D-STRUCTVEC. **Conformance for structured inputs and record results (CONFORMANCE.md §6.1-§6.4, §7.2, §8; ERRORS.md E9008).** Each test call of a translated method, or of a function with a structured parameter, gives one tuple: the receiver and each structured argument, projected on the paths the body reads, deduplicated in first-seen order; structured parameters have no generated candidates. A method, or a function with a structured parameter, that no test of its package calls is `E9008` (`receiver`, `param`). A record result is compared field by field, one column per scalar field (depth first, declaration order; an optional sub-record as its presence, then its fields), floats by their bits. Reason: a conformance file passes the projected leaves, as it already does for receivers, and never constructs a record.

### ERRORS.md (applied by S2)

**E9001** (the existing row becomes `construct`, §4; three new variants):

| Variant | Args | Template |
|---|---|---|
| `construct` | construct:Expr, fn:Name | (existing text) |
| `list` | construct:Expr, fn:Name | `{construct} is not allowed in translated function {fn}: a translated function reads a list only through len(), an index and for; write the computation as a for loop` |
| `record` | construct:Expr, fn:Name | `{construct} is not allowed in translated function {fn}: a record, variant or ref value is read through its fields, and a record is only returned or copied into a returned record; pass the fields the computation needs` |
| `default` | construct:Expr, fn:Name, field:Name | `{construct} is not allowed in translated function {fn}: it omits field {field}, whose default is computed from other fields; write {field} in the literal` |

**E9003:** retired in IR-SIG's commit, not in S2 (`internal/ir/rules_decl.go:64` reports it until IR-SIG removes the
check, §22.2): the orchestrator then moves its rows to "Retired numbers" with "optional parameters of translated
functions, admitted by DECISIONS D-OPTPARAM", adds `E9003` to `internal/diag/catalog/constants.go`'s `retiredCodes`, and
runs diaggen.

**E9004** (the existing row becomes `type`):

| Variant | Args | Template |
|---|---|---|
| `type` | fn:Name, typ:Type | `translated function {fn} returns {typ}: a translated function returns Bool, integers, Float, Float32, String, Duration, enums, refs, records built of these, and optionals of them; return the values separately, or compute the result at build time` |
| `field` | fn:Name, typ:Type, field:Name, fieldType:Type | `translated function {fn} returns {typ}, whose field {field} has type {fieldType}: a record built at run time holds only Bool, integers, Float, Float32, String, Duration, enums, records built of these and optionals of them; return the values separately, or compute the record at build time` |
| `stored` | fn:Name, typ:Type, method:Name | `translated function {fn} returns {typ}, whose export fn {method} is stored: a record built at run time has no precomputed results; make {method} a package-level export fn that takes the values it reads` |
| `check` | fn:Name, typ:Type | `translated function {fn} returns {typ}, which declares a check: a record built at run time is never checked; return a record without checks, or compute it at build time` |
| `input` | fn:Name, typ:Type, field:Name | `translated function {fn} returns {typ}, whose field {field} is a runtime input: a record built at run time has no input; return a record without inputs` |

**E9006:**

| Variant | Args | Template |
|---|---|---|
| `param` (updated) | param:Name, fn:Name, typ:Type | `parameter {param} of {fn} has type {typ}: a translated function takes Bool, integers, Float, Float32, String, Duration and enums, lists and optionals of these, records, optional records and variants; pass the values the body reads as parameters of those types` |
| `map` (new) | param:Name, fn:Name, typ:Type | `parameter {param} of {fn} has type {typ}: a translated function takes no map; pass the values the body looks up as parameters, or the keys and the values as two lists` |
| `list` (new) | param:Name, fn:Name, typ:Type | `parameter {param} of {fn} has type {typ}: a translated function takes lists of Bool, integers, Float, Float32, String, Duration and enums only; pass one list per field the body reads` |
| `read` (updated; one text with §11's) | param:Name, fn:Name, typ:Type | `{fn} reads {param} of type {typ}: a translated function reads Bool, integers, Float, Float32, String, Duration, enums, lists of these and variants through self and its record parameters, never a ref, a map or a list of records; pass the value the body needs as a parameter` |

For `read`, `{param}` is now the dotted path, such as `self.balance` or `w.balance`. A `@ts(bigint)` field read is §11's
`bigintRead`; the `ref` variant is §6's.

**E9007**, new `field` variant: refinement:Expr, field:Name, typ:Type, fn:Name — `refinement {refinement} of field {field} of {typ}, which {fn} returns, cannot be checked at run time`.

**E9008:** superseded by §12's block (its `receiver` and `param` rows and its codes-table meaning; S2 writes them).

**ERRORS §1.6** runtime text: `| E4002 | no element at that index or key |`, the one pair every `E4002` helper uses:
`rt.Index`, `canon::At` and `canonAt` here, `KeyNotFound`, `canon::KeyNotFound` and `canonKeyNotFound` for §6's key
reads.

**Txtar fixtures:**

| Kind | Files |
|---|---|
| New, `internal/ir/testdata/findings` | `E9001_27` (list), `E9001_28` (record), `E9001_29` (default), `E9004_3` to `E9004_6`, `E9006_7` (map), `E9006_8` (list of records), `E9006_9` (read of a list of records through a parameter), `E9007_3` |
| New, conform and build testdata | `E9008_2` in `internal/conform/testdata/findings` and in `internal/build/testdata/conform` (both CNF-STRUCT's) |
| Text updated | `E9004_1-2`, `E9006_1-6` |
| Deleted | `E9003_1` (with IR-SIG) |

### Units

| Unit | Content | Package | Tier, why | Size | After |
|---|---|---|---|---|---|
| S1 | DECISIONS items (D-STRUCTPARAM … D-STRUCTVEC, the 365 amendment, the ADR-0025 "by value" amendment) and the spec text above | orchestrator | — | M | S0 |
| S2 | regenerate `codes.go`; rename call sites (`E9001.At`→`AtConstruct`, `E9004.At`→`AtType`, `E9008.At`→`AtReceiver`) | `internal/diag` (+ mechanical renames) | sonnet, mechanical | S | S1 |
| IR-SIG | `Read.Param`/`Presence`; parameter and result rules and buildable walk; E9006/E9004/E9007 variants; `E9006` `ref` (§6.4, `E9006_10`); `E9003` out (its check at `rules_decl.go:59-66`, `findings/E9003_1.txtar`, and its retirement in ERRORS.md in this commit, §22.2); openfn change; plan names (split pure names, presence, optional `let`s, field columns) | `internal/ir` | opus, frozen IR (§4.5) | M | F32-IR (the translator queue) |
| IR-BODY | rooted reads, optionals, lists, record literals and copies, calls, E9001 variants, new PExpr nodes; the optional and structured-parameter `match` scrutinees (`translate_match.go`, §4) | `internal/ir` | opus, semantics | L | IR-SIG; **sequenced with §4's IR units (same files)** |
| EVAL-STRUCT | TS mode reads of structured parameters, list elements | `internal/eval` | opus, evaluator | S | F32-EVAL |
| CNF-STRUCT | tuples, candidates, keys, selfFns, E9008 `param`; `E9008_2` in conform and build testdata | `internal/conform` | opus, determinism | M | IR-BODY, EVAL-STRUCT, F32-CONFORM |
| GO-STRUCT | signatures, wrappers, records, optionals, lists, conformance columns, `rt.Index` | `internal/gen/go` | sonnet, golden- and conformance-checked | M-L | IR-BODY, CNF-STRUCT, F32-GO |
| CPP-STRUCT | same plus §2.7 placement (`canon::At` is in CPP-RT-FORMULAS' header) | `internal/gen/cpp` | sonnet; opus after 2 failed reviews | L | IR-BODY, CNF-STRUCT, F32-CPP |
| TS-STRUCT | same plus `canonAt` (reserved in `tsHelpers` in the same commit), `canonFreeze` | `internal/gen/ts` | sonnet | M | IR-BODY, CNF-STRUCT, F32-TS |
| EX-STRUCT | `examples/features/structured` (Go/C++/TS goldens, run in all three toolchains; a `match` on an optional parameter) | examples | sonnet | M | GO-STRUCT, CPP-STRUCT, TS-STRUCT |
| PROGEN-OPS | progen operations (`ops_emit_test.go`: the E9004 op, `:59`, retargeted to `-> [Int]`; the E9006 op, `:61`, to a map parameter; §6's E9002 op, `:57`, to a list result); the E9003 op leaves with IR-SIG, the E9005 op with IR-TEMPLATES | `internal/testkit/progen` | sonnet | S | S2 |
| GUIDE | `guide/emit.md:135-143`, `errors.md:94` | `internal/cli` | sonnet | S | §22.4 |
| CLEANUP | duplicated field walkers and list writers across gen/* | gen/* | sonnet | S | §22.5 |

Run order: §22.2's queues (at most 2 heavy runs at once), spec-reviewer per unit.

**Forecast.** About 3,600 code lines and about 2,000 test lines:
- ir about 1,100
- conform about 350
- eval about 80
- gen/go about 700
- gen/cpp about 850
- gen/ts about 500
- runtime helpers about 40

About 2 agent-days, overlapping P1.

**Goldens that move:**
- Findings texts: `internal/ir/testdata/findings/E9004_1-2`, `E9006_1-6`; `E9003_1` deleted.
- `translate/refusals.txtar` (bodies of `Bag.first`, `kept` and `maybe` now translate; rework it to keep decision 194's intent).
- `e2e/cppbaked/local_table_param.txtar` (E9006 text).
- `internal/diag/testdata/messages.txtar`.
- The guide goldens.
- No existing generated output moves: scalar-only functions keep their shape and placement.

---

**This ADR's adjustments:** IR-BODY shares `internal/ir`'s translator files with §4's IR-CONTROL and §6's LK-IR-KEY, so
the three run one after the other in the order §22.2 gives. PROGEN-OPS carries this section's and §6's operator changes
(one builder in `internal/testkit/progen` at a time).

### Gaps the research left, with this ADR's answers

1. **ADR-0025 says "by value in Go".** Recommend `*R` and record the amendment (Q2). This needs Louis's yes, or the orchestrator's explicit amendment.
2. **Lists of records.** ADR-0025 says "list parameters" without restriction. Recommend refusing them in v0.4 and recording the narrowing. Possible forward paths: element projection (per-path lists built by the wrapper) or accessors.
3. **Read-name clashes give E9001 with a misleading way out.** This exists today in `nameReads`. Keep it for v0.4; a later `name` variant would fix it.
4. **Vector explosion with many distinct test tuples.** Exists today for receivers. Hand it to the item-10 (scale probe) pass for one cap rule.
5. **Unverified:** TS Int literals beyond 2^53 inside translated bodies, a scalar result or a record field. The literal is not an "operation", so TS mode may not flag it. Flag for the item-8/9 pass.
6. **`canonAt` becomes a reserved TS name**, so a user name `canonAt` would now be escaped. Negligible.
7. **Records built by hooks have a zero id.** Existing hook semantics. Documented, not refused.

---

Answers: 1, `*R` is adopted as an explicit amendment of ADR-0025 (D-STRUCTPARAM; a technical call, logged); 2, lists of
records are refused in v0.4 and the narrowing is recorded (D-LISTPARAM); 3, kept; 4, §12 sets one cap rule for vectors;
5, §11 rules on TS integer literals; 6 and 7, accepted and documented.

### Frozen contracts

- **IMPLEMENTATION-PLAN §4.5 Emit IR** (`internal/ir`), all additive, under §4's review rule:
  - `Read` gains `Param` and `Presence`; a `Read.Type` may be a list.
  - New PExpr nodes: `NoneLit`, `Wrap`, `Unwrap`, `IsNone`, `RecordLit{T, Fields []{Index, X}, Copy}`, `Index`, `Len`.
  - `Coalesce.X` widened to any optional expression.
  - `Vector.Recv` holds every read; `Vector.Args[i]` is nil when structured; `Want` may be a record or none.
  - Consumers: gen/go, gen/cpp, gen/ts, conform, build.
- **§4.4 diag registry:** regenerated with variants. `E9001`/`E9004`/`E9008` constructors are renamed.
- **Generated runtime contracts** (CODEGEN §6.3, §7.4, §8.2): additive helpers; `rt.MakeList` becomes public API.
- `api/canon.go`: untouched.

### Sovereign impact (for the reply)

- **15 translated functions exist today:**
  - 7 in `progression.vocab` (copied to 4 services);
  - 5 `ReviewLimits` methods;
  - 2 promo;
  - `items.blob.levelDownDelta`.
- All are scalar-only, so **no generated Go, C++ or TS output changes** under this design.
- Resource builds green, so no Resource finding is affected by the E9003/E9004/E9006 rewording or retirement.
- **Beneficiaries:**
  - L-0148 phase 2. The instance formulas can take the item record plus instance scalars, e.g. `fn attackAfterUpgrade(i: Item, upgrade: Int(0..=20)) -> Int`. Whether a translated fn reads a ref parameter's fields is answered by §6.4: it takes the entry's record instead.
  - Monitoring's `gamecat` builders already take `*items.Item` (12 functions), which supports D2.
  - Existing comments that work around limits (`machineReview.canon:350`, `blob.canon:57`, `recordBook.canon:80`) concern named constants and `.code`. Those are P3's topic, not P2's.

## 6. One rule for lookup versus translation; tables read by key (DECISIONS D-ONE-RULE, D-INTLOOKUP, D-KEYREAD; amends 289)

ADR-0025 item 3. Every number below is from the measurement tree (§2) or the planning probes in
`/var/tmp/canon-040-plan/P3/` (`fns-A.tsv` lists every export fn of Sovereign's project, `verdicts-B.tsv` the verdicts
of forcing each through the translator). `[probe]` marks a measured or executed claim, `[reading]` a reading of code.

### Facts

#### Today's rule [reading unless marked]

- **The class decision.**
  - `internal/ir/fns.go:127-136` `kindOf`: no parameter → `FnPrecomputed`; `wire.Stored(sig)` → `FnLookup`; else `FnTranslated`.
  - `wire.Stored` (`internal/wire/form.go:194-197`) means "no parameter is `types.Infinite`".
  - `types.Infinite` (`internal/types/composite.go:123-130`): a ref is infinite when its target is nil, keyed (`KeyedBy`), or a `local let` (DECISIONS 36, 296). Any other kind is infinite unless it is `Bool` or `Enum`.
  - **So sized integers and refined `Int` are never finite today.**
  - The same predicate is used at four sites:
    - `ir.kindOf`;
    - `wire.exportsMethods` (form.go:159-174: does a record write `$` keys; feeds `emptyRecord`'s `{}` none-marker equality);
    - `check.translated` (`internal/check/wire.go:312-319`, used by `pairsElem` :281-299: a `@json(pairs:)` element has no `$` key);
    - `eval.runtimeInput` (`internal/eval/tsmode.go:15-19`, used at `call.go:181` to propagate TS mode).
- **The cap.**
  - `maxCells = 65_536` (`internal/ir/constants.go:158`).
  - `checkFnSignatures` (`rules_decl.go:59-74`) reports `E9002` when the domain has more than `maxCells` cells, for any emit (DECISIONS 289).
  - `computable` (`precompute.go:195-203`) skips such fns.
  - Domains come from `domains`/`domain`/`refDomain` (`precompute.go:253-320`): enum members, `false`/`true`, table entries in entry order. A ref into a `CollField` or keyed collection gives no domain.
  - Cells are filled by `results` (`precompute.go:205-239`): row-major, first parameter slowest, every cell evaluated, failures reported (DECISIONS 194). Cells are charged to the project budget (EVALUATION §2.3).
- **Storage per mode** (CODEGEN §2.2 table at lines 153-156, §5.10):

  | Mode | Package-level lookup | Method lookup (per receiver) |
  |---|---|---|
  | baked, Go | `var <fn>Table = [..][..]T{…}`, nested arrays (DECISIONS 122), `sync.OnceValue` returning `*[N]T` when cells point into baked data (183); `gen/go/fns.go:285-325`, index locals `:244-259` | same, per receiver |
  | baked, C++ | scalar results: `detail::k<Fn>Cells` `inline constexpr std::array` plus an `inline constexpr` function (DECISIONS 293; `gen/cpp/baked_api.go:129-153`, prelude `stored.go:89-122`); other results: `Data` members filled in `Build` (`baked_fill.go:434-460`) | same, per receiver |
  | baked, TS | `const <UPPER_SNAKE>: ReadonlyArray<T> = canonFreeze([...])`, indexed by a sum of ordinal × stride (`gen/ts/fns.go:100-174`) | a frozen property (`area.canPost["maintainer"]`) |
  | embedded | as baked; Go/C++ embedded are unbuilt (`E8019 unbuilt`) | as baked |
  | data | `E8013` | read per receiver from `"$<fn>": {wire-of-arg: result}`; enum and `Bool` parameters only (`E8013 refParam`) |
  | types | `E8014` | `E8014` |
  | json | `$fns` of the first value's file (WIRE §5.11, §8.2; DECISIONS 119, 128); encoder `wire/record.go:186-221`, keys via `key.go:29-43` (a `value.Int` already encodes as canonical decimal) | `"$<fn>"` keys on every encoded receiver |

- **A translated fn calling a lookup.**
  - `translate_call.go:49-62` `callFn` accepts a same-package, package-level lookup with a scalar result (`resultKinds`). It becomes a `CallFn` node.
  - Go and TS call the public lookup. C++ declares `fnProto` (`baked_api.go:115-119`) and calls the constexpr function.
  - A lookup **method** of `self` with parameters is refused. A precomputed method of `self` is a read.
- **Fingerprints.**
  - `ir/fingerprint.go:173-182` `precomputed()` keeps every fn with `Kind != FnTranslated`.
  - `fingerprint_block.go:115-133` `fnLine` writes `fn "$m" map(P1,map(P2,…R))` per record method, and `fn "name" …` for package `$fns` (FINGERPRINT §4.5).
  - The parameter type prints without refinements (§3).
  - **The class therefore flows into `$schema` automatically.**
- **`canon.lock`:** fns never enter it. LOCK §1 locks only stable-table keys, `@codes` codes and `@stable` field values.


#### Sovereign's export fns, measured [probe]

Probe A ran `build.Analyze` over the real project: 146 packages, **318 export fns**: 177 lookups, 126 precomputed, 15 translated.

**Translated (15).** All take an **unrefined** `Int64` (plus enums/Bools), so no rule considered here moves them.
- `items.blob.levelDownDelta`;
- `progression.vocab`: `decodeExpFromValue`, `decodeLevelFromValue`, `decodeTowerFloor`, `decodeTowerTimeMs`, `encodeLevelExp`, `encodeTowerBest`, `rankPeriodId`;
- `services.admin`: `promoAutomationCountIsOne`, `promoAutomationNumber`, and the methods `ReviewLimits.{isCommonPart, isFreshAccount, isRepeat, isSwitch, isWeakCoverage}`.

**Precomputed (126):**
- `engine.gfx` 106;
- `events.vocab.display` 8 (methods);
- `progression.vocab.recordbook` 6 (methods);
- `services.common.migrate` 3 (methods);
- `world.lighting` 2;
- `character.flightboost` 1.

**Lookups (177: 176 package-level, plus the method `PromoAutomationText.forLang`, 5 cells × 32 receivers).** Every one sits in a baked emit; none in a json, data or types emit. Bytes are summed over every generated copy. C++ bytes are the `k<Fn>Cells` arrays: 106 multi-cell arrays, 92,965 B in total.

| Package | n | Σ cells | max cells | Go B | TS B |
|---|---|---|---|---|---|
| engine.gfx | 51 | 169 | 4 | (cpp only) | – |
| engine.memory | 12 | 36 | 3 | (cpp only) | – |
| combat.vocab | 8 | 63 | 11 | 3,820 | 2,982 |
| engine.account | 8 | 84 | 21 | 2,822 | 2,904 |
| engine.machineIdentity | 5 | 23 | 5 | 1,732 | 1,173 |
| events.vocab | 1 | 216 | 216 | 17,448 | 4,235 |
| services.admin | 32 | 29,422 | 16,384 | 901,265 | 396,749 |
| services.csn | 3 | 1,302 | 1,272 | 23,574 | 9,417 |
| telemetry | 10 | 2,125 | 1,000 | 17,306 | 68,103 |
| telemetry.monitoring | 16 | 1,904 | 523 | 92,802 | 73,711 |
| telemetry.monitoring.columns | 2 | 65,500 | 65,375 | 1,001,447 | – |
| telemetry.monitoring.feeds | 6 | 639 | 126 | 279,760 | 180,591 |
| telemetry.semantics | 8 | 8,770 | 2,500 | 100,004 | 70,190 |
| 11 other vocab packages | 15 | ≤26 each | – | ≈7 KB | ≈2 KB |
| **Total** | 177 | | | **2,447,685** | **811,849** |

Every lookup with 200 or more cells (TS/Go/C++ bytes where emitted):

| Fn | Cells | Result | Bytes | Portable today? |
|---|---|---|---|---|
| `telemetry.monitoring.columns.column(t: EventType, c: ColumnName)` | **65,375** | `ReadColumn?` | Go 723,788 (71.7% of lakecols.gen.go's 1,009,794); 64,198 of 65,375 cells nil (98.2%) | no (E9004 + E9001) |
| `services.admin.verdictOf` (14 `Bool`, machineReview.canon:399) | **16,384** | enum | TS 291,547 (`VERDICT_OF`, 46.9% of services.admin.ts's 621,448); Go 780,602 (`verdictOfTable`, 60.4% of admin.gen.go's 1,292,050); no C++ emit (a synthetic C++ build gives a 537,622 B header) | **yes** |
| `services.admin.isTokenOnly` / `isMacOnly` / `isMacChanged` / `isDiskImageOnly` (5 × `PairState`) | 3,125 each | Bool | Go ≈27,050 and TS ≈22,970 each | yes |
| `telemetry.semantics.entityOf` / `entityByOf` / `bindingOf` (`EventType` × `Role`) | 2,500 each | optional | Go 27,106 / 10,618 / 33,383; TS 17,333 / 15,490 / 18,730; 82% / **100%** / 82% none | no |
| `services.csn.canReply` | 1,272 | Bool | Go 11,511 × 2 copies; TS 9,021 | no |
| `telemetry.emitsEvent` | 1,000 | Bool | Go 7,268; TS 7,205; C++ 10,918 (constexpr) | no |
| `telemetry.semantics.linkOf` | 875 | optional | Go 6,892; TS 6,056 (92% none) | no |
| `telemetry.monitoring.columnUnit` / `columnLabel` | 523 | – | – | no |
| `telemetry.monitoring.isCounted` | 221 | – | – | no |
| `events.vocab.eventDisplay` | 216 | – | – | no |

- **The roadmap's 14-Bool fn is `services.admin.verdictOf`.**
- Probe B forced every fn with parameters through the translator. **Only 9 of 177 lookup bodies are portable today**: the nine machineReview fns (verdictOf, the four 3,125-cell fns, `isInstallShared` 125, `isNoLink` 16, `isSameSubnet` 4, `isBoardShared` 5).
- First refusal of the other 168: `match` (about 30); same-package `x.get(k) ?? d` or `x[k]` (about 30); a non-export helper call (engine.gfx's `row(p).aniso`, engine.memory's `profile(m).…`); optional, record or list results (E9004); ref parameters (E9006, `feeds`).

---

#### What a size rule, a body rule and a mixed rule would do [probe]

**Facts [probe]**
1. No Sovereign fn has a `$` key or `$fns` entry: no non-view JSON contains one, and no fn-bearing package has a json or data/embedded emit. **No rule changes any `$schema`.**
2. All 106 C++ constexpr lookups have ≤ 1,000 cells (max `EmitsEvent` 1,000). Source reads several at compile time (list in Q6); all of those have ≤ 125 cells.
3. **Portable bodies move under a portability-aware rule as v0.4 widens the subset.** From probe B's first-refusal reasons, 60 lookups are refused only for `match` or a same-package key read, which v0.4 items 1 and 3 make portable. 33 of them have C++ constexpr emits, including every compile-time consumer except `HasStaffCapability`/`StoredAuthority`: VoteOf, TierOf, VersionOf, WireSize, TableOf-adjacent, StaffTitleAuthority.
4. **Translated `verdictOf` measured** (synthetic package; forced build vs normal):
   - Go function 853 B, TS 888 B, C++ 950 B;
   - conformance: 28 pairwise vectors, Go test function 4,797 B, TS file 5,250 B, C++ 6,424 B;
   - the Go and TS signatures are identical to the lookup's (`func VerdictOf(installShared bool, …) ReviewVerdict`).
5. **The API differs between classes for some results** (synthetic `synth2`, both binaries):
   - TS: identical in every case.
   - Go: `uint8` → `int64`, `time.Duration` → `int64`, and a `ref` result `*Row` → the key `RowID`.
   - C++: `constexpr std::string_view` → `std::string`, `uint8_t` → `int64_t`, `std::chrono::milliseconds` → `int64_t`, and constexpr is lost.

**Rules compared.** Sovereign impact for each N. "Refused" means today's lookup gets `E9002` plus the translation findings.

| Rule | N=65,536 | N=16,384 | N=8,192 | N=4,096 | N=1,024 |
|---|---|---|---|---|---|
| **A (size only, signature)** | no change | `column` refused | `column` refused; **verdictOf translated** | same as 8,192 | + 4×3,125 isX translated; entityOf, entityByOf, bindingOf, canReply refused |
| **B (portability first; N caps non-portable)** | 9 portable lookups translated (Go −890.3 KB, TS −385.0 KB) | + `column` refused | as 16,384 | as 16,384 | + entityOf ×3 and canReply refused |
| **C1 (lookup if ≤ N; else translated if portable; else lookup to 65,536)** | no change | no change | verdictOf translated | same | + 4 isX translated |

- **Bytes, rule A at 8,192 or 4,096:**
  - verdictOf: Go −780,602 B (+853), TS −291,547 B (+888); about +4.8 KB of vectors in each of the existing `admin_conformance_test.go` and `admin.conformance.test.ts`.
  - `column`: −723,788 B of Go once Resource restructures it.
- **At 1,024, additionally:** isX Go −108,282 B and TS −91,967 B; refusals of entityOf/entityByOf/bindingOf (telsem Go 71 KB, TS 51.6 KB) and canReply.
- **`$` keys and fingerprints that change:** none in Sovereign under any rule.
- **C++ constexpr lost:**
  - rule A: none at any N ≥ 1,000;
  - rule C1: none;
  - rule B: none today (the 9 portable lookups have no C++ emit), but up to 33 once v0.4's `match` and key reads land, with Source compile breaks.

### Problem

There is one hard cap (65,536 cells) and no size-driven choice: a 14-`Bool` function with a ten-line portable body
ships as a 16,384-cell table (292 KB of TypeScript, 781 KB of Go), while a function over a small integer range
(`floor(pow(Float(upgrade), 1.2))` over `Int(0..=20)`) is refused, because the finite set is decided by kind only and
refined or sized integers never count. And a translated body cannot read a table by key, which is how about thirty of
Sovereign's lookup bodies and L-0148's multiplier rows are written.

### Decision

#### 6.1 The rule: size only, read from the signature (D-ONE-RULE)

**Decision: rule A, N = 8,192, methods' integer parameters unbounded.**

Why:
- **It is the outline's direction:** "Otherwise it is translated, and its body must be portable (E9001)".
- **The class depends only on the signature:**
  - widening the portable subset (v0.4, v0.5…) or editing a body never moves a fn, its `$` keys, its fingerprint line or its C++ constexpr form;
  - FINGERPRINT §5's "change any function body → no" stays true;
  - an author or an agent reads the class off the declaration.
- **Rule B is disqualified:** as items 1 and 3 land it would turn about 30 constexpr lookups into translated fns, breaking Source's static_asserts and `if constexpr` (Q6).
- **Robustness:** a lookup is exact by construction; translated `verdictOf` is pure boolean/enum logic, also exact, with 28 vectors. Arithmetic-heavy fns over N keep today's translated guarantee (checked helpers plus vectors).
- **Why N = 8,192:**
  - it is the largest power of two below the measured 16,384-cell case (finding 10);
  - it leaves ≥ 3.3× headroom for the largest **non-portable** lookups that remain (2,500 cells, `EventType` × `Role` with `EventType` growing): rule A refuses them at 410 event types instead of 205 at N = 4,096;
  - it caps a scalar table at roughly 80–400 KB per target, against about 1.2 MB today.
  - N = 4,096 has the same Sovereign impact today; it only halves headroom and the worst case.
- **`column`'s refusal is acceptable:** 98.2% of its cells are nil, and the way out (a map-valued or per-entry shape) is smaller.

Alternatives rejected:
- **B:** the class follows the body; constexpr is lost as the subset widens.
- **C1:** contradicts the outline's second sentence; two thresholds; FINGERPRINT §5 breaks for 8,192 < cells ≤ 65,536; a body edit moves `$` keys.
- **Rule A with N = 65,536:** leaves finding 10 unsolved.
- **N = 16,384:** `verdictOf` stays a table.
- **Annotations or knobs:** forbidden (DECISIONS 319).

**Methods' integers (M2).** A method's integer parameter stays unbounded. Counting it (M1) would have these effects:
- **Per-receiver blow-up**: N per receiver times the receiver count, e.g. `damageAt(level: Int(1..=150))` over 7,250 items = 1.09 M cells.
- **New refusals:** every bounded-integer formula method would move into a mode-restricted class (`E8013` in data mode for non-enum parameters, `E8014` in types mode, which is where `items` lives).
- **Emberfall's `Item.discounted(self, discountPct: Int(0..=90))`** (data mode go/cpp/ts plus json) would get 91 cells per item in JSON, a new `$schema`, `E8013` or new loader code, and a TS API change from method to property.
- **CONFORMANCE §6.6's own worked example** (`damageAt`) would stop being translated.

Package fns get the real gain: real-exponent `pow` over a small range. The way out for a method is an enum parameter, or a package lookup it calls.

---

#### 6.2 Integer parameters of package-level lookups (D-INTLOOKUP)

**Decision (D-ONE-RULE, D-INTLOOKUP).**
- **The domain** of a package-level fn's integer parameter is exactly the set of int64 values that pass its entry checks (CONFORMANCE §2.3 step 2): the sized type's limits (TYPES §7.2) intersected with every range refinement on the type, aliases included. The upper bound is inclusive for `..=b` and `b−1` for `..b`.
- **Count** = hi − lo + 1, computed with saturating arithmetic, as `cellProduct` does. Products multiply across parameters. Domain order is ascending.
- **Unbounded** (so the fn is translated): one side open (`Int(0..)`), a `where` refinement (still `E9007` in translation), `Int32` and wider without a range, `Int16`/`UInt16` alone (65,536 > N), and anything whose count makes the product exceed N.
  - `Int(0..=10^9)` is bounded but counts 10^9+1, so the fn is translated.
  - `UInt8` (256) and `Int8` count: one form per meaning, `UInt8` ≡ `Int(0..=255)` (319).
- **Entry check before the lookup**, in parameter order (DECISIONS 311):
  1. TS safe integer, `E8303`;
  2. sized type, `E3201`;
  3. range, `E3204`;
  4. then the cell at `x − lo`.
- Enum, `Bool` and `ref` parameters keep today's handling (C++ aborts on a non-member: 122, 296).
- **The public parameter type is the translated pure type** (`int64` / `int64_t` / `number`), so the parameters keep their types if the fn ever crosses N.
- **C++ form** [probe, g++ 15.2 and clang++ 21.1, `-std=c++17 -O2 -Wall -Wextra -Werror`]:
  ```cpp
  inline constexpr std::int64_t UpgradeBonus(std::int64_t upgrade) {
      if (upgrade < 0 || upgrade > 20) { canon::RangeFault(); upgrade = 0; }
      return detail::kUpgradeBonusCells[static_cast<std::size_t>(upgrade - 0)];
  }
  ```
  - `static_assert(UpgradeBonus(4) == 5)` compiles: a call on the error path keeps `constexpr`.
  - `static_assert(UpgradeBonus(21) …)` fails (a call to the non-constexpr `canon::RangeFault`; the probe's inline `OnEvalError` call failed the same way).
  - At run time a returning handler gives the lower bound's cell.
- **Sovereign: no fn changes.** No translated fn has a bounded integer parameter.

---

#### 6.3 Tables read by key in translated code (D-KEYREAD)

**Facts**
- `t[k]` (E4002 when missing), `get(k) -> T?`, `find(k)` and `hasKey(k)` exist on keyed collections (STDLIB §5). Maps have `m[k]`, `get(k)`, `contains(k)` and `k in m` (§6). `?.` exists (DECISIONS 477).
- The translator dispatches on `exprTable` (`translate_expr.go:14-27`). It has **no `IndexExpr` handler**. `??` is accepted only over a read of `self` (`translate_ops.go:95-113`).
- **Baked accessors:**
  - Go: `Get<V>().Find(k) (*T, bool)`; maps `rt.Map.Get(k) (V, bool)` (`rt.go.txt:76`).
  - C++: `Get<V>().Find(k) -> const T*` (the sorted constexpr key tables of DECISIONS 432); maps `canon::FlatMap::Find -> const V*`.
  - TS: `<v>.find(k): T | null`; maps `get`.
- **Data mode has no global data.** `Load<V>` returns an object the consumer keeps (snapshot or store under `@reload`). A data-mode *method* lookup reads its table per receiver from `"$<fn>"` (decoded into the record). Package-level lookups do not exist in data mode (`E8013`).

**Decision (D-KEYREAD).**
- **Exact syntax admitted.** A key read of `c`, a **public top-level `let` of the same package** whose type is a `table`, a keyed list or a map, with `String`, integer or enum keys:
  1. **`c[k]`** followed by `.f` steps through fields that are neither optional, refs nor collections, ending in a value of the portable subset. A map of scalars takes no step. A missing key is **E4002** (variant `key`).
  2. **`c.get(k)`** (or `c.find(k)` on a table or keyed list), then `?.f` and `.f` steps, **closed by `?? d`**. The result is `d` when the key or any step is absent; the optional never escapes as a value.
  3. **`c.hasKey(k)`** (table or keyed list), **`c.contains(k)`** or **`k in c`** (map), giving `Bool`.
  - `k` is a portable expression of the key type. `ref` keys stay out (no ref values in the subset).
  - Still `E9001`: nested collections (`cfg.rates[k]`), entry methods, ref steps, another package's value, and a `local let` (new variant `value`, which names its ways out).
- **Per emit mode:**
  - **baked** (and TS `embedded` = baked): each distinct read (value, path, form) compiles to **one private generated helper**, matching CONFORMANCE §1's "one checked helper call per operation" and C++'s const-local binding. Its name comes from the generator's name plan and is reserved, with a collision being `E8005`.
    - Go: `e, ok := GetC().Find(k); if !ok { rt.KeyNotFound() }; return e.F()`.
    - C++: `const T* e = GetC().Find(k); if (e == nullptr) { canon::KeyNotFound(); return <zero>; }`.
    - TS: `const e = c.find(k); if (e === null) canonKeyNotFound();`.
    - The runtimes gain `KeyNotFound`, `RangeFault`, `WidthFault` (C++), `KeyNotFound` (Go), `canonKeyNotFound` (TS), so
      no generated code holds a message text (DECISIONS 27; their texts are under Code).
  - **data:** `E8013` new variant `tableRead`. Ways out: pass what the fn reads as a parameter (records and lists via item 2), or, in a method, read it through a precomputed method of `self`, which already rides `$` keys.
  - **types:** `E8014` with new Kind `TableRead`.
  - **A baked emit whose `values` omits `c`:** `E8019` new Kind `UnselectedTableRead`, way `WayUnselectedTableRead`.
- **C++ fallback:** when a returning handler meets a missing key, the read yields its type's zero (`false`, `0`, `0.0`, `""`, the enum's first member, `0` ms).
- **Conformance:** candidates (§6.2) for `String` and integer parameters add the first and last key, in entry order, of each value the body reads by key with keys of that type. Package-level fns need no test, and `""` alone would never hit the read.

Alternatives rejected:
- A store or container handle parameter in data mode: the API would differ per mode, and conformance tests would need data files.
- Projection constants baked per read: duplicates the data, and in data mode they would go stale after `@reload`.
- Cross-package reads: beyond the outline ("same-package").
- `ref` parameters into baked tables: makes the class depend on table sizes at check time, and belongs with item 2.

**Answer to L-0148 Q2:** pass the level as an `Int` and read the table by key in the same package, `upgradeRates.get(upgrade) ?? 100`. Note that `balance.exptable` lives in another package.

---

#### 6.4 `ref` parameters stay out of translated code (orchestrator's call, logged)

- A translated function takes no `ref`. A `ref` parameter is `E9006` with a new variant, `ref`, that names the two ways
  out: take the entry's record as a structured parameter (§5), which works in every emit mode, or take its key and read
  the table by key (6.3) in a baked emit.
- A function whose parameters are all finite and that takes a `ref` stays a lookup (6.1), or `E9002` past 8,192 cells.
- Reason: one form per meaning (DECISIONS 319). §5's research proposed admitting `ref` parameters wherever 6.3 admits key
  reads; that would add a third way to read an entry, restricted to baked emits, for no case a record parameter does not
  cover. A consumer holding a key fetches the record with the package's `Get` and passes it.

#### 6.5 Real-exponent `pow` through a lookup

- `pow(x: Float, y: Float) -> Float` (STDLIB §2.2); `^` is an illegal character (GRAMMAR §2). The L-0148 form
  `export fn upgradeBonus(upgrade: Int(0..=20)) -> Int { return floor(pow(Float(upgrade), 1.2)) }` has 21 cells, so 6.1
  makes it a lookup, computed by the evaluator at build time.
- The evaluator's fractional-exponent `pow` is not deterministic across hosts today (`math.Pow` takes an FMA assembly
  path on amd64 CPUs with AVX+FMA): §7 fixes it (D-REALPOW). A lookup's cells are then the same bits on every host.

#### 6.6 Consumer breaks [probe]

- **`$` keys / `$fns` / `$schema`:** none. No Sovereign JSON outside views has a `$<fn>` or `$fns` key.
- **C++ compile-time consumers** (all ≤ 125 cells, unaffected by rule A; each breaks under rule B once items 1 and 3 land):
  - `Server/DataIngester/Ingest/EventStorage.h:196` (`TableOf`);
  - `Engine/Telemetry/TelemetryEvents.cpp:203-208` (`WireSize`, `VersionOf`, `TableSql`, `TableOf` in static_assert macros);
  - `Engine/Telemetry/Tests/TelemetryItemSnapTest.h:36` and `TelemetryFeedsCatalogTest.h:33,111-112` (`VersionOf`, `TierOf`);
  - `Client/Telemetry/TelemetryClient.cpp:175` (`if constexpr TierOf`);
  - `Engine/Security/MachineIdentity/MachineIdentity.h:28-32` (`VoteOf`);
  - `Engine/Security/authorization.h:73-99` (constexpr wrappers over `StoredAuthority`, `HasStaffCapability`, `StaffTitleAuthority`; static_asserts at :97, :99).
- **Go/TS API:**
  - `verdictOf`'s signatures are unchanged; its caller `admin/internal/machinereview/judge.go:167` needs nothing.
  - `lakecols.Column` breaks at `monitoring/internal/platform/lake/internal/feeddefs/feedlegs.go:197`, `roletypes.go:129` and `rolelegs_test.go:160` (`rawast_test.go:89` names it).
- **The reply to Sovereign must name:** the `column` refusal and its rewrite; verdictOf's generated change and its new vectors; growth headroom (`entityOf`/`entityByOf`/`bindingOf` refused past 8,192 cells; `linkOf` at 1,171 event types); and the general API divergence when any fn crosses N (Q3 fact 5).

---

### Code

The units table below names every file; the shapes are:
- `internal/types`: a new `lookup.go` with `FnStored(sig, method bool) bool`, `DomainSize` and `IntDomain` (about 80
  lines), and `MaxLookupCells = 8_192` in `constants.go`. `types.Infinite` loses its four callers and is deleted (it is
  not frozen: IMPLEMENTATION-PLAN §4.2 lists only `Identical`, `Assignable` and `Join`).
- The four call sites switch to the classifier: `ir.kindOf` (`fns.go:127-136`, passing `method`), `wire.exportsMethods`
  (`form.go:159-197`: `types.FnStored(m.Type, true)`; `wire.Stored` kept, now `types.FnStored(sig, false)`, for
  `ir.kindOf` until LK-IR-CLASS switches it and deletes `wire.Stored`), `check.translated` (`wire.go:312-319`, keeping
  its `c.coll(r)` resolution of ref targets first), and `eval.runtimeInput` (`tsmode.go:15-19`, `call.go:174-184`, with
  `method = c.self != nil`).
- `internal/ir`: integer domains in `precompute.go`, `E9002` at 8,192 in `rules_decl.go`, `E9002` `translated` in
  `translate.go`, `maxCells` replaced by `types.MaxLookupCells`; then the `KeyRead` node (`pexpr.go`), a new
  `translate_key.go` (about 200 lines: index, `get`/`find`/`hasKey`/`contains`/`in`, the `??` chains), `translate_ops.go`
  (`??`), the mode rules (`E8013`, `E8014`, `E8019`), and the reserved helper names in the go, cpp and ts plans.
- `internal/conform`: vectors for integer lookups; the key candidates of §6.2.
- `internal/gen/go`, `gen/cpp`, `gen/ts`: integer lookups (types, checks, index; C++'s in-function check keeps
  `constexpr`), and one private helper per distinct key read.
- The runtime helpers, verbatim (ERRORS §1.6's pairs; `E4002`'s is §5's):
  - C++ (`canon_runtime.h.txt`, CPP-RT-FORMULAS):
    ```cpp
    inline void KeyNotFound() { OnEvalError("E4002", "no element at that index or key"); }
    inline void RangeFault() { OnEvalError("E3204", "value outside its refinement range"); }
    inline void WidthFault() { OnEvalError("E3201", "value does not fit its sized integer type"); }
    ```
  - Go (`rt.go.txt`, LK-GO): `func KeyNotFound() { Fail("E4002", "no element at that index or key") }`
  - TypeScript (the helper block, LK-TS, `canonKeyNotFound` reserved in `tsHelpers` in the same commit):
    `function canonKeyNotFound(): never { canonFail("E4002", "no element at that index or key"); }`

### Spec text

**SPEC.md §9.4, lines 1169-1178** (the three rows and the two paragraphs after them; the header rows 1167-1168 stay),
replaced by:
> | none | `isStrong(self) -> Bool` | a value computed at build time, returned by a getter | none |
> | only **finite** types, a `ref` into a table among them or at most 8,192 combinations | `canTransition(from: ref Status, to: ref Status)`, `areasVisibleTo(role: Role)`, `upgradeBonus(upgrade: Int(0..=20))` | a lookup table covering every input | none |
> | any other | `healFor(self, missingHp: Int)`; a function of 14 `Bool`s (16,384 combinations) | the body **translated** into each target | yes, with a conformance test |
>
> A parameter is **finite** when the signature fixes its values: `Bool` (2), an enum (its members, retired included), a `ref` into a table (its entries, retired included) and, in a package-level function, an integer type bounded on both sides by its sized type and its range refinements (`Int(0..=20)`: 21 values; `UInt8`: 256). A method's integer parameter is never finite: its table would be stored once per receiver. A function whose finite parameters hold more than 8,192 combinations is translated, so its body must be portable; one taking a `ref` cannot be (a translated function takes no `ref`), so more than 8,192 cells there is `E9002`, as is a larger finite function whose translation is refused. The class is read from the signature alone. A `ref` into a keyed list or a `local let` table is not finite: a function taking one falls in the third kind, whose parameters exclude refs (`E9006`). An optional parameter is never finite. Return types: any type for the first two kinds. A lookup table is a dense array over every input combination, retired members included.

**CONFORMANCE.md**
- **§1, third bullet:** "…as a **pure function** of the fields it reads, its parameters and the baked values it reads by key."
- **§2.2, the Calls bullet** (line 81) ends: "…a lookup function (called; it is baked data; an integer argument is checked as its parameter declares, CODEGEN.md §5.10)."
- **New bullet after it:**
  > - **Key reads** of a public top-level `let` of the same package whose type is a `table`, a keyed list or a map with `String`, integer or enum keys (D-KEYREAD): `c[k]` followed by `.f` steps through fields that are neither optional, refs nor collections, ending in a value of the allowed types (a missing key is `E4002`, STDLIB.md §5, §6); `c.get(k)`, or `c.find(k)` on a table or keyed list, followed by `?.f` and `.f` steps and closed by `?? d`, which is `d` when the key or a step is absent; `c.hasKey(k)` on a table or keyed list, `c.contains(k)` and `k in c` on a map. `k` is an expression of the key type. Only a `baked` emit holds the value (TypeScript `embedded` too): a `data` emit is `E8013`, a `types` emit `E8014`, a baked emit whose `values` leaves `c` out `E8019` (CODEGEN.md §5.10). Another package's value, or a `local` one, is `E9001`.
- **In the E9001 list:** §4's text of the paragraph holds this section's "indexing other than … the key reads above".
- **Line 93 replaced:**
  > The way out is the build: an `export fn` whose parameters are all finite (SPEC §9.4: `Bool`, enums, refs into a table and, at package level, integers bounded on both sides) and hold at most 8,192 combinations is computed at build time with the whole language, `pow` with a real exponent and collections included, and ships as a lookup table, which a translated body may call (DECISIONS 305, 414, D-ONE-RULE). Logic that needs a construct above over runtime values stays outside translated functions.
- **§2.4, after the table:**
  > A key read whose key is absent signals `E4002`; in C++, if the handler returns, it yields its type's zero (`false`, `0`, `0.0`, `""`, the enum's first member, `0` ms) and the function carries on. A lookup's integer argument outside its domain signals `E3201` or `E3204`; in C++, if the handler returns, the lookup reads the cell of the parameter's lower bound (CODEGEN.md §5.10).
- **§4, appended:**
  > A call from a translated function to a lookup with an integer parameter checks that argument first for `E8303`, then its sized type and range (§2.3), as the lookup's own entry does; the evaluator's TS mode does the same (D-INTLOOKUP).
- **§3, new row** (lands with LK-GO, which adds `rt.KeyNotFound`, §22.2):
  > | key read, key absent | | `E4002` | `rt.KeyNotFound` | `canon::KeyNotFound` | `canonKeyNotFound` |
- **§6, intro:** "For each translated function `F`, and each lookup with an integer parameter (its entry checks and its index are generated code: a vector inside its domain expects its stage-E cell, one outside it its entry check's code; D-INTLOOKUP), …"
- **§6.2 rows:** the key candidates of D-KEYREAD are in §12's consolidated §6.2 table (its integer and `String` rows).
- **§6.6:** unchanged (methods keep translating).
- **§8:**
  - E9002 row: "an export fn over finite parameters with more than 8,192 combinations that cannot be translated (a `ref` parameter, or a refused translation)";
  - the runtime-code list gains `E4002` (EVALUATION.md).

**CODEGEN.md**
- **§2.2 rows, lines 154-156:**
  > | package-level precomputed and lookup fns | yes | yes | `E8013` | `E8014` |
  > | methods that are lookups (SPEC §9.4) | yes | yes | enum and `Bool` parameters only (`E8013`) | `E8014` |
  > | translated functions | yes | yes | yes, without key reads (`E8013`) | yes, without key reads (`E8014`) |
- **§5.10, line 1623** begins: "**Lookup** (SPEC §9.4: every parameter finite, with a `ref` into a table among them or at most 8 192 combinations) (CG-08)."
- **The domain-order bullet** gains "an integer parameter's values ascending, from its lower bound;". "More than 65 536 cells is `E9002`" (line 1662) becomes:
  > A function taking a `ref` with more than 8 192 cells is `E9002`, since a translation takes no `ref`; any other function over 8 192 combinations is translated (SPEC §9.4).
- **New bullet after the domain order** (lands with CPP-RT-FORMULAS, which adds `canon::RangeFault` and `WidthFault`,
  §22.2):
  > - **Integer parameters** (package-level lookups only, SPEC §9.4; D-INTLOOKUP). The function takes `int64` / `int64_t` / `number`, as a translated function does, and checks the argument on entry as CONFORMANCE.md §2.3 checks a declared parameter, in parameter order: in TypeScript a safe integer (`E8303`), then its sized type (`E3201`), then its range (`E3204`); it reads its cells at `x − lo` (`x` when `lo` is 0). Go uses `rt.CheckIntWidth` and `rt.CheckIntRange`, TypeScript `canonInt`, `canonCheckWidth` and `canonCheckRange`; C++ writes the comparison in the function, `if (x < lo || x > hi) { canon::RangeFault(); x = lo; }` (`canon::WidthFault()` first for the sized type), so a `constexpr` lookup stays one: a call on the error path keeps `constexpr`, a constant evaluation outside the domain does not compile, and at run time a handler that returns reads the lower bound's cell.
- **The Translated paragraph** gains:
  > A key read (CONFORMANCE.md §2.2) is one private helper per distinct value, path and form, named by the generator's plan: in a `baked` emit it reads the value through its accessor (Go `Get<V>().Find(k)` or a map's `Get(k)`, C++ `Get<V>().Find(k)` over §5.9's sorted constant keys, TypeScript `<v>.find(k)` or a map's `get(k)`) and signals `E4002` for a missing key. A `data` emit cannot hold it (`E8013` `tableRead`), nor a `types` emit (`E8014`); a baked emit whose `values` leaves the value out is `E8019` `UnselectedTableRead`.

**WIRE.md §5.11**
- Line 495: "(no parameter besides `self`, or a lookup: SPEC §9.4)".
- Domain order (lines 501-505) appends: "an integer parameter's values ascending from its lower bound, each keyed by its canonical decimal (§5.8; package-level functions only, SPEC §9.4)."

**FINGERPRINT.md**
- **§4.5, line 214:** "…with one `map` level per finite parameter (the parameter's type as the key type; an integer parameter's type is printed without its range, as §3 leaves refinements out)".
- **§5, line 236** becomes "| `Int(1..=100)` → `Int(0..)`, change a regex or a `where` | no, unless it moves its function between lookup and translation (SPEC §9.4): a `$` key comes or goes |".
- **New row:** "| a function's finite parameters cross 8 192 combinations | yes: its class changes (SPEC §9.4) and its `$` key comes or goes |".

**EVALUATION.md §2.3, bullet 2:** "a lookup (SPEC §9.4): once per cell of its domain, in the domain order of CODEGEN.md §5.10 (for each receiver, as above);".

**IMPLEMENTATION-PLAN**
- **§4.5:** `Domains` comment adds "(an integer's values ascending; D-INTLOOKUP)"; the `PExpr` list is §4's text, `KeyRead` included.
- **§12.4:1460:** "the 8 192 lookup cells (`types`)".

**Guide** (GUIDE's, not S1's) `internal/cli/guide/emit.md:51,127-142`: rows and limit as SPEC §9.4, plus one key-read line.

### DECISIONS text

> D-ONE-RULE. **One rule for lookup versus translation (SPEC §9.4; CODEGEN.md §5.10; CONFORMANCE.md §2.2, §8; WIRE.md §5.11; FINGERPRINT.md §4.5, §5; ERRORS.md E9002; amends 289; follows 36, 296, 305, 319).** An export fn with parameters is a lookup when every parameter is finite and either one of them is a `ref` into a table or their combinations number at most 8 192 (`types.MaxLookupCells`); otherwise it is translated. Finite: `Bool`, an enum (retired members included), a `ref` into a table, and in a package-level fn an integer bounded on both sides by its sized type and range refinements (`UInt8` and `Int(0..=255)` alike); a method's integer parameter is never finite (its table would be stored per receiver), nor a `where`-refined integer, `Duration`, `Float` or `String`. The class is read from the signature, never the body, so widening the portable subset or editing a body never moves a function, its `$` keys or its C++ `constexpr` form. `E9002` is a `ref`-taking lookup over 8 192 cells, at any emit, and (`translated`) a finite function over 8 192 combinations whose translation is refused, beside the findings that refuse it, where a code emit translates it. Reason: the 14-`Bool` `verdictOf` wrote 292 KB of TypeScript and 781 KB of Go for a ten-line body; a body-dependent rule would move about thirty C++ `constexpr` lookups Source reads at compile time as v0.4 widens the subset.

> D-INTLOOKUP. **A package-level lookup over a bounded integer checks its argument and reads `x − lo` (SPEC §9.4; CODEGEN.md §5.10; CONFORMANCE.md §2.4, §4, §6; WIRE.md §5.11).** In a package-level export fn, an integer parameter bounded on both sides by its sized type and its range refinements counts its values (`Int(0..=20)`: 21; `UInt8`: 256), ascending from its lower bound, in D-ONE-RULE's domain. Such a lookup takes `int64` / `int64_t` / `number`, as a translated function does, checks its argument on entry as CONFORMANCE.md §2.3 checks a declared parameter (in TypeScript `E8303`, then `E3201`, then `E3204`, in parameter order), and reads the cell at `x − lo`. In C++ it stays `constexpr`, its check written in the function: a constant evaluation outside the domain does not compile, and at run time a handler that returns reads the lower bound's cell. Its entry checks and index are generated code, so it gets conformance vectors (a lookup's in-domain expectation is its stage-E cell; an out-of-domain one is its entry check's code), and the evaluator's TS mode checks an integer argument a translated function passes to it (`E8303`). A method's integer parameter is never finite. Reason: a build-time-only computation over a small integer range (`floor(pow(Float(upgrade), 1.2))` over `Int(0..=20)`) ships as an exact 21-cell table instead of being refused.

> D-KEYREAD. **A translated function reads a same-package table, keyed list or map by key, in a baked emit (CONFORMANCE.md §2.2, §2.4, §6.2; CODEGEN.md §2.2, §5.10; ERRORS.md E8013, E8014, E8019, E9001, E9006).** A public top-level `let` of the same package whose type is a `table`, a keyed list or a map with `String`, integer or enum keys may be read by key in a translated body: `c[k]` followed by `.f` steps through fields that are neither optional, refs nor collections (a missing key is `E4002`); `c.get(k)`, or `c.find(k)` on a table or keyed list, followed by `?.f` and `.f` steps and closed by `?? d`; `c.hasKey(k)`, `c.contains(k)` and `k in c`. Each distinct read is one private generated helper over the value's baked accessor; in C++ a handler that returns yields the type's zero. Only a `baked` emit (and TypeScript `embedded`) holds the value: a `data` emit is `E8013` `tableRead`, a `types` emit `E8014` (`TableRead`), a baked emit whose `values` leaves the value out `E8019` (`UnselectedTableRead`); another package's value or a `local` one is `E9001` `value`. Conformance candidates of `String` and integer parameters add the first and the last key of each value the body reads with keys of that type. A translated function takes no `ref` key or `ref` parameter (`E9006` `ref`): it takes the entry's record, or a key. Reason: L-0148's multiplier rows indexed by a run-time level, and about thirty of Sovereign's lookup bodies, are refused today only for such a read; a `ref` parameter would be a third form for reading an entry (DECISIONS 319).

### ERRORS.md (applied by S2)

- **E9002 summary row (1459):** "an export fn over finite parameters with more than 8 192 combinations that cannot be translated".
- **E9002 `cells`** (the existing `-` row at 1471, renamed: ERRORS §1.1 allows no `-` row beside a named variant): `fn:Name, n:Int`: `lookup table of {fn} would have {n} cells (limit 8192); a function taking a ref is never translated: split its parameters, or make it a method of the record the ref names, computed per entry`.
- **E9002 `translated`:** `fn:Name, n:Int`: `{fn} takes {n} combinations of finite inputs, more than the 8192 a lookup table holds, so it is translated, and its translation is refused: give it fewer or smaller parameters, or keep its signature and body in the portable subset`.
- **E8013 `tableRead`:** `fn:Name, modes:Kind, value:Name`: `{fn} needs {modes} mode: it reads {value} by key, and a data emit gives generated code no value to read; pass what it reads as a parameter, or read it through a precomputed method of self`.
- **E8014:** new Kind `TableRead` ("table read"); the summary row adds "a key read".
- **E8019:** new Kind `UnselectedTableRead` ("a translated function that reads a value this emit does not select") and Way `WayUnselectedTableRead` ("add the value to the emit's `values`, or remove `values` to emit every value"). S2's go-dev adds `diag.KindUnselectedTableRead: diag.KindWayUnselectedTableRead` to `wayOf` (`internal/ir/tables.go:102`), which `TestWayOfCoversEveryE8019Kind` requires (§22.2).
- **E9001 `value`:** `construct:Expr, value:Name, fn:Name`: `{construct} reads {value} in translated function {fn}, and no generated code of this package holds it: read a public value of the package, pass what it reads as a parameter, or compute it at build time, in an export fn over finite parameters that this function calls`.
- **E4002:** joins the runtime-signalled codes; its §1.6 pair is §5's, `no element at that index or key`, which `KeyNotFound`, `canon::KeyNotFound` and `canonKeyNotFound` use.

- **E9006 `ref`** (new; IR-SIG reports it, `E9006_10`): `param:Name, fn:Name, typ:Type`: `parameter {param} of {fn} has type {typ}: a translated function takes no ref; take the entry's record as a parameter, or, for a public table of the package, its key, and read the table by key`.

### Tests (failing first; each cites its rule)

- **LK-TYPES** `TestFnStored` (SPEC §9.4, D-ONE-RULE), a table of cases:
  - 13 `Bool`s → stored; 14 → translated;
  - 125×65 enums → stored; 125×66 → translated;
  - a ref plus a 100-member enum → stored;
  - keyed-list or local ref → translated;
  - package `Int(0..=20)` → stored (21); the same as a method → translated;
  - `UInt8` → 256; `UInt8(1..=10)` → 10; `Int16` → translated; `Int(0..)`, `where`, ranged `Duration` → translated.
  - Fails today on the `Int` and 14-Bool rows.
- **LK-CHECK/LK-WIRE:** a method over 91×91 enum members writes no `$` key and is accepted as a pairs element (WIRE §4.1, §5.11).
- **LK-EVAL** `TestTSModeIntLookupArg` (CONFORMANCE §4, §6): a TS-mode `eval.Vector` of `bonus(n: Int(0..=20))` at `2^53+1` expects `E8303` (today `E3204`), at `21` `E3204`, at `4` the cell; a `@ts(bigint)` caller's crossing is EVAL-TSBIG's.
- **EVAL-POW** `TestPowSameBitsWithoutFMA` (STDLIB §2.2, D-REALPOW): the test re-execs itself under `GODEBUG=cpu.fma=off` and compares a hash of 10^5 results; it fails today on an FMA host. Add pinned values for `pow(5,1.2)` and friends, and keep the E4104 cases (§7.3).
- **LK-IR-CLASS** findings and runs:
  - `E9002_1.txtar` rewritten: 91×91 enums, list result → E9002 `translated` + E9004 + E9001;
  - new `E9002_2.txtar`: ref × enum over 8,192;
  - a 14-Bool fn translated (`Body` set, no `Table`);
  - a 21-cell integer lookup with `Domains` 0..20;
  - `damageAt` still translated.
- **LK-IR-KEY:** txtars `E9001` (`value`), `E8013` (`tableRead`), `E8014` (`TableRead`), `E8019` (`UnselectedTableRead`); one translate test per admitted form and per refusal.
- **LK-CONFORM:** vectors for an integer lookup (§6); key candidates (§6.2).
- **LK-GO/CPP/TS:** goldens and run tests:
  - an out-of-domain argument gives E3204/E3201 (TS also E8303); C++ reads the lower-bound cell after a returning handler;
  - a missing key gives E4002; C++ yields the zero;
  - C++ `static_assert` compiles in-domain and fails `-fsyntax-only` out of domain, on g++ and clang++.
- **Goldens that move:**
  - `internal/ir/testdata/findings/E9002_1.txtar`;
  - the progen op (PROGEN-OPS);
  - `conform/fill_test.go:121` and `example_test.go:45`, and `ir/typeref_range_test.go:91` (package-level `half(n: Int(0..=10))` becomes a lookup: switch them to `Int(0..)` and add lookup tests); LK-IR-CLASS is granted the two `internal/conform` files and edits `ir/typeref_range_test.go`;
  - `examples/features/lookup`;
  - new gen fixtures.
  - No other example golden moves: example lookups are ≤ 63 cells and no example package fn has a bounded integer.

- **6.4:** `E9006_10.txtar` in `internal/ir/testdata/findings` (IR-SIG): `export fn f(t: ref tiers, n: Int) -> Int` is
  `E9006` `ref` (D-KEYREAD); `internal/ir/testdata/e2e/cppbaked/local_table_param.txtar` moves to `E9006` `ref` with it.

### Acceptance

- `services.admin.verdictOf`'s shape (14 `Bool`s, a portable body) is translated in an example package, its Go and TS
  signatures unchanged, its conformance vectors passing in Go, C++ and TS.
- An `upgradeBonus(upgrade: Int(0..=20))` real-`pow` lookup, a map read by key, and a translated function calling both
  pass their conformance vectors in Go, C++ (`static_assert` in-domain compiles; out of domain does not) and TS.
- The `ir` cross-check (Forecast 1) passes over every example and progen program.

### Units

| Unit | Package, files (estimated lines) | After | Tier, reason | Size |
|---|---|---|---|---|
| S1/S2 | spec, ERRORS, DECISIONS (orchestrator); S2 regenerates `internal/diag` | – | – | M |
| LK-TYPES | `internal/types`: new `lookup.go` (`FnStored(sig, method bool) bool`, `DomainSize`, `IntDomain`, about 80), `MaxLookupCells = 8_192` in constants.go; replace `Infinite` (dead afterwards) | S2 | opus: the rule every consumer reads | S |
| LK-CHECK | `check/wire.go:312-319` → `types.FnStored(m.Type, true)`, keeping the `c.coll(r)` resolution of ref targets before it | LK-TYPES, CPP-CNAMES (the `internal/check` queue) | sonnet | S |
| LK-WIRE | `wire/form.go` (`exportsMethods` → `types.FnStored(m.Type, true)`; `Stored` kept, now `types.FnStored(sig, false)`, for `ir.kindOf`) | LK-TYPES | sonnet | S |
| LK-EVAL | `eval/tsmode.go`, `call.go:174-184` (classifier with `method = c.self != nil`; `E8303` on integer arguments into a lookup from TS mode) | LK-TYPES, EVAL-STRUCT | opus: TS-mode semantics | S |
| EVAL-POW | `eval/std/pow.go` (about 250), `math.go:154`: §7's unit, which shares `internal/eval/std` with §7's and §9's other work (run sequentially) | F32-EVAL | opus: determinism | M |
| LK-IR-CLASS | `ir/fns.go` (`kindOf(sig, method)`, `exportFn` passes `method`), `precompute.go` (integer domains), `rules_decl.go` (E9002 `cells` at 8,192), `translate.go` (E9002 `translated`), `constants.go` (`maxCells` → types), `rules_gen_*` checks that assumed Bool/enum/ref, `typeref_range_test.go`; switches `kindOf`, then deletes `wire.Stored` and its test (granted `internal/wire/form.go`, `form_test.go`; the audit's deadcode lane would flag it); granted `internal/conform/fill_test.go` and `example_test.go` (the `half` tests) | LK-TYPES, LK-WIRE, IR-BODY, IR-SHAREDWALK | opus: stage E semantics | M |
| LK-IR-KEY | `ir/pexpr.go` (`KeyRead`), new `translate_key.go` (about 200; index, get/find/hasKey/contains/in, `??` chains), `translate_ops.go` (coalesce), `rules_gen_*` (E8013/E8014/E8019), go/cpp/ts plans reserve helper names | LK-IR-CLASS | opus: frozen §4.5 change and translator | M-L |
| LK-CONFORM | `conform/decls.go` (integer lookups get vectors), candidates (§6.2 keys) | LK-IR-KEY, CNF-STRUCT | opus: vector determinism | M |
| LK-GO | `gen/go/fns.go` (`domainSize`/`paramType`/`paramIndex` for integers), `pure_expr.go` (KeyRead helpers), `rt.go.txt` (`KeyNotFound`; CONFORMANCE §3's key-read row in the same commit), conformance | LK-CONFORM, GO-STRUCT | sonnet + opus review | M |
| LK-CPP | `gen/cpp/stored.go`, `baked_api.go` (integer checks through `canon::RangeFault`/`WidthFault` and the constexpr form), `translate.go` (KeyRead helpers through `canon::KeyNotFound`, zero fallback), conformance | LK-CONFORM, CPP-STRUCT | sonnet + opus review (constexpr) | M |
| LK-TS | `gen/ts/fns.go` (`ordinal`/`argType`/checks), `translated.go` (KeyRead), the helper unit `canonKeyNotFound` (granted the `tsHelpers` line of `internal/ir/constants_tables.go`: the name is reserved in the commit that adds the unit, `TestHelperNamesAreStageEs`), conformance | LK-CONFORM, TS-STRUCT | sonnet + opus review | M |
| PROGEN-OPS | `testkit/progen/ops_emit_test.go:57` (its E9002 op becomes portable: give it a list result), with §5's operator changes | S2 | sonnet | S |
| GUIDE | `cli/guide/emit.md` (this section's lines) | §22.4 | sonnet | S |
| LK-EX | `examples/features/lookup`: add an `upgradeBonus(upgrade: Int(0..=20))` real-pow lookup, a map `upgradeRates`, a translated fn calling both, a `cpp` baked emit; goldens | LK-GO, LK-CPP, LK-TS | sonnet | S-M |

Run at most two builders on heavy tests at once (§22.1); §22.2's units table is the one S3 reads.

### Forecast

1. **One classifier everywhere is the trap.** A missed call site writes a `$` key for a translated fn. Add an `ir` cross-check test that compares `kindOf` with `exportsMethods` over the examples and progen.
2. **LK-IR-KEY is the hardest unit:** `?.`/`??` chains, helper naming and plans, C++ evaluation order.
3. **Test churn** from fns that move class (E9002 txtar, progen, `half` tests).
4. **Sovereign's Resource fails `check` on 0.4 until `column` is rewritten:** schedule the reply before the bump.
5. **Precompute work drops** by 81,759 cells (verdictOf plus column) [reading; not timed].
6. **The `pow` fix moves no repo golden:** the only `pow` test is the overflow case at `eval/rules_test.go:112` [probe].

---


**Gaps the research left, with this ADR's answers:**

1. **The class shapes the Go/C++ API** (Q3 fact 5). A fn that crosses N on data growth changes its result types. Owe an ADR to align translated package fns' result types with lookups' (sized type, `time.Duration`/chrono, the entry for refs, C++ strings). Not v0.4; document it in CODEGEN §5.10.
2. **Build-time `pow` is host-dependent today:** a determinism bug. Fix it in v0.4 (D-REALPOW, coordinated with item 4).
3. **M2 narrows the outline's "(refined Int ranges count)"** to package fns. The orchestrator logs it as a technical decision, with Q3/Q4's evidence. If Louis wants M1, it adds data-mode `$` tables with integer keys, a function form for TS method lookups, and a per-receiver size guard.
4. **DECISIONS 289 is amended:** E9002 `translated` needs a code emit. A json-only package's finite fn over N becomes translated and silently leaves `$fns` (no Sovereign case). Accept it; WIRE already says translated fns never appear in data.
5. **Later items:** entry precomputed methods in key reads (`items[k].sellPrice()`); cross-package key reads; flattened Go `Bool` dimensions (a 13-Bool lookup is about 390 KB of Go at 48 B/cell [estimate]).
6. **The evaluator's own float operations under arm64 FMA** belong to the item 9 pass: same class of risk as `pow`, with no fusible pattern found outside `math.Pow`.

All six are logged; gap 1 goes to §24 (owed, not v0.4), gap 2 is §7's D-REALPOW, gap 3 is 6.1's narrowing, gap 4 is
accepted, gap 5 goes to §24, gap 6 is §3's.

### Frozen contracts

- IMPLEMENTATION-PLAN §4.5 Emit IR: `PExpr` gains `KeyRead`; `ExportFn.Domains` covers integer domains (additive); `Kind`'s meaning follows the new SPEC §9.4. Both need §4's review rule; consumers are gen/go, gen/cpp, gen/ts and conform.
- §4.4: the diag registry is regenerated (new variants and Kinds).
- `types.Infinite` is **not** frozen (§4.2 lists only `Identical`, `Assignable`, `Join`).
- `api/canon.go` is unchanged. The runtimes gain `KeyNotFound`, `RangeFault`, `WidthFault` (C++), `KeyNotFound` (Go) and
  `canonKeyNotFound` (TS).


### Sovereign impact (for the reply)

1. **`services.admin.verdictOf` becomes translated.**
   - admin.gen.go −780,602 B (+853 B function); services.admin.ts −291,547 B (+888 B).
   - +28 vectors (≈4.8 KB each) in `admin_conformance_test.go` and `admin.conformance.test.ts`.
   - Signatures are unchanged; the caller needs no edit.
2. **`telemetry.monitoring.columns.column` is refused** (E9002 `translated` + E9004 + E9001).
   - Resource must replace it with `columnsOf(t)` (already exists) or a map-valued `columnsByName(t)` (about 1,177 entries against 65,375 cells, 98.2% nil today).
   - monitoring's `feedlegs.go:197`, `roletypes.go:129` and `rolelegs_test.go:160` change.
   - lakecols.gen.go −723,788 B.
3. **No change** to any `$` key, `$fns`, `$schema`, C++ header or Source compile-time use. The 15 translated fns are unchanged.
4. **Headroom:** `entityOf`, `entityByOf` and `bindingOf` (non-portable) are refused past 8,192 cells (410 event types at 20 roles); `linkOf` at 1,171 event types.
5. **The `pow` fix changes no Resource output:** the only `pow` has an integer exponent.

## 7. Math: `sqrt` and `pow` with an `Int` exponent in translated code; build-time `pow` made deterministic (DECISIONS D-POWINT, D-REALPOW)

ADR-0025 item 4, and a determinism bug two research passes found independently. Probes in `/var/tmp/canon-040-plan/P4/`
(`powprobe/`, `xprobe/`, `expprobe2/`, `expprobe3/`, `f32probe/`) and `/var/tmp/canon-040-plan/P3/`.

### 7.1 `sqrt`

**Facts**
- Today:
  - **STDLIB.md:112:** `sqrt(x: Float) -> Float | IEEE square root | E4104 if x < 0 | 0` [reading].
  - **Evaluator** (`internal/eval/std/math.go:147-150`): `floatResult(h, math.Sqrt(floatOf(x)))`. A negative `x` gives NaN, which `floatResult` reports as E4104 (`arith.go:107-114`) [reading].
  - **Checker** (`internal/check/builtins.go:190`): one row (Float→Float) [reading].
  - **Translated code:** E9001. CONFORMANCE.md:88 names `sqrt`; `internal/ir/tables.go:50-58` has no entry, so `builtinFits` fails (`translate_call.go:103-105`), then `refuseScan` and E9001 at `translate.go:225` [reading].
- Correct rounding on every target:
  - **Go:** `math.Sqrt` is the hardware SQRTSD/FSQRT, or the exact bit-by-bit fallback.
  - **C++:** `std::sqrt` is IEEE 754 squareRoot, `sqrtsd` under SSE2 (CONFORMANCE §5).
  - **JS:** ECMA-262 §21.3.2.33 `Math.sqrt` step 4 is "Return 𝔽(the square root of ℝ(n))". It is exactly specified, whereas `Math.pow` (§21.3.2.27) is `Number::exponentiate`, which is implementation-approximated [reading, tc39.es].
- **Cross-target probe:** 58 sqrt inputs (±0, subnormals, MaxFloat64, negatives) gave identical bits in:
  - Go;
  - g++ 15.2 and clang++ 21.1 at `-O2 -ffp-contract=off`, with and without UBSan;
  - node 24.
  `sqrt(-0.0)` is `-0.0` and is not an error, because −0.0 < 0 is false [probe].
- **Float32:** today `Float32` is `Float` in expressions (TYPES §7.3). A binary64 sqrt stored into a Float32 rounds once more, and that equals the binary32 sqrt for all 2,139,095,040 finite non-negative floats (exhaustive probe; double rounding is innocuous because 53 ≥ 2·24+2) [probe].
- **Sovereign:** no `sqrt` in the 8,637 `.canon` files, and a full build logged 0 sqrt calls [probe].

**Problem.** E9001 refuses a construct that is exactly specified on every target.

**Decision.**
- Admit `sqrt(x: Float)` in translated code as one checked helper:
  - Go: `rt.SqrtFloat`.
  - C++: `canon::SqrtFloat`.
  - TS: `canonSqrt` = `canonF(Math.sqrt(x))`.
- **Float32:** superseded by §8's `-a, abs, min, max, clamp, sqrt (Float32)` row of CONFORMANCE §3 (the binary64 square
  root rounded once to binary32, through the `Float` helpers; the research's exhaustive probe shows it equals the binary32
  square root in every target).
- Rejected: keeping `sqrt` refused. No target differs.

**Code**
- `ir`: `tables.go` +1 entry; `constants.go` adds `BuiltinSqrt`.
- `gen/go`: `constants.go` `builtinHelper` gets `{"SqrtFloat","SqrtFloat"}`; `rt.go.txt` +1 function.
- `gen/cpp`: `operators.go`; `signals.go` `callSignals` (sqrt can signal: true); runtime +1 function.
- `gen/ts`: `builtinFloat` gets `canonSqrt`; helper +1.
- Evaluator: unchanged.

**Spec text**
- STDLIB §2.2 row (one text for §7 and §8; `Flt` is §8's constraint): `| sqrt<T: Flt>(x: T) -> T | the square root, correctly rounded (IEEE 754 squareRoot); a Float32 is the binary64 square root rounded once to binary32; sqrt(-0.0) is -0.0 | E4104 if x < 0 | 0 |`
- CONFORMANCE §3 row (lands with GO-MATH, which adds `rt.SqrtFloat`, §22.2): `| sqrt(f) | IEEE square root, correctly rounded | E4104 if f < 0 | rt.SqrtFloat | canon::SqrtFloat | canonSqrt |`

**Tests**
- `ir` `TestTranslateMathBits`: `sqrt` translates to `Call{BuiltinSqrt}`. Fails first with E9001.
- The new example's vectors: Float candidates ±0, ±0.5, ±1, ±1e300, ±max. The negative ones expect E4104.

### 7.2 `pow` with an `Int` exponent (D-POWINT)

**Facts**
- **Signature:** one row, `pow(x: Float, y: Float) -> Float`, "IEEE pow", E4104 if NaN or infinite (STDLIB.md:113).
  - The intro, STDLIB.md:100, says all arguments of a call have the same base type, with an integer literal accepted where the others are Float [reading].
- **Evaluator:** `math.Pow(floatOf(x), floatOf(y))` (`math.go:152-155`). `floatOf` accepts an Int too (`arith.go:42-50`) [reading].
- **Checker** (`builtins.go:191`): concrete Float parameters.
  - An integer literal adopts Float (`bcall.go:228-237`, `ConvIntLitToFloat`).
  - An Int variable exponent is E3002 [reading].
- **No `^` operator:** `^`, `&` and `~` are E1106 outside literals (GRAMMAR.md:36). `|` is union and line continuation [reading].
- **Translated code:** E9001 (CONFORMANCE.md:88) [reading].
- **No DECISIONS item** mentions `pow`, `sqrt`, `^` or shifts (grep). Relevant items:
  - 305 (every ban names its way out);
  - 414 (E9001 and E9006 name their way out);
  - 319 (one form per meaning);
  - 460 (a negated literal is judged by its value) [reading].
- **Go's `math.Pow`** (`/usr/local/go/src/math/pow.go`):
  - for an integral `y` it multiplies successive squarings of the normalized mantissa over the bits of `|y|`, from the lowest bit;
  - a negative `y` does `a1 = 1/a1`;
  - then `Ldexp`;
  - it sees `Float(y)`, so `|y| > 2^53` loses the value and parity [reading].
- **Scan:** exactly one `pow` in Resource (and in the measurement tree's copy): `ui/wndStyle.canon:27`, `check fits: defines.all(d => Float(d.value) < pow(16.0, Float(digits)))` with `digits: Int(1..=8)`. That is a Float exponent, inside a check. There is no `sqrt` and no `^` [probe].

**Problem.** An Int-exponent `pow` (game curves such as `1.05^level`) is refused in translated code. `Math.pow` and libm `pow` are not specified bit-exactly. An Int exponent can be bit-exact if the algorithm is specified.

**Decision (D-POWINT)**

*Rows and row choice*
- **New row:** `pow(x: Float, y: Int) -> Float`. The existing `pow(x: Float, y: Float)` stays, build time only. Both keep the parameter names `x` and `y`, so named arguments map the same way (`std.ParamIndex` keeps one list per name).
- **Row choice:** by the static type of `y`, with optionality stripped.
  - An integer type of any width, or an integer literal (negated or not), picks the Int row.
  - A `Float` picks the Float row.
  - An optional exponent then reports E3403. Any other type is E3002 against Float, as today.
- **Consequences:**
  - `pow(x, 2)` is the integer form; `pow(x, 2.0)` is the real form.
  - An integer-literal `x` still adopts Float: `pow(2, 3)` is `8.0`.
  - The result type stays Float, so no existing typing changes. An Int-variable exponent, E3002 today, becomes valid.

*The algorithm.* Binding, identical in the evaluator, Go, C++ and TS:
1. `m = |y|` as an unsigned 64-bit integer (|−2^63| = 2^63). `r = 1.0`. `b = x`.
2. While `m > 0`:
   - if `m` is odd, `r = r × b`;
   - then `m = ⌊m/2⌋`;
   - then, if `m > 0`, `b = b × b`.
3. If `y < 0`, `r = 1.0 / r`.
4. The result is `r`; E4104 if it is infinite.

Rules on top of the steps:
- Each `×` and `/` is one binary64 operation, rounded to nearest, ties to even.
- Infinities and zeros reached on the way are kept: `pow(1e200, -2)` is `0.0`.
- NaN is impossible:
  - `|x| > 1` only grows;
  - `|x| < 1` only shrinks;
  - `0 × ∞` cannot occur;
  - `1/±∞` is ±0.
- The loop never squares after the last bit, so an unused overflow never raises E4104.
- A final infinite value occurs only when the true result overflows, or for a negative `y` with an underflowed power.
- `pow(x, 0)` is `1.0`, so `0^0` is 1, as in IEEE `pown`.
- `|y|` up to 2^63 takes at most 64 iterations. The cost stays 0 steps.
- There is no FMA risk: there are no additions (probe below).

*Negative exponent.* Defined as `1/pow(x, |y|)`, not refused.
- A refusal would make `pow(1.1, level - 10)` fail at run time below level 10.
- The extra rounding is one more than binary powering already does.
- It is also exactly Go's `math.Pow` order for negative integral exponents (`a1 = 1/a1`).

*Choice of right-to-left.* The research's probe (`/var/tmp/canon-040-plan/P4/powprobe/`) shows right-to-left equals `math.Pow` except:
- subnormal intermediates;
- `|y| > 2^53`;
- negative `y` whose positive power is subnormal.

Left-to-right differs in 38% of normal cases.

*No `Int`-to-`Int` `pow`*, rejected for three reasons:
- ADR-0025 does not ask for it.
- An integer-literal `pow(2, 10)` is Float today, so an Int row would change its type or need a literal rule.
- `pow(Float(b), n)` is exact while `|b^n| ≤ 2^53` (every intermediate is then ≤ the result), and `shiftLeft(1, k)` is 2^k.

*Evaluator.* `mathPow` dispatches on the dynamic type of `y`, as `convInt` does at `math.go:20-28`: a `*value.Int` takes the steps. This must happen before `floatOf`, which would silently widen. Dispatching on `Callee.Overload` is rejected because it depends on table order.

*Float exponent.* It stays build time.
- It is E9001 in translated code, with the new variant `realExponent` naming the Int-exponent way out (DECISIONS 305, amends 414).
- Its build-time determinism gap is §7.3.

*Effect on build-time values.* The only `pow` in Resource has a Float exponent and is unaffected. I prototyped the more aggressive variant (integral Float exponents also through the steps) and rebuilt Sovereign:
- 84 `pow` calls, all bit-identical (43 × 16^4, 41 × 16^8);
- 0 output files rewritten [probe].

**Code**
- `check`:
  - `builtins.go`: Int row appended, so the Float row keeps overload 0 and the Int row is overload 1.
  - `bcall.go` (`applyRows` at :98-115 sends any multi-row arity match to the graph-only `applyNextForm` at :114): add a scalar-row step before it. It synthesizes `y` once, picks the row, checks `x` against Float (the literal adopts it) and accepts `y` against the row. About 40 lines.
- `eval/std`: `math.go` dispatch plus `powInt`, about 25 lines.
- `ir`:
  - `builtinSpec` gains per-position kinds; today `builtinFits` at `translate_call.go:111` requires all arguments of the same kind.
  - pow = `{BuiltinPow, arity 2, pos [floatKinds, intKinds]}`.
  - A Float `y` reports `E9001.AtRealExponent`.
- `gen/*`: helpers in §9.5.

**Spec text**
- **STDLIB §2.2 intro** (one text for §7 and §8): "All arguments of one call are integers, floats or durations; floats of both widths mix, the call taking their join, `Float` (§1.1), and a literal takes the others' type. Mixing integers with floats is `E3002`, except `pow`'s exponent, an `Int` or a `Float` (below)."
- **STDLIB §2.2 rows:**
  - `| pow(x: Float, y: Int) -> Float | x to the integer power y, by the steps below, the same bits in the evaluator and every translation | E4104 if the result is infinite (pow(0.0, -1), pow(10.0, 309)) | 0 |`
  - the `pow(x: Float, y: Float)` row is 7.3's.
- **New paragraph after the table:** "**`pow` with an `Int` exponent.** The row is chosen by the static type of `y` (TYPES.md §12.2): an integer type, or an integer literal, chooses `pow(x: Float, y: Int)`; a `Float` chooses `pow(x: Float, y: Float)`. So `pow(x, 2)` is the integer form and `pow(x, 2.0)` the real one, which a translated function refuses. An optional exponent chooses by its content and is `E3403`. The integer form is computed by these steps and no other: (1) `m` is `|y|` as an unsigned 64-bit integer (`|−2^63|` is `2^63`), `r` is `1.0`, `b` is `x`; (2) while `m > 0`: if `m` is odd, `r = r × b`; then `m = ⌊m / 2⌋`; then, if `m > 0`, `b = b × b`; (3) if `y < 0`, `r = 1.0 / r`; (4) the result is `r`, `E4104` when infinite. Each `×` and `/` is one IEEE 754 binary64 operation rounded to nearest, ties to even. Infinities and zeros on the way are kept (`pow(1e200, -2)` is `0.0`); NaN cannot occur; `pow(x, 0)` is `1.0` for every `x`. These are the products of Go's `math.Pow` for an integral exponent: the results agree with it except where a value on the way is subnormal or `|y| > 2^53`. There is no `pow` of two `Int`s: `pow(Float(b), n)` is exact while the result is at most 2^53, and `shiftLeft(1, k)` is 2^k."
- **TYPES §12.2,** last bullet: "…, `next:` accepting `fn(T) -> [T]` or `fn(T) -> T?`, and `pow`'s exponent: `Int` or `Float`, chosen by its static type (STDLIB.md §2.2)."
- **CONFORMANCE §3 row** (lands with GO-MATH, which adds `rt.PowFloat`, §22.2): `| pow(f, n) (Int n) | STDLIB.md §2.2's steps | E4104 if the result is infinite | rt.PowFloat | canon::PowFloat | canonPow |`
- **CONFORMANCE §5:** this section's sentence ("`pow`'s steps are multiplications and one division, never a sum, so no contraction applies; `sqrt` is one operation.") is in §3's CONFORMANCE §5 block.
- **EVALUATION §6.2:** this section's sentence is in §8's replacement of §6.2.
- **SPEC §20.1**, the row `| sqrt(x) pow(x, y) | …` (SPEC.md:2556) becomes: `| sqrt(x) pow(x, n) pow(x, y) | Float (sqrt of a Float32 a Float32); sqrt correctly rounded; an Int exponent n by STDLIB.md §2.2's steps (the same bits in every target), a Float exponent at build time only; a NaN or infinite result is E4104 |`

**Diagnostics.** E9001 splits into variants:
- `construct`: the existing text.
- `realExponent`, args `construct:Expr, fn:Name`: `{construct} is not allowed in translated function {fn}: pow with a Float exponent has no portable definition; give it an Int exponent, pow(x, n), or compute it at build time, in an export fn over finite parameters that this function calls`

The variant split renames the generated `diag.E9001.At` to `AtConstruct`. There is one call site, `internal/ir/translate.go:225`.

**Tests (written first)**
- **eval/std `TestPowIntExponent`** (cites STDLIB §2.2, D-POWINT). Rows taken from the probe's `go.out`:
  - `pow(0,0)` = 1.0;
  - `pow(-0.0,3)` = −0.0;
  - `pow(-0.0,-1)` is E4104;
  - `pow(1e200,-2)` = 0.0;
  - `pow(2.0,MIN)` = 0.0;
  - `pow(0.5,MIN)` is E4104;
  - `pow(10,309)` is E4104;
  - `pow(1.1,100)` bits;
  - `pow(x,1)` and `pow(x,-1)` bitwise.

  Rows that fail on today's `math.Pow`:
  - `pow(-1.0, MaxInt64)` must be −1 (`math.Pow` gives 1);
  - `pow(-0.002982215265734935, -122)` must be `0x7fe6bc3c3c8a9ad5`-style rtl bits (`math.Pow` differs; take the exact bits from `go.out`).
- **check `TestPowRowChoice`:**
  - literal 2 and an `Int8` variable pick the Int row;
  - 2.0 picks the Float row;
  - an `Int?` gives E3403;
  - a String gives E3002;
  - `pow(2, 3)` is Float.

  Fails first: an Int variable is E3002 today.
- **ir `findings/E9001_<n>.txtar`** (`realExponent`): `pow(x, 2.0)` in a translated fn.

### 7.3 Build-time `pow` with a `Float` exponent gives the same bits on every host (D-REALPOW)

#### Facts [probe]

- `internal/eval/std/math.go:152-155` computes `pow` with Go's `math.Pow`, which takes `Exp(y × Log(x))` for a
  fractional exponent (`pow.go:120-128`).
- `math.Exp` is assembly on amd64, arm64, loong64 and s390x. On amd64 it switches at run time to a `VFMADD213SD` path when
  the CPU has AVX and FMA (`exp_amd64.go:11`, `exp_amd64.s:58,143-158`); on arm64 it is built on `FMADD`
  (`exp_arm64.s`). `math.Log` is assembly on amd64 and s390x.
- On one amd64 binary, `GODEBUG=cpu.fma=off` changes 15,568 of 200,000 random `pow(x, y)` results (7.8%), and 139 of
  2,002 raw values of `pow(n, 1.2)` for `n ≤ 1000` by one ulp (their floors are equal). `pow(2, 1.2)`, `pow(5, 1.2)`
  (2 ulp) and `pow(14, 1.2)` change.
- So a lookup's cells, a stored `Float` and a conformance expectation computed from a fractional `pow` depend on the
  machine that ran the build (DOCTRINE §5), and `canon build --check` on other hardware could report stale outputs.
- Today's Sovereign output is unaffected: its only `pow` (`ui/wndStyle.canon:27`, inside a check) has the integral
  exponents 4 and 8, which Go computes exactly; an aggressive prototype (integral `Float` exponents through D-POWINT's
  steps) rebuilt Sovereign with 0 files changed and its 84 `pow` calls identical.
- v0.4 makes this matter: L-0148's `floor(pow(Float(upgrade), 1.2))` is a build-time lookup (§6.5), whose cells come
  from this `pow`.

#### Problem

Build-time arithmetic must give the same bits on every host. Only the fractional-exponent `pow` reaches a platform
routine whose result varies with the CPU.

#### Decision

`pow(x: Float, y: Float)` is computed by Canon's own code, in this order:
1. **An integral `y`** (`y` equals `⌊y⌋`): with `|y| < 2^63`, D-POWINT's steps on the `Int` value of `y`; with
   `|y| ≥ 2^63` (an even integer), `1.0` when `|x| = 1`; when `|x| < 1`, `0.0` for `y > 0` and `E4104` for `y < 0`; when
   `|x| > 1`, `E4104` for `y > 0` and `0.0` for `y < 0`.
2. **`x = 0`** (either sign): `+0.0` for `y > 0`, `E4104` for `y < 0`.
3. **`x < 0` with a non-integral `y`** (the result would be NaN): `E4104`.
4. **`y = 0.5`** is `sqrt(x)`, and **`y = -0.5`** is `1.0 / sqrt(x)`, with `sqrt`'s errors.
5. **Otherwise** (`x > 0`, `y` non-integral): `exp(y × ln x)` evaluated in `math/big` arithmetic, every `big.Float` at
   128 bits of precision with rounding to nearest even, then rounded once to the nearest binary64, ties to even; `E4104`
   when that value is infinite. `ln` reduces `x` to `m × 2^e` with `m` in `[1, 2)` and sums
   `2 × atanh((m − 1) / (m + 1))`; `exp` reduces its argument by multiples of `ln 2` and sums the Taylor series; each
   series stops at the first term whose magnitude is at most `2^-136` times the partial sum's (a zero term included);
   `ln 2` is computed by the same `atanh` series at the same precision, once per process.
- No floating-point operation precedes the final rounding, so no compiler can fuse or reorder anything on any
  architecture, and the code has no platform branch.
- Rejected: porting Go's pure-Go `exp`/`log` with an explicit `float64()` on every product (§6's research): each missed
  conversion is a fusion an arm64 build could make, untestable without arm64 hardware, and the port copies
  BSD-licensed code with its notice (the one-header rule; arguably a dependency Louis approves). Rejected: documenting
  the limit (a determinism bug is fixed, never documented).

#### Code

`internal/eval/std`: a new `pow.go` (about 200 lines: the dispatch of `mathPow` on `y`'s dynamic type, D-POWINT's
steps, the five cases above, `bigLn`, `bigExp`), and `math.go:152-155` calling it. Every product of D-POWINT's steps is
written `float64(r * b)` (`float64(b * b)`), D-FPEVAL. Constants (`powBits = 128`, the series cut-off) in
`constants.go`.

#### Spec text

STDLIB §2.2's `pow(x: Float, y: Float)` row (the one text for that row; 7.2 points here):
> `| pow(x: Float, y: Float) -> Float | x to the power y, computed as below, the same bits on every host; at build time only (CONFORMANCE.md §2.2) | E4104 if the result is NaN or infinite (pow(0.0, -1.0), pow(-8.0, 0.5)) | 0 |`

and after 7.2's paragraph "`pow` with an `Int` exponent", a new paragraph:
> **`pow` with a `Float` exponent** is computed in this order: an integral `y` with `|y| < 2^63` by the steps above, on `y`'s integer value; an integral `y` with `|y| ≥ 2^63` gives `1.0` when `|x| = 1`; `0.0` when `|x| < 1` and `y > 0`, or `|x| > 1` and `y < 0`; `E4104` when `|x| < 1` and `y < 0`, or `|x| > 1` and `y > 0`; `x = 0` (either sign) gives `+0.0` when `y > 0` and `E4104` when `y < 0`; `x < 0` with a non-integral `y` is `E4104`; `y = 0.5` is `sqrt(x)` and `y = -0.5` is `1.0 / sqrt(x)`; otherwise `exp(y × ln x)` is evaluated with 128 bits of precision and rounded once to the nearest binary64, ties to even, `E4104` when infinite. No step depends on the host, so a lookup table built from it has the same cells on every machine (D-REALPOW).

#### DECISIONS text

> D-POWINT. **`sqrt`, and `pow` with an `Int` exponent, in translated functions, by steps STDLIB fixes (STDLIB.md §2.2; TYPES.md §12.2; CONFORMANCE.md §2.2, §3, §5; EVALUATION.md §6.2; ERRORS.md E9001).** `sqrt` is admitted in translated code: every target's square root is IEEE 754's correctly rounded one (`E4104` for a negative argument; `sqrt(-0.0)` is `-0.0`). `pow` gains the row `pow(x: Float, y: Int) -> Float`, chosen by the static type of `y` (an integer type or an integer literal; `pow(x, 2.0)` keeps the `Float` row). It is computed, in the evaluator and in every translation, by right-to-left binary powering: `m = |y|` as an unsigned 64-bit integer, `r = 1.0`, `b = x`; while `m > 0`, `r = r × b` when `m` is odd, then `m = ⌊m / 2⌋`, then `b = b × b` when `m > 0`; then `r = 1.0 / r` when `y < 0`; the result is `E4104` when infinite. `pow(x, 0)` is `1.0` for every `x`, and no NaN can arise. The `Float`-exponent row stays build-time only: in a translated function it is `E9001` `realExponent`, whose ways out are an `Int` exponent and a build-time lookup over finite parameters. There is no `pow` of two `Int`s. Reason: formulas such as `1.05^level` need an integer power at run time; `Math.pow` and libm's `pow` are not specified bit for bit, while a fixed sequence of multiplications is, and right-to-left equals Go's `math.Pow` except where a value on the way is subnormal or `|y| > 2^53`.

> D-REALPOW. **Build-time `pow` with a `Float` exponent gives the same bits on every host (STDLIB.md §2.2; DOCTRINE §5).** `pow(x: Float, y: Float)` computes an integral `y` by D-POWINT's steps (or by its limits past `2^63`), `y = ±0.5` through `sqrt`, the NaN and pole cases as `E4104`, and every other case as `exp(y × ln x)` in `math/big` arithmetic at 128 bits, rounded once to the nearest binary64. No floating-point operation precedes that rounding, so no architecture can fuse or reorder it. Reason: v0.3's `math.Pow` takes an FMA path on amd64 CPUs with FMA and FMADD assembly on arm64, so one source built lookup cells and stored values with different bits on two machines (15,568 of 200,000 random `pow(x, y)` differ between FMA and non-FMA runs of one amd64 binary).

#### Tests (failing first)

- `internal/eval/std` `TestPowSameBitsWithoutFMA` (STDLIB §2.2, D-REALPOW): the test re-executes itself with
  `GODEBUG=cpu.fma=off` and compares a hash of 100,000 seeded `pow(x, y)` results with its own run; it fails today on an
  FMA host. Beside it, pinned bits for `pow(2.0, 1.2)`, `pow(5.0, 1.2)`, `pow(14.0, 1.2)`, `pow(1.5, -0.25)`, and the
  `E4104` cases (`pow(-8.0, 0.5)`, `pow(0.0, -1.0)`, `pow(1e300, 2.5)`); the `|y| ≥ 2^63` rows `pow(0.5, -1e19)` `E4104`,
  `pow(2.0, -1e19)` = `0.0`, `pow(0.0, -1e19)` `E4104` and `pow(-1.0, 1e19)` = `1.0`; and `pow(-0.0, 0.5)` = `+0.0`
  (step 2 before step 4).
- `TestPowFloatMatchesExactWithinHalfUlp`: for 20,000 seeded `(x, y)` with `x` in `[2^-20, 2^20]` and `|y| ≤ 8`, the
  result is within half an ulp of a 256-bit reference computed by the same `big` code at higher precision (an
  equivalence-style test: it passes on today's `math.Pow` for most inputs; what fails first is the FMA hash above).
- The `pow(16.0, Float(digits))` of Resource's check keeps its value: a pin over `digits` in 1..8.

#### Unit

**EVAL-POW**: `internal/eval/std` (`pow.go`, `math.go`, `constants.go`, its tests). It carries 7.2's evaluator half
(the `Int` row's dispatch and steps) and 7.3. Opus (numerics, determinism). Size M. It shares `internal/eval/std` with
§9's EVAL-BITS: they run one after the other.

#### Units of 7.1 and 7.2

7.1 and 7.2's other halves are CHECK-MATH (`internal/check`), IR-MATH (`internal/ir`), CPP-RT-FORMULAS, CPP-MATH,
GO-MATH and TS-MATH (the runtime helpers and generators), listed with §9's and §11's in §9.6.

## 8. `Float32` arithmetic is binary32 (DECISIONS D-F32ARITH, D-F32BOUND, D-F32FIX; amends 399, 400, 412 and TYP-11)

ADR-0025 item 5. The research prototyped the semantics in a scratch compiler (`/var/tmp/canon-040-plan/P5/src3`, patches
V1-V3), rebuilt Sovereign's project with it three times, scanned every `Float32` expression of the 146 packages
(`scan-v0.tsv`), and compiled the legacy rarity formula of L-0148 (`cpp/rarity.cpp`).

1. **The width is part of a float's static type; static identity stays merged.**
   - TYPES §6.1 is unchanged: `Float32` is `Float` for identity, as `Int8` is `Int`. Assignability, `==`, widgets and dependent branches therefore do not change.
   - What changes: arithmetic result types, literal typing, joins and binding.
   - Every position that expects a float converts the value to its width. The checker records this in `check.Info.Conv` with two new `ConvKind`s:
     - `FloatRound`: Float → Float32, nearest-even, `E3202` on overflow.
     - `FloatWiden`: Float32 → Float, exact.
   - Operators never convert.
2. **Operators.**
   - `Float32 op Float32` gives `Float32`, computed in binary32 and rounded at each operation.
   - A `Float32` with a `Float` gives `Float`; the `Float32` operand is widened exactly.
   - Unary `-` keeps the width. `%` stays `E3007`.
   - An `Int` variable with a float stays `E3007`. Where a `Float32` is expected it is `E3311` (new variant) with the way out `Float32(n)`.
3. **Literals adopt a Float32 context** (exact definition in §2).
   - The value is the decimal rounded once to binary32, never through binary64.
   - An overflow is a static `E3202`.
   - With no context, a float literal is a `Float`.
4. **Conversions.**
   - `Float32(x)` is new, for `Int`, `Float` and `Float32` arguments. It rounds; `E4104` when a `Float` rounds to infinity.
   - `Float(x)` widens a `Float32` exactly.
5. **Builtins.**
   - `abs`, `min`, `max`, `clamp` and `sum` on Float32 give Float32.
   - `Num`/`NumD` type parameters bind to the join of their non-literal arguments, so `min(f32, f64)` is a `Float`.
   - `floor`, `ceil`, `round` and `Int` take Float32 (exact widening).
   - `sqrt` follows its argument's width (binary32 square root; P4 decides translated `sqrt`).
   - `pow` stays Float-only.
6. **Errors.**
   - A binary32 NaN, overflow or zero divisor is `E4104` (hard).
   - An implicit rounding that overflows is `E3202` (soft, as storage already is).
   - An explicit `Float32(x)` that overflows is `E4104`.
7. **Float32 refinement bounds are Float32 constants (Option R).** `Float32(..=0.05) = 0.05` stops being `E3204`.
8. **Targets.**
   - `Float32` is `float32` / `float` / `number` in every pure function and conformance test. Package-level translated fns change their public Go/C++ signatures; Sovereign has none with floats.
   - Each binary32 operation is a checked helper. It computes in binary64, checks the result, then narrows with an explicit conversion. This is exact for `+ - * /` and `sqrt`.
9. **Three latent 0.3.0 bugs are fixed by the same machinery** (D-F32FIX): a Float field printed with binary32 digits, a translated call skipping Float32 argument rounding, and double-rounded Float32 literals.
10. **Language version: bump to `canon: "0.2"`.**
    - Compiler 0.4 reads only 0.2. `canon: "0.1"` is `E1001` `retired`, which names the way out.
    - One semantics. Sovereign edits one line.

### 8.1 Today, precisely

**Facts**
- F1 `[reading]` `Float32Type = Basic{K: Float, Bits: 32}` (`internal/types/constants.go:101`). Identity merges the widths: `Identical` dispatches the Float kind to `sameKind` (`internal/types/judge.go:6-12, 147-152`). TYPES §2 row (l.82), §6.1 (l.481) and §7.3 (l.772) say "Float32 is Float in expressions". `types.Join` returns the first branch's type when two types are identical (`judge.go:103`). So `if c { f32 } else { f64 }` is typed `Float32` and `min(f32, f64)` is `Float32`: the first argument binds (`check/binding.go:60-72`).
- F2 `[reading]` `a + b` with Float32 operands is typed `Float`: every Float×Float row gives `types.FloatType` (`check/constants_ops.go:24-32`, `arithResult` `check/ops.go:451`). Unary `-` keeps the base (`ops.go:39-40`), so `-f32` is typed `Float32`.
- F3 `[reading]` A float literal always synthesizes `Float` (`check/expr.go:111-112`). `exprType` drops the width (`ops.go:168-185`), so a literal next to a Float32 is a Float. An integer literal next to a Float32 converts with `To=Float32` (`ops.go:225-230`), but the evaluator tags it Float (`eval/convert.go:30-33`).
- F4 `[reading]` A Float stored into a Float32 is rounded, `E3202` soft at |x| ≥ 3.4028235677973366e38 (`eval/store.go:83-114`, `eval/constants.go:79-80`). Storing into a plain `Float` does no walk (`eval/walk.go:143-170`), so the value keeps its tag.
- F5 `[reading]` A value is `value.Float{V float64, T types.Type}`; `T` is the type it was stored as (`value/scalar.go:44-68`). Both text (`CanonText`) and JSON (`wire/encode.go:69-85`) choose binary32 digits from that tag, not from the static type.
- F6 `[reading]` What the evaluator does today:
  - Arithmetic is binary64 and tags the result Float (`eval/std/arith.go:15-28, 104-113`).
  - `Neg` and `abs` tag Float (`arith.go:155-161`, `std/math.go:91-98`).
  - `min`, `max` and `clamp` return the chosen argument with its own tag.
  - `sum` accumulates in binary64 (`std/aggregate.go:205-230`).
  - Literals parse at 64 bits (`eval/expr.go:107-119`).
- F7 `[probe]` probe1 under 0.3.0, compared with the target semantics (prototype V2):

| expression | 0.3.0 | new |
|---|---|---|
| `sum64: Float = r.a + r.b` (a=0.1, b=0.2 Float32) | 0.30000000447034836 | 0.30000001192092896 |
| `sum32: Float32 = r.a + r.b` | 0.3 | 0.3 |
| `chain64: Float = r.a * r.b + r.a` | 0.12000000208616257 | 0.12000000476837158 |
| `copy64: Float = r.a` | **0.1** (wire bug) | 0.10000000149011612 |
| `r.a == 0.1` / `r.a <= 0.1` | false / false | true / true |
| `"{-r.a}"` | -0.10000000149011612 | -0.1 |
| `"{r.a + r.b}"` | 0.30000000447034836 | 0.3 |
| `big: Float32 = 1.00000005960464477550` | **1** (double rounding) | 1.0000001 |
| `intLit: Float = r.a * 3` | 0.30000000447034836 | 0.30000001192092896 |
| `joinIf: Float = if r.a > 0.0 { r.a } else { 2.0 }` | **0.1** (wire bug) | 0.10000000149011612 |

- F8 `[probe]` `Float32(1.5)` is `E3005` "Float32 is not callable". No conversion row exists (`check/builtins.go:178-191`).
- F9 `[probe]` `let big: Float32 = 1e39` is a static `E3202` ("big: 1e+39 overflows Float32", `check/litcheck.go:210-220`). `a < 1e39` is accepted.
- F10 `[probe]` `bias: Float32(0.0..=0.05) = 0.05` is `E3204` "0.05 is outside 0.0..=0.05". Bounds are folded as Float (`check/refine.go:80-94` `boundType`; DECISIONS 412; `check/testdata/findings/E3204_4.txtar`).
- F11 `[reading]` Generated code today:
  - Pure functions take Float32 as `float64` / `double` / `number` (`gen/go/translated.go:190-206`, `gen/cpp/fns.go:12-30`, CONFORMANCE §2.3).
  - Record methods take `float32` / `float` and convert (`gen/go/translated.go:150-162, 210-240`; `gen/cpp/methods.go:94-107, 200-215`).
  - Package-level translated fns are "public and pure at once" (CODEGEN §5.10 l.1704; `gen/cpp/values.go:74-90`). Their Float32 shows as `float64` / `double` in the public API (`[probe]` probe3: `func Half(x float64) float64`).
  - On exit, a Float32 result goes through `ToFloat32` (`E3202`). On entry there is only `CheckFloatArg`, no rounding (`gen/cpp/fns.go:150-190`, `gen/go/translated.go:244-270`).
  - The IR: `computed()` maps every float to Float (`ir/translate_expr.go:117-127`), so Float32 math is emitted as `AddFloat`. Only `IntLitToFloat` conversions are portable (`translate_expr.go:49-73`). A typed Float32 `let` is `E9001` (`ir/translate.go:119-151`).
- F12 `[probe]` **Latent bug.** probe3 has a translated `caller(y: Float)` that calls `half(x: Float32)` with `y / 3.0`. The generated Go passes the unrounded double, and its own conformance test fails: `caller(y=1) = 0.16666666666666666 [], canon says 0.1666666716337204 []`. The 1e300 inputs expect `E3202` and get a number.
- F13 `[reading]` Conformance candidates for Float32 are already rounded to binary32 (`conform/candidates.go:116-150`).
- F14 `[reading]` CONFORMANCE §2.1 and `E9006` already list Float32 (`ERRORS.md:1475-1476`). ADR-0025 §1's note that the message omits it is stale.


### 8.2 The new semantics (one design)

**R1 Width.**
- A float type has a width: `Float` is binary64, `Float32` is binary32.
- The width is part of every expression's static type in `check.Info.Types` (`types.Float32Type` vs `types.FloatType`).
- Static identity ignores it (TYPES §6.1 unchanged).
- *Rejected:* making `Float32` a distinct identity. It would change `types.Identical` (33 call sites, including VIEWMODEL G20 widget matching and edit's dependent branches), and every site would then have to re-merge the widths.

**R2 Operators (TYPES §7.1).**
- `+ - * /` with `Float32, Float32` gives `Float32`: the exact result rounded once to nearest-even binary32, at each operation, never fused, never held wider.
- With `Float32, Float` (either order) it gives `Float`: the Float32 is widened exactly, the operation is binary64.
- Unary `-` keeps the width.
- `%` on any float, `Duration * Float32`, and arithmetic mixing an `Int` variable with a float are `E3007`.
- *Rejected:* implicit Int→Float32. It would hide a rounding for |i| > 2^24; the existing rule refuses Int→Float too.

**R3 Literal context (exact definition).**
- Scope: a float literal, an integer literal, a negated or parenthesized one, or a context-dependent arithmetic of literals (TYPES §5.1).
- It is a `Float32` literal exactly when it is checked against `Float32` (aliases, refinements and one `?` removed). That happens:
  - (a) at any TYPES §5.1 position whose expected type is Float32: `let`/`var` annotation, assignment, field and default, argument and parameter default, `return`, element/key/value of a declared list or map, `if`/`match` branch, `??` operands, and the `in` element;
  - (b) as the context-dependent operand of an operator or comparison whose other operand is Float32. So `f32 == 0.1` is a binary32 comparison, and `f32 < 1.0 / 3.0` divides two Float32 literals in binary32;
  - (c) as a branch joined with Float32 branches;
  - (d) as an argument of a built-in whose type parameter is bound to Float32 by its other non-literal arguments or by the receiver (`min(f32, 0.5)`, `xs.contains(0.1)`);
  - (e) as the argument of `Float32(…)`;
  - (f) as a bound of a Float32 refinement (R10).
- Nesting follows TYPES §5.1's context-dependence. In `f32 * (1.0 / 3.0)` the inner division is binary32, then the product is binary32.
- Value: the exact decimal rounded once to binary32, ties to even. Go `strconv.ParseFloat(s, 32)` does this `[probe]`:
  - `1.00000005960464477550` gives `0x3f800001`;
  - `3.4028235677973366e38` gives FLT_MAX, not +Inf (through binary64 it overflows);
  - `7e-46` gives 0 with no error;
  - `1e39` gives +Inf with `ErrRange`.
- Overflow is a static `E3202`. The prototype without this check hit an internal compiler error in `eval.evalFloat`.
- With no context the literal is a `Float`: `let x = 0.1` and `const K = 0.1` are Floats, and `f32 * K` is a `Float`.
- *Rejected:* a rounding `Conv` on a literal; it double-rounds.

**R4 Int operands.** An `Int` expression where a Float32 is expected is `E3311` variant `float32`: `{expr} is an Int; write Float32({expr})`. An integer literal adopts the context (rounded once, exact up to 2^24).

**R5 Conversions.**
- Implicit, wherever a float is expected (storage point or not): a Float becomes a Float32 by nearest-even rounding (TYP-11, `E3202` on overflow); a Float32 becomes a Float exactly.
- Explicit, in STDLIB §2.1:
  - `Float32(i: Int)`: nearest-even, a single rounding (Go `float32(int64)` directly; never `float32(float64(i))`, which double-rounds for |i| > 2^53).
  - `Float32(f: Float)`: nearest-even; `E4104` if it rounds to an infinity.
  - `Float32(x: Float32)` is `x`.
  - `Float(x: Float32)`: exact.
- *Rejected for non-storage positions:* an error such as "Float where Float32 is expected". It would need storage-point awareness in the checker. The uniform rule matches how `IntLitToFloat` and `EntryToRef` already convert at any `accept`.

**R6 Builtins.**
- `abs`, `min`, `max`, `clamp`: Float32 when all non-literal arguments are Float32. The result is exact. `-0.0` orders before `+0.0`, as for Float.
- `Num`/`NumD` binding is the join of the non-literal arguments, synthesized first, then each argument is checked against it. The join is `Float32 ⊔ Float = Float`.
- `sum()` of `[Float32]` adds left to right in binary32; `E4104` on overflow.
- `floor`, `ceil`, `round`, `Int(f)`: a Float32 argument is widened (exact); the result is unchanged.
- `sqrt`: the result has the argument's width; the binary32 square root is the binary64 one rounded once. This is the evaluator semantics; whether translated code admits `sqrt` is P4's call.
- `pow`: no Float32 form. A Float32 argument widens and the result is Float.
  - *Rejected:* binary32 `powf`, since libm differs per target.
  - If P4 adds an Int-exponent `pow`, a Float32 row would use the same multiplication order in binary32. Not needed for L-0148: `floor(upgrade^1.2)` stays a build-time lookup.

**R7 Comparisons.**
- Float32 with Float32 compares binary32 values.
- A mixed pair compares after exact widening (`value.Float.V` already holds it).
- A literal adopts the Float32 side.

**R8 Errors.**
- A binary32 result that is NaN or rounds to ±∞ is `E4104` at the expression. That covers overflow, `0/0` and a zero divisor (`x / 0.0`, `x / -0.0`).
- Implicit rounding overflow is `E3202`, soft as at storage today.
- `Float32(f)` overflow is `E4104`, hard. This follows the existing pattern: conversion functions are hard `E41xx` (`Int(f)` is `E4103`), implicit conversions are soft `E32xx`.
- Underflow gives the IEEE subnormal or signed zero and is not an error.

**R9 `-0.0`.**
- A binary32 `-0.0` literal is negative zero.
- IEEE signs apply in arithmetic: `-0.0 * 2.0` is `-0.0`, `0.0 - 0.0` is `+0.0`.
- `-0.0 == 0.0`.
- Text and JSON print `0` (STDLIB §9.2).
- Conformance compares bits.
- In each target: Go `float32(math.Copysign(0, -1))` (DECISIONS 181), C++ `-0.0f`, TS `-0`.

**R10 Bounds (Option R).**
- A Float32 refinement's bounds are Float32 constants: literal bounds adopt the width, and a `Float` constant is rounded.
- *Rejected:* Option K (keep binary64 bounds). It keeps 412's surprising `E3204` "0.05 is outside 0.0..=0.05", and it would be the one exception to R3.

**R11 Joins (TYPES §6.4).**
- `Float32` with `Float` joins to `Float`.
- A literal joined with `Float32` gives `Float32`.
- Composites follow: `[Float32] ⊔ [Float] = [Float]`.

**R12 Text.**
- The tag equals the static width everywhere: operations tag their width, and each `Conv` retags.
- So STDLIB §9.1 "Float32 (static type) prints the shortest binary32 digits" finally holds: `"{-f32}"` prints `-0.1` (F7).


### 8.3 Impact on existing programs

**Prototype (scratch only).**
- V1 is check plus eval:
  - Float32×Float32 typed Float32;
  - literal context through `exprType`, a `FloatLit` operand case and `FloatLit` typing;
  - `ParseFloat(…, 32)`;
  - IntLit→Float32;
  - `Arith32` (binary64 then a single rounding, `E4104`);
  - `Neg` keeps the width.
- V2 adds the retag of a Float32 value stored as a Float.
- V3 adds Option R: Float32 bounds folded at binary32, and bound text in binary32 digits.
- Sovereign project: copies of `/var/tmp/canon-040-measure/proj`, built exactly as `build.sh` does (main build plus 5 `--only-root`), each with a binary stamped 0.3.0.

**Results `[probe]`.**

| build | errors / warnings | output files changed vs released 0.3.0 |
|---|---|---|
| V1 | 0 / 0 in 146 packages, all 6 runs | **0** |
| V2 | 0 / 0 | **0** |
| V3 | 0 / 0 | **3**, all C++, all Option R |

- V3's changed files:
  - `Source/Engine/Resource/Generated/engine/gfx.gen.h`: `kSsaoRadiusMin` 0.1 → 0.10000000149011612; `kSsaoBlurDepthToleranceMin` 0.001 → 0.0010000000474974513.
  - `items/mountvfx/mountvfx.gen.h`: `kVeinTilingMin` 0.01 → 0.009999999776482582; 2× `kScaleMin` 0.1 → 0.10000000149011612; `kSmoothSecMin` 0.05 → 0.05000000074505806.
  - `mountvfx.gen.cpp`: the same 4 bounds in decoder comparisons. Messages are unchanged (`expected a value in 0.01..=64`).
- Per package: `engine.gfx` 2 constants; `items.mountvfx` 4 constants and 4 decoder checks; every other package 0.
- `canon test balance.exptable character.flightboost engine.gfx events items.mountvfx world.lighting`: 0.3.0 gives **66 passed, 0 failed**; V3 gives **66 passed, 0 failed**. Outputs are byte-identical with timings stripped.

**Scan of Sovereign** (`f32scan` over the checker's types, all 146 packages; `scan-v0.tsv`):
- 222 `Float32` mentions in 13 of 8,637 `.canon` files.
- `arith32`: 2. Both are in check `boxOnMap`, `engine/gfx/gfx.canon:824-825` (`kinds[Rain].radius + occlRefreshMove < occlSpan * 0.5`); the result is a Bool and unchanged.
- `arith32lit`: 22. Of these, 19 are in tests (`abs(f32() - 0.166) < 0.000001`, which passes either way), plus `occlSpan * 0.5`.
- `cmp32`: 15. `cmp32lit`: 32; every literal is exact in binary32 (0.0, 0.25, 0.5, 0.75, 1.0, 1.5, 2.5, integers).
- `interp32`: 22. These are field reads, so their text is unchanged.
- `call32`: 3, all in tests (`filter`, `map`).
- **Mixed Float32/Float expressions: 0. Negations of Float32: 0.**
- Float32 refinement bounds: 196; **15 are not exact in binary32** (0.001 ×3, 0.01 ×1, 0.05 ×5, 0.1 ×6).
- `examples/` has no Float32 at all. About 27 `internal/**` txtar files mention it.

**Legacy C++ (L-0148) `[probe]`.**
- The rarity line `nMin = (int)(nMin * nWeaponRarity->m_fAttackRate);` (`Source/Client/UI/Core/Base/WndManager.cpp:4733`; also the Azure variant at :4757) is int × float, so the int converts to float and the product is a binary32 multiply.
- g++ 15.2 `-O2` x86-64: `FLT_EVAL_METHOD=0`; `legacy()` compiles to `cvtsi2ssl; mulss; cvttss2sil`.
- Source builds Release|x64 only (`Source/CMakePresets.json`, `FlyFF.sln`), and no `/fp:fast` was found.
- Per-op float versus binary64 differ on 1,855,309 of 33,000,000 inputs (n ≤ 3·10^6, 11 rates), and on 13,263 for n ≤ 100,000.
- First case: n = 20, rate 1.05f = 1.0499999523162842. Binary64 gives 20.999999046 → 20; binary32 gives 21.0 → **21**.
- So per-op binary32 is what matches.


### 8.4 Target lowering

**Go.**
- The Go spec (go1.25, `$GOROOT/doc/go_spec.html`):
  - "Arithmetic operators … yield a result of the same type as the first operand."
  - "the value of a variable x of type float32 may be stored using additional precision … float32(x) represents the result of rounding x's value to 32-bit precision. Similarly, x + 0.1 may use more than 32 bits of precision, but float32(x + 0.1) does not."
  - "An implementation may combine multiple floating-point operations into a single fused operation, possibly across statements … An explicit floating-point type conversion rounds to the precision of the target type, preventing fusion."
  - "In all non-constant conversions involving floating-point … if the result type cannot represent the value the conversion succeeds but the result value is implementation-dependent."
  - "whether a run-time panic occurs [on float division by zero] is implementation-specific."
- So by the letter of the spec, `float32` operations are not rounded per op. Every helper must narrow with an explicit `float32()`, check the result before narrowing, and guard a zero divisor.
- Helpers (in `rt.go.txt`, verbatim; F32-GO):
  ```go
  func Float32Of(x float64) float32 {
  	if !(math.Abs(x) < 3.4028235677973366e+38) {
  		Fail("E4104", "float result is not finite")
  	}
  	return float32(x)
  }
  func AddF32(a, b float32) float32 { return Float32Of(float64(a) + float64(b)) }
  func SubF32(a, b float32) float32 { return Float32Of(float64(a) - float64(b)) }
  func MulF32(a, b float32) float32 { return Float32Of(float64(float64(a) * float64(b))) }
  func DivF32(a, b float32) float32 {
  	if b == 0 {
  		Fail("E4104", "float result is not finite")
  	}
  	return Float32Of(float64(a) / float64(b))
  }
  func CheckF32Arg(v float32) float32 {
  	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
  		Fail("E4104", "float result is not finite")
  	}
  	return v
  }
  ```
- Literals: typed `float32` constants (exact by Go's representability rule, IEEE round-to-even).

**C++.**
- The type is `float`.
- Helpers in `canon_runtime.h` (verbatim; CPP-RT-FORMULAS, byte for byte with CODEGEN §7.4). `Float32Of` checks before
  `static_cast<float>`, since an out-of-range conversion is UB ([conv.double]); `DivF32` guards `b == 0.0f` (division by
  zero is UB, [expr.mul]/4); `MulF32` stores its product in a `volatile` local (§3.2: GCC can narrow
  `(float)((double)a*(double)b)` to a float multiply and fuse it once range analysis deletes the check):
  ```cpp
  inline float Float32Of(double x) {
      if (!(std::fabs(x) < 3.4028235677973366e+38)) {
          OnEvalError("E4104", "float result is not finite");
          return 0.0f;
      }
      return static_cast<float>(x);
  }
  inline float AddF32(float a, float b) { return Float32Of(static_cast<double>(a) + static_cast<double>(b)); }
  inline float SubF32(float a, float b) { return Float32Of(static_cast<double>(a) - static_cast<double>(b)); }
  /// The product is stored before any other use, so no compiler or flag can fuse it into a sum (CONFORMANCE.md §5).
  inline float MulF32(float a, float b) {
      volatile double product = static_cast<double>(a) * static_cast<double>(b);
      return Float32Of(product);
  }
  inline float DivF32(float a, float b) {
      if (b == 0.0f) {
          OnEvalError("E4104", "float result is not finite");
          return 0.0f;
      }
      return Float32Of(static_cast<double>(a) / static_cast<double>(b));
  }
  inline float CheckF32Arg(float v) {
      if (!std::isfinite(v)) {
          OnEvalError("E4104", "float result is not finite");
          return 0.0f;
      }
      return v;
  }
  ```
- Computing in double and casting is exact under FLT_EVAL_METHOD 0/1/2, provided casts round, which C++ requires (excess precision is allowed except at casts and assignments). §3's contract holds: the `F32` helpers round through `Float32Of`, the contraction flags are free (D-FPCONTRACT), and `MulF32` stores its product in a `volatile` local.
- Literal: the shortest binary32 digits plus `f` (`literal.go:57-66` already does this). Results compare with `memcmp` on `float`.

**TypeScript.**
- New helper, verbatim (F32-TS; `canonFround` reserved in `tsHelpers` in the same commit):
  ```ts
  function canonFround(x: number): number {
    const f = Math.fround(x);
    if (!Number.isFinite(f)) canonFail("E4104", "float result is not finite");
    return f;
  }
  ```
  Operations lower to `canonFround(a * b)`.
- ECMA-262 (2027 draft), verbatim:
  - `Math.fround` step 4: "Let n32 be the result of converting n to IEEE 754-2019 binary32 format using roundTiesToEven mode", then steps 5-6 widen to binary64.
  - `Math.sqrt` step 4: "Return 𝔽(the square root of ℝ(n))". It is not marked implementation-approximated, unlike `Math.cbrt`.
  - The Number type: ties go to "the one with an even significand … corresponds exactly to … roundTiesToEven".
- JavaScript never fuses.
- Float32 literals are written with the **binary64** shortest digits of the binary32 value, an exact double. So no double rounding, and no `fround` is needed.

**Exactness.**
- binary64 then a single rounding equals binary32 for `+ - * /` and √, because 53 ≥ 2·24+2 (S. Figueroa, "When is double rounding innocuous?", ACM SIGNUM Newsletter 30(3), 1995).
- `[probe]` C++ native SSE binary32 versus double-then-round: **0 differences**. That is exhaustive for `sqrt` (all 2^32 inputs) and covers 5·10^7 random pairs per operator, including subnormals, infinities and near-equal magnitudes (`-ffp-contract=off`, 22 s).

**Conversions and widening.**
- `Float(f32)` and a Float32 operand of a mixed operation become `float64(x)` / `static_cast<double>(x)` / nothing in TS.
- A Float meeting a Float32 parameter or result becomes `ToFloat32` (`E3202`).

**Pure functions.**
- Float32 parameters, reads and results become `float32` / `float` / `number`. Entry checks are `CheckF32Arg` then the range check; on exit there is nothing to round when the value is already Float32.
- Record methods: no public change; they already take and return `float32` / `float`, and the `toPure`/`fromPure` conversions disappear.
- **Package-level translated fns (public and pure): an API change** from `float64` / `double` to `float32` / `float`. In C++, passing a double narrows implicitly (`-Wfloat-conversion`); in Go it is a compile error. TS is unchanged. Sovereign has 0 sites: no translated fn uses floats (`[probe]` grep of every generated conformance file).


### 8.5 Where `Float32`-ness lives

- **Static, on every expression:** `check.Info.Types` holds `Float32Type` for binary32 expressions and literals. This is the authority.
- **Conversions at uses:** `check.Info.Conv` gets `FloatWiden` and `FloatRound`. They compose with `ConvElements`, `ConvPresent` and `ConvWrap`, so `[Float32]` widens to `[Float]` element by element.
- **The evaluator** decides an operation's width from the static type of the operation node (`binop` already receives `r.typeOf(e)`), never from the operand tags.
- **The value tag** (`value.Float.T`) mirrors the static width. It is kept exact by the operations and the two `Conv`s, so text and wire are right.
- **The IR** carries widths on nodes (`TypeRef.Bits`) and gains explicit `Convert` nodes, so the generators never infer a width.
- **`value` package:** no shape change; the invariant is documented.


### 8.6 Templates

- STDLIB §9.1 already says a `Float32` prints with "the shortest digits that round-trip as binary32". With exact tags, the evaluator obeys it for every expression (F7: `"{-r.a}"` and `"{r.a + r.b}"`).
- For translated templates, P6 must give Float32 the binary32 shortest digits in the §9.2 layout:
  - Go: `strconv.FormatFloat(float64(x), 'e', -1, 32)`, as `types.FloatText(x, 32)` already does.
  - C++: `std::to_chars(float)` shortest (`[reading]`, C++17 [charconv.to.chars]).
  - TS: has no binary32 formatter. `String(x)` prints `0.10000000149011612` for 0.1f, so TS needs a helper: the shortest p ≤ 9 with `Math.fround(Number(x.toPrecision(p))) === x`, checking both neighbours at powers of two.
- Until P6 delivers this, Float32 in a translated template stays `E9005`.


§10 delivers the binary32 shortest digits for translated templates in all three targets, so a `Float32` in a translated
template is admitted with §10's helpers, and `E9005` no longer applies to it.

**Typed `Float32` locals.** §4 admits typed `let` and `var`; a `Float32`-typed local in a translated body is a rounding
`Convert` with `E3202` on overflow, as every other `Float32`-expecting position is (R5).

### Spec text (S1 applies it verbatim; CODEGEN §7.4's and §8.2's listings land with the runtime units, §9.5)

**TYPES.md**
- §2 table, row `Float` (l.82), last column: `the width is part of the static type: Float32 arithmetic is binary32 and a float converts to the width a position expects (§6.2, §7.3); static identity ignores it (§6.1)`
- §5.1 (l.384): `| refinement bound | the refined base type (Int, Float, Float32, Duration) |`
- §5.1 (l.395-397):
  - Replace with: "an arithmetic expression whose expected type is `Int`, `Float`, `Float32` or a list type (aliases, refinements, integer sizes and one `?` removed) checks both against that type, so `f32 < 1.0 / 3.0` divides two `Float32` literals in binary32 (§7.3);"
  - Add: "`f32 == 0.1` reads `0.1` as a `Float32` literal (§5.3)."
- §5.3: replace the integer-literal bullet (l.456-458) with two bullets:
  > - A **float literal** (a literal token, with an optional leading `-`, parenthesised or not) takes the float type its context expects. Checked against `Float32` (aliases, refinements and one `?` removed) it is a `Float32` literal: its value is the literal's exact decimal value rounded once to the nearest binary32 value, ties to even, never through binary64 (`1.00000005960464477550` is `1.0000001`); one that rounds to an infinity is `E3202` (static). Anywhere else it is a `Float`, rounded once to binary64. A literal is checked against `Float32` at every position of §5.1 whose expected type is `Float32`, as the operand of an operator or comparison whose other operand is a `Float32` (§5.1), as a branch joined with `Float32` branches (§6.4), as an argument of a built-in whose type parameter its other arguments bind to `Float32` (STDLIB.md §1.1), as the argument of `Float32(…)`, and as a bound of a `Float32` refinement (§7.4). With no expected type it is a `Float`: `let x = 0.1` and `const K = 0.1` are `Float`s, and `f32 * K` is a `Float` (`K` is no literal: write `Float32(K)`).
  > - An **integer literal** is accepted where a `Float` or a `Float32` is expected, and becomes that float value, rounded once to its width (TYP-10). Any other `Int` expression where a float is expected is `E3311` (write `Float(n)` or `Float32(n)`).
- §6.2: row 1 becomes:
  > `| S same as E (§6.1) | a float takes E's width: a Float where a Float32 is expected is rounded to the nearest binary32 value, ties to even (TYP-11); a Float32 where a Float is expected is widened exactly. Refinements of E are checked | E3202 if the rounding overflows; E32xx (§7.4) |`

  Row `integer literal ≤ Float` becomes:
  > `| integer literal ≤ Float or Float32; float literal ≤ Float32 | the literal's value at that width, rounded once (§5.3) | static E3202 if a Float32 literal overflows |`

  After "Anything else is E3002 …", add:
  > "A float converts to the width of every position that expects one, storage point or not (a branch, a `??` operand, an `in` element, a built-in's bound parameter); operators never convert one operand to the other's width: their table (§7.1) widens a mixed pair to `Float`."
- §6.4: add rows `| Float32 and Float | Float |` and `| integer or float literal and Float32 | Float32 (the literal takes it, §5.3) |`.
- §7.1:
  - First paragraph: "`Num` is `Int`, `Float` or `Float32`. … A literal stands for an operand of the other operand's float type (§5.3)."
  - Add rows `| + - * / | Float32, Float32 | Float32, computed in binary32 (§7.3) |` and `| + - * / | Float32, Float or Float, Float32 | Float, the Float32 widened exactly |`.
  - Unary row: `Int, Float, Float32, Duration`.
  - Not-defined sentence: "`%` on `Float`, `Float32` or `Duration`; `Duration * Float` or `Float32`; … arithmetic mixing `Int` and `Float` or `Float32` variables; …"
- §7.3 Floats, replacing the whole section:
  > `Float` is IEEE 754 binary64 and `Float32` is IEEE 754 binary32. A float's width is part of its static type (§2): static identity ignores it (§6.1), arithmetic and conversions do not.
  > - An operation whose float operands are all `Float32` (`+ - * /`, unary `-`, and `abs`, `min`, `max`, `clamp`, `sqrt` and `sum` of STDLIB.md) is computed in binary32: its result is the exact result rounded once to the nearest binary32 value, ties to even, at each operation, never fused with another operation and never held in a wider format.
  > - An operation with a `Float32` and a `Float` operand widens the `Float32` exactly and is computed in binary64 (§7.1). An `Int` and a float never mix (`E3007`; write `Float32(n)` or `Float(n)`).
  > - A position that expects a `Float32` rounds a `Float` to the nearest binary32 value (TYP-11; `E3202` if that overflows), and one that expects a `Float` widens a `Float32` exactly (§6.2). A literal takes its context's width (§5.3). `Float32(x)` rounds and `Float(x)` widens explicitly (STDLIB.md §2.1).
  > - NaN and infinities are never values. Storing one, or rounding a `Float` to a `Float32` at a position that expects one when it overflows, is `E3202`; an operation that produces one at its width (a binary32 overflow, a zero divisor, `Float32(x)` of a `Float` beyond binary32) is `E4104` (EVALUATION.md §6.2). A binary32 result below the smallest normal value is the nearest subnormal or signed zero, as IEEE 754 defines.
- §7.4 (l.794):
  > "Bounds are constant expressions (§15) of the base type (`E3015`); an integer literal is accepted as a `Float` or `Float32` bound. The bounds of a `Float32` refinement are `Float32` constants: a literal bound is a `Float32` literal (§5.3) and a `Float` constant is rounded to binary32, so `Float32(..=0.1)` admits the stored `0.1` and `Float32(..0.7)` excludes it. A range with `lo > hi` …"
- §7.5:
  - Equality row: `| Float, Float32 | IEEE == (-0.0 == 0.0); a Float32 against a Float after widening it exactly |`.
  - Orderable: "both floats, of either width (a `Float32` against a `Float` after widening it exactly; a literal takes the other operand's width, §5.3)".
- Diagnostics table:
  - `E3202`: "NaN or infinity stored, or a `Float` rounded to `Float32` that overflows (evaluation); a `Float32` literal that overflows (static)".
  - `E3008`: "… (arithmetic: without an `Int`, `Float`, `Float32` or list expected type) …".
- §12.2, the binding bullet: after "Refs bind as refs: `reachable(from: initialStatus, next: .next)` binds `T = ref Status`." append:
  > A `Num`, `NumD` or `Flt` type parameter is bound to the join (§6.4) of the types of its arguments that are not literals, or, when every argument is a literal, of the literals' types (an integer literal is `Int`, `Float` for `Flt`), and every argument is then checked against it (STDLIB.md §1.1).

**STDLIB.md**
- §1.1, after the constraints table: "A `Num`, `NumD` or `Flt` type parameter is bound to the join (TYPES.md §6.4) of the types of its arguments that are not literals, or, when every argument is a literal, of the literals' types (an integer literal is `Int`, `Float` for `Flt`), and every argument is then checked against it: `min(f32, f64)` is a `Float`; `min(f32, 0.5)` and `clamp(f32, 0.0, 1.0)` are `Float32`s; `min(1, 2)` is an `Int` and `sqrt(2)` a `Float`."
  - Add constraint `Flt`: "`Float` (any width)", for `sqrt`.
- §2.1, rows:
  - `Float(x: Float) -> Float | x; a Float32 x is widened exactly`;
  - `Float32(x: Int) -> Float32 | nearest binary32, ties to even (exact when |x| ≤ 2^24) | | 0`;
  - `Float32(x: Float) -> Float32 | nearest binary32, ties to even | E4104 if it rounds to an infinity | 0` (a Float32 x is x);
  - note: "In `Float32(e)`, a float literal `e` is a `Float32` literal (TYPES.md §5.3). A `Float32` argument of a `Float` parameter (`Int`, `floor`, `ceil`, `round`, `pow`) is widened exactly."
- §2.2:
  - First paragraph: §7.2's text (one text for §7 and §8).
  - Row `sqrt`: §7.1's row (one text for §7 and §8).
  - Note: "`pow` has no `Float32` form: a `Float32` argument is widened and the result is a `Float`."
- §4.3 `sum`: Result "sum, left to right (a `Float32` list adds in binary32, TYPES.md §7.3)"; Errors "`E4101` (Int, Duration), `E4104` (Float, Float32)".

**EVALUATION.md**
- §4.3 step 1: "(…, `Float32` rounding and `Float` widening)".
- §6.2, replacing it:
  > - `Float` operations follow IEEE 754 binary64 and `Float32` operations IEEE 754 binary32, rounding to nearest, ties to even, once per operation (TYPES.md §7.3). `-0.0 == 0.0`.
  > - Any operation whose result is NaN or ±infinity at its width (`x / 0.0`, `0.0 / 0.0`, overflow of `*`, a binary32 result that rounds beyond ±3.4028234663852886e38, `sqrt(-1.0)`, `pow` overflow, `Float32(x)` of a `Float` beyond binary32) is `E4104` at that expression.
  > - `Float(i)` is exact when `|i| ≤ 2^53`, else rounded to nearest-even; `Float32(i)` is exact when `|i| ≤ 2^24`, else rounded to nearest-even, once (never through binary64).
  > - `Int(f)` truncates toward zero; a result outside the `Int` range is `E4103`. `floor`, `ceil` and `round` likewise (STDLIB.md).
  > - A `Float` converted to a `Float32` (stored into one, or at any position that expects one, TYPES.md §6.2) is rounded to nearest-even binary32; a result that overflows binary32 is `E3202`.
  > - `pow(x, y)` with an `Int` `y` follows STDLIB.md §2.2's steps.

**CONFORMANCE.md**
- §2.2:
  - Arithmetic: "… on integers, `Float`, `Float32` and `Duration` … (…; two `Float32`s compute in binary32, a mixed pair in `Float`, TYPES.md §7.3); …"
  - Functions: "`Float(x)`, `Float32(x)`, `Int(f)`, …"
- §2.3:
  - "`Float` is `float64` / `double` / `number` and `Float32` is `float32` / `float` / `number` (a binary32 value)".
  - Entry: §5's text of step 1 holds "a `Float` or `Float32` parameter or list element must be finite (`E4104`)".
  - Exit: "a `Float` value returned as a `Float32` result is rounded to nearest-even binary32, and one that overflows is `E3202`; a `Float32` value is returned as it is".
  - New paragraph: "**Width conversions.** A float passed, returned or bound where the other width is expected converts as TYPES.md §6.2 says, at that point, in evaluation order: a `Float` argument of a `Float32` parameter of a called translated or lookup function is rounded (`ToFloat32`, `E3202`) before the call, as the evaluator's storage point does; a `Float32` widens explicitly (`float64(x)`, `static_cast<double>(x)`, nothing in TypeScript)."
- §3, new rows (they land with F32-GO, which adds `rt.AddF32`…, `rt.Float32Of` and `rt.CheckF32Arg`, §22.2):
  - `a ± * / b (two Float32) | the binary32 operation: computed in binary64 from the operands and rounded once (§5) | E4104 if NaN or it rounds to an infinity, a zero divisor included | rt.AddF32 SubF32 MulF32 DivF32 | canon::AddF32 … | canonFround(a + b) …`
  - `| -a, abs, min, max, clamp, sqrt (Float32) | exact; sqrt: the binary64 square root rounded once to binary32 | E4108 (clamp), E4104 (sqrt of a negative) | the Float helpers on widened operands, narrowed with float32(…) | the Float helpers, static_cast<float>(…) | as for Float; sqrt: Math.fround(canonSqrt(x)) |`
  - `Float32(i) | nearest binary32 | none | float32(i) | static_cast<float>(i) | Math.fround(i)`
  - `Float32(f) | nearest binary32 | E4104 if it rounds to an infinity | rt.Float32Of | canon::Float32Of | canonFround`
  - `Float(x) of a Float32, a Float32 operand of a mixed operation | exact | none | float64(x) | static_cast<double>(x) | x`
  - `a Float where a Float32 is expected (argument, result) | nearest-even binary32 | E3202 | rt.ToFloat32 | canon::ToFloat32 | canonF32`
  - `Float32 argument | | E4104 if not finite | rt.CheckF32Arg | canon::CheckF32Arg | canonF`
- §5, replacing the Float32 bullet:
  > - A `Float32` operation is one binary32 operation (TYPES.md §7.3). Every helper computes it in binary64 from the exact operands and rounds once to binary32; for `+ - * /` and the square root this equals the binary32 operation, since 53 ≥ 2·24 + 2 (S. Figueroa, "When is double rounding innocuous?", 1995). The narrowing is an explicit conversion made after the result is checked (`float32(x)`, `static_cast<float>(x)`, `Math.fround(x)`): Go may hold a `float32` result in a wider format and may fuse operations unless an explicit conversion rounds, and leaves an overflowing non-constant conversion implementation-dependent (Go specification, *Conversions*, *Floating-point operators*); C++ leaves an out-of-range conversion and a zero divisor undefined. `Float32` values are `float32` / `float` / `number` in every signature; a literal is the shortest binary32 digits with `f` in C++, a typed `float32` constant in Go, and the shortest binary64 digits of its binary32 value in TypeScript (an exact `number`). Results compare as binary32 bit patterns (Go `math.Float32bits`, C++ `std::memcmp` of the two `float`s, TS `Object.is`). A vector writes a `Float32` input or expected value the same way: the shortest decimal that rounds to it as binary32 in Go and C++ (C++ with `f`), the shortest that rounds to it as binary64 in TypeScript.
  > - Binary32 subnormals are values: a consumer must not run translated code with flush-to-zero or denormals-are-zero modes.

**CODEGEN.md**
- §5.10, after l.1704: "Its `Float32` parameters and result are `float32` / `float` / `number` (CONFORMANCE.md §2.3)."
- §5.15: "a `Float32` as the binary32 value stored, compared in binary64 with its bound, itself a binary32 value (TYPES.md §7.4)".
  - After the table: "A `Float32` bound is the binary32 value of its constant (TYPES.md §7.4), written with the shortest binary64 digits that read back exactly (`0.05000000074505806`); `<R>` and the doc comments write it with the shortest binary32 digits (`0..=0.05`)."
- §6.3 (rt areas), §7.4 (verbatim listing) and §8.2: add the helpers of §8.4 (`Float32Of`, `AddF32`, `SubF32`, `MulF32`, `DivF32`, `CheckF32Arg`, `canonFround`); §7.4 with CPP-RT-FORMULAS, §8.2 with F32-TS, §6.3 with F32-GO.

**SPEC.md**
- §5.1 (l.536-537):
  > "- **`Float32` in expressions.** An operation on two `Float32` values rounds its result to binary32, per operation, as C++ `float` does; mixing `Float32` with `Float` gives `Float`; a literal takes the `Float32` of its context; `Float32(x)` rounds and `Float(x)` widens (TYPES.md §7.3). A value stored into a `Float32` is rounded to nearest; the only check is finiteness. Emitted JSON uses the shortest decimal that round-trips as a 32-bit float."
- §9.4, the arithmetic bullet (l.1189-1190): §9.2's text (one text for §8 and §9).

**IMPLEMENTATION-PLAN.md** (held back to F32-CHECK's commit: `TestKindNamesFollowThePlan`, `internal/check/info_test.go:50`,
compares `ConvKind`'s names with this sketch, in order)
- §4.7, the `ConvKind` comment's last line, `// Present (S? to T?: Inner applied to a present value)`, becomes two lines:
  ```
                       // Present (S? to T?: Inner applied to a present value),
                       // FloatWiden (Float32 to Float, exact), FloatRound (Float to Float32, nearest-even binary32; E3202 on overflow)
  ```
  F32-CHECK declares `ConvFloatWiden` then `ConvFloatRound`, after `ConvPresent`, in that order.

### DECISIONS text

> D-F32ARITH. **`Float32` is binary32 in expressions** (TYPES.md §2, §5.1, §5.3, §6.2, §6.4, §7.1, §7.3, §7.5; STDLIB.md §1.1, §2.1, §2.2, §4.3; EVALUATION.md §4.3, §6.2; CONFORMANCE.md §2.2, §2.3, §3, §5; CODEGEN.md §5.10, §6.3, §7.4, §8.2; SPEC §5.1, §9.4; IMPLEMENTATION-PLAN §4.2, §4.5, §4.7 under §4's review rule; ADR-0025 item 5; amends TYP-11's "Float32 is Float in expressions").
>
> A float's width is part of its static type; static identity still ignores it, so assignability, equality, widgets and dependent branches are unchanged.
>
> An operation whose float operands are all `Float32` (`+ - * /`, unary `-`, `abs`, `min`, `max`, `clamp`, `sqrt`, `sum`) is one binary32 operation, rounded to nearest-even per operation; a `Float32` with a `Float` widens exactly and computes in `Float`; an `Int` variable with a float stays `E3007`.
>
> Every position that expects a float converts to its width (`check.ConvFloatRound`, `E3202` on overflow; `check.ConvFloatWiden`); operators never convert.
>
> A float or integer literal checked against `Float32` (its position's expected type, the other operand, the other branches of a join, a built-in's bound type parameter, `Float32(…)`, a `Float32` bound) is a `Float32` literal, its decimal value rounded once to binary32, a static `E3202` when that overflows.
>
> `Float32(x)` rounds (`E4104` when a `Float` rounds to an infinity); `Float(x)` widens. `Num`, `NumD` and `Flt` type parameters bind to the join of their non-literal arguments, or of the literals' types when every argument is a literal (`min(1, 2)` is an `Int`, `sqrt(2)` a `Float`). A binary32 NaN, overflow or zero divisor is `E4104`.
>
> Translations type `Float32` as `float32` / `float` / `number` everywhere, package-level translated fns included (Go and C++ signatures change from `float64` / `double`); each binary32 operation is computed in binary64 and narrowed once by an explicit conversion after its check; a `Float` argument of a `Float32` parameter is rounded before the call.
>
> Reason: legacy C++ formulas compute in `float` per operation. L-0148's `(int)(nMin * fAttackRate)` gives 21 for nMin = 20, rate 1.05f, where binary64 gives 20; 13,263 of 1,100,000 inputs differ.

> D-F32BOUND. **The bounds of a `Float32` refinement are `Float32` constants** (TYPES.md §5.1, §7.4; CODEGEN.md §5.15; amends 399, 400, 412).
>
> The evaluator, the static literal check, decoders, bound constants and translated range checks compare a stored binary32 value with a binary32 bound. Constants keep their types and hold the bound's binary32 value, written with exact binary64 digits; refinement texts use binary32 digits, so they do not change.
>
> Reason: `Float32(0.0..=0.05) = 0.05` was `E3204` "0.05 is outside 0.0..=0.05". Sovereign: 15 of 196 bounds round; 6 constants and 4 decoder comparisons move in 3 C++ files; no data, no text.

> D-F32FIX. **Three latent 0.3.0 `Float32` defects, fixed by D-F32ARITH** (EVALUATION.md §4.3; WIRE.md §7.2; CONFORMANCE.md §2.3).
>
> (1) A `Float32` stored or joined at a `Float` kept its binary32 tag. `copy: Float = r.a` emitted `0.1`, which a `double` reader reads as 0.1, not 0.10000000149011612.
>
> (2) A translated call passing a `Float` to a `Float32` parameter skipped the rounding, so the generated conformance test failed (`caller(y=1) = 0.16666666666666666, canon says 0.1666666716337204`).
>
> (3) Float32 literals were rounded through binary64: `1.00000005960464477550` became `1`, and `3.4028235677973366e38` overflowed where Go reads FLT_MAX.
>
> Sovereign meets none of them (0 output bytes change).


### Diagnostics (no new code numbers; S2 applies the rows)

- **E3311** — meaning becomes "an `Int` expression where a float is expected". Two variants:
  - `float`, args `expr:Expr`: ``{expr} is an Int; write Float({expr})`` (today's text);
  - `float32`, args `expr:Expr`: ``{expr} is an Int; write Float32({expr})``.
  - The constructor changes at one site (`check/convert.go:43`).
- **E3202** — the static form now applies to Float32 literals in any context; the evaluation form applies to implicit rounding at any Float32-expecting position. Message unchanged.
- **E4104** — meaning becomes "a float operation produces NaN or an infinity at its width, or `Float32(x)` overflows". Message ``{expr} is not a finite number`` and runtime text `float result is not finite` are reused.
- **E3005** no longer fires for `Float32(x)`.
- `ERRORS.md` §1.6 runtime texts: no new pairs.


### Tests (failing first)

**check**
- `accept/float32_types.txtar` plus a dump of `Info.Types`/`Info.Conv` (TYPES §5.3, §6.2, §6.4, §7.1, §7.3). It covers:
  - `a+b` is Float32; `a+f` is Float; `-a`;
  - `a == 0.1`: the literal is Float32;
  - `if c {a} else {0.5}` is Float32; `if c {a} else {f}` is Float with `FloatWiden` on `a`;
  - `min(a,f)` is Float; `min(a,0.5)` is Float32;
  - `Float32(n)`, `Float32(0.1)`, `Float(a)`;
  - `[a] + [f]`;
  - a Float32 bound `..=0.05`.
- New findings:
  - `E3202_<n>` (`a < 1e39`, `Float32(1e39)`);
  - `E3311_<n>` (`let x: Float32 = n`);
  - `E3007_<n>` (`a % b`, `a * n`).
- `E3204_4.txtar` is rewritten to `Float32(..0.7) = 0.7`. The old case becomes an accept test.
- `accept/context_arith.txtar`: doc line updated.

**eval**
- A worlds/txtar case with every value of F7's "new" column.
- `Float32(16777217)` = 16777216.
- `Float32(9007199254740993 + 2^29)` is direct, not via binary64.
- The literal `3.4028235677973366e38` gives FLT_MAX; the same value as a Float through `Float32(f)` gives `E4104`.
- `m*m` with m = 3e38 Float32 gives `E4104`; `a/0.0` gives `E4104`.
- `[a,b].sum()` in binary32; Float32 `min(-0.0, 0.0)` is `-0.0`.
- Findings: `E4104_<n>`.

**ir**
- A Binary node has `T.Bits = 32`.
- A mixed operand is wrapped in a widening `Convert`.
- A `CallFn` Float argument to a Float32 parameter gets a rounding `Convert` (the probe3 shape).
- `BuiltinFloat32` is portable.
- A typed Float32 `let` is still `E9001`.
- `RangeText(Float32(0..=0.05))` is `0..=0.05`.

**gen/go**
- `translated_specs_test.go`: `AddF32`…`DivF32` vectors including `E4104` for overflow and a zero divisor; float32 signatures and literals.
- The probe3 conformance test passes (it fails first today).

**gen/cpp**
- Compile and run with g++ and clang++ at TESTKIT-CXX's flag sets (default contraction; `-O2 -march=x86-64-v3`, Clang also `-ffp-contract=fast`).
- The L-0148 rarity shape `Int(Float32(n) * rate)` against a hand-written legacy `(int)(n * rate)`, for n ≤ 100,000 over 11 rates: 0 differences.

**gen/ts**
- The same vectors under node.

**project**
- `E1001_<n>` (`retired` for "0.1"; `newer` for "0.3").

**Goldens that move**
- Every Go `rt/rt.go`.
- Every C++ `canon_runtime.h` and `canon_runtime_json.h` (new stamp, DECISIONS 436).
- TS helper blocks.
- Float32 translated goldens (`gen/ts/translated.txtar`).
- `gen/ts/range_bounds.txtar` (`f32: Float32(..=0.1)`).
- `internal/gen/ts/testdata/ts/range_types.txtar` (line 60) and `internal/ir/testdata/e2e/rangerun/project.txtar` (line 62), both `Float32(..=0.1)`.

### Units

| Unit | Packages | Tier, reason | Size | After |
|---|---|---|---|---|
| S1 | spec, SPEC/CLI/GRAMMAR/VIEWMODEL, DECISIONS | orchestrator | M | S0 |
| S2 | ERRORS.md and diaggen regeneration (E3311 and E1001 variants, meanings) | orchestrator | S | S1 |
| F32-CHECK | `internal/check` (`ops.go` arithmetic/exprType/operand, `convert.go` accept/convert/mismatch/intToFloat, `lists.go` join2, `bcall.go` applyRow/conversion/literalHint, `builtins.go` Float32 rows and `sqrt<Flt>`, `refine.go` boundType, `litcheck.go`, `info.go` ConvKinds) and the Join width row in `internal/types/judge.go`; IMPLEMENTATION-PLAN §4.7's `ConvKind` comment in the same commit | opus: static semantics plus §4.2/§4.7 contracts | L (~300 lines + ~25 txtar) | S2 |
| F32-EVAL | `internal/eval` (`expr.go` evalFloat, `ops.go` binop, `convert.go`), `internal/eval/std` (Arith32, Neg/abs width, convFloat32, sqrt, seqSum/zeroOf) | opus: the reference semantics | M (~150) | F32-CHECK; one commit series, first green `make check` after both |
| F32-IR | `internal/ir` (`pexpr.go` Convert, `translate_expr.go` computed/convert, `translate_ops.go`, `translate_call.go` BuiltinFloat32, `bounds.go` text, `goplan_pureuse.go`) | opus: translation semantics, frozen IR | M (~120) | F32-EVAL |
| F32-CPP | `internal/gen/cpp` (its runtime text is CPP-RT-FORMULAS') | sonnet: golden- and run-checked; opus review | M | F32-IR |
| F32-GO | `internal/gen/go` and `rt.go.txt` (the `F32` helpers of §8.4; CONFORMANCE §3's `Float32` rows in the same commit) | sonnet: golden- and run-checked | M | F32-IR |
| F32-TS | `internal/gen/ts` (`canonFround`; granted the `tsHelpers` line of `internal/ir/constants_tables.go`: the name is reserved in the commit that adds the unit, `TestHelperNamesAreStageEs`) | sonnet | S | F32-IR |
| F32-CONFORM | `internal/conform` (Float32 result keys and compare, if any) | sonnet | XS | F32-EVAL |
| GUIDE | `internal/cli/guide` (types, port, emit, new `changes.md`) | docs-updater (sonnet) | S | §22.4; before LANG-02 |
Notes:
- At most 2 builders run `make check` at once.
- The L-0148-shaped `Float32` example is part of EX-FORMULAS (§13), not a unit of its own.

LANG-02 is §21's. **F32-CHECK and F32-EVAL are one commit series**: the checker's new types and the evaluator's new
operations land together, the first green `make check` after both (a checker that types `Float32` arithmetic as
`Float32` with an evaluator still computing binary64 would tag values wrongly). §22.2's units table is the one S3 reads.

### Forecast

1. Literal adoption must re-type the literal nodes in `accept`. It must never become a rounding `Conv`, which double-rounds.
2. An overflowing Float32 literal must be a static `E3202` in every context. Without it the prototype hit an internal compiler error ("FloatLit … met in eval.evalFloat").
3. `Num` binding: join first, then check the arguments. Otherwise `min(f32, f64)` rounds `f64` (today `bindArg` checks later arguments against the first binding).
4. Go and C++ helpers: check before narrowing, narrow explicitly, and guard a zero divisor in `DivF32`.
5. `computed()` stops collapsing widths. Every generator switch on `types.Float` must read `Bits`.
6. Package-level translated signatures change. Sovereign has 0 sites; the reply must say so.
7. The runtime stamp changes, so the 72 generated C++ TUs in Source recompile once, together with v0.4's other runtime changes.
8. LANG-02 touches 1,181 files. Do it as one commit and read the diff by sampling. Watch for escaped `canon: \"0.1\"` in Go tests.
9. Sovereign outputs: 0 bytes from the arithmetic and literal semantics (measured); 3 C++ files from Option R; 113 view models from the version bump.

### Gaps the research left, with this ADR's answers

- **`x in xs` / `contains` with a Float against Float32 elements rounds `x`.** Recommend keeping this: it matches TYPES §7.5's element conversion. The alternative is comparing in Float.
- **No Float32 `pow`.** Recommend keeping it out until a real formula needs it.
- **Contract work for item 9:**
  - forbid flush-to-zero and denormals-are-zero;
  - existing Go Float helpers lack explicit `float64()` conversions (fusion and extra precision are allowed by the Go spec);
  - existing `DivFloat` lacks a zero guard (C++ UB; Go panic is implementation-specific);
  - C++ decimal literal rounding is implementation-defined ([lex.fcon]); hex floats would be exact.
- **Typed Float32 `let` in translated bodies** stays `E9001` unless P1 admits typed lets. If it does, the `let` is a rounding `Convert` with `E3202`.
- **Option R vs K** is the one judgement call. I recommend R.

Answers: `x in xs` keeps TYPES §7.5's element conversion; no `Float32` `pow`; the item-9 contract list is §3's (the Go
`float64()` conversions, the zero-divisor guards, flush-to-zero, decimal literals in C++); typed `Float32` locals as
above; Option R is adopted.

### Frozen contracts

1. IMPLEMENTATION-PLAN §4.2 `types.Join`: new row `Float32 ⊔ Float = Float` (TYPES §6.4). `Identical` and `Assignable` are untouched.
2. §4.7 `check.Info`:
   - `ConvKind` gains `FloatWiden` and `FloatRound` (additive; DECISIONS 470 is the precedent);
   - `Types` now carries `Float32` for binary32 expressions and literals;
   - `Callee` gains a `Float32` Convert callee.
3. §4.3 `value.Float`: no shape change; the tag invariant is documented.
4. §4.5 IR: `PExpr` gains `Convert`; `Builtin` gains `BuiltinFloat32`; node `TypeRef.Bits` is 32 for binary32 operations.
5. `api/canon.go`: `Version().Languages` becomes `["0.2"]`.
6. Not frozen but public: Go and C++ signatures of package-level translated fns with Float32; the `rt_v1` C++ runtime text and Go `rt.go`.

### Sovereign impact (for the reply)

- **Float32 semantics:**
  - 0 output bytes across 146 packages and 5 consumer roots (V1, V2);
  - tests 66/66 unchanged;
  - 0 mixed expressions;
  - 0 translated fns with floats.
- **Option R:** 3 generated C++ files in `Source/Engine/Resource/Generated` (6 bound constants, 4 decoder comparisons); no data, no messages.
- **Runtime:** the C++ runtime stamp changes, so every C++ consumer recompiles once; Go `rt.go` gains helpers.
- **L-0148:** phase 2's Float32 formulas become expressible and match the legacy per-operation `float` behaviour.

## 9. Bit-operation builtins (DECISIONS D-BITS, D-BITS-TS; new code E4109)

ADR-0025 item 6. Probes in `/var/tmp/canon-040-plan/P4/xprobe/` (3,453 cross-target cases, identical in Go, g++ 15.2 and
clang++ 21.1 with and without UBSan, g++ `-O3 -march=native`, and node in BigInt mode; the int32 fast path matched in 414
cases with 0 mismatches).

### 9.1 Facts, decision, code

#### Facts
- No bit operation exists. `&`, `^` and `~` are illegal characters (GRAMMAR §1) [reading].
- STDLIB free functions are shadowed by any user declaration (TYPES §3.3 step 6, STDLIB.md:119). GRAMMAR §4.2: "the stdlib functions are ordinary identifiers…, not keywords" [reading].
- **No name collisions:**
  - No declaration named `bitAnd`, `bitOr`, `bitXor`, `bitNot`, `shiftLeft` or `shiftRight` in Resource's 8,637 files or in `examples/` [probe].
  - None of the new C++ identifiers is among the 34,486 macro names Source defines [probe].
  - No Canon declaration is named `canon…` (TS helper names) [probe].
- **Builtin names live in exactly three tables:** `check/constants.go` + `builtins.go`, `eval/std/constants.go` + `tables.go`, and `ir/tables.go` [probe].
- **Arithmetic overflow scope:** EVALUATION §6.1 limits E4101 to `+ - *`, unary `-`, `/` and `..=` [reading].
- **Codes:** E4109 and E4110 are unused in spec/ and DECISIONS [probe].

#### Decision (D-BITS)

*Signatures and typing*
- Signatures:
  - `bitAnd(a: Int, b: Int, …: Int) -> Int`, and likewise `bitOr` and `bitXor`: two or more arguments, E3004 below two, like `min`/`max`;
  - `bitNot(x: Int) -> Int`;
  - `shiftLeft(x: Int, n: Int) -> Int`;
  - `shiftRight(x: Int, n: Int) -> Int`.
- **Typing (TYP-03):** every integer type is Int in expressions. The result is Int and is checked where it is stored (E3201). Float, Duration, Bool and refs are E3002.

*Semantics*
- Everything acts on the 64-bit two's-complement pattern.
- `shiftLeft` drops the bits moved past bit 63, as `x × 2^n` modulo 2^64. It never raises E4101: bit operations are not arithmetic.
  - `shiftLeft(1, 63)` is INT64_MIN, the natural bit-63 mask.
  - Add to EVALUATION §6.1 that the bit functions never overflow.
- `shiftRight` is **arithmetic**, `⌊x / 2^n⌋`:
  - Canon Ints are signed values, and `UInt64` is limited to INT64_MAX (TYPES §7.2), so a negative Int is a negative number.
  - For non-negative values (every flag word) arithmetic and logical shifts coincide.
- **No seventh, logical builtin** (one form per meaning, 319). Field extraction works with arithmetic shifts and masks: `bitAnd(shiftRight(x, p), bitNot(shiftLeft(-1, w)))` is valid for every width 0..63. For a raw 64-bit pattern, `bitAnd(shiftRight(x, n), bitNot(shiftLeft(-1, 64 - n)))` for 1 ≤ n ≤ 63.
- **Variadic** `and`/`or`/`xor` follow the `min`/`max` precedent. Nesting is left to right; no argument can fail, so order matters only for argument evaluation.

*Shift counts*
- A count outside 0..63 is **E4109** at evaluation, located at the call (STDLIB §1.4).
- Reason (DECISIONS 305): such a count has no meaning shared by the targets (C++ undefined behaviour, JS masks it, Go gives 0) and is almost always a bug.
- Way out: test or clamp the count, for example `if n > 63 { 0 } else { shiftLeft(x, n) }`.
- **Static form:** reported by the checker at the count when the count is an integer literal, negated or not (DECISIONS 460), the way TYPES §7.4 judges literals. Named constants are caught at evaluation or when a constant folds.

*Availability and lowering*
- The builtins work in the whole language: checks, constants (TYP-14 allows built-in calls), refinement bounds, lets, fns. Cost 0.
- They do not carry the entry-position mark (EVALUATION §13.1: "Nothing else carries it"), like `min`/`max`.
- **Go:** `rt` helpers (Go `<<` on int64 wraps; `>>` is arithmetic). The count is checked first, because a negative Go shift count panics with "negative shift amount".
- **C++17:**
  - left-shifting a negative signed value is undefined;
  - right-shifting one is implementation-defined;
  - converting uint64 to int64 above 2^63−1 is implementation-defined.

  So all helpers work on `uint64_t` and convert back through `detail::FromBits`, which is defined for every value. `ShiftRight` of a negative value uses `~(~u >> n)`.
- **TS:** see D-BITS-TS below.
- **Candidates:** §12's operation edges (CONFORMANCE §6.2.1's bit row) give every integer parameter 31, 32, 63 and 64 when the body holds a bit builtin. The seeds already cover 0, ±1, INT64_MIN and INT64_MAX (`conform/constants.go:38`, `candidates.go:43-72`). A refined count gets its bounds ±1 already.

#### D-BITS-TS: TS lowering
- Number functions use the BigInt helpers of §9.5. They:
  - check the count first (E4109);
  - check the result with `canonInt` (E8303);
  - apply `BigInt.asIntN(64, …)` after `<<` only.

  The evaluator's TS mode already checks a builtin's Int result (`stdhost.go:30` → `tsRead`), and the order (arguments, E4109, E8303) matches.
- **Plain JS operators** are used where they give the same value. gen/ts gives each integer expression a **bound**, an inclusive int64 interval or none:
  1. an integer literal `v`: [v, v];
  2. a declared parameter: its sized type's range (`Int8`, `UInt8`, `Int16`, `UInt16`, `Int32`, `UInt32`) intersected with its range refinement (`a..b` read as `a..=b−1`); none if a side stays unbounded;
  3. a read of `self`: the same, from the field's type (values read from `self` are valid, CONFORMANCE §2.3);
  4. a `let` name: its value's bound;
  5. `-e`: [−hi, −lo] when lo > INT64_MIN;
  6. `if/else` and `??`: the hull of both sides;
  7. `bitAnd`, `bitOr`, `bitXor` with every argument's bound within int32: [−2^31, 2^31−1]. `bitNot(e)`: [−hi−1, −lo−1];
  8. `shiftRight(x, n)`, with both bounded and n within 0..63: [min(lo_x, 0), max(hi_x, 0)];
  9. `shiftLeft(x, n)`, with x within int32 and n within 0..31: [min(lo·2^lo_n, lo·2^hi_n), max(hi·2^lo_n, hi·2^hi_n)];
  10. anything else: none.

  Lowering, each form parenthesized:
  - `&`, `|`, `^`, `~` when every argument's bound is within int32;
  - `>>` when x is within int32 and n within 0..31;
  - `<<` when, in addition, rule 9's bound is within int32.

  Otherwise the helper is used. These forms give the same value because JS applies the operators to the exact int32 pattern of int32 operands. The results are int32, therefore safe and never −0, so the TS-mode expectations agree.
  - Rejected: BigInt only. ADR-0025 item 6 asks for the 32-bit form.
  - Rejected: a 53-bit split implementation. A wrap of `shiftLeft` can land on a safe value (`shiftLeft(1024, 54)` is 0), which only BigInt reproduces simply.

#### Code
- `eval/std`: new `bits.go` (6 builtins, about 70 lines); `constants.go` (names, `pN = "n"`, `maxShift = 63`); `tables.go` (`paramNames`); tests.
- `check`:
  - `builtins.go`: 6 rows, `variadic` for the three;
  - `constants.go`: `fn…`, `paramN`;
  - the static E4109 check in the builtin-call path (about 25 lines).
- `ir`: 6 `Builtin` constants; specs `{intKinds}`, variadic for the three; `intKinds = kindSet(types.Int)`.
- `gen/go`: `builtinHelper` plus variadic nesting in `pure_expr.go:197-218`.
- `gen/cpp`:
  - `operators.go:14-18` map;
  - variadic nesting in `translate.go:248-272`;
  - **`signals.go:136-147` `callSignals`:** `shiftLeft`, `shiftRight`, `sqrt` and `pow` signal; the four others do not. This drives C++'s binding of arguments to const locals (CONFORMANCE §2.3).
- `gen/ts`:
  - `constants.go:366-372` maps;
  - `tr.go:233-264` call;
  - new `bounds32.go` (about 120 lines).
- `conform`: nothing here (CNF-EDGES, §12).


### 9.2 Spec text (S1 applies it; the CODEGEN §7.4 and §8.2 listings land with their runtime units)

- **New STDLIB §2.5 "Bits":**

  "The bit functions act on the 64-bit two's-complement pattern of `Int` values (every integer type is `Int` in expressions, TYPES.md §7.2; a sized result is checked where it is stored). They are not arithmetic and never overflow (EVALUATION.md §6.1).

  | Signature | Result | Errors | Cost |
  |---|---|---|---|
  | `bitAnd(a: Int, b: Int, …: Int) -> Int` | bitwise AND of every argument; at least 2 (`E3004`) | | 0 |
  | `bitOr(a: Int, b: Int, …: Int) -> Int` | bitwise OR | | 0 |
  | `bitXor(a: Int, b: Int, …: Int) -> Int` | bitwise exclusive OR | | 0 |
  | `bitNot(x: Int) -> Int` | bitwise complement, `−x − 1` | | 0 |
  | `shiftLeft(x: Int, n: Int) -> Int` | `x` moved `n` bits toward bit 63, zeros entering at bit 0, bits moved past bit 63 dropped (`x × 2^n` modulo 2^64) | `E4109` unless `0 ≤ n ≤ 63` | 0 |
  | `shiftRight(x: Int, n: Int) -> Int` | arithmetic: `⌊x / 2^n⌋`, copies of bit 63 entering at the top | `E4109` unless `0 ≤ n ≤ 63` | 0 |

  A count written as an integer literal, negated or not, outside 0..63 is reported statically with the same code. A count outside 0..63 has no meaning the targets share (C++ leaves it undefined, JavaScript masks it, Go gives 0): test or clamp it first. There is no logical right shift: mask after shifting, `bitAnd(shiftRight(x, n), bitNot(shiftLeft(-1, 64 - n)))`. Canon has no bitwise operators: `&`, `^` and `~` are not tokens and `|` is union, so C's `&`-below-`==` trap cannot occur. These free functions are shadowed by any user name (TYPES.md §3.3)."
- **TYPES §3.3 step 6:** add the six names.
- **TYPES §7.1,** after "Not defined…": "Canon has no bitwise operators (`&`, `^`, `~` are not tokens, GRAMMAR.md §1; `|` is union): the bit functions of STDLIB.md §2.5 take their place."
- **EVALUATION §6.1:** "- The bit functions (STDLIB.md §2.5) act on the two's-complement pattern and never overflow; a shift count outside 0..63 is `E4109`." In its "Codes defined elsewhere" list, E4105–E4108 becomes E4105–E4109.
- **CONFORMANCE §2.2 Functions:** "…, `round`, `sqrt`, `pow` with an `Int` exponent, `bitAnd`, `bitOr`, `bitXor` (two or more arguments), `bitNot`, `shiftLeft`, `shiftRight`." §4's text of the E9001 paragraph holds this section's "`pow` with a `Float` exponent" (no `sqrt`).
- **STDLIB's diagnostics table** (STDLIB.md:519-527) gains `| E4109 | error | shiftLeft or shiftRight with a count outside 0..63 (static for an integer literal) |`.
- **CONFORMANCE §3 rows** (they land with GO-MATH, which adds the `rt.` bit helpers, §22.2):
  - `| bitAnd, bitOr, bitXor (nested left to right), bitNot | two's complement over 64 bits | none (TS: E8303 when not safe) | rt.BitAnd BitOr BitXor BitNot | canon::BitAnd … | canonBitAnd … or JS & | ^ ~ (§4) |`
  - `| shiftLeft(x, n), shiftRight(x, n) | STDLIB.md §2.5 | E4109 unless 0 ≤ n ≤ 63 | rt.ShiftLeft ShiftRight | canon::ShiftLeft ShiftRight | canonShiftLeft canonShiftRight or JS << >> (§4) |`
- **CONFORMANCE §4**, a new bullet:
  > - **Bit functions.** Outside a `@ts(bigint)` function each goes through a `BigInt` helper (`canonBitAnd` … `canonShiftRight`): the count is checked first (`E4109`), the 64-bit pattern computed (`BigInt.asIntN(64, …)` after `<<` only), the result left through `canonInt` (`E8303`). JavaScript's `&`, `|`, `^`, `~`, `>>`, `<<` are written instead where each integer expression's bound (an inclusive interval or none) proves int32 operands: a literal `v` is `[v, v]`; a declared parameter or a read of `self` its sized type's range (`Int8`…`UInt32`) intersected with its range refinement (`a..b` as `a..=b−1`), none if a side is open; a `let` its value's bound; `-e` `[−hi, −lo]` when `lo` exceeds the smallest `Int`; `if`/`else` and `??` the hull of both sides; `bitAnd`, `bitOr`, `bitXor` of int32-bounded arguments `[−2^31, 2^31−1]`; `bitNot(e)` `[−hi−1, −lo−1]`; `shiftRight(x, n)` with both bounded and `n` in 0..63 `[min(lo_x, 0), max(hi_x, 0)]`; `shiftLeft(x, n)` with `x` in int32 and `n` in 0..31 `[min(lo·2^lo_n, lo·2^hi_n), max(hi·2^lo_n, hi·2^hi_n)]`; anything else none. `&`, `|`, `^`, `~` need every argument in int32, `>>` `x` in int32 and `n` in 0..31, `<<` also its bound in int32; each form is parenthesized. `pow` halves `|n|` with `Math.floor(m / 2)`; it never uses `Math.pow` or `**`.
- **CONFORMANCE §6.2:** the shift counts 63 and 64 are among §12's operation edges (§6.2.1's bit row); no separate row.
- **CONFORMANCE §8:** runtime codes gain E4109.
- **SPEC §9.4**, the arithmetic bullet (l.1189-1190; one text for §8 and §9) becomes:
  > - arithmetic and comparisons on `Int`, `Float`, `Float32` and `Duration`; `Float(x)`, `Float32(x)`, `Int(f)`, `min`, `max`, `abs`, `floor`, `ceil`, `round`, `clamp`, `sqrt`, `pow` with an `Int` exponent, and the bit functions (STDLIB.md §2.5);
- **SPEC §20.1:** a new row, `| bitAnd(a, b, …) bitOr bitXor bitNot(x) shiftLeft(x, n) shiftRight(x, n) | on Int, the 64-bit two's-complement pattern; never an overflow; shiftRight is arithmetic; a count outside 0..63 is E4109 |`


### 9.3 Diagnostics (S2 applies the rows)

**Diagnostics.** New E4109, in `eval/std`'s range, owned by STDLIB §2.5; the static form comes from `check` with the same constructor.
- Codes table: `| E4109 | error | eval/std | STDLIB.md §2.5 | shiftLeft or shiftRight with a count outside 0..63 (static when the count is an integer literal) |`
- Message: `| E4109 | - | fn:Name, n:Int | {fn}: shift count {n} is outside 0..63; test or clamp the count before shifting |`
- Runtime text (§1.6): `| E4109 | shift count outside 0..63 |`

### 9.4 Tests (failing first)

- **eval/std `TestBitBuiltins`** (cites STDLIB §2.5):
  - and/or/xor with 2 and 3 arguments, and not, over {0, 1, −1, MIN, MAX, 0x5555…};
  - shifts with counts {0, 1, 31, 32, 62, 63};
  - E4109 for −1, 64, MIN, MAX.

  Fails first: unknown name.
- **`internal/eval/std/testdata/findings/E4109_1.txtar`:** `let n = 64`, then `shiftLeft(1, n)`.
- **`internal/check/testdata/findings/E4109_2.txtar`:** `shiftLeft(x, 64)`, `shiftRight(x, -1)`, `shiftLeft(x, (64))` are static. 63 and a named const are not.
- **check `TestBitTyping`:** sized arguments are accepted; Float and Duration give E3002; `bitAnd(1)` gives E3004.
- **gen/ts `TestBounds32`:** a table over the 10 rules, including a left shift whose result overflows int32.
- **conform:** CNF-EDGES's §6.2.1 bit-row test (§12).

---


### 9.5 The runtime helper texts of §7, §9 and §11 (verbatim from the research; each lands with its runtime unit)

The Go helpers go into `rt.go.txt` with GO-MATH, the C++ ones into `canon_runtime.h.txt` with CPP-RT-FORMULAS (§3), the TS
ones into the helper block with TS-MATH and TS-BIG; CODEGEN §7.4's and §8.2's listings land in the same commits, and
CODEGEN §6.3 gets contract names only (DECISIONS 415: the Go `rt` is not a spec listing).

| Builtin | Check row | Evaluator | IR | Go | C++ | TS (number / bigint fn) |
|---|---|---|---|---|---|---|
| `sqrt(x: Float)` | existing | existing | `BuiltinSqrt`, float | `rt.SqrtFloat` | `canon::SqrtFloat` | `canonSqrt` / same |
| `pow(x: Float, y: Int)` | new, overload 1 | `powInt` by dynamic type | `BuiltinPow`, pos [float, int] | `rt.PowFloat` | `canon::PowFloat` | `canonPow` / `canonPowBig` |
| `bitAnd`/`bitOr`/`bitXor` (2+) | new, variadic | `bits.go` | int, variadic | `rt.BitAnd`… | `canon::BitAnd`… | `canonBitAnd`… or `&` / native `&` |
| `bitNot(x)` | new | `bits.go` | int | `rt.BitNot` | `canon::BitNot` | `canonBitNot` or `~` / native `~` |
| `shiftLeft`/`shiftRight(x, n)` | new; static E4109 | E4109 | int | `rt.ShiftLeft`/`ShiftRight` | `canon::ShiftLeft`/`ShiftRight` | `canonShiftLeft`/`Right` or `<<`/`>>` / `…Big` |

**Go: `rt.go.txt`** (contract names; CODEGEN §6.3 "areas" gains "bit functions, square root and integer power")
```go
// SqrtFloat is the square root, correctly rounded; a negative argument is E4104.
func SqrtFloat(x float64) float64 { return CheckFloat(math.Sqrt(x)) }

// PowFloat is pow(x, n) with an Int exponent (STDLIB.md §2.2): over the bits of |n| from the
// lowest, r *= b on a set bit and b *= b while bits remain, then 1 / r when n < 0; E4104 when the
// result is not finite.
func PowFloat(x float64, n int64) float64 {
	m := uint64(n)
	if n < 0 {
		m = -m
	}
	r, b := 1.0, x
	for m != 0 {
		if m&1 == 1 {
			r = float64(r * b)
		}
		m >>= 1
		if m != 0 {
			b = float64(b * b)
		}
	}
	if n < 0 {
		r = 1 / r
	}
	return CheckFloat(r)
}

// BitAnd, BitOr, BitXor and BitNot act on the 64-bit two's complement pattern (STDLIB.md §2.5).
func BitAnd(a, b int64) int64 { return a & b }
func BitOr(a, b int64) int64  { return a | b }
func BitXor(a, b int64) int64 { return a ^ b }
func BitNot(a int64) int64    { return ^a }

// ShiftLeft drops the bits moved past bit 63; ShiftRight is arithmetic. A count outside 0..63 is E4109.
func ShiftLeft(a, n int64) int64 {
	shiftCount(n)
	return a << uint(n)
}

func ShiftRight(a, n int64) int64 {
	shiftCount(n)
	return a >> uint(n)
}

func shiftCount(n int64) {
	if n < 0 || n > 63 {
		Fail("E4109", "shift count outside 0..63")
	}
}
```

**C++: `canon_runtime.h.txt`.** It must be byte-identical to the CODEGEN §7.4 listing; this changes the stamp (DECISIONS 436). Place it after `RoundFloat`.
```cpp
/// The square root, correctly rounded; a negative argument is E4104.
inline double SqrtFloat(double x) { return CheckFloat(std::sqrt(x)); }

/// pow(x, n) with an Int exponent (STDLIB.md §2.2): over the bits of |n| from the lowest,
/// r *= b on a set bit and b *= b while bits remain, then 1 / r when n < 0; E4104 when the
/// result is not finite.
inline double PowFloat(double x, int64_t n) {
    uint64_t m = n < 0 ? 0 - static_cast<uint64_t>(n) : static_cast<uint64_t>(n);
    volatile double r = 1.0;
    volatile double b = x;
    while (m != 0) {
        if ((m & 1) != 0) r = r * b;
        m >>= 1;
        if (m != 0) b = b * b;
    }
    if (n < 0) r = 1.0 / r;
    return CheckFloat(r);
}

namespace detail {
/// The int64_t whose two's complement pattern is u: defined for every u in C++17, which a cast is not.
inline int64_t FromBits(uint64_t u) {
    return u <= static_cast<uint64_t>(kIntMax) ? static_cast<int64_t>(u) : -static_cast<int64_t>(~u) - 1;
}
/// A shift count outside 0..63 is E4109.
inline bool ShiftCount(int64_t n) {
    if (n < 0 || n > 63) {
        OnEvalError("E4109", "shift count outside 0..63");
        return false;
    }
    return true;
}
}  // namespace detail

/// Bit operations on the 64-bit two's complement pattern (STDLIB.md §2.5), through uint64_t:
/// no undefined or implementation-defined behaviour in C++17.
inline int64_t BitAnd(int64_t a, int64_t b) { return detail::FromBits(static_cast<uint64_t>(a) & static_cast<uint64_t>(b)); }
inline int64_t BitOr(int64_t a, int64_t b) { return detail::FromBits(static_cast<uint64_t>(a) | static_cast<uint64_t>(b)); }
inline int64_t BitXor(int64_t a, int64_t b) { return detail::FromBits(static_cast<uint64_t>(a) ^ static_cast<uint64_t>(b)); }
inline int64_t BitNot(int64_t a) { return detail::FromBits(~static_cast<uint64_t>(a)); }
/// Drops the bits moved past bit 63.
inline int64_t ShiftLeft(int64_t a, int64_t n) {
    if (!detail::ShiftCount(n)) return 0;
    return detail::FromBits(static_cast<uint64_t>(a) << n);
}
/// Arithmetic: copies of bit 63 enter at the top.
inline int64_t ShiftRight(int64_t a, int64_t n) {
    if (!detail::ShiftCount(n)) return 0;
    const uint64_t u = static_cast<uint64_t>(a);
    return a < 0 ? detail::FromBits(~(~u >> n)) : static_cast<int64_t>(u >> n);
}
```
Use no macros such as `INT64_MIN` or `UINT64_C`: every header identifier becomes a forbidden `@cpp(defines:)` name (`cppruntime.Identifiers`, CODEGEN §7.9).

**TS: helper block.** It must match CODEGEN §8.2 in order. Each unit is emitted only when used. Number functions:
```ts
/** The square root, correctly rounded; a negative argument is E4104. */
function canonSqrt(x: number): number { return canonF(Math.sqrt(x)); }
/** pow(x, n) with an Int exponent (STDLIB.md §2.2); never Math.pow, which is approximated. */
function canonPow(x: number, n: number): number {
  let m = Math.abs(n);
  let r = 1;
  let b = x;
  while (m > 0) {
    if (m % 2 === 1) r = r * b;
    m = Math.floor(m / 2);
    if (m > 0) b = b * b;
  }
  if (n < 0) r = 1 / r;
  return canonF(r);
}
/** Bit operations on the 64-bit two's complement pattern (STDLIB.md §2.5), through BigInt. */
function canonBitAnd(a: number, b: number): number { return canonInt(Number(BigInt(a) & BigInt(b))); }
function canonBitOr(a: number, b: number): number { return canonInt(Number(BigInt(a) | BigInt(b))); }
function canonBitXor(a: number, b: number): number { return canonInt(Number(BigInt(a) ^ BigInt(b))); }
function canonBitNot(a: number): number { return canonInt(Number(~BigInt(a))); }
/** A shift count outside 0..63 is E4109. */
function canonShiftCount(n: number): bigint {
  if (n < 0 || n > 63) canonFail("E4109", "shift count outside 0..63");
  return BigInt(n);
}
function canonShiftLeft(a: number, n: number): number { const c = canonShiftCount(n); return canonInt(Number(BigInt.asIntN(64, BigInt(a) << c))); }
function canonShiftRight(a: number, n: number): number { const c = canonShiftCount(n); return canonInt(Number(BigInt(a) >> c)); }
```

Bigint-function twins (TS-BIG):
- `canonBig(x, message)`: E4101 when outside −9223372036854775808n..9223372036854775807n.
- `canonAddBig`, `canonSubBig`, `canonMulBig`, `canonNegBig`, `canonAbsBig`: `canonBig(...)` with the exact §1.6 texts.
- `canonDivBig`: E4102 `integer division by zero`, then `canonBig(a / b, "integer overflow in /")`.
- `canonModBig`: E4102 `… in %`, then `a % b`.
- `canonMinBig`, `canonMaxBig`, `canonClampBig` (E4108).
- `canonToIntBig`, `canonFloorBig`, `canonCeilBig`, `canonRoundBig`.
- `canonDivDurationBig`: `canonF(Number(a) / Number(b))`.
- `canonCheckRangeBig` (E3204), `canonCheckWidthBig` (E3201 sized text), `canonCheckIntBig` (E3201 `value does not fit Int`).
- `canonNum`, `canonBigOf`.
- `canonShiftCountBig`, `canonShiftLeftBig` (`BigInt.asIntN(64, a << c)`), `canonShiftRightBig`.
- `canonPowBig(x: number, n: bigint)`: the same loop over `m % 2n` and `m / 2n`.

Every new name joins `ir/constants_tables.go:33`'s `tsHelpers`, reserved in every TS file (DECISIONS 278), in the commit
of the TS unit that adds its helper unit (TS-MATH, TS-BIG): `TestHelperNamesAreStageEs` requires the helper block's units
to equal that line, so a name is never reserved before or after its unit.

---


### 9.6 Units of §7, §9 and §11

**Units** (one package each). The orchestrator first applies the spec and ERRORS text (S1/S2). The CODEGEN §7.4 and §8.2 listings land in the commits of CPP-RT-FORMULAS and TS-MATH (TS-BIG for its twins), because tests compare them byte for byte.

| Unit | Packages | Tier, reason | Size | After |
|---|---|---|---|---|
| S2 | `internal/diag` (regenerate from ERRORS.md) plus the one-line call-site rename at `ir/translate.go:225` (`At`→`AtConstruct`, as §4 names it) | sonnet: generated | XS | S1 |
| SYN-TSBIGFN | `internal/syntax` (`annot_catalog.go`: `@ts(bigint)` fn sites) | sonnet: one line | XS | S2 |
| EVAL-POW | `internal/eval/std` (the `pow` dispatch and steps, and §7.3) | opus: numerics and determinism | M | F32-EVAL |
| EVAL-BITS | `internal/eval/std` (`bits.go`, E4109; `testdata/findings/E4109_1.txtar`); lands with CHECK-MATH (one `cherry-pick -n`, one `make check`) | opus: reference semantics | S | EVAL-POW |
| CHECK-MATH | `internal/check` (pow row choice, 6 rows, static E4109, fn-site E1118); lands with EVAL-BITS, with an `E4109` progen operator (granted `internal/testkit/progen/ops_emit_test.go`) | opus: types | M | LK-CHECK, SYN-TSBIGFN |
| IR-MATH | `internal/ir` (Builtin constants, specs with per-position kinds, `realExponent`, `ExportFn.BigInt`, `bigintRead` in `translate_read.go`, `rules_safeints.go` skipping a bigint fn's results, E8101 `literal` (§11.2)) | opus: frozen contract plus bug fix | M | LK-IR-KEY, CHECK-MATH |
| EVAL-TSBIG | `internal/eval` (TS frame representation) | opus: TS-mode expectations | S | LK-EVAL, SYN-TSBIGFN |
| CPP-RT-FORMULAS | `internal/gen/cpp/runtime` (the header text of §9.5 = §7.4, with §3's) | opus (§3) | M-L | S2 |
| CPP-MATH | `internal/gen/cpp` (map, nesting, `callSignals`, goldens) | sonnet: golden- and compile-checked | S | IR-MATH, LK-CPP |
| GO-MATH | `internal/gen/go` (map, nesting, `rt.go.txt`, 47 `rt.go` goldens; CONFORMANCE §3's `sqrt`, `pow` and bit rows in the same commit) | sonnet | S | IR-MATH, LK-GO |
| TS-MATH | `internal/gen/ts` (number helpers = §8.2, maps, nesting; granted the `tsHelpers` line of `internal/ir/constants_tables.go`: its names are reserved in the commit that adds their units) | sonnet | S | IR-MATH, LK-TS |
| TS-BOUNDS32 | `internal/gen/ts` (`bounds32.go` plus hook) | opus: a soundness proof that vectors can miss | M | TS-MATH |
| TS-BIG | `internal/gen/ts` (bigint fns, every kind, conformance `n` literals; granted the `tsHelpers` line for the twins' names; `E8101` `result`'s new text in its commit) | opus: crossing rules must mirror EVAL-TSBIG | L | TS-BOUNDS32, EVAL-TSBIG |
| CNF-EDGES | `internal/conform` (§12's operation edges, the shift counts 31, 32, 63 and 64 among them) | opus (§12) | M | LK-CONFORM, IR-MATH, GO-FMA |
| EX-MATH | `examples/features/math/` (sqrt, pow, bits on refined and unrefined parameters, a bigint fn), with go/cpp/ts emits; goldens; toolchain runs including a C++ UBSan run | sonnet | M | GO-MATH, CPP-MATH, TS-BIG |
| GUIDE | `internal/cli/guide/logic.md`, `emit.md` | sonnet | XS | §22.4 |

One builder per package, in §22.2's queues; §22.2's units table is the one S3 reads. §13's acceptance package keeps the
name `features/formulas`.

### 9.7 Forecast

1. **Checker trap.** A second same-arity `pow` row without CHECK-MATH's step goes into `applyNextForm` and silently mistypes.
2. **Evaluator trap.** `floatOf` accepts an Int, so dispatch before calling it.
3. **C++ undefined behaviour avoided:**
   - a signed `<<` of a negative value;
   - a count ≥ 64;
   - signed `>>`;
   - the uint64→int64 cast;
   - `-INT64_MIN` (use `0 - u`).

   All are handled. UBSan was clean in g++ and clang++.
4. **Go:** a negative shift count panics, so check first; `-m` must be taken on the `uint64`.
5. **TS:**
   - never `Math.pow` or `**`;
   - `BigInt(non-integer)` throws, which cannot happen for Ints;
   - `asIntN` only after `<<`;
   - number `<<`, `>>`, `~` only through the bound rule;
   - BigInt helpers cost 60-86 ns/op against 12 ns for `canonAdd` (node 24 probe).
6. TS reserves about 30 new names; no collision in Sovereign.
7. The C++ stamp change means every C++ output directory must be regenerated by the same canon (§7.4's `#error`).
8. Variadic nesting is left to right, and C++ binds signalling arguments to locals (`callSignals`).
9. Decided (§6, §11.1): a lookup over a refined `Int` in a `@ts(bigint)` fn takes `bigint` arguments, and TS-BIG's indexing honours the flag.
10. Decided (§8): `sqrt` follows its argument's width (§8's row); there is no `Float32` `pow`.
11. MSVC is unverified.

### DECISIONS text

> D-BITS. **Bit-operation builtins on `Int` (STDLIB.md §2.5; TYPES.md §3.3, §7.1; EVALUATION.md §6.1; CONFORMANCE.md §2.2, §3, §6.2; ERRORS.md E4109).** `bitAnd`, `bitOr`, `bitXor` (two or more arguments), `bitNot`, `shiftLeft` and `shiftRight` act on the 64-bit two's-complement pattern of `Int` values, in the whole language and in translated functions. They never overflow: `shiftLeft` drops the bits moved past bit 63, and `shiftRight` is arithmetic (copies of bit 63 enter at the top); there is no logical right shift. A shift count outside 0..63 is `E4109`, statically when the count is an integer literal, negated or not (460). Canon has no bit operators: `&`, `^` and `~` are not tokens and `|` is union. C++ computes through unsigned 64-bit values (never shifting a negative signed value or by 64 or more); Go's shifts are defined on int64; TypeScript uses BigInt. Reason: flags and packing in any binary format; operator characters would bring C's `&`-below-`==` precedence trap into the language.

> D-BITS-TS. **TypeScript computes the bit builtins through `BigInt`, or through 32-bit operators where ranges prove the operands fit (CONFORMANCE.md §4).** A bit builtin in translated TypeScript goes through a `BigInt` helper (`BigInt.asIntN(64, …)`, then back to a number with the safe-integer check, `E8303`), except where the static bound rule of CONFORMANCE.md §4 proves that both operands, and a left shift's result, fit in int32; there JavaScript's own `&`, `|`, `^`, `~`, `<<` and `>>` give the same bits. Reason: a JavaScript bit operator truncates to 32 bits; a `BigInt` costs 60-86 ns per operation against 2-10 ns, and most flag fields are bounded.

### Sovereign impact

No Sovereign source uses the six names or writes a bit operation today (it cannot); the names collide with no user
declaration (a user name shadows a builtin, STDLIB.md §2.2); 34,486 Source macros and the TS `canon*` names were scanned
for the new runtime identifiers: no collision. Resource's `pow(16.0, Float(digits))` could become `shiftLeft(1, 4 *
digits)` (optional).

## 10. Floats, `Float32` and Durations in translated templates, with every format spec (DECISIONS D-FPTEXT; retires E9005)

ADR-0025 item 7. The research proved the evaluator's text already exact, then prototyped and differential-tested a
helper set per target against it (`/var/tmp/canon-040-plan/P6/cxxtext/text.h`, `src/cmd/p6rt/rt.go`,
`node/tshelpers.mjs`, `node/f32b.mjs`).

### 10.1 The text of a Float, a `Float32` and a Duration, per target

#### Facts
- [reading] STDLIB §9.1 (`spec/STDLIB.md:384-407`): Float32, by static type, uses "the same algorithm with the shortest digits that round-trip as binary32". §9.2 (413-430) is the ECMAScript layout. §9.3 (432-437) is Durations. §9.5 (447-494): `.N` is "rounded to N decimals from its exact binary value, ties away from zero … fixed notation … (never an exponent)"; a result whose digits are all zero has no `-`; N ≤ 20; "Translated functions allow no spec" (459-460).
- [reading] **The evaluator.**
  - `internal/types/format.go:8-43` (`FloatText`: `strconv.FormatFloat(x,'e',-1,bits)` plus the layout) and `45-63` (`DurationText`).
  - `internal/eval/std/format.go:83-101` (`roundAway`, exact through `big.Rat`).
  - The text follows the static type [probe: Float32 parameter, field or let `0.1` → `"0.1"`; `x + x` (static type Float, TYPES §7.3) → `"0.20000000298023224"`]. (Corrected 2026-11-27: `x + x` on a `Float32` has static type `Float32`, so its text is `"0.2"`; the checker, the IR and the evaluator agree. The probe predates F32-CHECK.)
- [probe] **Corpus of 130,797 doubles:** ±0, subnormals, every power of 2 and 10 with its neighbours, the 1e21 and 1e−7 boundaries, exact ties at each N (odd multiples of 2⁻⁽ᴺ⁺¹⁾), 60 k random bit patterns, 40 k short decimals, 20 k float32 values.
  - node `String(x)` equals the evaluator's canonical text: **0 mismatches**.
  - The evaluator's `.N` (N ∈ {0,1,2,3,5,10,15,17,20}) equals an exact BigInt ties-away reference: **0 of 1,177,173**.
  - Raw `toFixed` differs 177,626 times, **all** a `-` on an all-zero result. Edge checks: `toFixed(1e21) = "1e+21"`, `(0.125).toFixed(2) = "0.13"`, `(-2.5).toFixed(0) = "-3"`, `(1.005).toFixed(2) = "1.00"`.
  - **The evaluator is already exact.**
- [probe] **Shortest-digit ties exist:** double 2⁵⁰+0.25 (candidates …624.2 and …624.3) and float32 2097152.25. Go's strconv and V8 both pick the even digit ("1125899906842624.2", "2097152.2"). **STDLIB §9.2 does not state that tie rule** (a gap; ECMAScript does).
- [probe] **`std::to_chars`.** The fixed form rounds half to even (`0.125`,2 → `"0.12"`; `2.5f`,0 → `"2"`), so ties need an exact test. The shortest form is round-trip shortest, ties to even, by the standard.
  - libstdc++ 15 defines `__cpp_lib_to_chars=201611`.
  - **libc++ 21 does not define it**, though double/float `to_chars` work.
  - [reading, cppreference C++17 table; footnote text not extracted] libstdc++ "8*/11", libc++ "7*/14*/20*", MSVC "19.14**/19.24*". Floating-point support: libstdc++ 11, libc++ 14 (Apple: macOS 13.3 availability [reading]), MSVC 19.24 [unverified]. CODEGEN §9's floor (GCC 9, Clang 10, MSVC 19.20) lacks it.
- [probe] **Differential tests of the prototypes against the evaluator, all 0 mismatches:**
  - Go rt helpers: 1,997,812 values with random specs (Float `.N`/canonical/`+`/`,`/width/zero; Int hex/`.N`/flags; Float32; Durations).
  - C++ helpers on libstdc++ 15 and libc++ 21: the 130,797 corpus (float64, float32, nine N values) and 1,010,872 spec cases.
  - TS helpers: 1,010,872 cases.
  - TS Float32 shortest: 2,505,418 float32 values (every 17th subnormal, all powers of two ±2, 1.5 M random, short decimals, ties), 4.6 µs per call.

#### Decision (one design per target)

| Text | Go `rt` | C++ `canon` | TS |
|---|---|---|---|
| canonical Float | `FloatText(x)` | `FloatText(x)` (template; `to_chars` scientific + layout) | `String(x)` |
| canonical Float32 (static type) | `Float32Text(x)` (strconv bits 32) | `FloatText(static_cast<float>(x))` | `canonF32Text(x)` (exact BigInt search) |
| `.N` on Float | `FixedText(x, n)` | `FixedText(x, n)` | `canonFixed(x, n)` |
| Int `.N` / hex | `IntText(v, n)` / `HexText(v, upper)` | same | `canonIntFixed` / `canonHex` |
| `,` `+` width `0` | `FormatSpec(text, plus, comma, zero, width)` | same | `canonSpec(…)` |
| Duration | `DurationText(ms)` | `DurationText(ms)` | `canonDurationText(ms)` (exact through `%`) |

- **`.N` algorithm (Go and C++).**
  - Use the correctly rounded fixed form at n.
  - When |x| is an odd multiple of 2⁻⁽ⁿ⁺¹⁾ (an exact tie: the exponent of the lowest set bit equals −(n+1)), print at n+1 instead. That is exact and ends in 5: drop the 5 and round the magnitude up.
  - Add a `-` only when some digit is nonzero.
- **TS `.N`:** `toFixed(n)` below 10²¹ (exact; "pick the larger n" means ties away for the magnitude), and `BigInt(a)` plus zeros at or above 10²¹.
- **Spec gap:** add STDLIB §9.2's even tie rule. There is no behaviour change.
- **C++ needs floating `to_chars`.** The two templates name `std::chars_format` outside any dependent context, so they are defined only inside `kFloatToChars`'s `#if`; its `#else` defines stubs whose dependent `static_assert` names the way out, instantiated only by code that uses them, so older toolchains without Float templates are unaffected.
- Rejected: an embedded Ryu/Dragon4 (150–250 lines of bignum code in a verbatim, stamped header) versus standard library functions that are exact by specification.

#### Code (verified text)
**C++ section** (in `canon_runtime.h`, before "Read-only containers"), in this order:
- `detail::FloatLayout`, `detail::FixedTie`, `detail::RoundUp`, `detail::AllZero` (none uses `to_chars`);
- the `kFloatToChars` gate, which holds the two templates: libstdc++ 9 and 10 (inside CODEGEN §9's floor) lack floating
  `to_chars`, and a template naming `std::chars_format` non-dependently would fail every translation unit there:
  ```cpp
  #if defined(__cpp_lib_to_chars) || (defined(_LIBCPP_VERSION) && _LIBCPP_VERSION >= 14000) || (defined(_MSC_VER) && _MSC_VER >= 1924)
  inline constexpr bool kFloatToChars = true;
  // template <class F> std::string FloatText(F x) and FixedText(F x, int n), as below
  #else
  inline constexpr bool kFloatToChars = false;
  template <class F> std::string FloatText(F) {
      static_assert(sizeof(F) == 0, "canon: a Float in a translated template needs floating-point std::to_chars (libstdc++ 11, libc++ 14, MSVC 19.24): use a newer standard library, or keep Floats out of translated templates");
      return {};
  }
  template <class F> std::string FixedText(F, int) {
      static_assert(sizeof(F) == 0, "canon: a Float in a translated template needs floating-point std::to_chars (libstdc++ 11, libc++ 14, MSVC 19.24): use a newer standard library, or keep Floats out of translated templates");
      return {};
  }
  #endif
  ```
- `IntText`, `HexText`, `FormatSpec`, `DurationText`.

The tested text, 116 lines, is in `/var/tmp/canon-040-plan/P6/final/canon_runtime.h:280-395`; this ADR moves its two
templates inside the gate (above), so their own `static_assert` lines go. Its key lines (`detail::FixedTie`, then
`FixedText` as it stands inside the gate):
```cpp
inline bool FixedTie(double a, int n) {
    int e = 0;
    uint64_t m = static_cast<uint64_t>(std::ldexp(std::frexp(a, &e), 53));
    e -= 53;
    while (m % 2 == 0) { m /= 2; ++e; }
    return e == -(n + 1);
}
template <class F>
std::string FixedText(F x, int n) {
    const F a = std::fabs(x);          // fabs: to_chars prints -0's sign
    char buf[400];                      // MaxFloat64 with 21 decimals is 331 chars
    std::string s;
    if (a != 0 && detail::FixedTie(static_cast<double>(a), n)) {
        const auto r = std::to_chars(buf, buf + sizeof buf, a, std::chars_format::fixed, n + 1);
        s.assign(buf, static_cast<size_t>(r.ptr - buf) - (n == 0 ? 2 : 1));
        detail::RoundUp(s);
    } else {
        const auto r = std::to_chars(buf, buf + sizeof buf, a, std::chars_format::fixed, n);
        s.assign(buf, static_cast<size_t>(r.ptr - buf));
    }
    return x < 0 && !detail::AllZero(s) ? "-" + s : s;
}
```

**Go `rt.go.txt`** (new import `math/bits`; prototype verified at `/var/tmp/canon-040-plan/P6/src/cmd/p6rt/rt.go`):
- `FloatText`, `Float32Text`, `floatText`, `floatLayout`: a copy of `types.floatLayout`.
- `FixedText(x float64, n int) string`:
  - if `fixedTie(a, n)`, then `s = strconv.FormatFloat(a,'f',n+1,64); s = roundUp(strings.TrimSuffix(s[:len(s)-1], "."))`;
  - else `strconv.FormatFloat(a,'f',n,64)`;
  - then `-` if `x < 0 && strings.Trim(s, "0.") != ""`.
- `fixedTie(a, n)`: from `math.Float64bits`, with exponent `e-1075` (subnormals: `e = 1`, no implicit bit) plus `bits.TrailingZeros64(m)` equal to `-(n+1)`.
- `roundUp`, `IntText`, `HexText` (`strconv.FormatInt(v,16)` plus `ToUpper`).
- `FormatSpec(text string, plus, comma, zero bool, width int) string` and `groupDigits`.
- `DurationText`: a copy of `types.DurationText`.

**TS helper block additions** (after `canonF32`; each emitted only when used, with dependencies):
```ts
/** No `-` before a number whose digits are all zero (STDLIB.md §9.5). */
function canonAllZero(s: string): boolean { return /^-?[0.,]*$/.test(s); }
/** x with exactly n decimals, rounded from its exact binary value, ties away from zero (STDLIB.md §9.5). */
function canonFixed(x: number, n: number): string {
  const a = Math.abs(x);
  const s = a < 1e21 ? a.toFixed(n) : BigInt(a).toString() + (n > 0 ? "." + "0".repeat(n) : "");
  return x < 0 && !canonAllZero(s) ? "-" + s : s;
}
/** An Int with n decimals (STDLIB.md §9.5). */
function canonIntFixed(v: number, n: number): string { return String(v) + (n > 0 ? "." + "0".repeat(n) : ""); }
/** The sign and the hexadecimal magnitude of an Int (STDLIB.md §9.5). */
function canonHex(v: number, upper: boolean): string {
  const s = (v < 0 ? "-" : "") + Math.abs(v).toString(16);
  return upper ? s.toUpperCase() : s;
}
/** Steps 2-4 of STDLIB.md §9.5 on a digits text: `,`, the sign, then padding to width. */
function canonSpec(text: string, plus: boolean, comma: boolean, zero: boolean, width: number): string {
  const neg = text.startsWith("-");
  let digits = neg ? text.slice(1) : text;
  if (comma && !digits.includes("e")) {
    const dot = digits.indexOf(".");
    digits = (dot < 0 ? digits : digits.slice(0, dot)).replace(/\B(?=(\d{3})+$)/g, ",") + (dot < 0 ? "" : digits.slice(dot));
  }
  const sign = neg && !canonAllZero(digits) ? "-" : plus ? "+" : "";
  const pad = Math.max(width - sign.length - digits.length, 0);
  return zero ? sign + "0".repeat(pad) + digits : " ".repeat(pad) + sign + digits;
}
/** The canonical text of a Duration of ms milliseconds (STDLIB.md §9.3). */
function canonDurationText(ms: number): string {
  if (ms === 0) return "0s";
  let out = ms < 0 ? "-" : "";
  let rest = Math.abs(ms);
  for (const [unit, name] of [[86400000, "d"], [3600000, "h"], [60000, "m"], [1000, "s"], [1, "ms"]] as const) {
    const r = rest % unit;
    const q = (rest - r) / unit;
    rest = r;
    if (q !== 0) out += String(q) + name;
  }
  return out;
}
/** Places the digits d of d × 10^(n − d.length) as Number::toString does (STDLIB.md §9.2). */
function canonLayout(d: string, n: number): string {
  const k = d.length;
  if (k <= n && n <= 21) return d + "0".repeat(n - k);
  if (0 < n && n <= 21) return d.slice(0, n) + "." + d.slice(n);
  if (-6 < n && n <= 0) return "0." + "0".repeat(-n) + d;
  return d[0] + (k > 1 ? "." + d.slice(1) : "") + "e" + (n > 0 ? "+" : "-") + Math.abs(n - 1);
}
function canonCeilDiv(a: bigint, b: bigint): bigint {
  const q = a / b;
  return q * b < a ? q + 1n : q;
}
/** A Float32 value's canonical text: the shortest digits that round to it as binary32, the closest, of two the even (STDLIB.md §9.1, §9.2). */
function canonF32Text(x: number): string {
  if (x === 0) return "0";
  const a = Math.abs(x);
  let e = Math.floor(Math.log2(a));
  if (2 ** e > a) e--;
  else if (2 ** (e + 1) <= a) e++;
  const q = Math.max(e, -126) - 23;
  const m = BigInt(a / 2 ** q); // a = m × 2^q exactly
  const p = BigInt(q - 2);      // a = 4m × 2^p
  const lo = 4n * m - (m === 8388608n && e > -126 ? 1n : 2n);
  const hi = 4n * m + 2n;
  const open = m % 2n === 1n;
  for (let k = Math.floor(Math.log10(a)) + 1; ; k--) { // candidates D × 10^k
    const num = (p >= 0n ? 2n ** p : 1n) * (k < 0 ? 10n ** BigInt(-k) : 1n);
    const den = (p < 0n ? 2n ** -p : 1n) * (k >= 0 ? 10n ** BigInt(k) : 1n);
    let dLo = canonCeilDiv(lo * num, den);
    let dHi = (hi * num) / den;
    if (open && dLo * den === lo * num) dLo++;
    if (open && dHi * den === hi * num) dHi--;
    if (dLo > dHi) continue;
    const f = (4n * m * num) / den;
    const r2 = 2n * (4n * m * num - f * den);
    let d = r2 > den || (r2 === den && f % 2n === 1n) ? f + 1n : f;
    d = d < dLo ? dLo : d > dHi ? dHi : d;
    return (x < 0 ? "-" : "") + canonLayout(d.toString().replace(/0+$/, ""), k + d.toString().length);
  }
}
```
These helpers use no typed arrays: DECISIONS 433-434 require pure top-level constructions. This exact algorithm was verified as `/var/tmp/canon-040-plan/P6/node/f32b.mjs`; the others as `tshelpers.mjs`. The TS text above renames A/B to num/den and takes booleans for the flags; the logic is unchanged.

---


### 10.2 Admitted specs, E9005, helper sizes, stamp

#### Decision
- Admit **every §9.1 canonical text** of String, integers and enums (as today), plus **Float, Float32 (binary32 digits by static type) and Duration**.
- Admit **every §9.5 spec on integers and floats of either width**: `x`/`X`, `.N`, `,`, `+`, width, `0`. That is exactly where the evaluator allows specs; any other type is already E4503 statically.
- The minimal portable set is the whole set:
  - every step after the digits is a text operation;
  - both digit generators are exact by specification;
  - a partial ban would be a ban without a portability reason (DECISIONS 305).
- **E9005 retires**: no trigger remains. "format specs" leaves E9001's list.
- Bool and ref values in templates stay E9001; they are outside item 7.
- `FormatSpec` is emitted only when the spec has `+`, `,` or a width. A bare `.N` is just `FixedText`.

#### Sizes [probe-measured prototypes]
- `canon_runtime.h`: 403 → 555 lines (+152: about 107 text, 10 guards, 6 pragma, 4 `MulFloat`, 11 canary, plus includes and comments).
- `rt.go.txt`: 786 → about 955 (+about 170).
- TS helper block: +about 68 lines, per file, only when used. Existing TS goldens do not change.

#### Stamp and runtimes
- Any `canon_runtime.h` edit gives a new stamp (DECISIONS 436): land all C++ runtime edits in one unit.
- Go `rt` has no stamp.
- TS helpers are private to their file.


### Spec text (S1 applies it, except CONFORMANCE §3's row (lands with GO-TEMPLATES) and the CODEGEN §8.2 listing (lands with TS-TEMPLATES))

**CONFORMANCE §2.2, Templates bullet** (`spec/CONFORMANCE.md:77-78`) becomes:
> - **Templates:** `"…{x}…"` where every `x` is a `String`, an integer, an enum (written by its Canon name), a `Float`, a `Float32` or a `Duration`, written in its canonical text (STDLIB.md §9.1–§9.3; a `Float32` by its static type, with binary32 digits); an integer or a float of either width may carry any format spec of STDLIB.md §9.5. Every step of that text is defined on the exact value, so each target writes the evaluator's bytes (§3).

In the E9001 list (`:86-88`): §4's text of the paragraph holds no "format specs".

**CONFORMANCE §3, template row** (`:173`) becomes:
> | template | concatenation of the text of STDLIB.md §9: integers in decimal, enums by Canon name, `Float` and `Float32` in canonical form (§9.2; binary32 digits for a static `Float32`), `Duration` as a literal (§9.3), format specs as §9.5 | none | `strconv.FormatInt`, `String()`, `rt.FloatText` `Float32Text` `FixedText` `IntText` `HexText` `FormatSpec` `DurationText` | `std::to_string`, `ToName`, `canon::FloatText` `FixedText` `IntText` `HexText` `FormatSpec` `DurationText` | `String(n)`, `<E>Names`, `String(x)`, `canonF32Text` `canonFixed` `canonIntFixed` `canonHex` `canonSpec` `canonDurationText` |

`TestSpecNamesTheRuntime` and `TestRuntimeContractNames` scan `spec/*.md` for `canon::` and `rt.` names, so this row
lands with GO-TEMPLATES, which adds the `rt.` text helpers (CPP-RT-FORMULAS, which adds the `canon::` ones, lands before
it).

**CONFORMANCE §8**: delete the E9005 row (`:473`).

**STDLIB §9.2** (`spec/STDLIB.md:416-417`): after "…closest to `x`" add ", and of two equally close, the even one".

**STDLIB §9.5** (`:459-460`): "Translated functions allow no spec (SPEC §9.4, CONFORMANCE.md §2.2)." becomes "Translated functions allow every spec (CONFORMANCE.md §2.2, §3)."

**SPEC §9.4** (`SPEC.md:1191`) becomes:
> - string templates over `String`, `Int`, enum, `Float`, `Float32` and `Duration` values, with any format spec on integers and floats (STDLIB.md §9.5);

**CODEGEN §8.2**: the listing gains §10.1's TS helpers after `canonF32`, landing verbatim with TS-TEMPLATES.

**ERRORS.md** (in IR-TEMPLATES' commit, not S2: `internal/ir/translate_ops.go:192,196` report `E9005` until IR-TEMPLATES
removes them, §22.2): delete rows `:1462` and `:1474`; in the "Retired numbers" bullet (`:27-30`) add:
> `E9005` (a `Float` or `Duration` in a translated template, admitted by DECISIONS D-FPTEXT)

and add `E9005` to `internal/diag/catalog/constants.go`'s `retiredCodes`, then run diaggen.

**`internal/cli/guide/emit.md:138-140`** (GUIDE's, not S1's): "string templates over `String`, `Int` and enums," becomes:
> string templates over `String`, integers, enums, `Float` and `Duration` (format specs on integers and floats),


### DECISIONS text

- **D-FPTEXT. Floats, Float32 and Durations interpolate in translated templates, with every format spec on integers and floats (CONFORMANCE.md §2.2, §3; STDLIB.md §9.2, §9.5; SPEC §9.4; ERRORS.md E9005 retired; IR `TemplatePart.Spec`, §4 review rule).**
  - Each target writes STDLIB §9's text exactly.
  - The canonical Float is the shortest round-trip digits laid out as ECMAScript Number::toString: Go strconv, C++ `std::to_chars`, TS `String(x)`.
  - A static `Float32` takes binary32 digits: Go bits 32, C++ `to_chars(float)`, TS an exact BigInt search.
  - `.N` rounds the exact binary value, ties away from zero. In Go and C++ that is the correctly rounded fixed form, plus an exact tie test: an odd multiple of 2^-(N+1) rounds its magnitude up. In TS it is `toFixed` below 10^21 and `BigInt` above.
  - `,`, `+`, width and `0` are text steps. A Duration is §9.3's literal. A result whose digits are all zero has no `-`.
  - STDLIB §9.2 gains ECMAScript's even rule for two equally close shortest candidates, which Go and V8 already follow.
  - A C++ Float template needs floating-point `std::to_chars`.
  - Reason: ADR-0025 item 7. P6 matched the evaluator on 130,797 floats × 9 decimals, 2.5 million float32 values and 1 million random specs in all three targets.

S1 writes D-FPTEXT as DECISIONS.md writes its items (`NNN. **…**`, five-space hanging indent), its bullets joined into
prose.

### Units

| Unit | Packages and files (exclusive) | Tier | Size | After |
|---|---|---|---|---|
| IR-TEMPLATES | `internal/ir` (`tables.go` `templateKinds`, `translate_ops.go` `interpolated`, the new `ir.FormatSpec` and `TemplatePart.Spec` (frozen §4.5, review rule), findings and translate txtars); retires `E9005` (below) | opus | S-M | IR-MATH (same translator files) |
| GO-TEMPLATES | `internal/gen/go` (the `rt.go.txt` text helpers, `stringOf` at `pure_expr.go:312`, a differential test in a temporary module; CONFORMANCE §3's template row in the same commit) | sonnet | M | IR-TEMPLATES, GO-MATH |
| CPP-TEMPLATES | `internal/gen/cpp` (`stringOf` at `translate.go:355`, the canary call in `conformance.go`, the conformance matrix; 6 conformance goldens) | sonnet, opus review | M | IR-TEMPLATES, CPP-MATH, TESTKIT-CXX |
| TS-TEMPLATES | `internal/gen/ts` (the helper block = the CODEGEN §8.2 listing, `interpolation` at `tr.go:315`, a differential test through tsc and node; granted the `tsHelpers` line of `internal/ir/constants_tables.go`: §10.1's names are reserved in the commit that adds their units) | sonnet | M | IR-TEMPLATES, TS-BIG |

The `E9005` retirement lands with IR-TEMPLATES: it removes the reports at `internal/ir/translate_ops.go:189-197` and the
`untemplated` table (`tables.go:46`), deletes `findings/E9005_1.txtar` and regenerates `refusals.txtar` without its
`E9005` lines; the orchestrator writes ERRORS.md and runs diaggen in its commit; the operator at
`internal/testkit/progen/ops_emit_test.go:60` is deleted there (granted). The research's float-template example merges
into EX-FORMULAS (§13). The guide lines go to GUIDE (§22.4).

### Tests

- Differential tests of each target's helpers against `types.FloatText` / `std.Format` over a seeded corpus: 10–50 k values plus the edge list (±0, subnormals, power-of-2 and power-of-10 neighbours, 1e21 and 1e−7, exact ties for every N) in GO-TEMPLATES, CPP-TEMPLATES and TS-TEMPLATES. Every new template kind and spec gets an IR translate txtar and a golden.
- Rule ids: CONFORMANCE §2.2, §3, §5 (CNF-03), §7.2; STDLIB §9.1–§9.3, §9.5.
- Every new template kind and spec gets an `internal/ir/testdata/translate` case and a golden; `E9005_1.txtar` is
  deleted and `translate/refusals.txtar` loses its `E9005` lines (IR-TEMPLATES regenerates).

### Sovereign impact

No translated `Float` template exists in Sovereign today, so no output changes. A C++ consumer that adopts one needs
floating `std::to_chars` (libstdc++ ≥ 11, libc++ ≥ 14, MSVC ≥ 19.24), which `canon_runtime.h` checks with a
`static_assert` naming the way out.

## 11. `bigint` in translated TypeScript; integer literals TypeScript cannot hold (DECISIONS D-TSBIGFN, D-TSLIT; amends 279, 414)

ADR-0025 item 8, and an existing bug found while probing a question §5's research raised.

### 11.1 `@ts(bigint)` on an export fn (D-TSBIGFN)

#### Facts
- `@ts(bigint)` is allowed only at FD (GRAMMAR.md:1269; `syntax/annot_catalog.go:83`, `siteField`).
  - The checker refuses a field with no integer position with E1118 (`check/fields.go:81-90`, DECISIONS 279(a)).
  - GRAMMAR §8.1 has **no annotation position on a fn parameter or result** (positions: TL, TH, FD, EM, VC, TE, MB) [reading].
- A translated fn reading a bigint field is E9006 `read` (`ir/translate_read.go:114-117`; CONFORMANCE.md:53 and :212) [reading].
- DECISIONS 279(d): "a fn result cannot carry @ts(bigint), so its finding (variant `result`) names the fn".
  - E8101 `result` (ERRORS.md:1426) therefore has **no way out**, contrary to DECISIONS 305 [reading].
- TS mode is a boolean per frame. The checks sit at:
  - `fr.ts = r.fr.ts && runtimeInput(obj)` (`call.go:181`);
  - parameters at `call.go:165`;
  - reads in `tsmode.go:34-49`;
  - operations at `ops.go:126`;
  - builtin results at `stdhost.go:30`;
  - a result returned from a non-TS frame at `call.go:153-154` [reading].
- **Sovereign:** 0 uses of `@ts(bigint)` in Resource. The only one in the tree is `examples/features/ts/ts.canon:41` [probe].

#### Decision (D-TSBIGFN; amends 279(d) and 414)

*Scope of the annotation*
- `@ts(bigint)` is also allowed in position **TL** (on an `export fn`) and **MB** (on an export fn method).
- Meaning: in TypeScript, every integer and `Duration` position of the fn's parameters and result is a `bigint` (a Duration as bigint milliseconds).
- It applies to **every kind**:
  - precomputed results and lookup cells are written as `…n` literals, with no E8101;
  - a lookup's integer parameters (P3's refined-Int domains) are `bigint`, indexed with `Number(x - lo)` after the range check;
  - a translated body computes every integer and `Duration` as a `bigint`.
- Go and C++ are unchanged.
- On a non-export fn, or a package-level fn whose parameters and result hold no integer or Duration position, it is E1118, judged by the checker; on any other top-level declaration it is `E1118` (`TopLevelDeclaration`).
- Rejected:
  - per-parameter and per-result annotations: new grammar positions, plus a per-value number/bigint inference duplicated in eval's TS mode and in gen/ts;
  - deriving bigint from types (UInt64, refinements): changes existing signatures;
  - automatic bigint when a body reads a bigint field: a body read would silently change the signature.

*Arithmetic inside a bigint fn*
- Int's semantics through `…Big` helpers:
  - E4101 by comparison with the int64 range;
  - E4102;
  - E4103 (`canonToIntBig`, then `BigInt(Math.trunc(f))`);
  - E4108;
  - E4109;
  - E3201 and E3204 checks with bigint bounds;
  - never E8303.
- Native operators where exact: comparisons, `&`, `|`, `^` and `~` on bigints.
- `Float(i)` is `Number(i)`: round to nearest, ties to even, the same as Go's `float64(int64)`.
- Templates use `String(x)`: decimal, no `n`.
- `min`/`max` need helpers, because `Math.min` throws on bigints.
- Literals are written `5n`.

*Mixing.* Values cross only at the fn's edges:
- **Number into bigint**, as `BigInt(x)`, exact because number integers are safe:
  - reads of number fields of `self` (an optional one through `canonBigOf`);
  - results of number translated fns;
  - results of lookup or precomputed fns without `@ts(bigint)`.
- **Bigint into number**, through `canonNum(x) = canonInt(Number(x))`, which raises E8303:
  - arguments passed to number fns;
  - a bigint fn's result returned to a number caller.

*Entry and exit*
- Entry follows DECISIONS 311's order, per parameter:
  - a sized type or Duration range: E3201;
  - plain `Int` is checked against the int64 range: E3201, new text `value does not fit Int`;
  - then the range refinement: E3204.
- The exit checks are the same, with bigint bounds.

*TS mode (evaluator)*
- The frame representation becomes off, number or bigint.
  - The root of a vector takes the fn's flag (`vector.go:51`).
  - A callee frame takes its own flag (`call.go:181`).
- Number frames are checked as today.
- Bigint frames skip parameter, read, operation and builtin-result E8303 checks.
- Crossings are checked:
  - entering a number frame checks its integer arguments (today's `storeArgs`);
  - returning into a number frame from any non-number frame checks the integer result (generalizes `call.go:153`).

*Vectors*
- Candidates are unchanged. The INT64 limits now really run in TS instead of being E8303.
- The TS test file writes a bigint fn's integer and Duration inputs and expectations as exact bigint literals (`-9223372036854775808n`), with `bigint` tuple types. `Object.is` compares bigints by value.

*Diagnostics*
- E9006 `read` drops the bigint mention. The new variant `bigintRead` names the way out.
- E8101 `result` gets a way out. The new variant `literal` is §11.2's (D-TSLIT).

#### Code
- `syntax`: `annot_catalog.go:83`, sites += fn and method (1-2 lines).
- `check`: judge the fn site (about 20 lines, next to `tsBigint`).
- `ir`:
  - `ExportFn.BigInt bool` (frozen §4.5, additive) set from the annotation;
  - `translate_read.go` allows the read when `BigInt`, else `E9006.AtBigintRead`;
  - `rules_safeints.go` skips results of BigInt fns.
- `eval`: `tsmode.go`, `call.go`, `ops.go`, `stdhost.go`, `vector.go`; the rep enum (about 50 lines).
- `gen/ts`, rep-aware throughout:
  - `tr.go`: literals, helper choice, conversions;
  - `translated.go`: `pureType`, `readExpr` conversions, exit checks;
  - `conformance.go`: tuple types, `n` literals;
  - `fns.go`, `records.go` and the decoders: bigint results;
  - about 22 helper units, each name reserved in `internal/ir/constants_tables.go:33`'s `tsHelpers` in the same commit
    (TS-BIG, granted that line; `TestHelperNamesAreStageEs`).

  Size L.

#### Spec text
- **GRAMMAR §8.3 row:** `| @ts(bigint) | flag | FD (a field with an integer position outside a ref: the integer, list elements, map keys and values, optional contents; DECISIONS 279); TL and MB on an export fn (D-TSBIGFN) | CODEGEN.md §4.1, §5.10 (SPEC §15.4) |`
- **CODEGEN §4.1,** new paragraph: "`@ts(bigint)` on an `export fn` makes every integer and `Duration` position of its parameters and result a TypeScript `bigint` (a `Duration` in milliseconds), whatever kind the build gives it: a precomputed result and a lookup's cells are `bigint` literals, a lookup's integer parameters `bigint`, and a translated body computes every integer and `Duration` as a `bigint` (CONFORMANCE.md §4). Go and C++ are unchanged. On a fn that is not an `export fn`, or a package-level one whose parameters and result hold no integer or `Duration` position, it is `E1118`; on any other top-level declaration it is `E1118` (`TopLevelDeclaration`)."
- **CODEGEN §4.1 E8101 sentence:** "…precomputed export fn results, finite-parameter lookup tables and the integer literals of a translated body (D-TSLIT); the results and literals of a fn with `@ts(bigint)` are `bigint`s and have none, and a finding of one without it names the fn and that way out; …" This replaces "a fn result cannot carry @ts(bigint)".
- **CONFORMANCE §2.1** E9006 sentence: "…; a ref field read through `self` is passed as a parameter instead, and a `@ts(bigint)` field is read by a function with `@ts(bigint)` (§4)."
- **CONFORMANCE §4.** Replace line 212 with: "**`@ts(bigint)` functions** (CODEGEN.md §4.1). A translated function with `@ts(bigint)` computes every integer and `Duration` as a `bigint` with the other targets' semantics: overflow is `E4101` (the `…Big` helpers compare with the `Int` range), never `E8303`. Values cross between the two forms only at its edges: an integer read from a number field of `self`, a number function's result, a lookup or precomputed result without `@ts(bigint)` enter as `BigInt(x)`, exact since a number integer is safe; an integer passed to a number function, or a bigint function's result returned to a number caller, leaves through `canonNum` (`E8303` unless safe). Its parameters are checked on entry against their sized type or `Duration` range, plain `Int` against the `Int` range (`E3201`), then their refinement (`E3204`). In TS mode the evaluator runs such a function with no `E8303` check of its own and checks only these crossings. Its TS test file writes integer and `Duration` inputs and expectations as exact `bigint` literals (`-9223372036854775808n`)."
- **SPEC:** line 876 row: `| @ts(bigint) | integer field, or export fn | emitted as a TypeScript bigint (§15.4) |`. §15.4 line 1830 adds "…; on an `export fn` it makes the fn's integers `bigint` (CODEGEN.md §4.1)". §9.4 is unchanged.
- **CODEGEN §5.10** translated paragraph: "A translated fn with `@ts(bigint)` takes and returns its integers and `Duration`s as TypeScript `bigint`s (§4.1)."

#### Diagnostics
- `| E9006 | read | param:Name, fn:Name, typ:Type | {fn} reads {param} of type {typ}: a translated function reads Bool, integers, Float, Float32, String, Duration, enums, lists of these and variants through self and its record parameters, never a ref, a map or a list of records; pass the value the body needs as a parameter |` (one text with §5's row)
- `| E9006 | bigintRead | param:Name, fn:Name | {fn} reads {param}, a @ts(bigint) field: add @ts(bigint) to {fn}, so that TypeScript computes its integers as bigints |`
- `| E8101 | result | value:Value, fn:Name | {value} does not fit a TypeScript number; add @ts(bigint) to {fn} |`, written by the orchestrator in TS-BIG's commit, not S2 (it names the way out TS-BIG adds; the commit regenerates `internal/gen/ts/testdata/findings/E8101_3.txtar`)
- Runtime text: `| E3201 | value does not fit Int |`
- E1118: its message is unchanged. The meaning column adds "and on an export fn (D-TSBIGFN)".

#### Tests
- **eval `TestVectorBigintFrames`** (cites CONFORMANCE §4):
  - a bigint fn's TS expectation equals the int64 one at MAX inputs;
  - a call into a number fn with an unsafe argument gives E8303;
  - a number caller receiving an unsafe bigint result gives E8303.

  Fails first: E8303 is expected today.
- **ir:**
  - `findings/E9006_<n>.txtar` (`bigintRead`);
  - `TestExportFnBigInt`: the flag is set, and E8101 `result` is skipped for a bigint precomputed fn.
- **check:** `findings/E1118_<n>.txtar` (a non-export fn; a package fn with no integer position).
- **gen/ts:** the example's bigint fn compiles and its vectors pass under node.

---


### 11.2 An integer literal outside ±(2^53−1) in a translated body is refused where TypeScript would round it (D-TSLIT)

#### Facts [probe]
- I built a scratch package with canon 0.3.0 (`/var/tmp/canon-040-plan/P4/litprobe/lit/lit.canon`): `return 9007199254740993`, `x + 9007199254740993`, `x - …`, `max(x, …)`, `"{9007199254740993} {x}"`, `x < …`, and a let-bound literal, with a `ts` emit.
- **0 errors, 0 warnings:** check and ir refuse nothing.
- gen/ts writes the literal as its nearest double (`return 9007199254740992;`, `canonAdd(x, 9007199254740992)`, `Math.max(x, 9007199254740992)`, `String(9007199254740992)`).
- `node --test` on the generated conformance test: 7 tests, 3 pass, 4 fail.
  - **Silent wrong results:** `bigLit` and `bigLet` pass, yet TS returns 9007199254740992 while Go and C++ return 9007199254740993. The expectation 9007199254740993 is written as the same double, so the test cannot tell.
  - **Failures:**
    - `bigAdd(-2)`: TS gives 9007199254740990, canon says …991;
    - `bigNeg(2)`: the mirror case;
    - `bigMax(-1)`: TS returns 9007199254740992 with no code, canon expects E8303, because TS mode checks builtin results while `Math.max` checks nothing;
    - `bigText(1)`: TS gives "9007199254740992 1", canon "…993 1".
  - `bigLess` passes: comparisons are harmless.
- **Cause:**
  - CONFORMANCE §4's TS mode checks parameters, reads and operation results, but a literal is none of these;
  - gen/ts writes integers through their double;
  - E8101 covers data, not body literals.
- **Sovereign:** none. Resource holds 7 integer literals beyond 2^53−1, all in refinement bounds, tests, a doc comment, a string, or a `local fn` (`telemetry/vocabularies/game.canon:65`) [probe].

#### Decision (D-TSLIT; an E8101 extension)

 An `Int` literal of a translated body outside ±(2^53−1) is E8101 `literal` at the literal, reported by ir's translator once per literal, in a package with a `ts` emit. Exceptions:
- the fn has `@ts(bigint)`, whose literals are written `…n`;
- the literal is an operand of `==`, `!=`, `<`, `<=`, `>` or `>=` whose other operand is not such a literal. A TS value is always safe, so the rounded literal keeps the answer. Two literals compared with each other are not exempt: 9007199254740993 == 9007199254740992 is true in TS.

Refinement bounds of parameters and results are not body literals; they are harmless for the same reason.

Rejected:
- TS mode checking literals plus `canonInt(literal)`: it fails at run time on every call that reaches the literal, including harmless bounds, instead of at build;
- a flow analysis of which literals reach a result: more machinery and harder for agents to predict.

The way out is item 8, so it lands in IR-MATH, with item 8 in the same release. No Sovereign source is affected.

#### Spec text
- **CONFORMANCE §4,** new bullet: "- an `Int` literal of the body outside ±(2⁵³−1) is refused in a package with a `ts` emit (`E8101` `literal`, CODEGEN.md §4.1), unless the function has `@ts(bigint)` or the literal is an operand of a comparison whose other operand is not such a literal: TypeScript would read it as its nearest double, and an expectation written as that double cannot tell (D-TSLIT);"
- **CODEGEN §4.1:** the E8101 sentence as in 11.1.
- **ERRORS:** `| E8101 | literal | value:Value, fn:Name | {value} does not fit a TypeScript number, which would round it, in translated function {fn}; add @ts(bigint) to {fn}, so that TypeScript computes its integers as bigints |`

**Tests.** ir `findings/E8101_<n>.txtar` covers:
- a returned literal;
- an operand;
- `-9007199254740992`;
- no finding without a ts emit;
- no finding in a `@ts(bigint)` fn;
- no finding for `x < 9007199254740993`.

Fails first: no finding today.

This is an existing bug (a translated function's TypeScript result differs from the evaluator's), so it is fixed in
v0.4 under §0's bar, and its way out (11.1) lands in the same release.

### DECISIONS text

> D-TSBIGFN. **`@ts(bigint)` on an export fn (GRAMMAR.md §8.3; CONFORMANCE.md §2.1, §4; CODEGEN.md §4.1, §5.10, §8.2; amends 279(d), 414).** `@ts(bigint)` may annotate an `export fn` (positions TL and MB): in TypeScript its integer and `Duration` parameters and result are `bigint`, and its translated body computes every integer and `Duration` as a `bigint` with `Int`'s semantics (`E4101` on overflow, never `E8303`). A value crossing to or from code that holds numbers is converted at the function's edges (`BigInt(x)` in; `canonNum`, with `E8303`, out). It applies whatever class D-ONE-RULE gives the function. A `self` read of a `@ts(bigint)` field is allowed in such a function and `E9006` `bigintRead` elsewhere. Conformance writes its TypeScript vectors with `n` literals. Reason: money, ids and timestamps past 2^53 need exact integers in TypeScript; fields have had `@ts(bigint)` since 278, and `E8101` `result` had no way out (305).

> D-TSLIT. **An integer literal TypeScript cannot hold is refused in a translated body (CONFORMANCE.md §4; CODEGEN.md §4.1; ERRORS.md E8101).** In a package with a `ts` emit, an `Int` literal of a translated body outside ±(2^53−1) is `E8101` `literal`, unless its function has `@ts(bigint)` (whose literals are written `…n`) or the literal is an operand of `==`, `!=`, `<`, `<=`, `>` or `>=` whose other operand is not such a literal (a TypeScript value is always safe, so the rounded literal keeps the answer). Reason: v0.3 wrote such a literal as its nearest double, so `return 9007199254740993` returned `9007199254740992` in TypeScript while Go and C++ returned the right value, and the generated test, whose expectation was written as the same double, could not tell.

### Units

SYN-TSBIGFN, EVAL-TSBIG, IR-MATH (it carries D-TSLIT's finding), TS-BIG (§9.6).

### Sovereign impact

0 `@ts(bigint)` users and 0 unsafe literals in any translated body (7 literals beyond 2^53−1 exist in Resource, all in
refinement bounds, tests, a doc comment, a string or a `local fn`): nothing changes.

## 12. Conformance for v0.4: bounded vectors, a C++ table that compiles at scale, operation edges, every example run in three targets, and a differential formula fuzzer (DECISIONS D-VECCAP, D-CPPCONFTABLE, D-OPEDGES, D-CONFRUN, D-FUZZFORMULAS; amends 200, 206)

The research measured conformance end to end on canon 0.3.0 (`/var/tmp/canon-040-plan/P7/scale/`, a cap prototype in
`src/`) and designed what v0.4's constructs need. Two v0.3 bugs came out of it: unbounded vectors, and a C++ table that
clang cannot compile past about 56,600 rows.

### 12.1 Conformance today, end to end

#### Facts

**Selection** [reading]:
- `build` stage E calls `conform.Fill` in both check and build (`internal/build/pipeline.go:355,362`).
- `Fill` (`internal/conform/conform.go:47`) skips packages without a go/cpp/ts emit. It runs the package's tests once on a fresh throwaway evaluator (`conformer.TestCalls`, `internal/build/conformer.go:24`, via `eval.TestCalls`, `internal/eval/testcalls.go:30`) and keeps the calls of translated fns.
- Per fn, `fill` (`internal/conform/vectors.go:38`) works as follows:
  - E9008 when a method has no calls (`vectors.go:49`);
  - receivers are projected on `fn.Reads` (`project.go:13`);
  - `selectVectors` (`vectors.go:117`) puts test vectors first, then each receiver's generated vectors, deduplicated by `keyOf` (`keys.go:14`). `keyOf` covers only scalars, none and case kinds.
- Candidates come from `candidates.go:12`:
  - integers and Duration: `intCandidates` `:44`, seeds `{0,1,−1}` plus the type limits, refinement bounds ±1, receiver values ±1;
  - floats: `floatCandidates` `:117`, `{0,−0,±1,±0.5,±1e300,±max}`, bounds by `Nextafter` (DECISIONS 204), rounded to binary32 for `Float32`;
  - Bool, enums (every member), String (`""` plus test args).
  - **Every distinct test argument becomes a candidate, without limit.**
- `combine` (`combine.go:6`) keeps the product whole up to 256 (`maxProduct`, `constants.go:16`) and goes pairwise otherwise. **With two parameters, pairwise equals the full product.**

**Expectations** [reading]:
- `expect.go:41` evaluates each vector on a child of stage A's evaluator (`eval.Vector`, `internal/eval/vector.go:40`), capped at 1,000,000 steps (`stepCap`, `constants.go:14`) plus the call-depth limit.
- A second evaluation in TS mode runs only when the package has a ts emit (`conform.go:76`).
- Each cut vector is its own E9009 (`expect.go:69`), and a cut fn keeps no vectors.

**Emission** [reading]:
- **Go:** `internal/gen/go/conformance.go:36`, template `text/conformance.txt`. One `Test<T><Fn>Conformance` per fn, a struct table, `canonCatch`; Float results compare with `Float64bits`, everything else with `!=` (`conformance.txt:35`).
- **C++:** `internal/gen/cpp/conformance.go:40`. A `constexpr` array per fn (`arrayOpenFormat`, `constants.go:358`) whose code member is `std::string_view` (`codeFieldLine`, `:357`); String inputs are `std::string_view` too. `Run<P>Conformance()` counts failures, with `memcmp` for Float. An internal error is raised if a fn has no vectors (`conformance.go:98`).
- **TS:** `internal/gen/ts/conformance.go:21`, `testFormat` at `constants.go:321-337`: `node:test`, `Object.is`, the TS expectations.

**What `make check` runs** [reading]:
- `Makefile:31-33` exports `CANON_REQUIRE_CXX=1` and `CANON_REQUIRE_TS=1`.
- **Go:**
  - `goldens-vet` (`Makefile:56-74`) runs `go vet` and `go test -race` on golden modules that have a `go.mod`. Among examples with conformance, only pipeline's (`potions_conformance_test.go`) runs.
  - `internal/gen/go` fixture modules (`golden_test.go:190`).
  - progen `TestTyped`, 3 cases in short mode.
- **C++:** compiled with g++ and the clang++ libc++ wrapper, flags `cxx.Flags` = `-std=c++17 -Wall -Wextra -Wpedantic -Werror -ffp-contract=off -O1` (`internal/testkit/cxx/constants.go:54`), in two modes, with and without exceptions (`:57`):
  - **only** the pipeline example (`TestPipelineCppCompiles`, `internal/testkit/golden/cpp_test.go:111`);
  - the `internal/gen/cpp` fixtures (calls, baked, constructs, imports).
  - **No other example's C++ conformance is compiled or run, and nothing runs at -O2.**
- **TS:** `TestGoldensConformance` (`internal/gen/ts/toolchain_test.go:107`) compiles every example `.ts` golden with tsc 5.0.4 and runs every `*.test.js` with node (`features/ts` is included); `TestCasesConformance` (`:173`) does the same for the fixtures.

**Consumers** [probe/reading]:
- **Go services:** `go test ./...` runs their `_conformance_test.go` files.
- **TS:** only monitoring runs its files (`services/monitoring/web/package.json:19` `test:canon`, `Makefile:83`). Admin's and website's TS conformance files are never run.
- **Source:** never compiles or runs a C++ conformance file. None appears in `cmake/sources/*.cmake`.
- **realdata-compile:** compiles every `*.gen.cpp`, conformance included, with `-c` only at clang -O3, and type-checks TS (`tools/realdata-compile.sh:7-9`). It never runs a vector.

#### Problems found [probe]

Scale probe, a translated fn plus N captured `expect` calls, with emits go, cpp and ts:

| Probe (v0.3.0) | Captured calls | Receivers | Vectors | check | test | build | File per target |
|---|---|---|---|---|---|---|---|
| A1k | 1,000 | 0 | 22,368 | 0.74 s | 0.77 s | 1.61 s | ~0.8 MB |
| A5k | 5,000 | 0 | **110,020** | 3.33 s / 137 MB | 3.08 s | 6.92 s / 250 MB | **~4 MB** |
| B5k | 5,000 | 200 | 100,800 | 2.87 s | 2.82 s | 5.88 s | ~3.7 MB |

Compiling and running A5k's conformance files:

| Target | Result |
|---|---|
| go test | 3.7 s / 283 MB |
| g++ -O2 | 5.4 s / 604 MB |
| **clang++ -O2** | **fails** after 36 s: constexpr step limit in `char_traits::length` from `string_view("")`, around element 56,580 |
| tsc 5.0 | 3.0–7.2 s / 648 MB |
| node | 0.3–0.9 s, all pass |

Where the time goes (A5k, v0.3.0):

| Variant | check | test |
|---|---|---|
| no emit | 0.06 s | 0.13 s |
| go only | 1.32 s | 1.38 s |
| ts only (two evaluations per vector) | 2.33 s | 2.20 s |

**So the cost of `check` and `test` is vector computation, and `canon test` pays it again through its second check (DECISIONS 449, 515).**


### 12.2 Bounded vectors and the C++ table shape (D-VECCAP, D-CPPCONFTABLE)

- **Test values.** A parameter's test values are its distinct test arguments, sorted as §6.2's step 2 sorts; past 16,
  keep the values at positions ⌊i·(d−1)/15⌋ for i = 0..15. Every test call still gives its own vector.
- **Generated vectors** are capped at 4,096 per function, all tuples together (a tuple is a receiver and the structured
  arguments, §5.9): each tuple's combined vectors are appended in order and the rest dropped once 4,096 are kept; test
  vectors and fusion vectors are not counted and are always kept.
- [probe] 5,000 captured calls: 110,020 vectors today (about 4 MB per target; clang cannot compile the C++ file), 5,756
  with the caps; `canon check` 0.47 s instead of 3.33 s.
- **The C++ table** holds only members that initialize as constants at no cost: integers, `double`, `float`, `bool`,
  enum members, `const char*` for the expected code, a `String` input or an expected `String` as a `const char*` and its
  byte length, an optional input as a presence `bool` and its value, a list input as the offset and length of its
  elements in a per-input `constexpr` pool `k<Fn><Input>Pool`; the loop builds each view and list before the call. 110,020 rows compile in 2.6 s (g++) and 3.8 s (clang) at `-O2`.

### Measurements with the caps [probe]

| Probe | Vectors | check | test | build | C++ file | go test | g++ -O2 | clang++ -O2 | tsc5 | node |
|---|---|---|---|---|---|---|---|---|---|---|
| A5k | 5,756 | 0.47 s / 49 MB | 0.48 s | 0.64 s | 209 KB | 0.27 s | 0.70 s | 0.90 s | 1.32 s / 395 MB | 0.09 s, all pass |
| B5k | 8,640 | 0.38 s | 0.40 s | 0.75 s | 321 KB | 0.37 s | 0.85 s | 1.02 s | 1.22 s | 0.13 s, all pass |

C++ table variants at 110,020 rows:

| Variant | g++ -O2 | clang++ -O2 |
|---|---|---|
| `constexpr` + `string_view` (v0.3) | 5.4 s | FAIL |
| `const` + `string_view` | more than 240 s, stopped | 35.8 s |
| `constexpr` + `string_view{p, n}` | 2.6 s | 45.2 s |
| **`constexpr` + `const char*`** | **2.6 s** | **3.8 s** |

---

### 12.3 Candidates for v0.4's constructs; operation edges and fusion vectors (D-OPEDGES)

#### Decisions: candidate rules

Changes to CONFORMANCE §6.2:
- **Test values.** A parameter's test values are its distinct test arguments, sorted as step 2 sorts. When there are more than 16, keep those at positions ⌊i·(d−1)/15⌋ for i = 0..15.
  - [probe] My prototype (`src/internal/conform/caps.go`, plus a hook in `candidates.go` and one in `vectors.go`) passes `go test ./internal/conform/`.
  - It gives A5k 5,756 vectors and B5k 8,640: 4,544 distinct test vectors plus 4,096 generated.
- **Floats.** Add the seeds ±0.1: every current seed is dyadic, so many operations are exact and hide a missing rounding.
- **`T?`:** `none` plus the candidates of T.
- **Record parameter:** §5.9's tuples (D-STRUCTVEC); no candidates; no test value is `E9008` `param`. Records are never
  synthesized (their checks and `where` clauses cannot be generated soundly), and a structured parameter gets no entry
  check, trusted like `self`.
- **`[T]` (P2):**
  - `[]`, the test values;
  - every member once for an enum T, `[false, true]` for Bool;
  - `[lo, lo]` and `[hi, hi]` for numeric T (they trip accumulator overflow);
  - for each finite length bound b, lists of b−1, b and b+1 elements of T's zero, clamped into T's refinement.
  - A list of records is `E9006` (D-LISTPARAM), so it has no candidates.
- **Keys (§6.4):** a list's key is its length plus its elements' keys; a projection's key is its read values' keys. `none` has its own key.

**§6.2.1 Operation edges.** They are triggered at function level by a walk of the body. This needs an exported `ir.Inspect`: today `pexprChildren` is unexported, at `internal/ir/goplan_pureuse.go:100`.

| Body contains | Added to | Values |
|---|---|---|
| a bit builtin (P6) | every integer parameter | −2³², −2³¹−1, −2³¹, 2³¹−1, 2³¹, 2³²−1, 2³², and 31, 32, 63, 64 (shift counts; JS 32-bit traps) |
| `Float(i)` / `Float32(i)` on an integer | every integer parameter | ±(2²⁴+1), ±(2⁵³+1) |
| Float32 arithmetic (P5) | every Float32 parameter | ±1.401298464324817e−45, ±1.1754943508222875e−38, ±16777216, ±16777218, ±0.3333333432674408 |
| `pow` with an Int exponent (P4) | every integer parameter | 2, 3 |
| `sqrt` (P4) | every Float parameter | 2.0 |
| a Float interpolated in a template (P9a) | every Float/Float32 parameter | ±0.125, ±2.5, ±2.675, ±1e−6, ±1e−7, ±1e21, ±1.5e21, ±999999999999999900000 |

Values outside [lo, hi] are dropped by step 1, as now. The research's row for a table read by an integer key is not
taken: §6's key candidates (CONFORMANCE §6.2's rows) cover it (D-KEYREAD). The final text is the Spec text block below.

**§6.3.1 Fusion vectors (P10's contract, made testable).**
- **Pattern:** each `x*y+z`, `z+x*y`, `x*y−z` or `z−x*y` on Float or Float32 operands where x, y and z are declared parameters.
- **Values:** x = y = s, and z = −t for `+` or +t for `−`.
  - binary64: s = 1+2⁻³⁰, t = 1+2⁻²⁹;
  - binary32: s = 1+2⁻¹³, t = 1+2⁻¹².
- **Other parameters** take their values from the first test vector, or else the candidate closest to 0 (or the first member, `false`, `""`).
- **Not capped.**
- [probe] It detects contraction, x87 extended precision and a missing per-operation binary32 rounding:

| Build | Fusion result |
|---|---|
| g++ default / `-ffp-contract=fast`, `-mfma` | 1.49e−8 / 8.67e−19 |
| clang++ default / `on`, `-mfma` | same |
| `-ffp-contract=off` | 0 |
| Go `GOAMD64=v3`, today's `rt` helpers | 8.67e−19 |
| Go, `float64(a*b)` | 0 |

**§6.3 cap.** Generated vectors are added in tuple order (§6.1) until 4,096 are kept. Test vectors and fusion vectors are always kept.

#### Other constructs

| Construct | What conformance needs |
|---|---|
| Loops (P1) | Nothing new. Assumption A-LOOP: bounds are static (constant, refined, or a list parameter). The 1,000,000-step cap per vector stays. E9009 names the inputs and the way out (narrow the bound's range). |
| Recursion (P1) | If P1 refuses translated recursion, drop E9009 `depth`. |
| `match` | Enum parameters already take every member, retired ones included. A **requirement for P1**: a read under a variant arm must project to `none` for a receiver of another case. Today `project.go` would return `ErrUnsupported`. |
| Float32 (P5) | Assumption A-F32: pure types become float32 / `float`, and `number` holding binary32. Go compares with `math.Float32bits` and C++ with `memcmp` of `float`. Literals: Go and C++ write the shortest binary32 round-trip decimal (C++ with `f`), TS the shortest binary64 one. Note for P5: a decimal literal in a Float32 context must round directly to binary32, not through binary64. |
| bigint (P8) | TS rows write `123n` with type `bigint`. TS mode exempts bigint values from E8303. |
| Templates (P9a) | The result is a string from the evaluator; comparison is exact. |
| Tables (P3) | Assumption A-TBL: a translated table read is admitted only where the table is baked in every code emit. A data-mode conformance test would have to load the data file. |

Record and list values in test files:
- **Records:** never as literals. Their paths become columns, as receiver reads do today.
- **Lists:**
  - Go: `[]int64{…}`, or P2's pure type;
  - C++: a per-input `constexpr` pool `k<Fn><Input>Pool` plus (offset, length) columns, and the loop builds the list;
  - TS: `[…]` typed `Parameters<typeof f>[i]`.
- **Record results** (if P2 admits them):
  - Go: the want comes from the make hook; a generated `canonSame` compares fields, floats bitwise;
  - C++: the want's fields as columns, compared through getters;
  - TS: `assert.deepStrictEqual`, which compares primitives with SameValue, so −0 differs from +0.

#### Code
- `internal/conform`, new file `caps.go` (~70 lines): `testValues`, `compareValue`, `maxTestValues`, `maxGenerated`.
- New file `edges.go` (~200 lines): `edges(fn)`, `fusion(fn)`.
- `candidates.go`: structured candidates (~120 lines). `keys.go`: List and projection keys (~40). `vectors.go`: the cap and `supported()` (~30). `project.go`: case-absent reads (~20).
- Generator writers per type ride with P2, P5 and P8's units in `gen/{go,cpp,ts}/conformance.go`.

---


**This ADR's reconciliations:**
- **Lists.** §5's D-LISTPARAM and this section's `[T]` row are one rule, CONFORMANCE §6.2's: the test lists, `[]`, the
  singletons of the element's candidates (so every member of an enum, `[false]` and `[true]`), `[false, true]` for
  `Bool`, `[lo, lo]` and `[hi, hi]` for a numeric element (they trip an accumulator's overflow), and, for each finite
  bound `b` of the element-count refinement, lists of `b − 1`, `b` and `b + 1` copies of the element's zero clamped into
  its refinement (negative lengths dropped); a list of records is `E9006`, so it has none. Lists sort by length, then
  element by element, and deduplicate by elements (floats by bits). D-LISTPARAM's candidate sentence names this row.
- **E9008's variants** are `receiver` (the existing text) and `param` (this section's arguments `fn, param, typ, pkg` and
  text), one rule with §5's D-STRUCTVEC; its CONFORMANCE §8 trigger is §5's.
- **Structured inputs** are §5.9's tuples (D-STRUCTVEC): every distinct projection a test call gives is kept, with no cap
  of 16; the cap of 16 applies to a non-structured parameter's test values only.
- **Test-file forms** are CONFORMANCE §7.2's text below (Go lists `rt.MakeList([]T{…})`; a record result compared field
  by field through its getters, never a `canonSame` or `assert.deepStrictEqual`).
- **Fusion vectors** are a detector, not the defence (§3.3).
- **Recursion is refused** (§4.6), so `E9009`'s `depth` variant stays only for a lookup or precomputed method that nests
  past the depth limit inside a vector; its way out says so.
- **Pass names.** The research guessed other passes' numbering; its "P10's `float64()` fix" is §3's GO-FMA, "P6 bits" is
  §9, "P8 bigint" is §11, "P9a templates" is §10.

### 12.4 Every example's conformance runs in all three targets in `make check` (D-CONFRUN)

- Go: every example's conformance with `go test -race`, also built with `GOAMD64=v3` (skipped when the CPU lacks v3).
- C++: a generic runner links every example's `Run<P>Conformance` with g++ and clang++ at `-O2 -march=x86-64-v3`, at each
  compiler's **default** contraction and with Clang also at `-ffp-contract=fast` (§3's TESTKIT-CXX: the construction must
  hold at the consumer's defaults, so the tests no longer pass `-ffp-contract=off`); the float-environment canary runs
  first (§3). C++ at `-march=x86-64-v3` on x86-64 hosts, run only where the CPU has AVX2 and FMA (TESTKIT-CXX's probe);
  elsewhere `-O2` with host defaults.
- TypeScript: compiled by tsc 5.0 and run by `node --test` (already the case for every example's TS).
- `make check` grows by about 45 s (C++ and TS compiles).

### 12.5 The differential formula fuzzer (D-FUZZFORMULAS)

#### Facts [reading]
- progen `TestTyped` (`internal/testkit/progen/typed_test.go:51`) generates one package-level translated `calc(a[, b]: Int)` (`typed_fn_test.go:41`):
  - an if/else over `+ - *`, `min`, `max`, `abs` and literals up to 20;
  - 3 probes in [−50, 50], stored as `let`s.
- It builds **Go only** (`typed_compile_test.go:36,69`), compares Go with the evaluator's JSON, and runs the Go conformance test.
- No C++, no TS, no Float, Duration, enum, String or methods, no `/` or `%`.
- The nightly run caps it at 1,000 cases (`typed_test.go:21`).
- **There is no differential coverage of C++ or TS.**

#### Decision: suite `TestFormulas` (DECISIONS 200's item 3 extended to every code target)

**Generator** (well-typed by construction, inside the portable subset):
- packages of about 12 fns: mostly package-level, some methods with a test receiver;
- types: Int (sometimes refined), Float, Float32, Bool, enums, Duration, String (templates);
- statements: let, var plus assignment, if/else, `for` over `0..k` (k ≤ 8) or a refined parameter range of span ≤ 16, `for` over a list parameter, `match` over enum parameters, return;
- expressions: arithmetic including unguarded `/` and `%`, comparisons, and/or/not, if-expressions, every builtin, the bit builtins, `sqrt`, `pow(x, small Int)`, templates, calls to earlier fns (a DAG), calls to generated lookups, reads of generated baked tables by key;
- inputs: 6 random calls per fn in a `test` block, which become test vectors on top of the candidates and fusion vectors. Values come from refinement ranges, ±2⁶², random doubles, k/100 decimals, near-integers and binary32-exact values.

**Oracle:**
- build with go, cpp and ts;
- **8 packages per batch**: one Go module (`go test`, under `GOAMD64=v1` and `v3`), one C++ link with a generated main calling every `Run<P>Conformance` (g++ and clang++ at `-O2 -march=x86-64-v3`, each compiler's default contraction, Clang also `-ffp-contract=fast`), one tsc 5.0 run plus `node --test`;
- the conformance files are the bit-for-bit comparison;
- toolchains run in parallel under `cxx.Hold` slots.

**Verdicts and shrinking:**
- signature: target, operation shapes;
- bisect batch → package → function plus its callees, then ddmin over the AST units from the model (`progen.Shrink`, at most 200 tries);
- kept as a txtar (`progen.Counterexample`) and replayed by `TestCounterexamples` (`regress_test.go:27`);
- seeds from `caseSeed`, flags `-progen.n` and `-progen.seed`.

**Judge (DECISIONS 261):**
- a run that never generates one of the constructs in its coverage table fails;
- a self-test, `TestFormulasCatchesPlantedBug`, swaps a checked helper for a raw operator and must report.

**Memory:** progen-nightly's `MemoryMax=3G`.

**Cost:**
- about 12 s per batch sequential, about 5 s in parallel;
- nightly N = 2,000 cases ≈ 250 batches ≈ **25 min per seed**;
- short mode in `make check`: 1 batch of 4 cases, about 12 s.
- **Release gate: yes.** `make fuzz-formulas`, which is progen-nightly restricted to `TestFormulas` over `PROGEN_SEEDS`, must be clean before the v0.4 tag (as DECISIONS 394 does for realdata-compile).
- Reasons: v0.4 widens translated semantics (control flow, binary32, bits), which DECISIONS 200 and 206 single out; and C++ and TS have no differential coverage today.

Rejected alternatives:
- extending `TestTyped` to all three targets: one fn per Go module, no batching, too slow;
- an independent fifth reference implementation: the three independent runtimes against the evaluator already give that diversity.

---


### Spec text (S1 applies it verbatim)

This block is the one text of CONFORMANCE §6.1-§6.4 and §7.2 for v0.4 (§5's and §6's blocks point here): D-STRUCTVEC's
tuples and comparisons, D-LISTPARAM's list row, D-KEYREAD's key candidates, D-VECCAP's caps, D-OPEDGES' edges and fusion
vectors, D-CPPCONFTABLE's table.

**CONFORMANCE.md**
- **§5:** this section's sentence ("§6.3.1's fusion vectors make a build that contracts a product into a sum, or keeps a
  product wider than its type, fail its conformance test.") is in §3's CONFORMANCE §5 block. §8 owns line 229 (the
  `Float32` bullet), which carries this section's vector sentence.
- **§6.1**, heading "Structured inputs", replaced whole by:
  > The **structured inputs** of `F` are its receiver (methods) and its structured parameters (§2.1). Each call of `F` made while running the package's `test` blocks, outside the worlds of package subjects, which are not built here (EVALUATION.md §10.5), in evaluation order, gives one **tuple**: its receiver and each structured argument, each **projected** on the paths the body reads of it (§2.3). Distinct tuples are kept in first-seen order; none is synthesised. A function with no structured input (no receiver and no structured parameter) has one tuple, the empty one, whether or not a test calls it. Structured parameters have no candidates. A method, or a function with a structured parameter, that no test calls is `E9008` (`receiver`, else `param`). `canon check` and `canon build` both run the tests to collect these calls, and only for that. Each package's tests run as `canon test <pkg>` runs them: values forced afresh, never reusing stage A's, per-package counters of `project.budget` steps (EVALUATION.md §12.2), in declaration order. None of their findings is reported, and the calls made before any stop are kept (EVALUATION.md §1). A call whose tuple reads a precomputed method that fails there (an error code or a limit, on a value built only in a test) gives no tuple and no vector, but still counts as a call for `E9008`; `canon test` reports the failure.
- **§6.2**, heading "Candidate values of one parameter, for one tuple `r`"; its first paragraph stays; the table is replaced by:
  > | `τ` | Candidates |
  > |---|---|
  > | integers, `Duration` | its test values ∪ {0, 1, −1, lo, hi} ∪ {b−1, b, b+1 for each finite bound b of R} ∪ {v−1, v, v+1 for each value v read from `r` by the body, the elements of read lists included, with the same kind (integer values for integer parameters, durations for duration parameters)} ∪, for an integer parameter, {the first and the last key, in entry order, of each same-package value the body reads by key with integer keys} |
  > | `Float`, `Float32` | its test values ∪ {0.0, −0.0, 0.1, −0.1, 1.0, −1.0, 0.5, −0.5, 1e300, −1e300, lo, hi} ∪ {pred(b), b, succ(b) for each finite bound b of R, the exclusive upper bound of `..b` included} ∪ {v−1, v, v+1 for each `Float` value v read from `r` by the body, the elements of read lists included}, rounded to `float` for `Float32` |
  > | `Bool` | false, true |
  > | enum | every member, in declaration order, retired ones included |
  > | `String` | "" ∪ its test values ∪ {the first and the last key, in entry order, of each same-package value the body reads by key with `String` keys} |
  > | `T?` (a scalar `T`) | none ∪ the candidates of T |
  > | `[T]` | the test lists ∪ {[]} ∪ the one-element lists of T's candidates ∪ {[false, true]} for Bool ∪ {[lo, lo], [hi, hi]} for a numeric T ∪, per finite bound b of the element-count refinement, lists of b−1, b, b+1 copies of T's zero clamped into T's refinement (negative lengths dropped) |

  Step 2 ("sort: …") becomes "2. sort: `none` first; numbers ascending (−0.0 before 0.0), strings by bytes, enums by
  declaration order, false before true; lists by length then element by element, deduplicated by elements (floats by
  bits)." After the steps, add:
  > **Test values.** A parameter's test values are its distinct test arguments, sorted as step 2 sorts; past 16, keep the values at positions ⌊i·(d−1)/15⌋ for i = 0..15. Every test call still gives its own vector (§6.4). A structured parameter has no candidates: its values are the tuple's (§6.1).
- **New §6.2.1**, after §6.2:
  > ### 6.2.1 Operation edges
  >
  > A function's body adds candidates at the edges of the operations it holds, found by a walk of the body:
  >
  > | Body contains | Added to | Values |
  > |---|---|---|
  > | a bit builtin | every integer parameter | −2³², −2³¹−1, −2³¹, 2³¹−1, 2³¹, 2³²−1, 2³², and 31, 32, 63, 64 (shift counts; JavaScript's 32-bit traps) |
  > | `Float(i)` / `Float32(i)` on an integer | every integer parameter | ±(2²⁴+1), ±(2⁵³+1) |
  > | `Float32` arithmetic | every `Float32` parameter | ±1.401298464324817e−45, ±1.1754943508222875e−38, ±16777216, ±16777218, ±0.3333333432674408 |
  > | `pow` with an `Int` exponent | every integer parameter | 2, 3 |
  > | `sqrt` | every `Float` parameter | 2.0 |
  > | a `Float` interpolated in a template | every `Float` and `Float32` parameter | ±0.125, ±2.5, ±2.675, ±1e−6, ±1e−7, ±1e21, ±1.5e21, ±999999999999999900000 |
  >
  > Values outside `[lo, hi]` are dropped by §6.2's step 1.
- **§6.3:** "With lists `L1 … Ln` for receiver `r`:" becomes "With lists `L1 … Ln` for tuple `r` (the non-structured
  parameters; with none, the tuple alone is the vector):"; after "With a single parameter, the product is the list
  itself." add:
  > A function's generated vectors, all tuples together, stop at 4,096: each tuple's combined vectors are appended in §6.1 order, and the rest are dropped once 4,096 are kept. Test vectors and fusion vectors are not counted and are always kept.
- **New §6.3.1**, after §6.3:
  > ### 6.3.1 Fusion vectors
  >
  > For each `x*y+z`, `z+x*y`, `x*y−z` or `z−x*y` on `Float` or `Float32` operands whose `x`, `y`, `z` are declared parameters, a vector sets `x = y = s` and `z = −t` (for `+`) or `+t` (for `−`): binary64 `s = 1+2^−30`, `t = 1+2^−29`; binary32 `s = 1+2^−13`, `t = 1+2^−12`; other parameters from the first test vector, else the candidate closest to 0 (first member, `false`, `""`); not capped.
- **§6.4**, its list replaced by:
  > 1. **Test vectors**: every test call of `F`, in evaluation order, as (projected structured inputs, arguments).
  > 2. Then, for each tuple in §6.1 order, its generated vectors (§6.3).
  > 3. A vector equal to an earlier one (same projected structured inputs, same arguments) is dropped.
  > 4. Then the fusion vectors, in body order; rule 3 applies to them.
  >
  > A list's key is its length then its elements' keys; a projection's key is its read values' keys.
- **§6.5, after line 318:** "E9009 names the vector's inputs and its way out."
- **§7.1, after line 374** (D-CONFRUN): "Canon's own tests run every example's conformance files: Go with `go test -race`
  (also built with `GOAMD64=v3`), C++ with g++ and clang++ at `-O2 -march=x86-64-v3` and each compiler's default
  contraction (Clang also at `-ffp-contract=fast`), TypeScript compiled by tsc 5.0 and run by `node --test`. C++ at
  `-march=x86-64-v3` on x86-64 hosts, run only where the CPU has AVX2 and FMA; elsewhere `-O2` with host defaults."
- **§7.2:** in its first paragraph, "one table of vectors (receiver fields, arguments, expected value, expected code; …)"
  becomes "one table of vectors (the reads of `self` and of the structured parameters, the other arguments, expected
  value, expected code; …)". After the C++ handler bullet (`:388-389`, and §3's canary bullet once CPP-RT-FORMULAS has
  written it), add:
  > - C++ declares each table `constexpr`, its rows holding only members that initialize as constants at no cost: integers, `double`, `float`, `bool`, enum members, the expected code as a `const char*`, a `String` input or an expected `String` as a `const char*` and its byte length, an optional input as a presence `bool` and its value, and a list input as the offset and length of its elements in a per-input `constexpr` array `k<Fn><Input>Pool` (a `std::string_view` built from a literal measures it in the constant evaluation, and clang stops past about 56,000 rows); the loop builds each view and list before the call.
  > - A list input is Go `rt.MakeList([]T{…})`, C++ a `std::vector<T>` the loop builds from its pool, TypeScript `[…]`, printed `[e1, e2]` in messages.
  > - A record result is compared field by field: one column per scalar field, depth first in declaration order, an optional sub-record as its presence then its fields, read through its getters (TypeScript: properties), floats bitwise (§5); an optional result is its presence then its value; the failure message is `<T>.<fn>(<name>=<value>, …).<field> = <got>, canon says <want>`.
- **§8:** E9008's trigger is §5's ("§6.1 (a method, or a function with a structured parameter)").

**IMPLEMENTATION-PLAN** (§7.7 lands with FUZZ-CORE, §22.2)
- **§7.7 (lines 1152-1164):** "four" becomes "five", plus item "5. **Differential formulas**: random well-typed translated
  functions in the portable subset, inputs drawn at random besides the candidates, built for Go, C++ and TypeScript;
  every target's conformance file passes (g++ and clang++ at `-O2 -march=x86-64-v3`, each compiler's default
  contraction, Clang also `-ffp-contract=fast`; Go at `GOAMD64` v1 and v3; node). It gates every release
  (`make fuzz-formulas`)."
- **§7.8, line 1170:** add "Every example's conformance files run in `make check` (CONFORMANCE §7.1)."

### ERRORS.md (applied by S2, except the two `E9009` rows: CONFORM-REFUSED's commit, §22.2)

The one block for `E9008` and `E9009` (§4's and §5's lines point here):

| Code | Variant | Args | Template |
|---|---|---|---|
| E9008 | `receiver` (was `-`; S2 renames `E9008.At` → `AtReceiver` at `internal/conform/vectors.go` and `fill_test.go:390`) | typ:Name, fn:Name, pkg:Name | (existing text) |
| E9008 | `param` | fn:Name, param:Name, typ:Type, pkg:Name | `translated function {fn} takes {param} of type {typ}, which no test of package {pkg} passes: add one, it gives the conformance test its values` |
| E9009 | `steps` | n:Int, fn:Name, inputs:Value, limit:Int | `conformance vector {n} of {fn} at {inputs} exceeds {limit} steps: narrow the ranges or lists its loops run over, or compute the result at build time in an export fn over finite parameters` |
| E9009 | `depth` | n:Int, fn:Name, inputs:Value | `conformance vector {n} of {fn} at {inputs} exceeds the call-depth limit inside a function it calls at build time: make that function nest less deeply` |

- `inputs` is a list value: the projected structured inputs, then the arguments.
- E9008's codes-table meaning becomes "a translated method, or a translated function with a structured parameter, that no
  test of its package calls".
- The `E9009` rows are written in CONFORM-REFUSED's commit, which passes the vector's inputs at `conform/expect.go:72,75`;
  S2 leaves E9009's rows as they are.

### DECISIONS text

> D-VECCAP. **Conformance vectors are bounded (CONFORMANCE.md §6.2, §6.3).** A parameter takes at most 16 of its distinct test arguments as candidates, chosen by rank (positions ⌊i·(d−1)/15⌋ of the sorted values), and a function at most 4,096 generated vectors, all tuples together; every test call still gives its own vector, and fusion vectors are always kept. Reason: 5,000 captured legacy vectors gave 110,020 conformance vectors (4 MB per target; `canon check` 3.33 s), 5,756 with the caps (0.47 s).

> D-CPPCONFTABLE. **A C++ conformance table holds only members that are free constants (CONFORMANCE.md §7.2).** Its rows hold integers, `double`, `float`, `bool`, enum members, the expected code as a `const char*`, a `String` input or an expected `String` as a `const char*` and a byte length, an optional input as a presence `bool` and its value, and a list input as an offset and a length into a per-input `constexpr` pool; the loop builds each view and list before the call. Reason: v0.3's `std::string_view` members made clang's constant evaluation stop past about 56,600 rows (about 2,600 test calls with distinct arguments), so the generated test did not compile.

> D-OPEDGES. **Operation edges and fusion vectors (CONFORMANCE.md §5, §6.2.1, §6.3.1, §6.4).** A function's body adds candidates at the edges of the operations it holds (the 32- and 64-bit edges and shift counts of the bit builtins, the integers a `Float32` or `Float` conversion rounds, `Float32`'s subnormal and integer edges, small `pow` exponents, the tie and boundary values of a `Float` template), and, for each product feeding a sum over declared parameters, a fusion vector whose result is `0` when the product is rounded and not `0` when it is fused. Reason: the existing candidates are dyadic and expose neither a missing rounding nor a fused product; the defence against fusion is §3's construction, these vectors a detector of last resort.

> D-CONFRUN. **Canon's tests run every example's conformance in all three targets (CONFORMANCE.md §7.1; IMPLEMENTATION-PLAN §7.8).** `make check` runs every example's generated conformance tests: Go (also at `GOAMD64=v3`), C++ through a generic runner with g++ and clang++ at `-O2 -march=x86-64-v3` and their default contraction (run only where the CPU has AVX2 and FMA; elsewhere at `-O2` with host defaults), and TypeScript through tsc and node. Reason: v0.3 compiled only one example's C++ conformance, at `-O1 -ffp-contract=off`, and no Go at v3, so the fused products of §3 went unseen.

> D-FUZZFORMULAS. **A fifth generated-program suite compares every target with the evaluator, and gates each release (IMPLEMENTATION-PLAN §7.7; amends 200, 206).** `TestFormulas` generates well-typed packages of translated functions in the portable subset (control flow, `Float32`, bits, templates, records, lookups, tables by key), adds random test calls, builds them for Go, C++ and TypeScript, and runs every target's conformance file (Go at `GOAMD64` v1 and v3; g++ and clang++ at `-O2`; node); a difference is shrunk and kept as a counterexample. `make fuzz-formulas` must be clean on three seeds before a tag; a short mode runs in `make check`. Reason: v0.4 widens translated semantics, and C++ and TypeScript had no differential coverage (progen's `TestTyped` built Go only, over `Int`).

### Units

| Unit | Package | Size and tier | After | Content and tests |
|---|---|---|---|---|
| CNF-CAP | `internal/conform` | S, sonnet (deterministic and fully tested) | S2 | caps; failing first: `TestCapturedVectorsBounded`, `TestTestValuesByRank` (§6.2, §6.3) |
| CPP-CONF-TABLE | `internal/gen/cpp` | S/M, opus (generated-C++ performance) | S2 | `const char*` codes, string pairs, pool scaffolding; failing first: `TestConformanceTableScales`, an IR fn with 60,000 vectors under clang++; golden that moves: `pipeline_conformance.gen.cpp` |
| GOLDEN-CONF-RUN | `internal/testkit/golden` (+ the `goldens-vet` line in Makefile) | S, sonnet | TESTKIT-CXX, CPP-CONF-TABLE | `TestExamplesCppConformance` reusing `discoverManifests`; `GOAMD64=v3` Go run, skipping when the CPU lacks v3 |
| BENCH-CONF | `internal/testkit/cmd/vectorgen` + Makefile | S/M, sonnet | CNF-CAP, CPP-CONF-TABLE | the opt-in scale bench (§13.4) |
| FUZZ-CORE | `internal/testkit/progen` | L, opus (~900 lines) | PROGEN-OPS, GOLDEN-CONF-RUN | harness plus the v0.3 subset in all three targets; IMPLEMENTATION-PLAN §7.7's fifth suite in its commit |
| CNF-EDGES | `internal/conform` (using §4's exported `ir.Inspect`) | M, opus | LK-CONFORM, IR-MATH, GO-FMA | §6.2.1's edges (§9's shift counts among them), §6.3.1's fusion vectors and the `Float` seeds ±0.1 (`examples/features/ts/expected/ts/out/ts.conformance.test.ts` moves: `toInt`/`roundOf` `Float` parameters, `toFloat` edges); failing first: `TestFusionVectorsCatchContraction` (the evaluator gives 0 on each fusion vector and `math.FMA(s, s, −t)`, binary64 and binary32, does not), one test per §6.2.1 row; CONFORMANCE §7.2's TS template in its commit when it moves the pipeline example's TS conformance file (`TestConformanceFileIsTheSpecsTemplate`) |
| CNF-STRUCT | `internal/conform` | M, opus | IR-BODY, EVAL-STRUCT, F32-CONFORM | §5's tuples, structured candidates, keys, `selfFns`, `E9008` `param`; `internal/conform/testdata/findings/E9008_2.txtar` and its `internal/build/testdata/conform` twin (granted) |
| FUZZ-V04 | `internal/testkit/progen` | M-L, opus | FUZZ-CORE, every construct's generator units | the v0.4 constructs in the fuzzer |

CNF-STRUCT carries §5's `internal/conform` work; CNF-EDGES carries §9's shift candidates; BENCH-CONF, EX-GUIDE and
EX-FORMULAS are §13's. FUZZ-CORE and FUZZ-V04 are both `internal/testkit/progen`: FUZZ-CORE in wave C (after PROGEN-OPS
and GOLDEN-CONF-RUN; S4 runs its suite), FUZZ-V04 in wave G, after every construct's generator units and after S4.

### Forecast

- About **700 lines of production code**, about **2,800 of tests and tools** (the fuzzer is about 1,500), and about **450 of examples and guide text**.
- `make check` grows by about 45 s.
- The nightly fuzzer costs about 25 min per seed.

---


### Frozen contracts

- **§4.5 Emit IR:**
  - `Vector.Recv` holds every read, `self`'s and the structured parameters' (`Read.Param`); `Vector.Args[i]` is nil for a
    structured parameter (§5's frozen-contract change; no field change here);
  - exported `ir.Inspect` (§4's, additive).
- **§4.4 registry:** E9008's texts are regenerated by diaggen in S2, E9009's in CONFORM-REFUSED's commit.


## 13. The acceptance package and the guide recipe: porting a legacy formula with captured vectors (ADR-0025 item 10)

The acceptance vehicle ADR-0025 §3 names is a synthetic copy of Sovereign's L-0148 instance formulas in `examples/`,
with generic names (the examples are the compiler's tests, not its scope). The research read the C++ originals and the
drifting ports, verified the sketch below against canon 0.3.0 (it is refused by exactly v0.4's items), and measured the
legacy double-versus-float mismatch.

### 13.1 The formulas in the C++ originals, and how the copies drift

#### Facts: the formulas in the C++ originals [reading]

**1. Upgrade multiplier.** `CMover::GetItemMultiplier`, `Engine/Core/Mover/MoverAttack.cpp:1611`:
- `expired` gives `0.0f`;
- an upgrade level `opt` ≠ 0 gives `f = 1.0f*(float)(100+expUpItem(kind,opt))/100.0f` in binary32;
- `GetExpUpItem` (`Engine/Core/Project/Project.cpp:2685`) reads `m_aExpUpItem[6][11]` (`Project.h:547`) by a kind row from a switch on item kind.

**2. Attack/defence range.** `CWndMgr::PutItemMinMax`, `Client/UI/Core/Base/WndManager.cpp:4677`:
- `nMin=(int)(abilityMin*f)`;
- rarity, for a weapon with rarity > 0 and not Azure: `(int)(nMin*m_fAttackRate)` (`:4730-4736`);
- **Azure replaces rarity**: `(int)(nMin*GetWeaponAttackRate(ver,level))`, which is 1.0f outside the configured levels (`:4746-4760`, `Game/Items/AzureUpgrade/AzureConfig.cpp:317`);
- then `nAdd=(int)pow((float)opt, fExponent)` is added (`:4771,4804`).

**3. Azure `ApplyEffect`.** `Game/Items/AzureUpgrade/AzureCore.h:75`:
- int-only `v*(100+e)`, rounded half away from zero through ±50 then `/100`;
- effect 0 and the sentinel −1 pass unchanged.

**4. Required level.** `CItemElem::GetLimitLevel`, `Game/Items/Item/Item.cpp:1012`:
- `0xFFFFFFFF` means no limit;
- world ranks 1001–1010 are kept;
- otherwise `max(limit + levelDown, 0)`, with `GetLevelDown` 0/−5/−10 (`:995`).

**5. Price.** `GetPenyaCost`, `Item.cpp:447`:
- `(int64)((float)c + (float)c*(0.1f + (float)(u*u)/18.0f))`;
- the shop factor is `int64 *= (double)float`, so mixing gives double.

**6. Pet exp percent.** `WndManager.cpp:5057-5063`:
- `(float)(exp*10000/max)/100.0f`;
- `>= 99.99f` prints "MAX", otherwise the text `{0:.2f}%` (`Resource/Config/text/client/textClient.canon:13179`).

**Data in Resource.** The `expUpitem` grid is 11×6 `[Int]`, transposed (`balance/exptable/expTable.canon:148`, data at `expTableData.canon:2516`).

#### Drift [reading]

- **Defence +N disagrees inside the C++:**
  - the tooltip adds `pow(opt, fExponent=1.2)` (`WndManager.cpp:4804`);
  - the server's defence sum adds `pow(double(opt), 1.5)` with the 1.5 written in the code (`Engine/Core/Mover/MoverParam.cpp:1196`).
- The attack `pow`: the tooltip calls `pow(float,float)`, which is powf on MSVC, and the server calls `pow(double,double)` (`MoverAttack.cpp:826`). The truncated results are equal on levels 0..11.
- **Option 11:** the engine's guard `nOption > 11` lets 11 read `m_aExpUpItem[k][11]` out of bounds, which is undefined behaviour. BalanceSim's port returns 0 instead (`Apps/BalanceSim/Data/BsData.h:3153`).
- **Rarity and Azure rates are binary64 in Canon, binary32 in C++:**
  - Canon: `Float` (`items/upgrade/upgrade.canon:68`, `azure.canon:56`);
  - C++: `float m_fAttackRate`, `m_afAttackRateWeapon[6]`.
- **No Go or TS port computes the instance half.** Admin says so itself: `putMinMax is PutItemMinMax with no upgrade, rarity or Azure` (`services/admin/internal/gamedata/tooltip.go:221`). Monitoring only decodes `LevelDown` through the Canon-generated `levelDownDelta` (`Resource/Config/items/blob/blob.canon:59`, which is already a v0.3 translated fn).
- `ApplyEffect`'s 32-bit multiply is undefined behaviour above |v| ≈ 6.05 M; Canon's `Int` is defined there.

#### Facts: what the double-versus-float mismatch looks like [probe]

- **130 of 5,000** captured float32-legacy vectors (2.6%) differ from Canon's binary64 evaluation of the same formula.
- `upgradedPrice(45, 9)`: the legacy gives **252**, binary64 gives **251**.
- attack 25, +16%, ×1.1: the legacy gives **31**, binary64 **30**. It is still 30 with the rate stored as binary32: the **operations** must be binary32.

#### Constructs needed [probe]

canon 0.3.0 on the sketch below refuses exactly these:

| Refusal | v0.4 item |
|---|---|
| E9001 `pow` over `Int(0..=10)` | item 3: refined Int domains → lookup |
| E9001 list literal indexing | item 2 or 3 |
| E2102 `bitAnd` | item 6 |
| E3005 `Float32(...)` not callable | item 5, plus per-operation binary32 |
| E9006 record parameter, E9001 reads of `g.*` | item 2 |
| E9001 `upgradeSteps[g.upgrade]` and its field reads | item 3: tables readable by key |
| E9001 `var` and assignment | item 1 |
| E9001 `match` | item 1 |
| E9003, E9004, E9001 `none` (optional parameter and result) | item 2 |
| E9001 spec `.2`, E9005 Float in a template | item 7 |

`scaleEffect` (Int only) is already translated by v0.3. bigint is not needed.


### 13.2 `examples/features/formulas` (EX-FORMULAS)

Decision: `examples/features/formulas/` (package `features.formulas`, tier data, Go root `features` already mapped)

Files:
- `gear.canon`: types, data, formulas, emits.
- `captured.canon`: printed by the legacy driver, never edited by hand.
- `legacy/gear_legacy.h`: the six legacy formulas in generic C++.
- `legacy/capture.cpp`: prints `captured.canon`, with edge inputs plus a fixed 64-bit LCG; about 40 vectors per fn, about 280 in all.
- `expected/`:
  - `MANIFEST`, `findings.txt` (clean), and `tests.txt` (IMPLEMENTATION-PLAN §7.2);
  - the Go, C++ and TS goldens;
  - a hand-written `expected/formulas/out/go/go.mod` with module `example.com/features/formulas/out/go`.

The sketch below is verified as far as v0.3.0 can go. Syntax that depends on P1–P9a is theirs to fix.

```canon
package features.formulas
enum Slot { weapon, helmet, armor, gloves, boots, shield }
enum Rarity ordered { common, fine, rare, epic, mythic }
enum LevelCut @codes(UInt8) { whole = 0  minus5 = 1  minus10 = 2 }   // `none` is not a member name (E1126)
record UpgradeStep { level: Int(0..=10)  weapon: Int(0..=100)  other: Int(0..=100) }
let upgradeSteps: [UpgradeStep] keyed by level = [ /* 11 rows: 0,2,4,6,8,10,13/12,16/14,19/16,21/18,24/20 */ ]
const UPGRADE_EXPONENT = 1.2
export fn upgradeFlat(level: Int(0..=10)) -> Int { return Int(pow(Float(level), UPGRADE_EXPONENT)) }  // lookup, build time
export fn rarityRate(r: Rarity) -> Float32 { return match r { common => 1.0  fine => 1.1  rare => 1.2  epic => 1.35  mythic => 1.5 } }
export fn ascensionRate(level: Int(1..=6)) -> Float32 {
  let rates: [Float32] = [1.05, 1.1, 1.15, 1.2, 1.3, 1.5]
  return rates[level - 1] }
record Instance { attackLow: Int(0..=1_000_000)  attackHigh: Int(0..=1_000_000)  slot: Slot
  upgrade: Int(0..=10) = 0  rarity: Rarity = common  ascension: Int(0..=6) = 0  flags: Int(0..=255) = 0 }
export fn upgradeMultiplier(flags: Int(0..=255), slot: Slot, upgrade: Int(0..=10)) -> Float32 {
  if bitAnd(flags, 1) != 0 { return 0.0 }
  if upgrade == 0 { return 1.0 }
  let pct = if slot == weapon { upgradeSteps[upgrade].weapon } else { upgradeSteps[upgrade].other }
  return Float32(100 + pct) / 100.0 }
export fn attackAfter(g: Instance, base: Int(0..=1_000_000)) -> Int {
  var n = Int(Float32(base) * upgradeMultiplier(g.flags, g.slot, g.upgrade))
  if g.slot == weapon {
    if g.ascension > 0 { n = Int(Float32(n) * ascensionRate(g.ascension)) }
    else if g.rarity > common { n = Int(Float32(n) * rarityRate(g.rarity)) } }
  return n + upgradeFlat(g.upgrade) }
export fn scaleEffect(value: Int(-6_000_000..=6_000_000), effect: Int(0..=255)) -> Int {
  if effect == 0 or value == -1 { return value }
  let scaled = value * (100 + effect)
  return (scaled + (if scaled >= 0 { 50 } else { -50 })) / 100 }
export fn requiredLevel(limit: Int(0..=1010)?, cut: LevelCut) -> Int? {
  if limit == none { return none }
  let l = limit
  if l >= 1001 { return l }
  return max(l + match cut { whole => 0, minus5 => -5, minus10 => -10 }, 0) }
export fn upgradedPrice(price: Int(0..=4_294_967_294), upgrade: Int(0..=10)) -> Int {
  if upgrade == 0 { return price }
  let p = Float32(price)
  return Int(p + p * (0.1 + Float32(upgrade * upgrade) / 18.0)) }
export fn expText(exp: Int(0..=900_000_000_000), maxExp: Int(1..=900_000_000_000)) -> String {
  let pct = Float32(exp * 10_000 / maxExp) / 100.0
  if pct >= 99.99 { return "MAX" }
  return "{pct:.2}%" }
emit go { out: "out/go/", package: "formulas", mode: baked }
emit cpp { out: "out/cpp/", mode: baked }
emit ts { out: "out/formulas.generated.ts" }
```

`captured.canon` holds one `test "<fn> matches the legacy client"` block per fn. Example lines: `expect upgradedPrice(45, 9) == 252`, `expect attackAfter({ attackLow: 25, … }, 25) == …`.

How it runs in `make check`

| What | Where |
|---|---|
| Goldens, `findings.txt`, `tests.txt` (proves the evaluator equals the legacy) | `TestExamples` |
| Go conformance, plus a smoke test of the public wrappers | `goldens-vet`, including the `GOAMD64=v3` run; smoke at `internal/testkit/golden/testdata/smoke/formulas/` |
| TS conformance, plus a driver | `TestGoldensConformance`; driver `internal/gen/ts/testdata/drivers-examples/formulas.test.js` |
| C++ conformance | the new `TestExamplesCppConformance` |
| `captured.canon` equals the output of `legacy/capture.cpp` built at `-O2 -ffp-contract=off` (the legacy formulas are raw `float` expressions, which a contracting build fuses) | the new `TestFormulasCapturedFromLegacy` (`internal/testkit/golden`, `-update` rewrites it) |

Transitively, every target equals the legacy C++ on every captured input.

The smoke tests are needed because the public wrapper that flattens a record is invisible to conformance.

Rejected alternatives:
- one example for both the guide and the vehicle: too long for a guide topic;
- vectors typed by hand: 280 numbers with no proof of where they come from;
- a top-level `examples/formulas`: it needs a new root, a go_module mapping and a tier entry.

---


**This ADR's adjustments to the sketch:** the syntax the sketch borrows from §4-§11 follows those sections where they
differ (for example a `match` expression's arms, `pow(Float(level), UPGRADE_EXPONENT)` building a lookup under D-ONE-RULE,
`Float32` literals by D-F32ARITH's context rule, `{pct:.2}` by D-FPTEXT); the package also carries §8's `Float32`
formulas and §10's float templates (the research's `Float32` and float-template examples merge here); the C++
conformance runs through §12's generic runner. `upgradeSteps` is a keyed list read by key (D-KEYREAD), each read ending
in a `.f` step; `upgradeMultiplier` takes the instance's scalars, not the record (a record value is used only through its
fields, D-STRUCTPARAM), and has 16,896 combinations, so it stays translated; `ascensionRate`'s list is typed
`[Float32]`, so its literals are binary32 (D-F32ARITH); `requiredLevel` takes and returns optionals (D-OPTPARAM).

### 13.3 The guide topic `formulas` and `examples/guide/legacyformula` (EX-GUIDE)

#### Facts [reading]
- The guide is embedded from `internal/cli/guide/*.md` (`internal/cli/guide.go:13`).
- Fenced files with a path form one project per topic, which must check clean, pass its tests and build (`guide_internal_test.go`: `TestGuideProjectsCheck`).
- `port.md` is tied file for file to `examples/guide/legacyport` (`guide_port_internal_test.go`).
- `emit.md:130-143` holds the only text about translated fns today.

#### Decision: a new topic `formulas`

Changes:
- New file `internal/cli/guide/formulas.md`.
- A new row in `index.md`: "translated `export fn` in depth: what translates, lookups, Float32, conformance tests, porting a legacy formula with captured vectors".
- A pointer from `emit.md`'s `## export fn` section.
- The example `examples/guide/legacyformula/`, package `guide.legacyformula`, with two files:
  - `price.canon`: `upgradedPrice` (Float32) and `scaleEffect` (Int), emits go, cpp and ts;
  - `captured.canon`: about 20 lines from the legacy probe, for example `upgradedPrice(45,1)==52`, `(45,9)==252`, `(16_777_217,1)==19_387_006`, `scaleEffect(1234,15)==1419`.
- A root in `examples/project.canon`: `guide_go: "guide/legacyformula/out/go"` with `go_module guide_go: "example.com/legacyformula"`. The topic's own `project.canon` fence declares the same root.
- Generalize `TestGuidePortIsTheExample` into a table of (topic, prefix, directory).
- Alternatives rejected: a section of `port.md` (that topic is about data files and is tied to another example); `recipes.md` (recipes are command lists).

Sections of `formulas.md`:
1. What translates: mirrors CONFORMANCE §2.2 for v0.4. Anything else is E9001, with its way out.
2. Lookup or translation (item 3).
3. Float32 (item 5).
4. Conformance tests: how vectors are chosen, with the caps; where each target runs them; the consumer's flags (§5).
5. **Port a legacy formula with captured vectors.** The step text:
   1. "Find the copy whose numbers are authoritative (the server's rule, not a display copy). List its inputs, every constant and every table it reads."
   2. "Capture vectors: a small driver calls the legacy function and prints one line per input, `expect f(a, b) == v`. Inputs: the domain's edges (0, the bounds, sentinels), every table row, and seeded random values. Print integers in decimal, `double` with `%.17g`, `float` with `%.9g`."
   3. "Write the function in the legacy's precision: `float` becomes `Float32` operands, `double` becomes `Float`, `(int)x` becomes `Int(x)`, `(float)i` becomes `Float32(i)`. Indexed tables become a table read by key, or a lookup."
   4. "Paste the lines into `test` blocks of a few hundred lines each."
   5. "`canon test`: a failing `expect` is a legacy value the port does not reproduce."
   6. "`canon build`: the captured inputs are the conformance vectors (CONFORMANCE §6.4 takes test calls first), so each target equals the legacy on every captured input."
6. A mismatch table:
   - off by 1 after `Int()` on a few percent of vectors: `float` legacy, `Float` port; example `upgradedPrice(45, 9)`, 252 against 251;
   - off only above 16,777,216: `(float)int`;
   - off even with Float32: a non-IEEE legacy build (x87, `/fp:fast`, FMA), so capture from an SSE2 build without contraction;
   - the last printed digit: printf rounds exact ties to even while `.N` rounds them away from zero;
   - E4101 on a captured input: C++ int overflow, so narrow the range;
   - two legacy copies disagree: port the authoritative one and report the other;
   - Float `expect` uses IEEE `==`, so −0.0 equals 0.0.
7. Scale:
   - every captured call stays a vector;
   - generated vectors are capped at 16 values per parameter and 4,096 per function; (Corrected 2026-11-28: DECISIONS 542 caps a parameter's 16 test arguments, not every candidate; see EX-GUIDE's review.)
   - 5,000 captured calls add about 0.4 s to `check`, `build` and `test`;
   - test calls spend `project.budget` (EVALUATION §12.2).


### 13.4 The scale probe and the conformance bench (BENCH-CONF)

#### The scale probe: where it lives and what it guards

**(a) `make check`:** `internal/conform` test `TestCapturedVectorsBounded`.
- In-memory worlds, through `harness_test.go:newWorld`, for the A and B shapes, asserting the exact counts.
- Failing first: it gives 110,020 today; with the caps, 5,756 for A and 8,640 for B.
- It guards §6.2 and §6.3.

**(b) Opt-in `make bench-conform`,** part of `make bench`, a report like DECISIONS 441.
- `internal/testkit/cmd/vectorgen -n 5000 -recv 0|200` writes the probe; the bench times check, build and test, then compiles and runs Go, g++/clang++ -O2 and tsc+node.
- It prints vectors, file sizes, times and RSS, and **fails on any compile or run failure**.
- It guards the C++ table at scale (the clang bug) and the scale envelope.


### Spec text (S1 applies it)

- **IMPLEMENTATION-PLAN §7.6, after line 1130** (lands with BENCH-CONF, §22.2):
  > - **Conformance scale bench** (`make bench-conform`, part of `make bench`; a report, gated only on the targets compiling and passing). `internal/testkit/cmd/vectorgen -n 5000 -recv 0|200` writes one translated function with 5,000 captured test calls, without and with 200 receivers; the bench times `canon check`, `build` and `test`, compiles and runs the Go, C++ (g++, clang++ at `-O2`) and TypeScript (tsc 5.0, node) conformance files, and prints vectors, file sizes, times and peak RSS (D-VECCAP, D-CPPCONFTABLE).
- **IMPLEMENTATION-PLAN §7.9, new row after line 1194** (lands with EX-FORMULAS, §22.2): "`formulas` | v0.4's translated subset on an L-0148-shaped package: Float32 per operation, lookups over refined Ints (a real-exponent `pow` at build time), a keyed-list read by key, a record and an optional parameter, `match`, `var`, `bitAnd`, a Float template; its captured vectors equal `legacy/capture.cpp`'s output | v0.4 | to add".

### Units

| Unit | Packages and files (exclusive) | Tier | Size | After |
|---|---|---|---|---|
| EX-FORMULAS | `examples/features/formulas/` (sources, `legacy/`, `expected/`); test-only harness files `internal/testkit/golden` (`TestFormulasCapturedFromLegacy`, the smoke test) and `internal/gen/ts/testdata/drivers-examples/formulas.test.js` (granted) | sonnet; opus after two failed reviews | M | every construct's generator units and GOLDEN-CONF-RUN |
| EX-GUIDE | `internal/cli/guide/formulas.md`, `index.md`, `emit.md`'s pointer; `examples/guide/legacyformula/`; the `examples/project.canon` root; the generalized `TestGuidePortIsTheExample` | sonnet | M | EX-FORMULAS (it reuses two of its formulas) |
| BENCH-CONF | `internal/testkit/cmd/vectorgen` (new), the Makefile's `bench-conform` | sonnet | S-M | CNF-CAP, CPP-CONF-TABLE |

### Acceptance (ADR-0025 §5)

- Every construct's conformance vectors pass in Go (v1 and v3), in C++ (g++ and clang++ at `-O2`, default contraction,
  `-march=x86-64-v3`) and in TypeScript (node), in `make check`.
- `examples/features/formulas` translates every formula, and its captured vectors equal `legacy/capture.cpp`'s output
  byte for byte, so every target equals the legacy C++ on every captured input.
- `make realdata-compile` PASS, and `make fuzz-formulas` clean on three seeds (§23).

### Sovereign handoffs (for the reply)

- **Admin and website never run their TS conformance files**; only monitoring does.
- **Formula ports need binary32 data:** the rarity and Azure rate fields must become `Float32` in Resource.
- **Decide the authoritative legacy definition before capturing:**
  - the defence +N exponent: 1.2 in the tooltip against 1.5 on the server;
  - option 11: undefined behaviour in the engine against 0 in BalanceSim;
  - capture from the server, built with SSE2 and no contraction.
- **Every regenerated C++ conformance file changes text** (the `const char*` code): two files in Source.
- **No Go or TS vector churn is expected:** about 8 test calls per Resource fn, under the 16 cap, and no Float formulas yet.

## 14. TypeScript's `CanonEvalError` recognises an error any generated file throws (DECISIONS D-TSBRAND; follows 434)

ADR-0026 §19's item: v0.4 multiplies translated functions, so `instanceof CanonEvalError` must hold across files.
Probes in `/var/tmp/canon-040-plan/P8/` (tsc 5.0.4 and 7.0.2, node 24.18; esbuild 0.28.2, Rollup 4.63.1, Rolldown 1.2.12).

### Facts
- [reading] Every generated file declares `export class CanonEvalError` (`internal/gen/ts/runtime/helpers.ts.txt:5-13`) and `export interface CanonTable` (`:104-110`); `CanonRow` (`:113`) is declared when used. `alwaysUnits` forces the first two (`internal/gen/ts/constants.go:350-351`).
- [reading] CODEGEN §8.2 (`spec/CODEGEN.md:2958-2961`) mandates this. The listing (`:2963-3134`) must equal `helpers.ts.txt` byte for byte (`TestHelperBlockIsTheSpecs`, `internal/gen/ts/spec_test.go:27`).
- [reading] A generated file may import another output directory's module by a relative `../` specifier (`internal/gen/ts/imports.go:46-61`; CODEGEN §2.8). Sovereign has no such import: 0 among the 54 files [probe].
- [reading] Precedent: the decoder text already shares registered symbols across files: `decode.ts.txt:1,3` use `Symbol.for("canon.order")` and `Symbol.for("canon.token")`, "under a key every generated file shares".
- [probe] **TS2308 reproduced.** Two generated modules, and a file doing `export * from` both, fail tsc 5.0.4 and 7.0.2 with TS2308 for `CanonEvalError` and for `CanonTable`.
- [probe] **`instanceof` false reproduced.** On node 24.18, an error thrown by `a.ts`'s `divA(1, 0)` is `instanceof` a's class (true) and not b's (false).
- [probe] **Brand prototype** (the class below):
  - both compilers accept it under `--strict --noUnusedLocals --verbatimModuleSyntax --isolatedModules`;
  - `instanceof` is true across files, and `if (e instanceof CanonEvalError) return e.code` still narrows;
  - an `Error` subclass with `name = "CanonEvalError"` and a `code` is not an instance; `{}`, a null-prototype object and a number are not either;
  - `node --experimental-strip-types` runs it;
  - bundlers drop the unused class: esbuild 0.28.2 gives 25 B minified before and after, Rollup 4.63.1 gives identical output, Rolldown 1.2.12 gives 16 B before and after.
- [probe] An explicit `export { CanonEvalError, type CanonTable } from "./a.js"` beside two `export *` lines compiles on both tsc versions.
- [probe] **A runtime module per directory fixes neither problem across directories.** `export *` over two modules that re-export one runtime binding compiles, but over modules of two directories it is TS2308 again (two runtime modules, two symbols, two classes).
- [probe] **Sovereign consumers** (services admin, monitoring, website, trello, wiki, config-studio):
  - 0 `instanceof CanonEvalError` and 0 references to `CanonEvalError`/`CanonTable` outside generated code;
  - one `export *` over a single generated module, `trello/web/src/lib/taxonomy.ts:33`, plus an `import { type CanonRow }` at `:17`;
  - the generated conformance files import `CanonEvalError` from their own module (`admin.conformance.test.ts:5,11`).
- DECISIONS 433 (pure marks) and 434 (runtime module only past a 10% threshold) bind here.

### Measurements
v0.3's own script (`/var/tmp/canon-030-research/r-ts/measure.py`), re-run on the 0.3.0 output, then on a copy with the brand applied:

| directory | files with a block | repeated bytes today | gzip saving today | repeated with brand | gzip saving with brand |
|---|---|---|---|---|---|
| admin | 12 | 1.52% | 1.27% | 1.92% | 1.56% |
| monitoring | 20 | 1.37% | 1.58% | 1.69% | 1.86% |
| trello | 5 | 6.15% | 0.27% | **7.78%** | 0.38% |
| website | 13 | 5.45% | 6.01% | 6.44% | **6.76%** |
| wiki | 1 | 0 | −0.01% | 0 | −0.01% |
| all 51 files | | 1.95% | | 2.41% | |

- The brand costs +312 bytes per file: +15.9 KB over the 51 files, +0.47% of raw TS.
- Gzip-per-file is a different method and gives website 8.88% today; any number quoted must name its method.
- **v0.4 helper growth** [probe, draft texts]. Every plausible v0.4 TS helper fits in 65 lines, 2,966 bytes (1,080 gzip): `pow` for Float and Int, `sqrt`, a Float32 rounding helper, six bit operations and a shift check, BigInt range/div/mod, float text, fixed digits, list index.
  - Helpers enter a file only through the closure of what it uses. In Sovereign, translated arithmetic sits in one file per directory (`services.admin.ts`; `progression.vocab.ts` in monitoring and in website), so repeated bytes do not grow.
  - In the extreme hypothetical where every fn-holding file used all of them, trello would reach ≈11.5% and website ≈10.3% raw.
  - So 434 stays the trigger and is re-measured at v0.4's release.

### Problem
- An error thrown by one file's translated fn fails `instanceof` against another file's class. A consumer's `catch` then treats it as foreign, silently, and v0.4 multiplies translated fns.
- TS2308 is loud, and it has a one-line fix.

### Decision
Keep the class in each file. Its `instanceof` tests a registered key that every generated constructor sets. The `CanonEvalError` unit of `helpers.ts.txt` becomes exactly:
```ts
/** An error the Canon evaluator would also report, with its code ("E4101"); `instanceof` is true for one any generated file throws. */
export class CanonEvalError extends Error {
  readonly code: string;
  constructor(code: string, message: string) {
    super(code + ": " + message);
    this.name = "CanonEvalError";
    this.code = code;
    Object.defineProperty(this, Symbol.for("canon.evalError"), { value: true });
  }
  static [Symbol.hasInstance](x: unknown): x is CanonEvalError {
    return typeof x === "object" && x !== null && Reflect.get(x, Symbol.for("canon.evalError")) === true;
  }
}
```
- The key `canon.evalError` and the error's `code`, `name` and `message` are fixed for "TypeScript runtime v1".
- No new file, no new import. `CanonTable` and `CanonRow` are unchanged: they are structural, so a value typed with one module's `CanonTable` is assignable to another's.
- TS2308 stays and is documented with its way out.
- Documented limit: a consumer subclass inherits `[Symbol.hasInstance]`, so the class is not meant to be subclassed.

Alternatives rejected:
- **Runtime module per output directory:** fixes neither problem across directories (probed), adds a file per directory and a stamp problem, and 434's trigger is not reached.
- **A name-and-code duck test:** accepts any Error named `CanonEvalError`.
- **An `isCanonEvalError()` function:** the natural `instanceof` stays silently false.
- **One class shared through `globalThis`:** a load-time effect, which 433 forbids.

### Code
- `internal/gen/ts/runtime/helpers.ts.txt`: +4 lines, doc line edited.
  - No Go change: `parseUnits`/`closure` treat the class as one unit.
  - The new lines add no `canonFail(` call, so `make diag-check` is unaffected.
- New `internal/gen/ts/evalerror_test.go`: about 100 lines, plus a small node driver under `testdata`.
- Prototype: `/var/tmp/canon-040-plan/P8/src/internal/gen/ts/runtime/helpers.ts.txt`.

### Spec text
1. **CODEGEN §8.2**, after the sentence ending "…`types` mode included; DECISIONS 323)." (`spec/CODEGEN.md:2961`), add:
> Every file declares its own `CanonEvalError`, and the class recognises an error any generated file throws: its constructor sets the key `Symbol.for("canon.evalError")` on the error, and its `static [Symbol.hasInstance]` tests that key, not the prototype, so `instanceof CanonEvalError` is true with the class of any generated module, in any output directory (DECISIONS D-TSBRAND). The key and the error's `code`, `name` and `message` are fixed for the TypeScript runtime v1. Two generated modules still declare two `CanonEvalError` and two `CanonTable` (and two `CanonRow`): `export *` over both is TypeScript's `TS2308`, and a module that re-exports several generated modules names those from one of them (`export { CanonEvalError, type CanonTable } from "./items.js"`).
2. **CODEGEN §8.2 listing:** the `CanonEvalError` block above. Held back from S1: the orchestrator copies it in TS-BRAND's commit, because the listing is byte-compared with the text.
3. **SPEC §15.4**, a bullet after the one ending "throw `CanonEvalError` (`E8303`) otherwise." (`SPEC.md:1832`):
> - `CanonEvalError` and `CanonTable` are declared in each generated file; `e instanceof CanonEvalError` holds for an error any generated file throws, whichever file the class is imported from (CODEGEN.md §8.2). `export *` over two generated modules is `TS2308`: re-export those names from one of them.
4. **GUIDE** `internal/cli/guide/emit.md:339-342`, the bullet becomes:
> - Each generated file declares its own `CanonEvalError` and `CanonTable`, but `instanceof CanonEvalError` is true for an evaluation error any generated file throws, so import the class from any one module and read `e.code`. A barrel that re-exports two generated modules with `export *` gets `TS2308`: name `CanonEvalError`, `CanonTable` and `CanonRow` from one of them (`export { CanonEvalError, type CanonTable } from "./items.js"`).
5. **DECISIONS text:**
> D-TSBRAND. **A TypeScript `CanonEvalError` recognises one any generated file throws (CODEGEN.md §8.2; SPEC §15.4; follows 434).** Each generated file keeps its own class; its constructor sets `Symbol.for("canon.evalError")` on the error and its `static [Symbol.hasInstance]` tests that key, so `CanonEvalError` may be imported from any generated module, in any output directory. `export *` over two generated modules stays `TS2308`; a barrel names the shared names from one module. A runtime module per directory stays declined (434): two directories would still hold two classes, and the repeated helper bytes are at most 7.8% of a directory and 6.8% of its gzip with the brand, on the real project at 0.3.0. Reason: an error thrown by one file's translated fn was not `instanceof` another file's class, so a consumer's `catch` treated it as foreign, silently; v0.4 multiplies translated fns.

### Diagnostics
None.

### Tests
| Test | Proves | First |
|---|---|---|
| `TestEvalErrorAcrossFiles` (gen/ts, both compilers, `CANON_REQUIRE_TS`; cites CODEGEN §8.2, D-TSBRAND) | Two packages emitted into one directory, each with a translated `x / y` called with y = 0; a node driver checks `instanceof` with each module's class for each module's error (all true), a forged named Error (false) and `{}` (false) | **Fails first:** b's class gives false |
| `TestBarrelReexport` (same file) | A barrel with two `export *` is TS2308 on both compilers, and compiles with the explicit re-export line | Pin of the documented limit and its way out |
| Unchanged pins | `TestHelperBlockIsTheSpecs` (new listing), `TestHelperBlockIsASubsequenceOfTheSpecs`, `TestTopLevelConstructionsArePure`, the typecheck and conformance tests | |

- [probe] With only the text changed, all 66 `TestGenerated` goldens differ and both spec pins fail, as forecast.
- **Goldens:**
  - 66 `internal/gen/ts/testdata/ts/*.txtar` (100 copies);
  - 14 TS files under `examples/**/expected`;
  - `internal/cli/testdata/commands/build_ts_emit.txtar` and `build_cross_roots_together.txtar` (run `TestCommands`).
- **Golden review rule:** reverting the 5-line edit with sed makes each changed golden identical to HEAD.

### Units
TS-BRAND:
- Package: `internal/gen/ts`.
- Tier: sonnet (one fixed text; golden- and run-checked).
- Size: S.
- Order: **first in the gen/ts queue**. v0.4's TS helper units edit the same `helpers.ts.txt` and listing.
- The guide bullet goes to v0.4's GUIDE unit.

### Forecast
- Review findings to expect, with answers:
  - "a runtime module is cleaner": 434 plus the cross-directory probe;
  - "subclassing": documented limit;
  - "computed key in a top-level class": bundlers drop it, probed.
- Sovereign: no migration; 51 files +312 bytes each at the next build.
- Not verified: webpack, Terser, Deno, Bun.

---


## 15. The C++ reader records key orders by node; a coverage-guided reader fuzz (DECISIONS D-ORDERNODE)

ADR-0026 §19's item ("faster key-order sidecars, about 19 ms of 59 on `mdlDyna.json`, with its own measurement"), and
the optional libFuzzer target it lists, which this section ties to the reader change as its proof.

### 15.1 Orders by node (READER-NODES)

#### Facts (`internal/gen/cpp/runtime/canon_runtime_json.h.txt` at cbcd0eee)
- [reading] `KeyOrders` is `std::map<const Json*, std::vector<std::string>>` (`:263`), public API in `canon::json`.
- [reading] `StrictCheck` (`:269-436`):
  - `key()` (`:308-317`) copies every key into `f.order`;
  - `end_object()` (`:300-306`) builds an RFC 6901 pointer string (`Pointer`, `:385-407`) for each object out of byte order;
  - `TakeOrders` (`:337`) is public.
- [reading] `detail::TakeSidecars` (`:441-453`) parses each pointer (`json_pointer`), then runs `doc.contains` and `doc[at]`: two root-to-node descents per order.
- [reading] `ParseTextFile` (`:891-930`: fast path `:893-900`, fallback `:918-929`) and `ParseDataFile` (`:946-976`) record orders whenever asked. Generated `types` `Parse` and `Decode<Fn>File` always ask.
- [reading] `Decoder::OrderOf` (`:1223-1227`) compares addresses only and never dereferences a key.
- [reading] `RecordOrders` for `ordered_json` (`:1248-1261`, DECISIONS 437) already keys by node.
- [reading] Node addresses:
  - an object member's node lives in a `std::map` node, stable from `emplace`;
  - an array element's node lives in the vector buffer: it moves while the array grows and is final once the array ends;
  - the document's own node changes at `doc = std::move(out)`; nlohmann's move transfers the heap pointers, so children do not move.
- DECISIONS 431 (one-pass reader proved by a differential fuzz), 436 (stamp) and 437 bind here.

#### Measurements
Files: `Resource/Server/Model/mdlDyna.json` (6,508,431 B, 34,932 key orders) and `mdlObj.json` (1,441,917 B, 3,798 orders) of the measurement tree. g++ 15.2 -O2, nlohmann 3.11.2.

| Run | Reader | No orders | With orders |
|---|---|---|---|
| Separate binaries, best of 15 × 3 runs (load 12-18) | base | 42.7 ms | 68.6 ms |
| | by node | (same path) | 50.8 ms |
| | by node + lazy key copy | (same path) | 47.9 ms |
| One interleaved binary (three stamped runtime TUs), 31 rounds (load 10-17), mdlDyna min / median | base | 64.8 / 85.3 | 117.0 / 149.7 |
| | by node | 66.6 / 91.5 | 74.0 / 99.6 |
| | by node + lazy | 64.3 / 88.7 | 76.3 / 105.2 |
| Same interleaved binary, mdlObj min | base | 16.0 | 20.5 |
| | by node | 16.9 | 16.1 |
| | by node + lazy | 16.3 | 15.1 |

- On mdlDyna the order overhead falls from 25.9 to 8.1 ms at moderate load, or from 52 to 7 ms at heavy load: **`ParseTextFile` with orders is 1.35-1.58× faster**. On mdlObj the overhead disappears.
- ADR-0026 estimated "19 of 59 ms" for this.
- The lazy key copy shows no gain beyond noise and is not taken.

#### Equivalence proof
- [probe] **`TestReaderMatchesV020`** (`internal/gen/cpp/reader_diff_test.go:166`), run in the scratch tree on the exact design plus 6 new seeds:
  - 6 builds (compilers × modes), 4 settings each, 406,418 inputs per setting;
  - text+orders: 77,689 valid, 51,768 with orders; data+orders: 16,633 valid, 12,400 with orders;
  - **0 differences**; the 3,142 NUL refusals are the one listed difference;
  - 53 s; log `/var/tmp/canon-040-plan/P8/q2/readerdiff-bynode.log`.
- [probe] **Mutations, each shown failing:**
  - recording an array element at its provisional address: text+orders 29,201 differences, data+orders 9,923;
  - no re-key of the document after the move: text+orders 35,022, data+orders 157;
  - logs `mut-array.log` and `mut-root.log`.
- [probe] **libFuzzer** (the Q7 prototype, ASan and UBSan): the by-node reader against v0.2.0's ran 601,249 inputs in 150 s, reached 4,278 edges, found 0 differences and no sanitizer report. The array mutation is a DIFF on the first seed.

#### Problem
Each recorded order costs a pointer string during the pass and two descents after it.

#### Decision
1. **New constructor.** `StrictCheck` gains the additive public constructor `StrictCheck(Json& doc, KeyOrders& orders, bool anyRoot, std::string root)`. It builds like the v0.3 building constructor and records orders by node into `orders`. Existing constructors, `TakeOrders` and `TakeMidpoints` are unchanged. With this constructor `TakeOrders()` returns nothing; its doc comment says so.
2. **Recording.** In `end_object` of an object out of byte order (the same `is_sorted` test as today):
   - parent is an object, or there is no parent: `nodeOrders_->emplace(f.node, keys)`;
   - parent is an array: append `(index, keys)` to the parent frame's new `pending` vector;
   - `end_array` moves each pending entry to `&(*f.node)[index]`.
3. **Re-key.** New `detail::MoveOrders(KeyOrders& byNode, const Json& from, const Json& to, KeyOrders& orders)` re-keys the document's entry from `&out` to `&doc` (C++17 `map::extract`, within the runtime's C++17 floor) and moves the map into the caller's.
4. **Callers.** `ParseTextFile` (both passes) and `ParseDataFile` use the new constructor whenever orders are asked for. `TakeSidecars` keeps handling Float32 tokens (called with `orders = nullptr`), and the overflow tokens stay by pointer.
5. **Not taken:**
   - the lazy key copy;
   - Float32 tokens by node (rare);
   - a post-pass walk keyed by ordinal (walks every node);
   - keying by `object_t*` (changes the public key type);
   - building straight into `doc` (a failed read must leave `doc` untouched, ADR-0026 §4);
   - changing the v0.3 building constructor (public API is normative, CODEGEN §1.3).
6. **New reserved identifiers (E8011):** `pending`, `nodeOrders_`, `MoveOrders`, `byNode`. None is among Sovereign's 32,398 defines; the unit re-checks against the measurement tree's `*.defines.gen.h`.

#### Code
- `canon_runtime_json.h.txt` only: +42/−8 lines, 1,557 → 1,591.
  - Exact prototype patch: `/var/tmp/canon-040-plan/P8/q2/bynode.diff`.
  - Full text: `canon_runtime_json.h.txt.bynode` in the same directory.
- Granted test files in `internal/gen/cpp`:
  - `reader_diff_test.go`: +6 seeds (below);
  - new `strict_nodes_test.go` (about 80 lines) and `testdata/main/strict_nodes_main.cpp` (about 70 lines).
- Goldens: every runtime copy moves, because the stamp changes and the JSON copies change text (76 copies at v0.3; recount). Read one diff and `cmp` the rest.

#### Spec text
CODEGEN §7.5 (`spec/CODEGEN.md:2589`), after "…so a verdict and its message never depend on the pass (DECISIONS 431).", insert:
> The pass records the key order of an object whose keys are not in byte order by the node that object becomes: a member's node at once, an array element's when its array ends (an array's elements move while it grows), the document's after it is moved into the caller's document; the `StrictCheck` constructor given a `KeyOrders` records them so, and its other constructors as RFC 6901 pointers (`TakeOrders`), as before (DECISIONS D-ORDERNODE).

DECISIONS text:
> D-ORDERNODE. **The C++ reader records key orders by node (CODEGEN.md §7.5; extends 431).** The one-pass reader records the key order of an object out of byte order by the node the object becomes: a member's at once, an array element's when its array ends, the document's after `ParseTextFile` or `ParseDataFile` moves it into the caller's document. `StrictCheck` gains an additive constructor `StrictCheck(Json& doc, KeyOrders& orders, bool anyRoot, std::string root)`; its other constructors, `TakeOrders` included, are unchanged. The differential fuzz holds the reader to v0.2.0's, orders by path included, with no new listed difference. Reason: resolving each order's RFC 6901 pointer after the pass cost 26 to 52 ms of CPU on Resource's `mdlDyna.json` (34,932 orders); by node it costs 7 to 8.

#### Tests
| Test | Proves | First |
|---|---|---|
| `TestStrictCheckOrdersByNode` (new; cites CODEGEN §7.5, D-ORDERNODE) | Every order key of the new constructor is a node of the built document, found by a walk; an array of 40 objects out of order is keyed right after reallocation; the root is re-keyed through `ParseTextFile`; `TakeOrders()` is empty for the new constructor; the old constructors' `TakeOrders()` pointers are byte-identical | **Fails to compile on cbcd0eee** |
| `TestReaderMatchesV020` | Pin, with the new seeds (below) | Prove it can fail with the array and root mutations above, in a scratch copy |
| Release steps | `FuzzReaderMatchesV020` 3 min at `-parallel 4` under 3G; `make fuzz-reader` 10 min (Q7) | |
| Shape check (not a gate) | The unit re-measures mdlDyna interleaved; **a gain under 10 ms of CPU with orders stops the unit** | |

The new `readerExtraSeeds`:
- `[` + 40 × `{"b": 1, "a": 2}` + `]`
- `[[{"d": 1, "c": 2}, {"d": 3, "c": 4}], [{"f": 5, "e": 6}]]`
- `{"z": [{"y": 1, "x": 2}, {"y": 3, "x": 4}, {"y": 5, "x": 6}], "a": {"c": [{"q": 1, "p": 2}], "b": 1}}`
- `{"a": 1, … "k": 11, "a0": 12}`
- `{"z": 1, "a": 2, "b": 3}`
- `readerData(`"rows": [{"y": 1, "x": 2}, {"y": 3, "x": 4}], "value": {"z": {"y": 1, "x": 2}}`)`

#### Units
READER-NODES:
- Packages: `internal/gen/cpp/runtime` and the golden runtime copies, plus the granted test files above.
- Tier: **opus** (runtime contract, pointer-lifetime argument, public API).
- Size: S-M.
- Order: after FUZZ-READER (they share the harness files) and after CPP-RT-FORMULAS (same package, one at a time), so each stamp move is read in its own unit.

#### Forecast
- Review findings to expect, with answers:
  - "two building constructors": public API is kept, and ParseTextFile uses the new one;
  - "dangling keys": the finality argument, the differential mapping of orders to paths, and the two mutations;
  - "two sidecar mechanisms": tokens stay by pointer; they are rare and out of scope.
- Sovereign: no call site changes; `ModelFile::Parse` on mdlDyna parses about 1.4-1.6× faster.
- Not verified: MSVC; nlohmann 3.9/3.10/3.12 (every API used, `items()`, `operator[](size_t)` and `std::map::extract`, predates 3.9 or is C++17).

---


### 15.2 `make fuzz-reader`: libFuzzer over the reader differential (FUZZ-READER)

#### Facts and measurements
- [probe] The local clang 21.1.8 ships `libclang_rt.fuzzer-x86_64.a`; a toy target found a 3-byte magic within seconds.
- [probe] **The reader prototype** (`/var/tmp/canon-040-plan/P8/q7/lf/`; `reader_fuzz_main.cpp` = `reader_diff_main.cpp` plus a `CANON_READER_LIBFUZZER` block calling `DifferAll` and trapping on the first DIFF):
  - compiled with clang++ `-std=c++17 -g -O1 -fsanitize=fuzzer,address,undefined`;
  - compiles: oracle TU 10.2 s / 317 MB, subject 10.3 s / 316 MB, main 3.3 s / 227 MB, link 0.3 s.

| Run (150 s, single process, 44 seeds and a JSON dictionary) | Inputs | Inputs/s | Edges | RSS | Result |
|---|---|---|---|---|---|
| v0.3 reader | 495,129 | 3,279 | 4,154 | 533 MB | 0 differences |
| by-node reader | 601,249 | 3,981 | 4,278 | 556 MB | 0 differences |
| array mutation | | | | | DIFF on the first seed |

- What it adds over `FuzzReaderMatchesV020`: the Go fuzz is blind to C++ coverage (ADR-0026 §4 forecast 5), while libFuzzer evolves inputs into C++ branches, under ASan and UBSan.

#### Decision
- **In v0.4, tied to Q2:** `make fuzz-reader` runs 10 minutes with 2 workers under a 6G cap at v0.4's release, and as READER-NODES' acceptance. Optional at later milestone ends.
- **Target shape:**
  - `go test -run '^TestReaderLibFuzzer$' ./internal/gen/cpp -reader.libfuzz=$(FUZZ_READER_TIME)`. It writes `readerTree` and `readerSeeds` plus `testdata/reader/json.dict`, builds with clang++, and runs `-max_len=4096 -timeout=10 -rss_limit_mb=2048 -jobs=2 -workers=2` (libFuzzer ignores `-workers` without `-jobs`; each job logs to `fuzz-<n>.log`, which the judge reads).
  - It skips with a message when `-fsanitize=fuzzer` is unavailable.
  - A judge in the Makefile, like `fuzz-edit-judge`, refuses a silent pass. It fails on any crash, timeout or difference artifact, on fewer than 1,000 inputs/s per worker, or on 0 new units beyond the seeds.
- **Not a module dependency.** It is clang's compiler-rt, like the `-fsanitize=address,undefined` already recorded in CODEGEN §10. Add an IMPLEMENTATION-PLAN §11 row anyway; see real gaps.

#### Code
- `internal/gen/cpp`: `reader_diff_main.cpp` (+12 lines), new `reader_fuzz_test.go` (about 120 lines), `testdata/reader/json.dict`.
- Makefile: `fuzz-reader` and `fuzz-reader-judge` (about 25 lines).

#### Spec text
IMPLEMENTATION-PLAN §7.7, after the fuzz-edit sentence:
> The C++ reader's coverage-guided fuzz (`make fuzz-reader`) drives TestReaderMatchesV020's differential driver (v0.2.0's reader against this compiler's) with clang's libFuzzer under AddressSanitizer and UndefinedBehaviorSanitizer; it fails on a difference, a sanitizer report, or a run that never leaves its seeds or falls under its execution floor.

IMPLEMENTATION-PLAN §11, a new row: `C++ reader fuzz (tests only) | clang's libFuzzer (-fsanitize=fuzzer) | part of the clang test toolchain; optional, skipped where absent`.

#### Units
FUZZ-READER:
- Package: `internal/gen/cpp` (test files) plus the Makefile.
- Tier: sonnet.
- Size: S.
- Order: before READER-NODES.

---

**Flagged for Louis (§0):** CLAUDE.md asks Louis before "a new third-party dependency". libFuzzer is part of clang's
compiler-rt, used only by an opt-in test target, optional and skipped where absent, like the sanitizers CODEGEN §10
already records; this ADR reads it as a toolchain feature, not a dependency, and adds its IMPLEMENTATION-PLAN §11 row.
The default is "in"; if Louis says no, FUZZ-READER is dropped and READER-NODES' acceptance is `TestReaderMatchesV020` and
`FuzzReaderMatchesV020` alone.

## 16. ADR-0026 §19's small items (DECISIONS D-E34TEXT, D-UNGENANN, D-PLANDEFAULT)

### 16.1 A rename keeps the keys a `@text` result writes (E34-TEXT, LINT-TEXTFIX)

#### Facts
- [reading] `onWire` (`internal/edit/renamewire.go:148`) asks `wireTypes()` (`:204`), which reaches from loads and emits only.
- [reading] `WireReach` (`:201`) and `OutputReach` (`:198`) already include `textRoots` (`:263`). `TextReach` (`:194`) exists only so lint can withhold fixes: `internal/lint/fix.go:10` (`p.text.Has(h.typ)`), `lint.go:41,62`.
- [reading] API.md E34 is at `spec/API.md:1487-1495` and L10 at `:815`; the W0001 message is at `spec/ERRORS.md:414`.
- [reading] History: E34 comes from DECISIONS 275. Typed `@text` results came later (308: "written as JSON… so `load` of the file at the result type gives the value back"). 440 made lint withhold `@text` fixes; 455 extended reach through dependent types. E34 is an oversight that predates 308.
- [probe] **Reproduced.** `Row` is reached only by `@text("contract.json") export fn contract() -> [Row]`. `canon rename a:Row.count total` adds no `@json`, and the next build's `contract.json` key changes from `"count"` to `"total"` (`/var/tmp/canon-040-plan/P8/q3/proj`).
- [reading] The lint fixtures `W0001_2`, `W0001_6` and `W0001_9` pin "no fix" for `@text`-reached records. `internal/cli/guide/port.md:279` (a table row) and `:289-290` (a sentence) document the withholding.

#### Problem
A typed `@text` file is JSON keyed by wire names. A rename changes its keys silently, while loads and data emits are protected.

#### Decision
- E34's roots gain the result type of every `@text` fn: `onWire` uses `WireReach()`. This is the same reach as lint's L5 ("or the result type of a `@text` fn"), whether or not the package has an `emit text`: one rule.
- `wireTypes()` is deleted; `TextReach()` goes with lint's last use (LINT-TEXTFIX).
- Lint L10 drops its `@text` condition, so the fix is offered and E34 keeps the key.
- The W0001 message is corrected to match.

Alternatives rejected:
- **Only `@text` fns of packages with an `emit text`:** a second notion of reach, and adding an emit later would change what a past rename should have done.
- **Keep withholding the fix in lint:** pointless once E34 keeps the key.

#### Code
- E34-TEXT: `internal/edit/renamewire.go`: `onWire` uses `s.WireReach()`; delete `wireTypes`; update the doc comment.
  About −6/+2 lines. `api/rename_wire_test.go`: new cases. `TextReach` stays: `internal/lint/lint.go:62` still calls it.
- LINT-TEXTFIX: `internal/lint/fix.go:10`: drop `p.text.Has(h.typ) ||`; `internal/lint/lint.go`: drop the `text` field;
  then, lint's only caller gone, delete `TextReach` from `internal/edit/renamewire.go` and drop the TextReach column of
  `internal/edit/reach_export_test.go` (both granted).

#### Spec text
1. **API.md E34** (`spec/API.md:1492-1493`): "…or a `go`/`cpp`/`ts` emit in mode `embedded`, `data` or `types`, writes." becomes:
> …or a `go`/`cpp`/`ts` emit in mode `embedded`, `data` or `types`, writes, or from the result type of a `@text` fn, whose JSON file keeps its keys (CODEGEN.md §2.9; DECISIONS D-E34TEXT).
2. **API.md L10** (`:815`), three deletions and one rewording:
   - ", and whose record no `@text` fn result reaches";
   - ", and a `@text` result's reach follows a dependent type's arms and body";
   - "for a `@text` result, `canon edit` accepts the rename but it changes a key of the text file, so add `@json("<old name>")` to the field where the file must keep its key; ";
   - in the `@stable` branch, "where a `load` or a data emit reads the field" becomes "where a `load`, a data emit or a `@text` result reaches the field".
3. **ERRORS.md:414** (held back from S2: the orchestrator writes it, runs diaggen and `go test ./internal/diag -update` in LINT-TEXTFIX's commit, since the old text lives in 18 golden files LINT-TEXTFIX regenerates and the new one promises E34-TEXT's behaviour): W0001's text becomes `` `field {field} keeps the legacy prefix {prefix} in its Canon name: rename it {name} (canon rename keeps the old wire name with @json where a load, a data emit or a @text result reaches the field)` ``.
4. **GUIDE:**
   - `port.md:279`: the row is deleted;
   - `port.md:280`: "where a `load` or a data emit reads it" becomes "where a `load`, a data emit or a `@text` result reaches it";
   - `port.md:289-290`: "where a `load` or a data emit reads the field (never for a `@text` result)" becomes "where a `load`, a data emit or a `@text` result reaches the field";
   - `cli.md:201`: "A loaded or emitted field" becomes "A loaded, emitted or `@text`-written field".
5. **DECISIONS text:**
> D-E34TEXT. **A rename keeps the keys a `@text` result writes (API.md E34, L10; CODEGEN.md §2.9; amends 275, 440).** A record or case reachable from the result type of a `@text` fn is on the wire for E34, as one a load or a data emit reaches, so a renamed field of it gets its old wire name as `@json`'s argument; `canon lint --fix` then offers a `W0001` fix whatever `@text` result reaches the field. Reason: a typed `@text` result is JSON whose keys are wire names (308), and E34 predates it: a rename changed the text file's key silently, and lint had to withhold the fix.

#### Diagnostics
W0001's message text only (the args are unchanged).

#### Tests
- `api/rename_wire_test.go` `TestRenameNameWireReach` gains five cases; the first four fail first:
  - text record (`-> R`): `total: Int @json("count")`;
  - text list (`-> [R]`): same;
  - text optional (`-> R?`): same;
  - `@text` without `emit text`: same;
  - String result (control, R otherwise unreached): no `@json`.
  - Each case also checks E37's byte-exact undo.
- New `internal/edit/testdata/edits/rename_wire_text.txtar`: fails first.
- Lint (LINT-TEXTFIX):
  - `W0001_6`, `W0001_9` and `W0001_2`'s Texted case now print `fix` lines; regenerate them and edit each fixture's description line;
  - new `fix_3.txtar`: apply the fix on a `@text`-reached field, then lint reports nothing; it fails first.
- Goldens holding the W0001 message (18 files; LINT-TEXTFIX regenerates them in the commit that writes the new text):
  - CLI `lint_errors`, `lint_fix`, `lint_json`, `lint_max_warnings`;
  - `internal/diag/testdata/messages.txtar`, the generated `codes.go`;
  - `internal/lint/example_test.go`'s `// Output:`, `fix_1`, `fix_2`, `W0001_1`…`_9`.

#### Units
| Unit | Packages | Tier | Size | After |
|---|---|---|---|---|
| E34-TEXT | `internal/edit`; granted `api/rename_wire_test.go` | opus | S | EDIT-DIRUNDO |
| LINT-TEXTFIX | `internal/lint` (`fix.go`, `lint.go`); granted `internal/edit/renamewire.go` (delete `TextReach`, lint's only caller gone) and `internal/edit/reach_export_test.go` (drop its TextReach column); ERRORS.md's W0001 row in its commit; the GUIDE lines go with GUIDE | sonnet | XS | E34-TEXT |

#### Forecast
- Sovereign: none; no rename is pending.
- Review question to expect: "what about misplaced `@text`?" Answer: such a package holds `E8021`, so E19 refuses any rename there.

---


### 16.2 A target annotation on a declaration no generator writes is `E1118` (UNGEN-ANN)

#### Facts
- [reading] `assembleFn` returns early for a fn without `export` (`internal/ir/units.go:93-96`; `exported()` at `:39`).
- [reading] `checkLocalAnnotations` (`internal/ir/rules_cppdefines.go:77`, `targetAnnotations` at `:74`) handles locals only, per DECISIONS 443. It runs for every package (`rules_emit.go:30`).
- [probe] **Accepted silently.** Each of these takes an annotation, even an invalid override name, with no finding (`/var/tmp/canon-040-plan/P8/q4/proj*`):
  - (a) a top-level `fn` without `export` with `@go(name: "x y")`, or with `@cpp`/`@ts`;
  - (b) a method without `export` with `@go(name: "q r")`. [probe] Unexported methods are never generated; `export fn` methods are;
  - (c) an exported `@text` fn with invalid `@go`/`@cpp`/`@ts` names (`@text` fns are left out of code emits, DECISIONS 300);
  - (d) a plain alias `@go(name: "x y") type Count = Int(0..)`;
  - (e) a type function without a `match` (CODEGEN §4.4: no name in generated code);
  - (f) a `check` carrying `@go(name: "c d")`.
  - Control: `@go(name: "z w") export fn` gives E8011.
- [probe] A misplaced `@cpp(struct:)` on a local or unexported fn gives exactly one E1118 ("top-level declaration"), not two.
- [probe] **Scan with the parser** (scanner source `/var/tmp/canon-040-plan/P8/src/cmd/p8scan`), none of these carrying `@go`/`@ts`/`@cpp`:

| Tree | Files | fns without `export` | checks | plain aliases / match-less type fns | `@text` fns | Annotated |
|---|---|---|---|---|---|---|
| Resource | 8,636 | 267 | 1,115 | 153 | 232 | **0** |
| examples | 72 | 37 | 66 | 9 | 9 | **0** |

#### Decision
One rule, extending 443: **a `@go`, `@ts` or `@cpp` annotation on a declaration no generator writes, whatever the emits, is `E1118` at the annotation**, with the existing message `@{name} is not allowed on this {position}`. Positions:

| Declaration | Position word (Kind) | Status |
|---|---|---|
| `local` declaration, or anything inside one | `local` | 443, unchanged |
| top-level `fn` without `export` | `function without export` (`UnexportedFunction`) | new |
| method without `export` (record, variant or case body) | `method without export` (`UnexportedMethod`) | new |
| top-level `@text` fn, as `check.TextPlaced` judges it | `@text function` (`TextFunction`) | new |
| `check` or `warn` | `check` (`Check`) | existing word |
| `type` whose body is not a `match` | `type alias` (`TypeAlias`) | existing word |

- A declaration the checker broke is skipped, as today. `@ts(bigint)` on a fn without export is the checker's `E1118`
  (D-TSBIGFN), which breaks the fn; this rule then skips it, so one finding stands.
- Alternatives rejected:
  - **A new code:** one meaning, an annotation in a position it does not allow, already has its code, and 443 is the precedent;
  - **covering fns only (§19's wording):** leaves four silent no-ops of the same class.

#### Code
- `internal/ir`:
  - `rules_cppdefines.go`: `checkLocalAnnotations` becomes `checkTargetAnnotations`, with a small table-driven `ungeneratedPosition(node, inBody)` returning the Kind. About +45 lines.
  - `rules_emit.go:30`: the call is renamed.
  - New fixture `testdata/findings/E1118_4.txtar`.
- `internal/diag/codes.go`: regenerated from ERRORS.md by S2.

#### Spec text
1. **GRAMMAR.md §8.3, catalogue row** (`spec/GRAMMAR.md:1268`): "…; never on a `local` declaration or inside one (`E1118`)" becomes "…; never on a declaration no generator writes (`E1118`, below)".
2. **GRAMMAR.md §8.3, rule** (`:1282`), replaced by:
> - A `@go`, `@ts` or `@cpp` annotation configures generated code, so on a declaration no generator writes, whatever the emits, it is `E1118`, at the annotation, named by the position: a `local` declaration (TYPES.md §3.7), or a field, member, case or method inside one (`local`); a `fn` without `export` (`function without export`) or a method without `export` (`method without export`), which no emit writes (CODEGEN.md §5.10); a `@text` fn, a file and not API (`@text function`, CODEGEN.md §2.9); a `check` or `warn` (`check`); a plain alias or a type function whose body is not a `match`, which have no name in generated code (`type alias`, CODEGEN.md §4.4). Remove the annotation, or drop `local` or write `export` to have the declaration generated.
3. **GRAMMAR.md §12, E1118 row** (`:1424`): the ending "…; a `@go`, `@ts` or `@cpp` annotation on a `local` declaration or inside one" becomes "…; a `@go`, `@ts` or `@cpp` annotation on a declaration no generator writes (§8.3)".
4. **TYPES.md §3.7** (`:246-247`): the sentence becomes:
> A `@go`, `@ts` or `@cpp` annotation on a declaration no generator writes (a `local` one, a `fn` or method without `export`, a `@text` fn, a `check`, a plain alias) is `E1118` (GRAMMAR.md §8.3).
5. **CODEGEN.md §3.5** (`:836-838`), after the first sentence:
> On a declaration no generator writes, an override is `E1118` (GRAMMAR.md §8.3).
6. **ERRORS.md §1.4** (S2):
   - new rows `TextFunction` | `@text function` | `E1118`; `UnexportedFunction` | `function without export` | `E1118`; `UnexportedMethod` | `method without export` | `E1118`;
   - add `E1118` to the "Used by" of `Check`, `TypeAlias`, and `Local` (443 left it out of `Local`).
7. **DECISIONS text:**
> D-UNGENANN. **A target annotation on a declaration no generator writes is `E1118` (GRAMMAR.md §8.3; TYPES.md §3.7; CODEGEN.md §3.5; ERRORS.md §1.4; amends 443).** Besides a `local` declaration (443), a `@go`, `@ts` or `@cpp` annotation on a `fn` or a method without `export`, a `@text` fn, a `check` or `warn`, or a plain alias or a type function whose body is no `match` is refused at the annotation, with the positions `function without export`, `method without export`, `@text function`, `check` and `type alias`. Reason: none of these is ever generated, whatever the emits (CODEGEN.md §2.9, §4.4, §5.10), so the annotation, even an invalid override name, was accepted and ignored; Resource and the examples have none.

#### Diagnostics
- E1118 messages:
  - `@go is not allowed on this function without export`
  - `@cpp is not allowed on this method without export`
  - `@ts is not allowed on this @text function`
  - `@go is not allowed on this check`
  - `@go is not allowed on this type alias`
- The way out is in GRAMMAR §8.3 (remove the annotation; `export` the fn or method), as for 443.
- The position words are new Kind values; there is no new code.

#### Tests
`internal/ir/testdata/findings/E1118_4.txtar` (fails first: 0 findings today). One package with go, cpp and ts emits and an `emit text`, holding:
- an unexported fn with `@go(name: "x y")`: one E1118 and no E8011;
- an unexported fn with `@cpp(name: "x")` and `@ts(name: "y")` (never `@ts(bigint)`): two findings;
- a record with an unexported method, a `check`, and an `export fn` control;
- a variant case's unexported method;
- a `@text` fn with `@go`;
- an alias and a match-less type fn;
- controls with no finding: an `export fn` with a valid name, and a match-bodied dependent type with `@go(name:)`;
- a misplaced `@cpp(struct:)` on an unexported fn: exactly one E1118.

`E1118_1`-`_3` stay byte-identical.

#### Units
UNGEN-ANN:
- Package: `internal/ir`.
- Tier: sonnet.
- Size: S.
- Order: after S2 (the Kinds). It is sequential with HINT-DEFAULT in the ir queue, though their files are disjoint.

#### Forecast
- Sovereign: 0 new findings.
- Review question to expect: "methods in TYPES §3.7's E2111 sentence". It names "a public record's or variant's methods", an E2111 strictness not touched here [reading]: leave it.

---


### 16.3 E8005's plan default becomes `foreignFixed` (HINT-DEFAULT)

#### What it means today [reading]
- Each C++ plan name is declared with a `foreignNote` (`internal/ir/names_derived.go:4-9`): `derived`, `fixed`, `origin`, `owner`. The note is set only through `noteDeclared`, via `declareOwn`, `declareFixed`, `innerOwn` and `innerFixed` (`internal/ir/cppforeign.go:182-199`).
- `foreignFinding` (`internal/ir/rules_cppforeign.go:31-43`) picks id, then derived, then fixed, **else `foreignDefine`**. So every name declared without a note gets `foreignDefine` ("rename {a} with @cpp(name:), or use a type of that package here"): plain `pl.declare` (15 sites), `declareInner`, `localInner`, `shareInner`, `shareNS`, `shareNSFrom`/`declareFrom`. That is about 30 scope-declaring sites, §19's "about 30".
- A name that a later unit adds and forgets to classify therefore advises a rename that may not take: the v0.2 dead end. ADR-0026 §14.1's Decision 5 relied on review to catch that.
- `declaredNames` (`cppforeign.go:131-152`) treats a shared entry no scope declares as fixed only when it is a namespace segment.
- [probe] **Resource**, counted with a scratch-only instrumented compiler over its 146 packages (0 errors, 78.8 s): 120 C++ plans declare **57,048 names**:

| Class | Names |
|---|---|
| table id | 135 |
| derived | 4,562 |
| fixed | 2,821 |
| unmarked (`foreignDefine` by default) | **49,530** |

  There are **0 E8005 findings**, so no Resource verdict or message can change.
- The `foreignDefine` families pinned by the 15 `defineRow`s (`internal/ir/cppforeign_kinds_data_test.go:282-342`): accessor getter, field getter, package fn, method getter, ref getter, row class, enum tables, variant kind tables, table id tables.

#### Decision
- **Flip the default.** `foreignNote` loses `fixed` and gains `renamed` ("`@cpp(name:)` on the declaration the finding names renames it"). `foreignFinding` picks id, then derived, then renamed (`foreignDefine`), **else `foreignFixed`**.
- **Mark what renames.** A helper `pl.renamed(sc, name, declare func())` wraps `noteDeclared` with `foreignNote{renamed: true}` at each renamable site.
  - **The marking rule:** a site is marked `renamed` only with a `TestForeignHintsClear` row that applies `@cpp(name:)` and shows the finding gone.
  - Families to prove and mark: the existing defineRow families, plus enumerator, kind member, a type's class name, `As<Case>`, constant, snapshot getter, enum helpers (`k<E>Members`, `LiveMembers`, `FromWire`, `FromCode`), reader `Read_<Pkg>_<T>`, constexpr cells `k<Fn>Cells`.
  - A family whose rename does not clear stops the unit and is reported; it becomes fixed, and the spec list drops it.
- **Simplify.** `declareFixed` and `innerFixed` become plain calls. A shared-only entry takes the note it was shared with, so a segment is fixed by default.
- **No message change.** `foreignFixed` keeps "no @cpp(name:) renames it". Rejected alternative: dropping that clause to make it true even for a forgotten mark. That would lose the stop sign for truly fixed names, and the way out it names works either way.
- **Every family a test pins keeps its variant:** the 15 `defineRow`s stay `foreignDefine`; a family whose rename does not clear becomes `foreignFixed`, logged (the marking rule above).

#### Code
`internal/ir`:
- `names_derived.go`, `cppforeign.go` (key, `declaredNames`, helpers), `rules_cppforeign.go`;
- marks across `cppplan_*.go`, about 30 sites;
- tests.

About +40/−30 lines plus about 10 new test rows.

#### Spec text
CODEGEN §7.9 (`spec/CODEGEN.md:2906`): from "is `E8005` `foreignDefine` (`foreignId` when…" through "…the record is named)", replaced by:
> is `E8005`: `foreignDefine` when `@cpp(name:)` on the declaration the finding names renames it (that declaration's own C++ name and the names the generator builds on it: a type's class, its enum tables and helpers, kind and branch enums, an enumerator, a kind member, `As<Case>`, a constant, a field's, method's or value's getter, a snapshot getter, a package fn, the reader `Read_…` of another package's class, a constexpr fn's cells); `foreignId` when the name is a table id; `foreignDerived` when it is built on the Canon name of a value, a field, a stored fn or a parameter, which `@cpp(name:)` does not change: a value's container, `k<V>Schema`, `Data::<v>`, `<v>_ref`, the snapshot member `<v>_`, `Load<V>`, `detail::<P>Access::Load<V>` and a define table's `k<T>Defines`; a field's or stored fn's storage `<f>_` and `<f>_ref_`, a define value's member, `FindBy<F>` with its two indexes, an input slot and a branch table `k<T><F>Branches`; a fn's `Data::<fn>`, `<Class>_<fn>`, conformance vector struct and table, a parameter's vector field; a dependent type's arm names; otherwise `foreignFixed`, whose way out, a use of a type of the defining package, always works: among them the members every entry, container, class, access struct, snapshot, store and conformance namespace has (`GetId`, `Get`, `Decode`, `Parse`, `Data`, `Build`, `Capture` …), the overloads `ToName`, `ToWire`, `IsRetired`, `IsKnown` and `ToCode`, `to_json` and `from_json`, names built on the package's last segment, and a namespace segment (DECISIONS D-PLANDEFAULT); for `<Rec>Id`, `<Rec>IdFromWire` and `<Element>Row` the record is named

DECISIONS text:
> D-PLANDEFAULT. **An E8005 foreign-define finding names `@cpp(name:)` only where it renames the name (CODEGEN.md §7.9; amends 442).** A C++ plan name is `foreignFixed` unless the plan marks it `foreignDefine` (an override on its declaration renames it, proved by a rename that clears the finding), `foreignDerived` or `foreignId`. A name a later change adds unmarked so gets the one way out that always works, a use of a type of the defining package. Every family a test pins keeps its variant (the 15 `defineRow`s stay `foreignDefine`); a family whose rename does not clear becomes `foreignFixed`, logged. Reason: 442 left `foreignDefine` the default, so a new plan name that forgot its mark advised a rename that left the finding in place, the dead end 442 fixed; 49,530 of the 57,048 names Resource's 120 C++ plans declare were unmarked.

#### Diagnostics
No new code or variant; ERRORS.md is unchanged.

#### Tests
- `TestUnmarkedNameIsFixed` (internal test, cites CODEGEN §7.9 and D-PLANDEFAULT). It declares a plan name with plain `declare` against a foreign define and expects `AtForeignFixed`. **Fails first** (`foreignDefine`).
- `TestForeignHintKinds` and `TestForeignHintsClear` gain rows for each newly proved family and stay green. They are the equivalence net: every existing row's variant is unchanged.
- `TestDeclaredNames`' shared-entry pin is updated: a shared-only entry keeps its share note.
- Goldens: none (`E8005_*` fixtures unchanged; regenerate to check).

#### Units
HINT-DEFAULT:
- Package: `internal/ir`.
- Tier: sonnet, opus review (mechanical, with the clear rows as the net).
- Size: M.
- Order: ir queue, after UNGEN-ANN.

#### Forecast
- Builders tend to mark a family without a clear row; the review rule is "no `renamed` without a row".
- Sovereign impact: 0.

---


### 16.4 Foreign readers over the function budget: out of v0.4

#### Measurements
- [probe] **Sovereign** (fnsize over every `.gen.cpp`/`.gen.go`; measurer source `/var/tmp/canon-040-plan/P8/src/internal/testkit/fnsize/p8measure`):
  - C++ `Read_<Pkg>_<T>`: 28 functions, largest **77 lines** (`Read_Engine_EventParamTarget`, progression.gen.cpp);
  - Go `decode_<pkg>_<T>`: 26 functions, largest **101** (`decode_engine_EventParamTarget`);
  - own decoders: C++ `Decode` at most 439 lines (items), Go `decodeItem` 817 (four copies);
  - nothing over 1,000 lines but one-statement literals (`buildTelemetry_0` is 14,011 lines in one statement);
  - `Item` has 89 declared fields (`Resource/Config/items/item.canon:97`).
- [probe] **Synthetic Wide record read across packages** (a field of `a.Wide` in package b, data mode; mixed field types):

| Members | Go reader | C++ reader |
|---|---|---|
| 100 | **1,263 lines** | 576 |
| 300 | 3,788 | 1,751 |
| per member | 12.6 | 5.8 |

  - The Go reader exceeds the budget at **≈79 members**, C++ at ≈172.
  - CODEGEN §2.11 (`spec/CODEGEN.md:681`) says "about 200 members", which is wrong for Go.
  - A Go reader of `Item`, were it read across packages, would be ≈900 lines (`decodeItem` × the 1.1 ratio measured).

#### Decision
**Out** for v0.4:
- no real foreign reader is above 101 lines;
- the worst real case would stay under the budget;
- a 1,000-1,300-line Go function costs about a second to compile (the budget exists for 10k-line functions);
- cutting needs every member local moved into a struct, which adds new reserved names in two generators;
- DECISIONS 435 explicitly carves the readers out.

Re-entry threshold, written into plan.md:
- the v0.4+ release step measures the largest generated foreign reader per target with fnsize;
- the item returns when one passes **750 lines**, or a class of **more than 75 members** is read across packages by a Go emit.

#### Spec text
S1 corrects CODEGEN §2.11, `spec/CODEGEN.md:681`: "a class of more than about 200 members read across packages exceeds the budget" becomes:
> a class read across packages exceeds the budget from about 80 members in Go and about 170 in C++ (12.6 and 5.8 lines per member, measured)

Logged in the decisions log; no DECISIONS item.

#### Units
None (S1 only).

---


### 16.5 Units of §14-§16

| Unit | Packages and files (exclusive) | Tier | Size | After |
|---|---|---|---|---|
| TS-BRAND | `internal/gen/ts` (`runtime/helpers.ts.txt`'s `CanonEvalError` unit; the CODEGEN §8.2 listing in the same commit) | sonnet | S | S2; first in the gen/ts queue |
| FUZZ-READER | `internal/gen/cpp` test files (`reader_diff_main.cpp`, new `reader_fuzz_test.go`, `testdata/reader/json.dict`); the Makefile's `fuzz-reader` and `fuzz-reader-judge` | sonnet | S | S2 |
| READER-NODES | `internal/gen/cpp/runtime` (`canon_runtime_json.h.txt`; CODEGEN §7.5 in the same commit); granted `internal/gen/cpp` `reader_diff_test.go` (seeds), new `strict_nodes_test.go`, `testdata/main/strict_nodes_main.cpp` | opus | S-M | FUZZ-READER, CPP-RT-FORMULAS (same package, one at a time) |
| E34-TEXT | `internal/edit`; granted `api/rename_wire_test.go` | opus | S | EDIT-DIRUNDO |
| LINT-TEXTFIX | `internal/lint` (`fix.go`, `lint.go`); granted `internal/edit/renamewire.go` (delete `TextReach`, lint's only caller gone) and `internal/edit/reach_export_test.go` (drop its TextReach column); ERRORS.md's W0001 row in its commit | sonnet | XS | E34-TEXT |
| UNGEN-ANN | `internal/ir` (`rules_cppdefines.go`, `rules_emit.go`: the annotation-site rule) | sonnet | S | S2 |
| HINT-DEFAULT | `internal/ir` (the C++ plan's `foreignFixed` default and its marks) | sonnet, opus review | M | UNGEN-ANN (§22.2's queue) |

### 16.6 Sovereign impact (for the reply)

| Q1 | No migration; 51 TS files +312 B each at the next build; trello's `export *` and `type CanonRow` keep working |
| Q2 | No call site; every C++ runtime copy changes (stamp and text) at the next build; mdlDyna parses about 1.4-1.6× faster with orders |
| Q3 | None now; a future rename of a field a `@text` result writes keeps its key |
| Q4 | 0 sites |
| Q5 | 0 E8005 in Resource; 0 changes |
| Q6 | None |
| Q7 | None |

## 17. The owed speed items, each proven equivalent (DECISIONS D-MAPINDEX, D-TESTRELEASE)

v0.3 recorded these as owed (DECISIONS 449, 509, 513, 515; the reply's "Speed" line). The rule is Louis's of 2026-10-14:
speed never at robustness's cost. A change that keeps every finding, output, message and step count identical, proven by
an equivalence test, is allowed (data layout, allocation, walking a shared value once where its place changes nothing);
a cache across worlds, a memo, a parallel stage and a partial re-check stay parked. The research built a profiling canon
from a scratch copy (env-gated switches `CANON_PHASES`, `CANON_CPUPROF`, `CANON_STEPS`, `CANON_INSTATS`; the probe
projects of `/var/tmp/canon-040-plan/P10/probes/gen.py`; prototype diffs `proto-{value,eval,ir,build}.diff`). The probe
switches are research tools, not design: no unit adds them.

1. **VALUE-MAPCANDIDATES is the cost behind items 1 and 2, and it slows `check` and `build` too.**
   - The site is one Resource loop:
     - `header/ids/ids.canon:52-54`: `var known: {String: Int} = {}` … `known[d.name] = defineNumber(d.value, known)`
     - `header/header.canon:140-141`: `fn defineNumber(value, known)` with `if value in known`.
   - Passing `known` to a fn disowns the var. So every assignment copies the map (`eval/assign.go:297-306`), and the copy has no key index. The next `in` rebuilds the whole index (`value/keyindex.go:58-69`, `:111-116`).
   - On Resource that is 33,806 rebuilds of up to 12,505 keys: 122,991,031 keys hashed, 99.96% of all `in`-on-map index work in the run.
   - A prototype that carries the index into the copy gives, at load about 10-18:
     - `canon check`: 78.6 s → 23.7 s wall, 170.5 → 48.5 user-s.
     - `canon build`: 48.0 → 26.4 s (140.9 → 57.0 user-s).
     - Every output is byte-identical and every per-package step count is identical.
2. **BUILD-TESTCHECKREUSE: true reuse is refused; "release first" is adopted.**
   - Reuse would change budget accounting (EVALUATION §10.1, §12.2) or need the incremental memo inside the test path.
   - Instead, the test run's state (about 1.03 GB of live heap) is dropped before the warning pass.
   - `canon test` peak RSS goes from 3.34-3.58 GB to 2.32-2.34 GB, with identical JSON.
   - Together with item 2: 238.5-290 → 118-148 user-s.
3. **EVAL-KEPTLITSRELEASE: decided out on its numbers.** The kept-literal bookkeeping holds 3.6 MB. What judging keeps alive at the end of the tests is about 42 MB, and it is released with the test run anyway.
4. **IR-SHAREDWALK is real, and on valid inputs.**
   - Six stage-E walks are exponential on a nested shared value in any package with a data emit: `walkInstances` (precompute and E8102 receivers), `resultForms`, `textWalk`, `safeInts`, `negZeroWalk`, `literalHolds`.
   - The two walks the v0.3 log named are only part of it.
   - Measured on canon 0.3.0 (json emit): 1.65 s at depth 26, doubling per level. ts, go and cpp emits were 0.5-0.9 s at depth 24 on a binary with the json walks already fixed.
   - A prototype that walks each container once is exact: 0.02-0.04 s at depth 28 for every target.
5. **VERIFY-SHAREDFOUND, EVAL-STOREFOUND, EVAL-WHEREPERPATH: reproduced, recommended out.**
   - VERIFY-SHAREDFOUND at depth 18: 36.6 s / 1.24 GB; at depth 20 it is OOM-killed at 3 GB.
   - EVAL-STOREFOUND at depth 20: 5.4 s / 1.26 GB.
   - EVAL-WHEREPERPATH at depth 20: 1.4 s. It is charged and so bounded by the budget, by design.
   - Why out: only invalid values (or charged steps) trigger them, and only with path-doubling sharing 16 or more levels deep; nothing in Sovereign does this. VERIFY-SHAREDFOUND's exact fix needs the "risky replay"; the alternative is a size limit, which is a Louis-call (DECISIONS 195).
6. **No new diagnostic and no spec text; D-MAPINDEX and D-TESTRELEASE record the two adopted changes. Sovereign outputs do not change.**

**Environment.** Measurement tree `/var/tmp/canon-040-measure/proj/Resource/Config`:
- Resource 3469dd0e: 146 packages, 843 tests, no layers.
- Machine: 24 threads. Other research passes were running, so the 1-minute load was 8-30.
- Wall times are noisy. Read the user-CPU figures, and compare against the v0.3 low-load numbers (load 3-5).

**Profiling build.** I built a profiling canon from `/var/tmp/canon-040-plan/P10/src`, a `git archive` of HEAD with env-gated probes. `cmd/canon` has no profile flag. The switches are:
- `CANON_PHASES=1`: phase timings plus heap numbers.
- `CANON_HEAPDIR`: heap profile per phase.
- `CANON_CPUPROF`, `CANON_ALLOCPROF`.
- `CANON_STEPS=1`: steps per budget.
- `CANON_INSTATS=1`: index work per `in` site.
- `CANON_V2=1`: carried key index.
- `CANON_R1=1`: release first. `CANON_R1GC=1` adds a forced GC.

**Reproduce.**
- Rebuild the probe binary with `GOTOOLCHAIN=local go build -trimpath -o <bin> ./cmd/canon` in `/var/tmp/canon-040-plan/P10/src`.
- Probe projects: `python3 /var/tmp/canon-040-plan/P10/probes/gen.py <case> <depth|n>`. Cases: json, jsonnone, ts, godata, gobaked, cpp, storefound, storevalid, where, verifyfound, verifyvalid, mapacc.
- Runners: `probes/run.sh` (env `CASES`, `DEPTHS`, `CANON_BIN`) and `probes/mapacc.sh`.
- A/B scripts: `ab/{check-ab,test-ab,build-ab,baseline}.sh`. Logs are in `ab/`, profiles in `prof/`.
- Prototype diffs: `/var/tmp/canon-040-plan/P10/proto-{value,eval,ir,build}.diff`. The `zz_*` files, `ScratchIndexWork`, `profPhase`, `dumpSteps` and `dumpInStats` are probes, not design.

---

### 17.1 `x in m` over a copied map: the key index is carried into the copy (VALUE-MAPINDEX, D-MAPINDEX)

#### Facts
- `value/keyindex.go:58-69`: `candidates` indexes lazily.
- `:111-116`: `index()` gives a new index whenever `idx == nil` or `idx.owner != v`.
- `eval/assign.go:297-306`: `replaced` builds a new `Map` with cloned Keys and Vals and no index.
- `eval/assign.go:44-50` and `owned.go:57-65`: a non-peek read (a fn argument) disowns the var, so the next element assignment copies.
- DECISIONS 199 promises "a map finds a key through a hash index … so `m[k]` stays O(1)". EVALUATION §12.1 charges only genuine hash matches.
- Origin: log 11-06 line 846 noted "candidates 36 GB in `x in m` (check too; not new)".

#### Repro
- `CANON_INSTATS=1` over 67 sites:
  - `header/header.canon:141:6`: 33,806 lookups, every one on a fresh copy (index nil), 122,991,031 keys indexed, at most 12,505 keys.
  - The next site has 26,490 keys.
- Isolated probe `gen.py mapacc <n>` (a var map passed to a fn and grown by one key per step), release vs prototype:

| n | release | prototype |
|---|---|---|
| 2k | 0.70 s | 0.08 s |
| 4k | 2.34 s | 0.17 s |
| 8k | 9.52 s | 0.56 s |
| 16k | 48.0 s / 145 user-s | 1.80 s / 9.6 user-s |

#### Decision (V2, prototyped)
- **`value/keyindex.go`:**
  - `keyIndex` gains `base *frozenKeys {n int; buckets map[keyHash][]int}`: positions below `base.n`, shared, never written after creation.
  - `buckets` keeps the map's own positions, from `base.n` to `n`.
  - `candidates(k)`: index the unindexed keys into the map's own buckets, each append through `slices.Clip` so no array a copy shares is ever written. Return the base bucket, then the own bucket; concatenate only when both are non-empty.
- **New method `func (v *Map) Replaced(i int, k, x Value) *Map`:** a copy of v with position i set to x, or key k appended when i is -1 (EVALUATION §4.1).
  1. It clones Keys and Vals as `replaced` does today.
  2. Under v's lock, when v's index is v's own (`owner == v`, not past `len`):
     - it completes the index;
     - if the own buckets hold more than `indexOverlayMax` (64, in `value/constants.go`) hashes, it merges base and own into a new frozen base (`maps.Clone` of the old base map, then the own positions appended with `slices.Clip`);
     - the copy's index then shares that base and takes a shallow copy of v's own buckets (at most 64);
     - `summed`/`sum` are carried, and reset to 0 when `i < summed`.
- **`eval/assign.go:297-306`:** the map branch becomes `return x.Replaced(i, k, nv)`.
- Nothing else changes: `index()`, `Set`, `entrySum`, `hashKey`. Other copies (`cp := *x` in `world_copy.go` and elsewhere) still rebuild lazily.

#### Equivalence proof
- `candidates(k)` is exactly the increasing positions p with `hashKey(Keys[p]) == hashKey(k)`, as a fresh index gives:
  - the copy's keys below `base.n` are the source's, in order;
  - base buckets are complete below `base.n`;
  - own buckets cover the rest.
- So `Lookup` makes the same equality calls in the same order: same results, same step charges, same `E4401` place. The entry sum is carried only over unchanged entries.
- Evidence:
  1. Differential test (scratch `internal/value/zz_scratch_replaced_test.go`): 200 rounds × 400 random operations (copy-append, copy-replace, in-place `Set`, branching from older maps). `candidates` for random probes and own keys, and `entrySum`, equal a fresh index's. Passes, `-race` ok.
  2. `internal/eval` tests with V2 always on: ok (and ok under `-race`, 55.7 s). api, verify, rules and wire shared/scale tests: ok. `internal/build` all: ok (see 1).
  3. Resource:
     - `canon build`: 30,918 files byte-identical across base, V2, and the released 0.3.0's outputs. Only `.canon/writers/pkg.*` differ; they are lock files holding "user pid".
     - `canon test` JSON identical.
     - All 267 budget lines identical (check pass 129,538,915 steps; tests 163,932,970).
     - `canon check` summary identical.

#### Risk
Low: a cache inside value, no semantic change.
- Concurrency: only the source's stripe lock is held; the copy is not yet published; the base is immutable.
- Sources are never updated in place after a copy: `setAt` copies only when not owned, and `own` marks only fresh copies.

#### Residual
- Each assignment still copies the slices: an O(n²) memmove in this pattern, which is why the prototype still grows ×3.2 per doubling.
- Removing it needs the var to stay owned across a call whose parameter only peeks, i.e. an escape analysis of fn parameters. Decided out: a wrong analysis makes an in-place update visible through an alias, which is a wrong result.

#### Tests (rules: DECISIONS 199; EVALUATION §12.1)
- The differential test above, made permanent: an equivalence test, passing before and after by design.
- Shape pin that fails first (on unchanged files it does not compile): after 1,000 `Replaced` copies with a lookup between each, the last map's index has a non-nil base shared with its predecessor since the last merge, and at most `indexOverlayMax` own hashes.
- Acceptance on the day's Resource A/B: build outputs identical, test JSON identical, `canon check` user CPU at or below 40% of 0.3.0's at the same load.

#### Gain and unit
- Gain (measured): check 170.5 → 48.5 user-s (−72%); build 140.9 → 57.0 user-s (−60%); test 238.5/290 → 118/148 user-s; RSS unchanged.
- Low-load forecast: check about 12-16 s (from 34.3 s), build about 20-25 s (from 43.4 s).
- Unit VALUE-MAPINDEX: `internal/value` (`keyindex.go`, `constants.go`, new internal test), with `internal/eval/assign.go` granted (one branch). Tier opus (lock and aliasing reasoning; a wrong lookup is a wrong result). Size S: about 120 production and 150 test lines.


#### DECISIONS text

> D-MAPINDEX. **A copy of a map made by an assignment keeps its source's key index (DECISIONS 199; EVALUATION.md §4.1, §12.1).** When an element assignment copies a map (EVALUATION §4.1), the copy shares its source's key index below the source's length, frozen, and indexes only the keys after it; past 64 own hashes the two merge into a new frozen index. A lookup finds exactly the positions a fresh index would, in the same order, so it makes the same equality calls, charges the same steps and meets `E4401` at the same place. Reason: 199 promises `m[k]` in O(1); a map passed to a function and then grown (Resource's `known[d.name] = defineNumber(d.value, known)`) rebuilt its whole index at every `in`: 33,806 rebuilds and 123 million keys hashed, about 72% of `canon check`'s CPU on Resource.

### 17.2 `canon test` releases its test run before the warning pass (TEST-RELEASE, D-TESTRELEASE)

#### Facts
- `internal/build/tests.go:58-100` `(*run).test` does, in order:
  - phase 2 (`:59`);
  - a test host and evaluator over throwaway uncapped bags (`:62-63`);
  - E5004/E5005 (`:64`), static errors (`:67`), `@codes` (`:68`);
  - the tests (`:73-78`);
  - FinishDefines, failure and stable amendments (`:82-87`);
  - `parts := r.errorParts()` (`:88`), then `r.checkWarnings` (`:89`).
- `r.checkWarnings` is at `:169-192`. It builds a new `run` over the same snapshot (`cached: true`), runs `c.analyzed` (phases 2-7), then `a.Layered`, which analyses each inactive layer singly (`layers.go:62-77`).
  - The check run's phase 2 is a cache Recheck: 0.1-0.4 s, plus a clone of `check.Info` (145 MB live, `check.(*Session).Recheck → (*Info).cloned`).
- The manifest is taken last (`:98`, `r.inputs()`).
- `r` is the method receiver for the whole call. So the test run's evaluator (forced values, verifier memos, judged literals), host, indexes and folds all stay live while the check run builds its own.
- Law:
  - DECISIONS 449: `canon test` reports `check`'s warnings.
  - DECISIONS 515: "Known cost, v0.4: … a second full check … about +37 s".
  - EVALUATION §10.1: tests start on the counter phase 2 left; instance and package checks do not run on top-level values in `canon test`.
  - EVALUATION §12.2: one counter per package and invocation.
  - ADR-0011: memo replay is the only sanctioned cross-run reuse.

#### Repro and profile
Commands:
- Release: `cd /var/tmp/canon-040-measure/proj/Resource/Config && flock /var/tmp/canon-040-plan/heavy.lock /usr/bin/time -f '%e s %U user %M KB' systemd-run --user --scope -q -p MemoryMax=6G -p MemorySwapMax=0 /var/tmp/canon-040-measure/bin/canon test`
- Probe binary: the same command with `CANON_PHASES=1` and `CANON_CPUPROF`.

Results:
- Release 0.3.0: 218.2 s / 3.39 GB at load 14→30, and 82.9 s / 238.5 user-s / 3.34 GB at load 18→12.
- Probe binary, same code: 125.6 s / 290 user-s / 3.41 GB.
  - Phase split: phase 1 1.1 s, test-run phase 2 2.9 s, tests 49.3 s, check pass 71.8 s, layers 0 s.
  - Inside the check pass: stage A 48-62 s, B 1-2 s, C/D 4-7 s, E 4-8 s, tail 3-6 s.
- CPU (241.7 sample-s over 87.8 s):
  - 62.7% is GC marking (`gcDrain`).
  - `value.(*Map).candidates` is 20.4 s cumulative, 76% of it in `mapassign`.
  - Of the check pass's stage A non-GC CPU, 84% is `inOp → memberOf → MapIndex → candidates` (item 2).
  - The test run is 39.9 s non-GC CPU:
    - expect subjects 24.8 s: their verification and instance checks (`subjects.Build` 16.5 s, instance-check runner 17.1 s, overlapping);
    - package-subject worlds 11.9 s;
    - forcing top-level values only 6.3 s (16%).
- Heap (live after GC):
  - End of tests: 1.01 GB.
  - With the check pass live: 1.63-2.25 GB. That is the 3.4 GB RSS at GOGC=100.
  - Dropping the test run frees 1,616 → 588 MB, so the test run alone is about 1.03 GB.
- EVAL-KEPTLITSRELEASE:
  - Kept-literal bookkeeping at the check pass's end: `pendingSet.add` 2.10 MB + `keptLits.stands` 1.02 MB + `depFields` 0.51 MB = 3.6 MB.
  - Everything judging keeps alive at the end of the tests: about 42 MB (verify `remembered` 19.6 MB, `candidates` 9.8 MB, `StageB.Remember` 4.6 MB).

#### Cause
- Time: the warning pass is a second full analysis, dominated by item 2's quadratic index rebuild.
- Memory: the test run (about 1.0 GB live) is held while the check pass adds about 0.6-0.9 GB live.

#### Decision
**(a) The warning pass stays a run of its own.** Three alternatives were refused:
- Running the tests on the check run's evaluator moves budget charges. Stage A-E would spend first, but §10.1/§12.2 start the tests on the counter phase 2 left, so `E4401` and verdicts near the budget would change. Instance checks would also have run on top-level values, which §10.1 excludes.
- Replaying the check run's evaluation in the test run is the ADR-0011 memo inside the test path.
  - That is a new ≡-cold surface: poison causes, kept literals, `expect package` worlds. Using it in worlds would be the parked cross-world memo.
  - The gain would be at most 6.3 s of CPU on Resource.
- Phase 2 is already shared through the cache Recheck.

**(b) Release first (unit TEST-RELEASE).**
- Split `(*run).test` into a test half and a warnings half:
  - The test half is today's `:59-88`. It returns the result plus `parts`, `moved := r.headerSkips(testBags)` and `in := r.inputs()`.
  - Then `r.release()` sets every field the rest never reads to nil/zero: `ev, host, vix, rix, assets, runner, fold, folds, ownReads, wideReads, prog, ir, order, cps, texts, refused, locks`. It keeps `p, s, selected, orphans, loaded, bags`.
  - The warnings half is `checkWarnings(ctx, moved)`, `static(parts, warned)`, and `manifest(in, commandTest, nil)`.
- Do not force a GC. The prototype with a forced GC peaked at 2.18 GB against 2.32 GB without; the 0.14 GB is not worth a `runtime.GC` call in library code.
- Two internal tests read the test run after `r.test` and must call the test half instead:
  - `internal/build/reftargets_internal_test.go:23-46` reads `r.vix`;
  - `world_internal_test.go:23-71` (`worldRun`) reads `r.prog` and `r.host.bags`.
- With those two skipped, all of `internal/build` passes with the prototype (79.9 s), including the ≡-cold incremental tests.

**(c) The check pass's time** is cut by item 2: 71.8 s → 21 s at the same load.

**(d) EVAL-KEPTLITSRELEASE: decided out** (3.6 MB; the rest is released by (b)).

#### Equivalence proof
- After the release, the code reads only `r.p, r.s, r.selected, r.orphans, r.loaded`: in `checkWarnings`, `warnedNames`, `static`, `manifest`, `rootLines`, `fileLines`.
- The read log belongs to its host (`reads.go:344-366`: `track` wraps that host's own loader FS). So `inputs()` taken before the check run equals the one taken after.
- Tests:
  - 47 `internal/cli/testdata/commands/test_*.txtar` goldens: pass with the prototype.
  - api `test_static_test.go` (B5) and the manifest tests: pass.
  - `examples/features/pkgchecks/expected/tests.txt`.
- Resource A/B: `canon test --format json` (843 lines plus summary) identical for base, V2, V2+R1 and V2+R1+GC. Steps per budget identical in all four.
- Pin: a new internal test runs the test half, calls `release`, and asserts that the released fields are nil and the kept ones are not.

#### Risk
Low. No logic changes; a nil dereference would surface in tests, as the two above did.

#### Gain (measured)
| Variant | Wall | User CPU | Peak RSS | Load |
|---|---|---|---|---|
| base | 125.6 s | 290 s | 3.41 GB | 15.6 |
| V2 | 78.3 s | 148 s | 3.58 GB | 14.9 |
| V2+R1 | 91.2 s, 58.9 s | 155 s, 118 s | 2.32 GB, 2.34 GB | 13.8, 9.6 |
| V2+R1+forced GC | 55.8 s | 117 s | 2.18 GB | 17.5 |

#### Unit and forecast
- TEST-RELEASE: `internal/build` (`tests.go`, the two internal tests, one new internal test). Tier sonnet, gated by goldens. Size XS-S, about 40 production lines.
- Forecast at low load: `canon test` about 40-45 s / about 2.3 GB, against 59.8 s / 3.48 GB in 0.3.0 and 48.3 s / 1.54 GB in 0.2.0. Its floor is `canon check`'s own peak (about 2.2 GB).


#### DECISIONS text

> D-TESTRELEASE. **`canon test` keeps its warning pass a run of its own and releases the test run before it (DECISIONS 449; amends 515's "Known cost").** The warnings `canon test` reports (449) still come from a separate check run over the same snapshot, whose phase 2 the cache shares: reusing the test run's evaluation would move budget charges (EVALUATION.md §10.1, §12.2) or bring the incremental memo into the test path. The test run's state is released once its results, its error parts, its header skips and its read set are taken, so the two never hold memory together. Kept-literal bookkeeping (3.6 MB on Resource) needs no release of its own. Reason: `canon test` on Resource peaked at 3.4 GB in 0.3.0 (1.5 GB in 0.2.0), because the test run's 1.0 GB stayed live while the check run built its own; with D-MAPINDEX it takes about 2.3 GB and half the CPU.

### 17.3 Stage E walks a shared container once (IR-SHAREDWALK)

#### What it is
- Log 11-06 line 822 queued `textWalk` and `resultForms` (they walk lists without an identity set); line 823 "not exercised by canon check -> v0.4 probe".
- The probe shows the exponential walks are wider:
  - `ir/precompute.go:11-24` walks every public value of a package with a data emit; `:69-81`, `:322-360` `walkInstances` visits records once but lists, maps and tables every time;
  - `rules_wireforms.go:18-40`: `walkInstances` over the emit's selected values; `:62-89` `resultForms.value`;
  - `rules_textforms.go:105-125` `textWalk.value`;
  - `rules_safeints.go:61-90` `safeInts.walk` (TS);
  - `goplan_imports.go:197-225` `negZeroWalk` (Go);
  - `rules_gen_values.go:30-70` `literalHolds`: no memo at all; reached through `literalDependent` (`rules_gen_dependent.go:42-62`).
- The `gen/*` and `collide` generation walks are proportional to output size: the output itself has no sharing.

#### Repro
Public `let top = w_d`, with `w_i = [w_{i-1}, w_{i-1}]` of Int, in a package with an emit. Times in seconds; memory is flat at about 17 MB throughout.

| Binary | Emit | d20 | d22 | d24 | d26 | d28 |
|---|---|---|---|---|---|---|
| release 0.3.0 | json | 0.06 | 0.19 | 0.47 | 1.65 | — |
| release 0.3.0 | none | 0.03 | — | — | — | — |
| first three walks fixed | json | 0.03 | — | 0.03 | 0.03 | 0.03 (0.04 at d30) |
| first three walks fixed | ts | — | — | 0.87 | — | — |
| first three walks fixed | go data | — | — | 0.65 | — | — |
| first three walks fixed | go baked | — | — | 0.58 | — | — |
| first three walks fixed | cpp | — | — | 0.49 | — | — |
| all six fixed | every target | 0.02-0.04 | — | 0.02-0.04 | — | 0.02-0.04 |

- Without an emit the time stays at 0.03 s up to depth 20.
- Profiles:
  - json at d24: 97% in `walkInstances` (50% `checkFnResultForms`, 47% `precompute`).
  - The other targets, after the first three fixes: `literalHolds` (69-100%), `safeInts.walk` (30%, ts), `negZeroWalk` (18-27%, go).

#### Decision (prototyped)
Each walk meets a container once:
- `walkInstances`, `walkRecord`, `walkMap`, `walkEach` take a `walked map[value.Value]bool` beside `seen`, held wherever `seen` is (one per precomputer; `checkFnResultForms` one per emit). Lists, maps and tables are walked at their first meeting only.
- `resultForms`: add `walked` for lists, maps and tables.
- `textWalk`: lists and tables join `seen`.
- `negZeroWalk`: add `walked`.
- `safeInts.walk`: keyed by `(container, site, span)`, because its E8101 names the site's field and bigint flag and is reported at `c.span`.
- `literalHolds`: becomes a per-call search memoising each (TypeRef pointer, composite) found clean. It is a pure predicate for a fixed `bad`.

#### Equivalence proof
- A container met again can only reach records already visited (skipped), containers already walked, or scalars.
- So the second meeting reports nothing new: records are reported once, and duplicate E8101/E8102/E3317 are merged by §14 (they carry no path).
- `walkInstances` first meetings happen in the same order, so the receivers' order ("first produced first") and the receiver list are unchanged.
- Evidence:
  - `internal/ir` short tests pass with all six changes.
  - Resource build outputs were identical with the first three walks deduped: the build A/B base binary already had them, and its outputs matched the released 0.3.0's.
  - The probes report the same summaries.

#### Tests and unit
- `api/shared_emit_scale_test.go`, granted to the unit:
  - one project per target (json, ts, go data, go baked, cpp) at depths {12, 19, 26};
  - fastest of `sharedVerifyTries`; growth at most `sharedVerifyGrowth` (16×), reusing `openShared` from `api/shared_verify_scale_test.go`;
  - it fails first: release json at d26 is about 55× d12;
  - plus an E8101 pin (an unsafe int inside a shared list in a ts emit, reported once).
- Spec, DECISIONS, codes: none. EVALUATION §8.1 runs a check once per instance; containers met again are invisible.
- Unit IR-SHAREDWALK: `internal/ir` (6 files) plus the api test. Tier sonnet. Size S: about 180 production lines.
- Forecast: `canon check` and LSP stay linear on emitted shared values. `build` stays bound by its output.


No DECISIONS item: EVALUATION §8.1 runs a check once per instance, and a container met again is not observable. The unit's commit message cites DECISIONS 507, 509, 511 and 513 (the v0.3 items that walk a shared value
once).

### 17.4 Decided out, the documented limits kept: VERIFY-SHAREDFOUND, EVAL-STOREFOUND, EVAL-WHEREPERPATH, EVAL-KEPTLITSRELEASE

#### Facts
- `verify/shared.go:29-53` `visit` and `:57-76` `covers`: a visit that found something stands only inside the same record-instance chain.
- `verify/memo.go:89-131`: instance recorders and memos. A finding is kept in every enclosing recorder and replayed into other bags.
- DECISIONS 509's known limit; DECISIONS 195: a value-size limit is a Louis-call. Log 11-06 line 809: "risky replay".

#### Repro
Probe `gen.py verifyfound <d>`: `record N { x: [N], c: [Color] }`; each level is two distinct instances holding the level below; the leaf is a retired member returned by a fn, giving E3506. Release 0.3.0:

| Depth | Time | Memory |
|---|---|---|
| 8 | 0.05 s | 20 MB |
| 12 | 0.37 s | 39 MB |
| 14 | 1.60 s | 89 MB |
| 16 | 6.59 s | 342 MB |
| 18 | 36.6 s | 1.24 GB |
| 20 | OOM-killed at the 3 GB cap after 30 s | — |

- One finding is reported in every case.
- The control `verifyvalid` takes 0.03-0.05 s at every depth.
- Profile at depth 16 (11.5 s CPU):
  - 41% sorting the bag's 65,536 duplicates (`Bag.Summary → makeView → compareSort → locate`, called from `conform.hasError`);
  - 30% the walk;
  - 25% GC.

#### Design
- An exact linear design exists in outline:
  - each found visit records, per finding identity, the least relative path, plus its uses, unbound refs and validity;
  - a visit in another instance replays that record into the bag and into the recorders the first visit did not reach;
  - recorders keep only the least path per identity.
- It is exact because every consumer dedupes by §14 and prefixing a path keeps byte order. But it reproduces all of the walker's side effects (recorder chains, scoped uses, entry memos): the risky replay.
- A cheaper exact mitigation would dedupe at insertion in `diag.Bag` (keep the least per dupKey; bump a version for the cached view). That cuts the sort and the bag's memory, not the walk.

#### Decision
OUT: keep 509's known limit.
- Only invalid values trigger it, and only with 16 or more levels of path-doubling across distinct instances; no Sovereign input does.
- The fix is high-risk.
- A work cap is a Louis-call under DECISIONS 195.

#### EVAL-WHEREPERPATH and EVAL-STOREFOUND (recommended out)

#### Facts
- `eval/walk.go:33-49` `convertOnce` reuses only visits where `busy` and steps are unchanged; `run.go:280-293` `soft` increments `busy`.
- EVALUATION §4.3, §12.1 ("a where predicate costs its nodes each time it runs").
- DECISIONS 513's known limits. Pins: `api/shared_store_scale_test.go:93-157`.

#### Repro (release 0.3.0)
| Case | d14 | d16 | d18 | d20 | Memory |
|---|---|---|---|---|---|
| `where` (`Int where it > 0` leaf) | 0.05 s | 0.13 s | 0.39 s | 1.38 s | 21-22 MB, flat |
| `storefound` (Int 300 stored at Int8) | 0.11 s / 33 MB | 0.41 s / 99 MB | 1.40 s / 337 MB | 5.42 s / 1.26 GB | grows with depth |

- `storevalid` takes 0.03 s at every depth.
- `where` hits `E4401` with the default 10⁸ budget near depth 25.
- `storefound` reports one E3201, at `r[0]…[0]`.

#### Decisions
**WHEREPERPATH: OUT, by design.**
- Steps are charged per place, so the budget bounds it.
- Running the predicate once changes step counts and `E4401` (semantics).
- A "charge-replay" (reuse the visit and re-spend its steps when they fit, else run cold) is the ADR-0011 memo in miniature, and kept literals built by the predicate are a hazard.

**STOREFOUND: OUT.** An exact design does exist:
- split `busy` into findings and `where` runs;
- remember a visit that found something but ran no `where` and spent nothing, with, per finding identity, the least relative path;
- on reuse, under the `marksGen` guard, re-issue `r.soft` at the current place plus that path.
- It is exact because bags, captures and `broke()` all dedupe by §14, prefixing keeps byte order, and `e.invalid` is a set.
- `TestSharedStoreFindingsPerPlace` stays green with `r[10][0]`.
- Left out because only invalid values, 18 or more levels deep, trigger it. If wanted later: opus, S, `internal/eval`.


**Ruling.** All four are out of v0.4. DECISIONS 509 and 513 keep their known limits word for word. The three walks stay
exponential only on an invalid value (or on charged `where` steps, which the budget bounds), shared through 16 or more
levels of path-doubling across distinct instances; nothing in Sovereign does it, and the exact fixes replay findings
across visits (the "risky replay" v0.3 declined). A cap on a value's size would bound them, but DECISIONS 195 makes such
a limit Louis's call: it is in the philosophy file (§0), default "no cap". EVAL-KEPTLITSRELEASE is answered by 17.2.
`internal/eval/sharedscale_test.go`, kept by v0.3 only in `refs/archive/worktree-agent-af237626184db8132` (`32ec3c0d`),
lands as a test-only pin in TIDY (§22.2), before CLEANUP.

### 17.5 Units

| Unit | Packages and files (exclusive) | Tier | Size | After |
|---|---|---|---|---|
| VALUE-MAPINDEX | `internal/value` (`keyindex.go`, `constants.go`, a new internal test); granted `internal/eval/assign.go` (the map branch of `replaced`) | opus (locks and aliasing: a wrong lookup is a wrong result) | S | S2 |
| TEST-RELEASE | `internal/build` (`tests.go`, `reftargets_internal_test.go`, `world_internal_test.go`, a new internal test) | sonnet (goldens and the command tests check it) | XS-S | S2 |
| IR-SHAREDWALK | `internal/ir` (`precompute.go`, `rules_wireforms.go`, `rules_textforms.go`, `rules_safeints.go`, `goplan_imports.go`, `rules_gen_values.go`); granted a new `api/shared_emit_scale_test.go` | sonnet, opus review | S | S2 (its `ir` files are disjoint from the formulas' translator files) |

The three touch disjoint packages and may run in one wave. Their joint acceptance is one heavy Resource A/B at S4
(§22.2): build outputs byte-identical, `canon test --format json` identical, every per-package budget line identical,
`canon check` user CPU at most 40% of 0.3.0's at the same load, `canon test` peak RSS at most 2.5 GB.

### 17.6 Baseline (also §2)

| Command | Binary | Wall | User CPU | Peak RSS | Load (1-min) |
|---|---|---|---|---|---|
| `canon check` | release 0.3.0 | 78.6 s | 170.5 s | 2.21 GB | 13.1 → 18.3 |
| `canon test` | release 0.3.0 | 82.9 s | 238.5 s | 3.34 GB | 18.3 → 11.8 |
| `canon test` | release 0.3.0 | 218.2 s | — | 3.39 GB | 14.4 → 30.1 |
| `canon build` | release 0.3.0 | 66.3 s | — | 2.36 GB | (tree build, 13:21) |
| `canon check` | prototype V2 | 23.7 s | 48.5 s | 2.20 GB | 11.8 → 9.6 |
| `canon test` | prototype V2+R1 | 58.9 s | 118.4 s | 2.34 GB | 9.6 → 10.6 |
| `canon build` | probe base → V2 | 48.0 → 26.4 s | 140.9 → 57.0 s | 2.46 → 2.41 GB | 10.7 / 7.1 |
| v0.3 final (log 11-06, load 3-6) | release | check 34.3 s, test 59.8 s, build 43.4 s | — | 2.19 / 3.48 / 2.28 GB | 3-6 |
| v0.2.0 | release | test 48.3 s | — | 1.54 GB | 3-5 |

- `canon check` phases with V2 (load 12 → 10): phase 1 0.7 s, phase 2 2.0 s, stage A 4.3 s, B 1.1 s, C/D 5.2 s, E 5.8 s, collide 4.3 s; 23.9 s total.
- `collide` generates the emits that share a directory to find their file names (DECISIONS 355). It is not on the v0.4 list.
- Scale bench (recorded, unchanged): 1× 5.6 s / 1.98 GB, 3× 17.4 s / 5.65 GB, 5× 29.9 s / 9.85 GB.


## 18. Owed diagnostics and evaluator items (DECISIONS D-ENTRYSPAN, D-SOMECASE, D-LAYERCAUSE, D-LITKEY, D-COLLOUT, D-PARTSOUT, D-OPENRANGE; amends 470, 502, 512, 514, 516)

v0.3's reply leaves these owed under "Diagnostics" and "Edit" (the literal re-key), and DECISIONS 470 and 502 carry two
"v0.4" sentences. The planning probes reproduced each at `cbcd0eee` (`/var/tmp/canon-040-plan/P9a/probes/`; four fixes
prototyped to measure churn, `prototypes.diff`, for reference only). §4's research added an evaluator bug (18.6).


| # | Item | Wrong verdict on valid input? | Ruling | Unit (tier, size) |
|---|---|---|---|---|
| 1 | ENTRYSPAN | no (location only) | fix (code brought to EVALUATION §13/§8.3) | EVAL-ENTRYSPAN (opus, S) |
| 2+3 | E3605 field read → false E3003 (one defect) | no (only after an E3605) | fix, amends 516 | CHECK-SOMECASE (opus, M) |
| 4 | layer error outside its blocks → empty R6 cause | no | fix, amends 514 | API-LAYERCAUSE (sonnet, S) |
| 5 | EVAL-LITERALREKEY | unspecified today: changes values of valid programs (0 sites in Sovereign) | fix, new rule D-LITKEY | EVAL-LITKEY (opus, S) |
| 6 | widen `types.Collection` | no (tooling only) | **decided out**, record corrected | CHK-COLLOUT (sonnet, XS) |
| 7 | load.dir elements decoded again on warm builds | no (warm == cold) | **decided out**, record corrected | none |

---


### 18.1 ENTRYSPAN: an entry's provenance starts at its key token (EVAL-ENTRYSPAN, D-ENTRYSPAN)

**Which §13.** EVALUATION.md §13 "Provenance (EVL-07)", rules list at EVALUATION.md:815-816: "A table entry: from its key token to the end of its body". Also §8.3 at EVALUATION.md:440-441: an instance is located "for a table entry, its key token".

#### Facts

- **Parser.**
  - `entryDecl` (internal/syntax/parse_decl.go:214-233) sets `d.Bounds = p.from(h.start)` (:230).
  - `h.start` is the first token of the declaration head: a prefix annotation, `retired` or `entry` (`head()`, :37-42).
  - A table-literal `entryItem` does the same (parse_lit.go:184-197, :195), so `retired` is included.
- **Eval.** The entry record takes the whole node as its provenance:
  - `buildEntry` (internal/eval/root.go:76-80) calls `r.recordLit(d.Value, d, …)`.
  - `tableLit` (lists.go:138) calls `r.recordLit(ent.Value, ent, …)`.
  - `recordLit` (records.go:37-43) sets `P: r.prov(loc, …)`.
  - `prov`/`provMarked` (run.go:384-405) use `r.span(n)`, the whole node.
- **Check disagrees.** It already locates entry findings at the key token (internal/check/keys.go:89, entrykeys.go:53).
- **Edit equates an entry's provenance span with its node's span.**
  - internal/edit/index.go:47 keys entry sites by `Span(d)`.
  - walk.go:117 and :131 compare `p.Span == it.file.Span(it.node)`.
  - walk.go:120 takes the cursor span from `p.Span`.
  - spelling.go:138 keys `bySpan` by the node span.
- **API.** api/graph.go:24 documents GraphNode.Span as "entry, element: its record's provenance".

#### Reproduction
 Probe `probes/zz_entryspan.txtar`, run by `TestProvenance` in internal/eval. Record C has `check w < 5`. HEAD output against the spec:

| Source | HEAD span | Spec span |
|---|---|---|
| `entry cs.one { w: 7 }` | a/one.canon:3:1-3:22 | 3:10 |
| `retired entry cs.two {…}` | 3:1-3:30 | 3:18 |
| `@deprecated("old") entry cs.four {…}` | 3:1-3:42 | 3:29 |
| table literal `retired three { w: 2 }` | a/a.canon:31:3-31:25 | 31:11 |
| table literal `five {…}` | 33:3 | 33:3 (correct) |
| `error[E5001]` on cs.one | a/one.canon:3:1 | 3:10 |

The defect is wider than the log's `entry cs.one {}`. Every `entry` declaration is affected, and so is every table-literal entry written with `retired`.

#### Cause
 The record takes the provenance of the declaration or item node, whose bounds start at the head.

**Wrong verdict?** No. Only these move: Origin and `canon explain` spans, Graph node spans, and the column of findings located at the instance (E5001, W5001).

#### Ruling
 Fix in v0.4. The spec is already right. One rule decides how far the fix reaches: an entry's provenance runs from the key token to the end of its body; everything else keeps its span.

#### Design

- **eval.**
  - Factor `provMarked`/`layeredProv` around a span: `provSpan(sp source.Span, kind, position)`. The node forms call it with `r.span(n)`.
  - An entry's provenance is `provSpan(span(key).Cover(span(body)), ProvLiteral, false)`. This applies to an `EntryDecl` (tables and keyed lists, in `buildEntry`) and to a table-literal `EntryItem` (in `tableLit`).
  - `recordLit` gets the record's provenance from its caller for entries. Split it into "build the record" and "fill it" so the 5-parameter limit holds.
  - Defaults' `via` then name the entry from its key token. `depCtx.at` keeps the node. `keyFieldValue` (root.go:106) is already at the key token.
- **edit.**
  - Add one helper, "the provenance span of a node": key-to-body for an entry, the node span otherwise.
  - Use it at index.go:47, walk.go:117, walk.go:131 and spelling.go:138.
  - The cursor span at walk.go:120 becomes `it.file.Span(it.node)`. That is what an edit replaces (Editability.Span, editable.go:30), and it equals `p.Span` for every non-entry item.
- **Prototype churn.**
  - With the eval change alone, 4 api tests fail with "value not editable: computed": TestEditAffectsAssetRoot, TestEditWalkBaseOfFinalSources, TestEditLockWholeSetUndo, TestEditRenameCascadesFiles. About 30 edit tests fail the same way: TestTableKeysIndex, 11 TestEditGoldens entry cases, TestKWEntryRenameDeclEveryWord, TestW2EntryDeclarations.
  - With the edit sites added, api, lsp, views, verify, rules, workspace and internal/testkit/golden all pass. Only two things remain: `TestEntryAt` (index_internal_test.go:128, it pins `Span(d)`) and `internal/cli/testdata/commands/graph_json.txtar` (one line: the `retired closed {}` node moves from col 3 to col 11).
  - No example golden changes.

#### Spec text
S1 applies it: EVALUATION §13's "A table entry: from its key token to the end of its body." becomes:
> A table or keyed-list entry, in a literal or declared with `entry t.k { … }`: from its key token to the end of its body; a `retired` modifier, annotations and the `entry t.` head lie outside it (DECISIONS D-ENTRYSPAN).

In §8.3, "for a table entry, its key token" becomes "for a table or keyed-list entry, in a literal or an `entry` declaration, its key token".

**DECISIONS text.**
> D-ENTRYSPAN. **An entry's provenance starts at its key token (EVALUATION.md §8.3, §13; API.md R11).** An entry written in a table literal or declared with `entry t.k { … }` is located from its key token to the end of its body; `retired`, annotations and the `entry t.` head lie outside, where the checker's entry findings already were. `Origin`, `canon explain`, a Graph node's span and the findings located at the instance (`E5001`, `W5001`) move to the key token; nothing else changes. Reason: v0.3 run (EVAL-ENTRYSPAN): `entry cs.one {}` and `retired three {}` were located at column 1 and at `retired`.

#### Tests

- eval `testdata/prov/entryspan.txtar` (cites EVALUATION.md §13, §8.3): the five rows above plus E5001 at 3:10. Fails first at HEAD.
- `TestEntryAt` re-pinned to the new span.
- graph_json golden regenerated with `-update`; read the diff.
- `internal/build/testdata/builds/identity_members.txtar` regenerated: its `E5001` at `a/a.canon:16:3` (`retired old {…}`)
  moves to `16:11` (EVAL-LITKEY rewrites the file later).

#### Unit
 EVAL-ENTRYSPAN.
- Owner internal/eval. Granted internal/edit/{index.go, walk.go, spelling.go, index_internal_test.go}, the cli golden and `internal/build/testdata/builds/identity_members.txtar`.
- Opus, because it touches edit's editability matching.
- Size S: about 50 lines in eval and 20 in edit.

#### Forecast
 Low risk; the edit suites catch every missed site, as the prototype showed. Sovereign:
- No finding moves (Resource has none).
- In `canon graph --format json`, the nodes of Resource's 7,890 `entry` declarations move to the key column.
- The wiki is the only reader of that output (services/wiki/internal/graph), and it reads no `col`.

---


### 18.2 A field read after `p is <no case>` gives no false `E3003` (CHECK-SOMECASE, D-SOMECASE)

**Same defect.** The run log (log-2026-11-06.md:857, reviewer: "E3605 field-read E3003 owed v0.4") became DECISIONS 516's known limit (DECISIONS.md:5945-5946). From there it reached state.md:25 ("E3605's field-read E3003") and the reply ("an E3605 field read adds an E3003"). One mechanism. The siblings below (method read, case-typed use, local copy) are ruled inside it.

**Facts.**
- `isFacts` (internal/check/facts.go:272-286): when the case names no case (`!isCase || o.kind != ObjCase`, :281), the true side gets `{root, unsure, cond, side}`, with no case. This is 516's "with no case fact".
- `narrowed` (facts.go:101-126): an unsure fact narrows `T?` only.
- A member read goes `selector` → `memberOf` (chain.go:100-108). On a VariantType, `selectOn` offers only `kind` (chain.go:229-230), so the read ends in `unknownMember` → E3003 (chain.go:349; TYPES.md:886).
- A method read goes `methodOn` (call.go:334-357) → `builtinMethod` → E3003 kind method (methods.go:18).
- A case-typed use goes `accept` → `mismatch` → E3002 (convert.go:12-22, :45).

**Reproduction.** Probe `probes/E3605_90.txtar` (TestFindings). The variant is `V { a { x: Int; y: String = "s"; fn dbl() } b { y: Int = 1 } c }`. Every row reports E3605; the extras at HEAD are:

| Shape | HEAD extra | Correct? |
|---|---|---|
| `if v is zz { return v.x }` | E3003 `a.V has no field x` | false |
| `return v is zz and v.x > 0` | E3003 | false |
| `if c.w is zz { return c.w.x }` (`c.w: V?`) | E3003 | false |
| `v.dbl()` | E3003 `a.V has no method dbl` | false |
| `need(v.y)` (y is String in a, Int in b) | E3003 | false |
| `return v.x` in a fn returning String | E3003 | false (every valid reading gives E3002 expected String, found Int) |
| `takeA(v)` with `takeA(a: V.a)` | E3002 `expected a.V.a, found a.V` | false |
| `v.nothere` | E3003 | true, stays |
| `c is zz` on a record, then `c.q` | E3605 notVariant + E3003 | true, stays |
| `match v { zz(r) => r.x }` | E3603 only | fine already |

**Cause.** 516 gives the no-case `is` no case fact, so every member read after it is judged on V.

**Wrong verdict?** No. It happens only after an existing E3605. The extra findings are false, and the hint ("narrow with is or match") misleads.

**Ruling.** Fix in v0.4, amending 516's known limit. The readings of `p is zz` are `p is c` for each case c of V. Applying 516's principle: a finding that some reading avoids is silenced; what every reading reports stays.

**Design ("some case"), all in internal/check.**
- **The fact.** It gets `some *types.VariantType`, meaning "p is of some case of V". The no-case branch of `isFacts` sets it when p's type, with the optional unwrapped, is a VariantType; the notVariant form gets none. It is unsure and tagged like any unsure fact.
- **`union`** (facts.go:25-38): a sure fact kept against an unsure one also takes the unsure one's `some`, if it knows no case.
- **`meet`** (facts.go:71-84): `some` survives when both sides hold `some` of V, or one holds `some` of V and the other a case of V. Otherwise it is dropped. Two different sure cases still meet to "no case", as today. `kill` and `tagged` do not change.
- **`narrowed`** records `c.someCase[e] = V`, beside 516's `c.unsure` (facts_unsure.go:13-16).
- **Field read.** When `selectOn` finds nothing on V for a some-case receiver, `memberOf` looks at V's cases:
  - no case declares the field → E3003, as today;
  - otherwise no finding, and the read has the field's static type when every declaring case agrees (`types.Identical`), else the error type.
- **Method call.** When `userMethod` finds none on V for a some-case receiver, `methodOn` looks at V's cases:
  - one case declares it → checked as that method (`callUser`);
  - several do → `argsAlone`, error type, no finding;
  - none → today's path.
- **Assignability.** In `accept`, a some-case read of V checked against a case type of V (optional unwrapped) gets no E3002.
- **Locals.** In `unsureInit`/`inferredInit`, an unannotated `let`/`var` initialised by a some-case read gets an unsure some-case fact. Kills remove it. A declared type gets none, as in 516.
- **Info.** Nothing new is recorded. The declaration holds E3605 and is broken, and §4.7's completeness covers non-broken declarations only. **No frozen-contract change.**
- **Prototype** (field part only, about 60 lines): the rows come out as designed. No E3003 at the field rows. E3002 "expected String, found Int" in the String-returning fn. E3003 stays at `nothere` and in the notVariant case. `go test ./internal/check/` passes with no golden churn.

**Spec text.** TYPES.md §6.6 "Conditions in error" (TYPES.md:675-684), replaced whole:
> **Conditions in error.** A row whose operand has the error type (§1) gives, on the side that row fills, an *unsure* fact for each path some reading of that operand would give: the paths that differ from `p` only in its part in error and whose root is declared before the condition, or `p` itself on both sides when the other operand of `p == e` is in error, or `p` with no case when the case of `p is c` names none (`E3605`), and then, when `p`'s type (an optional unwrapped) is a variant `V`, `p` of *some case* of `V`. A condition in error that is no row gives no facts. An unsure fact narrows `T?` to `T`, never to a case, and silences only the findings on that path's presence (`E3402`, `E3403`, `W3401`, a missing `none` arm, a `none` pattern) and, for a path of some case of `V`, those that some case of `V` avoids: a field of `p` that a case of `V` declares is no `E3003`, and has that field's type when every case declaring it gives the same type, else the error type; a method that one case of `V` declares is called as that case's, and one that several declare has the error type, its arguments checked alone; `p` where a case type of `V` is expected is no `E3002`. A member no case of `V` declares stays `E3003`, and every other use of `p` is judged at `V`. A local with no type annotation that an unsure read initialises keeps its `T?`, or its some-case fact, under an unsure fact, which kills remove. The facts after a statement keep no unsure fact that both sides of its own condition added (DECISIONS 516, D-SOMECASE).

**DECISIONS.**
> D-SOMECASE. **A path whose `is` names no case is of some case of its variant (TYPES.md §1, §6.6, §8.3; ERRORS.md E3003, E3002, E3605; amends 516).** When the case of `p is c` names no case of `p`'s variant `V`, the true side holds an unsure fact that `p` is of some case of `V`. A field or method of `p` that a case of `V` declares is then no `E3003`: a field has its type when every case declaring it agrees, else the error type; a method one case declares is checked as that case's, one several declare has the error type with its arguments checked alone. `p` where a case type of `V` is expected is no `E3002`. A member no case declares stays `E3003`, `is` on a non-variant gives no such fact, and everything else is judged at `V` (364). An unannotated local an unsure read initialises keeps the fact until killed. This replaces 516's known limit. Reason: v0.3 run (CHECK-E2102CASCADE review): `if reward is itme { total += reward.count }` reported `E3003 … has no field count`, with the hint to narrow, under a condition some reading narrows.

**Tests.** New file internal/check/testdata/findings/E3605_4.txtar (cites TYPES.md §6.6, D-SOMECASE).
- **Silenced rows** (each fails first today with E3003 or E3002): readX, sameCond (`and`), optPath (`V?`), method (one case), methodTwo (two cases; `need(v.f())` silent), twoTypes, letCopy (`let q = v; q.x`), passCase.
- **Rows that must stay**:
  - readNone: E3003;
  - wrongUse: E3002, expected String, found Int;
  - declaredLocal (`let q: V = v; q.x`): E3003;
  - varKill (`var q = v; q = other(); q.x`): E3003;
  - afterIf (`if v is zz { return 0 }`, then `v.x`): E3003;
  - notVariant: E3003;
  - otherVariant (`takeW(v)`): E3002;
  - nested `if v is b { v.y }`: typed Int.
- E2102_27 does not change.

**Unit.** CHECK-SOMECASE.
- Package internal/check. File sizes leave room: facts.go 296 lines, facts_unsure.go 177, chain.go 381, call.go 418, convert.go 335.
- Opus. 516 needed three review rounds for over-silencing.
- Size M: about 120 lines plus the txtar.
- `progen-nightly` once at milestone end.

**Forecast.** Medium-low risk; over-silencing is the risk, and the "stays" rows pin it. No Sovereign impact.

---


### 18.3 A broken layer's errors outside its blocks are its roots' cause (API-LAYERCAUSE, D-LAYERCAUSE)

**Facts.**
- Any syntax error in a layer file breaks the layer: `holdErrors` (internal/check/syntaxerr.go:164-166) sets `syntaxHeld[f.Layer]`. A declaration in a layer file is E1127, and the parser bails (parse_file.go:189-198).
- A broken active layer poisons every value it amends, silently (internal/eval/layers.go:66-80).
- R6's cause is computed in api/value_cause.go: `cause` (:15-29) → `brokenBy` (:48-68).
  - Tier 1 is the errors inside `sources(obj)` (:81-101): the declaration plus its active layers' amend blocks (`layerBlocks` :106-117, all blocks of a broken file since 514).
  - Tier 2 is the broken declarations those blocks name (`brokenNames` :120-136).
  - An error outside every block is in neither tier.
- API.md R6 (API.md:566-570) never received 514's "R6 reads a broken layer whole" sentence.

**Reproduction.** Probe `probes/zz_p9a_layersyntax_test.go` (api package, `siblingSrc`, layer `dev` active). At HEAD:

| Layer file | Check reports | Value cause |
|---|---|---|
| `}}} garbage` after `amend pk {…}` | E1127 dev.layer.canon:8:1 | `p:pk`: ErrNoValue "root p:pk", **0 findings** |
| `%%%` between `amend bb` and `amend pk` | E1116 8:1 | **both** `p:pk` and `p:bb`: 0 findings |
| `let zz: Int = 1` in the layer file | E1127 | 0 findings |
| control: an error inside a block | E1116 + E1117 | those two (good) |
| control: `amend nope` | E2102 | E2102 (good) |

**Cause.** `brokenBy`'s error tier never reads the rest of a broken layer file.

**Wrong verdict?** No. `canon check` reports the syntax error. But Value, Refs, Graph and an edit's re-check fail with nothing that explains why, against 503's "a partial list never looks complete".

**Ruling.** Fix in v0.4.

**Design** (api/value_cause.go):
- The error tier of `brokenBy` also reads, whole, every broken active layer file (`Info.Broken[Info.Defs[f.Layer]]`) that has a block amending obj.
- `brokenNames` keeps reading the blocks only, so the `layer` ident and the package line name nothing.
- R6 order does not change.
- The fix covers Value, Refs, Graph and the re-check, which all go through `snapshot.cause`.
- Prototype: 23 lines. The three rows give E1127 / E1116 (for both roots in "between"), and `go test ./api/` passes.

**Spec text.** API.md R6, appended after "…else those of the checker-broken declarations it depends on.":
> A broken active layer file (TYPES.md §1) is read whole: a root it amends takes as its cause the errors anywhere in that file, in its amend blocks or around them (a syntax error after the blocks, a declaration a layer file may not hold), else the broken declarations its blocks name; the let a block targets is never one of them (DECISIONS 514, D-LAYERCAUSE).

**DECISIONS.**
> D-LAYERCAUSE. **A broken layer's errors outside its amend blocks are its roots' cause (API.md R6; amends 514).** R6 reads a broken active layer file whole: a root it amends takes as its cause every error located in that file, inside or outside its amend blocks, else the broken declarations its blocks name. Reason: 514's known limit: a syntax error after the blocks (`E1127`, `E1116`) poisoned the roots with an empty cause, so `Value`, `Refs` and `Graph` failed `ErrNoValue` explaining nothing.

**Tests.** `TestBrokenLayerSiblingCause` (api/refs_brokenlayer_test.go:63) gains three rows: after the blocks, between the blocks (both roots), and a declaration in the file. Add Refs and Graph checks as `TestRefsFailureCarriesLayerFindings` does (cites R6, R7, R15). Each fails first with 0 findings.

**Unit.** API-LAYERCAUSE: package api, sonnet, S.

**Forecast.** Low risk.

---


### 18.4 An entry keeps its identity in a keyed list built by a literal or a conversion, or is refused (EVAL-LITKEY, D-LITKEY)

**Facts.**
- `keyedElems` (internal/eval/convert.go:114-131) gives every record element of a keyed list an identity by its key field (`withIdentity`, colls.go:226-238). Entries are included: they become re-keyed copies.
- It is called from `evalList` (lists.go:13-39; the hint is the let's collection) and from `convertList` (convert.go:97-111: comprehensions, function results, plain lists stored as keyed lists).
- Assignment behaves differently (512). `keepsKey` (assign.go:245-258) refuses with hard E4004 an element answering to another key; `slotIdent` (:322-332) keeps an entry's own identity.
- A let (root.go:26-28) or a field (colls.go:170-178) re-adopts its entries; `adoptEntry` (:218-223) keeps the identity key (DECISIONS 315, TYPES §6.3).
- TYPES §6.3 (TYPES.md:530-533) says "Copying, binding, passing and returning keep it". EVALUATION §4.1 (EVALUATION.md:205-215) states the assignment rule. Literals are not stated anywhere (512, DECISIONS.md:5847-5849).

**Reproduction.** Probes `probes/zz_litrekey.txtar` and `zz_litrekey2.txtar`. Setup: `tv: table V { z { n: "q" } }` and `uu: [V] keyed by n = [x, y]`. HEAD values:

| Shape | HEAD |
|---|---|
| `var xs: [V] keyed by n = [tv.z]; xs.contains(tv.z)` | false (`hasKey("q")` true) |
| `var xs = [uu.x]; xs.contains(uu.x)` | **false** |
| after `xs["x"] = uu.x`, `xs.contains(uu.x)` | **true** |
| a let `[uu.x]` | false (315) |
| a record field `[uu.x]` | false |
| conversion `pl(uu.x)` | false |
| comprehension `[v for v in uu]` | false |
| `[tv.z for i in [1]]` | `hasKey q` true, `hasKey z` false |
| fn result `[uu.x]` | false |
| map value `[uu.x]` | false |

**Cause.** `keyedElems` never asks whether an element already has an identity.

**Wrong verdict?** Not by the letter, because the behaviour is unspecified. It is still a visible inconsistency on valid programs: the same entry gives `contains` false through a literal and true through an assignment, and a mismatched entry is silently re-keyed by a literal but refused by an assignment.

**Ruling.** Fix in v0.4 with rule L1, the strictest reading consistent with 510, 512 and §6.3. A record that becomes an element of a keyed list through a list literal or a conversion is keyed by its key field:
- **(a)** A record without identity takes one by its key field: in the let's collection for a let's literal, else in a collection of the list's own. This is today's behaviour.
- **(b)** An entry whose identity key is its key-field key keeps its own identity, retirement included, as an assigned entry does.
- **(c)** An entry whose identity key differs is **E4004 `literal`**. It is a hard error at the element: the literal's item, or for a conversion the converted expression. The root aborts as for 512. The way out is a copy `{ ...e }`, or the key field written.

Unchanged around it:
- Repeated keys stay E3102 and are judged first.
- Lets and fields re-adopt as before (`let ls = [uu.x]` still holds ls's own x).
- A retired table entry kept under (b) keeps `retired` in a keyed list. This state is already reachable through 512's assignment.

**Design.**
- `keyedElems` gets the (b)/(c) branch.
- `evalList` passes item spans and returns nil after a failure.
- `convertList` returns nil after a failure and locates E4004 at its expression.
- E4004's messages split into variants. The existing `-` row becomes `slot` (same template), because ERRORS.md §1.1 forbids a `-` row beside a named variant; `assign.go:253` `.At` → `.AtSlot`. The new variant is `literal`. Regenerate with `go run ./internal/diag/cmd/diaggen -out internal/diag -runtime internal/gen`.
- **Prototype** (about 15 lines):
  - literal, conversion, comprehension, fn result and map value now give `contains` true; let and field stay false; every mismatch is E4004;
  - `go test ./internal/eval/`, `./api/`, `./internal/edit/`, `./internal/verify/`, `./internal/lsp/`, `./internal/views/` and the examples golden pass;
  - only `internal/build/testdata/builds/identity_members.txtar` fails. Its `let ks: [Row] keyed by code = [ta.old]` (id "old", code "z") is now E4004. It pinned today's re-key incidentally; its purpose is per-identity check runs (log-2026-11-01 EVAL-OWED).

**Spec text.**
- EVALUATION.md §4.2, after "A spread or a literal creates a value without identity.":
> A record that becomes an element of a keyed list through a list literal or a conversion (§4.3) is keyed by its key field. An entry whose key is that key keeps its own identity, as an assigned entry does (§4.1); an entry whose key is another is `E4004`, a hard error at the element (§7.1), since it would answer to two keys, and the way out is a copy, `{ ...e }`, which has no identity; any other record takes an identity by its key field, in the let's collection for a let's literal, else in a collection of the list's own. A let or a record field holding the list then re-adopts its entries (TYPES.md §6.3; DECISIONS 315, 510, 512, D-LITKEY).
- TYPES.md §9.1, after "Keys are unique (`E3102`, at evaluation).":
> An entry put in a keyed list keeps its identity when its key is its key field, and is `E4004` otherwise (EVALUATION.md §4.2).
- ERRORS.md E4004 codes row:
  - Owner becomes "EVALUATION.md §4.1, §4.2".
  - Meaning becomes "an element assignment gives a keyed-list element or table entry a key other than the one its slot holds, or a list literal or conversion puts in a keyed list an entry whose key is not its key field".
- ERRORS.md E4004 message rows:
  - `| E4004 | slot | key:Value, got:Value | `element assignment: the element's key {got} is not {key}, the key its slot holds` |`
  - `| E4004 | literal | key:Value, got:Value | `keyed-list element: the entry's key {got} is not {key}, its key field; write {{ ...e }} for a copy keyed {key}` |`

**DECISIONS.**
> D-LITKEY. **An entry keeps its identity in a keyed list built by a literal or a conversion, or is refused (EVALUATION.md §4.2; TYPES.md §6.3, §9.1; ERRORS.md E4004; follows 315, 510, 512).** A record that becomes an element of a keyed list through a list literal or a conversion (a comprehension, a function result, a plain list stored as a keyed list) is keyed by its key field. An entry whose key is that key keeps its own identity, as an assigned entry does (510); an entry whose key is another is `E4004` (`literal`), hard at the element, the root aborting as for 512; any other record takes an identity by its key field, in the let's collection for a let's literal, else in one of the list's own. A let or a field holding the list re-adopts its entries as before (315). The way out: a copy `{ ...e }`, or the key field written. This closes 512's known limit. Reason: v0.3 run (EVAL-KEYEDSLOTKEY): `var xs: [V] keyed by n = [tv.z]` re-keyed tv.z silently where an assignment refused it, and `[uu.x]` lost the identity an assignment keeps, so `xs.contains(uu.x)` was false by a literal and true by an assignment.

**Tests.** All fail first except the let/field pins.
- eval `testdata/findings/E4004_4.txtar`: a literal `[tv.z]`.
- eval `E4004_5.txtar`: a conversion `pl(tv.z)` and a comprehension.
- An eval membership test (e.g. `testdata/membership/literalkeeps.txtar`): `contains`, `==` and `indexOf` true for a var literal, a conversion, a comprehension, a fn result and a map value. Let and field stay false; these pins pass today. E3102 comes before E4004.
- `identity_members.txtar` rebuilt so it still pins per-identity checks: use `old { code: "old" }` with `check same: self == ta.old else …`, which fails at ks[old] alone. Read the regenerated diff.
- progen: E4004 already has a mutation operator (log :827).

**Unit.** EVAL-LITKEY.
- internal/eval (convert.go 173 lines, lists.go 355).
- Granted the build golden.
- Its ERRORS.md rows and the `E4004.At` → `AtSlot` rename land with S2.
- Opus, S.

**Forecast.** Low risk. The instrumented Resource check met **0** keyed-list elements that were existing entries: no new E4004 and no changed value.

---


### 18.5 Decided out, the record corrected: widening `types.Collection` (CHK-COLLOUT, D-COLLOUT) and warm decoding of some `load.dir` elements (D-PARTSOUT)

**Facts.**
- **The struct.** `types.Collection` (internal/types/composite.go:62-75) has Kind, Pkg, Name, `Owner *RecordType`, `FieldPath []string`, Elem, KeyedBy, Local. It is frozen (IMPLEMENTATION-PLAN §4.2). It cannot express a case owner, nor a map-value or list-element step.
- **The invariant.** IMPLEMENTATION-PLAN §4.7 says every identifier is in Defs, NameUses, Uses, Keys, Symbols or NameKeys. It exempts only the `.k` of an **amend path** into such a list (DECISIONS 470).
- **DECISIONS 470** (DECISIONS.md:4903-4913, a Louis call of 2026-11-05 adding NameKeys) says "as a value or as a key … (v0.4 widens Collection)". That parenthetical is the orchestrator's (log :402-403).
- **check.** `amendColl` (layers.go:197-209), `keyedReceiver` (chain.go:144-164) and `receiverColl` (index.go:343-366) all return nil for these lists. Such a `.k` gets `Selection{SelEntry, Obj: nil}` and no Keys.
- **eval.** Elements of these lists live in anonymous per-literal collections. They have no field identity (411, 510).
- **Consumers.** These read Keys/NameKeys collections:
  - eval interns every Keys collection (colls.go:47) and matches CollField by (owner, path) for identity (colls.go:100-145);
  - lsp keyAt/keyEntries (lsp/query.go:157-191);
  - edit refs (refbase.go:131-145, refnames.go:130-208, refinstance.go:153, refelemkey.go:74, staticpath.go:53);
  - ir only for literal and ident keys (translate_expr.go:131, :152).

  55 files branch on CollKind.

**Reproduction.**
- **(a) Oracle probe** (`probes/zz_p9a_collection_test.go`, which uses complete_test.go's `gaps`). Three gaps "Ident not in Defs, NameUses or NameKeys", in non-broken declarations, for value-form reads: `v.items.x` after `v is c`, `bag.m["k"].x` and `bag.ls[0].x`. **§4.7's invariant fails today for the value form, and its text does not exempt it.** Only the amend form is pinned (TestNameKeysKnownExemption, namekeys_test.go:190-215).
- **(b) API probe.**
  - Refs of `p:bag.m["k"][x]` and `p:bag.ls[0][x]` list only the layer line's `.x`, not the value reads.
  - Rename to y is **refused**: "edit rejected: it produces errors", by the re-check. R7 says a key read into a list that is no field is not a ref.
  - Rename of `p:bag.v.items[x]` (layer line only) is applied.
- **(c) Sovereign.** The instrumented Resource check found 0 value-form and 0 amend-form `.k` without a collection.

**Wrong verdict?** None. The cost is in tooling: no LSP definition for such a key, Refs misses value reads through a map value or list element, and Rename is then refused loudly with nothing written.

**Ruling.** Decided out.
- These lists have no identity to name; a Collection would name a type position, not a collection. The run log's own TENSION note (log :455) questioned the same kind of tooling-only collection for optional fields.
- A useful widening is not a check-only change. It touches the frozen struct under §4's review rule, eval's identity interning (`keyOf` has no case owner), lsp and edit, plus an R7 extension.
- Sovereign uses none of these shapes.
- Robustness before speed.
- No production code changes. No Louis call is needed (no contract change), but note it in the status file because 470 was his call.

**Spec text.** IMPLEMENTATION-PLAN §4.7: replace "unless it is the `.k` of an amend path into a keyed list reached through a variant case's field, a map value or a list element, which no `types.Collection` names in v0.3 (DECISIONS 470)," with:
> unless it is a `.k` naming an entry of a keyed list reached through a variant case's field, a map value or a list element (after any step that is no record field), in an amend path or as a value (`amend b { v.items.k: … }`, `v.items.k`, `m["a"].k`, `ls[0].k`): no let or record field owns such a list, so no `types.Collection` names it and none will; its key is looked up by name at evaluation (`Selection.Obj` nil) (DECISIONS 470, D-COLLOUT),

**DECISIONS.**
> D-COLLOUT. **A keyed list no let or record field owns stays without a `types.Collection` (IMPLEMENTATION-PLAN §4.7; amends 470).** 470's "v0.4 widens Collection" is decided out. A keyed list reached through a variant case's field, a map value or a list element has no identity of its own (TYPES.md §9.4; 411, 510), so its `.k`, in an amend path or as a value, is in none of Info's name maps, and §4.7 says so for both forms. The language server gives no definition for such a key; `Refs` lists its layer lines' key segments, not value reads through a map value or a list element (R7), and a `Rename` such a read would break is refused by the re-check. Reason: v0.4 planning (P9a): the value form was outside the invariant unlisted; a Collection there would name a type position, not a collection, change the frozen `types.Collection` and reach eval's identity interning, LSP and edit, for a shape Sovereign's Resource does not use (0 sites).

**Tests.**
- TestNameKeysKnownExemption gains three value-form rows, pinned as unrecorded.
- In complete_test.go, the SelectorExpr case of `namesNoObject` exempts `n.Name` for a SelEntry selection with nil Obj whose receiver list no Collection names, mirroring `uncollectedKeys`.
- The probe program then passes the oracle; it fails today with 3 gaps.

**Unit.** CHK-COLLOUT: internal/check tests only, sonnet, XS. Run it after CHECK-SOMECASE, since both touch the same package.

**Forecast.** None.

---

#### Warm decoding of some `load.dir` elements: decided out, the record corrected (D-PARTSOUT)

**Facts.**
- `Parts.Start` (internal/eval/memo_parts.go:104-136) keeps an element only when `pure && decoded == at && boundOnly && steps match` (:121; partState :144-158).
- Two kinds of default change that state:
  - a default building a record that owns a collection: it retags fresh records in place (colls.go:229) and adds origin links;
  - a default forcing a constant: it adds a read and charges that constant's steps.
- Such elements are unkept (:139-142).
- On an unchanged build the whole let is replayed. The cost appears when one file of that load changes.
- The constant shape is pinned on purpose: internal/build/testdata/incremental/dirparts.txtar's description says "served, it would leave that constant to be forced later, after mid, and charged in another order".
- `LoadParts` (:47-56) also declines element types that hold a dependent type.

**Reproduction.** Probe `probes/zz_p9a_parts.txtar` plus `zz_p9a_parts_internal_test.go`. Three load.dirs of 3 files:
- P: `q: Q = { name: "d", tt: [{ name: "t" }] }`
- Plain: `w: Int = 3`
- Konst: `w: Int = BASE`

PartsReplayed at HEAD:

| Step | Served | Meaning |
|---|---|---|
| unchanged | 3 | |
| plain a2 edited | 2 | NFR-02 holds |
| konst k2 edited, twice | 3, 3 | k1 and k3 decoded again |
| p p3 edited, twice | 3, 3 | p1 and p2 decoded again |

Warm equals cold at every step.

**Cost on Resource.** None. Resource/Config has no `load.dir` and no `load.csv` (14 `load(`, 7 `load.text(`). The benchmark twin (benchgen render_json.go:16) has only literal defaults, so every element is kept.

**Wrong verdict?** No.

**Ruling.** Decided out, as a documented limit. Serving such elements would need a replay protocol around NFR-02's only staleness guard: forcing order, step charges, and the identities decoding gave. That is exactly what the brief and robustness-before-speed forbid, for no measured gain.

**Spec text.** None (NFR-02 does not mention load.dir per file).

**DECISIONS.**
> D-PARTSOUT. **A load.dir element whose decoding has side effects is decoded again, by design (IMPLEMENTATION-PLAN §7.6 NFR-02; amends 502).** 502's "known limit, v0.4" is decided out: an element whose decoding forces a constant, or whose defaults build or yield a record owning a collection, or whose type holds a dependent type, is decoded again whenever a file of its load changes, while every other element is served. Serving it would need the memo to replay the forcing order, the step charges and the identities its decoding gave, around NFR-02's only staleness guard. Reason: v0.4 planning (P9a): Sovereign's Resource has no load.dir (0 of 21 loads) and the benchmark's twin keeps every element; correct either way.

**Unit.** None.

---


**Note for Louis's status file:** DECISIONS 470 was Louis's call (2026-11-05, adding `NameKeys`); its parenthetical
"(v0.4 widens Collection)" was the orchestrator's. D-COLLOUT decides that parenthetical out with the evidence above; no
contract changes. It is information, not a question.

### 18.6 An open range wraps past the largest `Int` (EVAL-OPENRANGE, D-OPENRANGE)

- [reading, §4's research] `for x in a..` iterates an open range in the evaluator (`internal/eval/lists.go:337-345`):
  `n++` with no overflow check, so past `INT64_MAX` the loop variable wraps to `INT64_MIN` and the loop continues with
  wrong values until the step budget stops it (`E4401`).
- That is a wrong value, a bug under §0's bar.
- **Ruling:** the range iterator signals `E4101` `integer` (the integer-overflow code, CONFORMANCE §3) at the range
  expression, as `evalRange` reports `a..=b`, when the next value would pass the largest `Int`, before binding it; a
  closed range is unaffected (`..=` up to `INT64_MAX` is already `E4101` before the first iteration, `ops.go:242-256`).
- > D-OPENRANGE. **An open range stops with `E4101` before it passes the largest `Int` (EVALUATION.md §6.1; TYPES.md §13.3).** Iterating `a..` signals `E4101` when the next value would exceed the largest `Int`, instead of wrapping to the smallest. Reason: v0.4 planning (P1): the iterator's unchecked increment wrapped, giving wrong values until the step budget stopped the loop.
- Test: `internal/eval` findings txtar `for x in (9223372036854775806)..` with a `break` after three values expects `E4101`
  at the third step; it fails first (today the third value is `-9223372036854775808`). Spec text (S1): EVALUATION §6.1's
  bullet "`a..=b` with `b` the largest `Int` is `E4101`." becomes "`a..=b` with `b` the largest `Int` is `E4101`, and
  iterating `a..` is `E4101` at the step that would pass the largest `Int` (DECISIONS D-OPENRANGE)."
- Unit EVAL-OPENRANGE: `internal/eval` (`lists.go`), opus (an evaluator semantics change), XS.

### 18.7 Run-log notes outside this section

None in this pass's scope.
- Those for other passes: 508 (JSON repair → P9b), 513 (`where` leaf and invalid leaf per path → P10), 515 (canon test's second check → P10).
- The "queued" and "v0.3" limits in 494, 496 and 506 are edit work → P9b.
- 497, 504 and 510's limits were closed by 502, 510 and 512.

These run-log notes are not in DECISIONS and not ruled here, so the ADR should list them as owed:

| Log line | Note | Suggested owner |
|---|---|---|
| log-2026-11-06.md:417 | "asCopy equal-fields branch returns r without a record-level invalid mark" (internal/verify/walk.go:128-137, `return r` when fields are equal). Could hide a finding, i.e. a possible wrong verdict, though the log says low confidence | an opus recon |
| :506 / :508 | EVAL-DEEPOWNER residual walk-order cases | eval |
| :531-532 | TYPES §10.2: may `ref v.f.g` read through an applied-record field? `keys()` infers a let-path ref that a written one refuses (E3504) | check gap |
| :570 | an enum non-member symbolic amend key fails only at application (E1905) | P9b |
| :102, :124, :199 | grammar/layer gaps (enum- or Int-keyed top-level list not amendable; `if.w` vs WORD; a non-word table key via amend `[k]`) | P9b |

---


All five are ruled in §20 (VERIFY-ASCOPYMARK, 478's closure, CHECK-REFAPPLIED, the enum non-member amend key decided
out, SYN-AMENDHEAD and CHECK-AMENDTABLEKEY).

### Units of §18

| Unit | Packages and files (exclusive) | Tier | Size | After |
|---|---|---|---|---|
| CHECK-SOMECASE | `internal/check` (`facts.go`, `facts_unsure.go`, `chain.go`, `call.go`, `convert.go`; `E3605_4.txtar`) | opus (516 needed three rounds against over-silencing) | M | the check queue (§22.2) |
| CHK-COLLOUT | `internal/check` tests (`namekeys_test.go`, `complete_test.go`) | sonnet | XS | CHECK-SOMECASE |
| EVAL-ENTRYSPAN | `internal/eval` (`run.go`, `root.go`, `lists.go`, `records.go`); granted `internal/edit` (`index.go`, `walk.go`, `spelling.go`, `index_internal_test.go`), `internal/cli/testdata/commands/graph_json.txtar` and `internal/build/testdata/builds/identity_members.txtar` | opus | S | the eval queue; its edit files after the edit queue's units |
| EVAL-LITKEY | `internal/eval` (`convert.go`, `lists.go`); granted `internal/build/testdata/builds/identity_members.txtar` | opus | S | EVAL-ENTRYSPAN (both edit `lists.go`) |
| API-LAYERCAUSE | `api` (`value_cause.go`, `refs_brokenlayer_test.go`) | sonnet | S | S2 |
| EVAL-OPENRANGE | `internal/eval` (`lists.go`) | opus | XS | EVAL-LITKEY (`lists.go`) |

**ERRORS.md (S2):** `E4004`'s `-` row becomes the variant `slot` (same template; ERRORS §1.1 forbids a `-` row beside a
named variant) and gains `literal` (rows above); the meaning row widens. S2's go-dev renames `E4004.At` → `AtSlot`
(`internal/eval/assign.go:253`).

## 19. Owed edit and layer items (DECISIONS D-RECHECKPLAIN, D-JSONREPAIR2; amends 506, 508)

v0.3's reply leaves three edit items owed: the re-check against the base under active layers (506), `Refs` under a
replaced layer entry (506), and the JSON repair limits (508). The planning probes reproduced each at `cbcd0eee` (in a
scratch copy, `/var/tmp/canon-040-plan/P9b/src/api/p9b_*_test.go`) and found three more shapes (NB1-NB3). The reply
said none of the owed items gives a wrong verdict on valid input; the probes show that two of them do (19.1, and NB1-NB3
of 19.3), so they are bugs under §0's bar and are fixed here.

### 19.1 RECHECKBASE: the edit re-check skips the plain project's worlds while layers are active (DECISIONS 506, first known limit)

#### Facts
- `internal/workspace/edit.go:239-270` `recheck` does this:
  - `AnalyzeOnly(ctx, at, pkgs)` runs on `After` with the snapshot's own options, so with `Options.Layers`.
  - Then `o.layered(…)` (`internal/workspace/layers.go:11-20`), which goes to `build.(*Analysis).Layered` (`internal/build/layers.go:27-43`).
- `layerParts` (`layers.go:62-79`) analyses only `inactiveLayers(units, pkgs, active)` (`:90-99`), each as `active ++ [L]`.
- So, with `Options.Layers = [dev]`, the re-check judges `[dev]` and `[dev, L]`. It never judges `[]` (the base) or `[L]` alone. Plain `canon check` judges exactly those two (469).
- 474's "a clean edit adds no analysis" is about the Undo no-value check (E21's step after the re-check). The extra analyses here are E18's job. 463 set the precedent: one analysis per inactive layer, measured at 13/20/60/313 ms for 0/1/10/50 layers, and accepted as robustness before speed.

#### Reproduction at HEAD

**Probe 1** (`api/p9b_recheckbase_test.go`, `TestP9bRecheckBase`):
- Fixture: `baseKeySrc` (from `api/edit_rename_basekey_test.go`) plus `const KX = "x"` and `let ix: Int = bb.oo[KX].w`. The layer is `baseKeyLayer` (`amend bb { oo: [{name:"x",w:1},{name:"z",w:9}] }`). `dev` is active.
- Action: `Rename("p:aa[second].oo[x]", "z")`.
- Output:
  ```
  Rename under dev: err=<nil>
  Applied=true findings=6        (all W1002)
  Check with no layer: … E4002 p/p.canon:22 no key x in bb.oo (layer "")
  Check with dev:      (W1002 only)
  ```
- `Refs` with `dev` active lists nothing for the `KX` read.

**Probe 2** (`api/p9b_recheckbase2_test.go`, `TestP9bRecheckSingleLayer`): a layer judged alone.
- Fixture: as above, plus `let cc: S = { name: "c" }` and `p/qa.layer.canon` = `amend cc {\n  w: bb.oo[KX].w\n}`. Only `dev` is active.
- Output:
  ```
  Rename under dev: err=<nil>   Applied=true errors=0
  check [] error:   E4002 p/qa.layer.canon:5 no key x in bb.oo (layer "qa")
  check [qa] error: E4002 p/qa.layer.canon:5 no key x in bb.oo (layer "")
  ```

#### Cause
E18's re-check runs only the session's worlds (A and A plus each inactive L). The edit writes base files, which the plain worlds (`[]` and each `[L]` alone) also read.

#### Verdict
A wrong verdict: an edit the edit API accepts leaves `canon check` (no flags, the CI gate) failing.

#### Ruling
While `Options.Layers` is not empty, the re-check also judges the worlds plain `canon check` judges. Probe 2 shows that a base-only fix would leave half the class open, so both kinds of world are covered:
- the base world `[]`, over the affected packages;
- each declared layer alone, `[L]`, over the affected packages importing L's declarer. "Declared" means by the re-checked packages or their imports, in name order. `[L]` is skipped when it equals the session's own stack.

What stays the same:
- `canon check --layer`, build, test and watch keep 469's worlds. `Check` and the W13 events are unchanged.
- 474's Undo check is unchanged.
- With no active layer nothing changes: the plain worlds are then exactly today's.

#### Design
**`internal/build/layers.go`**
- `LayerRun` gains `Plain bool`.
- `Layered` keeps its signature. A new `func (a *Analysis) LayeredAll(ctx context.Context, res *Result, lr LayerRun) (LayerOut, error)`,
  with `LayerOut{Result *Result; Stacked, Plain []*Analysis}`, carries the plain analyses. `Layered` wraps it; only
  `workspace.layered` reads `Plain`, so `Layered`'s callers (`internal/build/tests.go:175`,
  `internal/workspace/layers_internal_test.go:117`) do not change.
- In `LayeredAll`, when `lr.Plain && len(active) > 0`:
  - `base := a.r.p.WithLayers(nil).WithCache(nil).AnalyzeOnly(ctx, lr.Pkgs)`.
  - `singles := base.layerParts(ctx, lr.Pkgs)`, which reuses today's code: in `base` every declared layer is inactive. Drop the part whose stack equals `active` when `len(active) == 1`.
- Merge order:
  1. the session (`newMerge`);
  2. the base part, named `""`;
  3. the stacked parts (463);
  4. the singles.
- `LayerOut.Stacked` holds the stacked analyses, as `Layered`'s slice does today, and `LayerOut.Plain` the plain ones.

**`internal/build/layermerge.go` (`merge.add`)**
- The base part's finding keys go into a new `baseWorld map[findingKey]bool`.
- A later part's finding whose own `Layer` is `""` before naming, and whose key is in `baseWorld`, is skipped: a base break blames no layer.
- The 472 key (finding plus layer) stays for everything else.

**`internal/workspace/layers.go` (`layered`)**
- Call `LayeredAll` with `Plain: true`.
- Append the reads of the plain analyses (`a.Consulted(pkg)` for each `a.Selected()`) to `o.layerReads` (S5).
- `o.layers` (handed to `keepEvent`, `edit.go:270`) stays the stacked set only, so the event remains `Check`'s.

Other notes:
- `RenameName`, DryRun and AllowErrors all go through `recheck`, so they are covered.
- Cost, in a layered session only: plus one analysis, plus one per declared layer. On Resource it is 0 (no layer files).

#### Spec text

**API.md E17a, second bullet.** It becomes:
> - after the ops, the affected packages (E17, E18), and, once per inactive layer E18 checks, the affected packages importing a package that declares it, under the active layers and that one last; and, while layers are active, the affected packages once with no layer, and, once per layer E18 checks alone, the affected packages importing a package that declares it, under that layer only (DECISIONS D-RECHECKPLAIN);

**API.md E18.** Append after "…each naming its own (DECISIONS 472).":
> While `Options.Layers` is not empty, the re-check also judges the worlds `canon check` judges without layers, since the edit writes the files they read: the affected packages are analysed once with no layer, and, for each layer that they or a package they import declare, in name order, the affected packages importing its declarer are analysed with that layer alone, unless that layer alone is `Options.Layers`. A finding these analyses add joins `Findings` and counts for E19 as the re-check's own: one the analysis with no layer adds names no layer, one a layer alone adds names that layer (F11), and a finding of a layer alone that no amendment of it produced and that the analysis with no layer also has is the base's and is not repeated. What they consult joins the staleness check (S5). A watch event still reports `Check`'s findings (W13): these analyses are the edit's alone (DECISIONS D-RECHECKPLAIN).

**DECISIONS 506, in-place note:**
> (Amended <date>: the first known limit is closed by D-RECHECKPLAIN; 474's "a clean edit adds no analysis" concerns its Undo check, which still adds none, not E18's re-check.)

#### DECISIONS text
> D-RECHECKPLAIN. **An edit made while layers are active is also re-checked in the worlds `canon check` judges without layers (API.md E17a, E18, E19, S5; extends 463; closes 506's first known limit).** While `Options.Layers` is not empty, the re-check analyses the affected packages once with no layer and once per declared layer alone (in name order; the stack the session already analyses is not repeated). A finding these analyses add refuses the edit as the re-check's own (E19), named by no layer or by that layer (F11); a base finding is not repeated under a layer that did not produce it. `canon check --layer`, build, test and watch keep 469's worlds; 474's Undo check still adds no analysis. Cost: one analysis plus one per declared layer, only in a layered session. Reason: v0.3 run (EDIT-REFS4 review) and the v0.4 planning probes: under an active layer, a rename whose base read the layer masked (`bb.oo[KX]`) was written and left `canon check` failing with `E4002` in the base; one whose break only a layer alone shows (`qa`'s `bb.oo[KX]` with `dev` active) left it failing with `E4002` named `qa`.

#### Tests
All fail first unless marked as a pin. Each cites API.md E17a, E18 or E19.
1. `api/edit_recheck_plain_test.go` `TestRecheckJudgesTheBase` (E18, E19): probe 1's fixture.
   - Without AllowErrors: `*RejectedError`, `Findings` holds `E4002` at `p/p.canon:22` with `Layer ""`, nothing written.
   - With AllowErrors: Applied, same finding.
2. `TestRecheckJudgesEachLayerAlone` (E18, F11): probe 2's fixture. Refused, with `E4002` at `p/qa.layer.canon:5`, `Layer "qa"`.
3. `TestRecheckBaseFindingOnce` (E18, F11): probe 1's fixture plus a `qa` that amends only `cc`. Exactly one `E4002` at `p/p.canon:22`, `Layer ""` (no second copy named `qa`). Fails first: today there are zero.
4. `internal/workspace` `TestRecheckNoLayersNoPlainAnalysis` (E17a): with `Options.Layers` empty, the outcome holds today's analyses only. A pin; prove it can fail by forcing `Plain`.
5. `internal/workspace` `TestEditEventKeepsCheckWorlds` (W13): after an AllowErrors layered edit that writes a base-world error, the event's findings equal `Check`'s on the published snapshot. A pin.
6. `internal/workspace` `TestRecheckPlainReadsJoinStaleness` (S5):
   - `qa` amends `cc { w: if bb.oo.hasKey("y") { load("w.json").w } else { 0 } }`, `dev` active. `dev`'s literal has no `y`, so only `[qa]` reads `w.json`.
   - `w.json` changing between `Base` and the edit gives `ErrStale`.

#### Unit
**RECHECK-PLAIN** (opus: concurrency, merge determinism, S5).
- Granted: `internal/build` (`layers.go`, `layermerge.go`), `internal/workspace` (`layers.go`, `edit.go`, `editscope.go`, and a new `recheck_plain_internal_test.go` for tests 4-6) and one new api test file.
- Size S-M, after the spec-sync step.
- Before it lands, the 48,550-verdict Editable/Apply parity walk (`apply_parity_walk_test.go`) runs again and stays clean.

#### Forecast
About 120 lines of code and 350 of tests. Edit latency in a layered session is about 2x today's layered cost. The edit bench runs without layers, so it is unchanged.

---

### 19.2 Refs omits a read under a layer-replaced entry (DECISIONS 506, second known limit)

#### Facts
- `internal/edit/refs.go:273-301`: `names(coll)` decides by `instanceAt(coll)` whether a let path's collection is the target's instance. `instanceAt` is `letPathEntries` (`:303-310`), which is `withProduced(collEntries(res.Target))`: the current (layered) entries and their `Produced` origins only.
- When a layer line replaces the copy's **only** shared entry in place, that entry is the layer's own (486, `Produced(e) == e`). No entry is then of the target's instance, so `names` is false and the `code` ref is dropped.
- The rename path does not have this gap. `refbase.go:45-71` (`keyBase`, `replaced`) consults `History` (the base evaluation, 489), and Rename's scan runs on the no-layer plan (466/494).

#### Reproduction (`api/p9b_refsreplaced_test.go`)
- Fixture: second's oo is `[{name:"x",w:3}]` (one entry), `let bb: A = { ...aa.second, id: "third" }`, `let rw: Int = bb.oo.x.w`. The layer is `amend bb { oo.x: { name: "x", w: 5 } }`.

| one entry, replace in place | Refs | Rename result |
|---|---|---|
| layer active | `layer p/dev.layer.canon:5, layer p/dev.layer.canon:5` (**no `code p/p.canon:20`**) | `let rw: Int = bb.oo.z.w` and the layer line becomes `oo.z: { name: "z", w: 5 }` |
| layer inactive | `…, code p/p.canon:20` | same rewrite |

- The two-entry variant and the amend-below variant list `code p/p.canon:20` in both states.

#### Verdict
A wrong answer from the `Refs` read API (it breaks 489's "Refs lists exactly what Rename rewrites"). Not a wrong write: Rename is right.

#### Ruling
Fix in code. No new spec rule is needed: 506 already says such a token "is listed under the target".

#### Design
`instanceAt`, and only it, also reads the base evaluation's entries:
- for each entry `e` at the path, every version `s.a.History(append(res.values(), e)...)[1:]`;
- every entry of each earlier version of the collection, `s.a.History(res.values()...)[1:]`.

This mirrors `keyBase` and `replaced`. `letPathEntries` is unchanged, because Graph's scan reads it (`graphscan.go:131`).
Test `TestGraphUnchangedUnderReplacedEntry` (cites API.md R11): the fixture with a value `ref bb.oo` keyed `x`, layer
active, gives today's edges. It is a pin; prove it can fail by routing the History entries through `letPathEntries`.

#### Spec text
None. DECISIONS 506 takes an in-place note:
> (Amended <date>: its second known limit is closed: `Refs` lists such a read, as 489 and this item require.)

#### Tests
`api/refs_replaced_entry_test.go`, citing API.md R7, E11 and DECISIONS 489, 506:
- `TestRefsListsReadUnderReplacedOnlyEntry`: the table above, active, wants `layer …:5, layer …:5, code p/p.canon:20`. Fails first.
- `TestRefsRenameParityUnderReplacedEntry`: read forms `bb.oo.x.w`, `bb.oo["x"].w`, `bb.oo.hasKey("x")`, `{ref bb.oo: Int} = { x: 1 }`, through `dd = { ...bb }`, and through `ee = [{ ...bb, id: "e" }]`, each active and inactive.
  - Assert set equality: the `p/p.canon` lines `Refs` lists (value/key/code) equal the lines the Rename changes (by line diff), or the Rename is refused `computed` with Detail naming them (506).
  - The Undo restores the bytes.
- `TestGraphUnchangedUnderReplacedEntry` (R11): the pin of the Design above.

#### Unit
**EDIT-REFSBASE**: `internal/edit` (`refs.go`); opus; XS-S; in the edit queue.

---

### 19.3 The JSON repair limits (DECISIONS 508's known limits), ruled separately, plus three shapes found here

#### Facts
- `internal/edit/applystatic.go:50-87` (`sourceOp`) gives a root with no value to `dirSource` (`applystaticdir.go:40-50`).
  - `dirSource` refuses with the root's `cause` when there is an `at:` argument (`:47`), or when the op is not in `dirOps`.
- A single-file `load()` is no `load.dir`, and `statedEntries` needs a `.canon` literal (`applystatic.go:131-145`), so every op ends at `cause`.
- `dirTable.field` (`:119-133`) refuses `Inline`, `Pairs`, a `WirePath` with more than one segment, inputs, computed types and drivers.
- `retireDir` (`:320-345`) refuses `"$retired": false` (`:336-337`).
- `entry` (`:93-115`) refuses a key two files state (`:108-110`).
- `setEntryDir` (`:195-228`) refuses any `$retired` member (`:204-206`).

#### Reproduction (`api/p9b_jsonrepair_test.go`, `api/p9b_jsonrepair2_test.go`, `api/p9b_dirat_test.go`, `api/p9b_globundo_test.go`, `api/p9b_jsonroot_test.go`)

| shape | op | today |
|---|---|---|
| (a) `table T = load("ts.json")`, b is `{"v":"x"}` (E7110) | Remove b, Set b.v, Set b, Set a.v, AddEntry c | every one `op 0: …: value could not be computed: root d:ts` |
| (a') same, file does not parse (E7109) | Remove b, Set a.v | same ErrNoValue (485: right) |
| (b) `load.dir("ts/*.json", at: "t")`, b wrong type | Remove b, Set b.v, Set a.v | ErrNoValue |
| (c) record with `p: Int = 0 @json(path:"leg.p")`, b wrong type | Set b.p, Set a.p, Reset a.p | ErrNoValue. **Whole `Set d:ts.a {v:5,p:3}` applies; its Undo restores the bytes.** Set b.v applies with undo 0 (508) |
| (d) stable, `b.json` = `{"$retired": false, "v": 1}` (E7110) | Retire b | ErrNoValue. Set b.v is rejected (the error stays); Remove works |
| (e) `ts/**/*.json`, `x/a.json` and `y/a.json` (E3102) | Remove a, Set a.v | ErrNoValue. Ops on b work (rejected for the remaining E3102, as any sibling edit is) |

Shapes found here:

| shape | op | today |
|---|---|---|
| **NB1**: valued `load.dir("ts/*.json", at:"t")` | AddEntry c | rejected: `E7106 d/ts/c.json:1 at: "t": no member "t" at #` (N5 wrote the bare element) |
| **NB1**: same | Remove a | **Applied; Undo `[addEntry a {v:1}]` is rejected (E7106): a dead Undo** |
| **NB2**: valued `load.dir("ts/**/*.json")` | Remove a | **Applied (with or without AllowErrors); Undo `[addEntry a]` fails `NotEditable order` (N4): a dead Undo** |
| **NB3**: `let ts: [T] keyed by k = load("ts.json")` with one bad element | Set of the whole root `d:ts`, Set ts[b].v, Remove ts[b] | every one ErrNoValue, against E19's "any other root with no value takes a `Set` of the whole root" |

For reference, the valued forms the repairs must match:
- single file, `Remove a`: Undo `[addEntry a {v:1}, move a 0]`;
- AddEntry: appended last;
- Move: reorders members;
- Retire: `"$retired": true` first;
- the same under `at: "items"`.

#### Rulings
- **(a) Single-file `load()` table: FIX.** A refused promised edit (309, E19).
  - When the document parses, repeats no key on the path to the table node or among its members, and the node at `at:` (a `*`-free path) is an object, plan from it, one member per entry:
    - Remove deletes the member. Its inverse is AddEntry plus Move to the old position, as on the valued path.
    - Set and Reset of an entry or a plain field write through the member's object, as `dirTable` does. Set of a whole entry uses `setNode`.
    - AddEntry appends a member last.
    - Move reorders members; its inverse moves back.
    - Retire writes `"$retired": true` as the first key of the member's object (stable only).
  - A file that does not parse or repeats a key keeps ErrNoValue (485).
  - An old value held in error has its inverse left out (508). Other old values are carried as E23 Source literals.
- **(b) `load.dir` with `at:`: FIX** in the same mechanism.
  - Each file's entry object is its node at the `at:` path: names and `[n]` indices; a `*` cannot type a table.
  - A file whose `at:` node is missing or not an object keeps the root's refusal for Set, Reset and Retire. Remove still deletes the file.
- **(c) Non-plain fields (`@json(path:)`, `inline`, `pairs`): DECIDED, keep the refusal.**
  - Their members are placed relative to the evaluated record (471 and 479's unknown-key rules need the old value). The way out is the whole entry's `Set` (probe verified).
  - One case has no way out: a `partial` load whose entry holds unknown keys refuses even the whole Set (probe: ErrNoValue). That is safe: nothing is lost silently (471).
  - The record is corrected: this was a rule, not owed work.
- **(d) `"$retired": false` under `Retire`: FIX.**
  - Retire removes the `false` member and writes `"$retired": true` first (E10). The old value is held in error (E7110, so 508 applies) and Retire has no inverse (E4).
  - A whole-entry `Set` of such a file writes the object without the member (the entry not retired), its inverse left out (held in error).
- **(e) Duplicate stems: DECIDED OUT.**
  - A key two files state names no single entry, and no value path can choose a file. ErrNoValue with the root's cause (E3102 names both files) is the honest answer; the way out is the file system.
  - Ops on other keys already work. The record is corrected.
- **NB1: FIX.** N5 under `at:` writes the element wrapped:
  - one single-member object per name segment, outermost first;
  - a one-element array per `[0]` segment;
  - any other index refuses AddEntry with `ErrNotEditable` `format` (the file could not hold the element alone).
  - The Remove's inverse then applies.
- **NB2: FIX** (applies 466's last sentence, "an edit whose E23 Undo an operation would refuse is refused before anything is written").
  - A `Remove` of a `load.dir` element whose re-adding N4 cannot place (no `@files`, and `globPlace` refuses) is refused up front: `ErrNotEditable` `order`, Detail "give the let a @files template, so a re-added entry has a path".
  - The exception is an old value held in error (no inverse, 508), so 309's repair of a broken entry stays possible.
  - This needs a new W5 allowlist entry, pinned by a Followed test.
- **NB3: FIX.** E19's whole-root `Set` of a root with no value whose initializer is a JSON `load` writes the file's top-level value, or the node at `at:`, in canonical source layout (M9). Its inverse follows 508.
  - Element ops on such a non-table root stay ErrNoValue: E19 promises only the whole-root Set.

#### Spec text

**API.md E19.** "On a root table with no value, `Remove`, `Retire`, `AddEntry`, `Move`, and `Set`/`Reset` of an entry or its field are written from source, a `load.dir` table from the files its walk matches (DECISIONS 508); any other root with no value takes a `Set` of the whole root." becomes:
> On a root table with no value, `Remove`, `Retire`, `AddEntry`, `Move`, and `Set`/`Reset` of an entry or its field are written from source: a `.canon` literal from its items, a `load.dir` table from the files its walk matches and a single-file `load` table from its file's object, each read at its `at:` path (DECISIONS 508, D-JSONREPAIR2); a field whose wire form is no single member of its entry's object (`@json(path:)`, `inline`, `pairs`) takes only a `Set` of its whole entry there, and a `partial` load's entry holding keys no field claims not even that (DECISIONS 471). A file that does not parse or repeats a key, and a key two files of a walk state, keep the root's error. Any other root with no value takes a `Set` of the whole root, a JSON-loaded one written into its file at its `at:` path.

**API.md E10.** Append:
> On a table with no value, a `Retire` of an entry whose object holds `"$retired": false` replaces that member by `"$retired": true` as the first key (D-JSONREPAIR2).

**API.md N5.** "A new JSON element file contains the element's wire form in canonical source layout." becomes:
> A new JSON element file contains the element's wire form in canonical source layout; under a `load.dir` with `at:`, nested in a one-member object per name segment of the path and a one-element array per `[0]` segment, so the load reads it back; an `at:` path with any other index is `ErrNotEditable` `format` (D-JSONREPAIR2).

**API.md N4.** Append after "…requires `@files`, else `ErrNotEditable` with reason `order`.":
> So does a `Remove` of such an element whose Undo would re-add it (E23, DECISIONS 466), before anything is written, unless its old value is held in error (E22).

**API.md W5.** After "'remove that line first' for a `Rename` that exactly one layer line blocks" insert:
> ; "give the let a @files template, so a re-added entry has a path" for a `Remove` of a `load.dir` element its Undo could not place (N4)

**API.md §7.2, the `format` reason row** (`:954`): before its closing `|`, append:
> ; an `AddEntry` into a `load.dir` whose `at:` path holds an index other than `[0]` (N5)

**DECISIONS 508, in-place note:**
> (Amended <date>: its known limits are ruled by D-JSONREPAIR2.)

#### DECISIONS text
> D-JSONREPAIR2. **A single-file JSON table, a `load.dir` with `at:` and a JSON-loaded root are repaired from their files; `"$retired": false` takes a `Retire` (API.md E10, E19, N4, N5, W5; amends 508; applies 466).** A root table with no value that a single-file `load` reads is planned from its file's object at its `at:` path, as 508 plans a `load.dir` from its files, and a `load.dir` with `at:` reads each file at that path. A new `load.dir` element under `at:` is written nested so the load reads it back. Any other JSON-loaded root with no value takes a `Set` of the whole root, written into its file. `Retire` of an object holding `"$retired": false` writes `true` first; a whole-entry `Set` drops it. A field whose wire form is no single member of its object takes only a whole-entry `Set` there, and a `partial` load's entry holding keys no field claims not even that (471); a stem two files share keeps the root's error, its way out the file system. A `Remove` whose re-adding N4 cannot place is refused up front (466). Reason: v0.3 known limits (508) and the v0.4 planning probes: every op on such roots was `ErrNoValue`; an `AddEntry` under `at:` wrote a file its own load could not read (`E7106`), and a `Remove` under `at:` or a `**` glob was written with an Undo that could not apply.

#### Tests
`api/edit_poisoned_file_test.go` (new) and `api/edit_dir_undo_test.go` (new); each fails first on unchanged files. Each test cites API.md E19, E22 and E23, plus N4/N5 where they apply.
- Shape (a): a Remove, Set and AddEntry row each. The Undo form equals the valued table's (the `TestEditPoisonedDirUndoForm` pattern), and the bytes come back after the Undo.
- Shape (a'): stays ErrNoValue. A pin.
- Shape (b): rows at `at: "t"`.
- Shape (c): a whole Set applies (pin); a field Set stays ErrNoValue (pin).
- Shape (d): Retire writes `{"$retired": true, "v": 1}`.
- Shape (e): ErrNoValue on the shared key (pin), and an op on another key applies with AllowErrors (pin).
- NB1: AddEntry under `at:` writes `{"t": {"v": 7}}` and checks clean; Remove's Undo applies and restores the bytes.
- NB2: Remove in a valued `**` table without `@files` is `ErrNotEditable` `order`, nothing written. With `@files` it applies and its Undo applies (Followed test). A broken entry's Remove still applies.
- NB3: Set of the whole root writes `ts.json` and the root evaluates.

#### Units
- **EDIT-JSONREPAIR2**: `internal/edit`. A new `applystaticfile.go` (about 250 lines), plus `applystaticdir.go` (`at:` and Retire), `applystatic.go` (the route) and `place.go` (N5). `applystaticdir.go` is at 373 lines, so the `at:` helper goes in the new file. A `jsonsrc` node-at-path helper goes in `internal/edit/atpath.go`, which already parses `at:`. Opus, M.
- **EDIT-DIRUNDO**: `internal/edit` (`applyremove.go`, `applystaticdir.go` `removeDir`, `place.go` `globPlace`, `layersite.go` W5 allowlist). Opus, S, after JSONREPAIR2 (same package).

#### Forecast
About 450 lines of code and 500 of tests. Resource has no `load.dir`, no `at:` and no JSON table load (its 14 single-file loads are `[SkeletonBone]` lists from `@source`), so Sovereign is unaffected.


## 20. Every owed line of the v0.3 run, ruled

ADR-0026 ruled every item of v0.2's owed list; this section does the same for v0.3. Every line that says owed, a
documented or known limit, a CLEANUP nit, parked, or "to the v0.4 list" in `log-2026-11-02.md` (from the run's S0),
`log-2026-11-03.md`, `log-2026-11-06.md`, the v0.3 reply, `meta/state.md` and `meta/plan.md` was verified at `cbcd0eee`
(by reading the code or the spec, or by a probe) and given a ruling. Items other sections own are not repeated: the
speed items (§17), ENTRYSPAN, the `E3605` and 516 false `E3003`s, 514's empty cause, EVAL-LITERALREKEY,
`types.Collection` and 501's warm decode (§18), ADR-0026 §19's named items (§14-§16), and the formulas.

Legend: **bug** = a wrong verdict, crash or hang, or a refused promised edit (fixed in v0.4, §0); **limit**;
**wording** = spec text (S1 applies it); **nit** (TIDY, §22.2); **process**. "Synced" means the text is
present at `cbcd0eee` (the v0.3 run's spec syncs).

### 20.1 log-2026-11-02 (v0.3 S0 to waves D-E)

| # | Item | At HEAD | Cat. | Ruling |
|---|---|---|---|---|
| 1 | l.120: a quoted `"go"` out_templates key reads "is not an emit target: expected go…"; a quoted root reads "is not a declared root" | still true (ERRORS.md:489, :511) | nit (self-contradicting message) **NB4** | Unit PROJECT-QUOTEDKEY (`internal/project`, sonnet, XS): new variants (text S-13). Tests, each failing first: `internal/project/testdata/findings/E1019_7.txtar` (a quoted target → `targetQuoted`) and `E1009_5.txtar` (a quoted root → `templateRootQuoted`) |
| 2 | l.148: unclosed out_templates rebalanced by a stray `}` loses E1132 beside E1116 | reading: true | limit (invalid input) | Decided out: the file already fails E1116, and §0 classes "a shape no valid program has" as no bug. Record corrected |
| 3 | l.150: `tsTarget` and `portablePunct` drift from check | pinned by `TestTemplateTargetsMatchEmitTargets` and `TestTemplateCharsetMatchesOut` (`internal/check/emittemplate_test.go:123,146`) | nit | Closed (the tying tests exist) |
| 4 | l.150: one token scan per out_templates key | true | nit (perf) | Decided out: project.canon is tiny |
| 5 | l.165: `keptLits.literal` grows for the Evaluator's life | — | speed | Decided out in §17.2 (EVAL-KEPTLITSRELEASE: 3.6 MB, released with the test run) |
| 6 | l.181: TYPES §15's constant-expression bullet omits a field read of a record constant | still owed (TYPES §15 bullet 1) | wording | S-4 |
| 7 | l.184: CODEGEN dependency row names `parse(…, allow_exceptions)` only | row at CODEGEN §9, line 3181. `sax_parse` reads every file (runtime `.h.txt:895,918,949`); `Json::parse(key,nullptr,false)` remains at `:1409` | wording | S-1 (the row is incomplete, not wrong) |
| 8 | l.200: an emit related to a glob base generates its outputs on every check | true | speed | Parked (robustness before speed, Louis 2026-10-14): not in v0.4; listed in §24. 0 Sovereign sites (Resource has no `load.dir`) |
| 9 | l.203: CODEGEN §2.11 does not say a TS expression-bodied arrow is no function | still owed (§2.11, line 675) | wording | S-2 |
| 10 | l.204/219: a check-time fold's E3206 reads "0 fails where" | fixed (DEFAULT-FOLD r3: `foldWritten`, `internal/eval/walk.go:187-188`) | — | Closed |
| 11 | l.208: EVALUATION §5's 446 paragraph says "judged at its type"; DECISIONS 446 cites TYPES §11.6, which has no 446 text | still owed (EVALUATION.md:292; TYPES §11.6) | wording | S-5 |
| 12 | l.244: a fold whose storage finding lands in another package's bag does not break its owner (no W4001) | still true: `foldReported` compares `env.pkg.bag` only (`internal/check/consts.go:59-72`) | bug (against 454's "any finding … breaks its owner") | Unit CHECK-FOLDBAG (`internal/check`, sonnet, XS): count the fold's findings in every bag it can write. Test: a fold of another package's record constant with a failing `where` gives W4001 (fails first). Resource dry run: 0 new W4001 (pre-push uses `-max-warnings 0`) |
| 13 | l.250: a hard error while judging a kept literal at a test's end is a non-stopping "broke" line; EVALUATION §10.4 is silent | reading: true | wording | S-15 |
| 14 | l.252: the "warning neither fails nor prints" filter is defensive; `Broke` "each once" holds per package | true | nit | Decided out: defensive by design; build merges (§14) |
| 15 | l.253: a test stopped by §7.3 taint prints a bare FAIL | **no longer true** (probe `p9b_taint_test.go`: the failure carries `Expect ""` and the E3204 that marked the value read) | — | Closed; record corrected |
| 16 | l.269: an emit may repeat an option; check accepts it silently, ir keeps the last, the stray reader the first | still true (probe: `out` twice gives no finding) | bug (spec gap; consumers disagree) | Unit CHECK-EMITOPTTWICE (`internal/check`, sonnet, XS): `E8009` `optionTwice` (text S-12). Test, failing first: `internal/check/testdata/findings/E8009_51.txtar`, `out` twice → one `optionTwice` at the second occurrence. Dry run: 0 new E8009 |
| 17 | l.266-268: check's `entryText`/`outText` repeat `OutTexts`; `OutText`'s "" promise; `outValue` is a third copy of `emitOption` (`build/strays_foreign.go:102`, `check/exposure.go:83`, `edit/renamewire.go:293`); `build/emit.go:319` `outOption` | still true | nit | TIDY, after CHECK-EMITOPTTWICE (#16): one option reader |
| 18 | l.271/278: no CODEGEN passage says a dependent-map field is E8019 in data/types; §4.2 sets no mode limit | still owed (CODEGEN §4.2 table, line 987) | wording | S-3 |
| 19 | l.277: CODEGEN §5.2's Go paragraph omits the dense opened enum's tables | synced (CODEGEN.md:1091) | — | Closed |
| 20 | l.277: `codeParam` coupled to a param name in `text/enums.txt` (`gen/go/errors.go:142`); `ByWireElem` name; `enum_edge_test.go:137` message | first two true; the message is now fine | nit | TIDY (gen/go) |
| 21 | l.280: past 1,000 findings the merged cut keeps approximate findings | true | limit | Kept as documented limits: §17.2 keeps two runs (D-TESTRELEASE), so "one run, one cut" does not happen; listed in §24 |
| 22 | l.280: `TestResult.Manifest` lists only the test run's reads | true (`internal/build/tests.go:98`); not exposed in api or cli; the cache is parked | limit (latent) | Decided out until the on-disk cache (Q3): its unit makes the test manifest the union of both runs' inputs (WIRE §10 "exact set"). Note added to the parked cache design |
| 23 | l.288: `entryKey` duplicated (`lint/entryfiles.go:124`, `eval/root.go:96`) | true | nit | TIDY |
| 24 | l.290: `load.defines` prefixes read by check and a test differently: the test-only skips are not counted (WIRE §6.8 Count) | reading: true | limit (a warning count) | Kept as a documented limit: §17.2 keeps two runs (D-TESTRELEASE), so the test-only `load.defines` skips stay uncounted in `W7101`; listed in §24 |
| 25 | l.292: B5 / CLI §3.5 / 449 omit project.canon's and the selected orphans' warnings | still owed | wording | S-7 |
| 26 | l.293: `truncation` re-implements diag's severity count (`build/tests.go:279`); `findingLimit` duplicate | `truncation` true; `findingLimit` gone | nit | TIDY |
| 27 | l.309: the function calling the parts is not bounded | true | limit | Decided out (one call per 1,000 lines of parts) plus S-9 |
| 28 | l.310: CODEGEN §7.9's foreign-#define rule does not judge `Build<N>`/`Decode<N>`/`kBulk<N>` | still true (§7.9's list has no numbered families) | limit (a missed E8005) | Unit IR-DEFINEFAMILIES (`internal/ir`, sonnet, XS): judged by pattern, size-independent, as `foreignFixed` (text S-10). Test, failing first: `internal/ir/testdata/findings/E8005_129.txtar`, a foreign `#define Build3` with no cut → `foreignFixed`. Dry run: 0 new E8005 |
| 29 | l.316: E8005 `reached` hint says "give one of their emits a distinct package option" where only the import's helps | still true (ERRORS.md:1353) | nit (against 442) | Unit IR-REACHEDHINT (`internal/ir` plus ERRORS, sonnet, XS): S-14. Test, failing first: `internal/ir/testdata/findings/E8005_130.txtar`, a `reached` pair only the import's option separates → `reachedImport` |
| 30 | l.327: Lint, Graph and Refs run their own pass per call (S8) | true | speed | Parked (robustness before speed, Louis 2026-10-14): not in v0.4; listed in §24 |
| 31 | l.328: IMPLEMENTATION-PLAN §8.1 `lint` "then check's summary" | still owed (IMPLEMENTATION-PLAN line 1221) | wording | S-6 |
| 32 | l.329: CODEGEN §2.11 inline `raw` parameter | synced (§2.11 Go bullet) | — | Closed |
| 33 | l.337-339: `TestBakedFindTables` should cite 401; `baked_find.go:51` doc; enumRank fallback; §7.3 sample's `key` | enumRank fixed (CLEANUP-GEN); sample synced (CODEGEN.md:2142 `id`) | nit | TIDY (first two) |
| 34 | l.341: a types-mode decoder with only inline fields is never cut | fixed (GO-INLINECUT 3a836f8e…; CODEGEN §2.11 "a decoder that binds no object…") | — | Closed |

### 20.2 log-2026-11-03 (wave F)

| # | Item | At HEAD | Cat. | Ruling |
|---|---|---|---|---|
| 35 | `goLookupPkgSep`, a third `"_"` | gone | — | Closed |
| 36 | An own sparse enum's lookup tables repeat `enumCodeKeys_<E>` | true | nit | Decided out (kept per that run's ruling; bytes only) |
| 37 | CODEGEN §5.10 lookup tables, §3.5 names, §2.11 `raw` | synced (CODEGEN.md:895, :1655) | — | Closed |
| 38 | TS-bundle bullets come from ADR §7 alone; CODEGEN §8.1 package.json; API L10 | synced (CODEGEN.md:2937 Bundlers; API.md:815 L10) | — | Closed |
| 39 | Bundler behaviour not verifiable (no esbuild etc.) | true | process | Stays unverified (said in the reply). A bundler check needs a new dev dependency: a Louis call (CLAUDE.md) |
| 40 | LOCK §4.6, a field rename | synced (LOCK §4.6) | — | Closed |
| 41 | `ir.PartEnds` empty-part guard; exemption (c) pin; `cppCodeAt` | done (CLEANUP-GEN) | — | Closed |
| 42 | §3.5 hiding set; k<E>Retired/Codes/CodeAt; §5.9 recursion; §5.6/§5.8 leaf; §2.11 TS 2.0 lines/field; ADR l.1223 shim | synced (CODEGEN.md:893-910, :681; WIRE.md:451, :471) | — | Closed |
| 43 | Env notes (scope kills, `-race` 6G for ir, cpp `-timeout 60m`), the 7 h idle | — | process | Closed (global rules now; state.md operating notes) |

### 20.3 log-2026-11-06 (waves G and after, release)

| # | Item | At HEAD | Cat. | Ruling |
|---|---|---|---|---|
| 44 | l.19/26/40/50/77/97/109/155/161/171/187/200/208/215/220/229/237/244/321/328/351/386/410: CODEGEN §5.6/§5.9/§2.7/§3.5, WIRE §5.8/§5.9/§5.11, VIEWMODEL J10/J12, TYPES §4.1/§5.3/§7.2/§13.2, GRAMMAR §2.4, FORMATTER §6.1, ERRORS E1126, API W11/W11a/§7.2/§6.4/E6/M8/W8/W10/E17a/E18/F7/F11/§12 | synced (spot-checked: CODEGEN.md:67-70, 431, 874-925; WIRE.md:451; VIEWMODEL.md:1013; ERRORS.md:549; API.md:882-892, 1169; EVALUATION §13) | — | Closed |
| 45 | l.40/44: chain walks in check, wire, ir and views → one types-level walk | four remain (`check/refkeys.go:54`, `wire/key.go:98`, `ir/branches.go:105`, `views/encode/names.go:58`); `leafCollection` gone | nit | Decided out: four representations (types.Type, value.Ref, ir.TypeRef, Collection); a shared walk needs a frozen `internal/types` export (§4.2). Each is pinned by the matrices |
| 46 | l.67: pin the E8019 allowance by kind; kept positions reach .gen.cpp | done (CLEANUP-GEN) | — | Closed |
| 47 | l.85: E8101 on a foreign leaf names the field without package or record | reading: true | nit | TIDY (ir; message args) |
| 48 | l.102: **LANGUAGE GAP**: an entry of an enum- or Int-keyed **top-level** keyed list (and any top-level list or map) cannot be amended. The log said it went to plan.md v0.4 and the Louis list; **it is on neither** | still true (probe: `a.w:5` gives E1905 "no such field"; `[a].w`, `[K.a].w`, `[#0].w`, `[1].w` give E1116 "expected WORD; found [") | bug (305: a ban with no way out) | Unit SYN-AMENDHEAD (`internal/syntax` parser, `internal/check` amend paths, `internal/edit` first-step printing; opus, S-M). The AST already allows it: `Amendment.Path []*AmendSegment`, each a word, `[key]` or `[#n]` (`internal/syntax/ast_file.go:19-35`). `[` is not in GRAMMAR §3.1 rule 3, so a line starting with `[` parses unambiguously. Added syntax moves no language version of its own (422); it ships in language 0.2 with v0.4 (D-LANG02). Text S-11a; DECISIONS D-AMENDHEAD. Tests, each failing first: an amend `[a].w`, `[1].w` and `[#0].w` on enum-, Int-keyed and plain top-level lists applies (E1116 today); a layer edit writes `["and"]` instead of refusing `layer` |
| 49 | l.124/149: GRAMMAR §2 WORD vs the parser (`if.w`) | dissolved at l.149: only the six continuers are refused | — | Closed. 484's sentence covers the rename refusal; the six-continuer reading is folded into D-AMENDHEAD (it becomes a `["…"]` write) |
| 50 | l.140: a layer line restating a whole ancestor collection keeps the old key after a rename | **fixed** (probe `p9b_misc2_test.go`: inactive rewrites `{name:"x"}` to `"z"`; active is refused `layered`); EDIT-REFKEY `c5e62f47` | — | Closed |
| 51 | l.147/311/320: F12 / ERRORS §1.5 holder sentence | F12 synced (API.md F12); **ERRORS §1.5 `source` row not** | wording | S-8 (prose only: §1.5's notes are hand-coded, so diaggen does not regenerate them) |
| 52 | l.150: renaming a table-literal entry to `for` hits an internal format error | fixed (459, 3b421479) | — | Closed |
| 53 | l.199: an amend `[k]` adds a **non-word table key** (`inner["a b"]`) with no finding | still true (probe: no finding, active and inactive) | bug (accepts what TYPES §3.6 "table keys may be any identifier" refuses; only a layer can create one) | Unit CHECK-AMENDTABLEKEY (`internal/check`; `internal/eval` for computed keys; sonnet, XS): `E1905` `tableKey` (S-11b, D-AMENDTABLEKEY). Tests, each failing first: `internal/check/testdata/findings/E1905_5.txtar` (`inner["a b"]`), and an eval case with a computed key |
| 54 | l.219: a nested `load.csv` inside a layer literal keeps `format` | resolved by 462 ("a load of any form … nested in its literal") | — | Closed |
| 55 | l.236: idea, "Set the containing value" as a way out | — | idea | Decided out: 462's allowlist requires a way out that makes the same op pass |
| 56 | l.277: LAYERPARITY (c) Editable/Apply split, (d) comment dropped | resolved (l.303 "5 queued gaps resolved"; landed 3d886d4d) | — | Closed |
| 57 | l.292: pre-v0.3 duplicates (go/ts `isTableRef`, `soleIf`, `rangeSubject`, `caseOf`, `boolIndex`, `fieldNamed`/`methodNamed`, `boundary`/`effective`, cpp/ts `relPath`, identity permutations) | true | nit | TIDY (ir; needs exported ir helpers) |
| 58 | l.305: `internal/ir/constants.go` at the 500-line cap | true (500 lines) | nit | TIDY (ir): trim duplicates when a unit next needs room. No action alone (the audit's `constPlacement` forbids splitting) |
| 59 | l.345: `internal/verify/holders.go` duplicates eval's holder naming | true | nit | TIDY |
| 60 | l.401: INFO-MAPKEYS limits: no LSP rename; non-plain amend `.k` definition null; variant-case field unrecorded | LSP rename absent by design (274); non-plain `.k` ruled in r2, landed d28084f4 [unverified by probe]; variant case is `types.Collection` (skipped) | — | Closed / skipped |
| 61 | l.413: PARKED, keep the merged Check result on the snapshot | — | speed | Parked (robustness before speed, Louis 2026-10-14): not in v0.4; listed in §24 |
| 62 | l.417: TO PROBE, `asCopy`'s equal-fields branch returns `r`, possibly dropping a record-level mark verification set (`internal/verify/walk.go:128-136`) | code as described; effect unknown | to probe (possible bug) | Unit VERIFY-ASCOPYMARK (`internal/verify`, opus, XS). Probe first: a remembered instance with a record-level mark, replayed at a second place, must stay marked (no check run on it, roots reading it tainted). A probe that passes closes it as no bug |
| 63 | l.455: Keys/NameKeys for `.k` through an optional field (heldCollection) | kept | Louis info | Decided: keep (serves LSP and rename; no identity, finding or ref changes; 411 stands). Record corrected |
| 64 | l.500: 378 trap: an edit can never write a case value at a dependent position on a non-first branch | true | limit | Decided by 480 ("378 stands"). Philosophy question for Louis, in the handoff file; default keeps 378/480 |
| 65 | l.506/508: DEEPOWNER residual walk-order cases (`id(z)`, `same(z0)`) | true | — | Decided by 478 ("a computed pass-through … falls to walk order"). Closed |
| 66 | l.510: is 462's inactive "inside a typed literal line is computed" still reasoned? | 480 ruled it (an edit below that line under an inactive edit layer stays `computed`) | — | Closed |
| 67 | l.518: 366: an `@files` entry holding another package's typed record can be neither added nor removed | true (366, 480) | limit | Louis info; default keeps 366 (edits never add an import) |
| 68 | l.531/532: `ref` through an applied record stays E3504 (481); `keys()` of `h.sub.subs` infers a type no annotation can write | still true (probe `p9b_refapplied_test.go`: `local let ks = h.sub.subs.keys()` is clean; `let ks2: [ref h.sub.subs]` and `let r: ref h.sub.subs` give E3504) | bug (305: a public let cannot hold it) | Unit CHECK-REFAPPLIED (`internal/check`, opus, S): `ref` names a let path through required applied record fields, as 481's key reads do; amends 481's v0.3 sentence. Includes a Go/C++/TS generate-and-compile row (red first: E3504). Text S-16; D-REFAPPLIED |
| 69 | l.534: E15 never retypes a field whose driver lies outside its record | true | — | Decided out: E15/E16's text (cascades only within touched records); the re-check names the E3802; the way out is editing the field in the same request. Record corrected |
| 70 | l.552: 483's known limits (String-parameter keys, string comparisons, stored lambdas, dynamic receivers) | true | — | Decided in 483 ("left to the author"). Closed |
| 71 | l.570: an enum non-member symbolic key in an amend segment fails only when applied | true (probe: `es[zz].w` gives E1905 at application, Layer "dev"; reported in both layer states since 469) | — | Decided out: 487 judges amend keys apart on purpose, and every declared layer is evaluated (469). Record corrected |
| 72 | l.637 / 488: the LSP per-instance walk for a default's bare key | 488's text still says "until a per-instance walk exists" | limit | Decided out: a default is shared by every instance (483), so its key has no single element. Definition stays C's entry; 488's "until…" is struck by an in-place note |
| 73 | l.675/712 / 494: stacked-layer carried keys are judged against the source | true | limit | Keep as a documented limit: a safe refusal by the re-check (E1905 names the line); lifting it needs a layered analysis per stacked layer in Rename's scan (E17a) |
| 74 | l.712 / 496: built-in names, `it` and view names are not quoted by edits | true | bug (a rename to such a key has no way out; the re-check refuses) | Unit EDIT-QUOTEBUILTINS (`internal/check` exports its built-in names; `internal/edit` quotes; sonnet, XS): amends 496's list (S-17). Test, failing first: an edit golden writing `"min"` where the built-in `min` is in scope |
| 75 | l.785/794/822/823/826/846/857/921 | 785 and 794 fixed (507/509/511/513, 512); the rest skipped | — | Closed / skipped |
| 76 | l.843: `exptable` +13% RSS, A/B owed | not in the final acceptance's explained units | speed (measurement) | Measured once in S4's A/B and logged; parked (§24) |
| 77 | l.42: stale `/tmp` dirs | — | process | Louis's (status file) |
| 78 | l.139: DECISIONS item owed for Rename's `layer` refusal and the keyword reading | 484 states the refusal; the API text states the reading | wording | Folded into D-AMENDHEAD |

### 20.4 Handoff reply, state.md, plan.md

| # | Item | At HEAD | Cat. | Ruling |
|---|---|---|---|---|
| 79 | state: "Owed: ADR-0026 rules every item…" | — | process | Replaced by ADR-0027's sweep |
| 80 | state Parked: the cache's stat table | — | — | Stays parked with the on-disk cache (Louis Q3; scale bench linear, about 6 s and 2 GB per 15k entries) |
| 81 | state Parked: `evalAnalysis` never calls `KeptSelection` (`api/evaluate.go:144`) | true | speed | Parked (robustness before speed, Louis 2026-10-14): not in v0.4; listed in §24 |
| 82 | state: M4 call (b) declined | — | — | Stays declined (ADR-0023 §10.9) |
| 83 | state Open: the studio's full reload is not gated | true | process | Decided out of v0.4: measured when the new studio exists (DECISIONS 191) |
| 84 | state Documented limit: `NoHook` filled for the import closure only | true | — | Keep (correct by construction, ADR-0021 §2.5, pinned) |
| 85 | state / reply / plan: MSVC at scale; Windows spellings | true | — | Keep until Windows CI returns (CODEGEN §9) |
| 86 | state Louis-calls / plan / status: pid 2792522 `sleep` poller | **not running** (`ps -p` empty) | — | Record corrected: drop it from state.md, plan.md and the status file |
| 87 | plan: header weight, revisit on trigger | trigger not met (.gen.cpp 16.45 → 7.57 MB; nlohmann still in .gen.cpp) | — | Keep on the later list |
| 88 | plan: VIEWMODEL J13/J14 through a ref | Resource uses it (`Config/world/worldlevel/worldLevel.canon:30-32`, `param: EventParamValue(eventType.shape)?`) | limit | Studio work (DECISIONS 191); the record's line numbers are updated |
| 89 | plan: the on-disk cache (Q3) | — | Louis | Waits for Louis's Q3 |
| 90 | plan "Later, deferred": F21, F22, Go/C++ `embedded`; passed: per-entry re-check, stage-E memo, per-package parallelism; the refused list | — | — | All stand as decided (robustness before speed; no consumer for `embedded`) |
| 91 | reply "What stays owed" | covered by §14-§19 or skipped | — | — |

### 20.5 Spec texts (S1 applies them verbatim, except the blocks held for their units)

**S-1. CODEGEN §9, table row (line 3181).** `| nlohmann/json | ≥ 3.9 | `json_fwd.hpp`, `parse(…, allow_exceptions)` |` becomes:
> | nlohmann/json | ≥ 3.9 | `json_fwd.hpp`, `sax_parse` (every document read), `parse(…, allow_exceptions)` (an integer map key) |

**S-2. CODEGEN §2.11, first paragraph (line 675).** Append after "…the same in every target (DECISIONS 435).":
> A TypeScript arrow function whose body is an expression, not a block, has no braces and so no body here: like a list constant's literal, it is one statement (`canonList(($r) => [$r(e1), …])`).

**S-3. CODEGEN §4.2.** After the composite table (line 989), a new paragraph:
> A dependent map (`{e in t: R(e)}`) or a dependent key is written in `baked` emits only: in `data` and `types` emits such a field, element or value is `E8019` `DependentOutsideField` in every target (§5.6).

**S-4. TYPES §15, first bullet.** "`e` is a **constant expression**: literals, other constants (any package), operators, collection literals, and built-in functions and methods (TYP-14)." becomes:
> `e` is a **constant expression**: literals, other constants (any package), operators, collection literals, record and case literals (below), a field read of any of these (`ZR.k`, `lib.TT.a`, `(T {}).a`), and built-in functions and methods (TYP-14).

**S-5. EVALUATION §5 and TYPES §11.6.**
- In EVALUATION §5 (line 292), "one no verification judged at its type is verified once as a value" becomes:
  > one that no verification walked, at the type of a slot holding it, is verified once as a value
- TYPES §11.6 gains a last bullet:
  > - Two dependent-map types that differ only in their binders' names are one type: a kept literal judged at one is judged at the other, once (DECISIONS 446).

**S-6. IMPLEMENTATION-PLAN §8.1, `lint` row (line 1221).** "then check's summary" becomes:
> then the summary line in `check`'s form, counting the lint's own findings

**S-7. CLI §3.5, API B5 and DECISIONS 449.**
- In CLI §3.5, "the errors of phases 1–2 of every loaded package and the warnings of the selected packages, the inactive layers' included" becomes:
  > the errors of phases 1–2 of every loaded package and of project.canon, and the warnings `canon check` with the same selectors reports (the selected packages', project.canon's and a selected orphan directory's), the inactive layers' included
- In API.md B5, "the warnings of the packages the run selects, as `canon check` reports them" becomes:
  > the warnings `canon check` reports for the run's selectors (the selected packages', project.canon's and a selected orphan directory's)
- DECISIONS 449 takes an in-place note with the same content.

**S-8. ERRORS.md §1.5, `source` row.** It becomes:
> | `source` | `decl:Expr` | `{decl}`: the value's holder, the innermost field, let, parameter or `fn` return annotation whose declared type it is stored into, a refinement, alias or application written inside that type only when no declaration holds it (API.md F12; DECISIONS 464), its span covering the name and the type for a field (`productionItem: ref items`) |

**S-9. CODEGEN §2.11, "Not cut" bullet.** Append:
> The function that calls the parts holds one call per part, so it reaches the budget only past about a million lines of parts; no measured data comes near.

**S-10 (lands with IR-DEFINEFAMILIES). CODEGEN §7.9.** In the `foreignFixed` list as §16.3 leaves it, "…names built on the package's last segment, and a namespace segment (DECISIONS D-PLANDEFAULT)" becomes:
> …names built on the package's last segment, a namespace segment, and the numbered families `Build<N>`, `Decode<N>` and `kBulk<N>`, judged by their pattern whatever the data's size (DECISIONS D-PLANDEFAULT, D-DEFINEFAMILIES)

**S-11a (SYN-AMENDHEAD).**
- GRAMMAR §5.7, line 767: `amendPath = WORD { "." WORD | "[" expr "]" | "[" "#" INT "]" } ;` becomes:
  > `amendPath = ( WORD | "[" expr "]" | "[" "#" INT "]" ) { "." WORD | "[" expr "]" | "[" "#" INT "]" } ;`
- EVALUATION §9.2: the path bullet's grammar is changed the same way, followed by:
  > A path that starts with `[` names a key, element or position of `v` itself, so a layer amends an entry of any top-level keyed list, list, table or map (DECISIONS D-AMENDHEAD). A `let` holding a scalar has no path: hold the value in a record let's field to amend it.
- API.md §6.4: "a word that continues the line above (…) cannot start a line (`layer`)" becomes:
  > a first step whose key cannot start a line bare (not a word, or a word that continues the line above, GRAMMAR.md §3.1 rule 3) is written as a key segment, `["and"]`, `[a]`, `[3]` (DECISIONS D-AMENDHEAD)
- The API §7.2 `layer` row ends at "…below a load in a layer line, every op (W11a)": its clause "; and a `Rename`, with an `EditLayer` or without, whose new key cannot start an amend line … DECISIONS 310)" is deleted.

**S-11b (CHECK-AMENDTABLEKEY).**
- EVALUATION §9.2, after the segment table:
  > A table key a segment names must be a Canon word, as every table key is (TYPES.md §3.6; WIRE.md §5.7's `E7114` for JSON): a `[k]` on a table whose key is no word is `E1905` `tableKey` at the segment, statically when the key is a literal or a constant, else when applied (DECISIONS D-AMENDTABLEKEY).
- ERRORS.md E1905 message row:
  > | E1905 | tableKey | path:Name, key:Value | `amend path {path}: {key} is not a valid table key (a Canon word)` |

  (ERRORS §1.3: a value is never passed as `Text`; `Value` quotes a string, so the rendered message is the same.)

**S-12 (CHECK-EMITOPTTWICE).**
- CODEGEN §2.1, after "An invalid option value is `E8009`:":
  > an option given twice in one emit (`E8009` `optionTwice`, at the second; keep one, as a `project.canon` key given twice is `E1005`, DECISIONS D-EMITOPTTWICE);
- ERRORS.md: E8009's meaning gains "an option given twice", and a message row:
  > | E8009 | optionTwice | option:Name, target:Name | `option {option} of emit {target} is given twice: keep one` |

**S-13 (PROJECT-QUOTEDKEY), ERRORS.md rows:**
> | E1019 | targetQuoted | name:Name | `out_templates: the target "{name}" is written as a string: write it as a word, {name}` |
> | E1009 | templateRootQuoted | name:Name | `out_templates: the root "{name}" is written as a string: write it as a word, {name}` |

In ERRORS.md's codes rows, E1019's meaning gains ", or a target written as a string" before "(DECISIONS 439)", and E1009's
ends "…or an `out_templates` root is not a declared root or written as a string". GRAMMAR §7.1's `out_templates` row
(S1): "`E1019` `target`" becomes "`E1019` `target`, `targetQuoted` when written as a string", and "`E1009`
`templateRoot`" becomes "`E1009` `templateRoot`, `templateRootQuoted` when written as a string".

**S-14 (IR-REACHEDHINT), ERRORS.md row:**
> | E8005 | reachedImport | target:Name, name:Name, a:Name, b:Name | `{target}: {name} is generated for both {a} and {b}; give the emit of {b}'s package a distinct package option` |

Here `b` is the imported side whose option separates the names; the existing `reached` row stays for collisions either option fixes (442).

**S-15. EVALUATION §10.4.** Append:
> A hard error met while the kept literals a test's statements built are judged, after its last statement, fails the test as an error outside every `expect` does: it stops nothing, since nothing is left to run.

**S-16 (CHECK-REFAPPLIED).** TYPES §10.2, first bullet: "or a path `v.f.g` through record fields of a top-level `let`, the target is that collection." becomes:
> or a path `v.f.g` through record fields of a top-level `let`, each step before the last a required field whose declared type is a record, plain or applied (`h.sub.subs` with `sub: Sub(k)`), as a key read names a let path (DECISIONS 481, D-REFAPPLIED), the target is that collection.

DECISIONS 481's "and `ref` through an applied record stays `E3504` in v0.3" takes an in-place note: "(Amended <date>: lifted by D-REFAPPLIED.)"

**S-17 (EDIT-QUOTEBUILTINS).** API.md M7, after "…in scope at the position written (DECISIONS 496)." insert:
> A name in scope there is a declaration of the package other than an entry, a name the file's imports bind, a parameter, local, field or method of an enclosing function, lambda or record, a built-in function's name (STDLIB.md), `it` inside a refinement predicate, or a name a view brings (VIEWMODEL.md G11) (DECISIONS 496).

DECISIONS 496 takes an in-place note: "(Amended <date>: its known limit is closed; API.md M7.)"

### 20.6 DECISIONS texts
> D-AMENDHEAD. **An amend path may start with a key or a position (GRAMMAR.md §5.7; EVALUATION.md §9.2; API.md §6.4, §7.2; amends 450, 484; follows 305, 422).** `amendPath` starts with a word, `[k]` or `[#n]`, so every entry of a top-level keyed list, list, table or map can be amended, and an edit writes a first key that cannot start a line bare as a key segment instead of refusing `layer`. Added syntax needs no language version of its own (422); it ships in language 0.2 (D-LANG02). Reason: v0.3 run (EDIT-REFKEY): an entry of an enum- or Int-keyed top-level list could not be amended at all (`E1116`), a ban with no way out.

> D-AMENDTABLEKEY. **A table key an amend line names is a Canon word (EVALUATION.md §9.2; ERRORS.md E1905).** Reason: `amend h { inner["a b"]: … }` added a table entry no table literal or JSON file may hold, with no finding.

> D-EMITOPTTWICE. **An emit option is given once (CODEGEN.md §2.1; ERRORS.md E8009).** Reason: v0.3 run (TPL-CHECK): `out` twice was accepted; ir kept the last and the stray reader the first.

> D-DEFINEFAMILIES. **A foreign `#define` named like a numbered generated family is `E8005` `foreignFixed`, whatever the data's size (CODEGEN.md §7.9).** Reason: v0.3 run (IR-PARTS): `Build<N>`, `Decode<N>` and `kBulk<N>` were not judged.

> D-REFAPPLIED. **A `ref` reads a let path through applied record fields (TYPES.md §10.2; amends 481).** Reason: v0.3 run (CHECK-PARENKEYS): `h.sub.subs.keys()` inferred a type no public `let` could write (`E3504`).


### 20.7 Units of §19 and §20

Each unit writes its tests first (§0); the rows of 20.1-20.4 name the test each must start from. A unit's spec text is
applied by S1 unless the last column holds it back to the unit's own commit (a test compares it with code, or it names a
variant the code does not have yet).

| Unit | Packages and files (exclusive) | Tier | Size | Item | Spec text held to the unit |
|---|---|---|---|---|---|
| RECHECK-PLAIN | `internal/build` (`layers.go`, `layermerge.go`); `internal/workspace` (`layers.go`, `edit.go`, `editscope.go`, new `recheck_plain_internal_test.go`); one new `api` test file | opus (concurrency, merge determinism, S5) | S-M | 19.1 | API E17a, E18 (the tests cite them) |
| EDIT-REFSBASE | `internal/edit` (`refs.go`); one new `api` test file | opus | XS-S | 19.2 | none |
| EDIT-JSONREPAIR2 | `internal/edit` (new `applystaticfile.go`, `applystaticdir.go`, `applystatic.go`, `place.go`, `atpath.go`); new `api/edit_poisoned_file_test.go` and `api/edit_dir_undo_test.go` | opus | M | 19.3 | API E10, E19, N5 and §7.2's `format` row |
| EDIT-DIRUNDO | `internal/edit` (`applyremove.go`, `applystaticdir.go`, `place.go`, `layersite.go`) | opus | S | 19.3 NB2 | API N4, W5 |
| SYN-AMENDHEAD | `internal/syntax` (`parse_amend.go`); granted `internal/check` (`amendpath.go`, `amendkey.go`, `layers.go`) and `internal/edit` (`applylayerline.go`, `layerrows.go`: the first-step printer) | opus | S-M | 20.3 row 48 | GRAMMAR §5.7, EVALUATION §9.2, API §6.4 and §7.2 (S-11a) |
| CHECK-REFAPPLIED | `internal/check`; its generate-and-compile row is a granted test-only file, new `internal/testkit/golden/refapplied_test.go` with a `testdata/refapplied/` project built for go, cpp and ts and compiled by the toolchains `TestExamples`' checks use (red first: `E3504`) | opus | S | 20.3 row 68 | TYPES §10.2 (S-16) |
| VERIFY-ASCOPYMARK | `internal/verify` (`walk.go`) | opus | XS | 20.3 row 62 | none (a passing probe closes it, logged) |
| CHECK-FOLDBAG | `internal/check` (`consts.go`) | sonnet | XS | 20.1 row 12 | none |
| CHECK-EMITOPTTWICE | `internal/check` | sonnet | XS | 20.1 row 16 | CODEGEN §2.1 (S-12) |
| CHECK-AMENDTABLEKEY | `internal/check`; granted `internal/eval/amend.go` and `layers.go` (where amend keys are applied) | sonnet | XS | 20.3 row 53 | EVALUATION §9.2 (S-11b) |
| EDIT-QUOTEBUILTINS | `internal/edit`; granted a new `internal/check/builtin_names.go` (the exported built-in name list) | sonnet | XS | 20.3 row 74 | API M7 (S-17) |
| PROJECT-QUOTEDKEY | `internal/project` | sonnet | XS | 20.1 row 1 | none |
| IR-DEFINEFAMILIES | `internal/ir` (the foreign-define judge) | sonnet | XS | 20.1 row 28 | CODEGEN §7.9 (S-10) |
| IR-REACHEDHINT | `internal/ir` (the `reached` hint) | sonnet | XS | 20.1 row 29 | none (its ERRORS row comes with S2) |

The TIDY rows of 20.1-20.4 (one emit-option reader, the gen/go `codeParam` coupling, ir's duplicated helpers, E8101's
arguments, `entryKey`, `truncation`, the verify holder naming, two citation and doc nits) go to TIDY (§22.2), which runs
before CLEANUP and may not change behaviour.

**Queues.** `internal/check` is one package with five of these units and the formulas' checker units: they run one at a
time, in the order §22.2's queue gives (SYN-AMENDHEAD's and EDIT-QUOTEBUILTINS' granted check files before
CHECK-SOMECASE). `internal/edit` runs EDIT-REFSBASE → EDIT-JSONREPAIR2 → EDIT-DIRUNDO, and SYN-AMENDHEAD's granted edit
files wait for that queue to pass them.

**Resource gates** (§23 step 5): new `W4001` (CHECK-FOLDBAG; Resource's pre-push runs `check -max-warnings 0`), `E8009`
(CHECK-EMITOPTTWICE) and `E8005` (IR-DEFINEFAMILIES) are expected 0; any found is real data listed in the reply as an
upgrade note. Resource declares no layer, no `load.dir`, no `at:` and no JSON table load, so §19 changes nothing there.

## 21. The language version moves to `canon: "0.2"` (DECISIONS D-LANG02; amends 422, 452)

### Facts

**Facts `[reading]`.**
- `canon: "MAJOR.MINOR"` lives in `project.canon` (GRAMMAR §7.1 l.1123; SPEC §3.1 l.307, 323-325).
- It is checked in `internal/project/schema.go:105-127`; the supported list is `internal/project/constants.go:34-35` `{0,1}`; the failure is `E1001`.
- `api/constants.go:233 languageVersion = "0.1"` feeds `api.Version().Languages` and `canon version`. The view model's `language` (`internal/build/viewmodel.go:69`, VIEWMODEL l.933) and the build manifest (`internal/build/manifest.go:48`) print the project's own `canon:`.
- DECISIONS 422 and 452: the version "moves only when existing source changes meaning". SPEC §3.1: a compiler "never silently reinterprets older code".


### Problem

**Problem.** v0.4 changes existing meaning:
- Float32 arithmetic values (F7);
- `f32 == 0.1` (false → true);
- the text of Float32 expressions;
- Float32 bounds (`E3204` → accepted);
- Float32 literals (`1.00000005960464477550` → 1.0000001);
- an entry put in a keyed list by a literal or a conversion (D-LITKEY: `[uu.x]`'s `contains` false → true; `[tv.z]` → `E4004`).

**Not reasons for a bump:**
- New builtin names: free functions are shadowed by any user name (STDLIB §2.2), and `Float32(…)` was `E3005`.
- A wider translated subset: those programs were refused before.

### Decision

- Bump to `canon: "0.2"`. Compiler 0.4 reads **only** 0.2.
- `canon: "0.1"` is `E1001` variant `retired`, which names the change list and the edit. Any other version is `E1001` `newer` (today's text).
- One semantics, no 0.1 mode: every rule a version changes would exist twice in the checker, the evaluator and three generators; an alias without a mode would reinterpret older code (SPEC §3.1) and spell one meaning twice (319).
- *Rejected:* accepting "0.1" as an alias with a warning. That still reinterprets old code and gives two spellings for one meaning.

### Consumer impact

- `Resource/Config/project.canon:3` changes (one line).
- 111 view models in `Resource/Studio/views` and 2 in `services/monitoring/web/src/lib/generated` regenerate with `"language": "0.2"`.
- `services/config-studio/internal/server/testdata/config/project.canon:6` is a sibling service: handoff.
- Inside this repo: 1,181 files hold `canon: "0.1"` (1,000 the plain form, 184 the escaped form `canon: \"0.1\"`, three both), which needs a mechanical sed. Six of them are not fixtures: `examples/project.canon`, `internal/cli/guide/{emit,syntax,views-i18n}.md`, `internal/testkit/cmd/benchgen/render_project.go`, `internal/testkit/fixture/constants.go`. Plus 4 view-model goldens, the manifest, `canon version` and `E1001` goldens.

### Spec text (all of it lands in LANG-02's commit, which the orchestrator writes; S1 applies none of it)

- **SPEC §3.1**, the bullet at l.323-325 becomes:
  > - `canon` states the language version. A compiler reads the language versions it supports and refuses every other (`E1001`); it never reinterprets older code: a version whose meaning changed is refused, naming the way out. The compiler's version and the language version are separate (DECISIONS 354, 422, 452, D-LANG02): compilers 0.2 and 0.3 read language 0.1; compiler 0.4 reads language 0.2 only, in which `Float32` arithmetic is binary32 (§5.1).
- **SPEC's example** (l.283): `canon: "0.2"`.
- **GRAMMAR §7.1**, the `canon` row (l.1123): "an unsupported version is `E1001` (NFR-03: same major, known minor)" becomes "a version this compiler does not read is `E1001`: `retired` for one whose meaning changed, naming `canon guide changes`, else `newer` (NFR-03; SPEC §3.1; DECISIONS D-LANG02)"; its example (l.1143): `canon: "0.2"`.
- **CLI §3.14** (l.600-601): "the language versions it supports (every known minor of its major version)" becomes "the language versions it reads (SPEC §3.1)"; its example (l.606): `language 0.2`.
- **VIEWMODEL** l.933: `"0.2"`.
- **IMPLEMENTATION-PLAN §8** (l.1328): `language 0.2`. **§9**, the language row (l.1337): its middle cell's example becomes `canon: "0.2"`, and its last cell becomes "A compiler lists the versions it reads and refuses every other with `E1001`: `retired` for a version whose meaning changed, else `newer` (SPEC §3.1). While the major is 0, each minor may break the previous one and a compiler supports only the minors it lists (compiler 0.4: 0.2 only, DECISIONS D-LANG02)."
- **README.md** l.134: `language 0.2`; l.221: "Language v0.2 (`canon: "0.2"`), compiler v0.4.0".

### DECISIONS text

> D-LANG02. **Compiler 0.4 reads language 0.2, and only it** (SPEC §3.1; GRAMMAR.md §7.1; CLI.md §3.14; VIEWMODEL.md; ERRORS.md E1001; amends 422, 452).
>
> v0.4 changes the meaning of existing source (D-F32ARITH, D-F32BOUND, D-F32FIX, D-LITKEY). `canon: "0.1"` is `E1001` `retired`, naming `canon guide changes` and the edit; any other version is `E1001` `newer`. One semantics, no 0.1 mode: every rule a version changes would exist twice in the checker, the evaluator and three generators; an alias without a mode would reinterpret older code (SPEC §3.1) and spell one meaning twice (319). `api.Version().Languages`, the view model's `language`, the manifest and `canon version` say `0.2`.
>
> Reason: SPEC §3.1 forbids reinterpreting older code. Sovereign edits one line.


### ERRORS.md (applied by S2)

- **E1001** — meaning becomes "`canon` names a language version this compiler does not read (a newer one, or one replaced because its meaning changed)". Two variants:
  - `newer`, args `version:Text, supported:Names`: today's text;
  - `retired`, args `version:Text, supported:Names`: ``project is written for Canon {version}, which this compiler no longer reads; it reads {supported}: see canon guide changes, then update canon:``.
  - The constructor changes at one site (`project/schema.go:123`). The way out is the guide topic plus the edit.

### Tests

- `internal/project` `E1001_<n>.txtar`: `canon: "0.1"` is `E1001` `retired`; `canon: "0.3"` is `E1001` `newer`. Fails
  first (today "0.1" is accepted).
- `api` `TestVersionLanguages`: `api.Version().Languages` is `["0.2"]`; `canon version` prints `language 0.2`; the view
  model's `language` member is `"0.2"` (VIEWMODEL); the build manifest names `0.2`.
- A guide test: `canon guide changes` exists and lists every change of meaning (D-F32ARITH, D-F32BOUND, D-F32FIX,
  D-LITKEY) with its migration.
- Before the sed, the three fixtures that pin `E1001` with `canon: "0.2"` (`internal/project/testdata/findings/E1001_1.txtar`,
  `internal/cli/testdata/commands/check_project.txtar` and `color_project_error.txtar`) move to `"0.3"`; regenerated they
  read `project requires Canon 0.3; this compiler supports 0.2`. One that comes back clean is a bug.

### Unit

**LANG-02** (sonnet, mechanical; M). `internal/project` (`constants.go`, `schema.go`), `api/constants.go:233`, the new
guide topic `internal/cli/guide/changes.md` (written by GUIDE beforehand, §22.4), and every file of the repository
holding `canon: "0.1"` (1,181 files, six of them not fixtures, Consumer impact above: one `sed` in one commit (its patterns `canon: "0.1"` and `canon: \"0.1\"` include the closing quote, so `internal/project/testdata/findings/E1010_1.txtar`'s `canon: "0.1.0"` stays), after the
three `E1001` fixtures move to `"0.3"` (Tests); the diff is read by sampling, and the escaped form `canon: \"0.1\"` inside
Go strings is searched for separately), plus the view-model, manifest, `canon version` and `E1001` goldens. Its commit
also holds §21's spec texts, written by the orchestrator. It runs **last of all units** (it touches every testdata directory), after CLEANUP's code changes and
before the release.

### Flagged for Louis (§0)

This is the first language version change since 0.1, and every consumer edits one line of its `project.canon` when it
moves to compiler 0.4 (Resource's `Config/project.canon:3`; `services/config-studio`'s test project, through a handoff).
The default is this section as written. An answer that keeps "0.1" accepted would need either a second semantics,
every rule a version changes existing twice in the checker, the evaluator and three generators, or an alias that
reinterprets older code (SPEC §3.1) and spells one meaning twice (319); the only other consistent choice is
to refuse just the `0.1` sources whose meaning changed, which needs a meaning-change detector in the checker (not
designed here).

## 22. The run

### 22.1 Rules (ADR-0026 §17.1, with v0.3's lessons)

Every rule below answers something that went wrong in an earlier run; the log entry is named so the orchestrator can
read why.

- **Read first:** CLAUDE.md, `meta/state.md`, `meta/plan.md` ("v0.4: formulas"), this ADR whole, DOCTRINE §2-§5,
  `.claude/rules/orchestration.md` and `.claude/rules/go.md`.
- **Base:** `main` at or after the commit holding this ADR.
- **Calls already made are never re-asked:** every decision of this ADR. Technical calls are the orchestrator's,
  decided and logged in `meta/decisions/log-<date>.md`. Only a philosophy question goes to Louis, in a file under
  `meta/handoff/`.
- **Long jobs and wake-ups (the global rule of `~/.claude/CLAUDE.md`).** Every long command (`make check`, a gate,
  a bench, a dry run, a fuzz loop) starts with the Bash tool's `run_in_background: true`, never with `&`, `nohup`,
  `setsid` or `disown` (a global hook refuses them). While anything long runs (a background command, a builder, a
  reviewer), a heartbeat wakes the session at least every 45 minutes (CronCreate, for example `13,43 * * * *`); each
  wake checks every job and acts on a finished one at once. The heartbeat is deleted when nothing runs. (v0.3: the
  final run sat finished from 01:02 to 04:48, log-2026-11-06.)
- **Memory caps.**
  - Every agent's `go test` or probe runs as
    `systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local go test -timeout 300s ...`,
    and that exact command is in every VERIFY line. A C++-compiling test that needs more time gets
    `-timeout 1200s`, never more memory.
  - The orchestrator's `make check` runs as
    `( systemd-run --user --scope -q -p MemoryMax=6G -p MemorySwapMax=0 env GOTOOLCHAIN=local make check; echo "exit=$?" ) > /var/tmp/canon-v040/mc-<unit>.log 2>&1`,
    started with `run_in_background: true`. Its wall time is about 20 minutes on an idle machine (v0.3:
    19 min 30 s at load 12, log-2026-11-06 CLEANUP-IRCOST).
  - **Fuzzing always runs with `-parallel 4`** (v0.2: 19 of 28 targets OOM-killed at the default 24 workers under
    3G, log-2026-11-01).
  - Temp dirs go in `/var/tmp`, logs in `/var/tmp/canon-v040/`. At each wave boundary, run `df -h /tmp /var/tmp`;
    when either passes 90%, remove this run's own `cppgen-objects-*`, `go-build*` and `canon-*` temp dirs. The
    orchestrator's scratch copies and probe binaries are deleted as each unit lands (v0.3: 840 MB of them sat in the
    `/tmp` tmpfs and pushed Louis's swap to its maximum, 2026-11-05).
- **Concurrency.**
  - At most 6 builders at once, on disjoint packages, one builder per package at a time (`internal/ir` by file,
    §22.2).
  - At most 2 heavy test runs at once (eval, `-race`, fuzz, the C++/Go/TS golden compiles, the gen/cpp and gen/go
    compile suites, every conformance run of generated code): every builder and reviewer wraps them in
    `/var/tmp/canon-v040/heavy.sh <command>` (S0 copies `/var/tmp/canon-v030/heavy.sh` and changes its two lock
    paths). The C++ compiles inside a test are already bounded by `internal/testkit/cxx`'s slots (`CANON_CXX_SLOTS`,
    at most 4; v0.3 CLEANUP-CXXSEM).
  - Louis's machine is shared (other Claude sessions, his own builds): when he says he needs his CPU, freeze this
    run's `run-*` scopes with `systemctl --user freeze <unit>`, tell every builder to start nothing heavy until told,
    and thaw only on his word. Never touch his processes.
  - Every wait loop is wrapped in `timeout` (for example `timeout 7200 bash -c 'until grep -qx "exit=.*" log; do
    sleep 30; done'`), and when a unit lands its loops are ended (v0.3: twelve stale loops, one polling for a day).
- **Working tree.**
  - Never `git stash`, `git checkout --` or `git reset`.
  - Each unit works in a worktree (`isolation: "worktree"`), fast-forwarded to `main` first and reporting its base
    SHA.
  - The orchestrator commits in the worktree and cherry-picks onto `main` (never merges), with `make check` before
    every `cherry-pick --continue`.
  - **Land only on `exit=0`, by a conditional command:** `tail -n1 "$log" | grep -qx 'exit=0' && git cherry-pick
    --continue` (or `&& git commit ...`). The background notice's own exit code is the wrapper's, not make's; the
    last line of test output is not evidence (v0.2: EN-TS landed on `exit=2`; v0.3: `a7deb68e` landed after
    `audit-check` failed, log-2026-11-04).
  - **Never chain a cherry-pick after the guard with `;`.** Each landing is its own command, or `&&`-chained (v0.2:
    OUT-PATH).
  - After a `patch`, delete `*.orig` and `*.rej` before the gate (they are root clutter to the audit).
  - Units on disjoint packages that are ready together may be cherry-picked with `-n` and judged by one `make check`,
    then committed one per unit in landing order; a failure is bisected by unit.
  - Meta commits go on `main` only.
- **Read-only outside this directory** (Resource, Source, Scripts, the services). A need there is a handoff.
- **Agents.**
  - Check `ListAgents` before telling Louis that units run.
  - On every interim notice ("stopped with background work still running", "may be interim"), run `ListAgents` and
    read the end of the agent's task output file right then: the final report is often there when the handback was
    refused (v0.3: GEN-CPP-PARTS finished at 03:14 and sat unseen until 10:24, log-2026-11-03).
  - End every delegation prompt with "send your final report; do not stop without it". Tell every builder and
    reviewer to run tests in the foreground.
  - A builder kills only its own processes, by pid, never with `pkill -f`, and leaves no polling loop behind.
- **Builders run the audit before reporting**, XS units included: `make audit-check` in their worktree, or
  `cd tools/audit && go run . check --repo ../.. --quiet` (`tools/audit` has its own `go.mod`, so `go run ./tools/audit`
  from the root fails; v0.3: WRITELOCK's landing refused by `err-compare`, log-2026-11-02).
- **Generator units also run**, before reporting: `internal/cli`'s `TestCommands` (its command goldens hold
  generated text), `internal/testkit/golden`'s `TestExamples`, and, when they touch a runtime text
  (`internal/gen/cpp/runtime/*.txt`, the Go runtime text, the TS helper units), `make diag-check` (the runtime-text
  checker reads every `Fail("…` call).
- **Runtime texts.** A unit that changes the C++ or Go runtime text moves the content stamp (DECISIONS 436): every
  runtime copy under `examples/` and `internal/gen/cpp/testdata/golden/` is regenerated and the sha256 rule of
  ADR-0026 §9 ("1 and 1") is checked after the landing.
- **Cross-target results.** A unit that changes what a translated function computes keeps every conformance suite
  green in all three targets (the examples' generated conformance tests, compiled and run by `make check`), and a
  unit that changes what a decoder or reader accepts keeps `internal/ir`'s `TestRangeRoundTrip` green. A new
  cross-target difference it finds is a new bug (§0).
- **ERRORS.md changes.** Every ERRORS.md edit is followed by diaggen, the `internal/diag/render_test.go` count, and
  `go test ./internal/diag -update` for the messages golden, in the same commit.
- **New harness directories.** A unit that adds a `testdata` directory that a test reads as goldens registers it in
  `internal/testkit/rules_scan_test.go`. A txtar outside a harness directory cites DECISIONS items only, never a
  spec rule id (v0.3, RENAMEDEEP: `TestEveryAPIRuleHasATest` turned red, log-2026-11-06).
- **Kept progen counterexamples.** When a new refusal makes a kept archive under `internal/testkit/progen/testdata/`
  report the new code, record it as that archive's leftover (`left <code>/<variant>`): a one-line orchestrator
  fixup.
- **Constants room (the audit, DECISIONS 26).** On `cbcd0eee`: `internal/ir/constants.go` 500 lines,
  `internal/edit/constants.go` 500, `internal/gen/go/constants.go` 492, `internal/gen/cpp/constants.go` 489,
  `internal/check/constants.go` 481 (and `internal/check` has no `errors.go`: it holds no Go error),
  `internal/gen/ts/constants.go` 388, `internal/types` 213, `internal/eval` 201, `internal/build` 201,
  `internal/eval/std` 150, against the 500-line `file-length` limit. `const-placement` allows a `const` in
  `<pkg>/constants.go` **or `<pkg>/errors.go`** (`tools/audit/internal/lanes/gorules/consts.go:19`). A unit whose
  new constants would push `constants.go` past 500 lines, in this order:
  1. puts its new block in `<pkg>/errors.go` when that file exists and already holds a `const` block (gen/cpp,
     gen/go, ir, edit, gen/ts, eval, build...), under its own doc comment, the file staying ≤ 500 lines;
  2. otherwise deletes a constant nothing uses, or moves to `<pkg>/constants_tables.go` a package-level `var` table
     some of whose values are named constants (const-placement allows it anywhere);
  3. otherwise inlines, at its only use, a string constant used exactly once whose value appears nowhere else in the
     repository's non-test Go (DOCTRINE-code §2 forbids a literal twice, not once).

  Steps 1 and 3 are technical calls (ADR-0026 §17.1), logged: a reviewer does not flag them. Never raise a limit,
  never add a `sovaudit:ignore` for these rules, never create an `errors.go` only to hold constants (so
  `internal/check` uses steps 2 and 3), never put a `const` in another file. If 1-3 cannot make room, the unit stops
  and reports.
- **Concurrency tests** also run at `GOMAXPROCS=2` and `4`.
- **Review.**
  - Every non-trivial diff gets `spec-reviewer` (opus), against this ADR's section and the spec it cites.
  - On a FAIL, resume the SAME builder with the numbered findings, then the SAME reviewer on the fixes only.
  - A sonnet builder that fails review twice is replaced by an opus one.
  - Expect several rounds on opus units (v0.3's longest took seven). A round is not a failure of the plan.
- **Long gates** run once in the middle (§22.2, S4) and once at the end (§23). Builders run only their own
  package tests.
- **Goldens a unit's change moves are the unit's.** A unit regenerates, with `-update`, every golden its own change
  moves (`examples/**/expected`, `internal/cli`'s command goldens, its packages' testdata, the runtime copies); that
  is not an edit outside its packages. A golden that moves for a reason its section does not explain stops the unit.
- **An edit outside a unit's packages.** When a unit needs another file outside its packages (a test that encoded
  an old rule, a fixture), it stops and reports. The orchestrator then grants that file to the unit (logged) when no
  other unit writes it, or makes the edit as a ≤ 1-file, ≤ 20-line fixup in the unit's worktree (CLAUDE.md). `main`
  never goes red.
- **Status.** Status for Louis goes in `meta/handoff/<date>-v040-status.md`, updated at each wave boundary, with a
  two-line chat summary. It states the calls flagged for Louis (§0) until he answers them.
- **Against the common mistakes (§0):**
  - Ask every builder for its command log, and read it.
  - Never start a unit whose package (or `internal/ir` file) another unit holds.
  - Read every golden diff, and classify each hunk by this ADR's section; a hunk no section explains stops the unit.
  - Copy the VERIFY line from this section, never retype it.
  - A builder that "improves" a design is answered with §0.
  - Before a ruling, grep DECISIONS (517 and up included) and the governing spec table.

### 22.2 Steps

**S0, preflight.** The orchestrator, before S1; logged in the day's log.
- `git status` is clean and `main` holds this ADR's commit.
- `mkdir -p /var/tmp/canon-v040`, and copy `/var/tmp/canon-v030/heavy.sh` to `/var/tmp/canon-v040/heavy.sh` with its two
  lock paths changed to `/var/tmp/canon-v040/`. If the v0.3 file is gone, write it again from ADR-0026 §17.1's rule: two
  `flock -n` slots, retry every 10 s, the command's exit status.
- **Worktrees and branches.** `git worktree list`: remove each clean worktree whose branch has no commit missing from
  `main` by content (`git cherry main <branch>` prints no `+` line), never with `--force`; list any other in the log.
- `df -h /tmp /var/tmp` and `free -g`, logged; `nproc` is 24 on Louis's machine. Note the other Claude sessions running
  (`ListAgents`): the machine is shared.
- **A baseline `make check`** on the clean `main`, under §22.1's command, started with `run_in_background: true` and
  a heartbeat in place. Its wall time is the run's reference ("about 20 minutes").
- **The toolchains.** `go version`, `g++ --version`, `clang++ --version`, the libc++ row (`internal/testkit/cxx`),
  `node --version`, the two TS compilers of `tools/tsc`, nlohmann's version, whether `-fsanitize=fuzzer` links (§15.2),
  and whether the CPU has AVX2+FMA (`GOAMD64=v3` runs, §3). Logged.
- **The research artifacts** some units start from live in `/var/tmp/canon-040-plan/` (P1-P10's scratch: prototypes,
  probe projects, the assembled `P6/final/canon_runtime.h`, `P10/proto-*.diff`, `P4/xprobe/`, `P7/scale/`). `/var/tmp`
  ages files out: their presence is logged; a missing one changes nothing, since every unit builds from this ADR's text.
- **DECISIONS numbers.** Confirm 516 is still the last item; otherwise shift §1's numbers (569 and 570 included) and
  log it.

**S1, spec sync.** The orchestrator; one commit, `docs(spec): v0.4 decisions 517-570 (ADR-0027)`.
- Every "Spec text" block of §3-§21 and §26, verbatim, except the ERRORS.md blocks (S2) and the blocks held back below.
- DECISIONS 517-570 appended in §1's order, each written as DECISIONS.md writes its items (`NNN. **…**`, five-space
  hanging indent) from its section's "DECISIONS text"; "[amended by N]" marks and in-place notes on every item of §1's
  "Amended items" paragraph (200, 206, 273, 275, 279, 289, 323, 356, 365, 399, 400, 412, 413, 414, 422, 429, 440, 442, 443,
  446, 449, 450, 452, 466, 470, 474, 481, 484, 488, 496, 502, 506, 508, 512, 514, 515, 516), as each section names them; TYP-11 and CNF-03 are
  requirement ids (`meta/spec-phase/AUDIT.md`), not DECISIONS items: no mark.
- DOCTRINE §5's sentence and `.claude/rules/go.md` §4's line (§3, D-FPEVAL), within their 80-line caps.
- ADR-0025's status line becomes "superseded by ADR-0027".
- **Held back from S1** (a test compares the block with code, or it names a code or package that does not exist yet);
  the orchestrator writes each in the commit of the unit named, in that unit's worktree:
  - CODEGEN §7.4's listing and prose additions, CONFORMANCE §5's and §7.2's sentences naming
    `canon::FloatEnvironmentFault` (§3), and CODEGEN §5.10's integer-lookup bullet naming `canon::RangeFault` and
    `WidthFault` (§6) → CPP-RT-FORMULAS (`TestHeaderIsTheSpecs`, `TestSpecNamesTheRuntime`);
  - any block, in any spec document, naming an `rt.<Name>` or `canon::<Name>` the embedded runtimes lack → the commit of
    the later unit that adds it (`TestSpecNamesTheRuntime` and `TestRuntimeContractNames` scan every `spec/*.md`).
    CONFORMANCE §3's new rows, each no earlier than CPP-RT-FORMULAS: `xs[i]` (`rt.Index`) → GO-STRUCT; the `sqrt`,
    `pow` and bit rows → GO-MATH; the `Float32` rows (the `F32` helpers, `rt.Float32Of`, `rt.CheckF32Arg`) → F32-GO;
    the template row → GO-TEMPLATES; the key-read row (`rt.KeyNotFound`) → LK-GO. CODEGEN §6.3's contract names go with
    the gen/go unit that adds each helper (GO-FMA, F32-GO, GO-STRUCT, LK-GO, GO-MATH, GO-TEMPLATES);
  - CODEGEN §7.5's reader text → READER-NODES;
  - CODEGEN §8.2's listing → TS-BRAND (the `CanonEvalError` unit), then each TS unit that adds a helper unit (TS-CONTROL's
    `canonFail` use, F32-TS's `canonFround`, TS-STRUCT's `canonAt`, LK-TS's `canonKeyNotFound`, TS-MATH's helpers,
    TS-BIG's, TS-TEMPLATES' text helpers), each in its own commit, beside its names in `tsHelpers`;
  - CONFORMANCE §7.2's TypeScript template → the commit of any unit that moves the pipeline example's TS conformance file
    (`TestConformanceFileIsTheSpecsTemplate`, `internal/gen/ts/spec_test.go:97`; CNF-EDGES or CNF-CAP, for example);
  - IMPLEMENTATION-PLAN §4.7's `ConvKind` comment (§8) → F32-CHECK (`TestKindNamesFollowThePlan`);
  - API.md W5's §26.2 sentence (Spec text 6; it follows NB2's insertion, which lands with EDIT-DIRUNDO) and API §7.2's
    `order` row (§26.2 Spec text 7; it cites N4's Remove rule, held back to EDIT-DIRUNDO) → FILES-EDIT;
  - IMPLEMENTATION-PLAN §4.5's `Mode` comment (§26.1, a frozen-contract line) → IR-CPPDEFINESONLY; §26's GUIDE lines
    (§26.1 Spec text 17, §26.2 Spec text 14) → GUIDE;
  - CODEGEN §2.1's list of C library global names (§3.6) → CPP-CNAMES (a test compares it with `internal/check/tables.go`);
  - API.md E17a/E18 (§19.1) → RECHECK-PLAIN; API E10/E19/N5 and §7.2's `format` row → EDIT-JSONREPAIR2; API N4/W5 →
    EDIT-DIRUNDO; API E34 → E34-TEXT; API L10 → LINT-TEXTFIX; GRAMMAR §5.7, EVALUATION §9.2 and API §6.4/§7.2 (S-11a) → SYN-AMENDHEAD;
    EVALUATION §9.2 (S-11b) → CHECK-AMENDTABLEKEY; CODEGEN §2.1 (S-12) → CHECK-EMITOPTTWICE; CODEGEN §2.1's `cName` clause and list (§3.6) → CPP-CNAMES; CODEGEN §7.9 (S-10) →
    IR-DEFINEFAMILIES; TYPES §10.2 (S-16) → CHECK-REFAPPLIED; API M7 (S-17) → EDIT-QUOTEBUILTINS (their tests cite the
    new rules);
  - every §21 text: SPEC §3.1's sentence and example, GRAMMAR §7.1's `canon` row and example, CLI §3.14, VIEWMODEL's
    `language`, IMPLEMENTATION-PLAN §8 and §9, and README's version lines → LANG-02;
  - IMPLEMENTATION-PLAN §7.7's fifth suite → FUZZ-CORE; §7.6's bench → BENCH-CONF; §7.9's `formulas` row → EX-FORMULAS;
    §11's libFuzzer row → FUZZ-READER;
  - ERRORS.md changes held back from S2, each written by the orchestrator in the unit's commit, followed by diaggen, the
    `render_test.go` count and `go test ./internal/diag -update`: `E9003`'s retirement → IR-SIG and `E9005`'s → IR-TEMPLATES
    (each also into `internal/diag/catalog/constants.go`'s `retiredCodes`); §12's `E9009` rows → CONFORM-REFUSED;
    `E8101` `result`'s new text → TS-BIG (it regenerates `internal/gen/ts/testdata/findings/E8101_3.txtar`); W0001's new
    text (§16.1) → LINT-TEXTFIX.

  If S1's `make check` fails on another block, hold that block back the same way and log it.
- **Review and check.** `spec-reviewer` (opus) checks S1's diff against this ADR (every block verbatim, nothing added),
  then `make check` must print `exit=0`. If `diag-check` fails or a test comparing a document's code table with ERRORS.md
  fails, run S2 first and commit S1 and S2 together.

**S2, DIAG.** The orchestrator, then one sonnet go-dev in the main tree with nothing else running. One commit,
`feat(diag): v0.4 codes and messages (ADR-0027)`.
- The orchestrator writes every ERRORS.md block of §3-§21 and §26 (§26.1's `E8004` `definesOnly`, `E8005`
  `foreignDefinesOnly`, `E8009` `definesOption` and `definesEmpty`, and the two meanings; §26.2's `E1119` `filesParams`,
  `filesResult`, `filesRead`, `filesField` and E1119's meaning) but the ones §22.2's S1 list holds back to their units: the new
  codes `E4109`, `E8304`, `E9010`, with their codes rows (`E9003` and `E9005` keep their rows in S2: the orchestrator
  retires each in the commit of the unit that removes its trigger, `E9003` with IR-SIG and `E9005` with IR-TEMPLATES
  (§0), since `internal/ir/rules_decl.go:64` and `translate_ops.go:192,196` report them until then); the variants of
  `E9001` (`construct`, `while`, `recursion`, `list`, `record`, `default`, `value`, `realExponent`), `E9002` (`cells`, the
  existing row renamed, and `translated`), `E4004` (`slot`, the existing row renamed, and `literal`), `E9004` (`type`,
  `field`, `stored`, `check`, `input`), `E9006` (`param`, `map`, `list`, `read`, `ref`, `bigintRead`), `E9007` (`field`),
  `E9008` (`receiver`, `param`, and its meaning; §12's block), `E8013` `tableRead`, `E8014` Kind `TableRead`, `E8019`
  Kind `UnselectedTableRead` and its Way, `E8101` `literal`, `E3311` (`float`, `float32`), `E1001` (`newer`, `retired`),
  `E1905` `tableKey`, `E8009` (`cName`, `optionTwice`), `E1019` `targetQuoted`, `E1009` `templateRootQuoted` (and their
  meanings), `E8005` `reachedImport`, `E1118`'s new position words, the ERRORS §1.4 Kind rows and `Local`'s `E1118`,
  ERRORS §1.5's `source` row, ERRORS §1.6's pairs for `E4002` and `E4109` (and §11's `E3201` `value does not fit Int`)
  and its sentence naming `E8304`, and §18's rows (from its section). `E9009`'s rows, `E8101` `result`'s text and `W0001`'s text wait for their units (S1's list).
  - The count sentence is recounted by diaggen; if diaggen disagrees, recount (diaggen wins; never edit around it).
- The go-dev:
  - runs `go run ./internal/diag/cmd/diaggen -out internal/diag -runtime internal/gen` (`codes.go` and `codes_test.go`
    regenerated, never hand-edited);
  - renames the call sites the variant splits require: `diag.E9001.At` → `AtConstruct`
    (`internal/ir/translate.go:225`), `E9004.At` → `AtType`, `E9008.At` → `AtReceiver` (`internal/conform/vectors.go`,
    `fill_test.go:390`), `E9002.At` → `AtCells` (`internal/ir/rules_decl.go`), `E4004.At` → `AtSlot`
    (`internal/eval/assign.go:253`), `E3311`'s and `E1001`'s constructors (`check/convert.go:43`, `project/schema.go:123`);
  - adds `diag.KindUnselectedTableRead: diag.KindWayUnselectedTableRead` to `wayOf` (`internal/ir/tables.go:102`,
    granted), which `TestWayOfCoversEveryE8019Kind` requires once the Kind exists;
  - moves the "unknown code" examples off `E4109`, which now exists, to `E4110` (`internal/diag/catalog/catalog_test.go:81`,
    `runtime_test.go:37`);
  - updates `internal/diag/render_test.go`'s count and runs `go test ./internal/diag -update` (read the diff: the new rows
    only);
  - names no new code in production code otherwise (the units bring their reports).
- `make check` must be green. No review: no decision is left in S2.

**S3, the units.**
- Start any unit whose "after" units have all landed on `main`, within §22.1's caps (6 builders, 2 heavy runs).
- Each delegation uses orchestration.md's template: GOAL (from the unit's section); OWNER/SCOPE (exactly the packages and
  files below; a granted file is named); READ FIRST (this ADR's §0, §22.1, the unit's section, the spec sections it
  cites, DOCTRINE §3-§5, `.claude/rules/go.md`); CONTRACTS (the frozen interfaces it reads; the units the "Frozen
  contracts" column marks change one under IMPLEMENTATION-PLAN §4's review rule, with this ADR as the approval); TESTS
  (the section's tests, each citing its rule; every new code or variant has its txtar); VERIFY (§22.1's capped
  `go test` of its packages, `-race` where it touches concurrency, the C++ compile suites through `heavy.sh`, and for a
  generator or runtime unit `TestCommands`, `TestExamples` and `make diag-check`; the audit; the log attached); REPORT
  BACK (files touched, gaps, any choice not in this ADR, what is unverified). The prompt states the tier and why, and
  ends with "send your final report; do not stop without it".

| Unit | Packages and files (exclusive; granted files named) | Tier | Size | After | § | Frozen contract |
|---|---|---|---|---|---|---|
| GO-FMA | `internal/gen/go` (`rt.go.txt` `MulFloat`, `DivFloat`; scan test; v3 fixture; `rt.go` goldens) | sonnet | S | S2 | 3 | runtime text |
| EVAL-FMA | `internal/eval/std` (`floatArith`; `TestFloatArithNeverFuses`) | sonnet | XS | S2 | 3 | |
| CPP-RT-FORMULAS | `internal/gen/cpp/runtime` (`canon_runtime.h.txt`: every formula helper of §3, §5, §6, §7, §8, §9, §10; CODEGEN §7.4, CONFORMANCE §5's and §7.2's canary sentences and CODEGEN §5.10's integer-lookup bullet in its commit) | opus | M-L | S2 | 3 | runtime text |
| TESTKIT-CXX | `internal/testkit/cxx` | sonnet | S | S2 | 3 | |
| FMA-SCAN | `tools/fma-scan.sh`, Makefile `fma-scan` (it also runs EVAL-FMA's pin) | sonnet | S | EVAL-FMA | 3 | |
| CPP-CNAMES | `internal/check` (`emit.go`, `tables.go`: the `cName` check and its names; `testdata/findings/E8009_52.txtar`); CODEGEN §2.1's list in its commit | sonnet | XS | F32-CHECK | 3 | |
| IR-CONTROL | `internal/ir` (`pexpr.go`, new `walk.go`, `translate.go`, new `translate_stmt.go`, new `translate_match.go`, `inputs.go`, `goplan_translated.go`, `goplan_pureuse.go`); granted `internal/testkit/progen/ops_emit_test.go` (the `E9001` operator's site becomes a `while`), `internal/testkit/golden/testdata/membership/refused.txtar` (its `match` becomes a `while`), new `internal/gen/go/testdata/findings/E8304_1.txtar` and new `internal/gen/go/nomember_internal_test.go` | opus | L | S2 (it lands after CONFORM-REFUSED) | 4 | §4.5 IR |
| IR-LOOPS | `internal/ir` (new `translate_loops.go`, new `translate_recursion.go`, translator files); granted `internal/testkit/progen/ops_emit_test.go` (an `E9010` operator; the `E9009` operator becomes a loop nest under the work cap whose vector passes 1,000,000 steps), `internal/conform/testdata/findings/E9009_2.txtar` and `internal/build/testdata/conform/E9009_1.txtar` (renamed `recursion_refused.txtar`) | opus | M | IR-CONTROL | 4 | §4.5 IR |
| GO-CONTROL | `internal/gen/go` (`pure.go`, `pure_expr.go`, `translated.go`) | sonnet | M | IR-LOOPS, GO-FMA | 4 | |
| CPP-CONTROL | `internal/gen/cpp` (`translate.go` split, `signals.go`, `fns.go`) | sonnet, opus review | M | IR-LOOPS, CPP-CONF-TABLE | 4 | |
| TS-CONTROL | `internal/gen/ts` (`tr.go` split, labels, IIFE, `void x;`, `canonFail`) | sonnet | M | IR-LOOPS, TS-BRAND | 4 | |
| CONFORM-REFUSED | `internal/conform` (`decls.go` skip `Body == nil`; `expect.go:72,75` pass the vector's inputs; `findings/E9009_1.txtar`); lands in wave A, before IR-CONTROL (no refused function's vectors are evaluated while the new refusals land); §12's `E9009` rows into ERRORS.md in its commit | sonnet | S | S2, CNF-CAP | 4 | |
| EX-CONTROL | `examples/features/control/` | sonnet | S | GO-CONTROL, CPP-CONTROL, TS-CONTROL, GOLDEN-CONF-RUN | 4 | |
| F32-CHECK | `internal/check` (`ops.go`, `convert.go`, `lists.go`, `bcall.go`, `builtins.go`, `refine.go`, `litcheck.go`, `info.go`); granted `internal/types/judge.go` (Join row); IMPLEMENTATION-PLAN §4.7's `ConvKind` comment in its commit | opus | L | S2 | 8 | §4.2 Join, §4.7 Info |
| F32-EVAL | `internal/eval` (`expr.go`, `ops.go`, `convert.go`), `internal/eval/std` (`arith.go`, `math.go`, `aggregate.go`, the conversions) | opus | M | with F32-CHECK (one series), EVAL-FMA | 8 | |
| F32-IR | `internal/ir` (`pexpr.go` `Convert`, `translate_expr.go`, `translate_ops.go`, `translate_call.go`, `bounds.go`, `goplan_pureuse.go`) | opus | M | F32-CHECK, IR-LOOPS | 8 | §4.5 IR |
| F32-GO / F32-CPP / F32-TS | `internal/gen/go` (`rt.go.txt`'s `F32` helpers; CONFORMANCE §3's `Float32` rows in its commit) / `internal/gen/cpp` / `internal/gen/ts` (`canonFround`; granted the `tsHelpers` line of `internal/ir/constants_tables.go`: each name reserved in the commit that adds its unit, `TestHelperNamesAreStageEs`) | sonnet (cpp: opus review) | M / M / S | F32-IR, CPP-RT-FORMULAS (cpp), GO-CONTROL / CPP-CONTROL / TS-CONTROL | 8 | |
| F32-CONFORM | `internal/conform` | sonnet | XS | F32-EVAL, CONFORM-REFUSED | 8 | |
| IR-SIG | `internal/ir` (`fn.go` `Read.Param`/`Presence`, `translate_sig.go`, `rules_decl.go`, `rules_gen_openfn.go`, plan names; `E9006` `ref`, `findings/E9006_10.txtar`); retires `E9003`: deletes `rules_decl.go:59-66`'s check and `findings/E9003_1.txtar`; granted `internal/ir/text_forms_test.go` (expects `E9004`) and `internal/testkit/progen/ops_emit_test.go:58` (operator deleted); the orchestrator moves the rows to "Retired numbers", adds `E9003` to `internal/diag/catalog/constants.go:83` `retiredCodes` and runs diaggen in this commit | opus | M | F32-IR | 5 | §4.5 IR |
| IR-BODY | `internal/ir` (`translate_read.go`, new `translate_opt.go`, `translate_list.go`, `translate_record.go`, `pexpr.go`, `translate_match.go`: the optional and structured-parameter scrutinees of §4, `translate/optionals.txtar`) | opus | L | IR-SIG | 5 | §4.5 IR |
| EVAL-STRUCT | `internal/eval` (TS-mode reads of structured params, list elements) | opus | S | F32-EVAL | 5 | |
| CNF-STRUCT | `internal/conform` (`vectors.go`, `project.go`, `candidates.go`, `keys.go`, `decls.go`; `E9008_2`); granted `internal/build/testdata/conform/E9008_2.txtar` | opus | M | IR-BODY, EVAL-STRUCT, F32-CONFORM | 5, 12 | |
| GO-STRUCT / CPP-STRUCT / TS-STRUCT | the generator packages (new `params.go`/`pure_record.go`; C++ §2.7 placement; the presence test before a `match`'s `switch`; Go: `rt.Index`, CONFORMANCE §3's `xs[i]` row in its commit; TS: `canonAt`, granted the `tsHelpers` line of `internal/ir/constants_tables.go`: each name reserved in the commit that adds its unit, `TestHelperNamesAreStageEs`) | sonnet (cpp: opus after two failed reviews) | M-L / L / M | IR-BODY, CNF-STRUCT, F32-GO / F32-CPP / F32-TS | 5 | |
| EX-STRUCT | `examples/features/structured/` (with a `match` on an optional parameter and its `none` vectors) | sonnet | M | GO/CPP/TS-STRUCT | 5 | |
| PROGEN-OPS | `internal/testkit/progen` (`ops_emit_test.go`: retarget E9004 to `-> [Int]`, E9006 to a map param, E9002's op to a list result) | sonnet | S | S2 | 5, 6 | |
| LK-TYPES | `internal/types` (new `lookup.go`, `constants.go`) | opus | S | S2 | 6 | |
| LK-CHECK / LK-WIRE | `internal/check` (`wire.go`, keeping `c.coll(r)` before `types.FnStored(m.Type, true)`) / `internal/wire` (`form.go`: `exportsMethods`; `Stored` kept, now `types.FnStored(sig, false)`) | sonnet | S / S | LK-TYPES (check: after CPP-CNAMES, the `internal/check` queue) | 6 | |
| LK-EVAL | `internal/eval` (`tsmode.go`, `call.go`) | opus | S | LK-TYPES, EVAL-STRUCT | 6 | |
| LK-IR-CLASS | `internal/ir` (`fns.go`, `precompute.go`, `rules_decl.go`, `translate.go`, `constants.go`, `rules_gen_*`, `typeref_range_test.go`); granted `internal/wire/form.go` and `form_test.go` (deletes `wire.Stored` and its test once `kindOf` is switched) and `internal/conform/fill_test.go`, `example_test.go` (the `half` tests) | opus | M | LK-TYPES, LK-WIRE, IR-BODY, IR-SHAREDWALK | 6 | §4.5 IR |
| LK-IR-KEY | `internal/ir` (`pexpr.go` `KeyRead`, new `translate_key.go`, `translate_ops.go`, mode rules, plan names) | opus | M-L | LK-IR-CLASS | 6 | §4.5 IR |
| LK-CONFORM | `internal/conform` (integer lookups' vectors, key candidates) | opus | M | LK-IR-KEY, CNF-STRUCT | 6 | |
| LK-GO / LK-CPP / LK-TS | the generator packages (Go: `rt.KeyNotFound`, CONFORMANCE §3's key-read row in its commit; C++: through `canon::KeyNotFound`, `RangeFault`, `WidthFault`; TS: `canonKeyNotFound`, granted the `tsHelpers` line of `internal/ir/constants_tables.go`: each name reserved in the commit that adds its unit, `TestHelperNamesAreStageEs`) | sonnet, opus review | M each | LK-CONFORM, GO/CPP/TS-STRUCT | 6 | |
| LK-EX | `examples/features/lookup/` | sonnet | S-M | LK-GO, LK-CPP, LK-TS | 6 | |
| EVAL-POW | `internal/eval/std` (`pow.go`, `math.go`, `constants.go`) | opus | M | F32-EVAL | 7 | |
| EVAL-BITS | `internal/eval/std` (`bits.go`, `E4109`, `testdata/findings/E4109_1.txtar`); lands with CHECK-MATH (one `cherry-pick -n`, one `make check`) | opus | S | EVAL-POW | 9 | |
| SYN-TSBIGFN | `internal/syntax` (`annot_catalog.go`) | sonnet | XS | S2 | 11 | |
| CHECK-MATH | `internal/check` (`builtins.go`, `bcall.go`: `pow` row choice, bit rows, static `E4109`, fn-site `E1118`); granted `internal/testkit/progen/ops_emit_test.go` (an `E4109` operator); lands with EVAL-BITS | opus | M | LK-CHECK, SYN-TSBIGFN | 7, 9, 11 | |
| IR-MATH | `internal/ir` (`tables.go`, `translate_call.go`, `constants.go`, `fn.go` `ExportFn.BigInt`, `translate_read.go` `bigintRead`, `rules_safeints.go`, `E8101` `literal`) | opus | M | LK-IR-KEY, CHECK-MATH | 7, 9, 11 | §4.5 IR |
| EVAL-TSBIG | `internal/eval` (TS frame for bigint fns) | opus | S | LK-EVAL, SYN-TSBIGFN | 11 | |
| GO-MATH / CPP-MATH / TS-MATH | the generator packages (helper maps, nesting, `callSignals`; Go: `rt.go.txt`'s helpers, CONFORMANCE §3's `sqrt`, `pow` and bit rows in its commit; TS: the helper units, granted the `tsHelpers` line of `internal/ir/constants_tables.go`: each name reserved in the commit that adds its unit, `TestHelperNamesAreStageEs`) | sonnet | S each | IR-MATH, LK-GO / LK-CPP / LK-TS | 7, 9 | |
| TS-BOUNDS32 | `internal/gen/ts` (`bounds32.go` and its hook) | opus | M | TS-MATH | 9 | |
| TS-BIG | `internal/gen/ts` (bigint fns, `n` literals; the `…Big` helper units, granted the `tsHelpers` line of `internal/ir/constants_tables.go`: each name reserved in the commit that adds its unit, `TestHelperNamesAreStageEs`); `E8101` `result`'s new text into ERRORS.md in its commit (regenerates `internal/gen/ts/testdata/findings/E8101_3.txtar`) | opus | L | TS-BOUNDS32, EVAL-TSBIG | 11 | |
| EX-MATH | `examples/features/math/` | sonnet | M | GO-MATH, CPP-MATH, TS-BIG | 9 | |
| IR-TEMPLATES | `internal/ir` (`tables.go`, `translate_ops.go`, `ir.FormatSpec`, `TemplatePart.Spec`); retires `E9005`: removes `translate_ops.go:189-197`'s reports and `untemplated` (`tables.go:46`), deletes `findings/E9005_1.txtar`, regenerates `refusals.txtar` without its `E9005` lines; granted `internal/testkit/progen/ops_emit_test.go:60` (operator deleted); the orchestrator retires `E9005` in ERRORS.md and `retiredCodes` and runs diaggen in this commit | opus | S-M | IR-MATH | 10 | §4.5 IR |
| GO-TEMPLATES / CPP-TEMPLATES / TS-TEMPLATES | the generator packages (Go: CONFORMANCE §3's template row in its commit; TS: §10.1's helper units, granted the `tsHelpers` line of `internal/ir/constants_tables.go`: each name reserved in the commit that adds its unit, `TestHelperNamesAreStageEs`) | sonnet (cpp: opus review) | M each | IR-TEMPLATES, GO-MATH / CPP-MATH + TESTKIT-CXX / TS-BIG | 10 | |
| CNF-CAP | `internal/conform` (new `caps.go`, hooks) | sonnet | S | S2 | 12 | |
| CPP-CONF-TABLE | `internal/gen/cpp` (`conformance.go`, constants) | opus | S-M | S2 | 12 | |
| GOLDEN-CONF-RUN | `internal/testkit/golden`; Makefile `goldens-vet` line | sonnet | S | TESTKIT-CXX, CPP-CONF-TABLE | 12 | |
| FUZZ-CORE | `internal/testkit/progen` (fifth suite, harness, v0.3 subset in three targets); Makefile `fuzz-formulas` | opus | L | PROGEN-OPS, GOLDEN-CONF-RUN | 12 | |
| CNF-EDGES | `internal/conform` (new `edges.go`; the `Float` seeds ±0.1; `examples/features/ts/expected/ts/out/ts.conformance.test.ts` moves) | opus | M | LK-CONFORM, IR-MATH, GO-FMA | 12 | |
| FUZZ-V04 | `internal/testkit/progen` (v0.4 constructs) | opus | M-L | FUZZ-CORE, every construct's generator units | 12 | |
| EX-FORMULAS | `examples/features/formulas/`; granted `internal/testkit/golden` (`TestFormulasCapturedFromLegacy`, smoke) and `internal/gen/ts/testdata/drivers-examples/formulas.test.js` | sonnet | M | every construct's generator units, GOLDEN-CONF-RUN | 13 | |
| EX-GUIDE | `internal/cli/guide/formulas.md`, `index.md`; `examples/guide/legacyformula/`; `examples/project.canon` root; the guide-example test table | sonnet | M | EX-FORMULAS | 13 | |
| BENCH-CONF | `internal/testkit/cmd/vectorgen`; Makefile `bench-conform` | sonnet | S-M | CNF-CAP, CPP-CONF-TABLE | 13 | |
| TS-BRAND | `internal/gen/ts` (`helpers.ts.txt` `CanonEvalError`) | sonnet | S | S2 | 14 | |
| FUZZ-READER | `internal/gen/cpp` test files (`reader_diff_main.cpp`, new `reader_fuzz_test.go`, `testdata/reader/json.dict`); Makefile | sonnet | S | S2 | 15 | |
| READER-NODES | `internal/gen/cpp/runtime` (`canon_runtime_json.h.txt`; CODEGEN §7.5); granted `internal/gen/cpp` `reader_diff_test.go` (seeds), new `strict_nodes_test.go`, `testdata/main/strict_nodes_main.cpp` | opus | S-M | FUZZ-READER, CPP-RT-FORMULAS | 15 | public C++ API (additive) |
| E34-TEXT | `internal/edit`; granted `api/rename_wire_test.go` | opus | S | EDIT-DIRUNDO | 16 | |
| LINT-TEXTFIX | `internal/lint` (`fix.go`, `lint.go`); granted `internal/edit/renamewire.go` (delete `TextReach`, lint's only caller gone) and `internal/edit/reach_export_test.go` (drop its TextReach column); W0001's new text into ERRORS.md in its commit | sonnet | XS | E34-TEXT | 16 | |
| UNGEN-ANN | `internal/ir` (`rules_cppdefines.go`, `rules_emit.go`: the annotation-site rule) | sonnet | S | S2 | 16 | |
| HINT-DEFAULT | `internal/ir` (C++ plan default and marks) | sonnet, opus review | M | UNGEN-ANN, IR-SHAREDWALK | 16 | |
| VALUE-MAPINDEX | `internal/value` (`keyindex.go`, `constants.go`, test); granted `internal/eval/assign.go` (map branch) | opus | S | S2 | 17 | §4.3 value (additive) |
| TEST-RELEASE | `internal/build` (`tests.go`, two internal tests, a new one) | sonnet | XS-S | S2 | 17 | |
| IR-SHAREDWALK | `internal/ir` (`precompute.go`, `rules_wireforms.go`, `rules_textforms.go`, `rules_safeints.go`, `goplan_imports.go`, `rules_gen_values.go`); granted new `api/shared_emit_scale_test.go` | sonnet, opus review | S | S2 | 17 | |
| CHECK-SOMECASE | `internal/check` (`facts.go`, `facts_unsure.go`, `chain.go`, `call.go`, `convert.go`) | opus | M | CHECK-AMENDTABLEKEY, SYN-AMENDHEAD, EDIT-QUOTEBUILTINS | 18 | |
| CHK-COLLOUT | `internal/check` tests (`namekeys_test.go`, `complete_test.go`) | sonnet | XS | CHECK-SOMECASE | 18 | |
| EVAL-ENTRYSPAN | `internal/eval` (`run.go`, `root.go`, `lists.go`, `records.go`); granted `internal/edit` (`index.go`, `walk.go`, `spelling.go`, `index_internal_test.go`), the `graph_json.txtar` golden and `internal/build/testdata/builds/identity_members.txtar` | opus | S | EVAL-TSBIG, EDIT-QUOTEBUILTINS | 18 | API-visible spans (no signature) |
| EVAL-LITKEY | `internal/eval` (`convert.go`, `lists.go`); granted `internal/build/testdata/builds/identity_members.txtar` | opus | S | EVAL-ENTRYSPAN | 18 | |
| API-LAYERCAUSE | `api` (`value_cause.go`, `refs_brokenlayer_test.go`) | sonnet | S | S2 | 18 | |
| EVAL-OPENRANGE | `internal/eval` (`lists.go` range iterator) | opus | XS | EVAL-LITKEY | 18 | |
| RECHECK-PLAIN | `internal/build` (`layers.go`, `layermerge.go`); `internal/workspace` (`layers.go`, `edit.go`, `editscope.go`, new `recheck_plain_internal_test.go`); one new `api` test | opus | S-M | S2 | 19 | |
| EDIT-REFSBASE | `internal/edit` (`refs.go`); one new `api` test | opus | XS-S | S2 | 19 | |
| EDIT-JSONREPAIR2 | `internal/edit` (new `applystaticfile.go`, `applystaticdir.go`, `applystatic.go`, `place.go`, `atpath.go`); new `api/edit_poisoned_file_test.go` and `api/edit_dir_undo_test.go` | opus | M | EDIT-REFSBASE | 19 | |
| EDIT-DIRUNDO | `internal/edit` (`applyremove.go`, `applystaticdir.go`, `place.go`, `layersite.go`) | opus | S | EDIT-JSONREPAIR2 | 19 | |
| SYN-AMENDHEAD | `internal/syntax` (`parse_amend.go`); granted `internal/check` (`amendpath.go`, `amendkey.go`, `layers.go`) and `internal/edit` (`applylayerline.go`, `layerrows.go`) | opus | S-M | SYN-TSBIGFN, CHECK-AMENDTABLEKEY, E34-TEXT, LINT-TEXTFIX | 20 | |
| CHECK-REFAPPLIED | `internal/check`; granted new `internal/testkit/golden/refapplied_test.go` and its `testdata/refapplied/` project (the go/cpp/ts generate-and-compile row) | opus | S | CHECK-MATH | 20 | |
| VERIFY-ASCOPYMARK | `internal/verify` (`walk.go`) | opus | XS | S2 | 20 | |
| CHECK-FOLDBAG / CHECK-EMITOPTTWICE / CHECK-AMENDTABLEKEY | `internal/check` (CHECK-AMENDTABLEKEY: granted `internal/eval/amend.go` and `layers.go`) | sonnet | XS each | CHECK-REFAPPLIED (one at a time) | 20 | |
| EDIT-QUOTEBUILTINS | `internal/edit`; granted a new `internal/check/builtin_names.go` (the exported built-in name list) | sonnet | XS | SYN-AMENDHEAD | 20 | |
| PROJECT-QUOTEDKEY | `internal/project` | sonnet | XS | S2 | 20 | |
| IR-DEFINEFAMILIES / IR-REACHEDHINT | `internal/ir` (the foreign-define judge / the `reached` hint) | sonnet | XS each | HINT-DEFAULT / IR-DEFINEFAMILIES | 20 | |
| FILES-CHECK | `internal/check` (`filesvars.go`, new `filesmethod.go`, `constants.go`; §26.2's fixtures and info test) | opus | S-M | CHK-COLLOUT | 26.2 | §4.7 (`Uses` holds `{m}`, additive) |
| FILES-EVAL | `internal/eval` (`viewmethod.go`: `Evaluator.Method`); granted `internal/build/edithost.go` | opus | XS | EVAL-OPENRANGE | 26.2 | |
| FILES-EDIT | `internal/edit` (`place.go`, new `placemethod.go`, `apply.go` (`Request.Draft`), `applyrenamekey.go`, `applyremove.go` (no inverse built under `Request.Draft`), `layersite.go`, `undoverify.go`, edit txtars, `testdata/parity/mismatches.txt`); granted `internal/workspace/draft.go` (about 3 lines), new `api/edit_files_method_test.go`, `internal/lint/testdata/findings/W0006_4.txtar`; API W5's sentence and §7.2's `order` row in its commit | opus | S-M | FILES-CHECK, FILES-EVAL, the edit queue's last | 26.2 | |
| CHECK-DEFINESMODE | `internal/check` (`constants.go`, `emit.go`, new `emitdefines.go`, `E8009_53`, `E8009_54`, regenerated `E8009_15`); granted the four `internal/ir/testdata/refusedmode/cpp_*.txtar` (regenerated) | sonnet | S | S2, FILES-CHECK; lands together with IR-CPPDEFINESONLY (its row) | 26.1 | |
| IR-CPPDEFINESONLY | `internal/ir` (§26.1's file list) | opus | M | both `internal/ir` queues drained; its worktree starts from `main` plus CHECK-DEFINESMODE's reviewed worktree commit (cherry-picked, not landed: `tables.go` names `check.ModeDefines`); the two land together (one `cherry-pick -n` each, one `make check`) | 26.1 | §4.5 (`ir.Mode` gains `ModeDefines`, appended) |
| CPP-DEFINESMODE / CNF-DEFINESMODE | `internal/gen/cpp` (`gen.go`, `errors.go`, new test) / `internal/conform` (`conform.go`, new test) | sonnet | XS each | IR-CPPDEFINESONLY and CPP-TEMPLATES / IR-CPPDEFINESONLY and CNF-EDGES | 26.1 | |
| BUILD-DEFINESMODE | `internal/build` (`crossroots.go`, `strays.go`, `strays_test.go`, `W8030_1.txtar`, new `definesmode_test.go`) | sonnet | S | CPP-DEFINESMODE, CNF-DEFINESMODE | 26.1 | |
| EX-DEFINESONLY | `examples/features/definesonly/` | sonnet | XS | CPP-DEFINESMODE, CNF-DEFINESMODE | 26.1 | |
| GUIDE | `internal/cli/guide` (every guide line of §3-§21 and §26 not EX-GUIDE's; `changes.md` for §21) and its goldens | sonnet | S | EX-GUIDE and every unit but TIDY, CLEANUP, LANG-02 | 22.4 | |
| TIDY | §17.4's `sharedscale_test.go` pin and §20's TIDY rows (20.7) | sonnet | S | every unit but CLEANUP and LANG-02 | 17.4, 20 | |
| CLEANUP | dup-in-repo and dead code only (§22.5) | sonnet | S | every unit but LANG-02 | 22.5 | |
| LANG-02 | `internal/project`, `api/constants.go:233`, every file holding `canon: "0.1"` (the three `E1001` fixtures first moved to `"0.3"`), the goldens; §21's spec texts in its commit | sonnet | M | CLEANUP (last of all) | 21 | `api/canon.go` `Version()` value |

**`internal/ir` is shared by file.** The translator files (`pexpr.go`, `fn.go`, `translate*.go`, `tables.go`,
`walk.go`) form one queue: IR-CONTROL → IR-LOOPS → F32-IR → IR-SIG → IR-BODY → LK-IR-CLASS → LK-IR-KEY → IR-MATH →
IR-TEMPLATES. The other `internal/ir` units edit other files and may run beside that queue and beside each other when
their files are disjoint: HINT-DEFAULT, then IR-DEFINEFAMILIES, then IR-REACHEDHINT (the C++ plan files); UNGEN-ANN
(`rules_cppdefines.go`, `rules_emit.go`: the annotation rule); IR-SHAREDWALK (`precompute.go` and the rule walkers)
**before** LK-IR-CLASS, which also edits `precompute.go` (IR-MATH's `rules_safeints.go` comes after it too). The
`tsHelpers` line of `constants_tables.go` belongs to the TS units, each granted it in turn (the gen/ts queue's order); no
`internal/ir` unit edits that line. A unit that needs an `ir` file outside its set stops and reports.

**Package queues** (each runs in order, one builder at a time):

| Package | Queue |
|---|---|
| `internal/ir` (translator) | IR-CONTROL → IR-LOOPS → F32-IR → IR-SIG → IR-BODY → LK-IR-CLASS → LK-IR-KEY → IR-MATH → IR-TEMPLATES |
| `internal/ir` (other files) | {UNGEN-ANN, IR-SHAREDWALK} → HINT-DEFAULT → IR-DEFINEFAMILIES → IR-REACHEDHINT → IR-CPPDEFINESONLY (§26; also after the translator queue, landing with CHECK-DEFINESMODE) |
| `internal/gen/go` | GO-FMA → GO-CONTROL → F32-GO → GO-STRUCT → LK-GO → GO-MATH → GO-TEMPLATES (IR-CONTROL's two new test files are disjoint and may land beside it) |
| `internal/gen/cpp` | CPP-CONF-TABLE → CPP-CONTROL → F32-CPP → CPP-STRUCT → LK-CPP → CPP-MATH → CPP-TEMPLATES → CPP-DEFINESMODE (§26) (FUZZ-READER's and READER-NODES' test files are disjoint and may run beside it) |
| `internal/gen/cpp/runtime` | CPP-RT-FORMULAS → READER-NODES |
| `internal/gen/ts` | TS-BRAND → TS-CONTROL → F32-TS → TS-STRUCT → LK-TS → TS-MATH → TS-BOUNDS32 → TS-BIG → TS-TEMPLATES |
| `internal/check` | F32-CHECK → CPP-CNAMES → LK-CHECK → CHECK-MATH → CHECK-REFAPPLIED → CHECK-FOLDBAG → CHECK-EMITOPTTWICE → CHECK-AMENDTABLEKEY → (SYN-AMENDHEAD's and EDIT-QUOTEBUILTINS's granted files) → CHECK-SOMECASE → CHK-COLLOUT → FILES-CHECK → CHECK-DEFINESMODE (§26) |
| `internal/eval` | F32-EVAL (with F32-CHECK) → EVAL-STRUCT → LK-EVAL → EVAL-TSBIG → EVAL-ENTRYSPAN → EVAL-LITKEY → EVAL-OPENRANGE → FILES-EVAL (§26) (VALUE-MAPINDEX's `assign.go` and CHECK-AMENDTABLEKEY's `amend.go` and `layers.go` are disjoint) |
| `internal/eval/std` | EVAL-FMA → F32-EVAL's std part → EVAL-POW → EVAL-BITS (which lands with CHECK-MATH) |
| `internal/conform` | CNF-CAP → CONFORM-REFUSED → F32-CONFORM → CNF-STRUCT → (LK-IR-CLASS's granted `fill_test.go`, `example_test.go`) → LK-CONFORM → CNF-EDGES → CNF-DEFINESMODE (§26) |
| `internal/edit` | EDIT-REFSBASE → EDIT-JSONREPAIR2 → EDIT-DIRUNDO → E34-TEXT → (LINT-TEXTFIX's granted files) → (SYN-AMENDHEAD's printer) → EDIT-QUOTEBUILTINS → (EVAL-ENTRYSPAN's granted files) → FILES-EDIT (§26) |
| `internal/syntax` | SYN-TSBIGFN → SYN-AMENDHEAD |
| `internal/build` | by file: TEST-RELEASE (`tests.go`), RECHECK-PLAIN (`layers.go`, `layermerge.go`), BUILD-DEFINESMODE (`crossroots.go`, `strays.go`, §26.1), FILES-EVAL's granted `edithost.go` (§26.2), testdata grants |
| `internal/types` | by file: F32-CHECK's granted `judge.go` (the Join row), LK-TYPES (new `lookup.go`, `constants.go`) |
| `internal/wire` | LK-WIRE → (LK-IR-CLASS's granted `form.go`, `form_test.go`) |
| `internal/testkit/golden` | by file: IR-CONTROL's `testdata/membership/refused.txtar`, GOLDEN-CONF-RUN, CHECK-REFAPPLIED's new `refapplied_test.go`, EX-FORMULAS' granted test files |
| `api` | by file: API-LAYERCAUSE (`value_cause.go`, `refs_brokenlayer_test.go`); the other units' new test files (§17-§19, and FILES-EDIT's `edit_files_method_test.go`, §26.2) are disjoint |
| `internal/testkit/progen` | PROGEN-OPS → FUZZ-CORE → FUZZ-V04, the granted operator edits of IR-CONTROL, IR-LOOPS, CHECK-MATH, IR-SIG and IR-TEMPLATES interleaved one at a time |
| `internal/project` | PROJECT-QUOTEDKEY → LANG-02 |
| `internal/cli` | EX-GUIDE → GUIDE |
| `internal/workspace` | by file: RECHECK-PLAIN (`layers.go`, `edit.go`, `editscope.go`), FILES-EDIT's granted `draft.go` (§26.2) |
| `internal/lint` | by file: LINT-TEXTFIX (`fix.go`, `lint.go`), FILES-EDIT's granted `testdata/findings/W0006_4.txtar` (§26.2) |
| `examples` | by directory: each EX-* unit owns its new directory (EX-DEFINESONLY: `examples/features/definesonly/`, §26.1) |
| `internal/diag` | S2 (orchestrator-run diaggen); diaggen runs again in the commits of IR-SIG, IR-TEMPLATES, CONFORM-REFUSED, TS-BIG and LINT-TEXTFIX (S1's held-back ERRORS changes); §26's rows come with S2; no other unit brings a code |

**The critical path** is the translator queue, nine opus units, with each target's generator queue a step behind it:
S1 → S2 → IR-CONTROL → IR-LOOPS → F32-IR (after F32-CHECK) → IR-SIG → IR-BODY → LK-IR-CLASS → LK-IR-KEY → IR-MATH →
IR-TEMPLATES → TS-TEMPLATES (the longest generator tail, behind TS-BIG) → EX-FORMULAS → EX-GUIDE → GUIDE → TIDY →
CLEANUP → LANG-02 → §23. Start IR-CONTROL, F32-CHECK and the generator heads (GO-FMA, CPP-CONF-TABLE,
CPP-RT-FORMULAS, TS-BRAND) first; the debt units of §16-§20 and §17 run in the gaps, on their own packages.

**Wave plan, for the status file** (a forecast; the "after" column binds):

| Wave | Units |
|---|---|
| A | IR-CONTROL, F32-CHECK + F32-EVAL, GO-FMA, EVAL-FMA, CPP-RT-FORMULAS, CPP-CONF-TABLE, TS-BRAND; as slots free: LK-TYPES, CNF-CAP, CONFORM-REFUSED (it lands before IR-CONTROL), TESTKIT-CXX, FMA-SCAN, UNGEN-ANN, IR-SHAREDWALK, SYN-TSBIGFN, PROGEN-OPS, VALUE-MAPINDEX, TEST-RELEASE, RECHECK-PLAIN, EDIT-REFSBASE, VERIFY-ASCOPYMARK, PROJECT-QUOTEDKEY, FUZZ-READER, API-LAYERCAUSE |
| B | IR-LOOPS, CPP-CNAMES, LK-CHECK, LK-WIRE, EVAL-POW, GOLDEN-CONF-RUN, HINT-DEFAULT, READER-NODES, EDIT-JSONREPAIR2, BENCH-CONF |
| C | F32-IR, GO-CONTROL, CPP-CONTROL, TS-CONTROL, F32-CONFORM, EVAL-STRUCT, FUZZ-CORE, EDIT-DIRUNDO, IR-DEFINEFAMILIES |
| D | IR-SIG, IR-BODY, F32-GO, F32-CPP, F32-TS, EX-CONTROL, CNF-STRUCT, CHECK-MATH, EVAL-BITS, E34-TEXT, IR-REACHEDHINT |
| S4 | the mid-run gates (below) |
| E | LK-IR-CLASS, LK-IR-KEY, GO/CPP/TS-STRUCT, EX-STRUCT, LK-EVAL, LK-CONFORM, EVAL-TSBIG, CHECK-REFAPPLIED, LINT-TEXTFIX, CHECK-FOLDBAG, CHECK-EMITOPTTWICE, CHECK-AMENDTABLEKEY |
| F | IR-MATH, LK-GO/CPP/TS, LK-EX, GO/CPP/TS-MATH, TS-BOUNDS32, CNF-EDGES, SYN-AMENDHEAD, EDIT-QUOTEBUILTINS |
| G | IR-TEMPLATES, TS-BIG, EX-MATH, GO/CPP/TS-TEMPLATES, FUZZ-V04, CHECK-SOMECASE, CHK-COLLOUT, EVAL-ENTRYSPAN, EVAL-LITKEY, EVAL-OPENRANGE |
| G2 | §26: FILES-CHECK, FILES-EVAL, then FILES-EDIT; once both `internal/ir` queues have drained, IR-CPPDEFINESONLY (on CHECK-DEFINESMODE's cherry-picked commit), landing with CHECK-DEFINESMODE; then CPP-DEFINESMODE and CNF-DEFINESMODE; then BUILD-DEFINESMODE and EX-DEFINESONLY. The defines chain starts after IR-TEMPLATES and runs beside the formulas' tail (TS-TEMPLATES → EX-FORMULAS → EX-GUIDE); GUIDE waits for both, so it can lengthen the critical path by up to about a day |
| H | EX-FORMULAS, EX-GUIDE, GUIDE, TIDY, CLEANUP, then LANG-02 |

**S4, mid-run gates** (v0.2 ran its long gates first on the release day; v0.3 met `canon test` at 305 s on Resource two
days before the tag). Once wave D has landed (control, `Float32`, IR-SIG, IR-BODY and CNF-STRUCT, the debt units of
wave A), with no heavy unit running:
- `make progen-nightly PROGEN_SEEDS=1` (about 8 minutes) and `make fuzz-formulas PROGEN_SEEDS=1` (FUZZ-CORE's suite);
- `FuzzCheck` and `FuzzEval`, 3 minutes each at `-parallel 4` under 3G;
- **a Resource dry run, light:** build the candidate (§23 step 4's command) and run `check`, `build` and `test` on a
  copy of the measurement tree **without** RD_PATCH (the candidate reads only `canon: "0.1"` until LANG-02; `column` is
  refused only after LK-IR-CLASS), recording wall time, user CPU and peak RSS beside 0.3.0's; outputs diffed against
  0.3.0's, each change classified by the sections whose units have landed. A slowdown over 10%, a `canon test` peak over
  2.5 GB, or an unexplained output change is a new bug (§0);
- §17's joint acceptance (the A/B of VALUE-MAPINDEX, TEST-RELEASE, IR-SHAREDWALK), and the `exptable` RSS A/B v0.3
  left owed (§20 row 76), logged.

An archive kept, a crasher found or an unexplained difference is a new bug (§0): a read-only recon, then a unit in the
package's queue. The release runs all three seeds, every fuzz target and the full dry run again (§23).

### 22.3 Integration

- Cherry-pick each unit's commits onto `main` in landing order, with `make check` before every `cherry-pick --continue`,
  landing only on the conditional `exit=0` command of §22.1.
- **A conflict in ERRORS.md or in diaggen's outputs** (`internal/diag/codes.go`, `codes_test.go`, `render_test.go`'s count,
  `testdata/messages.txtar`) keeps both ERRORS.md changes and is resolved by rerunning diaggen and `go test ./internal/diag
  -update` on the merged tree, never by picking a side. Five units run diaggen in their own commits (IR-SIG, IR-TEMPLATES,
  CONFORM-REFUSED, TS-BIG, LINT-TEXTFIX); IR-TEMPLATES and TS-BIG land one after the other.
- **A conflict in a golden** (`examples/**/expected`, `testdata/**`, the runtime copies) is resolved by regenerating with
  `-update` on the merged tree and reading the diff, never by picking a side. v0.4's generator queues rewrite the same
  goldens in turn; a conflict means a unit ran out of order.
- **Runtime copies:** after each runtime landing (GO-FMA and the gen/go helper units for `rt.go`, CPP-RT-FORMULAS and
  READER-NODES for the C++ headers), every copy under `examples/` and `internal/gen/*/testdata/golden/` must equal the
  embedded text (with the stamp substituted, C++), checked by the sha256 rule of ADR-0026 §9.
- **A conflict in `internal/testkit/progen/testdata/gaps.txt`** keeps every line in the file's order; the coverage
  ratchet (`coverage_test.go`) requires a mutation operator or a `gaps.txt` line for each code the compiler can report:
  `E4109`, `E9010` and `E8304`'s static siblings get operators from their units (CHECK-MATH, IR-LOOPS), and `gaps.txt`
  only shrinks. Retired `E9003` and `E9005` leave the operator table with IR-SIG and IR-TEMPLATES.
- **The Makefile** gains targets from several units (`fma-scan`, `fuzz-reader`, `fuzz-formulas`, `bench-conform`, the
  `goldens-vet` line): a conflict there is a ≤ 20-line orchestrator fixup.
- **A conflict in name-plan code** (`internal/ir/*plan*.go`) is a ≤ 20-line orchestrator fixup, or it goes back to the
  later unit.
- **A conflict in `internal/ir/errors.go` or `constants_tables.go`** (both `internal/ir` queues append constants there
  under §22.1's constants rule, and the TS units edit the `tsHelpers` line) is a ≤ 20-line orchestrator fixup.

### 22.4 GUIDE

EX-GUIDE writes the new topic `formulas` (§13.3). GUIDE writes everything else in `internal/cli/guide/`, every recipe
passing `canon check` in an examples project, and regenerates and reads the guide's goldens:
- `emit.md`'s `export fn` section: the widened subset (`match`, `var`, bounded `for`, `break`/`continue`, no recursion,
  `while` refused; structured parameters and record results; key reads; `sqrt`, `pow` with an `Int` exponent, the bit
  builtins; `Float32` per operation; float templates and specs; `@ts(bigint)` on a fn; at most 1,000,000 iterations,
  `E9010`), with a pointer to `formulas`;
- the lookup rule (8,192 combinations; integer parameters in package functions) and the class's API consequence (§6, gap
  1: a function crossing the limit changes its result types);
- `CanonEvalError` across files and `export *`'s way out (§14); Go's `*rt.EvalError` per output directory;
- `canon guide changes` (new, `changes.md`): every change of meaning of language 0.2 (D-F32ARITH, D-F32BOUND,
  D-F32FIX, D-LITKEY), with the one-line `project.canon` edit and what to re-check (it lands before LANG-02);
- `errors.md` rows for every new or changed code and variant (§1's table);
- `port.md`, `cli.md` (§16.1's rename note), `recipes.md` where they name `E9003`, `E9005` or the old subset;
- the C++ notes: the float guards and the canary, contraction flags free, floating `std::to_chars` for float templates;
- §26: `emit.md`'s `defines` row (§26.1 Spec text 17), `data.md`'s and `cli.md`'s `@files` method lines (§26.2 Spec
  text 14).

GUIDE runs after every unit that changes user-facing behaviour (the formulas' IR and generator units, §16-§20's
behaviour units) and before LANG-02.

### 22.5 CLEANUP

One delegation after every unit but LANG-02 has landed, TIDY included: helpers invented twice (`make audit`,
`dup-in-repo`; the likeliest are the four IR walkers §4 replaced if one survived, the three generators' structured-read
writers, the conformance column writers, and the per-target float-text helpers' shared tables) and dead code left by the
units (`types.Infinite`), then a review; nothing else (TIDY, before it, carries §17.4's `sharedscale_test.go` pin and
§20's TIDY rows). It may not change behaviour; a golden diff in CLEANUP is a bug.

### 22.6 Estimate

About 110 delegations (the units table, §26's nine included, plus S2's go-dev and S1) and five or more new-bug units, as every run has found
(v0.3: about sixty rulings, DECISIONS 453-516). About 140-185 hours of agent time (S0-S2 about 4 h; the units 110-145 h
with review rounds, §26's about 10-14 h of them; S4 and the release about 12 h). The critical path is nine opus `internal/ir` units with review rounds
plus the generator tails, examples, GUIDE, CLEANUP and LANG-02: about 5 to 7 days of wall time (up to a day more if §26's defines chain outlasts the formulas' tail, §22.2's G2), plus any rate-limit stop
(resume each agent where it stopped).

Calibration: v0.3 planned 34 units and ran about a hundred (its edit and layer probes kept finding bugs) in five days; v0.4
plans about a hundred because its formulas touch the checker, the evaluator, the IR and all three generators, construct by
construct. The debt units (§16-§20, §17) sit on packages the formulas do not touch and run in the gaps, so they cost
little wall time.

## 23. Release

Release only when every unit has landed, CLEANUP is reviewed, LANG-02 has landed, and the spec, DECISIONS and `meta/`
are in sync (`meta/state.md` ≤ 80 lines). Each step's command, machine, load at start and end, and result go in the final
acceptance entry of `meta/decisions/log-<date>.md`. Logs go to `/var/tmp/canon-v040/`. Every long step starts with
`run_in_background: true`, and a heartbeat (at most every 45 minutes) stays in place until the last one ends (§0).

**The language version becomes 0.2 (D-LANG02, §21).** LANG-02's commit writes SPEC §3.1's sentence and example, GRAMMAR
§7.1, CLI §3.14, VIEWMODEL, IMPLEMENTATION-PLAN §8/§9 and README's version lines, and moves the code and the fixtures.
`canon version` prints `language 0.2`.

**Steps:**
1. **`make check`** under `systemd-run --user --scope -q -p MemoryMax=6G -p MemorySwapMax=0 env GOTOOLCHAIN=local`, on a
   clean `main`, printing `exit=0`.
2. **Long gates**, one at a time, never together, with no agent running:
   - `make stress` (60 s, 3G, `-race`);
   - `make fuzz-edit` (10 min, 6G), then `git status`: a crasher in
     `internal/edit/testdata/fuzz/FuzzMinimalWriteAll/` is a bug, fixed (failing test first) before the tag;
   - every other fuzz target, 3 minutes each, at `-parallel 4`, under 3G (ADR-0026 §18 step 2's loop, unchanged);
     `FuzzReaderMatchesV020` is in it;
   - `make progen-nightly` (3 seeds at N=10000, about 25 min);
   - **`make fuzz-formulas`** (D-FUZZFORMULAS, 3 seeds, about 25 min a seed): clean, or the kept counterexample is a bug
     fixed before the tag;
   - **`make fuzz-reader`** (§15.2, 10 minutes, 2 workers, 6G) and its judge;
   - **`make fma-scan`** (D-FPEVAL): no fused multiply-add in Canon's own code for linux/arm64, darwin/arm64 and amd64 v3;
   - **the bench A/B.** Tree A is `git archive v0.3.0` into `/var/tmp/canon-040-ab/a`; tree B is `main`. `make
     bench-edit` (6G) as A, B, A, B, and the same for `make bench-lsp`. v0.4 changes a compiler hot path on purpose (§17's
     key index), so B is expected faster; a B/A regression over 10% on any measure, or `Edit` p95 over 450 ms, is a bug,
     found by re-running B with one suspect unit reverted in a scratch worktree;
   - **the scale bench** (`make bench-scale`, alone): its table and TSV go in the log and the reply, beside v0.3's (1×
     5.6 s and 1.98 GB, 3× 17.4 s and 5.65 GB, 5× 29.9 s and 9.85 GB), for Louis's parked Q3;
   - **`make bench-conform`** (§13.4): a report; any compile or run failure is a bug;
   - **§14's ratios**: the repeated TS helper bytes per directory (DECISIONS 434's trigger, 10%) re-measured on the day's
     Sovereign output, and §16.4's foreign-reader maxima.
3. **Cross-platform** (CI is down):
   - `GOOS=windows go vet ./...` and `GOOS=darwin go vet ./...`;
   - the C++ compile suites on every `cxx.Toolchain` row present (g++, clang++, clang++ with libc++), with
     `CANON_REQUIRE_CXX=1` as `make check` sets it, including §12's runs at `-O2 -march=x86-64-v3`;
   - the Go conformance at `GOAMD64=v3` (in `make check` when the CPU has it; logged either way);
   - `go test -race` over `api`, `internal/workspace`, `internal/edit`, `internal/build`, `internal/load`, `internal/lsp`,
     `internal/writelock`, `internal/value` and `internal/cli`, at GOMAXPROCS 2, 4 and the default.
4. **The candidate:**
   ```
   CGO_ENABLED=0 GOTOOLCHAIN=local go build -trimpath -ldflags "-s -w -X \
   github.com/fantasim/canonlang/internal/build.CompilerVersion=0.4.0" -o /var/tmp/canon-040-dry/canon ./cmd/canon
   ```
5. **Resource dry run.** Follow ADR-0021 §8 step 4, read-only on Resource and Source, with paths reading `canon-040`.
   The pinned binary is the canon the day's Resource pins (its pre-push `CANON_PIN_VERSION`; 0.2.0 or 0.3.0, logged).
   - **`RD_PATCH` is required** (DECISIONS 394), written by the orchestrator against the day's Resource:
     - `Config/project.canon:3`, `canon: "0.1"` → `canon: "0.2"` (§21);
     - `telemetry.monitoring.columns.column` (65,375 cells, refused by D-ONE-RULE, §6.6) replaced by the shape §6
       names (a map-valued `columnsByName(t)` or the existing `columnsOf(t)`), with every Canon reader of it in Resource
       updated; the patch is logged and goes into the reply as Resource's migration.

     If the day's Resource fails `check` on its pinned binary, stop: that is Sovereign's state, not v0.4's.
   - **The expected differences** against the pinned canon, by section:
     - §3: every `rt/rt.go` (`MulFloat`'s conversion, `DivFloat`'s zero guard); every `canon_runtime.h` (the guards, the
       Clang pragma, the `volatile` product, the canary, the formula helpers; a new stamp);
     - §6: `services.admin`'s `verdictOf` becomes a translated function (admin's Go about −780 KB, `services.admin.ts`
       about −292 KB, about 28 new vectors in each of its conformance files); the `column` table leaves `lakecols`
       (through the patch);
     - §8: Option R's bound constants and decoder comparisons in `engine/gfx.gen.h` (2 constants) and
       `items/mountvfx/mountvfx.gen.h`/`.gen.cpp` (4 constants, 4 comparisons);
     - §12: every C++ conformance file (`const char*` codes, string pairs, the canary call);
     - §14: every TS file gains the brand (+312 bytes);
     - §15: every `canon_runtime_json.h` copy (orders by node);
     - §21: the view models' `language` member (`"0.2"`, 113 files) and the build manifest;
     - §4, §5, §7, §9-§11, §16-§20: no output change (0 Sovereign sites; §17 proven byte-identical).
     - Expected new findings: none from `E9010`, recursion, `D-TSLIT`, `E9006` `ref`, `W4001` (CHECK-FOLDBAG), `E8009`
       `optionTwice` and `cName`, `E8005` (IR-DEFINEFAMILIES, HINT-DEFAULT), `E1118` (UNGEN-ANN), `E4004` `literal`, §26's `E8004` `definesOnly`,
       `E8005` `foreignDefinesOnly`, `E8009` `definesOption` and `definesEmpty` and `E1119` `filesParams`, `filesResult`,
       `filesRead` and `filesField`, and a runtime-header `W8030`/`E8029` (D-CPPDEFINESONLY's amendment of 356) (the
       scans found 0 of each); each one that appears is real Resource data, listed in the reply with its count, and the release goes
       on.
   - **§26's acceptance copy:** a second copy of the measurement tree with `RD_PATCH` plus §26's Sovereign edits (not part
     of `RD_PATCH`: both are Sovereign's choice): the two emits in `mode: defines` and their four old files deleted
     (§26.1); `items/item.canon`'s template and three methods (§26.2). Pass: both defines headers byte-identical to the
     first copy's, `build --check --max-warnings 0` with 0 errors and 0 warnings on the whole second copy, `canon lint items` naming 717 entry files
     off their path and nothing else new, and one `canon edit` dry run placing an item without a job under
     `entries/Common/`.
   - Every other diff is classified by rule, never by judgement: a script classifies every changed line of the Source and
     service outputs by section (v0.2's method: 0 lines unclassified); a finding whose code or variant this ADR
     introduces is real data the new rule catches (an upgrade note); anything else is a bug, fixed (failing test first)
     before the tag.
   - Wall time, user CPU and peak RSS of `check`, `build`, `build -check` and `test`, candidate against the pinned binary
     at the same load: `check` user CPU at most 40% of 0.3.0's (§17.1), `test` peak RSS at most 2.5 GB (§17.2).
6. **`make realdata-compile`** with the step-5 `RD_PATCH` must PASS (DECISIONS 394). No tag without it. Compare its table
   with v0.3's (total time; the peak RSS of the five heaviest C++ units; the sum of C++ unit times): a C++ unit whose peak
   RSS or time grows by more than 10% is explained by a section or is a bug (the runtime header grows by about 150 lines,
   §3, §10).
7. **Consumer compile, a one-off** (not a gate): for admin, monitoring, trello, website and wiki, `canon build
   -only-root <svc>` into a `git archive` copy of the service at its day's `HEAD`, then `go vet ./...` and `tsc --noEmit`
   with the service's own tsconfig. Expected: monitoring's three uses of `lakecols.Column` break (§6.6; an upgrade note
   with the replacement), nothing else (verdictOf's signature is unchanged; no consumer uses a package-level translated
   fn with a `Float32`, an `instanceof CanonEvalError`, or a removed name). Source is not compiled; the reply confirms by
   scan: no hand-written `canon::rt_v1`, no `-ffast-math` or `/fp:fast` in its C++ flags (the new `#error`s), no Float
   template in its generated C++ yet (the `to_chars` floor).
8. **The final acceptance entry** in the log, with every result above.
9. **Tag and dist**, on a clean `main`, as ADR-0026 §18 step 9 with `VERSION=v0.4.0`: copy `dist/` to
   `/var/tmp/canon-dist-0.3.0/` first; `make tag VERSION=v0.4.0` (annotated, local, never pushed); `make dist
   VERSION=v0.4.0`; `(cd dist && sha256sum -c checksums.txt)`; extract `linux_amd64`, check `canon version` reads `canon
   0.4.0 (<sha>)` and `language 0.2`, and that its sha256 equals a candidate rebuilt at the tag; step 5's results stand
   when `git diff --stat <dry-run commit> v0.4.0` touches only `meta/`, else redo step 5; a failure after the tag: `git
   tag -d v0.4.0`, then redo from the failing step.
10. **Never install or push** unless Louis asks in this run. The binary goes to `~/.local/bin` only on his word, keeping
    the previous one as `canon-<version>`.
11. **The reply**, committed after the tag: `meta/handoff/<date>-canon-reply-v040.md`, for the Sovereign sessions
    (Resource, Source, Scripts, website, admin, monitoring, wiki, trello, config-studio):
    - **What changed**, per item of §1's table, with its DECISIONS number; for the handoff of 2026-11-13, §26's table
      (asks 1 and 4 built, with their Sovereign edits; asks 2 and 3 answered with `canon.outputs`).
    - **Upgrade notes (breaking):**
      - a `Remove` of an entry of a `@files` table whose template cannot place it (a `none` field it reads, a method that
        fails) is refused with `ErrNotEditable` `order` (D-FILESMETHOD): its Undo used to be refused instead; a draft
        is no longer refused for its Undo (DECISIONS 474, as written);
      - a `@files` template segment whose type no path can hold (`Float`, `Duration`, a record, a list, a map) is
        `E1119` `filesField` at `canon check` (Resource has 0);
      - a `canon_runtime*.h` that no emit writes, in a directory an emit writes into, is now `W8030`/`E8029` (DECISIONS
        356 amended by D-CPPDEFINESONLY; Resource has 0);
      - `canon: "0.2"` in `project.canon` (one line; `canon guide changes` lists what changed meaning); config-studio's
        test project too (a handoff);
      - Resource's `telemetry.monitoring.columns.column` must be rewritten before the move (the patch of step 5), and
        monitoring's three Go uses follow;
      - `Float32` arithmetic is binary32 per operation (no Sovereign value changed; Option R moves six C++ bound constants
        and four decoder comparisons); a package-level translated fn with a `Float32` changes its Go and C++ signature (0
        sites);
      - recursion between translated functions is refused (`E9001` `recursion`), and a `for` past 1,000,000 iterations is
        `E9010` (0 sites);
      - regenerate every C++ output with one canon (the runtime stamp moves); generated C++ refuses `-ffast-math`,
        `-Ofast`, unsafe-math options, `/fp:fast` and x87 builds with `#error`; contraction flags no longer matter; a C++
        Float template needs floating `std::to_chars`;
      - new reserved names: the TS helper names (`canonAt`, `canonFround`, the text and bit helpers), the C++ runtime
        identifiers (E8011: `pending`, `nodeOrders_`, `MoveOrders`, `byNode`, the helper names), the C library's global
        names as C++ namespace segments (0 collisions);
      - `E9003` and `E9005` are retired; the new codes `E4109`, `E9010`, `E8304`, and every new variant (§1).
    - **New:** the widened translated subset (control flow, structured parameters and record results, key reads, `sqrt`,
      `pow` with an `Int` exponent, bits, `Float32`, float templates, `@ts(bigint)` fns), the lookup rule, the
      conformance runs and caps, the formula guide and its example, the faster `check`/`build`/`test`.
    - **Numbers:** the dry-run times and memory against 0.3.0, the bench A/B, the scale bench, the realdata-compile
      comparison, the `fuzz-formulas` and `fuzz-reader` runs, the 5 checksum lines and the `linux_amd64` sha256.
    - **Handoffs:** Source's `sov_tests` should link and run the C++ conformance files (now with the float-environment
      canary); admin, website, trello and wiki should run their `node:test` conformance files; Resource's rarity and Azure
      rate fields become `Float32` for a faithful port of the L-0148 formulas, after the L-0148 owner settles the
      authoritative legacy (the defence exponent 1.2 against 1.5; option 11).
    - **What stays owed** (§24).

    Then update `meta/handoff/README.md`, `meta/plan.md` (v0.4 ticked) and `meta/state.md`.
12. **Release notes, drafted before the publish:** `/var/tmp/canon-v040/notes-v0.4.0.md` from the reply, in v0.3.0's
    GitHub layout (downloads and `checksums.txt`, What changed, Upgrade notes, Verification; no service-internal paths:
    the repository is public), shown to Louis with the reply.
13. **Louis pushes and publishes:** `main` and the tag, then `gh release create v0.4.0 dist/*.tar.gz dist/*.zip
    dist/checksums.txt --title v0.4.0 --notes-file /var/tmp/canon-v040/notes-v0.4.0.md` (never `--notes-from-tag`);
    `gh release view v0.4.0 --json body` must show the notes. Scripts' canon-bump moves the pin, with Resource's
    `project.canon` edit and `column` rewrite in the same step.

## 24. Found while planning, owed (not in v0.4)

S1 writes these into `meta/plan.md`'s "After v0.4" and later sections, with one pointer line in `meta/state.md`. None is
built in v0.4.

- **A function's class shapes its Go and C++ API** (§6, gap 1): a lookup returns sized types, `time.Duration`, chrono and
  a ref's record, a translated fn returns `int64`, milliseconds and the key, and C++ loses `constexpr`, so a function
  whose domain grows past 8,192 cells changes its result types. A later ADR aligns translated package functions' result
  types with lookups'. Documented in CODEGEN §5.10 and the guide meanwhile.
- **Key reads across packages, and an entry's precomputed method inside a key read** (`items[k].sellPrice()`) (§6).
- **Lists of records as parameters** (§5, gap 2; forward paths: per-path lists built by the wrapper, or accessors).
- **A read name clashing with a local gives `E9001` with a misleading way out** (§5, gap 3; a later `name` variant).
- **A `Float32` `pow`, and a logical right shift** (§8, §9): out until a real formula needs one.
- **Bool and ref values in templates** (§10, gap 9): trivially portable, an optional widening.
- **Go's `*rt.EvalError` is one type per output directory** (§14's gaps): the guide documents it.
- **Foreign readers over the 1,000-line budget** (§16.4): out, with its re-entry trigger (CODEGEN §2.11, corrected to
  about 80 members in Go).
- **Exponential verification of invalid shared values** (§17.4: VERIFY-SHAREDFOUND, EVAL-STOREFOUND, EVAL-WHEREPERPATH;
  DECISIONS 509, 513): out; a value-size cap is Louis's call (DECISIONS 195, in the philosophy file).
- **The map copy's `O(n²)` memmove** (§17.1's residual): an escape analysis would remove it, but a wrong one is a wrong
  result: out.
- **The on-disk cache** (Louis's Q3): still parked; v0.4's scale bench refreshes its numbers.
- **The four type-chain walks** in check, wire, ir and views (§20, row 45) and **stacked-layer carried keys judged against
  the source** (§20, row 73): documented limits.
- **`TestResult.Manifest` lists only the test run's reads** (§20, row 22): with the on-disk cache's unit.
- **Header weight** (ADR-0026 §5): its trigger is still not met.
- **VIEWMODEL J13/J14 through a ref**: studio work (Resource uses the shape at `worldLevel.canon:30-32`).
- **Windows spellings and MSVC at scale**: until Windows CI returns; MSVC is unverified for the float guards, the
  `volatile` product, the canary and floating `to_chars` (CODEGEN §9).
- **Real arm64, ppc64le, s390x and loong64 execution**: the FMA claims rest on assembly scans (no qemu, no hardware).
- **A bundler check** of TS output (esbuild or Rollup in Canon's tests) needs a new dev dependency: Louis's call
  (CLAUDE.md), not taken (§20, row 39).
- **Parked speed items** (robustness before speed, Louis 2026-10-14; §20 rows 8, 30, 61, 81): an emit related to a glob
  base generates its outputs on every check; Lint, Graph and Refs run their own pass per call (S8); the merged Check
  result is not kept on the snapshot; `evalAnalysis` never calls `KeptSelection` (`api/evaluate.go:144`).
- **`exptable`'s +13% RSS** (§20 row 76): measured once in S4's A/B and logged; parked.
- **Dead `@cpp` configuration** (§26.1 gap 2): a legacy-struct or other `@cpp` argument (not `@cpp(name:)`, whose
  validity D-CPPDEFINESONLY keeps judged in a defines-only package) in a package with no code-writing cpp emit is unjudged; refusing it is one rule for both cases, out of v0.4.
- **E11's new path reads the entry before E11 rewrites its references** (§26.2 gap 8): `moveByTemplate` expands the
  template on the entry as it stands before the rename rewrites refs, so a method or a `{parent}` field reading a ref to
  the renamed entry gives a stale segment, and the file lands where the template no longer places it (W0006 reports it).
- **A key rename under active layers places by the layered value** (§26.2 gap 7), as field segments already do; the file
  keeps its name, which DECISIONS 256 allows.
- **Two documented limits of `canon test`'s two runs** (§20 rows 21, 24; D-TESTRELEASE keeps the runs apart): past 1,000
  findings the merged cut keeps approximate findings, and the test-only `load.defines` skips are not counted in
  `W7101`.

## 25. Consequences

- **Breaking for consumers** (each named in the reply):
  - every project edits `canon: "0.1"` to `"0.2"` (D-LANG02); compiler 0.4 reads only language 0.2;
  - `Float32` arithmetic, literals, joins and bounds change meaning (D-F32ARITH, D-F32BOUND): no Sovereign value changes,
    six C++ bound constants move;
  - Resource's 65,375-cell `column` function is refused (D-ONE-RULE) until rewritten; `verdictOf` becomes translated
    (same signatures, smaller output);
  - recursion between translated functions and `for` loops past 1,000,000 iterations are refused;
  - package-level translated functions with a `Float32` change their Go and C++ signatures;
  - C++: a new runtime stamp (regenerate together), `#error` on relaxed floating-point builds, `std::to_chars` for float
    templates; the conformance files change shape;
  - TS: +312 bytes per file for the brand; new reserved helper names;
  - edits: a layered session's edit is re-checked in the plain worlds too (more refusals, each a real `canon check`
    failure); a `**`-glob `load.dir` `Remove` without `@files` is refused up front;
  - catalogue: `E9003` and `E9005` retired; `E4109`, `E9010`, `E8304` new; many new variants; `E9001`, `E9002`, `E4004`,
    `E9004`, `E9008`, `E3311` and `E1001` gain named variants (their constructors are renamed).
- **§26's consequences** are in §26.4: `emit cpp { mode: defines }` and `@files` methods, opt-in; a runtime header no
  emit writes is now a stray in any directory the stray scan examines, whether or not the build writes into it (0 in
  Resource).
- **New surface:** the widened translated subset (D-CTLMATCH, D-CTLVAR, D-CTLFOR, D-STRUCTPARAM, D-OPTPARAM,
  D-LISTPARAM, D-RECRESULT, D-KEYREAD, D-POWINT, D-BITS, D-F32ARITH, D-FPTEXT, D-TSBIGFN), integer-parameter lookups, the
  six bit builtins and `Float32(x)` in the whole language, amend paths starting with a key (D-AMENDHEAD), the guide topics
  `formulas` and `changes`, `make fuzz-formulas`, `make fuzz-reader`, `make fma-scan`, `make bench-conform`.
- **Frozen contracts** (IMPLEMENTATION-PLAN §4's review rule, this ADR as the approval): §4.5 Emit IR (new PExpr and Stmt
  nodes, `Read.Param`/`Presence`, `KeyRead`, `Convert`, `TemplatePart.Spec`, `ExportFn.BigInt`, integer `Domains`, the
  new builtins); §4.7 `check.Info` (`ConvKind` `FloatWiden`/`FloatRound`, `Float32` in `Types`); §4.2 `types.Join`'s width
  row; §4.3 `value.(*Map).Replaced` (additive); §4.4 the regenerated registry; `api.Version().Languages`; §4.7's invariant
  text, its exemption widened to the value form (D-COLLOUT; no code). `api/canon.go`'s signatures, `eval.Host` and
  `syntax`'s frozen nodes are untouched.
- **Robustness gained:** generated Go and C++ are exact whatever the consumer's contraction flags, and say so at compile
  and run time; build-time `pow` and the evaluator give the same bits on every host; a TypeScript literal can no longer be
  silently rounded; translated code can no longer overflow a stack; three `Float32` defects gone; conformance runs in all
  three targets for every example and survives captured-vector scale; a differential fuzzer covers C++ and TypeScript; a
  layered edit can no longer leave `canon check` failing; JSON tables are repairable; amend paths reach every entry.
- **Speed gained, proven equivalent:** `canon check` about 72% less CPU on Resource, `canon build` about 60%, `canon test`
  about half the CPU and 2.3 GB instead of 3.4 GB; C++ text reads with key orders 1.35-1.58× faster; stage E linear on
  shared values.
- **Costs:** `make check` grows by about 2-3 minutes (the conformance runs in three targets, the C++ templates); the C++
  runtime header grows by about 150 lines; about 30 TS helper names reserved; a layered edit pays one analysis plus one
  per declared layer.
- **Residual risks, accepted:** MSVC unverified (no `cl.exe`); arm64 execution unverified (assembly scans only);
  floating `to_chars` absent below libstdc++ 11 and libc++ 14 (a `static_assert` names it); several readings rest on
  prototypes in scratch copies (the failing-test-first rule turns a wrong reading into a stopped unit, not a wrong
  release).
- **Unchanged on purpose:** no cache, no memo across worlds, no parallel stage, no partial re-check (robustness before
  speed); one self-contained runtime per output directory; the TS helper block per file (434's trigger not reached); no
  `while`, no recursion, no real-exponent `pow` and no exp/log/trig in translated code; widths from declared types
  (GEN-02).

## 26. Sovereign's generator asks, added before the run (DECISIONS D-CPPDEFINESONLY, D-FILESMETHOD; amends 273, 323, 356, 413, 429, 442, 466, 474)

Added 2026-11-15, before the run started. Source's handoff of 2026-11-13
([2026-11-13-sovereign-emit-asks.md](../handoff/2026-11-13-sovereign-emit-asks.md)) made four asks. On the orchestrator's
reading of them, Louis approved two for v0.4 ("Ok go ahead add it then"; "with the same rigor than the other features
listed in the adr"), on the orchestrator's condition for the second: its own ruled section, probe and review, and if undo
or rename could not be settled cleanly, it moves to v0.5 without delaying v0.4.

Two research passes (opus) built them as P1-P10 built theirs:
- P11, the defines-only emit (§26.1);
- P12, the `@files` method (§26.2).

Both ran on main `2e83cffe` (documentation commits after `cbcd0eee`), Resource `58bcd3baf` and Source `743c122af`, with
prototypes in scratch copies run on Sovereign's real project. P12's verdict is "clean", so ask 4 is in v0.4. §0's rules
apply to this section unchanged; its file:line references are from `2e83cffe`.

| Ask | Ruling |
|---|---|
| 1. A defines-only C++ emit | In v0.4: `emit cpp { mode: defines }` (§26.1, D-CPPDEFINESONLY). The workaround of printing the `#define`s from a `@text` fn is not taken: it hand-rolls a generator in data, and a package without a cpp emit drops out of the foreign-define guard (CODEGEN §7.9) [probe]. |
| 2. One decoder per shared map type, and a list of the `@text` outputs | Not Canon's. Each `@text` fn keeps its `Decode<Fn>File`, whose errors name the file (CODEGEN §5.13). The list already exists: each package's `canon.outputs` names every text file with its root-relative path (`@resource/Server/Npc/character.json`; CODEGEN §2.9). `text.gen.h` declares a public `TextEntry::Decode`, so Source can build `s_aTextTables` from `canon.outputs` and walk the map with one function of its own, which must keep the map's checks (duplicate keys). Load order is Source's to choose: `canon.outputs` lists files in byte order. |
| 3. Each `@text` output path as a constant in Canon | Refused. A value that reads the build's output paths makes data depend on emit configuration, while the build relies on knowing its outputs independently of the values (the stray scan, `canon.outputs`, the lock). The paths are on disk in `canon.outputs`, so Source's layout tool joins them, and a relocation with no `@text` source stays a literal. |
| 4. An `@files` segment computed by a function | In v0.4, as a method of the entry: `{m}` (§26.2, D-FILESMETHOD). |

**The orchestrator's rulings on the passes' open points** (DECISIONS grepped for each, per §0):
- **§26.1 point 8's sub-ruling is accepted.** It drops 356's runtime-directory clause.
  - It is the stricter reading (DECISIONS 25).
  - `defines` is the first cpp mode that writes no runtime header into a directory it writes into. Without the sub-ruling, a package alone in its directory that switches to it keeps a stale `canon_runtime*.h` with no finding.
  - With the sub-ruling, Resource gives 0 new findings [probe].
  - It reverses the pin `W8030_1.txtar` explicitly: D-CPPDEFINESONLY amends 356's "Settled while building" sentence.
- **§26.1 points 3 and 9 are accepted.** A defines-only package may hold anything, its `@cpp(name:)` validity stays `E8011` `override` (point 9), and its other `@cpp` arguments are left unjudged, as in a package with no cpp emit. Refusing dead `@cpp` configuration would be a wider rule that covers packages with no cpp emit too; it is out of v0.4 (§24).
- **§26.2's decision against variable depth is accepted.** One segment per method, and N2's `/` refusal stays, because Canon does not bend to a consumer's legacy shape. Sovereign's 717 off-path files are a one-time `git mv` of its own: moving a file never changes an entry (SPEC §4.3).
- **§26.2's gaps 7 and 8 are owed (§24).** A key rename under active layers places by the layered value, as field
  segments already do; and E11 expands the new path before it rewrites references.
- **The review's ruling on a dead Undo, taken strict.** A `Remove` whose Undo the template could not place is refused
  up front (§26.2, as D-JSONREPAIR2's `load.dir` Remove). This also fixes today's field-template case (a `none` field),
  a refused promised edit by §0's bar [probe on main].
- **Two more existing bugs found by P12, fixed in §26.2 under §0's bar.**
  - A Draft is refused for its Undo today, which breaches DECISIONS 474 [probe on main]. No Undo refusal made inside
    `Apply` meets a Draft any more: it builds no Undo (`Request.Draft`), 466's replay included.
  - A `@files` segment naming a field of a type N2 cannot write (`Float`, `Duration`, a record…) passes `canon check`,
    and every placement then fails. Such a segment is now `E1119` `filesField`, one rule with the methods' result types
    (0 in Resource and the examples) [probe].
- **Numbers.** D-CPPDEFINESONLY is 569 and D-FILESMETHOD is 570; they are rows 21 and 22 of §1's table. S1 appends them after 568.

### 26.1 A C++ emit that writes only its defines header (CHECK-DEFINESMODE, IR-CPPDEFINESONLY, CPP-DEFINESMODE, CNF-DEFINESMODE, BUILD-DEFINESMODE, EX-DEFINESONLY; D-CPPDEFINESONLY)

Source: [meta/handoff/2026-11-13-sovereign-emit-asks.md](../handoff/2026-11-13-sovereign-emit-asks.md) §1. Louis approved it for v0.4 (§26). Research pass P11, scratch under `/var/tmp/canon-040-plan/P11/`: main `2e83cffe`, Resource `58bcd3baf`, Source `743c122af`. The review's probe projects are in `/var/tmp/canon-040-plan/R26a/`, copied to `P11/r26/`.

#### Facts
**Mode words and where they are read**
- [reading] check has one mode list, `codeModes`, shared by go, cpp and ts (`internal/check/constants.go:336`; `emitSpecs` :339-346).
  - `emitModeWord` (`check/emitopen.go:63-74`) and `holdsValues` (`check/exposure.go:52-61`) read that list.
  - `holdsValues` feeds E2111's selection of lets.
- [reading] `ir.Mode` runs `ModeNone`…`ModeTypes` (`internal/ir/constants.go:17-23`).
  - Four arrays are sized `[ModeTypes + 1]`: `rules_emit.go:14` (`modeRules`), `rules_gen.go:17` (`genRules`), `rules_gen_foreign.go:15` (`foreignReadJudges`), `tables.go:120` (`unbuiltAlt`).
  - `modeWords` (`tables.go:94-97`) is read by `modeOption` (`emits.go:152-158`) for every code target. So once `defines` is a word there, it is a valid ir mode for go and ts too, unless `readOptions` (`emits.go:120-149`) narrows it.
  - `cppModes = {Baked, Data, Types}` (`constants_tables.go:40`) is DECISIONS 429's intersection set, used by `cppPlansOfEveryMode` (`cppplan_everymode.go:5-11`). CODEGEN §3.5 (`:924`) states that set.
- [reading] `gen/cpp` `files()` (`internal/gen/cpp/gen.go:170-188`) always writes `canon_runtime.h`, `.gen.h` and `.gen.cpp`, then the conformance file, then the defines file.
  - `definesFile` (`defines.go:20-30`) reads only `ir.CppDefineLines(g.p)` and `g.p.Dir`, so its bytes do not depend on the mode. It reports a value it cannot write through `g.malformed`, which sets `g.err`.
  - `modeText` (`gen.go:302-307`) is bounds-checked: given `ModeDefines` without a `modeNames` entry it would print `5`, not panic.
  - The ir test dump (`internal/ir/dump_test.go:172`) has a 5-element `modeNames` that `:50` indexes unchecked, so it would panic on a defines emit.
- [reading] `writesDefines` (`internal/ir/cppforeign.go:56-72`) counts a package whose first cpp emit is planned, or refused (ModeNone, DECISIONS 429). `projectDefines` (:22-41) builds the project-wide macro set from syntax.
- [reading] `checkCppDefines` (`rules_cppdefines.go:21-34`) and `checkOverrideNames` run only inside `validate`'s `hasCodeEmit` block (`rules_emit.go:27-53`).
- [reading] E8004 `noEmit` is `checkImports` (`rules_emit.go:101-110`), fed by `firstUse`/`reach` (`finish.go:59-90`, `tsplan_imports.go:115-135`, `rules_emit.go:277-283`).
- [reading] `ownerWrites` (`rules_gen_foreign.go:87-99`) builds the owner's plan for any owner emit whose mode is not refused. `checkForeignBuilt` (:71) and `nohook.go:16` read it.
- [reading] `checkDataFns` (`rules_emit.go:160-174`) names "baked" as the way out as soon as the package has any go or cpp emit.
- [reading] DECISIONS 323 (`CODEGEN.md:171`, "whatever that package's mode"; §5.14 `:1920`, "Every `go` and `cpp` emit, in every mode") and DECISIONS 413 (`:139`, "every emit but `types` also declares the id type") state what every emit writes.

**Probes on Resource**
- [probe] With main `canon`, Resource built in 41 s, 2.30 GB peak: 153 packages, 0 findings. All six quest and badge files are byte-identical to Source's committed copies:

| File | Lines |
|---|---|
| `quest.gen.h` | 2,639 |
| `quest.gen.cpp` | 1,508 |
| `quest.defines.gen.h` | 408 |
| `badge.gen.h` | 56 |
| `badge.gen.cpp` | 62 |
| `badge.defines.gen.h` | 4 |

- [probe] Prototype, project unchanged: 0 written, outputs identical.
- [probe] Prototype, both emits switched (`mode: baked` → `mode: defines`, `namespace` line deleted):
  - 0 errors and 4 W8030, one per old file. They are reported at `items/vocab/emit.canon:5:8` and `progression/activitypoints/emit.canon:6:8`, another emit that writes into the directory; this is today's stray placement.
  - Both defines headers byte-identical (`cmp`) and not rewritten.
  - The only Resource files that differ are the two `emit.canon`; `canon.lock` md5 is unchanged.
  - No runtime-header W8030: other emits write `canon_runtime*.h` into both directories.
  - After `rm` of the four files, `build --check --max-warnings 0`: 0/0. Re-run with the revised prototype (every gate below): 0/0, 61.1 s.
- [probe] Readers:
  - No Source file includes `quest.gen.h` or `badge.gen.h` (regex `[/"<\\]quest\.gen\.(h|cpp)`; the handoff's plain `grep -F` also matches `adventurequest.gen.h`). Only each package's own `.gen.cpp` includes its header.
  - No CMake glob picks up `Generated/*.cpp`.
  - Resource importers: `header/ids/ids.canon` imports only the fns `defineQuestHeader` and `defineBadgeHeader` (result `header.Header`). `progression/quests/questsTests.canon` imports `BadgeRequirement` in a test file. Neither is a C++ type use. The prototype's `definesOnly` finds 0.
- [probe] Without the reader rule, a baked package holding a field of a defines-only package's enum writes `#include "../d/d.gen.h"` (`r.gen.h:7`), and `g++ -fsyntax-only` reports "fatal error: ../d/d.gen.h: No such file or directory".

**Probes on small projects (`syn1`-`syn7`, `r26/*`)**
- [probe] Calling another package's export fn, or reading its constant, from a translated body is E9001 today (`syn5`, `syn6`). So a type or collection use is the only way generated C++ reaches another package's header.
- [probe] Skipping the per-emit rules and `hasCodeEmit` is not enough (`syn3`). Under `mode: defines`:
  - an `@reload` value still gets E8202 (`checkReload`, `rules_values.go:61-74`);
  - a recursive export fn still gets E9009 ×5 (`conform.Fill`, `conform.go:53` `hasTarget(p, isCode)`);
  - only the legacy struct's E8019 disappears.
  - With the gate list in Code below, all of these give 0 findings (`syn4` package `a`).
- [probe] `r26/fr` and `fr2`: a baked or data emit holding a value of a defines-only package's record, whose ref that package's own table resolves.
  - Before the `ownerWrites` gate: E8004 `definesOnly` plus E8019 `ForeignResolvedRef`.
  - After the gate: `definesOnly` alone.
  - `fr3` (no cpp emit at all) gives `noEmit` (control).
- [probe] `r26/gomode`: `emit ts { mode: defines }` on a package with a decreasing ordered enum.
  - With `defines` in `modeWords` and no narrowing, E8010 was hidden.
  - With `readOptions` reading it as `ModeNone`, the findings equal `gomode2`'s (`mode: zzmode`): E8010 and E8009 `mode`.
- [probe] The current per-target `@cpp` judging (`syn2`):
  - In a package with only `emit view`, `@cpp(name: "x y", struct:…)` and `@cpp(defines: "1BAD")` give no finding on main.
  - In a package with only `emit go`, `@cpp(name: "x y")` gives no finding.
  - E8011 `override` fires only when a cpp emit exists.
  - With the revised gate, a defines-only package keeps E8011 `override` (`r26/stdns/y`).
- [probe] `emit go { mode: defines }` and `emit ts { mode: defines }` give the existing `E8009` `mode`: "invalid mode defines for emit go: expected one of baked, embedded, data, types".
- [probe] `r26/stdns`:
  - `namespace: "std", values: []` on a defines emit gives one `definesOption` each, and nothing on either value.
  - A defines emit of package `x.std` with no `namespace` is clean.
- [probe] `r26/loc` (only a `local` enum carries `@cpp(defines:)`): E1118 (stage E) and `definesEmpty` in the full run.
- [probe] With `writesDefines` counting defines mode, an unrelated baked package's enumerator `K_ONE` gets E8005 `foreignDefine`. The message ends "…or use a type of that package here", which with this design is `E8004`: a dead end. The prototype's `foreignDefinesOnly` replaces it.
- [probe] Strays (`syn7`): a package alone in its directory, switched data → defines, keeps `canon_runtime.h` and `canon_runtime_json.h` with no W8030; only `.gen.h` and `.gen.cpp` are flagged.
  - Cause: `flagged` (`internal/build/strays.go:137-144`) judges a runtime marker only when no file of the build lands in the directory (CODEGEN.md:284; DECISIONS 356).
  - With runtime files judged like any other: both are flagged, and Resource gives 0 new W8030/E8029 in build and `--check`.
  - This reverses the pin `internal/build/testdata/findings/W8030_1.txtar` ("a runtime file in a directory outputs land in are not reported").

**Test runs on the prototype**
- [probe] The only failures:
  - `internal/check` `E8009_15.txtar`: the cpp mode list in the message;
  - `internal/ir` `TestRefusedModeNames/cpp_{derived_pair,foreign_define,override_clash,shared_namespace}.txtar`: the same message line;
  - `internal/build` `W8030_1.txtar`: the runtime pin.
- [probe] `internal/conform` and `internal/gen/cpp` pass (444 s).
- The 429 findings in the refusedmode goldens stay (`cppModes` untouched).
- These runs predate the review fixes (1, 2, 7, 12, 23, 25), which were probed with `canon` only.

**Other readings**
- [reading] `canon.outputs` lists text files only (§2.9). `canon.lock` does not depend on emits (LOCK §1). The view model has no emit mode.
- [reading] Lint W0008 reads `ir.CppDeclaredNames` (`cppdeclared.go:30`, `plannedMode` filter), so a defines-only package declares nothing there.
- [reading] `internal/build/crossroots.go:14-29` (E8022) walks a cpp copy's imports with no mode check. For a defines emit it would compare against imports it never includes.

#### Problem
Sovereign keeps `emit cpp { mode: baked }` on `progression.vocab.quest` and `items.vocab.badge` only because that emit also writes `<last>.defines.gen.h`. The 4,265 lines of `.gen.h` and `.gen.cpp` are never compiled.

Neither of the two ways available today works:
- **Drop the emit.** The defines header disappears, and so does the package's place in the guard: `writesDefines` reads cpp emits.
- **Print `#define`s from a `@text` fn.** That hand-rolls a generator in data, the macros sit outside the guard, and the define checks no longer run.

Adding a mode raises four questions:
- options that write nothing;
- every rule that assumes a cpp emit writes code (a missed gate is a false finding or a hidden one);
- importers that would include a header nobody writes;
- the foreign-define message whose way out ("use a type") becomes impossible.

#### Decision
1. **`mode: defines`**, a mode of the `cpp` target only.
   - Each copy writes exactly `<out>/<last>.defines.gen.h`, the bytes every other mode writes for that package (`definesFile` is mode-independent; probe).
   - It writes no `.gen.h`, `.gen.cpp`, `_conformance.gen.cpp`, `canon_runtime.h` or `canon_runtime_json.h`.
   - Go and TS keep their four modes: `defines` there is the existing `E8009` `mode`, no new code. Stage E reads that emit's mode as refused (`ModeNone`, DECISIONS 213, 429), exactly as any other invalid word.
2. **Options.**
   - `out` takes everything it takes in other modes: string, root name, `out_templates` template, list of copies, and every `out` rule (`outChars`, `outRoot`, `E8152`, `E8001`, locks, absent and consumer roots, `E8026`, `E8027`).
   - `namespace` and `values` write nothing in this mode, so each is `E8009` `definesOption` at the option word, once per word at its first occurrence. A repeat is D-EMITOPTTWICE's `optionTwice`.
   - `definesOption` stands alone for its option: in defines mode the value of `namespace` or `values` is not judged (no `namespace`, `reservedNamespace`, `cName`, `values`, `valuesTwice`, `valuesEmpty` or `kind`). `optionTwice` still judges a repeat.
   - `open` keeps its existing `openMode` ("needs mode types, not defines").
   - The default namespace (package path with `::`) is not checked: nothing writes it, and the way out of a finding on it (write `namespace:`) would itself be refused.
3. **What the package may hold.** Anything: values, export fns, records, legacy-struct annotations, checks.
   - Rejected: refusing them, as E8013/E8014 do for data/types. Those refuse what the mode is supposed to write and cannot; `defines` declares that it writes no API. Quest holds a public `@menu` table `questConstants` the studio shows, and refusing it would break the use case. Readers are refused where they use the package (point 5).
   - The defines emit checks §7.9's define rules: E8011 `derived`/`reserved`/`macro` on define names, E8012 `cppDefine`, E8005 `define`. An invalid `@cpp(name:)` stays `E8011` `override` (point 9).
   - Every other rule about generated C++ treats the package as having no cpp code emit:
     - plan names (E8005, E8011 `derived`/`reserved`/`macro` on plan names, W8006);
     - generator refusals (E8019, E8012 `type`, E8010, E8013, E8014, E8017);
     - E8202;
     - translation (E9xxx) and conformance vectors (E9008, E9009);
     - E8004/E8025/E8022 for its own imports;
     - selected values, reach imports, `@text` decoders;
     - the owner plan another package reads (`ownerWrites`);
     - and the way-out mode of `checkDataFns`.
   - This is a reading of DECISIONS 323 (every emit writes make hooks; a package holds other packages' records whatever their mode) and 413 (every emit but `types` declares table ids), each amended here: `defines` is excepted from both.
4. **Nothing to write is refused.** A defines emit in a package where no public (non-`local`) enum or `const` has `@cpp(defines:)` is `E8009` `definesEmpty` at the target word.
   - Judged by presence in check, like DECISIONS 389's "presence decides" and like `textEmpty`'s precedent.
   - A `local` one is also E1118 (DECISIONS 443), found in stage E; both findings stand.
5. **Readers.** A code-writing cpp emit that uses a type or collection of a package whose cpp emit is in `defines` mode is `E8004` `definesOnly`, at the emit.
   - "Uses" is `importUse`: direct use or reached through other packages' types, DECISIONS 279(b) and 323.
   - That finding stands alone for that import: no `noCopy`, `consumerCopy`, E8025, E8022 or E8019 `ForeignResolvedRef` on top (`ownerWrites` gives no plan for a defines owner, as for a refused one).
   - A `@text` result reaching such a package gets no decoder and is not refused, as DECISIONS 340 and 363 already handle a package without a usable emit (`usableEmit` returns false).
   - Go and TS importers are unaffected: they need the package's go or ts emit, as today.
   - The rule in one line: a package another C++-writing emit reads needs a baked, data or types cpp emit.
6. **Foreign defines.** A defines emit writes defines, so `projectDefines` counts the package (this follows 403). Amended §7.9 sentence: "A package writes defines when its first `emit cpp` is `baked`, `data`, `types` or `defines`."
   - No package can read a defines-only package, so the finding's "use a type of that package" (DECISIONS 442) would point at E8004.
   - So when the defining package's first cpp emit is in `defines` mode, every way of meeting the name (id, derived, define, fixed) is the one variant `E8005` `foreignDefinesOnly`, once per (name, origin): ways that differ only in their hint would give the same message twice. Its two ways out always work: another `@cpp(defines:)` prefix for that define, or a code-writing cpp emit on that package plus a use of one of its types.
   - Rejected: four mirrored variants (four codes for a rare case), and keeping the four variants with a false clause (contradicts 442).
7. **DECISIONS 429.** A refused cpp mode is still judged over the plans of `baked`, `data` and `types`. `defines` has no plan and does not join the intersection.
   - The literal reading ("every valid mode") would empty the intersection and drop findings that hold in every mode that writes code. That reading refuses less and changes today's refusedmode goldens.
8. **Strays.** Canon never deletes the old `.gen.h` and `.gen.cpp` (DECISIONS 356): they are W8030 in a build and E8029 under `--check` until the project deletes them. `canon.outputs` and `canon.lock` are unchanged.
   - **Sub-ruling (accepted, §26):** 356's runtime clause ("a runtime file: when no emit of the build writes into its directory") is dropped. A runtime file is stray when no emit of the build writes it, in any directory the scan examines, whether or not the build writes into that directory. The unselected-emitter analysis (`unclaimed`, `strays_foreign.go`) still covers files another package's emit writes.
   - Reason: `defines` is the first cpp mode that writes no runtime header into a directory it writes into, so a package alone in its directory switched to it keeps stale `canon_runtime*.h` silently (probe). The same already happens for data → baked and `canon_runtime_json.h`.
   - Resource: 0 new findings (probe).
9. **Annotations.**
   - An invalid `@cpp(name:)` identifier stays `E8011` `override` in a package whose cpp emit is in defines mode (the stricter option, probe `r26/stdns/y`): the package has a cpp emit, and a later code-writing mode would refuse it anyway.
   - Plan collisions are not judged: `defines` has no plan.
   - `struct:`/`header:`/`access:`, `field:`, `type:`, `unit:` and `value:` are left unjudged, as in a package with no cpp emit.
   - E1118 stays positional and independent of emits (D-UNGENANN).
   - A package with a defines emit and a ts emit still has its `@ts` overrides judged.
10. **Language version:** none. `mode: defines` was E8009 before, and §21 lists "a wider subset" as no reason to bump.
11. **Alternatives decided out:**
    - `@text` fn printing the defines: see Problem.
    - A new target `emit defines`: one meaning across two targets, a second emit on the same path (E8152 against a cpp emit), and duplicated options.
    - An option `defines_only: true` beside `mode`: meaningless with every mode but one.
    - Writing `canon_runtime.h` "for safety": the defines header includes nothing.
    - Skipping only the empty `.gen.cpp`: does not remove `.gen.h`.

#### Code (about +140/−30 production lines, the prototype's size; tests extra)
- **`internal/check` (CHECK-DEFINESMODE):**
  - `constants.go`: `ModeDefines = "defines"` and a cpp-only list `cppEmitModes = codeModes + defines` for `emitSpecs[TargetCpp].modes`.
    - `codeModes` stays four words: go and ts, and `holdsValues` (`exposure.go:60`), must not see `defines`.
  - New `emitdefines.go`:
    - `definesMode(e, target)` over `emitModeWord`;
    - `emitDefinesOptions`: `namespace` and `values`, once per word;
    - `emitDefinesEmpty`: walk the package's `EnumDecl` and `ConstDecl` own `Annotations` (the enum header position included), skip `Mods.Local`, look for `named(annotation(anns, syntax.AnnCpp), syntax.ArgDefines)`.
  - `emit.go`:
    - call `emitDefinesOptions` in `checkEmit` and `emitDefinesEmpty` in `checkEmits`;
    - in `checkEmit`'s option loop, skip the value checks of `namespace` and `values` under `definesMode`. The name check and `optionTwice` still run.
    - add `&& !definesMode(e, target)` to the `defaultCppNamespace` case.
  - About +60 lines.
- **`internal/ir` (IR-CPPDEFINESONLY):**
  - **First, at the unit's base** (both ir queues drained): grep `isCode(`, `hasTarget(`, `TargetCpp`, `.Mode ==`, `.Mode !=`, `[ModeTypes + 1]`, `ownerEmit`, `ownerWrites` and `modeRefused`. Gate every site v0.4 added with the same rule as the list below. List each site, gated or left as is with the reason, in the report, and add a gate-matrix row per new rule.
  - `constants.go`: append `ModeDefines` after `ModeTypes`; keep the order so existing values do not move.
  - `tables.go`: `modeWords[ModeDefines] = check.ModeDefines`.
  - `emits.go` `readOptions` (:131): after `modeOption`, read `ModeDefines` on a non-cpp emit as `ModeNone`. Check refused it (`E8009` `mode`), so DECISIONS 213 and 429 apply as for any invalid word.
  - Resize every `[ModeTypes + 1]` array to a new `modeCount`: `rules_emit.go:14`, `rules_gen.go:17`, `rules_gen_foreign.go:15`, `tables.go:120`. The new row stays empty.
  - **Do not touch `cppModes`** (429).
  - `rules_emit.go`:
    - add `writesCode(e) = isCode(e.Target) && e.Mode != ModeDefines`;
    - `hasCodeEmit` uses `writesCode`;
    - move `checkCppDefines` out of the `hasCodeEmit` block (it has its own gate);
    - run `checkOverrideNames` when `hasCodeEmit(u) || emitFor(u, TargetCpp) != nil` (point 9);
    - skip `emitRules` for a defines emit; `checkCopies` and `checkAboveProject` still run on its `out`;
    - `selectedValues` returns nil for defines, as for types;
    - `checkImports` adds `case definesOnly(imp.Emits, target): E8004.AtDefinesOnly`;
    - `checkDataFns`'s way-out mode counts only `writesCode` go and cpp emits;
    - new helper `definesOnly(emits, t)`.
  - `rules_gen_foreign.go` `ownerWrites` (:93): no plan when the owner emit's mode is `ModeDefines`, as for a refused mode.
  - `rules_cppdefines.go:24`: the gate admits `ModeDefines`.
  - `copies.go`:
    - `checkCopies` skips a non-writing emit and any import that is `definesOnly`;
    - `checkAboveProject` skips a defines emit and `definesOnly` imports.
  - `rules_values.go` `checkReload`: skip a defines emit.
  - `rules_gen_methodcycle.go` `carriesResults`: `writesCode(e) && e.Mode != ModeTypes`.
  - `tsplan_imports.go` `reachImports`: `code[t] = code[t] || writesCode(es.e)`.
  - `rules_names.go` `checkCppNames`: return early for a defines emit, before `cppPlanned`, so it never enters `checkCppNamesRefused`. `checkOverrideNames` keeps `hasTarget(u, TargetCpp)`.
  - `text_decoded.go` `usableEmit`: `e.Mode != ModeDefines`.
  - `cppforeign.go`:
    - `writesDefines` admits `ModeDefines`;
    - new `definesOnlyFiles(files)` (first cpp emit in file order, `declaredMode == ModeDefines`) fills a new `stage.projDefinesOnly map[string]bool`;
    - keep `defineSource` two-field: tests use positional literals.
  - `rules_cppforeign.go` `foreignDefinesOf`: `if s.projDefinesOnly[src.Pkg]`, report `E8005.AtForeignDefinesOnly(span, d.name, d.hint(), src.Origin)` once per (`d.name`, `d.hint()`), deduplicated with a set before reporting, ahead of `foreignFinding`.
  - `stage.go`: the field.
  - Test edits: `dump_test.go:172`'s `modeNames` gains `"defines"`.
  - About +80/−18 lines.
- **`internal/gen/cpp` (CPP-DEFINESMODE):**
  - `gen.go` `generate()`, before the namespace check and before `plan()`, when `e.Mode == ir.ModeDefines`:
    - compute `definesFile`;
    - return `g.err` if `defineValue` called `g.malformed`;
    - return `ErrMalformed` when the file is nil (check's `definesEmpty` refuses that first);
    - else return `[{last + definesSuffix, file}]`.
  - `errors.go`: add `ir.ModeDefines: "defines"` to `modeNames`.
  - About +15 lines.
- **`internal/conform` (CNF-DEFINESMODE):**
  - `conform.go` `Fill`: replace `hasTarget(p, isCode)` with an emit-aware `writesCodeAny(p)` that skips `ir.ModeDefines`.
  - First, grep `isCode(`, `hasTarget(` and `.Mode` at the unit's base, gate every v0.4-added site, and list each in the report.
  - About +10 lines.
- **`internal/build` (BUILD-DEFINESMODE):**
  - `crossroots.go:15`: return for `e.Mode == ir.ModeDefines`.
  - `strays.go` `flagged`: runtime markers judged like any others (point 8).
  - About +3/−2 lines plus tests.
- **`examples` (EX-DEFINESONLY):** new `examples/features/definesonly/`.
- `internal/diag/codes.go`: regenerated from ERRORS.md by S2. **GUIDE** (§22.4): `internal/cli/guide/emit.md` takes Spec text 16.

#### Spec text (S1 applies it; line numbers at `2e83cffe`)
1. **CODEGEN §2.1 table, cpp row** (`spec/CODEGEN.md:81`) becomes:
> | `cpp` | directory | `baked`, `embedded`, `data`, `types`, `defines` | `baked` | `namespace` (default: package path with `.` → `::`; refused in `defines` mode); `open` (`types` mode, [§5.2](#52-enums)) |
2. **CODEGEN §2.1, first bullet** (`:87-93`), after "…an empty `values` list (`E8009` `valuesEmpty`).", insert:
> A `defines` emit ([§2.2](#22-what-each-mode-contains)) takes `out` and `mode` alone: `namespace` or `values` in one is `E8009` `definesOption`, at the option, once per option word, and stands alone for it: the option's value is not judged (no `namespace`, `reservedNamespace`, `cName`, `values`, `valuesTwice`, `valuesEmpty` or `kind`), though `optionTwice` still judges a repeat; its default namespace, which nothing writes, is not judged; a `defines` emit of a package where no public enum or constant has `@cpp(defines:)` writes nothing and is `E8009` `definesEmpty`, at the target word (DECISIONS D-CPPDEFINESONLY).
3. **CODEGEN §2.1, `values` bullet** (`:137-138`): "Every emit always contains **every public type, enum, constant and export fn** of the package, used or not (EMT-07)." becomes:
> Every emit but a `defines` one always contains **every public type, enum, constant and export fn** of the package, used or not (EMT-07).
4. **CODEGEN §2.1, same bullet** (`:139`): "every emit but `types` also declares the id type" becomes "every emit but `types` and `defines` also declares the id type".
5. **CODEGEN §2.2** (`:171`): "whatever that package's mode:" becomes "whatever that package's mode, `defines` excepted (§2.8):".
6. **CODEGEN §5.14** (`:1920`): "Every `go` and `cpp` emit, in every mode," becomes "Every `go` and `cpp` emit, in every mode but cpp `defines`,".
7. **CODEGEN §2.2**, after the paragraph that ends "…(a const reads no `let`, SPEC §4.1; DECISIONS 349)." (`:162-164`), insert:
> **`defines` mode** (C++ only; DECISIONS D-CPPDEFINESONLY) writes the package's `<last>.defines.gen.h` (§7.9), the same bytes every other mode writes, and nothing else: no type, value, table id, decoder, make hook, function, runtime header or conformance file, whatever the package holds. Its emit is judged by §7.9's define rules, the `out` rules and `@cpp(name:)`'s validity (`E8011` `override`, §3.5) only; for every other rule of this document and of CONFORMANCE.md (plan names, generator refusals, `E8202`, translation and conformance vectors), the package has no cpp emit. No package can read it: a cpp emit that uses one of its types is `E8004` `definesOnly` (§2.8). Use it for a package whose only C++ consumer is legacy code including its defines.
8. **CODEGEN §2.3 table, C++ row** (`:183`): prefix the cell with "In `defines` mode, only `<out>/<last>.defines.gen.h`; otherwise " and keep the rest as written.
9. **CODEGEN §2.4, stray paragraph** (`:284`): "when its marker names a selected package or no package of the project (a runtime file: when no emit of the build writes into its directory)." becomes:
> when its marker names a selected package or no package of the project; a runtime file is judged like any other marked file, whether or not the build writes into its directory (DECISIONS D-CPPDEFINESONLY).
10. **CODEGEN §2.8, first paragraph** (`:440-441`): after "The imported package must have an emit for the same target, else `E8004`.", insert:
> For C++ that emit must write code: a cpp emit in `defines` mode writes no type, so a cpp emit that uses a type of its package, directly or through other packages' types, is `E8004` `definesOnly`, which stands alone for that import (no `noCopy`, `consumerCopy`, `E8022`, `E8025` or `E8019` on it); a `@text` result reaching it has no decoder (DECISIONS 340, D-CPPDEFINESONLY). A `defines` emit itself names no other package.
11. **CODEGEN §3.5** (`:924`): "(Go: `baked`, `data`, `types`; TypeScript: those and `embedded`; C++: `baked`, `data`, `types`)" becomes "(Go: `baked`, `data`, `types`; TypeScript: those and `embedded`; C++: `baked`, `data`, `types`; `defines` has no plan)".
12. **CODEGEN §7.9** (`:2910`), three edits, outside HINT-DEFAULT's and S-10's replaced span:
    - "…or, always, a use of a type of the defining package." becomes "…or, when the defining package's first `emit cpp` writes code, always a use of one of its types."
    - "A package writes defines when its first `emit cpp` is `baked`, `data` or `types`." becomes:
      > A package writes defines when its first `emit cpp` is `baked`, `data`, `types` or `defines`. When that emit is in `defines` mode, no package reads the defining package (§2.8), so a name met in any of the ways above is `E8005` `foreignDefinesOnly`, once per name and declaration, whose ways out always work: another `@cpp(defines:)` prefix for that define, or a `baked`, `data` or `types` cpp emit for the defining package and a use of one of its types here (DECISIONS D-CPPDEFINESONLY). Under a mode `check` refused, the names judged are those the `baked`, `data` and `types` plans share (DECISIONS 429); `defines` has no plan.
    - §7.9's first line (`:2882`): append " in every mode, alone in `defines` mode (§2.2)" before the colon.
13. **CODEGEN §12**:
    - E8004 row: append ", or whose package's cpp emit writes only defines (§2.8)";
    - E8005 row: unchanged;
    - E8009 row: append "; `namespace` or `values` in a `defines` emit, or a `defines` emit with nothing to write (§2.1)".
14. **SPEC.md**:
    - §14.1 `mode` row (`SPEC.md:1487`): "`baked` (default), `embedded`, `data` or `types` (§14.2); cpp also `defines`".
    - §14.1 `namespace` row (`:1489`): "C++ namespace (default: the package path with `.` replaced by `::`; not in `defines` mode, §14.2)".
    - The bullet at `:1492` becomes "A code target (`go`, `cpp`, `ts`) always emits **every** public type, constant and `export fn` of the package, used or not, except a cpp emit in `defines` mode; …".
    - §14.2 table, new last row:
      > | `defines` (cpp only) | the package's `<last>.defines.gen.h` alone: no type, no value, no runtime header; no package may read its types | — | a vocabulary legacy C++ reads only through its `#define`s |
    - §15.1 Files (`:1636-1638`): "C++ `<last>.gen.h`, `<last>.gen.cpp`" becomes "C++ (except `defines` mode, which writes only the defines header) `<last>.gen.h`, `<last>.gen.cpp`".
15. **CONFORMANCE §2.1** (`spec/CONFORMANCE.md:58`): "Only a code emit (`go`, `cpp`, `ts`) translates a function" becomes:
> Only a code emit (`go`, `cpp` in a mode other than `defines`, `ts`) translates a function
16. **IMPLEMENTATION-PLAN §4.5** (`:549`): the line becomes:
> `    Mode Mode; Values []string; GoPackage, Namespace string   // typed options (DECISIONS 80); Mode: baked, embedded, data, types; cpp also defines (DECISIONS D-CPPDEFINESONLY, §4 review rule)`
17. **guide `emit.md`** (GUIDE unit):
    - the modes table gains:
      > | `defines` | C++ only: the `<last>.defines.gen.h` alone (no `namespace`, no `values`); no other package may use its types | — |
    - `:89` "A code target always emits every public type, enum, constant and `export fn`" becomes "A code target always emits every public type, enum, constant and `export fn` (a cpp emit in `defines` mode: only its `#define`s)";
    - `:94` "Generated: `go` and `cpp` in `baked`, `data` and `types`" becomes "Generated: `go` and `cpp` in `baked`, `data` and `types`, `cpp` in `defines` (its defines header alone)".

#### DECISIONS text
> D-CPPDEFINESONLY. **`emit cpp { mode: defines }` writes only the package's defines header (CODEGEN.md §2.1-§2.4, §2.8, §3.5, §5.14, §7.9; CONFORMANCE.md §2.1; ERRORS.md E8004, E8005, E8009; follows 403; amends 323, 356, 413, 429, 442).** `defines` is a mode of the cpp target only (`emit go` and `emit ts` keep `E8009` `mode`, read as a refused mode). Each copy writes `<last>.defines.gen.h`, the bytes every other mode writes, and nothing else: no type, table id, make hook, runtime header or conformance file. Only `out` and `mode` apply: `namespace` and `values` are `E8009` `definesOption`, whose value is not judged; `open` keeps `openMode`; the default namespace is not judged; a package where no public enum or constant has `@cpp(defines:)` is `E8009` `definesEmpty`. The package may hold anything: the emit is judged by §7.9's define rules, the `out` rules and `@cpp(name:)`'s validity (`E8011` `override`), and every other rule about generated C++ reads the package as having no cpp emit. It writes defines; as no package can read it, a cpp emit using one of its types is `E8004` `definesOnly`, alone for that import, and a name another package declares that it defines is `E8005` `foreignDefinesOnly`, once per name and declaration (another prefix, or a code-writing cpp emit and a use of its type). A refused cpp mode is still judged over the `baked`, `data` and `types` plans (429). A runtime file is stray when no emit of the build writes it, in any directory the scan examines, whether or not the build writes into that directory (356's directory clause dropped). Reason: Sovereign wrote a 4,265-line baked module only for two defines headers; a `@text` fn printing them would hand-roll a generator outside the guard; an importer would include a header nobody writes; and a defines emit alone in its directory left its old runtime headers unflagged.

#### ERRORS.md (applied by S2; the count sentence gains 4 messages)
- E8004 meaning (`spec/ERRORS.md:1299`): append "; or a type of a package whose cpp emit is in `defines` mode (DECISIONS D-CPPDEFINESONLY)".
- E8009 meaning (`:1304`): append "; `namespace` or `values` on a `defines`-mode cpp emit, or one with no `@cpp(defines:)` to write".
- After `E8004 consumerCopy` (`:1351`):
> | E8004 | definesOnly | typ:Name, pkg:Name | `{typ} of package {pkg} is used by this cpp emit, but the cpp emit of {pkg} is in defines mode, which writes only its #define header: give {pkg} a baked, data or types cpp emit` |
- After `E8005 foreignFixed` (`:1361`):
> | E8005 | foreignDefinesOnly | name:Name, a:Name, b:Name | `{name} is declared for {a} and written as a #define for {b} by a package whose cpp emit writes only its defines, which no package can read, so no header of this one can guard it; change the @cpp(defines:) prefix that writes {b}, or give that package a baked, data or types cpp emit and use a type of it here` |
- After `E8009 outQuoted` (`:1388`):
> | E8009 | definesOption | option:Name | `option {option} of emit cpp is not written in defines mode, which writes only the #define header: remove it` |
> | E8009 | definesEmpty | - | `emit cpp in defines mode writes nothing: no public enum or constant of this package has @cpp(defines:)` |

The diaggen round trip of these four rows was run in the prototype; the count line moved 602 → 606 there.

#### Tests (failing first; txtar headers cite CODEGEN § and DECISIONS D-CPPDEFINESONLY by number)
Fixture numbers already taken: CHECK-EMITOPTTWICE `E8009_51`, CPP-CNAMES `E8009_52`, IR-DEFINEFAMILIES `E8005_129`, IR-REACHEDHINT `E8005_130`, UNGEN-ANN `E1118_4`.

- **CHECK-DEFINESMODE.** Today `mode: defines` is `E8009` `mode`, so both new fixtures fail first.
  - `internal/check/testdata/findings/E8009_53.txtar` (CODEGEN §2.1):
    - a defines emit with `namespace:` and `values:`: two `definesOption`;
    - a defines emit with `namespace: "std"` and `values: []`: one `definesOption` each, no `reservedNamespace`, no `valuesEmpty`;
    - a defines emit with `namespace` given twice: one `definesOption` at the first, `optionTwice` at the second;
    - `open: [E]` under defines: `openMode` naming `defines`;
    - control: a defines emit with only `out` and a public enum `@cpp(defines:)`: no finding;
    - a package `x.std` with a defines emit and no `namespace`: no finding; the same with `mode: baked` gives `reservedNamespace` (control);
    - a package `fma.x` with a defines emit and no `namespace`: no finding; the same baked gives CPP-CNAMES' `cName` (control);
    - `emit go`/`emit ts { mode: defines }`: `mode`, listing four modes.
  - `E8009_54.txtar`:
    - a defines emit whose only `@cpp(defines:)` is on a `local` enum: `definesEmpty`. The check harness shows only that; E1118 is stage E's, see `E1118_5`.
    - a package with no annotation: `definesEmpty`;
    - control: a `@cpp(defines: "")` const alone: no finding.
  - `E8009_15.txtar` and granted `internal/ir/testdata/refusedmode/cpp_*.txtar` (4 files) are regenerated with `-update`. Read the diff: only the cpp mode-list line gains `, defines`, and every 429 finding stays.
- **IR-CPPDEFINESONLY.** Every fixture below fails first because today `mode: defines` is `E8009` `mode` and stage E reads it as `ModeNone`, so no `definesOnly`, `foreignDefinesOnly` or gating applies.
  - `internal/ir/testdata/findings/E8004_9.txtar` (CODEGEN §2.8):
    - `d` defines-only; `r` baked with a field of `d.Kind`: `definesOnly` at `r`'s emit;
    - `r2` with two copies: `definesOnly` only, no `noCopy`;
    - `r3`, a cpp types emit with a `@text` result holding `d.Kind`: no finding (no decoder);
    - `r4`, a baked emit holding a value of `d.Thing` whose ref `d`'s own table resolves: `definesOnly` only, no E8019 `ForeignResolvedRef` (probe `fr`);
    - `g`, a go emit using `d`'s type with `d` lacking a go emit: `noEmit` (control).
  - `internal/ir/testdata/findings/E1118_5.txtar`: a defines emit whose only `@cpp(defines:)` is on a `local` enum gives E1118 and `definesEmpty` (probe `loc`).
  - `internal/ir/testdata/cascades/E8009_8.txtar`: `emit ts { mode: defines }` gives the same findings as `mode: zzmode`, E8010 on a decreasing ordered enum kept (probe `gomode`/`gomode2`).
  - `E8005_131.txtar` (CODEGEN §7.9):
    - `x` baked with enumerator `K_ONE` not reading defines-only `d` gives `foreignDefinesOnly`;
    - a name of `x` met in two ways for one declaration gives one `foreignDefinesOnly`;
    - `y` against a baked definer keeps `foreignDefine` (control).
  - New `internal/ir/definesmode_internal_test.go` `TestDefinesModeWritesNoCode`, the gate matrix:
    - One package, run once with `mode: baked` and once with `mode: defines`.
    - It holds: a legacy struct (E8019 `LegacyStruct`), an `@reload` table with an `emit json` (E8202), an untranslatable export fn (E9001), an ordered enum with decreasing codes (E8010), a `Range`-typed public let (E8012 `type`), a record cycle through a stored method (E8019 `RecordCycleThroughMethod`), two plan names that collide (E8005 `both`), and a field of a type of a package with no cpp emit (E8004 `noEmit`).
    - Baked: each code fires. Defines: none fires.
    - In both modes: the define rules (E8011 on a bad define name, E8012 `cppDefine`, E8005 `define`) and `@cpp(name: "x y")` (E8011 `override`).
    - Plus one row per rule the base grep finds that v0.4 added.
  - `cppforeign_internal_test.go` `TestProjectDefines`, new rows: "defines mode writes defines" (names present); "defines-only flag" (`projDefinesOnly`); "refused mode still writes" (unchanged).
  - `dump_test.go:172`'s `modeNames` gains `"defines"`.
  - **429 pin:** the refusedmode goldens keep their findings. Prove it can fail by adding `ModeDefines` to `cppModes` and watching them lose findings.
- **CPP-DEFINESMODE.** `internal/gen/cpp/definesmode_test.go` `TestDefinesModeFiles`:
  - a hand-built `ir.Package` with an `@codes` enum with defines and a `const`;
  - `Generate` in `ModeDefines` returns exactly one file, `<last>.defines.gen.h`, byte-equal to the baked run's defines file, with no runtime file;
  - a package with no defines gives `ErrMalformed`;
  - a `const` of a type no `#define` holds returns the `g.malformed` error.
  - Fails first: the full set is written.
- **CNF-DEFINESMODE.** `TestFillSkipsDefinesEmit`: a defines-only package with a translated fn and a `test` calling it ends with nil `Vectors` and no E9008/E9009. Fails first (`syn3`: E9009 ×5).
- **BUILD-DEFINESMODE:**
  - New `internal/build/definesmode_test.go` `TestDefinesModeSwitch` (CODEGEN §2.3, §2.4):
    - build baked, switch to `mode: defines`, rebuild;
    - the defines header is reported unchanged and byte-identical;
    - `.gen.h` and `.gen.cpp` are W8030 and still on disk, and `--check` gives E8029;
    - after deleting them, `--check` is clean;
    - an E8004 `definesOnly` importer gives the same findings in check and build.
  - `TestDefinesEmitNoCrossRoots`: a defines copy under a moved root yields no E8022.
  - Stray sub-ruling: a new test in `strays_test.go`, "data → baked alone in its directory: `canon_runtime_json.h` is W8030", fails first. `W8030_1.txtar` is regenerated with its header updated ("a runtime file no emit writes is reported"); read the diff.
- **EX-DEFINESONLY.** `examples/features/definesonly/`, package `features.definesonly`:
  - contents: an `@codes(UInt8)` enum with `@cpp(defines: "DO_")`, a `@cpp(defines: "")` const, a public `@menu` table (no W1640) and an export fn (both unwritten in C++), `emit cpp { out: "out/", mode: defines }` and `emit view`;
  - the goldens are what the harness writes with `-update`: `expected/definesonly/…` (only `out/definesonly.defines.gen.h` plus the view) and the MANIFEST, with `findings.txt` empty;
  - read the diff.
- All units: `GOTOOLCHAIN=local make check` and `go test -race` on the unit's package, under the memory cap.

#### Units
| Unit | Packages and files (exclusive) | Tier | Size | After |
|---|---|---|---|---|
| CHECK-DEFINESMODE | `internal/check` (`constants.go`, `emit.go`, new `emitdefines.go`, findings `E8009_53`, `E8009_54`, regenerated `E8009_15`); granted `internal/ir/testdata/refusedmode/cpp_{derived_pair,foreign_define,override_clash,shared_namespace}.txtar` (regenerated only) | sonnet | S | FILES-CHECK (end of the `internal/check` queue, §26.3) and S2 |
| IR-CPPDEFINESONLY | `internal/ir` (`constants.go`, `tables.go`, `emits.go`, `rules_emit.go`, `rules_gen.go`, `rules_gen_foreign.go`, `rules_cppdefines.go`, `copies.go`, `rules_values.go`, `rules_gen_methodcycle.go`, `tsplan_imports.go`, `rules_names.go`, `text_decoded.go`, `cppforeign.go`, `rules_cppforeign.go`, `stage.go`, and every v0.4-added site its base grep finds; findings `E8004_9`, `E8005_131`, `E1118_5`; `cascades/E8009_8`; new `definesmode_internal_test.go`; `cppforeign_internal_test.go` rows; `dump_test.go`); IMPLEMENTATION-PLAN §4.5's line in its commit | opus (a frozen-contract value, gates tests can miss) | M | both `internal/ir` queues drained (IR-REACHEDHINT and IR-TEMPLATES); its worktree starts from main plus CHECK-DEFINESMODE's reviewed worktree commit (cherry-picked, not landed), since `tables.go` names `check.ModeDefines`; the two land together (one `cherry-pick -n` each, one `make check`) |
| CPP-DEFINESMODE | `internal/gen/cpp` (`gen.go`, `errors.go`, new `definesmode_test.go`) | sonnet | XS | IR-CPPDEFINESONLY; CPP-TEMPLATES (end of the gen/cpp queue) |
| CNF-DEFINESMODE | `internal/conform` (`conform.go` and every v0.4-added site its base grep finds, new test) | sonnet | XS | IR-CPPDEFINESONLY; CNF-EDGES |
| BUILD-DEFINESMODE | `internal/build` (`crossroots.go`, `strays.go`, `strays_test.go`, `testdata/findings/W8030_1.txtar`, new `definesmode_test.go`) | sonnet | S | CPP-DEFINESMODE, CNF-DEFINESMODE |
| EX-DEFINESONLY | `examples/features/definesonly/` | sonnet | XS | CPP-DEFINESMODE, CNF-DEFINESMODE |

Spec text 17 goes to GUIDE (§22.4).

#### Forecast (what a builder will most likely get wrong)
- **Missed gates.**
  - The ones known at `2e83cffe`: `checkReload`, `carriesResults`, `conform.Fill`, `ownerWrites`, `checkDataFns`, `reachImports`, `selectedValues`, `checkCopies`/`checkAboveProject`, `usableEmit`, build's `crossRoots`.
  - Plus whatever v0.4 added before the unit runs: the base grep, the report's site list and the gate matrix are the net.
  - In probes, E8202, E9009 and E8019 `ForeignResolvedRef` survived the obvious patch.
- **`defines` valid for go and ts in stage E:** `modeWords` serves every target, so without the `readOptions` narrowing a ts `defines` emit hides E8010 and the other mode-dependent findings (probe `gomode`).
- **Arrays sized `[ModeTypes + 1]` indexed by `ModeDefines`:** index out of range in `checkGenSupport` and `foreignReadJudges`.
- **Adding `defines` to the shared `codeModes`:** go and ts would accept it, and `holdsValues` would select lets for E2111.
- **Adding `ModeDefines` to `cppModes`:** 429's intersection empties and the refusedmode goldens lose findings, not just the mode-list line.
- **Building a plan in gen/cpp or `checkCppNames` for defines:** plan names get judged. Branch before `plan()` and before `checkCppNamesRefused`.
- **Dropping `checkOverrideNames` along with the other plan rules:** the stricter rule keeps E8011 `override`.
- **Writing `canon_runtime.h` "to be safe":** breaks the one-file output and the byte expectation.
- **Double findings:**
  - `definesOnly` together with `noCopy`, E8025, E8022 or E8019;
  - `definesOption` together with `optionTwice` on every repeat, or with the value's own finding;
  - one `foreignDefinesOnly` per way instead of per (name, origin).
- **Changing `defineSource` to three fields:** breaks the positional literals in `cppforeign_internal_test.go`. Use the separate set.
- **gen/cpp's `modeNames` without `defines`:** `modeText` would print `5` in an error message. The ir test dump's unchecked `modeNames` would panic.

#### Gaps the research left, with this ADR's answers
1. **Refuse values, export fns and records in a defines-only package (strictest)?** No: point 3.
2. **`@cpp` annotations as dead config?**
   - `@cpp(name:)` validity stays judged (E8011 `override`, point 9).
   - The other `@cpp` arguments are unjudged, as with no cpp emit; not E1118.
   - If Louis wants dead `@cpp` config refused, that is one rule covering packages with no cpp emit too; out of v0.4 (§24).
3. **`definesEmpty` in check or ir?** In check: E8009 is check-owned, presence is syntactic, `textEmpty` is the precedent.
4. **429's "every valid mode"?** Baked, data and types (point 7).
5. **Runtime strays?** Amend 356 (point 8, accepted in §26, Resource 0 new findings).
6. **Language version?** None.
7. **Copies?** Allowed. Each writes the same bytes; there are no includes to differ.
8. **`canon test`, LSP, studio, view model?** No change: tests do not read emits, the view model has no mode, and W0008's `CppDeclaredNames` already filters planned modes.
9. **A reacher (A uses B's record holding a `d.Kind`)?** B gets `definesOnly`; A gets it too, as `noEmit` does today for a reached package (consistent; not deduplicated).

#### Frozen contracts
- IMPLEMENTATION-PLAN §4.5: `ir.Mode` gains `ModeDefines`, appended so existing values keep their numbers, under §4's review rule.
  - Consumers: gen/go and gen/ts never receive it (check refuses it for their targets and stage E reads it there as `ModeNone`); gen/cpp handles it; build and conform read it.
  - `ir.Emit`'s fields are unchanged.
- §4.4: four diag variants, generated.
- `api/canon.go`, §4.7 `check.Info`, `api/vm`: none.

#### Sovereign impact (for the reply)
- **The edit,** in `progression/vocab/quest/emit.canon` and `items/vocab/badge/emit.canon`: `mode: baked` becomes `mode: defines`, and the `namespace: "sov::…"` line is deleted (two lines each; `namespace` would otherwise be `definesOption`).
  - Result: `emit cpp { out: "@source/Engine/Resource/Generated/progression/", mode: defines }`, and the same with `…/items/`.
- **Once:** in the same Source change, `git rm` `Engine/Resource/Generated/progression/quest.gen.h`, `quest.gen.cpp`, `items/badge.gen.h`, `badge.gen.cpp` (4,265 lines).
  - Until then `canon build` gives 4 W8030, placed at `items/vocab/emit.canon:5:8` and `progression/activitypoints/emit.canon:6:8`. `--check` gives E8029.
- **Byte identity [probe]:** after `canon build`, `git diff` on `quest.defines.gen.h` and `badge.defines.gen.h` is empty.
  - `canon.lock`, `canon.outputs` and the view models are unchanged; `canon_runtime*.h` stay, since other emits write them in both directories.
  - With the four files gone, `build --check --max-warnings 0` is 0/0.
- **Resource gates:** `E8004` `definesOnly` 0, `E8005` `foreignDefinesOnly` 0, new runtime `W8030` 0 [probe]. The project still moves to `canon: "0.2"` for v0.4 (§21), independently.

#### Not verified by the research (each unit's failing-first test settles it, §0)
- The full `make check`, `-race` and audit were never run on the prototype.
  - Ran: check, conform, gen/cpp, ir and build tests, before the review fixes. The only failures are the six expected goldens listed in Facts.
  - The review fixes (the `ownerWrites`, `readOptions`, `checkOverrideNames` and `checkDataFns` gates, the unjudged refused-option value, the `foreignDefinesOnly` dedup) were probed with `canon` only.
- The gate matrix test, the txtars and the build test were not written; the probes `syn3`/`syn4`/`syn7` and `r26/*` stand in for them.
- The `foreignDefinesOnly` dedup is implemented in the prototype but not probed: no small project meeting one name in two ways was built.
- `optionTwice` and `cName` interplay is unprobed: CHECK-EMITOPTTWICE and CPP-CNAMES are not on main.
- The E8022 skip in `crossroots.go` is a reading.
- The prototype's `strays.go` change (`return true || !filled`) is a probe hack, not the final code.

Research artifacts: `/var/tmp/canon-040-plan/P11/` (`proto.diff`, 25 files, +142/-29; the clone `src/`; the logs; `r26/`, the review probes with P11's additions; the scratch project `proj/`, with Resource's two emits switched and the four files deleted).

### 26.2 A computed `@files` segment: a method of the entry (FILES-CHECK, FILES-EVAL, FILES-EDIT, D-FILESMETHOD)

#### Facts (refs at `2e83cffe`; Sovereign Resource `58bcd3baf`)

**The ask**
- [reading] `meta/handoff/2026-11-13-sovereign-emit-asks.md` §4 asks for "`folder(it)` returning `<job>/<kind>`". Existing files are not moved by the ask.

**Today's templates**
- [reading] The checker's `filesVars` and `templatePath` (`internal/check/filesvars.go:20-58`) resolve only `id` and field paths, recorded in `Uses`/`NameUses`.
  - A name that is not a field is E2102 at that name, and the let is broken (fixture `E2102_12.txtar`).
  - A field of any type is accepted, and the edit alone refuses one N2 never writes, such as a `Float` (probe `floatfield/`).
  - `bodies.go:21` runs this after every declaration of the package is checked; `recheckrenew.go:116` runs it again on an incremental re-check.
- [reading] The edit side (`internal/edit/place.go`) works on the template as a string:
  - `filesTemplate`/`templateOf` (`:116-145`) turn the template into a string;
  - `expand`/`templateField` (`:159-207`) read fields only;
  - `templateText` (`:209-236`) applies N2's refusals.
  - The callers of `expand` are `entryPath` (N2), `Placer.Path` (lint L7, called at `internal/lint/entryfiles.go:90`), and `applyrenamekey.go` `moveByTemplate`/`namedBy` (`:158-183`, E11).
  - `namedBy` returns false on any expansion error, so the file keeps its name.
  - `undoverify.go:265` `templateMatch` builds a regex in which each non-`id` name is `templateSegment` (`constants.go:192`, `[^/.][^/]*`).
- [reading] Templates in use:
  - `examples/` holds 3 (`{kind}` twice, `{rarity}`), and 22 test fixtures hold one.
  - Resource Config holds 4:
    - `telemetry/semantics/semantics.canon:291` `{id}`;
    - `telemetry/monitoring/feeds/feeds.canon:625` `{tab}` (enum `Family`);
    - `telemetry/events.canon:791` `{domain}` (enum `Domain`);
    - `items/item.canon:332` `{id}`.
- [reading] File moves:
  - Only E11 (a key `Rename`) moves a file (API.md:1196, DECISIONS 256).
  - No `Set` moves a file.
  - SPEC §4.3: "Moving a file never changes the entry".
  - The inverse of a `Remove` from a `@files` table is an `AddEntry` alone, placed by N1-N4 (E23, DECISIONS 256), built in `applyremove.go:168` `undoRemove`.
  - Lint W0006 (`internal/lint/entryfiles.go`) evaluates the template of every entry through `edit.Placer` and has no fix (L10, DECISIONS 440).
- [reading] Precedents:
  - `eval.ViewMethod` (`internal/eval/viewmethod.go:14-31`) runs a parameterless method as a free phase-8 run. VIEWMODEL §3.3 lets a view name only a parameterless method (E1616).
  - E3010 (TYPES.md §15) refuses a user call, a `let` and `self.id`/`self.retired` in a default.
  - DECISIONS 466 and 474 refuse, before anything is written, an edit whose Undo an operation would refuse, with that refusal's reason.
  - §19.3's NB2 refuses a `load.dir` `Remove` whose Undo N4 cannot place as `ErrNotEditable` `order`, with a W5 way out. EDIT-DIRUNDO puts that check in `applyremove.go`'s Remove path, which computes the inverse's N4 placement through `place.go` `globPlace`.
- [reading] How 474's Draft exemption ("A Draft (V13) is never written and is never refused for its Undo") is built today:
  - It holds only because of where its check sits. The after-re-check Undo check (`internal/workspace/edit.go:276-282` `undoChecked` → `edit.CheckUndo`) is called by `Edit` alone.
  - `workspace.Snapshot.draft` (`internal/workspace/draft.go`) calls `edit.Apply` directly.
  - The Undo refusals made inside `edit.Apply` carry no exemption: 480's at `applyremove.go:172-176`, and NB2's once EDIT-DIRUNDO lands.
- [reading] The checker records what a rule about reads needs:
  - `Selection.Deref` marks a field or method reached through a ref, a shorthand lambda's `.f` included (`call.go:340`, `chain.go:113`, `typefunc.go:152`).
  - `Conversion` `ConvDeref` marks a ref used where its record is expected. `ConvEntryToRef` marks any `T` → `ref T` conversion (`convert.go:244`), whatever the converted expression is.
  - `SelBuiltinMember` marks `.id` and `.retired` (`chain.go:289`).
- [reading] What emits: only `export fn`s reach generated code (SPEC §9.4), so a plain method changes no output. `canon convert` is not built (`internal/convert` holds only `adopt`).
- [reading] Placement under layers: under an `EditLayer`, AddEntry writes an amend line, never a file (W11a), so no template runs. E11 under active layers instantiates the template on the session's (layered) value; this is today's behaviour for field segments.

**Probes** (prototype of 298 lines: `/var/tmp/canon-040-plan/P12/prototype.diff`; synthetic projects `syn/`, `alias2/`, `hide2/`, `keyed/`, `nonejob/`, `floatfield/`, `fieldtypes/`; Sovereign copy `proj/Resource/Config`; all under `/var/tmp/canon-040-plan/P12/`)
- [probe] Sovereign's tree:
  - It has 7,277 entry files today (7,268 in the handoff).
  - 710 sit at `entries/<Job>/Weapon/<file>`; these are every job weapon.
  - 6,567 sit at `entries/<Job>/<Kind1>/<Kind3>/<file>`.
  - The job folder is a pure function of `job` (none → `Common`; three CamelCase exceptions: `BillPoster`, `PsychiKeeper`, `RingMaster`).
  - Folder 2 is TitleCase(`kind1` minus `IK1_`), with 5 exceptions; folder 3 is TitleCase(`kind3` minus `IK3_`), with 2 exceptions.
  - Measured with `fields.tsv` and `rules.awk` in P12.
- [probe] Match counts (awk, then confirmed end to end by the prototype's lint, before and after the stricter read rules):
  - fixed three method segments: 6,560 of 7,277;
  - a variable-depth rule: 7,270;
  - two segments: 710.
- [probe] Prototype `canon lint items` with `@files("entries/{jobFolder}/{kindFolder}/{subFolder}/{id}.canon")` gives 0 errors and W0006 "717 entry files … off". The first file named is `items/entries/Acrobat/Weapon/II_WEA_BOW_ANGEL.canon`, which "belongs at …/Acrobat/Weapon/Bow/…".
- [probe] Sovereign `canon edit` dry run (AllowErrors, because ItemCatalog's ItemId and layout checks fail for an unknown key):
  - `{job: JOB_BILLPOSTER, kind1: IK1_WEAPON, kind3: IK3_KNUCKLEHAMMER}` → `items/entries/BillPoster/Weapon/Knucklehammer/II_P12_JOB.canon`;
  - `{kind3: IK3_HAT}` (no job) → `items/entries/Common/Armor/Hat/II_P12_NOJOB.canon`.
- [probe] Cost:
  - Each method run took 5-56 steps and 6-25 µs.
  - The whole edit took 20.3 s and peaked at 2.95 GB; the analysis dominates and is unchanged by this feature.
  - Lint over 7,277 entries (21,831 runs) took 3.43/3.47 s without methods and 3.77-4.14 s with them, so +0.3-0.7 s, including the prototype's default filling.
- [probe] Synthetic `syn/`:
  - The add with and without a job, then its Undo, returns the base revision and deletes the directories it created.
  - A remove of an off-path entry, then its Undo, recreates the entry at the template path.
  - A key Rename moves `Knight/Weapon/II_A.canon` to `II_A2.canon`.
  - A `Set job` modifies the file and moves nothing; W0006 then reports it.
  - `canon rename game.items:Item.job role` rewrites the method body and the entries.
  - `canon rename …:Item.jobFolder roleFolder` rewrites `{roleFolder}` in the template.
- [probe] Read rule (`alias2/`, `hide2/`), one finding each at the template name.
  - Refused:
    - a `let`;
    - an entry's value (`shops.bank.town`);
    - a package fn;
    - `self.id`, `let s = self; s.id`, `self.keyOf(self)` reading `x.id`, and `let s = self; s.retired`;
    - a field through a ref (`shop!.town`);
    - an implicit dereference (`townOf(self.stores[0])` with `townOf(self, s: Shop)`);
    - a shorthand through refs (`self.stores.map(.town)`);
    - `self.stores[0] == shops.bank` (the comparison dereferences the ref);
    - a field's record method that reads a let (`self.part.leaky()`);
    - a read through a called self method;
    - mutual recursion (`{mutA}` and `{mutB}`, each reported);
    - a let behind a ref conversion: `self.isSame(favorite)` with `let favorite: Shop = shops.bank`;
    - a conditional behind one: `self.isSame(if shops.bank.town == "Flaris" { shops.vault } else { shops.bank })`;
    - a call behind one: `self.isSame(self.pickShop())` with `pickShop` returning `shops.bank`;
    - a parameter;
    - the results `String?` and `Float`.
  - Accepted: `self.stores[0] == bank`, `self.isSame(shops.bank)` with `isSame(self, r: ref shops)`, `self.parts.map(.name)`, `self.part.label()`, and `shop == none`.
  - `{nosuch}` stays E2102. `match` on a ref is E3604 in the language.
- [probe] Field segment types (`fieldtypes/`, `floatfield/`), one finding each at the template name.
  - Refused: `Float`, `Float32`, `Duration`, a record, `[String]`, `{String: Int}`, `Float?`, a dependent field whose branches are records (`Pick(k)`), and a nested `{part.w}` (`Float`).
  - Accepted: an optional enum, a variant, an optional `ref`, `String`, `Int32`, `Bool`, a nested `{part.name}`, and `{dep.x}` through the branches.
  - With this rule, the tests of `internal/check`, `internal/lint`, `internal/edit`, `internal/testkit/golden` (every example) and `api` all pass (exit 0): no existing template is refused.
- [probe] E11 with a failing run (`keyed/`: a keyed list, method `prefix` = `name[0..3]`):
  - rename `abcd` → `ab`: the run on the renamed entry fails, so the rename is refused with `ErrBadValue`, nothing written;
  - rename `xy` → `xyzw`: the run on the old entry fails, so the file keeps its name `s/other/xy.canon` and is modified only.
- [probe] Dead Undo on today's main (`nonejob/`, template `entries/{job}/{id}.canon`): a `Remove` of an entry whose `job` is none applies, and its Undo `addEntry` is refused (`got none: template value not usable in a path`). The prototype (`keyed/`) gives the same for a method that fails: the Remove of `q` applies, and its Undo is refused.
- [probe] On today's main (`floatfield/`, template `e/{w}/{id}.canon` with `w: Float`), `canon check` is clean and a dry-run `Remove` applies; its Undo would be refused. With this section the template is `E1119` `filesField`.
- [probe] **A Draft is refused for its Undo on today's main; fixed here.**
  - Setup: a temporary api test in a clean scratch worktree, with `typedFilesFS`'s shape (an entry file of `e` holding `d.RB { x: 1 }`).
  - `Project.Evaluate` with `Draft: [Remove("e:et.one")]` returned "op 0: e:et.one: value does not fit the type: expected d.RB, got RB{x: 1}: the file it is written in imports no name for its type".
  - That is 480's Apply-time refusal, against 474's Draft exemption: a refused promised edit, which §0's bar fixes in v0.4.
- [probe] With the prototype, `go test ./internal/check ./internal/lint ./internal/edit ./internal/testkit/golden ./api` passes (exit 0), so there is no regression. The prototype has neither the up-front Remove refusal, nor the Draft flag, nor the Detail texts.

#### Problem
- A field template cannot compute a folder. N2 makes `none` `ErrBadValue`, and enum wire names (`JOB_BILLPOSTER`) are not legacy folder names. `canon edit` therefore places Sovereign's new items flat, beside 7,277 nested ones.
- The same N2 refusal makes today's `Remove` of an entry whose template gives no path return an Undo that cannot apply.
- A field template whose type N2 never writes (`Float`) is accepted until an edit meets it.
- A Draft is refused for an Undo that 474 promises it never meets.

#### Decision
- **Form.**
  - A template name that is not `id`, and that names no field of the element, may name a method of the element's record (for a variant element, a variant-level method, never a case's).
  - `{m}` is `self.m()`: exactly one segment, and nothing follows it. `{m.x}` is the unknown-name finding at `x`, as `{id.x}` is (DECISIONS 280).
  - The checker records the method in `Uses`, so the occurrence index, LSP navigation and `canon rename` treat it as they treat `{f}`.
- **Why a function of the entry alone** (DECISIONS 305). An edit, a rename and its Undo must compute the same path. A value from elsewhere goes into a field of the entry, a ref's key is written `{r}`, and the key itself is `{id}`.
- **Segment types, one rule for fields and methods.** A segment's type must be one N2 writes: an enum, a `ref`, a variant, an integer, `Bool` or `String`, with aliases and refinements followed.
  - For a field segment this is the type of the path's last field. Through a dependent field, every branch counts, as 280 reads them.
  - An optional field stays accepted. Its `none` is a runtime value: the add's `ErrBadValue` and the `Remove` refusal below cover it.
  - A method's result is never optional; `filesResult` refuses that.
  - Anything else (`Float`, `Float32`, `Duration`, a record, a list, a map) is `E1119` `filesField` for a field and `filesResult` for a method.
- **Qualifying methods.** A qualifying method:
  - takes no parameter besides `self`; a defaulted parameter is refused too, which is strictest;
  - returns a type N2 writes (above);
  - reads only its entry. Its body, and the body of every user method it calls on a value not reached through a ref, transitively, read only:
    - `self` and values built from it: fields, the record's parameters, list and map elements, cases, and built-in members other than `id` and `retired`;
    - their own parameters and locals;
    - constants, enum members, variant cases and types;
    - built-in functions and methods;
    - an entry **named** where a `ref` is expected (`self.shop == bank`, or `self.isSame(shops.bank)` for a `ref` parameter), which writes its key and reads none of its value.

    The called methods may be methods of `self`, or of a field's record or variant: that `self` is part of the entry. "Named" means an identifier, or a selector path with no call, index or operator, whose last name is an entry. Any other expression converted to a ref (a `let`, a conditional, a call) is read as written.
- **Refused reads.** These are refused, each with the way out above:
  - a `let`;
  - an entry's value;
  - a package function (make it a method);
  - `load`;
  - the built-in `id` or `retired` of any value (TYPES.md §10.1). `{id}` writes the key, and E11 relies on the method not reading it.
  - a field or method reached through a `ref`;
  - a `ref` used where its record is expected (an implicit dereference, TYPES.md §10.1). This includes a shorthand `.f` over refs, and a comparison of a ref with an entry's value (`== shops.bank`; compare with the key, `== bank`).
- **Findings.** `E1119` at the template name, with the variants `filesField`, `filesParams`, `filesResult` and `filesRead`.
  - `filesRead` names the first refused read that a walk in source order meets. The walk enters a called method's body at the call and visits each method once.
  - No verdict is memoised across walks. A memo, if the builder keeps one, holds only the verdict of a method a template names, from a complete walk started at it. It lives in a map local to one `recordFilesVars` call, so per package and per check. `recheckrenew.go`'s call starts fresh, so `renewState` has no `*object`-keyed map to move.
  - A broken method adds no `E1119`: its own finding already fails the check.
  - A method of another package's record is judged the same way, and the finding stays at the template.
- **When it runs.** As N2 places a file (AddEntry, keyed-list Add/Insert), as E11 instantiates the old and new paths, and as a `Remove` checks that its Undo can place the entry (below).
  - It runs on the entry with every omitted field at its default (E6), as a free run charged to no budget and stopped alone at a count the size of the budget.
  - A run that reports a finding or reaches that count is `ErrBadValue` (`*ValueError`; `Got` `<m>()`; `Detail` the first finding's code, or `budget`).
  - A value N2 refuses is `ErrBadValue` with `Got` `<m>() = "<value>"`.
  - A broken method (TYPES.md §1) is never run: `ErrBadValue` with `Detail` `broken`, reachable only with `AllowErrors`.
  - A cancelled context returns the context's error, not `ErrBadValue`. An evaluator fault stays `ErrInternal`, as for every evaluation an edit makes.
- **E11.** A run that fails on the old entry means the file is not at its template path, so it keeps its name (DECISIONS 256). A run that fails on the renamed entry refuses the Rename with `ErrBadValue`.
- **No `Set` moves a file**, whatever the template reads. This is today's rule, now written in N2.
- **A `Remove` whose Undo could not place the entry** is refused before anything is written: `ErrNotEditable` `order`, Detail "fix the fields its @files template reads, its methods or the template, so a re-added entry has a path".
  - It is not refused with the inverse's own refusal (N2's `ErrBadValue`), which DECISIONS 466 and 474 would give. The way out serves agents, as §19.3's NB2 chose for `load.dir`, so this amends 466 and 474.
  - It applies to an entry or keyed-list element of a `let` with `@files`, removed without an `EditLayer`, with `AllowErrors` or without, whose old value N2 cannot place: a `none` field value, a string N2 refuses, a method run that fails, or a broken method.
  - Following the Detail always makes the same `Remove` pass (W5): set the field, or fix the method or its broken declaration. With `filesField`, no field's type can make a template unplaceable for every entry.
  - The exceptions are an old value held in error, so DECISIONS 309's repair of a broken entry stays possible, and a Draft (below).
  - The refusal depends on the entry's value, not its path, so it is `Apply`'s alone: `Editable` judges a path (W5). The Editable/Apply parity walk meets it as a known mismatch.
  - This also fixes today's dead Undo for field templates (probe `nonejob/`).
- **A Draft builds no Undo, so nothing refuses it for one (V13; DECISIONS 466, 474, 480), now in every case.**
  - `edit.Request` gains `Draft`. `workspace.Changes` gains `Draft`: `Snapshot.draft` sets it, and `Snapshot.apply`
    copies it into `edit.Request` (`apply` is shared with `Edit`, whose `Draft` stays false).
  - With `Request.Draft`, `edit.Apply` builds no Undo. `undoRemove`'s refusals (480's at `applyremove.go:172-176`, NB2's
    from EDIT-DIRUNDO, and the placement check above), `keepLocked`, `verifiedUndo`, `undoReplayed` (466's replay under
    active layers, `applybare.go:150-167`) and the line Undo of `undolayer.go` are skipped, and `Plan.Undo` is nil.
    No draft reads its Undo (`internal/workspace/draft.go`, `api/evaluate.go`; `api/edit_caseline_test.go:178` already
    reads 466 as "a draft is never written and has no Undo").
  - This needs no spec change: 474 already says it, and the Apply-time refusals simply did not honour it (probe).
- **Undo (E22, 273).** Unchanged: a recreated entry may lie at any path the template gives its key, whatever its fields and methods give.
- **Layers.** Under an EditLayer no file is placed. Under active layers, E11 instantiates on the session's value, as it does for a field. This is kept, and owed in `meta/state.md`; the file then keeps its name, which DECISIONS 256 allows.
- **`canon check`** judges segment types and methods statically and never evaluates placements. Lint L7 stays the only evaluation, and it skips an entry whose run fails.

Alternatives decided out:
- **`{fn(it)}` call syntax.** It puts a second expression language in a string. `it` already means a predicate's value only (E2109). A package fn is not the entry's, and a rename would have to parse calls.
- **`{job?Common}`.** It fixes `none` only. Wire names are not folder names (JOB_BILLPOSTER vs BillPoster).
- **A stored field with a default.** It goes to the wire (outputs change), and E3010 forbids user calls in a default.
- **`{f.m}`, and case or branch methods, as segments.** The element's own method can call the field's method or `match` the case. This keeps one name form and no branch ambiguity (280).
- **Several segments** (a `[String]` result, or `/` inside a `String`).
  - It would reproduce 7,270 Sovereign files rather than 6,560. But the depth difference is a legacy quirk (job weapons sit one level shallower) that a one-time move removes.
  - It would add a second segment shape to N2, E11, E22's regex and L7, and it would loosen N2's `/` refusal, which guards against path traversal.
  - Canon does not bend to a consumer's legacy shape.
- **Re-placing a file on `Set`.** A value edit would become a file move. The edit would need a static read set per method, layers would give a path per world, and the ask excludes moves.
- **A W0006 fix.** No edit op moves a file, and adding one would be a new op in `api/canon.go`, a frozen contract. DECISIONS 440 limits `--fix` to W0001. A plain `git mv` is safe because moving never changes an entry.
- **Reusing the IR's translated-fn read analysis.** It runs at stage E, only for emitted export fns, and it refuses string built-ins, comprehensions and the `match` forms placement needs (E9001).
- **Leaving the dead Undo for field templates.** It is a refused promised edit, which §0's bar fixes in v0.4.
- **Refusing the Remove with the inverse's `ErrBadValue`** (466 and 474 as written). The agent would get a value error about a value it did not write, and no way out.
- **Accepting a field segment of a type N2 never writes** (today's behaviour). Every add and every Remove of that table would fail at the edit, and the checker is where a type is judged once.

#### Code
- **FILES-CHECK** (`internal/check`, about 200 lines):
  - `filesvars.go`:
    - `recordFilesVars` creates the optional per-call memo and passes it to `filesVars`, which calls `filesMethod` before `templatePath`.
    - `scopeNames` adds the element's method names after the fields (for the E2102 hint).
    - `templatePath`: a path of two or more names whose first is a method returns `path[1]`.
    - After the path's last name, `templatePath` judges `fieldTypes(fields)` with `segmentPlaceable`, and reports `E1119` `filesField` at that name for the first type that fails. `segmentPlaceable` unwraps an optional; for a dependent type (`typeFunc`), it requires every non-broken `branchResults` entry to pass, each type function read once; otherwise it calls `placeable`.
  - New `filesmethod.go`:
    - `filesMethod(o, x, elem) bool` resolves with `c.userMethod`, records `c.info.Uses[id]`, and judges the parameters, the result and the reads.
    - `placeable(types.Type)`, shared with `segmentPlaceable`.
    - `placeReads(m, seen)` is a `syntax.Inspect` of the body, with `seen` fresh per template name.
      - On every expression, an `info.Conv` chain holding `ConvDeref` is refused.
      - A chain holding `ConvEntryToRef` skips its subtree only when `entryName(x)` holds. After `syntax.Unparen`, that is an `IdentExpr` whose `Uses` is an `ObjEntry`, or a `SelectorExpr` whose `NameUses` is an `ObjEntry` and whose receiver is a name path (`IdentExpr`s and `SelectorExpr`s only, checked by `namePathOnly`).
      - Any other converted expression is walked.
    - `identRead`: `ObjLet` and `ObjFn` are refused; `ObjEntry` is refused unless `info.Types[x]` is a ref; `ObjMethod` is entered.
    - `selectorRead`:
      - `Selection.Deref` is refused;
      - `SelBuiltinMember` named `id` or `retired` is refused on any receiver;
      - a user `SelMethod` is entered on any receiver;
      - a `NameUses` naming a let, a fn or an entry's value is refused.
    - `*syntax.LoadExpr` is refused.
  - Constants go in `constants.go`, under §22.1's 500-line rule.
- **FILES-EVAL** (`internal/eval`, about 25 lines, plus 8 lines in `internal/build`):
  - `viewmethod.go`: `func (e *Evaluator) Method(ctx context.Context, fn check.Object, self *value.Record) (value.Value, string, bool)`.
    - It returns the value, the code of the first finding the run reported (captured through `phase8` with aside bags; `""` when the run reported none), and whether the run succeeded.
    - It is a free run (`r.free`). A broken `fn` is never run.
    - `ViewMethod` resolves its name and calls it.
  - Granted `internal/build/edithost.go`: `editHost.Method`, under the analysis lock as its siblings are.
- **FILES-EDIT** (`internal/edit`, about 140 lines, plus one line in `internal/workspace`):
  - `place.go`:
    - `filesTemplate(let)` becomes `(s *Snapshot) filesTemplate(let) (fileTemplate, bool)`, where `fileTemplate{text string; methods map[string]check.Object}` and the methods come from `s.info.Uses` of each interpolation.
    - `expand` takes a `fileTemplate`.
    - `templateField` sends a one-name segment naming a method to `templateMethod`.
    - `Placer.Path` keeps its exported signature: `internal/lint/entryfiles.go:90` calls it, and FILES-EDIT may not edit lint. It builds the `fileTemplate` itself.
  - New `placemethod.go`:
    - a `methodHost` optional interface, on the pattern of IMPLEMENTATION-PLAN §4.8's `LoadMemo`;
    - `templateMethod`, which fills omitted fields with `defaultOf` and runs the method.
    - A failed run maps to:
      - `ctx.Err()` when it is set;
      - `*ValueError{Expected: pathSegment, Got: m+"()", Detail: "broken"}` when `info.Broken[fn]`;
      - otherwise `Detail` is the code, or `"budget"`.
    - A value `templateText` refuses gets `Got: m + "() = " + quoted value`.
    - A host without the capability returns the sentinel `errNoMethodHost` (never in production: `build.EditHost` has it).
  - `applyrenamekey.go`:
    - `namedBy` returns false when the old expansion fails with `ErrBadValue` (the file keeps its name), and returns any other error (a context error, `ErrInternal`) to the op.
    - `moveByTemplate` returns the new expansion's error; `ErrBadValue` refuses the Rename.
    - `renameFile` and `fileKey` update their signatures.
  - `apply.go`: `Request` gains `Draft bool`, true when the request is a Draft (V13). With it, `Apply` (`:101-112`) calls
    none of `keepLocked`, `verifiedUndo` and `undoReplayed`, leaves `Plan.Undo` nil (`undolayer.go`'s line Undo is reached
    only through `verifiedUndo`), and every `inverse` site, with the old-value literal it computes (`undoRemove`,
    `sourceLit` before `x.inverse`), is skipped, so every Undo refusal is skipped (DECISIONS 466, 474,
    480). Granted `internal/workspace/draft.go` (about 3 lines): `Changes` gains `Draft`; `Snapshot.draft` sets it;
    `Snapshot.apply` copies it into `edit.Request`.
  - The Undo refusals in `applyremove.go` that a Draft no longer meets:
    - 480's in `undoRemove` (`:172-176`): `newFileText`'s refusal of a recreated file that no import lets name its type;
    - NB2's (EDIT-DIRUNDO, which lands before FILES-EDIT, in the Remove path that computes the inverse's N4 placement through `place.go` `globPlace`);
    - the new placement check in `undoRemove`.
  - The new placement check runs before anything is written, when all of these hold:
    - the root's `let` has `@files`;
    - no `EditLayer` is set;
    - `Request.Draft` is false;
    - the old value is not held in error.

    It computes `entryPath` for the old value. `ErrBadValue` there becomes `&NotEditableError{Reason: ReasonOrder, Detail: "fix the fields its @files template reads, its methods or the template, so a re-added entry has a path"}`; any other error is returned as it is.
  - `layersite.go`: the W5 allowlist gains the new Detail, as EDIT-DIRUNDO added NB2's.
  - `testdata/parity/mismatches.txt`: the parity walk's new row, in the file's format (`<fixture>: <op> <path>: Editable <verdict>, Apply <reason>`), for example `refuse_files_remove: remove p:items.nojob: Editable editable, Apply order`. It is written with `go test ./internal/edit -run ParityWalk -update-parity` and read in review. It is a known mismatch, not a regression.
  - `undoverify.go:252`: `templateMatch` reads `.text`; its logic is unchanged.

#### Spec text
1. **GRAMMAR.md §8.2**, the sentence at `:1236-1237`, "A missing required argument, a value of the wrong kind, a value outside its closed set, or two mutually exclusive arguments is `E1119`." becomes:
> A missing required argument, a value of the wrong kind, a value outside its closed set, two mutually exclusive arguments, or a `@files` template name whose type no path segment holds, or that names a method the template cannot use (§8.4, judged by the checker), is `E1119`.
2. **GRAMMAR.md §8.3, the `@files` row**: the Arguments cell becomes:
> positional `template`; scope: `id` (the key), the entry's fields `{f}` and nested paths `{f.g}` through records, the current case of variants and a dependent field's branches (any branch's fields), and a method `{m}` of the element's record (§8.4); a variant-typed segment stands for its case's wire name; a name outside that scope, or a field no case or branch declares, is the checker's unknown-name finding at the first name outside the scope (`x` in `{id.x}` and in `{m.x}`; DECISIONS 277, 280); a segment whose type N2 cannot write is `E1119` (§8.4)
3. **GRAMMAR.md, new §8.4** (after §8.3):
> ### 8.4 `@files` segments and methods
>
> A `@files` template's path must be a function of the entry alone, so that an edit, a rename and its Undo compute the same path: a value from elsewhere goes into a field of the entry, a ref's key is written `{r}`, and the key itself is `{id}`. Each segment's type is one API.md N2 writes: an enum, a `ref`, a variant, an integer, `Bool` or `String` (aliases and refinements followed). A template name that is not `id` and names no field of the element type may name a **method** of the element's record (of a variant element, a method of the variant, never one case's): `{m}` stands for `self.m()` and is one path segment, which nothing follows. The checker records it as it records a field's name, so `canon rename` rewrites it (API.md E33). Judged at the name, as `E1119`:
> - `filesField`: a field segment's type, the last field of its path, any branch of a dependent field counting (DECISIONS 280), is not one N2 writes; an optional of one is accepted, its `none` being refused when an edit meets it (API.md N2); the way out is a method that returns the segment's text, or a field of a type N2 writes;
> - `filesParams`: the method takes a parameter besides `self`, defaulted or not;
> - `filesResult`: its result is not one N2 writes, or is optional;
> - `filesRead`: it reads more than its entry. Its body, and the body of each user method it calls on a value not reached through a `ref` (a method of `self`, or of a field's record or variant), transitively, may read only `self` and the values built from it (fields, the record's parameters, elements, cases, built-in members), their own parameters and locals, constants, enum members, variant cases, types, built-in functions and methods, and an entry named where a `ref` is expected (`self.shop == bank`, `self.isSame(shops.bank)`: an identifier or a name path, no call, index or operator), which reads none of its value; any other expression converted to a `ref` is read as written. Refused: a `let`; an entry's value; a function; `load`; the built-in `id` or `retired` of any value (TYPES.md §10.1; `{id}` writes the key); a field or method reached through a `ref`; and a `ref` used where its record is expected (an implicit dereference, TYPES.md §10.1: a shorthand `.f` over refs, or `== shops.bank`, where `== bank` compares the key). The finding names the first such read a walk in source order meets, a called method's body entered at the call, each method once.
>
> A broken method (TYPES.md §1) adds no finding: its own already fails the check. As for an unknown name, the finding breaks the `let` (DECISIONS 277). A method of another package's record is judged the same, at this template (DECISIONS D-FILESMETHOD).
4. **GRAMMAR.md §12**, the E1119 row (`:1425`): "wrong argument kind, value, missing or exclusive arguments" becomes:
> wrong argument kind, value, missing or exclusive arguments; a `@files` segment whose type no path holds, or a template's method that takes parameters, returns such a type, or reads more than its entry (§8.4)
5. **API.md N2** (`spec/API.md:1632-1637`) becomes:
> - **N2.** The template of `@files("items/{itemKind1}/{id}.canon")` is expanded with the new entry's value: `{id}` is the key; `{f}` and `{f.g}` are fields (nested through records and the current case of variants, and through a dependent field's current branch); `{m}` is a method of the entry's record (GRAMMAR.md §8.4), run on the entry, each field it leaves out at its default (E6), as a run that spends no budget and stops alone at a count the size of the budget (EVALUATION.md §12.2). A value is written as: enum → wire value; ref → key; variant → case wire name; integer → decimal; `Bool` → `true`/`false`; `String` → itself (the checker refuses a segment of any other type, GRAMMAR.md §8.4). A `none` value, a string that is empty or contains `/`, `\`, a control character, or starts with `.` (it would name a hidden path, which the journal refuses, §10.3), is `ErrBadValue`, a method's value naming the method as `Got` (`<m>() = "<value>"`); so is a method's run that reports a finding or reaches that count, a `*ValueError` whose `Got` is `<m>()` and whose `Detail` names the first finding's code, or `budget`; and a broken method's, never run, whose `Detail` is `broken`. A cancelled run returns the context's error. For E11, a run that fails on the old entry means the file is not at its template path and keeps its name (DECISIONS 256); a run that fails on the renamed entry refuses the `Rename` with `ErrBadValue`. An edit moves or places a file only as N1 and E11 say: an edit that changes a field a template reads, directly or through a method, moves no file (DECISIONS 256, D-FILESMETHOD). A `Remove` made without an `EditLayer` of an entry or keyed-list element of a `let` with `@files`, whose old value this template cannot place (its Undo would re-add it, E23), is `ErrNotEditable` `order`, before anything is written, with `AllowErrors` or without, not the inverse's `ErrBadValue` (amends DECISIONS 466, 474), unless its old value is held in error (E22). The refusal depends on the entry's value, so `Editable`, which judges a path, does not give it. A Draft (V13) is not refused by it (DECISIONS 474, D-FILESMETHOD).
6. **API.md W5**, after NB2's insertion ("…for a `Remove` of a `load.dir` element its Undo could not place (N4)") insert:
> ; "fix the fields its @files template reads, its methods or the template, so a re-added entry has a path" for a `Remove` of an entry its Undo could not place (N2)
7. **API.md §7.2, the `order` reason row** (`:957`): "`Insert` or `Move` in a collection whose order comes from file paths (`load.dir`, entry files), and a `Set` of such a whole collection" becomes:
> `Insert` or `Move` in a collection whose order comes from file paths (`load.dir`, entry files), a `Set` of such a whole collection, and a `Remove` whose Undo N2 or N4 could not place (D-JSONREPAIR2, D-FILESMETHOD)
8. **API.md E22** (`:1339-1340`): "whatever its templated fields" becomes "whatever its templated fields and the methods its template names give".
9. **API.md E33** (`:1483`): "`{f}` variables of `@files` templates" becomes "`{f}` variables and `{m}` method names of `@files` templates (GRAMMAR.md §8.4)".
10. **API.md L7** (`:812`): "(N2's `ErrBadValue`)" becomes "(N2's `ErrBadValue`, a method's failed run included)".
11. **SPEC.md §4.3** (`:505-511`): after "variants their case's wire name." insert:
> A name may also be a method of the entry's record that reads only the entry, one segment each (`@files("entries/{jobFolder}/{kindFolder}/{id}.canon")`); a segment of any other type (a `Float`, a record, a list) is refused (GRAMMAR.md §8.4).
12. **EVALUATION.md §12.2**, the "Not on these counters" sentence: after "phase 8's verification, which spend nothing (§2.1);" insert:
> the method a `@files` template names, run by an edit or `canon lint` (API.md N2), which spends nothing, each run stopping alone, with no `E4401`, at a count the size of the budget;
13. **IMPLEMENTATION-PLAN §4.7**:
    - `:700`: "`emit … values:` names and the `{f}` variables of `@files` templates are in `Uses`" becomes "`emit … values:` names, the `{f}` variables and the `{m}` method names of `@files` templates are in `Uses`".
    - `:704`: the citation "(DECISIONS 275)" that closes that sentence becomes "(DECISIONS 275, D-FILESMETHOD)".
    - This is additive under §4's review rule.
14. **GUIDE** (with GUIDE, §22.4):
    - `data.md:73`: append "A segment may name a method of the record that reads only the entry (`{jobFolder}`), for a folder no field holds; write it as a plain method, not `export fn`, so no generated code changes."
    - `cli.md:201`: "`@files` variables" becomes "`@files` variables and methods".
15. **DECISIONS 273**, in-place note:
> (Amended <date>: "whatever its templated fields" includes what the methods its template names return, D-FILESMETHOD.)
16. **DECISIONS 466**, in-place note:
> (Amended <date>: a `Remove` whose inverse N2 cannot place is refused before anything is written as `ErrNotEditable` `order` with a way out, not with the inverse's `ErrBadValue`, D-FILESMETHOD.)
17. **DECISIONS 474**, in-place note:
> (Amended <date>: a `Remove` whose inverse N2 refuses is refused `ErrNotEditable` `order` with a way out, not with that refusal (`ErrBadValue`), with `AllowErrors` or without; a Draft is still never refused for its Undo, now for every Undo refusal made while the edit is applied too, D-FILESMETHOD.)

#### DECISIONS text
> D-FILESMETHOD. **A `@files` segment may name a method of the entry, which reads only the entry; every segment's type is one a path holds; a `Remove` whose Undo its template could not place is refused (GRAMMAR.md §8.2, §8.3, §8.4, §12; API.md N2, W5, §7.2, E22, E33, L7; EVALUATION.md §12.2; SPEC §4.3; IMPLEMENTATION-PLAN §4.7; ERRORS.md E1119; follows 256, 275, 277, 280, 305; amends 273, 466, 474).** In a `@files` template, a name that is not `id` and names no field of the element may name a method of the element's record (a variant's own method for a variant element): `{m}` is `self.m()`, one segment, recorded as a field's name is, so `canon rename` rewrites it. A template's path must be a function of the entry alone so that an edit, a rename and its Undo compute the same path; a value from elsewhere goes into a field of the entry, a ref's key is written `{r}`, and the key itself is `{id}`. Every segment's type is one N2 writes (an enum, a `ref`, a variant, an integer, `Bool` or `String`): a field segment's, any branch of a dependent field counting, optional allowed, else `E1119` `filesField`; a method's result, never optional, else `filesResult`. The method takes no parameter besides `self` (`filesParams`) and reads only its entry (`filesRead`): its body and the bodies of the user methods it calls on values not reached through a ref read `self` and the values built from it, their own parameters and locals, constants, members, cases, types, built-ins, and entries named (an identifier or a name path) where a ref is expected (their key, not their value); never a `let`, an entry's value, a function, `load`, the built-in `id` or `retired` of any value, a field or method reached through a `ref`, or a `ref` used where its record is expected; any other expression converted to a ref is read as written. An edit runs it where N2 places a file, where E11 renames one, and where a `Remove` checks its Undo, on the entry with its defaults, as a run that spends no budget and stops alone at the budget's size; a failed run is `ErrBadValue` (a broken method's `Detail` is `broken`), a cancelled one the context's error. For E11, a run that fails on the old entry means the file is not at its template path and keeps its name (256); a run that fails on the renamed entry refuses the `Rename` with `ErrBadValue`. No `Set` moves a file, whatever the template reads; `canon lint` reports the entry off its path (W0006). A `Remove` made without an edit layer of an entry whose old value its `@files` template cannot place, a field template's `none` included, is refused before anything is written with `ErrNotEditable` `order` and the way out "fix the fields its @files template reads, its methods or the template, so a re-added entry has a path", unless the old value is held in error, as D-JSONREPAIR2's `load.dir` Remove; a `Remove` whose inverse N2 refuses is refused `order` with a way out, not with the inverse's `ErrBadValue` (amends 466, 474). The refusal is `Apply`'s alone (it depends on the value; `Editable` judges a path). A Draft builds no Undo, so neither this check nor any other Undo refusal made while the edit is applied (480's, D-JSONREPAIR2's, 466's replay) refuses it, as V13 and 474 promised and the Apply-time refusals did not honour (466, 474, 480). Decided out: `{fn(it)}` (a second expression language in a string; `it` means a predicate's value), `{job?Common}` (covers `none`, not a legacy name), a stored field (it reaches the wire), a field's or a case's method as a segment, a result of several segments or a `String` with `/` (Sovereign's 710 job weapons one level shallower are a legacy quirk a one-time move removes; a variable depth would add a second segment shape to N2, E11, E22 and L7, and loosen N2's `/` refusal), re-placing a file on `Set`, a `W0006` fix (no edit op moves a file), refusing the `Remove` with the inverse's `ErrBadValue` (a value error about a value the agent did not write, with no way out), and accepting a field segment N2 never writes (every edit of that table would fail at the edit). Reason: Sovereign's handoff of 2026-11-13 §4: `canon edit` added items flat beside 7,277 nested files, and N2's `none` refusal left no field template that places an item without a job; three methods (`jobFolder`, `kindFolder`, `subFolder`) place 6,560 of the 7,277 files where they are, and new items with or without a job beside them; and the planning probes found that a `Remove` of an entry whose template field is `none` applied and returned an Undo its own `AddEntry` refused, that a `Float` field template passed `canon check`, and that a Draft `Remove` was refused for its Undo (ADR-0027 §26.2).

#### ERRORS.md (applied by S2 if it has not run; else the orchestrator writes the rows and runs diaggen in FILES-CHECK's commit)
- In the codes table, E1119's Meaning becomes: "an annotation argument of the wrong kind or value, missing, or exclusive with another (the checker judges a `@files` template's segment types and methods, GRAMMAR.md §8.4, DECISIONS D-FILESMETHOD)".
- Message rows, appended after `codes`:

| Code | Variant | Args | Template |
|---|---|---|---|
| E1119 | filesField | field:Name, typ:Type | `@files: {field} is {typ}; a template segment is an enum, a ref, a variant, an integer, a Bool or a String, or an optional of one: name a method that returns its text, or use an enum, integer or String field` |
| E1119 | filesParams | method:Name | `@files: {method} takes parameters; a template names a method that takes none besides self: move the value into a field of the entry` |
| E1119 | filesResult | method:Name, typ:Type | `@files: {method} returns {typ}; a template's method returns an enum, a ref, a variant, an integer, a Bool or a String, never an optional` |
| E1119 | filesRead | method:Name, read:Expr, at:Loc | `@files: {method} reads {read} at {at}; a template's path is a function of the entry alone: put that value in a field of the entry, write a ref's key as {{r}} and the key as {{id}}` |

#### Tests (all fail first on unchanged files unless marked as a pin)
Fixture numbers: `E1119_1..3` exist in `internal/syntax`'s findings, but the names are free in `internal/check`'s, where `E1118_1` is the precedent for a syntax code the checker judges. The next free E2102 fixture is `E2102_29`.
- **FILES-CHECK**
  - `internal/check/testdata/findings/E1119_1.txtar` (GRAMMAR §8.4 `filesParams`; DECISIONS D-FILESMETHOD): a method with a parameter, and one with a defaulted parameter. Today: E2102.
  - `E1119_2.txtar` (`filesResult`): results `Float`, `String?`, a record, `[String]`.
  - `E1119_3.txtar` (`filesRead`), one let per case so each finding stands alone:
    - a `let`;
    - an entry's value (`shops.bank.town`);
    - a package `fn`;
    - `load`;
    - `self.id` and `self.retired`;
    - `let s = self; s.id` and `let s = self; s.retired`;
    - `self.keyOf(self)` with `fn keyOf(self, x: Item) -> String { return x.id }`;
    - a field through a `ref` (`shop!.town`);
    - an implicit dereference: `townOf(self.stores[0])` with `townOf(self, s: Shop)`;
    - a shorthand over refs: `self.stores.map(.town)`;
    - `self.stores[0] == shops.bank`;
    - a let behind a ref conversion: `self.isSame(favorite)`, with `let favorite: Shop = shops.bank` and `isSame(self, r: ref shops)`;
    - a conditional behind one: `self.isSame(if shops.bank.town == "Flaris" { shops.vault } else { shops.bank })`;
    - a call behind one: `self.isSame(self.pickShop())`, with `fn pickShop(self) -> Shop { return shops.bank }`;
    - a field's record method that reads a let (`self.part.leaky()`);
    - a read reached through a called self method (`at` naming the inner line);
    - mutual recursion: `mutA` calls `mutB`, `mutB` calls `mutA` and reads a let, and `{mutA}` and `{mutB}` are each reported;
    - a method of an imported package's record (the finding at the template).
  - `E1119_4.txtar` (`filesField`; DECISIONS 280), one let per case: `Float`, `Float32`, `Duration`, a record, `[String]`, `{String: Int}`, `Float?`, a dependent field whose branches are records (`{dep}` with `Pick(k)`), and a nested `{part.w}` (`Float`). Today all are accepted (probe `floatfield/`).
  - `internal/check/testdata/accept/files_method.txtar`, which must report nothing:
    - fields and nested paths;
    - record parameters;
    - another package's constant;
    - enum `.name`, slices, `lower`/`upper`, and `match` over an optional enum;
    - a comprehension over a list field;
    - a called self method with a parameter;
    - a field's record method (`self.part.label()`);
    - a non-ref shorthand (`self.parts.map(.name)`);
    - `ref == none`, `self.stores[0] == bank`, and `self.isSame(shops.bank)` with a `ref shops` parameter;
    - method results of type enum, ref, variant, `Int32(0..)`, `Bool`, `String` and a `String` alias;
    - field segments of type optional enum, variant, optional `ref`, `String`, `Int32`, `Bool`, a nested `{part.name}`, and `{dep.x}` through the branches.
  - `E2102_29.txtar`: `{m.x}` reports at `x`, and `{jobFoldr}`'s hint is `jobFolder`.
  - `info` test `TestFilesMethodOccurrence`: `Uses` holds the method, and `Program.Occurrences(method)` lists the template span (`OccFilesVar`).
- **FILES-EVAL**
  - `internal/eval` `TestMethodRunsFree` (API N2, EVALUATION §12.2):
    - the value is returned, and the package counter is unchanged;
    - with a budget of 50 and a method needing 100 steps, the call fails, the bags hold no `E4401`, and code `""` comes back;
    - a slice out of range returns `E4002`;
    - a broken method is not run.
- **FILES-EDIT**
  - `internal/edit/testdata/edits/entry_files_method.txtar` (API N1, N2, N3, N5, E11, N8, N6): template `entries/{jobFolder}/{kindFolder}/{id}.canon`. The ops are an addEntry with a job, an addEntry without one (defaults), a rename of a templated entry, a `set` of `job` (modified, not moved), and a remove of an off-path entry. Today the base is broken by E2102.
  - `refuse_files_method_run.txtar` (N2): a method slicing a short, key-independent string gives `"error": "op 1: … got m(): … E4002"`, and nothing is written.
  - `rename_files_method.txtar` (E33, E35, E11, N2):
    - `RenameName` of the method rewrites `{m}`; of a read field, it rewrites the method body and the entries;
    - on a keyed list with `prefix` = `name[0..3]`, `Rename` `xy` → `xyzw` applies and the file keeps its name (the old run fails), and `Rename` `abcd` → `ab` is `ErrBadValue` with nothing written (the new run fails).
  - `refuse_files_remove.txtar` (N2, W5, §7.2 `order`). Each case below is `ErrNotEditable` `order`, Detail "fix the fields its @files template reads, its methods or the template, so a re-added entry has a path", with nothing written, with `AllowErrors` and without:
    - template `entries/{job}/{id}.canon`: a `Remove` of an entry whose `job` is none. This fails first: probe `nonejob/` applies it on main.
    - a method template whose run fails.

    An entry held in error still removes. The parity walk's row for this fixture is added to `testdata/parity/mismatches.txt` (see Code).
  - New `api/edit_files_method_test.go` (E22, N2, W5, V13):
    - `TestFilesMethodUndo`: the add's Undo restores the base revision byte for byte; a remove's Undo recreates the entry at the template path, and `Check` is clean.
    - `TestFilesRemoveFollowed`: the way out is followed, then the `Remove` applies and so does its Undo. This is the Followed pin of the W5 allowlist, as NB2's is. Three cases:
      - setting the `none` field;
      - fixing a method that fails whatever the fields hold;
      - with `AllowErrors`, fixing a broken method's declaration.
    - `TestFilesRemoveDraft` (V13; DECISIONS 474): `Project.Evaluate` with `Draft: [Remove]` of the `none` entry is not refused.
    - `TestDraftTypedRemoveNotRefused` (V13; DECISIONS 474, 480): `typedFilesFS`'s shape (an entry file of `e` holding `d.RB { x: 1 }`). `Project.Evaluate` with `Draft: [Remove("e:et.one")]` is not refused, while `Edit` with the same op still is (480). This fails first on main (probe).
    - `TestDraftLayerReplayNotRefused` (V13; DECISIONS 466, 474): a Draft under an active layer whose Undo `undoReplayed` would refuse is not refused, and its `Plan.Undo` is nil; the same op through `Edit` is still refused. It fails first on main if the builder can build a shape where `undoReplayed` refuses a draft; if none exists, the unit stops and the orchestrator decides (a pin, §0).
    - `TestDraftDirRemoveNotRefused` (V13; DECISIONS 474; D-JSONREPAIR2): NB2's shape (a valued `load.dir("ts/**/*.json")` without `@files`). A Draft `Remove` is not refused, while `Edit` still is. This fails first on the tree EDIT-DIRUNDO leaves.
    - `TestFilesMethodFailures`: a cancelled context returns `context.Canceled`; with `AllowErrors`, a broken method gives `ErrBadValue` with Detail `broken`.
  - Pin: `internal/edit` `TestTemplateMatchMethodSegment` (E22): `{m}` matches one segment. Prove it can fail by narrowing `templateSegment`.
  - Granted `internal/lint/testdata/findings/W0006_4.txtar` (L7): on-path entries are silent; one off-path entry is named with the method's path; an entry whose run fails is not judged. Today an E2102-broken let gives no W0006.

#### Units
| Unit | Packages and files (exclusive) | Tier | Size | After |
|---|---|---|---|---|
| FILES-CHECK | `internal/check` (`filesvars.go`, new `filesmethod.go`, `constants.go`, the new fixtures and info test) | opus (checker semantics) | S-M | CHK-COLLOUT (end of the check queue); E1119's rows (S2 or this commit's diaggen) |
| FILES-EVAL | `internal/eval` (`viewmethod.go` and its test); granted `internal/build/edithost.go` (`editHost.Method`) | opus (evaluator free runs) | XS | EVAL-OPENRANGE (end of the eval queue) |
| FILES-EDIT | `internal/edit` (`place.go`, new `placemethod.go`, `apply.go` (`Request.Draft`), `applyrenamekey.go`, `applyremove.go` (no inverse built under `Request.Draft`), `layersite.go`, `undoverify.go`, edit txtars, `testdata/parity/mismatches.txt`, internal test); granted `internal/workspace/draft.go` (about 3 lines: `Changes.Draft`), new `api/edit_files_method_test.go` and `internal/lint/testdata/findings/W0006_4.txtar` | opus (edit semantics) | S-M | FILES-CHECK, FILES-EVAL, and the edit queue's last unit (EVAL-ENTRYSPAN's granted files), so after EDIT-DIRUNDO's NB2 |

Before FILES-EDIT lands, the Editable/Apply parity walk (`apply_parity_walk_test.go`) runs again. Its only new row is `refuse_files_remove`'s, which is read and recorded as a known mismatch. Any other new parity row, or any existing edit golden that changes, stops the unit (§0).

#### Forecast
- About 360 lines of code and 640 of tests.
- The edit and lint benches are unchanged unless a template names a method; then each placement costs one free run (µs).
- A `Remove` from a `@files` table now computes its Undo's path: one template expansion, plus one method run per method segment.
- Drafts stop being refused for their Undo (480's and NB2's refusals included). This is a fix that no existing test pins against.
- No existing template is refused by `filesField`: 0 of the 3 in the examples, 0 among the 22 fixture files that hold one (with the prototype, the check, lint, edit, golden and api tests all pass), and 0 of Resource's 4.
- Questions to expect in review:
  - "Why not `{folder(it)}`, as asked?" See the alternatives.
  - "Why break the let on E1119?" It is the same as E2102 at a template (277).
  - "Is placement layer-dependent?" Only as fields already are; that is owed.
  - "Why refuse a Remove, and why `order`?" Its Undo would be refused (474), and the way out makes it pass, which the inverse's `ErrBadValue` would not say (amends 466 and 474).
  - "Why are optional fields accepted when optional results are refused?" A field's `none` is data an agent can set; a method's optional result is a type that admits no path.

#### Gaps the research left, with this ADR's answers
1. Variant elements: table elements are records (E3013). Keyed lists of variants are not probed; the rule covers a variant-level method.
2. A method that reads the record's parameters at AddEntry relies on the decoder's binding [reading, unprobed]. A failed run is `ErrBadValue`.
3. A keyed list whose method reads the key field: E11's `renamed(rec)` sets the new key before the new path is expanded (probe `keyed/`).
4. Incremental re-check: only entries and annotated lets are re-checked incrementally (`recheck.go` `plan`). A method body change forces a full check, which judges again; an entry-only edit keeps the let's verdict [reading]. Any memo is per `recordFilesVars` call, so nothing needs renewing.
5. Recursion among methods: the judgement walk visits each method once per template name, and the run is capped.
6. An `export` placement method is not refused, but it puts a stored result in emits; the guide says to write a plain method.
7. E11 under active layers instantiates on the layered value (the existing field behaviour). It is owed in `meta/state.md`, and is not a §0 bug, since the file only keeps its name.
8. E11 expands the new path before rewriting refs: owed in §24.
9. `canon convert`, when built, places through the same `Placer`.

#### Frozen contracts
- `api/canon.go`: no change, and no new `Err*` reason. `ErrBadValue` and `ErrNotEditable` `order` cover the refusals.
- IMPLEMENTATION-PLAN §4.7: one additive Info sentence (as DECISIONS 275).
- §4.8: `Evaluator.Method` is additive. `ViewMethod`, its precedent, is not listed there either. The edit host's capability is optional, as `LoadMemo` is.
- `wire.Host` is unchanged.
- `edit.Placer.Path` keeps its signature.
- `edit.Request` (`internal/edit/apply.go`, not a §4 contract) gains `Draft`.

#### Sovereign impact
- **Resource edit** in `items/item.canon`:
  - `@files("entries/{id}.canon")` becomes `@files("entries/{jobFolder}/{kindFolder}/{subFolder}/{id}.canon")`, and the let's doc comment is updated.
  - Inside `record Item`, the probed text, accepted under this section's rules:
    ```
    fn jobFolder(self) -> String {
      return match job {
        none => "Common"
        JOB_BILLPOSTER => "BillPoster"
        JOB_PSYCHIKEEPER => "PsychiKeeper"
        JOB_RINGMASTER => "RingMaster"
        _ => folderWord(job.name[4..])
      }
    }
    fn kindFolder(self) -> String { return folderWord(kind1.name[4..]) }
    fn subFolder(self) -> String { return folderWord(kind3.name[4..]) }
    fn folderWord(self, word: String) -> String { return word[0..1].upper() + word[1..].lower() }
    ```
    `job!` in the `_` arm draws W3401, so write `job`. These are plain methods, so generated code is unchanged.
  - The project needs `canon: "0.2"` anyway (§21).
- **Matches.** 6,560 of 7,277 files are at their rule path. W0006 reports the other 717:
  - the 710 job weapons in `<Job>/Weapon/`, which the rule puts in `<Job>/Weapon/<Kind3>/`;
  - 7 legacy misfilings: 5 in `Common/System/Cardtitle` with `IK1_GENERAL`, one `IK3_SCROLL` in `Artifact`, and one `IK3_BINDS` in `Scroll`.
- **One-time move (optional, Sovereign's call).** `git mv` the 717 files, with targets computed by the same rule; `/var/tmp/canon-040-plan/P12/rules.awk` over `fields.tsv` gives each one. Moving never changes an entry, so `canon check` and every output stay byte-identical. Without the move, W0006 stays advisory.
- New items then land, for example, in `entries/BillPoster/Weapon/Knucklehammer/` and `entries/Common/Armor/Hat/`.
- **The new refusals do not touch Sovereign.**
  - Its three methods read only enum fields and never fail.
  - Its four templates' segments are `{id}`, `{tab}` (enum `Family`) and `{domain}` (enum `Domain`), all accepted by `filesField`.
  - Its `{id}` templates always place.

#### Not verified by the research (each unit's failing-first test settles it, §0)
- E22's verification under a request that actually verifies, with a method segment. This is a reading of the string regex (pinned above).
- Record-parameter reads at AddEntry, E11 under active layers, and variant elements: none probed.
- Not prototyped: the up-front Remove refusal, the `Request.Draft` flag and its reading by 480's and NB2's refusals, the Detail texts, and the cancelled-context and broken-method paths. What was probed: the bug the refusal fixes, on main (`nonejob/`) and on the prototype (`keyed/`), and the Draft breach, on main.
- `filesField` was prototyped and passed every repository test. Resource's four templates were judged by reading their field types; the prototype was not run on Resource.
- Lint timings are two samples each and include prototype overhead.
- No field `RenameName` ran on Resource: the dry-run edit already peaked at 2.95 GB under the 3 GB cap. Field and method renames were probed on the synthetic project only.
- The E1119 message rows were not generated; the prototype used `E1119` `value` as a stand-in.

Research artifacts: `/var/tmp/canon-040-plan/P12/`, holding:
- `prototype.diff` (298 lines);
- the synthetic projects `syn/`, `alias2/`, `hide2/`, `keyed/`, `nonejob/`, `floatfield/`, `fieldtypes/`;
- the Sovereign copy `proj/`;
- `fields.tsv` and `rules.awk`, which give each of the 717 off-path files its rule path;
- the request JSONs.

### 26.3 How §26 joins the run

The run reads §22's tables. §26's units are written into them, and this list only says where:
- **§1's table:** rows 21 (D-CPPDEFINESONLY, 569) and 22 (D-FILESMETHOD, 570). The "Amended items" paragraph gains 273, 323, 356, 413, 429, 442, 466 and 474 (D-CPPDEFINESONLY follows 403).
- **§22.2, S1:** the range is 517-570, and §26's "Spec text" blocks are applied with §3-§21's. Held back: IMPLEMENTATION-PLAN §4.5's `Mode` comment goes to IR-CPPDEFINESONLY's commit (a frozen-contract line). The GUIDE lines go to GUIDE.
- **§22.2, S2:** applies §26.1's and §26.2's ERRORS.md rows with the others, in one diaggen.
- **§22.2's package queues:**
  - `internal/check` ends … → CHK-COLLOUT → FILES-CHECK → CHECK-DEFINESMODE.
  - `internal/ir` (both queues drained) → IR-CPPDEFINESONLY, which lands with CHECK-DEFINESMODE.
  - `internal/eval` ends … → EVAL-OPENRANGE → FILES-EVAL.
  - `internal/edit` ends … → (EVAL-ENTRYSPAN's granted files) → FILES-EDIT.
  - `internal/gen/cpp` ends … → CPP-TEMPLATES → CPP-DEFINESMODE.
  - `internal/conform` ends … → CNF-EDGES → CNF-DEFINESMODE.
  - `internal/build` gains, by file, BUILD-DEFINESMODE (`crossroots.go`, `strays.go`, `strays_test.go`, `W8030_1.txtar`) and FILES-EVAL's `edithost.go`.
  - `examples` gains EX-DEFINESONLY.
- **§22.2's wave plan:** a wave G2 between G and H holds FILES-CHECK, FILES-EVAL, FILES-EDIT, CHECK-DEFINESMODE + IR-CPPDEFINESONLY, CPP-DEFINESMODE, CNF-DEFINESMODE, BUILD-DEFINESMODE and EX-DEFINESONLY. The defines chain runs beside the formulas' tail, and GUIDE waits for both (§22.2's G2).
- **§22.4:** GUIDE writes §26.1's `emit.md` row (Spec text 17) and §26.2's `data.md` and `cli.md` lines (Spec text 14). `errors.md` gains the new variants.
- **§22.6:** nine more delegations, about 10-14 hours of agent time, and up to a day of wall time.
- **`meta/plan.md` and `meta/state.md`:** their "517-568" becomes "517-570" and each gains a §26 line, in this ADR's commit.
- **§23 step 5:** a second dry-run copy carries §26's Sovereign edits on top of `RD_PATCH`. `RD_PATCH` itself does not change: both edits are Sovereign's choice.
- **§23 step 11:** the reply gives both edits and answers asks 2 and 3 (§26's table).
- **§24:** gains §26.1's gap 2 and §26.2's gaps 7 and 8.
- **§25:** gains §26.4's lines.

### 26.4 Consequences

- **New surface:**
  - `emit cpp { mode: defines }` (C++ only);
  - an `@files` segment `{m}` naming a method of the entry;
  - new variants `E8004` `definesOnly`, `E8005` `foreignDefinesOnly`, `E8009` `definesOption` and `definesEmpty`, and `E1119` `filesParams`, `filesResult`, `filesRead` and `filesField`.
- **Breaking:** nothing Sovereign must change. Both features are opt-in. A `@files` segment whose type no path holds is
  now `E1119` `filesField` (0 in Resource). A `Remove` whose Undo its template could not place is refused up front, and
  a draft is no longer refused for its Undo (474). A runtime header that no emit writes is now `W8030`/`E8029` in any directory the stray scan examines, whether or not the build writes into it (356 amended). Resource has 0 such files [probe].
- **Frozen contracts** (§4's review rule, this ADR as the approval):
  - §4.5: `ir.Mode` gains `ModeDefines`, appended so existing values keep their numbers;
  - §4.7: `check.Info.Uses` records a template's `{m}` (additive);
  - `api/canon.go` is untouched, and no `Err*` reason is added.
- **Sovereign:**
  - a `Remove` whose Undo its `@files` template could not place is now refused up front (`ErrNotEditable` `order`); Sovereign's templates always place;
  - two emits change and four generated files (4,265 lines) are deleted once; the defines headers stay byte-identical [probe];
  - `items/item.canon` changes its template and gains three plain methods, so new items land in the tree's folders;
  - 6,560 of 7,277 files already sit at their rule path, and the other 717 are an optional one-time move [probe].
