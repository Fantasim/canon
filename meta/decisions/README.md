# Decisions

Two logs, one per phase:

- **The spec phase:** [../../DECISIONS.md](../../DECISIONS.md) at the repository root is the
  decision log of the language and of the rules the implementation obeys (decisions 1–29 and
  on). It wins over every other document (DOCTRINE §2). Implementation agents never edit it; a
  needed change goes to Louis.
- **The implementation phase:** this directory holds the ADRs, one file per durable choice made
  while building the compiler that the spec leaves open (a package split, a harness convention,
  a tooling setup), named `NNNN-slug.md`, numbered in order, never renumbered or reused.

An ADR never overrides the spec; if a choice needs the spec to change, it is a Louis-call in
[../state.md](../state.md) and, once decided, a new entry in DECISIONS.md.

Format: a title `# ADR-NNNN — <subject>`, then Date, Status (`proposed`, `accepted`,
`superseded by NNNN`), and the sections Context, Decision, Consequences. Short; the reasons, not
the narration.

| ADR | Subject |
|---|---|
| [0001](0001-bootstrap.md) | The agent layer: CLAUDE.md, DOCTRINE.md, meta/, .claude/ |
| [0002](0002-api-session.md) | `api/session.go`: the API's glue to `internal/build` |
| [0003](0003-eval-conformance-api.md) | The evaluator's conformance API: test calls, vectors, TS mode |
| [0004](0004-api-testresult-check.md) | `api.TestResult` carries the static check findings |
| [0005](0005-wire-host-dependent-decoding.md) | `wire.Decoder`/`wire.Host` grow for dependent types in loaded data |
| [0006](0006-vm-structs.md) | `api/vm`: view-model structs generated from the schema |
| [0007](0007-api-origin-chain.md) | `api.Origin` gains the amendment chain, its text and cut frames; `ErrInputField` |
| [0008](0008-ir-field-patterns.md) | `ir.Field.Patterns`: every pattern of an input's alias chain |
| [0009](0009-check-info-broken-views.md) | `check.Info.BrokenViews`: which views hold an error |
| [0010](0010-edit-journal-recovery.md) | The edit journal: crash recovery and its threat model |
| [0011](0011-incremental-memo.md) | The incremental memo: one store, epochs, lineages |
| [0012](0012-formatter-region-settle.md) | Rewrite settles one section; the layout verdict is kept per tree |
| [0013](0013-rename-whole-file-layout.md) | A name rename splices tokens and lays the whole file out |
| [0014](0014-cpp-baked-and-text-files.md) | C++ baked data, constexpr lookups and text-file ownership |
| [0015](0015-past-types-name-retired-members.md) | `past E`: a type whose slots may name retired members |
| [0016](0016-past-ergonomics-implementation.md) | How `past`, poisoned-value edits, let-path refs and `@text` JSON are built |
| [0017](0017-shared-records-make-hooks.md) | Shared records across packages: make hooks, own readers, honest refusals |
| [0018](0018-frame-owned-collections.md) | Frame-owned collections: in-place element assignment without aliasing |
| [0019](0019-edit-memory-adopted-verdicts.md) | Edit memory: no analysis kept per op, layout verdicts carried across ops |
| [0020](0020-api-016-overlay-ctx-call-lang-roots.md) | API 0.1.6: overlays take a context, a per-call language, placed roots |
| [0021](0021-v019-robustness-release.md) | v0.1.9, the robustness release: every decision, and how the run builds it |
| [0022](0022-v0110-cpp-gap-release.md) | v0.1.10, the C++ gap release: enum helpers as tables, maps, optional elements, defaults, ref unions, macro names |
| [0023](0023-v02-trust-release.md) | v0.2, trust: `expect package`, checked decode and bounds, opaque enums, macro and wire names, owed bugs; how the run builds it |
| [0024](0024-v03-lean-generated-code-outline.md) | v0.3, lean generated code: the outline (superseded by 0026) |
| [0025](0025-v04-formulas-outline.md) | v0.4, formulas: the outline (superseded by 0027) |
| [0026](0026-v03-lean-generated-code.md) | v0.3, lean generated code: enum tables, a one-pass C++ reader, sorted baked lookups, pure TS, a function budget, a runtime stamp, `ordered_json`, kind constants, output templates, `canon lint`, a scale bench, owed bugs; how the run builds it |
| [0027](0027-v04-formulas.md) | v0.4, formulas: control flow, structured inputs and record results, one lookup rule and key reads, `sqrt`/`pow`, binary32 `Float32`, bit builtins, float templates, `bigint` fns, the floating-point contract by construction, conformance at scale and a formula fuzzer, the owed debts and speed fixes, language 0.2; how the run builds it |
| [0028](0028-v05-binary-data.md) | v0.5, binary data: the encoding `canon-bin/1` (`spec/BINARY.md`), `emit bin` and a copy choosing its mode, coded tables and `canon-fp v2`, eager C++ and Go readers and a lazy TypeScript one, presence bits in every record, one verdict in four readers, a bench and a real-data gate, ADR-0027's and the v0.4 run's owed lines, speed debts, the constants room; how the run builds it |
| [0029](0029-v051-bash-env.md) | v0.5.1, the `bash` and `env` emit targets: `spec/SHELL.md`, names, shell forms, quoting, the env value rule, ownership, real shells as the oracle, additive targets and point releases (D-TARGETLANG, D-POINTREL); how the run builds it |
| [0030](0030-v052-c-baked.md) | v0.5.2, the C target, `baked` and `types` (accepted 2026-12-21; DECISIONS 721-733) |
| [0031](0031-v053-c-data.md) | v0.5.3, the C target reads binary data (accepted 2026-12-22; DECISIONS 769-801) |
