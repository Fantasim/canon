# Adjudication 2 (orchestrator, 2026-12-01): after wave 2 (P2 C++, P3 Go, P4 TS, P5 trust, P10 speed and run)

Binds with ADJUDICATION-1 (A1-A21). Where a report contradicts a ruling, the ruling wins; where two reports disagree
and no ruling settles it, the assembler STOPS on that point and lists it in its notes.

B1. **Go and C++ read a binary file whole and eagerly; only TypeScript is lazy** (P2 D1-D2, P3 §1). `Open` validates
    the head and every chunk in order, materialises every row, resolves refs, and returns an immutable container whose
    getters cannot fail. The container keeps no byte of the input (the caller may free it once `Open` returns); C++
    never maps a file. This amends P7's R3 (lazy rows), R5 (lifetime: bytes kept) and R6 for Go and C++: R3/R5 as P7
    wrote them hold for TypeScript only. It departs from the roadmap's "C++ reads a loaded or mapped buffer ... lazily
    per row": flagged for Louis, default eager. Reason: a lazy getter would turn a refinement narrowed under an
    unchanged `$schema` (FINGERPRINT §5) into a failure inside a getter; eager costs 2-3 ms for the largest real table.

B2. **Record layout** (P2 D-OPTSTORE, P3 D-GOLAYOUT): presence bits by construction, in every mode, API unchanged.
    C++ strings stay `std::string` (P2 D-CPPSTRINGS; flagged for Louis, default no views). **Views of baked data are
    out** (P2 D-BAKEDVIEWS) with P2's measured trigger.

