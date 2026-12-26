# Decisions

Decisions taken while designing Canon. The spec follows them; changing one means changing
this file first.

## 2026-09-23 — Developer experience and philosophy

1. **The law lives in one central repository.** Every `.canon` file lives there, organized by
   domain. Data not yet converted (e.g. the 6,945 item files in Resource) stays where it is and
   is read by path until its domain moves into `.canon` (decision 11). `canon build` writes the generated Go, C++ and TypeScript into each consumer repo.

2. **Go, C++ and TypeScript receive generated code.** Other consumers (Lua bot scripts) get
   config through a program that already has it.

3. **Clean names in Canon, legacy names on the wire.** `heal: Int @json("nHeal")`. The studio
   shows "Heal", C++ gets `GetHeal()`, Go gets `Heal()`, data files keep `nHeal`. Renaming a
   Canon field therefore never rewrites data files.

4. **Generated types are read-only, always.** Every field is private and gets a getter; there
   is no setter and no opt-out. C++ getters follow the codebase convention (`GetXxx() const`);
   Go getters follow Go's (`Xxx()`); TypeScript uses `readonly` properties on frozen values.

5. **Legacy C++ structs: a per-struct toggle, from `const` to getters.** Each record chooses
   `@cpp(access: fields | both | getters)`:
   - `fields`: the hand-written struct stays; Canon fills it and lookups return `const`, so every
     existing read (`p->dwItemKind3`) compiles and every write is a compile error;
   - `both`: Canon generates the struct with the legacy public members **and** getters, so new code
     uses getters while old reads keep working;
   - `getters`: members are private; the compiler lists the reads left to migrate.

   Legacy systems start at `fields` and move to `getters` little by little, struct by struct.
   This is C++-only: Go cannot make a whole object read-only, so Go's hand-written config structs
   (e.g. sovcommon/teamboard) are replaced by generated getter types; TypeScript gets the same
   guarantee from `readonly`. Measured scale: `ItemProp*` appears 1,184 times (69 const today);
   `GetItemProp` is called 484 times.

6. **Canon is the law.** If data is wrong it is an error, even where a loader tolerates it
   (skips, clamps, falls back). Loaders can be simplified over time since they only receive
   checked data. Intentional exceptions are written as named `warn`s.

7. **Relevance comes from types, generated from the data.** An item's kind decides which fields
   exist (a material cannot carry attack speed). The first version of each kind is generated from
   the existing items by `canon infer`, permissive by design so the first build passes, then
   tightened in small reviewed steps. The data files do not change: the wire stays flat. The
   studio shows a kind's commonly used fields first and the rare ones under "More".
   [amended by 188]

8. **Documentation is expected.** A public type or field without a `///` doc comment is a
   warning. Descriptions from the existing JSON Schemas and overlays are imported during
   migration, so most start documented.

9. **The studio serves developers and designers.** Designer-facing labels and help must make
   sense without knowing the C++; French translations are expected (missing ones are warnings).
   Technical fields go in `advanced` groups.

10. **Everything moves to Canon.** The end state: every config source is `.canon`, every loader
    is generated, validation exists only in Canon, and no runtime can modify config. The phases
    are an order of work, not options:
    1. Canon validates everything. `validate.py`, the JSON Schemas, the `x-` rules, the Lua
       rules and the studio overlays are deleted.
    2. Sources are converted to `.canon`, domain by domain (decision 11).
    3. Hand-written loaders are replaced by generated ones; legacy structs start in `fields` mode
       and move to `getters` struct by struct (decision 5).
    4. New systems use the generated classes directly.

11. **Data sources move into `.canon`, domain by domain.** The runtime never reads source files,
    only what `canon build` emits, so converting a source changes nothing for the server.
    `canon convert` turns loaded JSON into `.canon` source losslessly (one file per entry stays one
    file per entry), and the round-trip check proves it. Until a domain is converted, its JSON is
    read with `load`. Domains are converted one at a time, each with its round-trip proof, so a
    failure is always local to one domain.

12. **The studio edits values, never text.** It asks the compiler to set a value at a path, add
    or remove an entry; the compiler re-prints only what changed, in the canonical layout, and
    keeps comments. The same edit API works for `.canon` sources and for JSON sources, so
    `jsondoc`'s byte-preserving writes are no longer needed (JSON files are normalized to the
    canonical layout once). Views drive the screens, not the writing.

13. **No built-in data migrations.** Renaming a field never touches data (decision 3). Other
    changes (a wire name, a unit) are rare and codebase-specific: one-off scripts, reviewed like
    any change.

14. **Generated C++ is C++17 and never copies to read.** 57 of the 77 C++ projects build as
    C++17. Getters return scalars by value and everything else by `const&` (or `const T*` when
    optional); table lookups are binary searches over `std::string_view`, without allocation;
    data-mode tables load as a `std::shared_ptr<const …>` snapshot, so a reload is a pointer swap.

15. **Paths use named roots.** `project.canon` declares `@resource`, `@source`, `@services`…, so
    `load` and `emit` paths read `@resource/Server/...` instead of `../../../../..`.

16. **Reloadability is declared in the `.canon` file.** A value is loaded once unless marked
    `@reload`, which promises that runtime code keeps ids, not pointers, across a tick. Canon
    refuses `@reload` on data mapped to a legacy C++ struct in `fields` or `both` mode, because
    legacy code caches raw pointers to those (13 struct members do today). Reloadable values of
    one emit swap together as one immutable snapshot.

## 2026-09-23 — Triage of the implementability audit

The audit (AUDIT.md, 206 findings) and the studio mockup (meta/spec-phase/mockups/studio.html, 50 view gaps) were
triaged before writing the companion documents.

17. **Optionals are strict.** A `T?` is never used where a `T` is expected. Code proves presence:
    a `!= none` test narrows a local or an immutable path inside `if` (statements and
    expressions), `and`, `while` and comprehension `if` branches; `x ?? fallback` supplies a
    value; postfix `x!` asserts presence and is `E4001` at that expression if it is `none`.
    Examples are fixed accordingly. (Replaces AUDIT TYP-01's lenient default.)

18. **`canon fmt` never aligns columns.** One space after `:` and around `=`; no padding to line
    values up. A one-value edit must produce a one-line diff. Examples are reformatted.
    (Settles AUDIT FMT-01.)

19. **Every other proposed answer in AUDIT.md is accepted as written**, except:
    - **TYP-21 assets:** matching is exact and case-sensitive; a case-only match is the same error
      as a missing file (`E3701`). Legacy case drift in data is fixed by a one-off script, not by
      the language.
    - **CNF-02 runtime errors in translated code (C++):** no exceptions. Generated checked
      helpers call `canon::OnEvalError(code, message)`, a replaceable handler whose default logs
      and calls `std::abort()`. Go panics with `*rt.EvalError` (the generated `rt` helper package); TypeScript throws.
    [amended by 436]
    (Amended by 586: in generated C++ a call that has signalled starts no loop.)

20. **The mockup's view gaps are closed with the agent's proposed sentences** (reported with the
    mockup), except gap 34 (asset letter case), which follows decision 19.

21. **Parallel legacy fields are real data.** `@json(pairs: ["dwDestParam{i}", "nAdjParamVal{i}"])`
    turns numbered wire keys into a list of records (`bonuses: [Bonus]`); code, checks and the
    studio all see the list. The view `row` alternative is dropped.

22. **A type can have a default editor.** `widget time_of_day(value: TimeOfDay) default` in the
    studio package applies to every field of that type; a view can still override it.

23. **The compiler lives at `github.com/fantasim/canonlang`** (Go module path, lower case). The
    language keeps the name Canon.

24. **Every other choice the documentation agents marked [confirm] is accepted**, as listed in
    `meta/spec-phase/review/ACCEPTED-CHOICES.md`. Where two agents disagreed, that file records which answer won.

25. **The compiler's own Go code follows the fleet's code doctrine** (`sovcommon/tools/sovaudit`,
    `fleet/DOCTRINE-code.md`):
    - functions ≤ 60 lines, ≤ 5 parameters, ≤ 3 results, nesting ≤ 3; files ≤ 500 lines;
    - no literal twice and no bare numbers but 0 and 1, with constants in `<pkg>/constants.go`;
    - sentinel errors in `<pkg>/errors.go`, wrapped with `%w`;
    - nothing exported that only its own package uses; no dead code, commented-out code or TODOs;
    - comments ≤ 3 lines that say why, with no file headers outside `doc.go`;
    - every package has a `doc.go` and an example test;
    - the ratchet baseline in `.sovaudit/`.

    sovaudit is **copied into the project** as `tools/audit` (its own Go module) and customised
    for a generic compiler repo:
    - fleet-only lanes are removed: comparisons against sovcommon and other services, Svelte and
      front-end rules, meta/ census;
    - "sovcommon first" becomes "standard library first";
    - generated goldens and testdata are excluded.

    `make check` = `gofmt -l` empty, `go vet`, `go test`, generated goldens diff-clean, and
    the auditor (`cd tools/audit && go run . check --repo ../..`, wired as `make audit-check`). Everything is in the public repo, so every contributor gets
    the same gate.

26. **The audit takes the strictest technically sound option; there are no exemptions.** All
    code is written by agents, and strict rules keep them from making mistakes.
    - Numbers: only 0 and 1 may appear bare.
    - A lexer or parser never grows past the size limits: dispatch over token kinds is
      table-driven (an array of small handler functions indexed by kind), and precedence and
      keyword tables are data in `constants.go`.
    - `// sovaudit:ignore` stays possible, with a reason, but the ignore count is ratcheted:
      it may never grow, and the target is zero.
    - Rule thresholds live in one data file, not in code, so a future UI can adjust them.

27. **Diagnostics are catalogue data, enforced end to end.**
    - `spec/ERRORS.md` is the single source; `internal/diag/codes.go` is generated from it and
      diff-checked by `make check`.
    - Code reports `diag.E3501.At(span, args…)`; no diagnostic message text appears anywhere else
      (audit rule).
    - Every catalogued code has at least one test that produces it (audit rule, ratcheted from
      M0).
    - Go sentinel errors in `errors.go` remain for Go-level failures only (I/O, stale revision,
      API errors), and the `err-*` rules apply to those.

28. **Git with one GitHub remote.** `configlang/` is mirrored to `origin`
    (github.com/Fantasim/canon) so Claude Code cloud sessions can work on it. Only Louis or the
    local orchestrator pushes `main`, after a green `make check`; a cloud session pushes only its
    own `claude/*` branch, never `main`, never a force-push, and CI (`make check`, `-race`) gates
    it before it lands. No other remote. Commits are small, happen after a green `make check`, and
    use `feat:`, `fix:`, `docs:`, `chore:` and similar prefixes. (Amended 2026-09-25 by Louis.)

29. **Real game data never enters git.** Copies of real Resource data used for tests live in
    `testdata-real/`, which is git-ignored and used by opt-in targets (`make check-real`).
    Committed fixtures stay small (`examples/_fixtures/`). Resource, Source and every other
    service are read-only from this project. For cloud sessions, `testdata-real/` is mirrored in
    the private repository Fantasim/canon-testdata, fetched at session start when
    `CANON_TESTDATA_TOKEN` is set; it never enters `canon`'s history. (Amended 2026-09-25 by Louis.)

## Decided without Louis (autonomous session 2026-09-23 night), to review

Choices made while Louis was away are listed here, each with its reason, so he can overrule them.

30. **ERRORS.md holds every message, typed.** Each range has a codes table (with a `Package`
    column) and a messages table (`Code | Variant | Args | Template`); a code with several
    wordings has named variants, arguments are `name:Type` from a closed set of 15 types
    (`Name`, `Type`, `Value`, `Expr`, `Loc`, `Kind`…), at most 4 per message, closed word sets are
    a generated `diag.Kind` enum, and each variant is a typed constructor `diag.E2103.AtNone(span,
    …)`. Owning documents keep only the trigger. Reason: one source a generator can check and
    compile, with no English left to callers (DECISIONS 27).

31. **Rendered messages are plain text.** No Markdown quoting in templates: names print bare,
    values in their canonical text (strings quoted), so `E3501` reads `unknown key
    "II_SYS_SYS_SCR_FARM3" in resource.vocab.items`; the samples in SPEC, CLI and API were
    updated. Reason: the goldens already had no backticks, and one rule beats per-code habits.

32. **The fixed texts that generated code signals are catalogued too** (ERRORS.md §1.6), and
    `diaggen -runtime` checks the runtime helper texts against them. Reason: DECISIONS 27 allows
    message text nowhere else, and those helpers held 16 unlisted texts.

33. **`W1640` fires only for selected packages with an `emit view`**, like `W1701`; no golden
    changes. Reason: a package without a view model is not a studio concern, and M1's teamboard
    golden stays exact.

34. **Two injection seams, no more.** `check.Folder` (eval folds constants during checking,
    TYPES §15) and `eval.Host` (build supplies load and verify); `value` moves above `check` in
    the package table, `infer`/`convert` above `cli`. Reason: TYPES requires both calls and the
    dependency rule forbids the imports; injection keeps one evaluator.

35. **`?.` warns on a non-optional receiver segment, and a chain ending on an optional is not
    wrapped twice** (`w?.item.id`, never `w?.item?.id`). Reason: the report's answer; it gives
    every example one reading.

36. **A `ref` into a keyed list is not a finite parameter**: such a function is translated, and
    its ref parameter is `E9006`. Reason: stricter than adding keyed lists to lookup domains,
    which would need a key-to-ordinal map at run time that tables (id enums) do not.

37. **Emit rules are checked by `canon check`** (stage E builds and validates every emit's IR;
    only `E8001`/`E8152` wait for the write), emit options are a typed built-in schema, and an
    unknown emit target is `E8003`. Reason: `check` and `build` must report the same findings.
    [amended by 355]

38. **`ItemElement` gets clean member names with legacy wire values** (`NONE = "_NONE"`…) rather
    than `@cpp(name:)` overrides. Reason: DECISIONS 3, and one fix for every target.

39. **Imports are per file** (as in Go); `E2005` applies within a file and against the package's
    declarations. Reason: game.items imports `studio` in two files, and file-local imports keep a
    file readable alone.

40. **`fail` is a predeclared identifier** (GRAMMAR §4.2 wins over TYPES §3.3); `warn` and `load`
    stay reserved. Reason: the grammar owns lexical categories, and the reserved-word set stays
    unchanged.

41. **`canon fmt` never moves a field's annotations to their own line when a method or check
    follows**, since GRAMMAR §3.1 rule 4 would read them as that item's prefix. Reason: keeps
    every formatted file a fixed point with one meaning.

42. **Generated-code texts:** the C++ conformance message keeps its `<package>: ` prefix
    (documented: every package prints to one stderr); the schema-mismatch error ends without a
    period in all three targets (Go's convention); TS test files write -2^63 as
    `-9223372036854776000`. Reason: one text per target, fixed by the spec.

43. **C++ layout is fully specified:** a table of every fixed comment per target, a
    declare-before-use order, and an include rule (every standard name a file uses, sorted), which
    adds `<cstddef>` to `pipeline.gen.cpp`; the missing docs and the store's `friend` were added to
    the goldens. Reason: goldens are byte-compared from M2.

44. **CLI text formats are exact:** `test` prints each failing `expect` with its location and
    `expected:`/`got:` lines, `explain` and `refs` separate columns by two spaces without padding,
    and the samples now come from the examples (resourcestudio's port, the moonstone refs).
    Reason: they are goldens (CLI-03).

45. **`Evaluate` has a JSON form**: lowerCamel tags in `api/canon.go`, every result key written,
    empty collections as `[]`/`{}`. Reason: the studio client and the API must agree at M4.

46. **`types.Kind` follows TYPES §2 exactly**; an asset is a `String` refinement, not a kind, and
    a keyed list is a `List` with `KeyedBy`. Reason: consumers need `Pair`, `VariantKind`,
    `DepUnion`, `None`, `Error`.

47. **rules.canon loads GuildTalentTree with `partial: true`** instead of typing its five unused
    keys. Reason: the rules package ports rules, not the talent-tree schema, as its other loads do.

48. **`ErrSyntax` is specified now and coded in the M0 split**; `api/doc.go` is added now. Reason:
    added alone, the sentinel is an exported name no other package uses, and an example test
    alone makes `deadcode -test` flag every API stub; both are new audit findings the ratchet
    refuses.

49. **Runtime helper texts are data files** (`runtime/*.txt`, embedded, written under their real
    names). Reason: DECISIONS 26 allows no exemption, and data is outside Go tooling and the
    auditor.

50. **`make check` gains `diag-check`, and `goldens-check` checks every MANIFEST now**; a
    written `canon.lock` is listed in its example's MANIFEST. Reason: no gate is a stub where
    something can already be checked.

51. **Text corrections to binding files:** DECISIONS 17 says "`if` (statements and expressions)
    … comprehension `if`" instead of the non-existent `?:`, and the triage line says 206 findings
    (AUDIT.md's recount). Reason: the wording was wrong, not the decision.

52. **The studio mockup stays out of git.** `meta/spec-phase/mockups/studio.html` embeds the full
    real item index (6,943 items) and real icons, so it is git-ignored under DECISIONS 29. It stays
    on disk and at the published private page. The small fixtures in `examples/_fixtures/` follow
    the model Louis approved and are committed. The working documents of the spec phase
    (AUDIT*.md, MOCKUP-GAPS.md, review/, mockups/) moved to `meta/spec-phase/` to clear the root.

53. **Rule thresholds are the limits, in `tools/audit/thresholds.tsv`, and only rise by a
    maintainer's commit.** The file holds every number a rule compares a measurement against
    (20 keys, gocognit's and dupl's limits included, which the stock lane renders into
    golangci.yml); detection parameters (how many words prove a decision comment kept, what
    counts as a one-word constant) stay constants, since they define a rule rather than bound it. Rows are `<key><TAB><value>`,
    every key exactly once, values positive integers; any other row stops the tool. A higher
    value is always looser, so `baseline-guard` fails a raise against the base revision.
    Reason: decision 26 wants limits as data, and data nobody guards is an exemption.

54. **`diag-message-inline` flags five things outside `internal/diag`, tests included**: a
    string literal (or `+` chain of literals) holding a code token; one holding a fixed run of
    a catalogued template of at least `diag-text-words` (4) words, or a §1.6 text; a `fmt` call
    in any argument of a diag function or method (types resolve stored builders); a literal
    with whitespace in such an argument; a hand-built `diag.Finding`/`Related`/`Def`/`Variant`/
    `Arg` or an assignment to a diag `Message` field. Comments may cite codes. Reason: each is a
    way to put English or a code beside the registry; 3-word runs ("does not exist", "out of
    range") would flag ordinary Go error text, and a hit at 4 costs only a rewording.

55. **`diag-code-untested` judges the codes the compiler reports; `diag-code-unreported`
    (observe) counts the rest.** A code is reported once non-test code names `diag.E3501`
    (or a runtime helper text holds it), and tested only by a `<CODE>_<n>.txtar` in its owning
    package's `testdata/findings/` whose `findings.txt` holds it (IMPLEMENTATION-PLAN §7.2); a
    Go test naming the constructor does not count. Reason: baselining the 298 untested codes
    needs a hand edit of the baseline (`--init` refuses an existing one, `--tighten` never adds,
    `baseline-guard` fails an added entry), so the ratchet starts at zero and every newly
    reachable code must bring its test; at v0.1 `diag-code-unreported` turns enforce, and the two
    rules at zero mean every code is tested (decision 27).

56. **`ignore-count` counts every suppression a pinned tool honours**: `sovaudit:ignore(-file)`,
    `//nolint`, `//lint:ignore`, `//lint:file-ignore`, `#nosec`, `//gosec:disable`,
    `//exhaustive:ignore`, `//revive:disable`, in comments only. `//canon:unordered` is not
    counted: DOCTRINE §5 requires it on an order-free map range, and counting it would forbid
    what the doctrine asks for. Reason: an uncounted syntax is a way around the ratchet.

57. **`diag.Variant.Template` keeps the escapes of ERRORS.md §1.2** (`{{`, `}}`, `\\`, `\n`):
    it is the text between the backticks, not its rendering. Reason: ERRORS.md §2.2 says
    "unescaped", but an unescaped template cannot tell a literal `{name}` from a placeholder
    (`W1604`, `E1623`), so neither the renderer nor the round trip could read it back.

58. **`diaggen` lives in `internal/diag/catalog` (reading, validation, generation) behind a thin
    `internal/diag/cmd/diaggen`, and writes two files**: `codes.go` and `codes_test.go`, the
    table that calls every constructor once; `make diag-check` regenerates both into a
    temporary directory and diffs them. Runtime codes get a variable with `Def()` and no `At`.
    It refuses more than ERRORS.md §2.1 lists: a code outside its section's range, a runtime
    code not owned by `gen` (or `gen` on another code), an argument named `span`, message rows
    out of the codes table's order, a malformed separator row; its retired set adds `E3014`
    and `E3319`. The package list is read from IMPLEMENTATION-PLAN §3, sub-packages its rows
    name included (`eval/std`, which ERRORS.md uses). Reason: one reader of the §3 table for
    the generator and the dependency test, every constructor exercised by a generated test,
    and each extra refusal is a catalogue that could not be what its author meant.

59. **The dependency rule as tested** (`internal/testkit/deps_test.go` over `go list -deps`):
    a package imports rows above its own or its own row (a package and its sub-packages; a
    directory belongs to its nearest listed ancestor, so `diag/cmd/diaggen` is `diag`'s);
    `testkit` imports anything; a module package in no row fails (so `api/vm` needs a row
    before it lands); `unsafe` and `C` are refused; every import outside the module and the
    standard library, test imports included, must be a package of the Choice column of §11
    (the `go.lsp.dev` fallback is not allowed until it is listed). The test stats every Go
    file so the test cache cannot hide a new import. Reason: the strictest reading of §3,
    §11 and `.claude/rules/go.md` §7 that a test can hold.

60. **Package names under `internal/gen/` are `jsongen`, `gogen`, `cppgen`, `tsgen` and
    `viewgen`; `internal/eval/std` is `std`.** Reason: `go` is a keyword, and `json` would
    shadow `encoding/json` in the very package that writes JSON; one suffix for all five.

61. **Skeleton packages carry an empty running Example** (`func Example()` with an empty
    `// Output:`) until their milestone gives them an API; no constant or sentinel is written
    before code uses it. Reason: `pkg-example` requires an Example now, and an exported name
    made only to be shown would be the premature surface `exported-but-local` forbids.

62. **Until M1, `cmd/canon` answers every invocation with one line on stderr and exit 2** (a
    usage error, CLI.md §2.5). Reason: a `main` package needs a `main` for `go build ./...`,
    and an empty `main` exiting 0 would claim success; the cobra tree lands with `internal/cli`.

63. **M0.3 writes only what `codes.go` needs of the M0.4 contracts**: `source.FileID`, `Pos`
    and `Span` exactly as IMPLEMENTATION-PLAN §4.1 sketches them, and in `diag` `TypeArg`,
    `ValueArg`, `Builder` (it records its constructor call) and `Message` (it holds its
    builder, so a nested message is rendered with the outer finding's file set). Rendering,
    `Report`, `Bag` and `Finding` are M0.4's, with the table test that renders every message.
    Reason: the generated constructors cannot compile without these, and nothing more is used.

64. **`fixturegen` follows an embedded list, `fixtures.tsv`**, with one method tonight,
    `defines` (the include guard and the listed `#define` lines, byte for byte, in the real
    header's order); it fails without `testdata-real/`, writes nothing unless every fixture
    extracts, and refuses a fixture tree over 300,000 bytes. The JSON and text fixtures stay
    hand-trimmed until a row-selection method is designed. Reason: DECISIONS 29 and
    IMPLEMENTATION-PLAN §7.3 (deterministic, fixed list, small), with no method guessed.

65. **CI is `.github/workflows/check.yml`**: `make check`, then `go test -race ./...`, on Go
    1.25 with `GOTOOLCHAIN=local` and a full clone (the baseline guard needs history). Reason:
    the module is published at github.com (DECISIONS 23); IMPLEMENTATION-PLAN §13.4 mentions
    GitLab for the benchmark runner, which stays open. `go.mod` now reads `go 1.25.0` and
    requires `golang.org/x/tools` for `txtar` (§11).

66. **An API stub with an error result returns an `*InternalError` (`ErrInternal`, message
    "unimplemented") instead of panicking; one without an error result still panics.** Reason:
    API.md X2 lets no panic cross the API boundary where an error can carry it, and the
    Examples must run through the entry points (decision 67).

67. **The API's Examples all run** (each has an `// Output:`): the ones for implemented helpers
    (constructors, error texts, `Version`) print real output; the others open `examples/` through
    `FindProject`, get the stub error and print nothing, so they need their real `Output` at M4.
    Their edits are `DryRun` and their builds `Check`, so running them never writes. Reason:
    `go test` lists only Examples with an output comment in the test main, so a compile-only
    Example is no root for `deadcode -test` and leaves every stub `dead-unreachable`.
    [amended by 111]

68. **`api/canon.go` keeps its name and holds what IMPLEMENTATION-PLAN §12.4 calls
    `project.go`** (options, FS, Project, open and close, packages, revisions, overlays). Reason:
    API.md §1, CLI.md §5 and README.md link `api/canon.go`, and agents may not edit the first
    two; a rename would be three `dead-link` findings. It becomes `project.go`, the links
    pointing at `api/`, when Louis next edits those documents.

69. **API enum types are declared in `api/constants.go`, each above its constants**
    (`Severity`, `ValueKind`, `OriginKind`, `EditMode`, `Reason`, `RefKind`, `OpKind`,
    `ChangeKind`, `EventCause`, `Target`, `OutputStatus`), with `None`. Reason: `const-placement`
    puts the values there, and Go declares an enum type with its values.

70. **API doc comments are one line per exported declaration, citing the API.md rule; a field
    comment stays only for a fact API.md does not state; stub bodies are written as blocks.**
    Reason: `comment-ratio` (20%) and `comment-adr-narration` (a `§` only on a one-line
    comment); API.md is the documentation, and a one-line doc over a one-line body is 50%.

71. **`Version()` is implemented** (compiler `0.1.0`, language `0.1`, the three format
    strings, the commit from the binary's `vcs.revision`), and `ViewModel.Decode` wraps the
    JSON error with the package name. Reason: API.md §14 and CLI.md §3.14 fix every value of
    `Version`, whose Example must run; `wrapcheck` refuses an unwrapped error.

72. **`source` (M0.4) numbers files from 1 and normalizes on entry.** `NoFile` (0) is no file;
    `FileSet.Add` turns `\r\n` into `\n` (a lone `\r` and a BOM stay for the lexer's `E1124` and
    `E1123`), makes both paths `/`-separated, refuses content past `MaxInt32` bytes with
    `ErrFileTooLarge`, and is safe for concurrent `Add` and `File`. `Locate` resolves a `Span` to
    a `Location` (display path, line, column, end line, end column: API.md §1.3's shape) for
    `diag` and `api`; `Span` gains `Len`, `Contains`, `Cover`. `File.Path` is given by the caller:
    the `@root/...` display-path helper lands with `project` (M1), which knows the roots. Reason:
    §4.1's sketch, with the one error a byte offset of `int32` forces and no guessed root logic.

73. **Tokens and trivia (M0.4).** An interpolated string is several tokens: `STRING_HEAD`, the
    expression's own tokens, an optional `FORMAT_SPEC`, then `STRING_MID`… `STRING_TAIL` (the same
    four for multiline strings), so every node of an interpolation names tokens of `File.Tokens`.
    `DOC` lines are trivia (`TriviaDocComment`), not tokens; a BOM is `TriviaBOM`; a character no
    token starts with is an `ILLEGAL` token; the separator pass's `NL` is a zero-width token with
    no trivia. A token's trailing trivia is its spaces and comments up to the line break; the break
    and everything up to the next token are that token's leading trivia, read back from the bytes
    (`File.AppendTrailing`, `File.AppendLeading`; DECISIONS 371). Line-break counts are not stored:
    they are the line numbers of the two tokens. Reason: a flat, lossless stream (§4.1, GRAMMAR §10)
    in which FORMATTER §8.1's attachment is read off the tokens.

74. **The node contract (M0.4).** `Node` is `First`, `Last`, `Kind` and an unexported `children`
    method (the closed set, and the walker's per-type dispatch: `Walk`, `Inspect`, `Children`);
    `NodeKind` has one value per node type, printed as the type's name. `File` is the root node,
    so §4.1's field `Kind FileKind` is named `FileKind`. Nodes embed `Bounds{From, To}`; a node
    whose list brackets are not its own bounds records them as `Delims`; a `DocComment`'s bounds
    are its host token and `File.Span` gives its own lines. Reason: every node walkable and
    spanned, with no size-limit exemption for a type switch over 119 kinds.

75. **The node set differs from §4.1's list, each time as GRAMMAR.md requires.** Fourteen added:
    `AnnotationList`, `RecordBody` (records and cases share it), `AmendSegment`, `ProjectEntry`,
    `ProjectList`, `ProjectMap` (GRAMMAR §7: project values are not expressions), `ViewPlural`
    (`plural`, MOCKUP-GAPS 25), `ViewColumn`, `ViewFilter`, `TypeArgs`, `TypeArm` and `StmtArm`
    (arms typed by position, beside `MatchArm`), `ParenType` (FORMATTER §11 keeps parentheses),
    `ExprBody`; `Interp` and `File` are nodes too. Two removed: `ItExpr` (`it` is an ordinary
    identifier, GRAMMAR §4.2 over the list; `check` resolves it, `E2109`) and `MapComp` (GRAMMAR
    §5.12: a comprehension is a `BraceLit` with `Clauses`, as `check.Info.Literals` already
    assumes). Contextual keywords stay `IDENT` tokens; a node keeps them as a `Tok` or an `Ident`,
    and records a keyword alternative as a `TokenKind` (`CheckDecl`, `Pattern`, `CompClause`,
    operators) rather than a new enum. `Modifiers` holds `local`, `export`, `retired` wherever one
    may appear, for `E1133`. Reason: GRAMMAR §10 (one node per production, lossless) wins on
    behaviour; the production table test holds every GRAMMAR production mapped to node kinds and
    every kind to a production.

76. **Literal nodes carry exact values.** `IntLit` a signed `*big.Int` (unary `-` folded),
    `FloatLit` the decimal `Coef × 10^Exp` (a `big.Rat` of `1e999999999` would exhaust memory),
    `DurationLit` signed milliseconds, `StringLit` decoded parts, `RegexLit` the body with `\/`
    replaced. A shorthand lambda's body is its postfix chain, rooted at a `SelectorExpr` whose `X`
    is nil; `else if` chains are an `ElseIf` field. Reason: GRAMMAR §2.4–§2.7 (the lexer holds
    exact values, nothing rounded) with a bounded representation.

77. **`types` (M0.4) is a representation with its text form, no judgment.** `R(args)` is
    `*types.AppliedRecord` of kind `Record` (TYPES §2 lists `R(args)` under `Record`) and
    `F(args)` a `*types.TypeAppType` of kind `TypeApp`, where §4.2 folded both into one struct.
    Type arguments are resolved stable paths (`types.Arg`: parameter, earlier field or map binder,
    then fields), and a type function holds its resolved `Scrutinee` and `Arms`, not the syntax of
    its `match`: verify, the IR and the fingerprint read them without resolving again. `Underlying`
    and `Base` strip the top layer only; a `Refined` holds one written refinement (range, pattern,
    `where`, asset) and a refined named type nests them; an `Alias` has no parameters (that is a
    `TypeFunc`); `LitUnionType`'s alternative is `Of` (a field `Base` clashes with the method).
    Collections are interned by the checker: two refs have the same target exactly when their
    `*Collection` pointers are equal. A field carries its wire mapping resolved (`Wire`,
    `WirePath`, `Inline`, `NoneWire`, `Unit`, `Enc`, `Pairs`), so `JSONCase` and `HasDefault` are
    gone; target annotations stay raw (`Annotations`) for `ir`. `Identical`, `Assignable` and
    `Join` (§4.2) land with the checker in M1, as sketched: written now they would be stubs.
    Reason: the strictest typing of §4.2 that compiles, with nothing dead.

78. **Canonical type text.** Names are package-qualified; a ref prints its collection
    (`ref teamboard.statuses`), or its element type when it is resolved in an enclosing record
    (`ref resource.rules.TalentNode`), so two refs into different collections never print alike
    (`E3309`); a `where` prints its source text; the unwritable kinds print `Kind(V)`, `Pair(A, B)`,
    `F(*)`, `none`, `_`, and the error type `invalid`. `FloatText`, `DurationText` and
    `QuoteString` (STD-06) live in `types`, the lowest package that prints them (refinement
    bounds), and `value` uses them. Reason: TYPES.md prints types in Canon syntax without fixing
    these cases, and one text form avoids a second formatter.

79. **`value` (M0.4): pointer values, the pointer is the instance.** Copies share the instance
    (EVALUATION §4.2), so once-per-instance checks and invalid marks key on the pointer; poison,
    invalidity and taint are evaluator state, never value fields. Every typed value holds
    `T types.Type` (a declared type may be an alias or refined). Added to §4.3: `CaseKind` (the
    value of `v.kind`), `Pair`, `Symbol` (a bare identifier given to a dependent field, kept
    until verification resolves it, TYPES §11.4), `Identity.Owner` and `Ref.Owner` (a collection
    held by a field is one per enclosing instance), `Prov.MoreFrames` (EVALUATION §13's count of
    omitted frames), `Key.Text`, `Map.Get`; a record's input-field slot is nil. `Equal` expects
    converted operands: a ref against a value without identity is unequal (the evaluator
    dereferences first), and a value type of another package (the evaluator's function values)
    equals only itself. `value.Text` is dropped: `CanonText` is the one way. Reason: identity
    and immutability as EVALUATION §4 states them, with no field the evaluator could mutate.

80. **`ir` (M0.4): pointers, typed options, per-instance results.** A `TypeRef` points at the IR
    type (`Named`, of this package or an imported one) instead of naming it, so the fingerprint
    walks the type graph across packages; `Type.QName()` is computed from `Pkg` and `Name` (a
    `QName` field clashes with the method). `$schema` is per emitted value (`Value.Schema`,
    FINGERPRINT §2), not per record. Emit options are typed (`GoPackage`, `Namespace`, `Target`,
    `Mode`), no map. A field keeps `WirePath` only, and its constant `Default`, with `Computed`
    for a default that reads other fields (`E8014`). Methods keep one `Instance` per receiver
    (result, or lookup table); package fns a `Value` or a `LookupTable` (domains in domain
    order, dense cells); translated fns a typed `PExpr` body (statements folded into `Let` and
    `If`, enum members as `Lit`), their `Reads` of self, parameter and result ranges, and
    `Vector`s with the Go and C++ expectation beside TypeScript's. A dependent type keeps its
    discriminant (parameter, wire path, type), its branches in arm order and each member's
    branch (`NoBranch` for Never), which is what CODEGEN §5.6 and FINGERPRINT §4.4 read. An
    input field keeps its own range and pattern (CODEGEN §5.12), and the package lists the
    define tables its refs target, sorted by name (CODEGEN §5.8). `ir.File` and `ir.Generator`
    fix §4.5's generator signature. Reason: every fingerprint input and every construct of
    CODEGEN §5 is carried, typed, without map order reaching an output.
    [amended by 282]

81. **`diag` (M0.4) resolves spans through a `diag.Files` interface, not `*source.FileSet`**:
    `Path(id)`, `Position(id, pos)` and `Content(id)`; a file whose `Path` is `""` is no location
    (how a `NoFile` span renders). `NewBag(files, pkg)` and `Render(w, files, findings, opt)`
    take it, and `Render` returns an `error` wrapping `ErrWrite` (§4.4's sketch has none, but a
    writer can fail). `*source.FileSet` satisfies it with three one-line methods over `File(id)`,
    or `build` adapts it. Reason: M0.4 let `diag` import only `FileID`, `Pos` and `Span`, and an
    interface keeps every renderer test free of a file set.

82. **`diag.Finding` gains `MoreFrames` and `Reads`; the builder gains `MoreFrames(n)` and
    `Reads(fields)`.** `Stack(frames)` keeps the 16 innermost and counts the rest; `MoreFrames`
    adds the frames a provenance already cut (EVALUATION.md §13 keeps "a count of omitted
    frames"). Reason: F13 prints `(<n> more frames)` and F5 writes `reads` (API.md §4.1,
    VIEWMODEL.md J15), neither expressible with §4.4's field list.

83. **The `Bag` is a view, not a state machine**: it keeps `DefaultMaxFindings` (1000) until
    `Truncate(n)` (a negative `n` keeps none); `Findings()` and `Summary()` always return the
    sorted (F2), deduplicated (EVALUATION.md §14; "the first produced" is the first added) and
    truncated (F7) view, whatever the call order; `Summary()` counts the dropped findings and
    names them in `Truncated`; `Summary.Merge` adds counts and sorts `Truncated` by package.
    There is no exported `Sort`: `Render` sorts a copy of what it is given (F2 across packages).
    Reason: no result depends on when `Truncate` or a late `Report` happened.
    [amended by 105]

84. **Text-form details API.md §4.4 leaves open**: every line is trimmed of trailing spaces (F9's
    "No line ends with a space" read as a rule of the whole form, so an empty line of a
    multi-line message is empty); a related location or frame without a file writes no location
    (`expected by (check)`, `in f`); `(<n> more frames)` has no singular (F13 writes one form);
    a negative duration renders as 0; `RenderOptions.Golden` writes `(…)` in the text form only,
    the JSON summary always writes `ms`; the JSON summary line is
    `{"summary":{"errors","warnings","packages","ms"[,"truncated"]}}`, `truncated` last (CLI.md
    §2.4 "gains"). Reason: the strictest reading of each rule, and one byte-exact output.

85. **One JSON string codec, in `diag`**: `AppendJSONString` writes WIRE.md §7.3's form (invalid
    UTF-8 as U+FFFD) for findings (F5), `canon.lock` values and built paths; `UnquoteJSON` reads
    an RFC 8259 string strictly (a control character, invalid UTF-8 and an unpaired surrogate
    escape are refused, as WIRE.md §3.2), for `edit` and `lock`. `diag` is the lowest package all
    of them import; `jsonsrc` and `wire` should reuse it. Reason: `encoding/json` escapes `<`,
    `>`, `&`, U+2028 and U+2029, which WIRE.md §7.3 forbids, and three encoders would drift.

86. **Argument renderings ERRORS.md §1.3 leaves open**: a `Pointer` argument is a plain RFC 6901
    pointer (like `Finding.Pointer`), rendered `#` plus the pointer percent-encoded as an RFC 3986
    fragment (RFC 6901 §6), so the sample of `builder_test.go` is now `/modelTypes/3`; `Expr`
    replaces each run of space, tab, LF or CR by one space without trimming; a nil `Type` or
    `Value` renders empty. The note templates of §1.5 are constants of `diag`, held equal to
    ERRORS.md by `TestNotesFollowErrorsMD` (the generator does not read §1.5). Every one of the
    438 messages renders (435 through their constructors, the 3 runtime codes from typed
    samples), pinned by `internal/diag/testdata/messages.txtar`. Reason: "`#` then the pointer"
    is a rendering, so the argument is the pointer itself.

87. **Edit paths (M0.4, API.md §6.1)**: `KeyLit` gains `Raw`, the key as written, so `String()`
    prints exactly what `Parse` read (`Parse(s).String() == s`, fuzzed); `Text` is the word or
    the decoded string, `Int` the integer; a key built without `Raw` prints in its kind's form.
    `[-0]` is accepted (the grammar allows `-` then `0`) and reads 0; a key or position past
    `int64`/`int` is `ErrBadPath`; words are ASCII with `_` a letter and `_` alone refused (SPEC
    §2.4). `edit.ErrBadPath` is `edit`'s own sentinel, which the API maps to `canon.ErrBadPath`
    (`edit` cannot import `api`). `Step`, `Resolved` and `Resolve` wait for M4: they need
    `types.Type`, `value.Value` and a snapshot. Reason: an exact round trip is the strictest
    reading of "as parsed" and what §7.7's fuzz target checks.
    [amended by 107]

88. **Reading `canon.lock` (LOCK.md §2.4) tolerates exactly what it lists**: `Parse(id, data,
    pkg, bag)` reports `E6005` per bad line and returns `(file, ok)`. A blank line is empty or
    spaces only; separators are runs of spaces (a tab is not one), and a leading or trailing
    space fails the line; a JSON string is one field, spaces included; a missing final LF is
    read. A line starting with a conflict marker is `merge`, even before the header. The first
    other non-blank line must be the header: `# canon.lock v<n>` with `n` a canonical numeral
    other than 0 and 1 is `version` and stops the reading (a newer format is not judged);
    anything else is `header`, that line is not read as a fact, the next ones are; no non-blank
    line is `header` at offset 0. A first field other than `table`, `enum`, `field` is `kind`
    (a repeated header is kind `#`); a name whose segments are not identifiers is `syntax`, a
    well-formed name of another package or with a segment too many or too few is `package`;
    enum codes are integers; `-0` reads 0; an integer past `int64` is `syntax` (TYPES.md §7.2
    caps `UInt64` at `int64`). Reason: every tolerance of §2.4, nothing more.

89. **The `canon.lock` model**: a `File` is a set in canonical order (LOCK.md §2.3: kind bytes,
    written name bytes, value, holder; integers before strings should one name hold both); a
    table fact's value is its key, so it sorts by holder; identical facts merge, `retired`
    wins, and a merged fact keeps its first `Span` (E6002 names "the second lock line"). `Format`
    is byte-exact on LOCK.md §9.1 and §9.6 (their stated sizes and SHA-256 checked by the test
    that reads them from LOCK.md) and on `examples/teamboard/expected/canon.lock`. The per-code
    cases `internal/lock/testdata/findings/E6005_<n>.txtar` hold a `findings.txt` section, which
    lock's test compares and rewrites under the golden harness's `-update` (`golden.Run` writes
    a `want` file, while IMPLEMENTATION-PLAN §7.2 names the section `findings.txt`). Reason: the
    set semantics of §2.4 and goldens written by the tool.

90. **`project` schema types (M0.4)**: `Project{Name, Canon, Roots, Languages, Studio, Budget,
    GoModules}`, `Roots` and `GoModules` in name order, `Root`, `GoModule` and `Studio` with the
    span that names them (for `E1009`, `E1012`); `New(name, canon)` fills the defaults; `Budget`
    0 means not declared and the evaluator's default applies (IMPLEMENTATION-PLAN §12.4 names the
    default budget in `eval`); `DefaultLanguage` is `en`; the supported versions are `0.1`. No
    parser and no validation before M1. Reason: §7.1's schema as data, with no default guessed
    twice.

91. **`*source.FileSet` is a `diag.Files`** (closing DECISIONS 81): `Path(id)`, `Position(id,
    pos)` and `Content(id)` over `File(id)`; an unknown id is no file (`""`, `0:0`, `nil`). The
    interface check and a test that a file set renders text and JSON byte for byte like the
    renderer tests' in-memory files are in `diag`'s external test, which may import both.
    IMPLEMENTATION-PLAN §4.4's sketch now shows `Files`, `NewBag(files Files, pkg)` and
    `Render(…) error`. Reason: one position source for `build` with no adapter, and a renderer
    whose tests need no file set.

92. **The golden harness names the expected file by option**: `golden.Expected(name)` on `Load`
    and `Run` (default `want`), recorded in `Case.Expected`; an empty name is refused. `lock`'s
    per-code cases run through `golden.Run(…, golden.Expected("findings.txt"))`, so the
    `flag.Lookup("update")` copy of the harness (DECISIONS 89) is gone. Reason:
    IMPLEMENTATION-PLAN §7.2 names the section `findings.txt`, and a second compare-and-rewrite
    loop per package would drift from the harness.

93. **Spec sketches and TYPES §2 follow the code, meaning unchanged**: IMPLEMENTATION-PLAN §4.2's
    `LitUnionType` has `Of` (DECISIONS 77) and §4.5's `Record`, `Enum`, `Variant`, `Dependent`
    have `Pkg, Name` with the `QName()` method (DECISIONS 80), since a field and a method of one
    name do not compile. TYPES §2 no longer lists `Refined` and `KeyedList` as kinds: a
    refinement is a layer with its base type's kind (paragraph under the table), and
    `[T] keyed by f` is written in the `List` row, as DECISIONS 46 already decided.

94. **API error texts have one form (API.md X1)**: `"<op N: ><path: ><sentinel text><: detail>"`,
    each part only when present, so every text holds its sentinel's text. `*SyntaxError` now
    starts with `syntax error: ` (it printed the location alone); `*ProjectError` and
    `*SyntaxError` write their first finding as `<file>:<line>:<col>: <message>` (the message
    alone without a file); `*StaleError` and `*NotCanonicalError` join their files with `, `
    (they printed Go's `[a b]`, ambiguous for a path with a space); `*RejectedError` writes
    `1 error` / `n errors` (it wrote `n error(s)`). `*InternalError` keeps its field `Msg`:
    renaming it `Detail` would change the frozen contract. X1 now states each type's detail;
    `api/errors_test.go` pins every type's text. Reason: the spec's intent (one format, the
    sentinel visible) read strictly, with no text left to a type's habit.

95. **API.md and IMPLEMENTATION-PLAN §12.4 match the split API**: §8.8 says `Edit` has its JSON
    form through struct tags and `Op` implements the JSON interfaces (as coded); V4a points at
    `api/evaluate.go`, `api/edit.go` and `api/findings.go`; §2.1 states that a relative `Roots`
    directory is relative to the project root (the field comment is dropped, DECISIONS 70);
    `Value.Len` counts a keyed list's elements and a variant's current-case fields (the kinds of
    `ValueKind`); §1.1, §1.2 and §15 speak of `api/` rather than the pre-split file. §12.4's
    `api` row lists `constants.go`, says `build.go` holds `Format`, `FormatJSONSource` and
    `Version`, and that `canon.go` is its `project.go` until DECISIONS 68's rename.

96. **`api/vm` has a row in IMPLEMENTATION-PLAN §3, between `i18n` and `views`, consuming
    nothing**, and a skeleton package now (`doc.go`, empty running Example, DECISIONS 61).
    Reason: the lowest row that still lets `views`, `gen/view`, `api` and `cli` import it; with
    the row, M0.2's "every package of §3" holds only if the package exists, and
    `TestViewModelRow` keeps its directory out of `api`'s row.

97. **ERRORS.md §2.2's `Template` comment reads "as written between the backticks: escapes kept
    (DECISIONS 57)"** instead of "unescaped". Reason: DECISIONS 57 wins; the Louis-call is closed.

98. **M0.1, M0.2, M0.3, M0.5 and M0.6 are ticked; M0.4 is not.** IMPLEMENTATION-PLAN §6 M0 asks
    for the eight contracts of §4, and §4.7 (`check/info.go`) and §4.8 (`eval/host.go`) are not
    written (meta/plan.md's M0.4 line listed six; it now lists all eight), and the consumer
    approval waits for the M0 review. Reason: a box is ticked only when its acceptance passes.

99. **The M1 lexer and parser start before the M0 gate closes.** They consume only the `source`
    and `syntax` contracts, which are complete and committed. The review of M0 and the last two
    contracts (§4.7, §4.8) run in parallel. If the review changes the syntax contract, the parser
    follows it; no other M1 work starts before M0 is accepted. Reason: the night's time budget.

100. **The checked program (M0.4, `check/info.go`) reaches every identifier.** `Info.Uses` keeps
    `*syntax.IdentExpr` (names in value position); `NameUses` holds every other `*syntax.Ident`
    that names an object without declaring it (type names and qualified-name parts, patterns,
    `is` targets, `.name` like go/types, record-literal fields, named arguments, amend segments,
    `at`, `keyed by`, import names, view names); `ObjectOf(node)` reads `Defs`, `NameUses` or
    `Uses`, so rename and find-references have one entry (M0 review MF-1). `Symbols` marks the
    identifiers kept as symbols (a dependent value's, TYPES §11.4; a load `format:`), so an
    `IdentExpr` is in `Uses`, `Keys` or `Symbols`. `Object` gains `File()` (a `Tok` means nothing
    without its file: findings, provenance, go-to-definition) and `Pkg()` is "" only for
    built-ins. `Folder.Fold` takes the `owner` object of the expression: folding reports
    `E4101`, `E4102`, `E4301` and needs the package's bag and the file. `Conversion` gains `Key`
    (map keys, a pair's first) beside `Inner`, since a map converts keys and values; `ToList`
    covers `table T` and keyed lists to `[T]` (a `value.Table` is not a `value.List`).
    `MatchInfo.Covers` numbers `none` `NoneIndex` (-1). A `Bad*` recovery node makes the
    declaration holding it broken; a `BadExpr` or `BadType` is typed `types.ErrorType` (TYPES
    §1) and nothing else is recorded; a top-level `BadDecl` declares nothing. `Bags` is
    `map[string]*diag.Bag`, not an interface: it calls nothing below `check`, so DECISIONS 34's
    two seams stay two. The kinds print the names of §4.7's sketch, which a test reads from the
    plan. Reason: a contract no consumer must widen in M1, with every conclusion typed.

101. **`check.Check`, `check.Bags`, `eval.Options`, `eval.NewFolder`, `eval.New` and the
    `Evaluator` land with their logic in M1**; M0.4 writes the data and the seams (`Program`,
    `Package`, `Info`, `Object`, the kinds, `Folder`, `Host`, `Root`), and §4.7/§4.8 keep the
    exact signatures. Reason: DECISIONS 77 and 87 — a body written now is a stub that lies (a
    `Force` returning "poisoned" with no finding) or panics, and an exported name used by no
    running entry point fails `exported-but-local` and `dead-unreachable`.

102. **The evaluator's surface (§4.8), fixed for M1**: `Host` as sketched; `Options{Budget,
    Layers}` (`Budget` 0 is the default 10⁸, DECISIONS 90; `Layers` the active ones in stack
    order); `NewFolder(bags, opt)`, since a fold reports findings; `BeginVerification(ctx)` runs
    stage B itself (`host.Verify` on each value forced so far, in completion order, EVALUATION §5)
    before a first `Force` verifies too, so `build` needs no completion list; `MarkInvalid` and
    `Invalid` hold the invalid marks `verify` finds and `rules` reads (EVALUATION §7.3), which
    are evaluator state (DECISIONS 79). Reason: `Verify`'s bool cannot say which sub-value is
    invalid, and the invalid set must live where the taint is decided.

103. **`load` arguments are constant expressions.** The path, `at:`, `prefix:`, `format:`,
    `partial:` and `header:` of every `load` form must fold to constants during checking (`check.Folder`).
    Reason: the build manifest, caching and determinism need the set of files read to be known
    before evaluation, and `Host.Load` receives the syntax node (DECISIONS 34). A non-constant
    argument is a type error. WIRE §6.1 gains this sentence at the next spec pass.
    [amended by 330]

104. **Constant folding during checking spends the step budget.** It is one counter per invocation
    (EVALUATION §12). Folding is evaluation, so it is charged the same way; nothing is free.
    [amended by 244, 328]

105. **Findings are sorted in a total order; the duplicate kept is the least (M0 review MF-4).**
    `Bag.Findings()` and `diag.Write`/`Render` sort by the F2 key, then by every other field
    (severity, end position, package, path, pointer, check, layer, related and stack element by
    element, cut frames, reads), then the raw span; of duplicates (EVALUATION §14) the least is
    kept. This replaces DECISIONS 83's "the first produced is the first added", which made the
    result depend on which goroutine reported first. `Builder.Stack` and `Builder.MoreFrames` are
    setters, the finding counting both (a second `Stack` no longer double-counts). EVALUATION §14
    says so. A test reports duplicates in 64 shuffled orders from 1 to 8 goroutines and asserts
    identical findings, text and JSON. Reason: NFR-05 (Workers=1 and Workers=8 identical), and a
    "first" that scheduling decides is no rule.
    [amended by 245]

106. **API findings are written by `diag`, through a resolved form (M0 review MF-5).** `diag`
    gains `Located` (a finding with every span resolved to a `source.Location`), `Locate(files,
    findings)`, `Write(w, located, opt)` (what `Render` now calls) and `(*Located).AppendJSON`.
    `api` converts `canon.Finding` to a `Located` (the only place outside `diag` that builds one:
    a resolved record, not a new diagnostic, so DECISIONS 54 is kept) and exports
    `WriteFindings(w, findings, WriteOptions{JSON, Summary, Duration, Golden})`, API.md F16:
    `cli` prints findings through it, so M1 acceptance 2 (teamboard's `findings.txt`) and every
    JSON line come from the one writer (DECISIONS 85). `canon.Finding` gains `MoreFrames`, written
    as the F5 key `moreFrames` after `stack`, omitted when 0: a JSON-hidden count would make
    `--format json` lose a line the text form prints, and F6's round trip lossy.
    `Finding.MarshalJSON` and `UnmarshalJSON` are implemented (the latter refuses an unknown key
    or severity). The `diag`→`canon` conversion lands with `Check`, its first caller. Reason:
    `cli` may not rebuild `diag.Finding`, and two writers of one format drift.

107. **`edit.Step` and `edit.Resolved` exist; `Snapshot` is `edit`'s own concrete type (M0
    review MF-2).** `Step` and `Resolved` compile now, as §4.6 sketches them. `Snapshot` is not
    an interface: it is the part of one build's results `Resolve` reads, which `workspace`
    assembles from `build`'s results (`build` sits above `edit` in §3, `edit` may import it) and
    hands to `edit`, so there is no third injection seam (DECISIONS 34 holds).
    `Resolve(s *Snapshot, p Path)` and `Snapshot`'s fields land with `build`'s result type. A
    declaration now would be a stub with guessed fields. `edit.SyntaxError{Offset, Reason}` is
    the typed parse error (review S-EDIT-1): it unwraps to `ErrBadPath` and to the reason, so
    `api` fills `PathError.Detail` without cutting strings. This narrows DECISIONS 87's deferral.

108. **`ir.Emit` carries its resolved output (M0 review MF-6).** `Dir`, the output directory (a
    `ts` emit's: its file's), project-relative through the roots `project.canon` declares,
    `/`-separated and clean; `FileName`, a `ts` emit's file; `GoImport`, a `go` emit's import path
    (CODEGEN §2.8). Stage E fills them, the imported packages' emits included. A `--root`
    override is never used for them, so redirected roots (tests, the determinism job) produce the
    same code. `ir.File.Path` is relative to its emit's `Dir`. Generators never resolve roots:
    `<GoImport>/rt` and an imported emit's `GoImport` are Go imports, and a C++ or TS relative
    include is the path from one `Dir` to another. Reason: a generator is a pure function of
    `(ir.Package, ir.Emit)`, and `Out` as written cannot give an import path or a relative
    include.

109. **`lock.Add` accepts exactly what `Parse` reads back from `Format` (M0 review MF-9).**
    `Add(fact) (changed bool, err error)` refuses, with `ErrBadFact` and the set unchanged:
    - an unknown kind;
    - a name that is not `<package>.<identifier>` of the lock's package;
    - a field fact without one identifier field, or another kind with one;
    - a table fact with any value;
    - an enum fact with a string;
    - a value mixing an integer and a string, or a string that is not valid UTF-8;
    - a holder that is not an identifier;
    - a retired field fact.

    `Parse` merges without re-checking. The property "Add accepts ⇔ the fact's `Format` line
    parses back to that fact" is a table test over 20,000 random facts and a fuzz target
    (`FuzzAdd`, 9M executions clean). Reason: the strict option, refusal over normalization. A
    build must never write a lock it refuses to read.

110. **`maprange` is an audit rule, not a `go vet` analyzer (M0 review MF-10).** Rule
    `maprange` (enforce), lane `determinism` in `tools/audit`, run by `make check`
    (`audit-check`). It flags every `range` over a Go map, and over `maps.Keys`, `maps.Values` or
    `maps.All`, in `api`, `build`, `diag`, `edit`, `format`, `gen`, `i18n`, `ir`, `jsonsrc`,
    `lock`, `views`, `wire` and the packages under them, test files included (an Example prints).
    `//canon:unordered <reason>` on the loop's line or the line above exempts a loop. In any
    package, a marker with no reason, or with no map range on its line or the next, is a
    finding. A test holds the package list equal to IMPLEMENTATION-PLAN §7.5, which now says
    this; §6's milestone gate and §3's `testkit` row ("analyzers") follow. Three existing test
    loops were sorted or marked. Reason: the audit already type-checks the module and gates
    `make check` with enforce and ratchet modes. A `-vettool` binary would be a second checker
    to build and pin, and the `x/tools/go/analysis` dependency it needs is not in §11.

111. **API should-fixes of the M0 review.**
    - `Version().Commit` is the compiler's revision, never the embedding program's (API.md T3):
      the stamped `vcs.revision` when the compiler is the main module and `vcs.modified` is not
      true; the revision of a `github.com/fantasim/canonlang` pseudo-version when a program
      depends on it; `""` otherwise.
    - The Examples open `examples/` from an in-memory `canon.FS`, a copy of the repository's
      tree, with every root of `project.canon` redirected: fixtures for the read roots, memory
      for the written ones. `FindProject` has its own Example.
    - `Revision` is implemented in the same change as `Open`, so no Example reaches its panicking
      stub. This corrects DECISIONS 67's "at M4": `Open` may land before M4.
    - `EvalResult.Headings` is printed in key order.

    Reason: review S-API-1 and S-API-5, where Examples would read machine paths and print in map
    order.

112. **`.gitignore`'s `coverage.*` no longer hides Go source.** `!coverage.go` follows it: the
    pattern had kept `tools/audit/internal/lanes/diagnostics/coverage.go` out of every commit, so
    a clean clone's `make audit-self` did not compile. The file's pre-existing nesting finding,
    now visible to the audit, is fixed (a helper `addCodes`). Reason: the gate must pass on what
    git holds.

113. **Spec texts follow DECISIONS 105-111.**
    - API.md: §4.1 `MoreFrames`; F5 `moreFrames`; F6's refusals; §4.5 `WriteFindings` (F16);
      T3.
    - CLI.md §2.4: a `moreFrames` row.
    - EVALUATION §14: the kept duplicate.
    - IMPLEMENTATION-PLAN:
      - §4.4: `MoreFrames`, `Reads`, `Located`, `Locate`, `Write`, the order; the stale
        `TestEveryCodeIsTested` now points to `diag-code-untested`, as DECISIONS 55 decided;
      - §4.5: `Emit`, "generators never resolve roots";
      - §4.6: `KeyLit.Raw`, `SyntaxError`, `Snapshot`, review S-EDIT-2;
      - §7.2 (`diag-code-untested`), §7.5, §6, §3's `testkit` row.

    ERRORS.md §2.3 still names `TestEveryCodeIsTested`; left for Louis, since ERRORS.md feeds
    diaggen.

114. **Wire encoding, the fingerprint and baked Go generation also start early.** They consume
    only `types`, `value` and `ir`, which are committed and reviewed (M0 must-fix items closed for
    them). Generators work from hand-built IR fixtures, as IMPLEMENTATION-PLAN §4 intends. The
    checker, evaluator, verifier and CLI wait for the parser and M0's acceptance. Same reason as 99.

115. **`wire` encodes a whole data file from verified values, and reports no finding.**
    `wire.Document{Schema, Kind, V, Fns, Methods}.Encode()` writes WIRE §8.2's bytes. The encoder
    reads everything from the values and their `types` (field wire paths, units, encodings,
    markers, tags); `$` keys arrive through `Methods func(*value.Record) []Fn` and `$fns` as `[]Fn`
    (a result, or cells over finite domains), since `wire` may not import `ir` (§3). A value with
    no encoding (not a whole unit, equal to its none marker, a repeated bits member, two keys with
    one text, a range, an unresolved `Symbol`) is refused with a sentinel error, never written:
    E8102 and E3317 are reported by the verification pass `wire` owns, with their txtar tests,
    once values come from sources. Float text reuses `types.FloatText` (DECISIONS 78), so there is
    no `wire/float.go` (§12.4). Reason: the IR's values are verified; one encoder, two callers.
    [amended by 283]

116. **A top-level value is written as `rows` when its declared type is a list, keyed list or
    table, and as `value` otherwise, `[T]?` included** (`null` or the array). WIRE §8.2 says "when
    the value is a list"; a data-mode loader must know statically which member to read, and a
    `none` has no rows. `Document.Kind` is the declared type's kind (`ir.TypeRef.Kind`).

117. **A dependent type is not a named type for `unit:`, `int` and `unit=`.** FINGERPRINT §4.3 names
    records, variants and enums; a Duration in a dependent arm takes the field's unit, in the
    fingerprint and in the encoder alike.

118. **The fingerprint is `ir.Fingerprint(t, fns)` and `ir.Schema(pkg, name, t, fns)`.** The caller
    passes the package fns only for the value whose file carries `$fns`; translated fns are
    skipped. A `DepMap` `TypeRef` holds its key's `ref` type in `Key`; an integer `TypeRef` holds
    its width (`Bits: 64, Signed: true` for `Int`, as `types.Basic`), and `Bits: 0` is refused
    rather than read as `Int`. The vector test reads the ten texts from FINGERPRINT.md §7 itself.
    [amended by 611, 621]

119. **A file that carries `$fns` writes them even over an empty domain.** WIRE §8.3's "same table
    with no entry" shows no `$fns`, while its `$schema` (vector 9's) covers `canTransition`; the
    encoder follows §5.11 and §8.2 and writes `"$fns": {"canTransition": {}}`. The sample's text
    needs Louis's confirmation (a one-line spec fix).

120. **Go naming follows CODEGEN §3.2's rule, not its table's `IIWeaAxeAngel`.** GoCap upper-cases
    a word only when it is in the closed initialism list; `II` is not, so `II_WEA_AXE_ANGEL` is
    `IiWeaAxeAngel` in Go too (lowerCamel `iiWeaAxeAngel`, which the table agrees with). The row
    contradicts the rule it illustrates; Louis confirms the one-cell fix. `gen/go` computes every
    generated name in scopes (package, method set, struct, data, parameters) and refuses a
    collision or a non-identifier with the sentinels `ErrNameCollision` and `ErrName`: E8005 and
    E8011 belong to `ir` (ERRORS.md `Package`), whose stage-E validation reports them as findings,
    and a generator returns an `error`, not findings. Reason: the rule is the normative part, and
    the audit counts a code as tested only in its owning package.

121. **Baked Go's reference layout (CODEGEN §6.2 is abridged).** One `<last>Data` struct built by
    `build<P>` through `sync.OnceValue`; the builder first allocates every container's rows,
    then assigns each entry, so a resolved ref is `d.<value>.At(i)` and any entry can point at any
    other, itself included; a record value that is an entry of an emitted table is that entry.
    Record-typed fields and values are stored as `*R` (§6.1). A resolved single ref stores only
    the entry, and its key getter reads the entry's `id` (or keyed-list key), as `GetInitialStatusID`
    does; `[ref T]` stores both lists. Storage names the spec does not fix carry an interior `_`
    (`hint_ok` for the presence flag of an optional, `next_ids`, `status_id`, the lookup local
    `night_i`), which lowerCamel of a Canon name never produces, so they cannot collide with a
    field. A variant is `{kind, value any}` and `As<Case>` is a type assertion. Enum `String` and
    `Wire` of a value that is no member return Go's `Role(9)` form; `Parse<E>` returns `(0, false)`.
    Baked mode has no schema constant (nothing is read). An empty package doc leaves only T1.

122. **Lookup tables are nested arrays indexed by each parameter** (`[6][6]bool`,
    `canTransitionTable[from][to]`), not §6.2's flat `[36]bool` read at `int(from)*6+int(to)`: an
    out-of-range argument then panics instead of reading another row's cell. A `Bool` parameter
    is indexed through a local, a `@codes` enum through a switch onto its declaration index (-1,
    so a panic, for a value that is no member). A table whose cells point into the baked data is
    built from it once through `sync.OnceValue`; any other is a plain variable. A precomputed
    package fn is the one-cell case (`answerTable`). An optional result that nil cannot mark is a
    `{v, ok}` cell. Reason: the strict option, and one code path for methods and package fns.
    [amended by 183]

123. **Literals keep their Go type and value exactly.** A Duration is always `N * time.Millisecond`
    (`0 * time.Millisecond` too, so `const NoWait` is a `time.Duration`, not an untyped 0); a Float
    is the shortest text that reads back at its width, and -0.0 is `math.Copysign(0, -1)`; a -0.0
    constant is refused (`ErrUnsupported`), since no Go constant holds it. A list literal longer
    than 80 bytes puts one item per line (the reference layout). An import is named only when its
    package name differs from its path's last element; two imports of one name are a collision.
    [amended by 181]

124. **What baked `gen/go` does not emit yet is refused, never skipped** (`ErrUnsupported`):
    translated fns and their conformance test (M2, CONFORMANCE.md), dependent types (their values
    need the discriminant read from a sibling field), input fields and `LoadInputs`, a table-typed
    field (CODEGEN §4.2 names its id type `<id type>` without saying which), a baked value of a
    record or variant of another package (its fields are unexported there), export fns of a case
    without fields (it has no type to hold them), and a lookup parameter ref into another
    package's table. Modes other than `baked` are M2's. The id enum of a table exists for every
    public table value; its container, accessor and resolved refs only when the emit selects it.
     [amended by 320, 323]

125. **`internal/gen/go/runtime/rt.go.txt` holds CODEGEN §6.3 verbatim, as IMPLEMENTATION-PLAN
    §12.4 places it, although the audit then reports its eight codes as untested.** The text
    signals E3201, E3202, E3204, E4101–E4104 and E4108, which `diag-code-untested` counts as
    reported and wants tested in their owning packages (`check`, `verify`, `eval`, `eval/std`),
    none of which exists yet. Moving or renaming the text to escape the rule would be an evasion;
    the findings clear when those packages land their per-code txtar cases (M1). Until then
    `make check` fails on them alone, so `gen/go` lands with or after those tests.

126. **`gen/json` reports no finding; what the checker, stage E or `build` reports is an error
    there.** ERRORS.md gives `emit json`'s codes to other packages (E8150 and E8009 `check`, E8151
    and E8153 `ir`, E8152 `build`), `ir.Generator` returns `([]File, error)`, and `ir.Emit` and
    `ir.Value` carry no span. `jsongen.Generate` refuses what those packages refuse first, so it
    never writes a layout the loaders cannot read: file mode with other than one value or a name
    not ending in `.json` (`ErrFileMode`), `values` naming no public value or one twice
    (`ErrValues`), a value of a data-mode code emit or an `@reload` value not written here as
    `<value>.json` (`ErrDataMode`), a type with no wire form (`ir.ErrFingerprint`). One emit writes
    into one directory, so E8153's "same directory" holds by construction. E8152 is not checked:
    `build` finds it in phase 8 over every output of the build (CODEGEN §2.1), so `Generate`
    returns both files of `values: [hp, HP]`. Reason: the audit counts a code as tested only in
    its owning package (as decision 120 for `gen/go`), and a generator's finding has no location.

127. **A json emit in file mode names its file in `Emit.FileName`, `Dir` being its directory,**
    as a `ts` emit does; `FileName` is `""` in directory mode, and stage E fills it when `out`
    ends in `.json`. IMPLEMENTATION-PLAN §4.5 and `ir.Emit`'s comment say "ts" only, and `Out` is
    for messages, so the generator had no way to know `potions.json` (decision 108); the comment
    needs the one-word fix. An empty `Emit.Values` is the default (every public value, declaration
    order), as `gen/go` reads it, so stage E must refuse or expand an explicit `values: []`. The
    first value in the emit's order carries `$fns`.

128. **`$schema` is computed by `gen/json`; `Value.Schema`, when set, must equal it
    (`ErrSchema`).** The first value's covers the package's stored fns (decision 118), so stage E
    fills `Value.Schema` the same way, or the data-mode loaders, which compile it in, refuse the
    file. A record or case value's `$` keys are its declaration's stored methods (found by
    `Pkg.Name`, or variant and case, over every type the package, its values and its fns reach),
    each result the `Instance` whose `Recv` is the encoded record itself (pointer identity). An
    encoded receiver without an instance, an instance listed twice, a precomputed fn without its
    value or a lookup without its table is `ErrFn`; the instance of a receiver this emit does not
    encode is ignored, since instances cover every receiver of the package (EVL-02).
    [amended by 611]

129. **The syntax contract after the M0 review (MF-7, S-SYN-1 to S-SYN-6).** `FloatLit` is
    `±Coef × 10^Exp` with `Neg` (the folded unary `-`: `-0.0` is negative zero), `Coef ≥ 0` and
    `Exp int64`; a float whose exponent, counted from its last written digit, does not fit an
    `int64` is `E1110` (GRAMMAR sets no bound: a gap for Louis). `Tok` is 1-based:
    `File.Tokens[0]` is a `BOF` sentinel (new kind `TokBOF`, no trivia), `NoTok` is 0, so an unset
    `Tok` field reads as absent. The walker skips a typed nil held by an interface field, and
    `File.Span` of a nil node is empty at the file's start. `File.Trailing(n)` adds the trailing
    trivia of a separator comma directly after `n` (`a: 1, // c`). New exports: `Parse(src, kind,
    bag)`, `kind` being `FileProject` for the project's `project.canon` and anything else for
    other files (source, layer and translation files are told apart by their first tokens), and
    `LookupWord` / `IsNameable` for printers. A comprehension `BraceLit` holds one `MapItem`, a
    `name:` key becoming an `IdentExpr` (TYPES §5.2); in `project.canon` the doc block is
    `ProjectDecl.Doc` and `File.Doc` stays nil. Reason: the review's findings, closed the strictest
    way that keeps the tree lossless.

130. **The tree after a syntax error (M0 review MF-8): recovery nodes.** `BadExpr` (also an
    annotation value and a project value), `BadType`, `BadStmt`, and `BadDecl` (also a record,
    variant, view, group and brace-literal item). Invariants: no required field is nil; an
    expression or type that does not parse is a Bad node of its category; a node whose own
    structure (a name, a bracket, a keyword) is missing becomes a Bad node where its list's element
    type allows one, and is left out of a list of one concrete node type (`[]*EnumMember`,
    `[]*Param`, `[]*Arg`…); a Bad node covers the tokens skipped or, when none was, is empty at
    the unexpected token (`Last == First-1`), and a node that consumed no token is empty too
    (`File.Span`, `Leading` and `Trailing` of an empty node are empty); every node lies within
    its parent and after its previous sibling; Bad and empty nodes appear only in a file with an
    error; an import after a declaration, a second package clause, a project declaration in a
    source file and an item after a comprehension's clauses are reported and left out of the tree.
    The parser resumes at the next separator of the innermost `{ }` list, or at a top-level
    declaration keyword or `@` in column 1 whatever brackets are open, and reports one `E1116` per
    item (none on an `ILLEGAL` token or an interpolation the lexer reported). Reason: the review's
    stricter and more useful option; an empty node never overlaps a neighbour.

131. **Token boundaries and trivia (M0 review S-SYN-4, completing DECISIONS 73).** A string piece
    spans its delimiters: `STRING_HEAD` from the quote (a multiline head with the rest of its
    opening line) through the `{`, `STRING_MID` from the `}` through the next `{`, `STRING_TAIL`
    from the `}` through the closing quote; `FORMAT_SPEC` is the `:` and the spec, not the `}`; an
    `Interp` spans its expression and its spec. A token's trailing trivia is the trivia after it up to
    the first line break (a block comment that starts on its line trails it even across lines);
    the rest up to the next token is that token's leading trivia; the file's first token leads with
    everything before it, a BOM included. `NL` is empty, at the border of the previous token's
    trailing and the next one's leading. A line break between two tokens is any `\n` between them,
    comments included.

132. **Lexical choices GRAMMAR leaves open.** `#` is a token only directly after `[`, with no
    trivia between. `///` that is not the first text of its line is an ordinary comment and
    `W1001`. The leading-zero rule applies to an integer part and to each duration segment
    (`1h05m` is `E1110`), not to fraction or exponent digits. Outside literals and comments a
    control character is `E1106`; a `\r` is `E1124` anywhere. A regex body is a literal:
    non-ASCII allowed, control characters `E1124`. A line break or a comment inside an
    interpolation is `E1112`: a plain string ends there, a multiline one goes on with its text.
    The separator pass pops a closer's opener wherever it stands in the stack and closes every
    interpolation at a line break. Nesting past 1,000 levels is `E1116` (expected `nesting`), so
    no input exhausts the stack. Reason: the strictest reading that keeps recovery sound.

133. **`E1116` wording.** Expected names are GRAMMAR symbols bare (`expr`, `type`, `IDENT`, `WORD`,
    `stringLit`, `topDecl`, `pValue`…) and fixed tokens quoted (`","`, `")"`, `"else"`); the found
    text is the token's first line, `NL` for a separator. After an item, a token that can start
    another item on the same line is `E1117` and read as the next item; anything else is `E1116`.
    The hints GRAMMAR §5.3 and §5.6 attach to `E1116` ("a widget takes value and siblings",
    "write field <name>") have no ERRORS.md variant, so plain `E1116` is reported (a gap for
    Louis).

134. **Annotation checks in the parser (GRAMMAR §8).** The catalogue is data
    (`internal/syntax/annot_catalog.go`) checked per site, each argument with its own sites: an
    argument not allowed at the site is `E1118` for its annotation; an unknown flag or positional
    value is `E1104` naming the value as written; positional arguments are named in messages by the
    catalogue's placeholders (`wire`, `T`, `why`, `n`, `tpl`, `menu`); `@since(0)` is `E1119`
    kind integer; a studio argument must be one word (`E1119` value, naming its studio enum); a
    bare `@json` is accepted; `@cpp(header:)` needs `struct:`; a duplicated or out-of-order argument
    is `E1121`, a duplicated annotation `E1120`. Type-dependent rules stay with TYPES and WIRE.

135. **Reserved words as package segments stay `E1125`; two examples break it.** GRAMMAR §4.3 lists
    packages among the names a reserved word may not take (ERRORS.md has the `PackageSegment` kind
    for it), but §11 says every example parses, and `examples/features/match` and
    `features/retired` declare `package features.match` / `features.retired`. The parser follows
    §4.3, their AST goldens record the `E1125`, and M1 item 1 is therefore not met for those two
    files. Louis: rename the two packages (QA owns `examples/features`) or allow reserved words as
    package segments.

136. **The parser's goldens and tables.** `internal/syntax/testdata/ast/<example path>.txt` holds each
    example's tree, `== findings`, then its findings' text form; `testdata/parse/*.txtar` the same
    for focused cases (section `ast`); `testdata/findings/<CODE>_<n>.txtar` a case per code. A tree
    prints one node per line, two spaces per level: `<Field>: <Kind> [name] [attr=value …]
    @<line>:<col>-<line>:<col>`, `Field[i]` in a list; an `Ident`, `IdentExpr` or `QualifiedName`
    prints its name; literal values, operators, keywords (not `TokInvalid`), present `Tok` fields
    (their text, not `OpTok`) and true flags are attributes; a string's text parts are `text "…"`
    lines between its interpolations; `Delims` are left out (the span holds them). The plain-text
    AST goldens are rewritten under the golden harness's `-update` flag, read through
    `flag.Lookup`, since `golden.Run` rewrites txtar sections only. Token sets are built by
    `tokenSet(…)` in `tables.go`, the precedence table and the names staying in `constants.go`,
    which must stay under 500 lines (DECISIONS 26).

137. **Reserved words stay reserved in package names; the examples are renamed.** `features.match`
    and `features.retired` become `features.matching` and `features.retirement`, so GRAMMAR §4.3
    (E1125) keeps its strict form. Closes Louis-call 3a.

138. **M0 is accepted.** All ten must-fix items of `meta/reviews/M0-review.md` are closed: MF-1 and
    MF-3 by the check/eval contracts and the close-out, MF-7 and MF-8 by the parser, and the rest by the
    must-fix commit. The eight contracts exist. M0.4 is ticked.

139. **The M1 command line uses the standard `flag` package, not cobra** (departs from
    IMPLEMENTATION-PLAN §3 and §11, Louis-call 6). Adding cobra changes `go.mod`, which CLAUDE.md
    reserves to Louis; `flag` covers `version`, `init`, `new` and `check`. The tree lives in
    `internal/cli` (`cli.Main(ctx, args, Env)`); `cmd/canon` only reads the working directory,
    wires SIGINT/SIGTERM to the context and exits. Flags go before or after the command and among
    the arguments (`--` ends them); every CLI.md §2.3 flag is global; a flag error, `-h` and
    `help` included (CLI.md lists no help), is `canon: <error>` and the usage, exit 2. `--layer`,
    `--color`, `--lang` and `--watch` are not defined yet (exit 2): layers are applied from M3,
    and `E1901` lands with `--layer`. Reason: a new dependency is Louis's call.
    [amended by 322]

140. **Where findings belong before checking.** A file's parse findings go to the bag of the package
    its `package` line names. A file without a package line joins no package (it is in no unit,
    `Packages`, selector or Checker input): its findings go to the bag of its directory's package
    (`a/b` → `a.b`) when that package exists, else to the project's own bag, package `""`, with
    `project.canon`'s, `E1012` and an `E7003` override. The own bag counts as no package in
    `Summary.Packages` and is not truncated by `MaxFindings`. `project.Reader` parses each file
    with a bag of its own and again into its package's bag only when it has findings. Reason:
    bags are per package (F7), a package is known only once its files are parsed, and no finding
    is ever moved between bags.
     [amended by 353]

141. **Project-file details GRAMMAR §7.1 leaves open.** A root name and a `go_module` key must be
    written as an `IDENT` (a string or a reserved word is `E1007` name, resp. `E1009` root); a
    `go_module` key given twice is `E1005` key; a module path holding any Unicode space is `E1009`
    path; a `languages` item written as a string is `E1006`, a dotted one `E1008`; a version whose
    numbers overflow is `E1001`. A value or key the parser already refused (a Bad node, or a
    string with an interpolation, `E1132`) gets no second finding, and a root whose path was
    refused still counts as declared for `go_module`. An `X:` prefix and a leading `\` are
    absolute on every platform (`E1007`, `E7001`). A `--root` naming an undeclared root is
    `E7003` with no location, and `Open` fails with `ErrProject` (API.md §2.1); with no root
    declared its message ends `roots:` (the renderer trims the space; the JSON form keeps
    `roots: `), a gap in ERRORS.md recorded in Louis-call 6. Reason: the strictest reading, and
    every refusal carries a catalogued finding.

142. **A missing project.canon is a `*ProjectError` wrapping `ErrNoProject` with its `E1003`
    finding** (departs from API.md §15, which gives `ErrNoProject` no error type; Louis-call 6).
    `FindProject` finds none upward; `Open`, `--project` included, finds no file named exactly
    `project.canon` in its directory (listing, case-sensitive, IMPLEMENTATION-PLAN §10). The
    typed error keeps `errors.Is` and lets the CLI print `E1003` through `canon.WriteFindings`
    (DECISIONS 106), exit 2. For `--project` the message's "or its parents" overstates the
    search, since ERRORS.md has one variant (Louis-call 6). `Find` lists each ancestor directory
    (IMPLEMENTATION-PLAN §10); an ancestor it cannot list gives a wrapped I/O error.

143. **M1 snapshots, selectors and exit codes.** `Open` reads and checks `project.canon`, places the
    roots and scans the file set (API.md O2: `.` directories skipped, byte order), parsing no
    other file. Every call (API.md S1) reads `project.canon` again (new errors fail the call as
    they fail `Open`, a `*ProjectError`, which `Check` and `Packages` may thus return although
    API.md R3 does not list it: a departure, Louis-call 6), rescans, reads and parses every
    `.canon` file, and reports only the selected packages (R2). `Revision()` refreshes from the
    raw bytes on disk whether `project.canon` checks or not; a file, or the listing, it cannot
    read enters S3's listing as `<path> NUL unreadable` (`.` for the listing), so a broken or
    missing file still changes the revision (S3's read set is the files read; `canon.lock` and
    loaded files join with their readers). `Options.Layers` is checked against
    the loaded packages by `Check` and `Packages` (O4) but not applied before M3. Selectors:
    `./x`, `../x`, `.`, `..`, absolute paths and `*.canon` are paths, made project-relative by the
    CLI, anything else a name; a directory selects the one package the files directly in it
    declare (an ancestor included); a directory without files of its own selects the package
    named after it, and none when no package has that name, even if its subdirectories hold files
    (`./game/items/entries` with files only in `IK1/` is unknown); files of several packages are
    a usage error (exit 2, no code); an unknown selector is named as typed, found against one
    `Packages` listing (`project.Match`). `-q` hides warnings, the summary
    still counts them; `--max-warnings` gives 4 only without errors. An I/O error is returned
    wrapped and exits 2, although API.md R3 does not list it and CLI.md §2.5 has no I/O exit code
    (departs from both, Louis-call 6); `ErrInternal` exits 3 with the report line, an interrupt
    130. Reason: correct before incremental (NFR-01 memoization is M4's workspace).
    [amended by 196, 330, 332]

144. **`init`, `new` and `version` outputs.** `canon init` names the project after its directory
    unless `--name` (an `IDENT`, else exit 2), writes `project acme {` / `canon: "0.1"` [amended by 568: the newest language version the compiler reads, `"0.2"` for compiler 0.4] / `roots {}`
    / `languages: [en]` / `}` (the canonical layout), adds `.canon/` to `.gitignore` unless a line
    holds it, and prints nothing; `--project` names an existing target directory. `canon new`
    takes lowerCamel `IDENT` segments (W1003's convention, E1125's reserved words refused), opens
    the project first (so `--project` must hold a valid `project.canon`), creates the directories
    under the project root and `<last>.canon` holding `/// Describe package <p> here.` then
    `package <p>`, refuses an existing file and prints nothing. Paths in their messages are
    project-relative (CLI.md §2.1). Both write through `os.Root` with modes 0600/0750 (gosec).
    `canon version` writes `(unknown)` for an unknown commit in text, `"commit":""` in JSON.
    Reason: CLI.md §3.1, §3.2, §3.14 leave these open.
    [amended by 332]

145. **The phase-2 seam is `build.Checker`**: `func(ctx, *project.Project, []*syntax.File,
    map[string]*diag.Bag) *check.Program`, i.e. `check.Check` with its `Folder` bound. Nil skips
    phase 2, as in M1 until `check.Check` and `eval.NewFolder` exist; then `build.Open` defaults it
    to `check.Check(ctx, p, files, bags, eval.NewFolder(bags, eval.Options{Budget: p.Budget}))`.
    `api` stays a thin adapter over `build` until `workspace` exists (M4). Reason: DECISIONS 34's
    two seams, with no import of an unfinished package.

146. **Stage B re-walks each top-level value against its declared types, as a safety net.**
    `verify.Verifier.Check` starts from the let's declared type (from `check.Program`, since a `Dur`
    or `Member` carries none) and follows field, element, key and entry types, never refs, checking
    refinements, Float32 overflow and finiteness, retired members and cases, refs, keyed-list keys,
    `@stable` values and assets. It does not replace the conversion checks of EVALUATION §4.3: a
    value converted earlier gets the same finding again, and §14 keeps one. Each finding marks
    exactly the value it is located at (`MarkInvalid`); `Result.Valid` is false then. The evaluation
    forms of `E3201` (sized integers, stored Durations) and `E3101` (loaded tables) are not
    `verify`'s: `E3201` is met at conversion (EVALUATION §4.3, §6.3), with `eval`/`check`.
    Reason: stage B holds for every value whatever conversions ran, reporting only verify's codes.

147. **Verification choices EVALUATION §5 leaves open.** A ref into a poisoned collection gets no
    finding and is marked invalid (§7.2). An unbound level-1 ref is marked invalid and returned in
    `Result.Unbound` (walk order, with its path) for `build`'s `eval.Host` adapter to report
    `E3505`, which ERRORS.md gives to `eval` though §3.4/§5 meet it in stage B; §4.8's `bool`
    cannot carry it yet (Louis-call 7). `E3502` fires only inside a live
    table entry; any enclosing retired entry allows anything (LOCK §4.3). Assets are checked clean
    path, then extension, then existence, only the first failure reported; nil `verify.Assets`
    finds no file. A hard error in a stage-B `where` re-run stops the walk and sets
    `Result.Poisoned` (§7.1: the root is aborted; the surface has no `Poison`, so the caller
    poisons). Related locations come from `Info.TypeExprs` inverted for the types built where they
    are written (refinements, refs, lists, maps, tables, optionals, unions: the checker must record
    those pointers), from the enum or case declaration for `E3506`, and from `@codes(…)` for
    `E3102` codes; the bound of `E3204`/`E3206` is the first non-regex argument. Dependent types
    (`E3801`, `E3802`) wait for M3: `value.Record` holds no bound parameter values. Reason: the
    strictest reading that reports nothing twice.

148. **The evaluator surfaces `verify` and `rules` consume.** `verify.Evaluator` is `Force`,
    `MarkInvalid` and `Where(ctx, *types.Predicate, it) (holds, ok)`, a re-run at no step cost
    (the conversion paid it); `rules.Evaluator` is `Invalid` and `Run(ctx, *syntax.CheckDecl, self)
    rules.Run{Aborted, Failed, Message, Reports}`, one run of one check, `self` nil at package
    level, aborted for a broken record's check. Both are consumer-side interfaces EVL implements;
    §4.8 has neither. `rules` places findings: an instance at its provenance span, `at f` at the
    field's value (path `.f`), a package check at its keyword, fail/warn at their `at` value with
    its path (no location for none), related to the whole check declaration; `Reads` from
    `Info.Uses`/`Selections`. Broken checks and records (`Info.Broken`) never run. A missing bag is
    `ErrNoBag` in `verify` and `rules`; a `Runner` serves one goroutine. Reason: §4.8 names only
    what `build` wires; the placement rules are `rules`'.
    [amended by 447]

149. **Comparing `canon.lock` with the sources (LOCK §4).** `lock.Sources` holds the current facts,
    each located at its entry, member or `@stable` value; `Skip(kind, name)` marks a collection
    that exists but is poisoned or broken, never compared (nor its fields). `File.Verify` reports
    per collection in canonical order. A gone key is `held` when a key the lock does not know now
    holds one of its `@stable` values (`KindStableValue`, first in canonical order), else `renamed`
    when exactly one key went and one came, else `removed`; a gone member is `held` (`KindCode`)
    or `removed`. A value or holder the lock itself records is never reported again (no finding
    beyond the conflict). A conflict names the collection (two holders of one value) or
    `collection.holder` (two values of one holder) and quotes both lines. `W6006` counts only new
    values (unknown holder and unknown value); retirements do not count. `Update` only adds.
    `E6004` needs `eval`'s layer application. Reason: every violation reported once.

150. **`check.Check` folds only through the Folder it is given.** A nil `bags` or `fold` is API
    misuse: `Check` returns nil (IMPLEMENTATION-PLAN §4.7 keeps the signature, so there is no
    error to return); `build` binds `eval.NewFolder`. The literal folder is a fixture of `check`'s
    tests only (§4.7: "tests of `check` pass a fixture folder that knows only literals"). A fold
    that fails without a finding in the owner's bag is `E3015` at the expression, so no
    declaration breaks silently. Reason: the evaluator stays the one evaluator.
    (Amended 2026-10-31: a fold that fails because it reads a const whose declaration already
    holds an error adds no `E3015`: its owner breaks with that error as the one finding.)

151. **What imports bind.** `import p` binds the last segment of `p` (SPEC §3's `import shared.ui
    // use qualified: ui.Tone`), `import p as q` binds `q`, `import p { A }` binds only `A`. Every
    import has an `ObjPackage` object: `Defs` of its alias, `NameUses` of its path's last part;
    the earlier parts name no object. An import binding a name the package declares is `E2005` at
    the import, `first` the declaration. Reason: TYPES §3.1 says "binds p" for a dotted `p`.

152. **What `check.Info` records where §4.7 leaves it open.** A qualifier of a qualified form is in
    `Uses` (type or package), a type qualifier's `Types` is the named type, a package qualifier
    has none. Built-in methods and members have one `ObjBuiltin` object per name (`Selections`,
    `NameUses`); `Define.value` has a field object. An entry selection of a collection whose keys
    are dynamic puts the `SelectorExpr` in `Keys`; its key names no object, like a built-in's
    parameter names, a load's form and options and an `expect` outcome. `Callee.TypeArgs` are the
    STDLIB type parameters in binding order (the receiver's `T`, or `K` and `V`, first);
    `Overload` is the row's index among the rows of its name in the receiver's STDLIB table; a
    recorded signature prints `Seq(T)` as `[T]`. An inner link of a `?.` chain has its type with
    the `?.` unwrapped; only the chain's end is optional (TYPES §6.5). `fail(…)`/`warn(…)` have
    type `none`; an entry's object has its element type, a type function's `DepUnion(F)`, a
    widget's its value parameter's type. Reason: every node answered once, nothing invented.

153. **Resolution details TYPES leaves open.** Level 1 of `ref T` (§10.2) counts the record whose
    field holds the ref as containing itself, and containment follows tables too. `.id` and
    `.retired` are members of a record exactly when some table of the program has it as its
    element (the condition of `E2105`). `E2102`'s hint is the other name in scope at the smallest edit
    distance, 1 or 2 and below the typed name's length, ties by byte order. `E2101` names the member qualified by its
    type's declared name (`Tone.warning`), as the user writes it. Reason: the strictest reading
    that keeps every example well typed.

154. **Typing details TYPES leaves open.** An optional field without default is not required in a
    literal (absent is `none`, as WIRE §5.4 decodes it); a spread anywhere suppresses `E3302`.
    `table T` and `stable table T` are statically identical. The literal rows of §6.4 (`[]`, `{}`,
    `none`, an integer literal with `Float`) are the checker's, `types.Join` does the rest. In a
    comparison the context-dependent operand is read from the other's type (a name contextually,
    a numeric literal as `Float` when the other is one); a right operand that is not is
    synthesized, but a name or a list, brace or lambda literal is read against the left's type; a
    ref compared with its entry type is dereferenced (`Conv` `Deref`); a literal union compares
    with its literals and with its alternative. `for k in m` is `E3018` with an empty second name;
    iterating a non-iterable is `E3002` against `[_]`; indexing a type with no index is `E3007`
    with operator `[]`; `x op= e` with `e` optional is `E3402`; calling an optional function
    value is `E3402`. Reason: one reading per construct, the strictest code that fits.
    [amended by 319]

155. **Literals are checked against refinements statically, with verify's codes.** A scalar literal,
    a constant string and a list literal's length checked against a refined type report `E3201`,
    `E3204` or `E3205` in phase 2 (TYPES §5.3, §7.4), although ERRORS.md gives `E3204`/`E3205` to
    `verify`; the declaration is then broken, so verification never repeats them. `E3204`'s bound
    is the refinement's source text. Reason: TYPES requires the static report.

156. **`E3804` covers every operator and conversion of a dependent value** (§11.4 "anything
    else"): its `{op}` is the operator, or the expected type of a conversion (`Int is not
    available on a dependent value (P(*))`). Reason: §11.4 names passing one as `ref items`.

157. **Constant expressions (TYPES §15, DECISIONS 103).** They may name their own binders (lambda
    parameters, comprehension variables); `if`, `match`, `load` and `self` are `E3015`. A `load`
    argument that is not constant is `E3015` with the kind `ConstValue`: ERRORS §1.4 has no kind
    for load arguments (gap for Louis).

158. **`values` is an option of every emit but `view`.** CODEGEN §2.1's bullet "`values` (default:
    every public value) selects the values emitted" and `resource/vocab`'s `emit cpp { values: …
    }` win over the table's column, which lists it for `json` only. Reason: the example is law.

159. **`W1002` is reported for every loaded package; `W1003` waits.** GRAMMAR §9.1 does not limit
    `W1002` to the selected packages (every example is documented). `W1003` is "on declarations of
    the selected packages only" (§9.2), and `check.Check` does not know the selection: it is not
    reported in M1 (gap for Louis: a selection for `Check`, or `W1003` in `build`).
    [amended by 322]

160. **Layers without imports.** `E1909` is reported when another loaded package declares the
    amended name (a layer file has no imports), a built-in name is `E1902`; `E1908`'s path starts
    with the let's first field (`paths.port`, `[k]` as written, `[#n]`). Reason: TYPES §3.1's
    per-file imports make "a name of another package" otherwise unreachable.

161. **Gaps the checker leaves strict.** `_` outside a widget parameter and a lone literal type are
    `E3002` although no expected/found pair fits the message (it prints `_`). A map literal key
    written `name:` that is a symbolic key of a collection with dynamic keys, or of a dependent
    key, and an amend segment `.k` naming a new key or an entry of a table with dynamic keys,
    have no `Info` entry: `Keys` and `Symbols` are keyed by expression and those keys are
    `Ident`s (contract gap). A record parameter whose type is neither a record nor a ref has no
    code (TYPES §11.1). A `@codes` member without a value is `E3201` with the value `none`; a
    type-function result refinement naming a parameter is `E3803`'s `argument` variant (§11.2
    has no variant of its own).

162. **`E7109` locates the offending character and quotes it.** The span is the first character
    at which the text stops being JSON (zero width at the end of the source), the `detail` is
    that character written as a JSON string (WIRE.md §7.3, `""` at the end), and the pointer is
    the innermost open array or object. Reason: ERRORS.md gives `E7109` one `Text` argument, and an
    English detail would be message text outside `internal/diag` (DECISIONS 27); gap for Louis:
    variants such as `eof` and `depth` would read better (`JSON syntax error: ""` at the end).
    Spans are in the content `source.FileSet` normalized (`\r\n` read as `\n`), so a raw
    `\r\n` inside a string is reported as `"\n"` at the LF.
    [amended by 208]

163. **`jsonsrc` returns `E7105`'s cases; `load` reports them.** ERRORS.md gives `E7105` to `load`,
    so `jsonsrc.Parse` returns an `*EncodingError` (span, and the unpaired surrogate or 0) and
    reports nothing: a UTF-16 or UTF-32 byte order mark (its bytes), the first byte that is not
    UTF-8 (the whole file is checked before its syntax), a `\u` escape of a low surrogate, or of
    a high one not followed by exactly the `\u` escape of a low one. The span is in the
    normalized `source.File.Content` (`\r\n` read as `\n`); `load` computes E7105's `{offset}`,
    a byte of the file, from the raw bytes. Reason: one reader, the owner reports.

164. **A JSON source with a repeated key has no tree.** Every key equal after decoding to an earlier
    key of its object is one `E7104` (at the repeat, `first` the first key, the pointer the
    repeat's value) and `Parse` returns `ErrDuplicateKey` without a tree; repeats before a syntax
    error are not reported, so a file that is not JSON has exactly one `E7109`. Reason: which
    value wins is undefined, and FORMATTER.md §14.1 leaves such a file unchanged.

165. **`jsonsrc.Format` writes a number's text as read.** FMT-02 canonicalizes the numbers read into
    Canon fields (WIRE.md §7.2) and keeps the others; `jsonsrc` does not know the types, so the
    caller sets `Node.Text` of each typed number first. `Format` writes no BOM. The layout equals
    WIRE.md §7.4 `pretty`; `wire` builds a `jsonsrc` tree and prints through
    `jsonsrc.AppendPretty` (the one printer, 2026-09-28). A node's pointer is built on demand from its container links
    (`Node.Pointer()`), never stored, so a tree's memory stays linear in its source. Reason:
    `jsonsrc` depends on `source` and `diag` only.

166. **The formatter's entry points.** `format.Source(src, kind, bag)` parses with the file
    kind the caller gives and returns `ErrSyntax` when `bag` holds an error of that file other than
    `E1123` (a lone BOM is removed, FORMATTER §1); `format.File(tree) ([]byte, error)` prints a
    tree and returns `ErrSyntax`, never panics, for a tree holding a `Bad` node or an empty node.
    The tree does not record findings, so an error reported without leaving such a node (a lexer
    error, `E1117` between two items on one line, `E1133` on a misplaced modifier, …) is refused
    only by `Source`, which reads them; `File` must be given a tree whose parse reported none.
    Reason: the caller (`api.Format`, `canon fmt`) builds its `*SyntaxError` from the bag, and only
    it knows whether a `project.canon` is the project root's.

167. **Comments sit outside their node's groups.** A node's own-line and trailing comments are
    printed around the node's groups, so a trailing comment breaks the lists enclosing its item but
    never the item itself (FORMATTER §8.2 keeps `id: String @json("dwID") // …` on one line); it
    still counts toward its line's width, as §7.1's `text(" // …")` says. In a `( )`/`[ ]` list
    the comma precedes an item's trailing comment. Reason: §7.1 does not say which group owns a
    comment's hard break; inside the item it would move every commented field's annotations.

168. **Comment placement FORMATTER §8 leaves open.** A comment ending a line inside a
    construct, or an own-line comment there, puts the break before the next token: an operator
    starts the continuation line with its operand (`a // c` / `  + b`), an `else` goes one level
    deeper with its block, whose `}` aligns with it, and one ending the line of an `else` does the
    same for the `{` or `if` after it (§3); other own-line comments start a continuation
    line one level deeper and the token after one takes its indentation. A one-line block comment
    followed on its line by code stays inline before it (§8.2 over §8.1), with one space on each
    side of every inline block comment; a block comment spanning lines after a token leads the next
    token, with what follows it on its line, on a line of its own; comments that shared a line keep
    sharing it. Every line of a block comment loses its trailing blanks (§2; "byte for byte" is
    read as "not re-indented"). A dropped comma leaves its comments to its neighbours: its trailing
    ones follow the separator written again after the token before (after the item in a broken
    brace list) when the comma shared that token's line, else they lead the next token on a line
    of their own. The colon of `key: { … }` in `project.canon` is kept when a comment follows it.
    Reason: the strictest reading that keeps the tree, every comment in order at its token, and
    idempotence (fuzzed, and tested by injecting a comment at every position of every example).
    [amended by 260]

169. **Layout details FORMATTER §6–§7 leave open.** Hugging applies to a lone positional argument
    with no comment on its parentheses or at its edges. A postfix chain is its primary expression,
    the steps before its first `.`/`?.` step (kept on the head's line, §3), then its other steps;
    with two calls or more a break point stands before every `.`/`?.` step, field steps included.
    An empty statement block is `{}` and does not break its if chain; a comment between a list's
    brackets breaks it (§6.1). Type aliases and match-type arms use rule A; expressions inside a
    type (refinements, `where`, dependent-map domains) are flat, like annotation arguments, whose
    comma precedes a trailing comment and whose own-line comments are indented one level. Rule A
    step 3's "fits on a new line" measures the value flat at the deeper indentation followed by
    the rest of that line, as §7.1's `fits` does. A range whose upper bound starts with `.` keeps a
    space after the operator (`a...x` would lex as `...`). The names in an import's braces keep no
    blank line (§4's import block). Reason: the literal readings; the range space is the one spot
    where "no spaces" would change the tokens.

170. **Groups holding a single-line bit keep their holder's mode in `fits` (FORMATTER §7.1).**
    §7.1 counts a group met after the one being decided as flat unless it holds a hard line break.
    With §6.1's single-line bit that is not idempotent (§1), as fuzzing showed: on one line and too
    wide, `fn f(a: A) -> A { … }` breaks its parameters, the block counting flat, then the block
    breaks too; the second run finds the block broken and keeps the parameters flat. A group that
    holds a brace list, a block or an if chain (a group whose layout reads a single-line bit) is
    counted in the mode of the command holding it, broken if it holds a hard line break; every
    other group follows §7.1 literally, so a later width-only group still counts flat (`(a, b) =>
    value` breaks its parameters when the flat value does not fit). `fits` meets a broken rule-A
    group as the printer does (step 3 ends the line after the operator). All examples stay fixed
    points, and a 10-minute `FuzzFormat` run on the final code (13 552 013 executions) finds no
    non-idempotent input. Gap for Louis: §7.1's parenthesis could read "a group met in rest that
    holds a brace list counts in the mode of the command holding it; any other counts as FLAT
    unless it contains a hardline".
    [amended by 212]

171. **Expression details the part-B review settled (TYPES §5–§12).** Parentheses are
    transparent: checked once, a parenthesis's `Types` is its content's, `Conv` sits on the
    innermost node, facts see through them. A brace literal against a dependent union (§11.4) is
    classified against the first branch that classifies it, in declaration order (the body, then
    the arms): §5.2 has no row (gap). A join (§6.4) types only a branch's own `none`, `[]` or
    `{}`; one nested deeper is `E3008`. `[].sum()` without an expected type is `E3314`.
    `s.matches(e)` with a non-regex `e` is `E3007` (`operator matches is not defined for String
    and T`), a parameter given by position and by name `E3004` `many` at the named argument, a
    binder in an arm of several patterns `E3603` at the binder, `Int` ordered against `Float`
    `E3310` with the right operand's type: no code or variant names them (gaps). A free built-in
    type parameter prints as `_`, a bound one as its type; a constraint failure is reported at
    the argument that bound it (`E3403` when it holds for `T` of a `T?`, `E3310` for an ordering
    constraint, else `E3002` against a type that meets it). `E3002`'s found side for a literal
    is its source text when it fits one line of 40 bytes, else `{ … }`. Reason: one finding per
    mistake, at the node written.

172. **Declaration details the part-A review settled.** A cycle between `const`s breaks them with
    no finding: `eval` finds the chain through their initializers' `Uses` and reports `E4301`
    (EVALUATION §3.2), which `check` does not own. (Amended 2026-11-01: a cycle that passes through a record's field default, which no initializer's `Uses` show, is reported by `check`, with the same message and a chain of consts, at the use that closes it from the first const in DECISIONS 187's order.) An amend path steps through `T?` (`none` is
    `E1905` when applied, §9.3) but never through a `ref` (`E1905`: §9.2 has no row); `E1908`
    compares paths of the same let; a second layer file of one name is still checked; `[k]` on a
    table or keyed list reached by record fields reads a bare `k` as a key. A dependent value is
    assignable only where the same type function is expected (`E3804`); a ref is assignable to a
    literal union over it. `pairs:` elements follow WIRE §4.1 (a translated `export fn` has a
    non-finite parameter: not `Bool`, an enum or a ref into a table). (Amended 2026-12-05: under
    529 a method that is not a lookup writes no `$` key; a lookup's class is read from its
    signature.) `E1903` containment is
    transitive (a record holding the input record through fields counts) and covers every type
    written in the package, bodies, aliases and signatures included; paths are counted once per
    record, a cycle reaching the record counting as many. Keyed-list keys written twice (literal
    elements, `entry t.k`) are `E3102` statically, the `DECISIONS 155` way; an entry key is an
    `INT` only for an integer key field, else `E3002`. An asset root is any path of WIRE §2.1,
    file-relative included; an unknown `@root` is `E7003`, as `project` words it. `load.text`
    needs a `String` type, `load.csv` without `header: true` needs `[[String]]` (`E7116`). An
    interpolated emit string is `E1132`, which the parser does not reach there. A `Name`
    argument is qualified only for another package (ERRORS §1.3); a static `E3201`/`E3204`/
    `E3205` relates the field or let it is stored in (EVALUATION §4.3); `E2006` writes the project
    directory as `.`. A package qualifier has no `Types` entry (DECISIONS 152).

173. **`wire` decodes, `load` reads.** `wire.Decoder{Bag, Pkg, Host, Partial, Coll}` has
    `Decode(ctx, Selection, t)` (a JSON value, or what an `at:` path with `*` selected, each `*`
    level a map or list of the items below it), `Dir(ctx, []File, t)` (load.dir: the files'
    selections and stems) and `CSV(ctx, header, rows, t)` (cells already split by RFC 4180; a nil
    header is `[[String]]`). Each returns the value, `ok` (false after any finding: the value is
    poisoned, WIRE §3.4) and a Go error for a misuse the checker or `load` should have refused: a
    type with no wire form met while decoding (`Range`, a function, `Kind(V)`, a case type), a `*`
    level whose type is no map or list (`ErrStar`), a default or dereference without a host.
    `wire.Host` is `Default(ctx, f, Instance, via)` (defaults are expressions, which only the
    evaluator runs, `= none` included, so `wire` imports no `syntax`; only an optional field
    without default needs no host; no default is evaluated once the decode has failed) and
    `Deref(ctx, ref)` (a discriminant read through a ref); the host reports its own false
    results. Files,
    globs, `at:` (`E7106`), CSV syntax (`E7113`), encodings (`E7105`) and `W7107` stay in `load`.
    Reason: one mapping, the file forms around it in the package that owns them (§3).
    [amended by 220]

174. **What decoding reports, and where.** Every finding carries the value's RFC 6901 pointer (a
    key's finding: its member value's) and no value path, which a keyed-list element's key,
    decoded after the failing field, would need. Besides WIRE's codes it reports the TYPES codes
    the mapping meets: `E3201` (integer, code key or Duration out of range, a token past `Int`
    quoted as written), `E3202` (a float overflowing its width), `E3301`, `E3302` (at the object;
    for CSV at the header row for a missing column, at the cell for an empty one), `E3312`,
    `E3102` (two load.dir files with one stem at `File.At`, two `$id` cells at the second),
    `E7104` (a repeated CSV column), `E7116` (a CSV column naming a field no cell can hold,
    `load.csv`). Keyed-list keys (`E3102`), refs (`E3501`), retired members and cases (`E3506`)
    and assets stay stage B's (DECISIONS 146). `E7110`'s `int`, `bits` and `retired` variants
    quote a scalar's JSON; a container there, and a `null` path intermediate, get the `kind`
    variant, whose type for an intermediate is its record's. `E7111`'s hint is the wire value of
    the member whose Canon name the text is, else the wire value chosen by `E2102`'s edit
    distance rule (DECISIONS 153). A bitmask past `Int` has bits no code has (codes are at most
    2^62): `E7111`'s `member` variant quoting the token. When an inline variant's tag fails, the
    keys of every case (fields, pairs slots, `$` keys) are claimed: no `E3301` follows from the
    one mistake (EVALUATION §7.2). Two object keys
    decoding to one key (`0` and `-0`, the only case) are `E3317` quoting both as written. A table
    key or stem is a `WORD` (`^[A-Za-z_][A-Za-z0-9_]*$`, not `_`), as table literals accept
    (TYPES §9.3); a root table, like a root record, ignores `$schema` (§5.12), a root map does
    not (its keys are data). A whole decoded table or keyed list is `Decoder.Coll`; a field collection some
    ref of the type targets is that interned collection, its owner the enclosing instance, as a
    level-1 ref's (RES-03); any other gets a collection of its own. Numbers are exact decimals
    whose exponent saturates, never `big.Rat` on a token (`1e999999999` would exhaust memory).
    Reason: WIRE §3.4's "every mismatch", with the codes TYPES already owns.

175. **A dependent value on a `Never` branch decodes as a symbol; verification rejects it.**
    WIRE §5.9 and §9 give `E3802` to a present value there, ERRORS gives `E3802` to `verify`, and
    TYPES §11.6 resolves dependent values in verification. The decoder computes every branch
    (reading discriminants through `Host.Deref`) and decodes against it; on `Never` it keeps the
    value as a `value.Symbol` (a string's text, else its compact JSON), which stage B rejects as
    a name the computed type lacks. Gap: `verify` does not evaluate dependent types yet
    (DECISIONS 147), so until it does such a value is not reported; `E3801` likewise waits.
    Reason: one owner per code, and a decoded value is what stage B verifies.

176. **CSV cells (WIRE §6.6).** An integer cell is a Canon `INT` (underscores between digits, no
    leading zero, `0x`, `0b`) with an optional `-`; a float cell an `INT` or `FLOAT`; a Duration
    cell either, exact, in the field's unit; a code cell or integer ref key `-?(0|[1-9][0-9]*)`.
    An unknown wire value is `E7111` and a range `E3201`/`E3202`/`E3203` as in JSON; only a cell
    that is no literal of its type is `E7108`. A cell equal to a string `none:` marker's text, or
    to another marker's JSON, is `none`. A column names a field by its one-key wire name; path,
    inline and pairs fields have none (a column naming one is `E3301`). A `table R` without a
    `$id` column is `E3302` naming `$id` at the header, and a `$id` value used twice `E3102` at
    the second cell naming the first, as two load.dir stems (gaps: §6.6 names neither). Reason:
    the strictest reading of each row of the cell table.

177. **Checker details the re-reviews settled.** The extensions of `asset(…, ext: [dds, png])`
    written as identifiers name no object, like an import path's leading parts (DECISIONS 151,
    152): `Symbols` holds only `IdentExpr`s. A WORD key of `entry t.k` is a member of an enum key
    field (`E3003` otherwise), a key of a ref key field (checked by `verify`), a `String`, or
    `E3002` (`expected Int, found String`). A name no scope has, checked against the error type,
    is silent (TYPES §1): it may be a contextual name of the type that failed. A join with an
    erroneous branch is the error type with no finding. `{ ...x }` with no expected type and `x`
    not a record is `E3305`. In `p == q` with `p: P(*)`, a bare `q` is read against `P(*)` and
    so stays symbolic even when a field `q` is in scope (§4.1 step 1 comes before scope; gap
    for Louis: §11.4 may mean the field).

178. **A multiline string keeps its value over FORMATTER §2.** Re-basing (§3) replaces the old
    prefix of each content line; a content line of blanks longer than the prefix keeps what follows
    it, and trailing blanks of content lines stay, since GRAMMAR §2.6 makes them part of the value
    and §1 forbids changing it. So a line inside a multiline string may end with a blank, against
    §2's "no line ends with a space or a tab". Gap for Louis: §2 could except string content.

179. **A brace-list item starting with `.` keeps a comma before it.** In a broken list (FORMATTER
    §6.1: no commas, one item per line) a line starting with `.`, such as a shorthand lambda key in
    `{ 0: 0, .a: [] }` or a `search` item, continues the line before (GRAMMAR §3.1 rule 3), and §10
    forbids adding parentheses; the item before it ends with `,`, a separator run, written right
    after that item and before its trailing comments (as in `( )` lists). Found by fuzzing.
    Gap for Louis: §6.1 could state this exception.

180. **Baked `gen/go` also refuses refs into `load.defines` tables, and fields of a case without
    fields (extends 124).** CODEGEN §5.8 gives such a ref a key getter plus `XxxValue() int64`
    and a baked sorted `(name, value)` table of the defines the emit's refs use; neither exists
    yet, and a key getter alone would ship half the API. So any ref whose target is a define table
    (a field, a list element, a map key, a lookup parameter) and any package whose IR carries
    `Defines` is `ErrUnsupported` naming the table; the define value getter and table land with
    `load` (M2/M3). A field, element or result typed as a case without fields is refused too: §5.5
    gives that case no Go type. An optional `Never?` field is omitted (§4.4); a plain `Never`
    reaches the generator only if stage E missed its `E8012`, and is refused. Messages name kinds
    (`Never`, `ref`), never their numbers.
     [amended by 222, 320, 323] [amended by 655]

181. **A Float32 -0.0 is `float32(math.Copysign(0, -1))` (amends 123).** `math.Copysign` is a
    `float64`, which a `float32` field, element or value does not accept; the conversion keeps
    the sign. A -0.0 constant stays refused.

182. **Go names: imported packages are escaped like the standard ones; overrides are
    exported.** CODEGEN §3.4 escapes, in lowercase positions, the package names generated files
    import; the Go package names of imported Canon packages are imports too, so a lookup
    parameter `q` next to `import q` is `q_` (`fn f(q: q.Q)` is `func F(q_ q.Q)`), and the
    builder's baked-data local `d` is `d_` when a package named `d` is imported. An escaped name
    that is itself an import (`q` and `q_` both imported) is `ErrNameCollision`. A `@go(name:)`
    override names public API (§1.3: exported identifiers), so a non-exported one is `ErrName`.
    A struct's storage and its methods are one Go selector namespace, checked as one scope.

183. **Reference layout: lookup tables built from the baked data return `*[N]T`, and
    generated Go is `gofmt -s` clean (amends 122).** `sync.OnceValue(func() *[6]*Column {…})`
    is indexed through the pointer (`columnOfTable()[s]`), so no call copies the table
    (`GroupedAreasVisibleTo`: 3.9 to 2.0 ns/op); a one-cell precomputed fn keeps its value. An
    element of a slice or array literal omits its type (`{…}` for `&T{…}` or `T{…}`), as
    `gofmt -s` writes it; the compile tests check that `gofmt -s -l` lists nothing.

184. **`pairs:` keys are checked by template, never slot by slot (WIRE §4.1–§4.2, SPEC §1).** A
    template whose keys start with `$`, or whose keys meet the other template of the same field,
    is `E3316` `pairsTemplate` (the rule of §4.1's `pairs:` row); a key of another field is
    `collision` or `prefix`. A clashing template stays compared, so later fields still meet it.

185. **The evaluator's cost model and recovery choices (EVALUATION §7, §12, §13).** Every AST value
    node evaluated costs one step, a callee's name and a method's `.m` included, so `xs.len()`
    is name + `.len` + call + the built-in's 1 (GRAMMAR's postfix ops, §12.1's shorthand `1 + 2`);
    a string template is one node plus its interpolations; `in` costs its node only; `sortBy`
    charges comparisons only, and every other built-in charges per element as it takes it,
    before invoking its function; `contains` by key costs the entries scanned. The budget's last
    step is the one that makes the count reach it (`steps >= budget`: E4401 there). A value
    completed while others are being forced is verified once none is (a ref may point into one
    still being built); stack frames name the fn (`Record.m` for a method) at its call site,
    lambdas counting toward the depth but not listed. Steps are charged to a check's name, else
    its record's or variant's, else `check`. Conversion findings carry the value path along a
    let's own literal nesting only; `E3503` keeps the unconverted record (marked invalid); a map
    key given twice at evaluation (`E3322`) keeps the first entry and marks the map invalid; a
    broken `entry` declaration poisons its let without a finding; retired members (`E3506`) and
    assets are left to stage B, which knows the retired-entry scope. Reason: one deterministic
    count, and no finding that another one already implies.
    [amended by 199]
186. **The evaluator's surfaces beyond IMPLEMENTATION-PLAN §4.8 (DECISIONS 148, Louis-call 7).**
    `eval` may not import `rules` or `verify` (§3), so `Evaluator.Run` returns `eval.CheckRun`
    (rules.Run's fields) and `Evaluator.Test(ctx, test, Builder)` takes a `Builder` (verify + the
    instance checks of a subject, findings returned) that `build`/`rules` implements: one
    adapter each, a field copy. `Where` finds a predicate's file by its expression (types.Predicate
    has no package). `host.Verify(…) bool` stays frozen: the build adapter calls
    `verify.Check`, then `ev.Poison(root)` on `Result.Poisoned` and `ev.ReportUnbound(root, ref,
    path)` (E3505, eval's) for each `Result.Unbound`, and returns `Result.Valid`. `Call` names
    its outermost frame `canTransition(open, taken)`: EVALUATION §2.3's "while computing" is
    English no code or variant carries (gap). A broken test does not run (`TestRun.Broken`); a
    hard error outside an expect subject stops it and is reported. Reason: the frozen contract
    kept, every new surface one adapter away from its consumer.
    [amended by 197]
187. **Const cycles and layers (DECISIONS 172, EVALUATION §3.2, §9.3).** A broken const, when
    forced or met by a fold, has its initializer uses followed to a cycle through itself, which
    is reported from its first const in (file path, position) order at the use closing it, so
    every const of it and the folder report the same `E4301` once (§14). Layers: an amendment
    replaces copy on write; the amended field becomes `Set`, and only the later defaulted fields
    of the instance whose field it replaced are re-evaluated; a path through a missing key,
    index or `none` is `E1905`, hard. An amendment adding an entry to a stable table, or changing
    a `@stable` field, is not applied: its let is poisoned and the amendment listed in
    `Evaluator.StableAmendments()` for `lock` to report `E6004` (lock's code; its txtar belongs
    in `internal/lock`, which EVL may not edit: gap until lock or build reports it). Reason: no
    lenient amendment, and one owner per code.

## 2026-09-24 — Louis

188. **`canon infer` is dropped from v0.1.** It sees only observed JSON values: it reads neither
    the JSON Schemas' constraints nor the loaders' clamps and defaults, so its draft is rewritten
    by hand anyway, and it is a one-off tool. Each domain's first type is written by an agent that
    reads the schema, the loader and the data together, then proven by `canon check` over every
    file. `canon convert` stays. This supersedes CLI.md §3.9 and step 1 of §6.4, and the `infer`
    rows and §8.2 of IMPLEMENTATION-PLAN; the `internal/infer` package is not built.

189. **The sovcommon `teamboard` integration leaves M1's acceptance.** IMPLEMENTATION-PLAN §6 M1
    item 6 (replace teamboard's hand-written loader in a sovcommon branch) is postponed until
    Louis schedules it; M1 is accepted on items 1–5. It stays a handoff in `meta/handoff/`.

190. **The GEN-01 review is the orchestrator's, not Louis's.** At the start of M2 the compiler
    regenerates `examples/pipeline/expected/`; the orchestrator reviews the diff against the
    conventions of the existing Go and C++ code (sovcommon, Source), decides, and M2 continues.
    The diff and the choices made are listed in `meta/handoff/` for Louis to read when he likes.

191. **The M4 studio integration spike is postponed.** IMPLEMENTATION-PLAN §6 M4 item 7 is dropped
    from M4's acceptance: the current resourcestudio will not be adapted, a new studio will be
    built from scratch on the Canon API. M4 is accepted on its other items.

192. **A generated file's header is one or two lines, in every language** (Louis, given live;
    the wording below is the orchestrator's reading, to confirm). Line 1 is the CODEGEN §2.4
    marker, unchanged. At most one more line follows: in Go's main file,
    `// Package <gopkg> is generated by canon from package <canon.pkg>.` (after a blank line, as
    Go requires); in a conformance file, one line `// Conformance vectors of package <pkg>,
    computed by the Canon evaluator.`; nothing in the other files. The package doc (GRM-08 `///`
    lines) and T1 leave the file header; T7 shrinks to that one line. This amends CODEGEN §2.5
    and SPEC §156 ("becomes the Go package doc and the C++/TypeScript file header comment").
    The declaration-level templates (T2–T6, T8–T11) are not headers and stay. The generated code
    follows the conventions of the code beside it: Go those of sovcommon, C++ those of Source's
    recent code, never its legacy style (no `m_` members, no `C` class prefix).

200. **Generated-program testing joins the test strategy (Louis, 2026-09-24; amends
    IMPLEMENTATION-PLAN §7.7).** Right after M1, QA builds a program generator in
    `internal/testkit` and four nightly property suites, each under a memory cap:
    rule-targeted mutation of the examples (one operator per ERRORS.md rule, the exact code
    expected); grammar-driven generation with token mutations (valid programs parse and survive
    format-reparse unchanged; corrupted ones get a located finding, never a panic);
    type-directed well-typed programs (check clean ⇒ build succeeds, generated Go compiles, its
    answers equal the evaluator's); metamorphic variants (renames, reordering, comments and
    whitespace change no finding and no output). A counterexample is shrunk and kept as a txtar.
    Reason: every rule is proven where someone thought to test it; this proves it where nobody
    did.
    [amended by 546]

## Decided without Louis (autonomous session 2026-09-24), to review

193. **Which sovcommon conventions baked Go adopts (DECISIONS 192, the gen/go review).** Adopted:
    the id type and member are `<Element>ID`, `<Element>ID<Key>` (GoCap on the suffix, as §3.2's
    list and decision 121's `GetInitialStatusID` already do; amends CODEGEN §3.3's `StatusId`);
    `FindBy<F>` reads a `map[<type>]int` index built once, never a scan (sovcommon's slice + map);
    the user package doc (GRM-08) and T1 are not generated (DECISIONS 192), and the Go runtime
    `rt.go` keeps its marker plus one line `// Package rt is the runtime of the Go code canon
    generates.` (amends §6.3's three-line doc). A case's `@go(name:)` replaces every name derived
    from the case (the type, `As<Name>`, the kind member), as a field's override drives its key
    getter (§3.5). A retired case's kind member gets `Retired.` like an enum member (§5.2).
    Kept, because a Louis decision or a collision rule requires them: unexported fields and
    getters (DECISIONS 4), the `Get` prefix (ACCEPTED-CHOICES 18: user fields never collide with
    `ID`, `Kind`, `String`), the `self` receiver (§3.4: reserved, so it never collides with a
    parameter; linters skip generated files), explicit enum values (`@codes`, stable wire), and
    interior-`_` storage names (decision 121). Reason: sovcommon's form wherever it is safe, the
    spec's wherever sovcommon's could collide. Queued for Louis in `meta/handoff/`.

194. **Stage E details the IR review settled (CODEGEN §4.4, §5.6, §12; EVALUATION §2.3).** An
    explicit `values: []` is expanded to every public value, as the backends read it (127). A
    define table or record is `E8012`/`E8151` for an emit whose target cannot represent it
    (baked Go, 180) or that needs its fingerprint (`emit json`, `data`/`embedded` modes: canon-fp
    has no Define form, 126), and a ref into a define table is `E8012` for baked Go (180), so
    `check` fails wherever `build` would (37). `E8005` covers every name gen/go declares, read
    from one name plan in `ir` that gen/go uses; `E8011` refuses an unexported Go override (182). A wildcard `_ =>` arm's branch
    is named after the first member it covers, in declaration order (§5.6 names only patterns).
    Every receiver and cell of an `export fn` is evaluated and each failure reported; nothing
    stops at the first. A foreign type's methods are precomputed on the importer's receivers,
    because its encoded `$` keys need them (WIRE §5.11, 128), beyond §2.3's own-package wording.
    `E8101` skips TS `types` mode (it emits no values); its other cases land with M6. Reason: no
    finding that `build` could meet and `check` could not, and no error hidden behind another.
    [amended by 222, 319] [amended by 655]

195. **The evaluator's resource bounds and details the eval review settled (EVALUATION §3.3,
    §12; STDLIB §4.2).** `E4402`'s 10 000 frames count every live user frame of the invocation,
    across nested roots (forced lets, check runs, `where` re-runs, precomputations), so chained
    forcing is bounded. `+` on lists and strings charges one step per element or byte of its
    result (amends §4.2's "0 extra"), so doubling a value runs into `E4401`, never out of memory.
    Every walk over a value (equality, text form, set hashing) is iterative or charged per node
    visited, and graph built-ins run on an explicit stack; no input reaches the host stack limit.
    A set coerces its elements to the call's static element type before hashing (TYPES §7.5).
    A free `where` re-run past its cap (the budget) aborts that re-run only: poisoned, no
    `E4401`, evaluation continues. `toMap` evaluates `keyF`, detects `E4502`, then `valF`. The
    heaviest root of §12.2 is the first charged on a tie. A stage-A dereference and stage B's
    verification of the same ref both report `E3501` (different locations, §14 keeps both).
    Internal errors surface as `ErrInternal`; `withIdentity` keeps the same instance. (Amended
    2026-11-01: it retags in place only a fresh record nothing else holds; any other is copied, and
    the copy shares the instance, so evaluation order never changes a result, EVALUATION §4.1.) Values
    nested deeper than the host stack allows, and shared values whose tree is exponential
    (`l = [l, l]`) under the free verification walk, are bounded only by these walks being
    iterative and charged: a code or value-size limit needs ERRORS.md and value.go (Louis-call).
    [amended by 210] [amended by 509]

196. **What `build` does where the spec is silent (the build review).** An error in any loaded
    package, selected or imported, blocks code, data and lock; the imported package's error
    findings are then reported with the selection's (API R2 extended), so nothing is refused
    without its reason. A build with layers never writes `canon.lock` (EVALUATION §9.3, LOCK
    §6.1 over §5). `Revision()` hashes `<dir>/canon.lock` of every directory holding a source
    file, and of its ancestors, whatever the selection (API S3: it cannot know packages unparsed). Two outputs at one path are `E8152` unless both are a runtime helper
    file (WIRE §8.1's letter). `--adopt` takes only a C++ header (CODEGEN §2.4); a JSON output is
    `E8001` even when listed. A target without a generator yet (M1: cpp, ts, view) is refused
    before analysis, naming the emit (`build.ErrNoGenerator`); a `load` before M3 is
    `build.ErrLoad`: both are Go errors, exit 2, until their milestone. `build` writes its outputs
    and locks itself, all or nothing on a write error (IMPLEMENTATION-PLAN §3; a crash between
    renames can leave a mix). Layers reach the evaluator in
    M1 (187 implements them; supersedes 143's "not applied before M3"). Reason: nothing written
    that `check` would reject, and every refusal names its cause.

197. **Completing 195 (the eval re-review).** `r.len()` is `max(end − start, 0)`, `E4002` if
    open (STDLIB §10 amended: a range's elements are `start, start + 1, …` below `end`, §1.2, so
    `len() == 0` iff `isEmpty()`). Every built-in that produces a string charges one step per
    byte of its result, before building it: interpolation, `join`, `replace`, `lower`, `upper`,
    `trim*`, `String`, format specs (amends STDLIB §7, §9.1). `value.Equal` and `CanonText` are
    iterative with a same-instance shortcut (no signature change to value.go). `E4402`'s
    "(n more frames)" counts every live frame of the invocation, the forcing roots' included, as
    its limit does. `Evaluator.Test`'s `Builder.Build(ctx, v, capture *diag.Bag)` reports into
    the expect's capture bag (amends 186's "findings returned"), whose limit is lifted so that
    `fails "text"` sees every finding; an expect's operand text is capped like `VisitedUpTo`.
    The per-byte charge adds to each built-in's listed cost (1, n, values visited), never replaces
    it; `value` gains `TextLenUpTo` and `TextUpTo` (additions beside the frozen value.go).
    `split` charges one step per part and per byte of its parts. `==` and every equality the
    evaluator runs (`in`, `contains`, `indexOf`, map and set lookups) charge one step per
    composite pair visited through `value.EqualUpTo` (amends TYPES §7.5 and §12.1's one node), so
    comparing wide shared values runs into `E4401`; the pair memo starts past a named threshold.
    [amended by 199, 210]

198. **A fieldless case's doc goes on its kind member (CODEGEN §2.6, §5.2; the gen/go review).**
    A case's doc sits on its Go type; a case with no fields has no type, so its doc goes on the
    kind-enum member, followed by `Retired.` when retired. Other kind members carry only
    `Retired.`. An optional `@stable` field is refused for every table, emitted or not (LOCK
    `E6003`). Reason: no prose lost, none duplicated.

199. **No evaluator work is unbounded per step (the fourth eval review).** Equality charges one
    step per pair compared, scalar pairs included, so `x in xs`, `xs == ys` and `contains` over
    n elements cost n (amends DECISIONS 185's "`in` costs its node only" and 197's composite
    pairs). A map finds a key through a hash index, never a scan, so `m[k]` stays O(1) and a
    map equality is linear. The set hash walks at most a named number of nodes per element (equal
    values share that prefix; the charged equality decides). Binding level-1 refs is iterative,
    and the evaluator remembers, per node and owned-collection set, subtrees holding no unbound
    ref, so repeated literals over one shared value do not walk it again. A set operation over n
    elements costs O(n) plus the equality charges of genuine hash matches: a map hashes by its
    size and an order-free sum of its entry hashes, computed once per map. `@stable` comparisons while applying an amendment are
    free, as layer path resolution is (§12.1), and iterative. Equality charges add to a built-in's
    listed cost (`contains` over n costs its visits plus n pairs), as 197's per-byte charges do. Reason: every step of the budget
    buys a bounded amount of time and memory, so `E4401` is the only way evaluation runs long.

201. **`Build` and `canon build` where API.md and CLI.md are silent (the api/cli review).** An
    unknown `Target` in `BuildOptions.Targets` is refused with `ErrBadValue` (`*ValueError`,
    expected `go, cpp, ts, json or view`), never dropped; a writing `Build` holds the project's
    write lock (S9) and returns the revision read after its writes (S10). The build report: a lock
    is listed only when it gains lines; text lists changed outputs under their target, prefixed
    `stale ` under `--check`; JSON lists every output, `unchanged` included; the JSON summary is
    check's (`truncated` kept) followed by `written` and `stale`; `-q` prints errors only. Every
    printed path is a display path, write errors included. Example goldens are written by
    `internal/testkit/golden -update` (Check, then Build into the fixture roots), and
    `goldens-check` also fails on a written output MANIFEST does not list. A golden module's smoke
    test lives in `internal/testkit/golden/testdata/smoke/<example>/`, copied beside a temporary
    copy of the module by goldens-vet (expected/ holds only compiler output).

     Note (v0.5 run, API-OUTSHA): the expected list grew with the targets: today "go, cpp, ts, json, bin,
     view or text" (API.md §13.1 B1b, ERRORS.md E1019/E8003).
     Note (v0.5.1): bash and env join the list (API.md §13.1 B1b).
202. **Generated names that are not identifiers, and imports in the name plan (IR round 2).** A
    name derived without an override that is not a valid identifier in its target (a field `_1`
    whose Go getter would be `1`, or `__` giving an empty name) is `E8011` at the declaration,
    as an override would be (ERRORS.md's template names the override; the message names the
    derived name), so `check` refuses what `build` would (37). The Go name plan declares an
    import only when the generated code will use it (`math` only for a `-0.0` literal), so a
    Canon import named like a standard package collides only where gen/go really imports it.

203. **A Go override also renames its storage; one E8005 per cause (IR round 2 review).** A
    field's Go storage name derives from its effective name (the `@go(name:)` override when there
    is one, lowerCamel'd, interior-`_` forms of decision 121 unchanged), so the remedy CODEGEN
    §3.5 gives for a collision fixes it whole. Two items colliding in several derived names
    (getter and storage) give one `E8005`, at the getter. The Go name plan covers baked mode; a
    `data`/`embedded`/`types` go emit is checked only for its overrides (`E8011`) until M2 gives
    those modes their plan.

204. **Conformance vectors where CONFORMANCE.md is silent (the conform unit).** For a Float bound
    the neighbours are the adjacent representable values (`math.Nextafter`), and an exclusive
    upper bound `..b` contributes b's predecessor, b and its successor (§6.2's `b − 1` is for
    integers). To collect §6.1's calls, `build` runs the package's tests with a budget of their
    own, discards their findings and keeps the calls made before any stop (EVALUATION §1's "build
    does not run tests" means reports nothing). A value first forced inside a vector evaluation
    is charged to that vector's cap. A vector stopped by a poisoned read cannot happen in a build
    that emits (errors block, 196); `conform` returns `ErrNoOutcome` as an internal error. A
    translated fn reading a path with no candidate rule (an input field, a ref, a method of self)
    is refused at stage E with the E900x code whose meaning fits, never at build time as a Go
    error; if none fits, it stays a Louis-call.

## 2026-09-24 — Louis (afternoon)

205. **Generated Go targets the current Go only.** The Go 1.23 floor (CG-10, IMPLEMENTATION-PLAN
     §6 M1 item 4 and §7.8's "Go 1.23 and current") is dropped: generated Go is built, vetted and
     smoke-tested with the Go installed here. Reason: no consumer needs 1.23.

206. **No integration before the language is proven flawless on advanced tests.** The sovcommon
     `teamboard` integration (postponed by 189) and every other consumer integration wait until
     the generated-program suites of decision 200 run clean (every ERRORS.md rule mutated, well-
     typed programs agreeing between evaluator and generated code, metamorphic variants) and
     conformance is green. M1.5 is therefore pulled forward: it starts now, beside M2.
     [amended by 546]

207. **The spec follows the decisions, and technical calls are the orchestrator's.** When a
     DECISIONS item overrides spec text, the orchestrator rewrites that text (spec/, SPEC.md,
     CLI.md, IMPLEMENTATION-PLAN) in a reviewed commit, without asking; builders still never edit
     the spec. A technical gap is decided by the orchestrator (strictest consistent reading) and
     logged in `meta/decisions/log-<date>.md`; only direction questions go to Louis.

208. **`E7109` names what went wrong, by variant (amends 162).** The span and pointer stay as 162
     says. The detail becomes three variants: `eof` (the source ends before or inside a value: `JSON syntax
     error: unexpected end of input`), `depth` (the opener past the nesting limit of WIRE.md §3.1:
     `nested deeper than {limit} levels`), and `char` (every other case: `unexpected character
     {char}`, `char` the offending character written as a JSON string, WIRE.md §7.3, a source
     excerpt and so `Text`). Reason: Louis's 2026-09-24 demo read `JSON syntax error: ""` as a bug
     (the gap 162 left for him); variants keep English inside `internal/diag` (DECISIONS 27).

209. **A broken check or field default breaks its record or variant (TYPES.md §1).** The members
     that run implicitly on every value of a record or case — its checks (named or not, `check`
     and `warn`, blocks included) and its field defaults — are part of its body: when one is
     broken, the record or variant is broken, and so is everything naming it (no data typed by it
     is decoded or verified; its static findings are all reported). A broken method breaks only
     the declarations that call it. Reason: a broken check reached the evaluator as an internal
     error (demo of 2026-09-24); skipping only that check would widen the frozen `check.Info`.

210. **Implicit frames: field defaults and `where` runs (amends 195, 197; EVALUATION.md §3.3).**
     Evaluating a field default and running a `where` predicate (the stage-B root included) each
     open one implicit frame that counts toward E4402's 10 000 limit, so no input reaches the host
     stack (195). Implicit frames are never listed in `Stack` and are not counted by `(n more
     frames)` (197's count is the listed kind); they cost no step (§12.1 already charges their
     nodes). An E4402 met on entering an implicit frame is reported at the default expression or
     at the predicate: the frame has no call syntax, and that is its only source text. A fold
     (TYPES.md §15) is constant-only: it reads no let (a key dereference reads one), calls no user
     fn or method and runs no `load`; one that does stops without a finding (150's E3015).
     Reason: three valid programs overflowed the host stack (overnight run, A3 eval).

211. **A broken brace list keeps a comma wherever GRAMMAR §3.1 would join the lines (extends
     179).** In a broken brace list (FORMATTER §6.1: no commas), the item before a line break ends
     with `,` when that item's last token is in rule 2's cannot-end set (the keywords `and or not
     in is else where as` used as data-symbol names, LEX-08(a)), or when the next item's first
     token is in the part of rule 3's continuation set that can start an item (`.` and the keywords
     `and or in is else where`); FORMATTER §6.1 states the exception. The line rules stay lexical:
     a keyword used as a data word joins like the keyword (this supersedes the M1.5 log call
     "keywords used as names … no join"). Blank lines between own-line comments follow FORMATTER
     §4 (removed inside expressions and `( )`/`[ ]` lists), except between two doc-comment blocks,
     which stay apart everywhere (§8.1: formatting never moves or merges a doc comment). Reason: an
     enum member named `in` reparsed as a continuation (E1116) or could not end a line (E1117);
     two `///` blocks merged (progen and fuzzing, overnight run).
     [amended by 302]

212. **`fits` measures a group as the printer prints it (amends 170).** A group met while measuring
     is broken if it holds a hard line break, or its own written-broken bit is set, **and its holder
     is in BREAK mode**; under a FLAT holder it is flat (FORMATTER §7.1's print pseudo-code); a
     genuine hard line break still forces the holder itself (§8.2). Reason: `fits` stopped early on a
     group the printer later printed flat, and a parameter list overflowed (overnight run).

213. **Stage E and broken or refused input.** A broken declaration (TYPES.md §1) never enters the
     emit IR: no stage-E rule judges it, its names or a pair it is part of (an E8005 between a broken
     and a sound declaration is a cascade). An emit whose mode is refused (E8009) keeps its `out`,
     directory and package in every rule that does not depend on the mode (E8004, E8007, E8008,
     E8011 of its package name, E8104); only mode-dependent validation is skipped. A name derived
     from a refused `@go`/`@cpp` type name (its members, id type, case types) is that type's E8011,
     not its own; provenance decides, never a text prefix. The same holds for its methods' generated
     helpers (Go pure functions and tests, C++ `<Class>_<fn>`, conformance vectors), and only when
     the name built on the type's default name is valid; otherwise the item keeps its own E8011. The default Go `package` (the last
     element of `out`) is validated like a written one: not a Go identifier, or a keyword, is E8009
     `package` at the emit. Reason: A3 ir review (overnight run).
     [amended by 215]

214. **Every syntax error breaks the declaration holding it; misplaced constructs are still
     checked.** TYPES.md §1 (a declaration with a static error is broken) holds for lexer and parser
     findings too, not only through a recovery node (IMPLEMENTATION-PLAN §4.7): the checker breaks
     every declaration whose span contains a syntax finding (E1101, E1109, E1129, E1130, E1134,
     E1135 …), and a broken declaration is never evaluated. A misplaced but well-formed construct
     (`return`/`expect`/`break` out of place, a brace literal, `if` or `match` as a header operand)
     keeps its normal node, so its operands are checked and their own findings reported (GRAMMAR
     §10, SPEC §10.3: every error is reported; 209). An invalid format spec is not attached to its
     interpolation (no E4503 cascade). Reason: A3 syntax review (overnight run).

215. **The default Go package is read from `out` as declared, never from a checkout path
     (amends 213).** "The last element of `out`" (CODEGEN §2.1) is taken after resolving `out`
     against the roots as written in `project.canon`: `--root` overrides and the absolute checkout
     path never change a package name (DOCTRINE §5). When that last element would be the project
     directory itself (`out` resolving to `.`), there is none: `package` must be written, else
     E8009 `package` with an empty value. check validates it through `project`'s own resolver (no
     second copy), and ir derives the same name the same way. A literal holding a lexer error
     (E1109, E1110, E1111 …) has the error type (TYPES §1): no fold, no static check on a made-up
     value. Reason: check C1 review (overnight run).

216. **A comma is kept where dropping it would change what a `///` comment documents (FORMATTER
     §1, §11 over 168).** In a broken list, a comma whose removal would attach a `///` comment to
     another item, merge two doc blocks, or turn a `///` written after code into a doc comment is
     not dropped: it stays on its own line, where it was, with its comments (`a` / `/// d1` / `,` /
     `b`; `a` / `, /// x` / `b`). Every other comma follows 168 and 211. Inside import braces (whose
     names are sorted, FORMATTER §9.1, and can hold no doc), a comma is kept whenever its leading
     comments end in a doc block with no blank line after it or it carries a `, /// x` comment,
     whatever follows it (stable under sorting, so idempotent); it moves with the name before it,
     and the formatter's same-comments invariant pairs its comments with that name. Reason: FuzzFormat found
     `record A{A:A\n///\n,A:A}` changing W1001 (overnight run).
     [amended by 260]

217. **E2001 is judged once, by `build`, on the whole project's package clauses.** A directory's
     packages are a property of the layout, which only phase 1 (every file parsed) sees whole:
     `build` reports E2001 for each loaded package whose directory also holds a file of another
     package, both files legally placed, unless the directory holds its own package (TYPES.md §3.1:
     a directory holding its own package is never E2001) (TYPES.md §3.1 rule 1: the directory's own package or an
     ancestor), at the loaded package's file, in its Result, whichever of the two is selected;
     an illegally placed file is E2006's alone (check). `check` no longer judges E2001. No
     unloaded package is ever resolved or checked (EVALUATION.md §1). ERRORS.md moves E2001's
     owner to `build`. Reason: A3 build review (overnight run).

218. **`E7113` names its CSV defect by variant (like 208).** `bareQuote`, `unclosed`, `afterQuote`
     (each `n:Int`, the record) and `fieldCount` (`n`, `got`, `want`), replacing the English
     `reason:Text` (ERRORS.md §1.3: English is never an argument). Reason: the load-forms unit
     (overnight run) had to invent the reason words.

219. **A case used as a type has a canon-fp form.** A field typed `Shape.box` (valid Canon, TYPES
     §12) fingerprints as `case(@N,"<case wire tag>")` — the variant numbered as usual and the
     case's wire tag (FINGERPRINT §4.4) — so data holding it has a schema and `emit json` never
     aborts. Generators that do not write such a field yet report it at stage E (E8019 `CaseField`)
     until they do (owed feature). Reason: the ERRORS ir-group unit found a check-clean program
     whose build aborted on the fingerprint (overnight run).

220. **`wire.Host` for dependent types in loaded data (amends 173).** `wire.Decoder` gains
     `Outer` (the record whose field the load gives, its arguments, the dependent map binders:
     what the decoded value's type arguments may name), and `wire.Host` gains `Bind(rec, params)`
     (arguments bound to an applied record instance, TYPES §11.1), `Cycle(ctx, ref)` (an entry
     needed to decode itself, EVALUATION §3.2), `Reads(f, fields)` (the fields a default reads,
     TYPES §15: a default waits only on a waiting field it reads) and `Savepoint()` (an attempt
     whose undo takes back its steps and bindings, leaving no trace). `wire` still evaluates
     nothing. Reason: the gate lift (d5062a3) decodes dependent types in two passes; ADR-0005.

221. **Who reports view and translation findings; how the view model is written.** `check`
     resolves and types views and translation files (targets, item and magic names, key
     segments, every view expression and template) and reports only TYPES/RES codes there, plus
     `E1633` (`check … at f`) and `E1703` (a translated template's type error, I18N T2); `views`
     reports the other `E16xx`/`W16xx`, `i18n` the other `E17xx` and `W1701` (ERRORS.md §1's
     Package column). `views` builds the `api/vm` structs and `gen/view` serializes them; `build`
     writes the `view` target itself in phase 8 (it is not an `ir.Generator`), even with errors.
     The model's `findings` are those of phases 1–7. Magic names are typed (VIEWMODEL §3.4). TS
     data mode moves from M3 to M6. Reason: M3 scoping (log-2026-09-28).

222. **Refs into `load.defines` tables are written in Go and C++ (lifts 180; amends 194).** CODEGEN
     §5.8 now names the per-emit define table (Go `defines<Table>`, C++ `detail::k<Table>Defines`,
     sorted, binary search, generated names under §3.5), the value getters for `ref D`, `ref D?` and
     `[ref D]`, and the load error for a key missing from the table; baked emits write the value.
     Stage E no longer refuses a ref into a define table for baked Go; a define table or record
     itself stays E8012/E8151 where canon-fp or the target cannot represent it (126, 194). `types`
     mode: an `input` field is E8019 `InputField` (types mode has no `LoadInputs`, CODEGEN §2.2).
     Reason: M3 acceptance 6 (`events` refs a define table) and examples `game.items`,
     `features.legacycpp` check clean but could not be built.

223. **`api.Origin` carries the amendment chain, the produced text and cut frames; `ErrInputField`
     (frozen contract, IMPLEMENTATION-PLAN §4 review rule; ADR-0007).** `Origin` gains `Text`,
     `MoreFrames` and `Replaced` (appended after `Stack`); `ErrInputField` is new (R5); R6 names
     what `ErrNoValue` wraps; `Value.JSON()` is the compact wire form. `canon explain` (CLI §3.7)
     reads them. Reason: M3 acceptance 4.

224. **What a code emit writes as a type never exposes a `local` type (`E2111`, TYPES §3.7).** SPEC
     §4 says a `local` type is never emitted and CODEGEN §2.1 that every public type is, and nothing
     said which wins when a public record held a local one by value (the generated C++ did not
     compile). `check` refuses it wherever a `go`, `cpp` or `ts` emit would write the local type
     (public types, `export fn` and method signatures, selected public lets), except as a `ref`
     target (held by key); a non-exported public `fn` or a JSON-only value may use local types.

225. **Every pattern of an input's alias chain is checked at load (`ir.Field.Patterns`, frozen
     contract under IMPLEMENTATION-PLAN §4's review rule; ADR-0008).** TYPES §7.4 checks both
     patterns of a chain; the loaders checked only the outermost. `ir.Field.Pattern` becomes
     `Patterns` (each distinct pattern once, innermost first in alias-chain order); C++ tables `kPattern`, `kPattern2`, …; Go
     `input_<T>_<store>_Pattern`, `_Pattern2`, …; range and length before the patterns; one line
     per variable. CODEGEN §5.12/§7.7 synced.

226. **Variant-level methods (TYPES §12.1).** GRAMMAR §7 admits `fn` in a variant body outside any
     case, and TYPES gave it no scope, so check never checked it. `self` is the variant value
     (typed `V`), no field is in scope, and the case is read through `self.kind`, `match` or `is`.

227. **The studio package is loaded for view checks only when the selection uses it.** VIEWMODEL
     G16 resolves studio names against `project.studio` whether or not it is imported. The studio
     is loaded, checked and treated as an import (its errors reported and blocking, DECISIONS 196)
     only when a loaded package declares a view, a `@menu` or an `emit view`; otherwise it is not
     loaded, so an error in it never blocks an unrelated selection.

228. **Which views are broken is recorded by check (`Info.BrokenViews`, frozen-contract addition
     under IMPLEMENTATION-PLAN §4's review rule; ADR-0009).** VIEWMODEL J4 and I18N F4 act on a
     view holding an error; deciding it from the bag's findings made the view model and the
     catalogue depend on the findings limit (API F7). `Info.BrokenTranslations` does the same for
     translation entries holding an error, which are not rendered (I18N T2).

229. **An emit may write the same output to several places (`out` is a string or a list).**
     Louis, 2026-09-29: each consumer service is its own repository pinning a shared library
     version (`sovcommon`), so a data change costs a library release and one version bump per
     service; generating straight into each service (decision 1) removes both. E8002 stays (one
     emit per target per package); `go`, `cpp`, `ts` and `json` accept `out: [<path>, …]` (`view`
     keeps one path). The list is non-empty, and two entries may not share an owning root (the
     closest declared root, CODEGEN §2.8) (`E8009`). Every copy has the same mode and options;
     copies differ only in the import paths or includes of imported packages. A copy of package
     P under root R uses the copy of an imported package Q under R, or Q's only copy when Q has
     one; otherwise `E8004`. Every copy is an output (collisions `E8152`, lock, markers). A named
     group of destinations in `project.canon` is deferred until the repetition shows. CODEGEN
     §2.1, §2.3, §2.8, ERRORS E8004/E8009 rows, GRAMMAR's emit option schema and WIRE §8.1
     synced, with 269.
     [amended by 439] [amended by 611, 612]

230. **The edit journal is untrusted input (API.md §2.2, §10.3, O5; ADR-0010).** The journal is
     `.canon/journal/<hex>.json`, the new revision without its scheme prefix (`r1:`; `:` is illegal
     in Windows names). It records each file's previous content and mode, the SHA-256 of its new
     content, the directories the edit creates and removes, and the writer's host and pid. `Open`
     runs `Recover` and a cloned repository could ship a journal, so a rollback or recovery
     restores only files still in the recorded new state (all or nothing), accepts only paths inside
     the project or a current root with no `.` segment and a `.canon`, `.json` or `.lock`
     extension, never traverses a symbolic link, applies only the rw permission bits (a setuid,
     setgid or sticky bit refuses the journal), keeps another host's journal and leaves a live
     writer's alone. While a journal is present every writing `Edit` is refused; a journal `Open`
     must keep, and an edit through a symbolic link or into a hidden path, fail with an error
     wrapping `ErrProject` that names the journal or the files. The OS `WriteFile` is durable
     (temporary file, fsync, rename; optional `SyncDir`), writes a link's target and never replaces
     the link; a writer staging to a fixed temporary name first removes whatever entry sits there.
     `Recover` logs one Warn line whenever it removes a decodable journal. N11 lists the accepted
     residual risks. Reason: log-2026-09-29 M4 (journal file name, U4c, U4c-r, U4c rounds 2 and 3,
     "Journal threat model", U4c final, U5b, U5b-r, U8-r, U8 re-review): §10.3 and O5 were silent
     on a foreign or hostile journal.
     [amended by 351, 375]

231. **What the journal cannot recover is not editable (API.md §7.2, N2, N3).** Reason `format` also
     covers a JSON source whose file extension is not `.json` and a value whose defining file has a
     `.`-prefixed segment (`.canon` included); an N2 template value starting with `.` is
     `ErrBadValue`, and an expanded path with a hidden segment is refused at apply with an error
     wrapping `ErrProject`, so `Value`, `DryRun` and `Edit` agree. Below a `load` `at:` path past a
     `*`, structural ops act on the `*`-level member and are allowed only when it holds nothing but
     the selected remainder, at index 0; otherwise `format`, `Detail` naming the outside datum as
     `<display>#<pointer>`. Reason: log-2026-09-29 M4 U4c final, U5b-r, U5b-r3, B10, B10-r, B10-r2.

232. **An edit writes only its own, whole, conflict-free lock lines (API.md E20; LOCK.md §5,
     §6.2).** The lines come from the ids the edit's ops add or retire, with the facts of the
     post-edit analysis; a `Set` or `Reset` on a root stable-table entry the lock does not hold yet
     records its id. An edit that adds or retires no id never touches a `canon.lock`. Under
     `AllowErrors` an id is locked whenever its own entry evaluates (a studio never needs `canon
     build` to lock), but only whole, and only when no fact conflicts with the lock as read or
     duplicates another fact the post-edit sources would lock; ids conflicting among themselves are
     all skipped; facts the lock already holds are not tested again, so a `Retire` of a held id
     records `retired` even when an unlocked holder duplicates its value. Reason: log-2026-09-29 M4
     U5b, U5b-r, U5b-r2, U5b-r3, U7b (B8), B8-r: "lines after minus lines before" lost lines when
     the base had errors, and a duplicated value once locked would be wrong for good.

233. **`canon lock check` forces stable tables whole and verifies nothing else; a merged lock fact
     keeps its earliest line (LOCK.md §8, §2.4).** §8 step 2 ("no other value is forced, no check
     runs") wins over §4.5, which is about `build`. Evaluation cannot compute part of a table, so
     each stable table is forced whole, and "no other value" means no other `let` or table. Of
     identical facts merged on reading, the earliest line is kept, and findings cite it. Reason:
     log-2026-09-29 M4 U8-r, U8 round 2, P13b-r.

234. **Minimal re-printing, completed (FORMATTER.md §13, §6.3, §14.2).** §13's byte identity holds
     for canonical files; API M9 governs the others. Edits change items only (a change to an import,
     the package clause or the file node is refused); the changes to one list are grouped, its
     separators and 211 commas computed once over the final order. A new top-level declaration is
     appended after the last one and its trailing comment, one blank line before it; removing an
     item before a 216 comma line removes through that line. A comment's owner is the item the
     printer's own attachment gives it (replacing an earlier before/after-the-comma rule that
     drifted from the printer); new text goes after trivia, never inside a comment; §6.3's nested
     list is any brace or list literal at any depth. Move is a §13 step of its own, so a moved item
     keeps its comments, with its refusals. The first slot of an empty pairs field is placed by its
     first slot key. Reason: log-2026-09-29 M4 U1 (G1, G2), "G2 refined", U1-r, U1 re-review,
     "Comment ownership in edits, corrected", U4b, U4b round 3, U1b, U1b-r, B11-r.

235. **Minimal writes: M5 over M6, neighbour commas, typed-canonical M9, escaped braces (API.md
     §9).** A scalar `Set` may break its line only when the single-line form exceeds the width, and
     then M5's re-print of the enclosing item wins over M6's "exactly one line". A 211 or 216 comma
     added or removed on a kept neighbour counts as re-printing it. M9 judges the raw bytes, and a
     JSON source against its typed-canonical layout (DECISIONS 165), not the layout printer alone; a
     number token two loads read as different base types or canonical texts is left as written, by
     M9 and `canon fmt --json-sources` alike (FORMATTER §14.1).
     Edits write strings with `\{` and `\}` (GRAMMAR §2.6; `types.QuoteString` did not escape them,
     so a String holding a brace could not be written). JSON writes: items take their field's unit
     and int form, a dependent symbol its branch's wire form, a held `Never` value its original
     token; bits and pairs lists are rewritten whole at the parent, changed members only. Reason:
     log-2026-09-29 M4 U4b round 3, U1b-r, B3, B3-r2, Cleanup-A, Cleanup-A-r, B7-r3, B11, B11-r,
     B11-r2, B11-r3, B11-r4.
     [amended by 259]

236. **Operation values: what is a `ValueError` (API.md §8.2, §8.8, E25).** Invalid UTF-8 is
     `ErrBadValue`. For `FromJSON`, a wire value of the wrong shape or type (and invalid JSON,
     `E7104` included) is a `ValueError`; `E3302`, `E3201`, `E3202`, `E3102` and `E3317` are the
     re-check's, their values kept (`wire.Decoder`'s `Keep` option), except three failures `Keep`
     cannot keep, which stay a `ValueError` at decode: a dependent field whose driver `Keep` left
     nil, a CSV table missing its `$id` column, a Duration out of range; `FromJSON` decodes by the
     destination field's `@json` forms (`wire.Decoder`'s `Field` option). Bound for a JSON source, a
     value with no wire form (a Duration not whole in its unit, a pairs list past its slot bound or
     with an element missing a required field) is V1 at typing; bound for `.canon`, the re-check's
     (`E8102`, `E3302`). A dependent symbol the op's literal gives resolves in its record's branch,
     computed exactly as the decoder computes it; introduced into `Never`, or naming nothing in a
     computable branch, it is V1. Undecodable `Op` or `Edit` JSON is `ErrBadOp`
     (`(*Edit).UnmarshalJSON`, additive under IMPLEMENTATION-PLAN §4's review rule). Reason:
     log-2026-09-29 M4 U4a (G1), U4a-r, U4a round 1, U4b round 2, U5b-r, U5b-r2, B7, B7-r3, B7-r4,
     B10, B10-r, B10-r2, B11, B11-r, "`wire.Decoder.Keep` limits accepted", sync-r.

237. **Edit order, cascades and Undo (API.md E1, E5, E11, E14, E15, E19, E21–E23, W9, W11).** Each
     op resolves and applies in turn against the re-analysed state (a path under a value that failed
     to compute is `ErrNoValue`); overlays, staleness and M9 are checked after the ops, over the
     files they write; `DryRun` applies E19. E14 is judged whole when the `SetCase` runs, by
     re-analysis: any fit error at or inside a kept field drops it, in every state, a variant left
     at its default included. E15 drops only on a fit finding at the exact path (a dangling ref does
     not), covers dependent-keyed maps, and never drops a held value (E22 over E15) until a later op
     changes what it depends on. Under `EditLayer` every write goes to the layer and `SetCase` is
     refused; under a spread a default is written explicitly (W9). E23 gains the inverses for
     layers, defaulted collections, bits and pairs lists and retyped fields; a decoded dependent
     symbol is carried as `FromJSON`. A `load.dir` entry is renamed by its stem. Reason:
     log-2026-09-29 M4 "E1 vs E21 order", U4b, U4b-r, U4b round 3, U5b, B3, B3-r, B3-r2, B7, B7-r,
     B7-r2, B7-r3, B7-r4, B10, B10-r2, B11, B11-r.
     [amended by 257]

238. **What `Refs` lists (API.md R7).** A ref or member value is stated when its provenance is a key
     or name token, else computed (EVALUATION §13 left it open): a computed value is a `value` ref
     that is not editable (E12 refuses the rename), reported at the let's name when found in a let.
     Defaults, constants and spreads give `code` refs only; translations `view`, tests `code`. Value
     refs merge the base and layered evaluations by span. A value that could hold a ref but cannot
     be computed fails `Refs` (never a partial list); an error-typed let holds none. A string
     literal keys a ref only for a String key or a literal-union literal. A key lookup through a
     per-instance collection is a `code` ref only when its receiver resolves statically. For an enum
     member, the `value` and `key` refs are the values holding it and the map keys equal to it.
     Reason: log-2026-09-29 M4 U4a (G3), U4a-r, U4a round 2, U4a round 3, Cleanup-A-r.

239. **Canonical paths and the paths of findings (API.md P8, P9, F1, F12).** P9 quotes a key by the
     key type declared at the path's location (computed per instance when dependent), never a stored
     type, so a value has one path; verify, rules, eval and live share one rule (`value.PathKey`).
     An integer-keyed table entry is `[n]`; a keyed-list element whose key is not known (not yet
     computed, or failed) is named by the list's own path, never by a position (B4-r supersedes
     P12-r's positional path). A finding carries the path of the value being
     built: in a top-level `let` initializer the let's name, in a default the field's, in an
     amendment the amended path, in a check run on an instance the instance's; inside a poisoned
     root it keeps its sub-path. A related location without a file renders `  expected by
     (<note>)`, and `E4401` shows its path (EVALUATION §12.2's example). Reason: log-2026-09-29 M4
     "P9 quoting rule", "S5 and the import graph", U5a-r, P12-r, U7a-r, B4, B4-r, Cleanup-A.

240. **Revisions, staleness and overlays (API.md O6, S3, S5, S10, §3.4).** The revision listing
     names every scanned source and keeps earlier calls' loads; a file with several display paths
     is listed by the smallest one this run's reads used, a load file with none by its
     project-relative path. A package's read set holds its directory listing, restricted to the
     scan's source predicate (so swap files never count); a file first read after `Base` is compared
     with the first content read; and any change to a scanned source or `project.canon` makes an
     edit or evaluation stale, since any source can reshape the import graph. `Revision()` is
     monotonic (snapshots carry a publish number), returns the newest snapshot read after `Close`,
     and may differ from `EditResult.Revision` as loads join the read set (harmless: those revisions
     only grow). An overlay path outside the project is `ErrBadPath`. Reason: log-2026-09-29 M4 U3
     gaps, U3-r, U3 re-review, "S5 refinement corrected", "S5 and the import graph", U8-r, B6, B6-r.

241. **One path rule for the API on Windows (API.md §2.2, §3.4; WIRE.md §6.5).** `\` is a separator
     in every path given to the API (`Open`, `Options.Roots`, overlays); a rooted path without a
     volume takes the project's volume; cleaning keeps the volume and never climbs above it; the
     drive letter is upper-cased (the OS ignores its case; WIRE §2.1's case rule is about names);
     UNC project directories are supported (device paths `//?/`, `//./` and a bare `//server` are
     not volumes, only rooted names); overlays are keyed by the display form. The project
     root's own ancestors never count as links (macOS's `/var` → `/private/var`). Reason:
     log-2026-09-29 M4 CI 36669002215, B12, B12-r, B12-r2 (one implementation, `project.Paths`;
     UNC completed by B13; B13-r).

242. **`Watch`: what is watched and what makes an event (API.md §12).** Starting checks every
     package once to learn the read sets. The watcher follows OS notifications (the OS FS, or an FS
     whose `OSBacked()` is true), falls back to polling with one Warn line, and keeps a stat safety
     net, so any read-set change is seen within the resync interval. Only read-set files and source
     names make events or appear in `Files`; a listed directory counts only for a source or a
     watching glob's match. An event is delivered when not external, when packages were re-checked
     or removed, when the revision changed, or on an error; removed packages are listed without
     findings; a broken `project.canon` gives a `*ProjectError`. The edit event is published inside
     the write, so it may precede `Edit`'s return (W15 said "after"), folds external changes made
     during the write, and edit and overlay events are always delivered; refused and `DryRun` edits
     publish none. A panic in `fn` becomes an `*InternalError` in the next event's `Err`; a panic in
     the watcher reaches every `Watch` as an `external` event with an `*InternalError`, and the
     watcher restarts at most once per resync interval. Reason: log-2026-09-29 M4 U5, U5-r, U5
     rounds 2 to 5, "U5 hub restart hardening", U5b.

243. **`Evaluate`'s texts, budget and summary (API.md §11, §14; VIEWMODEL.md S8, L21; I18N.md B1).**
     An undeclared title, subtitle or preview is not a failure (`OK` true): the title is V7's, the
     subtitle and preview are empty (this corrects U9's `{"" OK:true}` wording, log M4 sync-r); a
     plain-list element is titled `#<n>`; disambiguation is list-relative. `Fallback` is true for
     every text of a package without a translation file for `Lang`, or in a language outside the
     project, and a nested fallback sets the outer flag; detecting it spends no step. Each template,
     condition and method is its own run capped at the budget, never sharing one, so no result
     depends on evaluation order (VIEWMODEL X7 still governs the view model). `Types` omits a field
     whose driver is `none` or unresolvable; of two `when`, the first wins. A ref's target title
     renders with the magic names of the target's own position; a method's value becomes text as X4
     says; a broken method is never run (its line fails, its view is not broken). Without a draft,
     `Summary` and S5 cover the path's package and its importers. `Format` treats any
     `project.canon` as a project file; `FormatJSONSource` names its input `<json>`. V4a is written
     as a plain rule id. Reason: log-2026-09-29 M4 U9, U9 round 2, U9b, U9b-r, U5a, U5a-r, U7a-r,
     sync-r.

244. **One step counter per invocation, final form (EVALUATION.md §1, §2.1, §10.1, §12.2; TYPES.md
     §15; SPEC §11.6; amends 104).** Phase 2's constant folding and stages A–E of one `check`,
     `build` or `test` invocation, or of one API re-check, spend one counter (`UseFolder`);
     `canon test`'s tests start where phase 2 left it; a re-check re-spends the folds it reuses, so
     `E4401` lands where a cold run puts it. Not on it: the conformer's test runs (one budget per
     package, §1), view-model rendering and phase 8's verification (no budget), and API R6's cause
     re-run (a fresh counter, phase 2's folds replayed, findings discarded). `E4401` is reported
     once, and a run of n steps needs a budget of n + 1. A constant folded in phase 2 and forced in
     stage A is evaluated and charged twice: TYPES §15's "when first needed" is per evaluator, and
     sharing the value hid stage B's verification of what it read and shared mutable records. A
     fold that fails on the spent budget is still `E3015` (DECISIONS 150 outranks the withdrawn "no
     E3015 after exhaustion"). The vectors equal `canon test`'s calls unless its counter runs out
     first. Reason: log-2026-09-29 M4 P12-r, B1, B2, B2-r, B2-r2.
     [amended by 328]

245. **Order across files is by path, never by file id (TYPES.md §9.3; DOCTRINE §5; amends 105).**
     Of two duplicate keys in different files (`E3101`, `E3102`), the first is the earlier in (file
     path, position) order, EVALUATION §2.1's. No sort, tie-break or "first" across files uses a
     `FileID`: the persistent file set gives an edited file a new id, so a warm run would differ
     from a cold one. Amends 105: the raw span's file is compared by path, not by id. Reason:
     log-2026-09-29 M4 U12-r, U10-r, sync-r.

246. **The build manifest's `root` lines, and exact `glob` and `list` lines (WIRE.md §10).** One
     `root <name> <dir>` line per declared root, sorted, after `package` (API O7 names the roots as
     part of the manifest; WIRE §10 had no line), the directory relative to the project, or
     `sha256:<hex>` where none exists, never an absolute path. `glob` hashes the matches the run
     used; `list` hashes files and subfolders, kinds after following links, a folder with a trailing
     `/`; a listed folder's display follows its first reference by (package, file, offset). Reason:
     log-2026-09-29 M4 B5, B5-r.
     [amended by 332]

247. **`canon fmt` (CLI.md §3.6; IMPLEMENTATION-PLAN §8.1).** `--json-sources` evaluates the consts
     and lets whose declaration holds a `load`, to learn the types of what they read, reporting
     nothing about them and writing nothing else ("`fmt` evaluates nothing" is about formatting
     `.canon`). A number some Canon field reads is re-printed canonically; any other (read as two
     base types or to two canonical texts, read only by an unforced reader, an unknown key's, a
     `none` marker, a non-whole duration) is kept as written. `--format json` follows §8.1 in every
     mode; a `project.canon` with a syntax error writes nothing and exits 1; a symbolic link is
     never replaced; `-q` keeps the list and the diffs. Reason: log-2026-09-29 M4 "`--json-sources`
     vs evaluates nothing", U2 small calls, U2-r, U2b, U2b-r, B11-r3, B11-r4.
     [amended by 259]

248. **`--watch` cycles (IMPLEMENTATION-PLAN §8.1; CLI.md §3.3).** A failed re-check is a cycle that
     shows only its own findings as added; the state after it is the last good findings plus the
     failure's, so the repair removes exactly those. A rebuild caused only by the build's own writes
     runs at most once in a row; if outputs change again the watch reports that they did not settle
     (JSON: a `cycle` line with `"settled":false`, then the last summary) and waits for an outside
     change. `cycle.revision` is the shown result's. Reason: log-2026-09-29 M4 U6-r, U6-r2.

249. **A variant case may not declare an input field (`E1903`, EVALUATION.md §11.1).** §11.1's
     intent, one environment variable for one field of one value, forbids it; the placement rule
     named only records. ERRORS.md owes `E1903` a case-specific variant. Reason: log-2026-09-29 M4
     U6-r (open language question), Cleanup-A.

250. **M4's contract additions and the Consumes column (IMPLEMENTATION-PLAN §3, §4.4, §4.7, §4.8,
     §5.2).** Additive, under §4's review rule: `diag.(*Builder).Detached` (a memoized finding keeps
     no program data alive); `eval.(*Evaluator).UseFolder`, `eval.Folds`, `eval.FoldsOf` and
     `Folds.Replay` (one counter per invocation, cold-equal cause re-runs; `New`, `NewFolder` and
     the frozen `Folder` unchanged); `eval.LoadMemo`, an optional capability at the §4.8 host seam.
     §3's Consumes column binds, not only the rank rule: a package imports only what its row lists
     or what is reachable through it (`TestConsumesColumn`, shrink-only allowlist); `testkit` is
     exempt, and `cli`'s prose cell means every package above it; `views` and `gen/view` consume
     `api/vm` (an omission). §5.2's M4 row gives TYP `check.Session`. Reason: log-2026-09-29 M4
     "Architecture accepted", U11 fixes, U8, P3-r, B2-r, P13c-r, Cleanup-B, Cleanup-B-r.

251. **How API rules are cited and M4's gates are judged (IMPLEMENTATION-PLAN §7.4, §7.6, M4).** A
     citation is `API.md <id>` (lists yes, ranges no), counted only in a `Test`, `Example` or `Fuzz`
     function's doc comment or body or a harness-read txtar's comment, and it must prove its rule.
     An edit golden records an error iff its name starts with `refuse_`; `EditResult` has a
     test-only JSON projection. Gates never pass silently: cold check and RSS per project, projects
     with errors unmeasured, the 200 `Set`s drawn over every editable scalar kind with fresh values
     and rejections bounded at 10% on the benchmark, the stress test's duration a minimum with a
     work floor, the benchmark fuzz required to apply ops; warm check is reported, not gated, while
     the on-disk cache stays inert in M4. Incremental equals cold in everything observable. Reason:
     log-2026-09-29 M4 "EditResult has no JSON form", "`Options.Cache` and `Options.Workers`",
     U11-r, U7a, U7a-r, B3, U7b, U7b-r, U7b-r2, U7b-r3.
     [amended by 261]

252. **What an edit affects: read sets by real path (API.md E17, E18, S5, V13).** A package owns
     every file of its read set (S3, S5). The read set names each file by its real path, resolved
     through the snapshot's links as WIRE.md §6.5 does, so a package reading a written file through
     a link, or through a second root aliasing its directory, is affected. E17's affected packages
     are those whose read set, taken from the base's every-package analysis, holds a file the edit
     writes or removes, or a directory listing the edit changes, plus every package importing one of
     them; a directory the edit creates or removes changes the listing of each ancestor up to the
     first that existed. E18 re-checks them and S5 covers their read sets. Without a draft, an
     `Evaluate`'s values are those of the snapshot's every-package analysis, the one `Value` reads
     and a `canon check` of that snapshot gives; with one, those of that analysis with the draft
     applied. Running only the touched packages is an optimisation, allowed only where it provably
     gives the same values, budget exhaustion included. Reason: log-2026-09-29 M4 P14-r, P14-r2,
     P14-r3: E17's "own a file" was undefined, so a package loading another's file
     (`load("../b/b.json")`) or reading it through a link was not re-checked, and the Edit reported
     nothing that `Check()` then reported.
     [amended by 330]

253. **Overlays are compared by real path; what an event names (API.md S12, §3.4, W13; completes
     241).** S12 compares real paths: an `Edit` refuses (`ErrOverlay`) to write a file whose real
     path an overlay covers under any display name, so no planned content ever meets an overlay; a
     dangling link resolves through its link text. `SetOverlay` and `ClearOverlay` still key an
     overlay by its display form (241). `Watch` events compare snapshots, so an event's `Files` may
     name one written file under each display path that reaches it. An overlay is seen by reads of
     its own display path; a read of the same real file under another name sees the file system, and
     S12 still refuses writes through any name. This ratifies the code (`snapFS` looks an overlay up
     by its display path's absolute form); no test pins the read side, `TestEditRefusesOverlaidLink`
     pins the write refusal. Reason: log-2026-09-29 M4 P14-r4: planned content put under an alias
     replaced a user's overlay on that alias, and the Edit reported a phantom finding; the post-M4
     sync review (overlays through another name).

254. **What an unwatched edit reads again (API.md S10, W15).** Without an active `Watch`, the
     snapshot an `Edit` publishes reads again every name its commit changed or pinned: each file
     written, renamed or removed; each directory it creates (N3) or removes (N6); every ancestor
     listing of those, up to the file-system root; the journal's directory and its ancestors (N10).
     It equals a fresh read of the disk the edit left, except external changes made during the
     write, which the next call's refresh (S1) sees; no other file is read again, since W15's fold
     of external changes serves only an event. A watcher being restarted counts as active. Reason:
     log-2026-09-29 M4 P18 (W15), PA3-r: an edit removing a directory (N6) left its parent listing
     stale, so the published snapshot had a wrong revision (S3, S10) and history record (S4), and
     `Edit.Evaluate` failed after a successful write.

255. **JSON commas and M6's one-line clause (API.md M4, M6; FORMATTER.md §14.2; extends 235).** A
     comma JSON's grammar forces on a kept neighbour, dropped when the last member or element goes
     and added when one is appended after it, counts as re-printing that neighbour, as 235 counts
     the commas of 211 and 216; such a `Set` (E6 removing an object's last member) is not a one-line
     case. M6's one-line clause covers a `Set` of a scalar or `none` whose replaced item is written
     on one line; a `Set` replacing an item that spans several lines is held to M6's region rules
     only. Reason: log-2026-09-29 M4 P20-r, P20-r2 (the edit fuzz had exempted every `Set` of
     `none`, citing no ruling).

256. **A defaulted field, a renamed entry's file, and the inverse of a Remove (API.md E6, E11,
     E23).** A `Set` to the default removes the field (E6), which then tracks its default: a later
     op of the same edit that changes what the default depends on changes the field's value too
     (E1), so `Set(minLevel, 0)` followed by a change of its driver ends at the new default. E11
     renames an entry's file when the value's `let` has `@files`, for a table and a keyed list
     alike, and the file's path is the template for the old entry; a file placed by N4's default
     path, with no `@files`, keeps its name. Where file paths fix the order (reason `order`: entry
     files, `load.dir`), the inverse of `Remove` is an `Add` or `AddEntry` alone, with no `Move`
     (`Insert` and `Move` are refused there): the entry comes back where its file places it (N1,
     E22). Reason: log-2026-09-29 M4 "Examples review (M4)" and the `edits` and `entries` goldens.

257. **An Undo restores the before state (API.md E1, E22, E23; amends 237).** E22 wins over E23's
     order. The Undo's ops are the inverses as now: in reverse order of the ops, then every
     cascade's inverse (E23). The Undo is verified by a dry apply against the after state, for every
     edit with an edit layer (273) and, off layers, for a request of more than one op that touches a
     dependent field or its driver or fires a cascade; a single op never pays for it (NFR-01); where the dry apply does not give the before state
     back, the smallest enclosing item is restored whole instead, and when no verified Undo is found
     within the repair rounds, the edit fails with `ErrInternal`. Forward, each op is typed against
     the branch its driver has after the ops before it (E1). Status: M4.1 implements it (273
     completes it). An op after a JSON record an earlier op left undecodable stays refused
     (`ErrNoValue`, E1). Reason: log-2026-09-29 M4 U-E22, U-E22-r (the driver-first reordering U-E22
     tried is withdrawn), "M4.1 inputs", "Sync 2 review: the Undo verification gate".
     [amended by 273]

258. **M9 judges a file in its role, on its raw bytes (API.md M9; FORMATTER.md §13).** M9's fixed
     point is the one `canon fmt` gives for the file's role (GRAMMAR §5.2): a file other than
     `project.canon` whose text opens with a `project` declaration holds `E1011` and is not one.
     "Judged on the raw bytes" stays as written: a CR or an indentation tab is not canonical, the
     same refusals Rewrite makes (FORMATTER §13), so a positive verdict comes only from a tree that
     holds exactly those bytes. This closes PB4-r's question: Rewrite's refusals are part of M9's
     fixed point. The edit layer's `format` re-parse takes the tree's file kind instead of the
     file's role, so it judges such a file fixed: a defect predating M4, fixed by unit PS3. Reason:
     log-2026-09-29 M4 PB4-r.

259. **Typed numbers are judged per real file (FORMATTER.md §14.1; API.md M9; amends 235, 247).**
     The loads that decide whether a JSON number is re-printed or kept as written are grouped by
     the file's real path (resolved as WIRE.md §6.5 resolves links), by M9 and `canon fmt
     --json-sources` alike, so aliased roots or links reaching one file give one verdict. Reason:
     log-2026-09-29 M4 B11-r5, CI 36684990159 (`TestM9Symlink`).

260. **A dropped comma's comment, and the `, ///` carry (FORMATTER.md §8, §13; amends 168, 216).**
     In a broken brace list, `b, /* c */ A` holds a dropped comma whose trailing comment follows the
     token before (`b /* c */`, then `A` on its own line): 168's "a one-line block comment followed
     on its line by code stays inline before it" yields to the comma's rule. 216's `, /// x` case,
     in a list and inside import braces, is a comma that starts its line; after code on its line,
     a comma's `/// x` follows 168 (it trails the token before and documents nothing). Reason:
     log-2026-09-29 M4 B14-r: the formatter and its oracle take "the token before".

261. **The reference machine, the edit fuzz gate, NFR-02's memo and recorded performance
     (IMPLEMENTATION-PLAN §7.6, §7.7, M4; amends 251).** The NFR-01 reference machine is Louis's
     local machine (Linux x86-64, AMD Ryzen AI 9 HX 370, 24 cores): the performance gate is an
     opt-in make target there, never part of `make check`, and its numbers are recorded in `meta/`;
     a 4-core CI runner may run the benchmark as a report that never gates. The edit benchmark calls
     `Value` before each timed `Set`, as the studio refreshes its view model after a committed edit
     (API.md V14); that refresh is outside NFR-01's gated measures. A recorded performance number
     states its machine and the load average at the run's start (printed by the bench) and at its
     end (recorded by hand), so runs compare only at equal load; M4's NFR-01 result is the
     quiet-machine run (Louis, 2026-10-01). A fuzz run that never fuzzes is not a pass: the edit
     fuzz (`make fuzz-edit`) fails when its baseline coverage never completes, when execs past the
     baseline fall under 2,000 per minute, or when applied edits fall under 200 per minute per
     project (about a fifth of the reference machine's rate). On the benchmark each input is one op
     and copies at most 1,000 values; multi-op sequences and whole-collection copies are fuzzed on
     the examples only; the other fuzz targets have no such judge yet. NFR-02's record-check memo is
     met by a stronger rule: a check result is replayed while every value its run read keeps its
     fingerprint, so checks that read package values are memoized too; NFR-02's "identities" include
     `check.Info` object identity. Reason: Louis, 2026-09-29
     (meta/handoff/2026-09-29-m4-start-prompt.md, "Calls already made"); log-2026-09-29 M4 "Preview
     gates", P18, P20, P15-r, P16, "NFR-01 passes", "NFR-01 on the final code".
     [amended by 382, 441]

262. **The feature examples by their directory names; `edits` and `entries` (IMPLEMENTATION-PLAN
     §7.9).** §7.9 names each example by its directory: `retirement` and `matching`, not `retired`
     and `match`. `edits` and `entries` are present. `entries` stays free of errors
     (`examples/_fixtures/README.md`: a fixture produces no error; the check, ir and api tests read
     an error-free examples tree), so duplicate keys are covered by `internal/check`'s `E3101` cases
     (a table) and `E3102` cases (a keyed list) and, on the edit side, by `ErrKeyExists` refusals on
     the example. Reason: log-2026-09-29 M4 "§7.9 feature examples"; the examples tree.

263. **Two ERRORS.md variants are owed to a code unit (ERRORS.md E3015, E1903; follows 244, 249).**
     `E3015` gains a variant for a fold the step budget stopped (244 keeps such a fold `E3015`), and
     `E1903` a variant naming a variant case that declares an input field (249). Both are written
     into ERRORS.md together, with the existing message of each code named as a variant: `E3015`
     `notConstant` and `budget`, `E1903` `record` and `variantCase`. `budget` is reported only for
     phase 2's folds (check's, 150): stage E still runs after `E4401`, but a fold there that fails
     on the spent counter adds no finding, since `E4401` has already failed the build. It replaces
     `notConstant` exactly where 150 reports `E3015` for a fold that failed without a finding in its
     owner's bag, when the invocation's step counter is spent (EVALUATION §12.2: "a phase-2 constant
     fold that fails because the budget is spent is still `E3015`"), by that fold or an earlier one;
     the fold that spent the last step reports `E4401` in the package of the expression it was
     evaluating, so it gets `E3015` `budget` only when that package is not its owner's.
     `variantCase` is the case-level report §11.1 already gives ("A variant case may not declare an
     input field itself either (`E1903`)"), at the case's name, naming it `Variant.case`. Code owed:
     the unit that regenerates `internal/diag`, moves every call site of the two codes to the named
     constructors and adds their txtar cases; the registry is generated from ERRORS.md (`make
     diag-check`). Reason: log-2026-09-29 M4 "Spec sync (M4 sync)", B2-r2, "DV1 review FAIL,
     correction".

264. **Constants a check-time fold read are verified (EVALUATION.md §2.1, §5).** Stage A also forces
     every constant a phase-2 fold read, after §2.1's set, in fold order, charged again on the one
     counter (244), so stage B verifies it and no selection hides its findings: a bound
     `Int(0..=b.N)` whose `b.N` reads an orphan ref reports that ref's `E3505` under `canon check a`
     as under `canon check`. Implemented by unit PS1 (271). Reason: the post-M4 sync's open list
     (log-2026-09-29 M4 B2-r2, "Spec sync (M4 sync)"): stage B verified only what stage A forced, so
     the folder's values went unverified.

265. **When a dependent application is charged (TYPES.md §11.6; EVALUATION.md §12.1).** An
     application is charged when verification evaluates it: once per record for a type written at a
     field, whatever its container holds, and once per element for one a computed type nests, so a
     nested empty container charges nothing. An application inside a container type written at a
     field (`xs: [Q(k)]`) counts as written at the field, so it is charged once per record:
     measured, `[Q(k)]` costs 3 steps more than `[Int]` with the list empty and with two elements.
     Ratifies the code (`TestComputedTypesChargeNothing` pins the nested case; no test pins the
     field case yet). Reason: log-2026-09-29 M4 Cleanup-A-r,
     "Spec sync (M4 sync)"; the post-M4 sync review.

266. **When stage C judges an invalid subtree (EVALUATION.md §7.3).** Stage C asks §7.3's question
     of each value the first time its traversal reaches it and keeps that answer; a mark a later
     check run sets reaches only values not yet asked about. Ratifies the code
     (`TestInvalidAskedFirst`; the `E5001_9` and `E5002_9` goldens). Reason: log-2026-09-29 M4 U13
     round 2, "Spec sync (M4 sync)".

267. **Which literals a dependent type takes (TYPES.md §11.4; API.md V1).** Any scalar literal a
     branch takes is accepted, by the checker and the edit typer alike; only string and integer
     literals are kept as written, since only they convert at verification (§11.6); a float, bool or
     duration literal keeps its type and is judged there. The edit typer follows it with M4.1 (it
     refused a float, bool or duration literal, and a typed scalar, that a branch takes). Reason:
     log-2026-09-29 M4 B7-r, B10, B10-r2, "M4.1 inputs", "Spec sync (M4 sync)".

268. **A `load` given to a field decodes in that field's scope (WIRE.md §4.1, §6.1).** A `load`
     whose expected type comes from a field decodes with that field's `unit:`, `int`, `bits` and
     `none:` forms, as inside a record and as `FromJSON` does (236): `5` loaded into `d: Duration
     @json(unit: s)` is `5s`. Implemented by unit PS2, the load host giving `wire.Decoder` its
     `Field` (272). Reason: log-2026-09-29 M4 B10-r2, "Spec sync (M4 sync)": the load decoded such a
     field's value without its rules, so a load and an edit read the same bytes differently.

269. **Copies: the package name, an unowned entry, JSON forms, adopt (CODEGEN.md §2.1, §2.8; WIRE.md
     §8.1; CLI.md §3.10; follows 229).** When `out` is a list and `package` is omitted, every
     entry's last element must be the same, and that is the default `package`; otherwise `E8009`
     (`outPackage`). An output under no declared root is owned by the project itself: two such
     entries share it (`E8009` `outRoot`), copy resolution treats the project as that root, and
     `{root}` in `E8009` `outRoot` and `E8004` `noCopy` is then written `project <name>` (`project
     acme { … }` gives `project acme`). Of two declared roots with the same directory, the one
     declared first in `roots` owns the output. All entries of an `emit json` list take one form,
     all files or all directories; otherwise `E8009` (`outForm`). A list given to `emit view` stays
     `E8009` `kind` (a constant string). `canon convert --adopt` makes the emit write to the
     converted (legacy) file's path so deployments keep reading it: with a list `out`, that path is
     added as a further entry unless an entry already equals it as a resolved path (WIRE.md §2.2);
     adding it is a usage error, as when the emit writes several values, when it would share an
     owning root with another entry (`E8009` `outRoot`) or when the list's entries are directories
     (`E8009` `outForm`). 229's "copies differ only in the import paths or includes of imported
     packages" is made precise: in Go, a copy also differs in the import path of its own `rt`
     package (CODEGEN §2.1). Reason: log-2026-09-29 "Multi-destination emits, spec rulings" and
     "review rulings".
     [amended by 612]

270. **Multi-destination emits as built (CODEGEN.md §2.1, §2.3, §2.8; WIRE.md §8.1; CLI.md §3.10;
     IMPLEMENTATION-PLAN §4.5; follows 229, 269).** Owning-root ancestry is lexical on
     project-relative paths, as `GoImport` and `E8007` already are, so a root reached through `..`
     never owns an output inside the project. `E8150` on a list of files is reported once per list;
     `outRoot` at the later entry, against the first one that root owns; `outPackage` compares
     resolved last elements; `E8153` is judged per json copy; `E8008` compares different emits only,
     copies of one emit sharing a directory being `E8009` `outRoot` alone. A non-string element of
     an `out` list is `E8009` `kind` with `OutPaths`, at the element. `convert --adopt` checks
     "already an entry", then `outForm`, then `outRoot`. Name-plan messages show the first copy's
     import path; `ts` copies are checked only, until M6's generator. IMPLEMENTATION-PLAN §4.5:
     `Package.Emits` and `PackageRef.Emits` may hold several emits of one target, and a generator is
     called with `ir.CopyOf(proj, p, e)`, the package narrowed to the copy being generated: a caller
     precondition, not a type change, accepted under §4's review rule as 250's additions were (the
     review was the consumer review). Reason: log-2026-09-29 "ME1 rulings on its choices", "ME1
     review".
     [amended by 611, 612]

271. **`Folds.Reads` and what a fold read (IMPLEMENTATION-PLAN §4.8; EVALUATION.md §2.1; follows
     250, 264).** `func (fs Folds) Reads() []Root`, every constant a folder's folds read, once each,
     in fold order, is added at the §4.8 seam: additive, approved as §4's consumer review, like
     250's additions. In §2.1's item 3, "read" includes constants reached through other constants,
     which is observably the same under TYPES §15. Reason: log-2026-09-29 "PS1 review".

272. **How far a field's scope reaches a `load` (WIRE.md §6.1; TYPES.md §5.1; EVALUATION.md §9.3;
     follows 268).** "Comes from a field" is transitive along the positions that pass the expected
     type on (TYPES §5.1): parentheses, `if` branches, `match` arms and both sides of `??` carry the
     field's whole forms; list elements, comprehension elements and map values carry `unit:` and
     `int` only, as the decoder's element scope does. A record or table literal starts a scope of
     its own; a call argument, a lambda and a map key pass none. A `load` as an `amend` or layer
     path value decodes in the scope of the field the path names, as an edit's `FromJSON` at that
     path does; a path through `none` (`E1905`) gives no scope, and its value is still evaluated
     (EVALUATION §9.3). TYPES §5.1 lets a unary `-e` pass its expected type, while WIRE §6.1 wants a
     `load` typed directly from its context: the checker's reading stands, so `-load(…)` is `E7002`
     and needs no scope rule. Reason: log-2026-09-29 "PS2 rulings on a field scope's reach", "PS2
     review", "PS2 round 2".

273. **Undo under edit layers, file placement and values held in error (API.md E22, V1, W11; amends
     257).** For every edit with an `EditLayer`, active or not, the Undo restores that layer's own
     lines and is verified: each amendment line as it was, or a `Reset` where there was none, never
     merged values; verification compares the layer's lines, whose order counts only for lines on
     overlapping paths, and the session's layers. Under an edit layer, the inverse of `Remove` is an
     `AddEntry` that puts the line back at its place in the `amend` block, with no `Move` (W5
     `layer`), and an `AddEntry` into a table the layer already amends adds one line and keeps the
     others (W11a); under an `EditLayer` that is not active, an `AddEntry` is refused as
     NotEditable(`layer`), since no path reaches the entry to undo it. Under an `EditLayer` that is
     not active in the session, a layer `Set` is typed against the declared type, since the session
     cannot see the layer's own drivers. An entry's file path is part of the before state: a
     `Rename` inverse runs after the region restores of the item it renames, and verification
     compares the before path of entries that still exist or are renamed back (an entry the Undo
     recreates is accepted at any path its `@files` template gives for that key, whatever its
     templated fields, N1–N4; an entry a request removes and re-adds counts as recreated). A
     request's file `Changes` are each path's net effect, base against final (N8 with E11 and N3): a
     path that existed and exists with other bytes is Modified, one that existed only Deleted, one
     that exists only Created; Renamed is only an optional pairing of a Deleted and a Created path
     whose bytes came from it, when neither path is otherwise involved; so a swap, or a rename into
     a path freed in the same request, is valid and commits, and the overlay and the commit derive
     from the same per-path final state. A value the before state held in error (a dependent
     mismatch that is not held, `E3802`) cannot be written by any op, so the Undo leaves it as the
     cascade drops it and verification excludes it. When an edit's own result leaves a compared root
     uncomputable (only with `AllowErrors`), its plain Undo is returned unverified. A request whose
     Undo would have to write back a computed layer line, one whose text cannot be a `Source` (a
     spread included), is refused before anything is written, `*NotEditableError` reason `computed`,
     as W5 gives for a `Reset` of that line. Refinements stay the re-check's job (V2). Reason:
     log-2026-09-29 "M4.1 built", "M4.1 review FAIL (2 CRITICAL), rulings", "M4.1 round 2", "M4.1, a
     computed amendment line", "M4.1 round 3 review", "Sync 2 review: the Undo verification gate",
     "M4.1 round 4", "M4.1 round 6". [amended by 508]
     (Amended 2026-11-15: "whatever its templated fields" includes what the methods its template
     names return, 570.)

## 2026-10-02 — Louis: M5 serves people reading and agents writing

274. **The language server is a viewer; agents edit through the CLI (CLI.md §3.13, §3.15, §3.16,
     §4, §6.5; IMPLEMENTATION-PLAN §6 M5, §8.4; amends the §4 feature table).** Nobody on the team
     types Canon by hand: values are edited in the studio or by agents, and agents fix findings
     themselves. So `canon lsp` keeps what helps a person read and navigate: highlighting,
     diagnostics (JSON, CSV and header files included, open or not), hover, go to definition and
     find references, and formatting. Completion, code actions and rename in the editor are
     dropped from v0.1. What an agent needs instead is the CLI: `canon check --format json`,
     `canon explain` and `canon refs` exist; `canon edit` is added, which applies one edit request
     in the JSON form of API.md §8.8 through `Project.Edit` (checked, atomic, minimal writes,
     with its Undo printed as a request that can be fed back); and `canon rename` is added, the
     rename of a Canon name that §8.4 gave the language server (views, translation keys and
     amendment paths follow, a field on the wire gains `@json("<old name>")`, a stable id is
     refused). The rename's exact target syntax and its API form are ruled in their own sync
     before its unit is built. CLI.md §6.5 gives the agent recipe. A browser view of values is
     the studio's job (DECISIONS 191), not M5's. Reason: Louis, 2026-10-02.

275. **The rename of a Canon name (CLI.md §3.16; API.md §8.9, E21, E23, E24, §7.2, §15;
     IMPLEMENTATION-PLAN §4.7, §6 M5, §8.4; I18N.md F4; follows 274).** `canon rename <name>
     <new-name>` applies one `RenameName` op through `Project.Edit`: an additive op, alone in its
     request, whose Undo is the reverse `RenameName`, so the studio and agents share it and
     `canon edit` replays its undo. The name is §2.6's path of names only (`pkg:Type.field`,
     `pkg:fn.x`) or a `<file>:<line>:<col>` position. Renamable: fields, methods, types, functions,
     `let`s, `const`s, parameters and block locals ("local" in 274). Entry keys, enum members and
     variant cases are data: `ErrStableKey` when stable, `ErrBadOp` otherwise (keys use `Rename`).
     A stable table's `let`, a `@codes` enum or a `@stable` field is `ErrStableKey`: the lock stays
     append-only for tools (LOCK.md §4.6). Every occurrence the checker records follows, in every
     package and layer file, `emit values:` names and `@files` variables included (§4.7 records
     them), translation keys respelled per I18N K4. A field on the wire with no positional wire
     name gains its old *wire* name (`@json(case:)` applied, so 274's "old name" is corrected); a
     positional wire name equal to the new default is dropped, so the reverse rename restores the
     text. Refused: a base with broken declarations (reason `broken`), collisions (the re-check's
     findings), and a silent capture of another name (`ErrNameClash`). Generated identifiers and
     emitted `$fns` keys follow at the next `canon build`; the edit reports no list of them
     (dropped from the draft: `build --check` and the consumers' compilers show them). The
     command, like `canon edit`, prints JSON lines. The name index is `check.Program.Occurrences`,
     which later serves LSP references of names. Reason: sync A2, 2026-10-02.
     [amended by 549]

276. **Releases, install and `canon guide` (CLI.md §3.14, §3.17, §7; IMPLEMENTATION-PLAN §11).**
     A tag `v<semver>` pushed to the repository builds `canon` for linux/amd64 and linux/arm64 with
     the tag without its `v` as its compiler version (`internal/build.CompilerVersion`, set at link
     time; `0.1.0` otherwise; the commit comes from Go's VCS stamp, API.md T3, from a clean tree),
     and publishes `canon_<version>_linux_<arch>.tar.gz` and
     `checksums.txt` as a GitHub release. `tools/install.sh` installs the latest release, or the
     version given (argument or `$CANON_VERSION`), into `$CANON_INSTALL_DIR` (default
     `~/.local/bin`) after checking its sha256 (`$CANON_RELEASE_BASE` points it at a mirror or a test
     release); a tag with a `-` suffix is published as a prerelease, never "latest";
     running it again is the update. The compiler itself never touches the network (CLI.md §1), so
     there is no self-update command. `canon guide [topic]` prints the agent guide embedded in the
     binary, matched to its version: a short index, then one topic per subject, written for
     agents (token-efficient, no prose a `--help` or an error message already gives). Reason:
     Louis, 2026-10-02.
     [amended by 354]

277. **After M5: TypeScript first, the module path stays, the gaps M5 surfaced (API.md E23, E28;
     CLI.md §2.4; GRAMMAR.md §8 `@files`; IMPLEMENTATION-PLAN §11).** M6's TypeScript target is built
     before its legacy C++ modes. Its conformance gate uses the TypeScript compiler from npm
     (`typescript`, 5.0 and the current release) as a test toolchain, like `g++` for C++, never as a
     dependency of the compiler (Louis, 2026-10-02). The Go module path stays
     `github.com/fantasim/canonlang` although the repository is `Fantasim/canon`: releases ship
     binaries, and `go install` by module path is not supported (Louis). The gaps M5 surfaced are
     closed: `canon lock check`, `--color` and `--lang` (CLI.md §2.3, §3.12, earlier milestones'
     scope) are built; the Undo of an `AddEntry` into a stable table is a `Retire` of the new key,
     since its locked id is never removed (E23 amended); E28's detail no longer sends enum members
     and variant cases to `Rename`; `explain`'s JSON form has no summary line (CLI.md §2.4 aligned
     with IMPLEMENTATION-PLAN §8.1); a `@files` template name outside the template's scope is the
     checker's unknown-name finding. Reason: Louis, 2026-10-02; log-2026-10-02.

278. **TypeScript decoding and refusals (CODEGEN.md §3.5, §8.1, §8.2; ERRORS.md E8005, E8019).**
     `JSON.parse` cannot keep what WIRE.md writes (integers past 2^53, the order of integer-like map
     keys, the token form of numbers), so a `data`-mode TypeScript file exports `parse<V>(text)`,
     which reads the JSON text with the file's own small tokenizer and is exact, beside
     `decode<V>(json)`, which takes a parsed value with the limits CODEGEN §8.1 lists. The decoders'
     private `dec…` helpers are allowed beside §8.2's runtime block. Stage E gets a TypeScript name
     plan, so a collision is `E8005` from `canon check` as for Go and C++, never a build crash, and
     every construct the TypeScript generator cannot produce (a dependent map's decoder, another
     package's dependent type, a record of another package not emitted in `types` mode) is `E8019`
     at stage E. Every helper name of §8.2 and the decoders is reserved in every TypeScript file,
     used or not, so adding a function never breaks a valid name; `types` mode gets `parse<T>` too.
     A TypeScript record that is both a table row and a plain value has optional `id`/`retired`
     (CODEGEN §5.4). A `data`-mode reader's default for an absent field holding a record or case
     with precomputed export fns takes their results precomputed at stage E, as `baked` does.
     A ref, or a map key, into an `@ts(bigint)` key field is a `bigint` in TypeScript (type, literal,
     decoder), and E8101 covers it as it covers the field. A plain use of another package's row record
     is refused (its `id` is that package's), and a `data` value of another package's record decodes
     through that package's `types`-mode decoder. Reason: T1 review, log-2026-10-02.
     [amended by 632]

279. **TypeScript general rules after T1 round 5 (CODEGEN.md §2.8, §4.1, §5.4; GRAMMAR.md §8
     `@ts(bigint)`; ERRORS.md E8101).** Round 5's findings sat beside round 4's fixes, so four rules
     replace shape-by-shape patching. (a) One decision says whether an integer position of a field is
     `bigint`, and the type, the literal and every decoder (map keys included) take it: a ref position
     takes its target key's form only (278); `@ts(bigint)` acts on the field's other integer positions
     (the integer itself, list elements, map keys and values, optional contents); a field with
     no such position refuses `@ts(bigint)` with the annotation-site finding (`E1118`, judged by the
     checker). (b) A TypeScript file
     imports every package its types reach (fields, cases, export fns, dependent branches, followed
     through other packages), since its literals and decoders may write any of them, not only its
     direct imports; the stage-E name plan reserves the same set, and such a package
     without a `ts` emit is `E8004` as for a direct import; it enters `ir.Package.Imports` with its
     `ts` emits only (IMPLEMENTATION-PLAN §4.5). (c) A row's `id`/`retired` are written
     only where the value sits in a table, never because the record is a row type (a keyed-list
     element of a row record has neither). (d) `E8101` covers every integer a TypeScript file writes:
     values, consts, ref keys, precomputed export fn results and finite-parameter lookup tables; a fn
     result cannot carry `@ts(bigint)`, so its finding (variant `result`) names the fn. A fn or value a mode already refuses (`types`
     mode, E8013, E8014) gets no `E8101`: one finding per cause. Reason: T1
     review round 5, log-2026-10-03.
     [amended by 540]
280. **`@files` names through dependent fields (GRAMMAR.md §8 `@files`; API.md N2; follows 277).**
     A `@files` path segment after a dependent field may name a field any of its branches declares
     (each branch's result type, as `edit` follows it); the checker records it for rename, ambiguous
     when several branches declare it. A branch whose result is broken makes the field unlisted (no
     second finding, TYPES §1). A name outside the scope is the unknown-name finding at the first
     such name (`x` in `{id.x}`). Amend paths through a dependent field stay E1905 and are not
     indexed through branches until that amendment is ruled ("Still open"). Reason: G3 review,
     log-2026-10-03.
281. **Named-check messages under `--lang` (I18N.md B5, K8; API.md F2, F7, §11).** A finding
     of a named check is written in `Options.Lang` when its translation exists and renders (VIEWMODEL
     §9.2), else in the source language; findings are then sorted by F2 on the written message. F7's
     truncation, EVALUATION §14's duplicates and the summary counts are judged on the source-language
     messages, so the finding set does not depend on the language. A translated message renders
     with the finding's own instance (its F1 path), as the view model's `messages` do (J15). A translated finding is `diag.Finding.Restated`: its own
     template re-rendered with new arguments, every other field kept (additive, under IMPLEMENTATION-PLAN
     §4's review rule). A live `Evaluate` finding follows the request's `Lang`, else
     `Options.Lang`, as its other text does (§11). Reason: G5, log-2026-10-03.
282. **A default that depends on the instance through its type's arguments is computed (CODEGEN.md
     §5.13; TYPES.md §11.1, §11.4, §15; amends 80).** A field default whose type takes an argument
     (a dependent type applied to a field, or to a dependent map's key) and that does not fold has no
     value outside an instance: the stage-E fold stops on it silently (it is not a constant expression), and the IR
     marks it `Computed`, as a default that reads other fields, so a `types`-mode reader never
     treats the field as having no default (`E8014`). An internal error of the evaluator always
     names its place, the value evaluated and the function that met it. Reason: B1 (sweep ICE),
     log-2026-10-03.
     [amended by 323]

283. **E8102 is a verification finding, export fn results included (WIRE.md §5.1, §5.3, §5.4;
     IMPLEMENTATION-PLAN §3).** A value with no wire form for its field (not a whole number of its
     unit, equal to its none marker, a bits member twice) is E8102 from `canon check`, never a build
     error: `wire` lists the parts its encoder refuses (one rule for both), `verify` reports them on
     every field of every evaluated value, and stage E reports them on precomputed export fn results
     (`$` keys and package `$fns`), which `verify` does not walk. `verify` and `ir` may import `wire`
     for that rule (amends 115, where `wire` owned the pass). A finding on an element sits at the
     element's own path; a repeated bits member at its second occurrence; a fn result's finding has
     no value path (API.md F1) and sits at the literal, else the fn. Package `$fns` are checked
     whenever the package has a `json` emit, which writes them. A `none: {}` marker compares
     against what the encoder writes (`$` keys of stored fns only). Reason: W1, log-2026-10-03.
     Note (v0.5 run, IR-BIN): an `emit bin` writes them too (BINARY.md §4.5, §5.7), so the same
     check runs when the package has a `json` or a `bin` emit.
284. **A stored result that reaches its own receiver's type is refused (EVALUATION.md §2.3;
     WIRE.md §5.11; CODEGEN.md §2.7; ERRORS.md E8019).** Stage E precomputes the stored export fns of
     every receiver a stored result holds, transitively (WIRE §5.11 writes their `$` keys). A stored
     export fn whose result type reaches its receiver's own declaration by value (through records,
     cases, lists, maps and optionals: `-> Self`, `-> N?`, `-> [N]`) has no finite set of results to
     write, so it is `E8019` (a cycle through a method) at stage E for every emit that writes stored
     results (`json`, and `go`, `cpp`, `ts` in the modes that carry them), judged on types, never a
     build crash or an endless precompute. `E8019` gains a `json` variant, an `emit json` having no
     mode. Reason: WB2 and the wire self-cycle bug, log-2026-10-03.
     [amended by 324]
     Note (v0.5 run, IR-BIN): an `emit bin` writes stored results as `emit json` does, so it is
     judged too, through the variant `E8019` `bin`.

285. **Language server queries over values (IMPLEMENTATION-PLAN §8.4; CLI.md §4; follows 274).**
     Definition and references start from a position inside a JSON buffer as from a Canon one. A
     ref stated once but evaluated per instance (a default of a field whose collection is per
     instance, TYPES §10.2 level 1) answers every instance's entry, never one picked by walk order;
     the value under a position is looked up among replaced (layered) values too, as `Refs` walks
     them. Only a record in a table or keyed list is an entry. Requests never open a project: the
     background pass opens and syncs it; a request reads the project once opened, syncing its
     buffers under the request's ctx, and answers null before the first open, so the reading
     goroutine never runs `build.Open` and a cancel is always read. Requests run off the reading
     goroutine; each answers for the buffers as they were when it was read: if its document changed
     since, it answers ContentModified (-32801); a sync never applies buffers older than those the
     project already holds (a monotonic generation) (supersedes L1's "overlays
     applied in a step that holds no ctx"). Known gap kept: API.md S11 (every method takes a ctx)
     against §3.4's `SetOverlay`/`ClearOverlay` (frozen `api/canon.go`); internal callers use the
     ctx-taking workspace writers. Reason: LX review, log-2026-10-03.
     [settled by 344]

286. **`E1107` sits at the string's opening quote (GRAMMAR.md §2.6).** An unterminated plain,
     multiline or raw string is `E1107` at its opening quote (the `r` of a raw string), wherever it
     breaks, after an interpolation included, where the implementation and the mutation oracle
     already put it; §2.6's "at the end of the line" for raw strings is aligned. Reason: H1 (progen
     counterexample), log-2026-10-03.

287. **A layer or translation header may end the file (GRAMMAR.md §5.2).** `layer x` or
     `translation fr` as the last line, with no final newline, is a valid empty layer or
     translation file, as the parser already reads it and as every other line may end at EOF; the
     EBNF says `( NL | EOF )` after the header. Reason: HW1 review, log-2026-10-03.
288. **Table fields in Go (CODEGEN.md §4.2, §5.8; WIRE.md §5.7).** A ref into a table field (a
     collection-typed field, RES-03) has the field's `<id type>` as its key type, so `Find(ref)`
     needs no conversion. A nested table's loader reports the top-level table texts where a rule
     exists (key not an identifier, `$retired` not `true`), quoting keys as E7114 does; any text it
     must add is listed in §5.8 so C++ reports the same. Reason: GG review, log-2026-10-03.
289. **Independent findings on one declaration (CODEGEN.md §5.10; CONFORMANCE.md §8; WIRE.md
     §8.1).** E9002 (a lookup table past its cell limit) is a property of the fn whatever the emits;
     E8014 (a package lookup fn in a `types` emit) is the mode's refusal: one fn can carry both,
     since fixing either leaves the other. An emit already refused by E8150 (a file-mode out with
     other than one value) defines no output, so it takes no part in E8152's collision check.
     Reason: N1 (progen counterexamples), log-2026-10-03.
     [amended by 529]

290. **Table fields in C++ (CODEGEN.md §4.2, §5.13; WIRE.md §5.7).** C++ writes table fields in
     `data` and `types` mode with Go's loader texts. The `data` loader keeps a nested table's file
     order (the strict pre-scan records key order); the `types`-mode public `Decode` takes an
     already-parsed `nlohmann::json`, so there a nested table's entries come in key byte order. The
     public signature keeps `nlohmann::json` (an `ordered_json` overload is a later item). Reason:
     GC, log-2026-10-03.
     [amended by 437]

291. **A data value of another package's record has no loader (CODEGEN.md §5.9, §2.8).** In a Go or
     C++ `data` emit, a value whose record, or whose table or keyed list's row record, belongs to
     another package is `E8019` ForeignDataRecord at the value: its loader is a member of a class
     only the owning package's emit writes, and §2.8's cross-package decoders cover fields only.
     Lifting it is the later item with §2.2 vs §2.8 (log-2026-10-03 "GG rulings"). Reason: CX (a
     C++ value that checked clean and did not compile), log-2026-10-03.
     [amended by 320, 323]

292. **Kind and Pair constants; record field cycles (CODEGEN.md §4.4; ERRORS.md §1.4).** A constant
     of type `Pair` (`[1, 2].enumerate()`, `zip`) has no representation in generated code: `E8012`,
     as `Range`. A constant of a variant's kind (`Reward.gold.kind`) is `E8019`
     (`VariantKindConstant`) in every go, cpp and ts emit until the generators write the kind enum's
     member. A by-value cycle of records through their fields that gen/cpp refuses is
     `RecordFieldCycle`, no longer `RecordCycleThroughMethod`. Reason: L2 (consts that checked
     clean and crashed every generator), log-2026-10-03.
     [amended by 438]

293. **C++ `baked` lookups with scalar results are header-inline `constexpr` (CODEGEN.md §5.10,
     §7.1).** In a C++ emit in `baked` mode, a package-level export fn that is precomputed or a
     lookup (§5.10) and whose result is a **constexpr scalar** (an integer type, `Float`, `Bool`,
     `String`, `Duration`, an enum, or a table id: a non-optional `ref` into a table) is defined
     in `<last>.gen.h` as an `inline constexpr` function, not declared there and defined in
     `.gen.cpp`. Its cells are a `detail` `inline constexpr std::array` in §5.10's domain order,
     indexed by the parameters' ordinals; `String` results are `std::string_view`, `Duration`
     results `std::chrono::milliseconds`. Every other export fn, every optional, list or record
     result, and every `embedded` emit keep §7.1's split. Telemetry needs event metadata at compile
     time (`static_assert`, `if constexpr`, template arguments): Sovereign ADR L-0111 d.1.8.
     Reason: the first real use (log-2026-10-02 "telemetry first real use", log-2026-10-04).

294. **The `text` target (CODEGEN.md §2.1, §2.4, §2.9; GRAMMAR.md §8.3; ERRORS.md §1.4).** A package
     writes plain-text files with `emit text { out: "<dir>" }` (`out` a directory, or a list of
     copies as in §2.1; no mode, no other option). Each public package-level export fn with no
     parameter, result `String` and the annotation `@text("<file>")` (`TL` `fn`; positional string)
     is written to `<out>/<file>`: its value's bytes, verbatim, nothing added. `@text` elsewhere,
     on a fn that is not public, has a parameter or does not return `String`, a file name that is
     empty, `.`, `..` or holds `/` or `\`, or two `@text` fns of one package whose names are equal
     ignoring letter case, are `E8021` (check). An `emit text` in a package with no `@text` fn is
     `E8009` `textEmpty`; a `@text` fn in a package with no `emit text` is written nowhere. The fn
     stays an ordinary export fn in the package's other emits. A text file has no marker line, so
     each `emit text` copy also writes `<out>/.canon-text`: the marker
     `# GENERATED by canon from <dir>/. DO NOT EDIT.` then the file names it wrote, sorted, one per
     line. `canon build` overwrites a text file only if it is absent or named in the `.canon-text`
     of its directory; otherwise `E8001`, and `canon build --adopt <path>` takes it over (§2.4).
     `canon build --check` compares text files like any output. Reason: telemetry's DDL is four
     `.sql` files and `catalog.json` format 1, computed by build-time export fns (ADR L-0111 d.1.3,
     d.1.8); a JSON `$fns` extractor would live outside Canon and need an emitted value
     (log-2026-10-04).
     [amended by 300, 308, 326, 336]

295. **`TargetText` in the API (API.md §13.1 B1b; WIRE.md §10).** `canon.Target` gains `TargetText`
     (`"text"`), the target of DECISIONS 294: `BuildOptions.Targets` may select it, `Output.Target`
     names it, and B1b's `Expected` lists it. Additive under IMPLEMENTATION-PLAN §4's review rule,
     approved as its consumer review (as 270, 275). The build manifest's `target` lines may name
     `text`. Reason: TX (a full build wrote text outputs with an empty `Output.Target`),
     log-2026-10-04.

296. **C++ baked edges (CODEGEN.md §5.9, §5.10).** A `ref` into a `local let` table is not a finite
     parameter (no id enum, §5.3), like a `ref` into a keyed list: a fn taking one is translated,
     so `E9006`; before, it checked clean and every generator failed at build. Under DECISIONS 293
     a string literal union result is a `String`, and a `ref` result into a table with no id enum
     in the emit keeps the `.gen.cpp` split. C++ `Get(id)` aborts on an id outside the enum, as
     lookups do. Reason: CB review, log-2026-10-04.

297. **Text-target edges (CODEGEN.md §2.9; CLI.md §3.4; API.md B2).** A `@text` file name must be
     portable: besides empty, `.`, `..`, `/` and `\`, a control character, one of `<>:"|?*`, a final
     dot or space, or a Windows device name (`CON`, `nul.txt`, ignoring case) is `E8021` `file`,
     since text outputs are committed and checked out on Windows. `@text` on a `record`, `enum` or
     `variant` stays `E1118` (no prefix annotation there). A text file no longer written is left
     on disk and leaves the listing. `--adopt` and `BuildOptions.Adopt` take a text file as well as
     a legacy header. Reason: TX review, log-2026-10-04.
     [amended by 336]

298. **Define-table branches of dependent types are written (CODEGEN.md §5.6, §5.8).** A dependent
     type's branch that is a ref into a `load.defines` table gets the key accessor of every ref
     branch plus `As<Branch>Value` (Go `(int64, bool)`, C++ `std::optional<int64_t>`; TS key only),
     read through §5.8's per-emit define table, which now also covers the define tables such
     branches ref. The E8019 `DependentType` refusal of these branches (CODEGEN §5.6, b6ec336, from
     the gen/go review of log-2026-09-25) is lifted. Reason: Louis, elegance over legacy
     (log-2026-10-04): `resource.vocab`'s `Param` is the point of the example, and the generators
     were the gap.

299. **Enum reflection: `E.members` and `.retired` (STDLIB.md §3; TYPES.md §4.3; ERRORS.md E2105).**
     `E.members` is the constant `[E]` of an enum's members in declaration order, retired ones
     included; an enum value has `.retired`. A retired member read this way may be computed with;
     a stored value holding one is still `E3506`. `members` is reserved on enums (`E2105` `enum`).
     Reason: telemetry's enums SQL, catalog and ledger coverage repeated every member list by hand
     with nothing checking it (TE, log-2026-10-04).

300. **`@text` fns are files, not API (CODEGEN.md §2.9; amends 294).** Code and JSON emits leave
     `@text` fns out, and no other declaration may call one or take it as a value (`E8021` `called`);
     a `test` block may call it. Reason: TE wrote a
     26 KB catalog as a constexpr string into the C++ header and a Go function nobody calls.

301. **`SQL` is a Go initialism (CODEGEN.md §3.2).** `CreateTableSQL`, not `CreateTableSql`.
     Reason: TE; Go's own convention.

302. **A keyword after `.` ends an item like a name (GRAMMAR.md §3.1 rule 2; amends 211).** After `.`
     or `?.` a reserved word is a name (GRAMMAR's member access), and line separation agrees:
     `a: Leg.in` at the end of a line ends the item, so the formatter drops the separator comma as
     it does after `Leg.x`. Reason: TE (B2), R2 found the formatter followed 211 to the letter and
     the two forms looked different; the lexer and the formatter change together.

303. **An optional name in scope is never a symbolic key (TYPES.md §4.1, §6.3, §7.5).** Where a
     `ref C` with dynamic keys is expected and `n` resolves in scope to a `ref C?`, it is `E3403`,
     not the key `"n"`; in a comparison the operands are compared up to optionality, so the name is
     resolved against `ref C?` and used (B5). Reason: TE found `same == pick` silently comparing
     with the key "pick" (a wrong answer, no finding); R4 found the same in arguments, `in` and
     `contains`. log-2026-10-04.
     [amended by 318]

## 2026-10-05 — Louis: describing history, and every ban has a way out

304. **`past E` and `past ref T`: slots that may name retired things (GRAMMAR.md §4.2, §5.9;
     TYPES.md §8.1, §8.4, §10.3; EVALUATION.md §5; LOCK.md §4.3; ERRORS.md E3024, E3502, E3506).**
     Retired means "no new use", not "unnameable". A type may be prefixed by the contextual
     keyword `past` when it names an enum, a variant or a `ref T`, or applies a type function (or
     is a `match` type) whose every branch is one of those, the selected branch being past; on any
     other type (a list, a case type, a record) it is `E3024`, not a syntax error, so `past [E]` is
     told to write `[past E]`. `past` comes only from a written type: an inferred type never
     carries it. Type text shows `past X`. `types.Refined` gains `Past bool` (IMPLEMENTATION-PLAN
     §4.2, additive, under §4's review rule as DECISIONS 270: every consumer audited, spec-reviewed).
     Statically `past X` is `X` (members, `match`, operators, assignability both ways). At
     verification a value inside a slot declared `past X` may hold retired members or cases of
     `X` (`E3506` lifted), or a ref to a retired entry (`E3502` lifted); only that slot's own
     enum, variant or ref is concerned, and values nested inside a `past V` case keep their rules.
     A loaded value follows its slot. Every target emits `past X` as `X`; the lock is unchanged.
     `E3502` now applies to every stored value, as `E3506` always did, not only inside a live table
     entry: outside a retired entry, a ref to a retired entry is new use. Both messages name
     `past` as the way out. Reason: telemetry's ledger must classify lake rows whose GrantKind is
     retired (louis-calls Q1, ADR-0015); refs had the same gap (design review 2026-10-05 item 1).

305. **Every ban has a reason and a way out (ERRORS.md §1; DOCTRINE §2).** A rule that forbids a
     construct states, in its owning section, why, and what a user with a legitimate need writes
     instead, or why no such need exists. Where a way out exists, the message names it when it fits
     (E3502, E3506 name `past`). spec-reviewer checks it for every new or widened ban. Reason: the
     2026-10-05 design review found bans with no way out pushing users to strings, copies and data
     outside Canon (meta/handoff/2026-10-05-design-review.md).

306. **Enum reflection through a type function (STDLIB.md §3; TYPES.md §3.6, §4.3, §8.1, §11.4,
     §12.2; EVALUATION.md §12.1; CONFORMANCE.md §2.2; ERRORS.md E2105, E3804, E3806).** An enum
     has `E.typeName: String`, its declared name, unqualified (`"FarmEventKind"`); `typeName` is
     reserved on enums (`E2105`). In value position `F(a…).members` and `F(a…).typeName` are
     accepted when every branch of the type function `F` is an enum (`_` included; no `Never`, no
     optional): the arguments are ordinary expressions checked against `F`'s parameters (`E3806`
     on wrong arity or type, an optional included); `.members` is `[F(*)]`, `.typeName` is
     `String`. Any other member after `F(a)`, or an `F` with a non-enum branch, is `E3804`; a bare
     `F(a)` in value position stays `E3005`. A `DepUnion` whose branches are all enums has the
     enum value members `.name`, `.index`, `.wire`, `.retired`, and `.code` when every branch has
     `@codes` (`E3003` otherwise); there is no branch narrowing. Evaluation selects the arm as
     DEP-02 and returns that enum's `E.members` or name; each form costs steps as EVALUATION
     §12.1 says. In a translated fn each form is `E9001`, like `E.members`. No backend, wire,
     lock or view-model change. Reason: telemetry's `enumOf` repeated `X.members.map(…)` per enum
     and typed each name by hand (design review 2026-10-05 item 2; log-2026-10-05).

307. **An optional type-function argument computes `Never` (TYPES.md §11.1, §11.6; WIRE.md §5.9;
     CODEGEN.md §5.6; VIEWMODEL.md J14).** An argument of type `P?` given to a `P` parameter of a
     type function `F` is accepted; when it reads `none` at evaluation, `F(…)` computes `Never`
     without evaluating its body, so a required field is `E3801`, a list element `E3802`, an
     optional field accepts only `none`. An optional segment inside a path stays `E3803`; an
     optional argument to a record `R(args)` stays `E3806`. The wire decoder takes the `Never`
     branch; the studio selects no branch. Generators are unchanged: an optional discriminant is
     `E8019` wherever a loader or baked literal must read it, as CODEGEN §5.6 now says. Reason:
     telemetry wrote `column:` and `of:` together on every ledger role, because `Column.values` is
     optional; paths through refs were already legal (TYPES §6.6) (design review 2026-10-05
     item 3; log-2026-10-05).

308. **A `@text` fn may return a typed value, written as JSON (CODEGEN.md §2.9; WIRE.md §5.9,
     §5.11, new §8.5; TYPES.md §3.7; GRAMMAR.md §8; ERRORS.md E8021, E8102, E8151; amends 294).**
     A `@text` fn's result may be any type with a wire form (WIRE §5). A result whose base type
     is `String` is written verbatim (294); `String?` stays `E8021 position`. Any other result is
     written as JSON: the WIRE §5 mapping of the value as if nested in a file, pretty-printed by
     WIRE §7.4 at depth 0, then one LF; no `$schema`, `$id`, `$<fn>` or `$fns` key, so `load` of
     the file at the result type gives the value back. One dialect: no indentation option. It is
     encoded in `build` at no step cost, never translated, never called (300); the file is a text
     output (ownership by `.canon-text`, 294), not a data file: no marker, no fingerprint, no
     generated loader, so GEN-06 ("no bare data file") is untouched. A `@text` result may name
     `local` types (exemption to `E2111`). A result type holding `Range`, a function, `Pair`, a
     variant kind or a `Define` record or table is `E8151`; a part with no wire form is `E8102`;
     two map keys with the same text are `E3317`, in 283's stage-E walk, which now covers `@text`
     results. `Pair` and a variant kind have no wire form (WIRE §5.9 says so; the `emit json`
     check had missed them). No SQL helper: quoting differs by dialect and the ANSI form is one
     `replace`. Reason: telemetry's catalog.json was built by hand-escaping, safe only for printable
     ASCII (design review 2026-10-05 item 4; log-2026-10-05). Precisions
     (review): a result whose type is text (String, an alias or refinement of it, or a literal
     union of strings) is written verbatim; a `@text` result's stored fns are never evaluated (no
     `$` keys, no step cost); the stage-E walk skips values stage B verified, as 283's does, and
     names the field (not a path) in E8102; these checks apply only where `emit text` writes the
     file.
     [amended by 327, 336] [amended by 611]

## 2026-10-05 — Emberfall showcase findings (meta/handoff/2026-10-05-showcase-issues-prompt.md)

309. **New values are sent complete; a poisoned value stays repairable (VIEWMODEL.md D3, T3; API.md
     E19, Remove).** A missing required field (`E3302`) is a static error that breaks its whole
     top-level value (TYPES §1, DECISIONS 185); that stands. The studio and agents ask for the
     `required` fields (VIEWMODEL J) before `AddEntry` or `SetCase`, so they write complete values;
     `AllowErrors` stays for what cannot be known in advance, and a draft is shown through
     `Evaluate` with `Draft`. An edit that only removes or rewrites source (`Remove`, `Set` of
     the broken entry's field, `Undo`) must work while the value is poisoned. Entry-level isolation
     (a bad entry invalid, its siblings readable) is a possible later change, not v0.1. Reason:
     Emberfall #4: one incomplete row made the table unreadable and its own `Remove` failed;
     isolation costs 250-800 lines in six packages, and DECISIONS 274 and L15 already assume
     complete writes (log-2026-10-05).

310. **Rename cascades through keyed-list keys (API.md §7.2, E11, E12, E15).** When a renamed
     entry is the key field of a keyed-list element, the rename rewrites that key; the element's
     path moves (`z.spawns[wolf]` → `z.spawns[timber]`) with every ref and path into it, its
     `@files` file follows E11's template, and a keyed list keyed by a ref to that element cascades
     in turn. The `key` reason of §7.2 no longer refuses a rename. Undo is the inverse rename.
     Reason: Emberfall #3: such an entry could never be renamed; no decision chose the refusal,
     and §7.2's own row says keys change only with Rename.
     [amended by 316]

311. **A translated fn checks each parameter in turn (CONFORMANCE.md §2.3, §4).** Each parameter
     is checked for representability (`E8303`, `E4104`), then its sized type, then its range,
     before the next parameter. This is §2.3's order, already used by the Go, C++ and TS
     generators. The evaluator's TS mode follows it too; §4's "a vector whose inputs are not safe
     integers expects `E8303`" holds unless an earlier parameter fails first. Reason: Emberfall
     #2: the generated TS conformance test failed on its own generated function.

312. **Generator gaps lifted for v0.1 (CODEGEN.md §2.2, §2.8, §5; ERRORS.md E8019).** `MapField`
     is lifted now: Go and C++ `data` emits read map fields, keys as WIRE §5.8 (String, integer,
     enum, ref, literal union; `-0` is no canonical integer), in file order, a ref key checked where a
     ref value is (CODEGEN §5.8), a literal-union key or value checked for membership in both; a dependent key or value in a map is `DependentType`; a C++ `types` decoder still
     refuses maps (§5.13).
     `ForeignDataRecord` and `CrossPackageBakedValue` are lifted before v0.1 ships, in one step
     that also settles §2.2 vs §2.8 (DECISIONS 291's later item); that step also lets baked emits
     take a dependent value's branch from the evaluated value, lifting `E8019` `DependentType` for
     a discriminant read through a ref or optional (307's cases). `E8018` stays: a baked emit has
     no decoders by design (§2.2). Reason: Emberfall had to reshape its data model around them,
     against "elegance over legacy".
     [amended by 320, 323, 384]

313. **API additions from Emberfall (API.md §5.5, §11, S8; additive under IMPLEMENTATION-PLAN §4's
     review rule).** `func (p *Project) Info(ctx context.Context) (ProjectInfo, error)` with
     `ProjectInfo{Name, Doc string}`: the doc comment's text (GRAMMAR §2.2), source language; it
     fails like `Packages` (an invalid project.canon is a `*ProjectError`). `func (p
     *Project) CheckWith(ctx context.Context, r CheckRequest) (*CheckResult, error)` with
     `CheckRequest{Packages []string; Lang string}`, like `EvalRequest`; `Check(ctx, pkgs...)` is
     `CheckWith` with no `Lang`; the result does not echo the language; only messages are
     re-rendered from the kept analysis (DECISIONS 281). A view model is kept per snapshot
     and package, and a new snapshot invalidates it. Reason: Emberfall's editor parsed
     `project.canon` text, opened one `Project` per language, and cached view models itself.

314. **Membership on a keyed list: an exact type decides first (STDLIB.md §5).** For `x in xs`,
     `contains` and `indexOf` on a collection of `T` keyed by `KT`: an operand whose static type is
     `KT` is a key; else one whose static type is assignable to `T` (a type function computing
     `T`, `past T` and refinements included) or is `ref T` is an element (by equality, entries by
     identity); else one that converts to `KT` (an entry of `KT`'s target) is a key. A value
     that is not an entry has no key: the answer is `false`, with no finding. Reason: Emberfall #1
     (`ref ms` in `[S] keyed by m` was judged as an element and never matched); the fix found
     `[S] keyed by m`, `m: ref pool`, `pool: table S`, where a `ref pool` is both, and only the key
     reading can ever be true (log-2026-10-05).
     [amended by 317]

315. **A let path names a field's collection instance (TYPES.md §6.3, §10.2, §10.3; EVALUATION.md
     §4.2).** `ref v.f….g` (a path through record fields of a top-level let) targets the
     collection held by field `g` of the record instance found at `v.f…`, not a collection of its
     own. An entry keeps the identity of the field that holds it (that field, its owning
     instance); a let path is only how a ref names it. An entry converts to `ref v.f….g`, and
     equals such a ref with the same key (`==`, `in`, `contains`, `indexOf`), exactly when it is an
     entry of that instance's `g`, whatever let reached it (`let w: Z = z` names z's instance; a
     collection-valued let still re-adopts its entries). A let-path ref carries no instance, however
     it was made; two are equal when their keys are. Deciding membership reads the let like a
     dereference: `E4301` inside the let's own evaluation, never in a fold (DECISIONS 210); it
     costs one step per pair compared, the read of the let nothing more.
     Level-1 refs and other instances' collections are unchanged. Reason: `let e: ref z.spawns =
     z.spawns.at(0)` was `E3503` and `ref z.spawns` never equalled its entry, because one
     collection had two names (found while fixing Emberfall #1; log-2026-10-05).
     [amended by 316]

316. **Ref keys: refs and cycles (TYPES.md §9.1; API.md §5.3, E11; ERRORS.md E3012; amends 310,
     315).** A key token typed `ref C` in a path (a layer's `amend y { ts[wolf].k: 3 }`) is a ref of
     the entry it names, and `Refs` lists it there, so a rename cascade (310) rewrites it. `Refs`
     resolves a let-path collection to its instance (315), so refs through `z.spawns` are found. A
     keyed list whose `ref` key leads back to itself (keyed by a ref to itself, or a cycle of lists
     keyed by refs to each other) has no base key type: `E3012`. Reason: the 310 review found a
     layer path silently left stale, refs through record-field lists not found, and a self-keyed
     list overflowing the stack in edit's path resolution (log-2026-10-05).

## 2026-10-06 — Louis: the design audit and v0.1.0 (meta/handoff/2026-10-06-design-audit.md)

317. **`in` takes elements; keys use `hasKey` (STDLIB.md §5; amends 314).** `x in xs`,
     `xs.contains(x)` and `xs.indexOf(x)` take an element only (a type assignable to `T`, or
     `ref T`). A key is tested with `xs.hasKey(k)` (or `xs.get(k) != none`). A key on the left of
     `in` is a type finding whose hint names `hasKey`. Reason: 314 ranked three readings of one
     operator; one meaning per operator (Louis, audit).

318. **A name in scope is never a symbolic key (TYPES.md §4.1; amends 303).** When `n` resolves in
     scope (lookup steps 2-6), it is that name, whatever its type; a wrong type is a type finding
     whose hint says to write the key as a string (`"n"`). Only an unresolved name is a key.
     Reason: `fn f(pick: String) -> ref rows { return pick }` silently returned the entry named
     "pick" (audit); 303 had fixed the optional case only.

319. **One form per meaning (TYPES.md §5, §15; CODEGEN.md §2.2).** An optional field's default is
     `none`: writing `x: T? = none` is a warning and `canon fmt` removes the `= none`. An explicit
     `values: []` in an emit is refused: omit `values` to mean every value. Reason: both spellings
     were mixed across the examples (154, 194).

320. **v0.1.0: shared records across packages, and honest refusals (CODEGEN.md §2.2, §2.8, §5;
     ERRORS.md E8019, E8013; amends 124, 180, 291, 312).** A record, variant or table of another
     package can be used in values and in data in every target and mode (lifts ForeignDataRecord,
     CrossPackageBakedValue and the other foreign refusals; settles §2.2 vs §2.8). Every remaining
     generator limit is refused by `check` (stage E), never first by `build`: Go `embedded`, Go
     `types` and C++ `embedded` modes, legacy C++ structs (M6), and a dependent value decided
     through a ref or an optional in baked emits and loaders. Each such message names its way out
     (DECISIONS 305); `E8013` no longer points at a mode that fails. Owed for v0.2: those modes and
     the ref-driven dependent values. Reason: Louis, audit: Canon accepted programs its generators
     refused; the cross-package case forced copied types (Emberfall), the rest have no user yet.
     [amended by 323] [amended by 611]
     Note (v0.5.2): C `data` and `embedded` join the `unbuilt` modes, with `alt` `baked` (721; 0.5.3 builds `data`).

321. **Louis's calls on the audit.** Entry-level isolation of a poisoned table (309) comes after
     v0.1; the source-only edit path stays until then. `past` (304) is frozen as built: no
     extension without a real use. Input defaults and reusable input records (E1907, E1903) wait
     for the first service that uses Canon.

322. **Hygiene before v0.1.0.** A DECISIONS item that a later one replaces carries "superseded by N"
     or "amended by N"; every catalogued code is reported somewhere, or listed in ERRORS.md as reserved with its owner
     (`E8103`, `E8106`-`E8109`: legacy C++ structs, M6; `E8301`: the embedded mode, v0.2; `E4201`:
     an internal safety net); `E5004`, `E5005`, `W8006` are reported now, and `W1003` in `build`,
     which knows the selected packages (the open choice of DECISIONS 159);
     `canon help` and `-h` print the usage and exit 0.

323. **Shared records across packages: make hooks (CODEGEN.md §2.2, §2.8, §5.9, §8; ERRORS.md E8018,
     E8019; IMPLEMENTATION-PLAN §4.5; amends 124, 180, 279, 291, 320).** Every go and cpp emit, in
     every mode, writes JSON-free make hooks for each public record, case, variant and dependent
     type (Go `Make_<T>`, `Make_<V>_<Case>`, `Make_<D>_<Branch>`; C++ `detail::<P>Make`), with the
     getters' types as parameters; they are for generated code, not an API contract (like `T{}`,
     DECISIONS 4). A reader or literal in package Q builds another package's value itself through
     them (TS: an object literal), whatever that package's mode: §2.8's cross-package decoders and
     E8018 are removed; a package's public decoders (§5.13) stay `types`-mode API only. A table of
     another package's record has rows of the holding package's own type `<Element>Row` (Go: the
     record embedded; C++: a base class) with `id` and `retired`; its id type is the holding
     package's. In C++ a value of another package's record loads through the free `Load<V>` of the
     holding namespace. In TS a row record's interface declares `id?` and `retired?`, and containers
     are typed with a `CanonRow<T, K>` helper. A package Q reaches only through another package's
     types needs its go and cpp emits in Q's imports, as TS already does (279). What stays E8019:
     `ForeignResolvedRef` (a foreign record whose ref the owner's data loader resolves inside its own
     value) and `ForeignTableLookupParam` without an id enum, each message naming its way out.
     Louis accepted the make hooks and the TS `id?` change (2026-10-06).
     [amended by 569]

324. **Precomputed results are verified (EVALUATION.md §2.3, §5; amends 284).** Every result a
     stage-E precomputation stores (a parameterless method per receiver, each finite cell, a
     parameterless function) is verified and instance-checked like an `expect` subject (§10.2)
     before it reaches the IR: symbolic names resolve against the computed branch (TYPES §11.6),
     refs exist and are not retired, record checks hold. Findings sit at the value, with the
     `while computing f(…)` frame; an invalid or poisoned result is a missing cell, which blocks
     the emit. Reason: found by the 2026-10-06 fix wave: `bonus: loud` in an `export fn` result
     reached gen as a raw symbol, and a dangling ref, a failing check and a retired member were
     emitted silently; a silent wrong answer.

## Still open

See SPEC §23: the name, several views per type, binary layouts.

Checker and edit gaps recorded for a later ruling (log-2026-09-29 M4 U-E22-r, "M4.1 built", "M4.1
round 2", "PS1 review", "PS2 round 2"):

- ~~`Target(sub.kind)` with `sub: Sub(goal)` gives `E3003` (TYPES §11.1).~~ Ruled: 411.
- VIEWMODEL J13/J14 do not say how the studio follows a driver path through a ref (`Target(g.goal)`,
  and since 307 `Member(column.values)`); log-2026-10-05. (open: a view-model format choice, ADR-0023 §8.4)
- ~~`E3806` on a dependent ref (TYPES §11.1): `aim: Aim(foe)` with `foe: Pick(goal)`, where `Pick` is
  a ref chosen by the driver `goal`, from M4.1's builder report (log-2026-09-29 "Sync 2 review: the Undo verification gate"):
  to confirm or rule.~~ Ruled: 411.
- ~~An amend path into a dependent map (`dm["a"]`) gives `E1905`/`E2102`, although EVALUATION §9.2
  allows `[k]` on a map and TYPES §11.5 types a dependent map as `{ref c: DepUnion}`.~~ Ruled: 409.
- ~~A list or brace literal given straight to a dependent type with collection branches is refused
  where the arm cannot be computed.~~ Ruled: 411.
- ~~E15 drops a map with dependent values to its default.~~ Ruled: 411.
- ~~An edit-layer amendment whose right-hand side is a `load(…)`: its JSON lies outside the layer
  file.~~ Ruled: 411.
- ~~API.md R6 gives no cause for a constant only a stage-E fold evaluated (the folder reports
  `E4102`; a cold `Cause` is empty).~~ Ruled: 411.

325. **Releases for Windows and macOS; notes from the tag (CLI.md §7; amends 276).** A release
     also builds windows/amd64 (`canon_<version>_windows_amd64.zip` holding `canon.exe`) and
     darwin/amd64 and darwin/arm64 (`canon_<version>_darwin_<arch>.tar.gz`), beside the two Linux
     archives, all in `checksums.txt`, all reproducible (fixed mtime, sorted entries). CI already
     tests Windows and macOS; the binaries are pure Go (no cgo). `tools/install.sh` picks the
     archive from `uname` (Linux, Darwin); Windows users download the zip. The release workflow
     takes its notes from the annotated tag's message, so the tag is the one place the notes are
     written, and a release is made only by pushing the tag (no manual `gh release create`).
     Reason: Louis, 2026-10-06: v0.1.0 shipped Linux-only, and a manual release collided with the
     workflow.

326. **Text-output ownership lives in the package directory (CODEGEN.md §2.4, §2.9; amends 294).**
     A package with an `emit text` writes `<pkg>/canon.outputs` beside its `canon.lock`: the
     marker `# GENERATED by canon from <dir>/. DO NOT EDIT.`, then the `@root/path` of every text
     file its copies wrote, sorted by byte value, one per line, ending in `\n`. A text file is
     overwritten only if it is absent or the package's `canon.outputs` names it; otherwise `E8001`,
     and `--adopt` takes it over. `canon.outputs` is committed like `canon.lock` and is overwritten
     only if its first line is the marker. No file other than the declared outputs is written
     into an output directory, so two packages may write different files into one directory (one
     path written twice stays `E8152`). Migration: a `<out>/.canon-text` whose first line is the
     marker naming this package's directory counts as ownership for that build, and the build
     deletes it (a tool file, not an output). Reason: the Sovereign Resource port (handoff
     2026-10-07 A3, D6): runtime directories are packed as they are into the game archive, and the
     per-directory manifest made two packages collide in one directory. Not under `.canon/`: it is
     git-ignored, so a fresh clone would refuse every committed output.
     [amended by 332]

327. **A JSON text file leaves an absent field out (WIRE.md §8.5; amends 308).** In a `@text` fn's
     JSON value, a record or variant field whose value is `none` and whose declared default is
     `none` (or which has no default) is not written; a field with `@json(none: ...)` is written
     with that spelling. `none` elsewhere (a list element, a map value, the whole value) is
     `null` as before, and `load` at the result type still gives the value back. Data files of
     `emit json` keep `null` (they are Canon's own wire, read by generated loaders). No option:
     one form. Reason: the Sovereign Resource port (handoff 2026-10-07 B1): to its loaders an
     absent field and `null` differ, and today each family carries a ~300-line hand serializer
     only to omit them. The rest of B1 is refused: Float spelling (`1.0`) would make a Float
     remember its source text and break STDLIB §9.2's one canonical form; indent and row-layout
     options and "omit a field equal to its default" are cosmetics of a legacy format, options an
     agent can get wrong with no check catching it. The port verifies its files by the data its
     loaders read, not byte for byte (Louis, 2026-10-07: Canon does not bend to wrong things).
     [amended by 336]

328. **One budget per package (EVALUATION.md §12.2; amends 104, 244).** `project.budget` is the
     budget of each package for one invocation or API re-check, not of the whole project. A step
     is charged to the package that declares the value, constant, check, test or fn being
     evaluated, whoever forced it; `E4401` lands at the value that exhausted its package's counter,
     and only values that read a poisoned value are affected elsewhere. Reason: the Sovereign
     Resource port (handoff 2026-10-07 C, "Budget"): one project-wide counter made an unrelated
     package (telemetry) fail with `E4401` when an item family grew. A package's verdict now
     depends on it and the packages it reads only, never on an unrelated package. Charging (review
     2026-10-07): an instance check is charged to the package of the value it checks, so an
     importer's instances never spend the declaring package's budget; `E4401` is among the
     findings of the package whose counter ran out; a root its spent budget left unevaluated has
     that `E4401` as its cause (API.md R6).

329. **Files `canon` writes take a plain create's mode (CODEGEN.md §2.4).** A new output, lock,
     journal or created file is `0666 &^ umask`, a new directory `0777 &^ umask`; an overwrite
     keeps the existing file's mode. Reason: the Sovereign Resource port (handoff 2026-10-07 A2):
     every file was 0600, unreadable by a server running as another user.

330. **An edit analyses what it affects, found statically (API.md S3–S5, S10, E17, E17a, E18; CLI.md
     §3.15, §3.16; WIRE.md §6.1; ERRORS.md E7008; amends 103, 143, 252 and log-2026-10-02 A1).** An
     edit checks and evaluates only its scope (the packages its ops name, with their importers for
     `Rename` and `RenameName`), its affected packages (those whose static read set holds a file it
     writes or removes or a listing it changes, those with an asset root holding a name it creates
     or removes, and every package importing either), and what these import, with the studio when
     they use it (227). Other packages are only parsed. A package's **static read set** is its
     files, its own `canon.lock`, and every file its `load`s name with the listings their globs
     walk, by real path: known from the parse, because a `load` path is a string literal (`E7008`;
     narrows 103 for the path only: the code never read any other form, and 103's WIRE sentence
     never landed). An active layer is judged against the layer headers of every scanned package:
     a layer amends only its own package (E1909). The revision covers the static read set of the
     whole project, whatever a call analysed (amends 143: a snapshot has one revision), so a fresh
     process accepts a printed base by equality without analysing anything; per-package staleness
     stays within the process that produced the base. 252's read sets "taken from the base's
     every-package analysis" become the static ones, a superset. `canon check` stays the verdict of
     the whole project; an import forced lazily by an edit is evaluated as `canon check <pkg>` does.
     Reason: the Sovereign Resource port (handoff 2026-10-07 §C(d)): a one-value skill edit took
     10.7 s, against 1.9 s without four telemetry packages it cannot reach. 252 analysed every
     package for read-set ownership and the one project budget; 328 made the budget per package,
     and static read sets give ownership without evaluation. Readings of the implementation: a
     header several packages load reports its `E7102`/`W7101` once per loading package (WIRE §6.8);
     a `RenameName` target's scope is a superset from the parse (its file's package, imports and
     their importers); the project's own findings stay in an edit's result; the asset listings of
     packages outside the scope are compared for staleness after the re-check, before E19.

331. **A broken type says what it silences (EVALUATION.md §1; ERRORS.md W4001).** When a record or
     variant is broken (209), one warning at its declaration counts the top-level values of the
     selected packages typed by it, which were not evaluated or checked. Reason: the Sovereign
     Resource port (handoff 2026-10-07, "Also found"): a broken check in the item record silenced
     7,161 items and `canon check` ran faster with no hint; an agent reads "0 findings on items" as
     "items are valid". Final form (review 2026-10-07): one warning per broken record or variant that a
     counted value reaches through its type; a value counts under each such type; why the type is
     broken is not traced (an earlier root-tracing rule gave order-dependent counts through
     cycles and silences through broken aliases).

332. **Roots per machine: optional roots and `project.local.canon` (SPEC §3.1, §3.3, §13.2, §14.1,
     §14.6, §16.5; GRAMMAR.md §5.2, §7, §7.1, §7.2; FORMATTER.md §9.3; API.md O2, O3, O7, S3, S5,
     W12, N11, §2.1; CLI.md §2.3, §2.5, §2.7, §3.1, §3.4, §3.6, §4, §5.1, §6.2; WIRE.md §2.2,
     §6.1, §10; TYPES.md §13.4; CODEGEN.md §2.4, §2.8, §2.9; VIEWMODEL.md §12.9; ERRORS.md E1006,
     E1009, E1011, E1013, E1014, E3705, E7009, E8022, E8023, W8024, E8025; amends 143, 144, 246,
     326; follows 108).** A root is required unless `project.canon` lists it in the new key
     `optional_roots: [source, client]` (default `[]`; a name that is not a declared root, or one
     listed twice, is `E1009`). `project.local.canon`, beside `project.canon` and git-ignored
     (`canon init` adds the line), places declared roots on one machine. It has `project.canon`'s
     grammar and parser, under the same project name, and holds only `roots`, a map of declared
     names to paths, absolute or project-relative (`E1014`). Every client reads it (CLI, LSP,
     studio, `Open`) at every snapshot; the scan skips it. `--root` and `Options.Roots` win over
     it root by root, and it wins over `project.canon`. A root is present when its directory
     exists; one at or inside the project directory always is. An absent required root outside
     the project stops `Open` (`E1013`, giving the three ways out: clone it, place it in
     `project.local.canon`, list it in `optional_roots`); this implements O3 as written. For an
     absent optional root:
     - a `load` or `asset` reading it is an error at that value, naming the root (`E7009`,
       `E3705`). Inputs are never skipped, so a package's verdict is the same on every machine
       that checks it;
     - an output into it is skipped, still generated and validated, counted in one `W8024` per
       root, and kept in `canon.outputs` (amends 326); `--adopt` of a path under it is refused;
     - `build --check` with such an output is `E8023`.
     `canon` creates the directories an output needs below a present root, never a root's own
     directory outside the project nor one above it (it did, silently); a journal holding a path
     under an absent root is kept, not applied (API.md N11). Generated bytes stay independent of
     the machine (108): the view model's `assets.<root>.dir` is placed through `project.canon`
     alone (it carried the `--root` path), and the studio places the root on its machine through
     the project's roots, a mechanism specified with the studio (191; `api.ProjectInfo` is not
     extended now). A build where a C++ include or TypeScript import crosses two roots placed
     otherwise than `project.canon` places them is `E8022` instead of a broken relative path. A
     relative include or import that would climb above the project's parent directories, whose
     names depend on the checkout, is wrong on every machine: `E8025`, static, in stage E (`ir`).
     The manifest's `root` line ends ` absent` for an absent root (amends 246), so the cache
     cannot serve a stale skip. Which roots are optional is each project's decision, never
     Canon's. Not an environment variable (CLI.md §2.3: the environment changes how `canon`
     prints, never what it computes). Reason: Louis, 2026-10-07 (ROOTS-DESIGN.md, approved: inputs
     from an absent root are an error at the value, outputs are skipped with a warning). In a
     team not everyone has every repository, nor at the same place. `canon build` silently
     created a missing root and wrote into it; a missing input root gave one `E7004` per load with
     no hint; O3 was never implemented; and `--root`, needed on every command, could not reach the
     editor or the studio. `optional_roots` instead of a per-root map: no parser or frozen syntax
     change, one spelling (orchestrator).
     [completed by 346]
     [amended by 381]

333. **An unknown name beside a literal is an unknown name (TYPES.md §5.1).** When both operands of
     a comparison or arithmetic operator are context-dependent and one holds a bare name, that
     name is `E2102` with its spelling hint, not `E3008`; operands that are literals only stay
     `E3008`. Reason: a misspelled field in a record check (`weigth < 5`) said "cannot infer the
     type of this expression", which tells an agent nothing; §3.3 (a name found nowhere is
     `E2102`) and §1 (no further finding after an error) decide it.

334. **`it` and keys, three readings fixed (TYPES.md §3.4, §4.1, §13.2).** `it` outside a `where`
     is `E2109` in every position, keys and callees included, never the symbolic key `"it"`;
     inside one it is found after §3.3's steps 2–6. A parenthesised string literal is a literal
     in a union (`String | ("a")`); a refined literal is a type (`E3028`). A name in scope whose
     type is not the key type, as a map-literal key against static keys, is `E3027` (318), not
     `E2102`; its message, for a key type with no string form (an enum, a union), says to write a
     member of it. Inside a predicate `it` is its value in every position, §4.1 step 1 included;
     outside, step 1 may find a member or static key named `it`. In a union, any later alternative
     that is not a (parenthesised) string literal is a type (`E3028`): `"x"?`, `["x"]`.
     Reason: the reviews of the A1 fix (2026-10-07) found each silently wrong or cryptic.

335. **Go `types` mode is built (CODEGEN.md §2.2, §5.13; amends 320).** `emit go { mode: types }`
     emits the read-only types, enums, constants, string table ids, make hooks and translated
     functions, and one public decoder `Decode<X>(raw []byte) (*X, error)` per public record and
     variant, with §5.13's rules (source decode rules of WIRE.md, unknown keys ignored, no
     `$schema`, the JSON path of the first failure, never a partly filled value). It is no longer
     `E8019 unbuilt`; Go `embedded` and C++ `embedded` still are. A service reads a `@text` JSON
     file through the decoder of the fn's result record (`@text` fns stay files, not API, 300).
     Reason: Sovereign's Go services read the files the game reads through generated Go
     (handoff 2026-10-08-sovereign-go-types-mode; log-2026-10-08).

336. **An optional `@text` result is a maybe-file (CODEGEN.md §2.9; ERRORS.md E8021; amends 308).**
     A `@text` fn whose result type is optional (`String?` included) writes no file when it
     returns `none`, and the file is not listed in `canon.outputs`; a value is written as the
     inner type's would be (`String?` verbatim, any other `T?` as JSON of `T`). `String?` is no
     longer `E8021 position`. A text file the package's previous `canon.outputs` lists and this
     build does not write (a `none` result, a renamed or removed `@text` fn or `emit text`) is removed: ownership
     proves Canon wrote it, so removing it is as safe as overwriting it. The removal is reported
     like the `.canon-text` migration's (a `written` output with empty content, `stale` under
     `--check`, part of the all-or-nothing write); a copy under an absent root stays listed and is
     kept; nothing unlisted is ever touched. A listed path is removed only where a text file could
     be: the own-directory marker, never a run input, a portable `@text` name, no output of any
     emit or listing of another package, no canon marker or `$schema` in its first bytes; a
     case-only rename removes the old name only on a case-sensitive file system (review, log).
     Proof of authorship (amends 326): each `canon.outputs` line is `<sha256 of the bytes>  <path>`
     (the `sha256sum` layout), and a stale path is removed only when its current bytes still hash
     to its line's value, so a hand-written or hand-edited file is never removed; a line without a
     hash (a list from 0.1.2) never removes. Ownership for overwriting stays by path. Louis's call (log-2026-10-08). Reason: a file gated by a feature flag
     (Sovereign's `Sys_*.h`) had no way out but writing `null` (handoff
     2026-10-08-sovereign-port-followups item 1).
     Settled (2026-10-13, v0.1.6): a build writes the package's `canon.outputs` first, as the new
     list plus the previous list's lines it may still remove (with their hashes), then the other
     outputs and locks, then the removals, then the final list; so a build killed at any point
     leaves every file it renamed in listed (owned, rewritten next time) and every stale file
     still removable, and the next plain build recovers with no `--adopt`.

337. **An Undo keeps a literal's spelling (API.md §8.7 E22; amends 257, 273; amended by 785, 789).** When an edit
     replaces or removes a value written in source as one literal token (a number, string, bool,
     duration or enum member), the Undo op that restores it carries that token's source text, so
     `1.0` comes back `1.0`, not the canonical `1`. Its write side: a `Source`'s number and
     string tokens are written as spelled (FORMATTER.md §10 keeps them), a Duration in its
     canonical text (M7); so `canon edit` with `"source": "0x1F"` writes `0x1F`. Scalars keep their
     spelling at any depth; only a value that is itself a literal token at its position does: a
     value reached through a name, or computed from a literal (an index, a match arm), is restored
     canonically, and so is the key of a removed map entry (an `AddEntry` path key is a value, E25). Everything
     else in E22 is unchanged: an Undo restores values, not comments or layout. Reason: a commit then its undo
     left a source diff (handoff 2026-10-08-sovereign-port-followups item 5).

338. **Maps have `union` (STDLIB.md §6).** `a.union(b)` is `a`'s entries, then the entries of `b`
     whose key is not in `a`, in `b` order, cost n + len(b): the list `union`'s meaning (§4.2), so
     the first map wins and `b.union(a)` is the last-wins merge. One method, no option. Like every
     collection method it runs at build time only (CONFORMANCE.md §2.2, `E9001` in a translated
     fn). On a map whose type mentions a key binder (a dependent map `{x in c: T(x)}`, its static view,
     or a map holding one), `union` is `E3804` (TYPES.md §11.4), as indexing is. More generally, a
     literal typed against a dependent value's static view (`P(*)`, or a record applied to a
     binder) outside a dependent field, its list, or a declaration of the dependent type is
     `E3804` (op "a literal"): it crashed `canon check` before, in `==`, lists, `if` branches. To
     merge two dependent maps today, write the merged map into the declared field, or fill a
     `var` of the declared type with `m[k] = v`. Maps keyed by
     a dependent key type keep `union`. Keeping the dependent type through static typing, so a
     literal could be checked per key, is owed for v0.2 (two reviews found the partial reading
     unsound, log-2026-10-08).
     Reason: merging N maps first-wins needed a `var` loop or `groupBy` and `[0]` (Sovereign's
     ui.servernames, handoff 2026-10-08-sovereign-port-followups item 2).
     [amended by 408]

339. **Open enums in Go `types` mode (CODEGEN.md §2.1, §5.2, §5.13; ERRORS.md E8009, E8019).**
     `emit go { mode: types, open: [Dst, ItemId] }`. `open` is a `go` option: a non-empty list of
     bare words, each the name of a public enum the package declares, listed once. On another
     target it is an unknown option (`E8003`); on a `go` emit in another mode `E8009` `openMode`;
     a name that is not a public enum of the package `E8009` `open`; a name listed twice `E8009`
     `openTwice`; an empty list `E8009` `openEmpty`; an `ordered` enum `E8009` `openOrdered` (a
     string type would compare wrongly). An opened enum is emitted as `type E string` holding the
     wire value: one constant per member, retired ones included (`EFoo E = "wire"`), `Wire()
     string`, `String() string` (the Canon name of a known member, else the wire), `Known() bool`,
     `ParseE(wire string) (E, bool)` (the member and `true`, or `E(wire)` and `false`) and
     `EMembers() iter.Seq[E]`; with `@codes`, `Code() (uintN, bool)` and `EFromCode(code) (E,
     bool)`. A decoder reads a field, element or map key of an opened enum from any JSON string
     and keeps it as is (a wrong JSON kind still fails); an unknown member that decides a
     dependent type still fails, since no branch is known. Another package's `go` emit that
     references an opened enum must be in `types` mode too: `E8019` `mode` with `OpenEnum` and
     `WayOpenEnum` otherwise. C++ and TypeScript decoders stay closed (owed if asked). Reason:
     Sovereign's monitoring hot-reloads live data that ships before the service; a new member
     made the whole file undecodable, while unknown keys were already ignored (handoff
     2026-10-08-sovereign-go-open-ids-consumer-roots item 1). Per enum, not `open: all`: an
     agent cannot drop enum safety project-wide by one word (orchestrator).
     Settled while building (2026-10-09): an `open` that is not a list of words is `E8009` `kind`
     with `EnumNames`; a numeric wire (`@json(codes)`, a bits mask) has no string to keep, so an
     unknown code or bit still fails; `ir.Emit` gains `Open []string` (additive, IMPLEMENTATION-PLAN
     §4.5 review rule, approved by the orchestrator); a literal union over an opened enum's
     members stays closed (it names its members).

340. **A `types`-mode decoder for a `@text` result that is not a record (CODEGEN.md §5.13).** In Go
     `types` mode, each public `@text` export fn whose result (its non-optional type, for a
     maybe-file) is a map, a list or a keyed list gets `func Decode<Fn>File(raw []byte) (<T>,
     error)`, `<Fn>` the fn's generated UpperCamel name and `<T>` the Go type of its result, with
     every rule of §5.13 (byte rules, the JSON path of the first failure, no partial value). A
     name it meets is `E8005` as usual. A result holding a type with no public Go type (a local
     record) gets no decoder, as a private record gets none, and so does a result no Go reader can
     hold (optional list elements or map values, a table, a case, a dependent value, a ref union):
     never a refusal, since the fn itself is valid. A decoder's error names `<Fn>File`. A package
     reached only through a decoded result is imported for it (and never counts as a use for
     `E8004`); when the owner's Go emit is in `data` mode, a class holding a ref may get no decoder
     where the owner's plan would allow one (the importer cannot see the owner's values; owed). C++ and
     TypeScript: owed if asked. Reason: a top-level
     `{TextId: TextEntry}` file had no public decoder (handoff item 3).
     [amended by 407]

341. **An output is never an input of its own build (CODEGEN.md §2.4; WIRE.md §2.2; ERRORS.md
     E8026).** A file that a `load` of the project reads (`load`, `load.text`, `load.defines`, a
     `load.dir` or glob match) and that an emit of the same build writes (any target, any copy,
     an output skipped under an absent optional root or a consumer root included) is `E8026` at
     the load, naming the path and the emit. Paths are compared by real path where the disk has
     them, lexically otherwise. `canon check` reports it as `canon build` does. Reason: a `@text`
     fn copying a hand-written file over itself made Canon "own" an unvalidated file (handoff
     item 4b); an output fed back into its own build is stale by one build anyway.
     [amended by 451]

342. **A build never writes through a symbolic link (CODEGEN.md §2.4; API.md §2.2; ERRORS.md
     E8027; amends API.md §2.2's "the link's target is written" for builds).** Before anything is
     written, no component of an output path below its owning root's directory (the project
     directory for an output inside the project), the file itself included, may be a symbolic
     link; the root's own directory and what is above it may. A violation is `E8027` naming the
     output and the link, and nothing is written; `build --check` reports it too, and removing a
     stale owned file follows the same rule. Edits already never traverse a link (API.md N11).
     Reason: a committed symlinked directory let `canon build` write outside the project (handoff
     item 4c).
     Settled while building (2026-10-09): an output inside the project is judged from the project
     directory even when its root lies inside the project (a committed link there is the escape);
     a link name matches whatever its letter case (case-insensitive disks); a Windows junction or
     other reparse point is a link; a component that cannot be listed or inspected refuses the
     build (fail closed, the I/O error reported). The lock's own writes are not outputs.

343. **Consumer-built roots (SPEC §3.1; GRAMMAR.md §7.1; CLI.md §3.4; API.md B1; CODEGEN.md §2.4,
     §2.9; ERRORS.md E1009, E8009, E8028).** `project.canon` takes `consumer_roots: [admin]`
     (default `[]`); a name that is not a declared root or is listed twice is `E1009`
     `consumerRoot`/`consumerDuplicate`. A consumer root is optional too (never `E1013`; a load
     under it follows 332). Its outputs (judged by location, as §2.4 does) are generated and
     validated by `check` as always, but `canon build` never writes them, `build --check` never
     compares them (no `E8023`, no `W8024`), and `canon.outputs` does not list them. A `text` emit
     copy under a consumer root is `E8009` `outConsumer` (a text file is owned only through
     `canon.outputs`). `canon build --only-root <name>` (`BuildOptions.OnlyRoot`) names a consumer
     root (a usage error otherwise, exit 2; with `--adopt` too) and writes exactly the outputs
     under it, with §2.4's ownership rules, and nothing else: no other root, no `canon.lock`, no
     `canon.outputs`, no cache; with `--check` it compares that root only. A project that does not
     check writes nothing (exit 1). When the build would change `canon.lock` or a `canon.outputs`,
     `--only-root` is `E8028` and writes nothing: the project is read-only to it. Reason: services
     generate their Go at their own build (Louis, 2026-10-08); the gate needed scratch folders
     and services a "nonexistent root" trick (handoff item 2).
     Settled while building (2026-10-09): `consumer_roots` that is not a list is `E1006`
     `consumerRoots`; `--only-root` creates the named root's own directory when its parent exists
     (the consumer named it; its generated directory is git-ignored); E8028 holds under `--check`
     too; a root may be both optional and consumer. Review (same day): "under a consumer root" is
     judged by the roots' declared places (`project.canon`), never this machine's, so
     `canon.outputs` stays the same bytes everywhere (108); a plain build never removes a file
     under a consumer root either; `--only-root` whose root is absent and cannot be created (its
     parent missing) is `E1013`, never a silent success; an empty `--only-root` is a usage error.
     Journal recovery at `Open` (API.md N11) is unchanged: a checkout has no journal.
     An output `--only-root` keeps (declared under the root) whose path this machine places outside
     the named root's directory (a nested root placed elsewhere) is `E8028` `outside`, nothing
     written.

344. **Overlays take a context (API.md S11, S9, §3.4; settles the gap 285 kept; breaking, under
     IMPLEMENTATION-PLAN §4's review rule).** `SetOverlay(ctx context.Context, file string,
     content []byte) error` and `ClearOverlay(ctx context.Context, file string) error`. As writers
     (S9) they wait for the write lock only until `ctx` is done, then return `ctx.Err()` with the
     overlays unchanged; an applied overlay is published whole (S10). S11's "every method" excepts
     `Root`, `Close` and `Revision`, which never wait for the write lock. No ctx-less twin (one
     spelling). It ships in 0.1.6 although API.md §1.2 promises breaks in minor releases only: no
     caller outside this repository uses either method (searched 2026-10-12: the language server
     already called the workspace's ctx-taking writers), and the release notes name the break.
     Reason: an overlay waited, uncancellable, behind an `Edit` or a writing `Build`.

345. **A per-call language for `Value` and `Edit` (API.md §4.1, §5.2 R6a, §8.1, §8.8; extends
     313 and 281; additive, under IMPLEMENTATION-PLAN §4's review rule).** `func (p *Project)
     ValueWith(ctx context.Context, r ValueRequest) (*Value, error)` with `ValueRequest{Path, Lang
     string}`; `Value(ctx, path)` is `ValueWith` with no `Lang`. `Edit` gains `Lang string` (JSON
     `lang`, omitted when empty). `""` means `Options.Lang`. The language applies to the findings
     an `ErrNoValue` wraps (R6), from the value and from every `Child` of it (R4), to
     `EditResult.Findings`, a `*RejectedError`'s findings and `EditResult.Eval`. As in R3a only
     named-check messages are rendered again from the kept analysis: the finding set, the counts and
     every refusal are unchanged, nothing is kept per language and nothing echoes it. R6's findings
     follow the call's language (or `Options.Lang`) whichever source explains them, an `Edit`
     op's `ErrNoValue` refusal (E19) and an `Evaluate` draft's refusal (281) included; a cause
     evaluation's findings now pass through the localiser too, a forward guarantee, since no
     named-check finding can poison a root today (EVALUATION §7.1; I18N K8). Localising never
     reorders R6's findings: the cause stays first. `Refs`,
     `ViewModel` (text keys), `Build`, `Test` and `LockCheck` stay on `Options.Lang`. Reason: an
     editor showing several languages opened one project per language, about 2 GB and 10 s each on
     a large project, only to translate messages (config-studio findings 2026-10-09 §4).

346. **Placed roots in `ProjectInfo` (API.md §5.5; VIEWMODEL.md §12.9; completes the mechanism
     191 and 332 deferred; additive, under IMPLEMENTATION-PLAN §4's review rule).**
     `ProjectInfo.Roots []RootInfo`, every declared root sorted by name, `RootInfo{Name, Dir
     string; Absent bool}`: `Dir` is the root's directory on this machine as the snapshot places
     it (`Options.Roots` over `project.local.canon` over `project.canon`), an FS name (§2.2), not
     resolved through links; `Absent` is true for an optional or consumer root this machine lacks
     (332, 343), whose `Dir` still says where it is expected. The view model is unchanged (108): an
     editor reads `assets` key `@name/rest` at `Dir/rest`. Canon never reads an asset for the
     caller and adds no `AssetFile` (a file picker needs the directory anyway); a name not taken
     from a checked value follows TYPES.md §13.4's path rule, and a reader serving files off the
     machine bounds links as WIRE.md §6.5 does. Additive, except that `ProjectInfo`, now holding
     a slice, is no longer comparable with `==` nor usable as a map key (named in the release
     notes). Reason: an editor could not preview the assets of
     a relocated root without re-implementing root placement (config-studio findings 2026-10-09
     §2).

347. **A copy never uses another consumer root's copy (CODEGEN.md §2.8; ERRORS.md E8004
     `consumerCopy`; extends 229 and 343).** A copy of package P owned by R uses, for each imported
     Q, Q's copy owned by R, or Q's only copy when that copy is under no consumer root other than
     R; otherwise `E8004` (`noCopy` when Q has several copies and none under R, `consumerCopy` when
     Q's only copy lies under another consumer root), in every code target, whether or not P has
     several copies. A package reached only through a decoded `@text` result (340) whose only copy
     is such gives that result no decoder (never a finding). Not judged by Go module graphs, and
     not refused when Q's only copy is under an ordinary root: a shared library root is
     legitimate. Reason: a consumer root is written only by its own `--only-root` build (343), so a
     copy importing another consumer root's copy imports code no build of it writes (handoff
     2026-10-08-sovereign-go-open-ids-consumer-roots §4, "cross-root import trap").
     Settled while building (2026-10-13): "under a consumer root" is the closest consumer root
     above the copy's directory, as `canon build` partitions the outputs (343): an ordinary root
     nested inside a consumer root is built with it.

348. **`data` and `types` mode share one string id type per name (CODEGEN.md §5.3; ERRORS.md
     E8005 `both`).** In `data` and `types` mode a table's id type is its key string (Go `type XID
     string`, TS `type XId = string`, C++ `std::string`), so tables of one package whose id types
     are named alike (two tables of one record, or of a record and another package's record named
     alike) share one declaration and are never `E8005`. In `baked` and `embedded` mode each id
     type enumerates its own table's keys and the pair stays `E8005` `idType` ("hold one of them in
     a keyed list"). No generated name changes: only programs refused today start compiling.
     Naming the id type after the table on a collision was refused: adding a second table would
     rename the first one's type. E8005 `both` now names its way out too, a `@<target>(name:)`
     override on one item (§3.5); `reached` and `idType` already had theirs (ERRORS.md, since
     2026-10-05), so F3's "E8005 names its way out" is closed by this text. Reason: a package
     holding two tables of one record could not emit types (website H-14 #4; Sovereign's port,
     several `table Constant` lets).
     [amended by 619]

349. **A value code needs at compile time is a `const` (CODEGEN.md §2.2; SPEC §4.1).** `types`
     mode writes no `let` value (§2.2); a number a reader needs in code is declared `const`, and a
     table entry that also carries it reads the const (the reverse is impossible: a const reads no
     `let`). Clarification, no change: a finding would be wrong, since a types emit beside unemitted
     lets is the normal case, and a types-mode decoder for table values stays out (340). Reason:
     the 2026-10-08 port noted a table-held constant missing from types-mode Go.

350. **A dependent value decided through a ref is generated (CODEGEN.md §5.6; ERRORS.md
     `DependentType`, `WayDependentType`; amends 320 and 307's refusal).** When a dependent field's
     discriminant path crosses a `ref`, its branch is a build-time function of the ref's key:
     generated code holds a private key→branch table computed from the build's values (the rest
     of the path and the `match`; a `none` met on the path selects the `Never` branch, 307), and a
     loader reads the key and looks the branch up; baked code writes the branch the evaluator
     decided. A key the table lacks refuses the value with the loader text `no branch for this
     value`, as an unknown member does (339). Every decoding mode (`data`, `types`, `embedded`)
     and every code target (Go, C++, TypeScript), so `check` stays uniform; the table is computed
     once in `ir`. Still `E8019` `DependentType`: a record parameter, an optional discriminant of
     the record itself, a ref into a `@reload` value (a reload may add keys the binary's table
     lacks), and a ref into a table field of an enclosing record (its targets differ per
     instance, so no build-time table exists). The table holds, per key, a discriminant value that
     selects the branch, so every target reuses its existing branch-taking reader. Resolving through the loaded target at run time was refused: it changes host and
     loader APIs and cannot work in `types` mode, which holds no values. Reason: a file keying its
     payload by a looked-up kind could not be decoded in any target (website H-14 #4; handoff
     2026-10-08 §4).
     [amended by 636]

351. **Unique staging names (API.md §2.2, N10; CLI.md §3.4, §3.6; CODEGEN.md §2.9; amends 230).**
     Every file a run of `canon build` or `canon fmt` writes or sets aside is staged under
     `.<base>.<token>.canon-tmp`, `<token>` 13 base32 characters drawn once per run (one token per
     run, so a run's leftovers are one set); an edit stages under `.<base>.<j>.canon-edit`, `<j>`
     the first 16 hex characters of its journal's name, so `Recover` derives its stages from the
     journal alone (the journal format is unchanged; recovery also clears the 0.1.5 fixed names).
     A writer still first removes whatever entry sits at its staging name (ADR-0010). A build
     sweeps a set-aside leftover of any token, or of the 0.1.5 fixed name, under the same marker or
     hash test as before. Reason: two builds of one package shared `.<base>.canon-tmp`; one's
     rename consumed the other's stage and its rollback deleted the outputs the first had written
     (2026-10-12 repro: 80 of 80 concurrent first builds lost both outputs).
     [amended by 445]

352. **An advisory writer lock per package (API.md S9, N9; CLI.md §3.4, §3.6, §3.15).** `canon
     build` takes `.canon/writers/<package>` exclusively for each selected package and shared for
     each other loaded package; `canon fmt` exclusively for each package it rewrites; an edit (API
     `Edit`, `canon edit`, `canon rename`) exclusively for the package of each file it writes,
     created packages included. Locks are taken in name order, all or none, so writers never
     deadlock; they are released by the operating system when the process ends (`flock` on Unix,
     `CreateFile` share modes on Windows; standard library only, no new dependency), so a lock is
     never stale; the files hold one informational line (`host pid`) and are never deleted (an
     unlink races a waiter). A writer waits, honouring its context (polling about every 100 ms,
     never stuck in a system call), and the CLI says once on standard error whom it waits for; no
     timeout and no knob (319, 327). Under the locks a build re-reads its sources' hashes (a
     difference redoes the run once, then is a stale error) and an edit runs N9: an edit plans
     first, then takes the locks of the packages its final change set writes (created ones
     included) and runs N9 under them, so a writer that ran meanwhile makes it `*StaleError`. `build --check`, `fmt --check`, `--only-root` (which writes no project file, 343),
     `check`, `test` and every reader take none. The in-process write lock (S9) is kept. On a
     platform with neither primitive the lock is skipped (advisory). An unwritable `.canon/`
     refuses the write (an I/O error, fail closed). Reason: several agents write one project;
     351 stops the corruption, the lock stops lost updates.
     Settled while building (2026-10-13): a lock file is `.canon/writers/pkg.<package>`, so no
     package name maps to a Windows device name; the locks are taken after analysis and before
     emit, and every read that judges a write happens under them; the build re-reads, through
     the snapshot's own view (overlays included), the project files, the loaded packages'
     sources, the `canon.lock` places above them and the loaded data files; a change redoes the
     run once, then is `*StaleError` (wraps `ErrStale`) naming the files, as N9 is for edits;
     `canon fmt` that finds a file it will change changed since it read it writes nothing and
     fails (exit 2); a project opened on an embedder's own file system (`Options.FS`) takes no
     lock (the lock guards the OS file system only). Review (same day): the re-read covers the
     directory listings and glob matches the run used too (a new data file matching a `load`
     glob, a new source in a loaded package); `canon fmt` locks a JSON source's reading packages
     and nothing for `project.canon`, `project.local.canon` or a package-less file; under its
     exclusive locks a build removes the stages a dead run left (`.<base>.<token>.canon-tmp`)
     beside outputs only the locked packages write, leaving one beside a runtime file an unlocked
     package's emit also writes (its build may be live).
     [amended by 375]

353. **A file with no package line counts against its own directory (CLI.md §2.2; amends
     140).** Its findings go to the bag of the package its directory names (`a/b` → `a.b`),
     whether or not that package exists; a file at the project root goes to a root bag. Such a bag
     is reported by every command that selects all packages and by a selector that would select
     that name (`a.b`, `a...`, `./a/b`, the file's path), which no longer fails as an unknown
     package; it counts as no package in `Summary.Packages`, and no other package-scoped command
     sees it. The project's own bag keeps `project.canon`'s and `project.local.canon`'s findings,
     `E1012` and the `E7003` override. A stray file that has a `package` line already goes to its
     own package (unchanged). Reason: one stray file made `canon check a` fail for every package of
     the project, and the file itself could not be selected (2026-10-12 repro).
     Settled while building (2026-10-12): a root-level orphan's findings carry `Package` `"."`; a
     directory holding a package and package-less files, selected as `./b`, selects both (never
     `ErrMixedDirectory`: an orphan is no declared package); an edit's re-check sees no orphan
     bag; `canon test` counts a selected orphan bag among its static errors. Review (same day):
     a package-less file in an existing package's directory is selected by its own path too;
     `.` and `./` select the root directory's package-less files, a bare `...` stays an unknown
     package; every command taking selectors (`fmt` included) accepts these; an orphan bag's
     findings sort among packages by the bag's name (F2). 354: a library
     embedding canon at a release tag reports that tag as its compiler version.

354. **An exact compiler pin (GRAMMAR.md §7.1; CLI.md §3.14; ERRORS.md E1006 `compiler`, E1015,
     W1016; amends 276).** `project.canon` takes `compiler: "X.Y.Z[-suffix]"`, optional (absent:
     no pin), never in `project.local.canon` (`E1014`); not a string of that form is `E1006`
     `compiler`. A separate key: `canon:` stays the language version (`E1010`, `E1001`). A compiler
     whose version differs is `E1015` in the project's own bag, reported by every command that
     opens the project (`Open` still succeeds, unlike `E1001`, so an editor shows why). The
     compiler version is the link-time one (`make dist`), else the module version of a `go
     install` at a release tag, else `dev`, never a made-up `0.1.0`; a `dev` compiler against a
     pin gives `W1016` instead, so the compiler's own developers can work in pinned projects.
     `canon version` prints `dev` for such a build; the build manifest uses the same string.
     Reason: agents with different `canon` binaries rewrite each other's outputs; a pin makes the
     mismatch a finding. A local build reported itself as 0.1.0 (2026-10-12).

355. **`canon check` reports `E8152` (CODEGEN.md §2.1; WIRE.md §8.1; EVALUATION.md §1; extends 37
     and 320).** Two outputs with one path (letter case aside) and an output on a `canon.lock` or
     `canon.outputs` path are found after stage E from the placed emits of the selected packages,
     every target whatever `--target`, without the output file system: only emits sharing a
     directory (Go's `<out>/rt` counted), or writing where a package keeps its `canon.lock` or
     `canon.outputs`, are generated for their file names, and only in a run without error.
     `check` and `build` report it alike; only `E8001` waits for the write. Reason: `check` passed
     a project whose `build` refused it (2026-10-12 repro). *Refined (2026-10-13):* a `json` emit
     is planned for its names, never encoded, on every check and edit re-check (also for E8026's
     overlap test, 341); encoding a whole data document per keystroke doubled edit latency.

356. **A generated file no emit writes (CODEGEN.md §2.4; CLI.md §3.4; ERRORS.md E8029, W8030).**
     In each directory an emit of the selected packages writes into (not recursive), a regular,
     non-hidden file carrying a §2.4 marker (a `.json`'s `$schema` included) that no emit of the
     build writes, whose marker names a selected package or no package of the project (a runtime
     file: when no emit writes into that directory), is `E8029` under `build --check` and `W8030`
     in a plain build, as `E8023`/`W8024` pair (332). Canon never deletes it: a marker is
     forgeable, and 336 removes only what `canon.outputs` hashes. Text files carry no marker and
     stay 336's. Reason: a stale `*.gen.go` left by a renamed package, or a planted one, passed a
     consumer's gate (Sovereign security-gate H8).
     Settled while building (2026-10-13): "written by an emit" is judged against every emit of
     the project that writes into the directory, whatever the selection (a JSON file's
     `$schema` names its type's package, not its writer's); a runtime file is a stray when no
     file of the build lands in its directory; consumer and absent roots' directories are
     skipped by a plain build, and `--only-root R` examines R's only; a run with errors reports
     no stray (file names cannot be generated); an unselected package whose emits may write into
     a candidate's directory is analysed once for its file names, and if it has errors no stray
     is reported in the directories it reaches (no false positive; a full `build --check`
     selects every package).
     [amended by 569]

357. **A case-only rename of a text file (CODEGEN.md §2.9; amends 326, 336).** On a file system
     where the declared name and a listed name differing only in case are one file (the
     directory lists only the old spelling), the package's `canon.outputs` line for the old
     spelling grants ownership of the new, and the build gives the file its declared spelling even
     when its bytes are unchanged (set aside under the run's staging name, then the new file
     renamed in); `--check` reports the old spelling as stale. On a case-sensitive file system
     nothing changes. Reason: renaming `@text("S.sql")` to `"s.sql"` with new content was `E8001`
     on macOS and Windows, and with the same content left the old spelling on disk (owed by 326,
     log-2026-10-08).
     [amended by 377]

358. **Hex, width and padding in format specs (STDLIB.md §9.5; GRAMMAR.md §2.6; SPEC §2;
     ERRORS.md E1101, E4503).** A spec is `[+][0][W][,][.N][x|X]`: `W` a width 1–99, `0` zero
     padding (only before a width), `x`/`X` lower- or uppercase hexadecimal of an `Int`, with no
     prefix (`"0x{n:08x}"`: the prefix is template text). `x` with `,` or `.N`, `0` with `,`, a
     `0` with no width and a width of 0 are `E1101` (static, in the lexer); `x` on a `Float` is
     `E4503`. Steps: the digits (hex magnitude, or §9.5's `.N`/canonical form), `,`, the sign (`-`,
     or `+` with `+`), then padding to `W` bytes, the sign counted: zeros after the sign with `0`,
     else spaces on the left. A negative hex value is `-` and its magnitude (`{-255:x}` is `-ff`),
     never a two's complement. No `#`, no alignment, no width on strings: one form. The syntax
     node `FormatSpec` gains `Zero`, `Width` and `Hex` (additive, IMPLEMENTATION-PLAN §4 review
     rule). Reason: any text emit writing ids or masks (a define header, a hex table) needed a
     hand-written hex writer per project (handoff 2026-10-12 F18).

359. **Sequences have `duplicates` (STDLIB.md §4.2, §1.3).** `xs.duplicates() -> [T]` on any
     sequence of an `Eq` type: the elements occurring more than once, each listed once as its
     first occurrence, in first-seen order (`unique`'s order: `[a, b, b, a]` gives `[a, b]`), so
     `xs.duplicates()` is `xs.unique()` without the singletons. Typed as `unique` is (a builtin's
     `T` binds from its receiver; SPEC §22's "no generics" is about user code). Cost n plus
     §1.3's equality pairs. One method, no option. Reason: a check naming repeated keys needed a
     loop per element type, and `groupBy` takes `Key` types only (F18).

360. **An inline variant is always read from its tag (WIRE.md §5.4, §5.6).** An `@json(inline)`
     field has no key, so §5.4's "key absent" never applies to it: decoding reads the tag from the
     parent, and a missing tag is `E7112`, default or not. Its default serves Canon literals only;
     `emit json` always writes the tag. `load`, the Go, C++ and TypeScript decoders already do
     this; a `types`-mode C++ default holding a variant stays `E8019`. "Tag absent means the
     default" was refused: it needs an ambiguity rule for a case key present without its tag and
     loosens the strictest reading (25-27). Reason: WIRE §5.4 was silent (log-2026-10-08).
     [amended by 386]

361. **Every generated decoder that reads text refuses a repeated key (CODEGEN.md §5.13, §7.5;
     WIRE.md §3.2).** C++ `types` mode adds `static std::optional<T> T::Parse(std::string_view
     text, std::string& error)` beside `Decode`: WIRE §3.1/§3.2's byte rules (UTF-8 and BOM, a
     repeated key, depth 512) through `canon::json::ParseTextFile`, then the decode, keeping file
     order. A repeated key fails with `duplicate key` at its path in every runtime (Go's types
     decoders said "repeated key"; aligned). `Decode(const nlohmann::json&)` and TypeScript
     `decode<T>(json)` take an already-parsed value and cannot see a repeated key (the parser kept
     the last): `Parse`/`parse<T>` are the exact forms. Go decoders and every `data` loader already
     refused. Reason: `load` refuses a repeated key (`E7104`) while a C++ runtime took the last
     (log-2026-10-08).
     Review (2026-10-12): every failure of a `types`-mode decoder, a byte rule's included, names
     a `$`-rooted path, and a syntax error its 0-based byte offset (`invalid JSON at byte N`), in
     Go, C++ and TypeScript alike (C++ `StrictCheck` gave `a.b`, TS `offset N`); `data` loaders
     are unchanged. `Parse` is a reserved member name of every C++ class in the name plan, as
     `Decode` is (`E8005`).

362. **Open enums in C++ and TypeScript `types` mode (CODEGEN.md §2.1, §5.2; ERRORS.md E8009,
     E8019 `OpenEnum`; extends 339).** `open` is an option of the `go`, `cpp` and `ts` emits, each
     emit's own list, and every rule of 339 holds per target: `types` mode only and the `E8009`
     variants (which now name the target); numeric wires, literal unions and a dependent type's
     discriminant stay closed; another package's emit of the same target that references an enum
     this target opens is `E8019` `OpenEnum` unless in `types` mode. C++: an opened enum is a class
     holding its wire (`explicit E(std::string)`, empty by default), one `static const E` per
     member, retired ones included, spelled as the closed enumerators (`E::m`); `==`, `!=` and `<`
     by wire bytes (a lookup order, not declaration order); `std::hash<E>`; `k<E>Members` `const`;
     free functions `ToWire`, `ToName` (the Canon name of a known member, else the wire),
     `IsKnown`, `<E>FromWire` (the known member or `nullopt`), with `@codes` `ToCode`
     (`std::optional`) and `<E>FromCode`; an enumerator named like its enum or `wire_` is `E8005`;
     `LookupKey<K>` is `const K&` for a class key (`rt_v1`, additive). TypeScript: `<E>Known` is the
     closed union and `E = <E>Known | (string & {})` (no brand: decoders build values, and a brand
     would need a cast helper at every construction); `<E>Members`, `<E>Names`, `<E>Index`,
     `<E>Codes` are keyed by `<E>Known`; `is<E>Known(v)` and `<e>Name(v)` are added. `ir.Emit.Open`
     serves the three targets (comment only). Reason: parity owed by 339 (F14); a C++ or TS
     consumer of live data meets the same new members a Go one does.

363. **C++ and TypeScript decoders of a `@text` result that is not a record; owner hooks read from
     the owner's plan (CODEGEN.md §5.13, §5.14, §7.5, §8.1; extends 340).** In `types` mode, each
     `@text` fn that gets Go's `Decode<Fn>File` (340) gets, in C++, `std::optional<T>
     Decode<Fn>File(std::string_view text, std::string& error)` in the package namespace, and in
     TypeScript `decode<Fn>File(json: unknown): T` and `parse<Fn>File(text: string): T`, with 340's
     rules (the same readable results for every target, never a refusal, `E8005` on a name it
     meets, imports that are no `E8004` use, errors naming `<Fn>File`). The C++ decoder parses the
     text itself (`ParseTextFile`, 361), so a map keeps file order; a map inside a record stays
     `E8019` `MapField` in C++ `types` mode and such a result gets no decoder. `ir.Emit` gains
     `NoHook []string` (additive, IMPLEMENTATION-PLAN §4.5 review rule): the records and cases
     (`V.Case`) whose make hook a `data`-mode `go` or `cpp` emit does not write, filled by stage E
     from the owner's own plan and copied by `CopyOf`; an importer decides "the owner writes this
     hook" from it, so a decoded result is denied a decoder exactly when the owner writes no hook
     (340's owed note closed). Reason: parity owed by 340 (F14); the conservative reading denied a
     decoder to records held by another value.
     [amended by 384, 407]

364. **What the error type silences inside a literal in error (TYPES.md §1; ERRORS.md E3305,
     E3002, E3320).** The items of a literal in error (`E3305`, `E3002`) and a misplaced item
     (`E3320`) are checked against the error type, so a nested literal no longer repeats its outer
     literal's finding. They report nothing that depends on the missing expected type (a bare name
     or symbol that could be a member or a key, an empty or `none` literal, a lambda), and
     everything that would be reported under any expected type (a call, a field access, a nested
     typed literal, an unknown name as an operand of a comparison or an arithmetic operator);
     nothing else is silenced (log-2026-09-28 "cascade scope"). Call arguments of a receiver in
     error stay checked alone (338's `argsInError` was reverted for hiding independent errors).
     Reason: `E3305` was reported twice on an untyped map literal nested in an `if`, a list or an
     `in`-list, and the same repeat held for `E3002` and `E3320` (F7, log-2026-10-08).

365. **A translated function never takes or reads an opened enum (CODEGEN.md §5.2;
     CONFORMANCE.md §2.3; ERRORS.md E8019 `OpenEnumFn`, `WayOpenEnumFn`; extends 339, 362).** In a
     package whose `go`, `cpp` or `ts` emit opens an enum, a translated function whose parameter
     type holds that enum, or whose body reads a value of it from `self` (directly or inside what it
     reads), is `E8019` `OpenEnumFn` at stage E for that emit; the way out decides on the member's
     known check in hand-written code, or takes the enum out of `open`. A function that reads
     other fields of the same record is unaffected. Reason: a decoder keeps a member the build does
     not know, so an author's if-chain silently sends it to the last branch (pinned by a test,
     2026-10-12), and the evaluator, which never holds such a member, cannot prove any answer for
     it: conformance would no longer hold. A defined runtime failure was refused (a code the
     evaluator can never produce cannot be conformance-tested), and a wildcard rule is moot while
     `match` is outside the translated subset (CONFORMANCE §2.2); if `match` joins it, a `match`
     over an opened enum needs the same refusal.
     [amended by 520, 524]

366. **Edits write reserved-word members (API.md §8.2, V1, E26, M7; GRAMMAR.md LEX-08).** An edit
     writes an enum member or variant case named by a reserved word in every position: bare where
     the grammar reads it bare (a brace item's key, a table key, a map key, after a `.`), else
     qualified as the target file names the type (`T.if`, `v.T.if`, `alias.T.if`; layer and new
     entry files use the type's package), a typed literal as `Shape.while { … }`, and a ref to such
     a key as a string (`"if"`, SPEC §6.2). A `Source` accepts `T.n` and `p.T.n` (`p` the package's
     path or last segment; no import alias, a Source has no file scope) wherever the type is
     expected. A `Member`/`Case` lit named by a non-nameable reserved word has no Source text
     (`ErrNoText`). When the target file binds no name for the type's package, the qualified text
     is written and the re-check refuses it (`E2102`): an edit never adds an import. For a JSON
     source, an edit leaving a `@json(bits)` list with a member twice is a `ValueError` (no wire
     form, as for `pairs`). Reason: an edit of a reserved-word member, from the wire or source
     form, ended in an internal error, and a repeated bits member too (config-studio findings
     2026-10-09 §1; guide unit). Every refusal is a catalogue finding or a Go error, never an
     internal error.
     Review (2026-10-13): a Source accepts the qualified form wherever a member or case is
     expected, a dependent field's branch included, so every Undo an edit returns applies; a
     Source string literal names the key of a ref into an enum-keyed collection (`"if"`), as the
     printer writes it; an expression map key (`Word.check: 2`) stays an expression key when
     renamed (qualified). A dependent field's symbol is qualified through the branch the
     record's discriminant selects, computed as the decoder computes it, and a qualifier naming
     another branch's type is refused; when no branch can be computed, a non-nameable symbol is a
     `ValueError`. Known limit, logged: a layer file and a new entry file have no imports
     (GRAMMAR §5.2, N5), so another package's non-nameable member written there is `E2102`
     until layers can name members by their full path.
     [amended by 378]

367. **`asset()` arguments: syntax first (TYPES.md §13.4; GRAMMAR.md §5).** `asset(root, ext:
     [...])` takes a string literal root and a bracketed `ext` list by its grammar: anything else
     (a constant name, an expression, `ext: svg`) is `E1116`, and `E3704` covers the arguments that
     parse (an interpolated root, a bad load path, a missing or empty `ext`). A constant root was
     refused: the directories a package lists must be known from its sources (330), and widening
     the frozen `AssetType` node for a better code is not worth a §4.1 change. Reason: TYPES §13.4
     said "bad arguments are `E3704`" while the grammar made some of them syntax errors (guide
     unit, 2026-10-12).

368. **The language server holds a project while one of its files is open (CLI.md §4;
     IMPLEMENTATION-PLAN §8.4).** A project (one per `project.canon` above an opened file) lives
     while at least one of its files is open in the editor; its findings, unopened files included,
     are published and kept current meanwhile. When its last open file closes, the server releases
     the project (its snapshot, kept analysis, caches and memo) and publishes empty findings for
     every file it had reported; opening a file of it again opens it anew. After 5 s with no
     change following a pass, the server returns freed memory to the operating system once
     (`debug.FreeOSMemory`, reachable only through `canon lsp`). Keeping a closed project's disk
     findings published was refused: they go stale while agents edit the disk, and the project's
     memory was the leak. Measured (2026-10-12, synthetic 80 packages / 4,962 files / 690k lines):
     one project's live heap after hundreds of edits stays ≤ 1.05 × the first full check's, idle
     RSS ≤ 1.1 × (peaks ~1.8 × during a pass); visiting projects in turn holds one, not all
     (before: +673 MiB live per project visited). Reason: `canon lsp` grew from 13 MB to 6 GB
     over a working day (Scripts handoff 2026-10-12, F1).

369. **TypeScript lookups by a `@stable` field (CODEGEN.md §5.9, §8.2).** A `@stable` field `f` of
     a stable table's record (`@stable` lives only there, E6003; a keyed list of that record
     gets the lookups too) gives the TypeScript container a method `findBy` +
     UpperCamel(f) (the Canon field's name; a `@ts(name:)` override renames the row property,
     not the method, while Go and C++ name `FindBy<F>` after their own overrides), typed `(value: <f's TS type>) => Row | null`: an index built
     once by `canonTable(rows, keyOf, by)`, never a scan; a miss is `null`, a retired row is found.
     The data-mode `decode<V>`/`parse<V>` return the same container type. Two `@stable` fields
     whose methods share a name are `E8005` (the TS name plan declares them). A record with no
     `@stable` field generates the same code as before. Reason: CODEGEN §5.9 gave every target a
     `FindBy<F>` but TypeScript had none (guide review, 2026-10-12).

370. **TypeScript lists of composites are typed element by element (CODEGEN.md §8.1, §8.2).** A
     generated TypeScript array literal whose elements are object literals, tuples or arrays (a
     table's or keyed list's rows, a `table` field, a list of records or of lists, a map's entries,
     a ref branch table) is written `canonList<T>(($r) => [$r(e1), $r(e2), …])` with `T` the declared element type
     (`readonly [K, V]` for a map entry, `ReadonlyArray<X>` for a list): each element is checked against `T` on its own (excess
     properties and wrong types still fail), and the array's type is `T` instead of the union of
     every element's literal type. An empty one stays `[]`; a list of scalars is unchanged.
     Reason: tsc's subtype reduction over that union fails with TS2590 ("union type too complex")
     from about a thousand elements whose fields hold literal-union types: Resource's `ai`
     `moverTexts` (3,256 rows) and 3,000-entry lists and maps in every shape failed on tsc 5.9
     and 7 (v0.1.5 and v0.1.6 alike; website H-14 #6, 2026-10-13). A conformance file's
     vectors stay plain: it carries no helper block (CONFORMANCE.md §7.2) and its vectors are the
     package's own tests, never data tables.

371. **Trivia is read back, not stored (IMPLEMENTATION-PLAN §4.1; amends 73).** `syntax.Token` is
     `{Kind, Start, End}`; a token's leading and trailing trivia are the bytes between it and its
     neighbours, scanned on demand by `File.AppendLeading` and `File.AppendTrailing` with exactly
     73's split (doc comments, BOM, `NL` tokens included). Losslessness (FMT-01, API-03) is
     unchanged. Reason: the two stored slices were 48 of a token's 64 bytes and, with their
     backing arrays, about a quarter of the live heap on Sovereign's Resource project; peak RSS of
     `canon check` there fell from 2.66-2.85 GB to 2.20-2.31 GB, `build --check` from 2.87-3.29 GB
     to 2.35-2.49 GB (2026-10-14, three runs each). Approved by Louis as a frozen-contract change.

372. **Enum lookup by name: `E.named(s)` and `W3002` (STDLIB.md §3; TYPES.md §4.3; EVALUATION.md
     §12.1; ERRORS.md E2105, W3002).** `E.named(s)` is the member of enum `E` whose Canon name is
     `s`, retired members included, else `none`; one step whatever the enum's size. `named` joins
     `members` and `typeName` as reserved on enums. A `first`, `any` or `filter` over `E.members`
     whose predicate compares `.name` with a `String` independent of the member warns `W3002`,
     naming `E.named`. Reflection (`E.members`, `E.named`, `E.typeName`) always sees every member,
     in a constant folded before the enum's declaration too.
     Reason: Resource's `tidCode` scanned a 9,455-member enum per field per row, 55% of `check`'s
     allocation and a third of its time (log-2026-10-14); with no direct lookup the scan was the
     obvious code, and an agent writes it again. The warning makes the fast form the one found.

373. **Provenance is slim and shared (IMPLEMENTATION-PLAN §4.3).** `value.Prov` keeps its kind,
     span and the provenance it came through (`Via`) inline; its rarely set fields (JSON pointer,
     layer, call stack and frames left out) sit behind one pointer, nil in the common case. Values born
     at the same site with the same origin may share one `*Prov`; a `Prov` is never written after
     it is attached to a value. Every finding, `explain`, view model and output is byte-identical.
     Reason: one 112-byte `Prov` per value was 26% of the live heap and 3 GB of allocation on
     Resource (log-2026-10-14). Approved by Louis as a frozen-contract change.

374. **A refresh compares the change time and the file identity (API.md S1, W12).** A file or
     listed directory is read again when its stamp changed: size and modification time and, where
     `Stat`'s `Sys()` is the platform's `*syscall.Stat_t` (Linux, macOS, FreeBSD, NetBSD, OpenBSD,
     DragonFly, illumos, writelock's set; build-tagged, standard library only), its change time,
     device and inode number. The 2 s racily-clean rule counts the change time as it counts the
     modification time. Elsewhere, and for an FS whose `Sys()` is anything else, the stamp stays size
     and modification time: Windows' stat has neither a change time nor a file index, NTFS tunnelling
     restores the creation time of a name re-created within 15 s and an overwrite keeps it, a file
     index costs a handle per file per refresh, and the change time needs an API `syscall` lacks. A
     stamp that moves with the same content (`chmod`, a hard link, an extended attribute) costs one
     read and hash, never a snapshot, revision or re-check; nothing is persisted. Reason: a same-size
     file replaced with its modification time kept (`cp -p`, `rsync -t`, `tar x` of an archive with
     fixed times, `touch -r`) stayed stale in a long-running project (the studio, the language server,
     `--watch`, repeated API calls) until another change: reads answered from the old content and
     every `Edit` of the file failed N9 as `*StaleError`; a file made readable by `chmod` stayed
     unreadable. One-shot CLI runs and Canon's own edits were never affected (log-2026-10-14).
     [amended by 421]

375. **Writer locks decide an edit journal's liveness and reach (API.md N10, N11, O5, S9; CLI.md
     §3.2, §3.4, §3.6, §3.15; ADR-0010, ADR-0021; amends 230, 352).** A journal is version 2 and adds
     `locks`, the sorted packages whose writer locks its writer holds exclusively from before writing
     it until after removing it; one without (version 1, `Options.FS`, a platform without the
     primitive, a written file of no package) covers every package and is judged by host, pid and the
     in-process registry as before. On this host a journal with locks is its writer's exactly while
     one is held: `Recover` at `Open` takes them without waiting, all or none, and otherwise leaves
     it, `Open` succeeding. An edit, a build that writes, `canon fmt` and `canon new`, once holding
     their locks, take exclusively every package of each journal of this host meeting the packages
     they hold in either mode (freeing theirs and taking the union in name order until stable), roll
     those back, then go on: an edit whose recovery changed a file is `*StaleError`; a build re-reads
     (352); fmt refuses a file changed since read. Disjoint journals concern no writer. Another host's
     journal, one without locks, an undecodable or unknown-version one, or one at the commit's own
     name still refuses a writing `Edit`; an empty or invalid lock list refuses the journal. An edit
     locks the readers of each JSON file it writes and the package of each `canon.lock`. Reason:
     v0.1.8 recovered with no lock, so a
     rollback could interleave with a live build, fmt or second recovery (lost updates, wedged
     journals), and any journal blocked every commit (a transient `ErrJournal`, log-2026-10-13).
     [amended by 417]

376. **Asset lookups follow `load.dir`'s link bounds (TYPES.md §13.4; WIRE.md §6.5, §10;
     ERRORS.md E3706).** A symbolic link met looking an asset up (the asset root's own path, a folder,
     the file) is followed only when its target resolves inside a declared root or the project, bounds
     resolved as `load.dir`'s, the project root's ancestors not counting. A file reached only through
     a link outside them is `E3706`, naming the first such link; a dangling link, a loop or a chain
     past 40 hops holds nothing: `E3701`, as before. Manifest `list` lines leave such links out.
     Entries that are not links keep their kind (a Windows junction, listed irregular by Go, stays a
     file name: `E3701` under it). Reason: an asset passed on a file outside every declared root and
     the project, and its verdict depended on files the build does not declare (log-2026-10-12, F17);
     log-2026-09-28's "no bounds check" is reversed.
     [amended by 419]

377. **Output paths keep their declared spelling (CODEGEN.md §2.4, §2.9; WIRE.md §8.1; ERRORS.md
     E8152; CLI.md §3.4; extends 357).** 357 holds for every component `canon` may create of every
     output path, directories included, every target: a directory or file the disk holds under another
     spelling, equal but for case and the same one (its directory lists only that spelling, the
     declared path resolves), is renamed to the declared spelling (a directory in one rename, before
     the outputs below it, inside the all-or-nothing write), every output below is `written` (`stale`
     under `--check`), and a `canon.outputs` line naming the file under the old spelling owns the new.
     A file is renamed only if the build may overwrite it, else `E8001`; a directory holding sources
     never. Judged per directory by its listing, never by probing the disk. `--only-root` renames only
     below its root (`E8028`). Two directories the selected packages' outputs pass through, or one and
     a package directory, equal but for case are `E8152` `dirCase` on every platform, found by `check`
     too (355). Reason: renaming `out: "Gen"` to `"gen"` was `E8001` on macOS and Windows and left
     `Gen` on disk for every target; `Gen` and `gen` emits wrote one directory on Windows, two on
     Linux (log-2026-10-13).

378. **Quoted words: a data name needs no name in scope (GRAMMAR.md §1, §2.3, §4.3, §5.11;
     TYPES.md §3.3; API.md §6.4, §8.2, E26, M7; SPEC.md §2.4; ERRORS.md E1106, E1138; amends 366).** A
     reserved word that names a member, case or key but cannot be read bare in value position is
     written there between backticks, one token: `` leg: `in` ``. The quotable words are `and as break
     continue else fn for if in is let load match not or return where while`; a quoted word is an
     identifier of that name, so only step 1, a symbolic key or a dependent symbol give it a meaning,
     else `E2102`; it needs no import, type or package name, in a source, entry or layer file alike. It
     stands only where an expression does; quoting another word is `E1138`; a backtick that opens no
     quoted word stays `E1106`. Qualified forms stay valid and are kept as written. Edits print every
     member, case, `Kind` value, dependent symbol and ref word key in value position bare or quoted,
     the same text in every file, never qualified; a renamed expression map key keeps its written
     qualifier; an amendment path writes each key as a Canon key of its key type (`["a"]`,
     `` [`if`] ``). A `Member` or `Case` lit named by a quotable word has `Source` text; a quotable
     dependent symbol with no computable branch is kept symbolic, as a nameable one. Reason: owed since
     v0.1.6 (log-2026-10-13): a layer has no imports and an edit adds none, so another package's `if`
     member could not be written there, by edit or by hand; the printed qualifier depended on each
     file's imports; amendment paths wrote `byWord[if]` and `weights[a]`.
     [amended by 496]

379. **Positions are not ids (SPEC §4.3, §15.2-§15.4; EVALUATION.md §9.2, §13.1; STDLIB.md §2.4;
     CODEGEN.md §2.5, §2.8, §2.10, §5.3, §8.2; IMPLEMENTATION-PLAN §4.3; ERRORS.md W1912, W8031).**
     Moving, renaming or adding an entry file changes entry order, so a position never stands for an
     entry: its key does, and a number that must keep naming one is a `@stable` field or a `@codes`
     code. By construction a `baked` table id is no integer: Go `struct{ position uintN }` with `var`
     members, `String`, `MarshalText`/`UnmarshalText` (the key), `Parse<R>ID` and `Position()` (an
     array index for one build, which generated code uses); C++ keeps `enum class` and deletes
     `to_json`/`from_json`; TypeScript exports `<Id>Members` instead of `<Id>Index` and builds private
     indexes with `canonIndex`. By detection, `enumerate()` and `indexOf` over entries mark the
     position in its `Prov` (one bit, in padding); operators, templates, `Int`, `Float`, `String` and
     `join` carry it; `positional(x)` drops it; stage E warns `W8031` where a marked value is written
     to an output; `[#n]` amends on keyed collections warn `W1912`. Enums keep their numbers in
     v0.1.9; Go enums without `@codes` gain `MarshalText`/`UnmarshalText`, which write the wire value
     (their opacity, C++'s deleted nlohmann hooks for them and TypeScript's private `<E>Index` are
     v0.2). Entry order still orders rows and iteration results; it never changes keys, fields,
     refs, the lock or the fingerprint. Reason: N11 (handoff 2026-10-12 §4; log-2026-10-14, Louis:
     "hard to fuck it up, like Rust"): Go's `encoding/json` and `database/sql` wrote a baked
     `StatusID` as its position, nlohmann a C++ id enum's, and TypeScript exported `StatusIdIndex`; a
     read-only scan of Resource and its consumers found no position persisted yet.
     [amended by 402]

380. **Import tiers (GRAMMAR.md §7.1; TYPES.md §3.1; SPEC §3.1, §3.2; ERRORS.md E1005 `tier`,
     E1006 `tiers`, E1017, E1018, E2007).** `project.canon` takes `tiers`, an ordered map of tier names
     to lists of package paths, lowest tier first (default `{}`: no tiers). A listed path places the
     package of that name and every package below it, except one a longer listed path places; it need
     not be a package (`services` places `services.admin`). An `import` of a package placed in a tier
     written after the importer's is `E2007` at the import, naming both packages and tiers; the same
     tier and every earlier tier are allowed. Only `import` lines count, each judged alone: when every
     import goes to the same or an earlier tier, so does every chain. Once a tier is declared, a
     package no path places, and a path that places no package, are `E1018` in the project's bag,
     reported by every command whatever it selects (as `E1012`); an import of no package (`E2003`), or
     from or of an unplaced package, is not judged. Tier names are identifiers (`E1017` `name`),
     unique (`E1005` `tier`); a value is a non-empty list of dotted identifiers (`E1006` `tiers`); a
     path is listed once over all tiers (`E1017` `duplicate`); these stop `Open` (API.md O3).
     `project.local.canon` cannot set `tiers` (`E1014`, 332). Package `project` reports all three
     codes; the checker and Recheck are untouched, and a `project.canon` change is never a Recheck.
     No API change. Refused: a graph of tiers, adjacent-only layering, per-import exceptions,
     wildcards, string patterns and an `a...` suffix, free unplaced packages. Reason: Louis,
     2026-10-14 ("extremely important"; handoff 2026-10-12 N8): acyclicity lets an agent add an upward
     import that is not yet a cycle; Resource's rule "pure helpers < `.vocab` (ids) < theme data <
     `client`/`clientui` projections. Imports only go down." had no check.

381. **Dot-prefixed files are not sources (API.md O2, S5, W13, §7.2; CLI.md §2.2; amends 332).**
     The scan skips every file whose name starts with `.`, as it already skipped such directories:
     `.hidden.canon`, an editor lock file `.#a.canon`, a macOS `._a.canon` and a file named `.canon`
     are no package's sources. One predicate decides for the scan, the S5 listing key and the build's
     re-read, so they never disagree. A skipped file is nobody's source: not parsed, in a read set only
     as a file a `load` names, no event's file; a selector naming it is an unknown package (exit 2),
     explicit arguments included; no finding names it. `load.dir` (WIRE.md §6.5's dotfile rule),
     `@files` placement (a `.` segment is refused, API.md N2, N3), `.canon/`, the stray scan (356) and
     asset listings keep their own rules. Reason: Louis, 2026-10-14 (M4 call (a), handoff
     2026-10-01-m4-complete): an editor's lock file was a source, and a dangling Emacs lock
     `a/.#a.canon` made every `canon check` exit 2.

382. **A target for the studio's refresh after a committed edit (IMPLEMENTATION-PLAN §7.6; amends
     261).** NFR-01's edit bench times, after each timed `Set`, the `Evaluate` of the edited entry and
     then a `Value` of it; their sum is the refresh, gated at p95 ≤ 1050 ms on the reference machine
     (v0.1.8's A/B baseline, 806 ms, × 1.25 rounded up to 50 ms; ADR-0021 §6 point 2).
     Whichever call first needs the new snapshot's every-package analysis pays it, so only the sum is
     stable. The studio's full reload (a `ViewModel` per package plus `Check`) is not gated. A miss
     never licenses a cache, a reuse or a parallel stage (log-2026-10-14, robustness first); it blocks
     a release only as a regression: the median of two runs more than 10% above the previous
     release's, the runs interleaved at equal start load. Reason: Louis, 2026-10-14 (M4 call
     (c)): the refresh cost 240-470 ms (P18) and nothing gated it (261).
     [amended by 441]

383. **C++ enum helpers are tables in the `.gen.cpp` (CODEGEN.md §5.2, §5.10, §7.1).**
     `ToName`, `ToWire`, `<E>FromWire`, `<E>FromCode` and an open enum's `ToName`, `IsKnown` and
     `ToCode` are declared in the header and defined in the `.gen.cpp`, each reading arrays:
     names and wires by ordinal, a lower-bound binary search over the wires sorted by bytes
     (stable, so the first declared of equal wires wins) or over the codes. A `@codes` enum's
     ordinal is `detail::<E>Ordinal`, an `inline constexpr` binary search of
     `detail::k<E>Codes`, which lookup getters and constexpr lookups call instead of inlining a
     switch. A table's id enum defines its `ToWire` in the `.gen.cpp` too, as an array by position. Reason: Sovereign's `ItemId` (7,306 members) made a 137 s `.gen.cpp` at -O2 and
     charged every TU including the header; table ids already worked this way (§5.3).
     [amended by 406, 430]

384. **C++ `types` decoders read maps (CODEGEN.md §5.9, §5.13; amends 312, 363).** A map in a
     class a C++ `types` emit decodes is read as the `data` loader reads it (WIRE.md §5.8 keys),
     refs unchecked as everywhere in `types` mode; `Parse` and `Decode<Fn>File` keep file order,
     `Decode` of a parsed `nlohmann::json` holds key byte order, as nested tables (290). A `@text`
     result holding such a map gets its decoder. `E8019` `MapField` is no longer reported by C++
     `types`. Reason: 361's `KeyOrders` removed the refusal's cause; Sovereign's every-package C++
     emit met 94 such refusals.
     [amended by 437]

385. **Every target holds optional list elements and map values (CODEGEN.md §4.2).** `[T?]` is
     Go `rt.List[*T]` and C++ `std::vector<std::optional<T>>`; `{K: V?}` is Go `rt.Map[K, *V]`
     and C++ `canon::FlatMap<K, std::optional<V>>`, in every mode; `none` is `nil` /
     `std::nullopt`; Go `baked` writes scalars through `rt.Ptr`. `E8019` `OptionalElementList`
     and `OptionalMapValue` retire. Reason: `check` accepted a construct two generators refused
     (TypeScript wrote it); Sovereign's skill tables (`[Cell?]`) met it first.

386. **C++ `types` decoders build record and variant defaults (CODEGEN.md §5.13; amends 360).**
     A field default holding a record, variant, non-empty table, or list or map of them is built
     once into a function-local `static const` by the `baked` filler's statements and copied
     where the key is absent; `E8019` `RecordDefault` is no longer reported. 360's "a
     `types`-mode C++ default holding a variant stays `E8019`" is withdrawn. Reason: Go and
     TypeScript already decode them; Sovereign's monster and card tables default records.

387. **Every target holds a literal union over a ref (CODEGEN.md §4.1, §5.8, §5.13).** Stored as
     its string in Go and C++, every mode: `baked` writes it, a `data` loader accepts a literal
     or checks the key as a plain ref (same error text), a `types` decoder reads it unchecked.
     `E8019` `RefUnion` retires. Reason: `check` accepted a construct two generators refused
     (TypeScript wrote it); Sovereign's exchange (`ref items | "PENYA"`) met it first. [amended by 788]

388. **A C++ name that is a standard-library macro is `E8011` (CODEGEN.md §3.4, §3.5).** A
     generated C++ name, overrides included, equal to a macro of the C++17 synopses of the
     headers generated code includes (`<atomic> <cerrno> <cfloat> <clocale> <cmath> <cstddef>
     <cstdint> <cstdio> <cstdlib> <cstring>`) is `E8011` `macro`; `W8006` gains `<climits>`'s
     names, POSIX `NAME_MAX`/`PATH_MAX` and glibc's `M_*` constants. Reason: a constant
     `UINT32_MAX` broke the generated header with no finding (Sovereign, 2026-10-20); a name that
     can never compile is an error (25), a name that may is a warning.

389. **`@cpp(defines:)`: presence decides, names are validated (CODEGEN.md §7.9).**
     `@cpp(defines: "")` writes every member under its own name; a define name that is no
     identifier is `E8011` `derived`, a keyword `reserved`, a standard-library macro `macro`;
     `_`-uppercase and `__` shapes are allowed (a define names a legacy macro); two equal define
     names in one file are `E8005`. Reason: `""` wrote nothing silently and `"*"` wrote
     `#define *CONT_NODATA 0` (Sovereign, 2026-10-20).

390. **`@cpp(defines:)` on a `const` (GRAMMAR.md §8.3; CODEGEN.md §7.9).** A constant writes
     `#define <name> <value>` into its package's defines header: integers in decimal, an enum
     member's define value, `Bool` as `1`/`0`, `String` as a C literal; another type is `E8012`
     `cppDefine`. Aliases and expression defines are constants. Table keys are not defines (a
     position is no id; a named number is a `const`). Reason: a define header holds named
     numbers that are not enum members.
     [amended by 443] [amended by 619]

391. **`push_macro` covers every define a generated file can meet (CODEGEN.md §7.9).** Each
     generated C++ file wraps every identifier it writes that a defines file of its package or
     of a package it reads defines, matched by token, over every region naming one. Reason: the
     wrap covered only an enum's own members spelled as their define, so table ids, constants and
     renamed members broke a TU including the defines (Sovereign: 6 of 7 packages).
     [amended by 403, 404]

392. **Generated C++ compiles in bounded memory whatever the data size (CODEGEN.md §2.7, §3.5,
     §5.1, §5.13, §7.3).** A list or map literal of 8 or more elements is read from a constant array at
     namespace scope (strings as sized `std::string_view`), never written inline in a function
     body; a container of 8 or more rows of the package's own record fills by column, one loop
     over per-member arrays; `Build()` calls `Build<N>` parts of about 1,000 lines; a long header
     list or map constant reads a `detail::k<NAME>Elems` array, its public type unchanged; a
     literal union over a large enum checks through `<E>FromWire`. Nested lists and maps hoist as
     a leaf array plus bounds (and keys) arrays; their size is the elements of all levels. The names `kBulk<N>`, `Build<N>` and
     `k<NAME>Elems[<N>]` are reserved (`E8005`). Every data string keeps its full length, an
     embedded NUL included (values, keys, constants, template text, case wires); JSON member
     names read through the runtime's `const char*` API do not yet. Reason: Resource's `ids.gen.cpp` (33,600 strings in
     initializer lists in one function) went past 15 GB under `clang++ -O3 -g` (Scripts,
     2026-10-21). A gen/cpp test compiles 11,500 strings, 7,400 rows and a 3,000-entry map at
     `-O3 -g` under 1.5 GB.
     [amended by 435]

393. **Generated Go enum methods read package-level tables (CODEGEN.md §3.4, §3.5, §5.2, §6).**
     `String`, `Wire`, `Parse<E>`, `<E>Members`, `Code`, `<E>FromCode` and `Known` index or
     binary-search private tables `enum<Role>_<Type>` (declared in the Go name plan, so `E8005`
     covers them) and do not grow with the member count; equal keys or wires resolve to the first
     declared member, as in C++ (383). Reason: Resource's 11,800-member `TextId` compiled through
     23k-line switches (1.27 GB, 22.5 s; after: 90 MB, 1.3 s). A gen/go test compiles 12,000-member
     enums under 1 GB.
     [amended by 406, 430]

394. **A release compiles the real consumer output at the consumer's flags (IMPLEMENTATION-PLAN
     §7.5).** Before a tag, an opt-in target builds the Sovereign project and compiles every
     generated unit separately: C++ with `clang++ -O3 -g -std=c++20 -Wall -Wextra -Werror`, Go
     with `go build`, TypeScript with the repository's `tsc` flags, each under a memory cap; a unit
     above 1.5 GB peak RSS or 60 s fails the gate. Reason: v0.1.10's gates compiled generated C++
     at `-O1`/`-fsyntax-only` on small fixtures only, so a file the consumer could not compile at
     `-O3` shipped (392).
     Note (v0.5.2): the gate gains a `c` kind, each C unit at `clang -O3 -g -std=c99 -Wall -Wextra -Werror` (732).

395. **An enum tells its retired members apart in every target (CODEGEN.md §5.2, §5.3).** Beside
     each name or wire lookup a target writes for an enum (closed or open, a variant's kind enum
     included) or a `baked`/`embedded` table id, it writes a retired lookup: Go
     `func (self E) Retired() bool`, C++ `bool IsRetired(E v)` (declared in the header, defined in
     the `.gen.cpp` as a read by ordinal, DECISIONS 383); a value that is no member, or an open
     enum's unknown wire, is not retired. Beside each members list it writes the live list, the
     members not retired in members order: Go `<E>LiveMembers() iter.Seq[E]`, C++
     `k<E>LiveMembers` (`inline constexpr std::array`, `inline const` for an open enum), TS
     `<E>LiveMembers: ReadonlyArray<E>`. The new names are in each target's name plan (`E8005`).
     Nothing else changes. Reason: retiredness reached a program only as a `Retired.` doc line, so
     Sovereign could not build a name table that excludes retired ids without a hand-written
     `export fn` per enum (handoff 2026-10-21-sovereign-cpp-retired).

396. **`canon graph` gives the whole data reference graph from one analysis (API.md §5.6;
     CLI.md §3.18).** `Project.Graph(ctx, fn)` streams every node, then every edge, of the
     project. The nodes are every top-level `let` (a root) and every value `Refs` accepts as a
     target (R7, P7a): table entries, keyed-list elements and the members of declared enums,
     each at its own identity's path only (a copy is no node; a collection-valued let's
     re-adopted entries are, 315). A plain-list element is no node:
     a position is no identity. The edges are, for every target, the `value` and
     `key` refs `Refs` reports for it, each pointing at that target: names in code, views,
     checks and amendments have no referring value and are no edges. An edge's owner is the
     longest prefix of its path that is a node, so always a node. There are no options: every
     package is read, retired entries and members are included and say so, members are nodes.
     A let that could hold a ref, a member, an entry or an element but cannot be computed, or
     whose type is the error type, fails the graph before anything is streamed, as such a let
     fails `Refs`; otherwise the graph holds what the analysis computed (a ref to a missing key
     is no edge). `canon graph` prints the edges grouped by pattern (397) as
     text, and the nodes and edges as JSON lines. Reason: `Refs` answers one target per
     analysis, about 32 s per call on Resource (Sovereign's wiki handoff, 2026-10-29); a
     where-used index, dead-entry detection, impact review and documentation generators need
     every edge. Not taken: titles (presentation; join the view model by node id), kind,
     member, retired and package filters (the consumer filters the stream), a partial graph
     (it would look complete), graph queries (the consumer's).

397. **A pattern names the schema location of a referring value (API.md §5.6 R13).** It is the
     value's canonical path with every key, index and entry step written `[*]`, fields kept,
     and the current case written `<case>` after the root and every step but the last that
     reaches a variant value (a key's own value never enters its pattern). It is
     computed from the path's steps, never from its text. Two references share a pattern
     exactly when they sit at the same place of the same root's schema: changing a key, adding
     an entry or reordering a list never changes one; renaming a root, a field or a case does.
     Reason: the reviewable unit of a large graph is the schema location (a few hundred
     patterns for hundreds of thousands of edges); without the case, two cases' fields of the
     same name would share a pattern and a label meant for one would silently cover the other.

398. **Testable package checks: `expect package` (EVALUATION.md §1, §10.1-§10.5; SPEC §10.1, §18;
     GRAMMAR.md §5.10; CLI.md §3.5; FORMATTER.md §7.2; CONFORMANCE.md §6.1; API.md E33; ERRORS.md
     E5004, E5006).** `expect package [{ name: value, … }]` with the unchanged outcome forms builds
     the test's own package as stages A to D of `canon check` do, each named top-level `let` (public
     or `local`) holding its value. A value is checked against the let's type (a static error is a
     compile error, CHK-05) and computed in the test, reading its values and locals, before the
     build. In the world every const and let is evaluated afresh, a substituted one without
     initializer, entry or layer, so derived values follow; other packages' values are the test's;
     the world's verdicts are its own; stage E, emits, vectors, the lock comparison and view checks
     do not run. Every finding is captured; `E4401` stops the test; worlds record no conformance
     call and are not built for vectors; the test's values do not change. `E5006` refuses another
     declaration, another package's let or a let given twice; `E5004` checks names against the
     package's checks. Rejected: a test naming a layer file, amend paths, a test-level header,
     values evaluated in the world. Reason: Louis's first v0.2 pick (N5): package checks ran in no
     test (§10.1-§10.2, E5004), so Resource tested none of its package checks and kept its rules in
     `…Problems` functions.
     (Amended 2026-10-31: the world captures what judges or poisons its values; a declaration's
     finding (`E3102` for a repeated `@codes` code, `E5003`–`E5005`, `W1003`), a refused stable
     amendment's `E6004` and `W7101` are the run's, never captured, EVALUATION.md §10.5.)

399. **Generated decoders refuse a value outside its range or length refinement (CODEGEN.md §5.15,
     §5.9, §5.13; WIRE.md §5.13; SPEC §14.5, §19.3).** Every Go, C++ and TypeScript loader,
     snapshot, `types` decoder and foreign reader checks each value it reads against the refinement
     of its type at that position (fields, elements, keys, values, branches, stored results, rows,
     `@text` results): integers, `Float`, `Float32` (the stored binary32 value in binary64),
     `Duration` (ms), `String` (UTF-8 bytes), collections (element count). None and defaults are not
     checked; patterns, `where`, refs and checks stay build-time. The failure, after the type rules
     and a collection's elements, reads `expected a value in <R>` (or a byte length, an element
     count), the same bytes everywhere. `ir.TypeRef` gains `Range` (§4 review rule). Reason:
     decoders dropped what types promise (Sovereign re-checked 310 bounds by hand), and refinements
     are outside the fingerprint, so only a check refuses data built before a narrower refinement;
     the checks come from Canon types, so validation still lives only in Canon (DECISIONS 10).
     [amended by 535]

400. **Each finite side of a field's range or length refinement is a constant (CODEGEN.md §5.15,
     §3.3).** C++ `T::k<F><Path><Min|Max|End>` (`Len…` for lengths), Go `T_<F>…`, TS `T_<F>…`; the
     folded bound unchanged; Int: `int64_t` / untyped / `number` (`bigint` under `@ts(bigint)`;
     unsafe TS bounds not written); Float: `double` / typed `float64` / `number`; Duration as §5.1.
     Reserved in each plan (`E8005`). Reason: to `static_assert` hand-sized arrays against Canon
     bounds; class scope and the `_` separator keep names of different types apart.
     [amended by 535]

401. **Rows of a generated value never move while their owner lives (CODEGEN.md §5.9).** As §5.9
     "Addresses" states, pinned by one test per target. Reason: runtimes keep pointers into tables;
     the property held but was written nowhere.
     Note (v0.5.2): in C, a row handle and a string's `ptr` are stable for the program's life: `Find`, `At`, `Get` and
     `FindBy<F>` give equal handles for one row (724; CODEGEN.md §8a.11 CT-04).
     [amended by 769: in C `data` mode, where nothing is built, a row is named by its row handle, the same for every lookup of
     one row while the container and its bytes live, and a view is a copy.]

402. **Enums without `@codes` are as safe as ids (SPEC §4.3, §15.2-§15.4; CODEGEN.md §2.5, §2.8,
     §5.2, §5.5, §5.6; CONFORMANCE.md §3; amends 379).** Every generated type whose values are
     declaration positions (a closed enum without `@codes`, a variant's kind enum, a dependent
     type's branch enum) is built like a `baked` id. Go: `struct{ position uintN }`, `var` members,
     its family's methods plus `Position() int` (array indexes in memory; an `ordered` enum's
     members compare by it); a branch enum gains `String`, `Parse<B>`, `MarshalText` and
     `UnmarshalText` over its branch names; no integer converts to or from one, `<`, arithmetic and
     `const` do not compile, text encoders write the wire value, `database/sql` and `gob` refuse it;
     a Canon `const` of one is a `var`; the zero value is the first member. C++ keeps `enum class`
     and its casts and deletes `to_json`/`from_json` for each. TypeScript exports no `<E>Index` for
     any enum, `@codes` and open ones included; a file that needs positions builds them privately
     with `canonIndex`. `@codes` enums keep their integer, the locked code, in Go and C++; open
     enums keep their wire. Go's `exhaustive` linter no longer sees these types: accepted. Reason:
     Louis, 2026-10-14 (ADR-0021 §9): a declaration position left Go through conversions, `%d`,
     `database/sql` and `gob`, C++ through nlohmann and TypeScript through 433 `<E>Index` tables; a
     read-only scan found four Go and three TypeScript files to migrate and no C++ one.

403. **A name another package writes as a `#define` is `E8005` (CODEGEN.md §3.5, §7.9; amends
     391).** A generated C++ name equal to a define of a package the declaring package does not read
     is `E8005` `foreignDefine`, judged from the project's declarations alone, in `check` and
     `build`, whatever the selection. Reason: 391's guard stops at the read edge, so Sovereign's
     `BadgeKind` compiled in one include order only; widening the guard would make output depend on
     which packages and roots a machine holds.
     (Amended 2026-10-31: a broken declaration of a package the run type-checked never enters the
     scan, 213; a package the run did not load is scanned as written.)
     [amended by 442]

404. **`push_macro` guards names met in code (CODEGEN.md §7.9; amends 391).** A name met only in a
     comment, a string or a character literal is not wrapped. Reason: 116 pairs of Sovereign's
     output were wrapped for names no preprocessor expands there.
     (Amended 2026-10-31: "comment" is the guard scan's reading, where a `//` comment ends at its
     first newline, so a line a trailing `\` splices into a `//` comment is still wrapped.)

405. **A wire name holds no NUL (WIRE.md §4.2; `E3316` `nul`).** A wire name written in source with
     U+0000 is refused for every target. Reason: C++ readers take names as C strings and cut it
     (log-2026-10-21, owed); a name with a NUL has no use.

406. **Wires are unique within an enum and a variant (WIRE.md §4.2, §5.3, §5.6; TYPES.md §8.1;
     `E3316` `enumWire`, `caseWire`; amends 383, 393; closes the owed items of log-2026-10-21 and
     -22).** Reason: the later member decoded as the first. Resource has no use: 544 enums, 16
     variants.

407. **A decoded `@text` fn's `<Fn>File` never doubles `File` (CODEGEN.md §5.13; amends 340, 363).**
     `<Fn>` is the target's UpperCamel fn name without a final `File`, so `tipFile` gives
     `DecodeTipFile`, `decodeTipFile`, `parseTipFile` and the label `TipFile`; two fns reaching one
     name are `E8005`. Breaking in Go, C++ and TypeScript, with no alias. Reason: `...FileFile`,
     owed since 0.1.10 (ADR-0022 §10). Sovereign: 70 C++ names in three files, a mechanical
     `FileFile` to `File`.

408. **Kept dependent maps (TYPES.md §11.4, §11.5; STDLIB.md §6; amends 338).** A dependent map `{k
     in c: T(k)}` whose value reads `k` and no type argument but `k` or the binder of a dependent
     map inside it keeps its type at every read, and a literal typed against it binds `k` per key:
     `==`, `!=` and `union` with a literal check each value against `T(key)`. `union` on it takes
     and returns its type. A dependent map whose value reads anything else (an earlier field, a
     parameter) still reads as its static view, and 338's `E3804` stays there: away from its
     instance its values cannot be judged. Other map methods return no dependent map. Reason: 338's
     owed item; the reviews' unsoundness came from rebuilding a binder from a static view, and
     keeping the declared type rebuilds nothing (log-2026-10-08).
     [amended by 446]

409. **An amend path enters a dependent map (EVALUATION.md §9.2; TYPES.md §11.5).** `[k]` and `[#n]`
     name the entries of `{x in c: T(x)}`, `k` typed against `ref c`; the value at the path is that
     map's value at `k`: its literal binds `x` to `k` and is judged against `T(k)` at evaluation
     (`E3802`). Reason: §9.2 allows `[k]` on a map and §11.5 makes a dependent map one; the checker
     gave `E1905`, and `E2102` for a bare key (log-2026-09-29 "PS2 round 2").

410. **A level-1 ref names the entry its instance's field holds (API.md R7, R11).** `Refs` and
     `Graph` match a bound level-1 ref against the entry its key names in its instance's field,
     whatever identity that entry carries; a spread-built instance holds the source's entries, so
     its refs reach them. Reason: such a ref was listed only as `code` and had no edge
     (log-2026-10-29 "Owed").

411. **The checker items of "Still open" ruled (TYPES.md §9.4, §11.1; API.md R6, V1, W11a).** A type
     argument reads through a field typed by an applied record. A dependent argument is `E3806`:
     pass its driver. An optional field holding a collection holds none: no level-1 candidate,
     `E3504` through a let path, no field identity. An op's list or brace literal for a dependent
     type whose branch cannot be computed is a `ValueError`. E15 drops optional fields and
     dependent-keyed maps only. Under an `EditLayer`, a path below an amendment whose right-hand
     side is a `load(…)` is `ErrNotEditable` reason `layer`. R6's cause for a constant includes its
     fold's findings. J13/J14 through a ref stay open, a view-model format choice. Reason: DECISIONS
     "Still open" (log-2026-09-29, -10-05).
     (Its open item, J13/J14 through a ref, is closed by 648.)

412. **A default that folds to a constant is checked as its literal (TYPES.md §7.3, §7.4).** A
     record or case field's default that is a constant expression is folded in phase 2 and judged
     against the field's refinements exactly as the literal it folds to, at the default, whether or
     not a value takes it; its findings equal the literal's in every case. The static check of a
     `Float32` literal or constant compares the binary32 value storage keeps. Reason: `a: Int(1..) =
     ZERO` passed `canon check` until some value took the default, and `Float32(..=0.1) = 0.1`
     passed statically and failed only at storage (found while planning v0.2, ADR-0023 §3).
     (Amended 2026-11-02: A default whose type holds a record or a variant is not folded, nor one
     met once its package's budget is spent (`E4401`, EVALUATION.md §12.2): storage checks it
     (EVALUATION.md §4.3). A default whose fold reports a finding breaks its record (§1), as a
     constant's fold does (DECISIONS 150).)
     [amended by 444] [amended by 535]

413. **`values` never selects table ids (CODEGEN.md §2.1, §5.3).** Every emit but `types` declares
     the id type of every public table of its package, selected or not: in TypeScript `<Id>`, and in
     `baked` and `embedded` mode `<Id>Members` and `<Id>LiveMembers`. Reason: gen/ts declared ids
     for emitted tables only, so a lookup over a table `values:` omitted, or another package's
     TypeScript naming its id, failed `tsc` with no finding; Go and C++ always declared them.
     [amended by 569]

414. **`E9001`, `E9006` and `E8104` name their way out (CONFORMANCE.md §2.1, §2.2; CODEGEN.md §5.12;
     ERRORS.md; applies 305).** `E9001` names the build (a lookup over finite parameters) or leaving
     the logic out of translated functions; `E9006` has two messages, a declared parameter (pass the
     values, or make the function a method) and a read through `self`, and lists `Float32`; `E8104`
     gives its reason and the way out, a package with no TypeScript emit. Reason: three bans named
     none (log-2026-10-31).
     (Amended by ADR-0027: `E9001` has the variants `construct`, `while`, `recursion` (522, 523),
     `list`, `record`, `default` (526, 527), `value` (531) and `realExponent` (532), each naming
     its way out.)
     [amended by 540]

415. **The Go and C++ JSON runtimes are the embedded files, not a spec listing (CODEGEN.md §6.3,
     §7.5).** The spec fixes their contract (names, rules, failure texts); `canon_runtime.h` (§7.4)
     and the TypeScript helper block (§8.2) stay verbatim and are pinned to their files by tests.
     Reason: §6.3 had drifted by 12 functions and §7.5 held 213 of 1,466 lines; the runtimes grow
     every version.
     [amended by 436] [amended by 626]

416. **A failed rollback is a kept journal; edit errors name display paths (API.md O5, N11;
     DECISIONS 201).** Every error an edit's commit, its rollback, `Recover` and `Settle` return
     names what they place by display path, never an absolute or temporary name; an operating-system
     error keeps its operation and cause and unwraps to the original. A path a journal records that
     no root places is quoted as recorded. Any failure to roll back a journal wraps `ErrJournal`
     (`ErrProject` at the API), so `Open` fails as for any journal it keeps. Reason: such a rollback
     returned the raw OS error, its text an absolute temporary name with a random part, and `Open`
     then failed with no sentinel (log-2026-10-14, J-WORKSPACE).

417. **An edit locks every package whose read set its writes change (CLI.md §3.15; amends 375).**
     Beside the packages of the files it writes, each written `canon.lock`'s package and the readers
     of each data file it writes, an edit takes exclusively every package API.md E17 finds before
     importers: those whose static read set holds a file it writes or removes or a listing it
     changes, and those whose asset root holds a name it creates or removes. Reason: two edits
     through packages listing one directory could create or remove one name under disjoint locks;
     both passed N9, and the later rename replaced the first or overwrote a dead edit's file, whose
     journal could then never roll back (log-2026-10-14).

418. **A text output is never a source (CODEGEN.md §2.9; ERRORS.md E8021).** A `@text` file name
     whose extension is `.canon`, compared exactly as the scan compares it, is `E8021` `source`,
     found in phase 2 wherever `out` points, and a stale text file of such a name is never removed.
     Every other name, `.json` included, keeps 326's ownership (`E8001` over a file its package's
     `canon.outputs` does not name) and 341's `E8026`. Reason: written inside the project, such a
     file was a source of the next run, so a build's output changed the program it came from;
     `E8026` judges loads, not the scan.

419. **A Windows junction is a link (WIRE.md §6.5; TYPES.md §13.4; amends 376).** Every reader of
     the project's files counts as a link an entry that is a symbolic link, or that Go lists as
     irregular and whose target `os.Readlink` reads (a junction, a directory mount point):
     `load.dir`'s walk, base and literal path, single-file loads, asset lookups and real-path
     comparisons follow it only within the bounds, edits refuse it (API.md N11), and findings report
     it as a symbolic link. A volume mount point counts as dangling. Other irregular entries are no
     links and keep their kind; builds already never write through any (342). Reason: on Windows
     `load.dir` skipped a junction silently, losing every entry under it, and read a base or single
     file through one with no bound (ADR-0021 §9); 376's "a junction stays a file name" is reversed.
     (Amended 2026-10-31: the bounds govern reads; a real-path comparison follows a link to compare
     identities, reads no file and is not bounded, WIRE.md §6.5.)
     (Amended 2026-11-02: An irregular entry whose target `os.Readlink` cannot read for another
     reason than that it is no link (Go's `EINVAL`, or a missing entry) is an error, a load's
     `E7004` with the system's cause, never walked as a directory; only a file system that resolves
     no links decides by its stat alone.)

420. **Single-file loads follow `load.dir`'s link bounds (WIRE.md §6.1, §6.5; ERRORS.md E7004).**
     The path of `load`, `load.text`, `load.csv` and `load.defines` is read through a link only when
     its real path lies inside the project or a declared root, bounds resolved as `load.dir`'s, the
     project root's ancestors not counting; otherwise `E7004` `ReadOutsideRoots`. A dangling link or
     a loop stays `E7004` `ReadMissing`, `ReadLinkLoop`. Reason: a single file was read through a
     link pointing anywhere on the machine, unlike `load.dir` and assets (376); the JSON sources
     edits and `canon fmt` write already left it out.

421. **A name reported changed is read again whatever its stamp (API.md S1, W12; amends 374).** At
     the next refresh the project reads again, comparing by hash, each name an OS notification of a
     `Watch` reports, each file a language server client reports in
     `workspace/didChangeWatchedFiles` and each file a `*StaleError` of an `Edit` or a writing
     `Build` names, with its directory's listing, whatever their stamp; the same content keeps the
     snapshot. Reason: Windows' stamp is size and modification time (374), so a file replaced
     keeping both stayed stale under a `Watch`, in the language server, and through every retried
     `Edit` and writing `Build` (ADR-0021 §9).

422. **Compiler 0.2 reads language 0.1 (SPEC §3.1; GRAMMAR.md §7.1).** The language version (`canon:
     "MAJOR.MINOR"`) moves only when existing source changes meaning; compiler 0.2.0 accepts every
     `canon: "0.1"` project and adds syntax (`expect package`) and refusals (`E3316`
     `nul`/`enumWire`/`caseWire`, `E5006`, `E8005` `foreignDefine`, `E8021` `source`, `E7004`
     `ReadOutsideRoots`) to 0.1, as the 0.1.x releases did; `canon: "0.2"` stays `E1001` until a
     version changes the meaning of existing source. Reason: v0.2 breaks generated APIs (402, 407)
     and refuses more, but changes no existing source's meaning; a language bump would make every
     project edit its header for nothing.
     [amended by 452] [amended by 568]
423. **Generated C++ never lets source text change how C++ reads it (CODEGEN.md §2.6, §2.7; CG-06).**
     A doc with a line ending in `\` (spaces and tabs after it included) is written in the block
     form, `/**`, ` * ` + line (` *` for an empty line), ` */`, with a `\` between any adjacent `/`
     and `*` (`*\/`, `/\*`); every other doc keeps `///`; in both forms `??/` is written `?\?/`. In
     a C++ string or character literal, a `?` that follows a `?` is written `\?`. The standard-header
     scan reads code and literals, never comment text. Reason: a `\` ending a `//` line splices the
     next generated line (a getter, an enumerator) into the comment, a trigraph fails `-Wtrigraphs`
     under `-Wall -Werror`, and a doc's form must not change a file's includes.
424. **An emit's `out` resolves to a path of portable filename characters (CODEGEN.md §2.1; E8009 `outChars`).**
     Every segment of the project-relative path an `out` resolves to, its root's path included (for
     an unrooted `out`, the directory of the file that holds the emit), uses only `A-Z a-z 0-9 . _ -`
     (the POSIX portable filename set); an `out` that does not resolve is the resolver's finding
     alone (215). Reason: that path is written into generated text that takes no escapes (a C++
     `#include "…"` header name, a TS import specifier), so a `"`, a `\` or a trigraph such as `??=`
     in a written segment, a root path or a source directory broke or changed every file that
     includes it; every real and example `out` already fits.

425. **A test subject's findings carry a path relative to the subject (EVALUATION.md §10.2, §13; API.md F1).**
     A finding about a part of a test subject (§10.2), captured by its `expect`, has as its value
     path the path from the subject to that part, without a root name or a leading dot (`inner[1]`,
     `rows[1]`, `[0].n`), and none at the subject itself; a temporary's findings still carry none.
     Reason: a subject is the only value a test judges, and "no path" hid which part of a large
     subject failed; verify already wrote these paths, so eval, stage B and `where` now agree with it.
426. **Every read made while a test judges its own values counts (EVALUATION.md §7.2, §10.2, §10.3).**
     A poisoned top-level value read while a test evaluates and judges an `expect`'s subject, its
     kept literals that nothing stores included, or an `expect c` condition, fails that `expect`,
     naming the value; read by a statement, it fails the test (§7.2). Reason: whether a literal is
     stored must not change a verdict; the same read gave a pass unstored and a fail stored.
427. **An operand or index beside an error is checked against the error type (TYPES.md §1, §5.1;
     narrows 364's example).** The context-dependent operand of `==`, `!=`, `<`, `<=`, `>`, `>=`
     or `in`, when the other operand has the error type, and the index of a receiver in error, are
     checked against the error type: a bare name there is silent, since it could be a member or a
     key. An arithmetic operand stays reported, as does an index of a receiver whose key type is
     known (an optional refused with `E3402`). Reading a deprecated field in a type argument is
     `W3301` (TYPES §16). Reason: `progen-nightly` found an `E2102` that only the first error
     caused, and a deprecated read the warning missed.
428. **An assignment target that is no name is `E3017` (GRAMMAR.md §5.10; TYPES.md §12.7; GRM-20).**
     The left side of an assignment is a `var`, possibly indexed (`x[i]…`). A field (`x.f`) is
     `E3307`, and any other expression (`1 = 0`, `f() = 0`, `(i) = 0`) is `E3017`, variant `target`;
     a target the parser already refused (a recovery node) reports nothing more (TYPES §1).
     Reason: `check` accepted such a target silently, and evaluation then failed with an internal
     compiler error.
429. **A refused emit mode hides only what depends on the mode (CODEGEN.md §3.5, §7.9; ERRORS.md E8005;
     reads 213).** Under an emit mode `check` refused (`E8009`), every name check of that target
     (its own plan, the names a shared namespace holds, `#define` duplicates, `foreignDefine`)
     judges what the plans of every valid mode of that target have in common: a collision is
     reported when it holds in every mode and skipped otherwise. An unbuilt mode (`E8019`) still has
     no plan. Every operand of an `E8005` names a declaration by its qualified Canon name, never a
     generated name. Reason: a refused mode hid type clashes that hold in every mode, reported a
     let/const clash only one mode has, and some messages named a generated container or an
     unqualified value.
     [amended by 569] [amended by 612]

430. **An enum's strings are written once (CODEGEN.md §2.7, §3.5, §5.2, §5.3, §7.1; amends 383,
     393).** A generated enum holds one table of its Canon names and, only when one differs from its
     name, one of its wires; every other order is a table of indexes the generator sorts, never
     constant evaluation (a constexpr sort of 60,000 wires passes neither clang's step limit nor
     GCC's operation limit). C++: a closed enum, a kind enum and a table's id enum keep
     `detail::k<E>Names` (not for an id), `k<E>Wires` and `k<E>ByWire` (the ordinals by wire bytes,
     stable, in the smallest of `uint8_t`, `uint16_t`, `uint32_t` holding them) in an unnamed
     namespace of the `.gen.cpp`, in the name plan; `ToWire` reads the names when the wires are the
     names; `<E>FromWire` and `<Rec>IdFromWire` search `k<E>ByWire`; `IsRetired` reads
     `k<E>Retired`, the retired flags in declaration order (entry order for an id). An opened enum
     writes `k<E>WireNames` only when a name differs from its wire (`ToName` is then `ToWire`), its
     `k<E>Retired` flags in `k<E>Wires` order, and with `@codes` `k<E>Codes` (ascending) beside
     `k<E>CodeAt` (each code's position in `k<E>Wires`), which its `<E>FromCode` searches. A closed
     `@codes` enum whose codes are dense in declaration order (one member or more, each code the
     previous plus one) has `detail::<E>Ordinal` compute `code - first` in `uint64_t`, the member
     count past the last, without `k<E>Codes` and `k<E>CodeOrdinals`; other `@codes` enums keep
     383's search, `k<E>CodeOrdinals` in the smallest unsigned type. Go: `Parse<E>` of a closed
     enum, kind enum, id and branch enum searches `enumByWire_<T>`, indexes into the names' order,
     instead of `enumKeys_` and `enumFound_`; a dense `@codes` enum indexes by `code - first` in
     `uint64` and has no `enumCodes_`; an opened enum's one member table is `enumKeys_`,
     `enumMembers_` and `enumByCode_` index it, and `enumNames_` exists only when a name differs
     from its wire. Generated APIs and their answers are unchanged; a non-member's ordinal stays the
     member count. Reason: Sovereign's `.gen.cpp` held each enum string three times and named every
     enumerator once more (`kValues`), so DECISIONS 404 wrapped 32,335 macros there; after: about
     414,000 → 245,000 lines and 16.4 → 7.5 MB of `.gen.cpp`, 40.7 → 31.3 MB of Go,
     `text/vocab.gen.cpp` 4.56 → 1.00 MB, g++ 3.1 → 1.7 s on it. (Amended 2026-11-04 at the v0.3
     spec sync: `k<E>Retired`, `k<E>Codes`, `k<E>CodeAt`.)
     [amended by 620]
431. **The C++ JSON runtime reads a file in one pass (CODEGEN.md §7.5; WIRE.md §3.1; extends 361).**
     `ParseTextFile` and `ParseDataFile` read a text with one nlohmann SAX pass (`StrictCheck` given
     a document) that checks the byte rules, builds the document and records the Float32 tokens and
     key orders. A text that pass refuses (invalid, or holding a number out of a Float64's range,
     which nlohmann refuses before any callback) is read again by 361's scans, so every verdict and
     message is theirs. `StrictCheck`'s other constructors are unchanged (CODEGEN.md §1.3). A NUL
     byte, which nlohmann reads as the end of its input, never ends a text: `ParseTextFile` sends a
     text holding one to the scans, and `ParseDataFile` refuses a NUL after the document (`not a
     canon data file (invalid JSON)`), as the Go and TypeScript loaders did. A differential fuzz
     holds both readers to v0.2.0's, the NUL refusal its one listed difference. Reason: a valid text
     was lexed four times (1.6× to 2.4× slower on Sovereign's largest files read by generated C++),
     and the C++ data loader accepted `{…}\0junk`.
432. **A baked container looks its keys up in constant tables the generator sorts (CODEGEN.md §5.9,
     §7.3; extends 383, 392).** In a `baked` emit a table or keyed-list container holds its rows in
     a `std::vector` that `Build` sizes and fills; `Find` and every `FindBy<F>` are defined in the
     `.gen.cpp` and search `constexpr` tables `detail::k<C>Find[By<F>]Keys` of the keys sorted in
     C++'s order (bytes for strings, value for integers and durations, underlying value for enums,
     entry position for table ids and refs held as them, key order for other refs, a ref keyed by
     a ref by its leaf, 456), with the rows' positions `k<C>Find[By<F>]Rows` beside them, as
     `<E>FromWire` does; a table's `Find` goes through `<Rec>IdFromWire`. No key is copied into the
     heap and nothing is sorted at run time; the API is unchanged, and `data`-mode containers and
     `canon::KeyedList` fields keep their run-time index. Views of baked data and presence bits wait
     for v0.5's record layout: a record's storage is shared with packages that build it from files
     (323, 401). Reason: every baked `Build` copied and sorted its container keys on first use,
     though the generator knows them. (Amended 2026-11-04 at the v0.3 spec sync: the detail tables
     replace function-local arrays.)
     [amended by 619, 623]
433. **Top-level TypeScript values are built by calls a bundler can drop (CODEGEN.md §2.5 T22, §5.2,
     §8.1, §8.3; SPEC §15.4).** Every `Object.freeze`, `canonFreeze`, `canonList`, `canonTable`,
     `canonIndex`, `new CanonMap` and `new Map` that builds a module-level value is preceded by
     `/*#__PURE__*/ `, each call of a chain separately (a decoder's returned value is not). A
     generated module has no top-level expression statement and builds only immutable data.
     [amended by 631: `new WeakMap` joins the list; the decoders' private lookup caches] Reason:
     bundlers keep a top-level call they cannot prove pure, so a program that imported one constant
     of a generated module shipped every table of it (Sovereign's admin: 336 KB for 842 bytes of
     use); a mark covers its call and not its arguments, and esbuild and Rolldown do not know
     `Object.freeze`.
434. **TypeScript keeps its helper block in each file (CODEGEN.md §2.3, §8.1, §8.2).** A runtime
     module per output directory, as C++'s `canon_runtime.h`, is built only when the helper bytes
     repeated in a directory reach 10% of its generated TypeScript bytes, or one shared copy would
     shrink its gzip by 10%. Measured on the real project at v0.2.0: at most 6.3% and 6.1% of the
     sources, at most 3.2% of a minified, gzipped bundle. Reason: the saving is far below the
     threshold, and a shared module would end one `.ts` file per emit and change every TypeScript
     golden.
435. **Generated functions stay within a line budget (CODEGEN.md §2.11, §5.9, §7.3, §7.6; amends
     392).** No function a generator writes grows past 1,000 lines of body with the data's rows or a
     record's fields, unless it is one statement or one of §2.11's width-bound shapes (foreign
     readers, make hooks, tag switches, TypeScript readers). A longer body is cut between whole
     statements into parts of at most 1,000 lines that it calls in order: C++ `Build` (at most, no
     longer at least, 1,000) and a class's `detail::Decode` (`Decode<N>`, static members of
     `<P>Access`, whole fields), Go `build<Last>` and a class's `decode<T>` (`build<Last>_<N>`,
     `decode<T>_<N>`); TypeScript has nothing to cut. A statement is never cut. The readers of other
     packages' classes are outside the rule. An enum used as an `input` or as a lookup parameter
     reads the enum's tables. Reason: a Go `build` of 10,000 rows (90,411 lines) compiled in 17.3 s
     and 1.5 GB, in 1.7 s and 0.45 GB cut at 1,000; a C++ `Decode` of 3,000 fields took 42 s and 1.2
     GB under g++ -O2, 37 s and 0.64 GB cut; a Go `decode` of 3,000 fields 12.6 s, 1.8 s cut.
436. **C++ runtime copies carry a content stamp (CODEGEN.md §7.1, §7.4, §7.5; SPEC.md §15; amends
     CPP-05 of 19, and 415).** `canon_runtime.h` and `canon_runtime_json.h` name their inline
     namespace `rt_v1_<stamp>`, `<stamp>` the first 12 hex digits of the SHA-256 of their two
     embedded texts, and each copy, before its unchanged version guard, stops the compile with
     `#error` when a copy of another stamp is already included. Identical copies still meet in one
     translation unit; copies of two stamps linked into one program share no symbol and keep one
     evaluation-error handler each. The spec lists the text with `@CANON_STAMP@`. Reason: the guard
     was keyed by version while the text changed within `rt_v1` (v0.2.0 changed `Decoder::PathOf`),
     so a stale copy silently shadowed a newer one in a translation unit and two copies in one
     binary broke the one-definition rule.
     [amended by 626]
     Note (v0.5.2): `canon_c.h` follows the same rule: guard `CANON_C_V1`, stamp `CANON_C_V1_<12 hex>`, `#error` when
     a copy of another stamp is already included (727; CODEGEN.md §8a.8 CS-33).
437. **C++ `Decode` takes an `nlohmann::ordered_json` too (CODEGEN.md §5.13, §7.5; amends 290,
     384).** Every public `Decode` of a C++ `types` emit gains `static std::optional<T> Decode(const
     nlohmann::ordered_json& v, std::string& error)`, a call of the runtime's
     `detail::DecodeOrdered`: maps and nested tables keep the order the value holds, as `Parse`
     keeps file order; like `Decode` of an `nlohmann::json`, it sees no repeated key and no number
     token. Reason: 290's later item; without it nlohmann converted an `ordered_json` to
     `nlohmann::json` silently and the decode held key byte order.
438. **A constant of a variant's kind is written (CODEGEN.md §4.4, §5.1; ERRORS.md §1.4; amends
     292).** Its value is the kind enum's member: Go a `var` (the kind enum is opaque, §5.2), C++ an
     `inline constexpr`, TS a typed `export const` of the case's wire; lists and maps of kinds
     follow the list and map rows. `E8019` `VariantKindConstant` retires. Reason: 292 refused it
     only "until the generators write the kind enum's member"; they write it everywhere else.
439. **Output templates: an emit's `out` may name a root, and `project.canon` gives the path
     (GRAMMAR.md §7, §7.1, §5.3; CODEGEN.md §2.1; WIRE.md §2; ERRORS.md E1006, E1009, E1019, E8009;
     resumes 229's deferral; reads 215, 269, 424).** `project.canon` takes `out_templates`, a map
     from an emit target to a map from a declared root to a path template relative to that root,
     whose only interpolations are `{dir}` (the package path with `/`) and `{dotted}` (the package
     path as written); the parser accepts interpolations under this key only. An `out` entry written
     as a root name stands for that root's template for the emit's target, expanded for the emit's
     package (`@<root>/…`); the expansion is the entry for every later rule, reported at the name. A
     name with no template is `E8009` `outTemplate`, a quoted root name that has one `E8009`
     `outQuoted`. The Go package keeps 215's default, the last element of the expansion. Not taken:
     a placeholder or pattern for the Go package name (Go ties it to the last element; the one large
     project's names follow no single rule, and `E8005` already names the way out), `{first}` and
     case transforms (one consumer's layout), named groups of roots (17 distinct root sets, none
     dominant), refusing unused templates (a template writes nothing) or literals equal to an
     expansion (a literal pins a path). Reason: 158 of 185 Go `out` entries, 48 of 51 TS entries and
     109 of 111 view entries of Sovereign's Resource repeat `@<root>/<that root's layout>/<package
     path>`; a typo in one entry wrote a wrong directory silently.
440. **`canon lint`: advisory lints for agents (API.md §5.7; CLI.md §1, §3.19; ERRORS.md W00xx;
     IMPLEMENTATION-PLAN §3, §8.1; follows 3, 21, 274; precedent 322, 396).** `canon lint
     [packages…]` reads the analysis `canon check` makes and reports, as warnings `W0001`-`W0008`
     that no other command reports: a legacy type prefix in a field name, numbered sibling fields a
     list would hold, a String limited to enum member names, an authoring-note wire name an output
     writes, canon's marker words in a source string, entry files off their `@files` path, a source
     file over 5,000 lines held by one `let`, and a C++ name a text output or a loaded header
     `#define`s with no guard. It never changes `check`, `build` or their exit codes, so a
     `--max-warnings 0` gate is unaffected. Output is JSON lines whatever `--format` says (274).
     `--fix` prints, before the findings, one complete `canon edit` request per finding one request
     fixes (`W0001` only, and only where no `@text` result reaches the field: a `renameName`), based
     on the revision linted; it never prints or writes a package (188). `Project.Lint` is additive
     (IMPLEMENTATION-PLAN §4 review rule, as 396). Decided out: an integer field holding only 0 and
     1 (half its findings on Resource are counts, and its advice would change a type), and the `{k:
     true for …}` idiom (a map of `true` is Canon's only constant-time membership). Reason: the
     2026-10-12 Resource review counted these smells by hand, DECISIONS 3 and 21 had no check, and
     the 2026-10-29 macro clash (Case 2) had a remedy but no detection.
     [amended by 549]
441. **NFR-01's edit targets follow the robustness-bearing code (IMPLEMENTATION-PLAN §7.6; amends
     261, 382).** `Edit` p95 ≤ 450 ms (v0.2.0's A/B, 0.343 s, × 1.25 rounded up to 50 ms, 382's
     rule); `Evaluate` p95 is reported, not gated: whichever call first needs the snapshot's
     analysis pays it (382). A miss blocks a release only as a regression, as 382 says. Reason: both
     targets failed on every tree since v0.1.5 (Evaluate's meaning moved when the analysis did,
     ADR-0021 §6), so the gate gated nothing.
442. **`E8005` names the way out that works (CODEGEN.md §7.9; ERRORS.md E8005; amends 403).** A name
     built on the Canon name of a field, a fn or a parameter is `foreignDerived`, as one built on a
     value's is; a name the generator fixes is the new variant `foreignFixed`, whose way out is a
     use of a type of the defining package; `<Element>Row` names its record; a name met in several
     ways is one finding per way; a define that `E8011` refuses is no define here. Reason: "rename X
     with @cpp(name:)" was followed for `Data::<fn>` and the same finding returned, and a name met
     two ways needed two builds (v0.2, log-2026-11-01).
     [amended by 551, 569]
443. **A target annotation on a local declaration is `E1118` (GRAMMAR.md §8.3; TYPES.md §3.7; amends
     390).** A `@go`, `@ts` or `@cpp` annotation on a `local` declaration, or inside one, is
     refused, as `@cpp(defines:)` is. Reason: nothing generates a local declaration, so the
     annotation, even an invalid override name, was accepted and ignored; Sovereign has none in
     8,600 files.
     [amended by 550]
444. **A default that reads a field of a record literal is checked as its literal (TYPES.md §7.4,
     §15; amends 412).** Reason: `x: Int(1..3) = (T {}).a` with `a = 5` passed `canon check`, and
     every `types`-mode decoder wrote the 5 unchecked for an absent key (399 trusts defaults to be
     checked).
445. **A long-lived Project does not grow with its edits (API.md S4; amends 351).** A snapshot entry
     that only a writer pinned (an edit's staging name), and that no read asked for, is dropped at
     the next refresh once its name no longer exists. Reason: every edit staged its file under a new
     unique name (351) and the snapshot kept both entries forever: 2 entries and a full refresh
     `Stat` per edit, 17.8 MB after 2,000 edits.
446. **Unstored dependent literals are judged, once, whatever a binder's name (EVALUATION.md §5;
     TYPES.md §11.6; amends 408).** A record or case literal with a dependent field is judged where
     it is built when no stored value judges it, as a kept-map literal is; and two dependent-map
     types that differ only in a binder's name are one type for the residue walk. Reason: `W { n: a,
     v: 4 } == w` was silently false while the stored literal gave `E3802`, and whether a literal is
     stored must not change a verdict (426); a binder's spelling changed a budget verdict (265).
447. **Verification's `where` runs are free (EVALUATION.md §12.1; amends 148).** Every run of a
     `where` predicate that stage B makes costs nothing, whether or not a conversion ran it on that
     value first, and a kept literal it builds is judged free; each run is capped at the budget.
     Reason: 148 freed only re-runs the conversion paid, but the first run on an amended value is
     also stage B's; charging it would need per-value conversion tracking and would move `E4401`
     verdicts under layers.
448. **An error outside every `expect` fails its test (EVALUATION.md §10.4; CLI.md §3.5).** A soft
     error finding a test's own statements produce outside every `expect` subject and condition
     fails the test without stopping it, one failure line per finding; a warning there neither fails
     nor shows. Reason: a test passed while its own `let` held 9 in `Int(0..=5)`: a false green.
449. **`canon test` reports its own static findings as `check` does (CLI.md §3.5; API.md §13.2;
     amends ADR-0004).** It prints the errors of phases 1-2 of every loaded package (as before) and
     the warnings of the selected packages, its file-read warnings (`W7101`) included, before its
     report, honours `-q` and `--max-warnings` (exit 4), and `TestResult.Check` carries them.
     Reason: it printed no warning, `W7101` included, and ignored the global `--max-warnings`.
     (Amended 2026-11-15: the errors are those of phases 1–2 of every loaded package and of
     project.canon, and the warnings those `canon check` with the same selectors reports (the
     selected packages', project.canon's and a selected orphan directory's), the inactive layers'
     included; CLI.md §3.5, API.md B5.)
     [amended by 553]
450. **A String-keyed keyed list's word key starts an amend line (API.md §6.4; EVALUATION.md
     §9.2).** Reason: `b.n: 9` parses and applies, but the edit engine refused to write it
     (`layer`), a ban with no way out (305).
     [amended by 563]
451. **A build's outputs are judged as inputs before they exist (CODEGEN.md §2.4; amends 341).** A
     `load.dir` pattern that matches a path one of the build's emits writes is `E8026`, whether or
     not that file exists yet; the way out is a narrower pattern, or an `out` outside the load's
     base. Reason: the first build passed and wrote the file, and the second refused it (`E8026`),
     so a build's own output broke the next check.
452. **Compiler 0.3 reads language 0.1 (SPEC §3.1; amends 422).** Compiler 0.3.0 accepts every
     `canon: "0.1"` project; v0.3 changes generated code and adds a project-file key
     (`out_templates`), a root name in an emit's `out`, a command (`canon lint`) and refusals
     (`E1019`, `E8009` `outTemplate`/`outQuoted`, `E1118` for a local's target annotations, `E3204`
     at a record-literal default, `E8026` before the output exists, unstored dependent record
     literals judged, `E8005` for the new reserved generated names, `E8011` for the new runtime
     identifiers), and changes no existing source's meaning, so `canon: "0.2"` stays `E1001`.
     Reason: 422's rule, applied again.
     [amended by 568]
453. **A constant with no constant form in a target is refused there (CODEGEN.md §5.1; ERRORS.md E8019).**
     A constant of an optional type is `E8019` `OptionalConstant`, and one of a ref type `RefConstant`,
     in every go and cpp emit (TypeScript writes them, `T | null` and the key); a constant whose type
     holds a dependent type, in a list, a map or an optional too, is `DependentConstant` in every go,
     cpp and ts emit. One finding per constant: `DependentConstant`, then `RecordConstant`, then
     `OptionalConstant` or `RefConstant`. Each way out names a record let (a let of `T?` or `ref` is
     `E8015` in data mode). A list or map holding optionals or refs is unchanged (385). Reason: v0.3
     run (KIND's review, then OPT-CONST's probe): such constants crashed the Go and C++ generators,
     and a dependent one the TypeScript generator too.
454. **A fold builds a body only once its `where` predicates are checked (TYPES.md §7.4, §15; amends 150,
     444).** A constant expression, a field default or a bound may build a record or a case once its
     fields are resolved, its defaults checked and the `where` predicates of its field types (through
     aliases, refinements, collections and type functions) checked; a fold that reports any finding,
     a storage finding included, breaks its owner (a record, a constant), and its findings quote the
     predicate as stage A does, so the two are one finding. Reason: v0.3 run (DEFAULT-FOLD's review):
     a default reading `(T {}).a`, and on base `const C = (T {}).a`, crashed the checker when `T` held
     a `where` field, and a failing predicate was then reported twice.
455. **A rename keeps the wire of a field reached through a dependent type (API.md E34).** A record or
     case reached from a load's expected type or an output's declared type only through a dependent
     field (a type function's arms and body) or a dependent map's values is reachable for E34, so a
     renamed field of it gets its old wire name as `@json`'s argument. Reason: v0.3 run (LINT-CORE's
     review, fixed in LINT-DATA): such a rename wrote no `@json`, and the data already on disk no
     longer decoded.
456. **A ref keyed by a ref is read at its chain's leaf key (TYPES.md §4.1, §9.1, §10.2; WIRE.md §5.8,
     §5.9; CODEGEN.md §5.6, §5.8, §5.9; VIEWMODEL.md J10, J12; amends 432).** When a ref's target is a
     keyed list whose key field is itself a ref, every rule that reads "the key field's type" or "its
     wire" reads the chain's leaf: the first key down the chain that is not a ref. A literal written for
     such a ref is a literal of the leaf's type (an integer for an Int leaf, a member name for an enum
     leaf). It is written on the wire as the leaf's wire (an enum member's wire; with
     `@json(codes)`, its code), and sorted, searched and compared as the leaf is. That applies in
     check's `E3317`, `verify`, `canon edit`, the generators' baked tables, load-error texts, branch
     tables and literal unions, and the view model's `keyType`. A ref held as another package's table
     id is searched by its wire wherever the owner's entry order is not known, as 432's foreign `Find`
     is. Deciding a literal's form reads the leaf, so a cycle through a still-resolving chain is
     `E3008`, as it is at one level (§10.2). One level is unchanged. Reason: v0.3 run (BAKED-FIND's
     review, then CPP-NESTREF, WIRE-NESTREF, CHECK-REFCHAIN and VIEWS-REFKEY): each of these sites
     read one level. That wrote a member's name for its wire, so a build's own data no longer loaded.
     It also wrote C++ that did not compile, raised a false `E3317` and missed a real one, and refused
     an integer literal.
457. **A `.gen.cpp` includes every package it names that its header does not (CODEGEN.md §2.7,
     §2.8).** A C++ `.gen.cpp` includes the header of each imported package whose names it writes and
     its own `.gen.h` does not include, right after `"canon_runtime_json.h"` (or as the imports of
     the runtime group in a baked file), in byte order. Including one its header already reaches
     changes nothing. A `.gen.h` still includes only the packages it names. Reason: v0.3 run
     (GO-NESTREF's widened compile matrix, then CPP-READERNS): a reader of a class owned by a baked
     package named the discriminant enum of a data-mode library in its branch table. The owner's
     header holds only the ref's key, so no header reached that library and the reader did not
     compile. The generator recorded the name only after the header was written.
458. **`E8005` `derived` applies when no single override separates the two names (ERRORS.md E8005;
     CODEGEN.md §3.5; amends 203, 442).**
     A collision of two generated names is `derived` when no single `@<target>(name:)`, on either
     origin or on an owner they share, changes one of the names without the other. That covers:
     - a value's container, its schema constant and its lookup tables;
     - a C++ `FindBy<F>`;
     - the per-arm names of one dependent type (Go `<T>Branch<Arm>`, `As<Arm>`; C++ `<T>_<Arm>`,
       `As<Arm>`, `k<C><F>Branches`);
     - such names met by two packages sharing one C++ namespace.
     Names whose owners differ stay `both`, since an owner's override separates them.
     When one pair of items meets in several names and any of those meetings is `derived`, the pair
     is reported once, at that one (after `reached`, `finder` and `idType`): a Canon rename fixes
     the pair whole, while an override would fix one name and leave the next build to report the
     other.
     Under a refused mode (429), a pair is reported when it collides in every valid mode, and its
     `derived` meeting counts only when every mode has it.
     Reason: v0.3 run (CPP-FINDBY's and E8005-DERIVED's reviews): "rename one of them with
     @cpp(name:)" was given where no override separates the names, and a pair that met both ways
     needed two builds.
459. **`for` also joins after a brace-literal item, and a renamed key keeps its comma (FORMATTER.md
     §6.1, §13; GRAMMAR.md §4.3, §5.11; API.md M6; WIRE.md §5.7; amends 211).** In a brace list
     written one item per line, an entry or named item whose first token is `for` keeps a comma after
     the item above, as one starting with `and`, `or`, `in`, `is`, `else` or `where` does: without it
     GRAMMAR §5.11 reads the `for` as a comprehension over the item above. A `for` statement in a block
     takes no comma. The commas are computed once over the final order of a rewrite, so a Replace that
     renames an item's key adds or drops the comma on the item above, as an Insert, Remove or Move
     does (M6 counts that comma as the edit's). `canon edit` refuses `true`, `false`, `none` and `self`
     as a key it writes where GRAMMAR §4.3 forbids them (a table literal, an `entry` declaration),
     with a value error that names its reason and its way out. An amend line may name them, since
     §4.3 does not reach it and a layer must be able to amend a JSON table's such entry (305). A JSON table key is any Canon word, the
     reserved ones included, as the decoder reads it (WIRE.md §5.7's "identifier" means a word).
     Reason: v0.3 run (EDIT-REFKEY's probe, then EDIT-KWENTRY): renaming a table-literal entry to
     `for` ended in an internal "does not parse in its place", and the formatter broke such a list.

460. **A negated literal is judged by its negated value (TYPES.md §5.1, §5.3, §7.2; GRAMMAR.md §2.4).**
     A static range check (`E3201`, a refinement's `E3204`, a `ref`'s leaf key) judges `-e`, where
     `e` is a literal (parenthesised or negated again), by the value the negation yields, as for the
     folded token: `let x: Int8 = -(128)` fits, `-(129)` reports `-129`. The operand is still a 64-bit
     `Int` (§7.2: in expressions every integer is `Int`), so `-(9223372036854775808)` is `E3201` on the
     operand with or without an expected type, and `-(-9223372036854775808)` is `E3201` on its value
     `9223372036854775808`; a `Duration` negation is computed without wrapping. A literal's own
     status, a key literal (§4.1) or a `Float` literal (`E3311`), keeps the token definition of §5.3:
     `-(128)` is no key literal. Reason: v0.3 run (RELATED-NOTE, CHECK-LEAFLIT): the checker judged
     the operand against the stored type (a false `-(128)` finding, `300` reported for `-(300)`), and
     the first fix let `-(2^63)` reach evaluation as an internal error.
     [amended by 582: where a float is expected, a negated integer literal is the negated float literal]

461. **A literal union refused by `E3002` is the error type, judged only from a conclusive read (TYPES.md
     §1, §5.3, §13.2).** A string literal that is none of a union's literals is an `A` (§13.2), so §5.3
     checks it statically against `A`: its refinement, and for a `ref`, its leaf key (456). A union whose
     alternative its resolution refuses (`E3002`) is the error type for every value checked against it, so
     a type finding never cascades into a value finding, in any order of checks. The union is judged once,
     when a literal not among its literals first meets it or at the package's end, and never from an
     inconclusive read: while its ref chain is still resolving it is not yet refused. Judging a union never
     forces a ref resolution the value's own typing would not (456's `E3008` scope). An `E3201` on a
     negation's operand, or on a negation's value whose `Int` limit is not the declared type, names no
     declaration (API.md F12): `let q: Int8 = -(-9223372036854775808)` reports "does not fit Int"
     with no note. Every other range finding, an `E3201` against the declared type or an `E3204`
     against a refinement, keeps the declaration's note. (Amended 2026-11-04 at the v0.3 spec-sync review.) Reason: v0.3
     run (CHECK-LEAFLIT rounds 4-7): the union check first cascaded `E3201` after `E3002`, then forced
     a ref chain (a new `E3008`), then lost a union's own `E3002` judged mid-resolution.

462. **A refusal names a way out only when following it makes the edit pass; one rule for a layer
     line's non-literal nodes (API.md §7.2, W5, W11, W11a; follows 273, 305, 411).** `NotEditableError`
     carries `Detail`, the way out, printed after its reason. An edit way out prints only from an
     allowlist, each pinned by a test that follows it and shows the same op then passing:
     "replace the expression with a literal" and "… or replace the load(…) with a literal" for a Set,
     a Reset whose base value has a literal form, an `AddEntry` into a table or map, and a `Remove` of
     a table or map entry the layer states (not in a `@stable` table); "make the edit without an edit
     layer" when the same op passes with no edit layer and its target takes it (a promise about the
     base edit alone); "remove that line first" for a `Rename` blocked by exactly one layer line.
     "edit the data file directly" prints for every `layer` refusal at or below a load in a layer,
     except a `Rename` or `Move` of the load's own node. Nothing else prints one. `Editable` and
     `Apply` give the same reason and `Detail`; active and inactive layers do too, except
     "make the edit without an edit layer", since the base verdict itself depends on the layer, and
     the inactive-layer limits 273 decides: an `AddEntry`, and the `Remove` of a list element inside
     a line, are `layer` (no path reaches the entry to undo it), and an edit inside a typed literal
     line `T { … }` is `computed`, as are an `AddEntry` or a last-entry `Remove` in a collection
     beside a call or load, and a field a literal leaves out whose default reads a sibling field
     (the inactive session cannot see the line's other values). When both a literal way out and "make the edit without an edit
     layer" would make the op pass, the literal one prints, since it keeps the layer's intent; "make
     the edit without an edit layer" prints for a `layer` refusal only, never a `computed` one. Every
     non-literal node of a layer line, a load of any form or an expression, the line's own value or
     nested in its literal, follows one rule: at the node, Set, Reset and Remove are `computed` (an
     Undo cannot write the node back, 273) and every other op is `layer`; below it, a load is `layer`
     (its data lies outside the layer file, 411) and an expression `computed`. §7.2's `format` row is
     for base sources. A literal subtree of a line is judged and rewritten on its own, beside a load,
     an expression or a spread (this reverses log-2026-11-01 EDIT-OWED "S on the inactive path"; 273's
     "a spread included" is the line's spread text, which such an edit leaves byte-identical). With the
     edit layer inactive, a Set, Reset, `AddEntry` or `Remove` through it is `computed`, with no way
     out, when the declared type of the root it amends holds a dependent type anywhere (not through
     refs): 273 types such an edit against the declared type, and a dependent type has none without
     the layer's own drivers. Comments never change a verdict. Reason: v0.3 run (EDIT-WAYOUT rounds
     1-3d): printed ways out that failed once followed, Editable/Apply and active/inactive splits, an
     internal error on an entry Set, and inactive edits that broke a dependent type once active.
     (Amended 2026-11-04 at the v0.3 spec-sync review: the inactive-layer limits of 273; the literal
     way out first; the no-layer way out for `layer` only; EDIT-LAYERPARITY's inactive limits.)
     (Amended by 591.)

463. **An edit's re-check also covers every declared layer the session does not apply (API.md E17a,
     E18, E19, F7, F11; amends 273).** Besides the session's own re-check, for each layer L that the
     re-checked packages or any package they import (directly or not) declare and `Options.Layers`
     does not activate, in name order, the re-checked packages importing a declarer of L (the declarer
     included) are analysed once more with L stacked last (`Options.Layers` then L; EVALUATION.md §9.1
     bounds no order, so each such layer is checked singly). A finding of that analysis the re-check
     does not have joins `Findings` and counts for E19 as the re-check's own: the edit is refused, or
     written and reported with `AllowErrors`, a `DryRun` alike; since E19 refuses on any error of an
     affected package, a layer already broken refuses its packages' edits as a broken active layer
     does. Two findings are the same when their code, located span (display path, lines, columns),
     path and message are equal; the lists are compared before any cut, and each package's merged
     list is then cut once (F7), its counts recomputed. A finding names the layer whose amendment
     produced its value (F11), else L. What these analyses consult joins the staleness check (S5).
     They run without the build cache, so the session's lineages stay. Measured on a 200-entry
     synthetic package: an edit's re-check takes about 13, 20, 60 and 313 ms with 0, 1, 10 and 50
     inactive layers; robustness before speed, and filtering by amend path missed cross-root checks.
     `canon check` is unchanged (a question for Louis; superseded by 469, 2026-11-05). Reason: v0.3 run (EDIT-WAYOUT review,
     EDIT-ALLLAYERS rounds 1-2): a base edit passed while breaking an inactive layer (`E3802`,
     `E1905` once it was activated).

464. **A finding's related note names the value's holder, and its layer is the amendment that
     produced the value (API.md F11, F12; EVALUATION.md §9.3, §13, §14).** A value stored, amended or
     verified names in its related note its holder: the innermost field, let, parameter or `fn` return
     annotation whose declared type it is stored into, for an element, a map key or value, a table
     entry, a `ref` and a dependent branch alike, refinement, range, ref (`E3501`, `E3502`), key
     (`E3102`) and dependent findings alike; a refinement, alias or application written inside that
     type is named only when no declaration holds it. Evaluation and verification so give one note
     whatever the source order (§14). `Layer` is blame, not text: a value an amendment's right-hand
     side builds, or a call, lambda, default or `where` computes while it runs, carries the
     amendment's layer, as does an `E1905` its path raises; a default §9.3 step 3 re-derives takes the
     layer of the last amendment that changed a field it or its type's arguments read (by name, `self`
     or another such default), else none. An edit counts a value as stated by a layer only when its
     origin is that amendment's right-hand side or text in the layer's files, so no edit verdict
     changes. Reason: v0.3 run (EVAL-AMENDNOTE rounds 1-6): amend elements had no note, eval and
     verify named the refinement and so depended on source order, findings under a layer's
     right-hand side named no layer, and a re-derived default lost an earlier layer.

465. **`self` in a field default reads only an earlier field, and every other use names its way
     out (TYPES.md §3.3, §8.3, §15; ERRORS.md E3010; follows 305).** In a field default, `self.f`
     (parentheses aside) for a field declared before the default is that field, as the bare name
     is; anything else on `self` is `E3010`, whose variant names the way out: a bare `self`, a later
     field or the field itself is `notEarlier` ("name an earlier field"); `self.kind` and `self is c`
     in a case's body are `ownCase` ("write the literal, the case is known here"); `self.id` and
     `self.retired` are `entryKey` ("write the value in the entry"); a user function, a package `let`
     and the rest stay `other`. `is` on a non-variant is `E3605` wherever it stands. Evaluation,
     generators and views read `self.f` exactly as the bare name, and a fold that meets `self` with no
     record stops silently. Reason: v0.3 run (EVAL-AMENDNOTE review, CHECK-SELFDEFAULT): check judged
     only bare names, so a valid `self.port` default ended in an internal error in `canon explain`,
     and an invalid one in `canon check` itself.

466. **A base edit made while layers are active is planned on the base alone (API.md W8, W10, E6,
     E22; follows 273, 462, 463).** Without an `EditLayer`, while layers are active, an edit plans what
     it writes and its Undo, values, types, materialized literals, E6 and every inverse, on an
     analysis with no layer: a base file holds base values, never one a layer amended, and a dependent
     value is typed by the base's driver. The session's analysis still judges the verdict rows that
     depend on layers, and the re-check (E18, E19) judges the layers. Such an edit is `layered`
     (naming the layer) when its path is set by an active layer (W10), including a path whose
     deepest prefix the session resolves was replaced by a layer and a path an active layer's line
     names though that line is in error; when it is a `Move` in a collection an active layer
     addresses by position; and when it writes a field a spread supplies, or into it (a `Set`,
     `Reset`, `Remove` or `SetCase` of the field, an `Add`, `Insert` or `AddEntry` into it), or is a
     `Set`, `Reset` or `SetCase` of a whole record or case literal written beside a spread, while an
     active layer amends such a field's source at, above or below it, through any chain of spreads
     across roots and packages: the edit writes an override and its inverse could only write
     another, either one hiding the layer (amended 2026-11-05, EDIT-SPREADGROW; it named only `Set`,
     `Reset` and `Remove`). A `Move`, `Rename`, `Retire` or `Remove` of an item below such a field
     has left the source tree (W3): §7.2's `computed` row applies first, or `layered` where a layer
     sets the item itself, so no accepted `Move` hides a layer; with an `EditLayer`, these ops are
     not offered the edit without an edit layer as a way out (462). Under E6 a value is the
     field's default only when it is the default in both the base and the session; otherwise it is
     written. An edit whose E23 Undo an operation would refuse is refused before anything is written,
     with that refusal's reason, except where 273 returns a plain Undo unverified (`AllowErrors`, a
     root the edit leaves uncomputable). Reason: v0.3 run (EDIT-MATERIALIZE rounds 1-5): a base Set
     under an active layer wrote the layer's value into the base file, and three ways of building a
     base view out of the session's values each missed a shape.
     (Amended 2026-11-15: a `Remove` whose inverse N2 cannot place is refused before anything is
     written as `ErrNotEditable` `order` with a way out, not with the inverse's `ErrBadValue`,
     570.)

467. **An edit beside a spread writes only the field it edits (API.md W9, M6, E22, E23; follows
     466).** A field the spread still supplies is the spread's value (EVALUATION.md: a literal
     evaluates its spread, then its written fields, then the defaults of the remaining fields) and is
     never written by an edit of a sibling field: only the edited field gets its override. W9's
     explicit default stays for a `Reset`, a `Set` to the default and the fields a record-level `Set`
     leaves out. The Undo of a record-level `Set` carries the spread-supplied fields as written, so it
     restores every value (E22 restores values: a field it writes explicitly no longer follows the
     spread's source afterwards). A record-level `Set`, `Reset` or `SetCase` beside a spread (a case
     literal's spread included) is `layered` when an active layer amends a field the spread
     supplies, as a field edit is (466; `SetCase` amended 2026-11-05). Reason: v0.3 run
     (EDIT-SPREADUNDO): a sibling's computed default was written as an override that the Undo could
     not remove.

468. **`Origin.Text` is the value as evaluated, before verification (API.md §5.2; CLI.md §3.7;
     EVALUATION.md §9.3, §13).** The text an origin records is the value it produced as evaluated,
     before an amendment and before verification's conversions (a dependent type's, §9.3 step 4): an
     amended base has no verified form, so the text does not depend on whether some layer amends a
     sibling. `Analysis.Produced` follows an amendment's copy, verification's copy and any rebuild of
     those back to the value first produced; evaluation's own storage-point conversions (§4.3, a
     `Float32` rounding) are part of the value as evaluated, so a plain `Float32` field shows its
     rounded value and a dependent one, which only verification converts, the value as written. Reason: v0.3 run
     (EVAL-PRODUCED): `canon explain` and `Origin.Text` showed the layered value where they promise the
     base, once verification had rebuilt it.

469. **`canon check` evaluates every declared layer (Louis, 2026-11-05; EVALUATION.md §9.1, CLI.md
     `check`, API.md; follows 463).** Besides the layers a run activates, `canon check` evaluates each
     other layer the checked packages (or a package they import) declare, singly, stacked last on the
     active ones, as an edit's re-check does (463). A finding new under such a layer counts as any other
     and names that layer (F11), so "check passes" means every layer of the project evaluates. The
     language's rule, not an option. Reason: a layer broken by a hand edit or a merge (an amend path gone,
     a value that no longer fits) stayed invisible until someone activated it, while edits already
     refused to break it (463).

470. **`Info` records a map literal's symbolic key (Louis, 2026-11-05; IMPLEMENTATION-PLAN §4.7, frozen
     contract).** A map literal's bare-name key that names an entry (`{ second: 1 }` against
     `{ref aa: Int}`) is recorded in `Info` by an additive field, so go-to-definition, references and an
     LSP rename reach it; no existing field changes. The same holds for an amend line's `.k`
     naming an entry of a keyed list (the let's collection at its field path; after an entry, the
     collection the last record field holds). Each is keyed to the collection the same name written
     as a value gets in `Keys` (a ref chain's target, read at its leaf, 456). A keyed list reached
     through a variant case's field, a map value or a list element (after any step that is no record
     field) has no `types.Collection` form, as a value or as a key, and stays outside the invariant in
     v0.3 (v0.4 widens `Collection`). Reason: §4.7's "every identifier is in Defs,
     NameUses, Uses, Keys or Symbols" failed for it (v0.3 run, Info frozen-contract call).
     [amended by 558]

471. **A base edit's E6 judges a record by its value filled with defaults; a `partial` JSON object
     keeps its unknown keys (API.md E6, M8; FORMATTER.md §14.2; follows 256, 462, 466).** A value is
     the field's default when, with every member it leaves out filled by its default, it equals the
     default (TYPES.md §7.5); a default reading parameters is computed with the parameters the
     applied type binds. When that equality cannot be decided, the edit is refused `computed`, judged
     for the operation's own target only. In a JSON object, a `Set` to the default or a `Reset`
     removes only the keys a field of the record claims: keys no field claims are kept in place
     (after their nearest surviving predecessor, else first), the default's members that differ from
     the type's are written beside them so the object decodes to the field default, and the field's
     key is removed only when no unknown key remains. A change of variant case removes the old case's
     claimed keys, writes the new case's tag first and its default members after it; where a kept
     key and a newly written key claim the same slot, the kept key comes first. An edit whose default
     cannot be written so is refused `computed`; nothing is ever lost silently. Reason: v0.3 run
     (EDIT-E6RECORD rounds 1-5): `{}` records were written instead of removed, unknown keys were
     dropped, and a case tag was lost beside an inline field.

472. **Every declared layer is evaluated by `canon build`, `canon test` and a watch too; a finding
     raised under two layers is reported once per layer (API.md R2, F7, B1a, B5, W13, E18; CLI.md
     §3.3-§3.5; follows 449, 463, 464, 469).** `build` runs `check`, so an error an inactive layer
     adds blocks code, data and the lock (B1a). `canon test` reports the inactive layers' warnings
     as `canon check` does and `--max-warnings` counts them; their errors stay out, as B5 keeps
     only phases 1-2 errors (449). A watch event's findings are `Check`'s on its snapshot: after an
     edit it reuses the re-check's layer analyses, after a change on disk it runs the same pass. A
     finding is merged once within a layer; under two layers it is reported once for each, naming
     each, since fixing one layer does not clear the other (the layer is blame, 464). Reason: v0.3
     run (CHECK-ALLLAYERS rounds 2-4): one verdict for check, build, test and the studio's live
     findings.

473. **A code ref through a field's keyed list is judged by the entry's identity (API.md R7; TYPES.md
     §6.3, §9.4; follows 410, 411, 470).** R7's "its receiver resolves statically to that element's
     instance" means the receiver's field holds that very entry: a spread copy holds its source's
     entries (410), so a read through the copy is a ref of the source's entry. An optional field
     holding a keyed list or table keeps 411 (its entries take no field identity, no level-1
     candidate); a rename still finds a static read through it, a parametric record's included, by
     the field it is read through and the entry that field holds, so renaming such an entry rewrites
     its value reads as a plain field's rename does. Reason: v0.3 run (EDIT-RENAMEOPT): the rename
     missed `aa.second.oo?.x` and E19 refused it.

474. **An edit whose Undo an operation would refuse is refused before anything is written (API.md
     E19, E21, E22, E23, W5, V13; clarifies 273 and 466).** 273's plain Undo returned unverified
     exempts only the verification of values: each inverse is still judged as `Apply` would apply
     it. With `AllowErrors`, an edit one of whose inverses an operation would refuse is refused with
     that refusal, named by the first operation on the inverse's line (W5); every refusal counts
     (`layered` where the edit leaves an active layer's line below the path in error, `ErrNoValue`
     where E19's source repair does not reach the inverse: a let a layer amends, a field below a
     record let, a whole root table, a `load.dir` table), returned as it is (`errors.Is`). Without
     `AllowErrors`, a root the edit leaves without a value, or a layer line it breaks, is the
     re-check's: E19 refuses with the result and the findings (the layer's `E1905` names it). A
     Draft (V13) is never written and is never refused for its Undo (clarified 2026-11-28: wherever the refusal is decided, Apply's checks of its inverses and the path verdicts that exist only because a Remove's Undo could not re-add the element, API.md N1, N4, DECISIONS 583, 591; `Editable`, which knows no Draft, and the same op made as an edit still give them; FILES-EDIT). The check for an active
     layer's line near an inverse runs in `Apply`; the no-value check runs after the re-check, on
     its own analysis, and replays the Undo only when an inverse lands on a root that analysis has
     no value of, so a clean edit adds no analysis (E17a, NFR-01); it relies on an amendment never
     giving a value to a base that has none. `Editable` is path-only: a refusal that depends on the
     value (a `SetCase`, a `Set` to another case, an optional to `none`, a list shorter than an
     amended index) is `Apply`'s alone. Reason: v0.3 run (EDIT-SETCASEUNDO rounds 1-5): such edits
     were written with an Undo that could not be applied.
     (Amended 2026-11-15: a `Remove` whose inverse N2 refuses is refused `ErrNotEditable` `order`
     with a way out, not with that refusal (`ErrBadValue`), with `AllowErrors` or without; a
     Draft is still never refused for its Undo, now for every Undo refusal made while the edit is
     applied too, 570.)
     (Note, log 2026-11-28, DRAFT-UNDOALL: the Draft keeps the edit's `computed` refusal only where
     its own write cannot be computed faithfully: a `Set`, `Reset` or `Remove` at a non-literal node
     of an edit layer's line (a load of any form, a call or any expression, the line's own value or
     nested in its literal), and a `Reset` or `Remove` of an expression nested in an active edit
     layer's line, and a `Remove` of an entry its spread supplies: no write path rewrites such a
     node in the layer file, and one writing the load's data instead would break W11. A refusal of
     the edit's own forward text (a branch Canon would read otherwise) and 466's hiding of a layer
     by the edit's own override, a `SetCase`'s given fields included, are no Undo refusals and
     refuse a Draft too.)

475. **A value for an applied or dependent type is typed against the branch its record computes
     (API.md V1, V2; TYPES.md §11.4-§11.6; WIRE.md §5.9; follows 171, 307, 411, 471).** A list,
     record, map or case literal an op gives, at any depth, is typed against the branch its record
     computes in the state the earlier ops left, the applied type's parameters bound, a dependent
     map's binder bound to each value's key as the decoder binds it. Bound for a JSON source, a
     branch that cannot be computed is a `ValueError`: 171's first branch is Canon text's only, the
     decoder always reading the computed branch. An optional type-function argument reading `none`
     computes `Never`, as 307 and the decoder do: a literal there is a `ValueError`, `none` is
     accepted where the field is optional, and an `Insert`, `Add` or `AddEntry` into a container
     computing `Never` is `ErrBadOp`. Until typed literals in `Source` land, bound for a Canon
     source, a value whose dependent position computes a branch other than the one 171 reads its
     text as is a `ValueError` (`Source`, `Obj`, `List`, `Map` or `Case` at top level and nested, a
     `FromJSON` value at every depth, an edit layer's `Set`; a bare case is never readable at a
     dependent position); a position whose branch cannot be computed (an inactive edit layer, W11a)
     or computes `Never` is left to the typer and the re-check, and a write into an existing typed
     literal of the same type, keeping its name (M6), is allowed. `Insert` and `AddEntry` items stay
     with the re-check (`E3802`, `E2102`). Reason: v0.3 run (EDIT-TYPEAPPSET rounds 1-7): the Undo of
     a `Reset` could not be typed, and a write on another branch was dropped by the cascade or left
     an Undo that could not apply.

476. **A whole-table `Set` of a root stable table locks the ids it adds and never drops a held one
     (API.md E4, E20, E22, E23; LOCK.md §4.1, §5; follows 232, 474).** Each id the table lacked
     before the `Set` is recorded for its lock lines exactly as an `AddEntry` of the same entry
     would be: the same `table` and `field` lines from the post-edit analysis, written only whole
     and conflict-free under `AllowErrors` (232). An entry the `Set` only rewrites is not recorded,
     so a pending one stays pending. A `Set` that leaves out an id the lock holds, retired or not, is
     `ErrStableKey` at its operation, before anything is written, as a `Remove` is (SPEC §12: retire
     it instead); it may leave out a pending id, or one an earlier operation of the same request
     added (never locked, E23), whose `Remove` stays refused (E4). The Undo keeps each added id in
     the form the `Set` typed it and retires it, as an `AddEntry`'s Undo does (E23); a lone `Set`
     reads no result and runs no verification for this (E22, NFR-01). An added entry that does not
     evaluate leaves the table without a value; under `AllowErrors` its whole-table Undo is then
     refused (474), so no such id is written. Reason: v0.3 run (EDIT-LOCKSET rounds 1-3): `Set
     a:codes { first {…}, third {…} }` left `third` unlocked, so a later `Remove` of it was
     accepted, and a `Set` leaving out a held id was accepted too.

477. **`?.` and `!` are static steps of a key read (API.md R7; STDLIB.md §5; TYPES.md §5.1, §9.1;
     follows 470, 473).** A key lookup through a record field's keyed list or table is a `code` ref
     of the element its receiver reaches statically, at any depth, judged by that element's
     identity (473). `?.` and `!` read the present value and name the same path as `.`; through a
     `none` the read reaches no element and is no ref. `x!` holds the collection `x` holds: its `.k`
     is recorded in `Info.Keys` as after `?.` (470, IMPLEMENTATION-PLAN §4.7), and a ref into that
     collection keys `x![r]` as it keys `x[r]`, any number of `!` included. A stated ref to another
     element of the target's collection is that element's value ref, never a code ref of the
     target. Reason: v0.3 run (EDIT-RENAMEDEEP): a key read below level 1 was never a code ref, so
     E19 refused the rename with E4002; another instance's stated `pick: "x"` was rewritten as a
     code ref when renaming second's entry; `x![r]` was E3002 where `x[r]` was accepted.

478. **Graph places every entry at its owning let; a spread copy's field holds its source's entries
     (API.md R11, R14, P10; EVALUATION.md §4.2; follows 79, 315, 410).** `Graph` has a node for an
     entry of a keyed list or table at any depth, matched to its owning record by instance (a
     shallow copy shares it), and an edge for every bound ref there. Of one identity's paths, the
     node is the first that stays in its source tree (W3), else the first whose owner is its own
     let's value, else the first not reached through a let whose initializer reads another let,
     else the first in walk order (a computed pass-through such as `same(z)` falls to walk order).
     A copy of a record holding a table or keyed list shares its origin's instance, as 79 says of
     copies, so an entry reached through a field default converts to that field's let path. A
     let path's field that holds an entry, as a spread copy's unwritten field holds its source's
     (410), converts and equals it; a field the spread writes holds its own entries. Reason: v0.3
     run (EVAL-DEEPOWNER rounds 1-3): entries below level 1 had no node, an applied default's
     entry raised a false `E3503`, and a node's id depended on whether a shared record's let was
     computed.

479. **A `partial` JSON object keeps its unknown keys at every depth (API.md M8, E6, E22; FORMATTER.md
     §14.2; WIRE.md §5.14; extends 471).** 471's rule holds inside the parent of `@json(pairs:)`
     slots and inside the intermediate objects `@json(path:)` creates: a pairs field claims only
     its slot keys (an index below its bound, as the decoder reads it), an intermediate is removed
     only when no unknown key remains in it, and two path fields sharing a missing intermediate
     create it once. An inline variant field is diffed in its parent member by member: a case
     change rewrites or removes the old case's keys and inserts the new case's, every other key
     staying where it is, a sibling field's unknown keys included; a key of a third case is an
     unknown key and is kept. A case change is refused `computed` when the new value claims a key
     the old value keeps unknown, or holds as a value a key the old value's path object keeps
     unknown keys under. A claimed field removed whole takes its contents with it. A kept key that
     stood before the old tag stays first. Slot keys and an inline field's keys take their place
     in declaration order. Reason: v0.3 run (EDIT-PAIRSKEYS rounds 1-3): unknown keys were lost at
     these depths, and an inline Reset dropped its tag.

480. **A value on a non-first dependent branch is written and restored as a typed record literal
     (API.md §8.2, V1, M6, M7, N5, E22, E23, W5; FORMATTER.md; follows 171, 273, 366, 378, 466, 474,
     475).** A `Source` states a record as `R { … }` or `p.R { … }`, read against the expected type,
     never a file's imports: R is the expected record or, at a dependent position, the record branch
     the position computes; any other name is a `ValueError` (another record, another package's
     record of that name, an applied or parametric branch, a variant). Bound for a `.canon` file, a
     record at a dependent position whose branch is not the one 171 reads a bare brace as is
     printed typed, named as the file names R (bare in R's package or under a selective import,
     else `alias.R` or `last-segment.R`); every other record is printed bare. An edit never adds an
     import (366): a file that names no R, a layer file or a new entry file (N5) included, refuses
     the value, and a `Remove` whose Undo would recreate such an entry file is refused up front. 378
     stands: a case is never printed typed or qualified, and a case with fields at a dependent
     position keeps 475's refusal in every form, save a write into an existing typed literal of the
     same case (M6). Bound for Canon text, a bare brace or list a `Source` writes on a branch 171 does
     not read it as is a `ValueError`, for a `Set` and an `Insert` or `AddEntry` item alike, and so is
     an item into a list or map on such a branch (amends 475's "items stay with the re-check"). An
     edit whose Undo, or a cascade's inverse (E15), would print such text is refused up front
     (466, 474), named by the operation whose inverse or cascade it is; a JSON destination, whose
     decoder reads the computed branch, is exempt from all of these. A typed literal is a `Source`,
     so a `Set` or `Reset` of a whole typed literal layer line is judged as any literal line, active or
     not, its Undo restoring the value (amends 273's computed line); under an edit layer the session
     does not apply, an edit below that line stays `computed` (W5, 462). Reason: v0.3 run
     (EDIT-TYPEDSOURCE rounds 1-6): the Undo of a `Reset` of an `RB { … }` field could not restore it.

481. **Parentheses are transparent in receivers and type paths; type paths keep 307 (TYPES.md §9.1,
     §9.4, §10.2, §11.1, §11.2, §11.5; STDLIB.md §5; follows 171, 307, 411, 477).** A receiver in
     parentheses, `(x)`, `(x!)` or `(x)!`, nested and at any depth, keys `.k`, `[r]`, `hasKey` and
     `keys()` as bare `x` does, recorded in `Info.Keys` with the same collection. A let-rooted
     receiver, through `.`, `!` or `?.`, names the let path only while every step's declared type is
     a required record, plain or applied (`nb!.subs` is `nb.subs`; `h.sub.subs` with `sub: Sub(k)` is
     `h.sub.subs`); through a let or field declared optional, narrowed or not, or through a ref, it
     names the collection its last record field holds: `.k` keys it, a bare `[k]` or `hasKey(k)` is
     `E2102`, `keys()` needs an annotation (`E3008`). `ref` names no such path (`E3504`), and `ref`
     through an applied record stays `E3504` in v0.3. (Amended 2026-11-15: lifted by 567.) In a
     type-function or record argument, a
     type-level `match` scrutinee and a dependent map's domain, a parenthesis is transparent and
     has its content's `Types`; `?.` and `!` stay no step there (`E3803` for an argument or
     scrutinee, `E3504` for a domain, whose message quotes the text written). Reason: v0.3 run
     (CHECK-PARENKEYS): `(x)!.k` and `x!.f.k` keyed nothing, `nb!.subs.k` named another collection
     than `nb.subs.k`, and a let path through an optional raised a false `E3503`, one through a ref a
     false `E3501`.

482. **N6 never removes a directory where a `load.dir` walk starts, and a glob with no literal segment
     walks its file's directory (API.md N6, E17, E19, E22; WIRE.md §2.2, §6.5; follows 474;
     log-2026-09-24 "load.dir review (M2)" stands).** A directory an edit leaves empty is kept when a
     `load.dir` of any package, a layer's included, active or not, starts its walk there in the sources
     as the edit leaves them: a file the edit deletes names no base, and a file it creates or rewrites
     names its bases by its new text. The base is WIRE.md §6.5's, compared by real path as E17
     compares. The kept directory stays empty, so the walk matches nothing (`W7107`) instead of
     reading a missing base (`E7004`): a table can be emptied without `AllowErrors`, its Undo applies,
     and an `AddEntry` into it is placed by N1-N4. A directory below the base, an entry's own included,
     is removed as any other; a base that is missing stays `E7004`. An Undo does not remove a base its
     edit created, so a walk that read it missing before reads it empty after: E22 restores values, and
     a root with no value has none to restore. A glob whose first segment holds a magic character has
     no literal segment; its base is the directory of the file it is written in (§2.2 item 1), so
     `load.dir("*.json")` reads as `./*.json`, and an `E7001` of a glob quotes the pattern as written.
     Reason: v0.3 run (EDIT-LOADDIREMPTY rounds 1-3): removing the last entry of a `load.dir` table
     deleted the walk's base, so emptying it was refused and, under `AllowErrors`, its Undo was dead;
     `load.dir("*.json")` was `E7001` "empty segment".

483. **A ref token instances share is judged per instance (API.md R7, R11, E11, E12, E22; follows 315,
     316, 410, 464, 473, 477).** A `ref` stated in an amendment's right-hand side names the entry of
     the instance it is bound to, by identity: the instance the line's literal builds at the
     target's path, else the nearest instance of the ref's record the line's path reaches; keys in
     the line's path stay as 316 says. A value an amendment replaced is a value ref of the entry the
     record now at its place holds, the same in `Refs` and `Graph` (R11); a ref copied from another
     instance keeps that instance's entry (410). A token every instance taking it shares (a field
     default, a constant, a function or method body, a lambda body) is a ref of an entry only where
     a stored value it states names that entry: when every such value names the renamed entry a
     default's or constant's token is rewritten as `code` (a function's or lambda's values stay
     E12's); when it also names another instance's entry the rename is refused `*NotEditableError`
     `computed`, listing the paths. A default whose record a called function or method (a recursive
     one counts) or a lambda builds without stating that field or spreading is also taken by
     evaluations no walk stores, and refuses `computed`. `hasKey`, `get` and `find` never fail: such
     a call with the renamed key, recognised by its receiver's static type (a keyed list of the home
     field's record and key, or a table of its record, wherever held), is a `code` ref when the
     receiver statically reaches the target's instance (through a let whose value is a static
     path, 315), no ref when it reaches an entry whose key is written in a source literal, and
     refused `computed` with its location otherwise: a dynamic receiver (a parameter, a local, a
     lambda variable, a method's or default's own field) or a let computed from the target's
     instance (filtered, mapped, spread, concatenated), whose keys follow the rename; a key given by
     a constant is folded and refused when it reaches the target, the constant being shared. A
     layer line stating the target's instance or an ancestor whole keeps its literal's key field in
     step (E11); under an active layer the rename is `layered`, which wins over `computed` (464).
     Known limits, left to the author: a key passed through a `String` parameter, a key compared as
     a string, a stored lambda building the record without the field (refused even when every
     evaluation names the target), and a dynamic receiver over unrelated values of the same type
     (refused). Reason: v0.3 run (EDIT-RENAMESHARED rounds 1-7): renaming second's entry rewrote a
     default, constant, lambda or key test that first's instance also took, silently retargeting
     first's ref.

484. **An amend path's key segment is a `layer` ref, listed once (API.md R7, E11, R11; follows 305,
     310, 316, 410, 470, 473, 483).** In an amend line of any package, layer active or not, a `.k`,
     `[k]` or `[Q.m]` segment is a `layer` ref of the entry or element the line's path reaches up to
     it, judged by identity: a spread or plain record copy holds its source's entries, a
     collection-valued let re-adopts its own (315), and another instance's same key is no ref. When
     the segment's keyed list is keyed by a `ref C`, the segment is also a `layer` ref of the entry of
     C it names, written `.k` or `[k]` alike (316). `Refs` lists each token once; `Rename` rewrites it
     once, as it rewrites the key segments of the root it amends (`.k` bare for a word, else
     `["…"]`; `[k]` keeps its form; a first segment that cannot start a line refuses `layer`, 305; a
     ref-typed key moves with the 310 cascade). Layer refs are no `Graph` edges (R11). Reason: v0.3
     run (EDIT-REFSAMEND): `Refs` never listed these segments, a segment reached through a copy or
     another package's layer was left stale by a rename, and a ref-typed `.k` was not listed where
     `[k]` was.
     [amended by 563]

485. **An edit that must write a file that does not parse is `ErrSyntax`, at the layout step (API.md
     M9, E21, §15; CLI exit 1).** Nothing is printed into the file; each later op is still judged, so
     its own refusal comes first, and one that needs text an earlier op would have spliced into that
     file fails at its resolution (`[AddEntry d:ts b, Set d:ts[b].v 3]` is op 1 `ErrNoPath`). After
     overlays (S12) and staleness (S5), the edit, or an `Evaluate` `Draft`, is refused with
     `*SyntaxError`: the parse findings of the first such file in path order, in its package,
     whatever `Normalize` and `AllowErrors` say. A broken file the edit does not write stays a
     re-check finding (E18, E19: `*RejectedError`, written under `AllowErrors`). `RenameName` keeps
     E32's `broken`. A JSON source that does not parse leaves its value poisoned, so an edit of it is
     `ErrNoValue` (R6). A compiler fault that wraps such an error stays `*InternalError` (X2).
     Reason: v0.3 run (EDIT-SYNTAXERR): such an edit failed with `*InternalError`, but user input
     never reaches `ErrInternal` (X2); a file that does not parse can be neither judged nor
     normalized (M9); and the layout step keeps E21's order the same as for a file that is only not
     in canonical layout.

486. **A let's amendments own the entries they build; a spread copy's other entries keep their
     source's identity (EVALUATION.md §9.3; TYPES.md §6.3, §7.5; API.md R7; follows 79, 410, 478,
     484).** An entry a let's amendments build belongs to the amended instance's field, with its key
     kept: an entry amended at or below it, an entry replaced whole by any value, and the entries
     of a field a line writes whole. An entry the amendments leave unchanged keeps the identity it
     had, so a spread copy's unwritten field still holds its source's entries. An entry replaced by
     an existing value is a copy of that value and shares its instance (79). One identity names one
     content: a ref converted from an entry dereferences to that entry, and `==` between entries of
     different content is false. In §9.3 step 3 a field a spread supplied counts as written, so
     amending the spreading record re-derives only the defaults that record applied itself. Under an
     active layer the key segment of a line that amends at or below an entry reached through a
     spread copy (`amend bb { oo.x.w: 1 }`) names the entry that line makes the copy's own: a
     `layer` ref of `p:bb.oo[x]`, listed once, and none of `p:aa[second].oo[x]`; with the layer
     inactive it names the source's entry (484). A key read in the line's right-hand side stays a
     `layer` ref of the entry it reads. Reason: v0.3 run (EVAL-LAYERSPREAD): a layer amendment of
     a spread copy left the source's identity on content it had changed, so a ref dereferenced to
     the wrong content, and an amendment of a sibling field re-owned every entry (a false E3503).
     [amended by 491] [amended by 510]

487. **An amend path judges its keys differently from expressions, on purpose; an amend segment's
     key is judged by identity alone (API.md R7, E11, R11; TYPES.md §4.1, §9.1, §9.4; EVALUATION.md
     §9.2; IMPLEMENTATION-PLAN §4.7; follows 316, 318, 470, 477, 481, 483, 484).** A bare name in an
     amend segment `[ ]` that no scope and no key type resolves (318) is a symbolic key of the keyed
     list or table the segment indexes, at every depth where that collection has a
     `types.Collection` form, after an entry step too: `[x]` is recorded in `Info.Keys` as `.x` is in
     `Info.NameKeys` (470). While every step is a required record field, the collection is the
     let's at its field path. Through a let or field declared optional, it is the collection the
     record field holds; this differs from expressions on purpose, which keep 481 (there a bare
     `[k]` or `hasKey(k)` through an optional is `E2102`). When the optional is the let itself, a
     keyed list or table, a key before any step names the let's own collection; likewise `x!.k` and
     `x?.k` on such a let key it in expressions (477: "`x!` holds the collection `x` holds"), while
     `x![k]` and `x!.hasKey(k)` stay `E2102`. A key of the collection its own segment indexes (`.k`,
     `[k]`, `["x"]`, `[3]`, `[Q.m]`) is judged by identity alone: a `layer` ref of the entry the
     line's static path reaches there (484), never of every instance whose collection shares the
     key; go-to-definition and references follow that path. A key typed `ref C` (a ref-keyed
     list's, a map's or a dependent map's key) or written as a selector (`[items.k]`) stays a ref of
     the entry of C it names (316, R7); a map's or a dependent map's key's definition goes there.
     `Refs` lists each token once; `Rename` rewrites it once, in its form. Reason: v0.3 run
     (CHECK-AMENDBRACKET): `second.oo[x]` after an entry step was checked as an unresolved
     expression (`E2102`); once fixed, the collection-based key test listed a bare `[x]` under every
     instance's `x`, so a rename retargeted another instance's line; the first fix dropped
     ref-typed map keys from `Refs` and sent their definition to the amended value; and `xs!.x` on
     an optional keyed-list let named no collection.

488. **A key of a list keyed by a `ref` names the element it looks up, in the language server
     (IMPLEMENTATION-PLAN §8.4; TYPES.md §4.1, §9.1, §10.2; follows 285, 316, 456, 470, 484, 487).**
     In a keyed list whose key field is typed `ref C` (`ts: [T] keyed by k`, `k: ref items`), a key
     written bare or as a literal (`.k` or `[k]`) names the element of that list it looks up, in an
     expression and in an amend segment alike, at a let's static path (`h.ts[shield]`), after an
     entry step (`many.one.ts[shield]`, `amend many { one.ts[shield].m: 4 }`) and through `x!` or an
     optional field. Go-to-definition goes to that element; references answer that element's set.
     The key stays a ref of C's entry in `Refs` (316, 484), and a rename cascade still rewrites it.
     A key written as a selector (`ts[items.k]`) names C's entry for definition and references, in
     an expression and in an amend line alike (487). A key typed `ref C` of a map or a dependent
     map (`{ref ks: Int}`, `{i in ks: Int}`) goes to C's entry, even when C is itself keyed by a ref
     (487: a map has no element). Where the list has no static path (a record field's default), a
     bare key answers as before (C's entry for `[k]`, none for `.k`) until a per-instance walk
     exists (v0.3 run, queued EDIT-REFKEYINST). Reason: v0.3 run (LSP-REFKEYDEF): `amend many {
     one.ts[shield].m }` answered null, and the expression `many.one.ts[shield]` went to
     `items[shield]` while its `.shield` sibling and the `h.ts…` forms went to the element, so one
     key had two definitions depending on how it was written; the first fix sent a map key whose
     target is ref-keyed to the map's value, and a selector key to the list's element. Known gap
     kept: `Refs` does not list an expression's `[k]` token on a list keyed by a `ref` under the
     element.
     (Amended 2026-11-15: "until a per-instance walk exists" is struck. A default is shared by
     every instance (483), so its key has no single element; definition stays C's entry.)

489. **A ref converted from an entry, and a layer line's value its tokens do not state, are computed
     value refs; computed refs merge by span, kind and path (API.md R7, R8, R11, E12; TYPES.md §6.2,
     §6.3; EVALUATION.md §9.3, §13; follows 238, 410, 478, 483, 484, 486).** A ref converted from an
     entry record (`T ≤ ref T`) carries that record's provenance. It is a computed `value` ref of
     the entry, reported at its let's name, wherever the record's literal is written: a let, a field
     default, a constant, a function or a layer file. A span the checker typed as a record is no key
     or name token. A layer line's value takes the line's provenance, so it is computed when no key
     or member name of the target states it: an entry read (`pick: aa.second.oo.y`, `oo.x:
     aa.second.oo.x`, `st: ent`), a let or field read that copies a ref or a member (`st: rr2`, `st:
     d2.st`, `mood: m2`), or any other expression (`mood: pick()`). The same holds for copies of
     that value in other lets. A member or key name of the target stated in a layer line
     (`subs[0].pick: "y"`, `mood: angry`, `mood: Mood.calm`) stays a `layer` ref with no `Graph`
     edge (R7, R11; 483). A constant's name stays the constant's `code` ref, as outside layers. A
     ref with no token stating it is no shared-token use (483). Computed refs merge by span, kind
     and path: two computed values at different paths of one let, or a value and a key, are two refs
     at the let's name, in R8 order, and two edges (R11). The base and layered values at one path
     are one ref. When one ref token reaches different entries in the base and the layered
     evaluation, both refs are listed under their targets and both edges exist. The base evaluation
     is the values the analysis keeps from before the layer, the history of the amended lets; an
     unamended let's value is read once, layered, and R11 reads the analysis once. Renaming an entry
     that a let's computed value converts from a defaulted field is refused `computed` (E12), as for
     an entry built in a let. Reason: v0.3 run (EDIT-LAYERLITEDGE rounds 1-2): under an active
     layer, an entry written as a list literal or replaced whole by a layer line, a ref or member a
     layer line computes or copies, and refs over a defaulted field's entries had no `value` ref and
     no `Graph` edge, because a value whose provenance sat in a layer file, a default or at a layer
     line's name was dropped as a code token. Two computed refs in one let collapsed into one, so a
     layered value hid the base key ref it sat beside.

490. **A list keyed by a ref takes, as a key, what one level takes, read at its chain's leaf
     (TYPES.md §3.3, §4.1, §4.2, §5.1, §6.5, §9.1; STDLIB.md §5; EVALUATION.md §9.2; ERRORS.md
     E3027; follows 317, 318, 334, 366, 456).** Where a keyed list's key field is a `ref C` (`rs:
     [R] keyed by r`, `r: ref ens`), every key position (`xs[k]`, `get`, `find`, `hasKey`, an amend
     segment's `[k]`) takes any expression of the chain's leaf type, as a list keyed by that leaf
     does. That includes a qualified member, a name in scope, a call, an index, a forced optional
     and a context-dependent operation (`ks[4 + 5]`, `ks[-(9)]`). It also takes, as before, a value
     of the key field's own type and a ref into the list itself. `rs[Q.a]`, `rs[q]` (q: Q),
     `rs[pick()]` and `ks[n]` (n: Int, `ks` keyed by `ref js`, `js` keyed by Int) are keys, found by
     the leaf at evaluation (`E4002` when missing), and a table leaf takes a `String` (`us[s]`). A
     ref of a middle link of the chain is a ref into another collection: `E3002`. Step 1 comes
     first: where the key, read at its leaf, is an enum, a bare name naming one of its members is
     that member, at one level (`ens[b]`) and through a chain (`rs[b]`). A package let of that name
     is shadowed silently, and a parameter, local or in-scope field of a type assignable to the enum
     is `E2101` (§4.2). The one exception is a name in scope holding a value of the key field's own
     `ref` type: that name is that value, and its chain is not read, so a chain still resolving is
     no cycle. A leaf-typed value on the left of `in`, `contains` or `indexOf` is a key: `E3026`,
     whose message names `hasKey`. In an amend path, an optional key of the leaf type is `E3403`, as
     at one level. A name in scope of neither type is `E3027`, whose message, where the key read at
     its leaf is an enum, says to write a member of it (`valueMember`, `notValueMember`); anything
     else is `E3002`. Nothing else changes: a qualified member is still no `ref` (`ref rs = Q.a` and
     `{ r: Q.a }` are `E3002`), and `.k` follows TYPES §3.5. A string literal names a ref's key
     (366), so `rs["a"]` is a key where `ens["a"]` is `E3002`. Maps and dependent maps keep their
     key type. Reason: v0.3 run (CHECK-ENUMREFQUAL): the chain refused leaf-typed keys that one
     level accepts. `rs[Q.a]`, `get/find/hasKey(Q.a)`, `rs[q]`, `ks[n]`, `rs[pick()]`, `ks[4 + 5]`
     and amend `rs[Q.a].w` gave `E3002`, `E3027` or `E3008`, and `Q.a in rs` gave `E3002` where one
     level gives `E3026`. The review then found that `ens[b]` with `let b: Q` read the let while
     `amend { es[b] }` wrote the member, so one key text named two entries.
     [amended by 495]

491. **A key carried through a copy, a ref key into a per-instance collection, a ref-keyed list's
     key in an expression, and a read through an optional let root are refs of what they reach
     (API.md R7, E11, E12, E22; amends 486; follows 310, 316, 410, 473, 477, 483, 484, 487, 488,
     489).** In an amend line of any package, layer active or not, a key segment that reaches an
     entry of a copy (`let bb: A = { ...aa.second, id: "bb" }` with `amend bb { oo.x.w: 1 }`, or
     `let bb: [A] keyed by id = aa` with `amend bb { second.oo.x.w: 1 }`) is a `layer` ref of the
     entry the line reaches (484, 486). It is also a `layer` ref of the source entry whose key the
     copy carries there: the value that path held before any amendment, as its origin produced it.
     This amends 486's "none of `p:aa[second].oo[x]`": `Refs` lists exactly what `Rename` rewrites
     (489), each token once. Renaming the copy's own entry stays refused (`computed`, or `layered`
     under an active layer). A ref-typed amend key into a per-instance collection (`second.m[x]`,
     with `m: {ref S: Int}` and S each instance's own `oo`) names the entry of the instance the
     line's path reaches above the segment, by identity (483, 484), never another instance's. An
     expression's `[k]` on a list keyed by a `ref C` (`many.one.ts[shield]`, `o.os![shield]`) is
     also a `code` ref of the element its receiver reaches statically, by identity (473, 477),
     beside the ref of C's entry. An expression's `.k` on such a list is also a ref of C's entry, as
     `[k]` is (316, 488). A selector key (`ts[items.k]`) names C's entry only. `xs!.k`, `xs?.k` and
     `ot!.k` on a let declared optional are `code` refs of its entry (477, 487); `ref xs` on such a
     let stays `E3504`. 488's known gap, `Refs` not listing an expression's `[k]` under the element,
     is closed. Known limits, queued (EDIT-REFKEYS2): `[k]` and `.k` on a list keyed by a ref into a
     per-instance collection are not yet judged per instance, nor is a ref-typed amend segment on a
     ref-keyed list; a `.k` in a record field's default, which the checker records no key for, is
     not listed under C's entry; and with stacked layers, a line below a value an earlier layer
     replaced is judged against the source before any layer. Reason: v0.3 run (EDIT-REFKEYS):
     `Rename` rewrote a copy's layer key that `Refs` did not list; a per-instance ref key was listed
     under every instance; and `[k]` on a ref-keyed list and reads through an optional let root were
     not listed, so E19 refused the renames they broke.

492. **An amended copy keeps its source's unchanged entries and defaults, at any depth and for every
     kind of copy (EVALUATION.md §9.3; TYPES.md §6.3, §7.5, §10.2; API.md R7, R11; follows 79, 187,
     410, 478, 486).** 486 holds at every depth (478) and for every copy (79): a spread copy, a let
     or field initializer yielding an existing value, a default yielding an earlier field (`b: I =
     self.a`), a value a function returns at several places (`[i, i]`), a record a layer line writes
     from another value, and a copy of any of these. An amended copy is its own record instance
     (187, copy on write). The entries a let's amendments build are its own (486). The entries they
     leave unchanged keep their source's identity, at any depth below the copy, and so do the refs
     and map keys bound to those entries. Of the places in one let's value that hold one instance,
     the first in walk order is its own place and the others are copies. A place is a position in
     the let's base value, counted so that a key an amendment adds moves no other place. In §9.3
     step 3, a field the copy's source supplied counts as written. No amended copy re-derives such a
     field, whatever its record type holds, however many lines or layers amend it, and including an
     entry amended below a copy (its `lab` keeps the source's value). When the amended record is an
     instance held at its own place and at a copy's, a later defaulted field whose inputs (the
     fields its default names, and its type's arguments) are all unchanged keeps its value, and with
     it its entries' identity, instead of being re-evaluated to an equal value . A ref or map key a layer writes into a copy binds
     to the owner of the entry the copy's field holds at its key (410), so it equals that entry,
     whatever the order of the lines. Which records are copies is decided from the let's base value,
     its origins, and the values it read, including those an amendment's right-hand side reads. It
     is the same in a warm and a cold build and in a child evaluator. Known limit, queued to
     EDIT-REFKEYS2: when a line amends the first place of an instance held twice in one let, Graph
     places the untouched entries' nodes at the copy's place. Reason: v0.3 run (EVAL-LAYERSPREAD2):
     `amend b5 { inner.id: "z" }` on `b5 = { ...b1, … }` re-owned b1.inner's untouched entries. That
     gave a false E3503 for `ref b5.inner.oo = b1.inner.oo.x` and a stray Graph node
     p:b5.inner.oo[x]; plain copies and copies inside one let did the same, and some amended copies
     re-derived defaults their source had supplied.
     [amended by 501]

493. **A key position gives one code per meaning, in an expression and an amend path alike; an
     integer key's hint names its type (TYPES.md §4.1, §6.5; STDLIB.md §5; EVALUATION.md §9.2;
     ERRORS.md E3027, E3403; follows 303, 318, 334, 490).** In `xs[k]`, `get`, `find`, `hasKey` and
     an amend segment's `[k]`, with the key read at its chain's leaf (490), a mismatch gets one
     code, whichever position it is written in. An optional whose present form is a key is `E3403`,
     for any expression (`ens[of()]`, `rs[oq]`, `js[on]`, `rs[ore]` with `ore: ref ens?`, `tab[ort]`
     with `ort: ref tab?`); here "a key" means a value of the key's type, of its leaf's type, or a
     ref into this same collection. An amend segment, like an expression, takes a present ref into
     the list itself (490). A name in scope that is a value of another type, or that is not a value,
     is `E3027`. Anything else is `E3002`, a ref into another collection or a middle link's ref
     included. `E3027`'s hint follows the key read at its leaf: an enum gets `valueMember` or
     `notValueMember` ("write a member of Q"); an integer type, sized or refined, gets `valueTyped`
     or `notValueTyped` ("write a key of type Int"); a `String` or table key keeps the string hint
     (`value`, `notValue`). A bare name in `{ r: b }` against `ref C` keeps step 1 first: a static
     table's entry of that name wins, while with dynamic keys a name in scope of another type is
     `E3027` (318). Ref positions (`let x: ref js = q`) keep the string hint for now (queued,
     CHECK-KEYCODES2). Reason: v0.3 run (CHECK-KEYCODES): the CHECK-ENUMREFQUAL review found that
     the same wrong key gave `E3027` in an expression and `E3002` in an amend path, and `E3002` for
     an optional that only needed proof of presence; and the `E3027` hint told the user to write a
     string for an integer key, which is then refused.

494. **An amend segment's ref key, a per-instance ref-keyed read, a default's key read and a
     replacing literal's key field name what they reach; a key that resolves in scope is that name;
     Graph keeps an amended first place's untouched entries at that place; a stacked layer's carried
     key is a known limit (API.md R7, R11, E11, E12, E17a, E22; NFR-01; follows 310, 316, 318, 474,
     478, 483, 484, 486, 487, 488, 489, 490, 491, 492).** In an amend line, a key typed `ref C` on a
     list keyed by a ref (`amend many { one.ts[shield].n: 5 }`) is a `layer` ref of the element the
     line's path reaches, judged by identity (484, 487), never another instance's element. Through
     its type it stays a ref of C's entry when it states that entry's key; a constant's name stays
     the constant's (489). In an expression, `[k]` and `.k` on a list keyed by a ref into each
     instance's own collection (`aa.second.ts[x]`, with `ts: [T] keyed by r` and `r: ref S`) are
     `code` refs of the entry that the key field of the statically reached element names, by
     identity: that instance's entry alone. A dynamic receiver gives no ref; the re-check catches
     what a rename breaks (E18). A `.k` that the checker selects as an entry on a list keyed by a
     `ref C` is a ref of C's entry, a record field default's included. A layer line that replaces an
     entry whole states its key twice. When the literal's key field states the renamed key as a
     string or integer literal, or as an unresolved bare name of the key's ref type, `Refs` lists it
     beside the segment, and `Rename` rewrites both (one key, one token; 491). A constant or a
     selector there is left as written. A key token that resolves to a name in scope is that name
     (318): a let, constant, parameter, local, field or function. It is never a key of an entry with
     the same text, in an expression or in an amend path, and a line whose path holds such a key
     names no entry by its text. A member or an entry the checker resolves a key to stays that key
     (490). This closes 491's known limits on per-instance ref-keyed reads and on a default's `.k`.
     In `Graph`, an owner met at a place counts as an entry's instance when it is that instance, a
     copy holding its fields, or an amended copy whose history at that place was produced from it.
     So when a line amends the first place of an instance held at several places in one let (`amend
     two { l[0].id: "z" }`, with `l: dup(i)`), the untouched entries' nodes stay at that first place
     (`p:two.l[0].oo[…]`), at any depth and for any number of places. An entry the line amends is
     the copy's own, and the instance's original entry is placed at the next place holding it (478,
     486, 492). This closes 492's known limit on Graph placement. Known limit, v0.3: under stacked
     layers, when an earlier layer replaced an ancestor or the entry with another value, a later
     layer's key segment is judged against the source as it was before any layer. Rename's ref scan
     runs on the edit's own analysis, which has no layers; a layered analysis there would break
     E17a, NFR-01 and 474. Such a rename is refused by the re-check and nothing is written. Queued
     (EDIT-SHADOWQUOTE): a renamed ref key printed bare where a name in scope shadows it must be
     quoted, so that its Undo applies. Reason: v0.3 run (EDIT-REFKEYS2): a ref-typed amend segment
     was listed under every instance's element; a per-instance `[k]` was listed under every instance
     and `.k` under none; a default's `.k` was not listed; a replacing literal's key field was
     rewritten by `Rename` but not listed by `Refs`; a key token naming a let, parameter, local or
     field in scope was matched on its text, so a rename silently retargeted it; and Graph placed an
     amended first place's untouched entries at a copy's place.
     (Amended by 651: the known limit is kept without a version.)

495. **Step 1 comes first for a ref whose target's keys are known statically; a name step 1 does not
     take is judged by scope, and a ref is never named by a value's name (TYPES.md §3.3, §3.4, §4.1,
     §4.2, §6.2, §6.5, §7.5; ERRORS.md E3027, E3002, E3309; amends 490; follows 318, 334, 493).**
     Where a `ref C` is expected and C's keys are known statically, step 1 comes first, in a ref
     position, in a key position of a list keyed by `ref C` (`xs[k]`, `get`, `find`, `hasKey`), and
     in an amend segment's `[k]` alike. A bare name that names an entry of C is that entry, before
     any name in scope. A local, parameter or in-scope field of that name whose type fits the ref or
     its chain's leaf makes it ambiguous: `E2101` (§4.2). Inside a refinement predicate, `it` is the
     predicate's value, never a static entry named `it` (§3.4). 490's exception, that a name holding
     a value of the key field's own ref type is that value, now applies only where C's keys are
     dynamic. When step 1 finds no entry, steps 2 to 6 find the name, whatever C's keys: a name that
     is not a value, or a value that is no ref, is `E3027`; an optional of the ref is `E3403`; a ref
     into another collection, optional or not, is `E3002`, or `E3309` in `==`/`!=`, in either
     operand order. An `==` or `!=` operand that is no ref, against a ref, is `E3002` in either
     order (§7.5): the key rule does not apply to a comparison operand. (Amended by 656: a
     string or integer literal is a key there, in either order; any other non-ref operand stays
     `E3002`.) `E3027`'s hint in a ref
     position whose key, read at its leaf, is an integer type says to write the key as a literal
     (`valueRefLiteral`: "write the key as a literal of type Int"); only a literal is a key there
     (§4.1). A name there that is not a value gets `notValueTyped`. Reason: v0.3 run
     (CHECK-KEYCODES2): `ts[shield]` read a let named shield while `{ item: shield }` and the amend
     line read the entry, so one key text named two entries; against static keys a non-ref value was
     `E3002` where dynamic keys gave `E3027`; a ref into another collection was `E3027` with a
     string hint that named no key; `a == b` and `b == a` gave different codes; the integer-keyed
     hint told the user to write a string that is then refused; and a String parameter named like a
     static entry was silently shadowed in a key position.

496. **A ref's word key is printed as a string wherever a name of that word is in scope (TYPES.md
     §3.3, §4.1; API.md R7, M7, E11, E22; amends 378; follows 318, 334, 366, 490, 494; amended by 790).** Every edit
     prints a ref's word key bare, as 378 says, unless a name of that word is in scope where it is
     written, whatever step 1 would find there. This covers `Set`, `AddEntry`, `Add`, a layer write,
     a `Rename`'s tokens, map keys and amend-path segments, the 310 cascade, and every Undo. A name
     in scope is a declaration of the package of any kind but an entry; a name the file's imports
     bind (a selective name, an import's alias, or else its path's last segment); or a parameter,
     local, field or method of an enclosing function, lambda or record. Such a key is printed as a
     string literal, which names a ref's key, an enum leaf's included (366): `"shield"`, an amend
     segment `["shield"]`, a map item `"shield": v`. A map item is rewritten whole: the string takes
     the word's place, every other byte of the item is kept, comments included, and the rename's
     other changes inside it, nested items included, are applied in place. So one key's text is no
     longer the same in every file. A key that a sibling scope declares may be quoted too; the
     string names the same key. An integer key is printed as digits. A value typed by an enum itself
     is printed bare. An amend segment keyed by a name in scope matches no step by its text (318). A
     layer write beside such a line appends its own line, and a rename leaves that line as written.
     An Undo restores values (E22), so a key the rename quoted stays a string; renaming back to a
     word does not make it bare again (E11 keeps the form). A key written as a string or integer
     literal on a receiver that statically reaches the target's collection is a `code` ref of the
     entry it reads, judged by identity, so the rename rewrites it and its Undo applies. This covers
     `xs["k"]`, through a field or a let of it, and `xs.hasKey("k")`, `get` and `find` where the
     target's home field holds no such key test. A dynamic receiver gives no ref. (Amended
     2026-11-27: its known limit is closed, wider than written: every built-in name, `it`
     everywhere, the names a view brings and a case body's fields are names in scope; API.md M7,
     EDIT-QUOTEBUILTINS.) Known limits, v0.3: a built-in name in scope (`min`), `it` inside a `where` predicate, and the names a view
     brings (VIEWMODEL.md G11) are not quoted, because check exports none of them; the re-check
     refuses an edit that a built-in breaks, and nothing is written. Reason: v0.3 run
     (EDIT-SHADOWQUOTE rounds 1-3): with `let shield: ref items = axe` in scope, edits wrote
     `shield` bare, which read the let, so the value silently named axe and its Undo could not
     restore it; a rename's map key `{ bow: 1 }` became `{ lance: 1 }`; in a key position on a
     statically keyed table, `hasKey(lance)` turned from true to false; a `Set` of an enum-leaf ref
     read a let of the same ref type; and rewriting a map item whole then collided with a change
     inside its value (an internal error) and dropped a comment between key and value.
     (Amended 2026-11-15: its known limit is closed; API.md M7.) (Amended 2026-12-26, CLEANUP-E's third review: a
     translated text is read in the scope of what it is the text of, so the imports of every source file of its package
     count there, and in a view or a text of an alias the names of the type the alias resolves to.)

497. **A decoded instance binds its defaults' level-1 refs as a literal does (EVALUATION.md §3.4,
     §4.2; WIRE.md §6; follows 79, 173, 315, 410, 478, 486, 492).** A record decoded by `load`,
     `load.dir` or `load.csv` is an instance completed when its decoding ends. Every level-1 ref its
     field values hold and that is not yet bound, those of defaults the decoder filled in included
     (a map key `m: {ref S: Int} = { x: 1 }`), is bound to the nearest enclosing instance that owns
     the target collection, innermost first, as in a record literal. A copy of such a record (a
     spread, a plain let copy, a field holding it, a default yielding an earlier field) keeps those
     bindings, so its keys equal its entries in a warm and a cold build alike. A `load.dir` element
     is bound before the memo keeps it, so an element served again is already bound. Known limit,
     queued (EVAL-LOADPARTS-BIND): an element whose binding copies a nested record that owns a
     collection is decoded again on each warm build (correct, but NFR-02's per-file cost is lost for
     that shape). Reason: v0.3 run (EVAL-LOADIDENT): `m: {ref S: Int} = { x: 1 }` in a record loaded
     from JSON gave `E3505 … ref S has no enclosing I to resolve against`, and its copies' map keys
     did not equal the entries; only the refs written in the JSON were bound. The briefed false
     E3503 through copies of a loaded record did not reproduce.
     [amended by 502]

498. **A bound level-1 ref names, and equals, the entry its instance's field holds at its key
     (EVALUATION.md §3.4; TYPES.md §6.3, §7.5; follows 79, 315, 410, 486, 492).** When an instance
     is completed, each unbound level-1 ref or map key it holds binds to the owner of the entry that
     the instance's field holds at its key: the instance itself for an entry it owns, and the source
     for an entry a spread supplied (486). With no such entry it binds to the instance, so
     dereferencing it is `E3501`. A bound level-1 ref carries the owner of the entry it names,
     whatever binds it: the instance's completion, a layer line that writes it, or a rebinding after
     an amendment. So `==`, `in`, `contains`, `indexOf`, a map's key lookup and a set agree on it
     (one equality), and dereferencing it reads that entry's content. When an amendment makes an
     entry the copy's own, the refs bound to the entry it replaced move to the copy. An entry the
     amendment leaves unchanged keeps its owner, and so do the refs bound to it. This holds for
     every kind of copy (492): a let, a function's result, an inline literal, at any depth, with or
     without layers, warm and cold. Reason: v0.3 run (EVAL-CONTAINSEQ rounds 1-3): `t3 = { ...std,
     pick: low, m: { low: 3 } }` gave `t3.m.keys()[0] == t3.tiers.low` true but
     `t3.m.keys().contains(t3.tiers.low)` false, and `nested.pin == std.pin` false: the literal
     bound its refs to t3 while t3's field held std's entries; under a layer, refs written or
     rebound into a spread copy of a function result or an inline literal read the source's old
     content.

499. **A layer line keeps the key of the keyed-list element its path names (EVALUATION.md §7.1,
     §9.2, §9.3; TYPES.md §9.1; ERRORS.md E1913; follows 25, 305, 469, 486, 487, 490, 492, 494,
     495).** An amend line whose path names an element of a keyed list, by key or by position,
     leaves that element the key it had. The rule covers a line that replaces the element whole, one
     that amends its key field alone (`oo.y.k: "z"`), and one whose §9.3 step 3 re-derives a
     defaulted key field (`k: String = id` with `oo.y.id: "z"`). Each is `E1913` when the element's
     key afterwards is another, a computed value included. The checker reports it when one line
     states both keys: the segment and the key field as a word, a string or integer literal, or a
     name it resolves to a key, member or entry of the key's own collection or enum, bare or
     qualified. A name that resolves in scope is computed (494, 495). A key field of another type is
     left to its type finding. A ref into a chain's or a field's collection is left to evaluation.
     Such a line is judged alone, because each layer is also evaluated singly (469). Otherwise the
     rule is judged once per let, after all of its lines in every active layer are applied, whatever
     their order (as E1908 keeps disjoint lines order-free). Each element a line rebuilt is compared
     with its identity key, so a line that restores the key also restores the element. The finding
     is hard like `E1905`: the let is poisoned, and the finding is set by the layer at the last line
     that changed that element's key. The static form does not wait for the key to exist: a keyed
     list never grows, so no fix of the line keeps another key. The way out: state the key in the
     line (replace the element with its key field written), amend the key field too, or rename the
     element with the edit op `rename`. Edits never write such a line: `Set` of a key field, or of
     an element with another key, is `ErrNotEditable` (`key`), and the re-check refuses a layer
     write that changes a re-derived key (E19). Reason: v0.3 run (CHECK-AMENDKEYMATCH): such lines
     passed silently. Lookups read the element's identity key, verification's `E3102` checked the
     identity key, and `Graph` named the key field, so one element answered to two keys.

500. **A replacing literal's key field is rewritten only when it states the renamed key as a token;
     a member key keeps its qualifier and is printed bare; a ref-typed map key is a ref wherever no
     value walk states it (API.md R7, E11, E12, E22, X2; follows 310, 318, 483, 484, 489, 490, 494,
     496, 499).** When a layer line replaces a keyed-list element whole, `Rename` rewrites the
     literal's key field only when it states the element's old key as one of these tokens: a string
     literal without interpolation; an integer literal; a bare word that no scope resolves (a
     symbolic key, a member, or an entry step 1 finds); a qualified member (`Q.a`), whose name is
     rewritten and whose qualifier is kept, as for a `[Q.m]` segment. `Refs` lists exactly those
     tokens, through one shared test, so a key field stating another key is neither listed nor
     rewritten. Any other key field is left as written: a constant, a let or any name in scope, a
     selector naming an entry (`items.sword`, whose name is rewritten once as a ref of that entry),
     a call or any other expression. The re-check judges what follows: `E1913` refuses the rename,
     nothing is written (E19), and the Undo of an accepted rename restores every token. A key field
     is never rewritten whole around a token another reference rewrites. A symbolic word key of a
     map literal typed `ref C`, C a let's collection, is a ref of C's entry wherever no value walk
     states it: `layer` in an amend line's value, active or not; `code` in a field default, a
     constant, a function or lambda body (483, E12); `check` in a check; `view` in a view. A key
     into a per-instance collection stays judged per instance (483). An index or a never-failing key
     test (`hasKey`, `get`, `find`) is a `code` ref of the element its receiver reaches statically,
     by identity: a let alias, a field and a spread copy count, and a dynamic receiver is refused
     `computed` (483). This holds on a list keyed by an enum, or by a ref whose chain ends at an
     enum, written with a member bare or qualified (`hs.one.rs[a]`, `hs.one.rs[Q.a]`,
     `hs.one.rs.hasKey(a)`, `z.es[Q.a]`). The member name is rewritten, the qualifier kept, and the
     member printed bare even where a name of that word is in scope (496: a value typed by an enum
     is printed bare; 490, 495: step 1 comes first). A stated base value and a computed layered
     value at one path have different spans, so they are two refs (R7: value refs merge by span);
     only computed values at one path merge. Reason: v0.3 run (EDIT-RENAMEKEYS3 rounds 1-4): a
     selector key field in a layer line made `Rename` fail with `*InternalError` (two overlapping
     changes, X2); a constant, a let or an expression key field was rewritten whole, changing its
     meaning; a key field naming another key was rewritten without being listed, so its Undo could
     not restore it; a qualified member key field was left stale; and a layer line's and a default's
     ref-typed map keys, enum-leaf and enum-keyed member reads, and member key tests were not
     listed, so E19 refused the renames they broke or, for a key test, its result silently changed.

501. **§9.3 step 3 re-evaluates only the defaults whose inputs changed, and a re-derived default
     comes via the literal that omitted it (EVALUATION.md §9.3, §13; API.md §5.2 `Origin.Via`;
     amends 492; follows 187, 464, 486).** When an amendment replaces a field of an instance, a
     later field that came from the instance's own default is re-evaluated only when one of its
     inputs changed. Its inputs are the fields its default names (bare or `self.f`) and the fields
     its type's arguments name; one has changed when it is the field the line replaced or a field
     step 3 re-derived before it. Every other defaulted field keeps its value, its entries'
     identity, the refs and map keys bound to those entries, and its provenance, wherever the
     instance is held: 492's rule for an instance held at its own place and at a copy's is now the
     rule for every amended record. Record parameters and constants are not inputs: no amendment of
     the instance changes them (an amended copy keeps its arguments, TYPES.md §11.1). A re-derived
     default is `default` at its default expression; its `via` is the literal or object that omitted
     the field, the same as without the layer, and its layer is that of the last amendment that
     changed one of its inputs (464). Reason: v0.3 run (EVAL-DERIVEKEEP): a re-derived default came
     via its record's own provenance, so `config.server.url` read `default … via (default … via
     (literal …))` while its siblings read `via (literal …)`; an amendment also re-evaluated every
     later default of a record held at one place, at full step cost, to equal values.

502. **A load.dir element whose binding copies a nested collection owner is served again
     (IMPLEMENTATION-PLAN §7.6 NFR-02; EVALUATION.md §3.4, §4.2; amends 497).** Binding a decoded
     element's refs (497) may change only the instance links of the copies it makes, a nested record
     that owns a collection included; the kept element holds those copies, so such an element is
     served again on a warm build, and a changed file costs only its own decoding. The decoder's own
     side is judged as before: an element whose decoding itself changes evaluator state, as a
     default does that builds or yields a record owning a collection (`q: Q = { name: "d", tt: [{
     name: "t" }] }`) or reads a constant, is still decoded again on each warm build (correct, known
     limit, v0.4). This replaces 497's known-limit sentence. Reason: v0.3 run (EVAL-LOADPARTS-BIND):
     after 497, every element of such a load.dir was decoded again on every warm build.
     [amended by 559]

503. **A rename refused for its refs lists them wherever it is refused (API.md E12, E19, E21, R6,
     R7, R8, W10; follows 238, 310, 464, 483, 489, 499).** When a `Rename` is refused `computed`, or
     `layered` by its refs, Detail lists every `value` and `key` ref of the target that the rename
     cannot rewrite, in R8 order, once each, as `Refs` reports them with the layers active. A
     keyed-list element's key field is not listed, because E11 moves it (310). The paths a shared
     token names (483) follow, in byte order, without repeating a path already listed. This holds
     whether the editability step refuses the target itself (a key in a field default, layer on or
     off) or its refs refuse it past that step. The refs are gathered where the editability step
     refuses, which stays where E21 puts it, and the error then stays `*NotEditableError`
     `computed`. While layers are active, the refs are gathered on the session's analysis. A
     computed ref is judged there: a keyed-list key field is E11's to rewrite (310), and the
     re-check refuses a layer line whose key field states another key or none (E1913, 499); any
     other computed ref takes its `Set` verdict, else `computed`, and `layered` when a layer sets
     it. `layered` wins the reason (464), and `Layer` names, for each such ref, the layer that gives
     its final value (W10), the first of these in the active layers' order. So a computed value ref
     that only the active layer creates refuses the rename. A stated ref is judged on the analysis
     the edit plans on, because the rename rewrites its token: a stated value a layer line
     overrides, or one only a layer holds, is never stuck. A refusal with no stuck ref keeps its
     way-out Detail. When the refs cannot be gathered at the editability step (R7: a value that
     could hold a ref cannot be computed), the refusal stays `computed`, and Detail begins `refs not
     listed: <root> could not be computed`, then the way out, so a partial list never looks
     complete. Past that step, refs the analysis the edit plans on cannot compute fail the rename
     `ErrNoValue` naming that root, qualified when it is not the path's own resolved root, with the
     findings that explain it, as `Refs` does. When only the session cannot compute them, the plan's
     judgement stands and the re-check refuses the edit for that value's error (E19); with
     `AllowErrors`, which lets that error through, the rename fails `ErrNoValue` as without layers.
     Refusals for any other reason list no refs. Reason: v0.3 run (EDIT-E12DETAIL rounds 1-4): a
     rename refused at the editability step gave no refs; a rename refused by its refs listed them
     in byte order; under an active layer the list missed a ref `Refs` reports, and a rename that
     only a layer's computed ref should refuse was applied; a rename whose refs could not be
     computed named the renamed entry's root. [amended by 506]

504. **A default or initializer yielding an existing value, or any value inside it, shares its
     instance through binding, rebinding and step 3 (EVALUATION.md §3.4, §4.2, §9.3; TYPES.md §6.3;
     API.md R7, R11; follows 79, 410, 478, 486, 491, 492, 498, 501).** A field whose default or
     initializer yields an earlier field (`b: Q = self.a`), an element or record reached inside one
     (`alt: Q = qs.q`, `deep: Q = gs.g.inner`, `au: U = uu.x`), a let or a parameter is a copy of
     that value. Its entries are its source's, and so are the refs and map keys bound to them. This
     holds even when a ref inside it binds only when an enclosing instance completes, and it holds
     in the unbinding and rebinding passes of a layer. The first place in walk order is the
     instance's own place: Graph puts the nodes there and Refs lists the reads there. When an
     amendment, or a decoder's completion, makes a record's entries its own, every other field of
     that record that holds one of those entries follows them, at any depth, in a record, list, map,
     pair or optional, each shared value walked once; only the record's own instance's entries move,
     and a foreign or spread source's entries stay where they are. So a default kept by §9.3 step 3
     (501) holds the same entry as its source, and `==`, `in` and `contains` agree after any
     amendment of a sibling field. A line that amends at or below the copy makes the entries it
     builds the copy's own, and moves the refs bound to them (486, 498). Equal values built by
     separate evaluations (two literals, two calls) stay separate instances. Reading an entry
     through a field (`r.au.w`) states no key, so it is not a `code` ref of that entry (R7). Known
     limit, queued (EVAL-AMENDEDENTRYCOPY): an amended copy of an entry held outside its collection
     (`amend r { alt.tt.t.w: 5 }` with `alt: Q = qs.q`) keeps the entry's identity, so Graph has no
     node at its own path. Reason: v0.3 run (EVAL-DEFAULTCOPY): such a copy was rebuilt once per
     place and given its own entries, so `r.b.tt.t == r.a.tt.t` was false and Graph had nodes below
     p:r.b; under a layer, the unbinding and rebinding passes re-owned a shared base record's
     entries; after 501, a kept `au: U = uu.x` still named the record from before the amendment. [amended by 510]

505. **A dependent field's default, spread or layer value has the origin of any such value, a bare
     case it names is filled via the symbol as written, and a literal it passes along stays kept as
     written (EVALUATION.md §13; TYPES.md §8.2, §11.4; API.md §5.2; follows 464, 468, 501).** A
     value a dependent field gets from its default is `default` at its default expression, with
     `via` the literal or object that omitted the field; under a layer it takes the layer 501 gives
     a re-derived default. A value a layer writes into a dependent field is `layer`. One a spread
     copies is `spread` via its original, as for a plain field. When verification converts such a
     symbol to a case written bare, the case's defaults, and an optional field it leaves out, come
     via the symbol where it was written: the case-name token itself, inside an `if` or a compound
     right-hand side as much as alone, and through any spreads. They take the layer of the place the
     symbol was written, as if the case had been written there with its fields. The evaluator keeps
     that written site beside the provenance, which stays slim and is never rewritten (373), and
     carries it through spreads, memo replays and world copies. Origin.Text stays the value as
     written (468). A default, spread or layer only passes a literal along: an integer or string
     literal written for a dependent field, or loaded into one, stays kept as written through them
     and converts at verification like the literal itself (an Int to a Float branch). A computed
     value, a call's result included, never becomes kept as written by passing through them, so a
     computed Int reaching a Float branch through a default, spread or layer is still `E3802`. A
     default §9.3 step 3 re-derives has no `Replaced`: only an amendment's line replaces a value.
     Reason: v0.3 run (EVAL-DEPDEFAULTPROV): a dependent field's default, layer value or spread copy
     kept its symbol's bare `literal` origin; the defaults of the case it named lost the layer, and
     came via the whole default expression when that was compound; an Int literal reaching a Float
     branch through a default, spread or layer was a false `E3802`.

506. **Under an active layer a rename never rewrites a computed ref, and refuses a token whose
     rewrite would retarget its layered read (API.md R7, R8, E11, E12, E19, E21; amends 503;
     follows 310, 483, 486, 489, 491, 494, 496, 500).** A computed ref has no token: `Rename`
     never rewrites its span or its let's name, applied or undone. While layers are active, a
     computed `value` or `key` ref that either the session's analysis or the analysis the edit
     plans on judges stuck refuses the rename, at the editability step and past it; a
     keyed-list key field stays E11's (310). The reason is `computed`, or `layered` when a
     layer sets the ref (464). Detail lists these refs in R8 order, once each, whichever
     analysis listed them, then the shared paths. It may name a base computed ref that `Refs`
     with layers active does not list (amends 503's "as Refs reports them with the layers
     active"). A token in any key position (a key selector, a word or string value or key, a
     map literal's word or string key, a string or integer index, `hasKey`, `get`, `find`, a
     constant's key included) whose reading in the base evaluation reaches the target, but
     whose layered reading does not, is listed under the target. The base evaluation is the
     history of the amended lets (489). The rename is then refused `computed`, with the path
     the layered read reaches listed as shared (483): rewritten, the token would name another
     entry, or none, under the layer. When the layered read reaches, by the target's key, an
     entry an active layer's line built through a let the analysis keeps no base value for (an
     unamended copy, or a let that re-adopts the collection), the base reading is unknown. Such
     a token also refuses `computed` with that path. This may refuse a read of an unrelated
     instance of the same collection, which is accepted. A layer line that replaces the
     target's entry in place is not such an entry: its key segment and key field are rewritten
     with the readers (491, 494). Per-instance map keys, in amend lines and defaults, are
     judged by the instance the line's path or the default's record reaches; a default several
     instances take is a shared `code` token, refused `computed` when the instances name
     different entries (483). `Refs` and `Graph` failures under active layers carry the
     findings `Value` gives (R6). Known limits, v0.3: an edit applied under active layers is
     not re-checked without them (E18; a second analysis would contradict 474), so a rename
     whose base break the layer masks is written (a constant-key index read, `bb.oo[kx]`);
     queued. `Refs` with layers active omits a read that `Rename` rewrites when the layer line
     replaced the only entry the copy shared (491); queued. Reason: v0.3 run (EDIT-REFS4 rounds
     1-3): under a layer replacing a spread copy's list with a literal, `Rename` rewrote the
     let's own name for a computed ref, and rewrote `.x`, `["x"]`, `hasKey("x")`, `{ x: 1 }`
     and reads through an unamended copy, which then named the layer's other entry (`ix` 1 → 9,
     `hk` true → false) with no finding; and a refusal's Detail did not follow R8 order.
     (Amended 2026-11-15: the first known limit is closed by 561; 474's "a clean edit adds no
     analysis" concerns its Undo check, which still adds none, not E18's re-check.)
     (Amended 2026-11-16: its second known limit is closed by 574: an entry a layer line replaced
     in place also stands for the entry it replaced, so `Refs` lists such a read, as 489 and this
     item require.)
     [amended by 652]

507. **Stage C walks a shared value once (EVALUATION.md §8.1, §12.1; extends 504's own-place
     rule).** A value held at several places is traversed once in stage C: a record by instance
     and identity (already the case), and a list, map, table or pair by value identity. A check
     run, a finding and a value path inside such a value belong to its first place in walk
     order, as 504's own-place rule gives. A container met again is walked again only when some
     record was given an identity in place (EVALUATION.md §4.1) since that container's last
     walk. The test is deliberately conservative, so a check observing identity still runs once
     per (instance, identity) and never misses its new identity. Any other revisit is skipped
     at O(1) and costs no step. The memo's signature of an entry walks it the same way. It
     notes each revisit by its place and the first place of the value met again, so while a
     value is invalid, equal signatures imply the same sharing and the same invalid values, and
     two graphs shared differently never replay one another. Stage C's work is linear in the
     number of distinct values, times one plus the number of in-place retags during it. This
     does not change 195: its exponential-tree bound concerns the free verification walk of
     stage B. Reason: v0.3 run (RULES-SHAREDONCE): `w_i = [w_{i-1}, w_{i-1}]` made stage C cost
     2^depth (172 ms at depth 20) while producing nothing past the first walk; review round 2:
     a back-reference without its place let `[A, A, C]` and `[A, B, A]` sign alike.

508. **A poisoned load.dir table is repaired from its files; an old value held in error is not
     written back (API.md E9, E10, E19, E20, E22, E23, M9, N6, V2; EVALUATION.md §7.1; amends
     273, follows 309, 485).** On a root table with no value that a `load.dir` of a literal
     glob without `at:` reads, `Remove`, `Set` and `Reset` of an entry or of a plain field (one
     wire member, no input, driver or computed type), `AddEntry` and `Retire` are planned from
     the JSON files the loader's own walk matches, in path order, over the edit's state (S12,
     S5); an entry is keyed by its file's stem. `Remove` deletes the file whatever it holds, E4
     judged first. `Set` and `Reset` write through the file's object, a default written
     explicitly. `Retire` writes `"$retired": true` as the first key (E10); its lock line
     follows E20, so under `AllowErrors` an entry that does not evaluate gets none. `Move` is
     `NotEditable` `order` (E9). A file that does not parse, or repeats a key, takes no `Set`,
     `Reset` or `Retire`: that stays `ErrNoValue` (485). The Undo carries old values as on a
     table with a value (E23): the old bytes are decoded with a top-level `$retired` set aside
     and printed as `Source` literals (`FromJSON` only for a decoded dependent symbol), and a
     retired entry comes back through a `Retire` after its `AddEntry`, on the valued path too.
     An old value is held in error when a finding inside it leaves it no value: a static typing
     error that gives a node no type (`E2102`, `E2110`, `E3002`, `E3003`, `E3008`; `E3301` or
     `E3312` on an item no field claims) or a §7.1 hard load or decode finding (`E7xxx`). §7.1
     soft findings, checks, `E3302` and `E3317` never count. As in 273, no op can write a value
     held in error back, so the edit applies and the Undo leaves that inverse out. Any other
     old value the Undo cannot carry keeps E19's refusal, the root's error: computed text, or
     text `Source` cannot read back (a record typed through an import alias). The same rule
     holds for a `.canon` literal table. M9 judges the numbers of a file written this way by
     its fields' declared types. Known limits, v0.4: a single-file `load()` table with a bad
     entry stays `ErrNoValue`; so do a `load.dir` with `at:`, non-plain fields (`@json(path:)`,
     inline, pairs), `"$retired": false` under `Retire`, and a table poisoned by duplicate
     stems. Reason: v0.3 run (EDIT-JSONREPAIR, rounds 1-5): one broken JSON entry made its
     whole table unrepairable, its own `Remove` included, against 309; reviews found Undos that
     lost valid entries (an alias-typed literal, a retired file, a soft finding, keys that
     encode alike) and an inverse form that differed from the valued path.
     (Amended 2026-11-15: its known limits are ruled by 562.)
     (Amended 2026-11-16: its known limits are ruled by 562.)
     (Amended by 591.)

509. **Stage B verifies a shared value once where its place changes nothing (EVALUATION.md §5,
     §12.1, §14; extends 504 and 507; amends 195).** In the walk of one verified value, a
     record, list, map or pair met again at the same declared type is not walked again if its
     earlier visit converted nothing and spent nothing. Spending means judging a dependent
     value, evaluating or reusing a type function, reading a type argument, binding an applied
     record's arguments or a dependent map's binder. An earlier visit that found nothing stands
     for every later visit, except that a visit in a `past` slot does not stand for one outside
     it. Finding something means a finding, a mark, a retired use, an unbound ref, a ref or
     asset look-up, a `where` run, or a remembered instance replayed. An earlier visit that
     found something stands only for a later visit in the same table entry, with the same
     retired entry around it and the same `past` slot, inside the same record instances being
     verified. Anywhere else the value is verified again. A value verified once is reported at
     its first place in walk order (path, related locations, the entry its message names), even
     where another place's path sorts first in IMPLEMENTATION-PLAN §4.4's order. Each entry of
     a top-level table or list is a walk of its own for this rule. Places in different entries,
     and places verified again, each report, and §14 keeps the least of their identical
     findings. A revisit costs no step. A visit that converted or spent is never reused, so
     step counts and where `E4401` lands do not change. [amended by 577: a converting
     visit that found nothing and moved no step counter is reused] [amended by 654: a visit
     at a closed type that charged is reused by charging its steps at once] Tables, scalars
     and refs are walked at
     each place. Amends 195: a shared tree is no longer exponential under the free verification
     walk. Known limit, queued (VERIFY-SHAREDFOUND): a value with a finding, reached inside
     distinct record instances, is verified again inside each, so such a tree stays exponential
     (only an invalid value). Reason: v0.3 run (VERIFY-SHAREDONCE): `w_i = [w_{i-1}, w_{i-1}]`
     cost 2^depth in stage B (depth 20: 1.6 s, doubling per level). Review round 1: keying on
     the per-visit env and the holder left `{a: [w], b: [w]}` exponential and made its memory
     exponential.
     (Amended by 651: the known limit is kept without a version.)

510. **An amended copy of an entry held outside its collection is a record of its own, and an
     element assignment passes on no identity (EVALUATION.md §4.1, §4.2, §9.3; TYPES.md §6.3,
     §7.5; amends 486, 504; follows 79, 411, 478, 491, 498, 501).** When a line amends at or
     below a value that is a copy of an entry, and that value is held anywhere but in the table
     or keyed list the entry belongs to (a let, a record field, a map value, a plain list's
     element, an optional, a copy of another package's entry), the amended value has no
     identity: it is a new record, not an entry. `==` with the entry compares fields (TYPES.md
     §7.5), so it is false when their contents differ. It is no member of the entry's
     collection, so converting it to a ref of that collection is `E3503`, and the entry itself
     is unchanged. Entries it holds that the amendments leave unchanged keep their identity
     (486). Those a line amends at or below are its own, and Graph puts their nodes at its path
     (`p:e.tt[t]`, `p:r.alt.tt[t]`, `p:r.al[0].tt[t]`). An element a line amends inside the
     table or keyed list that a let or a collection field holds keeps its key and identity
     (486). An element a line amends inside a keyed list that no let or field owns as a
     collection (a map's value, a list's element, an optional field or let, 411) keeps its key
     in that list and takes a collection of its own, so it equals no other entry and Graph puts
     its node at its path (`p:mm.mk[a][x]`). With no layer active, or only the source amended,
     the copy is the entry (79, 504). An element assignment through a `var` never gives the new
     element the identity of the one it replaces. An entry assigned keeps its own. Any other
     record assigned into a keyed list takes an identity by its key field, in a new collection
     of its own, as a keyed-list literal outside a let gives (TYPES.md §6.3). A plain list's
     slot holds the record as it is. This closes 504's known limit. Known limits, queued
     (EVAL-KEYEDSLOTKEY): a record assigned into a keyed list's slot whose key field differs
     from the slot's key, and element assignment into a `var` table. Reason: v0.3 run
     (EVAL-AMENDEDENTRYCOPY): `let e = uu.x` amended by a layer kept x's identity, so `e ==
     uu.x` was true with different contents. `mm.mk["a"].x` amended in a map value's copy of
     `h.uu` stayed a member of `h.uu`. In a var copied from `hh.uu`, `xs["x"] = { n: "x", w: 3
     }` was a member of `hh.uu`, and in a plain var list `xs[0] = hh.uu.y` took x's identity. [amended by 512]

511. **A field's wire-form walk meets a shared value once (WIRE.md §5.1, §5.3, §5.4;
     EVALUATION.md §5, §12.1, §14; extends 504, 507 and 509).** Verification looks for the
     parts of a field's value with no wire form (`E8102`) in one walk of that value; records
     are not entered, as before. The walk meets each list and map, and each `Duration` it
     reports, once by value identity. A part held at several places of the field's value is
     reported once, at its first place in walk order (element order, a map's key order), with
     that place's path, even where another place's path sorts first in IMPLEMENTATION-PLAN
     §4.4's order. Within one field the unit, the field name and the part's location are the
     same at every place, so only the path is chosen. Unlike stage B's scalars (509), a
     `Duration` is not reported again at each place. Equal Durations that are separate values
     are each reported. Each field of each record instance verified is a walk of its own: a
     value that two fields or two record instances hold is reported in each, with that field's
     name and unit, and §14 keeps the least of identical findings. A record instance stage B
     does not verify again (509) reports only where it was verified. The walk keeps only the
     set of distinct values it met, nothing per visit. The findings reported do not change,
     only the path a shared part is named at. Reason: v0.3 run (WIRE-SHAREDONCE): `r = {a: w20,
     b: w20}` with `w_i = [w_{i-1}, w_{i-1}]` cost 2^depth in the walk (118 ms at depth 20,
     doubling per level); a fractional `Duration` was listed once per path, 2^depth `E8102`
     that §14 collapsed (depth 18: 3.2 s, 1.36 GB peak; after: 0.6 s, 283 MB).

512. **An element assignment keeps the key of the keyed-list or table slot it fills
     (EVALUATION.md §4.1, §7.1; TYPES.md §6.3, §9.1, §9.3; ERRORS.md E4004; amends 510; follows
     305, 499).** `xs[k] = v` through a `var` into a keyed list or a table leaves the slot the
     key it holds. The element must answer to that key every way it is looked up: by its
     identity key when it is an entry, checked first, and in a keyed list by its key field.
     Otherwise it is `E4004`, a hard error at the assignment statement naming the slot's key
     and the element's; the root aborts as for `E1913`, and a collection the frame owns is left
     unchanged. An entry whose key is the slot's keeps its own identity, in a table as in a
     keyed list (510). Any other record assigned into a table takes the slot's key in a new
     collection of its own, never the identity of the entry it replaces: it equals that entry
     only when their fields are equal, it is no member of the source table, and it is not
     retired. Assigned into a keyed list, it takes an identity by its key field (510). A key
     new to a var table or keyed list stays `E4002`. The way out: give the element the slot's
     key (a record literal, or `{ ...e, n: "x" }`, with the key field written), or rebind the
     whole var. Known limit, v0.4: a keyed-list literal re-keys an entry it holds by its key
     field (`var xs: [V] keyed by n = [tv.z]` gives `xs.contains(tv.z)` false), where an
     assignment refuses it; neither is stated for literals. Reason: v0.3 run
     (EVAL-KEYEDSLOTKEY), closing 510's known limits: in a var copied from `hh.uu`, `xs["x"] =
     hh.uu.y` repeated a key, which verification's `E3102` reported far from the cause;
     `xs["x"] = { n: "z" }` silently renamed the slot; an entry of another key (`tv.z`,
     `byMark.q`) answered to two keys; a record assigned into a var table took the replaced
     entry's identity, retirement included, so `ts.sword == items.sword` was true with
     different contents.
     [amended by 557]

513. **Stage A converts a shared value once per conversion where its place changes nothing
     (EVALUATION.md §4.3, §12.1, §14; follows 504, 507, 509, 511).** In one conversion at a
     storage point, a list, map or pair met again at the same declared type is not walked again
     if its earlier visit reported no finding, ran no `where` and spent no step, and no value
     has been marked since (invalid, amended, copied or kept as written). That visit's result
     then stands for it, at O(1) and no step. A visit that found something, ran a `where` or
     spent is made again at each place, so the findings, the `where` runs, the step counts and
     where `E4401` lands do not change. The memo is keyed by the value and its declared type
     only, never by path, holder or site, and lives for one conversion. The conversion walks no
     record, table or ref, so it gives and shares no identity. A `Float32` whose value is
     already binary32 and whose type is already `Float32` is kept, and so is a map none of
     whose keys or values changes, as a list already was, so a value stored again keeps its
     sharing. Stage B, stage C and the wire walk then meet it as one shared value, and a
     finding inside it is reported at its first place (507, 509, 511). Known limits, v0.4: a
     `where` leaf still runs once per path (§4.3), and an invalid leaf still reports once per
     path, §14 keeping the least; such trees stay exponential. Reason: v0.3 run
     (EVAL-STORESHARED): `w_i = [w_{i-1}, w_{i-1}]` with a leaf whose storage is checked
     (`Duration`, `Int8`, `Int(0..)`, `Float32`) cost 2^depth in stage A for valid values, and
     a `Float32` leaf, rebuilt at every place, unshared the tree (depth 20: 7.5 s, 1.57 GB
     RSS). Review: a reused visit must not hide the second place of an invalid value, nor drop
     an invalid mark a sibling set since that visit.
     (Amended by 651: the known limit is kept without a version.)

514. **A layer file whose amendments name a broken declaration is broken; the let it amends is
     no such name (TYPES.md §1; EVALUATION.md §1, §7.2, §9.1; API.md R6, R7, R15; follows 185,
     463, 472).** TYPES.md §1's 'every declaration whose body names a broken declaration'
     covers a layer file. A layer is broken, a Recheck included, when an amendment's value or
     path key names a broken declaration (a function, method, let, const or type, directly or
     through what it calls). The let an `amend` block targets is not such a name: a broken
     target is poisoned by its own break, and the layer's other amendments still apply and
     report. While a broken layer is active, and when it is evaluated singly as a declared
     layer (472), every value it amends is poisoned silently. R6 reads a broken active layer
     whole: a root it amends takes as its cause the errors in the layer's amend blocks, else
     the broken declarations those blocks name, never a block's target. So `Value`, `Refs` and
     `Graph` fail `ErrNoValue` naming the amended root, and an edit's re-check meets it the
     same way (463). A soft conversion finding of a fn result (`E3503`) is not this: the
     unconverted record stays, marked invalid (185). Known limit, v0.4: a layer broken by an
     error outside every amend block (a syntax error after the blocks) poisons its roots with
     an empty R6 cause, as before. Reason: v0.3 run (LAYERFNREF-b rounds 1-2): a layer calling
     a broken fn stored a record in a ref field and a ref of another collection as a tt ref,
     and an untyped record literal gave an internal compiler error in check, build and edits,
     even with the layer only declared; breaking a layer for the let it amends hid its other
     lines' findings and left their roots with no cause.
     [amended by 556]

515. **A run's verifiers share the indexes of its top-level ref targets (EVALUATION.md §5,
     §4.5, §10.5 item 6; follows 446).** A verifier indexes a ref's target collection, each key
     to its first entry. A top-level let's collection, or one on a path through its fields,
     forced through the run's own evaluator, is indexed once per collection value and read by
     every verifier over that evaluator: the host's, and those made per call with bags of their
     own (an expect subject, a test literal, a logged verification). A per-instance collection
     (a level-1 ref's field) is indexed by each verifier on its own. A child evaluator's
     verifiers (an `expect package` world's, a conformance vector's) index apart, per call, so
     a discarded world or vector keeps no index alive. A throwaway evaluator's host (test
     calls, drivers, edit hosts) shares an index of its own, which dies with that evaluator.
     Settled values are immutable (§4.5): an in-place update reaches only a collection its
     frame alone holds, which no verified value reaches, and an in-place retag gives an
     identity to a fresh record or keeps the key. The index dies with its run, so a warm
     rebuild never reads one built over the last snapshot. Reason: v0.3 dry run
     (VERIFY-REFINDEX): `canon test` on Resource took 287 s against 55 s in v0.2.0, every
     judged literal re-indexing every target table (136 GB allocated, GC 62% of CPU), and 70-94
     s once the indexes were shared; sharing every target for the run instead kept each world's
     rebuilt tables alive (150 `expect package` over a 30,000-entry table rose from 164 MB to
     4.0 GB). Known cost, v0.4: `canon test` still runs a second full check for its warnings
     (449), about +37 s on Resource.
     [amended by 553]

516. **A narrowing condition in error proves only what some reading of it could prove, and
     unsurely (TYPES.md §1, §6.6; ERRORS.md E3402, E3403, W3401, E3601, E3603, E3605; applies
     364 and 427).** When an operand of one of §6.6's rows has the error type, the side that
     row fills holds *unsure* facts. When the path `p` is in error in `p != none`, `p == none`,
     `p == e`, `p != e` or `p is c`, the facts cover each stable path that differs from `p`
     only in the part in error and whose root was declared before the condition: `zzc.values !=
     none` covers `c.values`, never `c.more` or a local declared later; a root alone in error
     covers single-segment paths only; an unknown segment after a known prefix covers every
     one-segment continuation of that prefix; a known root whose type is in error covers only
     its own path. When the other operand `e` of `p == e` or `p != e` is in error, `p` is
     unsure on both sides. When the case of `p is c` names no case (`E3605`), `p` is unsure on
     the true side, with no case fact. Unsure facts carry their condition and side, and the two
     sides of one condition never meet (T(C) ∩ F(C) = {} for every typed C), so the facts after
     a statement keep none of what both sides of its own condition added; a path sure on either
     side of a ∪ is sure, a path held on one side only of a ∩, or unsure on either side, is
     unsure; §6.6 kills remove them like any fact; an unsure fact never narrows to a case. A
     condition in error that is no row (a name, a call, a field read, an index, an ordering)
     gives no facts, as "anything else" does under every reading. An unsure fact narrows `T?`
     to `T` at that read and silences only the findings on that path's presence (`E3402`,
     `E3403`, `W3401`, a missing `none` arm, a `none` pattern). A `let` or `var` with no type
     annotation whose initialiser is an unsure read keeps that read's `T?` under an unsure fact
     that it is present, which an assignment or a loop kills (§6.6); a local with a declared
     type gets no such fact. Everything else stays reported (364): a path no reading could
     narrow, a root declared after the condition, a local declared optional, a var assigned
     since, a read after a branch that completes normally. Known limit, v0.4: a field read on
     `p` after `p is <no case>` is still a false `E3003`. Reason: v0.3 release gate,
     progen-nightly mutation E2102, seed 4295975454: `if zzc.values != none {
     enumOf(c.values).name }` reported `E3403` on `c.values`, which the reading `c` proves
     present (TYPES §1); the bug is as old as v0.2.0. 338's `argsInError` was reverted for
     hiding independent errors, so the silence is bounded by what some reading proves, never
     "everything after an error" (review rounds 1-3 found and closed each over-silencing). The
     mutation shrinker now keeps an extra finding only when undoing the mutated site removes
     it: the first archive had been cut to `if zzc`, whose `E3403` the site does not cause.
     [amended by 555]

517. **Float exactness holds by construction, whatever the consumer's contraction flags
     (CONFORMANCE.md §5; CODEGEN.md §6.3, §7.4, §9; IMPLEMENTATION-PLAN §7.8; amends CNF-03's
     flag requirement).** Every runtime helper that multiplies rounds its product before any
     other use: Go `CheckFloat(float64(a * b))`, C++ a `volatile` local. TypeScript needs
     nothing. Under Clang, `canon_runtime.h` compiles its helpers under `#pragma
     float_control(precise, on)`. It stops the compile with `#error` on every relaxation a
     compiler announces: `__FAST_MATH__`, `__FINITE_MATH_ONLY__`, `__ASSOCIATIVE_MATH__`,
     `__RECIPROCAL_MATH__`, `__NO_SIGNED_ZEROS__`, `_M_FP_FAST`, `FLT_EVAL_METHOD` other than 0
     or 1, `_M_IX86_FP` < 2. `canon::FloatEnvironmentFault()`, called first by every C++
     conformance run, detects a rounding mode other than to-nearest, flushed subnormals and a
     fused product. `-ffp-contract` and `/fp:contract` are free. Reason, from v0.4 research P6:
     generated Go fused `a * b + c` on arm64, loong64, ppc64le, riscv64, s390x and amd64 v3
     through the helpers (`refinedLevel(149) = 15.600000000000001`, canon says 15.6); GCC 15 at
     `-O2 -march=x86-64-v3` fused a range-refined product on the main path (`refinedLit(0.4) =
     0.7400000000000001`); pragmas cannot hold: Clang's `-ffp-contract=fast` overrides them,
     GCC ignores the STDC one, and `#pragma GCC optimize` blocks inlining; no compiler
     announces its contraction mode; Clang's `-funsafe-math-optimizations` links a
     flush-to-zero start-up that only a run-time check sees.

518. **The evaluator's Float results do not depend on the host (DOCTRINE §5; CONFORMANCE.md
     §1).** Go code that computes a Canon `Float` or `Float32` result rounds every product with
     an explicit `float64(…)`/`float32(…)` conversion before any other use, and calls no `math`
     function whose result differs by architecture or CPU (533). A release gate cross-builds
     `cmd/canon` for linux/arm64, darwin/arm64 and amd64 v3 and fails on any fused multiply-add
     in Canon's own code. Reason: v0.4 research P6: none fuses today (0 of 13,872 functions on
     linux/arm64, 0 of 12,623 on darwin/arm64), by the interpreter's shape alone.

519. **The outermost segment of a C++ namespace never names a global of the C library
     (CODEGEN.md §2.1; ERRORS.md E8009).** An `emit cpp` namespace, written or defaulted from
     the package path, whose first segment is a name the C library headers generated C++
     includes declare at global scope (CODEGEN.md §2.1's list: the C++17 synopses of `<cmath>`,
     `<cstdlib>`, `<cstring>`, `<cstdio>`, `<cstdint>`, `<cstddef>`, `<clocale>`) is `E8009`
     `cName`; a nested segment is free. Reason: v0.4 research P6: `fma.gen` gave `namespace
     fma::gen`, which does not compile after `<cmath>` declares `::fma`, and canon accepted it.
     [amended by 576]

520. **`match` in translated functions (CONFORMANCE.md §2.2, §2.5; CODEGEN.md §5.10, §12;
     ERRORS.md E8304, E9001; amends 365's last sentence).** A translated function may `match`
     on an enum (closed or opened), a `Bool`, an optional of these, or a variant-typed read of
     `self` or of a structured parameter (the pure function receives the case kind). Each
     target writes a `switch`, with one `case` label per member or case an arm names, in the
     arm's order, and the `_` arm as `default`; a `match` on a `Bool` is an `if`; a `match` on
     an optional tests presence first; an arm that covers nothing (`W3601`) is not written. A
     `match` without `_` ends with a `default` that signals the run-time code `E8304`: only a
     value made outside Canon (a C++ cast, a Go conversion of an `@codes` integer, an untyped
     TypeScript caller) reaches it, never a conformance vector, and the evaluator needs
     nothing. A pattern binding a name (`c(x)`) and an expression arm of a statement `match`
     are `E9001` `construct`. DECISIONS 365's last sentence holds without a new refusal: its
     own rule already keeps a decoder-made member out of every path into a translated function.
     Reason: the evaluator has `match` and every target has an exact `switch`; expanding `_`
     into labels would write thousands of labels for a wide id enum, and folding the last arm
     into `default` would silently accept a caller's cast.
     [amended by 653]

521. **`var`, assignment and typed locals in translated functions (CONFORMANCE.md §2.2;
     CODEGEN.md §5.10, §9).** A translated function may declare `var x = e` and `var x: T = e`,
     assign `x = e` and `x op= e` (`+=`, `-=`, `*=`, `/=`; `x op= e` is `x = x op e`, `x` read
     first), and write a type on a `let`. A written type, and every assignment, convert the
     value to the local's type as a storage point does (`E3201`, `E3202`, `E3204`); a `var`
     without a written type has its initializer's type, refinement included. A local whose type
     carries a refinement no translation checks (`where`, a regex, a length, an asset), a
     `String` `+=` and an element assignment are `E9001`. A local nothing reads is marked read
     (Go `_ = x`, C++ `static_cast<void>(x);`, TypeScript `void x;`), which also fixes
     generated C++ and TypeScript failing `-Wunused-variable` and `noUnusedLocals` on an unread
     `let` (CODEGEN.md §9, §8.2). Reason: the evaluator rebinds a `var` with a checked store at
     every assignment; the targets reproduce it with the exit-check helpers.
     [amended by 575]

522. **Bounded `for`, `break` and `continue` in translated functions; `while` stays out
     (CONFORMANCE.md §2.2, §2.5, §6.5, §8; CODEGEN.md §5.10; ERRORS.md E9001, E9010).** A
     translated function may loop `for i in a..b` and `for i in a..=b` over a range written in
     the header (`a` and `b` evaluated once, `a` first; `..=` up to the largest `Int` is
     `E4101` before the first iteration) and over a list parameter (526). Its work is bounded
     statically: a `for` does its count (from the static spans of its bounds: literals, types,
     range refinements, interval arithmetic) times one plus its body's work, a call of a
     translated function adds that function's work, and a `for` no other `for` encloses may do
     at most 1,000,000, else `E9010`. `break` and `continue` are admitted; a `break` with a
     `switch` between it and its loop is a labelled `break` (Go, TypeScript) or a `goto` (C++).
     `while` stays `E9001`, its variant `while` naming `for`. Reason: generated code has no
     step budget, so a loop must end by construction and in bounded time; a conformance vector
     spends at least one step per iteration and at most 1,000,000, so a larger worst case could
     never be checked.
     [clarified by 578]

523. **Translated functions never recurse (CONFORMANCE.md §2.2, §2.5; SPEC.md §9.1; TYPES.md
     §12.1; ERRORS.md E9001).** A call between translated functions that leads back to its
     caller, directly or through other translated functions (lookups and precomputed reads are
     data, not calls), is `E9001` `recursion` at each such call; every function of the cycle
     has no body, and `conform` computes no vectors for a function another code refused.
     Reason: v0.3 allowed it, and it was broken: Node.js overflows near 7,500 frames, before
     the evaluator's 10,000-frame limit, so a valid recursive function with a test reaching
     depth 9,000 built in 452 s, wrote 9,017 vectors and gave a TypeScript conformance test
     that fails; Go dies with an unrecoverable stack overflow and C++ with `SIGSEGV`; no target
     can mirror the frame limit, since a stack's size is a host setting.
     [extended by 579; clarified by 578]

524. **A translated function takes records, optional records and variants as structured
     parameters, read as their leaves (CONFORMANCE.md §2.1, §2.3; CODEGEN.md §5.10; extends
     365; amends ADR-0025 item 2's "by value in Go").** A parameter whose type is a record, an
     optional record or a variant is structured: the public function takes it whole (Go `*R`,
     C++ `const R&`, TypeScript `R`; for `R?`, Go `*R` with nil for none, C++ `const R*`,
     TypeScript `R | null`), and the pure function receives one parameter per distinct path the
     body reads of it, after `self`'s reads, in parameter order, then field declaration order,
     depth first, named `<param>_<path>`; the parameter itself, `<param>`, is a variant's kind
     or an optional record's presence. A path goes through record fields, optional records and
     cases (a read through an optional step or a case is optional) and ends on a scalar, a list
     of scalars or a variant; a precomputed method of the parameter's record is read like a
     field; a record of another package is read through its public getters. Reads are not
     checked in Go or C++ (the value was decoded and checked, 399); in TypeScript each integer
     or Float read is checked on entry (`E8303`, `E4104`). A record, variant or ref value is
     used only through its fields (`E9001` `record`). A `V?` parameter and a variant result are
     refused (`E9006`, `E9004`). DECISIONS 365 applies to the reads: an opened enum is judged
     on what the body reads of a structured parameter, not on the parameter's whole type.
     Reason: a conformance file never has to construct an input record (a hook needs every
     stored result, and data and types emits have no hook for records holding resolved refs); a
     Go record passed by value copies 1,024 bytes for Resource's widest record (14.6 ns against
     1.3 ns by pointer), and every Go accessor already hands out `*R`.

525. **Optional parameters and optional values in translated bodies; `E9003` is retired
     (CONFORMANCE.md §2.1-§2.3; CODEGEN.md §5.10; ERRORS.md).** A translated function takes
     `T?` for a scalar `T` (Go `x T, xOk bool`, C++ `std::optional<T>`, TypeScript `T | null`)
     and returns `T?` (Go `(T, bool)`). In its body an optional value comes from `none`, an
     implicit wrap, an optional parameter, read, `let` or call result; it is used left of `??`
     (whose right side is evaluated only when the left is none), compared with `none`, used
     narrowed (TYPES.md §6.6), or passed or returned as an optional. An optional parameter is
     checked on entry only when present. Its candidates are `none` and the candidates of `T`.
     `x!` stays `E9001`. `E9003` has no trigger left: it is retired and never reused. Reason:
     optionals were refused only as parameters, an asymmetry with the optional reads of `self`
     that already translate.

526. **Lists of scalars as parameters and reads; maps refused (CONFORMANCE.md §2.1-§2.3, §3,
     §6.2; CODEGEN.md §5.10, §6.3, §7.4, §8.2; STDLIB.md §4.1).** A translated function takes
     `[T]` for a scalar `T` (Go `rt.List[T]`, `rt.MakeList` becoming public API; C++ `const
     std::vector<T>&`; TypeScript `ReadonlyArray<T>`) and reads lists of scalars through `self`
     and through structured parameters with no optional step. A list is used through
     `xs.len()`, `xs[i]` (STDLIB.md §4.1: a negative index counts from the end; `E4002` unless
     `-len ≤ i < len`, in every target) and `for` (§4); any other list method is `E9001`
     `list`, whose way out is a `for` loop. On entry each element is checked (TypeScript
     `E8303`; a Float is finite, `E4104`; its sized type and range, `E3201`, `E3204`), then the
     element count's refinement (`E3204`). A list of records, variants, lists, optionals or
     refs, and `[T]?`, are `E9006` `list` (way out: one list per field the body reads); a map
     is `E9006` `map` (way out: pass the values it looks up as parameters, or the keys and the
     values as two lists). Its candidates are CONFORMANCE.md §6.2's list row (ADR-0027 §12.3).
     Reason: every other list method has a one-loop equivalent in the subset, which also
     states, for example, a sum's addition order; a map a run time builds has an arbitrary
     iteration order.

527. **A translated function returns records it builds (CONFORMANCE.md §2.1, new §2.6;
     CODEGEN.md §2.7, §5.10; ERRORS.md E9001, E9004, E9007).** A record type is buildable when
     every field is a scalar, an optional scalar, or a buildable record or an optional one; no
     field reaches the type again; every field refinement is a range or a sized type; no field
     is a runtime input; and the type has no stored export fn (its hook would need the results)
     and declares no `check`. A translated function returns a buildable record, or an optional
     one, written as a record literal or copied from a record path of `self` or of a structured
     parameter, as the returned value, a branch of a returned `if` or a field of such a
     literal; a literal that omits a field whose default is computed is `E9001` `default`. Each
     written field is computed in the order written and checked at once (`E3201`, `E3202`,
     `E3204`; an optional field only when present); then the record is built through its make
     hook: Go `*R`, C++ `R` (`std::optional<R>` for `R?`), TypeScript a frozen object. Instance
     checks never run on a function's result (EVALUATION.md §8.1). Refusals: `E9004` `field`,
     `stored`, `check`, `input`; `E9007` `field`; `E9001` `record` for a record bound by `let`,
     passed, compared, spread or selected from a literal. A record a hook builds keeps a zero
     id. Reason: a formula returning a record (a tooltip's numbers, a projection for one
     audience) is one function instead of one per field; CODEGEN.md §2.8 already builds records
     of another package through their hooks.

528. **Conformance for structured inputs and record results (CONFORMANCE.md §6.1-§6.4, §7.2,
     §8; ERRORS.md E9008).** Each test call of a translated method, or of a function with a
     structured parameter, gives one tuple: the receiver and each structured argument,
     projected on the paths the body reads, deduplicated in first-seen order; structured
     parameters have no generated candidates. A method, or a function with a structured
     parameter, that no test of its package calls is `E9008` (`receiver`, `param`). A record
     result is compared field by field, one column per scalar field (depth first, declaration
     order; an optional sub-record as its presence, then its fields), floats by their bits.
     Reason: a conformance file passes the projected leaves, as it already does for receivers,
     and never constructs a record.
     [amended by 571]

529. **One rule for lookup versus translation (SPEC §9.4; CODEGEN.md §5.10; CONFORMANCE.md
     §2.2, §8; WIRE.md §5.11; FINGERPRINT.md §4.5, §5; ERRORS.md E9002; amends 289; follows 36,
     296, 305, 319).** An export fn with parameters is a lookup when every parameter is finite
     and either one of them is a `ref` into a table or their combinations number at most 8 192
     (`types.MaxLookupCells`); otherwise it is translated. Finite: `Bool`, an enum (retired
     members included), a `ref` into a table, and in a package-level fn an integer bounded on
     both sides by its sized type and range refinements (`UInt8` and `Int(0..=255)` alike); a
     method's integer parameter is never finite (its table would be stored per receiver), nor a
     `where`-refined integer, `Duration`, `Float` or `String`. The class is read from the
     signature, never the body, so widening the portable subset or editing a body never moves a
     function, its `$` keys or its C++ `constexpr` form. `E9002` is a `ref`-taking lookup over
     8 192 cells, at any emit, and (`translated`) a finite function over 8 192 combinations
     whose translation is refused, beside the findings that refuse it, where a code emit
     translates it. Reason: the 14-`Bool` `verdictOf` wrote 292 KB of TypeScript and 781 KB of
     Go for a ten-line body; a body-dependent rule would move about thirty C++ `constexpr`
     lookups Source reads at compile time as v0.4 widens the subset.
     Note (log 2026-11-28): a `ref` into a table a `let` path reaches (`ref h.rows`) is not finite,
     as a keyed list's is not: its key is a string in every mode (CODEGEN.md §5.8), so a function
     taking one is translated and refused by `E9006`.
     Note (log 2026-11-28): "at any emit" means a code or `json` emit: a package whose every emit is a
     cpp `defines` emit (a `view` beside it included) translates nothing, so no signature rule
     (`E9002` `cells` included) runs for it (569; CODEGEN.md §2.2). [amended by 700]

530. **A package-level lookup over a bounded integer checks its argument and reads `x − lo`
     (SPEC §9.4; CODEGEN.md §5.10; CONFORMANCE.md §2.4, §4, §6; WIRE.md §5.11).** In a
     package-level export fn, an integer parameter bounded on both sides by its sized type and
     its range refinements counts its values (`Int(0..=20)`: 21; `UInt8`: 256), ascending from
     its lower bound, in 529's domain. Such a lookup takes `int64` / `int64_t` / `number`, as a
     translated function does, checks its argument on entry as CONFORMANCE.md §2.3 checks a
     declared parameter (in TypeScript `E8303`, then `E3201`, then `E3204`, in parameter
     order), and reads the cell at `x − lo`. In C++ it stays `constexpr`, its check written in
     the function: a constant evaluation outside the domain does not compile, and at run time a
     handler that returns reads the lower bound's cell. Its entry checks and index are
     generated code, so it gets conformance vectors (a lookup's in-domain expectation is its
     stage-E cell; an out-of-domain one is its entry check's code), and the evaluator's TS mode
     checks an integer argument a translated function passes to it (`E8303`). A method's
     integer parameter is never finite. Reason: a build-time-only computation over a small
     integer range (`floor(pow(Float(upgrade), 1.2))` over `Int(0..=20)`) ships as an exact
     21-cell table instead of being refused.

531. **A translated function reads a same-package table, keyed list or map by key, in a baked
     emit (CONFORMANCE.md §2.2, §2.4, §6.2; CODEGEN.md §2.2, §5.10; ERRORS.md E8013, E8014,
     E8019, E9001, E9006).** A public top-level `let` of the same package whose type is a
     `table`, a keyed list or a map with `String`, integer or enum keys may be read by key in a
     translated body: `c[k]` followed by `.f` steps through fields that are neither optional,
     refs nor collections (a missing key is `E4002`); `c.get(k)`, or `c.find(k)` on a table or
     keyed list, followed by `?.f` and `.f` steps and closed by `?? d`; `c.hasKey(k)`,
     `c.contains(k)` and `k in c`. Each distinct read is one private generated helper over the
     value's baked accessor; in C++ a handler that returns yields the type's zero. Only a
     `baked` emit (and TypeScript `embedded`) holds the value: a `data` emit is `E8013`
     `tableRead`, a `types` emit `E8014` (`TableRead`), a baked emit whose `values` leaves the
     value out `E8019` (`UnselectedTableRead`); another package's value or a `local` one is
     `E9001` `value`. Conformance candidates of `String` and integer parameters add the first
     and the last key of each value the body reads with keys of that type. A translated
     function takes no `ref` key or `ref` parameter (`E9006` `ref`): it takes the entry's
     record, or a key. Reason: L-0148's multiplier rows indexed by a run-time level, and about
     thirty of Sovereign's lookup bodies, are refused today only for such a read; a `ref`
     parameter would be a third form for reading an entry (DECISIONS 319).

532. **`sqrt`, and `pow` with an `Int` exponent, in translated functions, by steps STDLIB fixes
     (STDLIB.md §2.2; TYPES.md §12.2; CONFORMANCE.md §2.2, §3, §5; EVALUATION.md §6.2;
     ERRORS.md E9001).** `sqrt` is admitted in translated code: every target's square root is
     IEEE 754's correctly rounded one (`E4104` for a negative argument; `sqrt(-0.0)` is
     `-0.0`). `pow` gains the row `pow(x: Float, y: Int) -> Float`, chosen by the static type
     of `y` (an integer type or an integer literal; `pow(x, 2.0)` keeps the `Float` row). It is
     computed, in the evaluator and in every translation, by right-to-left binary powering: `m
     = |y|` as an unsigned 64-bit integer, `r = 1.0`, `b = x`; while `m > 0`, `r = r × b` when
     `m` is odd, then `m = ⌊m / 2⌋`, then `b = b × b` when `m > 0`; then `r = 1.0 / r` when `y
     < 0`; the result is `E4104` when infinite. `pow(x, 0)` is `1.0` for every `x`, and no NaN
     can arise. The `Float`-exponent row stays build-time only: in a translated function it is
     `E9001` `realExponent`, whose ways out are an `Int` exponent and a build-time lookup over
     finite parameters. There is no `pow` of two `Int`s. Reason: formulas such as `1.05^level`
     need an integer power at run time; `Math.pow` and libm's `pow` are not specified bit for
     bit, while a fixed sequence of multiplications is, and right-to-left equals Go's
     `math.Pow` except where a value on the way is subnormal or infinite, or `|y| > 2^53`.

533. **Build-time `pow` with a `Float` exponent gives the same bits on every host (STDLIB.md
     §2.2; DOCTRINE §5).** `pow(x: Float, y: Float)` computes an integral `y` by 532's steps
     (or by its limits past `2^63`), `y = ±0.5` through `sqrt`, the NaN and pole cases as
     `E4104`, and every other case as `exp(y × ln x)` in `math/big` arithmetic at 128 bits,
     rounded once to the nearest binary64. No floating-point operation precedes that rounding,
     so no architecture can fuse or reorder it. Reason: v0.3's `math.Pow` takes an FMA path on
     amd64 CPUs with FMA and FMADD assembly on arm64, so one source built lookup cells and
     stored values with different bits on two machines (15,568 of 200,000 random `pow(x, y)`
     differ between FMA and non-FMA runs of one amd64 binary).
     [amended by 580: the non-integral case is correctly rounded]

534. **`Float32` is binary32 in expressions** (TYPES.md §2, §5.1, §5.3, §6.2, §6.4, §7.1, §7.3,
     §7.5; STDLIB.md §1.1, §2.1, §2.2, §4.3; EVALUATION.md §4.3, §6.2; CONFORMANCE.md §2.2,
     §2.3, §3, §5; CODEGEN.md §5.10, §6.3, §7.4, §8.2; SPEC §5.1, §9.4; IMPLEMENTATION-PLAN
     §4.2, §4.5, §4.7 under §4's review rule; ADR-0025 item 5; amends TYP-11's "Float32 is
     Float in expressions").

     A float's width is part of its static type; static identity still ignores it, so
     assignability, equality, widgets and dependent branches are unchanged.

     An operation whose float operands are all `Float32` (`+ - * /`, unary `-`, `abs`, `min`,
     `max`, `clamp`, `sqrt`, `sum`) is one binary32 operation, rounded to nearest-even per
     operation; a `Float32` with a `Float` widens exactly and computes in `Float`; an `Int`
     variable with a float stays `E3007`.

     Every position that expects a float converts to its width (`check.ConvFloatRound`, `E3202`
     on overflow; `check.ConvFloatWiden`); operators never convert.

     A float or integer literal checked against `Float32` (its position's expected type, the
     other operand, the other branches of a join, a built-in's bound type parameter,
     `Float32(…)`, a `Float32` bound) is a `Float32` literal, its decimal value rounded once to
     binary32, a static `E3202` when that overflows.

     `Float32(x)` rounds (`E4104` when a `Float` rounds to an infinity); `Float(x)` widens.
     `Num`, `NumD` and `Flt` type parameters bind to the join of their non-literal arguments,
     or of the literals' types when every argument is a literal (`min(1, 2)` is an `Int`,
     `sqrt(2)` a `Float`). A binary32 NaN, overflow or zero divisor is `E4104`.

     Translations type `Float32` as `float32` / `float` / `number` everywhere, package-level
     translated fns included (Go and C++ signatures change from `float64` / `double`); each
     binary32 operation is computed in binary64 and narrowed once by an explicit conversion
     after its check; a `Float` argument of a `Float32` parameter is rounded before the call.

     Reason: legacy C++ formulas compute in `float` per operation. L-0148's `(int)(nMin *
     fAttackRate)` gives 21 for nMin = 20, rate 1.05f, where binary64 gives 20; 13,263 of
     1,100,000 inputs differ.
     [amended by 572: a numeric binding joins its arguments' own types; clarified by 587: a float
     argument converts at the argument]

535. **The bounds of a `Float32` refinement are `Float32` constants** (TYPES.md §5.1, §7.4;
     CODEGEN.md §5.15; amends 399, 400, 412).

     The evaluator, the static literal check, decoders, bound constants and translated range
     checks compare a stored binary32 value with a binary32 bound. Constants keep their types
     and hold the bound's binary32 value, written with exact binary64 digits; refinement texts
     use binary32 digits, so they do not change.

     Reason: `Float32(0.0..=0.05) = 0.05` was `E3204` "0.05 is outside 0.0..=0.05". Sovereign:
     15 of 196 bounds round; 6 constants and 4 decoder comparisons move in 3 C++ files; no
     data, no text.

536. **Three latent 0.3.0 `Float32` defects, fixed by 534** (EVALUATION.md §4.3; WIRE.md §7.2;
     CONFORMANCE.md §2.3).

     (1) A `Float32` stored or joined at a `Float` kept its binary32 tag. `copy: Float = r.a`
     emitted `0.1`, which a `double` reader reads as 0.1, not 0.10000000149011612.

     (2) A translated call passing a `Float` to a `Float32` parameter skipped the rounding, so
     the generated conformance test failed (`caller(y=1) = 0.16666666666666666, canon says
     0.1666666716337204`).

     (3) Float32 literals were rounded through binary64: `1.00000005960464477550` became `1`,
     and `3.4028235677973366e38` overflowed where Go reads FLT_MAX.

     Sovereign meets none of them (0 output bytes change).

537. **Bit-operation builtins on `Int` (STDLIB.md §2.5; TYPES.md §3.3, §7.1; EVALUATION.md
     §6.1; CONFORMANCE.md §2.2, §3, §6.2; ERRORS.md E4109).** `bitAnd`, `bitOr`, `bitXor` (two
     or more arguments), `bitNot`, `shiftLeft` and `shiftRight` act on the 64-bit
     two's-complement pattern of `Int` values, in the whole language and in translated
     functions. They never overflow: `shiftLeft` drops the bits moved past bit 63, and
     `shiftRight` is arithmetic (copies of bit 63 enter at the top); there is no logical right
     shift. A shift count outside 0..63 is `E4109`, statically when the count is an integer
     literal, negated or not (460). Canon has no bit operators: `&`, `^` and `~` are not tokens
     and `|` is union. C++ computes through unsigned 64-bit values (never shifting a negative
     signed value or by 64 or more); Go's shifts are defined on int64; TypeScript uses BigInt.
     Reason: flags and packing in any binary format; operator characters would bring C's
     `&`-below-`==` precedence trap into the language.

538. **TypeScript computes the bit builtins through `BigInt`, or through 32-bit operators where
     ranges prove the operands fit (CONFORMANCE.md §4).** A bit builtin in translated
     TypeScript goes through a `BigInt` helper (`BigInt.asIntN(64, …)`, then back to a number
     with the safe-integer check, `E8303`), except where the static bound rule of
     CONFORMANCE.md §4 proves that both operands, and a left shift's result, fit in int32;
     there JavaScript's own `&`, `|`, `^`, `~`, `<<` and `>>` give the same bits. Reason: a
     JavaScript bit operator truncates to 32 bits; a `BigInt` costs 60-86 ns per operation
     against 2-10 ns, and most flag fields are bounded.

539. **Floats, Float32 and Durations interpolate in translated templates, with every format
     spec on integers and floats (CONFORMANCE.md §2.2, §3; STDLIB.md §9.2, §9.5; SPEC §9.4;
     ERRORS.md E9005 retired; IR `TemplatePart.Spec`, §4 review rule).** Each target writes
     STDLIB §9's text exactly. The canonical Float is the shortest round-trip digits laid out
     as ECMAScript Number::toString: Go strconv, C++ `std::to_chars`, TS `String(x)`. A static
     `Float32` takes binary32 digits: Go bits 32, C++ `to_chars(float)`, TS an exact BigInt
     search. `.N` rounds the exact binary value, ties away from zero. In Go and C++ that is the
     correctly rounded fixed form, plus an exact tie test: an odd multiple of 2^-(N+1) rounds
     its magnitude up. In TS it is `toFixed` below 10^21 and `BigInt` above. `,`, `+`, width
     and `0` are text steps. A Duration is §9.3's literal. A result whose digits are all zero
     has no `-`. STDLIB §9.2 gains ECMAScript's even rule for two equally close shortest
     candidates, which Go and V8 already follow. A C++ Float template needs floating-point
     `std::to_chars`. Reason: ADR-0025 item 7. P6 matched the evaluator on 130,797 floats × 9
     decimals, 2.5 million float32 values and 1 million random specs in all three targets.

540. **`@ts(bigint)` on an export fn (GRAMMAR.md §8.3; CONFORMANCE.md §2.1, §4; CODEGEN.md
     §4.1, §5.10, §8.2; amends 279(d), 414).** `@ts(bigint)` may annotate an `export fn`
     (positions TL and MB): in TypeScript its integer and `Duration` parameters and result are
     `bigint`, and its translated body computes every integer and `Duration` as a `bigint` with
     `Int`'s semantics (`E4101` on overflow, never `E8303`). A value crossing to or from code
     that holds numbers is converted at the function's edges (`BigInt(x)` in; `canonNum`, with
     `E8303`, out). It applies whatever class 529 gives the function. A `self` read of a
     `@ts(bigint)` field is allowed in such a function and `E9006` `bigintRead` elsewhere.
     Conformance writes its TypeScript vectors with `n` literals. Reason: money, ids and
     timestamps past 2^53 need exact integers in TypeScript; fields have had `@ts(bigint)`
     since 278, and `E8101` `result` had no way out (305).
     [amended by 581: a position reached through a record parameter counts]

541. **An integer literal TypeScript cannot hold is refused in a translated body
     (CONFORMANCE.md §4; CODEGEN.md §4.1; ERRORS.md E8101).** In a package with a `ts` emit, an
     `Int` literal of a translated body outside ±(2^53−1) is `E8101` `literal`, unless its
     function has `@ts(bigint)` (whose literals are written `…n`) or the literal is an operand
     of `==`, `!=`, `<`, `<=`, `>` or `>=` whose other operand is not such a literal (a
     TypeScript value is always safe, so the rounded literal keeps the answer). Reason: v0.3
     wrote such a literal as its nearest double, so `return 9007199254740993` returned
     `9007199254740992` in TypeScript while Go and C++ returned the right value, and the
     generated test, whose expectation was written as the same double, could not tell.

542. **Conformance vectors are bounded (CONFORMANCE.md §6.2, §6.3).** A parameter takes at most
     16 of its distinct test arguments as candidates, chosen by rank (positions ⌊i·(d−1)/15⌋ of
     the sorted values), and a function at most 4,096 generated vectors, all tuples together;
     every test call still gives its own vector, and fusion vectors are always kept. Reason:
     5,000 captured legacy vectors gave 110,020 conformance vectors (4 MB per target; `canon
     check` 3.33 s), 5,756 with the caps (0.47 s).

543. **A C++ conformance table holds only members that are free constants (CONFORMANCE.md
     §7.2).** Its rows hold integers, `double`, `float`, `bool`, enum members, the expected
     code as a `const char*`, a `String` input or an expected `String` as a `const char*` and a
     byte length, an optional input as a presence `bool` and its value, and a list input as an
     offset and a length into a per-input `constexpr` pool; the loop builds each view and list
     before the call. Reason: v0.3's `std::string_view` members made clang's constant
     evaluation stop past about 56,600 rows (about 2,600 test calls with distinct arguments),
     so the generated test did not compile.

544. **Operation edges and fusion vectors (CONFORMANCE.md §5, §6.2.1, §6.3.1, §6.4).** A
     function's body adds candidates at the edges of the operations it holds (the 32- and
     64-bit edges and shift counts of the bit builtins, the integers a `Float32` or `Float`
     conversion rounds, `Float32`'s subnormal and integer edges, small `pow` exponents, the tie
     and boundary values of a `Float` template), and, for each product feeding a sum over
     declared parameters, a fusion vector whose result is `0` when the product is rounded and
     not `0` when it is fused. Reason: the existing candidates are dyadic and expose neither a
     missing rounding nor a fused product; the defence against fusion is §3's construction,
     these vectors a detector of last resort.

545. **Canon's tests run every example's conformance in all three targets (CONFORMANCE.md §7.1;
     IMPLEMENTATION-PLAN §7.8).** `make check` runs every example's generated conformance
     tests: Go (also at `GOAMD64=v3`), C++ through a generic runner with g++ and clang++ at
     `-O2 -march=x86-64-v3` and their default contraction (run only where the CPU has AVX2 and
     FMA; elsewhere at `-O2` with host defaults), and TypeScript through tsc and node. Reason:
     v0.3 compiled only one example's C++ conformance, at `-O1 -ffp-contract=off`, and no Go at
     v3, so the fused products of §3 went unseen.

546. **A fifth generated-program suite compares every target with the evaluator, and gates each
     release (IMPLEMENTATION-PLAN §7.7; amends 200, 206).** `TestFormulas` generates well-typed
     packages of translated functions in the portable subset (control flow, `Float32`, bits,
     templates, records, lookups, tables by key), adds random test calls, builds them for Go,
     C++ and TypeScript, and runs every target's conformance file (Go at `GOAMD64` v1 and v3;
     g++ and clang++ at `-O2`; node); a difference is shrunk and kept as a counterexample.
     `make fuzz-formulas` must be clean on three seeds before a tag; a short mode runs in `make
     check`. Reason: v0.4 widens translated semantics, and C++ and TypeScript had no
     differential coverage (progen's `TestTyped` built Go only, over `Int`).

547. **A TypeScript `CanonEvalError` recognises one any generated file throws (CODEGEN.md §8.2;
     SPEC §15.4; follows 434).** Each generated file keeps its own class; its constructor sets
     `Symbol.for("canon.evalError")` on the error and its `static [Symbol.hasInstance]` tests
     that key, so `CanonEvalError` may be imported from any generated module, in any output
     directory. `export *` over two generated modules stays `TS2308`; a barrel names the shared
     names from one module. A runtime module per directory stays declined (434): two
     directories would still hold two classes, and the repeated helper bytes are at most 7.8%
     of a directory and 6.8% of its gzip with the brand, on the real project at 0.3.0. Reason:
     an error thrown by one file's translated fn was not `instanceof` another file's class, so
     a consumer's `catch` treated it as foreign, silently; v0.4 multiplies translated fns.

548. **The C++ reader records key orders by node (CODEGEN.md §7.5; extends 431).** The one-pass
     reader records the key order of an object out of byte order by the node the object
     becomes: a member's at once, an array element's when its array ends, the document's after
     `ParseTextFile` or `ParseDataFile` moves it into the caller's document. `StrictCheck`
     gains an additive constructor `StrictCheck(Json& doc, KeyOrders& orders, bool anyRoot,
     std::string root)`; its other constructors, `TakeOrders` included, are unchanged. The
     differential fuzz holds the reader to v0.2.0's, orders by path included, with no new
     listed difference. Reason: resolving each order's RFC 6901 pointer after the pass cost 26
     to 52 ms of CPU on Resource's `mdlDyna.json` (34,932 orders); by node it costs 7 to 8.

549. **A rename keeps the keys a `@text` result writes (API.md E34, L10; CODEGEN.md §2.9;
     amends 275, 440).** A record or case reachable from the result type of a `@text` fn is on
     the wire for E34, as one a load or a data emit reaches, so a renamed field of it gets its
     old wire name as `@json`'s argument; `canon lint --fix` then offers a `W0001` fix whatever
     `@text` result reaches the field. Reason: a typed `@text` result is JSON whose keys are
     wire names (308), and E34 predates it: a rename changed the text file's key silently, and
     lint had to withhold the fix.

550. **A target annotation on a declaration no generator writes is `E1118` (GRAMMAR.md §8.3;
     TYPES.md §3.7; CODEGEN.md §3.5; ERRORS.md §1.4; amends 443).** Besides a `local`
     declaration (443), a `@go`, `@ts` or `@cpp` annotation on a `fn` or a method without
     `export`, a `@text` fn, a `check` or `warn`, or a plain alias or a type function whose
     body is no `match` is refused at the annotation, with the positions `function without
     export`, `method without export`, `@text function`, `check` and `type alias`. Reason: none
     of these is ever generated, whatever the emits (CODEGEN.md §2.9, §4.4, §5.10), so the
     annotation, even an invalid override name, was accepted and ignored; Resource and the
     examples have none.
     (Amended 2026-11-16: the rule, 443's `local` row included, is judged with the emit rules
     for the selected packages (CLI.md §3.2), and holds in a package with no emit; a declaration
     a syntax error broke (214) is not judged again, so a misplaced `@cpp(struct:)` gives one
     `E1118`, the parser's.)

551. **An E8005 foreign-define finding names `@cpp(name:)` only where it renames the name
     (CODEGEN.md §7.9; amends 442).** A C++ plan name is `foreignFixed` unless the plan marks
     it `foreignDefine` (an override on its declaration renames it, proved by a rename that
     clears the finding), `foreignDerived` or `foreignId`. A name a later change adds unmarked
     so gets the one way out that always works, a use of a type of the defining package. Every
     family a test pins keeps its variant (the 15 `defineRow`s stay `foreignDefine`); a family
     whose rename does not clear becomes `foreignFixed`, logged. Reason: 442 left
     `foreignDefine` the default, so a new plan name that forgot its mark advised a rename that
     left the finding in place, the dead end 442 fixed; 49,530 of the 57,048 names Resource's
     120 C++ plans declare were unmarked.

552. **A copy of a map made by an assignment keeps its source's key index (DECISIONS 199;
     EVALUATION.md §4.1, §12.1).** When an element assignment copies a map (EVALUATION §4.1),
     the copy shares its source's key index below the source's length, frozen, and indexes only
     the keys after it; past 64 own hashes the two merge into a new frozen index. A lookup
     finds exactly the positions a fresh index would, in the same order, so it makes the same
     equality calls, charges the same steps and meets `E4401` at the same place. Reason: 199
     promises `m[k]` in O(1); a map passed to a function and then grown (Resource's
     `known[d.name] = defineNumber(d.value, known)`) rebuilt its whole index at every `in`:
     33,806 rebuilds and 123 million keys hashed, about 72% of `canon check`'s CPU on Resource.

553. **`canon test` keeps its warning pass a run of its own and releases the test run before it
     (DECISIONS 449; amends 515's "Known cost").** The warnings `canon test` reports (449)
     still come from a separate check run over the same snapshot, whose phase 2 the cache
     shares: reusing the test run's evaluation would move budget charges (EVALUATION.md §10.1,
     §12.2) or bring the incremental memo into the test path. The test run's state is released
     once its results, its error parts, its header skips and its read set are taken, so the two
     never hold memory together. Kept-literal bookkeeping (3.6 MB on Resource) needs no release
     of its own. Reason: `canon test` on Resource peaked at 3.4 GB in 0.3.0 (1.5 GB in 0.2.0),
     because the test run's 1.0 GB stayed live while the check run built its own; with 552 it
     takes about 2.3 GB and half the CPU.

554. **An entry's provenance starts at its key token (EVALUATION.md §8.3, §13; API.md R11).**
     An entry written in a table literal or declared with `entry t.k { … }` is located from its
     key token to the end of its body; `retired`, the annotations before the key and the `entry t.` head lie
     outside, where the checker's entry findings already were (a table literal's annotations,
     written after the key, lie inside). `Origin`, `canon explain`, a
     Graph node's span and the findings located at the instance (`E5001`, `W5001`) move to the
     key token; nothing else changes. Reason: v0.3 run (EVAL-ENTRYSPAN): `entry cs.one {}` and
     `retired three {}` were located at column 1 and at `retired`.

555. **A path whose `is` names no case is of some case of its variant (TYPES.md §1, §6.6, §8.3;
     ERRORS.md E3003, E3002, E3605; amends 516).** When the case of `p is c` names no case of
     `p`'s variant `V`, the true side holds an unsure fact that `p` is of some case of `V`. A
     field or method of `p` that a case of `V` declares is then no `E3003`: a field has its
     type when every case declaring it agrees, else the error type; a method one case declares
     is checked as that case's, one several declare has the error type with its arguments
     checked alone. `p` where a case type of `V` is expected is no `E3002`. A member no case
     declares stays `E3003`, `is` on a non-variant gives no such fact, and everything else is
     judged at `V` (364). An unannotated local an unsure read initialises keeps the fact until
     killed. The fact holds the set of cases a reading may prove: ∪ joins the sets, a case fact
     winning; ∩ intersects them, a case counting as itself; only members a case in the set
     declares are silenced, and a field read so is a stable path; `E3313` and `W3301` stay when
     every declaring case in the set gives them (CHECK-SOMECASE reviews: a typo case met with
     another case hid an `E3003` every reading reports). The facts of one path join under ∪
     keeping a case either side proves: `if v is a { if v is a or v is b { v.x } }` gave a
     false `E3003` before v0.4. This replaces 516's known limit. Reason: v0.3 run (CHECK-E2102CASCADE review): `if
     reward is itme { total += reward.count }` reported `E3003 … has no field count`, with the
     hint to narrow, under a condition some reading narrows.
     (Extended by 603.)

556. **A broken layer's errors outside its amend blocks are its roots' cause (API.md R6; amends
     514).** R6 reads a broken active layer file whole: a root it amends takes as its cause
     every error located in that file, inside or outside its amend blocks, else the broken
     declarations its blocks name. Reason: 514's known limit: a syntax error after the blocks
     (`E1127`, `E1116`) poisoned the roots with an empty cause, so `Value`, `Refs` and `Graph`
     failed `ErrNoValue` explaining nothing.

557. **An entry keeps its identity in a keyed list built by a literal or a conversion, or is
     refused (EVALUATION.md §4.2; TYPES.md §6.3, §9.1; ERRORS.md E4004; follows 315, 510,
     512).** A record that becomes an element of a keyed list through a list literal or a
     conversion (a comprehension, a function result, a plain list stored as a keyed list) is
     keyed by its key field; storing a keyed list as a list keyed by another field, passing an
     argument to a keyed-list parameter and an amend line's literal are such conversions. An
     entry whose key is that key keeps its own identity, as an assigned entry does (510); an
     entry whose key is another is `E4004` (`literal`), hard at the element (the literal's
     item, the converted expression or the argument), the root aborting as for 512; any other
     record takes an identity by its key field, in the let's collection for a let's literal,
     else in one of the list's own. A top-level let or a record field holding the list
     re-adopts its entries as before (315); re-adopted into a keyed list, an entry is live
     there, since a keyed list has no retirement (TYPES.md §9.3, LOCK.md §1), so a `ref` to it
     is no `E3502`, 512's function result stored in a let included; a table adopting keeps
     `retired`. A list no let or field owns (a `var`, a function's result, a local let in a
     function or test, a map value, list element or case field, 558) keeps the entry as it
     is, retired included. The way out: a copy `{ ...e }`, or the key field written. This
     closes 512's known limit. Reason: v0.3 run
     (EVAL-KEYEDSLOTKEY): `var xs: [V] keyed by n = [tv.z]` re-keyed tv.z silently where an
     assignment refused it, and `[uu.x]` lost the identity an assignment keeps, so
     `xs.contains(uu.x)` was false by a literal and true by an assignment.

558. **A keyed list no let or record field owns stays without a `types.Collection`
     (IMPLEMENTATION-PLAN §4.7; amends 470).** 470's "v0.4 widens Collection" is decided out. A
     keyed list reached through a variant case's field, a map value or a list element has no
     identity of its own (TYPES.md §9.4; 411, 510), so its `.k`, in an amend path or as a
     value, is in none of Info's name maps, and §4.7 says so for both forms. The language
     server gives no definition for such a key; `Refs` lists its layer lines' key segments, not
     value reads through a map value or a list element (R7), and a `Rename` such a read would
     break is refused by the re-check. Reason: v0.4 planning (P9a): the value form was outside
     the invariant unlisted; a Collection there would name a type position, not a collection,
     change the frozen `types.Collection` and reach eval's identity interning, LSP and edit,
     for a shape Sovereign's Resource does not use (0 sites).

559. **A load.dir element whose decoding has side effects is decoded again, by design
     (IMPLEMENTATION-PLAN §7.6 NFR-02; amends 502).** 502's "known limit, v0.4" is decided out:
     an element whose decoding forces a constant, or whose defaults build or yield a record
     owning a collection, or whose type holds a dependent type, is decoded again whenever a
     file of its load changes, while every other element is served. Serving it would need the
     memo to replay the forcing order, the step charges and the identities its decoding gave,
     around NFR-02's only staleness guard. Reason: v0.4 planning (P9a): Sovereign's Resource
     has no load.dir (0 of 21 loads) and the benchmark's twin keeps every element; correct
     either way.

560. **An open range stops with `E4101` before it passes the largest `Int` (EVALUATION.md §6.1;
     TYPES.md §13.3).** Iterating `a..` signals `E4101` when the next value would exceed the
     largest `Int`, instead of wrapping to the smallest, located at the loop's iterable
     expression (its parentheses stripped) in the iterating frame, not where the range was
     built: a range held in a let, returned by a function or from another package is reported
     where it is iterated, and two loops over one range are two findings (EVAL-OPENRANGE
     review). Reason: v0.4 planning (P1): the
     iterator's unchecked increment wrapped, giving wrong values until the step budget stopped
     the loop.

561. **An edit made while layers are active is also re-checked in the worlds `canon check`
     judges without layers (API.md E17a, E18, E19, S5; extends 463; closes 506's first known
     limit).** While `Options.Layers` is not empty, the re-check analyses the affected packages
     once with no layer and once per declared layer alone (in name order; the stack the session
     already analyses is not repeated). A finding these analyses add refuses the edit as the
     re-check's own (E19), named by no layer or by that layer (F11); a base finding is not
     repeated under a layer that did not produce it. `canon check --layer`, build, test and
     watch keep 469's worlds; 474's Undo check still adds no analysis. Cost: one analysis plus
     one per declared layer, only in a layered session. Reason: v0.3 run (EDIT-REFS4 review)
     and the v0.4 planning probes: under an active layer, a rename whose base read the layer
     masked (`bb.oo[KX]`) was written and left `canon check` failing with `E4002` in the base;
     one whose break only a layer alone shows (`qa`'s `bb.oo[KX]` with `dev` active) left it
     failing with `E4002` named `qa`.

562. **A single-file JSON table, a `load.dir` with `at:` and a JSON-loaded root are repaired
     from their files; `"$retired": false` takes a `Retire` (API.md E10, E19, N4, N5, W5;
     amends 508; applies 466).** A root table with no value that a single-file `load` reads is
     planned from its file's object at its `at:` path, as 508 plans a `load.dir` from its
     files, and a `load.dir` with `at:` reads each file at that path. A new `load.dir` element
     under `at:` is written nested so the load reads it back. Any other JSON-loaded root with
     no value takes a `Set` of the whole root, written into its file. `Retire` of an object
     holding `"$retired": false` writes `true` first; a whole-entry `Set` drops it. A field
     whose wire form is no single member of its object takes only a whole-entry `Set` there,
     and a `partial` load's entry holding keys no field claims not even that (471); a stem two
     files share keeps the root's error, its way out the file system. A `Remove` whose
     re-adding N4 cannot place is refused up front (466). Reason: v0.3 known limits (508) and
     the v0.4 planning probes: every op on such roots was `ErrNoValue`; an `AddEntry` under
     `at:` wrote a file its own load could not read (`E7106`), and a `Remove` under `at:` or a
     `**` glob was written with an Undo that could not apply.

563. **An amend path may start with a key or a position (GRAMMAR.md §5.7; EVALUATION.md §9.2;
     API.md §6.4, §7.2, W5; amends 450, 462, 484; follows 305, 422).** `amendPath` starts with a word,
     `[k]` or `[#n]`, so every entry of a top-level keyed list, list, table or map can be
     amended, and an edit writes a first key that cannot start a line bare as a key segment
     instead of refusing `layer`. Added syntax needs no language version of its own (422); it
     ships in language 0.2 (568). Reason: v0.3 run (EDIT-REFKEY): an entry of an enum- or
     Int-keyed top-level list could not be amended at all (`E1116`), a ban with no way out.

564. **A table key an amend line names is a Canon word (EVALUATION.md §9.2; ERRORS.md E1905).**
     Reason: `amend h { inner["a b"]: … }` added a table entry no table literal or JSON file
     may hold, with no finding.

565. **An emit option is given once (CODEGEN.md §2.1; ERRORS.md E8009).** Reason: v0.3 run
     (TPL-CHECK): `out` twice was accepted; ir kept the last and the stray reader the first.

566. **A foreign `#define` named like a numbered generated family is `E8005` `foreignFixed`,
     whatever the data's size (CODEGEN.md §7.9).** Reason: v0.3 run (IR-PARTS): `Build<N>`,
     `Decode<N>` and `kBulk<N>` were not judged.
     [amended in the v0.4 run, IR-DEFINEFAMILIES: the generator writes a fourth numbered
     family, `k<NAME>Elems<N>` (N from 1), for a constant whose type nests two container levels
     (each an unkeyed list or a map) over map keys and leaves a constexpr array holds in that
     emit (a scalar, a closed enum, a ref or an optional of these; never a record, a variant,
     a list, a map or an opened enum). It is judged by its pattern whatever the constant's size, as `foreignDefine` on the constant,
     since `@cpp(name:)` on the constant renames it; the three families above stay
     `foreignFixed`. Any other constant has no numbered array and is not judged for one; one predicate of the
     name plan answers for the rule and for the generator.]

567. **A `ref` reads a let path through applied record fields (TYPES.md §10.2; amends 481).**
     Reason: v0.3 run (CHECK-PARENKEYS): `h.sub.subs.keys()` inferred a type no public `let`
     could write (`E3504`).
     [amended by 661]

568. **Compiler 0.4 reads language 0.2, and only it** (SPEC §3.1; GRAMMAR.md §7.1; CLI.md
     §3.14; VIEWMODEL.md; ERRORS.md E1001; amends 422, 452).

     v0.4 changes the meaning of existing source (534, 535, 536, 557, 572, 573, 589; and the values of `pow`: an
     integer-literal exponent takes 532's `Int` row, and a build-time `Float` exponent is correctly
     rounded, 533, 580, so a value can move by one ulp; amended 2026-11-28, GUIDE). `canon: "0.1"` is
     `E1001` `retired`, naming `canon guide changes` and the edit; any other version is `E1001`
     `newer`. One semantics, no 0.1 mode: every rule a version changes would exist twice in the
     checker, the evaluator and three generators; an alias without a mode would reinterpret
     older code (SPEC §3.1) and spell one meaning twice (319). `api.Version().Languages`, the
     view model's `language`, the manifest and `canon version` say `0.2`.

     Reason: SPEC §3.1 forbids reinterpreting older code. Sovereign edits one line.
     [amended by 617]

569. **`emit cpp { mode: defines }` writes only the package's defines header (CODEGEN.md
     §2.1-§2.4, §2.8, §3.5, §5.14, §7.9; CONFORMANCE.md §2.1; ERRORS.md E8004, E8005, E8009;
     follows 403; amends 323, 356, 413, 429, 442).** `defines` is a mode of the cpp target only
     (`emit go` and `emit ts` keep `E8009` `mode`, read as a refused mode). Each copy writes
     `<last>.defines.gen.h`, the bytes every other mode writes, and nothing else: no type,
     table id, make hook, runtime header or conformance file. Only `out` and `mode` apply:
     `namespace` and `values` are `E8009` `definesOption`, whose value is not judged; `open`
     keeps `openMode`; the default namespace is not judged; a package where no public enum or
     constant has `@cpp(defines:)` is `E8009` `definesEmpty`. The package may hold anything:
     the emit is judged by §7.9's define rules, the `out` rules and `@cpp(name:)`'s validity
     (`E8011` `override`), and every other rule about generated C++ reads the package as having
     no cpp emit. It writes defines; as no package can read it, a cpp emit using one of its
     types is `E8004` `definesOnly`, alone for that import, and a name another package declares
     that it defines is `E8005` `foreignDefinesOnly`, once per name and declaration (another
     prefix, or a code-writing cpp emit and a use of its type). A refused cpp mode is still
     judged over the `baked`, `data` and `types` plans (429). A runtime file is stray when no
     emit of the build writes it, in any directory the scan examines, whether or not the build
     writes into that directory (356's directory clause dropped). Reason: Sovereign wrote a
     4,265-line baked module only for two defines headers; a `@text` fn printing them would
     hand-roll a generator outside the guard; an importer would include a header nobody writes;
     and a defines emit alone in its directory left its old runtime headers unflagged.
     [amended by 612, 619, 672]

570. **A `@files` segment may name a method of the entry, which reads only the entry; every
     segment's type is one a path holds; a `Remove` whose Undo its template could not place is
     refused (GRAMMAR.md §8.2, §8.3, §8.4, §12; API.md N2, W5, §7.2, E22, E33, L7;
     EVALUATION.md §12.2; SPEC §4.3; IMPLEMENTATION-PLAN §4.7; ERRORS.md E1119; follows 256,
     275, 277, 280, 305; amends 273, 466, 474).** In a `@files` template, a name that is not
     `id` and names no field of the element may name a method of the element's record (a
     variant's own method for a variant element): `{m}` is `self.m()`, one segment, recorded as
     a field's name is, so `canon rename` rewrites it. A template's path must be a function of
     the entry alone so that an edit, a rename and its Undo compute the same path; a value from
     elsewhere goes into a field of the entry, a ref's key is written `{r}`, and the key itself
     is `{id}`. Every segment's type is one N2 writes (an enum, a `ref`, a variant, an integer,
     `Bool` or `String`): a field segment's, any branch of a dependent field counting, optional
     allowed, else `E1119` `filesField`; a method's result, never optional, else `filesResult`.
     The method takes no parameter besides `self` (`filesParams`) and reads only its entry
     (`filesRead`): its body and the bodies of the user methods it calls on values not reached
     through a ref read `self` and the values built from it, their own parameters and locals,
     constants, members, cases, types, built-ins, and entries named (an identifier or a name
     path) where a ref is expected (their key, not their value); never a `let`, an entry's
     value, a function, `load`, the built-in `id` or `retired` of any value, a field or method
     reached through a `ref`, or a `ref` used where its record is expected; any other
     expression converted to a ref is read as written. An edit runs it where N2 places a file,
     where E11 renames one, and where a `Remove` checks its Undo, on the entry with its
     defaults, as a run that spends no budget and stops alone at the budget's size; a failed
     run is `ErrBadValue` (a broken method's `Detail` is `broken`), a cancelled one the
     context's error. For E11, a run that fails on the old entry means the file is not at its
     template path and keeps its name (256); a run that fails on the renamed entry refuses the
     `Rename` with `ErrBadValue`. No `Set` moves a file, whatever the template reads; `canon
     lint` reports the entry off its path (W0006). A `Remove` made without an edit layer of an
     entry whose old value its `@files` template cannot place, a field template's `none`
     included, is refused before anything is written with `ErrNotEditable` `order` and the way
     out "fix the fields its @files template reads, its methods or the template, so a re-added
     entry has a path", unless the old value is held in error, as 562's `load.dir` Remove; a
     `Remove` whose inverse N2 refuses is refused `order` with a way out, not with the
     inverse's `ErrBadValue` (amends 466, 474). The refusal is `Apply`'s alone (it depends on
     the value; `Editable` judges a path). A Draft builds no Undo, so neither this check nor
     any other Undo refusal made while the edit is applied (480's, 562's, 466's replay) refuses
     it, as V13 and 474 promised and the Apply-time refusals did not honour (466, 474, 480).
     Decided out: `{fn(it)}` (a second expression language in a string; `it` means a
     predicate's value), `{job?Common}` (covers `none`, not a legacy name), a stored field (it
     reaches the wire), a field's or a case's method as a segment, a result of several segments
     or a `String` with `/` (Sovereign's 710 job weapons one level shallower are a legacy quirk
     a one-time move removes; a variable depth would add a second segment shape to N2, E11, E22
     and L7, and loosen N2's `/` refusal), re-placing a file on `Set`, a `W0006` fix (no edit
     op moves a file), refusing the `Remove` with the inverse's `ErrBadValue` (a value error
     about a value the agent did not write, with no way out), and accepting a field segment N2
     never writes (every edit of that table would fail at the edit). Reason: Sovereign's
     handoff of 2026-11-13 §4: `canon edit` added items flat beside 7,277 nested files, and
     N2's `none` refusal left no field template that places an item without a job; three
     methods (`jobFolder`, `kindFolder`, `subFolder`) place 6,560 of the 7,277 files where they
     are, and new items with or without a job beside them; and the planning probes found that a
     `Remove` of an entry whose template field is `none` applied and returned an Undo its own
     `AddEntry` refused, that a `Float` field template passed `canon check`, and that a Draft
     `Remove` was refused for its Undo (ADR-0027 §26.2).
     [amended by 673]

571. **A refused function gets no `E9008` (CONFORMANCE.md §6.1, §6.5; ERRORS.md E9008; amends
     528; follows 523).** A translated method, or a function with a structured parameter, that
     the translator refuses has no body and no conformance vectors (523), so it is not asked
     for a test call: `E9008` is reported only for a function that would get vectors. Reason
     (v0.4 run, CONFORM-REFUSED): once `conform` skipped refused functions, a refused method no
     test calls lost the `E9008` it used to report beside its `E9001`; the finding was a
     cascade, with no conformance test to feed, as `E9006`'s early return already was.
     (Extended by 579.)

572. **A numeric type parameter binds to the join of its arguments' own types, and an operand's
     floats keep their own width (STDLIB.md §1.1; TYPES.md §5.1, §12.2; amends 534's binding
     sentence).**

     A `Num`, `NumD` or `Flt` type parameter is bound to the join of its arguments, typed as
     follows. Literals, and `if`, `match` or `??` arguments whose every result is a literal,
     are left out of the join. Every other argument that is not an `if`, `match` or `??` is
     synthesized first. Then each `if`, `match` or `??` argument is checked, left to right,
     against the join so far, so its context-typed results (`none`, `[]`, enum members,
     ref-key strings, record literals) take that join; in it, each non-literal float result
     keeps its own width, and each numeric-literal result (a literal, negated or
     parenthesised, or arithmetic of literals only) takes the join of its non-literal float
     sibling results (TYPES.md §6.4). Its type, the join of its results, joins the binding;
     with no join so far it is synthesized. Every argument is then checked against the
     binding. When an argument's type fails the parameter's constraint, the binding is the
     first argument's as before v0.4, so the finding lands on the argument at fault.
     Consequence accepted: `min(1.0 / 3.0, 2.0)` binds `Float` (0.3 gave `E3008`).

     The operand rule. An operand that is a list literal, or a brace literal beside a map, is
     checked against the other operand's type, so its keys and its context-typed parts
     (`none`, `[]`, enum members, ref-key strings, record literals) take it. A float position
     is the path of list-element and map-value steps from the operand, through `if`, `match`
     and `??` results at any depth; all values at one path share it. At each float position a
     non-literal keeps its own width, and a numeric literal (negated, parenthesised, or
     arithmetic of literals only) takes the join of the non-literal floats at that position,
     or the other operand's width when there is none. Its static checks (`E3202`,
     refinements) apply at that width. The operand's type is built from those widths
     (TYPES.md §6.4), so an operator never rounds an operand's own value. A brace literal
     beside a map means one checked against a map type; record literals stay outside this
     rule; a map key's checks run at the type it was checked against.

     Reason for both (v0.4 run, F32-CHECK, the run's ruling of 2026-11-16): an operand's own
     value must not depend on the other side unless the operand gives no width of its own
     (compositionality; what synthesizing the operand alone gives, TYPES.md §6.4, R3(c)). [amended by 704]

573. **A function type's float widths are compared (TYPES.md §6.2, the `Func` row; ERRORS.md
     E3002; follows 534).** `fn(Float) -> Float32` is not `fn(Float) -> Float`, through one
     `?` on either side: such a function value where the other is expected is `E3002`. Way
     out: a lambda. It refuses programs 0.3 accepted. Reason (v0.4 run, F32-CHECK): a
     `fn(Float) -> Float32` passed as `fn(Float) -> Float` got no conversion and stored a
     wrongly tagged value.

574. **An entry a layer line replaced in place also stands for the entry it replaced (API.md R7,
     R11, E11; closes 506's second known limit; follows 489, 491, 494, 500).** Under an active
     layer, an entry at a let path counts also as the values amendments replaced in its own
     place, never as an ancestor or a collection a line replaced whole. So every read of the
     target's key through that collection (`.k`, `["k"]`, `[n]`, `hasKey`, `get`, `find`, a map
     key or a value typed `ref` of it) is listed by `Refs` under the replaced entry, a `value`
     or `key` ref of it is also its `Graph` edge (R11: both refs, both edges, as 489 says), and
     the rename rewrites the read with the line's key. A read through a collection a line
     replaced whole stays stuck and refused (506). Reason (v0.4 run, EDIT-REFSBASE): ADR-0027
     §19.2 read an entry's whole history, ancestors included, which made a collection replaced
     whole name its base entries: the rename then rewrote a base key that, under the layer,
     named the layer's own entry, the silent retarget 506 forbids; two of its six read forms
     never reached the function it named, and its `Graph` pin contradicted R11.

575. **A `let` without a written type is not a storage point in a translated function
     (CONFORMANCE.md §2.2; amends 521).** 521's refusal of "a local whose type carries a
     refinement no translation checks" covers a `var` (every assignment is a checked store)
     and a `let` with a written type (its type converts the value); a `let` without a written
     type binds a value that already has its type and checks nothing, so it is never `E9001`
     for that type: `let s = self.name` with `name: String(1..)` stays translated, as in 0.3.
     Reason (v0.4 run, IR-CONTROL): read word for word, 521 refused such a `let`, which loses
     no check, names no way out (305) and refuses programs 0.3 accepted, while ADR-0027 §4
     lists recursion and `E9010` as v0.4's only new refusals for existing programs.

576. **The C library names a C++ namespace may not start with are those of every C library
     header, macros included (CODEGEN.md §2.1; ERRORS.md E8009; amends 519).** 519's list is
     the names that the C++17 headers for C library facilities (`<cassert>` to `<cwctype>`,
     the standard's table of them) put in the global namespace through their `.h` forms, and
     their macros, whether or not generated code names that header: a C++ library header may
     include any other, so which of them a build sees is not Canon's to know. `nullptr_t` is
     among them; `byte`, declared in `std` only, is not. Names a platform adds beyond ISO C
     (POSIX and glibc names such as `random`, `index` or `select`; a compiler's predefined
     `linux` or `unix`) are outside the list: no finite list holds them, and the emit's
     `namespace` is the way out when one clashes. Reason (v0.4 run, CPP-CNAMES): 519 named
     seven headers, but generated code includes `<cctype>` directly and `<chrono>` and
     `<string>` bring `<ctime>`, `<cwchar>` and `<cerrno>` on every library, so `package time`
     with a cpp emit gave C++ that compiles nowhere and canon accepted it; and three names of
     the seven headers themselves (`FP_FAST_FMAF`, `FP_FAST_FMAL`, `nullptr_t`) were missing
     from a list written by hand.

577. **Stage B converts a shared list, map or pair once where its place changes nothing
     (EVALUATION.md §5, §12.1; amends 509).** A list, map or pair whose visit converted it or
     spent (509's list), without the evaluator's step counter moving, stands for a later visit
     of the same value at the same declared type and in its whole scope (table entry, retired
     entry, `past` slot, field, holder, env, dependent site and whether the value is that
     site's own), when that visit found nothing, the walk was not stopped, it was no
     precomputed result's or kept literal's walk, and no value has been marked invalid since
     it ended. The later place receives the first visit's result, the same converted value, at
     no step; it counts as having read the env, so a visit around it is never one that spent
     nothing (509). Finding nothing is 509's list, except that reading a key's invalid mark
     for `E3317` does not count: marks are only added, and none was added since. A kept visit
     moved no step counter, so it met only type-function cache hits, and the same visit at the
     same env meets the same ones: step counts and where `E4401` lands do not change, and
     §12.1's "a visit that spends a step is never skipped" holds. Records are left to the
     instance memo (EVALUATION.md §4.2). The memo does not watch written flags (TYPES.md
     §11.4): a written value moves only into slots of its own application, which one scope
     computes alike, and its flag is cleared only where it fits unconverted. The memo lives as
     509's. Known limits: the first path down, which charges, keeps its own copies, so a
     shared chain holds two values per level; a chain of dependent maps (`{k in c: T(k)}`)
     binds a fresh env per visit, so it stays exponential and charges per place [amended by 654:
     reused by charging, at a closed type]. Reason (v0.4 run, VERIFY-SHAREDCONV): verification retyped every list or map
     whose declared type holds a type application at every place it met it, and 509 never
     reused a visit that converted or spent, a cache hit included, so
     `w_i = [w_{i-1}, w_{i-1}]` in a field typed `[..[P(k)]]` cost 2^depth in `canon check`
     with no finding (depth 20: 9.7 s and 1 GB; depth 26 was killed at 3 GB; now 60 ms), and
     the copy made every later walk exponential too.

578. **The work limit and the recursion check judge the code a translated function runs
     (CONFORMANCE.md §2.5; clarifies 522 and 523).** Statements dropped after a `return`,
     `break` or `continue`, a `match` arm no value reaches (W3601), and the inside of a
     construct `E9001` refused (a `while` body; a `for` whose header, bound or iterable is
     refused, with its body; an arm whose pattern binds a name; a declaration of an uncheckable
     type) count neither for `E9010` nor as calls that lead back to their caller; a refused arm
     that never completes still ends its block; `E9001` itself stays syntactic and is reported
     there. A `var` without a written type its values are checked against spans its
     type joined with its initializer's span; the work of a `for`'s own bounds counts with the
     `for`; a `for` over a list takes a list parameter or a read of `self` only. Work outside
     any `for` has no static limit (the sum of its calls' work, each loop of which is limited)
     and is left to `E9009`, which meets it when a vector reaches it; the limit holds for
     inputs the entry checks admit and values Canon validated. Reason (v0.4 run, IR-LOOPS): both
     rules exist because generated code has no step budget and no frame limit, and none of
     that code is generated or evaluated, while a refused construct's inside is judged once it
     is rewritten, so no `E9010` piles up behind its `E9001`; and "a `var` spans its type" was
     unsound: `var x = o ?? d` takes the refined type of `o` (TYPES.md §6.2, a deferred check)
     with nothing checking `d`, so a function with a static work of 10,010 ran 2,000,000
     iterations.

579. **A function that reaches a refused translated function gets no conformance vectors
     (CONFORMANCE.md §6.5; extends 523 and 571).** A translated function that calls, directly
     or through translated functions, a function another code left without a body has no
     vectors and no `E9008`; a lookup is data and does not count. Reason (v0.4 run, IR-LOOPS):
     523 removed the vectors of a cycle's own functions to stop cascades, but a caller of the
     cycle, or of an `E9010`-refused function, kept its own and reported `E9009` (call depth,
     or 1,000,000 steps) beside the real finding; the build stops on that finding anyway, and
     the caller is judged once its callee is fixed.

580. **Build-time `pow` with a non-integral `Float` exponent is correctly rounded (STDLIB.md
     §2.2; amends 533).** For `x > 0` and a non-integral `y`, `pow(x, y)` is the binary64 value
     nearest the exact real number `x^y` by IEEE 754 roundTiesToEven, subnormal results
     included; an exact value of `2^1024 − 2^970` or more rounds to an infinity, so `E4104`. `y = 0.5` is therefore `sqrt(x)`; `y = -0.5` is rounded once from
     the exact value, not `1.0 / sqrt(x)`. An integral `y` keeps 532's steps. The rule names
     the value, not a method. Reason (v0.4 run, EVAL-POW): 533's "`exp(y × ln x)` at 128 bits,
     rounded once" does not fix the bits: it leaves the choice of the reduction, the recurrence
     and the cut-off open, and its approximation error decides exact ties, so a reviewer's
     oracle found 45 of 108 exact binary64 midpoints rounded the wrong way (one ulp) and
     `1.0 / sqrt(x)` off by one ulp and not monotonic (`pow(1.5, -0.5)` above
     `pow(1.5, -0.4999999999999999)`); a second implementation could not have matched it. The
     evaluator finds every binary64 value and every midpoint (a binary fraction `c^p × 2^n`
     narrow enough to be one) by integer arithmetic and rounds every other value by Ziv's
     method with a proven error bound; a real exponent is never
     translated (`E9001`), so no target has to match.

581. **`@ts(bigint)` on an export fn counts the positions its structured parameters reach
     (CODEGEN.md §4.1; amends 540).** A package-level `export fn` may carry `@ts(bigint)` when
     an integer or `Duration` position is its parameter's or result's own, or is reached
     through the fields of a record, an applied record, a variant or a case, at any depth and
     through lists, maps, optionals and the branches of a dependent field (`F(args)`, `F(*)`).
     A `ref` is no integer position (279(a)); a fn without `export`, and one with no such
     position, stay `E1118`. The annotation changes the fn's own parameter and result positions
     and its body's arithmetic; a field of a record it reaches is a `bigint` only by its own
     `@ts(bigint)` (279(a)). Reason (v0.4 run, CHECK-MATH): 540
     read strictly left no way out (305): `E9006` `bigintRead` tells the user to add
     `@ts(bigint)` to a fn that reads a `@ts(bigint)` field through a record parameter, and
     `E1118` then refused the annotation.

582. **An integer literal that adopts a float has no 64-bit limit, negated or not (TYPES.md
     §5.3; amends 460).** Where a `Float` or a `Float32` is expected, an integer literal is that
     float value, rounded once to its width from its exact decimal, with the float literal's
     static checks (`E3202`, a refinement's `E3204`); a negated integer literal is the negated
     float literal. 460's "the operand is still a 64-bit `Int`" stands where no float is
     expected, and for `-(e)`, which stays an `Int` expression (`E3311`). A float literal that
     rounds to an infinity is `E3202` wherever it stands. Reason (v0.4 run, CHECK-MATH):
     `let z: Float = 99999999999999999999` and `let a = 1e400` were internal errors in the
     evaluator on 0.3 (TYPES §5.3 already made the first a float, with no limit, and the
     checker let both through), and without the amendment `B` would be a float and `-B` an
     error.

583. **A `load.dir` below the root of a `let`, or one whose elements no key names, takes no `Remove`,
     `Add` or `AddEntry` (API.md N1, N4, W5; amends N1's "for `load.dir`, always"; follows 466, 562).** N1 creates a
     file for a `load.dir` only when it is the `let`'s whole value and each element's file is named
     by its key (a table, or a keyed list). Elsewhere (an unkeyed list, a `load.dir` inside a record,
     a list element or another table) no op can name the file of a new element, so a `Remove` would
     return an Undo nothing can apply (E22, E23, 466). All three are `ErrNotEditable` `order`, judged
     before anything is written, with the way out "edit the data file directly, or replace the
     load(…) with a literal". A `Remove` of a root `load.dir` element whose Undo N4 could not place
     (`**` before the file name, several wildcard directories, or a keyed list's key the glob's
     last segment does not match; no `@files`) is refused the same way, with the way out
     `@files`, unless its old value is held in error. A new table entry whose key the glob's last
     segment does not match is `order` with no way out. E4 is judged first. 0.3 applied these
     Removes and returned a dead Undo.

584. **Of an argument given twice the first is kept (GRAMMAR.md §6.7, `E1121`).** The call is
     judged as if the later occurrences were absent: row and overload selection, arity and the
     binding of type parameters. Each later occurrence is `E1121` and is then checked against
     its parameter in the row and binding the kept call selected (its expected type, and the
     literal checks made per argument such as `E4109`), so it may get a finding it would not
     get were it the one kept: `min(a: 1, b: 2, b: 2.5)` reports the `2.5` against `Int`. User
     functions, methods and built-in methods did this already; built-in functions and
     conversions chose a row by the argument count, so `pow(x: f, x: f, y: n)` blamed its valid
     `Int` exponent (`E3311`). Reason (v0.4 run, CHECK-MATH): one rule for every call kind, and
     the kept arguments never get a finding the call without the duplicates would not get.

585. **A literal in a message is its value's canonical text (ERRORS.md §2 `Value`; `E3201`,
     `E3202`, `E3204`).** An integer literal prints its decimal digits, in full, never its
     spelling (`1_000` reads `1000`, `0xFF` reads `255`) and never shortened; a float literal
     binary64 holds prints its canonical text (STDLIB.md §9). Only a float literal no binary64
     holds, which has no canonical text, prints as written, with the sign of its value (460):
     `-(1.5e400)` reads `-1.5e400`. Reason (v0.4 run, CHECK-MATH): 582 lets an integer literal
     of any length adopt a float, and three messages were about to print three different
     texts for one literal.

586. **In generated C++, a call that has signalled starts no loop (CONFORMANCE.md §2.4, §2.5;
     CODEGEN.md §5.10, §7.4; amends 19's "carries on").** When a check or an operation signals
     and the handler returns, the helper yields its fallback and the function carries on (19),
     but no `for` of that call, or of a call that was waiting on it, starts from then on: a loop already running finishes, its inner
     loops and every later loop run no iteration. The runtime counts signals per thread
     (`canon::EvalSignals()`); a function with a loop reads the count before its entry checks
     and compares it at each loop start: nothing per iteration, nothing in a function without
     a loop. Reason (v0.4 run, CPP-CONTROL): the work limit (522) holds for the inputs the
     entry checks admit; after a failed check a bound is the fallback `0`, and
     `for i in t..=1700000000100` with `t` out of range ran 1.7e12 iterations, in the generated
     conformance test and in any host whose handler logs and returns. Go and TypeScript stop at
     the error.

587. **A float argument converts to its parameter's width where it is written (TYPES.md §6.2;
     EVALUATION.md §4.3; CONFORMANCE.md §2.3, §6.1, §6.2, §6.4; clarifies 534's "rounded
     before the call"; follows 311).** A float argument converts to its parameter's width
     where it is written: each argument of a call of a user function, method or function value
     is evaluated, then converted to its parameter's float width (a `Float` rounds to
     binary32, `E3202` on overflow, at the argument), the floats inside it included (list
     elements, map keys and values, a present optional), before the next argument is
     evaluated and before the call's step and depth check; the callee's entry then checks,
     parameter by parameter (311), everything else the storage point checks. The conversion
     costs no step. Every call made while running tests is a test call and counts for
     `E9008`; a call whose argument at a `Float32` parameter, or whose receiver's projected
     `Float32` read, holds a float that is no binary32 value gives no test vector, and such a
     receiver no tuple, decided by the value. Reason (v0.4 run, F32-GO, EVAL-ARGCONV):
     generated code rounds such an argument at the argument, in evaluation order, where the
     IR's `Convert` places it, while the evaluator rounded it at the callee's entry, after
     every argument; vectors disagreed whenever a later argument, or an earlier parameter's
     refinement, also failed (210 vectors in the review's probes; the generated conformance
     test of a two-line valid program was red), and no target can do otherwise (a callee
     cannot check parameter 1's refinement between the roundings of arguments 1 and 2). And
     `E3202` is soft at build time, so a call made with the overflowed argument was recorded
     as a test call with input +Inf, and the build died on generated Go that does not format.

588. **A TypeScript `Float32` parameter is rounded to binary32 on entry (CONFORMANCE.md §2.3;
     follows 534).** A TypeScript `Float32` parameter is rounded to binary32 on entry
     (`canonFround`, `E4104` when not finite), before its range check. Reason (v0.4 run,
     F32-TS): TypeScript has one number type, so a host can pass `0.1`, a value Go and C++
     cannot pass; without it a `Float32` result could return a value that is no binary32.

589. **A range that admits no value of its type is empty, `E3023` (TYPES.md §7.4; follows 535;
     generalises §7.4's `lo > hi`).** A range that admits no value of its type is empty,
     `E3023` (TYPES.md §7.4): the type's values are its own value set (each sized integer,
     `Duration`, a length or count, a float type's finite values with bounds at its width,
     535) narrowed by a named type's refinements; a bound with its own finding is not judged
     again. It refuses source 0.3 accepted. Reason (v0.4 run, F32-GO, CHECK-EMPTYBOUND):
     a `Float32` or `Float` range empty at the bottom (`..-3.4028235e38`) generated Go that does
     not compile (`-Inf`), in 0.3 too; §7.4 refused only `lo > hi`, so `Int8(..=-129)` and,
     with `type P = Int(0..)`, `P(-5..-1)` were accepted though no value can be stored, while
     §7.4 already makes a refinement on a named type add to its own (`Penya(..=1000)` with
     `Penya = Int(0..)` means `0..=1000`).

590. **The refusals of a translated body made exact (CONFORMANCE.md §2.2, §2.6; ERRORS.md
     E9001, E9006; follows 526, 527).** A list read through an optional step or a case is
     `E9006` `read`, narrowed or not, named by its optional list type (`[Int]?`): 526 reads
     lists "with no optional step", which outranks §2.2's general sentence on reads. `== none`
     or `!= none` on a value never none (`W3401`) is `E9001` `construct`, except on a
     parameter, a local or a read, which evaluates nothing and folds to its constant: folding
     any other operand would drop its own errors (`abs`'s `E4101`), and evaluating it for them
     alone is an expression statement, which §2.2 refuses. A call's record result is not
     returned through, nor a `match` arm holding a record (`E9001` `record`): 527 lists the
     forms a returned record takes, a literal or a copy, as the returned value, a branch of a
     returned `if` or a field of such a literal, and these are neither. Reason (v0.4 run,
     IR-BODY): its review found these shapes decided by no sentence of CONFORMANCE.md; each is
     refused by the item it cites, and the codes name the way out that item gives.

591. **A valued edit never writes a file the load cannot read back, and every way out it gives
     makes the op pass (API.md N1, N2, N4, E11, E22, W5; amends 462, 474, 508).** On a `let`
     whose value a `load` or `load.dir` reads, an op whose new file, or whose `Remove`'s Undo would
     recreate a file, the load would not read is `ErrNotEditable` `order` before anything is
     written: `@files` on a single-file `load` (way out "remove @files from the let: a single-file
     load holds every element in its one file"); a template placing a `load.dir` element outside the
     glob (for a table, whose file stem is its key: none when the glob's last segment misses
     `<key>.json`, "name the file {id}.json in the template" when only the stem is wrong, "make the
     template's paths match the glob" when only the directory is; for a keyed list, the last); an
     E11 `Rename` to a key whose file the glob misses ("choose a key whose file the glob reads, or
     widen the glob"); an Undo that would re-add the element at another place in the walk's path
     order (no way out through the API, and the `Detail` says why). A glob whose literal extension
     is not `.json` is `format` (§7.2). These Undo-placement checks concern a `Remove` made without
     an `EditLayer`; under one, its inverse puts the layer's line back (273). A member of a
     single-file `load` is renamed inside its file. An entry whose own key or file stem the load
     refuses (`E7114`) is in no table: its old value is held in error (508), so its `Remove` deletes
     the file (or the member) and the Undo leaves that inverse out; 474 holds, since no inverse is
     refused. "Make the edit without an edit layer" is given by `Apply` alone, and only on a request
     with `AllowErrors`, once the same op made without the edit layer passed `Apply`: `Editable`
     judges a path and cannot know, and a request without `AllowErrors` could fail the workspace's
     re-check (E18, E19), which `Apply` cannot run. Reason (v0.4 run, EDIT-VALUEDROUTE): a
     2,880-row Remove-then-Undo sweep found 239 dead Undos and internal errors on 0.3, and the
     reviews found ways out that following did not make pass (462, W5).
     (Amended 2026-11-28, EDIT-WAYRECHECK: the workspace hands `Apply` its re-check, so the way out
     is judged and given on a request without `AllowErrors` too, and a Draft's (judged without it), whenever the
     same op without the edit layer passes everything `Edit` judges, E22's Undo check included with
     `AllowErrors`; only an `Apply` with no workspace keeps the `AllowErrors`-only rule. W5.)
     (Amended by 601.)

592. **The `[T]` row's copies are bounded; test lists, numeric `T` and `E9008` `param`
     (CONFORMANCE.md §6.1, §6.2; ERRORS.md E9008; follows 526, 528, 542).** The lists of
     b−1, b and b+1 copies of `T`'s zero are written only when b + 1 ≤ 64; past it the count's
     edge is not sampled by copies (the count check is still exercised by the test lists and
     the one-element lists), and no allocation ever depends on a bound alone. A test list's
     elements are not `T`'s test values: the row already holds the test lists. "A numeric
     `T`" is an integer type, `Float` or `Float32`; a `Duration` gets no `[lo, lo]` or
     `[hi, hi]`. `E9008` `param` names the first structured parameter no test passes, in
     declaration order, at the function's name, as `receiver` does. Reason (v0.4 run,
     CNF-STRUCT): the row allocated b+1 copies with no bound, so `[Int](..=MaxInt64)`
     panicked, `..=1e9` was killed out of memory and `..=1e6` gave `E9009` on an admitted
     function with 6 MB of output, where 542 bounds the vectors; the other three were open
     readings of the row and of §6.1.

593. **An integer lookup's values are listed only when they are few; a lookup with no cell
     (CODEGEN.md §5.10; IMPLEMENTATION-PLAN §4.5; ERRORS.md E9002; follows 529, 530).** An
     integer parameter of a package-level lookup lists its values only when its own count is at
     most 8,192 and the product of every parameter's count is at most `types.MaxLookupCells`;
     otherwise its `Domains` entry is nil. That happens only beside an empty enum or table, so
     the lookup has no cell: its table is written empty and never indexed, its entry check takes
     its bounds from the type, and it lists no wide integer. A count that passes int64 is never
     printed: `E9002` `cellsHuge` and `translatedHuge` say "more … than a 64-bit count holds".
     Reason (v0.4 run, LK-IR-CLASS): `(empty enum) × Int32` is a valid zero-cell lookup, and
     listing its 2^32 integers ran out of memory; Go's array type for it did not compile.

594. **Which lookups get conformance vectors (CONFORMANCE.md §6, §6.5, §7.2; follows 530,
     542).** A lookup with an integer parameter gets vectors only when no parameter is a `ref`
     and its result has a §7.2 form: a scalar, an enum, a `ref` (compared as its key), an
     optional of these, or a record whose fields are such values or such records, none
     `@ts(bigint)`. A lookup returning a list, map, table, variant, case or literal union, or a
     record holding one, gets none; it is still written. Vectors are the one source: each
     generator writes a lookup's test exactly when it has vectors, through the lookup's public
     function, and a vector inside the domain expects its stage-E cell, never re-evaluated. A translated
     function holding a `c[k]` read of an enum with no member, or calling one, gets no vectors:
     every call signals `E4002`, after which C++ has no value to carry on with and aborts. A function
     without vectors, of any kind, is written all the same and has no conformance test; a package
     none of whose functions has vectors writes no conformance file.
     Reason (v0.4 run, LK-CONFORM, LK-TS, LK-GO): a lookup may return any type (SPEC §9.4),
     unlike a translated function (527); with a predicate per generator, TypeScript wrote tests
     for list and literal-union results that did not compile, and Go for ref fields.

595. **A `@ts(bigint)` field is used only by a `@ts(bigint)` function (CONFORMANCE.md §2.2,
     §2.6; ERRORS.md E9006; follows 540, 581).** Outside a `@ts(bigint)` function, a translated
     function that uses a `@ts(bigint)` field is `E9006` `bigintRead`, in every form: a read, a
     copied record's leaf, a written field of a record literal, and a key read whose path steps
     through such a field or into a keyed list whose key field is one. Inside a `@ts(bigint)`
     function the same uses translate. Reason (v0.4 run, IR-MATH and LK-TS reviews): only the
     read was refused, so a copy, a store or a key read wrote a `number` where TypeScript holds
     a `bigint`, which did not compile or silently rounded.

596. **TypeScript's `bitAnd`, `bitOr` and `bitXor` are one variadic call (CONFORMANCE.md §4;
     CODEGEN.md §8.2; IMPLEMENTATION-PLAN §4.5; amends ADR-0027 §9.5's TypeScript helper text and its staged §3 row; follows 537).** Outside a
     `@ts(bigint)` function, `bitAnd(a, b, c)` is `canonBitAnd(a, b, c)`: the helper reduces every
     argument as a `BigInt` and checks only the final result through `canonInt` (`E8303`), as the
     evaluator's TS mode checks a built-in's Int result. Go and C++, whose 64-bit integers raise no
     `E8303`, keep nesting the two-argument helpers left to right. Reason (v0.4 run, TS-MATH):
     nested two-argument helpers each checked their own result, so `bitXor(1, -(2^53-1), -1)`
     threw `E8303` on the intermediate `-2^53` where the evaluator gives `2^53-1`, and an
     intermediate past 2^53 is not even exact as a number.

597. **A `@ts(bigint)` function's crossings in TypeScript (CONFORMANCE.md §2.6, §4; follows 540,
     581, 587, 595).** A TS number cannot hold an unsafe integer exactly, so in TS mode every
     integer that enters or leaves a `@ts(bigint)` function through a number is checked
     (`E8303` unless safe): a read of a number field (of `self`, a structured parameter, or a
     copied record's leaf), a number function's, lookup's or precomputed result entering it; an
     argument to a number function, checked where it is evaluated (before the next argument and
     the call, as a float width is, 587); an integer it writes to a number field of a record it
     builds or copies, before that field's `E3201`/`E3204`; its result returned to a number
     caller. Its own operations are exact (`E4101` on int64 overflow). A key read with a bigint key
     crosses nothing: an unsafe key matches no safe key. In every function, a copied record's
     integer leaves are reads checked on entry; a record compared only with `none` is a presence
     read. Reason (v0.4 run, EVAL-TSBIG): an exact expectation for an unsafe number read is one no
     target can meet, and a plain function copying a record with a 2^60 leaf already threw
     `E8303` in TypeScript where the evaluator expected the record.

598. **E9008 `stopped`: a function no test reaches because a test stopped (CONFORMANCE.md §6.1;
     EVALUATION.md §10.4, §12.2; ERRORS.md E9008; follows 571, 592).** When a translated method,
     or a function with a structured parameter, gets no test call and a test of its package
     stopped (a hard error or a poisoned read outside every `expect`, silenced by taint or not; or
     the package's budget running out during it, in an `expect` or while its kept literals are
     judged, or before it), the finding is `E9008` `stopped`, naming the first such test in
     declaration order (files in path order, then source order), and pointing to `canon test`
     for the cause. A broken test still suppresses `E9008`. Reason (v0.4 run, TIDY): check and
     build show no test finding, so "add one" was wrong when a call lay past the stop.

599. **A ref through a `let` path is a key only, and reaches no package by its target (CODEGEN.md
     §2.8, §5.8; IMPLEMENTATION-PLAN.md §4.5; follows 315, 481, 567).** No loader resolves it or
     checks it against its target, in a class of its package or a reader of another package's
     class; the evaluator alone judges its key (`E3501`). Its key has the key type (a string for
     a table field). An emit holding one reaches no package by it, except that a go emit reaches
     the package declaring the field's record (read through aliases, applied records and
     type-function expansion), whose `<id type>` Go gives the key: `ir.RefTarget.FieldPkg`
     carries it (§4 review rule). Reason (v0.4 run, LOAD-LETPATHKEY): readers wrote getters and
     id enums that do not exist, Go qualified the key with the let's package, and the let's
     package was refused with `E8004` though nothing of it is named.

600. **Generator-fixed C++ locals are plan names; standard names are no define names (CODEGEN.md
     §7.9; ERRORS.md E8005, E8011; follows 213, 551, 566).** A local or parameter whose name the
     C++ generator fixes outside translated bodies is a `foreignFixed` plan name of the emits
     whose code writes it; `s<N>` and `loop<N>` join `t<N>` and `n<N>`, judged by pattern; a local
     built on a member's Canon name is `foreignDerived`; a `.gen.cpp`-only local is judged too.
     `E8011` `reserved` refuses a define name that is a standard-library identifier generated code
     writes. Reason (v0.4 run, TIDY): such a define broke generated C++ at compile time with no
     finding.

601. **A failure the way-out trial meets is the request's error (API.md W5; amends 591).** A
     failure the trial meets, in its own `Apply` without the layer or in the workspace re-check
     (I/O, a closed project, an internal error, cancellation; for a Draft, a failure building or
     checking its trial's Undo), is returned as `Edit` would return it, an operation it names
     being the refused one, never a withheld way out. Reason (v0.4 run, TIDY): the trial
     withheld the way out with an empty `Detail` on such failures.

602. **A translation writes what a self-evident condition decides (CODEGEN.md §5.10; follows
     CODEGEN §9's vetted, warning-free output).** Canon accepts a condition its operands decide
     alone (`x != 1 or x != 2`, `b == b`, `f > 5.0 or f < 9.0`, `v is a and v is b`), but `go vet`
     and the C++ compilers' `-Wtautological-*` and `-Wself-assign` refuse the code written. So every
     target writes what the condition decides: a fault-free expression compared with itself, a
     repeated operand of a flat `and`/`or` chain, `e` with `not e`, a pair of comparisons of one
     plain read whose value sets decide the chain (`is` as `==` on the case kind; floats are never
     NaN), literal operands, and a self-assignment. Only fault-free expressions are dropped or
     skipped, so results and errors stay the evaluator's. No new diagnostic, no language change.
     Reason (v0.4 run, GEN-TAUTOLOGY): the formula fuzzer met valid sources whose Go failed vet and
     whose C++ failed `-Werror`; a checker warning would have left the build writing that code.
     [amended by 670]

603. **A `match` arm naming no case narrows as `is` does (TYPES.md §6.6; extends 555).** A `match`
     arm whose single pattern is a name that is no case of the variant it matches (`E3603`, or
     `E2102` for an unknown qualifier since the v0.5 run, ADR-0028 §12.10; a `none` pattern on a
     non-optional is no name, and a field read under it is a mistake of its own) gives its body, when
     the scrutinee is a stable path, the unsure "some case of `V`" fact 555 gives `p is <no case>`:
     a field some case declares is no `E3003` there, one no case declares still is. Reason (v0.4
     release, progen-nightly): the typo `zzNope => v.radius` gave `E3603` and a cascading `E3003`,
     the mistake 555 already silenced for `is` (TYPES.md §1, DECISIONS 171: one finding per mistake).

604. **Canon data has one binary encoding, `canon-bin/1` (BINARY.md; extends WIRE.md §12).** Rows,
     not columns; strings in place (a varint length, then UTF-8), never in a table; integers as
     varints, zigzag when signed; floats in IEEE bits, little-endian; a record's optional and Bool
     fields in a leading bit area; members, cases and dependent arms as ordinals; refs as keys, a
     ref into a coded table as its code (609). A value is one file `<value>.cbin`: a head (24-byte
     header, `$schema`, a directory with a CRC-32C per chunk, the key column and its sorted order,
     retired bits, the package functions of the file that carries them, a head CRC) and chunks of
     exactly 256 rows, byte ranges of that file, each self-contained, every section 8-aligned. A
     reader follows BINARY.md §6's one order of checks and validates a whole chunk before returning
     a row from it. One value has one byte sequence; a reader refuses every other. No option: no
     chunk size, no compression, no string table. Reason: measured on Sovereign's 327 data-mode
     values (43.3 MB of data-wire JSON): 9.40 MB; a columnar layout saves 1.6% raw and 9% per-chunk
     gzip but loses per-row reads and doubles what a checked decoder must check; a sorted string
     table saves 3.4% raw and costs 26% gzip, a first-reference table saves 9% and costs 11%, both
     with three more canonical rules; fixed widths cost 7%. Refuses the roadmap's string table and
     widths from refinements (FINGERPRINT.md §5 leaves refinements out of the hash; readers check
     them after decoding, CODEGEN.md §5.15).
     [amended by 610]

605. **A binary data file carries its JSON file's `$schema`, compared byte for byte; there is no
     second fingerprint (FINGERPRINT.md §1, §6; extends 118, 128; holds under canon-fp v2, whose id
     block covers every code the encoding writes).** `canon-fp v2` covers every fact the encoding
     reads; what it leaves out the encoding never reads: defaults are written, an integer lookup's
     domain is written, the keys of a table that is not coded and retired flags are data. Readers
     and `canon decode` compare `ir.Value.Schema`; there is no binary-only identifier. The file of
     the package's `$fns` carrier (611), whose identifier covers the package's stored functions, and
     no other, carries them (BINARY.md §5.7). A JSON-only change (a wire name) also refuses an
     unchanged binary file: accepted, for one identity per shape and one comparison. Reason: a
     second hash would be a second spec, a second set of vectors and a second way to be wrong, to
     save a rebuild.

606. **A dependent value carries its discriminant's member ordinal in binary (BINARY.md §4.11;
     extends 350).** The arm follows it. Readers take the arm from it and refuse an ordinal that a
     discriminant inside the same record disagrees with (636); the reference decoder parses without
     evaluating. The encoder computes the member as the verifier does (internal/verify/ dependent.go
     `selected`): the discriminant source (an earlier field, a record parameter, a map key) followed
     along its path through records and refs. Stage E gives it the entries:
     `ir.Package.Entry func(*value.Ref) *value.Record`, resolving a ref against the build's settled
     values (IMPLEMENTATION-PLAN §4.5, additive, under its review rule). Proven on Sovereign: 3,732
     dependent values, every member computed, every arm fitting its value. Reason: a value without
     it can be read under the wrong arm without a failure when two arms share a shape (Sovereign's
     items hold thousands of such values), and a 350 table baked at build time can disagree with
     data rebuilt later.

607. **The binary encoding has four limits, refused at build time (E8155) and by readers (BINARY.md
     §7; extends 355).** A file is at most 1 GiB; a collection and a file's rows at most 16,777,215
     elements; nesting at most 512 levels, as the JSON wire's (WIRE.md §3.1); a `$schema` at most
     486 bytes, so that a file's marker lies in its first 512 bytes (BINARY.md §9). `canon check`
     and `canon build` report the count, depth and schema limits alike, from the values an
     `emit bin` selects; only `canon build`, which encodes, reports the file size (as E8001 waits
     for the write). A list of a zero-size record has no binary form (E8151 `zeroSize`, a stage E
     rule): readers bound a count by the bytes left, which an element of no byte would defeat.
     Reason: a reader's work and memory must be bounded by the bytes it was given, on hostile files
     included.

608. **`canon-bin/N` versions the binary encoding apart from `canon-fp` (BINARY.md §10;
     IMPLEMENTATION-PLAN §9; CLI.md `canon version`, which prints `canon-bin/1` after
     `canon-fp v2`).** A compiler writes one version and its readers refuse every other, before the
     schema. A change to the bytes of an unchanged shape bumps N; a new fingerprint version changes
     every `$schema` and so refuses binary files too. Reason: the shape and its encoding change for
     different reasons; tying them would refuse every JSON file for a binary change.

609. **In binary, a coded table's identity is its code (BINARY.md §4.9, §5.5, §6, §8; follows 619,
     621).** A ref into a coded table is the entry's code (svarint for a signed code type, else
     uvarint), wherever the ref stands; a top-level coded table's key column holds the codes (i64)
     and its order sorts them; no key of a coded table is in the file: readers take keys from the
     generated id, which canon-fp v2's id block makes equal to the writer's. A coded table's row
     keeps its code field, as a keyed list's row keeps its key field, and readers check both agree:
     one record encoding everywhere. A coded table's file has exactly one row per member. Readers
     refuse a code no member holds, a repeated code, codes not increasing along the order, and a row
     count other than the member count. A table inside a value is never coded (E6003); a `local`
     coded table has no generated id, prints `table(T)` and `ref(String)`, and is written as a table
     that is not coded. Reason: the code is the identity the program holds and the lock fixes; a key
     in the file would be a second copy that could disagree.

610. **Five canonical-form rules added to the binary encoding (BINARY.md §4.1, §4.7, §4.12, §5.2,
     §6.3, §8; amends 604).** A present element of [Bool?] is one byte; a ref lookup domain's keys
     increase strictly and equal the reader's domain; an integer domain fits its parameter and
     equals the reader's; flag bit 0 is set exactly on the `$fns` carrier's file; a literal-union
     base equal to a literal is refused. Reason: each left two byte sequences for one value, or a
     reading a builder could choose (the prototype readers of v0.5's planning).

611. **`emit bin` writes each value's binary data file, and `data` mode reads only it (SPEC
     §14.1-§14.4; CODEGEN.md §2.1-§2.3, §5.9, §5.11; WIRE.md §6.2, §8.1, §8.6; GRAMMAR.md §5, §7.1;
     ERRORS.md E7007, E8002, E8009, E8151, E8153; amends 118, 128, 229, 270, 308, 320).**
     `emit bin { out, values }` writes `<out>/<value>.cbin`, one file per value in BINARY.md's
     encoding, its chunks byte ranges of it; `out` is a directory or a list of copies, an entry
     ending in `.cbin` is `E8009` `binFile`, and a package has one `emit bin`. Every value a
     `data`-mode code emit selects, and each `@reload` value, must be written by it (`E8153`
     `notWritten`, `reload`; `fileName` and `directory` retired). Go, C++ and TypeScript `data`
     readers read only that file: their JSON data loaders are removed, TypeScript's `parse<V>` and
     `decode<V>` of `data` mode with them, and `types` mode keeps its JSON decoders. `emit json`
     stays, unchanged, as Canon's JSON export. The binary file carries the `$schema` of the value's
     JSON file; the package's `$fns` are carried by one value's files, the first value of its
     `emit json`, else of its `emit bin` (`ir.Package.FnsValue`). `embedded` mode's data becomes the
     binary file (Go and C++ `embedded` stay `E8019` `unbuilt`). `load` refuses a `.cbin` whatever
     its options (`E7007` `binaryData`); a `@text` result has no binary form; a `data` emit keeps
     today's refusals, package functions included (`E8013`). The fns go to the fingerprint of
     `FnsValue` (amends 118), `$schema` is stage E's and binds `gen/json` and `gen/bin` alike, a
     package with `emit bin` alone included (amends 128), and `E8153` is judged per copy of the bin
     emit (amends 270). Reason: roadmap §6 asks one binary encoding for `data` mode under one
     fingerprint for three targets; a `format:` option would spell one meaning twice (319) and fail
     silently when forgotten; a code emit writing its own data file would tie the data's deploy
     place to the code's; no Sovereign emit uses `data`, `embedded` or `json` (0 of 482).

612. **A package may declare several `go`, `cpp` or `ts` emits, so a copy chooses its own mode
     (CODEGEN.md §2.1, §2.8, §3.5, §7.9; SPEC §14.1, §14.6; IMPLEMENTATION-PLAN §4.5, §4.7;
     ERRORS.md E8002, E8004; amends 229, 269, 270, 429, 569).** Each such emit has its own options,
     and its `out` entries are copies. Across all emits of one code target: no two copies of two
     different emits share an owning root (`E8002` `root`; two copies of one emit are `E8009`
     `outRoot`'s alone); two emits differ in an option other than `out`, compared once defaulted
     (mode, values as a set, Go package, C++ namespace, `open` names as a set; `E8002` `options`);
     two cpp emits outside `defines` mode have different namespaces (`E8002` `namespace`: a program
     linking both would hold two definitions of one C++ class, which no tool reports). The rules
     apply in that order, and an emit one refuses is compared with no other emit by the later ones;
     an emit `E8002` refuses is left out of stage E (`check.Info.RefusedEmits`). `json`, `bin`,
     `view` and `text` keep one emit per package (`E8002` `once`, `view`). A copy of an importer
     uses its imports' copy under its own root, or their only copy, whatever emit it belongs to.
     Every rule about a package's emit of a target judges each of its emits, identical findings
     being one; a rule reading an import's emit reads the copy resolved for the judged copy. The C++
     names of a namespace are judged across every cpp emit declaring it, and a package writes
     defines when any of its cpp emits writes code or defines. Reason: roadmap §6, a service keeps
     `baked` while a browser takes `data`; the copy machinery already resolves per root (probe: Go,
     C++ and TS compile clean in both roots); stage E read only the first emit of a target, so a
     second emit's name clash reached `build` as an internal error.

613. **A binary data file is one output per value, owned by its marker (WIRE.md §8.6, §11;
     CODEGEN.md §2.4; BINARY.md §9; IMPLEMENTATION-PLAN §10; extends 336, 356).**
     `<out>/<value>.cbin` opens with the format's magic, its version and the value's schema
     identifier, within its first 512 bytes; `canon build` overwrites a `.cbin` only with that
     marker (`E8001`), never adopts one, and a marked `.cbin` no emit writes is a stray (`E8029`,
     `W8030`), never deleted. `canon.outputs` stays text-only, so a `bin` copy may lie under a
     consumer root, which `--only-root` writes. For `E8152` and `E8026` a value's file is one output
     whose name is known without encoding. Binary files are exempt from the UTF-8 and LF rules, and
     repositories mark `*.cbin binary`. The extension is one constant, `types.BinaryDataExt`.
     Reason: consumer roots, where browser data goes, are never in `canon.outputs`, which refuses
     text copies there (343); a marker proves ownership as a JSON file's `$schema` does; one file
     per value keeps collisions and strays as simple as JSON's, and `check` never encodes (355).

614. **Every output line of a JSON build report carries its SHA-256 (CLI.md §3.4, §6.6; API.md
     §13.1; IMPLEMENTATION-PLAN §8.1).** `{"output":{…,"status":…,"sha256":…}}`, the lowercase hex
     SHA-256 of the bytes the build writes, keeps or would write, for every target and status,
     consumer roots under `--only-root` included, omitted for a removal; `api.Output.SHA256`. No
     manifest file is written; content-hashed names and the splitting of a file by its chunks stay
     the deploy step's. Reason: roadmap §6 ("every output is listed with its SHA-256"; handoff L5);
     hashing all 186 outputs (35 MB) of Sovereign's build costs 0.03 CPU-s; a manifest file per
     package or directory would churn on every compiler upgrade or collide (326).

615. **`canon decode <file> [packages…]` prints a binary data file as the JSON document `emit json`
     writes (CLI.md §3.20; API.md §13.3; ERRORS.md E8154).** It checks the selection as
     `canon check` does, matches the file's identifier among the values the selection's `emit bin`
     writes (`E8154` `noValue` for none), checks the whole file as a Go or C++ reader does, with the
     reader's `E8154` variant and text on a refusal, and prints the WIRE.md §8.2 document of the
     value, `$fns` included when the file carries them. Exit 0, 1, 2 or 3. `canon explain`, the
     language server, edits, the view model, `canon test` and `canon graph` are unchanged. Reason:
     agents edit sources and people read text (274); binary data needs one reader that is not
     generated code, and it is the oracle the generated readers and the JSON goldens are compared
     with.

616. **The binary encoding lives in `internal/binwire`, the `emit bin` generator in
     `internal/gen/bin`, both of the IR role (IMPLEMENTATION-PLAN §3, §4.5, §5.1, §7.1, §12.4).**
     `binwire` holds the bit plan (`Plan`), the encoder, the checked reference decoder and its
     verdict, the canonical dump (`DumpValue`, `DumpNode`), the golden listing (`Listing`), the
     marker reader and the limit walk (`Limits`); the three generators read its `Plan` and
     constants; `gen/bin` consumes `ir` and `binwire` only, the `$` method index being
     `ir.DataMethods`. `ir.TargetBin` and `ir.Package.FnsValue` are added (§4 review rule). Build
     judges every limit but the file size after stage E, without encoding, so `canon check` reports
     them; phase 8 encodes once per build, never in `check`. A `.cbin` golden has a generated
     `.dump` companion that reviewers read, and decodes to the JSON golden of the same value.
     Reason: one bit plan in one place keeps the encoder, the decoder and three readers in step;
     goldens are generated and their diff read (DOCTRINE §4), and a byte diff cannot be read.

617. **v0.5's binary surface changes no existing source's meaning: the language stays
     `canon: "0.2"`, and `canon version` names the binary format (SPEC §3.1; CLI.md §3.14; API.md
     §14; amends 568; applies 422, 452).** `emit bin` and several code emits per target are additive
     (they were `E8003` and `E8002`). An existing `data`-mode source is refused (`E8153`, naming
     `emit bin`), never reinterpreted. `canon version` prints
     `formats canon-fp v2, canon-bin/1, canon-vm/1, canon.lock v1`; `VersionInfo.Binary` and the
     JSON key `"binary"` give `canon-bin/1`. Reason: 422's rule.

618. **Generated binary readers share one contract (CODEGEN.md §5.9 R1-R7, §5.11).** A from-bytes
     entry with no I/O in every target, and Go and C++ `Load<V>(path)` reading the whole file, never
     a mapping; TypeScript never reads a file and asks its caller for byte ranges. The head is
     checked at open in BINARY.md §6's order, the schema identifier against `ir.Value.Schema` byte
     for byte. Go and C++ check every chunk, build every row and resolve refs before `Open` returns
     an immutable container whose getters cannot fail, and keep no byte of the input; TypeScript
     checks a chunk whole and builds its rows at attach or first read, keeps them, keeps the bytes
     it was given, and alone has partial tables, a read of a chunk not held throwing an `Error`
     naming it. Refusals are values in each target's idiom, with `E8154`'s texts. Each reader's
     verdict equals `binwire.Verdict` in its mode with its held set: for the same mode and the same
     held set, every target and `canon decode` accept and refuse the same bytes with the same first
     failure and text. A reader given a path refuses a file past 2^30 bytes (`length`) before
     reading it. Go and C++ snapshots load their `@reload` values under the same rules, in one
     order: each file read and head-checked in turn, in the values' declaration order, stopping at
     the first failure (I/O or head), then each file's rows in that order, each ref checked against
     its target's key column as it is read; TypeScript reads a `@reload` value with `open<V>`.
     `types` mode keeps its JSON decoders; `embedded`, once built, reads the same binary file whole.
     Reason: three readers and `canon decode` must accept and refuse exactly the same bytes, for the
     same mode and the same set of held ids; a lazy getter in Go or C++ would turn a refinement
     narrowed under an unchanged `$schema` into a failure inside a getter, and eager costs 2-3 ms
     for the largest real table (robustness before speed).
     [amended by 622, 627, 769, 772]

619. **A stable table whose record has a `@stable` integer field is a coded table, and its id
     carries each entry's code in every target and mode (LOCK.md §1, §7; TYPES.md §9.3; GRAMMAR.md
     §8.3; CODEGEN.md §2.1, §3.3, §5.2, §5.3, §5.6, §5.8, §5.9, §7.9, §8.2; WIRE.md §5.9; SPEC
     §14.2; ERRORS.md E6003, E8009, E8012; IMPLEMENTATION-PLAN §4.2, §4.5; follows 319, 379, 395,
     402; extends 339, 362, 369, 413; amends 348, 390, 432, 569).** The element record of a stable
     table has at most one `@stable` integer field (`E6003` `codes`; the way out is a stable table
     of its own for a second number). The coded id is closed and the same in `baked`, `embedded`,
     `data` and `types` mode:

     - Go: an opaque `struct{ position }` with `Code`, `<Rec>IDFromCode`, `<Rec>IDCount` and the
       members lists.
     - C++: an `enum class` whose underlying value is the code, with `<Rec>IdFromCode`,
       `detail::<Rec>IdOrdinalOfCode`, `ToPosition` and the members arrays.
     - TypeScript: the key union with `<Rec>IdCodes` and `<rec>IdFromCode`, every construction
       tree-shakable (433).

     `types` mode may open it with `open: [<let>]` (an open `@codes` enum's shapes); a table without
     codes there is `E8009` `openTable`. Every container mode has `Get(id)`, and `FindBy<code>` is
     `Get` of `FromCode`. A data container's reader refuses a code no member holds, a repeated code,
     a member with no row and a row whose code field differs from its key (609). A ref into a coded
     table is held as its id in every mode (its owner's emit for the target is required, `E8004`),
     sorted by code in C++ lookup and branch tables. Two coded tables of one record, or a coded
     table and a `table` field of its record, are `E8005` `idType` in every mode. A coded table's id
     has its members in every mode, not only `baked` and `embedded` (extends 413). A literal union
     over a coded ref stays its key. An empty coded table has an id with no member. `@stable` values
     are unique in every file `canon build` writes (LOCK §1, `E3102`); a reader checks repeats only
     for a coded table's codes, and for any other `@stable` field `FindBy<F>` gives the first row in
     file order, in every target (a file `canon build` did not write). `@cpp(defines:)` on its `let`
     writes each entry's code in code order (`E8012` `definesTable` elsewhere). The JSON wire is
     unchanged (refs and `$id` are keys); the binary encoding writes the code (609). The id set
     joins the fingerprint (621). A `local` coded table has no id: its refs are keys. Canon source
     is unchanged, so the language version stays (422, 568).

     Reason (handoff 2026-10-12 N2): a stored id with data was declared twice. Resource has 10
     `@codes` enums bound to rows by checks, 18 "has no row" checks, 197 uses of
     `LiveItem`/`LiveMover`, and a hand-written C++ `NameFxId` beside `ui.namefx.styles`. All 3 of
     Resource's 13 stable tables that carry a `@stable` integer mean exactly "the entry's permanent
     number".

     Rejected:
     - An explicit marker: a second spelling of what an integer `@stable` already says.
     - "Exactly one, else positional": adding a field would silently turn C++ codes back into
       positions.
     - A Go integer type: untyped constants compile where an id is expected.
     - Open-by-data ids in `data` mode: arrays sized by the build would overflow, and keys from
       other packages would have no code.
     - Refs written as codes in JSON: a new wire form, two forms for one meaning.

620. **A code finds its member's position in one of three ways, the same for closed `@codes` enums
     and coded ids, in Go and C++ (CODEGEN.md §5.2; amends 430; extends 402).**

     - Offset, when every code is the first plus its position.
     - A direct table, when the span is at most 8 × the members and at most 1,048,576 (a hole holds
       the member count).
     - A binary search of the sorted codes otherwise.

     Every subtraction is in `uint64`. C++ `detail::<E>OrdinalOfCode` holds the strategy,
     `detail::<E>Ordinal` and `ToPosition` read it. TypeScript's `@codes` enums, opened ones
     included, and coded ids get `<x>FromCode`, reading a `Map` built once from `<X>Codes`
     (`canonFromCode`). Opened enums keep their tables. Answers and the other APIs are unchanged.

     Reason (N2 measurements): ItemId's 7,761 codes over a span of 40,483 take 0.21 ns per lookup
     direct against 17-23 ns searched, for +34 KB of rodata. TextId (span 1.48 × its members) is 14
     KB smaller and about 250× faster direct. Over Resource's 27 id families, 8N gives O(1) to 22
     for 11% more index bytes than all-search. Always-direct was refused: MusicId's span is 68× its
     member count.
     Note (v0.5.2): this item names Go and C++. C's code-to-position, for coded ids and `@codes` enums alike, follows
     the constant-time getter rule of CODEGEN.md §8a.2 (CL-14, CL-17): the offset, else a direct array, unless the
     search form saves at least 10% of the bytes (726).

621. **A coded table's ids are schema: `canon-fp v2` writes an `id` block (`id codes=<type>`, one
     `member "<key>" code=<n>` per entry in ascending code order, retired included) for the table
     (`table(T,@N)`) and every ref into it (`ref(@N)`), wherever the ref stands (FINGERPRINT.md
     §2-§8; SPEC §14.4; WIRE.md §12; IMPLEMENTATION-PLAN §9; DOCTRINE §7; follows 619; amends 118:
     the vector test reads twelve vectors; ships in compiler 0.5 with `canon-bin/1`).** The id block
     is numbered once per table, at its first meeting in the pre-order walk. A `local` coded table
     prints `table(T)` and `ref(String)`. For a shape that reaches no coded table the v2 text is the
     v1 text with its first line changed (narrowed by 682); every `$schema` changes once. A
     fingerprint version may change in a minor release while the compiler major is 0 (FINGERPRINT
     §6). Adding an entry to a coded table changes the hash, as an enum member does; retiring one
     does not; entry order never enters it (379).

     Reason: the program's coded ids decide how a key or a code decodes, which FINGERPRINT §1 says
     the hash covers; a stale program then refuses a newer file at `$schema` instead of meeting an
     unknown key or code mid-file, and the binary encoding, which writes codes and no keys, reads
     nothing the hash leaves out (605).

622. **C++ reads binary data whole at Open and keeps none of its bytes (CODEGEN.md §2.11, §5.9,
     §5.11, §7.6; follows 618 as B1 amends its R3, R5 and R6 for C++; 634, 635; extends 435 with
     `Read<T><N>` parts).** `<C>::Open(data, size, error)` checks the head, then every chunk in
     BINARY.md §6's order, reads every row into its record, sets the value's refs and returns an
     immutable `shared_ptr<const C>`; `Load(path, error)` reads the whole file with `fopen`/`fread`
     and reads it as Open does; nothing is mapped, nothing is lazy, nothing is locked. The caller
     may free the bytes once Open returns. Every refusal is E8154's text for the first failure,
     `<value>.cbin` or the path as its file. Nothing is sized by a count before its bytes are proved
     present, a file of n bytes allocates at most n × S (S generated per value type), and repeats
     are found by sorting. A snapshot checks every head first, then every file's rows, as Go does.
     Reason: measured on Sovereign's `items` (7,696 rows): Open and every field 2.0 ms CPU against
     294 ms for the JSON parse; a lazy variant (`call_once` per chunk) opened no faster (1.72-1.92
     ms against 1.86-1.96, since validation decodes every row), read every field 1.7x slower, made
     each `At` 2.3-4.6 ns, kept the bytes and needed an abort for a re-read that cannot fail; lazy
     validation would let a getter fail, and a refinement narrowed under an unchanged `$schema`
     would fail inside one. An immutable container is thread-safe by construction (TSan clean, 8
     threads).

623. **A C++ class stores its optionals in a private nested `opt_t` whose setters take the presence
     (CODEGEN.md §7.2, §7.3, §4.3, §5.14, §7.9; ADR-0026 §6 decision 6, built; amends 432's wait).**
     Every optional field and optional precomputed result (not one boxed in `std::unique_ptr`) is a
     value and one bit of `opt_t`, member `opt`, in every mode; its public `get_<f>` returns the
     getter's unchanged type and its public `set_<f>(std::optional<T>)` stores the value and sets
     the bit to its presence. Every writer calls the setter for every optional, absent ones
     included, so a `none` given for a field whose default is not `none` stays `none`. A class's
     friends cannot reach `opt_t`'s private members, so a value stored without its presence, the
     silent `none` ADR-0026 feared, does not compile. Members are ordered by alignment. Getter
     types, make-hook parameters (`std::optional<T>` for an optional, `std::unique_ptr<T>` for a
     boxed one, fields in declaration order) and addresses (401) are unchanged; `opt` and `opt_t`
     are reserved (E8005), and the new names are plan names under 566. Reason: Sovereign's `Item`
     falls from 880 to 568 bytes and its loaded rows from 1,037 to 725 bytes (−30%), getters cost
     the same (0.3-1.5 ns), and 58 hand-written hook calls and every getter call compile unchanged.

624. **C++ records keep `std::string` and `std::vector<std::string>`; no string views (CODEGEN.md
     §4.1, §4.2; refuses ADR-0026 §6 decision 5's views for loaded data).** Reason: views save
     122-263 more bytes per `items` row but change the getter type at ≥ 640 (String) and ≥ 69
     (`[String]`) hand-written Sovereign call sites, and bring silent faults the current API cannot
     have: a copied record outliving the bytes it views, a hook taking a view of a temporary,
     `.data()` that is not NUL-terminated. Row views (a pointer and offsets per row) keep 354 bytes
     per row but cost 1.2-9.5 ns per getter against 0.3-1.5, on paths read per frame.

625. **Baked `[String]` fields stay copies (ADR-0026 §6 decision 5 and 0026:849, ruled out of
     v0.5).** Measured: every baked accessor of Sovereign's tree copies 2.53 MB in 31,003
     allocations at first use, 2.41 MB and 1.4 ms of it `IdHeaders`. A view needs a changed getter
     type and a backing store in every mode that builds the record (323). Re-entry: a consumer's
     first-use copies of baked accessors past 10 MB or 50 ms CPU at -O2, or a string type of Canon's
     own in the C++ API (v0.6).

626. **Binary data has its own C++ runtime file, and the stamp covers three texts (CODEGEN.md §7.4,
     §7.5, §7.5a; amends 436, 415's list).** `canon_runtime_bin.h` (standard headers only, stamp
     guard, bytes composed by shifts, CRC-32C slicing-by-8 from constexpr tables, bounded `Cursor`,
     head and chunk checks in BINARY.md §6's order, E8154's helper templates and `canon::bin::Fail`,
     whole-file read) is written in `data` mode; `canon_runtime_json.h` in `types` mode only,
     without `ParseDataFile`; the stamp hashes `canon_runtime.h`, `canon_runtime_json.h` and
     `canon_runtime_bin.h` in that order. Reason: data mode leaves nlohmann (a data emit's reader TU
     compiles in 2.1-3.3 CPU-s against 11-16 s), and one stamp must still name every copy one
     compiler writes. Slicing-by-8 checks 1.8-2.6 GB/s against 0.4-0.5 for one table, identical on
     every input.

627. **A Go `data` reader builds the whole value at open and keeps none of its bytes (CODEGEN.md
     §2.11, §5.9, §5.11; BINARY.md §6.4; follows 618, 634, 636, 401; extends 435).** `Load<V>(path)`
     refuses a file over 2^30 bytes before reading it; `Open<V>(b)` and `Load<V>` read the head,
     then each chunk in ascending order, every row of a chunk checked and built before the next,
     rows preallocated only when the bytes after the head can hold them; the container is then never
     written, so concurrent readers need nothing, no getter fails, and every refusal is an `E8154`
     error at open. Strings, ids and the key order are copies; Go never imports `unsafe` and reads
     multi-byte values through `binary.LittleEndian` only. Refs into the value or its snapshot are
     checked and resolved while reading, through the key column; `Find` binary-searches the copied
     order; repeated keys are found by sorting; a file of `n` bytes allocates at most
     `n × <V>AllocPerByte`, a constant of the value's type (637). The binary reader `bin<T>` is cut
     into `bin<T>_<N>` parts and another package's class is read by `bin_<pkg>_<T>`, exempt like
     `decode_<pkg>_<T>` (435). Reason (real `items`, 7,696 rows × 90 fields): open plus every field
     costs 3.1 ms CPU against 644 ms for the JSON decoder, 33,778 mallocs against 6.29 M, 566 B kept
     per row against 1,304; a lazy reader reads its first row in 0.23 ms but would turn a refinement
     narrowed under an unchanged `$schema` (FINGERPRINT.md §5) into a getter panic, and would need
     container pointers for refs across chunks.

628. **Go records keep optional presence in bits and their members in alignment order, in every mode
     (CODEGEN.md §6.1; extends 4, 14).** An optional field or precomputed result read as `(T, bool)`
     holds its value and one bit of `present_bits` (fields, then results, in declaration order);
     members are grouped by alignment (8, 4, 2, 1 bytes), declaration order within a group. Getters,
     hooks and every signature are unchanged. Reason: `Item` falls from 696 to 448 bytes (1,032
     today in `types` mode) and bytes kept per row from 814 to 566, which is what 642's B6 needs (Go
     ≤ 0.5 × canon 0.4.0's layout, adjudication R22); one layout for every mode keeps one storage
     path in the generator and makes copies of different modes (612) alike.

629. **The Go binary reader is `rt/bin.go`, written by `data` emits only (CODEGEN.md §2.3, §6.3;
     follows 415).** It is an embedded text whose contract the spec fixes; `rt.go` loses the JSON
     data file reader (`ReadDataFile`, `ParseDataFile` and their helpers) and keeps what `types`
     decoders call; `bin.go` has its own file error and uses no name `rt.go` declares. Reason: about
     20 KB per copy where data mode needs it, none in the baked and types copies (220 in Sovereign),
     which never read binary.

630. **The generated Go reader and `binwire` cannot drift (IMPLEMENTATION-PLAN §7; follows 604,
     634).** The generator takes each record's bit allocation and field order from `binwire.PlanOf`;
     a test pins `rt/bin.go`'s constants to `binwire`'s; the templates the generator writes are
     `diag`'s `E8154` templates, checked by a test; every example and a generated corpus are read
     through the public getters and compared with `binwire`'s verdicts, byte for byte. Reason:
     readers written apart agree only if one plan and one oracle bind them.

631. **A TypeScript decoder finds an enum member in constant time (CODEGEN.md §8.1; extends 433).**
     The runtime's member and code lookups build one `Set` or `Map` per enum on first use, cached in
     a module-level `/*#__PURE__*/` `WeakMap`, and no longer search the members list. Reason:
     decoding Resource's `textClient.json` (13,353 keys of a 12,316-member enum) took 3.1 s,
     quadratic in the enum's size; with the index it takes 17 ms, and Go and C++ already
     binary-search.

632. **TypeScript reads binary data through `open<V>` over bytes its caller fetches (CODEGEN.md
     §8.1, §8.3, §5.9; BINARY.md §6.4; ERRORS.md E8154; follows 618, 634; amends 278).**
     `open<V>(bytes)` takes a prefix of a file from offset 0, a multiple of 8 bytes and at least its
     head, and returns a `CanonData<K, T>`, a `CanonTable<K, T>` with chunk operations (`indexOf`,
     `chunkOf`, `rangeOf`, `attached`, `attach`, `load`), or the record of a record file. Generated
     code does no I/O: `load(fetchRange, keys?)` and `canonFetchHead(fetchRange)` only call the
     caller's `CanonFetchRange(start, end, chunk)`; the head is one request of its first 65,536
     bytes, and a second only when it is longer. A read needing a chunk not held throws, naming the
     chunk and its byte range; bytes that are not that chunk throw; every refusal is an `E8154`
     text, five of them TypeScript's alone. Data mode writes no JSON decoder. Reason: on `items`
     (7,696 rows), one row costs the head and one 27 KB chunk in 1.15 ms and the module 57 KB
     against the baked module's 15.9 MB; a fetch hook alone forbids caller transport, `attach` alone
     makes every caller do range arithmetic, and an async opener puts a Promise where baked code has
     a value.

633. **A TypeScript data reader builds a chunk's rows when it checks the chunk, and keeps them
     (CODEGEN.md §8.3; applies 401; extends 433).** Rows are frozen plain objects of the baked row
     type, so `find(k) === at(i)` and code written against a baked copy compiles against a data
     copy; there are no Proxy or getter views and no async iteration; `all` on a partial table
     throws. Integers are composed by shifts, floats read through `DataView` little-endian, strings
     decoded by a fatal `TextDecoder` keeping a leading U+FEFF, never by `+=` per byte; repeated
     keys are found by sorting. Reason: one pass checks and builds (9.3 ms for every row of `items`,
     0.24 of `JSON.parse` plus `decode`); a getter view loses its fields to `{...row}` and
     `JSON.stringify` silently; per-byte string building doubled the kept heap (2,013 against 1,008
     B per row).

634. **Binary readers give one verdict (BINARY.md §6; CONFORMANCE.md §9; ERRORS.md E8154; extends
     604, 618).** Each reader's verdict (the generated Go, C++ and TypeScript readers' and
     `canon decode`'s) equals the reference decoder's, `binwire.Verdict`, in its mode (TypeScript's
     per BINARY.md §6.4) with its held set (§6.3); for the same mode and the same held set, readers
     accept the same files with the same values and refuse the rest with the same first failure.
     BINARY.md §6 orders every rule (the head, each section's fit before its content, each chunk,
     each row in decode order, each item's bytes then form then range, a record's bit area whole
     before its body, a refinement right after its value, a row's key or code field right after the
     row). A lazy reader reports each attached chunk's first failure. Reason: P1's order left the
     head partial; 608 of 20,734 mutants and 2,377 of 49,150 three-fault ones got different first
     errors in three prototype readers, none after the order (ADR-0028 §9; 0 read or dump
     differences in 2,942 accepted files, real Sovereign files included).
     [amended by 774]

635. **A binary refusal's text is an E8154 template, rendered alike everywhere (ERRORS.md §1.6,
     §2.1, §2.2, E8154; BINARY.md §6.5; follows 27, 49, 415).** `{file}: byte {offset}: …`, a static
     site for semantic rules, the way out at the end; `file` is the `Load` path, `<v>.cbin` for
     `Open` from bytes, the display path in `canon decode`. binwire and the generators take the
     templates from diag; the runtime helpers hold the variants without a site as literals that
     `diaggen -runtime` checks against E8154 and across targets, TypeScript's also the five a
     TypeScript reader alone meets. Reason: run-time paths cost every target a per-level unwind for
     failures whose way out is a rebuild, and English passed as a Text argument breaks ERRORS.md
     §1.3.

636. **A binary reader takes a dependent value's arm from its tag (BINARY.md §4.11; CODEGEN.md §5.6,
     §5.13; FINGERPRINT.md §3; amends 350; extends 606).** It refuses a tag that disagrees with a
     discriminant read inside the same record and consults no key-to-branch table; only types-mode
     decoders keep 350's tables, regenerated with their sources. Reason: on canon 0.4.0 a data
     loader given a rebuilt file whose referenced entry changed its discriminant read the wrong arm
     silently in Go, C++ and TypeScript (the fingerprint leaves that data out, FINGERPRINT.md §3);
     refusing instead would make every such data change a recompile, against data mode's promise.

637. **A binary reader's memory and time follow the bytes it reads (BINARY.md §7; extends 607).** A
     reader never allocates from a claimed count before checking that the count fits the bytes left
     (times 8 only for a list or keyed list of Bool or optional elements); for a file of n bytes it
     allocates at most n × S, S a constant of the value's type that its generator computes and
     names: 8 times the largest in-memory size of an element the format writes in one bit (an absent
     optional element or a Bool), or the largest in-memory size of a one-byte element, whichever is
     larger. Repeated keys are found in O(n log n), never by an unseeded hash. Each target's test,
     after a warm-up open of a valid file, bounds allocated bytes (TypeScript through a heap cap),
     never RSS, on the hostile files and on none8x. Reason: a 1 MB head claiming 16,777,215 rows
     made the prototype allocate 268 MB while its RSS stayed at 18 MB; a universal bytes-per-byte
     number would be a guess, while S follows from the type.

638. **A differential of four binary readers gates every release (IMPLEMENTATION-PLAN.md §7.7 item
     6; CONFORMANCE.md §9).** Deterministic structure-aware mutants (checksums recomputed), a
     directed hostile file per E8154 variant and per tie of BINARY.md §6, generated programs and the
     coverage-guided corpora of libFuzzer and Go's fuzzer go through binwire.Verdict and the
     generated readers' drivers, verdict by verdict; a run whose corpus misses a variant as a first
     failure fails, and a binwire with one check removed must disagree with a driver, or, for a
     check no generated reader meets, with the reviewed verdict file. Reason: with one check knocked
     out of a reader, random mutants never exposed the Bool-byte and nesting rules and exposed the
     absent-Bool rule once in 20,734.
     [amended by 775]

639. **BINARY.md §11's vectors are a test project with a verdict file (CONFORMANCE.md §9.3).**
     internal/binwire/testdata/vectors: §11's source, compiler-written .cbin goldens checked against
     §11's SHA-256, a generated hostile/ set and expected/verdicts.txt, which any implementation
     reads to check itself. Reason: a package's name is its directory's path (E2006), so §11's
     packages `vec`, `flow` and `coded` cannot live inside the examples project without changing
     every vector's bytes.

640. **The formula fuzzer reaches four owed gaps (IMPLEMENTATION-PLAN.md §7.7 item 5; extends
     546).** Productions for a ranged Float32 refinement at a branch result, a call argument and a
     ?? operand; computed lookup keys at the domain edges; unclamped arguments at 1 call site in 16;
     and a counted coverage row for the C++ exclusion of precomputed-method readers. Reason: v0.4
     run notes (ADR-0028 §12, rows 61, 82, 99, 100).

641. **The binary data form is accepted by one example read alike in three targets
     (IMPLEMENTATION-PLAN §7.9; follows 401).** `examples/features/binary` holds every type the
     encoding covers, a keyed list of at least three chunks, a copy choosing its own mode,
     id-indexed access and generated hostile files. In `make check`, `canon decode` of each binary
     golden equals its `emit json` golden byte for byte; the generated Go, C++ (every toolchain row,
     with sanitizers for the hostile files) and TypeScript readers give the reference decoder's
     verdict, in their mode and with their held set (BINARY.md §6.3, §6.4), on every golden, hostile
     file and mutant; they return one address for one row however often it is read and after other
     rows are read (401); and in TypeScript one row by id fetches the head, in one request when it
     is at most 64 KiB, and exactly one chunk. Reason: a format proven only by the compiler's own
     decoder can still be misread by a generated one; Sovereign uses no `data` mode, so nothing else
     exercises it.

642. **Binary data must beat JSON by stated ratios at 1x, 10x and 100x of a table shaped like the
     largest real one (IMPLEMENTATION-PLAN §7.6; a release gate, unlike `bench-scale`, which
     reports).** `make bench-binary` compares each target's generated binary reader with the
     `types`-mode decoder of the same value's JSON text, in one run, CPU time, minimum of 5, and
     fails when the file passes 0.10 of the JSON text (B1); opening and reading every field passes
     0.10 of the JSON parse in C++ and Go, or in TypeScript 0.10 of `parse<V>` or 0.5 of
     `JSON.parse` plus `decode<V>` (B2); one row by id passes, in TypeScript, 5 ms at 1x or at 100x
     1.5 times 100 opens at 1x plus one row at 1x, both warm, and in C++ and Go, opening the file in
     memory plus one row passes 0.02 of the JSON parse (B3); C++ `operator new` calls or Go mallocs
     pass 0.05 of the parse's (B4); peak memory growth passes 0.25 of the parse's in C++ and Go, 0.6
     in TypeScript (B5); the bytes the binary reader keeps per row pass, in C++ and Go, 1.05 times
     what the same run's `types` decoder keeps for its rows (rows only: the head's ids and order are
     not counted), or 0.75 (C++) and 0.5 (Go) of canon 0.4.0's per-row figure on the bench table,
     two constants measured once with the released 0.4.0, and in TypeScript 0.5 of `JSON.parse` plus
     `decode<V>`, counting the file and the JSON text the JSON rows retain (B6); 100x costs over 12
     times 10x in CPU or memory, or exceeds 3 GB (B7); or `canon build` with `emit bin` costs over
     1.25 times the CPU or 1.10 times the peak memory of the same build with `emit json`, or the
     binary emit over 1.5 times the JSON emit of the same values (B8). Reason: on Resource's
     `propItem` the JSON parses cost 294 ms (C++), 644 ms to 1.7 s (Go, across runs; 644 ms in the
     run that measured the binary reader) and 0.73 s (TypeScript), 1.45 M allocations and 138 MB of
     transient memory, against 2.0, 3.1 and 15.3 ms for the prototype binary readers; a speed
     feature without a number is not done. C++ and Go read a file whole, so their one-row bound is a
     ratio; the head check is O(rows) in every target, so TypeScript's 100x bound scales with the
     open; v0.5 gives `types` mode the binary reader's record layout, so the layout gain is held
     against 0.4.0's fixed figure; C++ keeps `std::string`, so its bound there is 0.75; V8's heap
     slack sets TypeScript's memory bound.
     [amended by 776 and 794]

643. **A release proves binary equals JSON on the real project (extends 394).**
     `make realdata-binary` applies the orchestrator's `BIN_PATCH` (the largest values moved from
     `@text` plus `types` to `data` mode, written by `emit bin` and `emit json`, the text files
     kept), then requires no new finding, unchanged `@text` outputs, `canon decode` of every binary
     file equal to its `emit json` file byte for byte, every row of every file read by the Go, C++
     and TypeScript readers as the reference decoder reads it, 100 mutants per file on which each
     reader's verdict equals `binwire.Verdict` in its mode (TypeScript's per BINARY.md §6.4) with
     its held set (§6.3), and 642's ratios on each value. Reason: Sovereign has no `data`-mode emit,
     so no consumer would otherwise exercise the form before it ships.
     [amended by 777]

644. **A package-level export fn returns its declared result type whatever its class (CODEGEN.md
     §5.10; follows 524, 529, 530).** A translated package-level fn whose result is a sized integer,
     a `Duration` or an optional of either has a public function apart from its pure one: it takes
     the pure parameter types (`int64`, milliseconds), as a lookup's integer parameters do (530),
     and returns its result as a getter of the type does (Go `uint8`, `time.Duration`; C++
     `uint8_t`, `std::chrono::milliseconds`), converted after the exit check. TypeScript is
     unchanged. Three differences between a lookup and a translation stay, documented: C++
     `constexpr`, a C++ `String` result (`std::string_view` against `std::string`), and a Go `ref`
     result (the row against the key). Reason: ADR-0027 §24: a function whose domain grew past 8,192
     cells changed its Go and C++ result types, and adding a record parameter changed them too;
     Sovereign's 17 translated functions return none of these types, so no consumer changes.

645. **A refused read names its own way out (CONFORMANCE.md §2.1, §2.3; ERRORS.md E9001; follows
     305, 571).** A read whose CONFORMANCE §2.3 name a local or a parameter already takes is `E9001`
     `name`, which names the clash and says to rename the local or the parameter; one whose name
     another read takes is `E9001` `readName`, which names both reads and says to rename one of the
     fields they read; a method call on an element read by key is `E9001` `keyMethod`, whose way out
     is the entry's record as a parameter; and the uses of a parameter that `E9006` refuses report
     nothing more, the `E9006` being the function's finding. Reason: ADR-0027 §5 gap 3 and §24:
     `let heal = …; min(self.heal, heal)` was told that `self.heal` is "outside the portable
     subset", a list, map or ref parameter added a second finding per use naming a way out that
     contradicted `E9006`'s, and `items[k].sellPrice()` with a `String` key was told to compute it
     over finite parameters.

646. **A `Bool` and a table `ref` interpolate in translated templates (CONFORMANCE.md §2.2, §3;
     STDLIB.md §9.1; extends 539).** A translated template writes a `Bool` as `true` or `false` and
     a `ref` into a table as its key, the evaluator's text: Go `strconv.FormatBool` and the id's
     `String()`, C++ a literal choice and `ToWire`, TypeScript `String(b)` and the id. A `ref` into
     a keyed list or a `local let` table stays `E9001`. Reason: ADR-0027 §10 gap 9 and §24: both
     texts are fixed by STDLIB §9.1 and portable by construction, and their refusal said they were
     outside the portable subset.
     Note (v0.5 run, IR-TPLKINDS): the ref's text follows the id type of the table it names
     (CODEGEN.md §5.3): a `string` id is its own text (Go `string(r)`, C++ the string); only a ref
     with an id type (a public table `let`, not local, keyed, a let path, a table field or a
     `load.defines` table) interpolates, the others staying `E9001`.

647. **A Go `*rt.EvalError` is recognised across output directories by its method (CODEGEN.md §6.3;
     follows 19, 547).** `EvalError` has `CanonEvalCode() string`, its code; the type stays one per
     output directory, and `interface{ CanonEvalCode() string }` matches the panic of any
     directory's translated function. Reason: ADR-0027 §24: a consumer recovering an error from
     another directory's function missed it silently, the Go twin of what 547 fixed in TypeScript;
     an error type a later runtime adds carries the same method.

648. **A dependent field whose driver path passes a ref takes its type from `Evaluate` (VIEWMODEL.md
     J13, J14; API.md §11; closes 411's open item).** The view model writes such a driver as any
     other (`{"field": f, "path": [g, …]}`) and holds no entry's fields, so the studio does not
     resolve it from the view model: `Evaluate`'s `types` gives the field's type for the value and
     its draft. No view-model member is added. Reason: 411 left J13/J14 through a ref open as a
     view-model format choice; Resource's `ExpReward.param: EventParamValue(eventType.shape)?` is
     that shape, and `Evaluate` already resolves it (probe), while a precomputed table would
     duplicate every referenced entry's discriminant in the view model and go stale under a draft.

649. **A renamed entry's file goes where its template places the entry the rename leaves (API.md
     E11, §10.1, E22; follows 256, 310, 570).** When E11 renames an entry's or a keyed-list
     element's `@files` file, the new path is the template expanded on the item as the rename leaves
     it: its new key, the references the rename rewrites in its fields and defaults, and the code it
     rewrites in the methods the template names; the edit expands it on the state the rename's edits
     produce, after they are made, and a template whose only segments are `{id}` is expanded on the
     key at once. The old path is still judged on the item before the rename. Other entries whose
     templates read a rewritten reference keep their files (256, 570; `W0006` reports them). Reason:
     v0.5 research: with `@files("entries/{parent}/{id}.canon")` and
     `entry nodes.root { parent: root }`, renaming `root` to `top` wrote `entries/root/top.canon`,
     which the template places at `entries/top/top.canon`, and the rename's Undo left
     `entry nodes.root` in `top.canon`; a method segment reading the ref did the same.

650. **Entry-file placement is judged on the value without layers (API.md L7, E11; follows 256, 494,
     570).** A `Rename` under active layers places its file by the value without them, as its ref
     scan reads it (494), and `canon lint` with an active layer does not report `W0006`, which a run
     without layers judges. Reason: v0.5 research: with a layer changing the field a template reads,
     `canon lint --layer` reported the base-placed file off its path, at a path no edit uses;
     ADR-0027 §24 recorded the rename as placing by the layered value, which probes on 0.4.0 refute.

651. **The known limits v0.5 keeps, without a version (DECISIONS 494, 509, 513, 552, 553;
     EVALUATION.md §4.1; API.md B5; WIRE.md §10).** An invalid value shared through distinct record
     instances is verified once per instance, a `where` leaf runs once per path and an invalid leaf
     reports once per path, so such trees stay exponential; a value-size cap is Louis's call (195).
     A `var` read by a function call is copied whole at its next element assignment, so growing it
     around such calls is quadratic in time, never in steps. `canon test`'s static block is
     `canon check`'s warnings: a header's `W7101` counts check's prefixes, and past the findings
     limit it keeps the first of what each run kept, with exact counts; its manifest lists the test
     run's reads until the on-disk cache's unit makes it the union. A shared list, map or pair
     verified only inside a precomputed result's or a kept literal's walk is not reused by 577 or
     654, so a chain of dependent maps checked only through such a walk stays exponential. Under
     stacked layers, when an earlier layer replaced an ancestor or the entry, a later layer's key
     segment is judged against the source before any layer, and such a `Rename` is refused by the
     re-check with nothing written. Each returns on its trigger: a real or fuzzed input over 10 s or
     1 GB of `check`; a real site over 5 s of `check` CPU; a real or fuzzed input over 10 s or 1 GB
     of `check` from a chain verified only in a precomputed result's or kept literal's walk; the two
     test runs merging; a stacked-layer rename a consumer needs. Amends 494's and 513's dated "Known
     limit, v0.3/v0.4", and 509's "Known limit, queued (VERIFY-SHAREDFOUND)", to these words.
     Reason: v0.4 left these limits in ADR prose and logs only, and two promised notes were never
     written (ADR-0028, the §24 sweep).

652. **A rename never retargets a read under any declared layer, active or not (API.md E12, E17a,
     E18; amends 506; follows 463, 489, 494, 561, 574).** 506's refusal of a key token whose base
     reading reaches the target while a layered reading does not is judged in every world the
     re-check judges: the session's, and the session's stack with each inactive declared layer last,
     for every layer amending a let the token's reading passes through (the target's root let, the
     token's, or a let of 489's history). The refusal is `computed` and its `Detail` names the
     layer; `Layer` stays empty (W10). These analyses join E17a's list and judge tokens only; the
     ref scan and the file's placement stay on the edit's own analysis (494). Reason: v0.4 run
     (log-2026-11-15 EDIT-REFSBASE round 3; reproduced on 0.4.0): renaming `x` to `z` with `dev`
     inactive turned `hasKey("x")` under `dev` from false to true with no finding.

653. **A translated `match` on `Bool` or `Bool?` writes each arm once (CODEGEN.md §5.10; amends
     520's "a `match` on an optional tests presence first"; follows 525).** An arm covering every
     value of the scrutinee is written with no test, the scrutinee still evaluated once; on an
     optional `Bool`, an arm that covers `none` and one of `true`, `false` (by `_` or by naming
     both) is the single branch of an `if` whose condition joins presence and value, the value read
     only when present; an arm covering `true` and `false` is the branch the presence test alone
     leaves; three distinct arms test presence first, as before. Results, error codes and
     conformance vectors are unchanged. Reason: v0.4 run (log-2026-11-15, queued and never built)
     and v0.5 research: one `_` arm was placed in both branches, so a nest of matches doubled the
     generated text per level: a `Bool` nest wrote 57 MB of Go at depth 20 and its build was
     OOM-killed at depth 22 under 3 GB; an optional-`Bool` nest took 67 s and 2.18 GB to build in Go
     at depth 20 and wrote 18 MB of C++ at depth 16.

654. **Stage B reuses a shared visit that charged type-function steps by charging them at once, at a
     closed type (EVALUATION.md §5, §12.1; amends 509, 577).** A declared type is closed when each
     type application in it sits under a dependent map binder the type binds or inside a type
     function's result, reads only such binders or that function's parameters, and no part is a
     record, case, table or ref type, no keyed list, function type or dependent union, and no type
     function it applies is recursive: a visit at it evaluates every application in an environment
     it binds itself and reads nothing of the one it starts in. A list, map or pair visit at a
     closed type that charged steps, moved no other step, found nothing (a ref's target looked up is
     not a finding here) and was not stopped, outside a precomputed result's or kept literal's walk,
     stands for a later visit of the same value, declared type and scope but environment, when no
     value was marked invalid since: its steps are charged at once, in one charge, when they stay
     strictly below the budget left, it counts as having read the environment and charged its
     applications, and the dependent map entries it judged are judged again; otherwise the visit is
     made, so step counts and where `E4401` lands never change. The reused converted value is the
     first visit's, shared as 577's. 577's own memo is unchanged. Reason: v0.4.0 `canon check` of
     nested dependent maps sharing a chain cost 2^depth (d18: 5–15 s, 1.6 GB; out of memory before
     `E4401`); prototype P12: flat to d22 (0.04 s, 24 MB), 0 differences in 11,820 differential
     runs, budget sweeps included. [amended in the v0.5 run (log-2026-12-05): closed is EVALUATION.md
     §5's allow-list; a part a visit skipped because a visit that found something stands for it is
     a finding, so such a visit is never reused]

655. **A baked C++ emit cannot carry a define record or table (CODEGEN.md §4.4; amends 180, 194).**
     Reason: `canon check` accepted `let defs: table Define` under `emit cpp { mode: baked }`, and
     `canon build` stopped on malformed IR (37).

656. **A literal compared with a ref is a key (TYPES.md §7.5; amends 495's comparison sentence;
     follows 334, 496).** In `==` and `!=`, a string or integer literal operand beside a `ref C` or
     `ref C?` operand is checked against `ref C` as a key, in either operand order; any other
     operand that is no ref stays `E3002` in either order. Reason: 496 prints a word key as a string
     where a name of that word is in scope, and 495 then refused that string in a comparison, so
     renaming an entry to `max` with `one == k` in the package was refused with no spelling left
     (305).

657. **`a ?? none` is `T?` without an expected type too (TYPES.md §5.1, §5.7; follows the
     CHECK-COALNONE ruling of log-2026-11-23).** Without an expected type, `b` is checked against
     `T`, and `none` or an operand of type `T?` is accepted and makes the whole `T?`. Reason:
     `let x = a ?? none` was `E3403` while §5.7's table types it `T?`. [note, v0.5 run:
     TYPES.md has no §5.7; the `??` table is §6.5, the operator row §7.1] [amended by 704]

658. **W0008 offers `@cpp(defines:)` only where the declaration can take it (API.md L9; ERRORS.md
     W0008; follows 305).** An enum, a constant whose type has a C++ literal, or the `let` of a
     coded stable table is offered `@cpp(defines:)`; any other declaration is offered `@cpp(name:)`
     alone (`renameOnly`). Reason: for a list constant the advice led to `E8012`.

659. **A language version is written one way (GRAMMAR.md §7.1; ERRORS.md E1010; follows 305, 319,
     568).** `"0.02"` and `"00.2"` are `E1010`, whose message names the form without leading zeros
     (`"0.2"`). `"0.0"` is no version. Reason: v0.4 run (LANG-02, log-2026-11-30): GRAMMAR's pattern
     accepted leading zeros, so `"0.02"` read as 0.2, and `"0.0"` was reported as a newer version.

660. **Each repeat of an emit option is its own `E8009` `optionTwice` (CODEGEN.md §2.1; ERRORS.md
     E8009; follows 565).** The first occurrence of an option in an emit is kept and its repeats are
     not read. Every occurrence after the first is one `E8009` `optionTwice`, at that occurrence, so
     an option given three times gets two findings, as `project.canon` reports every repeated key
     with `E1005`. Reason: v0.4 run (CHECK-EMITOPTTWICE, log-2026-11-23): 565 and CODEGEN §2.1 ("at
     the second") said nothing of a third occurrence.

661. **A field typed by a type function that is no `match` stands for its expansion in a let path
     (TYPES.md §10.2, §11.4; amends 567).** In a `ref` target path `v.f….g`, a field whose type is a
     type function whose body is no `match` is read as its expansion, as an alias is and as a key
     read already reads it: with `type SA(k) = Sub(k)`, `ref h.sa.subs` is accepted and targets the
     collection `h.sa.subs` holds. A finding on a ref path names the step's static view (`demo.HB`,
     not `demo.Bag`), for a plain alias too, as an expression read does. Reason: v0.4 run
     (CHECK-REFAPPLIED, log-2026-11-15, entry of 2026-11-16 12:38; log-2026-11-22): `ref h.sa.subs`
     was `E3504` while `h.sa.subs.keys()` typed `[ref h.sa.subs]`, the gap 567 exists to close; two
     of the three shapes failed in 0.3 too.

662. **In generated C++, a `match` arm ends in `break;` unless its written code cannot complete, and
     a translated body's local is renamed when its name meets one the code writes (CODEGEN.md §3.4,
     §5.10; follows 520, 521).** A C++ `case` body is closed by `break;` unless the C++ written for
     it ends in `return`, `continue` or `goto` on every path. This is judged on the code written,
     not on the Canon arm, so a nested `match` without `_` inside a loop completes after its `E8304`
     and gets `break;`. A local, or a loop variable, is a fresh `t<N>` when its initializer reads
     its own name, when the name is one the function's body writes unqualified, or when it is a plan
     name a body can write (a type, a table's id enum, an enum or kind enum, an enumerator, a helper
     such as `ToName`, a function, a constant, a `<cstdint>` type). One rule covers the loop
     variable and every local. Reason: v0.4 run (CPP-CONTROL, log-2026-11-15, entries of 2026-11-16
     10:47, 11:43, 13:11): valid source gave C++ that fell through into the next case
     (`ir.Terminates` is not C++'s "can complete"); the loop variable skipped the rename rule; a
     local named like a type, helper, id enum or `<cstdint>` name the body uses did not compile (the
     `let` case since 0.3); and `const int64_t total = total + 1` read itself.

663. **No valid Canon generates TypeScript that `tsc` refuses (CODEGEN.md §5.10, §9; follows 320,
     520, 521, 522).** Where TypeScript's control-flow narrowing would refuse code Canon accepts,
     the generator writes the smallest general form that passes. An operand of `===` or `!==` is
     written `(x as T)`, and a `switch` subject `x as T`, T being the value's declared TypeScript
     type, unless TypeScript already types it as T. A literal operand stays bare unless the other
     operand is a literal too; the left one is then widened. A literal `switch` subject, and the
     subject of a variant test, are always widened. A `var` is `let x: T = v;`. A local whose name
     an input, an enclosing local, or a module-level name the body can reference already takes is
     renamed `$<N><name>`, since a TypeScript declaration hides the outer name in its whole block,
     its own initializer included. Only a literal `for` bound is inlined; any other bound is read
     once into a local, as a `var` bound may change in the body. Reason: v0.4 run (TS-CONTROL,
     log-2026-11-15, entries of 2026-11-16 10:00, 10:47, 11:28): `let a = 5; if a == 6` failed `tsc`
     with TS2367 on `main` since 0.3; a `match` on a name after an early-returning `match` on it, a
     `var` initialised from a literal then compared, and a literal compared with another literal
     failed too (93 TS2367 in the round-3 sweep before the fix); a local named like a package fn its
     initializer calls hit the temporal dead zone.

664. **The TypeScript-mode evaluation reads each entry path once and rereads it for free; its step
     count is not compared with the native one (CONFORMANCE.md §4, §6.5; amends the "eval round 2"
     ruling of log-2026-09-24).** The TS-mode evaluation of a vector reads each path of the receiver
     and of a structured parameter once, on entry, and charges it there, a value it first forces
     included; it rereads the path in the body for free. Where it completes it may spend more steps
     than the native evaluation (a path under a branch not taken) or fewer (a path reread in a
     loop). No vector depends on it: the native evaluation runs first, and a vector it cannot finish
     is `E9009`. Reason: v0.4 run (EVAL-STRUCT, log-2026-11-15, entries of 2026-11-16 11:11 and
     11:40): the 2026-09-24 ruling held both "rereads in the body are free" and "a TS vector never
     spends fewer steps than the native one", which cannot both hold once translated bodies loop
     (`for k in 0..10 { t += stats.atk }`: native 52, TS 34).

665. **A translated function's expected values are one sequence of named columns, and a read names
     its structured parameter by a 1-based position (CONFORMANCE.md §7.2; IMPLEMENTATION-PLAN §4.5;
     follows 527, 528).** `ir.ResultColumns` is the one sequence of a translated function's
     expected-value columns: every generator and `conform` walks it, and none rebuilds it. The names
     are built on the expected value's name `want`: a scalar result is `want`; an optional result
     puts its presence `wantOk` first, then `want` or its record's columns; a record result is
     `want1`, `want2`, … in sequence order, scalar fields depth first in declaration order, an
     optional sub-record's presence column numbered with the rest, before its fields; an optional
     scalar field is one column. The C++ list pool `k<Fn><Input>Pool` takes the stem of the
     function's vector table (a method carries its owner). `Read.Param` is the 1-based position in
     `Params` of the structured parameter a read is rooted at; zero reads `self`, through one method
     (`Read.Root`). Reason: v0.4 run (IR-SIG, log-2026-11-15, entries of 2026-11-16 11:24 and
     11:53): ADR-0027 fixed the column sequence, not its spelling, so each consumer would have
     spelled it alone; ADR §5.2's "−1 is self" made the zero value mean parameter 0, which about 30
     hand-built reads that omit the field would have read silently.

666. **A key read never narrows its key, and the key helpers' names are reserved
     (IMPLEMENTATION-PLAN §4.5; CODEGEN.md §3.4; ERRORS.md E8005; follows 305, 442, 531).** In a
     translated body's key read (`c[k]`, `c.get(k)`, `c.find(k)`, `c.hasKey(k)`, `c.contains(k)`,
     `k in c`), an integer key keeps its own type and is never converted to the key type. A key
     outside the key type matches no element: `c[k]` is `E4002`, `get` and `find` give `none`, and
     the has-forms give `false`, as the evaluator gives. Each helper name (`keyAt_`, `keyGet_` or
     `keyHas_`, then the value and the path fields, `_`-joined) is reserved by the Go, C++ and
     TypeScript plans against package names, locals and parameters: Go escapes a colliding local or
     parameter; in C++ and TypeScript, which cannot rename a parameter, a read or parameter spelled
     like a helper its body calls is `E8005` `derived`; every collision with a pure function's local
     or parameter is `derived` too, since no annotation renames a `let` or a parameter. Reason: v0.4
     run (LK-IR-KEY, log-2026-11-23): its review found helper names unreserved against locals and
     parameters and the key's conversion unstated; the evaluator matches no element for a key
     outside the key type.

667. **A C++ conformance test calls the function under test qualified, and a C++ key read of a type
     with no zero aborts (CONFORMANCE.md §2.4, §7.2; follows 593, 594).** The C++ conformance loop
     calls every function under test, lookup or translated, as `::<ns>::<fn>(…)`, never by its bare
     name. In a C++ key read whose key is absent, a value type with no zero (an empty enum) signals
     `E4002` and then, when the handler returns, aborts (`canon::KeyNotFound(); std::abort();`), as
     a lookup over an empty enum does. Reason: v0.4 run (LK-CPP, log-2026-11-23): a lookup (and,
     before the unit, a translated function) renamed by `@cpp(name:)` to `v`, `got` or `e` met the
     loop's own names and did not compile, and `c[k]` over an empty-enum value type stopped the
     build.

668. **A function's name never meets a name its Go or TypeScript conformance test binds
     (CONFORMANCE.md §7.2; CODEGEN.md §5.10; follows 667).** TypeScript: a function under test whose
     name the conformance file declares (`got`, `gotCode`, `want`, `want<N>`, `code`, `vectors`,
     `test`, `assert`, `canonCatch`) is imported `name as name$` and called by the alias. Go: the
     split pure function of a method or of a function with a structured parameter
     (`goLowerFirst(name)`) is escaped with `_` also when it equals a name the Go test binds around
     its call: `v`, `vectors`, `got`, `code`, `t`, `testing`. Reason: v0.4 run (TS-RENAMED,
     GO-PURENAMES, log-2026-11-23): `@ts(name:)` to one of those names broke the conformance file
     (TS2300, TS2440, TS7022, TS2349), and `@go(name: "V")`, `"T"`, `"Vectors"` or `"Testing"`
     passed check and build and then failed vet.

669. **Converting a list to another element type is `E9001` `list`; the key of `in` may be an `if`,
     `match` or `??` (CONFORMANCE.md §2.2; ERRORS.md E9001; follows 526, 531).** In a translated
     body, a list value that meets a type of another element type is `E9001` `list`, at that point,
     wherever it meets it: a call argument, an `if`, `match` or `??` branch, a `let` or `var` with a
     written type, an assignment. It is judged by the generated element type: the same scalar type,
     width and signedness, or the same enum; the element's range and the list's count may differ,
     since the callee checks them on entry. A list return is left to `E9004`. The way out is a `for`
     loop. The key of a key read is any expression of the key type, an `if`, `match` or `??` whose
     every branch gives a key included; `in` checks it as the optional key. Reason: v0.4 run
     (FUZZ-V04, IR-FUZZV04, log-2026-11-28): the formula fuzzer found a list argument of another
     element type that Go and C++ did not compile, the review found the same through branches and
     typed lets, and `(if …) in m` was wrongly `E9001`.

670. **Self-evident conditions: precomputed reads, checked self-assignments and written optionals
     (CODEGEN.md §5.10; CONFORMANCE.md §2.2; amends 602).** A precomputed method read of `self` or
     of a structured parameter is a plain read for 602's folds, since the pure function receives its
     stored value as a parameter: `self.pm1() and self.pm1()` folds. A self-assignment (a plain read
     assigned to itself, or an optional local, narrowed or not) is dropped only when it applies no
     check: its target has a written type its value was checked against when stored, or its type
     carries no check (`Int`, `Float`, `Float32`, `Bool`, `String`, an enum, a list). One that
     checks (a `Duration`, a sized integer, or a range refinement, one carried from the initializer
     included) is written as its check, which no tool refuses and which may signal; for an optional
     local, the check runs only where the value is present. A local with a written optional checked
     type (`var wo: Duration? = …`, `Int8?`) checks its value at declaration in every target, as an
     assignment already did. Reason: v0.4 release (fuzz-formulas seed 1, GEN-TAUTOLOGY-PM,
     log-2026-11-30): Go wrote `pm1 && pm1`, which vet refuses, because 602's text excluded such a
     read as a call; `v0 = v0` on a `Duration` local without a written type was dropped though the
     assignment applies the range check; and a written `Duration?` local was stored unchecked in Go,
     C++ and TypeScript while the evaluator signals `E3201`.

671. **A key in a finding prints by its key type, and the checker and the evaluator print one
     finding alike (ERRORS.md §1.3; STDLIB.md §9.1; follows 31, 456, 585).** A `Value` argument
     prints its canonical text with strings quoted (31). A key in a finding (a collection key, a
     ref's target, an amend segment, or a selector written as a word) prints by its key type: a
     `String` key or a table key quoted, an enum key as its member name, an integer as its decimal.
     A ref chain's key prints by its leaf (456). `E3101` and `E6002` take their key as a `Value`; a
     key inside a value path (`E3103`) or inside source text a message suggests (`E6001`) stays a
     `Name`, written as source; `E3322` prints by the map's key type. Reason: v0.4 run
     (DIAG-VALUEQUOTE, log-2026-11-28, log-2026-11-30): quoting followed whether a value was a
     string, not its key type, so check quoted enum keys, the evaluator printed `String` keys bare,
     check and eval disagreed on `E3102` and `E1913`, and ref-chain keys ending in an enum were
     quoted.

672. **What a `defines` emit is judged by, and what it turns off (CODEGEN.md §2.1, §2.2, §2.8,
     §2.10; EVALUATION.md §2.3; ERRORS.md E8004, E8009, E8014, E8019; amends 569; follows 275,
     529).** `E8009` `definesEmpty` judges what would be written: a `defines` emit of a package with
     no public enum carrying `@cpp(defines:)` and at least one member, and no public constant
     carrying it, is `definesEmpty`, at the target word, once per package, as `textEmpty` is. A
     `values` name in a `defines` emit is still recorded in the name index, unjudged (275). `E8004`
     `definesOnly` stands alone for its import: no `E8019` (`noIDEnum`, `foreignReaches`) and no
     `E8014` beside it. A `defines` emit is no data emit and translates nothing, so a package whose
     every emit is a `defines` emit (a `view` beside it included) gets no stage-E precompute and no
     `W8031`; that it gets no signature rule is 529's note of 2026-11-28 (`DECISIONS.md:6217-6219`).
     Reason: v0.4 run (CHECK-DEFINESMODE, log-2026-11-27; IR-CPPDEFINESONLY, log-2026-11-28): an
     annotated enum with no member wrote no header, so the generator would meet check-accepted input
     it refuses; 275 outranks 569's "not judged" for `values`; and a defines-only package got
     cascades and signature findings from rules about code it never writes.

673. **A `@files` method reads its stores' predicates and the keys it converts to refs; two segment
     types settled (GRAMMAR.md §8.4; ERRORS.md E1119; amends 570).** In a `@files` method, a value
     converted to a `ref` other than an entry named (`self`, a parameter, a local, a conditional, a
     call) reads that entry's key, which only `{id}` writes, whether the ref is returned, passed to
     a `ref` parameter or stored in a `ref` field: `filesRead`, at the conversion. The method also
     reads what the `where` predicates of the types its run stores into read: its result type, the
     types written in its body, the parameter types of the methods it calls, and the type each
     record, case, list or map literal it builds is given, written or from its context, through
     optionals, lists, maps, pairs, record fields, variant cases, aliases and a dependent type's
     branches; a `ref` stores a key and runs none of its target's predicates; such a read is named
     at its place in the predicate. A string-literal union is a segment type N2 writes, as its text;
     a dependent field's `Never` branch holds no value and is not judged; `filesField` lands at the
     last name of `{f.g}`. Reason: v0.4 run (FILES-CHECK, log-2026-11-27): a method read the entry's
     key through `selfRef` and `same(self)`; a `where` predicate on a result, local or parameter
     type read a `let`; and the predicates of a record or case literal built in the method were not
     walked.

674. **A C++ parameter or read named like an identifier generated code writes bare gets `_`; an
     override naming one is `E8011` `written` (CODEGEN.md §3.4; ERRORS.md E8005, E8011; follows
     600).** A parameter or read of a translated function or lookup whose C++ spelling is an
     identifier generated code writes bare (`int8_t` … `uint64_t`, `size_t`, `double`, `float`,
     `bool`, `ToName`, `ToWire`, `IsRetired`, `IsKnown`, `ToCode`) gets a `_` suffix, and so does
     one named like any package function's C++ name, or any translated method's pure name, called or
     not, so the signature stays the body's to change. A constant named like a written identifier is
     escaped the same way, from the same list. Two parameters, or a parameter and a read, whose
     spellings meet after these escapes are `E8005` `derived` (rename one in Canon), in every lookup
     and translated function, methods included, in every mode, never an internal error. A
     `@cpp(name:)` equal to such a written identifier is `E8011` `written`: refused, never escaped.
     Reason: v0.4 run (CPP-TYPENAMES, IR-OWED, CPP-OWED, log-2026-11-28): a parameter named like a
     type or a package fn the body calls passed check and gave C++ that does not compile
     (`p1(Helper: Int) { return helper(Helper) }` wrote `Helper(Helper)`).

675. **An example's Go conformance runs from a module with its own `go.mod` under `expected/`
     (IMPLEMENTATION-PLAN §7.1, §7.8; CONFORMANCE.md §7.1; follows 201, 545).** `goldens-vet` vets
     and tests every Go module under an example's `expected/` that holds a `go.mod`: `go vet`,
     `go test -race`, and again at `GOAMD64=v3` where the CPU has it. That `go.mod` is kept by hand,
     not written by the compiler, and `goldens-check` excepts it from `MANIFEST`. An example whose Go
     emit writes a conformance test keeps a `go.mod` in that output directory. Reason: v0.4 run
     (EX-GUIDE, log-2026-11-28): the review found Go conformance tests of `guide/legacyformula`,
     `features/math` and `features/lookup` that no `make check` target ran; a `go.mod` was added for
     each.

676. **`canonBig` is a predicate, and `Float32` of a bigint rounds once (CODEGEN.md §8.2; ERRORS.md
     §1.6, §2.1; EVALUATION.md §6.2; follows 320, 597).** In generated TypeScript, `canonBig(x)`
     answers whether a bigint fits `Int`; each `…Big` twin that checks a result calls it and signals
     with its own literal §1.6 text (`canonFail("E4101", "integer overflow in +")`), since ERRORS.md
     §2.1 refuses a variable message. `Float32(i)` inside a `@ts(bigint)` function is written, never
     refused: `canonF32OfBig` rounds the bigint to odd at 53 bits, which a number holds exactly,
     then once to the nearest binary32, so it is `Float32(i)`'s value everywhere, rounded once,
     never through binary64. Reason: v0.4 run (TS-BIG, log-2026-11-23): ADR-0027's
     `canonBig(x, message)` passed a variable message; `Math.fround(n)` throws on a bigint and
     `Math.fround(Number(n))` rounds twice (2^53+2^29+1), so `Float32(n)` in a bigint function had
     no exact form, and stopping the build on it would refuse valid source (320).

677. **`make check` runs every package under one 60-minute `go test` timeout and stamps each target
     (IMPLEMENTATION-PLAN §12.2; amends log-2026-11-16's "the Makefile's timeout is not raised").**
     One invocation keeps packages in parallel; a hung compile or run still fails within
     `internal/testkit/cxx`'s 5 minutes, a hung test within 60. Each prerequisite of `check` first
     prints `== <target> <UTC time>`. Reason: `internal/ir` and `internal/gen/cpp` compile and run
     generated C++ (482 and 2,158 compiler runs) and took 12-38 minutes of v0.4's gates; 7 of 94
     gates failed on the 30-minute limit with no failing test.

678. **A package's literals live where their kind says: generated text of two or more lines in
     embedded template files, text that varies by kind in tables beside the dispatch, failure texts
     in `errors.go`, tables in `tables.go`, and only names, one-line formats and numbers in
     `constants.go`.**
     - A multi-name constant line declares at most three names of one fact varying on one axis.
     - A full `constants.go` gets room by these moves, each proven by the goldens. Never by a second
       constants file the audit refuses, by packing unrelated names, by a non-failure constant in
       `errors.go`, or by escaping the audit (a literal-only spec in a mixed `var` block, a
       conversion around a literal, a hand-written `*.gen.go`).

     Reason: DECISIONS 25 places constants in `<pkg>/constants.go` and caps files at 500 lines, and
     the audit enforces both with an empty baseline. Seven packages' `constants.go` reached the cap
     at v0.2–v0.4 and v0.4 squeezed them by packing. A reader written template-first needs about a
     ninth of the constants of one written line by line (measured 3 against about 28). Extends 25,
     26 and 136.

679. **A comparison `expect` with an operand that is not a finite float writes neither operand
     (CLI.md §3.5, EVALUATION.md §10.3; ADR-0028 §12.10).** When either operand of a failing
     comparison is a float that is not finite at its width (a `Float32` overflow kept past `E3202`,
     TYPES.md §7.3), `canon test` writes neither the `expected:` nor the `got:` line; in JSON both
     texts are `""`. The overflow's finding shows where it was produced: a `got:` line of this
     expect, or its own line when produced before it. An operand nested in a composite is still
     written. Reason: v0.4 run (log-2026-11-15 l.1555; ADR-0028 §12.1 row 52): the detail lines
     printed `-+.Inf`, a text no Canon value has, beside the overflow already reported.
680. **Two copies of one emit may not use an imported package's copies that differ in mode or options
     (CODEGEN.md §2.1, §2.8; ERRORS.md E8004 `copyOptions`; follows 612).** With several emits of one
     code target per package (612), copies of one emit of P can resolve, under their roots, copies of
     an imported Q that differ in mode, values, Go `package`, C++ `namespace` or `open` (P `out:
     [srv, web]`, Q `baked` under srv and `data` under web, or a Go `package` written under one root
     only). A copy's generated code follows its imports' options, and stage E judges an emit's rules
     through its first copy, so such copies would differ in more than their import paths and a later
     one could reach the generators unjudged. They are `E8004` `copyOptions`, once per emit (its first
     such import, in import order), at its target word, naming the two roots and Q; a copy that uses
     no copy of Q, or is placed nowhere, is not compared; one emit of P per root is the way out.
     Reason: v0.5 run (IR-MULTIEMIT, log-2026-12-05): found while judging every emit per copy; its
     review reproduced the "malformed IR" crash through a non-first copy differing in `package`.

681. **A coded table's define names are read from its written entries (CODEGEN.md §7.9; ERRORS.md
     `E8012` `definesLoaded`; amends 619, keeps 403).** The defines of a coded table are its entry
     keys as its declaration and its package's entry files write them, read from the sources without
     evaluating the table, as every other foreign define is; `@cpp(defines:)` on a coded table whose
     entries a `load` gives is `E8012` `definesLoaded`, at the annotation. Reason: v0.5 run
     (IR-CODED review, log-2026-12-06): reading the keys from the table's value counted the defines
     only of packages the run loaded, so another package's `E8005` `foreignDefine` appeared or
     vanished with the selection, against 403; a loaded table's keys exist only once it is
     evaluated, and a define table whose names a data file moves is no stable C++ contract anyway.
     Since the read resolves no type, any `stable table` `let` with `@cpp(defines:)` and written
     entries counts for other packages, coded or not; an uncoded one is also its own package's
     `E8012` `definesTable`, whose way out clears both (IR-CODED review round 2).

682. **A type argument says which key and which path it reads (FINGERPRINT.md §4.2, §4.4-§7; BINARY.md
     §11; IMPLEMENTATION-PLAN §4.5; TYPES.md §11.5; amends 621, keeps 446).** In `canon-fp v2` the key
     of a dependent map is written `key(N)`, `N` the number of dependent maps between the argument and
     the map whose key it reads, counted out from the innermost one holding it (0: that map); a binder
     name is never written, so renaming one keeps the hash. An argument read down a path from a
     parameter or a key writes that wire path after its source (`param0["x"]`, `key(1)["x"]`); a
     field source writes its path as before, and an argument that is the parameter or key itself
     writes none. `ir.Source` carries the depth as `KeyDepth`. So v2 equals v1 with its first line
     changed only for a shape that reaches no coded table, reads no dependent map's key and reads no
     type argument down a path from a parameter. One wire shape may keep two texts where the path
     sits on the source in one and on the discriminant in the other (`U(e.x)` scrutinising `s.k`
     against `V(e)` scrutinising `e.x.k`): accepted, as the text follows the declarations. Reason:
     v0.5 run (BIN-ENCODE review, owed 72; IR-KEYBINDER, log-2026-12-07): two shapes that read
     different keys or paths shared one fingerprint (`T(e)` and `T(i)` in nested dependent maps;
     `U(e.x)` over `evs` and `U(e)` over `subs`), so a stale program could read a file of the other shape, and the binary
     encoder could not tell which key an argument reads.

683. **A dependent type's application writes every argument it gives (FINGERPRINT.md §3, §4.2, §4.4-§7; BINARY.md §11;
     amends 682).** In `canon-fp v2` a dependent type is `dep(<s0>,<s1>,…;param<d><path>,"<m1>"=T1,…)`: every argument
     of the application in parameter order, each a source as a parameterised record's bindings write it (`field…`,
     `param<i>…`, `key(N)…` with its path); after `;` the type function's own scope, where `param<i>` is its parameter
     `i` in every source: the scrutinee, `param<d>` the parameter it is rooted at followed by its wire path when
     non-empty, then the arms. So 682's sentence becomes: v2 equals v1 with its first line changed only for a shape
     that reaches no coded table, reads no dependent map's key, reads no type argument down a path from a parameter
     and applies no dependent type. A parameter's or a binder's name is never written, so renaming one keeps the
     hash. Reason: v0.5 run (IR-KEYBINDER review W2, owed 80; FP-DEPARGS, log-2026-12-07): `dep` wrote only the
     argument the discriminant is read from while an arm's `param<i>` reads the function's parameter i, so `F(e, i)`
     and `F(e, e)` in `{e in evs: {i in ins: …}}`, and `F(a, b)` and `F(a, a)` in `R(a, b)`, shared a fingerprint;
     the scrutinee names its parameter, or `F(x, y)` matching on `a.k` and `G(x, y)` matching on `b.k` with the same
     arms would share one too.

684. **A `types` Go or C++ emit cannot carry a define record or table either (CODEGEN.md §4.4; extends 655).** A
     type or value of a `types`-mode Go or C++ emit that contains a `Define` (a field, an element, a value of
     another package's record holding one) is `E8012`, as under a `baked` one: neither generator has a define
     form outside C++'s `defines` mode (569). Reason: v0.5 run (IR-DEFINESCPPBAKED review, log-2026-12-07): a
     `Define` field under a `types` cpp or go emit passed `canon check` and crashed `canon build` with "malformed
     IR"; check must report what build refuses (355).

685. **A type function's argument that reads `none` makes its value `Never` in binary too (TYPES.md §11.1, §11.6;
     FINGERPRINT.md §3, §4.2, §4.4-§6; BINARY.md §6.3, §8; ERRORS.md E8154; IMPLEMENTATION-PLAN §4.5; amends 307,
     683).** In `canon-fp v2` an application of a type function without a `match` that gives an argument that can read
     `none` (a path ending on an optional field) is `nn(<s0>,…;T)`: those arguments' sources in parameter order, the
     application's own before those of the application its expansion is, then its expansion `T`; an application
     whose arguments cannot read `none` keeps its expansion. `ir.TypeRef` gains `NoneArgs []*Source`. A binary reader
     refuses a present value of a type application, with or without a `match`, one of whose arguments reads `none`
     along a path that does not leave its record: `E8154` `noneArg`, judged before a dependent's tag. Reason: v0.5
     run (IR-TFNEXPAND review, owed 85; IR-TFNNONE, log-2026-12-07): `w: P(o)?` with `o: ref outs?` and
     `type P(k: Ko) = Int` had `w: Int?`'s fingerprint, and binwire accepted `{ w: 5 }` without `o`, which verify
     (`E3802` "= Never") and the JSON decoder refuse; binwire accepted `w: M(o)?` with a `match` too.

686. **The binary encoder resolves a discriminant through a `@reload` let or a let path too (BINARY.md §4.11;
     ERRORS.md E8019; amends 606).** `ir.Package.Entry` indexes every let a discriminant path crosses, `@reload` or
     not, and the table a let path names, from the build's settled values. `emit bin` refuses at stage E only a
     present dependent value whose discriminant path crosses a ref into a table field of an enclosing record:
     `E8019` `DependentEnclosingTable` at the value, way out a ref into a top-level let or an enum field of the same
     record. Reason: v0.5 run (IR-BINRELOAD review, owed 98, log-2026-12-08): 350 refused a `@reload` discriminant
     because a reload may add keys a key-to-branch table lacks, but a binary reader takes the arm from the tag (636)
     and consults no such table, so refusing it in binary had no reason left (305); an enclosing record's table
     field stays refused because its target differs per enclosing value and the index is per let.

687. **A record's fields walk that only bound its own arguments may be reused (EVALUATION.md §5; amends 509,
     577).** A record value whose own bound arguments bind every parameter its fields read, met again in one
     top-level entry at the same declared type, entry and retired entry, reuses its earlier fields walk when that
     walk found nothing (target lookups apart), skipped no part for a finding visit, converted nothing, stopped
     nowhere, read no key mark, left no ref unbound, moved no step counter and saw no value marked invalid since; the place's arguments are still compared with the instance's at every
     visit (`E3802`), and the reuse counts as the spending visit it stands for, so step counts and where `E4401`
     lands do not change. Reason: v0.5 run (EVAL-SHARESCALE, owed 108, log-2026-12-08): `canon check` was
     exponential in sharing depth on `record T(k: K) { l: T(k)?, r: T(k)? }` with no emit (2.67 s at depth 19),
     because 509 never reused a visit that bound arguments and 577 left records to the instance memo, which keeps
     only converted or charged walks; a differential over random sharing programs shows findings, budget
     thresholds and their texts unchanged.

688. **A Go or C++ data reader refuses a key missing from another package's keyed list it resolves (BINARY.md §6;
     CODEGEN.md §2.8, §5.9).** Where a getter of the generated code resolves a ref into another package's keyed list,
     the reader looks the key up in that list as it reads the ref, at `Open` and `Load`, and a key the list lacks is
     `E8154` `noEntry`, at the ref's first byte, naming the key's wire text. `binwire` and TypeScript, which resolve
     no such ref, accept the key; it is the one refusal a generated reader has that `binwire.Verdict` has not, with
     C++'s and Go's same check across a snapshot's values. Reason: v0.5 run (CPP-BINREAD review, log-2026-12-08;
     GO-BIN-READ, log-2026-12-13): "no getter fails" (§5.9), and a getter dereferenced null in C++ and panicked in Go
     on a file the reader had accepted.

689. **A ref whose chain ends at a held closed id names a member of it before its own file's key column (BINARY.md
     §6.3; ERRORS.md E8154).** A ref whose chain ends at a table whose closed id the reader holds (its `held` set),
     a ref into that table included, names a member of that id, else `E8154` `unknownValue` at the ref's first
     byte; only then does a ref into the file's own value name a key of its key column, else `noEntry`: the order
     a coded ref has already. The file's own value is never looked up in `held`. A key of the file's own list held
     as a closed id that names no member is compared, before its row is refused, as the wire text read. Every
     reader, `binwire.Verdict` included, judges so. Reason: v0.5 run (GO-BIN-READ round 3, log-2026-12-13; owed
     121, 124, 133): §6.3 named "a ref into a table", not a chain, so `binwire` and TypeScript read a key no member
     of the chain's leaf id has, which the Go and C++ readers refuse; a first ruling that looked an own-file ref
     up in its key column only made every reader hold a key that is no member of a closed id.

690. **A set presence bit of an optional `Never` field or stored result is refused (BINARY.md §4.5, §6.3).**
     `E8154` `neverPresent`, at the bit area's first byte, is judged in the whole-area check after `absentBit`:
     truncated, `bitSet`, `absentBit`, `neverPresent`, before any field, in `binwire.Verdict` and in every generated
     reader. owed 113.

691. **With no expected type, a join drops refinements for a literal too (TYPES.md §5.1, §6.4).**
     A numeric literal joined with a refined operand, `a ?? b` and the binding of a numeric built-in's arguments
     (item 572) take the type without its refinements, so the literal, a String pattern, a length and a `where` are
     not checked there. With an expected type every static check stays, and a list comparison's literal keeps the checks
     of item 572. owed 173. [amended by 704]

692. **A C++ record class that two or more values share has no static `Open` and `Load` (CODEGEN.md §3.3, §5.9).**
     When two or more non-`@reload` values of one `data` emit have one own record class, each is read by the free
     `Open<V>` and `Load<V>` of the package's namespace, as a value of another package's record is, so that each
     `E8154` names the file of the value read (BINARY.md §6). A class with one such value keeps its static pair. Adding
     a second value to the emit therefore replaces the first value's `<V>::Open` and `<V>::Load`.

693. **The binary data bench's bounds follow the real data (ADR-0028 §10.4, §10.5; Louis, 2026-12-17).**
     The real-data gate (`-datagen.real`) bounds TypeScript's B2 at 0.15, C++'s B4 at 0.15, and B6 (a) at 1.25 for Go
     and 1.10 for C++; TypeScript's B6 at 1.15. TypeScript's B2 against `JSON.parse` plus decode is reported there, not
     bounded. `text.client/textClientTable`, almost all text, is measured and reported with no speed or memory bound
     (C's exact rows excepted: 792 (3)); its correctness checks stay. The generated bench bounds Go's B6 (b) at 0.75 and TypeScript's B6 at 1.15. Every
     other bound stands. Reason: the first bounds were derived on the item table and on a prototype JSON loader that
     kept its text; measured on nine real values (log-2026-12-17), small and text-heavy values miss them while every
     reader is correct. owed 152.

694. **A stored result that writes no byte does not give its record a size (BINARY.md §4.7).**
     A record or case type is zero-size when every non-input field and every stored result, a lookup's cells included,
     is non-optional, not `Bool` and of a zero-size type. A lookup with a ref or an integer parameter writes that
     parameter's count (BINARY.md §4.12), so it always has a size; one whose parameters are enums and `Bool`s is judged
     by its cells, and writes nothing when it has none. A list of one is
     `E8151` `zeroSize`. Before, any stored function counted as a size, and `emit bin` wrote a file every reader
     refuses. owed 27.

695. **A `defines` emit that would write no `#define` is `E8009` `definesEmpty` (CODEGEN.md §2.1).**
     When every public declaration with `@cpp(defines:)` is a coded table with no entry, the emit writes nothing and is
     refused at stage E, as one with no such declaration is. owed 35.

696. **A `types`-mode decoder does not check that a present value's dependent argument is present (CODEGEN.md §5.13).**
     It reads a file `canon check` validated (`E3802`), and checks the argument no more than a ref or a `where`. The
     binary readers, which accept bytes from anywhere, refuse it (`E8154` `noneArg`). owed 90.

697. **`Rename` of an entry works on a root with no value (API.md E19).**
     It is written from source as `Remove` and `Move` are, so the Undo of a `Rename` applied with `AllowErrors` that
     leaves its root with no value is accepted and gives back what E22 asks. The entry's file keeps its name (L7),
     unless its `@files` template reads only `{id}`: it then moves with the key (item 649), as on a root with a value.
     Two cases keep the root's error, so that nothing is written that an Undo could not restore: an entry of a
     `load.dir` table, whose file's stem is its key (E11), and an old key the load refuses. Two limits of v0.5 hold on every root, with a value or not: a reference the
     rename had to quote (item 318) comes back quoted, and the file of an `{id}`-only template that was off its
     template's path, under the stem of the new key, moves to that path at the Undo. owed 34, 174.

698. **A `load` whose literal path ends in `.cbin` is refused by `check` itself (WIRE.md §6.2).**
     `E7007` `binaryData` is reported at the `load`, in every form (`load`, `load.csv`, `load.text`, `load.dir`, `load.defines`, with
     or without `format:`), evaluated or not, whether or not the file exists, and alone for that `load`. A `.cbin`
     matched by a pattern that does not end so stays the loader's. owed 43.

699. **A source-wire `Duration` fails in one order in every target: a number, its range, whole milliseconds
     (CODEGEN.md §5.13).** A value both out of range and not whole is out of range. Limit of v0.5: a C++ `types`
     decoder judges a fraction on the double the JSON parser made of it, so a token whose double is a whole number of
     milliseconds in range is read where Go and TypeScript's `parse<T>` refuse it (`1e-400`); `canon check` refuses
     such a source (`E3203`). The exact token is v0.6. owed 116.

700. **A refused mode judges an export fn only as every valid mode of its target would (CONFORMANCE.md §2.1,
     CODEGEN.md §3.5; extends 429, amends 529).**
     Under an emit mode `check` refused (`E8009`), a finding about a translated function (the portable subset, its
     signature, its tests and its caps) or about a lookup's cells (`E9002` `cells`) is reported for that emit only when
     every valid mode of the target would report it. For `cpp` those modes include `defines`, which translates nothing
     and writes no lookup, so a refused `cpp` mode judges none, as a `defines` emit does; 429 leaves `defines` out only
     because it compares name plans, and `defines` has none. `go` and `ts` translate in every mode, so their refused
     modes still judge. 529's "at any emit" means any emit but these two `cpp` ones (a `bin` or `text` emit counts, as a `json` one does). Another emit of the package keeps
     its own findings. An unbuilt mode (`E8019`) is a valid word for a mode that translates: it judges fns as `baked` does. Reason: a misspelled `mode: defines` gave a second, misleading error on a function C++ never gets.

701. **A comparison pair Clang misjudges is written with its second literal braced (CODEGEN.md §5.10, §9; follows 602).**
     Clang 21's `-Wtautological-overlap-compare` calls undecided pairs decided when they are the two operands of one
     `&&` or `||` and compare one parameter, read or local `x` of `Float` or `Float32` with a negative literal `L`
     above the type's lowest value: `x != L && x <= L` (or `x < L⁺`) "always false", `x == L || x > L` (or
     `x >= L⁺`) "always true", `L⁺` being the next value of the type above `L`, in either operand order and with the
     literal on either side. Canon folds neither (602): `x = -2` tells them apart. The C++ target writes the second
     comparison's literal as `float{L}` or `double{L}`, the same value. Every other pair, and Go and TypeScript, keep
     their text. Reason (v0.5 release, fuzz-formulas): valid Canon gave C++ a consumer's `-Werror` refused; a sweep of
     89,568 pairs found exactly these wrong in clang++ 21.1.8, and none in g++ 15.2; other Clang versions are not measured.

702. **[replaced by 704, but for `Float32`, the expected type and the `Duration` limit]** **A sized integer by itself loses its width in a join or a binding; a list or a map keeps the width its sides
     share (TYPES.md §6.4, §7.2; STDLIB.md §1.1; amends 572, 657, 691).** The width of `Int8` … `UInt64` is an
     implicit range. With no expected type:
     - A sized integer by itself, or as an optional's value, joins to `Int` (`if`, `match`, the elements of a list
       literal, the values of a map literal), and so does the left of `a ?? b` and what an argument binds a type
       parameter to. `min(b, -345)`, `o ?? -345`, `[b, 300]`, `[b, i]` and `[i, b]` with `b: UInt8` are accepted.
     - In a list's element, a map's key or a map's value, at any depth, a width both operands hold is kept; two
       widths, `Int` being one, join to `Int` in either order. `[S] + [T]` joins its elements so.
     - A type parameter bound by a component of an argument or of the receiver (an element, a key, a value) keeps that
       component's width: `xs.map(v => v)` of a `[UInt8]` is a `[UInt8]`, `xs.contains(300)` stays `E3201`.
     `Float32` is a type, no refinement, and keeps its width (§7.3). A join checked against an expected type keeps every static
     check; a binding is `Int` whatever its call is given to, so `let x: UInt8 = min(b, -345)` is `E3201` on the
     result, when it is evaluated. A `var` whose type is such an `Int` is not held to the width by a later assignment. Limit of v0.5: a `Duration`
     literal past the stored limit is still `E3201` at a join. Reason (v0.5 release, fuzz-formulas): those programs
     were refused, `[b, i]` was where `[i, b]` was not, and no output was wrong; a list keeps its width because a
     translated function cannot convert a list's element type (`E9001`), so `let zs = if c { xs } else { ys }` of two
     `[UInt8]` must stay a `[UInt8]`.

703. **The binary data bench at 10×: C++'s B3 is reported, TypeScript's B6 is bounded at 1.25; native B3 is timed warm (ADR-0028 §10.4).**
     In the generated bench, C++'s B3 (open of the file in memory plus one row, against the JSON parse) is bounded at
     0.02 at 1× and reported with no bound at 10×; Go's stays bounded at 0.02 at 1× and 10×. TypeScript's B6 is bounded
     at 1.15, generated and real, and at 1.25 at the generated 10×. A scale that is not 10 takes the 1× bounds. The C++
     and Go measure of open plus one row runs untimed for 250 ms of CPU, then takes the minimum of 15 timed runs; a run
     that did not warm fails the bench. The TypeScript harness holds the reader's own array of every row, no copy of
     it (one array slot per row less, by construction; not measured apart). Every other bound stands, the real run's included. Reason (v0.5
     release, phase C; log-2026-12-17, "BINBENCH-10X"; the logs are in `/var/tmp/canon-v050/BINBENCH/logs`): `make
     bench-binary` had never passed at 10×: every log under `/var/tmp/canon-v050` that ran it there has a 10× miss. Above the allocator's mapping threshold every C++ open pays
     the kernel's fresh pages for the row array (8 to 15 ms of 60 to 64 by the builder's sampling profile, of which no
     log is kept), which the JSON parse hardly feels: the ratio at 10× is 0.022 to 0.025 in the bench and 0.034 on a
     first run, and it measures the allocator. The walk, which holds the open, stays bounded by B7 from 10× to 100×.
     TypeScript's B6 is 1.055 at 1× and 1.225 at 10×: the reader keeps 1,218 and 1,190 bytes per row, the JSON decoder
     1,155 and 972, its fixed cost spread over ten times the rows and the 10× value repeating the 1× strings. Cold, the
     open read 5.7 to 7.6 ms where warm it reads 4.8 to 5.2 (the builder traced it to the slow cores of a CPU with two
     kinds, which the JSON parse seldom ran on; the logs hold no core of a run); warm, C++
     at 1× is 0.0173 to 0.0195 in 39 runs of 40, and 0.026 to 0.027 on the first command after an idle spell, which
     the bench's order avoids and no bound excuses. No real value has the 10× size. Amends 693. owed 178.

704. **A join of integers has the first operand's type, as in v0.4; only a later literal outside that width makes it `Int` (TYPES.md §6.4, §7.2; STDLIB.md §1.1; replaces 702's rule).**
     With no expected type, the arms of `if` and `match`, the elements of a list literal and the values of a map
     literal join to the first operand's type, a literal counting as `Int`; `a ?? b` has `a`'s value type; a numeric
     built-in binds its first argument that is no literal, an `if`, `match` or `??` argument after the others (572). So `if c { b } else { i }` is a `UInt8`, `[b, s]` a
     `[UInt8]`, `[[s], [b]]` a `[[UInt16]]`, `[5, b]` an `[Int]`, `l.exp ?? 0` with `exp: UInt32?` a `UInt32`,
     with `b: UInt8`, `s: UInt16`, `i: Int`. One thing differs from v0.4: a later integer literal outside the
     width the join has so far, within 64 bits, makes the join `Int` (`Int?` for an optional) where v0.4 gave
     `E3201`: `min(b, -345)`, `max(300, b)`, `o ?? -345`, `[b, 300]`, `[o, -345]`, the literal
     taken through parentheses and a negation, and, for a numeric built-in, among the results of an `if`, `match`
     or `??` argument. A literal past 64 bits in the join leaves v0.4's findings, each literal against the width.
     `[S] + [...]` is no such join: `u8s + [300]` is `E3201`, as in v0.4. The rule holds per
     join: in `if c { b } else { o ?? 300 }` the inner join is `Int` and the outer one a `UInt8`. A later operand
     that is no literal is not checked against the width statically, as in v0.4: `[b, i]` is a `[UInt8]`. When
     evaluated by `canon check`, a top-level value is checked where it is stored (`E3201`), `[S] + [T]` like a
     list literal; `canon test` reports neither, and a fn's local is not checked:
     `var v = if c { b } else { i }` holds a -1 in a `UInt8` var, in v0.4 and here, the three targets agreeing.
     Under an expected type, `if`, `match` and `??` keep their static check; such a binding of a numeric built-in is
     `Int` whatever it is given to, and its result is checked where it is stored or returned, when evaluated
     and by the generated code (`CheckIntWidth`). Of 702 these stand: `Float32` keeps its
     width, `xs.contains(300)` of a `[UInt8]` is
     `E3201`, the `Duration` literal's limit. Reason (v0.5 release, the Resource dry run): 702 changed the type of
     programs v0.4 accepted, 977 of 1,425 in a corpus of joins, three generated Go functions of a consumer among
     them (`rt.List[uint32]` and `rt.List[int32]` had become `rt.List[int64]`), where v0.5 asks nothing at the
     upgrade. Checked against the 0.4.0 binary on 6,576 programs, two value sets: none accepted by both differs
     in type, none is accepted by 0.4.0 alone, and the 1,260 accepted by this version alone are the later
     literals, each typed there with `Int` for the width; a reviewer's 410 other programs: none differs, none lost. The unchecked later operand is v0.4's own gap; closing it
     changes types or refuses accepted programs, so it waits for a release that says so. owed 179.
705. **`emit bash` writes one file a bash script sources (SHELL.md SH-01-SH-07, SH-19-SH-22,
     SH-25; CODEGEN.md §2.1; extends 229).** Options `out` (a file ending in `.sh`, or a list of
     copies), `values` and `prefix`; one per package. It writes every public `const`, then every
     public `let`, each in declaration order, or `values`' order, `values` naming `const`s as well as
     `let`s for this target and `env` alone; never a type, a function or `$fns`. An emit whose name
     plan is empty, judged on types and never on values, is refused (`E8009` `shellEmpty`), as
     `textEmpty` and `definesEmpty` refuse theirs; an `env` emit whose values are all `none` still
     writes its header. Line 1 is the
     marker `# GENERATED by canon from <dir>/. DO NOT EDIT.`, line 2 `# shellcheck shell=bash
     disable=all`. A file writing more than 100,000 array elements gets a warning naming the
     sourcing cost, never an error. The floor is bash 4.2, from the documented constructs, run on
     5.1, 5.2 and 5.3. Reason: Louis, 2026-12-14 ("having some config in bash would be a decent help
     i guess for people"); a service's configuration is often only constants.
706. **`emit env` writes one `.env` file for Docker, compose, systemd and dotenv readers,
     never for a shell (SHELL.md SH-01-SH-07, SH-23, SH-24).** The same options and selection as
     `emit bash`; `out` is `.env`, `.env.<word>` or ends in `.env`. Scalars and records of
     scalars only, one line `NAME=<text>` each, unquoted; a string is written only when it holds
     none of rule B's characters, the strictest set (25) the probes of Docker `--env-file`, compose
     `env_file`, systemd `EnvironmentFile=`, node dotenv 16 and 17, godotenv and gotenv support,
     each of which read every accepted value as the same bytes: no control character, none of
     `"`, `'`, the backtick, `$`, `\`, `#`, no white space or U+FEFF at either end, a line of at
     most 65,535 bytes. `none` writes
     no line. Reason: rule A, also safe to source, refuses 81.8% of the real label strings
     (95,245 strings of `items.itemTexts`); sourcing a rule-B file ran redirections in sh (32 files
     created by the probe), so SHELL.md opens with "never source an env file".
707. **A shell name is `prefix` + the upper-snake of the declaration's name and of each
     field's wire name (SHELL.md SH-14-SH-18; WIRE.md §5.5.2; follows 202).** Collections add
     `_KEYS`, `_LEN` and `_RETIRED`. Every name is an identifier (`E8011` `shellName`, or `derived` for a wire name), distinct in
     its file (`E8005` `shell`), and not reserved (`E8011` `shellReserved`): in `bash`, the list
     of names bash, POSIX and the dynamic loaders give a meaning, since the file is sourced into a
     shell; in `env`, only `PATH` and the `LD_` and `DYLD_` names, which change what the reading
     process executes; way out `prefix`, or `values`. All are found in stage E without evaluating.
     Names depend on types, never on values. Reason: a field renamed by `canon edit` keeps its wire
     name (API.md E34), so a script's names survive the rename; `prefix` reaches every name a
     reader fixes (`POSTGRES_DB`) without an override annotation.
708. **Scalars and records of scalars have a shell form in both targets; `bash` adds one
     array level; the rest is refused with its way out (SHELL.md SH-08-SH-13; follows 305, 308,
     320).** `Bool` is `true`/`false`, integers decimal, floats WIRE.md §7.2's text, `Duration`
     integer milliseconds, an enum its wire value, a `ref` its key; `none` is `unset` in bash and
     no line in env; every list writes `_LEN` beside its array or arrays; a table writes `_KEYS`,
     one associative array per leaf and `_RETIRED`. Variants and case types, a collection inside a
     collection's element, and any collection in `env` are `E8019` at the type level; `Range`,
     functions, `Pair`, kinds and define records are `E8151`. A value refusal is reported once per
     field, at its first place, and not at all under a type refusal.
     Reason: bash has one array level, and a ban names its way out (305).
709. **A bash string is `'…'` with each `'` written `'\''`, and arrays are assigned element
     by element (SHELL.md SH-19-SH-22).** Numbers and booleans are bare; a string holding U+0000
     is refused; nothing outside quotes can expand or run; no `readonly`, `export` or `eval`. A
     file without a collection is POSIX sh, promised and tested in dash and busybox ash. Reason:
     1,008,000 hostile strings in 45,300 runs of bash 5.1-5.3, dash and busybox gave 0 mismatches
     and ran 0 commands; bash 5.1.16 drops a 0x01 byte before 0x01 or 0x7F in compound array
     assignments (24 of 258 exhaustive strings), element-wise assignment in none.
710. **A shell or env output is owned by its `#` marker; `.env` is a valid name (SHELL.md SH-02,
     SH-05; CODEGEN.md §2.4; extends 356).** `canon build` overwrites a `bash` or `env` output only
     when its first line matches `^# GENERATED by canon\b.* DO NOT EDIT\.$` (`E8001`), never adopts
     one, and reads the marker `# GENERATED by canon from <dir>/. DO NOT EDIT.` in the stray scan
     only on a file named as those emits name theirs, so `canon.outputs` is never a stray. An `env`
     out may be `.env` or `.env.<word>`: the staging sweep never takes it, and the stray scan, which
     skips hidden files, never reports a `.env` no emit writes any more (documented). Reason: `.env`
     is the name the target exists for; `#` is the only comment every shell and env reader accepts.
711. **Shell and env files are proven by the readers that read them (SHELL.md SH-19-SH-26;
     IMPLEMENTATION-PLAN §7.1, §7.7, §7.8; extends 394).** `make check` sources every generated
     test file and golden in bash (twice, inside a function, under `set -eu` and `env -i`), and a
     file without arrays in dash and busybox ash; parses every env file with a Go reference
     reader of rule B, and with node's `util.parseEnv` only if it reads rule B's 310 probe values
     as the measured readers do (otherwise node is not required); and compares every name's
     bytes, and the set of names, with the IR's values and with `emit json`'s goldens of the same
     values, decoded with their types. `FuzzShQuote` and `FuzzEnvQuote` hold the quoting and rule B
     to the same readers, and a mutant quoting must fail them. `CANON_REQUIRE_SHELL` turns a
     missing bash or dash (and node, when it qualifies) into a failure. ShellCheck is in no gate.
     `make realdata-compile`, given `SH_PATCH`, sources and parses the real project's shell and
     env files. Reason: a quoting proven by the compiler's own reader proves nothing; 1,008,000
     hostile strings read by real shells did, and two mutant quotings failed every batch.
712. **A new emit target changes no existing source's meaning: the language stays
     `canon: "0.2"` (SPEC §3.1; applies 422, 452, 617).** `emit bash` and `emit env` (0.5.1) and the
     C target (0.5.2, 0.5.3) were `E8003` `target`; they become valid, and nothing accepted
     before changes meaning or output. Compiler 0.5.x reads language 0.2 only; `canon version`'s
     formats line moves only with a format. Reason: 422's rule, as 617 applied it to `emit bin`.
713. **A point release adds, breaks nothing, and passes every release gate
     (IMPLEMENTATION-PLAN §9; API.md §1.2; follows 25, 344, 394, 546, 638, 642, 643).** A `0.x.y`
     release with y > 0 adds targets, options or codes but changes no language rule, format or
     API; every output the previous release writes stays byte-identical, proven by the Resource
     dry run (0 changed lines, a deliberate fix named in the reply); a target added by a point
     release, and any runtime file it writes, is frozen the same way from the release that ships it,
     proven by its examples' goldens and the real-data gate's patched outputs; and it passes every gate
     written for every release, phases A, B, C and X, `realdata-compile` and `realdata-binary`
     included. Reason: nothing forbids a feature in a point release (v0.1.11-v0.1.13 added
     some), and a lighter list would let a point release skip what 546, 638, 642 and 643 require.
714. **A record type that contains itself has no shell form (SHELL.md SH-13; follows 707, 708).** A record
     reachable from one of its own fields, an optional included (`record R { next: R? }`), gives an endless name
     plan, since a shell name depends on types and never on values (707): stage E refuses the selected declaration
     at the type level, `E8019` `bash` / `env` with the kinds `RecordFieldCycle` / `WayShellRecordCycle`; for SH-04,
     `check` counts such a record as writing a name, so `shellEmpty` never claims it. A `ref` into a table writes a
     key and ends the plan. Reason: CHECK-SHEMIT's review (v0.5.1 run, 2026-12-19) found SHELL.md silent on recursive
     records, which Canon accepts; refusing is the only reading that keeps 707.
715. **`.env.canon-tmp` is no `env` file name (SHELL.md SH-02; follows 351, 706, 710).** SH-02's `.env.<word>` form
     excludes the word `canon-tmp` (`E8009` `envOut`): the name ends in the staging suffix, which the build's sweep
     takes for its own staging files, and it is DECISIONS 351's fixed staging name of a file named `env`, so an output
     of that name would block the sweep beside it and could be taken for a stage. An `out_templates`
     template is not judged on this word: each expansion is, so every emit using it is refused by the same
     finding. Reason: BUILD-SH's review (v0.5.1
     run, 2026-12-19) measured a dead stage left unswept beside `@out/.env.canon-tmp`; refusing the one name is the
     strictest reading (25) and keeps 710's "the staging sweep never takes it" true.
716. **A C++ reader opens its file with `fopen_s` under MSVC (CODEGEN.md §5.9 R1, D-CPPBINREAD, §7.5, §9;
     follows 415, 618, 713).** Where `_MSC_VER` is defined (`cl.exe`, `clang-cl` and Clang on the MSVC headers),
     generated C++ and `canon_runtime_bin.h` open a file with `fopen_s(&f, path, "rb")`; elsewhere with `std::fopen`;
     the read is `std::fread` in both, and the verdicts and texts (`cannot open <path>`, `cannot read <path>`) are the
     same. The runtime text changes, so §7.4's stamp (DECISIONS 436, 626) moves: every `canon_runtime*.h` copy of every
     C++ output changes in its stamp lines, and copies of 0.5.0 and 0.5.1 in one program meet the stamp's `#error`, not
     an ODR violation. Defining `_CRT_SECURE_NO_WARNINGS` is not the way: a header cannot set it reliably, and a user's
     translation unit owns it. Reason: MSVC's C4996 on `fopen` broke §9's "warning-free with `/W4`" in every
     `data`-mode output since v0.5.0, found by CI's `cl.exe` golden compile (v0.5.1 run, 2026-12-20); a point
     release may carry it as a deliberate fix named in its reply (713).
717. **A C++ integer literal at or below −2^31 carries `LL` (CODEGEN.md §9; follows 392, 713).** Generated C++ writes an
     `Int` value v with −2^63 < v < −2^31 + 1 as its decimal text followed by `LL` (`-2147483648LL`); every other
     value is written as before, the int64 limits by the runtime's constants (CONFORMANCE.md §7.2). The defines header
     (§7.9, CPP-03) follows the same rule: it is C++, and such a value would be C4146 wherever a define is used. Reason: MSVC types
     a decimal literal between 2^31 and 2^32 − 1 as `unsigned long`, so its negation is C4146 under `/W4 /WX`
     (1,824 hits in the conformance goldens, found by CI, v0.5.1 run, 2026-12-20); `LL` makes the operand
     `long long` on every compiler, and one bound for every negative keeps the rule simple. Outputs that hold such a
     value change by the suffix alone, a deliberate fix named in the reply (713).
718. **A test toolchain that cannot serve is dropped and logged; a required one fails (IMPLEMENTATION-PLAN §7.8;
     follows 711; amended by 791).** A C++ compiler found on PATH that cannot compile and link a trivial C++17 program with its row's
     flags is dropped from the rows `internal/testkit/cxx` hands out, with its output logged; under
     `CANON_REQUIRE_CXX` the drop is a failure quoting that output. On Windows, Git for Windows' MSYS bash, dash and
     busybox are no hosts for SHELL.md's readers (they rewrite native paths, strip CR and set variables of their
     own): `internal/testkit/shell` reports them as not found, a failure under `CANON_REQUIRE_SHELL`; the shell
     targets are proven on Linux and macOS. A CI job that runs without a require switch prints the rows it lost in a
     verbose step, so a loss stays visible. Every row a test drops for its toolchain, a sanitized row included, is logged with
     the toolchain's output, and a required drop quotes it. A test whose oracle compares several toolchains (the binary
     verdicts: the Go, C++ and TypeScript readers) skips whole when one is missing, a failure under that toolchain's
     switch; a CI job that runs it installs and requires every one. Reason: Windows CI paired clang 20 with MSVC 14.52's STL (STL1000) and
     found the MSYS shells (v0.5.1 run, 2026-12-20); failing on a host's toolchain tests the host, not Canon, and a
     silent drop would hide a lost row.
719. **A bindiff reader folds a driver's CRLF on Windows (ADR-0028 §9.6 Decision 1; follows 718).** The `bindiff`
     driver protocol is read line by line; on Windows a driver writing through text-mode stdout ends every line with
     "\r\n", which the reader folds to "\n" before parsing, on Windows only. Every driver escapes `\\`, `\n` and `\r` in
     the texts it prints, so the fold removes no byte of a verdict; a request path holding "\r" is refused like one
     holding "\n". Reason: CI's Windows job read "OK\r" as no status line on every C++ driver run (v0.5.1 run, 2026-12-20).
720. **CI runners raise the test timeout through a variable (amends 677, D-GATETIMEOUT).** `make check` runs `go test`
     under `TEST_TIMEOUT`, 60 minutes by default, so the local gate keeps 677's limit; a CI job on a small runner passes
     `TEST_TIMEOUT=120m` (check.yml's `check` job and release.yml), and its race step runs at 180 minutes. Reason:
     `internal/gen/cpp` took 2,508 s and then 3,600 s of the 60-minute limit on GitHub's 4-vCPU runner (v0.5.1 run,
     2026-12-20), where the 24-CPU machine the limit was set on takes about 13 minutes.
721. **`emit c` writes C99 headers and constant data, in `baked` and `types` modes (CODEGEN.md §2.1-§2.5, §8a.1
     CS-01-CS-03, §8a.9; amends 320; follows 712, 713).** Options `out` (a directory, a root name or a list of them,
     one copy each), `mode` (`baked` by default, or `types`; `data` and `embedded` are `E8019` `unbuilt` with `alt`
     `baked`), `values`, `prefix` (722) and `header` (`inline` by default, or `stable`, 725); `package`, `namespace`
     and `open` are no options of `c` (`E8003` `option`). Per copy it writes `<out>/<last>.gen.h`,
     `<out>/<last>.gen.c` (always, as `.gen.cpp` is), the runtime header `<out>/canon_c.h` (727) and, when a
     declaration of the package has `@cpp(defines:)`, `<out>/<last>.defines.gen.h` (733). The marker of the `.h` and
     `.c` files is `// GENERATED by canon from <dir>/. DO NOT EDIT.`, that of `canon_c.h` `// GENERATED by canon: C
     runtime c_v1. DO NOT EDIT.`, and each file's header is its marker alone. Several C emits of one package follow
     CODEGEN.md §2.1's rules (`E8002` `root`, `options`); two with one prefix are `E8002` `prefix`, a program linking
     both holding two definitions of one external symbol, which a C linker reports only when both are linked
     statically. A C and a C++ emit writing into one directory collide on `<last>.gen.h` (`E8152`); identical
     `canon_c.h` copies written by several emits are no collision. Stage E refuses for C what C++ `baked` refuses,
     with the same kinds and ways out (legacy structs aside; a case used as a type is refused as in C++), an `input`
     field (`E8019` `mode`, the kind `CInputField`, whose way out is a package of their own without a C emit), a
     translated function (730), `@reload` (`E8202`) and a type of a package without a C emit (`E8004`); `types` mode
     refuses values and functions as C++ does (`E8014`). No C compiler runs in `build`. Reason: Louis, 2026-12-14 ("I
     just need a way in C to parse/write config from canon"; "Can we split 0.5.2 in 2 I dont really need runtime
     now"): 0.5.2 bakes data into the program, 0.5.3 reads binary data files (ADR-0031); C has no namespace, no Go
     package and no JSON decoder an open enum would serve, and `InputField`'s way out, "emit the package in baked or
     data mode", is false for C. [amended by 769: `data` is built from 0.5.3]
722. **Every generated C name begins with the emit's prefix, and every name of a project's C emits is judged in one
     program-wide scope (CODEGEN.md §3.3-§3.5 CN-01-CN-11; GRAMMAR.md §8.3; follows 202, 388, 389).** `prefix`
     defaults to the package path with `.` → `_` (`game.core` → `game_core`); it matches
     `^[A-Za-z][A-Za-z0-9]*(_[A-Za-z0-9]+)*$`, is neither `canon` nor begins with `canon_`, and does not begin with a
     shape C17 §7.31 reserves for its library (`E8009` `cPrefix`); packages may share one. A name is the prefix, `_`,
     and the C++ plan's name flattened, extended to per-value accessors and positions (`pfx_<V>_Len`,
     `pfx_<P>_Get<F>`, `pfx_<P>Row`) and to the view (`pfx_<T>View`); reference layout is `pfx_d_…`. Parameters keep
     their Canon names, with `_` appended for a C23 or C++20 keyword, a name of CODEGEN.md §2.1's C library list, a
     `canon` prefix or a reserved shape; string literals write a byte ≥ 0x80 as an octal escape and a `?` after a `?`
     as `\?`. Every name the project's C emits declare (types, enumerators, functions, macros, include guards, the
     defines headers' `#define`s, stamp and array objects) and every name of `canon_c.h` form one scope: two equal
     ones are `E8005` (`both`, `derived`, `idType`, `finder` with target `c`; `prefix` between two packages); a
     derived name that is a C or C++ keyword or reserved is `E8011` `cReserved`, a name of the C library list `E8011`
     `cLibrary`. `@c(name: "N")`, on the positions `@cpp(name:)` takes, renames the word a C name flattens; it must be
     a C identifier (`E8011` `override`) and not a name the plan writes bare (`written`). There is no length finding.
     `ir` computes the plan in stage E and exports it, so `gen/c` declares no name of its own (678). Reason: C has one
     namespace per program; scopes per prefix miss collisions across prefixes (prefix `a` with an enum `B` holding a
     member `C`, and prefix `a_B` with an enum `C`, both declare `a_B_C`); `E8011`'s `reserved` and `macro` templates
     say "C++"; headers are compiled as C++ too, where `int64_t f(int64_t new)` fails; the longest real C name has 73
     characters, and GCC and Clang read every character of a name.
723. **A baked C value is stored column by column, each column in the cheapest of a fixed set of constant-time forms
     (CODEGEN.md §8a.2 CL-01-CL-22).** A value is a tree of segments with one column per leaf position; a recursive
     class has one segment per value holding every instance of it, each occurrence a row index; a dependent value
     carries a branch column where its discriminant is not a field of the same row. A column's codes (frame of
     reference or a dictionary; a float raw or through a float dictionary) take one of six forms (constant, dense,
     sentinel, bitmap + dense, bitmap + rank + present, bitmap + constant), the chooser taking the fewest bytes by
     CL-05's and CL-06's costs, ties in a fixed order; equal bitmaps of a segment are emitted once. Codes are
     bit-packed, least significant bit first, read through a 4-byte window up to 25 bits and an 8-byte one up to 57,
     written as bytes and read by shifts or an equivalent load, so the result does not depend on the host. Every
     array is its own `const` object holding no pointer, so `--gc-sections` drops what a program never reads. Strings come from one deduplicated, suffix-shared
     pool per package, written as bytes, with no terminator; how a length is stored is one choice for every package,
     fixed by measurement (CL-16). A form is refused when a getter stops being constant-time (CL-14: at most three
     dependent loads, one population count, no loop and no search, a code-to-position's search form the one exception)
     or costs more than twice the time of the next-smaller constant-time form for less than 10% of the value's bytes;
     a new form needs an ADR. Every choice is a pure function of the IR value and the schema. Reason: Louis,
     2026-12-14 ("in C it's a requirement to be not only memory efficient but to try to spend the least memory
     possible while maintaining the same result (unless a very bad trade-off with CPU, I let you decide and measure
     everything)"). Over the real project's 467 values this layout holds 9,469,625 B, against 12,207,408 for
     `canon-bin/1`, 13,275,465 for narrowed row structs and 35,845,992 for a naive transliteration of the C++ classes,
     every value read back equal; a getter costs 0.77-2.05 ns, where decoding `canon-bin/1` on access costs 25.5-265
     ns; a program reading one column of `items` keeps 12,416 of its 545,301 B; sorted (row, value) pairs saved 0.02%
     of the project for up to 4.4 times the time, compressed strings 7% of the largest string column's bytes for 5.5
     times; strings are 81% of the bytes.
724. **Generated C reads a value through accessors of that value, its container first, with row handles per position
     and one view struct per record type (CODEGEN.md §8a.3, §8a.5, §8a.6, §8a.9 CS-06, CS-10-CS-17, CS-20-CS-23).**
     Each value `V` has a container type `pfx_<V>`, obtained only from `pfx_Get<V>()`, and its own accessors, which
     read its columns directly: `Len`, `At`, `Find`, `Get`, `FindBy<F>`, `Key`, `Retired`, `GetId`, `Read`, and at
     each position `P` `Get<F>`, `GetKind`, `As<Case>`, `Get<F>Branch`, `Get<F>As<Branch>`. A row is `pfx_<P>Row {
     uint32_t i_; }`, one type per position, so a handle passed to another position's accessor does not compile, in C
     or C++. An optional is read through `bool` + out, `*out` written zero when absent. A collection inside a row is a
     `canon_list` or `canon_map` handle, read by index, `Find` and a cursor; a ref gives its key, or the target's id
     enum when the target is coded or baked, resolved by the caller's `Get` or `Find`; another package's records are
     stored in the holding package's columns and read into the owner's view type; a recursive class is read through
     its segment's rows, a cut held as a `canon_rec`. `pfx_<T>View`, filled by `Read`, holds every member, optional
     ones behind presence bits read by `Get<F>`. Total accessors trap (`CANON_C_TRAP()`), partial ones return `bool`
     and never trap; nothing returns an error code, allocates or reads a global that changes. The subset 0.5.3's
     `data` mode shares (CS-23) keeps one name and one signature in both modes: the promise is source compatibility.
     Reason: two values of one record type pack differently (723), so accessors per type would dispatch through a
     table of column pointers, each pointer a relocation that keeps every column alive for the linker; row handles per
     record type let a handle of one value read out of bounds in another, per position they are a compile error; a
     forgotten presence check must not read 0; materialising a row of 95 fields into a caller struct took 106 ns.
725. **A C header and its data object are tied by a stamp, so a header that does not match the object fails to link
     (CODEGEN.md §8a.3 CS-04, CS-05).** `pfx_Get<V>()` returns the address of the value's stamp object
     `pfx_d_<V>_L<h>`, `<h>` the first 16 hex digits of the SHA-256 of the value's header block (comment lines
     removed, every stamp written as sixteen `0`) together with the type blocks of every type it names; every extern
     array an inline accessor reads carries the stamp in its name. Every enum, id, kind and branch type, and every
     record and variant that has a view, has a type block and a one-byte type stamp object in its owner's output,
     unconditionally, and its helpers are defined under stamped names; an accessor of one package that reads another
     package's type reads that type's stamp object with one volatile load. No accessor without a container is inline
     when it returns data. The pool carries no stamp, so a string edit rewrites `.gen.c` and not the header. `header:
     stable` writes prototypes only, so a data edit that keeps every table's entries and their order leaves the header
     byte-identical; `inline` is the default. A program that only names enumerators references nothing and holds the
     header's constants, as a Canon `const` macro is (documented). Reason: an inline header changes in 9.7-25.1% of
     edits that bring a new value, and with every row count, so a header and an object of two builds meet in practice;
     without a stamp the program reads wrong bits silently, with one it fails to link (33 undefined references for a
     changed value stamp, 35 and 45 for reordered enum members and table entries, once type blocks entered the stamp,
     1 across packages); a stable header costs 0.4-1.5 ns per getter (every field of a row 92 → 157 ns), so inline
     stays the default and `stable` is the option for a consumer who shares headers between separately built programs.
726. **C scalars, enums and ids are C types with C++'s values; an enum type is API only, never storage (CODEGEN.md
     §4.1, §8a.1, §8a.4 CS-07-CS-09; extends 620).** `Bool` is `bool`, `Int` `int64_t`, sized integers their
     `<stdint.h>` type, `Float` `double`, `Float32` `float`, `String`, assets and literal unions `canon_str`,
     `Duration` `int64_t` milliseconds; a refinement never changes the type, and a getter returns the declared type,
     never a storage width. A constant is a macro; an enum is `typedef enum pfx_E { … } pfx_E;` with C++'s values
     (positions, or codes under `@codes`), its count `pfx_kECount` and its helpers (`ToName`, `ToWire`, `FromWire`,
     `IsRetired`, `Member` in place of C++'s members array, `LiveMember`, `FromCode`, `ToPosition`); a code outside
     `int32_t` is a `typedef` of the code type with one `#define` per member. A table id in `baked` is an enum of
     entry positions; a coded table's id is the enum of its codes in every mode; in `types` mode another table's id is
     its `canon_str` key. A coded id's and a `@codes` enum's code-to-position is CL-17's: the offset when every code
     is the first plus its position, else a direct array, unless a search saves at least 10% of the bytes. `types`
     mode declares constants, enums with their helpers, kind and branch enums, ids, view structs, bound constants and
     the defines header; no value, no lookup (`E8014`) and no decoder, no JSON existing in C. Reason: an enum works in
     a `switch` and in a static initializer under gcc `-pedantic` where a one-member struct does not, and mixing two
     domains is diagnosed by clang (by default) and gcc (`-Wextra`) and is an error from C++; 427 of the real
     project's 457 enums fit `uint8_t` and every real `@codes` value fits `int32_t`, so storage keeps positions at
     their width; a code-to-position runs on every access by id, where a search would cost about 70 times the time for
     6-9% of the bytes.
727. **The C runtime header `canon_c.h` is one fixed text, guarded and stamped, and a freestanding build needs no
     library (CODEGEN.md §8a.8 CS-30-CS-34; follows 415, 436).** Generated C is C99, also valid C11, C17 and C23, and
     its headers compile as C++17 and C++20 inside the `extern "C"` block they open. Headers include only
     `<stddef.h>`, `<stdint.h>`, `<stdbool.h>`, `<limits.h>` and `<float.h>`, and `<stdlib.h>` in a hosted build for
     `abort`; no generated string literal passes C99's 4,095 bytes. `canon_c.h` stops the compile when `CHAR_BIT !=
     8`, when `INT_MAX < 2147483647` or when the floats are not IEEE; it holds `canon_str` (no terminator),
     `canon_list`, `canon_map`, `canon_rec`, `canon_cursor`, `canon_eval`, the signal and fault functions (the only
     places a code and its text are written), `CANON_C_TRAP()`, the bit readers, an inline population count, rank and
     select, and the string helpers for programs; every type 0.5.3's shared subset needs is in it now. Its guard is
     `CANON_C_V1`, its stamp `CANON_C_V1_<12 hex>` of the SHA-256 of its text, and a copy of another stamp already
     included stops the compile; the text of record is the embedded file. The trap is `abort()` hosted,
     `__builtin_trap()` freestanding under GCC and Clang, else the program's own. On the reference rows the
     undefined-symbol set of every generated and runtime object is a subset of {`abort`} hosted and empty
     freestanding. `-ffast-math` is not refused: a baked read does no floating-point arithmetic. Reason:
     microcontrollers and freestanding programs are C's users; gcc's `__builtin_popcountll` calls `__popcountdi2` on
     default x86-64, while the portable count stays inline on both compilers and becomes `popcnt` where the target has
     it; every C output of 0.5.2 is frozen once it ships (713), so the types 0.5.3 shares cannot be added later; a
     stale runtime copy must not shadow a newer one silently, as 436 found for C++.
728. **Generated C allocates nothing, holds no mutable global, and needs no relocation or initialisation, proven at
     link time (CODEGEN.md §8a.2 CL-13, §8a.11 CT-09; IMPLEMENTATION-PLAN §7.6 CM-04).** Every data byte is `const`
     `.rodata` holding no pointer: strings are pool offsets, refs positions or keys, enums ordinals; no generated
     function allocates; `canon_c.h` has no `static` variable that is not `const`. Every example driver links with
     `malloc`, `calloc`, `realloc` and `free` wrapped to abort and runs to its end; every data object has 0 bytes of
     `.data` and `.bss`, no relocation section against its data and no `.init_array`; the memory bench (729) and the
     real-data gate (732) hold the same. Reason: the real project's C++ `baked` id tables put 570 KB of `string_view`s
     in `.data.rel.ro` with 856 KB of relocations, 564 KB private-dirty in every process at start and 2.4 MB of heap
     in 29,961 allocations at first use; the same value stored this way is 1.10 MB of `.rodata`, 8 KB private-dirty
     and no heap; two pointers per row of a 5,000-row table put 200,000 B into relocated `.data` under PIE on x86-64
     and i686.
729. **The memory bound of generated C is a release gate, `make bench-c-mem` (IMPLEMENTATION-PLAN §7.6 CM-01-CM-06;
     follows 642).** At 1×, 10× and 100× of the binary data bench's table, under `emit c { mode: baked }`, on x86-64
     (gcc `-Os`) and Cortex-M4 (clang `-Os`): the data object's `.rodata` is at most 1.15 times a packed lower bound
     that `benchkit` computes from the IR value with its own code, never from the layout record; `.data`, `.bss`,
     relocations against data, `.init_array` and allocations are zero; 100× costs at most 120 times 1× in bytes and in
     CPU; getter code size is recorded, its bound fixed from the first run. A first run above a bound is a spec gap; a
     run never raises one. Reason: Louis's requirement of the least memory for the same result needs a bar the
     generator cannot move; 1.15 is an estimate, not a measurement (the overheads the bound leaves out, rank
     directories, a packed key index, array tails and sparse presence, come to about 5-8% on the largest real table),
     with room for the estimate's error and the synthetic table's shape.
730. **C exports precomputed functions and lookups, integer parameters through `canon_eval`; translated functions are
     refused (CODEGEN.md §8a.7 CS-24-CS-27; CONFORMANCE.md §1; follows 529, 530, 586).** A precomputed scalar,
     `String`, enum or id result is `R pfx_<Fn>(void)`, defined in `.gen.c`; a structured one is stored as a value
     `<Fn>Result` read through its container. A lookup (every parameter finite, at most 8,192 cells unless a `ref` is
     among them) reads its cells column at the parameters' ordinals and traps for a value no member holds; a
     package-level lookup with integer parameters takes `canon_eval *ev` first and checks each integer argument on
     entry as CONFORMANCE.md §2.3 checks a declared parameter (its sized type, `E3201`, then its range, `E3204`), then
     reads the lower bound's cell as C++ does when the handler returns; `canon_eval` keeps the first code and text,
     counts the signals and holds no global state. A translated function is `E8019` `mode` with the kind
     `CTranslatedFn` and its way out, in 0.5.2 and 0.5.3, so a package holding one has no C emit. Reason: 14 functions
     were translated bit-exactly to C in a prototype (5,930 evaluator vectors in 13 configurations, C99-C23,
     `-O0`-`-O3`, FMA contraction, freestanding; 14,000,000 random calls equal to the C++ translation), but the
     feature costs 9 more units and about 55 minutes in every release, and the real project has no translated
     function; lookups and precomputed results cover what it exports.
731. **Generated C is promised at C99 on GCC ≥ 9 and Clang ≥ 10 under a strict warning set, and tested with gcc and
     clang under `CANON_REQUIRE_CC` (CODEGEN.md §9; IMPLEMENTATION-PLAN §7.8, §11; follows 277, 718).** It compiles
     warning-free under `-Wall -Wextra -Wpedantic -Wconversion -Wsign-conversion -Wshadow -Wstrict-prototypes
     -Wmissing-prototypes -Wcast-qual -Wundef -Wdouble-promotion -Wvla`; a freestanding build needs no library and
     defines `CANON_C_TRAP()` off GCC and Clang; MSVC (VS 2019 16.8, `/std:c11`) is proposed and not verified. `make
     check` sets `CANON_REQUIRE_CC=1`, turning a missing gcc or clang into a failure; the freestanding (Cortex-M4) and
     big-endian (powerpc) rows need clang's targets only, a clang without them skipping those rows, a failure under
     the switch; C compiles share the C++ compile slots. gcc and clang are test toolchains, never imported by the
     compiler (Louis, 2026-12-15: test-only toolchains are the orchestrator's call). Reason: a prototype of the
     surface compiled clean in 26 configurations (gcc 15.2 and clang 21.1.8 × C99, C11, C17 and C2x under the strict
     set, `-ffreestanding`, the header as C++17 and C++20); the GCC 9 and Clang 10 floors follow the C++ row and are
     not verified.
732. **A release compiles the real project's C at the consumer's flags (IMPLEMENTATION-PLAN §7.5, §7.6; extends
     394).** `make realdata-compile` gains a `c` kind: with `C_PATCH` adding `emit c` to `items`, the id tables and
     `text.client`, every C unit compiles at `clang -O3 -g -std=c99 -Wall -Wextra -Werror -c` within 394's 1.5 GB and
     60 s; every value's dump through the C surface equals the reference (CODEGEN.md §8a.11 CT-01, CT-02); no
     allocation, `.data` or relocation (728). The reply records each value's C bytes beside the planning measurement
     without gating on them (real data moves), and each package pool's compile time and peak memory. A pool past 394's
     limits stops the release as a spec gap. Reason: 394's lesson, a file the consumer could not compile shipped; a 3
     MiB pool written as bytes compiled in 0.44-0.67 s and 72 MB with gcc and 2.65-2.76 s and 393 MB with clang,
     against 7.64 MB of pools over 105 real packages: plausible within the limits, not proven.
733. **A C emit writes C++'s `<last>.defines.gen.h` bytes (CODEGEN.md §7.9, §8a.1 CS-01; follows 389, 390, 391,
     569).** When a declaration of the package has `@cpp(defines:)`, every C emit writes `<out>/<last>.defines.gen.h`,
     the same bytes a C++ emit writes; its names are judged as for C++, with the C-only keywords (`restrict`, `_Bool`,
     `_Alignas`, `_Atomic`, `_Complex`, `_Generic`, `_Imaginary`, `_Noreturn`, `_Static_assert`, `_Thread_local`) and
     `canon_c.h`'s names added to `E8011`'s define check for a package with a C emit (722). Reason: the defines header
     is preprocessor text, compiled as C99 unchanged in the prototype, and C code that reads legacy defines reads the
     same names.
734. **CN-01 judges the prefix a C emit uses, the default included (CODEGEN.md §2.1, §3.3 CN-01; follows 25, 721,
     722).** When an `emit c` writes no `prefix`, the prefix is the package path with `.` → `_`, and it meets CN-01 as
     a written one does: a default that is `canon`, begins with `canon_` or begins with a shape C reserves (a package
     `strings`, `memo`, `tokens`), or that otherwise breaks CN-01, is `E8009` `cPrefix` at the emit's target word, its
     value the derived prefix, its way out a `prefix` option. `header` is a bare word, as `mode`: no bare word is
     `E8009` `kind` with `HeaderName`, another word `E8009` `cHeader` (its value a `Name`); `prefix` a constant
     string. Reason: CN-01 exists so that no generated name lands in a namespace C reserves; a default exempt from it
     would write such names for every package whose path begins with `str`, `mem`, `is`, `to` or `wcs` followed by a
     lower-case letter (S2's review, v0.5.2 run, 2026-12-21, found the spec silent on the default); refusing is the
     strictest reading (25).
735. **Three layout choices of baked C, by measurement and by CL-02's segments (CODEGEN.md §8a.2 CL-02, CL-03, CL-16;
     follows 723).** (1) A string cell is a length column (CL-16 (a)) in every package; the length prefix (b) is refused.
     (2) The walk order of CL-02's queue is field-major: one field's occurrences over all a segment's rows before the next
     field. (3) Where a table's rows are a recursive class, that class's segment keeps the coded table's code field as a
     column over every row, and the root's retired column, absent on rows that are no entries; an optional variant has no
     presence column, its none an absent cell of its kind column. (4) A literal union's pool string is its wire string
     (an enum member's wire name, a ref's key as `KeyWire` gives it), as C++ writes it and `binwire.DumpValue` reads it. Reason: the C target stores the fewest bytes (723). Over
     the real project's 155 packages and 479,866 string cells, (a) holds 9,803,063 bytes and (b) 9,819,180 with its
     offsets counted from 0 as CL-06 says (a first measurement that counted them from the smallest offset gave (b) 1,991
     bytes fewer; the v0.5.2 run's review found the error), and (a) never stores the empty string, which (b) would have
     to, against CL-15 and CS-32's `ptr`. On a recursive fixture, field-major holds 1,560 bytes and row-major 1,568 (1,577 and
     1,585 with ends costed by CL-09). A recursive class's segment holds nested instances that are no entries, which have a code and no
     id, so CL-03's "the code field has no column" cannot hold there, and a column over every row keeps the read
     constant-time.
736. **A prefix CN-01 refuses is not compared by `E8002` `prefix` (CODEGEN.md §2.1, §8a.1 CS-03; follows 734; as §2.1's
     namespace rule).** Two `c` emits of one package whose prefix, written or default, is `E8009` `cPrefix` give that finding
     each and no `E8002` `prefix` between them. Reason: §2.1 already excludes a namespace `E8009` refuses from `E8002`
     `namespace`; a second finding on a prefix already refused names no new fault (CHECK-CEMIT's gap, v0.5.2 run, 2026-12-21).
737. **Five readings of baked C's forms and lookups (CODEGEN.md §8a.2 CL-06, CL-14, CL-17; follows 723, 735).** (1) A `Bool`
     column's dense form is a bitmap; its `bitmap + dense` form keeps packed codes. (2) The identity coding applies in the dense,
     `bitmap + dense` and `bitmap + rank + present` forms, not the sentinel form. (3) CL-14's step table holds the composed reads: a
     mask-form bits list's `Len` and a ref into a coded table. (4) CL-17 compares costs as packed arrays in bytes, tails included; a
     coded table's `@stable` `String` field has its `FindBy` index; the tenth rule's value bytes are its segment columns' arrays plus its
     key cells and codes. (5) A lookup's structured result is stored one row per cell; a precomputed one is a value of its own
     type with its natural rows (CS-24's accessors), and its scalar `String` result is a pool string (CL-15). Reason: each is the reading CL-06's form list, CL-14's purpose and "fewest bytes" (723) support, found by
     LAYOUT-FORMS's review (v0.5.2 run, 2026-12-21); the sentinel form has no code to hold `c + 1` under identity.
738. **A C emit judges no translation (CONFORMANCE.md §1; CODEGEN.md §8a.1, §8a.9; follows 700, 721, 730).** A package's translated
     functions under a `c` emit give `E8019` `CTranslatedFn` alone: no `E9001`, no `E8019` `UnselectedTableRead` or `SelfReadNotAPath`,
     no `E8014` `TableRead` from the C emit; `E9002`'s cell limit still binds its lookups, and `CInputField` and `CTranslatedFn` are judged in
     every mode, a refused or unbuilt one included (213, 700). A package that also has a `go`, `cpp` or `ts` emit is judged by it as
     before. `types` mode refuses what C++ `types` refuses for want of a value (`E8014`). Reason: CONFORMANCE §1 says the C target translates
     no function; findings about what a function reads at run time name no fault of a target that never runs it (IR-CEMIT, v0.5.2 run,
     2026-12-21).
739. **`canon_c.h`'s bit reader keeps a 32-bit position; the portable switch covers the population count; its identifier set
     leaves directive and header names out (CODEGEN.md §8a.2 CL-11, §8a.8 CS-32; follows 723, 727).** `canon_c_bits32` takes a
     `uint32_t` bit position; a generated getter on an array of 2^32 bits or more passes the byte `p + (pos >> 3)` and the bit
     `pos & 7`. `CANON_C_PORTABLE_BITS` selects the portable population count as well as the portable bit reader. The header's
     identifier set, against which `E8011` judges defines, holds its declared names, not preprocessor directive names or the names
     of the headers it includes. Reason: a 64-bit position costs 1-2 bytes a getter under gcc on x86-64 and nothing elsewhere,
     paid by every getter for arrays no real value has; one switch for every hand-written fast path keeps the portable build
     portable; a define named `error` or `stdint` collides with nothing the header declares (CRT, v0.5.2 run, 2026-12-21).
740. **CT-09's relocations are those into a value's data; the freestanding AArch64 rows are optional (CODEGEN.md §8a.11 CT-09;
     follows 728, 731).** An object fails CT-09's relocation check when a relocation section points into its data: `.data*`
     (`.data.rel.ro*` included), `.bss`, thread-local sections, `.init_array`, `.fini_array`. A compiler's jump table in `.rodata`,
     whose relocations are PC-relative and resolved at static link, does not fail it. The freestanding AArch64 rows run when the C
     compiler has the backend, and are dropped and logged otherwise, even under `CANON_REQUIRE_CC`. Every row carries `-fno-common`. Reason: 728 forbids relocated data
     for the dirty pages and load-time work it costs; a jump table costs neither, and a pointer in const data lands in `.data.rel.ro`
     under `-fPIC`, which the check sees; 731 names only Cortex-M4 and powerpc as rows a missing toolchain fails (TESTKIT-CC's review,
     v0.5.2 run, 2026-12-21).
741. **The C test harness serves Linux hosts (IMPLEMENTATION-PLAN.md §7.8; follows 718, 731, 740).** `internal/testkit/cc` runs
     where `runtime.GOOS` is linux and its probe object is ELF; on any other host it skips with the host as its logged reason,
     before any tool is looked up, and fails only under `CANON_REQUIRE_CC`. A CI job without the switch runs
     `TestReportDroppedRows` in a verbose step, which never fails and lists each missing tool and each row kept or dropped. Reason:
     the checks read ELF objects (`readelf`, `nm`, `size -A`); a Windows runner's Mingw gcc writes COFF and a macOS runner has no
     `readelf`, so running there would fail on the host, not on Canon, which 718 exists to prevent (GATE-CC's review, v0.5.2 run,
     2026-12-21).
742. **C names: which E8005 variant a collision takes, and a view member's word (CODEGEN.md §3.5 CN-06, CN-08, CN-10; follows
     305, 722, 734).** In CN-08's one scope, two names equal across two emits c of one package with different prefixes are `E8005`
     `reached` (its way out, a distinct package option, is another prefix); two include guards equal across packages (`a.b_c` and
     `a_b.c`) are `E8005` `derived` (the guard follows the package path, so the way out is a Canon rename); two `#define`s of two
     packages' defines headers are `E8005` `define`; `prefix` stays for two packages whose prefixed names meet. A view member is the
     field's C word (its `@c(name:)` override, else its Canon name) escaped as CN-06 escapes a parameter; an `@c(name:)` that names a
     word the plan writes bare and that escaping would change is `E8011` `written`; a member whose escaped word is still reserved is
     `E8011` `cReserved`. Reason: each finding names a way out that works (305); a collision between two emits of one package is no
     collision between packages; a view member is written bare, so CN-06's escape is what keeps it valid C, and CN-10's `written`
     check exists for that bare word (IR-CPLAN, v0.5.2 run, 2026-12-21).
743. **A C emit's include guard carries its prefix when it is not the default (CODEGEN.md §3.5 CN-08, §8a.1 CS-03; follows 722,
     733, 742).** The include guard is `CANON_C_GEN_<package path>_H` for an emit whose prefix is the default, else
     `CANON_C_GEN_<package path>_<prefix>_H`. Two emits c of one package write the same defines header bytes and their `#define`s are
     not judged against each other; their prefixed names are (742's `reached`). Reason: CS-03 lets two C emits of one package, with
     different prefixes, link into one program; with one guard, a translation unit including both headers would silently skip the
     second (IR-CPLAN, v0.5.2 run, 2026-12-21).
744. **Five readings of C names (CODEGEN.md §3.3 CN-05, §3.5 CN-08, CN-10, §8a.4 CS-08, §8a.6 CS-20; amends 733's list; follows
     403, 458, 681, 742, 743).** (1) CN-08 judges a package the run did not select from its written entries: a table's id
     enumerators come from the keys its declaration and entry files write, read without evaluation (as 681); the keys a `load`
     gives join the scope only when their package is in the run, a documented limit. (2) The define check's C-only keywords are
     every C23 keyword C++20 lacks (`_Alignof`, `_BitInt`, `_Decimal32/64/128`, `typeof`, `typeof_unqual` with 733's ten).
     (3) `FindBy<F>` and a container's `V` are built from the Canon names, as C++'s (458): `@c(name:)` on a field or value
     renames its getters and its own words, not its lookup or container. (4) A variant's kind enum has `ToName`, `ToWire`,
     `FromWire` only (CS-08), no `Count` or `Member`. (5) No `local` type is planned or generated (TYPES §3.7 wins over CS-20's
     "local ones included"). 742's reason for `derived` on include guards holds for the default prefix; with a non-default one
     (743) another prefix is a way out too, and `derived`'s way out (a Canon rename) stays valid. Reason: (1) a full build
     selects every package, so only a subset run meets the limit, and refusing every loaded table under a C emit (681's way for
     defines) would refuse real projects' data wholesale; (2) CS-30 promises C23; (3)-(5) keep C's surface the shape C++ and TYPES
     already give it (IR-CPLAN's review, v0.5.2 run, 2026-12-21).
745. **The C name plan's words live in `gen/c/runtime` (CODEGEN.md §3.3 CN-11; IMPLEMENTATION-PLAN.md §3, §4.5; amends 722's
     "`ir` … exports it" for the words; ADR-0028 §15.1 D-CONSTROOM rule 5; supersedes ADR-0030 §10.4 (b)).** `ir` computes and
     exports the `CNamePlan` and its methods; the words of CN-05 and the plan's name parts (`CToName` … `CResult`, `CCount` …
     `CCanon`) are exported constants of `cruntime`, which `ir` and `gen/c` both consume. A C word that equals a C++ or Go word of
     `ir` is a literal of its own in `cruntime`, not an alias: `TestCWords` pins each C word to the plan, so a C++ rename that would
     have moved a C word fails that test instead. Reason: `ir/constants.go` stood at 499 of the audit's 500 lines after IR-CPLAN;
     rule 4's moves freed about 11; the C vocabulary belongs with the C target's runtime package, which every C consumer imports;
     reviewed under §4's rule with no consumer yet (`gen/c` is built after) (ROOM-IR-052B, v0.5.2 run, 2026-12-21).
746. **Six readings of C value names (CODEGEN.md §3.3 CN-04, CN-06, §3.5 CN-08, §8a.2 CL-15, §8a.6 CS-21, §8a.7 CS-26; follows
     722, 742, 744).** (1) A view member is judged reserved on the `_X` and `__` shapes and the keywords only; CN-08's library
     prefixes (`str`, `mem`, `is`, `to`, `wcs`, `E`) reserve file-scope names, not struct members. (2) An optional field whose
     word CN-06 must escape is `E8011` `cReserved` (its presence member would hold `__`); the way out is `@c(name:)`. (3) The pool
     `pfx_d_pool` and every per-package object without a stamp are in CN-08's one scope: two packages sharing a prefix whose objects
     meet are `E8005` `prefix`. (4) A lookup parameter's escaped word that meets another parameter or a name the function writes
     (CS-26's `ev`) is `E8005` `derived` (a parameter takes no `@c(name:)`; the way out is a Canon rename). (5) A dependent type's branches are scalars, strings, enums or refs (TYPES, `E8017`), so no
     branch takes a position of its own; a stored structured per-row result takes `<P>_<Fn>`; a map whose values are collections uses
     `<P>_Elem`. (6) `@c(name:)` on a value renames `pfx_Get<V>` only (744 (3)). Reason: each keeps generated C valid and
     every collision a finding, by the strictest reading (25) where the C rules were silent (IR-CPLAN-DATA, v0.5.2 run, 2026-12-21).
747. **C value names, second set (CODEGEN.md §3.3 CN-03, CN-10, CN-11, §3.5 CN-08, §8a.2 CL-15, §8a.6 CS-20, CS-21, §8a.7 CS-25;
     amends 746 (3); follows 744, 745).** (1) `@c(name:)` on a function renames every name built from it: `pfx_<Fn>`, `<Fn>Result`,
     `pfx_Get<Fn>Result`, `pfx_<Fn>ResultRow`. (2) The pool of a package is `pfx_d_<package path with . → _>_pool`, unique per package,
     so packages may share a prefix as CN-01 says; it stays in the one scope. (3) A dependent field's arm of type `ref D` (a define)
     carries `<arm>Value`, a member of the view struct after the union and before `branch` (a union member would overlap the arm's key); a `[ref D]` list field carries only the list's handle (`AtValue`
     reads it). (4) A lookup's structured result of a list, map or dependent type returns its collection handle at `<Fn>Result`'s
     position; `pfx_<Fn>ResultRow` exists only for a record or variant result. (5) A `Never?` field has no getter and no view member,
     as C++. (6) A root map or dependent map of records reads through `ValueAt`, `Row`, `Read`. (7) An optional stored result's view
     member takes `_` and a `has_` bit, as an optional field's. (8) The prototype words (`ev`, `v`, `row`, `cells`), the parts `_L`
     and `pool`, and the `CMember*` words are `cruntime`'s (745), pinned by `TestCWords`. (9) Stamp and array objects carry the
     header block's hash, so the plan does not judge them; two equal hashes of two packages sharing a prefix would be an `E8005` the
     plan cannot see, which a hash of distinct blocks makes negligible. Reason: each keeps the C surface one name per thing, every
     name the plan's, C++'s shape where C has one, and a shared prefix usable (IR-CPLAN-DATA's review, v0.5.2 run, 2026-12-21).
748. **C types mode, readings (CODEGEN.md §2.7, §8a.2.4 CL-14, §8a.3 CS-04 rule 1, §8a.6 CS-20, CS-21; follows 747).** (1) A type
     stamp hashes what the header gives a consumer: a retired flag is hashed where the header reads it (an inline helper or a count it
     holds), not otherwise; a retirement that changes no header text moves no stamp, since every helper that reads retired bits is out of
     line in `.gen.c` and links by the unchanged name to the new answer. CS-04 rule 1's list names what may appear, not what must.
     (2) A dependent type's view is a type block with its own stamp object `Stamped(<T>View)`, as a record's, because a consumer compiles
     against its layout; its branch enum keeps its own. (3) An optional field whose type is an empty record has no member and keeps its
     `has_` bit: presence is data. (4) In the header, the pool's `extern` follows the constants and the bound constants follow the views.
     (5) `LiveMember` is a bounded operation (at most the member count) beside CL-14's others. (6) Every parameter and local word the
     generated C writes is `cruntime`'s, in `Identifiers()`, so a define of that name is refused (CN-11, 747 (8)). Reason: the stamp's
     purpose is a link failure on a header a consumer would misread, nothing more; each other reading is the one built, and the C surface
     stays one name per thing (GEN-C-TYPES's review, v0.5.2 run, 2026-12-21). [amended by 779 (2), 780]
749. **A C refusal: long String constants (CODEGEN.md §8a.9, CS-08; ERRORS.md §1.4; owed v0.5.2 40, 44).** A C emit, in every mode,
     refuses at stage E a `String` constant over 4,095 UTF-8 bytes: `E8019` `mode`, kind `CLongString`, way out "shorten it, or make it
     a let read in baked mode, whose string the pool holds". CS-08 writes a constant (and its `.defines.gen.h` define) as a literal, and
     C99's translation limit (§5.2.4.1) is 4,095 bytes, which `-pedantic` turns into `-Woverlength-strings`; every other string C
     writes lives in the pool, a byte array, with no limit. A lookup whose result holds a dependent type is not refused: `E3803` lets a
     result hold one only inside a dependent map (or a list or optional of one), and 747 (4) gives such a result its collection handle
     at `<Fn>Result`'s position; owed 44's bare dependent result cannot be written. Reason: refuse only what C cannot write, at stage E,
     with a plain way out (DECISIONS 305) (IR-CLIMITS's review, v0.5.2 run, 2026-12-21).
750. **C baked mode, readings (CODEGEN.md §8a.2.4 CL-14, §8a.5 CS-10, CS-14, CS-17, §8a.10 CT-16; follows 740, 748).** (1) CT-16's
     object-code check is "no cycle in a getter's control-flow graph": a backward jump that closes no loop (gcc's block layout makes
     them) passes; CL-17's search form stays exempt, found as the functions that call it. (2) `Begin`/`Next` exist for lists of
     non-optional elements and maps of non-optional values only; a `[T?]` or `{K: V?}` is read through `At`, `ValueAt` and their
     partial forms. (3) An optional scalar value is read by `bool pfx_Get<V>(T *out)`, container-less, defined in `.gen.c` under its
     stamped name behind a `static inline` wrapper as a scalar value's (CS-04's container-less rule), false and `*out` zero when absent.
     (4) A record or variant value of a recursive class is read as any record or variant value: its getters take the container and read
     the root, row 0 of its segment; its class fields are `canon_rec` (CS-17), and a collection of the class is its `canon_list` or
     `canon_map` handle. (5) A binary32-stored `Float` widens to `double` by `canon_c.h`'s `canon_c_f32_to_f64`, integer bit
     operations only, so no freestanding row calls a library helper (`__aeabi_f2d`); a package holding a `Float` is not compiled on the
     optional `-mgeneral-regs-only` AArch64 rows (740), the test logging the skip. (6) A define ref's value (`Get<F>Value`, `AtValue`,
     `As<B>Value`) is a column `clayout` lays out beside the key; GEN-C-FOREIGN builds it. Reason: each is the reading the code and the
     tests can hold to, closest to C++'s shape, with no library call on a freestanding target (GEN-C-BAKED, v0.5.2 run, 2026-12-21). [amended by 780]
751. **C baked mode, second readings (CODEGEN.md §8a.2 CL-06, CL-14, §8a.3 CS-04 rule 2, §8a.5 CS-14, §8a.6 CS-21, CS-22, §8a.9,
     §8a.10 CT-10; follows 737, 750).** (1) A collection's `Find` never traps (§8a.9 over CS-14): a handle reaching past its segment
     writes `*out` as absent and returns false; "`At` and its kin" are `At`, `ReadAt`, `ReadValueAt`, `ReadRec`. (2) "Zero" for an
     absent variant or dependent member is the kind or branch 0 and every member of the arm it names, written member by member as a
     record's; a present one's inactive arms are unspecified, only the active arm is written. (3) CS-04 rule 2's declaration order ranks
     types and the tables whose ids are type blocks together, by their declarations' source position (file path, then offset). (4) A
     `@codes` enum column is never dictionary-coded (737 extended): the code-to-position is a composed step of the step table, so a
     getter keeps CL-14's three loads. (5) CT-10's clause "an edit that only moves pool strings leaves an `inline` header byte-identical"
     holds while every offset and length column keeps its width; a width change is a header change and moves the stamp. Reason: the
     never-trap contract of partial accessors is what a caller can rely on; each other reading is the one that keeps the rules
     (constant time, one order, the stamp's purpose) true (GEN-C-BAKED's review, v0.5.2 run, 2026-12-21).
752. **The C generator sees its imports (IMPLEMENTATION-PLAN §4.5; CODEGEN.md §8a.3 CS-04 rules 2 and 4, §8a.5 CS-14, CS-15, CS-16,
     §8a.2 CL-04, CL-14, §8a.6 CS-20; follows 751; owed v0.5.2 9).** (1) `ir.PackageRef` gains `Package *Package`: the imported package's IR
     as copy resolution selects it (CODEGEN §2.8), set wherever the import is resolved, so a generator reads another package's type blocks
     (to hash and name their stamps, CS-04 rules 2 and 4) and its baked tables' entry order and count (a ref into it is held as its id,
     CS-15, CL-04); no generator but C reads it, and it adds no input a package's output did not already depend on (rule 2's argument).
     A §4 addition under its review rule. (2) `Record`, `Variant`, `Dependent` and `Value` gain `Order int`, the declaration's rank in
     its package by source position (file path, then offset), as `Enum.Order` and `Const.Order`, so 751 (3) ranks every block. (3) A
     dependent list element's `ref D` arm carries its value in the view that `At<Branch>` and `Next` fill (`<arm>Value`), as a field's
     does; no other getter. (5) Stage E assembles every package a selected package with a C emit imports, transitively, whether or not
     it is selected, so `PackageRef.Package` is always a whole package and a C output never depends on which packages a run selects;
     findings stay the selected packages' only (744 (1), owed v0.5.2 37). Such a package's declarations are assembled and only
     its tables are forced (the lets whose entries are ids: a C type block or a ref reads their order and count), as EVL-01's phase 2
     forces what a value reads; its other values stay unevaluated, and an error met forcing a table blocks the build as any import's
     (API.md R2, DECISIONS 196). Which of two equal define names is first in a finding does not depend on the selection. The shared IR is P's own; a consumer takes include paths and
     copies from its own `CopyOf` view, and walks `Imports[].Package` with a seen set (an E2002 cycle may still be assembled). (4) CL-14's cursor `Next` over records may call `Read`, and over a mask-form bits list the bounded mask `At`,
     beside the checked getters, static helpers and the trap. Reason: C's stamps make a header's correctness depend on its imports'
     headers, which C++ leaves to the one-definition rule; the IR is where the compiler already holds them (GEN-C-FOREIGN and GEN-C-BAKED,
     v0.5.2 run, 2026-12-21).
753. **C across packages, readings (CODEGEN.md §8a.2 CL-04, §8a.3 CS-04, §8a.5 CS-16; follows 752).** (1) A ref into another package's
     coded table stores the target's code, not its position (CL-04 amended for this case): Q reads nothing of P's translation unit
     (CS-16), and the getter returns the code from Q's own column; a ref into another package's non-coded table stays its position, typed
     as P's id. (2) `pfx_Get<V>()` reads its own stamp object through a volatile pointer before returning the container, as it reads a
     foreign type's (rule 4): an inline getter's `(void)v` lets the optimiser drop the container, so a program whose getters read only
     header constants would otherwise link a stale header; one byte load per acquisition. Reason: the stamp's promise (a stale header
     fails to link) must hold at every optimisation level and across packages, with no object of another translation unit addressed
     (GEN-C-FOREIGN, v0.5.2 run, 2026-12-21).
754. **C across packages, second readings (CODEGEN.md §2.8, §8a.2 CL-04, §8a.5 CS-16, §8a.8 CS-34; follows 752 (5), 753).** (1) When
     Q writes or hashes another package P's type blocks, every package P's blocks name (P's own imports, transitively) is resolved
     through Q's `CopyOf` view, the copy Q's output includes, never P's own first emit: Q's header must compile against the headers it
     includes and its redeclared stamps must equal theirs. (2) A table Q holds of P's record is keyed by Q's own id `q_<Element>Id`
     (CS-16), its `Get`/`GetId` named by Q's plan. (3) Another package's `@codes` enum is held in Q's column by its code (753 (1)
     extended; CL-04 amended), its getter casting the code: Q reads no array of P's translation unit (CS-16), and Q's objects keep CS-34's
     undefined-symbol sets. CL-04 and CS-04 carry 753 and this item. Reason: a consumer's output follows the copies it includes and
     reads nothing of another translation unit but stamp objects (GEN-C-FOREIGN's review, v0.5.2 run, 2026-12-21).
     [amended by 778: a `data` emit also calls the other package's id and enum helpers]
755. **C across packages, third readings (CODEGEN.md §8a.2 CL-21, §8a.8 CS-34; follows 754).** (1) A map or table key column that
     holds another package's `@codes` enum holds its code (754 (3)), so `Find` orders it by the code, the column's content, where
     CL-21 orders this package's `@codes` keys by declaration position. (2) CS-34's undefined-symbol sets of an object that reads
     another package's types also hold the stamp objects its header redeclares (rule 4 makes them unavoidable; each is one byte of the
     owner's `.rodata`). Reason: each is what the code must do once 754 holds (GEN-C-FOREIGN, v0.5.2 run, 2026-12-21).
756. **C across packages, fourth readings (CODEGEN.md §2.8, §8a.3 CS-04 rule 1, §8a.5 CS-16; follows 752 (5), 754, 755).** (1) When Q
     writes or hashes another package P's type blocks, it lays out only what those blocks read: P's tables' ids, keys and types, never
     P's other values or their stored results, so Q's output is the same whether or not the run selects P (752 (5) forces P's tables
     alone). (2) A Q whose copy of a package R differs from the copy of R that Q's copy of P uses (two C types for one Canon type in
     one program) is refused at stage E, `E8004` with a new variant naming both copies and the way out (one copy of R reachable from
     Q's root); until IR-CCOPIES builds it the C fails to compile (owed v0.5.2 55). (3) A finite method of another package's record
     with a parameter of another package's enum is GEN-C-FNS's (owed 53). CS-34 carries 755 (2). Reason: a consumer's output must not
     depend on the selection, and a program must not hold two C types for one Canon type (GEN-C-FOREIGN's review, v0.5.2 run,
     2026-12-21).
757. **A package's type blocks come from its declarations alone (CODEGEN.md §8a.2 CL-15, §8a.3 CS-04 rules 1 and 2; follows 756 (1)).**
     A package's own C output lays out its type blocks with the same declared-only layout an importer uses (its class graph, enums,
     tables' ids, keys and retired bits; never its values or stored results), and the pool places those strings first, as a prefix
     the values' strings follow; no bitmap, dictionary or array is shared across that boundary. So a type block's text, and its stamp, is
     a function of the declarations and tables only, byte-identical in the owner's header and in every importer's hash, by
     construction. A table's retired bits live in its id block, over its entries only (a recursive table's nested rows have none). Cost: no sharing between type-level and value-level arrays. Reason: an importer must compute the owner's stamps
     exactly, and an equality that holds only by test is not a guarantee (GEN-C-FOREIGN, v0.5.2 run, 2026-12-21).
758. **E8004 `copyMix` judged on every copy reached (CODEGEN.md §2.8, §8a.9; amends 756 (2); follows 757).** A C copy Q is refused when
     the copies of one package R its output reaches, through Q's own types and through each import's copy, transitively, are not one
     copy, whether or not Q imports R itself (two imports' copies reaching two copies of R put two C types for one Canon type in one
     program, and may define one symbol twice). Once per such R and copy of Q, at the copy's `out` entry (as `noCopy`), naming Q's
     root and the roots of the first two copies of R reached (Q's own first, then import by import), and as way out one copy of R
     reachable from Q's root or one C emit of R (no import is named: the import to re-emit depends on the whole graph);
     judged beside `copyOptions`, each a cause of its own. Reason: the rule's purpose is one C type per Canon type in a program; the
     direct-import shape was only its first case (IR-CCOPIES's review, v0.5.2 run, 2026-12-21; DECISIONS 756 lands with it).
759. **C package functions, readings (CODEGEN.md §2.7, §8a.4 CS-08, §8a.7 CS-24-CS-26, §3.5 CN-08; follows 746 (4), 756 (3)).** (1) A
     lookup's written words are `ev`, `out`, `r` and `e` (the evaluator, an optional result's out parameter, a row or handle local):
     a parameter of one of those names is `E8005` `derived` (746 (4)). (2) A C header holds, in order, constants, bound constants, the
     list and map constant blocks, then value blocks; `types` mode writes list and map constants too. (3) A list or map constant whose
     elements, keys or values are not scalars, `String`s, enums or ids, and a ref parameter or a precomputed ref result whose C type
     is not an id (a non-coded table of a package whose C emit is `types`; a ref result keyed by a non-`String` key), are refused at
     stage E for a C emit: `E8019` `mode`, kinds `CStructuredConstant` (way: make it a let) and `CRefNoId` (way: emit the table's
     package baked, or pass the key); IR-CREFUSE builds them. (4) CS-25: a parameter of another package's `@codes` enum or a ref into
     another package's coded table, held as its code (753 (1), 754 (3)), maps to its position through Q's own copy of that package's
     codes laid out in one of CL-17's code-to-position forms (offset, direct or search), an array of Q's `.gen.c` stamped in Q: no
     array of another translation unit is read, and CL-14 binds a lookup's parameter-to-ordinal step as it binds a getter (no chain of
     comparisons growing with the table). The §8a.10 sample's `priceOf(r: Rarity, e: Element)` is renamed (`rarity`, `element`), its
     parameter names now being refused by (1). (5) A list or map result whose lists are all empty counts as constant; under `header: stable` every lookup is behind its
     stamped wrapper. Reason: each is what the code and C allow, with stage E refusing what C cannot hold (GEN-C-FNS, v0.5.2 run,
760. **A recursive table's nested rows (CODEGEN.md §8a.5 CS-10, §8a.9, §8a.2 CL-17; follows 757; amends 737 (4)).** A row of a table
     whose rows are a recursive class may be a nested instance, not an entry (its index at or past the entry count): `Retired` returns
     false on it without reading (it is no entry, so not retired); `Key` and `GetId` trap on it, as `At` past `Len` does (they are
     total, and it has no key or id); each check is one comparison with the entry count, a constant of the block (CL-14 holds). CL-17's
     coded index is weighed against its id block's bytes (keys and codes), no longer the value's segment columns (757 moved them).
     Reason: every accessor of a legitimate handle stays in bounds, and misuse traps as the other total accessors do (GEN-C-FOREIGN's
     review, v0.5.2 run, 2026-12-21).
761. **C refusals, readings (CODEGEN.md §8a.9; follows 759 (3), 738, 385).** (1) A ref whose key is itself a ref has the C type of that
     inner key (an id when the inner table has one), as the generator writes it; only a key that is neither a `String` nor an id makes a
     ref `CRefNoId`. (2) An optional scalar, `String`, enum or id element or map value counts as scalar (385: a list or map holding
     optionals is written). (3) A lookup parameter or result refing a `load.defines` table is `DefineKey` alone (738's one finding per
     cause). (4) The predicate "this ref's C type is an id" is `ir`'s, exported, so the generator and stage E cannot drift; gen/c adopts it
     (owed v0.5.2 59). Reason: refuse exactly what the generator cannot write, once (IR-CREFUSE's review, v0.5.2 run, 2026-12-21).
762. **A C lookup's written words follow its shape (CODEGEN.md §3.5 CN-08, §8a.7 CS-24-CS-26; amends 759 (1)).** A package lookup or a
     finite method writes `ev` when it takes an integer parameter, `out` when its result is optional, `r` when its result is a row
     (a record or variant), `e` when its result is a collection handle; only those words judge its parameters (`E8005` `derived`),
     not all four on every lookup. Reason: a parameter named `e` or `r` is common (the telemetry example's eight functions taking `e`),
     and refusing a name C never writes there adds friction for no collision (EX-CEMITS, v0.5.2 run, 2026-12-22).
763. **The C driver's checks (CODEGEN.md §8a.11 CT-03, CT-13, CT-14; follows 750, 760).** (1) CT-13 probes a miss for every key type
     where an absent key exists: an id or enum the collection lacks (found by scanning the members) and an integer or `String` no key
     has (`Bool`, `Float` and `Duration` are no key type, TYPES.md §9.1-§9.2, LOCK.md §1); where none exists (a `Bool` key holding both, an id filling its
     range) no probe is written, and the driver says so in a comment. (2) CT-03's shared subset is every member a view holds: optional
     nested records and variants through the view's `Get<F>`, a dependent member's arm through `As<Branch>`/`Get<F>As<Branch>` (arms are scalars, `String`s, enums or refs, E8017), a bits
     field's handle and length, and the define value members (`<f>Value`, `<arm>Value`) against `Get<F>Value`. (3) CT-14 also probes
     `ReadAt` and `ReadValueAt` past the count and `Key`/`GetId` on a recursive table's nested row (760). Reason: the driver is the
     differential's C side; a check it skips is a class of bug no test sees (GEN-C-DRIVE's review, v0.5.2 run, 2026-12-22).
764. **An optional record or variant value in C (CODEGEN.md §8a.5 CS-10; follows 750 (3)).** `let y: R? = …` under a C baked emit is
     acquired as other record values are, but `pfx_Get<Y>()` returns NULL when the value is none, after its stamp read (753 (2)); the
     header's doc says the getters take a non-NULL container. Under `header: stable` that acquisition is defined in `.gen.c` under its
     stamped name behind a `static inline` wrapper, so present and none is a data edit that changes neither the header nor the stamp (CS-05). Its present value reads as any record value. An optional list or map value (`let y: [T]? = …`) is acquired the same way, NULL when none; an optional table stays refused (`E8019`). Reason: the absence must be
     observable; NULL is C's idiom for an absent object and costs nothing (GEN-C-DRIVE, v0.5.2 run, 2026-12-22).
765. **`-0.0` in the C differentials (CODEGEN.md §8a.11 CT-01, CT-02; BINARY.md §4.1).** `DumpValue` writes `-0.0` as `+0.0`, since a
     `.cbin` holds no negative zero; baked C, as baked C++, keeps the sign of the evaluated value. The generated-program differential
     (PROGEN-C) maps `-0.0` to `+0.0` on the C side and checks the sign apart, on a value holding both. Reason: the reference is the
     binary format's, and C holds the evaluator's value (PROGEN-C, v0.5.2 run, 2026-12-22).
766. **The C memory gate's first run (IMPLEMENTATION-PLAN.md §7.6 CM-01, CM-05, CM-06; CODEGEN.md §8a.2 CL-15).** (1) The gated scales
     are 1× (7,696 rows) and 10×; 100× (769,600 rows, over 200 MB of C) runs on request and is reported: its generation alone passes
     the 3 GB cap, and a C pool that large is past 394's limits for any compiler. CM-06 compares 10× with 12 × 1×. (2) CM-05's bounds
     are the first run's figures plus 10%: 182.4 B and 207.8 B a getter, 17,539 B and 17,342 B for `Read`, on x86-64 (gcc `-O2`) and
     Cortex-M4 (clang `-Os`). (3) The pool holds the strings of the values the emit selects, its functions, constants and type blocks,
     and no other: a string only an unselected value holds is dead bytes. (4) Two arrays of one object with equal element type and
     bytes are written once (an enum's names and wires, most often): within a block, and across blocks when at least one is static, the
     static one's readers naming the other; two externs of two blocks stay apart, each being its block's by name. An array's number is
     its place in its block before any merging, so equal static arrays never renumber an extern: a string-only edit leaves a type
     block's text and stamp alone (CL-15). In an inline header two equal columns of one value are one extern, so an edit that parts them
     changes that header, as a width does (CS-05); under `header: stable` it does not. An enum's code arrays are numbered before its names and
     wires, and a type block's externs that hold pool places are never merged with one another: other strings' places would decide its text. Reason: the gate must run in the release, and D-CLAYOUT asks for
     the fewest bytes (BENCH-CMEM, v0.5.2 run, 2026-12-22; owed 42).
767. **An optional member's underscore is its escape (CODEGEN.md §3.3 CN-06, §8a.6 CS-21; amends 746 (2)).** An optional field's view
     member is `<f>_` whether or not `<f>` needs CN-06's escape: `floor: Int32?` is `floor_`, not `floor__`, and is no longer
     `E8011` `cReserved`. A required field needing the escape stays `<f>_`; two fields of one record that meet stay `E8005`. Reason:
     the member already ends in the underscore that makes it a legal name, and four real packages hold such a field
     (`floor`, `default`, `time`) (REALDATA-C, v0.5.2 run, 2026-12-22).
768. **A keyed entry's key is filled first (TYPES.md §9.3).** In `entry xs.k { … }` of a keyed list the key field has its value, from `k`,
     before anything else of the entry is evaluated: written fields, defaults, dependent types and checks read it as they do in the
     inline element that writes it. A compiler up to 0.5.1 filled it last, so a default reading the key (`label: String = id`) was
     `none` with no finding; the corrected value is a bug fix, stated in the release notes, though an output may change by it.
     The key's own `where` runs at that point too, as inline: one that reads the list itself, directly or through another value, is now
     `E4301` in an `entry`, where up to 0.5.1 it was accepted; the release notes state both.
     Reason: a silent wrong value, against the rule as written (EDIT-KEYDEFAULT, v0.5.2 run, 2026-12-22; owed 70).


769. **C reads binary data over its caller's bytes, checked whole at Open, rows decoded on demand into
     the caller's view; nothing is allocated (CODEGEN.md §5.9, §8a; BINARY.md §6.4; amends 618's R1, R3, R4, R5, R6, R7 and last sentence for C, and 401; follows 634, 635, 636, 637).** `<prefix>_<V>_Open(v,
     bytes, len, err)` checks the head and every chunk and row in BINARY.md §6's order, then keeps only
     the bytes' address and the offsets a read needs, 16 to 40 bytes on LP64, 8 to 32 on ILP32, and at most 56 per value. Nothing
     after Open fails: Len, At, Find, Get, Key, Retired, Read and ReadRec, which decode checked bytes
     into a view whose strings, recursive records and collection handles point into the bytes; a row
     handle past Len, a collection or canon_rec handle outside the container's file (a collection's Len and Find apart), and any accessor of a refused container but Len, Find and FindBy trap, while a forged handle within range is undefined, as a dangling
     pointer is. Every out-of-line accessor is defined under a stamped name behind an inline wrapper,
     and Open's wrapper reads each foreign type's stamp object, so a stale unit fails to link. The
     caller keeps the bytes alive and unchanged while the container is used; a read after a change
     is undefined. There is no Load and
     no I/O; a file may be read, mapped or linked as a constant array. A refusal is false and the
     caller's canon_bin_error; a row is named by its handle, and a view is a copy. Reason: on
     Sovereign's items (7,696 rows, 1.09 MB) the prototype reader kept 56 bytes against 5,400 KB for
     the C++ eager reader and 3,512 KB for an eager C array; open took 1.43 ms (C++ 3.39 ms), Find
     38-47 ns and reading a 90-field row 24-27 ns; a lazily checked file would accept bytes the
     reference refuses and let a read fail.

770. **C data mode has the surface of C baked mode but its field getters (CODEGEN.md §8a; follows
     724's shared subset).** Every accessor takes the container first, then the row handle of
     its position; Len, At, Find, FindBy, Get and GetId of a coded id, Key, Retired, Read, ReadRec,
     the collection accessors, <Fn>Cell and the view types are common to both modes, so a program
     moves between them by changing how it acquires a value, except where a ref into a table of its
     own package is an id in baked and a key in data. Read fills the view struct of baked mode; a ref
     holds its key getter's type and is resolved by the target's Find or Get; a define ref that is a
     record or case field of type ref D or a non-keyed [ref D] of non-optional refs, or a dependent
     arm of type ref D, at any depth, also holds the define's value, found in the table the emit
     carries, and a define ref anywhere else is a key only; a recursive record is
     a canon_rec into the file; a collection is a canon_list or canon_map into the row with a
     canon_cursor, and an element, key or value found by position costs the elements before it, a
     map's Find a scan; Read, ReadRec, ReadAt, ReadValueAt, Next and any accessor that passes a value of a recursive type (CBR-07) step over it on a fixed explicit stack of 512 levels. Reason: a re-scanning getter costs 136-147 ns for
     field 84, the last, of Item and 9.6-13.3 KB of code per 90-field type, while Read of every field costs 24-27 ns; a scan of
     three fields of every row costs 177-201 µs against 14.8 µs from an array, and a program that
     needs the array builds it with the same API in 0.2 ms.

771. **A C reader takes from its caller the memory a hostile file could otherwise make it spend on
     its stack (BINARY.md §7; CODEGEN.md §8a; extends 637).** Repeated String, integer and
     literal-union keys are found by heapsorting key positions in a scratch the caller gives to Open,
     ties by position, enum keys of a type of more than 512 members included; a recursive type is
     validated over an explicit stack in that scratch, never by recursion; enum and Bool key sets of
     at most 512 members use a bitset on the stack, but an enum-keyed keyed list inside a recursive
     type uses the scratch. A key's position is charged when the key is read, never when a count is, and a level when it is entered, so a value needs its peak and a count a hostile file claims costs nothing; a scratch too small for a charge is E8154 scratch, API misuse. ScratchSize gives the peak by a pass in Open's order without repeat
     detection, at most 4 bytes per file byte plus 512 levels of the measured level size. A
     non-recursive value's stack is bounded by its type and stated per value; after Open, Read, ReadRec, ReadAt, ReadValueAt, Next, ScratchSize and any accessor that passes a recursive value (CBR-07) step over it on a fixed
     explicit stack of 512 levels, about 4 KB, the same for every file.
     Reason: BINARY.md §7 asks for O(n log n) without a hash, the
     reader allocates nothing, and recursion would let a file decide the stack's depth.

772. **C opens a package's @reload values together, without a store (CODEGEN.md §5.11, §8a; applies
     618's R7 to C).** <prefix>_Snapshot_Open reads every value's head, then every file's rows, in the
     values' declaration order, checking a ref into another value of the snapshot against its key
     column when read (noEntry); the error names the value whose file failed; one scratch serves the
     values in turn. A reload is the caller's: it opens a new snapshot over new bytes and swaps its own
     pointer. Reason: one order in every target (618); C99 has no atomics, and a snapshot is a plain
     struct over its caller's bytes.

773. **The C binary reader's runtime is canon_c_bin.h and canon_c_bin.c (CODEGEN.md §2.3, §2.4, §8a;
     ERRORS.md §1.6, §2.1).** Written by C data emits beside canon_c.h; one canon_c_bin.c per
     program. C99 over the freestanding headers, no string.h, no pointer in static data, no undefined symbol outside CBR-13's set on the reference toolchains (memcpy, memmove, memset and memcmp documented for others),
     every multi-byte number composed by shifts and a float copied from its integer byte by byte,
     CRC-32C by slicing-by-8 or, under CANON_BIN_CRC_SMALL, a 64-byte table; canon_bin_fail is the
     one refusal function and the templates are CANON_BIN_TEXT entries diaggen checks, compiled out
     with the generated ones under CANON_BIN_NO_TEXT. Its stamp hashes canon_c.h, canon_c_bin.h and
     canon_c_bin.c; canon_c.h's own stamp does not move. Reason: a static inline runtime would be
     copied into every data package; the prototype held 480 and 1,664 bytes of relocated pointers and
     needed a stub string.h to build freestanding; slicing-by-8 checks 2.4 GB/s against 193 MB/s,
     12.3 times slower.

774. **The C reader's verdict is binwire.Verdict's in Strict mode with its held set (BINARY.md §6;
     amends 634, which names its readers).** The C reader is a whole reader; for the same held set it
     accepts and refuses the same bytes as binwire.Verdict, with the same first failure and text, but
     for a key across a snapshot's values that it refuses with noEntry where binwire accepts it
     (688's snapshot case; it resolves no ref into another package's keyed list, so 688's other case,
     Go's and C++'s, is not its). E8154 scratch, API misuse, is no verdict. Reason: one verdict in
     every reader (634); P5's prototype gave 0 differences from the generated C++ reader on 9,800
     real-file mutants and, of 8,000 vector mutants, read 7,781 as canon decode did, 217 differing by
     rule (noValue against schema) and 2 crashing canon decode (a binwire defect).

775. **The differential of binary readers gates five readers (IMPLEMENTATION-PLAN.md §7.7;
     CONFORMANCE.md §9; amends 638).** 638's mutants, directed hostile files, generated programs and
     fuzz corpora go through binwire.Verdict and the Go, C++, TypeScript and C drivers; the C driver
     gives its reader the scratch ScratchSize asks for, and a C noEntry across a snapshot where binwire
     accepts is 688's case, counted apart. Reason: a fifth reader written from the same text is a fifth
     chance to read it differently.

776. **The C reader has bounds in the binary bench (IMPLEMENTATION-PLAN §7.6; amends 642, which names
     its targets; amended by 792: the bounds against C++, the walk and the scan, on the bench table and on every real value but `items`).** make bench-binary reads the bench table with the C reader at 1x, 10x and 100x:
     open and every field within 0.10 of the C++ JSON parse and 0.8 of the C++ binary reader, open and
     one row within 0.02 and 0.8 of theirs, zero allocations, at most 64 KB of private-dirty growth
     with the file mapped, no byte kept per row and a context of at most 56 bytes, 642's linearity, one
     row under 1 µs, a full walk under half an open; the three-field scan is reported and bounded at 20
     times an array. make bench-c-mem adds the reader's code and data: no .data, .bss, relocation or undefined symbol outside CBR-13's set. Reason: C has no JSON decoder of its own; ratios to the C++ readers of the same
     run cancel the machine's load (P5: 0.42-0.48 of C++, 24-27 ns a row, 0 B).

777. **A release proves the C reader on the real project (amends 643, which names its readers;
     extends 394).** make realdata-binary with C_PATCH reads every row of every real binary file with
     the C reader, equal to binwire's dump, gives binwire.Verdict's verdict on 100 mutants per file,
     and meets 776's per-value bounds as 792 (2) and (3) set them; its report names the values that take a scratch and
     each value's context size and stack figure. Reason: Sovereign has no C data emit, so nothing else
     reads its files in C before a release.

778. **A C data emit turns another package's keys and codes into ids with that package's own helpers
     (CODEGEN.md §8a.5 CS-16, §8a.8 CS-34, §8a.12 CBR-02; amends 754's last reason for data mode; its list gains ToName, 781 (4)).**
     Where a data emit of package Q reads a ref into a table of package P whose C emit is baked, a ref
     into a coded table of P, or an enum of P with @codes, Q's .gen.c calls the public id and enum
     helpers P's header declares (FromWire, ToWire, FromCode, Member, ToPosition), whose externals
     carry P's stamps; they join the stamp objects in CS-34's undefined-symbol set. A baked or types
     emit still reads nothing of another translation unit but stamp objects (754), and a lookup's own
     copy of another package's codes stays (759 (4)). Reason: a second copy of a table's keys in every
     package that holds a ref to it costs memory that grows with the table, P's object is linked
     already for its stamp objects, and a stale P still fails to link (the review of ADR-0031's spec
     text, v0.5.3 run, 2026-12-22).

779. **C data mode's names, readings (CODEGEN.md §3.3 CN-05, §3.5 CN-08, §5.8, §5.11, §8a.6 CS-20,
     CS-23; follows 713, 742, 743, 770, 772).** (1) A finite-parameter method whose result is a record
     or a variant is read in data mode by pfx_<P>_Read<Fn>Cell(v, cells, params…, pfx_<T>View *out),
     a bool where the result is optional, as ReadAt stands to At; its <Fn>Cell returns a row handle
     and is baked's alone. Every other result keeps one <Fn>Cell in both modes. (2) canon_c_bin.h's
     names and the parameter names of a data emit's opens are refused to a #define only where a
     package the run reads has a C data emit: a project of 0.5.2 has none and gives up no name. (3) In
     pfx_SnapshotBytes the length member is the value's Canon name with _len, escaped as a whole, so a
     value named new or time has one. (4) A define table a C data emit reads is
     pfx_d_<package>_<Table>Defines in its .gen.c, <package> as in the pool's name (747 (2)), so that two
     packages under one prefix may read one table, and <Table> as C++ names it. (5) A refused c mode is judged by what baked, data and types
     have in common. Reason: a nested row has no handle in data mode; a point release takes no name
     from a program that compiled (713); and an escape that makes a second refusal is no escape (the
     review of IR-CBIN, v0.5.3 run, 2026-12-23).

780. **C: records that hold nothing, and optional record elements (CODEGEN.md §8a.2, §8a.5 CS-14, §8a.6
     CS-20, CS-21; amends 748 (3), 750 (2)).** (1) A record whose view would hold no member and no has_
     bit has no view, stamp or Read; a field or a stored result of such a record has no member, so a
     record that holds only such fields and results has no view either. An optional one keeps its has_
     bit, read in every mode by bool pfx_<T>View_Get<F>(const pfx_<T>View *view), CS-21's reader without
     its out. (2) A list or map of a record without a view has no ReadAt, ReadValueAt, Begin or Next;
     baked reads it by At or ValueAt, which give a row. In data mode, where no row tells an absent
     element from a present one, the ReadAt or ReadValueAt of an optional element, and the Read<Fn>Cell
     of an optional result, stay without their out and return whether it is present. (3) The ReadAt of a
     [T?] of records or variants, and the ReadValueAt of a {K: V?}, return bool, false when absent, *out
     then as Read leaves an absent record field's member. (4) A Never? field takes no column, no getter
     and no member in baked mode. Every output that changes is one that did not compile or did not
     build, but for the reader of (1), which a header gains (713's deliberate fix, named in the release's
     notes). Reason: v0.5.2 wrote C over a view type that is not declared, called At without its out for
     an optional record element, and stopped canon build with an internal error on a Never? field: all
     failures to build, no wrong value (found by IR-CBIN's builder and reviewer, reproduced on v0.5.2's
     code, v0.5.3 run, 2026-12-23).

781. **C data mode, readings after the reader's review (CODEGEN.md §3.5 CN-08, §5.8, §8a.5 CS-10,
     §8a.12 CBR-04, CBR-07; follows 778, 779, 780; amends 778's list).** (1) A value of an id or enum
     type that a program passes to a generated C function is judged as passed, in every mode: it is
     never narrowed to its code's type first, so one no member holds is one no member holds (CS-10's
     trap, or what the function does for such a value), not the member its low bits name. (2) Where a
     package the run reads has a C data emit, the names of the members a data emit's containers hold
     (cruntime's list) are names of CN-08's one scope, as canon_c_bin.h's are (779 (2)): a #define of one
     is E8005. (3) A C data emit writes the define tables its opens read: those a ref reached from a value
     it selects names. One no such ref names is not written. (4) A package's data emit also calls another
     package's ToName, whose text the armMismatch refusal names a member by. (5) The stack a header
     states for an open is a bound: no reference row at -O2 or -Os takes more. (6) The static names of a
     .gen.c are no names of CN-08's scope: the generator picks one that neither its own plan nor that of
     a package whose header the file includes holds. Reason: a coded id of 65537
     with a UInt16 code found the row of code 1, in v0.5.2's baked helpers too; a defines header included
     before a data header rewrote its structs; an unread static table is a warning in C and bytes in the
     program; and a figure a program sizes its stack by must not be an average (the review of
     GEN-C-BINREAD, v0.5.3 run, 2026-12-23).

782. **C: records that hold nothing and ids, readings after the review of their fixes (CODEGEN.md §3.5
     CN-08, §8a.5 CS-14, §8a.6 CS-20, CS-23; follows 779, 780, 781).** (1) CS-23's one signature in
     both modes has one exception: for a list or map of optional records that have no view, data mode has
     ReadAt or ReadValueAt without its out, true when the element is present, and baked, whose At and
     ValueAt give a row, has neither (780 (2)). (2) A method of finite parameters whose result is a
     record without a view keeps its cells handle in the view of its record, which therefore has a view,
     and baked its <Fn>Cell: v0.5.2 has both. Data mode has no Read<Fn>Cell for a required one: there
     is nothing to read. (3) For 781 (1), a code of up to 32 bits is judged as the 32 bits of the value
     passed, and a wider one keeps its own type. (4) A #define that has the name of a view's member stays
     accepted, as in v0.5.2: a point release refuses no program that builds (713); the guide says to
     include a package's defines header after the generated headers, and 0.6.0 may reserve the names.
     Reason: v0.5.2's programs keep every name, and a rule that a mode breaks is stated where it breaks
     (the review of FIX-C-EMPTY, v0.5.3 run, 2026-12-23).

783. **C data mode: recursion levels, dependent maps, a guide's word on ScratchSize (CODEGEN.md §8a.6
     CS-14, §8a.12 CBR-07, CBR-08; follows 778 to 782).** (1) Lv, the bytes one recursion level takes in
     the scratch, is each value's own: a multiple of 4 the generator computes from its recursive types
     (8 to 40 in the committed fixtures), stated in the header beside Open, whose bound is
     4 × len + 512 × Lv with it. The fixed array of an accessor after Open holds 512 levels of what stepping
     over a level takes, never more than Lv each; ScratchSize's holds 512 × Lv. (2) An enum-keyed keyed list
     takes the scratch instead of a set on the stack when the class that holds it lies on a cycle of the
     class graph; one in a class off the cycle is read whole within one level and keeps its set. (3) A map
     whose values or keys are dependent is E8019 in a C data emit, as in every data emit (§5.6): the C
     data reader has no code for one, and CS-14's ReadValueAt of a dependent map is baked's alone. (4) Find
     in a collection whose handle is no handle of the file gives false and Len, as baked's does, where At
     and its kin trap. (5) A program short of stack does not call ScratchSize on its target: the figure
     depends on the file alone, so its build computes it and passes a buffer of that size.
     Reason: one figure for every type would charge a chain what a deep variant needs, and a reader for a
     value no file can hold is code nothing tests (GEN-C-BINCOLL, v0.5.3 run, 2026-12-24).

784. **C data mode: no handle leads outside the file; the word of a recursion level (CODEGEN.md §8a.9,
     §8a.12 CBR-04, CBR-07; follows 751, 783).** (1) An accessor of a data emit that takes a canon_list,
     canon_map, canon_rec or canon_cursor decodes with the end of the container's file at hand. Whatever the
     handle holds (another field's of the same file, another file's, one kept from before the container was
     opened again, one whose members a program wrote), the accessor reads nothing outside bytes[0, len),
     writes nothing outside its caller's objects and its own frame, indexes no static array out of range,
     and ends: it traps, or gives values made of the file's own bytes; a Find misses, or gives an index
     below the handle's count. A step over a value that would enter a 513th level traps. (2) Read of a row
     by its row handle decodes without these checks: Open checked the row's bytes, and the caller does not
     change them (§5.9 R5). (3) The word that says where a level of a recursive value stands gives its
     parts as many bits as the cycle's own classes and places need; a cycle that 32 bits cannot number is
     refused by canon build with an error that names the type, never written as wrong C.
     Reason: C gives every list one type, so passing another field's is a slip no compiler sees, and with a
     file of an attacker's choice it wrote past an array on the stack (the review of GEN-C-BINCOLL, v0.5.3
     run, 2026-12-24). The cost is one comparison a decoded value; the bounds of ADR-0031 §5.5 stand.

785. **What the undo of a rename or of a Set gives back (API.md §8 E22, E34, E37, §9 M7; amends 337).**
     (1) E37 names two more exceptions: a file the edit first normalized, which it does only on request
     (M9), and a wire name written as a raw string or with an escape, which comes back as a plain string.
     (2) RenameName drops a positional wire name equal to the new name's default only on a field E34
     reaches; on any other the annotation stays, so that the undo restores it. (3) A ref's key written as
     a string is a literal token for E22 and for M7: the undo of a Set that replaced ref "one" writes
     "one", and an op whose Source spells the key as a string writes it as spelled.
     Reason: a rename off the wire then its undo lost an annotation the author wrote, though the caller
     was promised every byte, and the two texts on a ref's spelling disagreed; both go the way that keeps
     what the author wrote (unit EDIT-UNDO, v0.5.3 run, 2026-12-24).

786. **C data mode: a NULL file with a length is the caller's error (CODEGEN.md §8a.9, §8a.12 CBR-01,
     CBR-14; follows 772, 784).** Open, ScratchSize and the snapshot's two functions trap when the
     pointer to a file's bytes is NULL and its length is not 0, as an accessor traps on an index past the
     count; NULL with the length 0 is an empty file, refused as any file too short. Reason: no text said
     it, and reading through NULL is undefined where a trap is not (GEN-C-BINSNAP, v0.5.3 run, 2026-12-24).

787. **C data mode: five sentences made exact, and the stack of an accessor (CODEGEN.md §8a.12 CBR-07,
     CBS-02, CBS-04, CBS-09, CBS-10; follows 783, 784).** (1) A Find that would enter a 513th level misses:
     false and the collection's count, as 784 (1) says of every Find; every other accessor traps there.
     (2) An absent collection of a view has the count 0 and, as an absent string, the container's first
     byte for its place. (3) Read also costs one search of a define's table for each ref whose member is
     the define's value. (4) A cell is reached by stepping over those before it, at once where they are of
     Bool, Float or Float32; a record's cell is stepped over whatever its fields.
     (5) A view's members are inside their declared ranges when its handle is the field's own; from another
     handle they are what the file's bytes say (784). (6) No accessor takes more stack than its value's
     Open states, at -O2 and -Os on the reference rows; where one does, the header states its own bound
     beside it. Reason: the texts said more than the code does, or nothing, and a program on a small target
     sizes its stack from the header (the second review of GEN-C-BINCOLL, v0.5.3 run, 2026-12-24).

788. **A ref across files is looked up in its own target, wherever it stands (BINARY.md §6; CODEGEN.md §5.8,
     §5.11; amends 387; follows 688, 774).** (1) A reader that opens a snapshot looks a ref up in the value
     the ref names when that is another `@reload` value of the snapshot, never in the one its chain ends at:
     a chain's end is looked up only as a closed id the reader holds (689). A ref through a `let` path is
     not looked up. (2) It does so for every ref it reads, as for one into the file's own value: a field's,
     a list's at any level, a map's key or value, a present optional's, a union's, a dependent arm's,
     whatever other value holds the same class. CODEGEN.md §5.8's "never under a map value or a second list
     level" was the JSON loader's rule (387), which data mode has not had since v0.5.0, and goes.
     (3) `binwire.Verdict` gives such a reader's verdict when `Reader.Across` names those values with their
     keys; `Decode` and `canon decode` name none. (4) A reader holds the ids of every table of a `baked`
     or `embedded` copy, one its `values:` leaves out included (413). Reason: two sentences disagreed and
     the Go reader followed the older one, opening files whose keys did not match where C and C++ refused
     them (BINDIFF-C, v0.5.3 run, 2026-12-24).

789. **What the undo of a key's Rename does to the key's text (API.md §8.7 E22; amends 785 (3), follows 337).**
     The undo of a `Rename` is one `Rename`, whose cascade writes the key again at each place the edit wrote
     it. Every value comes back; the key's text does, bare as bare and a string as a string, save where the
     new key could only be written in the other form (it is no word, 496, 790), which stays; in the key field
     of a keyed list's element; and for a raw string, an escape or a number in another form: there the key
     comes back as an edit prints it. Where that text makes a literal fit its line or break, its layout
     follows (E22 restores no layout). The key of a map entry an edit removed comes back in its canonical
     text, as 337 says, one written as a string included. Reason: E22 promised every ref the text of its
     token, cascades included, which one `Rename` cannot give; a `Set` beside it for each such ref would have
     the undo fail wherever one of those places was edited since. 785 (1) makes the same exception for a wire
     name (EDIT-UNDO, v0.5.3 run, 2026-12-24).

790. **A ref whose key is also a literal of its union is never written as a string (TYPES.md §13.2; API.md
     E11, E35, M7, §13; amends 496).** In `ref t | "all"` the string `"all"` is the literal (TYP-09). So an
     edit that writes the ref to `all` there, as a value, a map key or an amend path's segment, in a source,
     a layer or an entry file, by an op or a `Rename`'s cascade, writes the word bare or between backticks.
     Where that names something else or nothing (the key is no word, or a name of that word is in scope),
     and in a JSON source, where a ref is a string, the op is refused before anything is written: a `Rename`
     with `*PathError` wrapping `ErrNameClash`, its `Detail` naming the place as E35's does and the literal it
     would be; any other op with `*ValueError`. An edit whose own `Undo` would be refused so is refused. A
     name in scope refuses the word even where step 1 of TYPES.md 4.1 would find the key first, as in 496. A
     `Source` string is the literal it spells, as before. An op's JSON `key` is a string and names no such ref:
     `keySource` gives it as Canon text (E25), and an `Undo` uses it there alone. An edit whose `Undo` has no
     JSON form is refused before anything is written, so `canon edit` never writes what it cannot print. A
     change of a driver that reads the same text as a ref in one branch and as a literal in the other (E15)
     is no op that writes the ref: the text stays and is read by the new type, as in the source. An enum member is the
     same in a JSON source alone, where it is its string too: written beside a literal of that string it is refused, by
     `*ValueError`, or by `ErrNameClash` for a map entry's `Rename`; in Canon the member is a word and the literal a
     string, and both are written (CLEANUP-E). Reason: a rename to a literal's text, or back from one, turned a ref
     into the literal with no finding: the value changed in silence (EDIT-UNDO's review; the rename of a bare
     ref since the union exists; v0.5.3 run, 2026-12-24).

791. **How C is judged beside the other readers of a `.cbin` file (ADR-0031 §5.2, ADR-0028 §9.6, §9.10; amends
     718, follows 741).** (1) On a host the C harness does not serve (741) the binary verdicts and the random
     programs leave out the C drivers alone, with one logged line, and judge the other readers whole; on
     Linux a missing C compiler is what 718 says. (2) Every driver reads every file of `bindiff.Hostile` of
     each value it holds, judged by `binwire.Verdict`; `verdicts.txt` and `hostile/` keep one a variant,
     as goldens; for it the random mutants of a program's file go from 256 to 64. A refusal check of the
     generated C that no such file reaches gets a file of the test's own. (3) A random program C refuses, alone or not, fails the run. (4) A driver given no file of one of
     its values fails. (5) Clang and the sanitizers take turns by the seed, so that the nightly seeds
     together give every batch both. Reason: with one file a variant, 14 of 33 refusal checks of the
     acceptance package's C could be deleted with no test noticing, a skip off Linux took Go, C++ and
     TypeScript with it, and one refused program in ten passed (the review of GOLDEN-CBINVERDICT and
     PROGEN-CBIN, v0.5.3 run, 2026-12-25).

792. **The C reader's time bounds on the bench table and on real data (ADR-0031 §5.5; amends 776; follows 642, 693, 703).**
     The bench table draws each optional field's presence at random; the prototype's figures came from the real
     `items`, whose rows resemble each other. Measured on the table, at 1× to 100×, gcc and clang, loads 14 to
     40: open and walk 0.66 to 1.49 of C++'s, open and one row 0.51 to 1.02 (one 1.53 under load), a walk 0.68 to
     1.01 of an open, the scan 0.32 to 0.64 of an open and 266 to 869 times a packed array of the three fields.
     The C reader keeps nothing, so it reads each row twice, once to check it and once to give it, where C++
     reads it once and stores it. (1) On the generated table: open and walk ≤ 2 × C++'s; open and one row
     ≤ 1.5 × C++'s; C-walk ≤ 1.25 × the open; C-scan ≤ 0.8 × the open of the same run, whose cost no slower
     `Read` moves; the scan's ratios to the packed array, the array of views and C++ are reported. (2) On the
     real `items` 776's own bounds hold: 0.8, 0.8, half an open, and the scan at most 20 × the packed array; the
     other real values report these four. (3) Every bound against the JSON parse, every exact one (allocations,
     undefined allocators, growth, bytes a row, the context), C-row and the linearity stay as they are, on both.
     The exact ones are measured and bound every real value, one 693 only reports included: no load moves them.
     (4) `canon guide binary` says so: a program that scans a few fields of every row many times copies them
     once into an array of its own. Reason: a bound no reader of this design can meet on this table gates
     nothing, and a scan bound against the walk missed no slower reader, as both sides call the same `Read`; the
     walk's and the scan's bounds are about a quarter over the highest figure measured, the two against C++ a
     third and a half over theirs (the 1.53 was load: 794 answers it), and the real data keeps the strict ones
     (BENCH-CBIN's first run and its reviews, v0.5.3 run, 2026-12-25).

793. **A field is left out as its default only where the default gives its value under the session's layers
     too, at every depth (API.md E6, E22, M7; extends EDIT-E6RECORD's rule for one field).** A `Set` of one
     field to its default already writes it where an active layer changes that default. The same holds for
     each field inside a record, a list element, a map value or an entry an op writes, for an op's `Undo`
     and for a value given back by a later op of the edit: a field equal to its default in the base, whose
     default reads another field or a parameter that a line of an active layer gives, is written. Where an
     edit cannot compute the default under the layers, it writes the field: a value written once too often
     is right, one left out may change. With no active layer, or no such line, nothing changes: the field
     is left out. Reason: with `s: Int = f`, `e: { f: 3, s: 3 }` and a layer line `e.f: 9`, any `Set` of
     `e`, and the `Undo` of one, dropped `s: 3`, and `s` became 9 in the edited view with no finding
     (older than 0.5.3; EDIT-UNDO's fourth round, v0.5.3 run, 2026-12-25). An applied-record field given equal
     to its default, whose argument such a line changes, is written like any other: it stays applied to the old
     argument (EVALUATION.md 9.3, step 3), so the re-check reports `E3802` and the edit is refused. Left out of
     the op's value, the field is re-derived and the edit is accepted. The refusal is kept: leaving the field out
     would give another value than the op's in silence. A field the source leaves out is never pinned this way.

794. **A missed time ratio of the binary bench is measured again (IMPLEMENTATION-PLAN §7.6; amends 642's "minimum
     of 5"; follows 693, 703, 792).** Where a ratio of CPU times is past its bound, `make bench-binary` and its real
     mode measure both sides again, one after the other, five runs more each, up to three times; each side keeps the
     least of all its runs, and the ratio of the two is judged. C-row, a time in nanoseconds, is measured again the
     same way. Rounds stand at least 30 seconds apart, so that one burst of load does not cover them
     all; every round is logged with both figures and the load. A time of zero or less, or one a program does not
     print, is unmeasured, and a miss. No bound moves; a ratio still past its bound
     exits 1; an exact measure (allocations, bytes, growth, peak memory) is never measured again to pass. Reason: at
     loads of 14 to 22 a few ratios of C++, TypeScript and C alike missed by a tenth to a quarter, both sides
     minutes apart; the least of more runs comes nearer to the program's own cost, which a slower reader cannot
     lower (BENCH-CBIN's 100× run, v0.5.3 run, 2026-12-25).

795. **What 793 covers in 0.5.3, and the law that takes its place in v0.6: an edit's values are read back.** 793
     is applied by following what a default reads: fields, parameters, a map's binder, refs in values and in map
     keys, and records applied to such a value at any depth, for an op's value, an `Undo` and a value given back.
     Not covered, all older than 0.5.3 and only where a layer is active: a field given by a name or a spread whose
     `let` a layer amends, or reads what one amends (`e: p`, `e: { ...p }`); a copy from another `let`'s JSON file
     where the edited root has a `load` of its own, or from a `let` given by a function's result; an applied record
     given by a type function, set from above it or read by a field's default; a default that is materialized (API.md W8) and holds a field a layer
     changes, which is written with the base's value; an edit of a layer with another active one after it, which
     is judged in the full session alone; an `Undo` of several operations, where a field equals its default at its own
     step and a later step gives back a value that default reads (`n: Int = k.f`: `n` is left out while `k` is still
     the new entry, then `k` goes back to an entry a layer amends); an applied record set to its default from above
     it (`Set` of the record that holds it) where a layer changes its argument and not that default, which is refused
     (`E3802`) or, behind a ref, written with one field too many: no value is lost there. Elsewhere the edited view can show another value than the op gave or, for a
     materialized sibling, than it showed before. The law for v0.6 (its editor unit): after the check an edit
     runs anyway (E17), each value an op gave is read back from the session's view and from the edit layer's own.
     One that reads otherwise, no layer's line giving it, is written and the edit done again; one that still does,
     or a value no op names that materializing changed, refuses the edit (`layered`). Reason: following reads
     finds the cases somebody thought of; EDIT-UNDO's third review found five more, each the same in 0.5.2, while
     4,533 random edits under layers gave no wrong value where 0.5.2 gave 81, and 136 wrong Undos (v0.5.3 run,
     2026-12-25).

796. **The scan's bound on the real `items` (amends 792 (2), ADR-0031 §5.5; follows 642, 794).** The three-field scan
     through `Read` is bounded on the real `items` as on the bench table: at most 0.8 × the open of the same run. Its
     ratios to the packed array, the array of views and C++ are reported, on both. 792's half an open for the walk, its
     two bounds against C++ and every exact one stay on `items`. Reason: the first run on the project's own data
     (load 3 to 4, three rounds) gave a scan of 0.40 of an open with gcc and 0.21 with clang, and 224 and 58 times
     the packed array: the compiler adds up three packed columns with vector instructions in 2 µs, a quarter of a
     nanosecond a row, which no reader of a file can be held to; 776's 20 came from the prototype's array of whole
     rows, against which this scan costs 22 and 8 times (REALDATA-CBIN, v0.5.3 run, 2026-12-26).

797. **On a machine with two kinds of cores the binary bench times its programs on the fast ones (IMPLEMENTATION-PLAN
     §7.6; follows 693, 703, 794).** Where the `cpuinfo_max_freq` of a Linux machine's hardware threads differ by more
     than a tenth, `make bench-binary` and its real mode start every program they time held to the threads of the
     highest one (`taskset -c`), both sides of a ratio alike, and print which; elsewhere, or without `taskset`, a
     program runs as before and the bench says so. No bound moves, and an exact measure is not concerned. Reason: on
     the release machine (8 threads at 5.16 GHz, 16 at 3.29) C++'s open of the bench table is 0.0184 of a parse on a
     fast thread and 0.0221 on a slow one with g++, 0.0173 and 0.0203 with clang++, for a bound of 0.02; single runs
     went from 0.015 to 0.027 as the open and the parse landed on one kind or the other. 693's bounds were taken on
     a quiet machine, where the system gives a lone program a fast thread (CLEANUP-T1, owed 41, v0.5.3 run,
     2026-12-26).
798. **An operation that brings a key which a word would then name is refused (TYPES.md §4.1; API.md E3, E11, E17a, E22,
     E35; follows 496, 790).** A bare word where a ref is expected names an entry of static key before a name in scope.
     So an `AddEntry`, a key's `Rename` or a `Set` of a table that brings a static key is refused, nothing written, with
     `*PathError` wrapping `ErrNameClash`, its `Detail` `<file>:<line>:<col> would name the entry <path>`, when a bare
     word that reads today as a name in scope would then name the entry: in every package and layer file, in a draft,
     with `AllowErrors` or without. Each op is judged on the state the ops before it leave. A word in error, or one the
     key makes ambiguous (`E2101`), is no silent change and is left to the re-check; in a translated text, whose errors
     are all reported at the interpolation, only the ambiguous word is known to be one, so any other that names a value of
     its scope is refused, a loud refusal being better than a value changed in silence; the keys of a keyed list, of a
     loaded table and of an edit layer's entries are not static and take no word. An op that takes away a key such a
     word names is refused where its `Undo` would be, as in 790. The check analyses again only the packages whose text
     holds the word where it may name a value: 5 to 8 ms on a table of 7,000 entries, and one analysis of an importer
     whose own code uses the word. That case is kept although it can double a large edit's time: it is rare, and what it
     prevents is a value that changes with no finding. `ErrNameClash`'s text no longer names the rename alone. Reason:
     adding an entry whose key is also the name of a let turned every bare use of that let as a ref into the new entry,
     in silence (EDIT-UNDO's random edits, owed 30; CLEANUP-E, v0.5.3 run, 2026-12-26).
799. **An amendment whose path reaches nothing reports that, whatever its value's type takes (EVALUATION.md §9.3 step 2;
     follows 272).** The value of such a line is still evaluated for its own findings. Where the field's type is applied to
     a field of its record (`ea: Ra(q)`), no instance exists to give the argument: the value's evaluation stops at it
     without a finding, and the line is `E1905` at its path, as with a type that takes none. Reason: such a line was an
     internal error of the compiler, and an edit that emptied the list it amends failed instead of being
     rejected with the line's place (EDIT-UNDO, owed 44; CLEANUP-E, v0.5.3 run, 2026-12-26).
800. **A key's `Rename` leaves a word reported ambiguous as it is written (TYPES.md §4.2; API.md E11, R7; follows 798).**
     A bare word that both an entry of static key and a name in scope could be is `E2101`: it names neither. `Refs` lists
     it still, for it is a place to look at, and the cascade of a `Rename`, an `Undo`'s included, does not touch it. So a
     `Rename` of the entry away from the word ends the ambiguity and the word is the name in scope again. A word in error
     that a later op of the same request gives a meaning may still name another value than before, where a computed type
     reads it (`Rename` then `AddEntry` of the same key): a documented limit until v0.6 (owed 65). A word is ambiguous
     whatever limit cuts the findings a call returns, and in a translated text, where T2 reports it as `E1703`, as elsewhere:
     the checker records the word where it reports the ambiguity (`check.Info.Ambiguous`, additive under
     IMPLEMENTATION-PLAN.md §4's rule, as 470's), and a valid word beside another error is rewritten as any other.
     Where the ambiguity leaves the entry's root without a value (a `ref`, or a list of them), the `Rename` is refused as
     before: no value can be computed (R7). Reason: `AddEntry solo`
     then `Rename` of `solo` to `duo` in one edit rewrote a comprehension's own variable to `duo`, so a value changed with
     no finding (CLEANUP-E's twin law, 14 wrong values in 8,000 cases to 2; v0.5.3 run, 2026-12-26).
801. **A build shared by tests waits for no parallel test slot (IMPLEMENTATION-PLAN.md §7.8; follows 718).** A build that
     several tests share (`testkit/memo`, a `sync.Once`) makes its parts on plain goroutines (`testkit/each.All`), never
     as parallel subtests: those wait for a slot, and the tests waiting for the build may hold them all. `each.Row` inside
     a `memo` build fails at once; a parallel `t.Run` written by hand in one, or a `Row` in a build that is not `memo`'s,
     is not caught: the author's rule. Reason: `GOMAXPROCS=2 go test -race ./internal/gen/c` hung for an hour, and a
     machine with three or four cores, as CI's, can meet the same (MEMO-ROWS, v0.5.3 run, 2026-12-26).
