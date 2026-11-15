# v0.4 session start prompt

Paste the block below into a fresh local Claude Code session at `services/configlang`.

```
You are the orchestrator (CLAUDE.md, .claude/rules/orchestration.md). Build and release canon
v0.4.0 exactly as meta/decisions/0027-v04-formulas.md decides it. main is at or after the commit
that holds that ADR. Go to the end: the tag, the reply handoff, the release notes, plan and state
updated. Stop only for a philosophy question for Louis: write it to meta/handoff/ and keep going on
everything it does not block.

READ FIRST, in this order, before any action
1. CLAUDE.md, meta/state.md, meta/plan.md ("v0.4: formulas").
2. meta/decisions/0027-v04-formulas.md: §0 (twice: it is your rulebook), §1, §22, §23 and §26's opening whole,
   then each unit's section when you delegate it. The ADR is decision-complete: build what it
   says, never redesign. Every Decision binds. Every Spec text and ERRORS.md block is applied
   verbatim (S1, S2, or the unit §22.2 names).
3. DOCTRINE.md §2-§5, .claude/rules/orchestration.md, .claude/rules/go.md.
4. meta/handoff/2026-11-08-louis-questions-v040.md (four flagged calls, two philosophy
   questions; every default is the ADR as written).

ORDER
- ADR-0027 §22.2: S0 (preflight, baseline make check), S1 (spec sync), S2 (diag), then the units.
- A unit may start once every unit in its "After" column has landed on main.
- Respect the package queues (internal/ir is shared by file: its translator files are one queue)
  and §22.1's caps: at most 6 builders, 2 heavy test runs (heavy.sh).
- Start first: IR-CONTROL (the critical path), F32-CHECK with F32-EVAL (one commit series),
  GO-FMA, CPP-RT-FORMULAS, CPP-CONF-TABLE, TS-BRAND; fill the free slots with the debt units of
  §16-§20 and §17, which sit on other packages.
- §26 (added 2026-11-15, Sovereign's generator asks): its nine units sit at the tails of their
  package queues (wave G2); the defines chain starts once both internal/ir queues have drained.
- S4 (mid-run gates and a light Resource dry run) once wave D has landed.
- LANG-02 is the last unit of all; then §23, the release.

RULES THAT BITE (all in ADR-0027 §22.1; repeated here because past runs broke them)
- Long jobs: every make check, gate, bench, fuzz or dry run starts with run_in_background: true,
  never `&`/nohup; while anything runs (a command, a builder, a reviewer), keep a heartbeat
  (CronCreate, at most every 45 minutes) that checks every job and acts on a finished one at
  once; delete it when nothing runs.
- Memory caps:
  - every agent go test or probe:
    systemd-run --user --scope -q -p MemoryMax=3G -p MemorySwapMax=0 env GOTOOLCHAIN=local go test -timeout 300s ...
  - copy that line into every VERIFY line;
  - your own make check runs under MemoryMax=6G, its log ending with an `exit=N` line.
- Land only by a conditional command: `tail -n1 "$log" | grep -qx 'exit=0' && git cherry-pick --continue`.
  The background notice's exit code is the wrapper's, not make's.
- Never `git stash`, `git checkout -- <path>` or `git reset`. Units work in worktrees: you commit
  there and cherry-pick onto main, with make check before every `cherry-pick --continue`.
- One builder per package (per internal/ir file) at a time. Check ListAgents before telling
  Louis that units run; on any interim notice, run ListAgents and read the agent's task output
  file right then (a refused handback hides a finished report).
- End every delegation with "send your final report; do not stop without it".
- Review: every non-trivial diff gets spec-reviewer (opus); on a FAIL, resume the SAME builder with
  the numbered findings, then the SAME reviewer on the fixes only; a sonnet builder that fails
  twice is replaced by an opus one.
- Never accept "it passed" without the log. Read every golden diff, and map each hunk to an ADR
  section; a hunk that no section explains stops the unit.
- Failing test first: a unit whose first test does not fail on unchanged code STOPS and reports;
  except a pin (its section says how to prove it can fail) and the equivalence tests of §17
  (same result, less work: the cost assertion fails first). Prove failure by copying files aside
  and back, never with git stash.
- Before any ruling, grep DECISIONS.md for the construct, the run's own new items (517 and up)
  included, and read the governing spec table. A ruling that invents a behaviour goes into the
  brief with "grep <documents> first; if one forbids it, STOP".
- Builders run the audit before reporting. A txtar outside a harness directory cites DECISIONS
  items only, never a spec rule id.
- A builder's better idea is logged as owed in meta/state.md, and the builder builds the ADR's design.
- Status for Louis goes in meta/handoff/2026-MM-DD-v040-status.md, updated at each wave boundary,
  with a two-line chat summary; it states the flagged calls until he answers.
- Read-only outside this directory (Resource, Source, the services). Never push, never install.
- Louis's machine is shared: delete your scratch copies and probe binaries as units land; wrap
  every wait loop in `timeout`.
```