B3. **Thresholds (D-BINBENCH), final:**
    - B1 file bytes ≤ 0.10 × the JSON text of the same value (bench's Item-shaped table).
    - B2 open + read every field: C++ and Go ≤ 0.10 × the `types`-mode JSON parse; TS ≤ 0.10 × `parse<V>` and
      ≤ 0.5 × (`JSON.parse` + `decode<V>`).
    - B3 one row by id: **TypeScript only**: ≤ 5 ms at 1× (head plus one chunk, bytes in memory), and at 100×
      "open + one row ≤ 1.2 × (100 × open at 1× + one row at 1×)" (P4 D10: the head check is O(rows)).
      **C++ and Go**: "Open of the file in memory plus one row by id ≤ 0.02 × the JSON parse" (P2, P3).
    - B4 allocations (C++ `operator new` count, Go mallocs) ≤ 0.05 × the JSON parse's; not applicable to TS.
    - B5 peak memory growth ≤ 0.25 × the JSON parse's in C++ and Go; TS ≤ 0.6, measured at 10× (P4 D10).
    - B6 bytes kept per row: C++ ≤ 0.75, Go ≤ 0.5, TS ≤ 0.5 all-in (the file and, for JSON, the JSON text its rows
      retain, counted; `mem.mjs`'s method).
    - B7 linearity: 100× ≤ 12 × the 10× values (CPU and memory); the 100× run fits a 3 GB cap.
    - B8 build: `canon build` with the binary emit ≤ 1.25 × CPU and ≤ 1.10 × peak RSS of the same build with
      `emit json` of the same values; and (P10) the binary emit phase ≤ 1.5 × the JSON emit phase of the same values.
    "The JSON parse" is the `types`-mode `Parse`/`Decode` of the same value's JSON text, same run, CPU time, min of 5.

B4. **P5's total check order supersedes P1's BIN-24** (P5 §7: the numbered order, schema before kind), and P5's
    amendments R-1..R-6 and the dump amendments apply to BINARY.md. **`E8154`'s variants are P5's list** (one text
    per rule; `canon decode` reports the reader's variant; P7's `noValue` stays; P7's `invalid` and `chunk` and the
    readers' proposed texts in P2/P3/P4 are replaced by P5's). One source: ERRORS.md rows; runtime literals checked by
    `diaggen -runtime`. P1's FuzzDecode property becomes "re-encode from the decoded value equals the input".

B5. **Dependent arms** (P1 D-BINDEP, P5 D-BINDEPTAG): the binary tag decides the arm; binary readers hold no DECISIONS
    350 key→branch table; a discriminant inside the same record is compared with the tag at the record's end.
    `types`-mode decoders keep 350's tables (CODEGEN §5.13: regenerated with their sources). The 0.4.0 data-loader bug
    P5 reproduced (silent wrong arm) is fixed by this plus A7; no 0.4.x patch (flagged for Louis, default none).

B6. **One unit for the exponential optional-Bool match**: P9b's IR-ARMONCE and D-ARMONCE; P10's IR-OPTBOOLMATCH and
    D-OPTBOOLONCE are the same bug and are folded into it (keep any measurement or test P10 adds).

B7. **CPP-RUNTIMEFIX** (P9b) keeps only its min/max half; its `ParseDataFile` half is moot because CPP-BINREAD deletes
    that function (P2 §16). It lands before the binary runtime unit; one stamp move per landing group.

B8. **Runtime files**: C++ `canon_runtime_bin.h` (P2), Go `rt/bin.go` written only by `data` emits (P3), TS helpers
    per P4. `canon_runtime_json.h` in `types` mode only.

B9. **TS API** is P4's (`open<V>`, `attach`, `load(fetchRange, keys?)`, `canonFetchHead`, 65,536-byte first request).
    P4's Bug 1 (`/*#__PURE__*/` on `Object.keys`) goes to the coded-id TS unit.

B10. **Speed** (P10 part A): IR-FAMILYSCAN, CPP-STDSCAN, VIEWS-DEFINEINDEX, GATE-CXXCONC, GATE-LAYOUT are in, each
    proven equivalent; everything else stays parked. The on-disk cache stays parked (scale bench still linear).

B11. **Questions for Louis** are collected by the orchestrator from every report's "For Louis"; assemblers keep each
    one-line pointer "(flagged for Louis, default as written)" and never block on it.

B12. Section numbers of ADR-0028 are fixed in `ASSEMBLY.md`; a report's "P7's decision 3.2" becomes "§4.3" etc.

## Rulings on assemblers' unresolved points (C-series)

C1. (§6 U1) **The allocation bound is per schema, not a universal 128 bytes per byte.** D-BINRESOURCE reads: a reader
    never allocates from a claimed count before checking that the count fits the bytes left (times 8 for elements
    that take one bit); and the memory a reader allocates for a file of n bytes is at most n × S, where S is a
    constant of the value's type fixed at generation: 8 × the largest in-memory size of an element that the format
    writes in one bit (an absent optional element or a `Bool`), or the largest in-memory size of a one-byte element,
    whichever is larger. Each generator computes S and writes it as a named constant; each target's bound test
    (`TestBinAllocBound<Target>`) asserts allocated bytes ≤ n × S on §9's hostile files and on `none8x`. BINARY.md §7
    states the rule; it names no number.
C2. (§6 U2) **Snapshot order is one order in every target: Go's (§7).** A `Reload`/snapshot of several files checks
    every file's head first, in declaration order of the values, then reads each file's rows in that order, checking
    each ref against its target's key column at the moment the ref is read (`noEntry` in decode order). C++ follows.
C3. (§6 notes) `diaggen -runtime` checks the C++ literals in the runtime's `text::k<Variant>` block as well as calls of
    the refusal function; §9's ERRORS wording covers it. CPP-RUNTIMEFIX's package is `internal/gen/cpp/runtime`.
C4. (§12-§13) **VERIFY-DEPMAPREUSE is built in v0.5** (§12.4, D-REUSECHARGED, row 121 FIX), as the §12 assembler
    wrote it. The input is valid and `canon check` takes 15 s and 1.57 GB at depth 18 and runs out of memory before
    `E4401`: that is a hang on valid input, inside the bar (every known bug is fixed). B10's "everything else stays
    parked" does not cover it; §13.8's row points to §12.4. Its fallback stays as written: the equivalence sweep is
    the acceptance, and if step counts cannot be kept exact the unit stops and the limit of DECISIONS 577 is kept.
C5. The log-only rulings D-MERGEDBROKEN, D-NOLINKS and D-LETPATHKEY are no new items (they apply 412, 419/420, 599);
    D-TESTRELEASE is DECISIONS 553.
C6. (§8) **B3's 100× clause for TypeScript uses 1.5, not 1.2**: "open + one row at 100× ≤ 1.5 × (100 × open at 1× + one
    row at 1×)", each side the minimum of 5 runs in the same process state (both warm). Reason: measured 94 ms against
    100 × 0.70 + 0.45 = 70.5 ms (ratio 1.33) with the warm open that a minimum of five picks; 1.2 would fail a reader
    that is linear. B3 in §10's D-BINBENCH and the IMPLEMENTATION-PLAN block read 1.5.
C7. (§7-§8) The five TypeScript-only `E8154` variants (`headShort`, `wholeFile`, `notAttached`, `attachLength`,
    `fetchLength`) are accepted; §9's table carries them marked `ts`. BINARY.md §6.4 (how a prefix is read) is accepted
    and lives in §3's BINARY.md text. New units IR-GOBIN and IR-TSBIN (name plans) are accepted.
C8. (§9) The vectors live in `internal/binwire/testdata/vectors/` (a package's name is its directory path, so moving
    them under `examples/` would change every vector's bytes). Accepted with D-BINVECTORS as §9 wrote it.
C9. (§9-§10) `canon decode` prints `$fns` as `emit json` does (byte equality, `$fns` included); §4's CLI text follows.
    `emit json` is never removed from an example that has a `.cbin` golden. §4 writes no `E8154` block of its own.
C10. (§3) Accepted: `E8155` is reported by package `build` (`binwire.Limits` after stage E; `fileSize` from Encode at
     `canon build`); `ir.ZeroSize`, `ir.DataMethods`, `ir.PackageFns` and `ir.Package.Entry`; `binwire.Encode(in)`;
     `RefusalError{Variant, Offset, Args}`. **BINWIRE-PLAN-EXPORT is folded into BIN-ENCODE** (Plan, PlanOf, the
     constants, the static sites are exported there); no separate unit. **BIN-FUZZ is §3's unit** (After BIN-DECODE,
     BIN-VERDICT); §9 references it. Vector 7 is the recomputed one (ref domains sorted by key, P5 R-1).
C11. (§3 gap) The value that carries `$fns` is the one whose `ir.Value.Schema` covers the package functions
     (DECISIONS 128), whatever emits the package has; `binwire.FnsOf` decides by that identifier.
C12. (§3 vs §4) **The `$fns` carrier is `ir.Package.FnsValue`** (§4): stage E records it: the first value of the
     package's `emit json`, else the first value of its `emit bin`; that value's `ir.Value.Schema` covers the package
     functions (DECISIONS 128) and its binary file holds the package-functions block. `binwire.FnsOf` does not exist;
     `binwire.Encode` reads `Package.FnsValue`. BINARY.md §5.7 states the rule by reference to WIRE.md §8.3 / D-BINEMIT.
     This supersedes C11.
C13. (§3 vs §4) **`E8155` has one implementation: `binwire.Limits(v)`**, a walk that never encodes, called by package
     `build` in the analysis step that both `canon check` and `canon build` run (where `collide` runs), for `count`,
     `depth` and `schema`; `fileSize` is reported by `canon build` from `Encode`'s limit error. `internal/ir` holds no
     copy of the limit constants (ir cannot import binwire). The `E8155` row's Package cell is `build`. IR-BIN does
     not judge limits; the build unit that calls `Limits` is BUILD-BINOWN (txtar
     `internal/build/testdata/findings/E8155_<n>.txtar`). `E8151` `zeroSize` is stage E's, through `ir.ZeroSize`
     (IR-BIN); binwire's own zero-size refusal is an internal error.
C14. (§3 vs §4) **The `$` method index moves to `internal/ir`** as `ir.DataMethods` and `ir.PackageFns` (§3,
     BIN-IR-ENTRY, with its grant on `internal/gen/json/methods.go` and `gen.go` and its "no output byte changes"
     test). `jsongen.NewIndex` is not exported; `gen/bin` consumes `ir` and `binwire` only, never `gen/json`.
C15. (§3 vs §4) **§3 owns `binwire`'s API names**: `Encode(in *Input)`, `Decode(file, value, fns) (*Doc, error)`,
     `Doc.Document()` (the bytes `canon decode` prints, equal to gen/json's), `Listing`, `DumpValue`, `DumpNode`,
     `Plan`/`PlanOf`, `Marker`, `MarkerBytes` (512), `FormatVersion` (`"canon-bin/1"`), `Limits`, `RefusalError`, and
     `HeadSchema(file []byte) (string, error)` (BINARY §6.1 steps up to the schema; added to §3 for `canon decode`'s
     matching). §4 uses these names (no `File`, `DecodeDocument`, `FormatName`). The file extension is declared once,
     as `types.BinaryDataExt` (§4); binwire and the generators use it.
C16. Spec-block ownership: CLI.md's `canon version` formats line and IMPLEMENTATION-PLAN §8.1's version row are §4's
     (§3 drops its CLI block; README.md and IMPLEMENTATION-PLAN.md:1414's formats lines stay §3's);
     IMPLEMENTATION-PLAN §9's `canon-bin` row and WIRE.md §12 are §3's; CODEGEN §2.2's `@text` sentence is §4's (§10
     drops its copy); CODEGEN §2.4's marker rows for `canon_runtime_bin.h` and `rt/bin.go` are §6's and §7's. The new
     CODEGEN TypeScript section is §8.3, Sample becomes §8.4: every part cites §8.3 for `open<V>`, `canonHeadSize`
     and `rangeOf`.
C17. `binwire.Plan` is a new frozen contract, IMPLEMENTATION-PLAN §4.9 (owner IR), frozen when BIN-ENCODE lands (§4).
     Landing groups: {PROJECT-BINTARGET, CHECK-MULTIEMIT, IR-MULTIEMIT}; {TS-BINREAD, TS-BINDRIVERS};
     {GO-BIN-READ, QA-SMOKE-BIN}. New unit LOAD-BINDATA accepted. `E8154` `noValue` is in §9's table with §4's text.
C18. TypeScript `RangeError`s for an out-of-range index passed to `at`, `chunkOf`, `rangeOf` or `attach` stay
     `RangeError`s (API misuse, not a refusal of bytes); they are not `E8154` variants. CODEGEN §5.15's first sentence
     is replaced once, by §7's merged block; §9's §5.15 insert carries the binary paragraph. `binwire` exports the
     static sites under one name that §3 chooses and §6-§9 use (§9's unexported `siteOf` becomes that export).
C19. The vectors' `hostile/` files and `expected/verdicts.txt` are written by §9's GOLDEN-BINVERDICT
     (`TestBinaryHostileGenerated`, granted those two paths of `internal/binwire/testdata/vectors`), not by BIN-FUZZ.
     BIN-FUZZ (§3) is After BIN-DECODE and BIN-VERDICT only; it has no `TestVectorsHostile` and does not wait for
     BIN-DIFF. The `$fns` carrier rule is cited as WIRE.md §8.6 (C12's "§8.3" is corrected). D-BINCANON2 has one
     DECISIONS block, §3's ("Five"); §9 points to it. `allocFactor` is BIN-DECODE's; `SiteOf`/`Level` are exported by
     BIN-ENCODE.
C20. (§15 U1) **`E8154`'s Package is `binwire`** (owner BINARY.md §6), not `build`: BIN-DECODE names the code first, and
     the audit's `diag-code-untested` needs a findings txtar in the code's package that produces it, which only a
     binwire harness can supply at that point. BIN-DECODE adds `internal/binwire/testdata/findings/E8154_<n>.txtar`
     and its harness; `binwire` joins IMPLEMENTATION-PLAN §5.1's IR row. `canon decode` (build) still reports the
     finding it is handed. `E8155` stays `build`'s (C13).
C21. (§15) §15.2's wave table binds for tiers (the thirteen units raised to opus under §0's tier rule), queues and
     "After"; the parts' units tables are corrected to match in the review-fix pass. `internal/ir` runs as three file
     queues (E, T, F). IR-TSBIN runs after IR-GOBIN (both edit `ir/constants.go`). The orchestrator writes
     IMPLEMENTATION-PLAN §4.9's text in BIN-ENCODE's commit.
C22. (§15, constants room) OPEN until research pass P11 reports: the audit's `const-placement` refuses a `const` AND a
     package-level literal `var` outside `constants.go`/`errors.go` (tools/audit/rules.md), so §15.1's "var-only
     `constants_<concern>.go`" default is void.

## Rulings on review findings (R-series; findings are in /var/tmp/canon-050-plan/reviews/<letter>.md)

R1. Every finding of reviewers D and E is accepted with the fix the reviewer gives, except as ruled here.
R2. (D-1) C++ `opt_t` setters take the presence: `void set_<f>(std::optional<T> v)` stores the value and sets the bit to
    `has_value()`; hooks and readers call it unconditionally, for absent fields too. Tests cover `none` for a field
    whose default is not `none`, in a hook, a binary reader and a `types` decoder.
R3. (D-15, D-26) IR-GOBIN and IR-TSBIN only ADD plan names and helper names. GO-BIN-READ (granted
    `internal/ir/goplan_datanames.go` and `goplan_data.go`) and TS-BINREAD (granted the `tsHelpers` line) remove the
    old data-mode names in the commit that removes their last use. TS-BINREAD extends the existing
    `TestHelperNamesAreStageEs` to `binary.ts.txt`; no new duplicate test.
R4. (D-17) GO-BIN-READ moves `fileError` and deletes `rt.go`'s data section; GO-BIN-RT's text uses no name `rt.go`
    declares.
R5. (D-3, D-29) BINARY.md gains, in §6: a reader given a path refuses a file longer than 2^30 bytes with `length`
    before reading it and before step 1; and after step 12, the row count within the value's count refinement, else
    `elementCount` (site: the value's name), checked at open by every reader. Go's `rt.ReadBinFile` stats first.
R6. (D-16) Go preallocates rows only when the bytes after the head can hold them (as C++ does); otherwise it grows,
    holds same-value refs as row indices and sets pointers after the last row. (D-11) C++ reserves per chunk.
R7. (D-28) Every allocation-bound driver first opens a valid file in the same process (warm-up), and the tests say so.
R8. (D-36) The fixer reads LOCK.md: if `@stable` values are unique by the lock's rules, say so in §5 and BINARY §8;
    if not, `FindBy<F>` on a repeated value returns the first row in file order in every target, stated in CODEGEN.
R9. (E-2) D-REFEQKEY is kept and **amends DECISIONS 495's comparison sentence** explicitly: a string or integer
    LITERAL operand of `==`/`!=` beside a `ref C` operand is checked against `ref C` as a key, in either order; any
    other non-ref operand stays `E3002` in either order. Reason: 496 prints a word key as a string where a name of
    that word is in scope, and 495 then refuses that string in a comparison, so a promised rename is refused with no
    spelling left (305). In-place note on 495; 495 joins §1's amended list.
R10. (E-1, E-3, E-4, E-5, E-6) D-REUSECHARGED is redesigned as E-1 and E-3 state (the key is the values of the env
    parts the declared type can read; verify-side freshness; one eval accessor for the budget left); it amends 509
    and 577; the structural key is used only for charged records; the fallback lists every text that changes if the
    unit stops (E-6).
R11. (E-7) D-RENAMEALLLAYERS has no cost filter that can miss a copy: the layers analysed are those amending any let
    the token's reading passes through (the target's root let, the token's root let, 489's history); test row (g) is
    a copy. (E-8) The refusal names the layer in `Detail`; `Layer` and the api contract are unchanged. (E-9) API E17a
    gains the clause.
R12. (E-11) QA-EXAMPLETS is dropped (the existing `TestGoldensConformance` already runs every example's TS
    conformance in `make check`); row 96's TS half is closed with that citation.
R13. (E-14) §12 gives each of the 18 log-only items its full DECISIONS text (from the logs), not a summary.
R14. (E-28) §13.9's joint equivalence is run against the same candidate with the three speed units reverted; at
    release every changed output line is classified by §16's classifier. (E-29) Each speed fix gets the cost
    assertion E-29 names; CPP-STDSCAN takes the structural pin.
R15. Every finding of reviewer C is accepted with the fix the reviewer gives, except as ruled here.
R16. (C-18, D-3; supersedes R5's first half) **The size check is the first check of every reader**: BINARY.md §6.1's
    first step is "the file's length `n` is at most 2^30, else `length`", before the magic, for a reader given bytes
    and a reader given a path alike; a reader given a path learns `n` from the file's size before reading it (Go
    `rt.ReadBinFile` and `canon decode` stat first; C++ `ReadFile` counts). The steps are renumbered in §3, and §6,
    §7, §8 and §9's tables follow. No frozen `FS` change.
R17. (C-19) `binwire.Marker` examines at most `MarkerBytes` of what it is given; `build` reads the file with
    `FS.ReadFile`, as it does for `.json`. (C-21) `E8002` `root` compares copies of two different emits (two copies
    of one emit under one root are `E8009` `outRoot`'s alone), and an emit refused by one rule is compared with no
    other emit by the later rules.
R18. (C-1, C-2) IR-FPV2 builds FINGERPRINT Vector 11 from `internal/ir/testdata/schemas/ids.txtar` and does not test
    BINARY Vectors 8-10's texts (§3's `TestVectors` does); EXAMPLE-IDS checks its example's `$schema`s equal Vector
    11's. (C-3, C-15, C-36) EXAMPLE-IDS and MIGRATE-EMITBIN are granted the `exampleTargets`/`defaultTargets` rows of
    `internal/testkit/golden/targets_test.go`; MIGRATE-EMITBIN adds `*.cbin binary` to `.gitattributes`.
R19. (C-4) A literal union over a coded ref stays its string (the key) in generated code; a binary reader turns the
    code into the key through the id table. (C-6) An empty coded table takes the `offset` strategy with first 0;
    `FromCode` finds nothing; tested.
R20. (C-14) `build.targetWords` gains `bin` in BUILD-BINOWN; API-OUTSHA is After IR-BIN. (C-17) CLI-DECODE's
    `decode_errors.txt` holds the five cases; BIN-DIFF leaves its After. (C-34) BUILD-BINOWN waits for BIN-ENCODE
    (`Marker`), and for BIN-DECODE only if it uses `Decode`.
R21. Every finding of reviewer B is accepted with the fix the reviewer gives, except as ruled here.
R22. (B-26) **B6 no longer compares with the same run's `types` decoder** (v0.5 gives `types` mode the same record
    layout, so that ratio is about 1). B6 becomes two checks: (a) in the bench, the binary reader keeps per row at
    most 1.05 × what the `types` decoder of the same run keeps (C++ and Go); (b) the layout gain is asserted against
    canon 0.4.0's layout, whose bytes kept per row on the bench table are measured once with the released 0.4.0 and
    named in `internal/testkit/cmd/datagen/constants.go` (`v040KeptPerRowCpp`, `v040KeptPerRowGo`): v0.5 keeps at
    most 0.75 × that in C++ and 0.5 × that in Go. TypeScript's B6 stays "≤ 0.5 all-in" against `JSON.parse` +
    `decode<V>` with the JSON text its rows retain counted. B4 is unchanged. (B-27) TypeScript's B7 is recorded as
    unmeasured in CPU, like C++'s and Go's; the first bench run decides it and is logged. (B-28) the lead's "already
    meet every bound" is reworded to name what was measured.
R23. (B-10) A ref into a non-coded table is a key and is not looked up by `binwire` or by a reader that holds no id for
    it. A reader that holds a closed id for that table (a `baked` or `embedded` package's table) must refuse a key
    it does not hold (`unknownValue`): `binwire.Verdict` takes the set of tables whose ids the reader holds
    (`held`), and applies the same check; drivers pass their target's set. BINARY §6.3 states it so.
R24. (B-2) BIN-ENCODE is After IR-BIN (it needs `ir.TargetBin` and `Package.FnsValue`); §15's waves cascade as B-2
    lists. (B-1) `E8155`'s argument is `limit:Int`. (B-14) `TestPlantedCheck` has the exclusion list B-14 gives.
    (B-15) TypeScript drivers are compared with `Verdict`'s TypeScript mode; `verdicts.txt` carries a `TS:` line
    where the modes differ. (B-19) the TypeScript allocation check runs under `node --max-old-space-size` set from
    n × S plus a measured baseline. (B-21) C++ follows Go's wording for repeats and pastes raw templates.
R25. Every finding of reviewer A is accepted with the fix the reviewer gives, except as ruled here.
R26. (A-13) `land.sh` checks `git status --porcelain -- . ':(exclude)meta'`; uncommitted `meta/` files never block a
    landing (a fast-forward refuses only on overlap). (A-19) The owed list is `meta/owed-v050.md`, with one pointer
    line in `meta/state.md`; every "owed list in state.md" in §0, §12.13 and §15 reads so. (A-18) The start prompt is
    `meta/handoff/2026-12-01-v050-start-prompt.md` (the orchestrator writes it from P10's text (d)); §0 points to it.
    (A-12) A landed unit's branch is archived (`git cherry main <b>` shows no `+` line, then
    `git update-ref refs/archive/<b> <b>`, then the branch is deleted, logged); a worktree holding untracked files is
    never removed.
R27. GATE-LAYOUT is written by a sonnet `go-dev` and read by spec-reviewer (no "orchestrator code edit without
    review"). IR-FNRESULT is opus. (A-10) IR-FNRESULT starts in wave C so that at most three reviewed units are
    parked; the `parked` rule says how one group's commits are cut from the stack.
R28. (A-1) `E8154`'s progen gaps line moves to BUILD-BINOWN. (A-2, A-17) ERRORS.md §1.6's paragraph and §2.1's bullet
    are held to CPP-BINRT, and `diaggen -runtime`'s "every helper variant" check applies only to a runtime text that
    defines its refusal function. (A-3, A-4, A-16) the grants A lists are added and placed in the queue table.
    (A-5 = C-1) as R18. (A-20) `internal/binwire` and `internal/gen/bin` join the determinism lane's output packages
    (`tools/audit/internal/lanes/determinism/constants.go`): this adds a package to an audit lane (it tightens the
    audit, which is allowed); BIN-ENCODE is granted that line.
R29. Lines that say `canon-fp v2` outside FINGERPRINT.md (SPEC §14.4, README, API's `VersionInfo` comment,
    IMPLEMENTATION-PLAN §9, WIRE §12, CLI's formats line, DOCTRINE §7) are held to IR-FPV2, with FINGERPRINT.md's
    blocks; `canon-bin/1` lines are held to BIN-ENCODE.
R30. `*.cbin binary` in `.gitattributes` is BIN-ENCODE's grant (its vector goldens are the first `.cbin` files);
    MIGRATE-EMITBIN finds the line present and adds nothing. New unit EDIT-BINEMIT (§4, `internal/edit`, opus; API L5
    and E34 held to it) is accepted. BUILD-BINOWN is After BIN-ENCODE and BIN-DECODE (it holds the `E8154` gaps line).
    `canon decode`'s `held` set is every non-coded table of the checked packages.
R31. (C22 resolved) **The constants-room rule is research pass P11's** (`reports/P11.md`): its "The rule (final
    text)" replaces §15.1's paragraph; D-CONSTROOM is a new DECISIONS item whose block lives in §15.1 (extends 25,
    26, 136); the six units ROOM-IR, ROOM-CHECK, ROOM-CPP, ROOM-GO, ROOM-TS, ROOM-EDIT head their package queues
    (P11's "Units" and "Effect on §15.2"); every edit of P11's "Edits to the parts" (items 1-10) is applied by the
    part's owner; the forecast sentence joins every brief template. No new `constants_<x>.go` or `formats_<x>.go`
    file anywhere in the ADR. Louis's Q1 keeps its recommendation (allow `constants_<concern>.go`), with P11's exact
    audit change as what a yes would do.
R32. (R8 completed) Readers check repeats only for a coded table's codes (BINARY.md §8). For any other `@stable` field,
    in a file `canon build` did not write, `FindBy<F>` gives the first row in file order in every target (§5's
    CODEGEN §5.9 insert says so; §6-§8 follow). A recursive record through a list is admitted in `data` mode today
    (CODEGEN §2.7, DECISIONS 292), so §10's `tree`/`Node` stays in the acceptance package's main package.

## Rulings on the verification reviews (round 2; reviews/<letter>2.md)

R33. Every round-2 finding is accepted with the fix the reviewer gives, except as ruled here.
R34. (B2-1, C2-1) **`binwire.Decode` takes the held set**: `Decode(file, v, fns, held) (*Doc, error)`, `held` naming the
    tables whose ids the reader holds (nil holds none); `Verdict` passes its `Reader.Held` to it. `canon decode`
    (BUILD-DECODE) calls `Decode` once with every non-coded table of the checked packages. (C2-1's "call Verdict
    first, then Decode" is not taken.) This amends C15's signature.
R35. (B2-2, C2-8) "One verdict" reads everywhere: each reader's verdict equals `binwire.Verdict` in its mode
    (TypeScript's per BINARY.md §6.4) with its held set (§6.3); for the same mode and the same held set, readers
    accept and refuse the same bytes with the same first failure. (B2-3) `verdicts.txt` is written with the drivers'
    held set (`bindiff.HeldOf`), named on the file's `==` line; the acceptance package's three targets hold the same
    set, asserted; the vectors hold none.
R36. (B2-4) B6 (a) compares rows only: the bytes the binary reader keeps per row, the head's ids and order excluded,
    against the `types` decoder's rows, at most 1.05 ×. (B2-9) the one-time 0.4.0 measurement of B6 (b) uses a
    `types`-only variant of the bench project that datagen writes.
R37. (C2-2, C2-3) R32 in every part: D-CODEDTABLE, §7 and §8 say the index keeps the FIRST row in file order for a
    repeated non-coded `@stable` value; §5's container tests gain that case in three targets.
R38. (E2-1, E2-2, E2-4) D-REUSECHARGED's design is replaced by research pass P12's prototyped one when it reports
    (`reports/P12.md`); until then §12.4 stands as written and is not re-fixed by hand. (E2-3) `TestFamilyScanAllocs`
    bounds the scan by the allocations of `pl.families()` measured in the test plus the result's. (E2-7) the two
    examples' `go.mod` files are their own XS unit EX-GOMOD (examples; sonnet; a failure it uncovers becomes a FIX
    unit), and D-EXAMPLEGOMOD's last sentence lands with it.
R39. (A2-9) `internal/ir/addresses_run_test.go` is split into one test file per target by a new XS unit QA-ADDRSPLIT
    (`internal/ir` tests only, sonnet, behaviour-neutral: same tests, same names; queue E right after ROOM-IR; §15
    owns its row): `addresses_run_cpp_test.go`, `addresses_run_go_test.go`, `addresses_run_ts_test.go` (shared
    helpers stay in `addresses_run_test.go`). CPP-BINREAD, GO-BIN-READ and TS-BINREAD are each granted their own
    file and probe, so the three readers no longer serialise on one file; §6, §7 and §8 name the new files.
R40. (A2-1) IMPLEMENTATION-PLAN §7.5's maprange sentence gains `binwire` (§3 writes the block, held to BIN-ENCODE, in
    the position `outputDirs` takes). (A2-3) equivalence compares `--format json` output with the timing stripped
    (`sed 's/,"ms":[0-9]*//'`) and fails on a non-zero exit. (A2-5) `gate.sh`'s own refusals use codes make never
    returns (10, 11, 12), the scope runs with `OOMPolicy=continue`, and the script prints `memory.peak` and
    `oom_kill` and exits 137 when `oom_kill` > 0. (A2-11) TS-ENUM-INDEX is After ROOM-TS and ROOM-IR.
R41. QA-ADDRSPLIT runs in its own test-file queue (it edits only `internal/ir/addresses_run*_test.go`, which no other
    wave-1 or wave-2 unit touches), beside ROOM-IR, so it costs no wave: §15.2's table, queues and critical path are
    rebuilt for it. The C++ runtime's `SortedIndex` uses `std::stable_sort` (§6, CPP-BINRT, in LG-RUNTIME's stamp
    move), which makes R32's "first row in file order" true in C++ too: accepted.
R42. (B3-1) R35's wording is carried into §10.5 step 6, D-REALBIN, D-BINACCEPT and §9.10's real-data row (applied by the
    orchestrator, four sentences).
R43. (R38 completed) D-REUSECHARGED is research pass P12's prototyped design (`reports/P12.md`): reuse of a charged
    visit only at a CLOSED declared type, key = value, declared type and the scope without its env, recorded only
    when every effect was a ref target look-up, reused only when the recorded steps are strictly below `Left()`,
    the judged entries replayed. §12.4 is replaced by it whole (Decision, Code, Spec text, DECISIONS text, Tests,
    Unit, Forecast, Gaps, fallback); D-KEPTLIMITS gains its G3 (no reuse in a precomputed result's or a kept
    literal's walk); §13.8's row reads "fixed by VERIFY-DEPMAPREUSE". The prototype's diff is kept, as a reference
    that does not bind, at `meta/handoff/2026-12-01-v050-inputs/VERIFY-DEPMAPREUSE.diff`.
