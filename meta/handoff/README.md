# Handoffs

What this project needs from someone or somewhere it may not change itself. A handoff is a file
here, `<PREFIX>-<n>-slug.md`, written so it can be pasted into a session of the receiver as is:
what is needed, why, the exact acceptance, and the paths involved. It is deleted once applied
(git keeps it). Of the 2026-10-12 handoffs, the roadmap's §3-§4 for Louis stays open; the Resource structure one is
replaced by `2026-11-04-canon-opinion-resource-structure-v020.md`.

`2026-09-24-GEN-01-pipeline-diff.md` is on record here as **informational** (DECISIONS 190: the
M2 pipeline-regeneration diff Louis may want to read); the orchestrator already reviewed it and
continued M2. No action is needed from Louis; it is not deleted so the diff stays easy to find.

`2026-09-29-m3-complete.md` is the M3-acceptance report to Louis (outcome, what landed, the
decisions worth knowing, what was not verified, what M4 starts with). Informational, like the
GEN-01 diff above; kept so the record of the milestone stays easy to find.

`2026-10-01-m4-complete.md` is the M4-acceptance report to Louis (the acceptance table with proofs, the
NFR-01 journey, three calls, the post-M4 spec sync owed, later units, what was not verified).
Informational; the three calls are also in [../state.md](../state.md).

`2026-10-01-next-start-prompt.md` is the prompt that starts the session after M4 (M4.1 first, then
the spec sync, multi-destination emits, M5–M7), with M4's lessons. `2026-10-01-m41-inputs/` holds
M4.1's two unlanded patches and the reviewer's probes (log-2026-09-29 "U-E22-r").

`2026-10-05-telemetry-source.md`, `2026-10-05-showcase-workarounds.md` and
`2026-10-06-design-audit.md` are informational for the receivers (Source, the Emberfall showcase,
Louis); the last is the audit behind DECISIONS 317-324 and v0.1.0.

`2026-10-07-sovereign-resource-port.md` (what Sovereign's Resource port, ADR L-0119, needed from
Canon) is **answered** by `2026-10-07-canon-reply-resource-port.md`, shipped in v0.1.2. The reply is
informational for the Source session: what changed per item, the plain JSON writer, optional roots,
and what Canon still owes (warm entry add/remove re-check, the on-disk cache).

`2026-10-08-sovereign-go-types-mode.md` and `2026-10-08-sovereign-port-followups.md` are
**answered** by `2026-10-08-canon-reply-go-types-followups.md`, shipped in v0.1.3 (DECISIONS
335-338, ADR-0019): Go types mode, maybe-files, the map-write fix and map `union`, edit memory,
literal spellings; `load.defines` unchanged, with the flag-header recipe instead.

`2026-10-08-sovereign-go-open-ids-consumer-roots.md` is **answered** by
`2026-10-09-canon-reply-open-ids-consumer-roots.md`, shipped in v0.1.4 (DECISIONS 339-343): open
enums, `Decode<Fn>File`, consumer roots and `--only-root`, E8026, E8027; item 4's cross-root trap
and ConstantID clash were closed in v0.1.6 (DECISIONS 347, 348; ADR-0021 §2.7).

`2026-10-09-sovereign-test-memory.md` and `2026-10-09-sovereign-studio-edit-latency.md` are
**answered** by `2026-10-09-canon-reply-performance.md` (log 2026-10-09): test 7.76 → 2.15 GB,
check 16 → 9.5 s, API reuse and edit indexes; four config-studio changes; per-entry deps owed.

Two handoffs came out of the 2026-10-12 review of Resource `Config/`, Canon's first large real use:

- `2026-10-12-canon-next-versions.md` is **to Louis**. Its §2 (v0.1.6, F1-F19) is **answered** by
  `2026-10-13-canon-reply-v016.md` and shipped in v0.1.6 (DECISIONS 344-369); F20-F22 were deferred.
  §3-§4 stay **open** for Louis. It is the roadmap proposal:
  - a generality rule: Resource is the evidence, not the scope;
  - v0.1.6 (F1-F22): every known bug (the `canon lsp` leak first), the parity owed to consumers, robustness for parallel agents, two editor-API additions, format specs, the guide and spec hygiene;
  - v0.2: M6 legacy C++, one declaration per id, `canon lint`, wire forms, testable package checks;
  - v0.3;
  - the refused list, with the decision that refuses each item.
  The ordering call is his.
- `2026-10-12-canon-to-sovereign-resource-structure.md` is **to the Source session, open**. It is a stepped cleanup of Resource's Canon structure:
  - bugs and the converter-revert hazard;
  - structure the agents chose;
  - phase-1 debt that touches no Source line;
  - phase 2, which it asks Sovereign to write as ADR L-0125.
  It was never cited on the Sovereign side; Source ADR L-0147 and its 2026-10-30 organization review took the work over. It is **replaced** as Canon's view by `2026-11-04-canon-opinion-resource-structure-v020.md`.

