# Louis's questions for v0.5 (ADR-0028)

Written with [ADR-0028](../decisions/0028-v05-binary-data.md), 2026-12-01. Nothing here blocks the run: each item has a
default, and the run builds the default until you answer. Technical calls are the orchestrator's (DECISIONS 207); these
are the ones that depart from your direction of 2026-10-31, touch consumers, or touch the project's rules.

## Where the ADR departs from your v0.5 direction (roadmap §6), each for a measured reason

1. **Go and C++ read a binary file whole and at once; only TypeScript reads lazily** (ADR §6, §7; your direction said
   "C++ reads a loaded or mapped buffer, Go a byte slice, TS an `ArrayBuffer`, lazily per row").
   - Why: a lazy getter would turn a normal deploy skew (a refinement narrowed while the schema id stays the same)
     into a failure inside a getter. Read whole, every refusal is an error at `Open`, and a getter cannot fail.
   - Cost: opening the largest real table (`items`, 7,696 rows) and reading every field takes 2.0 ms in C++ and 3.1 ms
     in Go, against 294 ms and 644 ms for today's JSON parse. C++ never maps a file and keeps none of its bytes.
   - Default: eager in Go and C++.
2. **No string table, no widths taken from refinements, no case codes from the lock** (ADR §3).
   - A string table makes the files larger after gzip (+11% to +26%, measured on Sovereign's 327 data values).
   - Widths from refinements would change the bytes under an unchanged schema id; readers check refinements after
     decoding instead, as the JSON decoders do.
   - The lock holds no case codes today; members and cases are written as their declaration position, which the
     schema id already covers.
   - Default: as written. The format is rows, inline strings and varints.
3. **Binary does not shrink a compressed download** (ADR §3). The 40 largest files take 2.36 MB in binary and 2.32 MB
   in JSON after zstd -19. What binary buys is raw and loaded size (43.3 MB to 9.4 MB), parse cost and reading one
   row without the table. Default: no compression inside the format; the transport compresses.
4. **Strings in C++ records stay `std::string`; views of baked data are out** (ADR §6). Views would save another
   1-2 MB per large table and break the getter types at about 700 hand-written call sites in Source, and add a class
   of lifetime faults. Presence bits alone bring a row from 1,037 B to 725 B with no getter changed. Default: no views;
   the trigger that brings them back is written in the ADR.

## Calls that touch consumers (default: as written)

5. **`data` mode reads only binary; its JSON loaders are removed** (ADR §4). `emit json` stays as the JSON export.
   None of Sovereign's 482 emits uses `data` mode, so nothing of yours breaks; any other project with `mode: data` adds
   `emit bin` (the refusal names it). The alternative, keeping both loaders, spells one meaning twice (DECISIONS 319).
6. **The fingerprint moves to `canon-fp v2`** (ADR §5, §14): a coded table's ids join the schema, so every `$schema`
   changes once at the upgrade and every consumer regenerates code and data together, as at any upgrade. The language
   version stays `canon: "0.2"`: no source changes meaning.
7. **A coded table's ids are closed to their build in every mode** (ADR §5): a data file that adds an entry to a coded
   table must come with the program built from it. The ways out are a `types` emit with `open:`, or a table without a
   `@stable` integer field. At the upgrade three small Sovereign tables become coded; no hand-written call site breaks.
8. **Several emits of one target may differ in `values` as well as in mode** (ADR §4). You refused consumer-declared
   pruning; here the package's author chooses, per copy. If you read that as the refused pruning, the narrower rule is
   "emits of one target must differ in mode".
9. **No 0.4.x patch for a bug found while planning** (ADR §9): in 0.4.0, a `data`-mode loader can read a dependent
   value under the wrong arm, silently, after the referenced entry's discriminant changes and only the data is rebuilt.
   Sovereign uses no `data` mode, so it cannot meet it. v0.5 fixes it. Default: no patch release.

## Calls that touch the project's rules (default: as written)

10. **The speed bounds of binary data block a release** (ADR §10): ratios against the JSON parse of the same value,
    measured in one run. You put robustness before speed; this gate measures and optimises nothing by itself, and
    equivalence is checked first. Without it "done" has no number. Default: a release gate.
11. **Room for constants under the audit** (ADR §15.1, D-CONSTROOM; open since 2026-11-27): files are capped at 500
    lines and constants may live only in `constants.go` or `errors.go`; seven packages are at the cap, and v0.5 adds
    code to all of them. The default passes the audit as it stands: generated text of two or more lines goes in
    template files, text that varies by kind in tables beside the dispatch, failure texts in `errors.go`, and six
    small behaviour-neutral units make room first, each proven by unchanged goldens (about 1.5 builder-days). The
    recommendation is still to allow `<pkg>/constants_<concern>.go`: a five-site change in `tools/audit`, written out
    in the ADR, which changes an audit rule and is yours to decide. On a yes, the room units not yet started are
    dropped.
12. **A bundler check of generated TypeScript needs a dev dependency** (esbuild; ADR §11). Binary data for a browser
    makes it more relevant. Default: not taken; bundling stays checked by hand and is reported as unverified.
13. **CI is down.** Default: the release vets macOS and Windows and records "not run".

## Philosophy questions (default: today's rule)

14. **Total maps `{E: T}!`** (per-member data on an enum, every member required). Coded tables remove the id and row
    twins, but 27 of Sovereign's 66 "has no row" checks are side maps on vocabulary enums. It is a new type form that
    reaches the checker, the edit API and the view model. Default: not in v0.5; its own design later.
15. **Refusing dead target configuration** (a `@cpp` argument in a package no C++ emit writes). Default: not refused.
16. **Should a shared value be charged its verification steps once, or once per place?** (ADR §12.4.) v0.5 makes the
    check of nested dependent maps that share a chain fast (depth 22: 0.04 s, where 0.4.0 takes 5 s at depth 18 and
    runs out of memory soon after), without changing any step count: steps stay charged per place, so a valid tree
    shared about 23 levels deep still reaches the step budget (`E4401`), now in 0.05 s. Charging once per distinct
    value would lift that, and would change what the budget means. Default: per place, as DECISIONS 509 and 577 say.
17. **Still open from 2026-11-08**: whether an edit may write a case value at a dependent position on a non-first
    branch (default: keep DECISIONS 378), and a cap on a value's size to bound the verification of adversarial invalid
    values (default: no cap; v0.5 removes the case that valid input could reach).

## For your information (no answer needed)

- The scale bench is still linear, so the on-disk cache stays parked (your Q3). v0.5 fixes four speed debts, each
  proven equivalent; one is a v0.4 regression whose fix cuts `canon check`'s CPU on Resource by 26%.
- Three bug units queued during the v0.4 run were lost from every later list and still reproduce; four more bugs
  were found while planning. All are fixed in v0.5 (ADR §12).
- Not verified, and said so in the ADR: MSVC, Windows, macOS, big-endian hosts, a real browser with a CDN and Range
  requests, bundling.
- v0.6 (runtime values and messages as schema packages) still waits for your yes on Q1 of 2026-10-31.
