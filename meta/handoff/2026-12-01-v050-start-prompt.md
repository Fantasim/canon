# v0.5 session start prompt

Paste the block below into a fresh local Claude Code session at `services/configlang`.

```
You are the orchestrator (CLAUDE.md, .claude/rules/orchestration.md). Build and release canon
v0.5.0 exactly as meta/decisions/0028-v05-binary-data.md decides it. main is at or after the commit
that holds that ADR. Go to the end: the tag, the reply handoff, the release notes, plan and state
updated. Stop only for a philosophy question for Louis: write it to meta/handoff/ and keep going on
everything it does not block. Never push and never install without Louis's word in this run.

READ FIRST, in this order, before any action
1. CLAUDE.md, meta/state.md, meta/plan.md ("v0.5: binary data").
2. ADR-0028: §0 (twice: it is your rulebook, with "What a high-effort orchestrator still gets
   wrong"), §1, §15 whole (rules, scripts, steps, waves, queues, grants, landing groups), §16, then
   each unit's section when you delegate it. The ADR is decision-complete: build what it says,
   never redesign. Every Decision binds. Every Spec text and ERRORS.md block is applied verbatim
   (S1, S2, or the unit §15.2 holds it to).
3. DOCTRINE.md §2-§5, .claude/rules/orchestration.md, .claude/rules/go.md.
4. meta/handoff/2026-12-01-louis-questions-v050.md (flagged calls and philosophy questions; every
   default is the ADR as written; an answer that changes one stops only the units it names).

ORDER
- §15.2: S0 (preflight: write /var/tmp/canon-v050/{heavy.sh,gate.sh,land.sh,status.sh,s4.sh,
  common.txt} verbatim from §15.1; land GATE-LAYOUT and GATE-CXXCONC; a baseline gate through
  gate.sh with a cold test cache, `go clean -testcache` first; record the gate's peak memory),
  S1 (spec sync, with its hold-back list), S2 (diag, with its hold-back list), then the units.
- A unit may start once every unit in its "After" column (§15.2's table, which binds over a
  section's own table) has landed on main, and its package queue is free.
- Start first (wave 1): PROJECT-BINTARGET, TYPES-CODEFIELD, ROOM-CHECK then BIN-TEXTS, ROOM-IR
  then BIN-IR-ENTRY, SYNTAX-DEFINESLET; then QA-ADDRSPLIT, ROOM-CPP, ROOM-GO, ROOM-TS, ROOM-EDIT,
  EX-GOMOD and IR-ARMONCE.
  The six ROOM units head their package queues: no unit adds code to those packages before them.
- Fill free slots with the debt units of §11-§13 and the coded tables of §5, each on its own
  package queue, as §15.2 lists them beside the critical path.
- Landing groups (§15.2's table) land together in one gate: LG-MULTIEMIT, LG-FNRESULT,
  LG-TPLKINDS, LG-RUNTIME, LG-GOREAD, LG-TSREAD; LG-FPV2, LG-MIGRATE, LG-CPPREAD and LG-DATALINK
  each land alone. A unit whose base predates IR-FPV2 reruns the `$schema` sweep on its new files.
- S4 (the mid-run long gates and the light Resource dry run) is a hard barrier after wave 18:
  nothing new starts until it has ended and its findings are units.
- TIDY-V05, then CLEANUP, are the last units of all; then §16, the release.

RULES THAT BITE (all in ADR-0028 §0 and §15.1; repeated because past runs broke them)
- Long jobs: run_in_background: true, never `&`/nohup; a heartbeat (CronCreate `*/20 * * * *`)
  while anything runs; each wake: ListAgents and every finished agent's output file, the running
  logs, free -g, df -h /tmp /var/tmp, uptime; act at once; refresh the status file. Release
  phases and S4's gates run chained in one background script, each phase with its own `exit=`
  line, so a usage limit stops no machine work.
- Caps: 5 builders, 3 reviewers, one builder per package (internal/ir by its file queues, §15.1);
  3 heavy runs through heavy.sh (the gate holds two); one gate at a time; no new builder or heavy
  run when available memory < 6 GB, swap > 17 GB, /tmp > 80%, or load > 40 from other sessions.
- Paste /var/tmp/canon-v050/common.txt whole into every brief (VERIFY lines with MemoryMax=3G,
  TMPDIR under /var/tmp/canon-v050/<UNIT>/tmp, CANON_REQUIRE_CXX=1 CANON_REQUIRE_TS=1; tests in the
  foreground; no wait loops, pgrep, pkill, &, stash, checkout --, reset; make audit-check and
  gofmt before reporting; "send your final report; do not stop without it").
- Constants room (§15.1, D-CONSTROOM): text of two or more lines in text/*.txt templates;
  per-kind text in a table keyed by types.Kind beside its dispatch; failure texts in errors.go;
  var tables in tables.go; only names, one-line formats and numbers in constants.go. A unit that
  would take constants.go or errors.go past 500 lines STOPS and reports the count; it never packs
  names, never adds a constants_<x>.go, never escapes the audit.
- Builders and reviewers never run make check or whole ./internal/ir or ./internal/gen/cpp.
- Batches: 2-3 reviewed units cut on gate-bNN in the gate worktree, audit-check green, then
  gate.sh; land only with land.sh, which fast-forwards main to the gated SHA only when the log's
  last line is `exit=0`; main does not move while a gate runs; uncommitted meta/ files never
  block a landing.
- Tiers (§15.2's table binds): opus for anything that changes what generated code computes,
  reads or refuses (every binary reader, encoder, decoder and lowering), and for check, eval,
  verify, edit; sonnet for tests, examples, guide, cleanups, tools; a sonnet builder failing
  review twice is replaced by opus.
- Review: every unit gets spec-reviewer (opus) unless §15.2 marks it "no review"; on a FAIL resume
  the SAME builder with the numbered findings, then the SAME reviewer on the fixes only.
- Failing test first: a unit whose first test does not fail on unchanged code STOPS and reports;
  except a pin (its section says how to prove it can fail) and the equivalence tests of §13 and
  the ROOM units (same result, less work or no golden moved: the cost assertion or the audit
  fails first). Prove failure by copying files aside and back, never with git stash.
- Before any ruling (a behaviour, a message, a spec sentence, a "reuse X"): grep DECISIONS.md
  (604 and up included), the governing spec table and this run's logs
  (meta/decisions/log-2026-*.md); paste the hits in the log entry; probe the CLI before ruling on
  a count. A ruling that changes a text goes to the unit's reviewer as a numbered item.
- The new-bug bar (§0): a generated reader that accepts what binwire refuses or the reverse,
  reads a different value, gives a different first refusal text in any target, or reads
  unvalidated bytes; a non-canonical encoder; a `canon decode` output that differs from
  `emit json`: each is fixed in v0.5 by a new unit, failing test first.
- Owed items: one line each in meta/owed-v050.md the same hour, with a unit name or
  "out: <reason>"; the status file and the reply are generated from it.
- Grants: §15.1's grant table names every non-package file a unit edits; a permission refusal is
  answered by re-delegating with the grant, never by asking Louis.
- Pause: wip-commit every worktree; the pause file lists per unit its round, tier, verdicts,
  outstanding findings, log paths and agent ids. Resume agents by SendMessage first.
- Status for Louis: meta/handoff/2026-MM-DD-v050-status.md after every landing, counts from
  status.sh, with a two-line chat summary; it states the flagged calls until he answers.
- Read-only outside this directory (Resource, Source, the services). Delete your scratch copies
  and probe binaries as units land; a landed unit's branch is archived under refs/archive/ and its
  worktree removed, never one that holds untracked or uncommitted work.

ESTIMATE (calibrated on v0.4: 105 planned, about 149 run, 103 active hours over 16 calendar days)
- 104 units planned in 26 waves (44 opus, 60 sonnet); expect about +40 added mid-run (review
  findings, fuzzers, integration).
- About 120-150 active hours to the last unit, S0-S2 (about 7 h) and S4 (about 5 h) included; a
  gate every 30-60 minutes; then the release, about 10.5 h.
```