`2026-10-13-canon-reply-v016.md` is the reply to the Sovereign sessions `Source`, `Scripts`, `website` and
`config-studio`, shipped in v0.1.6 (DECISIONS 344-369). It answers items F1-F19 of the next-versions
handoff, the Scripts `canon lsp` memory-leak brief and the config-studio findings of 2026-10-09 (both
outside this repository), and website H-14 #4: a per-item table, the measured bound on the language
server's memory, upgrade notes, ports D3 and D9, and what Canon still owes. Informational for those
sessions. It carries the release checksums.

`2026-10-13-canon-016-upgrade-actions.md` tells `Scripts`, `Resource`, `Source`, `website` and `admin`
what to do now that v0.1.6 is published and installed: canon-bump first; Source commits 12
regenerated `canon_runtime.h`; admin commits its regenerated `admin.ts`; the website's H-14 #4
emit lines (verified); H-14 #6 waits on a canon fix (`tsc` TS2590 on a 3,256-member id union);
optional Resource cleanups (`duplicates()`, format specs, `compiler:` pin). Measured on copies.
v0.1.7 fixed that TS bug (DECISIONS 370); the per-repo handoffs `2026-10-13-canon-017-to-{scripts,
resource,source,website,admin}.md` replace it as the files to act on, and
`2026-10-13-website-resource-emits.patch` holds the website's 15 Resource emit lines (H-14 #4, #6),
verified to apply and check clean on Resource `3cd10875`.

