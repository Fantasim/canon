# Canon Go API

Status: **normative**, for language version 0.2. This document fixes the exported Go API of the
compiler library: package `canon`, source file [`api/canon.go`](../api/canon.go). The command
line (`cmd/canon`), the language server and the studio all use it. CLI.md §5 gives an overview.
Where CLI.md §5 and this document disagree, this document wins, and §16 lists the errata for
CLI.md.

Settled here: AUDIT API-01..06, VIEW-01, DIAG-02 (finding shape), and the parts of DECISIONS 12
and 20 (MOCKUP-GAPS 11, 13, 16, 17, 23, 31, 38, 45, 47, 48) that concern the API.

"MUST", "MUST NOT", "SHOULD" and "MAY" are used in their RFC 2119 sense. Every numbered rule
(`P3`, `E12`, …) is a test target: IMPLEMENTATION-PLAN.md §7.4 requires at least one test per rule.

Other documents this one depends on, and what it assumes from them:

| Document | Assumed here |
|---|---|
| GRAMMAR.md | identifiers, keyword-as-name rules (LEX-08), Canon literal syntax, `amend` path syntax |
| FORMATTER.md | the canonical layout of `.canon` files and of JSON *sources* (FMT-01, FMT-02, DECISIONS 18); `canon fmt` is idempotent |
| TYPES.md | assignability, type identity, value equality (§7.5), which fields are dependent (§11) |
| EVALUATION.md | provenance (EVL-07), poisoning, layer application (LAY-02), step budget, build phases (§1) |
| WIRE.md | the wire form of every type: `FromJSON` values and JSON-source writes use it |
| LOCK.md | when `canon.lock` gains lines (E20); that retirement is one-way (§4.3, §4.6), so `Unretire` is refused (E4) |
| VIEWMODEL.md | the view model bytes, the type encoding used in `TypeInfo.VM` and `EvalResult.Types` |
| I18N.md | translation keys of `show` lines, titles and check messages; fallback rules |

---

## Contents