`2026-10-14-canon-to-resource-tidcode.md` tells Resource to fix its 12 `W3002` name scans (the three
`tidCode` copies were 55% of `check`'s allocation) before the 0.1.8 pin moves.
`2026-10-14-canon-018-upgrade.md` is v0.1.8's upgrade order for Resource, Scripts and the others.
`2026-10-15-canon-reply-v019.md` is v0.1.9's reply for the Sovereign sessions (what changed, upgrade notes,
N11 migration, Resource's recommended `tiers`, bench numbers, checksums); `2026-10-14-v019-status.md`
is the run's status record.

`2026-10-20-sovereign-cpp-vocab-and-types-gaps.md` is Sovereign's list of C++ emit gaps for "every package
emits C++"; `2026-10-20-canon-reply-cpp-gaps.md` answers it: asks 1, 3, 5 (root decoders) and 7 need no
Canon change (`@cpp(defines:)`, `@cpp(name:)`, `Decode<Fn>File`); the rest is v0.1.10
([ADR-0022](../decisions/0022-v0110-cpp-gap-release.md)).

`2026-10-12-v016-start-prompt.md` is the prompt that started the v0.1.6 session (F1-F19, stretch F20-F22,
spec first, one wave of units per package, then the release). **Used**: the session ran; F20-F22 were deferred.

## To Louis (`L-*`)

For anything on CLAUDE.md's "Forbidden without asking Louis" list: a spec change (DECISIONS.md,
SPEC.md, CLI.md, `spec/`), a new dependency, a frozen-contract change, a golden diff he must
review (M2's pipeline regeneration), an integration he owns. Short calls go in
[../state.md](../state.md) "Open Louis-calls"; a handoff file is for one that needs a brief.

## To another repository (`R-*`)

Resource, Source and every sibling service are **read-only** from here: agents of this project
never edit them, never run their generators, never commit there, and never open a branch there.
A need is written as a handoff named after the receiver (`R-1-sovcommon-teamboard.md`) and Louis
carries it to a session of that repository, under that repository's own CLAUDE.md. The
integrations the plan already foresees are handoffs of this kind: M1's generated `teamboard`
package in sovcommon, M4's studio spike in resourcestudio.

A handoff never carries real game data, a secret or an absolute machine path; it names files by
their path from the receiving repository's root.

`2026-10-20-canon-reply-v0110.md` is v0.1.10's reply (the C++ gap release, ADR-0022), with the farm numbers; `2026-10-20-v0110-status.md` is the run's status record.

`2026-10-21-canon-reply-v0111.md` is v0.1.11's reply (optimisable emits, DECISIONS 392-394) to Scripts' ids-gen-optimisable ask; `2026-10-21-sovereign-cpp-retired.md` (retired members in the enum API) is answered by `2026-10-22-canon-reply-v0112.md` (v0.1.12, DECISIONS 395; one required rename in Sovereign's telemetry).
`2026-10-29-sovereign-graph-export.md` (the whole reference graph in one pass) is answered by `2026-10-29-canon-reply-v0113.md` (v0.1.13, `canon graph`, DECISIONS 396-397).

`2026-10-31-sovereign-web-client-direction.md` is **exploration, NOT SCHEDULED** (Louis): Sovereign's browser-client direction (TS + Babylon Lite, Canon as the main generator) seen from Source -- capability gaps per layer (binary wire, versioning, builders/encoders, float32 and a wider translated subset, binary data, chunked outputs, TS int64) and measured costs of today's generated code (macro guards 27%, header weight, five-pass JSON loaders, record layout, duplicated runtimes), with questions for Canon to judge.

`2026-10-31-canon-roadmap-v02-v04.md` is **to Louis** (proposal, nothing started). It judges every ask of the web-client handoff against the law, then sets out v0.2 (trust: N5, checked decode, opaque enums, every owed bug), v0.3 (lean generated code) and v0.4 (formulas: a wider translated subset, exact on every target), with v0.5 binary data and v0.6 runtime values as direction. Louis's four calls are in its §9. Its §8 answers the Source session's §10 questions and lists Sovereign's side.

`2026-10-31-v020-start-prompt.md` is the prompt that starts the v0.2 run: ADR-0023 whole, S1, S2, the units by their "After" column, then §12's release; one call stays Louis's (ADR-0023 §4 Decision 9, Go exhaustiveness).

`2026-11-02-canon-reply-v020.md` is v0.2.0's reply for the Sovereign sessions (the trust release, ADR-0023, DECISIONS 398-429): what changed, the Go/TS/C++ migration lists with every site, Resource's badge patch and `expect package` recipe, bench and farm numbers, checksums, what stays owed and what was not verified. `2026-10-31-v020-status.md` is the run's status record.

`2026-11-04-canon-opinion-resource-structure-v020.md` is **an opinion to the owner of Resource `Config/`, nothing ordered** (Louis: "the resource agent will judge"). It is Canon's view, on canon 0.2.0 at Resource `d2f893f9`, of where `Config/` hand-writes what the language states. It covers rules as types, kind tags as variants, `…Problems` as `expect package`, wave D unblocked by DECISIONS 399/400, one text record, layering and `engine`, the entry layout, small open bugs (csn C escaping) and what waits for v0.3/v0.5. Its timing point: reshape each table's types before L-0147 moves it onto its record.

`2026-11-07-canon-reply-v030.md` is v0.3.0's reply for the Sovereign sessions (lean generated code, ADR-0026, DECISIONS 430-516): what changed, upgrade notes, the dry-run, realdata, bench and scale numbers, checksums, and what stays owed (the v0.4 list). `2026-11-07-release-notes-v030.md` is the GitHub release body for `gh release create v0.3.0 --notes-file` (Louis publishes).

`2026-11-08-v040-start-prompt.md` is the prompt that starts the v0.4 run: ADR-0027 whole, S0-S2, the units by their "After" column and package queues, S4's mid-run gates, LANG-02 last, then §23's release. `2026-11-08-louis-questions-v040.md` holds ADR-0027 §0's four flagged calls (language 0.2, the 8,192-cell lookup limit, libFuzzer, Go `*R` parameters) and two philosophy questions (DECISIONS 378's edit limit, a value-size cap); each default is the ADR as written.

`2026-11-15-canon-reply-emit-asks.md` **answers** `2026-11-13-sovereign-emit-asks.md` (ADR-0027 §26, DECISIONS 569-570, to ship with v0.4.0): `emit cpp { mode: defines }` and `@files` methods are built; the shared text decoder and `@text` path constants stay Sovereign's, through `canon.outputs`.

`2026-12-01-v050-start-prompt.md` is the prompt that starts the v0.5 run: ADR-0028 whole (§0, §15, §16), S0-S2, the six ROOM units first in their queues, 104 units in 26 waves by their "After" column and package queues, S4's mid-run gates as a hard barrier after wave 18, then §16's release. `2026-12-01-louis-questions-v050.md` holds ADR-0028 §0's thirteen flagged calls (eager Go and C++ readers, no string table, the JSON loaders of `data` mode removed, `canon-fp v2`, closed coded ids, the bench as a release gate, the constants room, and others) and five philosophy questions; each default is the ADR as written. `2026-12-01-v050-inputs/` keeps what the ADR cites and `/var/tmp` would age out: the two adjudication files (rulings A1-A21, B1-B12, C1-C22, R1-R43), the prototype diff of the nested dependent-map fix with its differential harness (ADR-0028 §12.4; a reference, not binding), and the constants-room prototype diff (§15.1).

`2026-12-18-canon-reply-v050.md` is v0.5.0's reply for the Sovereign sessions (binary data and coded ids, ADR-0028, DECISIONS 604-704): what changed, upgrade notes, the numbers of every release step, the handoffs (Source's move to binary `data` mode, the persisted-id families, Scripts' bump of the pin), every recorded miss of the run, what stays owed, what was not verified. `2026-12-18-release-notes-v050.md` is the public release body.

`2026-12-22-canon-reply-v052.md` is v0.5.2's reply for the Sovereign sessions (`emit c`, ADR-0030, DECISIONS 721-768): what C gives, upgrade notes, the release's numbers and misses; `2026-12-22-release-notes-v052.md` is the text of its GitHub release

`2026-12-26-canon-reply-v053.md` is v0.5.3's reply for the Sovereign sessions (`emit c { mode: data }`, ADR-0031, DECISIONS 769-801): what C data gives, upgrade notes, the figures on the real project, the release's numbers and misses; `2026-12-26-release-notes-v053.md` is the text of its GitHub release. `2026-12-22-v053-times.md` holds the time of each gate and unit, summed for the choice of a machine for 0.6.0.