1. [Package and conventions](#1-package-and-conventions)
2. [Opening a project](#2-opening-a-project)
3. [Snapshots, revisions and concurrency](#3-snapshots-revisions-and-concurrency)
4. [Findings](#4-findings)
5. [Reading](#5-reading)
6. [Value paths](#6-value-paths)
7. [Where a value can be edited](#7-where-a-value-can-be-edited)
8. [Editing](#8-editing)
9. [Minimal writes](#9-minimal-writes)
10. [Writing files](#10-writing-files)
11. [Evaluate: live view state](#11-evaluate-live-view-state)
12. [Watching](#12-watching)
13. [Building and testing](#13-building-and-testing)
14. [Formatting helpers](#14-formatting-helpers)
15. [Errors](#15-errors)
16. [Errata for CLI.md](#16-errata-for-climd)

---

## 1. Package and conventions

### 1.1 Import path

The public package is named `canon` and lives in the `api/` directory of the compiler module:

```go
import canon "github.com/fantasim/canonlang/api"   // module path: DECISIONS 23, IMPLEMENTATION-PLAN §2
```

Everything else in the module is under `internal/`. An embedder uses only package `canon`. The
contract is the package, not a file: M0 split the single `api/canon.go` by concern into the
files of `api/` to meet the code doctrine's size limits, with no change to the API
(IMPLEMENTATION-PLAN §12.4 lists the files; `api/canon.go` keeps the options and the project,
DECISIONS 68).

### 1.2 Stability

Until compiler 1.0 the API may change in any minor release. Every change to the API (`api/`) is
reviewed by the owners of `cmd/canon`, `internal/lsp` and the studio (IMPLEMENTATION-PLAN §5).

### 1.3 Positions and spans

- `Line` and `Col` are 1-based. `Col` counts **UTF-8 bytes** from the start of the line (DIAG-02).
  The language server converts to UTF-16 (CLI-04).
- A span is `File, Line, Col, EndLine, EndCol`. The end is **exclusive**: `EndCol` is the column of
  the first byte after the span. An empty span has `EndLine == Line` and `EndCol == Col`.
- `File` is the display path of CLI.md §2.1: `@root/...` for a file under a declared root, else
  relative to the project root. It uses `/`, whatever the platform (NFR-04).

### 1.4 Ordering

Every slice the API returns has a defined order, stated where it is declared. Nothing depends on
Go map iteration (NFR-05). Maps in results (`EvalResult.When`, …) are for lookup only;
`MarshalJSON` of a result writes their keys in byte order.

---

## 2. Opening a project

```go
func FindProject(dir string) (root string, err error)
func Open(root string, opts Options) (*Project, error)
func (p *Project) Close() error
```

- **O1.** `FindProject` looks for `project.canon` in `dir` and then in each parent (CLI.md §2.1).
  It returns `ErrNoProject` when none is found.
- **O2.** `Open` requires `root` to contain `project.canon`; it does not search. It reads and
  checks `project.canon`, then `project.local.canon` when it exists (GRAMMAR.md §7.2). It places
  the roots, root by root: `Options.Roots` over `project.local.canon` over `project.canon`. It
  judges which roots are present (SPEC §3.1). It then scans the file set (every `.canon` file
  under the project root except `project.canon` and `project.local.canon` at its top, skipping
  every directory and every file whose name starts with `.`, and the directory listing needed to
  map packages to directories). A skipped name is nobody's source: it is not parsed, it is in a
  read set (S3, S5) only as a file a `load` names, it is no event's file (W13), and a selector that
  names it is an unknown package (CLI.md §2.2). No finding is given for it. It parses no other
  source. Parsing, checking and
  loading happen on first use.
- **O3.** These make `Open` fail with a `*ProjectError`, which wraps `ErrProject` and carries the
  findings:
  - errors from `project.canon` itself (syntax, `E1001` unsupported language version, `E1002`
    unknown key, …);
  - errors from `project.local.canon` (syntax, `E1011`, `E1014`);
  - a root name `Options.Roots` does not declare (`E7003`, DECISIONS 141);
  - a required root outside the project whose directory does not exist (`E1013`), whichever of
    the three places set its path (DECISIONS 332).

  An absent optional root does not: what reads it fails at the value (`E7009`, `E3705`), and what
  writes into it is skipped (`W8024`). Every new snapshot (S1) reads both files and judges
  presence again, so a root cloned after `Open` counts from then on.
- **O4.** An unknown name in `Options.Layers` is not an `Open` error: layers are found per package
  (LAY-01), so the first call that loads packages returns `ErrUnknownLayer` if no loaded package
  has a file for that layer.
- **O5.** If `.canon/journal/` holds an unfinished edit (§10.3), `Open` rolls it back before
  anything else and logs one line at level Warn, however many journals it rolled back, whenever
  it removed a journal that decodes (even if no file needed restoring). A journal whose writer
  still runs on this host (N11: one of its locks is held, or, recording none, its process runs) is
  left alone; `Open` never waits for a lock. A journal it must keep (written on another host, a file changed since the edit, a journal that fails N11's checks, a rollback the file system refuses) makes `Open` fail with an error wrapping `ErrProject` that names the journal and each file by its display path, never by an absolute or temporary name; a file-system cause keeps its operation and stays reachable through `errors.Is` and `errors.As`. A path the journal records that no root places is quoted as recorded (DECISIONS 201, 416).
- **O6.** After `Close`, every method returns `ErrClosed`, except `Revision()`, which has no
  error and returns the revision of the newest snapshot read (S10). `Close` stops every `Watch`
  and is idempotent.

### 2.1 Options

| Field | Default | Meaning |
|---|---|---|
| `Layers []string` | none | layers to apply, in order (SPEC §19, CLI `--layer`) |
| `Lang string` | source language | language of translated texts: check messages, titles, `show` labels (CLI `--lang`) |
| `EditLayer string` | `""` | when set, `Set`/`Reset`/`AddEntry` edits write amendments into this layer (§7.5) |
| `Roots map[string]string` | none | replaces the directory of a declared root (CLI `--root name=dir`); a relative directory is relative to the project root; a name that is not declared is `ErrProject`; it wins over `project.local.canon` for the roots it names (O2) |
| `FS FS` | the OS | file system used for every read and write (tests use an in-memory one) |
| `Cache string` | `<root>/.canon/cache` | cache directory; `"off"` disables the cache |
| `Workers int` | `runtime.GOMAXPROCS(0)` | parallelism; results are byte-identical for every value (NFR-05) |
| `MaxFindings int` | 1000 | findings kept per package; the rest are counted (§4.3) |
| `Logger *slog.Logger` | discard | diagnostics about the compiler itself, never findings |

- **O7.** `Options` never changes what a program computes, except `Layers` (which is part of the
  program, SPEC §19) and `Roots` (which changes the files read). `project.local.canon` is the
  same kind of input as `Roots`: it changes the files read and where outputs go, never the bytes
  generated (CODEGEN.md §2.8). Both are part of the build manifest (LOD-11).

### 2.2 The FS interface

```go
type FS interface {
    ReadFile(name string) ([]byte, error)
    Stat(name string) (fs.FileInfo, error)
    ReadDir(name string) ([]fs.DirEntry, error)
    WriteFile(name string, data []byte) error   // MUST be atomic: temp file + rename
    Rename(oldname, newname string) error
    Remove(name string) error
    MkdirAll(name string) error
}
```

Names are absolute and use `/` (on Windows, `C:/...`). `ReadDir` order is not trusted: the
compiler sorts every listing by byte order (NFR-04), so an FS MAY return entries in any order.
The determinism tests use an FS that shuffles listings on purpose.

An FS MAY also have `EvalSymlinks(name string) (string, error)`, returning the name with every
symbolic link resolved. Only then are link bounds enforced: a link that leaves the roots is refused
(WIRE.md §6.5). An FS without it is one that resolves no links, and a file is then its own real
path (DECISIONS 419): an FS that reads a real disk MUST have the method, or a load reads through a
link that leaves the project.

On Windows, every path given to the API (`Open`'s root, `Options.Roots`, overlay files, §3.4)
follows one rule: `\` is a separator like `/`; a rooted path without a volume (`/law/a.canon`)
takes the project directory's volume; cleaning keeps the volume and never climbs above it; the
drive letter is written upper-case (the OS ignores its case; letter case stays significant in
every name, WIRE.md §2.1). UNC project directories (`//server/share/…`) are supported; device
paths (`//?/…`, `//./…`) and a bare `//server` with no share are not volumes: they are rooted names
on the project directory's volume.

The OS `WriteFile` stages the content in a temporary file of the target's directory (a hidden
name holding the target's base name, so `Recover` can clear leftovers, §10.3), syncs it and
renames it over the target. When the target is a symbolic link, the link's target is written; the
link is never replaced. A build never reaches that case: it refuses an output with a link below its
root first (`E8027`, B1d, DECISIONS 342). A writer stages to a name unique to its run (DECISIONS
351) and first removes whatever entry sits there (a link itself, never its target), so a planted
link cannot redirect the bytes.
On Windows it cannot replace a file another process holds open. Two optional FS capabilities:
`SyncDir(dir string) error`, which makes an edit's renames durable (§10.3), and
`OSBacked() bool`, through which an embedder's FS opts into OS change notifications (§12).

An FS is called while the Project waits on it: a method must never call back into the Project it serves (such a call waits for the refresh that waits for it, until the caller's context ends). A refresh waits for every read in flight (S1), so a read that hangs, on a network file system say, holds the Project's reads and edits until their contexts end.

---

## 3. Snapshots, revisions and concurrency

### 3.1 Snapshots

A `Project` holds an immutable **snapshot**: the content of every file it has read, and everything
computed from them (syntax trees, types, values, findings). Each public call runs against one
snapshot from start to end, so it never sees a half-applied change.

- **S1.** At the start of each call, unless a `Watch` is active, the project **refreshes**: it
  stats every file of the current read set and every directory a glob or package scan listed, and
  reads one again when its **stamp** changed. The stamp is the stat's size and modification time
  and, where `Stat`'s `Sys()` is the platform's `*syscall.Stat_t` (Linux, macOS, FreeBSD, NetBSD,
  OpenBSD, DragonFly, illumos), its change time, device and inode number, so a name replaced
  keeping its size and modification time (`cp -p`, `rsync -t`, `tar x`, `touch -r`) or made
  readable by `chmod` is read again. Elsewhere (Windows; an FS whose `Sys()` is anything else) the
  stamp is size and modification time alone, and such a change is seen only once one of them
  changes (DECISIONS 374). On every platform a name reported changed is read again at the next refresh whatever its stamp, with its directory's listing: a name an OS notification of a `Watch` reports (§12), a file the language server's client reports in `workspace/didChangeWatchedFiles`, and each file a `*StaleError` of an `Edit` or a writing `Build` names (DECISIONS 421). A name is also read again at every refresh while its modification time
  is the zero time, or while it was read less than 2 s after its modification or change time,
  since a later change within the same timestamp would not show. A changed hash or listing makes a
  new snapshot; the same content keeps the snapshot. While a `Watch` is active, the watcher keeps
  the snapshot fresh instead (§12).
- **S2.** A new snapshot recomputes only what depends on the changed files. In v0 the unit is the
  package: a package whose files changed, and every package that imports it, are re-checked
  (NFR-02). Values are stored so that finer invalidation can come later without an API change.

### 3.2 Revisions (API-04)

```go
type Revision string
func (p *Project) Revision() Revision
```

- **S3.** A revision is `"r1:"` followed by the lowercase hex SHA-256 of the **read-set listing**:
  one line per file, `<display path> NUL <lowercase hex SHA-256 of the content> LF`, sorted by
  display path bytes. The listing covers the project's **static read set**, the same whatever a
  call analysed: `project.canon`, and `project.local.canon` when it exists; every source, translation and layer file the scan finds (O2); the
  existing `canon.lock` of every directory below the project root that holds a source file or is
  an ancestor of one (LOCK.md §2.1); and every file a `load` of any package names, its path or, for
  `load.dir`, each file its glob matches (WIRE.md §6.5), counting the `load`s of source and layer
  files alike, evaluated or not. A `load` path is a string literal (WIRE.md §6.1), so this set is
  known from the parsed sources before any checking or evaluation (DECISIONS 330). A named file
  that does not exist or cannot be read is listed as `<display path> NUL unreadable` (DECISIONS
  143). Overlays (§3.4) replace file contents in the listing. A file reached through several
  display paths is listed once, by the smallest display (bytes) the `load`s give it; a file no
  display path names is listed by its project-relative path. A snapshot therefore has one
  revision, a function of its files alone.
- **S4.** The project remembers the per-file hashes of at least the last 64 revisions it has
  produced. A revision equal to the current one is current, whoever produced it: the listing
  covers the whole static read set (S3), so another `Project` or another process reading the same
  files computes the same revision. Any other revision the project does not remember is stale,
  since it cannot be compared file by file (S5). So a revision printed by an earlier process is
  current exactly when no file of the project's static read set has changed since (CLI.md §3.15).
  A name only a writer pinned, which no read of the program asked for, leaves the next snapshot once it names nothing, so a long-lived Project does not grow with its edits (DECISIONS 445).
- **S5.** A revision is compared per package: an edit or an evaluation against `Base` is **stale**
  when a file in the read set of the packages it touches (§8.6; an edit's affected packages, E17)
  has a different hash now than at `Base`. Changes to unrelated files do not make it stale. A
  package's read set is its **static read set**: its source, translation and layer files, its own
  `canon.lock` (LOCK.md §2.1), and the files its `load`s name with the directories their globs
  walk (S3), each by real path; plus the directory listings its asset checks consulted (TYPES.md
  §13.4). It includes its directory listing, restricted to the names the scan takes as sources (O2): a source file added
  to a touched package after `Base` makes the edit stale, an editor swap or lock file never does. A file
  first read after `Base` is compared with the first content the project read for it. Since any
  source can reshape the import graph, the edit or evaluation is also stale when any scanned
  source file, `project.canon` or `project.local.canon` changed since `Base`; the unrelated files are non-source files
  (other packages' loads, assets). An `Evaluate` without a draft touches the packages its
  `Summary` covers (V13). Per-package comparison needs `Base`'s per-file hashes, which only the
  `Project` that produced it holds (S4).
- **S6.** `Base == ""` disables the staleness check. It is for scripts and tests; the studio MUST
  send the revision it last read.

### 3.3 Concurrency (API-05)

- **S7.** A `Project` is safe for concurrent use by any number of goroutines.
- **S8.** Reads (`Check`, `CheckWith`, `Info`, `Value`, `Refs`, `Graph`, `Lint`, `ViewModel`, `Evaluate`, `Test`,
  `LockCheck`, `Build` with `Check: true`, `Decode`) run in parallel with each other and with a writer. Identical
  concurrent reads of the same snapshot share one computation. A view model (R9) is kept per
  snapshot and package; a new snapshot invalidates it (DECISIONS 313).
- **S9.** There is one writer at a time: `Edit`, `Build` that writes, `SetOverlay` and
  `ClearOverlay` take the project's write lock. A writer never blocks readers; readers that
  started before the writer finished keep their snapshot. Across processes, `Edit` and a `Build`
  that writes also take the package writer locks of DECISIONS 352. `Open`'s recovery takes them
  too, without waiting (O5).
- **S10.** A writer publishes its new snapshot atomically when it returns. The revision in its
  result is that snapshot's. `Revision()` is monotonic: it only moves to a snapshot at least as new
  as the last one published, so a read that finishes late never rolls it back. Without an active `Watch`, the snapshot an `Edit`
  publishes reads again every name its commit changed or pinned: each file written, renamed or
  removed, each directory created (N3) or removed (N6), every ancestor listing of those up to the
  file-system root, and the journal's directory with its ancestors (N10); it equals a fresh read of
  the disk the edit left, except external changes made during the write, which the next refresh (S1)
  sees; a watcher being restarted counts as active (DECISIONS 254).
- **S11.** Every method but `Root`, `Close` and `Revision` (which never wait for the write lock)
  takes a `context.Context` (DECISIONS 344). Cancelling it makes the call return
  `ctx.Err()` promptly; a cancelled `Edit` writes nothing, or, if cancellation arrives after the
  first rename, completes (§10.3).

### 3.4 Overlays

```go
func (p *Project) SetOverlay(ctx context.Context, file string, content []byte) error
func (p *Project) ClearOverlay(ctx context.Context, file string) error
```

As writers (S9), they wait for the write lock only until `ctx` is done, then return `ctx.Err()`
with the overlays unchanged (S11, DECISIONS 344).
An overlay replaces a file's content in memory without writing it; the language server uses it for
unsaved buffers. `file` is a display path or an absolute path (on Windows, §2.2's rule applies);
a path outside the project is a `*PathError` wrapping `ErrBadPath`. Overlays are keyed by the
file's `/` display form, so `SetOverlay` and `ClearOverlay` match however the path was written.
Overlays take part in every read of their own display path and in the revision; a read of the
same real file under another name sees the file system (DECISIONS 253).

- **S12.** `Edit` refuses to write a file that has an overlay (`ErrOverlay`): the buffer and the
  disk would disagree. Files are compared by real path (resolved through the snapshot's links as
  WIRE.md §6.5 does, a dangling link through its link text), so a file an overlay covers under any
  display path is refused (DECISIONS 253).

---

## 4. Findings

### 4.1 The Finding type (DIAG-02)

```go
type Finding struct {
    Severity Severity   // "error" | "warning"
    Code     string     // "E3501"
    Span                // File, Line, Col, EndLine, EndCol (§1.3); embedded
    Pointer  string     // RFC 6901 pointer when File is a loaded JSON file, else ""
    Package  string     // package the finding belongs to
    Path     string     // canonical value path (§6.5), "" when not about a value
    Message  string     // in the call's language (a request's Lang, R3a), else Options.Lang, when a translation exists (I18N.md)
    Check    string     // name of the check or warn that produced it, "" if unnamed or not a check
    Layer    string     // layer whose amendment produced the value, "" if none
    Related  []Related  // other locations, in the order the producer adds them
    Stack    []Frame    // Canon call stack for evaluation findings, innermost first, at most 16
    MoreFrames int      // frames cut from Stack (F13); 0 when none were
    Reads    []string   // one-line record check without `at`: the fields its condition reads (VIEWMODEL.md J15)
}

type Related struct { Span; Note string }
type Frame   struct { Fn string; Span }
```

- **F1.** `Path` is the full canonical path of the value the finding is about, starting at the
  public or local value name (`farm.modelTypes[3].levels[2].productionItem`), without the
  package qualifier (the package is in `Package`). `Package + ":" + Path` always resolves with
  `Value`; inside a poisoned root, `Value` returning `ErrNoValue` counts as resolving, so such a
  finding keeps its precise sub-path. A finding raised while evaluating a value is about the value
  being built, down to the literal: a hard error, `E4401` (the value evaluated at the exhausting
  step) and a constant cycle `E4301` take its path; a finding in a top-level `let` initializer
  takes the let's name; in a default expression, the field's path; in an amendment's right-hand
  side or a layered conversion, the amended path; in a `where` on a loaded value, the value's
  path; in a check run on an instance, the instance's path, on replay too. An element of a keyed
  list is named by its key once the key is known, before that by the list's own path. Every copy
  of a finding carries its `Path`, the causes of R6 included. A test's captured finding about a
  part of its subject has the path from the subject, with no root name (`inner[1]`; EVALUATION.md
  §13, DECISIONS 425).
- **F2.** Findings are sorted by (`File` bytes, `Line`, `Col`, `Code`, `Message`) (EVL-09).
  Findings with no file sort first, by `Code` then `Message` (EVALUATION.md §14).
- **F3.** Codes and messages come from [ERRORS.md](ERRORS.md), the single source of diagnostics
  (DECISIONS 27): `Message` is the template of the finding's code and variant, rendered with its
  typed arguments (ERRORS.md §1), through the registry generated from it (IMPLEMENTATION-PLAN
  §4.4).
  User checks are `E5001`/`W5001` (one-line) and `E5002`/`W5002` (block form) (CHK-01).
- **F4.** For a one-line check in a record, the span is the one given by CHK-02; `Related` holds
  the check's own location with note `"check <name>"`, or `"check"` when the check is unnamed.

### 4.2 JSON form

`Finding.MarshalJSON` writes one object with keys in this order; empty optional keys are omitted:

```json
{"severity":"error","code":"E3501","file":"@resource/Server/System/farm_config.json","line":212,"col":18,"endLine":212,"endCol":41,"pointer":"/modelTypes/3/levels/2/productionItemDefine","package":"resource.farm","path":"farm.modelTypes[3].levels[2].productionItem","message":"unknown key \"II_SYS_SYS_SCR_FARM3\" in resource.vocab.items","check":"","layer":"","related":[{"file":"resource/farm/farm.canon","line":41,"col":3,"endLine":41,"endCol":28,"note":"productionItem: ref items"}],"stack":[],"reads":[]}
```

- **F5.** Key order: `severity code file line col endLine endCol pointer package path message
  check layer related stack moreFrames reads`. Omitted when empty: `pointer`, `path`, `check`,
  `layer`, `related`, `stack`, `moreFrames` (when 0), `reads`. `file`, `line`, `col`, `endLine`, `endCol` are omitted together when there is no file.
  (The example above shows every key for completeness.) Each `related` element has
  `file line col endLine endCol note`; each `stack` element has `fn file line col endLine endCol`.
- **F6.** The CLI prints exactly this object, one per line (CLI.md §2.4); `UnmarshalJSON` reads it
  back, and refuses a key F5 does not list or a severity other than `error` and `warning`.

### 4.3 Results that hold findings

```go
type Summary struct { Errors, Warnings, Packages int; Truncated []Truncation }
type Truncation struct { Package string; Errors, Warnings int }   // counts NOT kept
```

- **F7.** At most `Options.MaxFindings` findings are kept per package; the first ones in F2 order
  are kept, chosen on the source-language messages so the kept set is the same under every
  `Options.Lang` (DECISIONS 281). The counts in `Summary.Errors`/`Warnings` include the dropped ones;
  `Truncated` lists each package that dropped some, in package-name order. Findings merged from several
  analyses (an edit's re-check, E18; `Check`, `Build`, `Test` and a watch event over the inactive
  layers, R2) are compared before any cut; each package's merged list is then cut once, and
  the counts and `Truncated` are those of the merged list (DECISIONS 463).
- **F8.** `Summary.Packages` is the number of packages checked.

### 4.4 Text form (DIAG-03)

The CLI prints findings in text with these templates (CLI.md §2.4, SPEC §21.1 refer here), so
goldens (`expected/findings.txt`) and every tool agree byte for byte:

```
<severity>[<code>]  <file>:<line>:<col>
  <path>: <message>
  set by layer <layer>
  expected by <file>:<line> (<note>)
  in <fn> (<file>:<line>)

<E> errors, <W> warnings in <P> packages (<duration>)
```

- **F9.** Header: the severity (`error` or `warning`), `[`, the code, `]`; then, when the finding
  has a file, two spaces and `<file>:<line>:<col>` (display path, 1-based line, 1-based column in
  UTF-8 bytes, §1.3). No line ends with a space.
- **F10.** Message: two spaces, `<path>: ` when `Path` is not empty, then the message. Each
  further line of a multi-line message is indented two spaces too
  (`  heaviest: plan (98412330 steps)`, EVALUATION.md §12.2).
- **F11.** When `Layer` is set: `  set by layer <layer>`. `Layer` names the layer whose amendment
  produced the value; a finding a run adds for an inactive layer (R2, E18) that names none names that
  layer (DECISIONS 463, 469). A value an amendment's right-hand side builds, or a call, lambda,
  default or `where` computes while it runs, carries the amendment's layer, as does an `E1905` its path
  raises; a default EVALUATION §9.3 step 3 re-derives takes the layer of the last amendment that
  changed a field it or its type's arguments read, else none. The layer is blame, not text: an edit
  counts a value as stated by a layer only when its origin is that amendment's right-hand side
  (DECISIONS 464).
- **F12.** One line per `Related` element, in order: `  expected by <file>:<line>`, then
  ` (<note>)` when the note is not empty; a related element without a file is
  `  expected by (<note>)`. For example:

  ```
    expected by resource/farm/farm.canon:41 (productionItem: ref items)
    expected by resource/farm/farm.canon:109 (check unreachable_levels)
    expected by resource/heistia/heistia.canon:62 (check)
  ```

  A related location is always something the value was checked against: the field declaration
  whose type it failed (note: the declaration, `productionItem: ref items`): for an element, a map key or
  value, a table entry or a dependent branch, its holder, the innermost field, let, parameter or `fn`
  return annotation whose declared type it is stored into, in evaluation and verification alike (a
  refinement or alias written inside that type only when no declaration holds it; DECISIONS 464), the check (note: F4),
  an annotation or a refinement. For a value checked against a `ref`, the declaration is the chain's
  leaf key field whose range or refinement it failed (DECISIONS 456); for a key of an amend path
  into a map, the map's declaration. An `E3201` on a negation's operand, or on a negation's value whose
  `Int` limit is not the declared type, names no declaration (a negation past 64 bits stored in an
  `Int8` reports "does not fit `Int`" with no related location); every other range finding, an `E3201` against the
  declared type or an `E3204` against a refinement, keeps the declaration (DECISIONS 460, 461). A second location that is not an expectation (the first of two duplicates)
  goes into the message (`… (first at <file>:<line>)`), never into `Related`.
- **F13.** One line per `Stack` frame, innermost first: `  in <fn> (<file>:<line>)`; when frames
  were dropped, one more line `  (<n> more frames)`. `<fn>` is `f` for a function, `T.m` for a record
  or variant-level method, `V.c.m` for a case method.
- **F14.** Findings are separated by one blank line. After the last finding comes one blank line
  and the summary line; a run without findings prints the summary line alone.
- **F15.** Summary: `<E> errors, <W> warnings in <P> packages (<duration>)`, where each count is
  followed by the singular noun when it is exactly 1 (`1 error`, `1 warning`, `1 package`) and
  the plural otherwise, 0 included. A clean run prints `0 errors, 0 warnings in 1 package (…)`.
  The counts include dropped findings (F7); when some were dropped, `, <n> not shown` follows the
  package count: `2 errors, 5 warnings in 3 packages, 1234 not shown (1.4 s)`. `<duration>` is
  `<n> ms` below one second and `<s.d> s` (one decimal, rounded down) from one second on; golden
  files write it `(…)` (IMPLEMENTATION-PLAN.md §7.2).

### 4.5 Writing findings

```go
func WriteFindings(w io.Writer, findings []Finding, o WriteOptions) error
type WriteOptions struct {
    JSON     bool          // the JSON lines of §4.2 and CLI.md §2.4 instead of the text form
    Summary  Summary
    Duration time.Duration
    Golden   bool          // the text form writes the duration `(…)` (F15)
}
```

- **F16.** `WriteFindings` writes the findings in F2 order, then the summary line, in the text
  form of §4.4 or the JSON form of §4.2; it is how the CLI prints findings, and its output is the
  one the compiler's own renderer gives (IMPLEMENTATION-PLAN.md §4.4). Findings that tie on the F2
  key are ordered by every other field, so the output never depends on the order of `findings`.
  A severity other than `error` and `warning` is an error.

---

## 5. Reading

### 5.1 Check

```go
func (p *Project) Check(ctx context.Context, packages ...string) (*CheckResult, error)
func (p *Project) CheckWith(ctx context.Context, r CheckRequest) (*CheckResult, error)

type CheckRequest struct {
    Packages []string        // selectors, as `packages` above
    Lang     string          // overrides Options.Lang; "" keeps it
}

type CheckResult struct {
    Revision Revision
    Packages []string        // selected packages, sorted
    Findings []Finding       // F2 order
    Summary  Summary
    Duration time.Duration
}
func (r *CheckResult) HasErrors() bool
```

- **R1.** `packages` uses the selectors of CLI.md §2.2 (`game.items`, `game...`, `./game/items`,
  `path/to/file.canon`); none selects every package. An unknown selector is `ErrUnknownPackage`.
- **R2.** `Check` runs build phases 1 to 7 (EVALUATION.md §1, EVL-01) on the selected packages and
  their imports. Findings are reported for the selected packages only. Besides the active layers,
  `Check` evaluates every other layer the selected packages or a package they import declare, singly,
  stacked last on the active ones, as E18 does; a finding such a run adds counts as any other and
  names its layer (F11), and the same finding raised under two layers is reported once per layer
  (DECISIONS 469, 472).
- **R3.** Findings in the result are errors and warnings of the snapshot, not a failure of the
  call: `err` is non-nil only for `ErrUnknownPackage`, `ErrUnknownLayer`, `ErrClosed`, `ctx.Err()`
  or `*InternalError`.
- **R3a.** `CheckWith` takes a per-call language, like `EvalRequest.Lang` (§11); `Check(ctx,
  packages...)` is `CheckWith` with `Packages` and no `Lang`, and `Lang` `""` means
  `Options.Lang`. Only the messages are re-rendered in that language, from the kept analysis: the
  finding set and the counts do not change (F7, DECISIONS 281). The result does not echo the
  language (DECISIONS 313).

### 5.2 Value

```go
func (p *Project) Value(ctx context.Context, path string) (*Value, error)
func (p *Project) ValueWith(ctx context.Context, r ValueRequest) (*Value, error)

type ValueRequest struct {
    Path string
    Lang string   // "" is Options.Lang (R6a)
}
```

`Value` returns the final value at `path` (after layers), its type and where it comes from. It
serves `canon explain` and the studio's detail panels.

```go
type Value struct {
    Path     string        // canonical path (§6.5), package-qualified
    Kind     ValueKind
    Type     TypeInfo
    Text     string        // canonical Canon literal text (STD-06 text form for scalars)
    Origin   Origin
    Editable Editability
}
type TypeInfo struct {
    Expr string            // canonical type text, qualified: "[resource.farm.Level]"
    VM   json.RawMessage   // the VIEWMODEL.md type encoding
}
```

Methods, all cheap, never re-evaluating:

| Method | Returns |
|---|---|
| `Bool() (bool, bool)`, `Int() (int64, bool)`, `Float() (float64, bool)`, `Str() (string, bool)`, `Dur() (time.Duration, bool)` | the scalar, and whether the kind matches |
| `Member() (enum, name string, ok bool)` | enum member (Canon name) |
| `Case() (string, bool)` | current case of a variant |
| `Key() (string, bool)` | key of a ref, entry or keyed element, in its canonical text |
| `IsNone() bool` | the value is `none` |
| `Len() int` | elements of a list, keyed list, table or map; fields of a record, or of a variant's current case; 0 otherwise |
| `Children() []*Value` | fields in declaration order (absent optional fields included, as `none`), elements in order, map entries in insertion order |
| `Child(seg string) (*Value, error)` | one child by a path segment (`.f`, `[k]`, `[#n]`) |
| `JSON() []byte` | the wire form (WIRE.md §5), compact: the canonical bytes of WIRE.md §7.1–§7.3 without §7.4's layout (`nil` for a value with no wire form: a pair, a range) |

- **R4.** A `*Value` holds its snapshot: it stays valid and unchanged after later edits.
- **R5.** `Value` on a path that does not exist is `ErrNoPath`; a syntax error is `ErrBadPath`;
  an ambiguous unqualified root is `ErrAmbiguousPath` (§6.3); a path ending at an `input` field is
  `ErrInputField` (the field has no value at build time, EVALUATION.md §11.2), with `Detail` its
  environment variable.
- **R6.** A value that could not be computed (poisoned, EVALUATION.md) is `ErrNoValue`, which
  wraps the findings that explain why: the cause evaluation or verification recorded for its root
  (its own hard error or, through taint, the first poisoned value it read, in any package), else
  the findings in the root's declaration (the checker's, and for a constant its fold's) and in its active layers' amendments, else those
  of the checker-broken declarations it depends on. A broken active layer file (TYPES.md §1) is
  read whole: a root it amends takes as its cause the errors anywhere in that file, in its amend
  blocks or around them (a syntax error after the blocks, a declaration a layer file may not
  hold), else the broken declarations its blocks name; the let a block targets is never one of
  them (DECISIONS 514, 556). A root left unevaluated because its package's budget was spent has
  that package's `E4401` as its cause (DECISIONS 328).
- **R6a.** `Value(ctx, path)` is `ValueWith(ctx, ValueRequest{Path: path})`. `ValueWith` takes a
  per-call language as R3a does: the findings an `ErrNoValue` wraps (R6), whichever source explains
  it, are in `Lang` when a translation exists, from the value and from every `Child` of it (R4).
  Only named-check messages are rendered again from the kept analysis, and R6's order is kept (the
  cause first); nothing echoes the language (DECISIONS 345).

`Origin` records where a value comes from (EVL-07):

```go
type Origin struct {
    Kind    OriginKind // literal | json | csv | defines | text | default | spread | computed | layer
    Span               // the literal, the JSON value's first byte, the default expression, the
                       // building expression, or the amendment
    Pointer string     // RFC 6901 for json; "/<row>/<column>" for a csv cell (EVALUATION.md §13)
    Layer   string     // for layer
    Via     *Origin    // default: the literal or JSON object that omitted the field;
                       // spread: the origin of the copied value
    Stack   []Frame    // computed: the Canon call stack that built it, at most 16 frames
    Text       string  // canonical text (STDLIB STD-06) of the value this origin produced, before
                       // any later amendment of it or its descendants and before verification's
                       // conversions (DECISIONS 468); "" when not known
    MoreFrames int     // frames cut from Stack (F13); 0 when none
    Replaced   *Origin // the origin of the value an amendment replaced with this one (EVALUATION.md
                       // §9.3), and so on back to the base value, newest first; nil if none
}
```

`Editable` says whether and how the value can be edited (§7):

```go
type Editability struct {
    Mode   EditMode   // canon | json | none
    Reason Reason     // why not, when Mode == none
    File   string     // file an edit would write
    Origin string     // for Reason == computed: canonical path of the nearest editable source, or ""
    Layer  string     // for Reason == layered
}
```

### 5.3 Refs

```go
func (p *Project) Refs(ctx context.Context, path string) (*RefsResult, error)

type RefsResult struct { Target string; Refs []Ref }   // a key token typed `ref` in a path (a layer's
                                                       // `ts[wolf]`) is a ref of that entry (DECISIONS 316)
type Ref struct {
    Kind    RefKind   // value | key | code | view | check | layer
    Package string
    Path    string    // for value and key: canonical path of the referring value or map entry
    Span
}
```

- **R7.** `path` must name a table entry, a keyed-list element or an enum member (P7a); anything
  else is `ErrBadOp`. `Refs` lists: `ref` values that hold its key (`value`), map keys of `ref` type
  (`key`), names in function bodies, defaults and constants (`code`), in views (`view`), in checks
  (`check`), and in amendments (`layer`). Every loaded package of the project is searched, not only
  the target's importers. For an enum member, the `value` refs are the values holding the member
  and the `key` refs the map keys equal to it. A path that names no target is `ErrBadOp` (R7) before any root's value is read, so a poisoned root never turns it into `ErrNoValue` (R6).
  - A `ref` or member value is *stated* when its provenance span (EVALUATION.md §13) is a key or
    name token: an identifier, a selector name, a string or integer literal, a JSON string or key.
    Any other provenance (a function body, any other expression, a ref converted from an entry
    record) is *computed*: the value is still a `value` ref, it is not editable (so `Rename`
    refuses it, E12), and one found inside a `let` is reported at that let's name. The names that
    compute it are `code` refs.
  - Names in defaults, constants and spreads are `code` only (renaming the token fixes every
    user), save a ref into a per-instance collection, which is judged per instance: a ref of the
    target only where a stored value names it, the rename refused `computed` when the same token
    also names another instance's entry; key tests that cannot fail are judged the same way by
    their receiver's type (DECISIONS 483); a key segment of an amend path (`.k`, `[k]`) is a
    `layer` ref of the entry the line's path reaches there, by identity, listed once (DECISIONS 484), a
    key of the collection its own segment indexes (`.k`, `[k]`, `["x"]`, `[3]`, `[Q.m]`) judged by
    that identity alone, a key typed `ref C` or written as a selector (`[items.k]`) a ref of the
    entry of C it names (DECISIONS 487), a segment reaching a copy's entry also a `layer` ref of the
    source entry whose key the copy carries there (DECISIONS 491), a key token that resolves to a
    name in scope that name, never a key of an entry with the same text (DECISIONS 494), a replacing literal's key field a ref
    only where it states the renamed key as a token, and a ref-typed map key in a layer line `layer`
    (DECISIONS 500); names in translations are `view`, names in `test` declarations `code`. A string literal
    keys a ref only for a `String` key or a literal of a literal union (TYPES.md §4.1); a member
    name keys an enum-keyed ref.
  - A bound level-1 ref (TYPES.md §10.2) is a ref of the entry its key names in the collection its instance's field holds, whatever identity that entry carries: in `{ ...arena, boss: 1 }` the copied `mobs` keep `arena`'s identity (TYPES.md §6.3), so `boss` is a `value` ref of `arena.mobs[1]`, and R11's edge goes there (DECISIONS 410).
  - A key lookup through a per-instance collection (a keyed-list or table field) is a `code` ref
    of an element only when its receiver resolves statically to that element's instance (a `let`
    root read through record fields, entries, literal indices and keys, at any depth, each step
    written `.`, `?.` or `!`; a read through a `none` reaches no element and is no ref; DECISIONS
    477); a dynamic receiver is not a ref (the re-check, E18, catches
    what a rename breaks). "That element's instance" is judged by the entry's identity: a spread
    copy holds its source's entries (DECISIONS 410), and an optional field's keyed list or table,
    whose entries take no field identity (DECISIONS 411), counts when the receiver's field holds
    the element (DECISIONS 473). A token that states a ref to another element of the target's
    collection, as another instance's `pick: "x"` does, is that element's `value` ref, never a
    `code` ref of the target (DECISIONS 477).
  - Value refs come from the base evaluation and the layered one, merged by span; computed refs
    merge by span, `Kind` and `Path`, so two computed values at different paths of one let are two
    refs at its name. A ref converted from an entry, and a layer line's value that no key or member
    name of the target states (an entry read, a let or field read, any other expression), are
    computed; the base evaluation is the values kept from before the layer (DECISIONS 489). An entry
    a layer line replaced in place also counts as the entry it replaced, never an ancestor or a
    collection a line replaced whole, so a read of its key, or a `value` or `key` ref of it, through
    that collection is also a ref of the replaced entry, and its R11 edge (DECISIONS 574). A value whose
    static type could hold a ref to the target but that cannot be computed makes `Refs` fail,
    naming it, so a partial list never looks complete. A `let` whose type is the error type holds
    no ref value; its written names are still `code` refs.
- **R8.** Order: by span (`File` bytes, `Line`, `Col`, `EndLine`, `EndCol`), then `Kind` in the
  order `value`, `key`, `code`, `view`, `check`, `layer`, then `Package` and `Path` bytes. `canon
  refs` prints them in this order (CLI.md §3.8).

### 5.4 ViewModel

```go
func (p *Project) ViewModel(ctx context.Context, pkg string) (*ViewModel, error)

type ViewModel struct { Package string; Revision Revision }
func (vm *ViewModel) JSON() []byte
func (vm *ViewModel) Decode(v any) error
```

- `pkg` is a package name, not a selector (R1): anything else is `ErrUnknownPackage`. `Decode` is
  strict: a member that matches a field of `v` only by letter case, or a `null` where `v` holds no
  `json.RawMessage` or interface, is an error; members `v` does not read are skipped (VIEWMODEL J6).
- **R9.** `JSON()` returns exactly the bytes `emit view` would write for `pkg` in this snapshot
  (VIEWMODEL.md), whether or not the package declares `emit view`. It is produced even when the
  package has errors (VM-07).
- **R10.** Typed Go structs for the view model are generated from `spec/viewmodel.schema.json`
  into package `github.com/fantasim/canonlang/api/vm` (IMPLEMENTATION-PLAN M3). `Decode` accepts
  them.

### 5.5 Packages and project facts

```go
func (p *Project) Root() string
func (p *Project) Info(ctx context.Context) (ProjectInfo, error)
func (p *Project) Packages(ctx context.Context) ([]PackageInfo, error)   // sorted by Name
type ProjectInfo struct {
    Name  string
    Doc   string     // the project doc comment's text (GRAMMAR.md §2.2), source language
    Roots []RootInfo // every declared root, sorted by Name (DECISIONS 346)
}                    // Info fails like Packages: an invalid project.canon is a *ProjectError
type RootInfo struct {
    Name   string    // as project.canon declares it
    Dir    string    // its directory on this machine, an FS name (§2.2): Options.Roots over
                     // project.local.canon over project.canon (DECISIONS 332)
    Absent bool      // an optional or consumer root this machine lacks (DECISIONS 332, 343)
}
type PackageInfo struct {
    Name    string
    Dir     string    // display path
    Files   []string  // sources, translations and layers, byte order
    Imports []string  // sorted
    Layers  []string  // layer names that have a file in this package, sorted
}
```

### 5.6 Graph (DECISIONS 396, 397)

```go
func (p *Project) Graph(ctx context.Context, fn func(GraphItem) error) error

type GraphItem struct { Node *GraphNode; Edge *GraphEdge }   // exactly one is set
type GraphNode struct {
    ID      string    // canonical path (§6.5), package-qualified: "items:items.II_MOONSTONE"
    Kind    NodeKind  // root | entry | element | member
    Package string
    Type    string    // Value(ID).Type.Expr: the type at its location (P9), computed or
                      // not; for a member, its enum's qualified name
    Retired bool      // a retired table entry or enum member (never a keyed element)
    Span              // root: the let's name; member: its name; entry, element: the
}                     // provenance span of its record (EVALUATION.md §13), no File if none
type GraphEdge struct {
    From     string   // the owning node's ID (R12)
    Path     string   // the referring value or map entry, canonical, package-qualified
    Pattern  string   // R13
    To       string   // the target node's ID
    Kind     RefKind  // value | key
    Computed bool     // the value is computed in R7's sense (no key or name token states it)
    Span              // as Ref.Span
}
```

- **R11.** `Graph` reads the analysis `Refs` reads (S8), once, and calls `fn` with every node, then
  every edge. The nodes are every top-level `let` of every package (`root`) and every value `Refs`
  accepts as a target (R7, P7a): table entries (`entry`), keyed-list elements (`element`) and
  every member of every `enum` declared in a package (`member`; a variant's `Kind(V)` is not
  one), in every package and at any depth. A value is a node only at its own identity's path
  (TYPES.md §6.3): an entry or element reached through a copy (a field or let holding
  `zones.forest`, a let holding a shared record) is no node, and the refs inside a copy are
  edges from its nearest node (R12) to the original. A collection-valued let re-adopts its
  entries (DECISIONS 315), so the entries of `let alias = items` are nodes of `alias`; an entry
  or element of a collection that belongs to no let or field (in an optional or case field, a
  nested list, a map value) is a node where it is met, and a `load.defines` table's entries are
  nodes under their own let only: the let whose initializer is the `load.defines` call. Each identity is exactly one node. The path
  of an identity reached by several paths is the first that stays in its source tree (W3), else
  the first whose owner is its own let's value, else the first not reached through a let that
  reads another let, else the first in the walk's order (the order `Refs` walks lets and values
  in); an entry at any depth is a node (DECISIONS 478). A plain-list element
  is no node. The edges are, for every target node
  T, one per `value` or `key` ref that `Refs(T)` reports, with `To` = T and `Kind` and `Span` as
  `Refs` reports them; nothing else is an edge (names in code, views, checks and amendments are
  not). Base and layered refs merge by span as in R7, so a layered value keeps its own `Path`.
  There are no options: retired entries and members, and the edges to them, are included; layers
  apply as for every read (`Options.Layers`). The graph holds what the analysis computed: it does
  not require a project without findings, and a ref whose key names no entry (`E3501`) is no
  edge. Every item passed to `fn` is new; `fn` may keep it.
- **R12.** `From` is the ID of the node whose ID is the longest prefix, by segments, of `Path`. A
  root is a node, so every edge has one.
- **R13.** `Pattern` is built from the steps of `Path`, never from its text: the qualified root
  as is; a field `.f` as is; every key, index or entry step (`.key` of a table entry, `[k]`,
  `[n]`) as `[*]`; and after the root and after each step but the last, when it reaches a
  variant value, `<c>` for its current case `c` (its Canon name). A `key` edge's last step is the
  map entry, so the case of the entry's value never enters its pattern. Changing a key, adding an entry or reordering a list never changes a
  pattern; renaming a root, a field or a case does.
- **R14.** Order: nodes by span as R8 orders spans (no `File` first), then by `ID` bytes; edges
  in R8 order, then by `To` bytes.
  So the edges with `To` = T are, in order, the `value` and `key` refs of `Refs(T)`. Two calls on
  the same snapshot produce the same sequence.
- **R15.** A let whose value, or a key in it, cannot be computed while its static type could hold
  a ref, an enum member, a table entry or a keyed-list element, and a let whose type is the error
  type, make `Graph` fail before `fn` is first called, so a partial graph never looks complete:
  a `*PathError` wrapping `ErrNoValue` whose `Path` is the first such let's qualified name in
  (package, name) byte order, with R6's findings, as `Refs` builds it. An error `fn` returns stops
  the walk and `Graph` returns it unchanged.

```
items.catalog:craftingRecipes[*].components[*].id
events:eventConfig.events[*].kind<drop>.itemId
items:items[*].sets[*]
```

### 5.7 Lint (DECISIONS 440)

```go
func (p *Project) Lint(ctx context.Context, packages ...string) (*LintResult, error)
type LintResult struct { Findings []Finding; Fixes []LintFix; Summary Summary; Revision Revision }
type LintFix struct { Code string; Span; Edit Edit }   // a complete request, Base = Revision
```

- **L1.** Lint reads the analysis Check reads for the same selectors (S8, R2) and returns the lint findings of the selected packages: warnings of the codes `W0001`-`W0008`, which no other call reports, in F2 order, truncated as F7 says. It does not require a project without findings; a broken declaration (TYPES.md §1) and a value the analysis could not compute are never judged. Layers apply as for every read. The truncation is at `Options.MaxFindings` per package; a value of 0 or less keeps the default, 1,000.
- **L2. Legacy prefix (`W0001`).** A field of a record or case whose Canon name is one of these prefixes followed by an upper-case letter: `dw`, `sz`, `lp` or `str`, whatever its type; `n`, `w`, `i` or `u` when its type, under `?`, aliases and refinements, is an integer, an enum or a `ref`; `f` for a `Float`; `b` for a `Bool` or an integer; or `m_` followed by a letter. The finding suggests the name without the prefix, its leading capitals lowered, except, in a run of two or more capitals, the last one when a lower-case letter follows (`dwItemCountMax` → `itemCountMax`, `dwID` → `id`, `szURLPath` → `urlPath`).
- **L3. Numbered siblings (`W0002`).** Two or more fields of one record or case, of one written type, none with `@json(pairs:)`, whose names are one stem followed by distinct decimal numbers (`slot1`, `slot2`): variant `list` when no `load` and no output (L5) reaches the record or case, never through a `ref`; variant `pairs` when exactly two such families of it share the numbers 0 to n-1 (WIRE.md §5.14 maps them onto one list). Other shapes are not reported. Variant `list` also needs every package importing the record's package, directly or not, to be loaded. Variant `pairs` needs WIRE.md §5.14 to map the two families: the wire names of each family are one stem followed by the member's number, the two stems differ, and each member's type has a scalar, non-optional wire form; `{key}` and `{value}` are the two wire stems. When both variants fit an unreached record or case, the finding is `list`.
- **L4. Enum names (`W0003`).** A `String`-based type refined by `it in X` or `X.contains(it)`, where X is, or names a `let` whose value is, built only from enum member names: `[m.name for m in E.members …]`, a `+` of such lists, `.unique()` of one, or `{n: true for n in …}` over one. Variant `single` for one enum, `several` for more. It judges a `type` declaration (a `String` alias), never a field refined inline.
- **L5. Authoring notes (`W0004`).** A field whose wire name (WIRE.md §5.5.2) starts with `_`, of a record or case an output reaches, never through a `ref`: the declared type of a value an `emit json`, `emit bin`, `emit bash` or `emit env` (for `bash` and `env`, the `const`s they select included, SHELL.md SH-04), or a `go`, `cpp` or `ts` emit in mode `embedded`, `data` or `types`, or a `c` emit in mode `data`, writes, or the result type of a `@text` fn. The output named is the first that reaches the record or case: packages dependencies first (TYPES.md §3.1), file by file, a file's emits before its `@text` fns. A field with `@json(inline)` or `@json(pairs:)`, or an `input`, is not judged: it writes no wire key of its own.
- **L6. Marker words (`W0005`).** A string literal outside `test` declarations whose text holds `GENERATED by canon` or `Code generated by canon`, the words of CODEGEN.md §2.4's markers.
- **L7. Entry files (`W0006`).** A `let` with `@files` that has at least one `entry` declared outside the `let`'s file at a path other than the one N2-N3 give its evaluated entry; once per `let`, at the annotation, naming how many and the first such file in path order with its path by the template. An entry whose template cannot be expanded (N2's `ErrBadValue`, a method's failed run included) is not judged. How many counts distinct files; the path named is the one the template gives the first entry of the first such file. A run with an active layer does not judge it: a layer changes values, never where an entry's file is, which N2-N3 judge on the value without layers, as E11 places it (DECISIONS 650).
- **L8. Big files (`W0007`).** A package source file of more than 5,000 lines whose longest top-level declaration is a `let`. The `let` must be strictly the longest: one that ties another declaration is not reported.
- **L9. Text defines (`W0008`).** A name a selected package's C++ emit declares (the C++ names a package's plans declare (CODEGEN.md §7.9), offering `@cpp(defines:)` only where the declaration can take it (an enum, a constant whose type has a C++ literal, or the `let` of a coded stable table) and `@cpp(name:)` otherwise (DECISIONS 658)) that an object-like `#define` (WIRE.md §6.8's reading; function-like macros skipped) of a `@text` output of the analysis named `*.h`, `*.hh`, `*.hpp` or `*.hxx` spells, or that a `load.defines` table of the analysis reads, and that the package's guard set (§7.9) lacks; once per declaration, naming how many, the file, and a suggested `@cpp(defines:)` prefix: the names' longest common prefix, cut after its last `_`. It judges the C++ name of an enum member, a constant, or an id member of a coded stable table whose entries are written (reported at its `let`: `definesTable`, offering `@cpp(defines:)` or renaming the entries, or `renameEntries` when a member's C++ name is escaped, CODEGEN.md §3.4, so no defines prefix can guard it), never one renamed with `@cpp(name:)`; W0008 does not judge the names built on a table's record (`<Element>Id`, `<Element>IdFromCode`, …; their way out is `@cpp(name:)` on the record) nor the ids of a table of no code, which no annotation renames (E8005 judges both against another package's defines header); a `@text` header is named by its output path, a `load.defines` header by its file path.
- **L10. Fixes.** A `W0001` finding whose suggested name is an identifier, not a reserved word, named by no other field or method of its record or case, has a fix: `{Base: Revision, Ops: [RenameName("<pkg>:<Rec>.<field>", "<name>")]}`, or `"<pkg>:<Variant>.<case>.<field>"` for a case's field (E27; §8.9; E34 keeps the old wire name). No other code has a fix in this version. A fix is current only at `Revision`: once one applies the others are stale (S5); lint again. A fix is offered only when `canon edit` would accept it: never for a `@stable` field (E29), nor when the field's package or a package importing it holds a broken declaration (E32), nor when a package importing the field's package is not loaded. A withheld fix leaves the decision to the user: for a `@stable` field, rename by hand with its `canon.lock` lines (LOCK.md §4.6) and add `@json("<old name>")` where a `load`, a data emit or a `@text` result reaches the field; for a broken declaration in the field's package or an importer, fix it, then lint again; for an importer not loaded, lint without a package selection, or name the importer among the `packages`, then lint again.
- **L11. Order.** Fixes follow Findings; two calls on one snapshot return the same result.

---

## 6. Value paths

### 6.1 Grammar (API-02)

```ebnf
path     = [ package ":" ] name { segment } ;
package  = word { "." word } ;
segment  = "." name                   (* record or case field; table entry; pseudo-field *)
         | "[" key "]"                (* key; or index of a plain list *)
         | "[#" digits "]" ;          (* position in any ordered collection *)
key      = word | [ "-" ] digits | jsonString ;
name     = word ;
word     = letter { letter | digit | "_" } ;       (* SPEC §2.4; "_" alone is not a word *)
digits   = digit { digit } ;                          (* no "_" separators, no sign, no leading zeros except "0" *)
jsonString = (* a JSON string literal, RFC 8259 *) ;
```

No whitespace is allowed anywhere in a path. Reserved words are valid `word`s (LEX-08).

### 6.2 Meaning of each segment

| Container at that point | `.name` | `[k]` | `[#n]` |
|---|---|---|---|
| record, variant case | field `name` | — | — |
| variant | field of the **current** case (`ErrNoPath` if the case lacks it) | — | — |
| `[T]` (plain list) | — | `k` must be `digits`: the element at index `k` | same |
| `[T] keyed by f` | the element whose key is `name` (keys that are words) | the element whose key is `k` (**P1**) | the element at position `n` |
| `table T` | the entry `name` | the entry `k` (`k` is a word or a JSON string holding one) | the entry at position `n` |
| `{K: V}` | — | the entry whose key is `k` (**P2**) | the entry at position `n` (insertion order) |
| `T?` | as for `T` if the value is not `none`; `ErrNoPath` otherwise | | |

- **P1.** `[k]` on a keyed list is a **key**, never a position, whatever the key type:
  `farm.modelTypes[3]` is the model whose `typeId` is 3. `k` is read as a literal of the key
  field's type: `digits` (with optional `-`) for integer types; a word or JSON string for `String`;
  for an enum, a word is a member name and a JSON string is a wire value; for a `ref`, the target's
  key.
- **P2.** A map key `k` is read according to `K`: `String`: a word is that string, a JSON string
  is its value; integer types: `digits`; enum: a word is a Canon member name, a JSON string is a
  wire value (`styles[daily]`, `styles["daily"]`); `ref`: as P1 for the target collection; a
  literal union `T | "lit"`: a JSON string equal to a literal is the literal, anything else is
  read as `T` (TYP-09). A dependent map `{e in c: T(e)}` has `ref c` keys.
- **P3.** Pseudo-fields are readable and never editable: `.id` and `.retired` on table entries,
  `.kind` on a variant (its case, as a member of `<Variant>Kind`). A record field of the same name
  wins over the pseudo-field where TYPES.md allows such a field (RES-08).
- **P4.** `[#n]` counts from 0; negative positions are not allowed (`ErrBadPath`). An index or
  position past the end is `ErrNoPath`.
- **P5.** A segment the container does not support (for example `.f` on a list, `[k]` on a
  record) is `ErrBadPath` naming the segment.

### 6.3 The root

- **P6.** Without a `package:` prefix, `name` is looked up among the **public** top-level values
  and constants of every package of the project. Exactly one match is required; several is
  `ErrAmbiguousPath` listing the qualified candidates; none is `ErrNoPath`.
- **P7.** With a prefix, `name` may be any top-level `let` or `const` of that package, `local`
  included.
- **P7a.** A root may also name an enum (`Element`, `resource.vocab:Element`, looked up like P6 and
  P7 among enums). The path is then exactly `Enum.member` and names that member. Such a path is
  accepted by `Value`, `Refs` and `Retire` (`Unretire` refuses it like any path, E4); every other
  operation is `ErrBadOp`. A
  value and an enum with the same name in scope are `ErrAmbiguousPath` unless qualified.

### 6.4 Paths in edits of layers

When `Options.EditLayer` is set (§7.5), the edit path is translated into an `amend` path
(GRAMMAR.md §5.7): a field or a table entry whose key is a word is `.name` (the first bare); so is the first step of an amend line into a keyed list with a `String` key (or a `ref` key whose chain's leaf key is a `String` or a table id, DECISIONS 456), when the key is a word (DECISIONS 450); a later `String` key stays a string literal, and a first step whose key cannot start a line bare (not a word, or a word that continues the line above, `and`, `or`, `in`, `is`, `else`, `where`, GRAMMAR.md §3.1 rule 3) is written as a key segment, `["and"]`, `[a]`, `[3]` (DECISIONS 563); every
other key is a Canon key of the container's key type (for a `ref`, its chain's leaf key type, DECISIONS 456): an
integer in decimal; a `String` key, or a literal of a literal union, as a string literal printed
as M7 prints strings (`["a"]`, `["a b"]`); any other key that is a word, bare or quoted
(`[plain]`, `` [`if`] ``, GRAMMAR.md §2.3); anything else as a string literal. A path that has no
`amend` equivalent is `ErrNotEditable` with reason `layer`.

### 6.5 Canonical form

Every path the API returns (`Value.Path`, `Finding.Path`, `Ref.Path`, keys of `EvalResult`) is
canonical, so it can be compared as a string:

- **P8.** Fields: `.name`. Table entries: `.key`, or `[n]` when the key is an integer. Keyed-list
  elements: `[key]`. Plain-list elements: `[n]`, a plain list holding copies of table entries
  included. Map entries: `[key]`. A keyed-list element whose key is not known (not computed yet,
  or its computation failed) is named by the list's own path, never by a position. Nothing uses
  `[#n]` in canonical form.
- **P9.** A key is written as a word when it is one and the key type is not an integer type;
  integers are written in decimal; enum keys are written as the Canon member name; every other key
  is written as a JSON string, escaped as WIRE.md escapes strings. For a literal-union key type
  (`T | "lit"`), a key that is one of the literals is always written as a JSON string (P2 reads a
  word as a `T`), so the canonical form resolves to itself. The key type is the one declared at
  the path's location, computed for the instance when it is dependent (TYPES.md §11.5), never the
  stored type of a value assigned from elsewhere, so a value has exactly one path.
- **P10.** `Value.Path`, `EvalResult.Path` and every path of `Graph` (`ID`, `From`, `Path`,
  `To`, `Pattern`) carry the `package:` prefix; `Finding.Path` and
  `Ref.Path` do not (their package is a separate field).

```
teamboard:statuses.open.next[0]
resource.farm:farm.modelTypes[3].levels[1].productionItem
resource.adventurequest:adventureQuests.styles[daily].taskWeights
service.resourcestudio:config.paths.resourceRoot
pipeline:potions[II_POT_HEAL_L].cooldown
```

---

## 7. Where a value can be edited

Every edit is decided by the value's **source**: the place in a file whose text states it. The
studio edits values, never text (DECISIONS 12). This section says which values have an editable
source and where the edit goes.

### 7.1 Source trees

- **W1.** A top-level `let` or `const` has a **source tree** when its initializer, after removing
  parentheses, is:
  - a literal (scalar, list, map, record, typed record, variant case, table), whose items are
    themselves source trees or other expressions; or
  - `load(…)` or `load.dir(…)` of JSON files (possibly with `at:` and `partial:`), with no method
    call or operator applied to the result. The JSON values are the source tree.
- **W2.** The entries declared with `entry t.key { … }` (SPEC §4.3, and keyed lists per CLI-02)
  are children of `t`'s source tree, in entry order.
- **W3.** A path is **structural** when, walking it from its root, every segment moves from a
  source-tree node to a child node of the same tree, or to a field that is absent from its record
  literal or JSON object because it has a default (§7.3), or that is absent because a spread
  supplies it (§7.4).
- **W4.** A value whose path is structural is editable, with `Mode` `canon` for a `.canon` source
  and `json` for a JSON source.

### 7.2 Values that are not editable

`Editability.Reason` names the first rule that applies:

| Reason | When |
|---|---|
| `computed` | the path leaves the source tree: a function call, comprehension, operator, `if`, `match`, identifier or method on the way (`Origin` gives the canonical path of the value's own source when that source is structural, else `""`); under an `EditLayer`, a `Set`, `Reset` or `Remove` at a non-literal node of a layer line (a load of any form, a call such as `mk()`, any expression, the line's own value or nested in its literal), whose Undo cannot write the node back, a path below such an expression, and a field a spread supplies (W11a; DECISIONS 273, 462); with the edit layer inactive, a `Set`, `Reset`, `AddEntry` or `Remove` through it when the declared type of the root it amends holds a dependent type, not through refs (W11a). It is never given for a value the edit layer re-states with a Source: a new layer line is judged by its amendment, its value and its Undo, not by how the base computes the value (W11) |
| `layered` | an active layer amends this path or an ancestor, and `EditLayer` is not that layer (MOCKUP-GAPS 48), whatever the stack order; only a `Set` that writes back exactly a line the edit layer held before the request (an Undo's restore) is exempt, and an op whose Undo this row would refuse is refused |
| `format` | the source is `load.csv`, `load.defines` or `load.text` (not editable in v0; a base source: a load in a layer line follows W11a); a JSON source whose file extension is not `.json` (`load(…, format: json)` of `x.cfg`), or a value whose defining file has a path segment starting with `.` (only a loaded file can: the scan reads no `.canon` file or directory so named, O2) (`Detail` names the path): the journal could not recover such writes (§10.3); below a `load` `at:` path past a `*` (whose `*`-level member is the item structural ops act on), an op when that member holds more than the selected remainder, or when the remainder's index is above 0: it would touch data outside the selection or another load's view of the file (`Detail` names the outside datum as `<display>#<pointer>`); an `AddEntry` into a `load.dir` whose `at:` path holds an index other than `[0]` (N5) |
| `input` | an `input` field (it has no value at build time) |
| `key` | the key field of a keyed-list element, or a key of a dependent map (MOCKUP-GAPS 17); keys change only with `Rename`, and this reason never refuses a `Rename` that rewrites a keyed-list key (E11, DECISIONS 310) |
| `pseudo` | `.id`, `.retired`, `.kind` (P3) |
| `order` | `Insert` or `Move` in a collection whose order comes from file paths (`load.dir`, entry files), and a `Set` of such a whole collection |
| `layer` | an operation that cannot be written as an amendment when `EditLayer` is set (§7.5): at a non-literal node of a layer line, every op but `Set`, `Reset` and `Remove`, and below a load in a layer line, every op (W11a) |
| `broken` | a `RenameName` whose packages hold a broken declaration (E32) |

- **W5.** An edit on a non-editable path fails with `*NotEditableError` (wraps `ErrNotEditable`)
  carrying the op index, the path, the reason, `Detail` and, for `computed`, `Origin`. `Detail` is
  the way out, printed after the reason (DECISIONS 305, 462). An edit way out is given only when
  following it makes the same op pass: "replace the expression with a literal", or, at or below a
  load, "edit the data file directly, or replace the load(…) with a literal", for a `Set`, a `Reset`
  whose base value has a literal form, an `AddEntry` into a table or map, and a `Remove` of a table
  or map entry the layer states (not in a `@stable` table); "make the edit without an edit layer",
  for a `layer` refusal only (never a `computed` one), given by `Apply` alone (a Draft's included),
  when the same op, made without the edit layer in the same session, from the state the request's
  earlier ops reached, with the request's `AllowErrors` (a Draft's: without), passes everything `Edit` judges after the
  ops (its key, value and Undo; E21's overlays, staleness and layout; the re-check of E18 and E19
  over the files the request's ops up to it would change; with `AllowErrors`, E22's Undo check, DECISIONS
  474): `Editable`, which judges a path, never gives it, an enum member's `Retire` included; an
  `Apply` with no workspace to run that re-check gives it only with `AllowErrors`; a failure the trial
  meets, in its own `Apply` without the layer or in that re-check (I/O, a closed project, an internal
  error, cancellation; for a Draft too, a failure building or checking its trial's Undo, E22, E23, N2), is the
  request's error, as `Edit` would return it, an operation it names being the refused one, never a
  withheld way out (DECISIONS 591); without an edit layer, "give the let a @files template, so a re-added entry has a path" for a `Remove` of a `load.dir` element its Undo could not place and for an `AddEntry` or `Add` whose glob names no directory, or for an `Add` to a keyed list whose key the glob's last segment does not match (N4), and "edit the data file directly, or replace the load(…) with a literal" for an element N1 gives no file to (N4); "remove @files from the let: a single-file load holds every element in its one file" (N1), "name the file {id}.json in the template" and "make the template's paths match the glob" (N2), "choose a key whose file the glob reads, or widen the glob" for an E11 `Rename`; "fix the fields its @files template reads, its methods or the template, so that a re-added entry has a path" for a `Remove` of an entry or keyed-list element whose old value its template cannot place (N2; DECISIONS 570); the N4 path-order refusal's `Detail` says why the API has no way out (DECISIONS 591). When both a literal way out and "make the edit without an edit layer" would make the op
  pass, the literal one prints: it keeps the layer's intent. Apart from these, "edit the data file
  directly" alone, an action outside Canon, prints for every other `layer` refusal at or below a
  load in a layer, except a `Rename` or `Move` of the load's own node. Nothing else gives one. `Editable` and `Apply` give the same reason and `Detail`, except that only `Apply` gives "make the edit without an edit layer"; so do an active and an inactive edit
  layer, except for "make the edit without an edit layer", whose base verdict depends on the layer,
  and the inactive-layer limits DECISIONS 273 decides: an `AddEntry`, and the `Remove` of a list
  element inside a line, are `layer` (no path reaches the entry to undo it), and an edit inside a
  typed literal line `T { … }` is `computed`.
  Comments never change a verdict. `Editable` judges one
  path: a `Rename`'s check of its references is made per request, so `Editable` does not see it.
- **W6.** `@deprecated` fields are editable through the API (SPEC §5.12 makes them read-only in the
  studio only). Setting one in a `.canon` source produces `W3301` (TYPES.md §16).

### 7.3 Defaulted fields

- **W7.** Setting a field that is absent from its record literal (or JSON object) because it has a
  default **inserts** it, in declaration order: after the nearest present field declared before
  it, or first if there is none (API-02, FMT-02).
- **W8.** When the absent field is itself a record that only exists through its default
  (`let config: Config = {}` and `Set("config.server.port", Int(9000))`), the edit
  **materializes** it: it inserts `server: { port: 9000 }`, where the inserted literal is the
  current value of `server` with the change applied, printed without the fields that equal their
  own defaults. The result is `let config: Config = { server: { port: 9000 } }`. Materializing
  never changes any other value.

### 7.4 Spread

- **W9.** In `{ ...base, label: "Other" }`, a field present after the spread is edited in place. A
  field that comes from `base` is edited by inserting an override field into the spreading literal
  (API-02); `base` itself is never changed through the derived value. Editing `base` directly edits
  `base`. Under a spread, `Reset`, a `Set` to the default and a field a record-level `Set` leaves
  out write the default explicitly: removing the field would let the spread supply a value. Any other
  field the spread supplies is left to it: an edit writes only the field it edits (DECISIONS 467).
  While an active layer amends a field the spread supplies on its source, a base edit writing that
  field or into it, or a `Set`, `Reset` or `SetCase` of the spreading literal, is `layered` (W10,
  DECISIONS 466).

### 7.5 Layers (MOCKUP-GAPS 48)

- **W10.** Without `EditLayer`, edits go to base sources. A path whose final value is set by an
  active layer is `layered` (W5), so the studio shows it read-only with the layer's name. Paths the
  layers do not touch are edited normally, even while layers are active. While layers are active, a base edit
  plans what it writes and its Undo on the base alone (no layer), so a base file never receives a
  value a layer amended; it is also `layered` below a value a layer replaced, for a `Move` in a
  collection a layer addresses by position, and for a field a spread supplies whose source a layer
  amends (DECISIONS 466).
- **W11.** With `EditLayer: "x"`, `Set`, `Reset` and `AddEntry` write into the `x` layer file of
  the package that declares the value's root: `Set` adds or replaces the amendment line for that
  path (`amend <root> { <path>: <expr> }`), `Reset` makes the path's value what it would be without
  the layer (it removes the line; inside a line's literal it writes the base value, removes a map or
  table key the base lacks, and in an entry only the layer adds gives a field its default, else
  reason `layer`; a base value with no literal form is `computed`), `AddEntry` adds an amendment that
  creates the key (LAY-02). If the package has no `x` layer file, it is created as
  `<package dir>/<x>.layer.canon`. Every write of these ops, defaults materialized by W8 included,
  goes to the layer, never to the base. `Remove` of an entry the layer itself added removes that
  amendment, or the entry from the layer literal that holds it; every other op (`SetCase` included) is `ErrNotEditable` with reason `layer`, and so is an `AddEntry` at a non-literal node of a line (W11a). A layer
  cannot add entries to a stable table (LCK-04), which the re-check reports as a finding.
- **W11a.** A layer may not hold a path and one of its prefixes (EVALUATION.md §9.2, `E1908`). So
  when the layer already amends an ancestor of the path, `Set` edits the value inside that
  amendment's right-hand side (a structural edit of that literal, §9); when it amends descendants of
  the path, `Set` replaces them all with the one new amendment line. An `AddEntry` into a table the
  layer already amends adds one line and keeps the others. Under an `EditLayer` that is not active
  in the session, an `AddEntry` that needs a new amendment line is refused as `ErrNotEditable` with
  reason `layer`: no path reaches the new entry to undo it (DECISIONS 273); one that lands inside a
  literal map of an existing line of that layer is a structural edit of that literal. Every non-literal node of a layer line, a load of any form (`load`, `load.csv`, `load.text`, `load.defines`, `load.dir`) or an expression, the line's own value or nested in its literal, follows one rule (DECISIONS 462): at the node, `Set`, `Reset` and `Remove` are `computed` (its Undo cannot write the node back, DECISIONS 273) and every other op is `layer`; below it, a load is `layer` (its data lies outside the layer file, and the base may read it; DECISIONS 411) and an expression is `computed`. A literal subtree of a line is judged and rewritten on its own, beside a load, an expression or a spread, and the edit leaves their text byte-identical: this is what DECISIONS 273's "a spread included" refers to, and it reverses log-2026-11-01 EDIT-OWED's refusal of such an edit under an inactive layer. Under an `EditLayer` that is not active in the session, a `Set` is typed against the declared type (DECISIONS 273), so a `Set`, `Reset`, `AddEntry` or `Remove` through it is `computed`, with no way out, when the declared type of the root it amends holds a dependent type anywhere (not through refs): such a type has no instance without the layer's own drivers.

---

## 8. Editing

### 8.1 Request and result

```go
func (p *Project) Edit(ctx context.Context, e Edit) (*EditResult, error)

type Edit struct {
    Base        Revision  // revision the caller last read (S5, S6)
    Ops         []Op      // applied in order, all or none
    AllowErrors bool      // write even if the result has error findings (drafts)
    DryRun      bool      // compute everything, write nothing
    Normalize   bool      // allow writing files that are not in canonical layout (§9.4)
    Evaluate    []string  // paths to evaluate after the edit (§11), returned in Eval
    Lang        string    // language of Findings, a refusal's findings and Eval; "" is Options.Lang (DECISIONS 345)
}

type EditResult struct {
    Applied  bool                    // true when files were written (false for DryRun or refusal)
    Revision Revision                // snapshot after the edit (the Base snapshot if nothing was written)
    Changes  []FileChange            // byte order of Path
    Findings []Finding               // findings of the affected packages after the edit (F2 order)
    Summary  Summary
    Dropped  []Dropped               // values removed by cascades (§8.5), in path order
    Undo     []Op                    // ops that restore the previous values (§8.7)
    Eval     map[string]*EvalResult  // one per Edit.Evaluate path
}

type FileChange struct {
    Path    string       // display path
    Kind    ChangeKind   // modified | created | deleted | renamed
    OldPath string       // for renamed
    Before  []byte       // DryRun only; nil when created
    After   []byte       // DryRun only; nil when deleted
}
type Dropped struct { Path string; Value json.RawMessage }   // wire form of the removed value
```

### 8.2 Values in operations (API-01)

Operation values are a closed set of Go types implementing `Lit`. They are checked against the
type expected at the path **before** anything is written (CLI.md §5.3 "values, not text").

| Constructor | Canon value | Accepted where the expected type is |
|---|---|---|
| `Bool(b)` | `true`/`false` | `Bool` |
| `Int(n)` | integer | any integer type; also `Float` (as an integer literal would be, TYP-10) |
| `Float(f)` | float | `Float`, `Float32` |
| `Str(s)` | string | `String`, an asset type, a literal union's literal |
| `Dur(d)` | duration | `Duration`; `d` MUST be a whole number of milliseconds |
| `Member(name)` | enum member by **Canon name** | an enum; a literal union whose base is an enum |
| `Key(k)` | a key | `ref T` (String-keyed target), a table key, a String map key |
| `IntKey(n)` | a key | `ref T` whose target is keyed by an integer field (RES-09) |
| `Case(name, fields)` | variant case | a variant; `fields` may be `nil` for a case without fields |
| `None` | `none` | any `T?` |
| `List(elems...)` | list | `[T]`, `[T] keyed by f` |
| `Obj{...}` | record fields by Canon name | a record, a case's fields, a table entry |
| `Map(KV{k, v}...)` | map, in the given order | `{K: V}` |
| `FromJSON(raw)` | the wire form | any type: decoded by WIRE.md's rules for that type and the destination field's `@json` forms (`unit`, `int`, `bits`, `none`) |
| `Source(text)` | a Canon literal | any type: parsed as a Canon expression that contains only literals (no names but contextual ones, SPEC §6.2, bare or quoted (GRAMMAR.md §2.3), and an enum member or case qualified by its type, `T.n` or `p.T.n` with `p` the package's path or last segment; DECISIONS 366, 378, and a typed record literal `R { … }` or `p.R { … }` naming the expected record or the record branch the position computes, read against the expected type, never the file's imports; DECISIONS 480), typed against the expected type |

- **V1.** A value that does not fit the expected type is `*ValueError` (wraps `ErrBadValue`) naming
  the op, the path, the expected type and what was given. Nothing is written. So is a value holding
  invalid UTF-8 (a `Str`, a key, a literal; GRAMMAR.md §1). Bound for a JSON source, a value with no
  wire form is a `ValueError` too: a `Duration` that is not a whole number of its field's
  `@json(unit:)`, an `@json(pairs:)` list past its slot bound or with an element missing a required
  field (WIRE.md §5.14), a `@json(bits)` list holding a member twice (WIRE.md §5.3; DECISIONS
  366); bound for a `.canon` source, the same value is left to the re-check
  (`E8102`, `E3302`). A dependent symbol the op's literal gives is resolved to what it names in its
  record's computed branch, computed exactly as the decoder computes it (WIRE.md §5.9, DEP-02;
  defaults from the record's parameters); a symbol it introduces into a `Never` branch, or that
  names nothing in a branch that can be computed, is a `ValueError`. A scalar literal given to a
  dependent type fits when a branch takes it (TYPES.md §11.4; DECISIONS 267). A list, record or map literal a `Set` gives a dependent type, at top level or nested, is typed against the branch its record computes in the state the earlier ops left, a dependent map's binder bound to each value's key (TYPES.md §11.5); where that branch cannot be computed, it is a `ValueError` bound for a JSON source, and Canon source text takes its first branch (DECISIONS 171). An optional type-function argument reading `none` computes `Never` (DECISIONS 307), which takes no literal. Bound for a `.canon` source, a list, record, map or case value (a `FromJSON` value at any depth too) whose computed branch is not the one DECISIONS 171 reads its text as is a `ValueError`, save a write into an existing typed literal of the same type (DECISIONS 475). Under an `EditLayer`
  that is not active in the session, a layer `Set` is typed against the declared type at the path,
  since the session cannot see the layer's own drivers (W11, DECISIONS 273). An item an `Insert` or `AddEntry` adds to a dependent container is typed against its branch where that can be computed, else against the declared type, and the re-check judges it (`E3802`); into a container whose type computes `Never` it is `ErrBadOp`.
- **V2.** Only the static type is checked at this point. Refinements (`Int(1..=100)`), references
  (`E3501`), keys and checks are verified by the re-check (§8.6), like any other value. For
  `FromJSON`, a wire value whose shape or type does not fit is a `ValueError` (and invalid JSON,
  an object repeating a key `E7104` included); a missing required field (`E3302`), a value out of
  range (`E3201`), a `Float32` overflow (`E3202`), a duplicate key (`E3102`) and map keys that
  encode alike (`E3317`) are findings of the re-check, their values kept. Three decode failures
  cannot be kept and stay a `ValueError`: a dependent field whose driver was left unset by a kept
  failure, a CSV table missing its `$id` column, and a `Duration` out of range.
- **V3.** `Obj` omits fields to leave them at their defaults. A required field that is missing is a
  finding of the re-check (`E3302`), not a `ValueError`; so is one a `FromJSON` object omits.
- **V4.** Integer and ref key constructors never coerce: `Str("3")` is not accepted for an `Int`,
  `Key("warning")` is not accepted for an enum (use `Member`).

### 8.3 Operations

| Constructor | Target | Effect |
|---|---|---|
| `Set(path, v)` | any editable value | replace the value (with W7/W8 for absent fields) |
| `Reset(path)` | a field that has a default | remove the field from its literal or JSON object, so it takes its default |
| `Add(path, v)` | `[T]`, `[T] keyed by f` | append `v`; for a keyed list the key comes from `v` |
| `Insert(path, i, v)` | `[T]`, `[T] keyed by f` | insert `v` at position `i` (`0 ≤ i ≤ len`) |
| `AddEntry(path, key, v)` | `table T`, `{K: V}` | add a new entry `key` with value `v` |
| `Remove(path)` | a list element, a map entry, an entry of a non-stable table | remove it |
| `Move(path, i)` | a list element, a keyed-list element, a map entry, a table entry | move it to position `i` among its siblings (position after removal) |
| `Rename(path, newKey)` | an entry of a non-stable table, a keyed-list element, a map entry | change the key and every reference to it (§8.4) |
| `Retire(path)` | an entry of a stable table, a member of an `@codes` enum | mark it `retired` (SPEC §12) |
| `Unretire(path)` | a retired entry or member | always refused: `ErrStableKey` (E4) |
| `SetCase(path, case, fields)` | a variant | change the case, keeping compatible fields (§8.5) |
| `RenameName(name, newName)` | a Canon name (§8.9) | rename its declaration and every name naming it |

- **E1.** Ops apply in order to the state left by the previous ops; paths in later ops see earlier
  changes (a key added by op 0 can be addressed by op 1). Each op is resolved against, and applied
  in memory to, the re-analysed state the previous ops left, so a path under an intermediate value
  that failed to compute is `ErrNoValue`, even if the final state would be valid, except for an
  edit that only removes or rewrites source (E19). A value under a dependent type is typed against
  the branch its driver has in that state (DECISIONS 257).
- **E2.** An op on a container kind it does not support (for example `Add` on a table, `AddEntry`
  on a list, `Reset` on a required field) is `ErrBadOp`.
- **E3.** `Add`, `Insert` and `AddEntry` with a key that already exists are `ErrKeyExists`.
  `Set` on a map key or table entry that does not exist is `ErrNoPath` (use `AddEntry`). An op that brings
  a table a static key (an `AddEntry`, a `Rename`, a `Set` of the whole table) which a bare word, read until then as
  a name in scope, would name instead (TYPES.md §4.1) is `ErrNameClash`, `Detail` naming the word's place and the
  entry; a word in error or made ambiguous (`E2101`) is left to the re-check (DECISIONS 798).
  In a translated text, whose errors are all at the interpolation, only an ambiguous word is known to be in
  error: any other that names a value of its scope and that the key would name is refused, in error or not.
- **E4.** `Remove` on an entry of a stable table whose id the lock holds or the request locks, and
  `Rename` of such an entry, a `Set` of a whole stable table that leaves out an id the lock holds
  (DECISIONS 476), and either op on any stable entry under an `EditLayer` (LOCK.md §6.1), are
  `ErrStableKey` (SPEC §12: retire it instead). `Remove` of an `@codes` enum member is not an op.
  `Unretire` is always `ErrStableKey`: retirement is one-way, and bringing an id back is a reviewed
  hand edit of `canon.lock` (LOCK.md §4.6), which the build would otherwise report as `E6002`.
- **E5.** `Set` of the whole value of an entry, element or map entry keeps its key: a `v` whose
  key field differs from the current key is `ErrNotEditable` with reason `key`; one that leaves the
  key field out keeps the current key.
- **E6.** `Set(path, v)` where `v` equals the field's default removes the field from its literal or
  JSON object (API-06), exactly as `Reset(path)`. Equality is the value equality of TYPES.md §7.5;
  for a default that depends on earlier fields (TYP-15), the default is computed from the edited
  record. The removed field then tracks its default: a later op of the same edit that changes
  what the default depends on changes the field's value too (E1, DECISIONS 256). A record value
  equals the default when, with the members it leaves out filled by their defaults, it equals it;
  a default reading parameters is computed with the parameters the applied type binds; an equality
  that cannot be decided refuses the edit `computed` (DECISIONS 471). A field is left out only where its
  default gives that value in the base and in the session's layers alike, at every depth of a value an op
  writes: one whose default a line of an active layer changes is written (DECISIONS 793; what it does not cover
  while a layer is active: DECISIONS 795).
- **E7.** `Set(path, None)`:
  - if the field's default is `none`, it removes the field (E6);
  - otherwise it writes an explicit `none` (MOCKUP-GAPS 11: default, value and explicit `none`
    are three states): `none` in a `.canon` source, and in a JSON source the field's
    `@json(none: X)` value if it has one, else `null` (WIRE.md);
  - in a JSON source, a field with `@json(none: X)` whose default is `none` is written as `X`
    rather than removed (API-06).
- **E8.** `Reset` of a field that is already absent does nothing and is not an error.
- **E9.** `Move` requires the element and its new position to be in one literal or one JSON
  array or object; otherwise `ErrNotEditable` with reason `order`.
- **E10.** `Retire` of an entry that comes from a JSON source writes `"$retired": true` as the
  first key of the entry's object (the file's top-level object for a `load.dir` table), which
  WIRE.md §5.7 accepts in source wire.

### 8.4 Rename

`Rename(path, newKey)` changes a key and everything that names it, in one atomic edit
(MOCKUP-GAPS 23).

  On a table with no value, a `Retire` of an entry whose object holds `"$retired": false` replaces
  that member by `"$retired": true` as the first key (DECISIONS 562).
- **E11.** The target is the entry or element at `path`; `newKey` has the key's type. What changes:
  - the key itself: the entry name in a table literal, the `entry t.key` line, the key field of a
    keyed-list element, or the map key;
  - every reference that `Refs` returns with kind `value` or `key`: the `ref` value or map key is
    set to the new key, with the editing rules of this document;
  - every reference of kind `code`, `view`, `check` or `layer`: the identifier token is replaced;
  - a reference in a union with a literal of the new key's text is written bare, never as a string, which
    would be the literal; where it cannot be, the op is `ErrNameClash` (DECISIONS 790). So is, in a JSON source,
    a map key renamed to an enum member whose string is a literal of the key's union, and a new key that a word
    in scope would name (E3; DECISIONS 798);
  - never a bare word that the state reports ambiguous (`E2101`, in a translated text `E1703`, whatever `MaxFindings`
    cuts): it names neither the entry nor the name in scope, and stays as written; a valid word beside another
    error is rewritten (DECISIONS 800);
  - the entry's file, when the value (a table or a keyed list) has `@files` and the file's path
    equals the template instantiated for the old entry: the file is renamed to the template instantiated for the entry as the rename leaves it: its new key, and every reference and name the rename rewrites, in its own fields and defaults and in the methods the template names (§10.2; DECISIONS 649); under active layers, the template is instantiated on the value without them (DECISIONS 494, 650); a file placed by N4's default path, without `@files`,
    keeps its name (DECISIONS 256); the file of a `load.dir` table's entry, whose key is the file's
    stem (WIRE.md §6.5), is renamed to the new key with the same extension, in its directory, and a rename whose new file
    the glob would not read is `ErrNotEditable` `order`, way out "choose a key whose file the glob
    reads, or widen the glob" (DECISIONS 591);
  - a reference that is the key field of a keyed-list element (DECISIONS 310): that key is
    rewritten, and the element's path moves (`z.spawns[wolf]` → `z.spawns[timber]`) with every ref
    and path into it; its `@files` file follows the template rule above; a keyed list keyed by a
    ref to that element cascades in turn.
- **E12.** If any reference of kind `value` or `key` is not editable (for example a ref computed by
  a function), the whole rename fails with `*NotEditableError` for that reference; `Detail` lists
  every such reference, in R8 order, judged on either analysis while layers are active, and says so when they cannot be computed
  (DECISIONS 503). Under active layers a computed ref is never rewritten, and a key token whose
  rewrite would retarget its layered read refuses the rename `computed` (DECISIONS 506). The key field of a keyed-list element is not refused: E11 rewrites it
  (DECISIONS 310). The same holds for each layer the re-check judges (E18) that the session does not activate, when one of its `amend` lines names a let the token's reading passes through (the target's root let, the token's, or a let of the base evaluation's history, DECISIONS 489): a token whose reading with that layer stacked last does not reach the target refuses the rename `computed`, and `Detail` names that layer after the refs (W10's `Layer` stays empty) (DECISIONS 652). When that world does not hold the target, or holds at its path only an entry a layer stated (574), a key token still read there refuses the rename alike, with the target's path as the refs.
- **E13.** `Rename` of a key in a dependent map is `ErrNotEditable` with reason `key`
  (MOCKUP-GAPS 17). `Rename` in a stable table is `ErrStableKey` (E4).

### 8.5 Cascades: case changes and dependent fields

Some edits make other values invalid in a predictable way. The compiler applies the consequence
inside the same edit and reports it, so every client behaves the same.

- **E14.** `SetCase(path, case, fields)` builds the new case value from: every field of the old
  case whose name exists in the new case with the same type after removing refinements (VIEW-07's
  comparison) and whose value satisfies the new field's type whole; then `fields`, which override.
  Every old field not kept is reported in `Dropped` (MOCKUP-GAPS 13), an old field written at its
  default included. `SetCase` to the current case only applies `fields`. "Satisfies whole" is
  judged when the `SetCase` runs, by re-analysis of the settled state after it (so op grouping
  never changes it, E1): a kept field with any fit error (type, every refinement kind, `where`,
  asset) at or inside its place is dropped, pre-existing or not, also when the new case value is
  unreadable (a given field broke it, a required field is missing), so even an `AllowErrors`
  `SetCase` never writes a kept value that breaks the new type. Kept fields are judged together;
  only a field whose type differs by refinements (compared structurally) needs judging; a variant
  left at its default is judged too, located from its nearest ancestor written in the source.
- **E15.** After all ops are applied, for every record touched by an op, every field whose type is
  a dependent type (SPEC §5.11) computed from a field that changed is re-typed. If its value no
  longer matches the new type and the field is optional, it is set to `none` (E7 rules) and
  reported in `Dropped` (MOCKUP-GAPS 16). A required field that no longer matches is left as is,
  and the re-check reports `E3802`. A field changed only when its value differs (a `Set` to an
  equal value changes nothing). A value no longer matches when the re-typing, refinements
  included, gives a type, refinement (range, length, pattern), `where`, asset, shape (`E3301`,
  `E3302`, `E3315`) or decoding (`E7110`, `E7111`, `E7112`) finding at its exact path; a
  pre-existing dangling ref (`E3501`) does not drop it. A dependent-keyed map whose keys no longer
  fit the new branch is dropped to its default. A value **held** at that place, a decoded
  dependent symbol "as the file wrote it" (DECISIONS 175), before the edit or given by the op as
  `FromJSON`, is not dropped: it stays with its `E3802` as before, so `Undo` restores it (E22),
  until a later op of the edit changes a field it depends on. Only the symbols the op's literal
  gives are resolved by V1; kept and carried values are left to this rule. An element a `Rename`
  moves (E11) is addressed here by its new path; the key a `Rename` cascade rewrites still names
  the same entry, so it is not a changed driver for dependent fields (DECISIONS 310). A re-typed value is read by
  its text, as the source is: a key that the new branch's collection holds too, or a string that is a
  literal of the new branch where it was a ref, or the reverse, matches, and is not in `Dropped`.
- **E16.** Cascades never apply to anything but the records touched by the ops.

### 8.6 Checking and refusal

- **E17.** The **affected packages** of an edit are: the packages whose static read set (S3, S5)
  holds a file the edit writes or removes, or a directory listing the edit changes (a `load.dir`
  base directory that does not exist yet is in the set, as a missing named file is); each package
  declaring an `asset` type whose root holds, by real path, a name the edit creates or removes (its
  asset checks list that directory, TYPES.md §13.4); and every package importing one of these,
  directly or not. Static read sets are known from the parsed sources, never by evaluation, so a
  package whose `load` names a written file is affected even if that `load` is never evaluated.
  Files are compared by real path, resolved through the snapshot's links as WIRE.md §6.5 does, so a
  package reading a written file through a link or another root is affected. A directory the edit
  creates or removes changes the listing of each ancestor up to the first that existed. The
  staleness check (S5) covers their read sets (DECISIONS 252, 330).
- **E17a.** An edit analyses (phases 2–7) only these packages (DECISIONS 330):
  - before its first op, the **scope** of its ops: the package declaring each op's path root (§6.3)
    or `RenameName` target (E27), found from the parsed declarations, and, for a `Rename` or
    `RenameName`, every package importing one of those, directly or not, where its references and
    occurrences lie (E11, E33). A root that names no package adds none; its op fails in E21's
    order. Each op is resolved and applied against the scope's analysis (E1);
  - for each `Rename`, on the state the edit's earlier ops leave, once per declared layer that is not active and amends a let the rename's key tokens read through (E12), the scope under the active layers and that one last; these analyses judge key tokens only, never a computed ref, and nothing more is analysed when no such layer exists (NFR-01; DECISIONS 652);
  - for each op that brings a table a static key, on the state the edit's earlier ops leave, the packages whose text holds
    the key as a bare word that may name a value, the table's package or one importing it; none when no text does (E3;
    DECISIONS 798);
  - after the ops, the affected packages (E17, E18), and, once per inactive layer E18 checks, the
    affected packages importing a package that declares it, under the active layers and that one
    last; and, while layers are active, the affected packages once with no layer, and, once per
    layer E18 checks alone, the affected packages importing a package that declares it, under that
    layer only (DECISIONS 561);
  - for both, every package they import, directly or not, and `project.studio`'s package with its
    imports when one of them declares a view, a `@menu` or an `emit view` (DECISIONS 227).

  An active layer (`Options.Layers`) is judged against the layer headers of every scanned package
  (O4): a layer amends only its own package (`E1909`), so a package declaring it outside these sets
  changes nothing they compute. Every other package is only scanned and parsed, for the import
  graph, the path roots and the static read sets: it is neither checked nor evaluated, its findings
  are not reported, and a failure in it does not fail the edit. An import these packages force
  lazily is evaluated as `canon check <pkg>` evaluates it (EVALUATION.md §2.1 item 2). When these
  packages are every package, the edit analyses the whole project, as before DECISIONS 330.
- **E18.** After applying the ops in memory, the affected packages are re-checked (phases 1–7)
  with what E17a loads for them. `Findings` holds all their findings and the project's own (package `""`), and only those: the
  findings of a package the edit does not affect, errors included, are not reported and never
  refuse the edit (E19). `canon check` stays the verdict of the whole project (DECISIONS 330).
  The re-check also covers every layer that the re-checked packages, or a package they import,
  declare and `Options.Layers` does not activate: for each, in name order, the affected packages
  importing its declarer are analysed once more with it stacked last, and a finding that analysis
  adds (one with the same code, located span, path and message is the re-check's own) joins
  `Findings` and counts for E19 as the re-check's own; what it consults joins the staleness check
  (S5) (DECISIONS 463). The same finding added under two layers is reported once per layer, each
  naming its own (DECISIONS 472).
  While `Options.Layers` is not empty, the re-check also judges the worlds `canon check` judges
  without layers, since the edit writes the files they read: the affected packages are analysed once
  with no layer, and, for each layer that they or a package they import declare, in name order, the
  affected packages importing its declarer are analysed with that layer alone, unless that layer
  alone is `Options.Layers`. A finding these analyses add joins `Findings` and counts for E19 as the
  re-check's own: one the analysis with no layer adds names no layer, one a layer alone adds names
  that layer (F11), and a finding of a layer's analysis, alone or stacked last, that no amendment
  produced and that the analysis with no layer also has is the base's: it is reported once and
  names no layer. `Findings` lists the session's stack first, then the analysis with no layer, then
  each layer stacked last, then each layer alone. What they consult joins the staleness check (S5). A watch event still reports `Check`'s findings (W13): these analyses are the
  edit's alone (DECISIONS 561).
- **E19.** If any finding is an error and `AllowErrors` is false, nothing is written, `Applied` is
  false, and `Edit` returns the result together with a `*RejectedError` (wraps `ErrRejected`).
  With `AllowErrors`, the files are written and the result has `Applied: true` and the error
  findings (drafts in progress, MOCKUP-GAPS 47). A `DryRun` applies this rule too. Clients send
  new values complete, with their required fields (VIEWMODEL.md D3); `AllowErrors` is for what
  cannot be known in advance. An edit that only removes or rewrites source (`Remove`, a `Set` of a
  field of the broken entry, `Undo`) works while the value is poisoned (R6), so a project broken
  by a missing required field (`E3302`) stays repairable through the API (DECISIONS 309). Each op
  is judged on its own, in any request. On a root table with no value, `Remove`, `Retire`, `AddEntry`, `Move`, `Rename` of an entry (its file keeps its name, L7, unless its `@files` template reads only `{id}`, which places it by its key at once, DECISIONS 649; a `load.dir` table's entry, whose file's stem is its key, keeps the root's error, as does an old key the load refuses; DECISIONS 697), and `Set`/`Reset` of an entry or its field are written from source: a `.canon` literal from its items, a `load.dir` table from the files its walk matches and a single-file `load` table from its file's object, each read at its `at:` path (DECISIONS 508, 562); a field whose wire form is no single member of its entry's object (`@json(path:)`, `inline`, `pairs`) takes only a `Set` of its whole entry there, and a `partial` load's entry holding keys no field claims not even that (DECISIONS 471). A file that does not parse or repeats a key, and a key two files of a walk state, keep the root's error. Any other root with no value takes a `Set` of the whole root, a JSON-loaded one written into its file at its `at:` path. A `Remove` there never deletes data it cannot give back: under an `at:` path, a file that holds anything beside the node, or beside the path where the node is missing or is not an object, is `ErrNotEditable` `format` with the Detail of the first such data, as on a table with a value; a file holding nothing else is deleted, and so is one that does not parse, whatever it holds (DECISIONS 508). Editability (`format`) is judged before E4 on both routes. Entries declared beside a JSON load, and a `"$retired"` member that is neither `true` nor `false`, keep the root's error: the member is repaired in the file (DECISIONS 562). Such an op is refused with the root's
  error when it would need a value: a field that drives a dependent field (E15), an entry with a
  spread (W9), or an inverse whose old value is neither held in error (E22) nor carried back as a `Source`
  literal (§8.2). A field set to its default
  is written explicitly there (no E6/E7 omission), and E4 is judged before anything else.
- **E20.** An edit that adds an id to a stable table, or a new value of a `@stable` field, appends
  the new lock lines to the package's `canon.lock` inside the same edit (LCK-04), and `Retire` adds
  `retired` to its lock line, according to LOCK.md §5. The lines come from the edit's plan, the ids
  its ops add or retire, with the facts of the post-edit analysis; a `Set` or `Reset` on a root
  stable-table entry the lock does not hold yet records that entry's id, and a `Set` of a whole root
  stable table records each id the table lacked, an entry it only rewrites staying pending (DECISIONS
  476) (on a held one, a changed
  `@stable` value is `E6002`, LOCK.md §5). An edit that adds or retires no id writes no lock line
  and never creates or touches a `canon.lock`. An id's lines are written only whole, and only when
  none of its facts conflicts with the lock as read (LOCK.md §4.2) or duplicates another fact the
  post-edit sources would lock; otherwise the id is skipped and its finding (`E6002`, `E3102`)
  stays. Ids the edit adds that conflict among themselves are all skipped. The uniqueness test
  applies only to facts the lock does not hold yet: a `Retire` of a held id records `retired` even
  when an unlocked holder duplicates its value. Under `AllowErrors`, an id's lines are written
  whenever its own entry evaluates (LOCK.md §6.2).
- **E21.** Order of checks before writing: for each op in turn, path syntax, path resolution,
  editability, op/container kind, value types (V1), then its application in memory (E1); then the
  cascades (§8.5); then, over the files the ops write (known only now), overlays (S12), staleness
  (S5) and the canonical-layout check (§9.4); then the re-check (E18, E19); then, with
  `AllowErrors` off an edit layer, the Undo check of E22 on the re-check's analysis (DECISIONS
  474); then the write (§10).
  The first failing step decides the error. For `RenameName`: request (E31), name (E27), kind
  (E28, E29), new name (E30), base (E32), application (E33, E34), overlays, staleness and layout,
  re-check, preservation (E35), write.

### 8.7 Undo

- **E22.** `Undo` is a list of ops that, applied with `Base` set to the result's `Revision`,
  restores every value the edit changed (including cascades), whatever E23's order would give
  (DECISIONS 257, 273). It restores values, not text, but for one literal: a value written in
  source as one literal token (a number, string, bool, duration or enum member, a ref's key written
  as a string included) comes back as that token's source text, so `1.0` stays `1.0` (DECISIONS 337, 785).
  Three do not: a removed map entry's key comes back in its canonical text (337); a key an undone `Rename`
  writes again comes back as a string or not, as it was, but with the exceptions of DECISIONS 789 (a raw
  string, an escape and a number's other form among them); a field set back to its default is omitted
  (E6), its trailing comment with it. Comments of removed items and a deleted entry
  file's doc comment are not restored, a recreated entry file may lie at any path its `@files`
  template gives for its key, whatever its templated fields and the methods its template names
  give, and a defaulted parent the Undo empties may remain written as `{}`. An Undo leaves a `load.dir` base its edit created (N6), so a walk that read that
  base missing (`E7004`) before the edit reads it empty (`W7107`) after the Undo: a root with no value has none to
  restore. For every edit with an `EditLayer` (W11), active or not, the Undo
  restores that layer's own lines, each amendment line whose value the edit changed as it was, or a `Reset` where there was none (the layer's
  file the edit created stays),
  never merged values, and is always verified, in the layer's own view (equality of its lines, whose
  order counts only for lines on overlapping paths) and in the session's layers; a request whose
  Undo would have to write back a computed line (one whose text cannot be a `Source`, a spread
  included) is refused before anything is written, with `*NotEditableError` reason `computed`, as W5
  gives for a `Reset` of that line. Off edit layers, the Undo is verified when the request has more
  than one op and touches a dependent field or its driver, fires a cascade (§8.5), writes over a value
  that a spread or a name gives and an earlier op changed, or follows a write to a constant or a field
  that a default names. A single op never pays for it (NFR-01); any request whose Undo would write a ref
  beside a literal of its text, or bring back a key that a word would name in place of a value of its scope (E3), has that
  Undo planned once, and is refused where it would be (DECISIONS 790, 798).
  A field a spread gave comes back as the value it had in the source, written out (W9): a layer that amends
  the spread's base no longer reaches it. An entry's file path is part of the before state: a `Rename` inverse
  runs after the region restores of the item it renames, and verification compares the before path
  of entries that still exist or are renamed back; an entry the request removes and re-adds counts
  as recreated (N1–N4; DECISIONS 273). A value the before state held in error (a dependent mismatch
  that is not held, `E3802`, E15) cannot be written by any op: the Undo leaves it as the cascade
  drops it, and verification excludes it. So is an old value on a root with no value, in `.canon`
  or `load.dir` source, that a finding inside it leaves no value (a static typing error giving a
  node no type, or a hard load or decode finding, EVALUATION.md §7.1; never a soft finding, a
  check, `E3302` or `E3317`): its `Remove` or `Set` applies, and the Undo leaves that inverse out
  (DECISIONS 508). So is an entry whose own key or file stem the load refuses (`E7114`): it is in no
  table. Its `Remove` deletes its file, or its member of a single file, with `AllowErrors` or
  without, and the Undo leaves the `AddEntry` out; an `AddEntry` of a key that is no word is
  `ErrBadValue`, `Detail` "a table key is a name: choose one" (DECISIONS 591). When the edit's own result leaves a compared root
  uncomputable (only with `AllowErrors`), the plain Undo is returned unverified. When no verified
  Undo is found within the repair rounds, `Edit` fails with an `*InternalError` (`ErrInternal`) and
  writes nothing (DECISIONS 273).
- **E23.** Inverses: `Set` → `Set(old)`, or `Reset` if the field was absent (for an absent
  required field, only possible on a broken entry, `Set` of the enclosing entry to its old text,
  DECISIONS 257, 309); `Reset` → `Set(old)`;
  `Add`/`Insert`/`AddEntry` → `Remove`, except an `AddEntry` into a stable table → `Retire` of the
  new key (its id is in `canon.lock` and is never removed, E4; DECISIONS 277); the inverses of
  the request's other ops on paths inside that entry are left out, and verification (E22) ignores
  the retired entry's values: it did not exist before the edit; an inverse that writes a whole stable table (a `Set`
  back, or a region restore of the table) keeps every entry the request added to it, with the value
  the edit left, so its `Retire` finds it and no locked id is dropped (LOCK.md §4.1); an `AddEntry` whose entry the edit's
  result no longer holds (a later op of the request dropped it) was never locked (E20): it takes no
  `Retire`, and every write back of that table leaves the entry out; in general, an Undo never undoes a lock
  fact: every id and `@stable` value the edit locked (E20) keeps, in the Undo's target, the form the
  edit's result holds (an id the before state lacked is retired), every write back of a stable
  table or of a `@stable` field takes those values from the edit's result, and when the edit
  wrote lock lines the Undo's verification (E22) checks the lock too; a before value whose restore
  would contradict a lock fact the edit made (a `@stable` value now locked to another id) keeps the
  result's form, and verification excludes it; an id the edit tried to lock but whose lines E20
  skipped (an `AllowErrors` conflict, or an entry that does not evaluate) was never locked, and
  its inverse is a `Remove` when the result still holds the entry, none when it does not; a before entry the edit removed or renamed
  whose restore would contradict a lock fact stays as the result holds it, and verification excludes
  it; an `AddEntry` that re-creates a pending entry locks it, as the next build would (LOCK.md §4.4); `Remove` → `Insert(parent, oldPosition, old)` or
  `AddEntry(parent, key, old)` followed by a `Move` to the old position (where file paths fix the
  order, reason `order`, an `Add` or `AddEntry` alone, placed by N1–N4); `Move` → `Move` back;
  `Rename` → `Rename` back, a cascade through keyed-list keys included (E11, DECISIONS 310);
  `RenameName` → `RenameName(<canonical new name>, <old name>)` (E37); `SetCase` → `Set(old whole variant value)`. `Retire` has no inverse
  (E4): `Undo` restores every other change of the edit, and the studio warns before retiring. `Undo`
  lists the inverses in reverse order of the ops, then every cascade's inverse. Where E22 requires
  it, the Undo is verified by a dry apply against the after state; where that does not restore the
  before state, the smallest enclosing item is restored whole instead (DECISIONS 257). Old values
  are carried as `Source` literals, except a JSON-sourced value holding a decoded dependent symbol,
  carried as `FromJSON` of its wire form, encoded with the scope it is decoded in (the field's unit,
  `int`, `bits`, `none`), so it comes back as the file wrote it. Further inverses:
  - a `Set` of a field a spread supplied → `Set(old)`, not `Reset` (W9); under `EditLayer`, a `Set`
    on a path the layer had no line for → `Reset` (it removes the amendment), an `AddEntry` or
    `Remove` on a map inside an amendment → a `Set` of the whole map, and a `Remove` of an entry the
    layer added → an `AddEntry` that puts its line back at its place in the `amend` block, with no
    `Move` (W5 `layer`; DECISIONS 273);
  - `Add`, `Insert` or `AddEntry` into a collection that existed only through its default → a
    `Reset` of that collection;
  - any op on an `@json(pairs:)` list, and an element `Set` in an `@json(bits)` list →
    `Set(old list)`, or `Reset` when the list was defaulted and unwritten;
  - a dependent field E15 re-typed is restored after the field that drives it, typed at that
    intermediate state; a held value (E15) a re-type leaves in place is restated from the base.

### 8.8 JSON form of an edit

The studio's web client sends edits as JSON. `Edit` has this form through its struct tags
(`base`, `ops`, then `allowErrors`, `dryRun`, `normalize`, `evaluate` and `lang`, each omitted when
false or empty), and `Op` implements `json.Marshaler` and `json.Unmarshaler` (E24–E26); `Edit`
implements `json.Unmarshaler` too, and JSON of either that does not decode is `ErrBadOp` (§15):

```json
{
  "base": "r1:5f0c…",
  "allowErrors": false,
  "ops": [
    {"op": "set", "path": "farm.modelTypes[3].maxLevel", "value": 10},
    {"op": "add", "path": "farm.modelTypes[3].levels", "value": {"level": 10, "modelName": "obj_UC017", "productionItemDefine": "II_GEN_MAT_MOONSTONE", "productionPerHour": 5, "maxStorage": 50}},
    {"op": "addEntry", "path": "statuses", "key": "blocked", "source": "{ tone: danger, label: \"Blocked\", terminal: false, next: [open] }"},
    {"op": "setCase", "path": "eventConfig.events[moonstone_rain].kind", "case": "spawn_item", "source": "{ spawnRegion: { left: 0, top: 0, right: 10, bottom: 10 } }"},
    {"op": "move", "path": "farm.modelTypes[3].levels[2]", "index": 0},
    {"op": "rename", "path": "statuses.blocked", "key": "on_hold"},
    {"op": "reset", "path": "config.server.port"},
    {"op": "set", "path": "config.paths.iconDir", "value": null}
  ]
}
```

- **E24.** `op` is one of `set reset add insert addEntry remove move rename retire unretire
  setCase renameName`; for `renameName`, `path` is the name and `name` the new name
  (`{"op":"renameName","path":"pipeline:Potion.heal","name":"hp"}`). A value is given either as `value` (wire form, decoded as `FromJSON`) or as `source`
  (Canon literal text, decoded as `Source`), never both. `"value": null` is `None`.
- **E25.** `key` is a JSON string or integer; it is read as a path key (P1, P2), so for an enum
  key a string is first matched as a Canon member name, then as a wire value. A key of a dependent
  key type is read against its computed branch (a bare name stays symbolic, TYPES.md §11.4,
  §11.5); on a `Never` or uncomputable branch it is kept as data. In a union a string is the literal of
  that text (TYP-09), so no `key` names a ref beside it: `keySource`, a string, gives the key as Canon text
  instead (`{"op":"rename","path":"d:m.max","keySource":"all"}`), never both, decoded as `Source`: a bare word
  or one between backticks, a string literal or an integer, read as a map literal's key is; anything else is
  `ErrBadValue`. Marshalling writes `keySource` for a `Source` key alone, and an `Undo` has one only where a
  `key` would name the literal (DECISIONS 790).
- **E26.** Marshalling writes `source` for every `Lit` except `FromJSON`, which is written as
  `value`. `Source` text produced by the API is canonical (FORMATTER.md), single-line. A
  `Member(name)` or `Case(name)` named by a quotable word is written quoted (`` `if` ``,
  GRAMMAR.md §2.3); one named `none`, `true`, `false` or `self`, which name no member or case, has
  no `Source` text: `ErrNoText` (DECISIONS 378). A `Key(k)` given as a value is written as a string, which
  beside a literal of its text reads back as the literal (TYP-09): give the ref there as a `Source`.

### 8.9 Renaming a Canon name

```go
func RenameName(name, newName string) Op
```

- **E27.** `name` is `[package ":"] word {"." word}`, or `file ":" line ":" col` (a display path,
  §1.3, and a byte column inside an identifier the checker resolved, declaring or using; it names
  that identifier's declaration). The first word names a top-level type, function, `let` or
  `const`: unprefixed, among the public top-level declarations of every package (several is
  `ErrAmbiguousPath` listing the qualified candidates, none `ErrNoPath`); prefixed, any top-level
  declaration of that package. Then, on a record, a field or method; on a variant, a case, then a
  field or method of that case; on a function or method, a parameter or local, `ErrAmbiguousPath`
  listing positions when the function declares that name more than once. Aliases are followed.
- **E28.** Renamable: fields of records and cases, methods, types (records, variants, enums,
  aliases, type functions), functions, `let`s, `const`s, parameters and block locals. A name
  reaching an entry key, an enum member or a variant case names data: `ErrStableKey` for an entry
  of a stable table or a `@codes` member (E4), else `ErrBadOp`, whose detail names `Rename` (§8.4)
  for an entry key, a keyed-list key or a map key, and says that an enum member or a variant case
  cannot be renamed for any other (DECISIONS 277).
  Any other declaration is `ErrBadOp`.
- **E29.** A stable table's `let`, a `@codes` enum and a `@stable` field are named by `canon.lock`
  lines: renaming one is `ErrStableKey` (LOCK.md §4.6). `RenameName` never writes `canon.lock`.
- **E30.** `newName` (in JSON, `name`, an empty string included) is a `word`, not `_`, not a reserved word that cannot name a declaration
  (GRAMMAR.md §4); else `*ValueError` (`ErrBadValue`), `Expected` `a name`. The old name again
  changes nothing.
- **E31.** A `RenameName` op is alone in its request and `AllowErrors` is false (`ErrBadOp`
  otherwise); with an `EditLayer` it is `*NotEditableError` reason `layer`.
- **E32.** If the target's package, a package importing it, or (for a parameter or local) its
  function holds a broken declaration, view or translation entry, the op is `*NotEditableError`
  reason `broken`, `Detail` listing them as `<file>:<line>`.
- **E33.** Every occurrence the checker records for the target is replaced in place (E11, M2–M6):
  the declaration; uses in value and type position, qualified forms and `import` lists; selector
  names, literal field names (in `let` values and entry files), named arguments, patterns,
  `keyed by`, `ref` and `entry` lines; view items; `amend` targets and segments in every layer
  file, active or not; the targets of `expect package` substitutions; translation key segments, which gain or lose their kind word when the
  segment becomes or stops being reserved (I18N.md K4); `emit … values:` names; `{f}` variables and
  `{m}` method names of `@files` templates (GRAMMAR.md §8.4). Comments, doc comments, string texts,
  file paths (an entry file stays in its directory, as DECISIONS 256), data files, outputs and
  `canon.lock` are not changed. A field declaration whose text changes is an item (§9.1), and so is
  any top-level declaration holding a renamed token.
- **E34.** A renamed field gets its old wire name (WIRE.md §5.5.2, `@json(case:)` applied) as
  `@json`'s positional argument when it has no positional wire name, `path:`, `pairs:` or `inline`,
  and its record or case is reachable (through fields, a variant's cases and their fields, list,
  table, map and optional elements, aliases, a dependent type's arms and body and a dependent map's values, never `ref`;
  DECISIONS 455) from the expected type of a `load`, `load.dir` or `load.csv`,
  or from the declared type of a value an `emit json`, `emit bin`, `emit bash` or `emit env` (for `bash` and `env`, the `const`s they select included: every public `const` by default, or a `const` that `values` names; SHELL.md SH-04), or a `go`/`cpp`/`ts` emit in mode `embedded`, `data` or `types`, or a `c` emit in mode `data`, writes, or from the result type of a `@text` fn, whose JSON file
  keeps its keys (CODEGEN.md §2.9; DECISIONS 549). The argument is merged first into an existing `@json(…)`,
  else `@json("…")` is appended. Conversely, on a field of a record or case so reached, a positional
  wire name equal to the new name's default wire name is removed, with the annotation if nothing is
  left in it; on any other field it stays (DECISIONS 785).

- **E35.** The affected packages are re-checked (E18); an error refuses the op (E19), collisions
  included (`E2106`, `E2107`, `E2104`, `E2105`, `E2005`, `E2101`, `E1705`). Then every identifier of
  those packages must name the same declaration as before (the target's occurrences the renamed
  one; a built-in compared by name), else `*PathError` wrapping `ErrNameClash`, `Detail` naming the
  first captured identifier as `<file>:<line>:<col>` and what it would now name. An identifier
  that named nothing before and names something after is a capture too. An occurrence
  the index marks ambiguous (a `{f.g}` template variable or an amend segment that several cases' or
  branches' fields named `g` could mean) is `ErrNameClash` too, `Detail` naming it: renaming one case's field
  would leave the others' text meaning something else.
- **E36.** Generated identifiers, emitted `$fns` and `$`-function keys and file names follow at
  the next build; the op writes none of them (DECISIONS 275).
- **E37.** `Undo` is the single op `RenameName(<canonical new name>, <old name>)`; with E34's
  converse it restores every byte unless the edit first normalized the file, as `Edit.Normalize`
  asks (M9), M5 re-printed an enclosing item, the field carried a positional wire name equal to its
  default wire name, which the reverse rename drops (E34; the wire is unchanged), the rename
  dropped a wire name written as a raw string or with an escape, which comes back as a plain string
  (E22; DECISIONS 785), or it dropped an `@json` standing before other annotations, which comes back after
  them.


---

## 9. Minimal writes

An edit changes the bytes that express the changed values, and nothing else (API-03, DECISIONS 12
and 18). Files are handled through their concrete syntax trees, which keep comments and blank
lines (IMPLEMENTATION-PLAN §4.1).

### 9.1 Items

An **item** is the unit of re-printing:

- in `.canon`: a field of a record literal (`name: value`), an element of a list literal, an entry
  of a map literal (`key: value`), an entry of a table literal (`key { … }`), an `entry`
  declaration, a top-level `let` or `const` declaration, an amendment line;
- in JSON: an object member (`"key": value`) or an array element.

An item owns its attached comments as FORMATTER.md attaches them: leading comment lines and doc
comments, and a trailing comment on its last line.

### 9.2 The algorithm

- **M1.** For `Set`, the old and new values are compared structurally. Records and cases of the
  same case: field by field. Maps, tables and keyed lists: key by key. Plain lists of equal length:
  position by position. Anything else, or a different case, is a replacement of the whole item.
  The result is the smallest set of items whose value changed.
- **M2.** Each changed item is re-printed alone, in the canonical layout at its nesting depth, and
  its text replaces the old item's text. Its attached comments are kept. Comments **inside** a
  re-printed item are kept for every sub-item M1 did not mark as changed; they are lost only with
  the sub-item they belong to.
- **M3.** A new item (W7, W8, `Add`, `Insert`, `AddEntry`) is printed canonically and inserted on
  its own line at the place W7 or the operation defines. In a literal written on one line, it is
  inserted on that line if the literal still fits the formatter's width and FORMATTER.md keeps it
  single-line; otherwise the enclosing item is re-printed (M5).
- **M4.** A removed item is deleted together with its attached comments and its line; blank lines
  around it are then collapsed as FORMATTER.md requires. Removing from a broken `( )`/`[ ]` list may
  re-print the whole list (FORMATTER.md §6.2 lays it out by width, so a removal can re-join it).
  Removing a JSON object's last member or an array's last element drops the comma on the kept item
  before it, which M6 counts as re-printing that item (DECISIONS 255).
- **M5.** After the splices, the file MUST be a fixed point of the formatter. If it is not (a line
  grew past the width, a single-line literal must now break), the smallest enclosing item that
  makes it a fixed point is re-printed instead, going up to the top-level declaration if needed.
- **M6.** Invariant, checked by the edit golden tests: `format(after) == after`, and every byte of
  `after` outside the re-printed and inserted items equals the corresponding byte of `before`.
  Because the formatter never aligns columns (DECISIONS 18), a one-value `Set` of a scalar that
  re-prints only its item changes exactly one line. M5 is the more specific rule: such a `Set` may
  break its line only when the single-line form (the line before, with the new value in place)
  exceeds the formatter's width, and then the enclosing item is re-printed. This one-line clause
  covers a `Set` of a scalar or `none` whose replaced item is written on one line; a `Set` replacing
  an item that spans several lines is held to the region rules only. A comma DECISIONS 211, 216 or 459
  requires, or JSON's grammar forces, added or removed on a kept neighbour (a renamed key's
  neighbour included), or a byte the M5 settle
  changes there, counts as re-printing that neighbour (Insert, Remove, Move and a `Set` to the
  default alike, which is then not a one-line case; DECISIONS 255); a DECISIONS 216 comma line with
  a trailing comment may be rewritten whole by the settle. A narrowing that makes the settle join an
  enclosing item onto fewer lines (a value back beside its name, FORMATTER.md §7.2 rule A; a
  broken list laid on one line) re-prints that item: it is held to the region rules, not the
  one-line clause.

### 9.3 Printing values

- **M7.** Values are printed with contextual names (SPEC §6.2): enum members, case names (alone or
  before their fields), `Kind` values, dependent symbols and keys bare, one named by a quotable word
  quoted (`` `return` ``, GRAMMAR.md §2.3), the same text in every file whatever its imports; a
  member or case is never printed qualified, and a map key is the WORD before `:` (DECISIONS 378).
  A ref's word key is printed as a string (`"shield"`, `["shield"]`) where a name of that word is
  in scope at the position written (DECISIONS 496), and never so in a union with a literal of that text,
  which the string would be: there it is written bare, or the op refused (DECISIONS 790). A name in scope there is a declaration of the
  package other than an entry, a name the file's imports bind (for a translated text, the imports of every source file
  of its package, and in a view or a text of an alias the names of the type it resolves to), a parameter, local, field or method
  of an enclosing function, lambda, record or case body, a built-in name (TYPES.md §3.3 step 6:
  built-in types and functions), a name a view brings (VIEWMODEL.md §3.4 steps 1-2 and G7: `id`,
  `key`, `index`, `self`, the target's or case's fields and methods, `value` in a define-table
  view); `it` is always printed as a string (DECISIONS 334, 496).
  A record whose dependent position computes a branch other than the one DECISIONS 171 reads a bare
  brace as is printed as a typed record literal `R { … }`, R named as the file written names it
  (bare in R's package or where a selective import brings it, else `alias.R` or `last-segment.R`);
  a file that cannot name R refuses the value (`ValueError`), and no import is added (DECISIONS 480).
  Durations use their canonical text (LEX-04); a number or string token an op's `Source`
  spells is written as spelled (`0x1F`, `1.0`, a ref's key spelled `"one"`; DECISIONS 337, 785). Fields equal to their defaults are omitted in
  newly printed records (E6 applied recursively to new values); fields of an existing literal are
  kept unless the op sets them to their default. Strings are printed with `{` and `}` escaped as
  `\{` and `\}` (GRAMMAR.md §2.6), so a string holding a brace is never read as interpolation.
- **M8.** JSON sources are written with wire names and the wire form of WIRE.md. A new key is placed
  after the previous declared field's key in declaration order (FMT-02); unknown keys kept by
  `partial` are left in place, also by a `Set` to the default or a `Reset`: those remove only the
  claimed keys, write the default's members that differ from the type's beside the kept keys (a
  case change writes the new tag first), and remove the field's key only when no unknown key
  remains (DECISIONS 471). `@json(path: …)` fields create the intermediate objects LOD-09
  describes. A list's or map's items take their field's unit and `int` form (WIRE.md §4.1). A
  dependent symbol is written as the wire form of what it names in its record's computed branch,
  at record level as at field level (WIRE.md §5.9); a held value on a `Never` branch (E15) is
  written back as its original JSON token (DECISIONS 175). An `@json(bits)` or `@json(pairs:)`
  list is written whole at its parent record, rewriting only the slot members or scalars whose
  value changed (M1 compares them by value, never by bytes).

### 9.4 Files that are not in canonical layout

- **M9.** Before writing a file, the edit checks that its current content is a fixed point of the
  formatter (`canon fmt` for `.canon`; the canonical source layout of FMT-02 for JSON, its numbers
  in their typed-canonical text, FORMATTER.md §14.1 and DECISIONS 165, a token two loads of the same
  real file read as different base types or canonical texts left as written, DECISIONS 259), judged
  on the raw bytes (a CR or a tab indentation is not canonical, DECISIONS 258). A `.canon` file is
  judged in its role: one other than `project.canon` opening with a `project` declaration holds
  `E1011` and is not a fixed point (DECISIONS 258). This rule governs FORMATTER.md
  §13. If not, the edit fails with `*NotCanonicalError` (wraps `ErrNotCanonical`) listing the files,
  unless `Edit.Normalize` is true, in which case each such file is first normalized entirely, as
  part of the same edit. Migration normalizes JSON sources once with `canon fmt --json-sources`
  (DECISIONS 12), after which this never happens. A file the edit must write that does not parse
  has no fixed point and takes no edit: nothing is printed into it, the ops after it are still
  judged, and at the layout step, after overlays (S12) and staleness (S5), the edit fails with
  `*SyntaxError` (wraps `ErrSyntax`) holding that file's parse findings, in its package, whatever
  `Normalize` and `AllowErrors` say; of several such files, the first in path order. A later op
  that needs what an earlier op would have written into such a file fails at its own resolution
  (E21, e.g. `ErrNoPath`). A file that does not parse and that the edit does not write is judged by
  the re-check (E18, E19); `RenameName` keeps E32 (DECISIONS 485).

---

## 10. Writing files

### 10.1 New entry files (`@files`)

- **N1.** `AddEntry` on a table, or `Add`/`Insert` on a keyed list, creates a new **file** when the
  value's `let` has a `@files` annotation, or when at least one existing entry is declared with
  `entry` in a file other than the `let`'s (or, for a `load.dir` that is the `let`'s whole value, always; a `load.dir` below the root gives no file, and an unkeyed `load.dir` list takes no `Add`, N4, DECISIONS 583). Otherwise the entry is
  added to the literal, and `entry` declarations in the `let`'s own file do not order it. A let with
  `@files` whose value is a single-file `load` takes no `Add`, `AddEntry` or `Remove` of a root
  element: the file N1 would create, or a `Remove`'s Undo would recreate, is one the load never
  reads. Each is `ErrNotEditable` `order`, way out "remove @files from the let: a single-file load
  holds every element in its one file"; a `Rename` of such a member renames it inside its file
  (E11; DECISIONS 591).
- **N2.** The template of `@files("items/{itemKind1}/{id}.canon")` is expanded with the new entry's
  value: `{id}` is the key; `{f}` and `{f.g}` are fields (nested through records and the current
  case of variants, and through a dependent field's current branch); `{m}` is a method of the
  entry's record (GRAMMAR.md §8.4), run on the entry, each field it leaves out at its default (E6),
  as a run that spends no budget and stops alone at a count the size of the budget (EVALUATION.md
  §12.2). A value is written as: enum → wire value; ref → key; variant → case wire name; integer →
  decimal; `Bool` → `true`/`false`; `String` → itself (the checker refuses a segment of any other
  type, GRAMMAR.md §8.4). A `none` value, a string that is empty or contains `/`, `\`, a control
  character, or starts with `.` (it would name a hidden path, which the journal refuses, §10.3), is
  `ErrBadValue`, a method's value naming the method as `Got` (`<m>() = "<value>"`); so is a
  method's run that reports a finding or reaches that count, a `*ValueError` whose `Got` is `<m>()`
  and whose `Detail` names the first finding's code (the first in source order, F2), or `budget`; an
  internal error met by the run is `ErrInternal` (X2); and a broken method's, never run,
  whose `Detail` is `broken`. A cancelled run returns the context's error. A `{f.g}` whose path
  meets a field the value's current case (or a dependent field's current branch) lacks is
  `ErrBadValue`: a `*ValueError` whose `Got` is the template segment (`{sh.r}`) and whose `Detail`
  is "the value's current case has no such field"; for a `Remove` whose old value it cannot place,
  this is the `ErrNotEditable` `order` refusal with its way out (DECISIONS 474, 2026-11-15). For E11, a run that
  fails on the old entry means the file is not at its template path and keeps its name (DECISIONS
  256); a run that fails on the renamed entry refuses the `Rename` with `ErrBadValue`. The renamed entry is the one the rename leaves: its template's methods run with the code the rename writes, on the value it writes; when the rename leaves that entry's root with no value, its template is not expanded and the file keeps its name (L7, E19), unless the template reads only `{id}`, which is expanded on the key at once (DECISIONS 649, 697). Another entry whose template reads a reference the rename rewrites keeps its file (below). An edit
  moves or places a file only as N1 and E11 say: an edit that changes a field a template reads,
  directly or through a method, moves no file (DECISIONS 256, 570). A `Remove` made without an
  `EditLayer` of an entry or keyed-list element of a `let` with `@files`, whose old value this
  template cannot place (its Undo would re-add it, E23), is `ErrNotEditable` `order`, before
  anything is written, with `AllowErrors` or without, not the inverse's `ErrBadValue` (amends
  DECISIONS 466, 474), unless its old value is held in error (E22). Its way out is to fix the fields its @files template reads, its methods or the template, so that a re-added entry has a path (DECISIONS 570). The refusal depends on the
  entry's value, so `Editable`, which judges a path, does not give it, unless the template reads
  only `{id}`: the key the path names then decides it, and `Editable` gives `Apply`'s reason and
  `Detail` (W5). A template whose path for a new `load.dir` element the load would not read refuses
  that `Add` or `AddEntry`, and a `Remove` whose Undo would re-add the element there:
  `ErrNotEditable` `order`. For a table, whose entry's file stem is its key (WIRE.md §6.5): no way out
  when the glob's last segment does not match `<key>.json` (as N4); "name the file {id}.json in the
  template" when the stem is not the key and `<key>.json` in that directory would be read; "make
  the template's paths match the glob" when only the directory lies outside the glob; none when
  both are wrong. For a keyed list, "make the template's paths match the glob" (DECISIONS 591). A Draft (V13) is not refused
  by it (DECISIONS 474, 570).
- **N3.** The expanded path is relative to the directory of the package that declares the value.
  Missing directories are created. An existing file at that path is `ErrPathCollision`, naming the
  colliding files. An expanded path with a segment starting with `.` is refused, `DryRun`
  included, with an error wrapping `ErrProject` (§10.3).
- **N4.** Without `@files`: a `.canon` entry goes to `<package dir>/<value name>/<key>.canon`
  (SPEC §4.3); a `load.dir` element goes to the directory of the glob's first wildcard segment,
  named `<key>.json`, and a glob where that is not determined (`**` before the file name, several
  wildcard directories) requires `@files`, else `ErrNotEditable` with reason `order`. So does a `Remove` of such an element whose Undo would re-add it (E23, DECISIONS 466), before anything is written, unless its old value is held in error (E22). A `Remove`, `Add` or `AddEntry` of an element N1 gives no file to (an element of a list a `load.dir` reads that no key names a file of, or of a `load.dir` below the root) is `ErrNotEditable` `order` as well: no op could add it, or re-add it after a `Remove` (DECISIONS 583). A new table entry whose key the glob's last segment does not match is `order` with no way out, with `@files` or without (N2): its file's stem is its key, and the load would not read it; a keyed list's key is a field, so `@files` can place it. A `Remove` whose Undo would re-add its element (by N4 or a template) at a path that puts it at another place in the walk's path order is `ErrNotEditable` `order`; the API has no way out, and the `Detail` says the order is the files' path order; a path that keeps its place is accepted, the entry counting as recreated (E22). These Undo-placement checks (here, N1, N2) concern a `Remove` made without an `EditLayer`: under one, its inverse puts the layer's line back (E23; DECISIONS 273, 591). On a root that has a value, `Editable` gives each refusal that the path alone decides, with `Apply`'s Detail; one that depends on the new key is `Apply`'s only. A stable id is judged first (E4), ids the same request locks included.
- **N5.** A new `.canon` entry file contains exactly: the `package` line, a blank line, and the
  `entry <value>.<key> { … }` declaration printed canonically, ending with one `\n`. A new JSON element file contains the element's wire form in canonical source layout; under a `load.dir` with `at:`, nested in a one-member object per name segment of the path and a one-element array per `[0]` segment, so the load reads it back; an `at:` path with any other index is `ErrNotEditable` `format` (DECISIONS 562).
- **N6.** `Remove` of an entry declared in its own file deletes the file when the entry is the
  file's only declaration, else removes the declaration (M4); a `load.dir` element's file likewise.
  Directories left empty are removed, up to but not including the package directory and never one where a `load.dir` walk of the sources as the edit leaves them starts (WIRE.md §6.5's base, compared by real path as E17 compares, a layer's walk included, active or not; DECISIONS 482), deepest
  first, after the file deletions; they are journaled and recreated on rollback, and a directory
  no longer empty at commit time is left.
- **N7.** `Retire` inserts `retired ` before the `entry` keyword, before the entry's key in a
  table literal, or before the member's name in an `@codes` enum declaration.

### 10.2 Renamed files

- **N8.** A file renamed by `Rename` (E11) keeps its content except the changed key; its old path
  is reported as `OldPath` of a `renamed` change. A request's `Changes` are each path's net effect,
  its base state against its final one: a path that existed and exists with other bytes is
  `modified`, one that existed only is `deleted`, one that exists only is `created`. `renamed` is
  only an optional pairing of a `deleted` and a `created` path whose bytes came from it, when
  neither path is otherwise involved. So a swap, or a rename into a path freed earlier in the same
  request, is valid and commits: a path the request frees is not an existing file for N3
  (DECISIONS 273).

### 10.3 Atomicity and crash safety

- **N9.** Before writing, under the package writer locks (DECISIONS 352), every file to be written
  or deleted is re-read and its hash compared with
  the snapshot. A difference is `*StaleError` (wraps `ErrStale`) listing the files: someone changed
  them while the edit ran (API-05).
- **N10.** The edit writes a journal `.canon/journal/<hex>.json`, `<hex>` being the new revision
  without its scheme prefix (`r1:`; `:` is not allowed in Windows file names), listing, for each
  file, its path, its previous content (or its absence) and mode, and the SHA-256 of its new content
  (or its absence); the directories the edit creates and removes (N6), with their modes; the
  writer's host and process id; and the packages whose writer locks it holds (DECISIONS 352, 375),
  none where no lock is taken. It syncs it. It then writes every new content to a temporary file in
  the same directory, renames each over its target, performs deletions, removes emptied directories,
  removes the journal, and publishes the new snapshot. When the FS offers `SyncDir` (§2.2), the
  directories are synced before the first rename and before the journal is removed.
- **N11.** If a step after the journal fails, every file already changed is restored from the journal and the edit returns the error, naming files as O5 does; if that rollback fails too, the error also wraps `ErrProject` and the journal is kept. If the process dies, the next `Open` restores them (O5).
  A journal is untrusted input (`Open` runs `Recover`, and a cloned repository could ship one), so
  every rollback and recovery holds to these checks:
  - it restores or removes only files still in the new state the journal records (the digest of
    their new content, or their absence), all or nothing: a file changed since keeps the journal,
    and the error names the files, so no one overwrites or deletes a file through a journal
    without knowing its exact bytes;
  - it restores only what this edit changed and recreates the directories it removed; a directory
    the edit created must lie above a file the edit created, and is removed with its contents only
    when it holds nothing but the edit's new files, their staged copies and temporary leftovers;
  - it accepts only paths inside the project directory or a declared root as this `Open` places
    it (O2: `Options.Roots`, `project.local.canon`, `project.canon`), paths outside the project
    being stored absolute. A journal written before a root moved names paths outside every
    current root: it is kept, with an error naming it and the files (O5), and nothing is written.
    A journal holding a path under an absent optional root is kept too, since applying it could
    create the root's directory (DECISIONS 332). Accepted paths also have no segment starting
    with `.`, and with an extension an edit
    writes (`.canon`, `.json`, `.lock`); it never traverses a symbolic link (every component it
    resolves must equal the lexical path; a link is removed, never descended);
  - it applies modes masked to the read and write permission bits (`mode & 0o666`), and refuses
    whole a journal holding a setuid, setgid or sticky bit;
  - it keeps, and never applies automatically, a journal written on another host (O5). On this host
    it rolls back a journal recording writer locks only holding all of them exclusively: `Recover`
    takes them without waiting, all or none, and leaves the journal alone when one is held; a writer
    already holding them recovers it under them. A journal recording none is left alone while its
    writer runs on this host; one written by this process counts as running only while one of its
    commits runs there, so `Close` then `Open` recovers one a failed rollback left;
  - it refuses whole a journal whose lock list is not sorted unique package names, or a version-1
    journal with one;
  - it keeps a journal that decodes but fails a check, writing nothing, and removes one that does
    not decode (only a torn write makes one, before any file changed).

  An `Edit` that writes, once it holds its writer locks, rolls back every journal of this host whose
  locks meet its own, holding all that journal's locks exclusively (it frees its own and takes the
  union in name order until no further journal meets them); if that changed a file, the edit is
  `*StaleError` naming them and writes nothing. A journal whose locks meet none of its own does not
  concern it. A journal of another host, one recording no lock, one it could not roll back, or one
  at its own journal's name refuses it with an error wrapping `ErrProject` that names it; on a file
  system without writer locks any journal does. `Edit` also refuses, with an error wrapping `ErrProject` naming the
  files, a change through a symbolic link below the project or a root (a symlinked package
  directory cannot be edited through the API) and a change to a path with a segment starting with
  `.`, so no commit is made whose rollback would be refused. A renamed file keeps its mode. Residual
  risks, accepted: for a journal recording no lock, a reused process id keeps a dead writer's
  journal "running"; for a journal recording no lock, the cross-process idle check is not atomic; a
  forged same-host journal can create new `.canon`, `.json` and `.lock` files, but overwriting or
  deleting one still needs its exact content; concurrent edits of nested packages that create or
  remove one directory may fail or keep a journal.
- **N12.** Written files use `\n` line endings and end with exactly one `\n` (NFR-04).

---

## 11. Evaluate: live view state

The studio never evaluates Canon expressions itself (SPEC §16.10). `Evaluate` computes what the
view of one value shows, for the current sources or for a draft (VIEW-01).

```go
func (p *Project) Evaluate(ctx context.Context, r EvalRequest) (*EvalResult, error)

type EvalRequest struct {
    Base  Revision   // optional; stale → ErrStale
    Path  string     // the value the studio shows: an entry, an element, a top-level value
    Draft []Op       // applied in memory, never written; same rules as Edit (§8)
    Lang  string     // overrides Options.Lang
}

type EvalResult struct {
    Revision Revision
    Path     string                     // canonical, package-qualified
    Title    Text                       // view `title`, else the key, else the value name
    Subtitle Text
    Preview  string                     // wire value of the `preview` asset, "" if none
    When     map[string]bool            // item key → shown (§11.2)
    Show     []ShowLine                 // in view order, nested views after their owner
    Headings map[string]Heading         // relative path → heading of a collection element
    Types    map[string]json.RawMessage // relative path → resolved type of a dependent field (VM encoding)
    Findings []Finding                  // findings located at Path or below, F2 order
    Summary  Summary                    // over the affected packages, with the draft applied
    Dropped  []Dropped                  // cascades caused by the draft (§8.5)
}

type Text      struct { Value string; OK bool; Fallback bool }
type ShowLine  struct { Owner, Key, Label string; Text Text }
type Heading   struct { Title, Subtitle Text; Preview string; Retired bool; Cells map[string]Text }
```

- **V4a.** `EvalRequest`, `EvalResult` and every type they hold have a JSON form, the
  one the studio's web client exchanges (VIEWMODEL.md §13): the struct tags of `api/evaluate.go`
  (`Dropped` in `api/edit.go`, `Finding` and `Summary` in `api/findings.go`),
  lowerCamel keys (`revision`, `path`, `title`, `subtitle`, `preview`, `when`, `show`,
  `headings`, `types`, `findings`, `summary`, `dropped`; `value`, `ok`, `fallback` in a `Text`;
  `owner`, `key`, `label`, `text` in a `ShowLine`; `title`, `subtitle`, `preview`, `retired`,
  `cells` in a `Heading`; `path`, `value` in a `Dropped`), in declaration order. A `Finding` is
  written as F5 says and a `Summary` as the CLI summary object. Every key of a result is written,
  an empty collection as `[]` or `{}` (never `null`); in a request, `base`, `draft` and `lang` may
  be omitted. Map keys are written in byte order (§1.4). An `Op` of `Draft` is written as §8.8.

### 11.1 What is evaluated

- **V5.** The **form** of `Path` is the value at `Path` and every record or variant value reached
  from it through fields only (not through a list, table or map). Every view item of every value
  in the form is evaluated: `title`, `subtitle`, `preview`, `when` conditions on fields and groups,
  `show` lines, and methods named in the view (MOCKUP-GAPS 24, as `show` lines). `Types` holds each
  dependent field of the form whose type can be resolved: a field whose driver is `none` or cannot
  be resolved has no entry.
- **V6.** Every element of every collection that is a field of a value in the form gets a
  `Heading` (its view's `title`, `subtitle`, `preview`), so the studio can list rows. When `Path`
  itself names a collection, each of its elements gets a `Heading` too, so one `Evaluate` serves a
  table screen (VIEWMODEL.md Q4). Elements deeper than that are evaluated when the studio opens
  them with another `Evaluate`.
- **V6a.** `Heading.Cells` holds, for each column of mode `text` of the collection's table control
  (VIEWMODEL.md T8), keyed by field key, the rendered cell: a record's title, a ref's target
  title, a value's canonical text. `Heading.Title` is disambiguated as VIEWMODEL.md S9 says: when
  two elements of one collection render the same title, each becomes `<title> (<key>)`, or
  `<title> (#<n>)` in a plain list. Disambiguation is relative to a list: the title of the one
  element an `Evaluate` names (`EvalResult.Title`) is never disambiguated.
- **V7.** A title of a ref in a template uses the target's `title` if its type has a view, else its
  key; `{x.id}` forces the key (MOCKUP-GAPS 22). A title with no view is the key (entries,
  elements), or the value name (top-level values). A plain-list element has no key: its title with
  no view is `#<n>`, its 1-based position (VIEWMODEL.md S9, T24), even when it holds a copy of a
  table entry (only a keyed list names its elements by key).
- **V8.** Texts are in `Lang`, falling back to the source language; `Fallback` is true when the
  fallback was used (MOCKUP-GAPS 45). It is true for every text when the package has no
  translation file for `Lang`, or when `Lang` is neither the source language nor a project
  language. A nested text that falls back (an enum label, a ref's target title, a field's `none`
  text, a method's line) sets the flag of the text holding it. Detecting it spends no step: a text
  costs the same steps in every language.

### 11.2 Keys and failures

- **V9.** Keys of `When`, `Headings` and `Types` are canonical paths **relative** to `Path`
  (P8, without the leading `.`): `cooldown`, `global.visitCost`, `levels[0]`. A group's key is the
  relative path of its record followed by `#` and the group id: `#combat` for a group of the value
  at `Path`, `global#unlock` for a group of a nested record. Only items that have a `when` appear
  in `When`; an item absent from `When` is shown.
- **V10.** `ShowLine.Owner` is the relative path of the value whose view declares the line;
  `ShowLine.Key` is its label's translation key (I18N.md §3.3): `Type.show.<id>` for a `show` line
  (`Type.show._<n>` for the `n`-th unnamed one, from 0), or `Type.<method>` for a method item.
- **V10a.** `Findings` carry `Reads` (§4.1) like the findings of a build, so live findings
  highlight fields too (VIEWMODEL.md Q5).
- **V11.** A `show` line, title, subtitle or preview whose evaluation fails has `OK: false` and an
  empty `Value`; it produces **no finding** (MOCKUP-GAPS 38). The studio shows "—". A title,
  subtitle or preview the view does not declare is not a failure: `OK` is true, the title is V7's,
  the others are empty (DECISIONS 243). A method that is broken (TYPES.md §1) is never run: its
  line fails, and the view naming it is not itself broken.
- **V12.** A `when` condition whose evaluation fails counts as **true** (the item is shown) and
  produces no finding, so a field with a finding is never hidden by a failing condition
  (MOCKUP-GAPS 33). When an item is given `when` twice (`E1613`), the first written is used.
- **V13.** `Evaluate` runs on the snapshot (plus the draft): without a draft, its values are those
  of the snapshot's every-package analysis, the one `Value` reads and `Check` gives; with one, those
  of that analysis with the draft applied. Running only the touched packages is allowed only where
  it provably gives the same values, budget exhaustion included (DECISIONS 252). It counts steps
  against the budget like any evaluation (EVL-03): each template, `when` condition and method it
  runs is a run of its own, capped at the project's budget, and a run past it fails that text (V11)
  or makes that condition true (V12). Runs never share one budget, so no result depends on
  evaluation order. It never writes and never changes the revision. Without a draft, `Summary`
  covers the path's package and every package importing it, and those are the packages it touches
  (S5).
- **V14.** The studio calls `Evaluate` after each committed edit, including edits written with
  `AllowErrors`, not on each keystroke (MOCKUP-GAPS 47). `Edit.Evaluate` saves the extra call.

---

## 12. Watching

```go
func (p *Project) Watch(ctx context.Context, fn func(Event)) error

type Event struct {
    Revision Revision
    Cause    EventCause   // external | edit | overlay
    Files    []string     // files that changed, display paths, byte order
    Packages []string     // packages re-checked, sorted
    Findings []Finding    // ALL current findings of Packages, inactive layers' included, as Check reports them (replace, do not merge)
    Summary  Summary
    Err      error        // non-nil when the re-check failed (*InternalError, ErrUnknownLayer)
}
```

- **W12.** `Watch` starts watching the read set of every loaded package, the package directories,
  the directories listed by globs, `project.canon` and `project.local.canon` (whether it exists
  or not), then returns. The presence of a root is judged again at each new snapshot; a root that
  only appears or disappears, with nothing in the read set changing, is seen at the next `Build`
  or the next change. It returns an error only if
  watching cannot start. Watching stops when `ctx` is cancelled or the project is closed. Starting
  runs one check of every package, so the read set of each is known (one package at a time when they
  cannot be checked together). The watcher follows the OS's change notifications for the OS FS or an
  FS whose `OSBacked()` is true (§2.2), and falls back to polling, with one Warn line, when they
  cannot start or later fail. Whatever the notifications deliver, any change to the read set that changes a stamp or that a notification reports (S1) is seen
  within the resync interval (at most 1 s): the watcher also stats the read set, watches the
  directories of link targets and retries directories it could not watch. A name reported changed
  by anything but the watcher's own notifications (S1: a client's `didChangeWatchedFiles`, a
  `*StaleError`) does not wake the watcher: it is read again at the next refresh, which the next
  writer, a changed stamp or an OS notification starts.
- **W13.** `fn` is called on one goroutine, never concurrently with itself, in revision order. An
  event's `Files`, and what makes an event, are only read-set files and names the scan takes as
  sources (the S5 predicate): editor swap and lock files, names starting with `.` (`.canon/` among them) and build outputs produce none; a listed
  directory's change counts only when a name it gains or loses is a source or matches the glob of a
  watching `load`. Events compare snapshots, so `Files` may name one written file under each display
  path that reaches it (DECISIONS 253). An event is delivered when its cause is not `external`, when
  a package was re-checked or removed, when the revision changed, or when there is an error. The
  event's revision is computed after its re-check. Its `Findings` and `Summary` are those `Check`
  reports for `Packages` on the event's snapshot, the inactive layers' included (R2); an edit's event
  reuses its re-check's layer analyses (DECISIONS 472). A package removed since the `Watch` started is
  listed in `Packages` with no findings. A `project.canon` broken while watching gives an event
  whose `Err` is a `*ProjectError`, its findings in `Findings`, and no packages; a load this
  compiler cannot run gives that error in `Err`. A panic in `fn` is recovered and becomes an
  `*InternalError` in the next event's `Err`; a panic in the watcher reaches every `Watch` as an
  event with cause `external` and an `*InternalError`, and the watcher restarts (at most once per
  resync interval).
- **W14.** Changes are coalesced: after a change, the watcher waits until 100 ms pass without a new
  change (API-05), but never more than 1 s after the first change, then refreshes, re-checks the
  affected packages and calls `fn` once.
- **W15.** An `Edit` that writes files produces exactly one event with cause `edit`; the watcher
  does not report the edit's own writes as `external`. The event is published inside the write
  (S10), so it may reach `fn` before `Edit` returns; its revision equals the result's. An external
  change made during the write is folded into that event. Overlay changes produce `overlay`
  events. Edit and overlay events are always delivered, even when they touch nothing the watch
  follows; a refused or `DryRun` edit publishes no event.
- **W16.** Several `Watch` calls may be active; each receives every event.

---

## 13. Building and testing

### 13.1 Build

```go
func (p *Project) Build(ctx context.Context, o BuildOptions) (*BuildResult, error)

type BuildOptions struct {
    Packages []string   // selectors (R1); none = all
    Targets  []Target   // go cpp c ts json bin bash env view text; none = all
    Check    bool       // write nothing; report what would change (CLI --check)
    Adopt    []string   // outputs the build may take over without a marker (CLI --adopt, B2)
    OnlyRoot string     // a consumer root: write only its outputs, nothing else (CLI --only-root, B1c)
}
type BuildResult struct {
    Check   *CheckResult
    Outputs []Output      // byte order of Path
    Lock    []LockChange  // lines appended (or that would be), per package
    Stale   bool          // Check mode: an output or lock would change
}
type Output struct { Path string; Target Target; Package string; Status OutputStatus; SHA256 string } // written | unchanged | stale | adopted; SHA256 of the bytes written, kept or (Check) that would be written, "" for a removal
type LockChange struct { Package string; File string; Lines []string }
```

- **B1.** `Build` behaves as CLI.md §3.4: code and data emits run only without errors; `emit view`
  runs even with errors (VM-07); outputs are written atomically and only when their content
  changes; a target without the GENERATED marker of GEN-05 is `E8001` (a finding, not an error
  value).
- **B1a.** An error in any loaded package, selected or imported, or one an inactive layer adds (R2,
  DECISIONS 469), blocks code, data and the lock;
  the error findings of an imported package are then reported with the selection's (beyond R2),
  so nothing is refused without its reason. A build with layers never writes `canon.lock`
  (LOCK.md §6.1).
- **B1b.** A `Target` in `BuildOptions.Targets` that is not `go`, `cpp`, `c`, `ts`, `json`, `bin`, `bash`, `env`, `view` or
  `text` is refused with `*ValueError` (wraps `ErrBadValue`; `Expected` is `go, cpp, c, ts, json, bin, bash, env, view or
  text`; DECISIONS 201's v0.5.1 note, 721),
  never dropped. A `Build` that writes holds the project's write lock (S9) and returns the
  revision read after its writes (S10), in `Check.Revision`.
- **B2.** An output that exists without the generated-file marker is taken over only when it is
  listed in `BuildOptions.Adopt` (CLI `canon build --adopt <path>`: the header of an
  `access: both` struct, CODEGEN.md §7.8.3, or a file of an `emit text`, §2.9), or by `canon convert --adopt` (IMPLEMENTATION-PLAN.md
  §8.3). Its `Status` is then `adopted` (GEN-05). Any other unmarked output is `E8001`.
  `BuildOptions.Adopt` takes only those two kinds: a JSON output without its `$schema` is `E8001`
  even when listed.
- **B1c.** `OnlyRoot` names a root of `consumer_roots` (SPEC §3.1, DECISIONS 343); another name, or
  `OnlyRoot` with `Adopt`, is refused with `*ValueError` (wraps `ErrBadValue`). The build writes
  exactly the outputs under that root and nothing else (no other root, no `canon.lock`, no
  `canon.outputs`, no cache); one that would change a `canon.lock` or a `canon.outputs` is
  `E8028` and writes nothing. Without `OnlyRoot`, outputs under a consumer root are neither
  written nor compared, and are not in `Outputs`.
- **B1d.** A build never writes through a symbolic link below an output's root (`E8027`, CODEGEN.md
  §2.4, DECISIONS 342), and refuses an output that a load of the project reads (`E8026`,
  DECISIONS 341).

### 13.2 Test and lock check

```go
func (p *Project) Test(ctx context.Context, o TestOptions) (*TestResult, error)
type TestOptions struct { Packages []string; Run string }   // Run: RE2, matched against the test name
type TestResult struct { Check *CheckResult; Tests []TestCase; Passed, Failed int; Duration time.Duration }
type TestCase struct { Package, Name string; Span; Passed bool; Failures []ExpectFailure }
type ExpectFailure struct { Span; Expect, Outcome, Op, Expected, Got, Poisoned string; Findings, Cause []Finding }

func (p *Project) LockCheck(ctx context.Context, packages ...string) (*CheckResult, error)
```

- **B3.** `Tests` are in (package, file, line) order. `Expect` is the source text of the `expect`
  statement, `Expected`/`Got` are canonical text forms (STD-06), both "" for a comparison with an
  operand that is not a finite float at its width (DECISIONS 679), `Findings` are the findings
  that were actually produced (for `fails`/`warns`).
- **B4.** `LockCheck` evaluates only stable collections and what they depend on (LCK-03).
- **B5.** `Check` holds the errors of phases 1–2 of every loaded package and of project.canon, and the warnings `canon check` reports for the run's selectors (the selected packages', project.canon's and a selected orphan directory's) (R2: the inactive layers' warnings too, counted by `--max-warnings`; their errors stay out, DECISIONS 472), and the run's own findings no test captures: `E3102` for a repeated `@codes` code, `E6004` for a refused stable amendment, and `W7101` (EVALUATION.md §10.5), with their summary (ADR-0004, DECISIONS 449). `Expect` is "" for what stopped or broke the test: one finding, or a poisoned read (`Poisoned`, its causes in `Cause`). `W7101` is `canon check`'s: a header both runs read is counted by the prefixes `check` reads it with, so skips only a test's own `load.defines` prefix makes are not counted; a header only the tests read reports the tests' `W7101`. Past `MaxFindings` in a package, the static block keeps the first in F2 order of what each run kept, which can differ from the findings one run would keep; its counts are exact (F7).

### 13.3 Decode

```go
func (p *Project) Decode(ctx context.Context, file string, o DecodeOptions) (*DecodeResult, error)
type DecodeOptions struct { Packages []string } // selectors (R1); none = all
type DecodeResult struct {
    Check    *CheckResult // the check's findings, and E8154 when the file does not decode
    File     string       // the file: a display path under the project or a root, else as given
    Schema   string       // the file's schema identifier, "" when it has none
    Package  string       // the matched value's package, "" when none
    Value    string       // the matched value, "" when none
    Document []byte       // the WIRE.md §8.2 document of the value; nil when Check has an error
}
```

- **DC1.** `file` is a display path or an absolute path, read through `Options.FS`, its size taken first with `FS.Stat` (past 2^30 bytes it is `E8154` `length` and is not read); a file that cannot be read is a `*PathError` (wraps `ErrBadPath`) whose `Detail` says why (missing, a directory, unreadable, no place on disk), naming paths as display paths. `Decode` writes nothing; it is a shared read (S8).
- **DC2.** `Decode` behaves as CLI.md §3.20: the selection is checked as `Check` does, the candidates are the values an `emit bin` of the selection writes, and the file is checked as a generated Go or C++ reader checks it.
- **DC3.** An `E8154` finding has no span; its `package` is the matched value's, empty before a match.

---

## 14. Formatting helpers

```go
func Format(filename string, src []byte) ([]byte, error)
func FormatJSONSource(src []byte) ([]byte, error)
```

- **T1.** `Format` returns the canonical layout of one `.canon` file (FORMATTER.md). A syntax error
  returns a `*SyntaxError` with its findings. `Format(Format(x)) == Format(x)`. A file whose base
  name is `project.canon` or `project.local.canon` is formatted as a project file (GRAMMAR.md §7.2,
  DECISIONS 332).
- **T2.** `FormatJSONSource` returns the canonical source layout of a JSON file (FMT-02); key
  order is preserved. Invalid JSON returns a `*SyntaxError`; having no file name, its findings use
  the display name `<json>`.

```go
func Version() VersionInfo
type VersionInfo struct {
    Compiler    string   // semver, "0.4.0"
    Languages   []string // supported language versions, ascending: ["0.2"]
    Fingerprint string   // "canon-fp v2"
    Binary      string   // "canon-bin/1": the binary data format (BINARY.md)
    ViewModel   string   // "canon-vm/1"
    Lock        string   // "canon.lock v1"
    Commit      string   // VCS revision of the compiler build, "" if unknown
}
```

- **T3.** `Commit` is the compiler's revision, never the embedding program's: the `vcs.revision`
  the go command stamped when the compiler is the main module and `vcs.modified` is not `true`;
  the revision a pseudo-version of `github.com/fantasim/canonlang` names when a program depends
  on it; `""` for a tagged or replaced dependency and for a build without VCS information.

---

## 15. Errors

Errors are Go errors, distinct from findings. Every error type wraps one sentinel, so callers use
`errors.Is`.

| Sentinel | Error type | When | CLI exit |
|---|---|---|---|
| `ErrNoProject` | | no `project.canon` found (O1) | 2 |
| `ErrProject` | `*ProjectError` | `project.canon` or `project.local.canon` has errors, bad `Roots`, a required root absent (O3); wrapped by the error of a journal `Open` must keep (O5), and of an edit refused because a journal exists or a path goes through a symbolic link or a hidden segment (N3, N11), which name the journal or the files | 2 |
| `ErrUnsupportedVersion` | `*ProjectError` | `E1001` | 2 |
| `ErrUnknownPackage` | | a selector matches no package (R1) | 2 |
| `ErrUnknownLayer` | | a layer name matches no file (O4, LAY-01) | 2 |
| `ErrBadPath` | `*PathError` | path syntax, unsupported segment (§6); an overlay path outside the project (§3.4); a file `Decode` cannot read (DC1) | 2 |
| `ErrNoPath` | `*PathError` | nothing at that path | 2 |
| `ErrAmbiguousPath` | `*PathError` | unqualified root matches several packages (P6); a rename name (E27) | 2 |
| `ErrNoValue` | `*PathError` | the value is poisoned (R6) | 1 |
| `ErrInputField` | `*PathError` | the path names an `input` field (R5); `Detail` is its environment variable | 2 |
| `ErrBadOp` | `*PathError` | op not valid for that container (E2); `Op` or `Edit` JSON that does not decode (§8.8), with the reason; E28, E31 | 2 |
| `ErrBadValue` | `*ValueError` | value does not fit the type; bad template value (V1, N2); unknown build `Target` (B1b); a rename's new name (E30) | 2 |
| `ErrKeyExists` | `*PathError` | E3 | 1 |
| `ErrStableKey` | `*PathError` | E4 (`Remove`, `Rename`, `Unretire` of a stable id), E13, E28, E29 | 1 |
| `ErrNameClash` | `*PathError` | E35: a rename would change what another name refers to; a new static key would be what a word in scope names (E3; DECISIONS 798); a key's `Rename` that would turn a ref or a member into a literal of its union (DECISIONS 790) | 1 |
| `ErrNotEditable` | `*NotEditableError` | §7.2 | 1 |
| `ErrStale` | `*StaleError` | S5, N9 | 1 |
| `ErrRejected` | `*RejectedError` | the edit produced errors (E19) | 1 |
| `ErrNotCanonical` | `*NotCanonicalError` | M9 | 1 |
| `ErrPathCollision` | `*PathError` | N3 | 1 |
| `ErrOverlay` | `*PathError` | S12 | 1 |
| `ErrSyntax` | `*SyntaxError` | `Format` or `FormatJSONSource` on input that does not parse (§14); an `Edit`, or an `Evaluate` `Draft`, that must write a `.canon` file or JSON source that does not parse (M9, E21), with that file's parse findings (DECISIONS 485); added to `api/errors.go` by the M0 split (IMPLEMENTATION-PLAN.md §12.4) | 1 |
| `ErrClosed` | | O6 | 3 |
| `ErrInternal` | `*InternalError` | a compiler bug; carries a Go stack | 3 |

- **X1.** Error types carry `Op int` (index in `Edit.Ops`, `-1` when not an op), `Path` (as given)
  and, where relevant, `Detail` (a sentence for humans). Every error type's `Error()` text has
  one form, `"<op N: ><path: ><sentinel text><: detail>"`: `op N: ` only when `Op` is 0 or more,
  the path and its `: ` only when the path is not empty, `: ` and the detail only when the detail
  is not empty. A type without an `Op` or a `Path` field starts with its sentinel's text, so every
  text holds the text of the sentinel `errors.Is` matches. The detail is: `Detail` for a
  `*PathError`; `expected <Expected>, got <Got>`, then `: <Detail>` if any, for a `*ValueError`;
  the `Reason`, then `: <Detail>` if any, for a `*NotEditableError`; the files joined by `, `
  for a `*StaleError` and a `*NotCanonicalError`; the number of errors (`1 error`,
  `2 errors`), the cap's dropped ones included (F7), then `, <d> dropped by the cap` when it kept
  fewer, for a `*RejectedError`; the first finding, as `<file>:<line>:<col>: <message>`
  (its message alone when it has no file), for a `*ProjectError` and a `*SyntaxError`; `Msg`
  for an `*InternalError`.
- **X2.** A panic inside the compiler is recovered at the API boundary and returned as
  `*InternalError`; the project stays usable for reads, and an edit in progress is rolled back.

---

## 16. Errata for CLI.md

These changes to CLI.md follow from this document (owned by the SPEC/CLI errata agent):

1. §5.2: `Check` returns `(*CheckResult, error)`; `Value` returns `*canon.Value`.
2. §5.3: the example uses typed values: `canon.Set("farm.modelTypes[3].maxLevel", canon.Int(10))`,
   `canon.Add(…, canon.Obj{"level": canon.Int(10), …})`. `Add(path, v, key)` is `AddEntry(path,
   key, v)`. Add `Insert`, `Reset`, `Rename`, `Unretire`, `SetCase` to the table, and `DryRun`,
   `Normalize`, `Evaluate` to the request. `ErrStale` is decided per package (S5).
3. §5.3: "Minimal writes" refers to API.md §9; "values, not text" refers to §8.2.
4. §5.4: `Watch` returns an `error`; events carry `Revision`, `Cause`, `Files`, `Packages`,
   `Findings` (complete, replace), `Summary`.
5. Add §5.6 `Evaluate` (VIEW-01), referring to API.md §11.
6. §2.3: add `--root <name>=<dir>` (repeatable; `Options.Roots`), used by tests and fixtures.
7. §2.4 and SPEC §21.1: the JSON finding gains `endLine`, `endCol`, `pointer`, `package`,
   `check`, `layer`, `stack`, and `related[].col/endLine/endCol` (F5). Its `path` starts with the
   value name (`farm.modelTypes[3]…`, F1).
8. §2.6: add `[#n]` (position) and state that `[n]` on a keyed list or table is a key (P1).
9. §5: the module path is `github.com/fantasim/canonlang` (DECISIONS 23), the API package
   `github.com/fantasim/canonlang/api`.
10. §3.4 and §5: `canon build --adopt <path>` is `BuildOptions.Adopt` (B2); `Unretire` is always
    refused (E4).
